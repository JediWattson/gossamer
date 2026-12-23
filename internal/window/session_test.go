package window_test

import (
	"context"
	"errors"
	"io"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/browser/fake"
	"github.com/JediWattson/gossamer/internal/dom"
	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/render"
	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/window"
)

func TestRunRoutesNativeEventsThroughPageQueueAndPresentsFrames(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	browserRuntime, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	location, _ := url.Parse("https://window.gossamer.test/")
	page, err := browserRuntime.LoadPage(context.Background(), location.String(), windowDocumentLoader{response: &loader.Response{
		URL: location, StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`<!doctype html><html><body style="margin:0">
			<input id="target" style="display:block;width:100px;height:30px">
			<div style="display:block;height:800px">content</div>
		</body></html>`)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	document := page.Document()
	inputID, found := document.ElementByID("target")
	if !found {
		t.Fatal("input has no stable node identity")
	}
	rootID, found, err := document.RelatedNode(document.RootID(), dom.DocumentElement)
	if err != nil || !found {
		t.Fatalf("document element: found=%t err=%v", found, err)
	}
	generation := page.DocumentGeneration()
	input := browser.NodeHandle{Document: generation, Node: inputID}
	root := browser.NodeHandle{Document: generation, Node: rootID}

	realm, ok := fakeEngine.LatestRealm()
	if !ok {
		t.Fatal("fake engine did not create a document realm")
	}
	var dispatched []browser.InputEventType
	bind := func(eventType browser.InputEventType, target browser.NodeHandle) {
		t.Helper()
		callback, callbackErr := realm.RegisterCallback(func(browser.Host) error {
			dispatched = append(dispatched, eventType)
			return nil
		})
		if callbackErr != nil {
			t.Fatal(callbackErr)
		}
		if bindErr := realm.Bind(eventType, target, callback); bindErr != nil {
			t.Fatal(bindErr)
		}
	}
	for _, eventType := range []browser.InputEventType{
		browser.InputPointerDown, browser.InputPointerUp, browser.InputClick,
		browser.InputFocus, browser.InputKeyDown, browser.InputBeforeInput,
		browser.InputInput, browser.InputKeyUp, browser.InputBlur,
	} {
		bind(eventType, input)
	}
	bind(browser.InputResize, root)
	bind(browser.InputScroll, root)

	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventResize, Width: 320, Height: 240},
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 5, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 5, Y: 5, Button: 0},
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 5, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 150, Y: 50, Button: 0},
		window.Event{Kind: window.EventFocus},
		window.Event{Kind: window.EventKeyDown, Key: "a", Code: "KeyA", Text: "a"},
		window.Event{Kind: window.EventKeyUp, Key: "a", Code: "KeyA"},
		window.Event{Kind: window.EventScroll, DeltaY: 100},
		window.Event{Kind: window.EventBlur},
		window.Event{Kind: window.EventClose},
	)
	if err := window.Run(context.Background(), page, backend, "Gossamer test"); err != nil {
		t.Fatal(err)
	}

	wantEvents := []browser.InputEventType{
		browser.InputResize,
		browser.InputPointerDown,
		browser.InputPointerUp,
		browser.InputClick,
		browser.InputPointerDown,
		browser.InputFocus,
		browser.InputKeyDown,
		browser.InputBeforeInput,
		browser.InputInput,
		browser.InputKeyUp,
		browser.InputScroll,
		browser.InputBlur,
	}
	if !reflect.DeepEqual(dispatched, wantEvents) {
		t.Fatalf("dispatched events = %v, want %v", dispatched, wantEvents)
	}
	if value, valueErr := document.FormValue(inputID); valueErr != nil || value != "a" {
		t.Fatalf("input value = %q, err=%v, want a", value, valueErr)
	}
	viewport, err := page.ViewportGeometry()
	if err != nil {
		t.Fatal(err)
	}
	if viewport.InnerWidth != 320 || viewport.InnerHeight != 240 || viewport.ScrollY != 100 {
		t.Fatalf("viewport = %#v, want 320x240 scrolled to 100", viewport)
	}
	if got := backend.Config(); got.Width != 800 || got.Height != 600 || got.Title != "Gossamer test" {
		t.Fatalf("initial native config = %#v", got)
	}
	frames := backend.Frames()
	if len(frames) < 3 {
		t.Fatalf("presented %d frames, want initial, resize, and scroll frames", len(frames))
	}
	last := frames[len(frames)-1].Bounds()
	if last.Dx() != 320 || last.Dy() != 240 {
		t.Fatalf("last presented frame = %dx%d, want 320x240", last.Dx(), last.Dy())
	}
}

