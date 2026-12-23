package browser

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/JediWattson/gossamer/internal/css"
	"github.com/JediWattson/gossamer/internal/dom"
	htmlparser "github.com/JediWattson/gossamer/internal/html"
	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/render"
	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
	computed "github.com/JediWattson/gossamer/internal/style"
)

// ActiveElementHandle returns the current generation-safe focus target for a
// native window backend. It intentionally exposes identity only; focus
// mutation still crosses QueueInputEvent and the Page task boundary.
func (page *Page) ActiveElementHandle() (NodeHandle, bool) {
	if page == nil {
		return NodeHandle{}, false
	}
	page.mutex.RLock()
	defer page.mutex.RUnlock()
	if page.closed || page.activeElement == dom.InvalidNodeID {
		return NodeHandle{}, false
	}
	if _, ok := page.document.Resolve(page.activeElement); !ok {
		return NodeHandle{}, false
	}
	return NodeHandle{Document: page.documentGeneration, Node: page.activeElement}, true
}

// HitTest converts the renderer's transitional pointer result into stable
// identity from the exact document generation that produced the Frame.
func (page *Page) HitTest(x, y float64) (NodeHandle, bool) {
	if page == nil || math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return NodeHandle{}, false
	}
	page.mutex.RLock()
	defer page.mutex.RUnlock()
	return page.hitTestLocked(x, y)
}

func (page *Page) hitTestLocked(x, y float64) (NodeHandle, bool) {
	if page.closed || page.frame == nil || page.frameGeneration != page.documentGeneration {
		return NodeHandle{}, false
	}
	if x < 0 || y < 0 || x >= float64(page.frame.Viewport.Width) || y >= float64(page.frame.Viewport.Height) {
		return NodeHandle{}, false
	}
	// Retained layout stays in document coordinates. Paint and external input
	// share the exact immutable root/nested-scroll visual projection published
	// with this frame. Current scroll state may already be newer while a render
	// is pending, so rebuilding the map here could target pixels not yet shown.
	node := render.HitTestVisual(page.frame, x, y, page.frameTransforms)
	if node == nil {
		return NodeHandle{}, false
	}
	rawID, ok := page.document.ID(node)
	if !ok {
		return NodeHandle{}, false
	}
	elementID, ok := page.document.ClosestElement(rawID)
	if !ok {
		return NodeHandle{}, false
	}
	return NodeHandle{Document: page.documentGeneration, Node: elementID}, true
}

// QueueClick publishes external input through the Page task queue. Hit testing
// happens when that task executes, after all earlier Page work.
func (page *Page) QueueClick(x, y float64, button int) (browserruntime.TaskID, error) {
	return page.QueueInputEvent(InputEvent{Type: InputClick, X: x, Y: y, Button: button})
}

// QueueInputEvent publishes one normalized input record through the Page task
// queue. Pointer-family events may omit Target and resolve it by hit testing
// when their task runs; keyboard, input, focus, and change events carry an
// explicit generation-safe target.
func (page *Page) QueueInputEvent(event InputEvent) (browserruntime.TaskID, error) {
	if page == nil {
		return 0, fmt.Errorf("browser: nil page")
	}
	if event.Type.String() == "" {
		return 0, fmt.Errorf("browser: unsupported input event type %d", event.Type)
	}
	if math.IsNaN(event.X) || math.IsNaN(event.Y) || math.IsInf(event.X, 0) || math.IsInf(event.Y, 0) {
		return 0, fmt.Errorf("browser: invalid input coordinate")
	}
	if event.Target.Node == dom.InvalidNodeID && !event.Type.pointerTargeted() {
		return 0, fmt.Errorf("browser: %s input requires a target", event.Type)
	}
	task, _, err := page.browser.scheduler.EnqueueExternalTask(page.Realm, func(context *browserruntime.TaskContext) error {
		return page.dispatchInput(context, event)
	})
	return task, err
}

func (page *Page) dispatchInput(context *browserruntime.TaskContext, event InputEvent) error {
	page.mutex.Lock()
	if page.closed {
		page.mutex.Unlock()
		return ErrPageClosed
	}
	target := event.Target
	ok := false
	if target.Node == dom.InvalidNodeID {
		target, ok = page.hitTestLocked(event.X, event.Y)
	} else if target.Document == page.documentGeneration {
		_, ok = page.document.Resolve(target.Node)
	}
	if event.RelatedTarget.Node != dom.InvalidNodeID {
		if event.RelatedTarget.Document != page.documentGeneration {
			page.mutex.Unlock()
			return nil
		}
		if _, relatedOK := page.document.Resolve(event.RelatedTarget.Node); !relatedOK {
			page.mutex.Unlock()
			return nil
		}
	}
	if !ok {
		page.mutex.Unlock()
		return nil
	}
	event.Target = target
	styleRevision := page.styleRevision
	clearPressedAfterDispatch := page.updatePointerSelectorStateLocked(event)
	selectorStateChanged := page.styleRevision != styleRevision
	script := page.script
	generation := page.documentGeneration
	page.mutex.Unlock()
	host := beginTaskHost(&taskHost{page: page, task: context, generation: generation, autoRender: true, styleChanged: selectorStateChanged})
	clearPressed := func() {
		if !clearPressedAfterDispatch {
			return
		}
		page.mutex.Lock()
		if page.pressedElement != dom.InvalidNodeID {
			page.pressedElement = dom.InvalidNodeID
			page.invalidateStyleLocked()
			host.styleChanged = true
		}
		page.mutex.Unlock()
	}
	if script == nil {
		clearPressed()
		return host.finish()
	}
	if event.Type == InputBeforeInput {
		result, beforeInputErr := script.DispatchEvent(host, event)
		var editErr error
		var inputErr error
		if !result.DefaultPrevented {
			editErr = host.ReplaceFormSelection(event.Target, event.Data, event.InputType)
			if errors.Is(editErr, dom.ErrWrongNodeKind) {
				editErr = host.ReplaceContentEditableSelection(event.Target, event.Data, event.InputType)
				if errors.Is(editErr, dom.ErrWrongNodeKind) {
					editErr = nil
				} else if editErr == nil {
					inputEvent := event
					inputEvent.Type = InputInput
					_, inputErr = script.DispatchEvent(host, inputEvent)
				}
			} else if editErr == nil {
				inputEvent := event
				inputEvent.Type = InputInput
				_, inputErr = script.DispatchEvent(host, inputEvent)
			}
		}
		microtaskErr := script.DrainMicrotasks(host)
		return errors.Join(beforeInputErr, editErr, inputErr, microtaskErr, host.finish())
	}
	rollback, defaultErr := host.applyInputStateBeforeDispatch(event)
	result, dispatchErr := script.DispatchEvent(host, event)
	if result.DefaultPrevented && rollback != nil {
		defaultErr = errors.Join(defaultErr, rollback())
	} else if !result.DefaultPrevented {
		switch event.Type {
		case InputPointerDown:
			defaultErr = errors.Join(defaultErr, host.focusContentEditableAt(event.Target, event.X, event.Y))
		case InputClick:
			defaultErr = errors.Join(defaultErr, host.commitCheckableUserValidity(event.Target), host.focus(event.Target, false), host.focusContentEditableAt(event.Target, event.X, event.Y))
		case InputKeyDown:
			defaultErr = errors.Join(defaultErr, host.handleCaretNavigationKey(event))
		}
	}
	clearPressed()
	microtaskErr := script.DrainMicrotasks(host)
	return errors.Join(defaultErr, dispatchErr, microtaskErr, host.finish())
}

func (page *Page) updatePointerSelectorStateLocked(event InputEvent) bool {
	changed := false
	set := func(destination *dom.NodeID, value dom.NodeID) {
		if *destination != value {
			*destination = value
			changed = true
		}
	}
	switch event.Type {
	case InputPointerDown:
		set(&page.hoveredElement, event.Target.Node)
		set(&page.pressedElement, event.Target.Node)
	case InputPointerMove, InputPointerOver, InputPointerEnter:
		set(&page.hoveredElement, event.Target.Node)
	case InputPointerOut, InputPointerLeave:
		next := dom.InvalidNodeID
		if event.RelatedTarget.Document == page.documentGeneration {
			next = event.RelatedTarget.Node
		}
		set(&page.hoveredElement, next)
	case InputPointerUp:
		set(&page.hoveredElement, event.Target.Node)
		if changed {
			page.invalidateStyleLocked()
		}
		return true
	case InputPointerCancel:
		set(&page.pressedElement, dom.InvalidNodeID)
	}
	if changed {
		page.invalidateStyleLocked()
	}
	return false
}

