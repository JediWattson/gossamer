package browser

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JediWattson/gossamer/internal/dom"
	"github.com/JediWattson/gossamer/internal/render"
	"github.com/JediWattson/gossamer/internal/resource"
	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
	computed "github.com/JediWattson/gossamer/internal/style"
)

// Page is the owner that ties one Realm to its stable-identity Document,
// current URL, render resources, invalidation state, and current Frame.
type Page struct {
	ID    PageID
	Realm *browserruntime.Realm

	browser *Browser
	script  JSRealm

	mutex               sync.RWMutex
	document            *dom.Document
	nodeLifetimes       *nodeLifetimeState
	documentGeneration  DocumentGeneration
	documentLanguage    string
	parent              *Page
	frameOwner          NodeHandle
	children            map[dom.NodeID]*Page
	childFrameSources   map[dom.NodeID]string
	childFrameCancels   map[dom.NodeID]context.CancelFunc
	location            *url.URL
	readyState          string
	formLoader          DocumentLoader
	navigationLoader    DocumentLoader
	sessionStorage      map[string]map[string]string
	history             []HistoryEntry
	historyIndex        int
	historyDocument     uint64
	nextHistoryDocument uint64
	backForwardCache    map[uint64]*cachedDocumentState
	backForwardOrder    []uint64
	resources           pageResources
	resourceFetcher     resource.Fetcher
	startedScripts      map[dom.NodeID]struct{}
	documentContext     context.Context
	documentCancel      context.CancelFunc
	viewport            render.Viewport
	deviceScaleFactor   float64
	scrollX             float64
	scrollY             float64
	elementScroll       map[dom.NodeID]scrollOffset
	timeOrigin          time.Time
	lastFrameTime       float64
	nextAnimationFrame  AnimationFrameID
	animationFrames     map[AnimationFrameID]*pageAnimationFrame
	frame               *render.Frame
	frameTransforms     map[*dom.Node]render.VisualTransform
	frameGeneration     DocumentGeneration
	scrollPresentation  uint64
	paint               paintState
	computedStyle       computedStyleState
	styleRevision       uint64
	layout              layoutState
	layoutRevision      uint64
	dirty               bool
	renderedVersion     uint64
	activeElement       dom.NodeID
	hoveredElement      dom.NodeID
	pressedElement      dom.NodeID
	focusVisible        bool
	nextNavigation      NavigationID
	navigation          navigationRecord
	nextTimer           TimerID
	timers              map[TimerID]*pageTimer
	nextWebSocket       WebSocketID
	webSockets          map[WebSocketID]*pageWebSocket
	webSocketDialer     WebSocketDialer
	closed              bool
}

// computedStyleState records the browser-owned inputs that make one immutable
// style snapshot current. Document generations remain a browser concern; the
// style package deliberately owns neither navigation nor invalidation state.
type computedStyleState struct {
	snapshot         *computed.Snapshot
	document         DocumentGeneration
	documentVersion  uint64
	styleRevision    uint64
	mutationSequence uint64
	incremental      bool
}

// layoutState records the browser inputs that make one immutable layout
// snapshot current. Layout has its own revision because decoded image arrivals
// can change used geometry without changing computed style.
type layoutState struct {
	snapshot         *render.LayoutSnapshot
	document         DocumentGeneration
	documentVersion  uint64
	styleRevision    uint64
	layoutRevision   uint64
	mutationSequence uint64
	incremental      bool
}

// paintState retains the document-space display list independently of live
// root and element scroll offsets. A scroll-only render can project this base
// frame without rebuilding paint commands from the unchanged DOM and layout.
type paintState struct {
	frame           *render.Frame
	document        DocumentGeneration
	documentVersion uint64
	styleRevision   uint64
	layoutRevision  uint64
	incremental     bool
}

func newPage(
	browser *Browser,
	id PageID,
	realm *browserruntime.Realm,
	script JSRealm,
	document *dom.Document,
	generation DocumentGeneration,
	location *url.URL,
) (*Page, error) {
	lifetimes, err := newNodeLifetimeState(realm, document, generation)
	if err != nil {
		return nil, err
	}
	documentContext, documentCancel := context.WithCancel(context.Background())
	page := &Page{
		ID:                 id,
		Realm:              realm,
		browser:            browser,
		script:             script,
		document:           document,
		nodeLifetimes:      lifetimes,
		documentGeneration: generation,
		children:           make(map[dom.NodeID]*Page),
		childFrameSources:  make(map[dom.NodeID]string),
		childFrameCancels:  make(map[dom.NodeID]context.CancelFunc),
		location:           cloneURL(location),
		readyState:         "complete",
		resources:          newPageResources(),
		startedScripts:     documentScriptNodes(document),
		documentContext:    documentContext,
		documentCancel:     documentCancel,
		viewport:           render.DefaultViewport,
		deviceScaleFactor:  1,
		elementScroll:      make(map[dom.NodeID]scrollOffset),
		timeOrigin:         time.Now(),
		animationFrames:    make(map[AnimationFrameID]*pageAnimationFrame),
		styleRevision:      1,
		layoutRevision:     1,
		timers:             make(map[TimerID]*pageTimer),
		webSockets:         make(map[WebSocketID]*pageWebSocket),
		dirty:              true,
		historyIndex:       -1,
		backForwardCache:   make(map[uint64]*cachedDocumentState),
		sessionStorage:     make(map[string]map[string]string),
	}
	if location != nil {
		page.nextHistoryDocument = 1
		page.historyDocument = 1
		page.history = append(page.history, HistoryEntry{
			URL: cloneURL(location), StateJSON: "null", DocumentSequence: 1,
			DocumentGeneration: generation,
		})
		page.historyIndex = 0
	}
	return page, nil
}