func TestRunPresentsDevicePixelsWithoutChangingCSSViewport(t *testing.T) {
	t.Parallel()
	fakeEngine := fake.New()
	browserRuntime, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	document := dom.NewDocument()
	html := dom.NewElement("html")
	body := dom.NewElement("body", dom.Attribute{Name: "style", Value: "margin:0;background:#2468ac"})
	document.AppendChild(html)
	html.AppendChild(body)
	page, err := browserRuntime.NewPage(document, &url.URL{Scheme: "https", Host: "scale.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := page.SetViewport(render.Viewport{Width: 40, Height: 30}); err != nil {
		t.Fatal(err)
	}
	if err := page.Render(); err != nil {
		t.Fatal(err)
	}
	backend := window.NewMemoryBackend(window.Event{Kind: window.EventClose})
	backend.SetDeviceScaleFactor(2)
	if err := window.Run(context.Background(), page, backend, "Retina test"); err != nil {
		t.Fatal(err)
	}
	frames := backend.Frames()
	if len(frames) != 1 || frames[0].Bounds().Dx() != 80 || frames[0].Bounds().Dy() != 60 {
		t.Fatalf("device frame = %#v, want one 80x60 frame", frames)
	}
	geometry, err := page.ViewportGeometry()
	if err != nil {
		t.Fatal(err)
	}
	if geometry.InnerWidth != 40 || geometry.InnerHeight != 30 || geometry.DevicePixelRatio != 2 {
		t.Fatalf("CSS viewport = %#v", geometry)
	}
}

func TestRunRoutesClipboardShortcutsThroughQueuedFormEdits(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	browserRuntime, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	page, err := browserRuntime.LoadPage(context.Background(), "https://clipboard.gossamer.test/", windowDocumentLoader{response: &loader.Response{
		URL: mustWindowURL(t, "https://clipboard.gossamer.test/"), StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`<html><body style="margin:0"><input id="target" style="display:block;width:120px;height:30px"></body></html>`)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	inputID, found := page.Document().ElementByID("target")
	if !found {
		t.Fatal("clipboard input has no stable node identity")
	}
	if err := page.Document().SetFormValue(inputID, "A😀B"); err != nil {
		t.Fatal(err)
	}
	if err := page.Document().SetFormSelection(inputID, 1, 3, "forward"); err != nil {
		t.Fatal(err)
	}
	target := browser.NodeHandle{Document: page.DocumentGeneration(), Node: inputID}
	realm, _ := fakeEngine.LatestRealm()
	var dispatched []browser.InputEventType
	for _, eventType := range []browser.InputEventType{browser.InputKeyDown, browser.InputBeforeInput, browser.InputInput} {
		eventType := eventType
		callback, callbackErr := realm.RegisterCallback(func(browser.Host) error {
			dispatched = append(dispatched, eventType)
			return nil
		})
		if callbackErr != nil {
			t.Fatal(callbackErr)
		}
		if err := realm.Bind(eventType, target, callback); err != nil {
			t.Fatal(err)
		}
	}
	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 5, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 5, Y: 5, Button: 0},
		window.Event{Kind: window.EventKeyDown, Key: "c", Code: "KeyC", Modifiers: window.Modifiers{Meta: true}},
		window.Event{Kind: window.EventKeyDown, Key: "x", Code: "KeyX", Modifiers: window.Modifiers{Meta: true}},
		window.Event{Kind: window.EventKeyDown, Key: "v", Code: "KeyV", Modifiers: window.Modifiers{Meta: true}},
		window.Event{Kind: window.EventClose},
	)
	if err := window.Run(context.Background(), page, backend, "Clipboard test"); err != nil {
		t.Fatal(err)
	}
	if got := backend.ClipboardText(); got != "😀" {
		t.Fatalf("clipboard = %q, want 😀", got)
	}
	if value, valueErr := page.Document().FormValue(inputID); valueErr != nil || value != "A😀B" {
		t.Fatalf("value after copy/cut/paste = %q, err=%v", value, valueErr)
	}
	want := []browser.InputEventType{
		browser.InputKeyDown,
		browser.InputKeyDown, browser.InputBeforeInput, browser.InputInput,
		browser.InputKeyDown, browser.InputBeforeInput, browser.InputInput,
	}
	if !reflect.DeepEqual(dispatched, want) {
		t.Fatalf("clipboard event order = %v, want %v", dispatched, want)
	}
}

func TestRunRoutesCompositionAndCommittedTextThroughQueuedInput(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	browserRuntime, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	page, err := browserRuntime.LoadPage(context.Background(), "https://ime.gossamer.test/", windowDocumentLoader{response: &loader.Response{
		URL: mustWindowURL(t, "https://ime.gossamer.test/"), StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`<html><body style="margin:0"><input id="target" style="display:block;width:120px;height:30px"></body></html>`)),
	}})
	if err != nil {
		t.Fatal(err)
	}
	inputID, found := page.Document().ElementByID("target")
	if !found {
		t.Fatal("IME input has no stable node identity")
	}
	target := browser.NodeHandle{Document: page.DocumentGeneration(), Node: inputID}
	realm, _ := fakeEngine.LatestRealm()
	var dispatched []browser.InputEventType
	for _, eventType := range []browser.InputEventType{
		browser.InputCompositionStart, browser.InputCompositionUpdate, browser.InputCompositionEnd,
		browser.InputBeforeInput, browser.InputInput,
	} {
		eventType := eventType
		callback, callbackErr := realm.RegisterCallback(func(browser.Host) error {
			dispatched = append(dispatched, eventType)
			return nil
		})
		if callbackErr != nil {
			t.Fatal(callbackErr)
		}
		if err := realm.Bind(eventType, target, callback); err != nil {
			t.Fatal(err)
		}
	}
	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 5, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 5, Y: 5, Button: 0},
		window.Event{Kind: window.EventCompositionStart, Composing: true},
		window.Event{Kind: window.EventCompositionUpdate, Text: "に", Composing: true},
		window.Event{Kind: window.EventCompositionEnd, Text: "日本"},
		window.Event{Kind: window.EventTextInput, Text: "!"},
		window.Event{Kind: window.EventClose},
	)
	if err := window.Run(context.Background(), page, backend, "IME test"); err != nil {
		t.Fatal(err)
	}
	if value, valueErr := page.Document().FormValue(inputID); valueErr != nil || value != "日本!" {
		t.Fatalf("IME value = %q, err=%v, want 日本!", value, valueErr)
	}
	want := []browser.InputEventType{
		browser.InputCompositionStart, browser.InputCompositionUpdate, browser.InputCompositionEnd,
		browser.InputBeforeInput, browser.InputInput,
		browser.InputBeforeInput, browser.InputInput,
	}
	if !reflect.DeepEqual(dispatched, want) {
		t.Fatalf("IME event order = %v, want %v", dispatched, want)
	}
}