func (host *taskHost) applyInputStateBeforeDispatch(event InputEvent) (func() error, error) {
	switch event.Type {
	case InputFocus, InputFocusIn:
		return nil, host.Focus(event.Target)
	case InputBlur, InputFocusOut:
		return nil, errors.Join(host.commitPendingUserValidity(event.Target), host.Blur(event.Target))
	case InputInput:
		err := host.ReplaceFormSelection(event.Target, event.Data, event.InputType)
		if err != nil {
			if errors.Is(err, dom.ErrWrongNodeKind) {
				return nil, nil
			}
			return nil, err
		}
		return nil, nil
	case InputClick:
		host.page.mutex.RLock()
		if err := host.validateHandleLocked(event.Target); err != nil {
			host.page.mutex.RUnlock()
			return nil, err
		}
		node, _ := host.page.document.Resolve(event.Target.Node)
		isInput := node.Type == dom.ElementNode && node.Data == "input"
		inputType := ""
		if isInput {
			inputType, _, _ = host.page.document.GetAttribute(event.Target.Node, "type")
		}
		host.page.mutex.RUnlock()
		if !isInput {
			return nil, nil
		}
		previous, err := host.FormChecked(event.Target)
		if err != nil {
			return nil, err
		}
		switch {
		case strings.EqualFold(inputType, "checkbox"):
			previousIndeterminate, indeterminateErr := host.FormIndeterminate(event.Target)
			if indeterminateErr != nil {
				return nil, indeterminateErr
			}
			if err := host.SetFormIndeterminate(event.Target, false); err != nil {
				return nil, err
			}
			if err := host.SetFormChecked(event.Target, !previous); err != nil {
				return nil, errors.Join(err, host.SetFormIndeterminate(event.Target, previousIndeterminate))
			}
			return func() error {
				return errors.Join(
					host.SetFormChecked(event.Target, previous),
					host.SetFormIndeterminate(event.Target, previousIndeterminate),
				)
			}, nil
		case strings.EqualFold(inputType, "radio"):
			if previous {
				return nil, nil
			}
			host.page.mutex.RLock()
			group, groupErr := host.page.document.RadioGroupNodes(event.Target.Node)
			host.page.mutex.RUnlock()
			if groupErr != nil {
				return nil, groupErr
			}
			var prior NodeHandle
			for _, candidate := range group {
				handle := NodeHandle{Document: host.generation, Node: candidate}
				checked, checkedErr := host.FormChecked(handle)
				if checkedErr != nil {
					return nil, checkedErr
				}
				if checked {
					prior = handle
					break
				}
			}
			if err := host.SetFormChecked(event.Target, true); err != nil {
				return nil, err
			}
			return func() error {
				err := host.SetFormChecked(event.Target, false)
				if prior.Node != dom.InvalidNodeID {
					err = errors.Join(err, host.SetFormChecked(prior, true))
				}
				return err
			}, nil
		default:
			return nil, nil
		}
	case InputChange:
		return nil, host.setControlUserValidity(event.Target)
	default:
		return nil, nil
	}
}

func (page *Page) invokeScript(
	context *browserruntime.TaskContext,
	generation DocumentGeneration,
	callback ValueHandle,
	autoRender bool,
) error {
	page.mutex.RLock()
	if page.closed {
		page.mutex.RUnlock()
		return ErrPageClosed
	}
	if page.documentGeneration != generation {
		page.mutex.RUnlock()
		return nil
	}
	script := page.script
	pendingStyle := page.dirty
	page.mutex.RUnlock()
	if script == nil {
		return ErrScriptDisabled
	}
	host := beginTaskHost(&taskHost{page: page, task: context, generation: generation, autoRender: autoRender, styleChanged: pendingStyle})
	invokeErr := script.Invoke(host, callback)
	microtaskErr := script.DrainMicrotasks(host)
	return errors.Join(invokeErr, microtaskErr, host.finish())
}

// QueueScript publishes source evaluation through the Page queue and binds it
// to the current document generation.
func (page *Page) QueueScript(source ScriptSource) (browserruntime.TaskID, error) {
	if page == nil {
		return 0, fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	generation := page.documentGeneration
	page.mutex.RUnlock()
	task, _, err := page.browser.scheduler.EnqueueExternalTask(page.Realm, func(context *browserruntime.TaskContext) error {
		return page.evaluateScript(context, generation, source)
	})
	return task, err
}

func (page *Page) evaluateScript(
	context *browserruntime.TaskContext,
	generation DocumentGeneration,
	source ScriptSource,
) error {
	page.mutex.RLock()
	if page.closed {
		page.mutex.RUnlock()
		return ErrPageClosed
	}
	if page.documentGeneration != generation {
		page.mutex.RUnlock()
		return nil
	}
	script := page.script
	page.mutex.RUnlock()
	if script == nil {
		return ErrScriptDisabled
	}
	host := beginTaskHost(&taskHost{page: page, task: context, generation: generation, autoRender: true})
	evaluateErr := script.Evaluate(host, source)
	microtaskErr := script.DrainMicrotasks(host)
	return errors.Join(evaluateErr, microtaskErr, host.finish())
}

type taskHost struct {
	page               *Page
	task               *browserruntime.TaskContext
	generation         DocumentGeneration
	mutationDocument   *dom.Document
	mutated            bool
	scrolled           bool
	scrollTargets      map[NodeHandle]struct{}
	animationRequested bool
	resized            bool
	styleChanged       bool
	canvasChanged      bool
	followupQueued     bool
	autoRender         bool
}

func beginTaskHost(host *taskHost) *taskHost {
	host.retainMutationJournal()
	return host
}

func (host *taskHost) retainMutationJournal() {
	if host == nil || host.page == nil {
		return
	}
	if host.mutationDocument != nil {
		return
	}
	host.page.mutex.RLock()
	if !host.page.closed && host.page.documentGeneration == host.generation {
		host.mutationDocument = host.page.document
		host.mutationDocument.BeginMutationJournalRetention()
	}
	host.page.mutex.RUnlock()
}

func (host *taskHost) releaseMutationJournal() {
	if host == nil || host.mutationDocument == nil {
		return
	}
	host.mutationDocument.EndMutationJournalRetention()
	host.mutationDocument = nil
}

func (host *taskHost) RuntimeTaskContext() *browserruntime.TaskContext {
	if host == nil {
		return nil
	}
	return host.task
}

var _ DOMComputedStyleHost = (*taskHost)(nil)
var _ DOMMutationObserverHost = (*taskHost)(nil)
var _ DOMGeometryHost = (*taskHost)(nil)
var _ DOMImageHost = (*taskHost)(nil)
var _ DOMCanvasHost = (*taskHost)(nil)
var _ AnimationFrameHost = (*taskHost)(nil)
var _ SessionHistoryHost = (*taskHost)(nil)
var _ NativeTaskHost = (*taskHost)(nil)
var _ FetchHost = (*taskHost)(nil)
var _ AsyncFetchHost = (*taskHost)(nil)
var _ StorageHost = (*taskHost)(nil)
var _ WebSocketHost = (*taskHost)(nil)
var _ WindowProxyHost = (*taskHost)(nil)

const maxFetchResponseBytes int64 = 16 << 20

func (host *taskHost) ParentWindow(document DocumentGeneration) (DocumentGeneration, bool, error) {
	return host.page.relatedWindow(document, false)
}

func (host *taskHost) TopWindow(document DocumentGeneration) (DocumentGeneration, bool, error) {
	return host.page.relatedWindow(document, true)
}

func (host *taskHost) ChildWindow(iframe NodeHandle) (DocumentGeneration, bool, error) {
	if host == nil || host.page == nil {
		return 0, false, fmt.Errorf("browser: nil task host")
	}
	if iframe.Document != host.generation {
		return 0, false, ErrStaleNodeHandle
	}
	child, ok := host.page.ChildFrame(iframe)
	if !ok {
		if err := host.page.syncChildFrames(); err != nil {
			return 0, false, err
		}
		child, ok = host.page.ChildFrame(iframe)
		if !ok {
			return 0, false, nil
		}
	}
	return child.DocumentGeneration(), true, nil
}

func (host *taskHost) PostWindowMessage(target DocumentGeneration, targetOrigin, payload string, undefined bool) error {
	if host == nil || host.page == nil {
		return fmt.Errorf("browser: nil task host")
	}
	return host.page.postWindowMessage(host.generation, target, targetOrigin, payload, undefined)
}

// Fetch resolves a script request against the active document and executes it
// through the document's navigation loader. That gives navigation and fetch a
// single redirect policy, transport, and cookie jar for the full document
// lifetime.
func (host *taskHost) Fetch(input FetchRequest) (FetchResponse, error) {
	return host.page.fetch(host.generation, input)
}

func (page *Page) fetch(generation DocumentGeneration, input FetchRequest) (FetchResponse, error) {
	page.mutex.RLock()
	if page.closed {
		page.mutex.RUnlock()
		return FetchResponse{}, ErrPageClosed
	}
	if page.documentGeneration != generation {
		page.mutex.RUnlock()
		return FetchResponse{}, ErrStaleNodeHandle
	}
	base := cloneURL(page.location)
	requester, ok := page.navigationLoader.(loader.Requester)
	ctx := page.documentContext
	page.mutex.RUnlock()
	if !ok || requester == nil {
		return FetchResponse{}, fmt.Errorf("browser: fetch is unavailable for this document loader")
	}
	if ctx == nil {
		return FetchResponse{}, fmt.Errorf("browser: fetch has no active document context")
	}
	reference, err := url.Parse(input.URL)
	if err != nil {
		return FetchResponse{}, fmt.Errorf("browser: invalid fetch URL %q: %w", input.URL, err)
	}
	if !reference.IsAbs() {
		if base == nil {
			return FetchResponse{}, fmt.Errorf("browser: relative fetch URL %q has no document base", input.URL)
		}
		reference = base.ResolveReference(reference)
	}
	response, err := requester.Do(ctx, loader.Request{
		URL: reference.String(), Method: input.Method, Header: input.Header.Clone(), Body: append([]byte(nil), input.Body...),
	})
	if err != nil {
		return FetchResponse{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxFetchResponseBytes+1))
	if err != nil {
		return FetchResponse{}, fmt.Errorf("browser: read fetch response: %w", err)
	}
	if int64(len(body)) > maxFetchResponseBytes {
		return FetchResponse{}, fmt.Errorf("browser: fetch response exceeds %d bytes", maxFetchResponseBytes)
	}
	responseURL := reference.String()
	if response.URL != nil {
		responseURL = response.URL.String()
	}
	return FetchResponse{
		URL: responseURL, Status: response.StatusCode, StatusText: http.StatusText(response.StatusCode),
		Header: response.Header.Clone(), Body: body,
	}, nil
}

func (host *taskHost) QueueFetch(handle ValueHandle, input FetchRequest) error {
	if handle == 0 {
		return fmt.Errorf("browser: invalid fetch handle 0")
	}
	host.page.mutex.RLock()
	if host.page.closed {
		host.page.mutex.RUnlock()
		return ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		host.page.mutex.RUnlock()
		return ErrStaleNodeHandle
	}
	page := host.page
	generation := host.generation
	host.page.mutex.RUnlock()
	request := FetchRequest{
		URL: input.URL, Method: input.Method, Header: input.Header.Clone(), Body: append([]byte(nil), input.Body...),
	}
	_, err := host.task.QueueTask(func(*browserruntime.TaskContext) error {
		go page.loadFetch(generation, handle, request)
		return nil
	})
	return err
}

func (page *Page) loadFetch(generation DocumentGeneration, handle ValueHandle, request FetchRequest) {
	response, fetchErr := page.fetch(generation, request)
	_, _ = page.Realm.EnqueueTask(func(task *browserruntime.TaskContext) error {
		if err := page.dispatchFetch(task, generation, handle, response, fetchErr); err != nil {
			method := request.Method
			if method == "" {
				method = http.MethodGet
			}
			requestURL := request.URL
			if response.URL != "" {
				requestURL = response.URL
			}
			return fmt.Errorf("browser: complete fetch %s %s: %w", method, requestURL, err)
		}
		return nil
	})
}

func (page *Page) dispatchFetch(
	task *browserruntime.TaskContext,
	generation DocumentGeneration,
	handle ValueHandle,
	response FetchResponse,
	fetchErr error,
) error {
	page.mutex.RLock()
	if page.closed || page.documentGeneration != generation {
		page.mutex.RUnlock()
		return nil
	}
	script := page.script
	pendingStyle := page.dirty
	page.mutex.RUnlock()
	realm, ok := script.(JSFetchRealm)
	if !ok {
		return fmt.Errorf("browser: JavaScript engine does not support fetch completions")
	}
	host := beginTaskHost(&taskHost{page: page, task: task, generation: generation, autoRender: true, styleChanged: pendingStyle})
	dispatchErr := realm.DispatchFetch(host, handle, response, fetchErr)
	microtaskErr := script.DrainMicrotasks(host)
	finishErr := host.finish()
	if dispatchErr != nil {
		dispatchErr = fmt.Errorf("browser: dispatch fetch %d completion: %w", handle, dispatchErr)
	}
	if microtaskErr != nil {
		microtaskErr = fmt.Errorf("browser: drain fetch %d completion microtasks: %w", handle, microtaskErr)
	}
	if finishErr != nil {
		finishErr = fmt.Errorf("browser: finish fetch %d completion: %w", handle, finishErr)
	}
	return errors.Join(dispatchErr, microtaskErr, finishErr)
}

func (host *taskHost) GetElementByID(value string) (NodeHandle, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed {
		return NodeHandle{}, false, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return NodeHandle{}, false, ErrStaleNodeHandle
	}
	node, ok := host.page.document.ElementByID(value)
	if !ok {
		return NodeHandle{}, false, nil
	}
	return NodeHandle{Document: host.generation, Node: node}, true, nil
}

func (host *taskHost) CreateElement(name string) (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if host.page.closed {
		return NodeHandle{}, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return NodeHandle{}, ErrStaleNodeHandle
	}
	node, err := host.page.document.CreateElement(name)
	if err != nil {
		return NodeHandle{}, err
	}
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: node}, nil
}