func (page *Page) Document() *dom.Document {
	if page == nil {
		return nil
	}
	page.mutex.RLock()
	document := page.document
	page.mutex.RUnlock()
	return document
}

func (page *Page) URL() *url.URL {
	if page == nil {
		return nil
	}
	page.mutex.RLock()
	location := cloneURL(page.location)
	page.mutex.RUnlock()
	return location
}

func (page *Page) SetResources(resources render.Resources) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	stable, err := pageResourcesFromRenderer(page.document, resources)
	if err != nil {
		return err
	}
	page.resources = stable
	page.invalidateStyleLocked()
	return nil
}

func (page *Page) SetViewport(viewport render.Viewport) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return fmt.Errorf("browser: invalid viewport %dx%d", viewport.Width, viewport.Height)
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	page.setViewportLocked(viewport)
	return nil
}

func (page *Page) setViewportLocked(viewport render.Viewport) bool {
	if page.viewport != viewport {
		page.viewport = viewport
		page.invalidateStyleLocked()
		return true
	}
	return false
}

// SetDeviceScaleFactor records the ratio between CSS pixels and presentation
// pixels without changing layout geometry. The window compositor consumes the
// value when rasterizing; script observes it as window.devicePixelRatio.
func (page *Page) SetDeviceScaleFactor(scale float64) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 || scale > 8 {
		return fmt.Errorf("browser: invalid device scale factor %g", scale)
	}
	page.mutex.Lock()
	if page.closed {
		page.mutex.Unlock()
		return ErrPageClosed
	}
	changed := page.deviceScaleFactor != scale
	page.deviceScaleFactor = scale
	hasResponsiveImages := changed && documentHasResponsiveImages(page.document.Root())
	page.mutex.Unlock()
	if hasResponsiveImages {
		return page.syncAndLoadImages()
	}
	return nil
}

func documentHasResponsiveImages(node *dom.Node) bool {
	if node == nil {
		return false
	}
	if node.Type == dom.ElementNode && strings.EqualFold(node.Data, "img") {
		if srcset, ok := nodeAttribute(node, "srcset"); ok && strings.TrimSpace(srcset) != "" {
			return true
		}
	}
	for _, child := range node.Children {
		if documentHasResponsiveImages(child) {
			return true
		}
	}
	if node.ShadowRoot != nil && documentHasResponsiveImages(node.ShadowRoot) {
		return true
	}
	return false
}

func (page *Page) DeviceScaleFactor() float64 {
	if page == nil {
		return 1
	}
	page.mutex.RLock()
	scale := page.deviceScaleFactor
	page.mutex.RUnlock()
	if scale <= 0 {
		return 1
	}
	return scale
}

func (page *Page) Frame() *render.Frame {
	if page == nil {
		return nil
	}
	page.mutex.RLock()
	frame := page.frame
	page.mutex.RUnlock()
	return frame
}

// ScrollPresentationRevision advances only when a pure-scroll render has
// published pixels ahead of its ordered scroll event. Window sessions use it
// to yield at that explicit compositor boundary without exposing intermediate
// frames from unrelated mutation, navigation, or animation tasks.
func (page *Page) ScrollPresentationRevision() uint64 {
	if page == nil {
		return 0
	}
	page.mutex.RLock()
	revision := page.scrollPresentation
	page.mutex.RUnlock()
	return revision
}

func (page *Page) Dirty() bool {
	if page == nil {
		return false
	}
	page.mutex.RLock()
	dirty := page.dirty || page.renderedVersion != page.document.Version()
	page.mutex.RUnlock()
	return dirty
}

// NodeFacadeRef returns the canonical document-region HostObject for one
// generation-safe native node. JavaScript engines keep wrapper identity in
// their own heaps; this Ref is the Go-owned half of that wrapper boundary.
func (page *Page) NodeFacadeRef(handle NodeHandle) (memory.Ref, error) {
	if page == nil {
		return memory.Ref{}, fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	defer page.mutex.RUnlock()
	if page.closed {
		return memory.Ref{}, ErrPageClosed
	}
	if page.nodeLifetimes == nil || handle.Document != page.documentGeneration {
		return memory.Ref{}, ErrStaleNodeHandle
	}
	return page.nodeLifetimes.facade(handle)
}

// RetainNodeWrapper adds one numeric wrapper root to the current document's
// wrapper region. Repeated retention is idempotent because the engine cache
// creates at most one weak wrapper per NodeHandle.
func (page *Page) RetainNodeWrapper(handle NodeHandle) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	if page.nodeLifetimes == nil || handle.Document != page.documentGeneration {
		return ErrStaleNodeHandle
	}
	if _, ok := page.document.Resolve(handle.Node); !ok {
		return dom.ErrUnknownNode
	}
	return page.nodeLifetimes.retainWrapper(handle)
}

// ReleaseNodeWrappers removes weak wrappers reported by an engine GC and
// reclaims detached Go nodes whose wrapper claim was their final owner. A live
// listener claim keeps the target rooted independently.
func (page *Page) ReleaseNodeWrappers(handles []NodeHandle) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	if page.nodeLifetimes == nil {
		return nil
	}
	return page.nodeLifetimes.releaseWrappers(handles)
}