func TestRunBrowserOffsetsGraphiteChromeFromDOMViewportAndInput(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	browserRuntime, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	location, _ := url.Parse("https://graphite.gossamer.test/")
	client := windowDocumentLoader{response: &loader.Response{
		URL: location, StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`<!doctype html><html><body style="margin:0">
			<button id="target" style="display:block;width:100px;height:30px">target</button>
		</body></html>`)),
	}}
	page, err := browserRuntime.LoadPage(context.Background(), location.String(), client)
	if err != nil {
		t.Fatal(err)
	}
	inputID, found := page.Document().ElementByID("target")
	if !found {
		t.Fatal("button has no stable node identity")
	}
	rootID, found, err := page.Document().RelatedNode(page.Document().RootID(), dom.DocumentElement)
	if err != nil || !found {
		t.Fatalf("document element: found=%t err=%v", found, err)
	}
	generation := page.DocumentGeneration()
	target := browser.NodeHandle{Document: generation, Node: inputID}
	root := browser.NodeHandle{Document: generation, Node: rootID}
	realm, ok := fakeEngine.LatestRealm()
	if !ok {
		t.Fatal("fake engine did not create a document realm")
	}
	var dispatched []browser.InputEventType
	bind := func(eventType browser.InputEventType, handle browser.NodeHandle) {
		t.Helper()
		callback, callbackErr := realm.RegisterCallback(func(browser.Host) error {
			dispatched = append(dispatched, eventType)
			return nil
		})
		if callbackErr != nil {
			t.Fatal(callbackErr)
		}
		if bindErr := realm.Bind(eventType, handle, callback); bindErr != nil {
			t.Fatal(bindErr)
		}
	}
	bind(browser.InputResize, root)
	bind(browser.InputPointerDown, target)
	bind(browser.InputPointerUp, target)
	bind(browser.InputClick, target)

	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventResize, Width: 368, Height: 324},
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 89, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 5, Y: 89, Button: 0},
		window.Event{Kind: window.EventClose},
	)
	if err := window.RunBrowser(context.Background(), page, backend, window.ShellConfig{
		Title: "Gossamer Graphite test", Loader: client,
	}); err != nil {
		t.Fatal(err)
	}

	wantEvents := []browser.InputEventType{
		browser.InputResize, browser.InputPointerDown, browser.InputPointerUp, browser.InputClick,
	}
	if !reflect.DeepEqual(dispatched, wantEvents) {
		t.Fatalf("Graphite-dispatched events = %v, want %v", dispatched, wantEvents)
	}
	viewport, err := page.ViewportGeometry()
	if err != nil {
		t.Fatal(err)
	}
	if viewport.InnerWidth != 320 || viewport.InnerHeight != 240 {
		t.Fatalf("Graphite content viewport = %#v, want 320x240", viewport)
	}
	if got := backend.Config(); got.Width != 848 || got.Height != 684 || got.Title != "Gossamer Graphite test" {
		t.Fatalf("initial Graphite config = %#v", got)
	}
	frames := backend.Frames()
	if len(frames) < 2 {
		t.Fatalf("Graphite backend presented %d frames, want initial and resized frames", len(frames))
	}
	if bounds := frames[len(frames)-1].Bounds(); bounds.Dx() != 368 || bounds.Dy() != 324 {
		t.Fatalf("last Graphite frame = %v, want 368x324", bounds)
	}
}