func (host *taskHost) CreateElementNS(namespaceURI, qualifiedName string) (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if host.page.closed {
		return NodeHandle{}, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return NodeHandle{}, ErrStaleNodeHandle
	}
	node, err := host.page.document.CreateElementNS(namespaceURI, qualifiedName)
	if err != nil {
		return NodeHandle{}, err
	}
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: node}, nil
}

func (host *taskHost) DocumentMetadata() (DocumentMetadata, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed {
		return DocumentMetadata{}, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return DocumentMetadata{}, ErrStaleNodeHandle
	}
	baseURI := "about:blank"
	if host.page.location != nil {
		baseURI = host.page.location.String()
	}
	return DocumentMetadata{
		Root:    NodeHandle{Document: host.generation, Node: host.page.document.RootID()},
		BaseURI: baseURI,
	}, nil
}

func (host *taskHost) DocumentReadyState() (string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed {
		return "", ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return "", ErrStaleNodeHandle
	}
	return host.page.readyState, nil
}

func (host *taskHost) DocumentTitle() (string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed {
		return "", ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return "", ErrStaleNodeHandle
	}
	return documentTitle(host.page.document.Root()), nil
}

func (host *taskHost) SetDocumentTitle(value string) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if host.page.closed {
		return ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return ErrStaleNodeHandle
	}
	title := findDocumentElement(host.page.document.Root(), "title")
	if title == nil {
		head := findDocumentElement(host.page.document.Root(), "head")
		if head == nil {
			return dom.NewException(dom.InvalidStateError, nil, "document has no head element")
		}
		headID, ok := host.page.document.ID(head)
		if !ok {
			return ErrStaleNodeHandle
		}
		titleID, err := host.page.document.CreateElement("title")
		if err != nil {
			return err
		}
		title, _ = host.page.document.Resolve(titleID)
		if _, err := host.page.document.AppendChild(headID, title); err != nil {
			return err
		}
	}
	titleID, ok := host.page.document.ID(title)
	if !ok {
		return ErrStaleNodeHandle
	}
	if err := host.page.document.SetTextContent(titleID, value); err != nil {
		return err
	}
	return host.page.nodeLifetimes.sync(host.task)
}

func (host *taskHost) SessionHistorySnapshot() (SessionHistorySnapshot, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed {
		return SessionHistorySnapshot{}, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return SessionHistorySnapshot{}, ErrStaleNodeHandle
	}
	return host.page.sessionHistorySnapshotLocked(), nil
}

func (host *taskHost) LocationComponent(component LocationComponent) (string, error) {
	return host.page.LocationComponent(component)
}

func (host *taskHost) SetLocationComponent(component LocationComponent, value string) error {
	return host.page.SetLocationComponent(component, value)
}

func (host *taskHost) UpdateHistoryState(stateJSON, rawURL string, replace bool) (bool, error) {
	changed, err := host.page.PushState(stateJSON, rawURL, replace)
	if err == nil && changed {
		host.styleChanged = true
	}
	return changed, err
}

func (host *taskHost) TraverseHistory(delta int) error {
	_, err := host.page.Go(context.Background(), delta, nil)
	return err
}

func (host *taskHost) NavigateLocation(rawURL string, action LocationNavigationAction) error {
	_, err := host.page.NavigateLocation(context.Background(), rawURL, action)
	return err
}

func (host *taskHost) CreateTextNode(data string) (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if host.page.closed {
		return NodeHandle{}, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return NodeHandle{}, ErrStaleNodeHandle
	}
	node, err := host.page.document.CreateTextNode(data)
	if err != nil {
		return NodeHandle{}, err
	}
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: node}, nil
}

func (host *taskHost) CreateDocumentFragment() (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if host.page.closed {
		return NodeHandle{}, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return NodeHandle{}, ErrStaleNodeHandle
	}
	node, err := host.page.document.CreateDocumentFragment()
	if err != nil {
		return NodeHandle{}, err
	}
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: node}, nil
}

func (host *taskHost) TextContent(handle NodeHandle) (string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", err
	}
	return host.page.document.TextContent(handle.Node)
}

func (host *taskHost) SetTextContent(handle NodeHandle, data string) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return err
	}
	before := host.page.document.Version()
	if err := host.page.document.SetTextContent(handle.Node, data); err != nil {
		return err
	}
	if host.page.document.Version() != before {
		host.page.dirty = true
		host.mutated = true
		if err := host.page.nodeLifetimes.sync(host.task); err != nil {
			return err
		}
	}
	return nil
}