// CollectScriptMemoryAtCheckpoint asks the active script engine to perform a
// deterministic thresholded collection. It is safe only between Page tasks;
// callers normally use the window/session queue-drain checkpoint.
func (page *Page) CollectScriptMemoryAtCheckpoint() (bool, error) {
	if page == nil {
		return false, fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	if page.closed {
		page.mutex.RUnlock()
		return false, ErrPageClosed
	}
	script := page.script
	page.mutex.RUnlock()
	collector, ok := script.(JSCheckpointCollector)
	if !ok {
		return false, nil
	}
	return collector.CollectCheckpoint(page)
}

// ScriptMemoryProfile returns engine-specific retention counters in the
// shared browser schema. Engines without profiling support report zero values.
func (page *Page) ScriptMemoryProfile() (ScriptMemoryProfile, error) {
	if page == nil {
		return ScriptMemoryProfile{}, fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	script := page.script
	page.mutex.RUnlock()
	profiler, ok := script.(JSMemoryProfiler)
	if !ok {
		return ScriptMemoryProfile{}, nil
	}
	return profiler.ScriptMemoryProfile()
}

// RetainNodeEventTarget adds one listener claim for a native EventTarget.
// Repeated registrations are counted so removing one event type cannot release
// a target that still owns other listeners.
func (page *Page) RetainNodeEventTarget(handle NodeHandle) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	if page.nodeLifetimes == nil || handle.Document != page.documentGeneration {
		return ErrStaleNodeHandle
	}
	if _, ok := page.document.Resolve(handle.Node); !ok {
		return dom.ErrUnknownNode
	}
	return page.nodeLifetimes.retainEventTarget(handle)
}

// ReleaseNodeEventTarget removes one listener claim and reconciles detached
// reachability when the target's final listener disappears.
func (page *Page) ReleaseNodeEventTarget(handle NodeHandle) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	if page.nodeLifetimes == nil || handle.Document != page.documentGeneration {
		return ErrStaleNodeHandle
	}
	return page.nodeLifetimes.releaseEventTarget(handle)
}

// IsNodeConnected reports whether handle refers to a live node currently
// connected to the Page's active document tree.
func (page *Page) IsNodeConnected(handle NodeHandle) (bool, error) {
	if page == nil {
		return false, fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	defer page.mutex.RUnlock()
	if page.closed {
		return false, ErrPageClosed
	}
	if handle.Document != page.documentGeneration {
		return false, nil
	}
	snapshot, err := page.document.Snapshot(handle.Node)
	if err != nil {
		return false, nil
	}
	return snapshot.Connected, nil
}

// RetainNodeObserverTarget adds one native observer registration claim. The
// claim is separate from the weak JavaScript wrapper and from event listeners,
// so a detached observation target remains resolvable until the registration
// is removed or its observer is collected.
func (page *Page) RetainNodeObserverTarget(handle NodeHandle) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	if page.nodeLifetimes == nil || handle.Document != page.documentGeneration {
		return ErrStaleNodeHandle
	}
	if _, ok := page.document.Resolve(handle.Node); !ok {
		return dom.ErrUnknownNode
	}
	return page.nodeLifetimes.retainObserverTarget(handle)
}

// ReleaseNodeObserverTarget removes one native observer registration claim
// and immediately reconciles an otherwise unreachable detached component.
func (page *Page) ReleaseNodeObserverTarget(handle NodeHandle) error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return ErrPageClosed
	}
	if page.nodeLifetimes == nil || handle.Document != page.documentGeneration {
		return ErrStaleNodeHandle
	}
	return page.nodeLifetimes.releaseObserverTarget(handle)
}