func TestRunBrowserPumpsInactiveTabsAndClosesBrowserOwnedPages(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	browserRuntime, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	client := windowDocumentLoader{response: &loader.Response{
		URL:        mustWindowURL(t, "https://tabs.gossamer.test/"),
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(`<html><body>initial tab</body></html>`)),
	}}
	initialPage, err := browserRuntime.LoadPage(context.Background(), "https://tabs.gossamer.test/", client)
	if err != nil {
		t.Fatal(err)
	}

	var openedPage *browser.Page
	var inactiveTaskRan bool
	opener := func(ctx context.Context) (*browser.Page, error) {
		openedPage, err = browserRuntime.NewBlankPage(ctx)
		return openedPage, err
	}
	memory := window.NewMemoryBackend(
		window.Event{Kind: window.EventKeyDown, Key: "t", Code: "KeyT", Modifiers: window.Modifiers{Meta: true}},
		window.Event{Kind: window.EventKeyDown, Key: "Tab", Code: "Tab", Modifiers: window.Modifiers{Ctrl: true}},
		window.Event{Kind: window.EventClose},
	)
	backend := &tabTaskBackend{
		MemoryBackend: memory,
		beforeSecondEvent: func() error {
			if openedPage == nil {
				return errors.New("new tab was not opened before tab switch")
			}
			_, enqueueErr := openedPage.Realm.EnqueueTask(func(*browserruntime.TaskContext) error {
				inactiveTaskRan = true
				return nil
			})
			return enqueueErr
		},
	}
	if err := window.RunBrowser(context.Background(), initialPage, backend, window.ShellConfig{
		Title: "Gossamer tab pump test", Loader: client, OpenTab: opener,
	}); err != nil {
		t.Fatal(err)
	}
	if !inactiveTaskRan {
		t.Fatal("inactive tab task was not pumped")
	}
	if openedPage == nil {
		t.Fatal("tab opener was not called")
	}
	if _, err := openedPage.Navigate(context.Background(), "https://closed.gossamer.test/", client); !errors.Is(err, browser.ErrPageClosed) {
		t.Fatalf("browser-owned Page after window close = %v, want ErrPageClosed", err)
	}
	if _, err := initialPage.QueueRender(); err != nil {
		t.Fatalf("caller-owned initial Page closed with native window: %v", err)
	}
	if len(memory.Frames()) < 3 {
		t.Fatalf("tab session presented %d frames, want initial, new tab, and switched tab", len(memory.Frames()))
	}
}

type tabTaskBackend struct {
	*window.MemoryBackend
	beforeSecondEvent func() error
	eventsRead        int
}