func (host *taskHost) AppendChild(parent, child NodeHandle) error {
	return host.mutateNodes(parent, child, NodeHandle{}, func() error {
		return host.page.document.AppendNode(parent.Node, child.Node)
	})
}

func (host *taskHost) InsertBefore(parent, child, reference NodeHandle) error {
	return host.mutateNodes(parent, child, reference, func() error {
		return host.page.document.InsertBefore(parent.Node, child.Node, reference.Node)
	})
}

func (host *taskHost) RemoveChild(parent, child NodeHandle) error {
	return host.mutateNodes(parent, child, NodeHandle{}, func() error {
		return host.page.document.RemoveChild(parent.Node, child.Node)
	})
}

func (host *taskHost) GetAttribute(handle NodeHandle, name string) (string, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", false, err
	}
	return host.page.document.GetAttribute(handle.Node, name)
}

func (host *taskHost) SetAttribute(handle NodeHandle, name, value string) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		if err := host.page.document.SetAttribute(handle.Node, name, value); err != nil {
			return err
		}
		if strings.EqualFold(name, "inert") && host.page.activeElement != dom.InvalidNodeID {
			if activeNode, ok := host.page.document.Resolve(host.page.activeElement); ok && dom.IsInert(activeNode) {
				host.page.activeElement = dom.InvalidNodeID
				host.page.focusVisible = false
				host.page.invalidateStyleLocked()
				host.styleChanged = true
			}
		}
		return nil
	})
}

func (host *taskHost) RemoveAttribute(handle NodeHandle, name string) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.RemoveAttribute(handle.Node, name)
	})
}

func (host *taskHost) NodeMetadata(handle NodeHandle) (NodeMetadata, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeMetadata{}, err
	}
	snapshot, err := host.page.document.Snapshot(handle.Node)
	if err != nil {
		return NodeMetadata{}, err
	}
	return domNodeMetadata(snapshot), nil
}

func (host *taskHost) RelatedNode(handle NodeHandle, relation NodeRelation) (NodeHandle, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, false, err
	}
	domRelation, ok := browserNodeRelation(relation)
	if !ok {
		return NodeHandle{}, false, fmt.Errorf("browser: unknown node relation %d", relation)
	}
	related, found, err := host.page.document.RelatedNode(handle.Node, domRelation)
	if err != nil || !found {
		return NodeHandle{}, found, err
	}
	return NodeHandle{Document: host.generation, Node: related}, true, nil
}

func (host *taskHost) ChildNodes(handle NodeHandle, elementsOnly bool) ([]NodeHandle, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return nil, err
	}
	nodes, err := host.page.document.ChildNodes(handle.Node, elementsOnly)
	if err != nil {
		return nil, err
	}
	handles := make([]NodeHandle, len(nodes))
	for index, node := range nodes {
		handles[index] = NodeHandle{Document: host.generation, Node: node}
	}
	return handles, nil
}

func (host *taskHost) Contains(handle, other NodeHandle) (bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return false, err
	}
	if err := host.validateHandleLocked(other); err != nil {
		return false, err
	}
	return host.page.document.Contains(handle.Node, other.Node)
}

func (host *taskHost) ReplaceChild(parent, child, replaced NodeHandle) error {
	return host.mutateNodes(parent, child, replaced, func() error {
		return host.page.document.ReplaceChild(parent.Node, child.Node, replaced.Node)
	})
}

func (host *taskHost) NodeValue(handle NodeHandle) (string, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", false, err
	}
	return host.page.document.NodeValue(handle.Node)
}

func (host *taskHost) SetNodeValue(handle NodeHandle, value string) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetNodeValue(handle.Node, value)
	})
}

func (host *taskHost) HasAttribute(handle NodeHandle, name string) (bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return false, err
	}
	return host.page.document.HasAttribute(handle.Node, name)
}

func (host *taskHost) AttributeNames(handle NodeHandle) ([]string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return nil, err
	}
	return host.page.document.AttributeNames(handle.Node)
}

func (host *taskHost) QuerySelector(handle NodeHandle, source string, all bool) ([]NodeHandle, error) {
	selectors, err := css.ParseSelectorList(source)
	if err != nil {
		return nil, dom.NewException(dom.SyntaxError, err, "invalid selector %q", source)
	}
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return nil, err
	}
	scope, ok := host.page.document.Resolve(handle.Node)
	if !ok {
		return nil, dom.ErrUnknownNode
	}
	if scope.Type != dom.DocumentNode && scope.Type != dom.ElementNode && scope.Type != dom.DocumentFragmentNode {
		return nil, fmt.Errorf("%w: selector scope is not a document, fragment, or element", dom.ErrWrongNodeKind)
	}
	matchContext := host.page.selectorMatchContextLocked()
	stack := make([]*dom.Node, 0, len(scope.Children))
	for index := len(scope.Children) - 1; index >= 0; index-- {
		stack = append(stack, scope.Children[index])
	}
	var matches []NodeHandle
	for len(stack) != 0 {
		last := len(stack) - 1
		node := stack[last]
		stack = stack[:last]
		if node.Type == dom.ElementNode && css.MatchesAnyWithContext(selectors, node, matchContext) {
			id, found := host.page.document.ID(node)
			if !found {
				return nil, dom.ErrUnknownNode
			}
			matches = append(matches, NodeHandle{Document: host.generation, Node: id})
			if !all {
				return matches, nil
			}
		}
		for index := len(node.Children) - 1; index >= 0; index-- {
			stack = append(stack, node.Children[index])
		}
	}
	return matches, nil
}

func (host *taskHost) MatchesSelector(handle NodeHandle, source string) (bool, error) {
	selectors, err := css.ParseSelectorList(source)
	if err != nil {
		return false, dom.NewException(dom.SyntaxError, err, "invalid selector %q", source)
	}
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return false, err
	}
	node, ok := host.page.document.Resolve(handle.Node)
	if !ok {
		return false, dom.ErrUnknownNode
	}
	if node.Type != dom.ElementNode {
		return false, fmt.Errorf("%w: selector target is not an element", dom.ErrWrongNodeKind)
	}
	return css.MatchesAnyWithContext(selectors, node, host.page.selectorMatchContextLocked()), nil
}

func (host *taskHost) ClosestSelector(handle NodeHandle, source string) (NodeHandle, bool, error) {
	selectors, err := css.ParseSelectorList(source)
	if err != nil {
		return NodeHandle{}, false, dom.NewException(dom.SyntaxError, err, "invalid selector %q", source)
	}
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, false, err
	}
	node, ok := host.page.document.Resolve(handle.Node)
	if !ok {
		return NodeHandle{}, false, dom.ErrUnknownNode
	}
	if node.Type != dom.ElementNode {
		return NodeHandle{}, false, fmt.Errorf("%w: closest target is not an element", dom.ErrWrongNodeKind)
	}
	matchContext := host.page.selectorMatchContextLocked()
	for candidate := node; candidate != nil; candidate = candidate.Parent {
		if candidate.Type != dom.ElementNode || !css.MatchesAnyWithContext(selectors, candidate, matchContext) {
			continue
		}
		id, found := host.page.document.ID(candidate)
		if !found {
			return NodeHandle{}, false, dom.ErrUnknownNode
		}
		return NodeHandle{Document: host.generation, Node: id}, true, nil
	}
	return NodeHandle{}, false, nil
}

func (page *Page) selectorMatchContextLocked() css.MatchContext {
	resolve := func(id dom.NodeID) *dom.Node {
		if id == dom.InvalidNodeID {
			return nil
		}
		node, _ := page.document.Resolve(id)
		return node
	}
	context := css.MatchContext{
		Hovered:         resolve(page.hoveredElement),
		Active:          resolve(page.pressedElement),
		Focused:         resolve(page.activeElement),
		FocusVisible:    page.focusVisible,
		DefaultLanguage: page.documentLanguage,
		Visited:         page.visitedLinkMatcherLocked(page.document.Root()),
	}
	if page.location != nil && page.location.Fragment != "" {
		if id, ok := page.document.ElementByID(page.location.Fragment); ok {
			context.Target = resolve(id)
		}
	}
	return context
}

func (host *taskHost) CloneNode(handle NodeHandle, deep bool) (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, err
	}
	clone, err := host.page.document.CloneNode(handle.Node, deep)
	if err != nil {
		return NodeHandle{}, err
	}
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: clone}, nil
}

func (host *taskHost) TemplateContent(handle NodeHandle) (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, err
	}
	content, err := host.page.document.TemplateContent(handle.Node)
	if err != nil {
		return NodeHandle{}, err
	}
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: content}, nil
}

func (host *taskHost) AttachShadow(handle NodeHandle, options ShadowRootOptions) (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, err
	}
	root, err := host.page.document.AttachShadow(handle.Node, dom.ShadowRootMode(options.Mode), options.DelegatesFocus)
	if err != nil {
		return NodeHandle{}, err
	}
	host.page.dirty = true
	host.mutated = true
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: root}, nil
}