// Render synchronously renders the current document through the existing
// style/layout/display-list pipeline.
func (page *Page) Render() error {
	if page == nil {
		return fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	err := page.renderLocked(false)
	page.mutex.Unlock()
	if err != nil {
		return err
	}
	err = page.syncChildFrames()
	page.notifyParentFrameChanged()
	return err
}

// QueueTextMutation schedules a stable-ID DOM mutation followed by a separate
// render task. A fake invalidation object is carried across the queue boundary
// so the ownership trace covers the complete mutation-to-render lifecycle.
func (page *Page) QueueTextMutation(node dom.NodeID, data string) (browserruntime.TaskID, error) {
	if page == nil {
		return 0, fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	handle := NodeHandle{Document: page.documentGeneration, Node: node}
	page.mutex.RUnlock()
	return page.QueueTextMutationHandle(handle, data)
}

// QueueTextMutationHandle preserves document identity across the delay between
// enqueue and execution, preventing a reused NodeID from targeting a later
// navigation's document.
func (page *Page) QueueTextMutationHandle(handle NodeHandle, data string) (browserruntime.TaskID, error) {
	if page == nil {
		return 0, fmt.Errorf("browser: nil page")
	}
	return page.Realm.EnqueueTask(func(context *browserruntime.TaskContext) error {
		page.mutex.Lock()
		if page.closed {
			page.mutex.Unlock()
			return ErrPageClosed
		}
		if page.documentGeneration != handle.Document {
			page.mutex.Unlock()
			return ErrStaleNodeHandle
		}
		if err := page.document.SetText(handle.Node, data); err != nil {
			page.mutex.Unlock()
			return err
		}
		page.dirty = true
		page.mutex.Unlock()

		return page.queueRenderFromTask(context)
	})
}

func (page *Page) QueueRender() (browserruntime.TaskID, error) {
	if page == nil {
		return 0, fmt.Errorf("browser: nil page")
	}
	return page.Realm.EnqueueTask(func(*browserruntime.TaskContext) error {
		page.mutex.Lock()
		err := page.renderLocked(true)
		page.mutex.Unlock()
		if err != nil {
			return err
		}
		err = page.syncChildFrames()
		page.notifyParentFrameChanged()
		return err
	})
}

func (page *Page) queueRenderFromTask(context *browserruntime.TaskContext) error {
	return page.queueRenderFromTaskWithCause(context, false)
}

func (page *Page) queueScrollRenderFromTask(context *browserruntime.TaskContext) error {
	return page.queueRenderFromTaskWithCause(context, true)
}

func (page *Page) queueRenderFromTaskWithCause(context *browserruntime.TaskContext, scrollPresentation bool) error {
	page.mutex.RLock()
	generation := page.documentGeneration
	page.mutex.RUnlock()
	invalidation, err := context.NewObject()
	if err != nil {
		return err
	}
	_, err = context.QueueTask(func(*browserruntime.TaskContext) error {
		page.mutex.Lock()
		if page.documentGeneration != generation {
			page.mutex.Unlock()
			return nil
		}
		renderErr := page.renderLocked(true)
		if renderErr == nil && scrollPresentation {
			page.scrollPresentation++
		}
		page.mutex.Unlock()
		if renderErr != nil {
			return renderErr
		}
		renderErr = page.syncChildFrames()
		page.notifyParentFrameChanged()
		return renderErr
	}, invalidation)
	return err
}

func (page *Page) Close() error {
	if page == nil {
		return nil
	}
	page.mutex.Lock()
	if page.closed {
		page.mutex.Unlock()
		return nil
	}
	page.closed = true
	if page.navigation.cancel != nil {
		page.navigation.cancel()
		page.navigation.cancel = nil
	}
	documentCancel := page.documentCancel
	page.documentCancel = nil
	page.documentContext = nil
	page.frame = nil
	page.frameTransforms = nil
	page.frameGeneration = 0
	page.paint = paintState{}
	page.resources = pageResources{}
	page.scrollX = 0
	page.scrollY = 0
	page.elementScroll = nil
	page.computedStyle = computedStyleState{}
	page.layout = layoutState{}
	timers := page.takeTimersLocked()
	webSockets := page.takeWebSocketsLocked()
	animationRefs := page.takeAnimationFramesLocked()
	script := page.script
	page.script = nil
	lifetimes := page.nodeLifetimes
	page.nodeLifetimes = nil
	children := page.takeChildFramesLocked()
	cachedDocuments := page.takeAllCachedDocumentsLocked()
	parent := page.parent
	page.parent = nil
	generation := page.documentGeneration
	page.mutex.Unlock()
	closeWebSockets(webSockets)
	if parent != nil {
		parent.removeChildFrame(page)
	}
	if page.browser != nil {
		page.browser.unregisterPage(page, generation)
	}
	if documentCancel != nil {
		documentCancel()
	}
	timerErr := page.releaseTimers(timers)
	animationErr := page.releaseAnimationFrames(animationRefs)
	var childErr error
	for _, child := range children {
		childErr = errors.Join(childErr, child.Close())
	}
	var scriptErr error
	if script != nil {
		scriptErr = script.Close()
	}
	var lifetimeErr error
	if lifetimes != nil {
		lifetimeErr = lifetimes.close()
	}
	cacheErr := closeCachedDocuments(cachedDocuments)
	return errors.Join(timerErr, animationErr, childErr, scriptErr, lifetimeErr, cacheErr, page.Realm.Close())
}

func (page *Page) renderLocked(onlyIfDirty bool) error {
	if page.closed {
		return ErrPageClosed
	}
	if onlyIfDirty && !page.dirty && page.renderedVersion == page.document.Version() {
		return nil
	}
	if _, err := page.syncStylesheetsLocked(); err != nil {
		return err
	}
	if onlyIfDirty && page.paint.frame != nil &&
		page.paint.document == page.documentGeneration &&
		page.paint.documentVersion == page.document.Version() &&
		page.paint.styleRevision == page.styleRevision &&
		page.paint.layoutRevision == page.layoutRevision {
		page.publishPaintFrameLocked(page.paint.frame, page.paint.documentVersion)
		return nil
	}
	resources := page.resources.rendererResources(page.document, page.script != nil, page.viewport)
	previousPaint := page.paint
	var frame *render.Frame
	var renderedVersion uint64
	var reusedPaint bool
	var backgroundRequests []navigationResourceRequest
	err := page.document.WithReadView(func(view dom.ReadView) error {
		snapshot, snapshotErr := page.styleSnapshotForViewLocked(view, resources)
		if snapshotErr != nil {
			return snapshotErr
		}
		requests, changed, backgroundErr := page.syncBackgroundImagesForViewLocked(view, snapshot)
		if backgroundErr != nil {
			return backgroundErr
		}
		backgroundRequests = requests
		if changed {
			page.invalidateLayoutLocked()
			resources = page.resources.rendererResources(page.document, page.script != nil, page.viewport)
		}
		layout, layoutErr := page.layoutSnapshotForViewLocked(view, resources, snapshot)
		if layoutErr != nil {
			return layoutErr
		}
		if previousPaint.frame != nil &&
			previousPaint.document == page.documentGeneration &&
			previousPaint.styleRevision == page.styleRevision &&
			previousPaint.layoutRevision == page.layoutRevision {
			reusedFrame, reused, reuseErr := render.ReuseFrameReadViewWithLayoutSnapshot(view, previousPaint.frame, layout)
			if reuseErr != nil {
				return reuseErr
			}
			if reused {
				frame = reusedFrame
				renderedVersion = view.Version()
				reusedPaint = true
				return nil
			}
		}
		var renderErr error
		frame, renderErr = render.RenderReadViewWithLayoutSnapshot(view, layout)
		if renderErr == nil {
			renderedVersion = view.Version()
		}
		return renderErr
	})
	if err != nil {
		return err
	}
	page.paint = paintState{
		frame: frame, document: page.documentGeneration, documentVersion: renderedVersion,
		styleRevision: page.styleRevision, layoutRevision: page.layoutRevision,
		incremental: reusedPaint,
	}
	page.publishPaintFrameLocked(frame, renderedVersion)
	if len(backgroundRequests) > 0 && page.resourceFetcher != nil && page.documentContext != nil {
		go page.loadDynamicImages(page.documentContext, page.documentGeneration, page.resourceFetcher, backgroundRequests)
	}
	return nil
}

func (page *Page) publishPaintFrameLocked(frame *render.Frame, renderedVersion uint64) {
	transforms := page.visualTransformsLocked(frame)
	var published *render.Frame
	if len(transforms) > 0 &&
		page.frame != nil &&
		page.frameGeneration == page.documentGeneration &&
		len(page.children) == 0 &&
		frame != nil &&
		frame.PaintArtifactID() != 0 &&
		page.frame.PaintArtifactID() == frame.PaintArtifactID() &&
		page.frame.Viewport == frame.Viewport &&
		sameVisualTransforms(page.frameTransforms, transforms) {
		if page.frame.Layout == frame.Layout && page.frame.ComputedStyles == frame.ComputedStyles {
			published = page.frame
		} else {
			reused := *page.frame
			reused.Layout = frame.Layout
			reused.ComputedStyles = frame.ComputedStyles
			published = &reused
		}
	} else {
		published = render.TransformDisplayList(frame, transforms)
		for nodeID, child := range page.children {
			childFrame := child.Frame()
			if childFrame == nil || published.Layout == nil {
				continue
			}
			geometry, ok := published.Layout.GeometryID(nodeID)
			if !ok {
				continue
			}
			bounds := geometry.ContentBounds
			if node, found := page.document.Resolve(nodeID); found {
				if visual, transformed := transforms[node]; transformed {
					bounds.X -= visual.OffsetX
					bounds.Y -= visual.OffsetY
					if visual.HasClip {
						bounds = intersectBrowserRects(bounds, visual.Clip)
					}
				}
			}
			published = render.EmbedFrame(published, childFrame, bounds)
		}
	}
	// The transform map is immutable after publication and belongs to this
	// exact frame projection. Publish both while holding Page.mutex so input
	// can never observe new scroll transforms paired with older pixels.
	page.frame = published
	page.frameTransforms = transforms
	page.frameGeneration = page.documentGeneration
	page.renderedVersion = renderedVersion
	page.dirty = false
}

func sameVisualTransforms(left, right map[*dom.Node]render.VisualTransform) bool {
	if len(left) != len(right) {
		return false
	}
	for node, leftTransform := range left {
		if rightTransform, ok := right[node]; !ok || rightTransform != leftTransform {
			return false
		}
	}
	return true
}

func intersectBrowserRects(left, right render.Rect) render.Rect {
	x := math.Max(left.X, right.X)
	y := math.Max(left.Y, right.Y)
	rightEdge := math.Min(left.X+left.Width, right.X+right.Width)
	bottomEdge := math.Min(left.Y+left.Height, right.Y+right.Height)
	return render.Rect{X: x, Y: y, Width: math.Max(0, rightEdge-x), Height: math.Max(0, bottomEdge-y)}
}

// ComputedStyle synchronously flushes style computation for handle without
// running layout or publishing a new Frame. The Page remains render-dirty so a
// JavaScript task can observe its own style mutations immediately while the
// normal task-boundary render stays coalesced.
func (page *Page) ComputedStyle(handle NodeHandle) (computed.ComputedStyle, error) {
	if page == nil {
		return computed.ComputedStyle{}, fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return computed.ComputedStyle{}, ErrPageClosed
	}
	if handle.Document == 0 || handle.Node == dom.InvalidNodeID || handle.Document != page.documentGeneration {
		return computed.ComputedStyle{}, ErrStaleNodeHandle
	}

	if _, err := page.syncStylesheetsLocked(); err != nil {
		return computed.ComputedStyle{}, err
	}
	resources := page.resources.rendererResources(page.document, page.script != nil, page.viewport)
	var result computed.ComputedStyle
	err := page.document.WithReadView(func(view dom.ReadView) error {
		node, ok := view.Resolve(handle.Node)
		if !ok {
			return fmt.Errorf("%w: %d", dom.ErrUnknownNode, handle.Node)
		}
		if node.Type != dom.ElementNode {
			return fmt.Errorf("%w: node %d is %d, want element", dom.ErrWrongNodeKind, handle.Node, node.Type)
		}
		snapshot, snapshotErr := page.styleSnapshotForViewLocked(view, resources)
		if snapshotErr != nil {
			return snapshotErr
		}
		var found bool
		result, found = snapshot.LookupID(handle.Node)
		if !found {
			return fmt.Errorf("%w: node %d", ErrComputedStyleUnavailable, handle.Node)
		}
		return nil
	})
	return result, err
}

// ComputedPseudoStyle synchronously returns the layout-independent style of a
// supported generated pseudo-element. It shares the element style snapshot
// cache and does not publish a frame.
func (page *Page) ComputedPseudoStyle(handle NodeHandle, pseudo computed.PseudoElement) (computed.ComputedStyle, error) {
	if page == nil {
		return computed.ComputedStyle{}, fmt.Errorf("browser: nil page")
	}
	if pseudo == computed.PseudoElementNone {
		return page.ComputedStyle(handle)
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return computed.ComputedStyle{}, ErrPageClosed
	}
	if handle.Document == 0 || handle.Node == dom.InvalidNodeID || handle.Document != page.documentGeneration {
		return computed.ComputedStyle{}, ErrStaleNodeHandle
	}
	if _, err := page.syncStylesheetsLocked(); err != nil {
		return computed.ComputedStyle{}, err
	}
	resources := page.resources.rendererResources(page.document, page.script != nil, page.viewport)
	var result computed.ComputedStyle
	err := page.document.WithReadView(func(view dom.ReadView) error {
		node, ok := view.Resolve(handle.Node)
		if !ok {
			return fmt.Errorf("%w: %d", dom.ErrUnknownNode, handle.Node)
		}
		if node.Type != dom.ElementNode {
			return fmt.Errorf("%w: node %d is %d, want element", dom.ErrWrongNodeKind, handle.Node, node.Type)
		}
		snapshot, snapshotErr := page.styleSnapshotForViewLocked(view, resources)
		if snapshotErr != nil {
			return snapshotErr
		}
		var found bool
		result, found = snapshot.LookupPseudoID(handle.Node, pseudo)
		if !found {
			return fmt.Errorf("%w: node %d", ErrComputedStyleUnavailable, handle.Node)
		}
		return nil
	})
	return result, err
}

// ComputedStyleProperty synchronously returns one computed-style property and
// overlays layout-backed used width/height values and Grid's resolved track
// lists when the element has a principal box. It does not publish a Frame or
// clear Page dirtiness.
func (page *Page) ComputedStyleProperty(handle NodeHandle, property string) (string, bool, error) {
	if page == nil {
		return "", false, fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return "", false, ErrPageClosed
	}
	if handle.Document == 0 || handle.Node == dom.InvalidNodeID || handle.Document != page.documentGeneration {
		return "", false, ErrStaleNodeHandle
	}

	if _, err := page.syncStylesheetsLocked(); err != nil {
		return "", false, err
	}
	resources := page.resources.rendererResources(page.document, page.script != nil, page.viewport)
	var value string
	var found bool
	err := page.document.WithReadView(func(view dom.ReadView) error {
		node, ok := view.Resolve(handle.Node)
		if !ok {
			return fmt.Errorf("%w: %d", dom.ErrUnknownNode, handle.Node)
		}
		if node.Type != dom.ElementNode {
			return fmt.Errorf("%w: node %d is %d, want element", dom.ErrWrongNodeKind, handle.Node, node.Type)
		}
		styleSnapshot, snapshotErr := page.styleSnapshotForViewLocked(view, resources)
		if snapshotErr != nil {
			return snapshotErr
		}
		computedStyle, available := styleSnapshot.LookupID(handle.Node)
		if !available {
			return fmt.Errorf("%w: node %d", ErrComputedStyleUnavailable, handle.Node)
		}
		value, found = computed.ComputedPropertyValue(computedStyle, property)
		if !found {
			return nil
		}

		canonical := lowerASCIIProperty(property)
		if canonical != "width" && canonical != "height" && canonical != "grid-template-columns" && canonical != "grid-template-rows" {
			return nil
		}
		layout, layoutErr := page.layoutSnapshotForViewLocked(view, resources, styleSnapshot)
		if layoutErr != nil {
			return layoutErr
		}
		geometry, hasGeometry := layout.GeometryID(handle.Node)
		if !hasGeometry {
			return nil
		}
		if canonical == "grid-template-columns" || canonical == "grid-template-rows" {
			if computedStyle.Display().Inside() != computed.DisplayInsideGrid {
				return nil
			}
			template := computedStyle.GridTemplateColumns()
			tracks := geometry.GridColumnSizes()
			lineNames := geometry.GridColumnLineNames()
			isSubgrid := geometry.GridColumnSubgrid()
			if canonical == "grid-template-rows" {
				template = computedStyle.GridTemplateRows()
				tracks = geometry.GridRowSizes()
				lineNames = geometry.GridRowLineNames()
				isSubgrid = geometry.GridRowSubgrid()
			}
			if template.IsSubgrid() {
				if !isSubgrid {
					value = "none"
					return nil
				}
				value = serializeResolvedSubgrid(template.ResolvedSubgridLineNames(len(tracks) + 1))
				return nil
			}
			if len(tracks) == 0 {
				return nil
			}
			value = serializeResolvedGridTracks(tracks, lineNames)
			return nil
		}
		if canonical == "height" && computedStyle.Height().DependsOnPercent() && !geometry.PercentHeightResolved {
			// A percentage height in an indefinite-height containing block
			// computes as auto for layout, so CSSOM retains the computed token.
			return nil
		}
		used := geometry.ContentBounds.Width
		if canonical == "height" {
			used = geometry.ContentBounds.Height
		}
		if computedStyle.BoxSizing() == computed.BoxSizingBorderBox {
			if canonical == "width" {
				used = geometry.Bounds.Width
			} else {
				used = geometry.Bounds.Height
			}
		}
		value = serializeUsedPixels(used)
		return nil
	})
	return value, found, err
}

// ComputedPseudoStyleProperty returns a supported generated pseudo-element's
// property, overlaying width/height from its retained block box when present.
// Inline generated content retains its layout-independent computed values.
func (page *Page) ComputedPseudoStyleProperty(handle NodeHandle, pseudo computed.PseudoElement, property string) (string, bool, error) {
	if pseudo == computed.PseudoElementNone {
		return page.ComputedStyleProperty(handle, property)
	}
	if page == nil {
		return "", false, fmt.Errorf("browser: nil page")
	}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.closed {
		return "", false, ErrPageClosed
	}
	if handle.Document == 0 || handle.Node == dom.InvalidNodeID || handle.Document != page.documentGeneration {
		return "", false, ErrStaleNodeHandle
	}
	if _, err := page.syncStylesheetsLocked(); err != nil {
		return "", false, err
	}
	resources := page.resources.rendererResources(page.document, page.script != nil, page.viewport)
	var value string
	var found bool
	err := page.document.WithReadView(func(view dom.ReadView) error {
		node, ok := view.Resolve(handle.Node)
		if !ok {
			return fmt.Errorf("%w: %d", dom.ErrUnknownNode, handle.Node)
		}
		if node.Type != dom.ElementNode {
			return fmt.Errorf("%w: node %d is %d, want element", dom.ErrWrongNodeKind, handle.Node, node.Type)
		}
		styleSnapshot, snapshotErr := page.styleSnapshotForViewLocked(view, resources)
		if snapshotErr != nil {
			return snapshotErr
		}
		pseudoStyle, available := styleSnapshot.LookupPseudoID(handle.Node, pseudo)
		if !available {
			return fmt.Errorf("%w: node %d", ErrComputedStyleUnavailable, handle.Node)
		}
		value, found = computed.ComputedPropertyValue(pseudoStyle, property)
		if !found {
			return nil
		}
		canonical := lowerASCIIProperty(property)
		if canonical != "width" && canonical != "height" {
			return nil
		}
		layout, layoutErr := page.layoutSnapshotForViewLocked(view, resources, styleSnapshot)
		if layoutErr != nil {
			return layoutErr
		}
		geometry, hasGeometry := layout.PseudoGeometryID(handle.Node, pseudo)
		if !hasGeometry {
			return nil
		}
		if canonical == "height" && pseudoStyle.Height().DependsOnPercent() && !geometry.PercentHeightResolved {
			return nil
		}
		used := geometry.ContentBounds.Width
		if canonical == "height" {
			used = geometry.ContentBounds.Height
		}
		if pseudoStyle.BoxSizing() == computed.BoxSizingBorderBox {
			if canonical == "width" {
				used = geometry.Bounds.Width
			} else {
				used = geometry.Bounds.Height
			}
		}
		value = serializeUsedPixels(used)
		return nil
	})
	return value, found, err
}

// styleSnapshotForViewLocked returns the snapshot current for one coherent DOM
// read. The caller must hold Page.mutex and invoke it from Document.WithReadView.
func (page *Page) styleSnapshotForViewLocked(view dom.ReadView, resources render.Resources) (*computed.Snapshot, error) {
	state := page.computedStyle
	if state.snapshot != nil &&
		state.document == page.documentGeneration &&
		state.documentVersion == view.Version() &&
		state.styleRevision == page.styleRevision {
		return state.snapshot, nil
	}
	var mutationRecords []dom.MutationRecord
	var mutationSequence uint64
	mutationRecordsAvailable := false
	if state.snapshot != nil && state.document == page.documentGeneration && state.styleRevision == page.styleRevision {
		access, accessErr := view.Acquire()
		if accessErr != nil {
			return nil, accessErr
		}
		records, latest, recordsErr := access.MutationRecordsSince(state.mutationSequence)
		access.Close()
		if recordsErr == nil {
			mutationRecords = records
			mutationSequence = latest
			mutationRecordsAvailable = true
			rebound, reused, rebindErr := state.snapshot.RebindReadViewAfterMutations(view, records)
			if rebindErr != nil {
				return nil, rebindErr
			}
			if reused {
				page.computedStyle = computedStyleState{
					snapshot: rebound, document: page.documentGeneration,
					documentVersion: view.Version(), styleRevision: page.styleRevision,
					mutationSequence: latest, incremental: true,
				}
				return rebound, nil
			}
		} else if !errors.Is(recordsErr, dom.ErrMutationJournalOverflow) {
			return nil, recordsErr
		}
	}
	inlineDeclarations, err := page.resources.inlineStyles.declarationsForView(view)
	if err != nil {
		return nil, err
	}
	resources.InlineDeclarations = inlineDeclarations

	selectorState, err := page.selectorStateForViewLocked(view)
	if err != nil {
		return nil, err
	}
	resources.SelectorState = selectorState
	if mutationRecordsAvailable {
		snapshot, reused, restyleErr := render.RestyleStyleSnapshotFromReadView(
			view, page.viewport, resources, state.snapshot, mutationRecords,
		)
		if restyleErr != nil {
			return nil, restyleErr
		}
		if reused {
			page.computedStyle = computedStyleState{
				snapshot: snapshot, document: page.documentGeneration,
				documentVersion: view.Version(), styleRevision: page.styleRevision,
				mutationSequence: mutationSequence, incremental: true,
			}
			return snapshot, nil
		}
	}
	snapshot, err := render.ComputeStyleSnapshotFromReadView(view, page.viewport, resources)
	if err != nil {
		return nil, err
	}
	page.computedStyle = computedStyleState{
		snapshot:         snapshot,
		document:         page.documentGeneration,
		documentVersion:  view.Version(),
		styleRevision:    page.styleRevision,
		mutationSequence: view.MutationSequence(),
	}
	return snapshot, nil
}

func (page *Page) selectorStateForViewLocked(view dom.ReadView) (computed.SelectorState, error) {
	state := computed.SelectorState{
		Hovered:         page.hoveredElement,
		Active:          page.pressedElement,
		Focused:         page.activeElement,
		FocusVisible:    page.focusVisible,
		DefaultLanguage: page.documentLanguage,
	}
	if page.location != nil && page.location.Fragment != "" {
		state.TargetID = page.location.Fragment
	}
	visited, err := page.visitedLinkIDsForViewLocked(view)
	if err != nil {
		return computed.SelectorState{}, err
	}
	state.Visited = visited
	return state, nil
}

// layoutSnapshotForViewLocked returns the current non-published layout result
// for one coherent DOM read. The caller must hold Page.mutex and invoke it from
// Document.WithReadView.
func (page *Page) layoutSnapshotForViewLocked(view dom.ReadView, resources render.Resources, styles *computed.Snapshot) (*render.LayoutSnapshot, error) {
	state := page.layout
	if state.snapshot != nil &&
		state.document == page.documentGeneration &&
		state.documentVersion == view.Version() &&
		state.styleRevision == page.styleRevision &&
		state.layoutRevision == page.layoutRevision &&
		state.snapshot.ComputedStyles() == styles {
		return state.snapshot, nil
	}
	if state.snapshot != nil && state.document == page.documentGeneration &&
		state.styleRevision == page.styleRevision && state.layoutRevision == page.layoutRevision {
		access, accessErr := view.Acquire()
		if accessErr != nil {
			return nil, accessErr
		}
		records, latest, recordsErr := access.MutationRecordsSince(state.mutationSequence)
		access.Close()
		if recordsErr == nil {
			reused, incremental, reuseErr := render.ReuseLayoutSnapshotFromReadView(
				view, page.viewport, state.snapshot, styles, records,
			)
			if reuseErr != nil {
				return nil, reuseErr
			}
			if incremental {
				page.layout = layoutState{
					snapshot: reused, document: page.documentGeneration,
					documentVersion: view.Version(), styleRevision: page.styleRevision,
					layoutRevision: page.layoutRevision, mutationSequence: latest, incremental: true,
				}
				return reused, nil
			}
		} else if !errors.Is(recordsErr, dom.ErrMutationJournalOverflow) {
			return nil, recordsErr
		}
	}

	snapshot, err := render.ComputeLayoutSnapshotFromReadView(view, page.viewport, resources, styles)
	if err != nil {
		return nil, err
	}
	page.layout = layoutState{
		snapshot:         snapshot,
		document:         page.documentGeneration,
		documentVersion:  view.Version(),
		styleRevision:    page.styleRevision,
		layoutRevision:   page.layoutRevision,
		mutationSequence: view.MutationSequence(),
	}
	return snapshot, nil
}

func (page *Page) invalidateStyleLocked() {
	page.styleRevision++
	page.layoutRevision++
	page.dirty = true
}

func (page *Page) invalidateLayoutLocked() {
	page.layoutRevision++
	page.dirty = true
}

func lowerASCIIProperty(source string) string {
	result := []byte(source)
	for index, value := range result {
		if value >= 'A' && value <= 'Z' {
			result[index] = value + ('a' - 'A')
		}
	}
	return string(result)
}

func serializeUsedPixels(value float64) string {
	if value == 0 {
		return "0px"
	}
	return strconv.FormatFloat(value, 'f', -1, 64) + "px"
}

func serializeResolvedGridTracks(tracks []float64, lineNames [][]string) string {
	parts := make([]string, 0, len(tracks)*2+1)
	for index, track := range tracks {
		if index < len(lineNames) && len(lineNames[index]) != 0 {
			parts = append(parts, computed.SerializeGridLineNames(lineNames[index]))
		}
		parts = append(parts, serializeUsedPixels(track))
	}
	if len(tracks) < len(lineNames) && len(lineNames[len(tracks)]) != 0 {
		parts = append(parts, computed.SerializeGridLineNames(lineNames[len(tracks)]))
	}
	return strings.Join(parts, " ")
}

func serializeResolvedSubgrid(lineNames [][]string) string {
	parts := make([]string, 1, len(lineNames)+1)
	parts[0] = "subgrid"
	for _, names := range lineNames {
		parts = append(parts, computed.SerializeGridLineNames(names))
	}
	return strings.Join(parts, " ")
}

var ErrStaleNodeHandle = errors.New("browser: node handle belongs to a previous document")

var ErrComputedStyleUnavailable = errors.New("browser: computed style is unavailable for node")

func cloneURL(source *url.URL) *url.URL {
	if source == nil {
		return nil
	}
	clone := *source
	return &clone
}