func (backend *tabTaskBackend) NextEvent(ctx context.Context) (window.Event, error) {
	backend.eventsRead++
	if backend.eventsRead == 2 && backend.beforeSecondEvent != nil {
		if err := backend.beforeSecondEvent(); err != nil {
			return window.Event{}, err
		}
	}
	return backend.MemoryBackend.NextEvent(ctx)
}

func mustWindowURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

type windowDocumentLoader struct {
	response *loader.Response
}

func (stub windowDocumentLoader) Load(context.Context, string) (*loader.Response, error) {
	return stub.response, nil
}

func TestRunUpdatesCursorFromComputedCSSAndInteractiveAncestors(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	browserRuntime, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	location := mustWindowURL(t, "https://cursor.gossamer.test/")
	page, err := browserRuntime.LoadPage(context.Background(), location.String(), windowDocumentLoader{response: &loader.Response{
		URL: location, StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`<!doctype html><html><head><style>
			body { margin: 0; }
			.place-row { display: block; width: 200px; height: 40px; cursor: pointer; }
			.place-row h4 { margin: 0; height: 40px; }
			.override { display: block; width: 200px; height: 40px; cursor: default; }
			.grab { display: block; width: 200px; height: 40px; cursor: grab; }
			.disabled { display: block; width: 200px; height: 40px; cursor: not-allowed; }
			button { display: block; width: 200px; height: 40px; padding: 0; border: 0; }
			button span { display: block; height: 40px; }
			#hoverable { display: block; width: 200px; height: 40px; }
			#hoverable:hover { cursor: pointer; }
		</style></head><body>
			<div class="place-row"><h4>General Chat</h4></div>
			<div class="place-row"><span class="override">Reset</span></div>
			<div class="grab">Drag</div>
			<div class="disabled">Locked</div>
			<button><span>Join</span></button>
			<div id="hoverable">Hover me</div>
		</body></html>`)),
	}})
	if err != nil {
		t.Fatal(err)
	}

	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventPointerMove, X: 50, Y: 20},  // h4 inside .place-row (cursor: pointer)
		window.Event{Kind: window.EventPointerMove, X: 50, Y: 60},  // .override inside .place-row (cursor: default)
		window.Event{Kind: window.EventPointerMove, X: 50, Y: 100}, // .grab (cursor: grab)
		window.Event{Kind: window.EventPointerMove, X: 50, Y: 140}, // .disabled (cursor: not-allowed)
		window.Event{Kind: window.EventPointerMove, X: 50, Y: 180}, // span inside button (interactive ancestor -> pointer)
		window.Event{Kind: window.EventPointerMove, X: 50, Y: 220}, // #hoverable (default initially -> pointer on :hover frame)
		window.Event{Kind: window.EventClose},
	)
	if err := window.Run(context.Background(), page, backend, "Cursor test"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []window.Cursor{
		window.CursorPointer,
		window.CursorDefault,
		window.CursorGrab,
		window.CursorNotAllowed,
		window.CursorPointer,
		window.CursorDefault,
		window.CursorPointer,
	}
	if got := backend.Cursors(); !reflect.DeepEqual(got, want) {
		t.Fatalf("backend cursors = %v, want %v", got, want)
	}
}