func (host *taskHost) ElementShadowRoot(handle NodeHandle) (NodeHandle, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, false, err
	}
	root, found, err := host.page.document.ShadowRootForHost(handle.Node, false)
	if err != nil || !found {
		return NodeHandle{}, found, err
	}
	return NodeHandle{Document: host.generation, Node: root}, true, nil
}

func (host *taskHost) ShadowHost(handle NodeHandle) (NodeHandle, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, err
	}
	rootHost, err := host.page.document.ShadowHost(handle.Node)
	if err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: rootHost}, nil
}

func (host *taskHost) SplitText(handle NodeHandle, offset int) (NodeHandle, error) {
	var split dom.NodeID
	err := host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		var err error
		split, err = host.page.document.SplitText(handle.Node, offset)
		return err
	})
	if err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: split}, nil
}

func (host *taskHost) Normalize(handle NodeHandle) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.Normalize(handle.Node)
	})
}

func (host *taskHost) AdoptNode(handle NodeHandle) (NodeHandle, error) {
	var adopted dom.NodeID
	err := host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		var err error
		adopted, err = host.page.document.AdoptNode(handle.Node)
		return err
	})
	if err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: adopted}, nil
}

func (host *taskHost) RangeContents(
	start NodeHandle,
	startOffset int,
	end NodeHandle,
	endOffset int,
	operation dom.RangeContentOperation,
) (NodeHandle, error) {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(start); err != nil {
		return NodeHandle{}, err
	}
	if err := host.validateHandleLocked(end); err != nil {
		return NodeHandle{}, err
	}
	before := host.page.document.Version()
	fragment, err := host.page.document.RangeContents(start.Node, startOffset, end.Node, endOffset, operation)
	if err != nil {
		return NodeHandle{}, err
	}
	if host.page.document.Version() != before {
		host.page.dirty = true
		host.mutated = true
	}
	if err := host.page.nodeLifetimes.sync(host.task); err != nil {
		return NodeHandle{}, err
	}
	return NodeHandle{Document: host.generation, Node: fragment}, nil
}

func (host *taskHost) InnerHTML(handle NodeHandle) (string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", err
	}
	node, ok := host.page.document.Resolve(handle.Node)
	if !ok {
		return "", dom.ErrUnknownNode
	}
	if node.Type != dom.ElementNode {
		return "", fmt.Errorf("%w: innerHTML target is not an element", dom.ErrWrongNodeKind)
	}
	if node.TemplateContent != nil {
		node = node.TemplateContent
	}
	return htmlparser.SerializeChildren(node), nil
}

func (host *taskHost) SetInnerHTML(handle NodeHandle, source string) error {
	host.page.mutex.RLock()
	if err := host.validateHandleLocked(handle); err != nil {
		host.page.mutex.RUnlock()
		return err
	}
	node, ok := host.page.document.Resolve(handle.Node)
	if !ok || node.Type != dom.ElementNode {
		host.page.mutex.RUnlock()
		return fmt.Errorf("%w: innerHTML target is not an element", dom.ErrWrongNodeKind)
	}
	contextName := node.Data
	targetID := handle.Node
	if node.TemplateContent != nil {
		contentID, contentErr := host.page.document.TemplateContent(handle.Node)
		if contentErr != nil {
			host.page.mutex.RUnlock()
			return contentErr
		}
		targetID = contentID
	}
	host.page.mutex.RUnlock()
	fragment, err := htmlparser.ParseFragment(strings.NewReader(source), contextName)
	if err != nil {
		return err
	}
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.ReplaceChildrenFromFragment(targetID, fragment)
	})
}

func (host *taskHost) InsertAdjacentHTML(handle NodeHandle, position, source string) error {
	position = strings.ToLower(strings.TrimSpace(position))
	switch position {
	case "beforebegin", "afterbegin", "beforeend", "afterend":
	default:
		return dom.NewException(dom.SyntaxError, dom.ErrInvalidTree, "invalid insertAdjacentHTML position %q", position)
	}
	host.page.mutex.RLock()
	if err := host.validateHandleLocked(handle); err != nil {
		host.page.mutex.RUnlock()
		return err
	}
	target, ok := host.page.document.Resolve(handle.Node)
	if !ok || target.Type != dom.ElementNode {
		host.page.mutex.RUnlock()
		return fmt.Errorf("%w: insertAdjacentHTML target is not an element", dom.ErrWrongNodeKind)
	}
	contextName := target.Data
	if (position == "beforebegin" || position == "afterend") && target.Parent != nil && target.Parent.Type == dom.ElementNode {
		contextName = target.Parent.Data
	}
	host.page.mutex.RUnlock()
	fragment, err := htmlparser.ParseFragment(strings.NewReader(source), contextName)
	if err != nil {
		return err
	}
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		target, found := host.page.document.Resolve(handle.Node)
		if !found {
			return dom.ErrUnknownNode
		}
		parent := target
		reference := dom.InvalidNodeID
		switch position {
		case "beforebegin":
			if target.Parent == nil {
				return fmt.Errorf("%w: beforebegin target has no parent", dom.ErrInvalidTree)
			}
			parent = target.Parent
			reference = handle.Node
		case "afterbegin":
			if len(target.Children) != 0 {
				var ok bool
				reference, ok = host.page.document.ID(target.Children[0])
				if !ok {
					return dom.ErrUnknownNode
				}
			}
		case "beforeend":
		case "afterend":
			if target.Parent == nil {
				return fmt.Errorf("%w: afterend target has no parent", dom.ErrInvalidTree)
			}
			parent = target.Parent
			index := -1
			for candidateIndex, candidate := range parent.Children {
				if candidate == target {
					index = candidateIndex
					break
				}
			}
			if index >= 0 && index+1 < len(parent.Children) {
				var ok bool
				reference, ok = host.page.document.ID(parent.Children[index+1])
				if !ok {
					return dom.ErrUnknownNode
				}
			}
		default:
			return fmt.Errorf("browser: invalid insertAdjacentHTML position %q", position)
		}
		parentID, found := host.page.document.ID(parent)
		if !found {
			return dom.ErrUnknownNode
		}
		return host.page.document.InsertFragment(parentID, reference, fragment)
	})
}

func (host *taskHost) MutateNodes(receiver NodeHandle, operation dom.MutationOperation, nodes []NodeHandle) error {
	return host.mutateNodeSlice(receiver, nodes, func() error {
		ids := make([]dom.NodeID, len(nodes))
		for index, node := range nodes {
			ids[index] = node.Node
		}
		return host.page.document.Mutate(receiver.Node, operation, ids)
	})
}

func (host *taskHost) FormValue(handle NodeHandle) (string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", err
	}
	return host.page.document.FormValue(handle.Node)
}

func (host *taskHost) SetFormValue(handle NodeHandle, value string) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetFormValue(handle.Node, value)
	})
}

func (host *taskHost) FormSelection(handle NodeHandle) (int, int, string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return 0, 0, "none", err
	}
	return host.page.document.FormSelection(handle.Node)
}

func (host *taskHost) SetFormSelection(handle NodeHandle, start, end int, direction string) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetFormSelection(handle.Node, start, end, direction)
	})
}

func (host *taskHost) ReplaceFormSelection(handle NodeHandle, data, inputType string) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.ReplaceFormSelection(handle.Node, data, inputType)
	})
}

func (host *taskHost) ReplaceContentEditableSelection(handle NodeHandle, data, inputType string) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		_, err := host.page.document.ReplaceContentEditableSelection(handle.Node, data, inputType)
		return err
	})
}

func (host *taskHost) DocumentSelection() (DocumentSelection, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed {
		return DocumentSelection{}, false, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return DocumentSelection{}, false, ErrStaleNodeHandle
	}
	sel, ok := host.page.document.Selection()
	if !ok {
		return DocumentSelection{}, false, nil
	}
	return DocumentSelection{
		AnchorNode:   NodeHandle{Document: host.generation, Node: sel.AnchorNode},
		AnchorOffset: sel.AnchorOffset,
		FocusNode:    NodeHandle{Document: host.generation, Node: sel.FocusNode},
		FocusOffset:  sel.FocusOffset,
	}, true, nil
}

func (host *taskHost) SetDocumentSelection(sel DocumentSelection) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(sel.AnchorNode); err != nil {
		return err
	}
	if err := host.validateHandleLocked(sel.FocusNode); err != nil {
		return err
	}
	host.page.document.SetSelection(dom.DocumentSelection{
		AnchorNode:   sel.AnchorNode.Node,
		AnchorOffset: sel.AnchorOffset,
		FocusNode:    sel.FocusNode.Node,
		FocusOffset:  sel.FocusOffset,
	})
	return nil
}

func (host *taskHost) ClearDocumentSelection() error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if host.page.closed {
		return ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return ErrStaleNodeHandle
	}
	host.page.document.ClearSelection()
	return nil
}

func (host *taskHost) focusContentEditableAt(handle NodeHandle, x, y float64) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return nil
	}
	node, ok := host.page.document.Resolve(handle.Node)
	if !ok || dom.IsInert(node) {
		return nil
	}
	editableHost := dom.ContentEditableHost(node)
	if editableHost == nil {
		return nil
	}
	hostID, ok := host.page.document.ID(editableHost)
	if !ok {
		return nil
	}
	snapshot, err := host.page.document.Snapshot(hostID)
	if err != nil || !snapshot.Connected {
		return nil
	}
	if host.page.activeElement != hostID || host.page.focusVisible {
		host.page.activeElement = hostID
		host.page.focusVisible = false
		host.page.invalidateStyleLocked()
		host.styleChanged = true
	}
	if !host.page.placeCaretAtPointLocked(editableHost, x, y) {
		host.page.document.CollapseSelectionToEnd(hostID)
	}
	return nil
}

func (host *taskHost) handleCaretNavigationKey(event InputEvent) error {
	if event.CtrlKey || event.MetaKey || event.AltKey {
		return nil
	}
	var dir string
	switch event.Key {
	case "ArrowLeft":
		dir = "left"
	case "ArrowRight":
		dir = "right"
	case "Home":
		dir = "home"
	case "End":
		dir = "end"
	default:
		return nil
	}
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(event.Target); err != nil {
		return nil
	}
	node, ok := host.page.document.Resolve(event.Target.Node)
	if !ok {
		return nil
	}
	if editableHost := dom.ContentEditableHost(node); editableHost != nil {
		if hostID, ok := host.page.document.ID(editableHost); ok {
			host.page.document.MoveContentEditableCaret(hostID, dir)
		}
		return nil
	}
	if value, err := host.page.document.FormValue(event.Target.Node); err == nil {
		start, end, _, selErr := host.page.document.FormSelection(event.Target.Node)
		if selErr != nil {
			return nil
		}
		length := len(utf16Encode(value))
		next := end
		switch dir {
		case "left":
			if start != end {
				next = min(start, end)
			} else if next > 0 {
				next--
			}
		case "right":
			if start != end {
				next = max(start, end)
			} else if next < length {
				next++
			}
		case "home":
			next = 0
		case "end":
			next = length
		}
		_ = host.page.document.SetFormSelection(event.Target.Node, next, next, "none")
	}
	return nil
}

func (host *taskHost) FormChecked(handle NodeHandle) (bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return false, err
	}
	return host.page.document.FormChecked(handle.Node)
}

func (host *taskHost) SetFormChecked(handle NodeHandle, checked bool) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetFormChecked(handle.Node, checked)
	})
}

func (host *taskHost) FormIndeterminate(handle NodeHandle) (bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return false, err
	}
	return host.page.document.FormIndeterminate(handle.Node)
}

func (host *taskHost) SetFormIndeterminate(handle NodeHandle, indeterminate bool) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetFormIndeterminate(handle.Node, indeterminate)
	})
}

func (host *taskHost) FormSelected(handle NodeHandle) (bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return false, err
	}
	return host.page.document.FormSelected(handle.Node)
}

func (host *taskHost) SetFormSelected(handle NodeHandle, selected bool) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetFormSelected(handle.Node, selected)
	})
}

func (host *taskHost) FormSelectedIndex(handle NodeHandle) (int, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return -1, err
	}
	return host.page.document.FormSelectedIndex(handle.Node)
}

func (host *taskHost) SetFormSelectedIndex(handle NodeHandle, selectedIndex int) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetFormSelectedIndex(handle.Node, selectedIndex)
	})
}

func (host *taskHost) FormControlNodes(handle NodeHandle, kind dom.FormCollectionKind) ([]NodeHandle, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return nil, err
	}
	ids, err := host.page.document.FormControlNodes(handle.Node, kind)
	if err != nil {
		return nil, err
	}
	result := make([]NodeHandle, len(ids))
	for index, id := range ids {
		result[index] = NodeHandle{Document: host.generation, Node: id}
	}
	return result, nil
}

func (host *taskHost) FormOwner(handle NodeHandle) (NodeHandle, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return NodeHandle{}, false, err
	}
	id, found, err := host.page.document.FormOwner(handle.Node)
	if err != nil || !found {
		return NodeHandle{}, false, err
	}
	return NodeHandle{Document: host.generation, Node: id}, true, nil
}

func (host *taskHost) ResetForm(handle NodeHandle) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.ResetForm(handle.Node)
	})
}

func (host *taskHost) FormValidity(handle NodeHandle) (bool, []NodeHandle, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return false, nil, err
	}
	valid, invalid, err := host.page.document.FormValidity(handle.Node)
	if err != nil {
		return false, nil, err
	}
	handles := make([]NodeHandle, len(invalid))
	for index, node := range invalid {
		handles[index] = NodeHandle{Document: host.generation, Node: node}
	}
	return valid, handles, nil
}

func (host *taskHost) MarkFormUserValidityForSubmission(handle NodeHandle) error {
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.MarkFormUserValidityForSubmission(handle.Node)
	})
}

func (host *taskHost) setControlUserValidity(handle NodeHandle) error {
	err := host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.SetFormUserValidity(handle.Node, true)
	})
	if errors.Is(err, dom.ErrWrongNodeKind) {
		return nil
	}
	return err
}

func (host *taskHost) commitPendingUserValidity(handle NodeHandle) error {
	err := host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		return host.page.document.CommitFormUserInteraction(handle.Node)
	})
	if errors.Is(err, dom.ErrWrongNodeKind) {
		return nil
	}
	return err
}

func (host *taskHost) commitCheckableUserValidity(handle NodeHandle) error {
	host.page.mutex.RLock()
	if err := host.validateHandleLocked(handle); err != nil {
		host.page.mutex.RUnlock()
		return err
	}
	node, ok := host.page.document.Resolve(handle.Node)
	checkable := ok && node.Type == dom.ElementNode && node.NamespaceURI == dom.HTMLNamespace && node.Data == "input"
	if checkable {
		inputType, _, _ := host.page.document.GetAttribute(handle.Node, "type")
		checkable = strings.EqualFold(inputType, "checkbox") || strings.EqualFold(inputType, "radio")
	}
	host.page.mutex.RUnlock()
	if !checkable {
		return nil
	}
	return host.setControlUserValidity(handle)
}

func (host *taskHost) FormData(form, submitter NodeHandle) ([]dom.FormEntry, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(form); err != nil {
		return nil, err
	}
	submitterID := dom.InvalidNodeID
	if submitter.Node != dom.InvalidNodeID {
		if err := host.validateHandleLocked(submitter); err != nil {
			return nil, err
		}
		submitterID = submitter.Node
	}
	return host.page.document.FormData(form.Node, submitterID)
}

func (host *taskHost) SubmitForm(form, submitter NodeHandle) error {
	return host.page.requestSubmitFromTask(host.task, form, submitter, false, false)
}

func (host *taskHost) MutationSequence() (uint64, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed || host.page.documentGeneration != host.generation {
		return 0, ErrPageClosed
	}
	return host.page.document.MutationSequence(), nil
}

func (host *taskHost) MutationRecordsSince(sequence uint64) ([]dom.MutationRecord, uint64, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed || host.page.documentGeneration != host.generation {
		return nil, sequence, ErrPageClosed
	}
	return host.page.document.MutationRecordsSince(sequence)
}

func (host *taskHost) Focus(handle NodeHandle) error {
	return host.focus(handle, true)
}

func (host *taskHost) focus(handle NodeHandle, visible bool) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return err
	}
	snapshot, err := host.page.document.Snapshot(handle.Node)
	if err != nil {
		return err
	}
	if snapshot.Type != dom.ElementNode {
		return fmt.Errorf("%w: focus target is not an element", dom.ErrWrongNodeKind)
	}
	node, _ := host.page.document.Resolve(handle.Node)
	if dom.IsInert(node) {
		return nil
	}
	if host.page.computedStyle.snapshot != nil &&
		host.page.computedStyle.document == host.page.documentGeneration &&
		host.page.computedStyle.documentVersion == host.page.document.Version() {
		if style, ok := host.page.computedStyle.snapshot.LookupID(handle.Node); ok &&
			(style.Display() == computed.DisplayNone || style.Visibility() != computed.VisibilityVisible) {
			return nil
		}
	}
	targetID := handle.Node
	focusable := false
	switch node.Data {
	case "input", "select", "textarea", "button":
		focusable = true
	case "a":
		_, focusable, _ = host.page.document.GetAttribute(handle.Node, "href")
	default:
		_, focusable, _ = host.page.document.GetAttribute(handle.Node, "tabindex")
	}
	isEditable := false
	if !focusable && dom.IsContentEditable(node) {
		if editableHost := dom.ContentEditableHost(node); editableHost != nil {
			if hostID, ok := host.page.document.ID(editableHost); ok {
				targetID = hostID
				focusable = true
				isEditable = true
			}
		}
	} else if dom.IsContentEditable(node) {
		isEditable = true
	}
	if snapshot.Connected && focusable && (host.page.activeElement != targetID || host.page.focusVisible != visible) {
		host.page.activeElement = targetID
		host.page.focusVisible = visible
		host.page.invalidateStyleLocked()
		host.styleChanged = true
	}
	if snapshot.Connected && isEditable {
		if _, hasSel := host.page.document.Selection(); !hasSel {
			host.page.document.CollapseSelectionToEnd(targetID)
		}
	}
	return nil
}