func TestRunClickDispatchesOnCommonAncestor(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	rt, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	location := mustWindowURL(t, "https://click.gossamer.test/")
	page, err := rt.LoadPage(context.Background(), location.String(), windowDocumentLoader{response: &loader.Response{
		URL: location, StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`<!doctype html>
		<style>
			html, body { margin: 0; padding: 0; }
			#row { display: block; width: 240px; height: 60px; }
			#title { display: inline-block; width: 100px; height: 30px; }
			#meta { display: inline-block; width: 100px; height: 30px; }
			#outside { display: block; width: 240px; height: 60px; }
		</style>
		<div id="row"><span id="title">Title</span><span id="meta">Meta</span></div>
		<div id="outside">Outside</div>`)),
	}})
	if err != nil {
		t.Fatal(err)
	}

	document := page.Document()
	rowID, found := document.ElementByID("row")
	if !found {
		t.Fatal("missing #row")
	}
	rowHandle := browser.NodeHandle{Document: page.DocumentGeneration(), Node: rowID}
	realm, ok := fakeEngine.LatestRealm()
	if !ok {
		t.Fatal("fake engine did not create a document realm")
	}
	rowClicks := 0
	callback, err := realm.RegisterCallback(func(browser.Host) error {
		rowClicks++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := realm.Bind(browser.InputClick, rowHandle, callback); err != nil {
		t.Fatal(err)
	}

	backend := window.NewMemoryBackend(
		// Down on #title, up on sibling #meta inside #row -> LCA is #row.
		window.Event{Kind: window.EventPointerDown, X: 20, Y: 15, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 140, Y: 15, Button: 0},
		// Down on #title, up on #row padding -> LCA is #row.
		window.Event{Kind: window.EventPointerDown, X: 20, Y: 15, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 220, Y: 50, Button: 0},
		// Down inside #row, drag outside onto #outside -> LCA is <body>, not #row.
		window.Event{Kind: window.EventPointerDown, X: 20, Y: 15, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 20, Y: 90, Button: 0},
		window.Event{Kind: window.EventClose},
	)
	if err := window.Run(context.Background(), page, backend, "Common ancestor click"); err != nil {
		t.Fatal(err)
	}
	if rowClicks != 2 {
		t.Fatalf("row click count = %d, want 2", rowClicks)
	}
}

func TestRunContentEditableCursorFocusCaretAndTyping(t *testing.T) {
	t.Parallel()

	fakeEngine := fake.New()
	rt, err := browser.NewWithEngine(fakeEngine)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	location := mustWindowURL(t, "https://editor.gossamer.test/")
	page, err := rt.LoadPage(context.Background(), location.String(), windowDocumentLoader{response: &loader.Response{
		URL: location, StatusCode: 200,
		Body: io.NopCloser(strings.NewReader(`<!doctype html>
		<style>
			html, body { margin: 0; padding: 0; font-size: 16px; }
			#efchat-input { display: block; width: 320px; min-height: 28px; padding: 4px 8px; color: rgb(220, 225, 235); }
		</style>
		<div id="efchat-input" contenteditable role="textbox" tabindex="0"><br></div>`)),
	}})
	if err != nil {
		t.Fatal(err)
	}

	document := page.Document()
	editorID, found := document.ElementByID("efchat-input")
	if !found {
		t.Fatal("missing #efchat-input")
	}
	editorHandle := browser.NodeHandle{Document: page.DocumentGeneration(), Node: editorID}
	realm, ok := fakeEngine.LatestRealm()
	if !ok {
		t.Fatal("fake engine did not create a document realm")
	}
	inputEvents := 0
	callback, err := realm.RegisterCallback(func(browser.Host) error {
		inputEvents++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := realm.Bind(browser.InputInput, editorHandle, callback); err != nil {
		t.Fatal(err)
	}

	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventPointerMove, X: 20, Y: 14},
		window.Event{Kind: window.EventPointerDown, X: 20, Y: 14, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 20, Y: 14, Button: 0},
		window.Event{Kind: window.EventTextInput, Text: "hi 😀"},
		window.Event{Kind: window.EventKeyDown, Key: "Backspace", Code: "Backspace"},
		window.Event{Kind: window.EventTextInput, Text: "!"},
		window.Event{Kind: window.EventClose},
	)
	if err := window.Run(context.Background(), page, backend, "ContentEditable test"); err != nil {
		t.Fatal(err)
	}

	if cursors := backend.Cursors(); len(cursors) == 0 || cursors[0] != window.CursorText {
		t.Fatalf("cursors = %v, want initial CursorText over contenteditable div", cursors)
	}
	if active, ok := page.ActiveElementHandle(); !ok || active != editorHandle {
		t.Fatalf("activeElement = %#v (ok=%t), want %#v", active, ok, editorHandle)
	}
	text, err := document.TextContent(editorID)
	if err != nil {
		t.Fatal(err)
	}
	if text != "hi !" {
		t.Fatalf("contenteditable text = %q, want %q", text, "hi !")
	}
	if inputEvents != 3 {
		t.Fatalf("input event count = %d, want 3 (insert, backspace, insert)", inputEvents)
	}
	presentation, err := page.TextControlPresentation(editorHandle)
	if err != nil {
		t.Fatalf("TextControlPresentation: %v", err)
	}
	if !presentation.ContentEditable || !presentation.CaretKnown || presentation.CaretHeight <= 0 {
		t.Fatalf("contenteditable presentation = %#v, want ContentEditable & CaretKnown", presentation)
	}
}