func (host *taskHost) Blur(handle NodeHandle) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return err
	}
	if host.page.activeElement == handle.Node {
		host.page.activeElement = dom.InvalidNodeID
		host.page.focusVisible = false
		host.page.invalidateStyleLocked()
		host.styleChanged = true
	}
	return nil
}

func (host *taskHost) ActiveElement() (NodeHandle, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if host.page.closed {
		return NodeHandle{}, false, ErrPageClosed
	}
	if host.page.documentGeneration != host.generation {
		return NodeHandle{}, false, ErrStaleNodeHandle
	}
	active := host.page.activeElement
	if active != dom.InvalidNodeID {
		snapshot, err := host.page.document.Snapshot(active)
		if err == nil && snapshot.Connected {
			return NodeHandle{Document: host.generation, Node: active}, true, nil
		}
	}
	body, found, err := host.page.document.RelatedNode(host.page.document.RootID(), dom.DocumentBody)
	if err != nil || !found {
		return NodeHandle{}, false, err
	}
	return NodeHandle{Document: host.generation, Node: body}, true, nil
}

func (host *taskHost) StyleCSSText(handle NodeHandle) (string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", err
	}
	source, _, err := host.page.document.GetAttribute(handle.Node, "style")
	if err != nil {
		return "", err
	}
	return css.SerializeDeclarationList(css.ParseDeclarationList(source)), nil
}

func (host *taskHost) SetStyleCSSText(handle NodeHandle, source string) error {
	normalized := css.SerializeDeclarationList(css.ParseDeclarationList(source))
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		if normalized == "" {
			return host.page.document.RemoveAttribute(handle.Node, "style")
		}
		return host.page.document.SetAttribute(handle.Node, "style", normalized)
	})
}

func (host *taskHost) StyleProperty(handle NodeHandle, property string) (string, string, bool, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", "", false, err
	}
	source, _, err := host.page.document.GetAttribute(handle.Node, "style")
	if err != nil {
		return "", "", false, err
	}
	value, important, found := css.DeclarationValue(css.ParseDeclarationList(source), property)
	priority := ""
	if important {
		priority = "important"
	}
	return value, priority, found, nil
}

func (host *taskHost) SetStyleProperty(handle NodeHandle, property, value, priority string) error {
	if strings.TrimSpace(value) == "" {
		_, err := host.RemoveStyleProperty(handle, property)
		return err
	}
	priority = strings.TrimSpace(priority)
	if priority != "" && !strings.EqualFold(priority, "important") {
		return nil
	}
	return host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		source, _, err := host.page.document.GetAttribute(handle.Node, "style")
		if err != nil {
			return err
		}
		declarations := css.ParseDeclarationList(source)
		updated, changed := css.SetDeclaration(declarations, property, value, priority != "")
		if !changed {
			return nil
		}
		return host.setInlineStyleLocked(handle.Node, updated)
	})
}

func (host *taskHost) RemoveStyleProperty(handle NodeHandle, property string) (string, error) {
	previous := ""
	err := host.mutateNodes(handle, NodeHandle{}, NodeHandle{}, func() error {
		source, _, err := host.page.document.GetAttribute(handle.Node, "style")
		if err != nil {
			return err
		}
		updated, value, changed := css.RemoveDeclaration(css.ParseDeclarationList(source), property)
		previous = value
		if !changed {
			return nil
		}
		return host.setInlineStyleLocked(handle.Node, updated)
	})
	return previous, err
}

func (host *taskHost) StylePropertyNames(handle NodeHandle) ([]string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return nil, err
	}
	source, _, err := host.page.document.GetAttribute(handle.Node, "style")
	if err != nil {
		return nil, err
	}
	return css.DeclarationPropertyNames(css.ParseDeclarationList(source)), nil
}

func (host *taskHost) ComputedStyleProperty(handle NodeHandle, pseudo, property string) (string, bool, error) {
	if pseudo != "" {
		pseudoElement, supported := css.ParsePseudoElement(pseudo)
		if supported {
			value, found, err := host.page.ComputedPseudoStyleProperty(handle, pseudoElement, property)
			if errors.Is(err, ErrComputedStyleUnavailable) {
				return "", false, nil
			}
			return value, found, err
		}
		_, err := host.page.ComputedStyle(handle)
		if err != nil {
			if errors.Is(err, ErrComputedStyleUnavailable) {
				return "", false, nil
			}
			return "", false, err
		}
		return "", false, nil
	}
	value, found, err := host.page.ComputedStyleProperty(handle, property)
	if errors.Is(err, ErrComputedStyleUnavailable) {
		return "", false, nil
	}
	return value, found, err
}

func (host *taskHost) ComputedStylePropertyNames(handle NodeHandle, pseudo string) ([]string, error) {
	var computedStyle computed.ComputedStyle
	var err error
	if pseudoElement, supported := css.ParsePseudoElement(pseudo); pseudo != "" && supported {
		computedStyle, err = host.page.ComputedPseudoStyle(handle, pseudoElement)
	} else {
		computedStyle, err = host.page.ComputedStyle(handle)
	}
	if err != nil {
		if errors.Is(err, ErrComputedStyleUnavailable) {
			return []string{}, nil
		}
		return nil, err
	}
	if pseudo != "" {
		if _, supported := css.ParsePseudoElement(pseudo); supported {
			return computed.ComputedPropertyNames(computedStyle), nil
		}
		return []string{}, nil
	}
	return computed.ComputedPropertyNames(computedStyle), nil
}

func (host *taskHost) ElementGeometry(handle NodeHandle) (DOMElementGeometry, error) {
	return host.page.ElementGeometry(handle)
}

func (host *taskHost) ViewportGeometry() (DOMViewportGeometry, error) {
	return host.page.ViewportGeometry()
}

func (host *taskHost) ScrollElement(handle NodeHandle, x, y float64) (bool, error) {
	changed, err := host.page.ScrollElement(handle, x, y)
	if changed {
		host.markScrolled(handle)
	}
	return changed, err
}

func (host *taskHost) ScrollViewport(x, y float64) (bool, error) {
	changed, err := host.page.ScrollViewport(x, y)
	if changed {
		host.markScrolled(host.rootScrollTarget())
	}
	return changed, err
}

func (host *taskHost) ScrollIntoView(handle NodeHandle, options ScrollIntoViewOptions) (bool, error) {
	changed, err := host.page.ScrollIntoView(handle, options)
	if changed {
		// The root remains the compatibility target for scrollIntoView. Direct
		// element scrolling records the element itself below; ancestor-specific
		// delivery can be expanded when scrollIntoView options land.
		host.markScrolled(host.rootScrollTarget())
	}
	return changed, err
}

func (host *taskHost) markScrolled(target NodeHandle) {
	if target.Node == dom.InvalidNodeID {
		return
	}
	host.scrolled = true
	if host.scrollTargets == nil {
		host.scrollTargets = make(map[NodeHandle]struct{})
	}
	host.scrollTargets[target] = struct{}{}
}

func (host *taskHost) rootScrollTarget() NodeHandle {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	root, found, _ := host.page.document.RelatedNode(host.page.document.RootID(), dom.DocumentElement)
	if !found {
		return NodeHandle{}
	}
	return NodeHandle{Document: host.generation, Node: root}
}

func (host *taskHost) setInlineStyleLocked(node dom.NodeID, declarations []css.Declaration) error {
	serialized := css.SerializeDeclarationList(declarations)
	if serialized == "" {
		return host.page.document.RemoveAttribute(node, "style")
	}
	return host.page.document.SetAttribute(node, "style", serialized)
}

func browserNodeRelation(relation NodeRelation) (dom.NodeRelation, bool) {
	switch relation {
	case RelationParentNode:
		return dom.ParentNode, true
	case RelationParentElement:
		return dom.ParentElement, true
	case RelationFirstChild:
		return dom.FirstChild, true
	case RelationLastChild:
		return dom.LastChild, true
	case RelationPreviousSibling:
		return dom.PreviousSibling, true
	case RelationNextSibling:
		return dom.NextSibling, true
	case RelationFirstElementChild:
		return dom.FirstElementChild, true
	case RelationLastElementChild:
		return dom.LastElementChild, true
	case RelationPreviousElementSibling:
		return dom.PreviousElementSibling, true
	case RelationNextElementSibling:
		return dom.NextElementSibling, true
	case RelationDocumentElement:
		return dom.DocumentElement, true
	case RelationDocumentHead:
		return dom.DocumentHead, true
	case RelationDocumentBody:
		return dom.DocumentBody, true
	default:
		return 0, false
	}
}

func (host *taskHost) mutateNodes(first, second, third NodeHandle, mutation func() error) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	for _, handle := range []NodeHandle{first, second, third} {
		if handle.Node == dom.InvalidNodeID {
			continue
		}
		if err := host.validateHandleLocked(handle); err != nil {
			return err
		}
	}
	before := host.page.document.Version()
	if err := mutation(); err != nil {
		return err
	}
	if host.page.document.Version() != before {
		host.page.dirty = true
		host.mutated = true
		if err := host.page.nodeLifetimes.sync(host.task); err != nil {
			return err
		}
	}
	return nil
}

func (host *taskHost) mutateNodeSlice(receiver NodeHandle, nodes []NodeHandle, mutation func() error) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(receiver); err != nil {
		return err
	}
	for _, handle := range nodes {
		if err := host.validateHandleLocked(handle); err != nil {
			return err
		}
	}
	before := host.page.document.Version()
	if err := mutation(); err != nil {
		return err
	}
	if host.page.document.Version() != before {
		host.page.dirty = true
		host.mutated = true
		if err := host.page.nodeLifetimes.sync(host.task); err != nil {
			return err
		}
	}
	return nil
}

func (host *taskHost) Text(handle NodeHandle) (string, error) {
	host.page.mutex.RLock()
	defer host.page.mutex.RUnlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return "", err
	}
	return host.page.document.Text(handle.Node)
}

func (host *taskHost) SetText(handle NodeHandle, data string) error {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	if err := host.validateHandleLocked(handle); err != nil {
		return err
	}
	before := host.page.document.Version()
	if err := host.page.document.SetText(handle.Node, data); err != nil {
		return err
	}
	if host.page.document.Version() != before {
		host.page.dirty = true
		host.mutated = true
	}
	return nil
}

func (host *taskHost) QueueCallback(callback ValueHandle) error {
	record, err := host.task.NewHostObject(memory.HostObject{
		Class:    browserCallbackHostClass,
		Scope:    uint64(host.generation),
		Identity: uint64(callback),
	})
	if err != nil {
		return err
	}
	_, err = host.task.Copy(host.page.Realm, func(next *browserruntime.TaskContext) error {
		return host.page.invokeAsyncScript(next, browserCallbackHostClass, host.generation, uint64(callback), callback, host.autoRender)
	}, record)
	if err == nil {
		host.followupQueued = true
	}
	return err
}

func (host *taskHost) QueueMicrotask(callback ValueHandle) error {
	record, err := host.task.NewHostObject(memory.HostObject{
		Class:    browserCallbackHostClass,
		Scope:    uint64(host.generation),
		Identity: uint64(callback),
	})
	if err != nil {
		return err
	}
	_, err = host.task.QueueMicrotaskCopy(func(next *browserruntime.TaskContext) error {
		return host.page.invokeAsyncScript(next, browserCallbackHostClass, host.generation, uint64(callback), callback, host.autoRender)
	}, record)
	if err == nil {
		host.followupQueued = true
	}
	return err
}

func (host *taskHost) SetTimeout(callback ValueHandle, delay time.Duration) (TimerID, error) {
	return host.page.setTimeoutFromTask(host.task, callback, delay)
}

func (host *taskHost) ClearTimeout(timer TimerID) error {
	return host.page.clearTimeout(timer)
}

func (host *taskHost) RequestAnimationFrame(callback ValueHandle) (AnimationFrameID, error) {
	id, err := host.page.requestAnimationFrameFromTask(host.task, callback)
	if err == nil {
		host.animationRequested = true
	}
	return id, err
}

func (host *taskHost) CancelAnimationFrame(frame AnimationFrameID) error {
	return host.page.cancelAnimationFrame(frame)
}

func (host *taskHost) PerformanceNow() float64 {
	host.page.mutex.Lock()
	defer host.page.mutex.Unlock()
	return host.page.performanceNowLocked()
}

func (host *taskHost) RetainNodeWrapper(handle NodeHandle) error {
	return host.page.RetainNodeWrapper(handle)
}

func (host *taskHost) ReleaseNodeWrappers(handles []NodeHandle) error {
	return host.page.ReleaseNodeWrappers(handles)
}

func (host *taskHost) NodeFacadeRef(handle NodeHandle) (memory.Ref, error) {
	return host.page.NodeFacadeRef(handle)
}

func (host *taskHost) RetainNodeEventTarget(handle NodeHandle) error {
	if handle.Document == host.generation && handle.Node == dom.InvalidNodeID {
		return nil
	}
	return host.page.RetainNodeEventTarget(handle)
}

func (host *taskHost) ReleaseNodeEventTarget(handle NodeHandle) error {
	if handle.Document == host.generation && handle.Node == dom.InvalidNodeID {
		return nil
	}
	return host.page.ReleaseNodeEventTarget(handle)
}

func (host *taskHost) RetainNodeObserverTarget(handle NodeHandle) error {
	return host.page.RetainNodeObserverTarget(handle)
}

func (host *taskHost) ReleaseNodeObserverTarget(handle NodeHandle) error {
	return host.page.ReleaseNodeObserverTarget(handle)
}

func (page *Page) queueScrollEventsFromTask(context *browserruntime.TaskContext, targets map[NodeHandle]struct{}) error {
	page.mutex.RLock()
	generation := page.documentGeneration
	page.mutex.RUnlock()
	if len(targets) == 0 {
		return nil
	}
	ordered := make([]NodeHandle, 0, len(targets))
	for target := range targets {
		if target.Document == generation {
			ordered = append(ordered, target)
		}
	}
	slices.SortFunc(ordered, func(left, right NodeHandle) int {
		return cmp.Compare(left.Node, right.Node)
	})
	invalidation, err := context.NewObject()
	if err != nil {
		return err
	}
	_, err = context.QueueTask(func(next *browserruntime.TaskContext) error {
		page.mutex.RLock()
		if page.closed || page.documentGeneration != generation {
			page.mutex.RUnlock()
			return nil
		}
		script := page.script
		page.mutex.RUnlock()
		if script == nil {
			return nil
		}
		eventHost := beginTaskHost(&taskHost{page: page, task: next, generation: generation, autoRender: true})
		var dispatchErr error
		for _, target := range ordered {
			_, eventErr := script.DispatchEvent(eventHost, InputEvent{Type: InputScroll, Target: target})
			dispatchErr = errors.Join(dispatchErr, eventErr)
		}
		microtaskErr := script.DrainMicrotasks(eventHost)
		return errors.Join(dispatchErr, microtaskErr, eventHost.finish())
	}, invalidation)
	return err
}

func (host *taskHost) finish() error {
	host.releaseMutationJournal()
	var err error
	if host.mutated {
		if syncErr := host.page.syncAndLoadDynamicScripts(); syncErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: synchronize dynamic scripts: %w", syncErr))
		}
		if syncErr := host.page.syncAndLoadStylesheets(); syncErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: synchronize dynamic stylesheets: %w", syncErr))
		}
		if syncErr := host.page.syncAndLoadImages(); syncErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: synchronize dynamic images: %w", syncErr))
		}
		if syncErr := host.page.syncChildFrames(); syncErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: synchronize child frames: %w", syncErr))
		}
	}
	shouldRender := host.mutated || host.scrolled || host.resized || host.styleChanged || host.canvasChanged
	if host.followupQueued && host.styleChanged && !host.mutated && !host.scrolled && !host.resized && !host.canvasChanged {
		shouldRender = false
	}
	// Publish a pure scroll offset before dispatching the ordered scroll event.
	// Native browsers can move an already-painted scrolling layer while the
	// main thread runs listeners; queuing this render first gives the
	// single-threaded host the same responsive boundary. Listener mutations
	// still queue and publish their own later render through eventHost.finish.
	renderQueued := false
	pureScroll := host.scrolled && !host.mutated && !host.resized && !host.styleChanged && !host.canvasChanged
	if host.autoRender && pureScroll && shouldRender {
		if queueErr := host.page.queueScrollRenderFromTask(host.task); queueErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: queue scroll render: %w", queueErr))
		} else {
			renderQueued = true
		}
	}
	if host.scrolled {
		if queueErr := host.page.queueScrollEventsFromTask(host.task, host.scrollTargets); queueErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: queue scroll events: %w", queueErr))
		}
	}
	if host.animationRequested {
		if queueErr := host.page.queueAnimationFrameFromTask(); queueErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: queue animation frame: %w", queueErr))
		}
	}
	if !host.autoRender {
		return err
	}
	if shouldRender && !renderQueued {
		if queueErr := host.page.queueRenderFromTask(host.task); queueErr != nil {
			err = errors.Join(err, fmt.Errorf("browser: queue render: %w", queueErr))
		}
	}
	return err
}

func (host *taskHost) validateHandleLocked(handle NodeHandle) error {
	if host.page.closed {
		return ErrPageClosed
	}
	if handle.Document == 0 || handle.Node == dom.InvalidNodeID ||
		host.page.documentGeneration != handle.Document {
		return ErrStaleNodeHandle
	}
	_, ok := host.page.document.Resolve(handle.Node)
	if !ok {
		return dom.ErrUnknownNode
	}
	return nil
}

var ErrScriptDisabled = errors.New("browser: scripting is disabled for page")
