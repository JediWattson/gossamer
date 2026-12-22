package engineparity

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/dom"
	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/nativeengine"
	"github.com/JediWattson/gossamer/internal/window"
)

func TestStrandFetchUsesBrowserSessionHost(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	runtime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	client := &strandFetchLoader{}
	page, err := runtime.LoadPage(context.Background(), "https://strand.test/app/index.html", client)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot := page.Navigation(); snapshot.ScriptsFailed != 0 {
		t.Fatalf("script failures = %#v", snapshot.ScriptFailures)
	}
	result, ok := page.Document().ElementByID("result")
	if !ok {
		t.Fatal("missing result element")
	}
	var text string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		text, err = page.Document().TextContent(result)
		if err != nil {
			t.Fatal(err)
		}
		if text == "42:strand:1, 2" {
			break
		}
		runCtx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		runErr := page.Realm.RunOne(runCtx)
		cancel()
		if runErr != nil && runErr != context.DeadlineExceeded {
			t.Fatal(runErr)
		}
	}
	if text != "42:strand:1, 2" {
		t.Fatalf("result = %q, want 42:strand:1, 2", text)
	}
	client.mutex.Lock()
	requests := append([]loader.Request(nil), client.requests...)
	client.mutex.Unlock()
	if len(requests) != 2 || requests[0].URL != "https://strand.test/api" ||
		requests[0].Method != http.MethodPost || requests[0].Header.Get("X-Test") != "yes" ||
		string(requests[0].Body) != "payload" {
		t.Fatalf("requests = %#v", requests)
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := runtime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("fetch teardown ownership = %#v", ledger)
	}
}

func TestStrandStorageAndCookiesSurviveDocumentNavigation(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	runtime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	client := &strandStorageLoader{Loader: loader.New(nil)}
	page, err := runtime.LoadPage(context.Background(), "https://strand.test/storage", client)
	if err != nil {
		t.Fatal(err)
	}
	navigation, err := page.Reload(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.WaitNavigation(context.Background(), navigation); err != nil {
		t.Fatal(err)
	}
	result, ok := page.Document().ElementByID("result")
	if !ok {
		t.Fatal("missing result element")
	}
	text, err := page.Document().TextContent(result)
	if err != nil {
		t.Fatal(err)
	}
	if text != "local:session:true:true" {
		t.Fatalf("storage result = %q", text)
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := runtime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("storage teardown ownership = %#v", ledger)
	}
}

func TestStrandWebSocketUsesBrowserOwnedSocketAndQueuedEvents(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	runtime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	page, err := runtime.NewPage(dom.NewDocument(), nil)
	if err != nil {
		t.Fatal(err)
	}
	connection := newStrandScriptWebSocket()
	page.SetWebSocketDialer(strandScriptWebSocketDialer{connection: connection})
	navigation, err := page.Navigate(context.Background(), "https://strand.test/socket-page", strandSocketDocumentLoader{})
	if err != nil {
		t.Fatal(err)
	}
	if err := page.WaitNavigation(context.Background(), navigation); err != nil {
		t.Fatal(err)
	}
	var write strandScriptWebSocketItem
	for attempt := 0; attempt < 6; attempt++ {
		select {
		case write = <-connection.writes:
			attempt = 6
			continue
		default:
		}
		runContext, cancel := context.WithTimeout(context.Background(), time.Second)
		err := page.Realm.RunOne(runContext)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
	}
	if write.message != browser.WebSocketTextMessage || string(write.data) != "ping" {
		t.Fatalf("websocket write = %#v", write)
	}
	connection.reads <- strandScriptWebSocketItem{message: browser.WebSocketTextMessage, data: []byte("hello")}
	result, _ := page.Document().ElementByID("result")
	var text string
	for attempt := 0; attempt < 8; attempt++ {
		text, _ = page.Document().TextContent(result)
		if text == "hello:1000:done" {
			break
		}
		runContext, cancel := context.WithTimeout(context.Background(), time.Second)
		err := page.Realm.RunOne(runContext)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
	}
	if text != "hello:1000:done" {
		t.Fatalf("websocket result = %q", text)
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := runtime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("websocket teardown ownership = %#v", ledger)
	}
}

func TestStrandWindowDevicePixelRatioUsesPagePresentationScale(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	page, err := browserRuntime.LoadPage(context.Background(), "https://gossamer.test/device-scale", staticParityDocumentLoader{
		document: `<!doctype html><html><body></body></html>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := page.SetDeviceScaleFactor(2); err != nil {
		t.Fatal(err)
	}
	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/device-scale/assert.js",
		Source: `if (devicePixelRatio !== 2 || innerWidth !== 800 || innerHeight !== 600)
			throw new Error("device scale changed CSS viewport geometry: " + [devicePixelRatio, innerWidth, innerHeight]);`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := page.Realm.RunOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("device scale teardown ownership = %#v", ledger)
	}
}

func TestStrandGraphiteShellRoutesNativeInputAndTeardown(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	page, err := browserRuntime.LoadPage(context.Background(), "https://gossamer.test/window", staticParityDocumentLoader{
		document: `<!doctype html><html><body style="margin:0">
			<input id="target" style="display:block;width:100px;height:30px">
			<div style="display:block;height:800px">content</div>
		</body></html>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	queue := func(label, source string) {
		t.Helper()
		if _, queueErr := page.QueueScript(browser.ScriptSource{
			URL: "https://gossamer.test/window/" + label + ".js", Source: source,
		}); queueErr != nil {
			t.Fatal(queueErr)
		}
		for attempt := 0; attempt < 64 && page.Realm.Tasks.Len() != 0; attempt++ {
			if runErr := page.Realm.RunOne(context.Background()); runErr != nil {
				t.Fatalf("%s: %v", label, runErr)
			}
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}
	queue("listen", `
		globalThis.__windowEvents = [];
		const target = document.getElementById("target");
		const record = event => __windowEvents.push({
			type: event.type,
			target: event.target.id || event.target.nodeName,
			key: event.key || "",
			code: event.code || "",
			data: event.data || "",
			inputType: event.inputType || "",
			value: target.value,
		});
		for (const type of ["pointerdown", "pointerup", "click", "focus", "keydown", "beforeinput", "input", "keyup", "blur"])
			target.addEventListener(type, record);
		document.documentElement.addEventListener("resize", record);
		document.documentElement.addEventListener("scroll", record);
	`)

	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventResize, Width: 368, Height: 324},
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 89, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 5, Y: 89, Button: 0},
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 89, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 150, Y: 134, Button: 0},
		window.Event{Kind: window.EventFocus},
		window.Event{Kind: window.EventKeyDown, Key: "a", Code: "KeyA", Text: "a"},
		window.Event{Kind: window.EventKeyUp, Key: "a", Code: "KeyA"},
		window.Event{Kind: window.EventScroll, DeltaY: 100},
		window.Event{Kind: window.EventBlur},
		window.Event{Kind: window.EventClose},
	)
	if err := window.RunBrowser(context.Background(), page, backend, window.ShellConfig{
		Title: "Gossamer Strand Graphite test",
	}); err != nil {
		t.Fatal(err)
	}
	queue("assert", `
		const types = __windowEvents.map(event => event.type).join(",");
		if (types !== "resize,pointerdown,pointerup,click,pointerdown,focus,keydown,beforeinput,input,keyup,scroll,blur")
			throw new Error("native event order diverged: " + types);
		const key = __windowEvents.find(event => event.type === "keydown");
		const before = __windowEvents.find(event => event.type === "beforeinput");
		const input = __windowEvents.find(event => event.type === "input");
		if (key.key !== "a" || key.code !== "KeyA" || before.data !== "a" ||
			before.inputType !== "insertText" || input.value !== "a" ||
			innerWidth !== 320 || innerHeight !== 240 || scrollY !== 100 ||
			document.activeElement === document.getElementById("target"))
			throw new Error("native payload, edit, viewport, scroll, or blur state diverged");
		globalThis.__windowEvents = undefined;
	`)
	if len(backend.Frames()) < 3 {
		t.Fatalf("Graphite backend presented %d frames, want at least 3", len(backend.Frames()))
	}
	lastFrame := backend.Frames()[len(backend.Frames())-1].Bounds()
	if lastFrame.Dx() != 368 || lastFrame.Dy() != 324 {
		t.Fatalf("Graphite frame = %v, want 368x324", lastFrame)
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("interactive window teardown ownership = %#v", ledger)
	}
}

func TestStrandWindowClipboardAndCompositionUseDOMInputPipeline(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	page, err := browserRuntime.LoadPage(context.Background(), "https://gossamer.test/native-text", staticParityDocumentLoader{
		document: `<!doctype html><html><body style="margin:0"><input id="target" style="display:block;width:120px;height:30px"></body></html>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	queue := func(label, source string) {
		t.Helper()
		if _, queueErr := page.QueueScript(browser.ScriptSource{
			URL: "https://gossamer.test/native-text/" + label + ".js", Source: source,
		}); queueErr != nil {
			t.Fatal(queueErr)
		}
		for attempt := 0; attempt < 64 && page.Realm.Tasks.Len() != 0; attempt++ {
			if runErr := page.Realm.RunOne(context.Background()); runErr != nil {
				t.Fatalf("%s: %v", label, runErr)
			}
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}
	queue("listen", `
		globalThis.__nativeTextEvents = [];
		const target = document.getElementById("target");
		target.value = "hello world";
		target.setSelectionRange(0, 5, "forward");
		const record = event => __nativeTextEvents.push({
			type: event.type,
			data: event.data || "",
			inputType: event.inputType || "",
			value: target.value,
		});
		for (const type of ["keydown", "beforeinput", "input", "compositionstart", "compositionupdate", "compositionend"])
			target.addEventListener(type, record);
	`)
	backend := window.NewMemoryBackend(
		window.Event{Kind: window.EventPointerDown, X: 5, Y: 89, Button: 0, Buttons: 1},
		window.Event{Kind: window.EventPointerUp, X: 5, Y: 89, Button: 0},
		window.Event{Kind: window.EventKeyDown, Key: "c", Code: "KeyC", Modifiers: window.Modifiers{Meta: true}},
		window.Event{Kind: window.EventKeyDown, Key: "x", Code: "KeyX", Modifiers: window.Modifiers{Meta: true}},
		window.Event{Kind: window.EventKeyDown, Key: "v", Code: "KeyV", Modifiers: window.Modifiers{Meta: true}},
		window.Event{Kind: window.EventCompositionStart, Composing: true},
		window.Event{Kind: window.EventCompositionUpdate, Text: "に", Composing: true},
		window.Event{Kind: window.EventCompositionEnd, Text: "日本"},
		window.Event{Kind: window.EventTextInput, Text: "!"},
		window.Event{Kind: window.EventClose},
	)
	if err := window.RunBrowser(context.Background(), page, backend, window.ShellConfig{
		Title: "Gossamer native text test",
	}); err != nil {
		t.Fatal(err)
	}
	if got := backend.ClipboardText(); got != "hello" {
		t.Fatalf("Strand native clipboard = %q, want hello", got)
	}
	queue("assert", `
		const types = __nativeTextEvents.map(event => event.type).join(",");
		const expected = "keydown,keydown,beforeinput,input,keydown,beforeinput,input,compositionstart,compositionupdate,compositionend,beforeinput,input,beforeinput,input";
		if (types !== expected) throw new Error("native text event order diverged: " + types);
		const before = __nativeTextEvents.filter(event => event.type === "beforeinput");
		if (before.map(event => event.inputType).join(",") !== "deleteByCut,insertFromPaste,insertCompositionText,insertText")
			throw new Error("native input types diverged: " + JSON.stringify(before));
		if (before[1].data !== "hello" || before[2].data !== "日本" || before[3].data !== "!" ||
			document.getElementById("target").value !== "hello日本! world")
			throw new Error("native text data or value diverged: " + JSON.stringify(__nativeTextEvents));
		globalThis.__nativeTextEvents = undefined;
	`)
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("native text teardown ownership = %#v", ledger)
	}
}

func TestStrandHistoryTraversalRestoresCachedRealmsAndInvalidatesInactiveWrappers(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	client := staticParityDocumentLoader{document: `<!doctype html><html><body><p id="current">history document</p></body></html>`}
	page, err := browserRuntime.LoadPage(context.Background(), "https://gossamer.test/a", client)
	if err != nil {
		t.Fatal(err)
	}
	navigate := func(rawURL string) {
		t.Helper()
		navigation, navigateErr := page.Navigate(context.Background(), rawURL, client)
		if navigateErr != nil {
			t.Fatal(navigateErr)
		}
		if waitErr := page.WaitNavigation(context.Background(), navigation); waitErr != nil {
			t.Fatal(waitErr)
		}
	}
	navigate("https://gossamer.test/b")
	navigate("https://gossamer.test/c")
	cGeneration := page.DocumentGeneration()
	cID, found := page.Document().ElementByID("current")
	if !found {
		t.Fatal("Strand history document has no stable current element")
	}
	cHandle := browser.NodeHandle{Document: cGeneration, Node: cID}

	back, err := page.Back(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.WaitNavigation(context.Background(), back); err != nil {
		t.Fatal(err)
	}
	if got := page.URL().String(); got != "https://gossamer.test/b" {
		t.Fatalf("Strand back URL = %q", got)
	}
	if page.DocumentGeneration() == cGeneration {
		t.Fatal("Strand back traversal retained the C document generation")
	}
	if _, ok := page.Resolve(cHandle); ok {
		t.Fatal("Strand back traversal resolved a C wrapper handle")
	}
	forward, err := page.Forward(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.WaitNavigation(context.Background(), forward); err != nil {
		t.Fatal(err)
	}
	if page.DocumentGeneration() != cGeneration {
		t.Fatalf("Strand forward traversal generation = %d, want cached %d", page.DocumentGeneration(), cGeneration)
	}
	reload, err := page.Reload(context.Background(), client)
	if err != nil {
		t.Fatal(err)
	}
	if err := page.WaitNavigation(context.Background(), reload); err != nil {
		t.Fatal(err)
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	profile := engine.Profile()
	if profile.RealmsCreated != 5 || profile.RealmsCreated != profile.RealmsClosed {
		t.Fatalf("Strand history Realm lifecycle = %#v", profile)
	}
	if _, live := engine.LatestRealm(); live {
		t.Fatal("Strand history traversal retained a live Realm after Page close")
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("Strand history teardown ownership = %#v", ledger)
	}
}

func TestStrandGraphiteTabsOwnPageRealmLifecycle(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	client := staticParityDocumentLoader{document: `<!doctype html><html><body><p>tab document</p></body></html>`}
	initialPage, err := browserRuntime.LoadPage(context.Background(), "https://gossamer.test/first-tab", client)
	if err != nil {
		t.Fatal(err)
	}
	initialRealm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("initial tab did not create a live Strand Realm")
	}
	baseline := engine.Profile()

	var openedPage *browser.Page
	opener := func(ctx context.Context) (*browser.Page, error) {
		openedPage, err = browserRuntime.NewBlankPage(ctx)
		return openedPage, err
	}
	backend := &tabNavigationWaitBackend{
		MemoryBackend: window.NewMemoryBackend(),
		beforeNav: []window.Event{
			{Kind: window.EventKeyDown, Key: "t", Code: "KeyT", Modifiers: window.Modifiers{Meta: true}},
			{Kind: window.EventKeyDown, Key: "s", Code: "KeyS", Text: "second.gossamer.test/path"},
			{Kind: window.EventKeyDown, Key: "Enter", Code: "Enter"},
		},
		afterNav: []window.Event{
			{Kind: window.EventKeyDown, Key: "Tab", Code: "Tab", Modifiers: window.Modifiers{Ctrl: true}},
			{Kind: window.EventKeyDown, Key: "2", Code: "Digit2", Modifiers: window.Modifiers{Meta: true}},
			{Kind: window.EventKeyDown, Key: "w", Code: "KeyW", Modifiers: window.Modifiers{Meta: true}},
			{Kind: window.EventClose},
		},
		ready: func() bool {
			return openedPage != nil &&
				openedPage.URL() != nil &&
				openedPage.URL().Host == "second.gossamer.test" &&
				openedPage.Navigation().State == browser.NavigationComplete
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := window.RunBrowser(ctx, initialPage, backend, window.ShellConfig{
		Title: "Gossamer Strand tabs test", Loader: client, OpenTab: opener,
	}); err != nil {
		t.Fatal(err)
	}
	if openedPage == nil {
		t.Fatal("Graphite did not create a Page for Command-T")
	}
	if _, err := openedPage.Navigate(context.Background(), "https://closed.gossamer.test/", client); err != browser.ErrPageClosed {
		t.Fatalf("closed Strand tab navigation = %v, want ErrPageClosed", err)
	}
	afterTabClose := engine.Profile()
	if afterTabClose.RealmsCreated != baseline.RealmsCreated+2 || afterTabClose.RealmsClosed != baseline.RealmsClosed+2 {
		t.Fatalf("Strand tab open, navigation, and close Realm lifecycle = before %#v after %#v", baseline, afterTabClose)
	}
	if err := initialRealm.CollectGarbage(initialPage); err != nil {
		t.Fatal(err)
	}
	if err := initialPage.Close(); err != nil {
		t.Fatal(err)
	}
	profile := engine.Profile()
	if profile.RealmsCreated != profile.RealmsClosed {
		t.Fatalf("Strand tab final Realm lifecycle = %#v", profile)
	}
	if _, live := engine.LatestRealm(); live {
		t.Fatal("Strand tab lifecycle retained a live Realm")
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("Strand tab teardown ownership = %#v", ledger)
	}
}

func TestStrandFocusedWebPlatformSubsets(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://wpt.gossamer.test/", staticParityDocumentLoader{
		document: `<!doctype html><html><body>
			<main id="root"><button id="target">target</button></main>
			<form id="form"><input id="required" name="query" required><button id="submitter" name="commit" value="yes">go</button></form>
		</body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}

	cases := []struct {
		name   string
		source string
	}{
		{
			name: "dom-nodes",
			source: `
				(() => {
					const root = document.getElementById("root");
					const target = document.getElementById("target");
					const clone = root.cloneNode(true);
					if (!(root instanceof HTMLElement) || root.ownerDocument !== document ||
						document.querySelector("#target") !== target || !target.isConnected ||
						clone.isConnected || clone.firstChild === target || clone.textContent !== "target") {
						throw new Error("focused WPT DOM node subset failed");
					}
					const fragment = document.createDocumentFragment();
					fragment.append(clone);
					if (fragment.firstChild !== clone || clone.parentNode !== fragment) {
						throw new Error("focused WPT fragment subset failed");
					}
				})();
			`,
		},
		{
			name: "dom-events",
			source: `
				(() => {
					const root = document.getElementById("root");
					const target = document.getElementById("target");
					const order = [];
					root.addEventListener("wpt", event => order.push("capture:" + event.eventPhase), {capture: true});
					target.addEventListener("wpt", event => { order.push("target:" + event.eventPhase); event.preventDefault(); });
					root.addEventListener("wpt", event => order.push("bubble:" + event.eventPhase));
					const event = new Event("wpt", {bubbles: true, cancelable: true});
					if (target.dispatchEvent(event) || !event.defaultPrevented ||
						order.join(",") !== "capture:1,target:2,bubble:3") {
						throw new Error("focused WPT EventTarget subset failed: " + order.join(","));
					}
				})();
			`,
		},
		{
			name: "dom-collections",
			source: `
				(() => {
					const root = document.getElementById("root");
					const children = root.children;
					const node = document.createElement("span");
					node.id = "live";
					node.classList.add("one", "two");
					node.dataset.owner = "gossamer";
					root.append(node);
					if (root.children !== children || children.length !== 2 || children[1] !== node ||
						[...children].join("").indexOf("[object") === -1 ||
						node.className !== "one two" || node.dataset.owner !== "gossamer" ||
						node.getAttribute("data-owner") !== "gossamer") {
						throw new Error("focused WPT live collection subset failed");
					}
				})();
			`,
		},
		{
			name: "html-forms",
			source: `
				(() => {
					const form = document.getElementById("form");
					const input = document.getElementById("required");
					const submitter = document.getElementById("submitter");
					let invalid = 0;
					input.addEventListener("invalid", () => invalid++);
					if (form.checkValidity() || invalid !== 1) throw new Error("focused WPT validity subset failed");
					input.value = "regions";
					const data = new FormData(form, submitter);
					data.append("queue", "arc");
					if (!form.checkValidity() || data.get("query") !== "regions" || data.get("commit") !== "yes" ||
						JSON.stringify([...data]) !== JSON.stringify([["query", "regions"], ["commit", "yes"], ["queue", "arc"]])) {
						throw new Error("focused WPT FormData subset failed");
					}
				})();
			`,
		},
	}

	for _, testCase := range cases {
		if _, err := page.QueueScript(browser.ScriptSource{
			URL:    "https://wpt.gossamer.test/" + testCase.name + ".js",
			Source: testCase.source,
		}); err != nil {
			t.Fatalf("queue %s: %v", testCase.name, err)
		}
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run %s: %v", testCase.name, err)
		}
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("drain focused WPT subset tasks: %v", err)
		}
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatalf("CollectGarbage: %v", err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("focused WPT teardown ownership = %#v", ledger)
	}
}

func TestStrandReplacementSubmissionLeakAndPerformanceGate(t *testing.T) {
	t.Parallel()

	const (
		submissionCycles  = 25
		replacementCycles = 100
		wallBudget        = 30 * time.Second
	)

	started := time.Now()
	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()
	ctx, cancel := context.WithTimeout(context.Background(), wallBudget)
	defer cancel()
	document := `<!doctype html><html><body>
		<form id="gate" action="/gate-next">
			<input name="cycle" value="native">
			<button id="submit" name="commit" value="yes">go</button>
		</form>
		<p>replacement gate</p>
	</body></html>`
	client := staticParityDocumentLoader{document: document}
	page, err := browserRuntime.LoadPage(ctx, "https://gate.gossamer.test/start", client)
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	page.SetFormNavigationLoader(client)

	for cycle := 0; cycle < submissionCycles; cycle++ {
		if cycle%5 == 0 {
			realm, ok := engine.LatestRealm()
			if !ok {
				t.Fatal("submission gate lost the live Realm")
			}
			if err := realm.CollectGarbage(page); err != nil {
				t.Fatalf("submission GC %d: %v", cycle, err)
			}
		}
		if _, err := page.QueueScript(browser.ScriptSource{
			URL: "https://gate.gossamer.test/submit.js",
			Source: `document.getElementById("gate").requestSubmit(
				document.getElementById("submit")
			);`,
		}); err != nil {
			t.Fatalf("queue submission %d: %v", cycle, err)
		}
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run submission %d: %v", cycle, err)
		}
		navigation := page.Navigation().ID
		if err := page.WaitNavigation(ctx, navigation); err != nil {
			t.Fatalf("wait submission %d: %v", cycle, err)
		}
	}

	for cycle := 0; cycle < replacementCycles; cycle++ {
		if cycle%25 == 0 {
			realm, ok := engine.LatestRealm()
			if !ok {
				t.Fatal("replacement gate lost the live Realm")
			}
			if err := realm.CollectGarbage(page); err != nil {
				t.Fatalf("replacement GC %d: %v", cycle, err)
			}
		}
		navigation, err := page.Navigate(
			ctx,
			fmt.Sprintf("https://gate.gossamer.test/replacement/%d", cycle),
			client,
		)
		if err != nil {
			t.Fatalf("navigate replacement %d: %v", cycle, err)
		}
		if err := page.WaitNavigation(ctx, navigation); err != nil {
			t.Fatalf("wait replacement %d: %v", cycle, err)
		}
	}

	history, current := page.History()
	if current != len(history)-1 || len(history) < submissionCycles+replacementCycles+1 {
		t.Fatalf("replacement history length=%d current=%d", len(history), current)
	}
	latest, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("gate has no final Realm")
	}
	if err := latest.CollectGarbage(page); err != nil {
		t.Fatalf("final forced GC: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}

	profile := engine.Profile()
	if profile.RealmsCreated != profile.RealmsClosed || profile.LiveRealms != 0 || profile.RealmsCreated < submissionCycles+replacementCycles+2 {
		t.Fatalf("Realm teardown profile = %#v", profile)
	}
	if profile.Evaluations < submissionCycles {
		t.Fatalf("gate did not exercise script evaluation: %#v", profile)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("replacement gate ownership = %#v", ledger)
	}
	if elapsed := time.Since(started); elapsed > wallBudget {
		t.Fatalf("replacement gate took %s, budget %s", elapsed, wallBudget)
	}
}

type tabNavigationWaitBackend struct {
	*window.MemoryBackend
	beforeNav []window.Event
	afterNav  []window.Event
	ready     func() bool
}

func (backend *tabNavigationWaitBackend) NextEvent(ctx context.Context) (window.Event, error) {
	if len(backend.beforeNav) > 0 {
		event := backend.beforeNav[0]
		backend.beforeNav = backend.beforeNav[1:]
		return event, nil
	}
	if !backend.ready() {
		timer := time.NewTimer(time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return window.Event{}, ctx.Err()
		case <-timer.C:
			return window.Event{Kind: window.EventNone}, nil
		}
	}
	if len(backend.afterNav) > 0 {
		event := backend.afterNav[0]
		backend.afterNav = backend.afterNav[1:]
		return event, nil
	}
	return window.Event{Kind: window.EventClose}, nil
}

type strandSocketDocumentLoader struct{}

func (strandSocketDocumentLoader) Load(_ context.Context, rawURL string) (*loader.Response, error) {
	location, _ := url.Parse(rawURL)
	return &loader.Response{
		URL: location, StatusCode: http.StatusOK, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(`<!doctype html><html><body><div id="result">pending</div><script>
const socket = new WebSocket("/socket", "chat");
socket.onopen = function () { document.getElementById("result").textContent = "open"; socket.send("ping"); };
socket.addEventListener("message", function (event) { document.getElementById("result").textContent = event.data; socket.close(1000, "done"); });
socket.onclose = function (event) { document.getElementById("result").textContent += ":" + event.code + ":" + event.reason; };
</script></body></html>`)),
	}, nil
}

type strandScriptWebSocketDialer struct{ connection *strandScriptWebSocket }

func (dialer strandScriptWebSocketDialer) Dial(_ context.Context, _ string, _ []string, _ http.Header) (browser.WebSocketConnection, error) {
	return dialer.connection, nil
}

type strandScriptWebSocketItem struct {
	message browser.WebSocketMessageType
	data    []byte
	err     error
}

type strandScriptWebSocket struct {
	reads  chan strandScriptWebSocketItem
	writes chan strandScriptWebSocketItem
}

func newStrandScriptWebSocket() *strandScriptWebSocket {
	return &strandScriptWebSocket{reads: make(chan strandScriptWebSocketItem, 4), writes: make(chan strandScriptWebSocketItem, 4)}
}

func (connection *strandScriptWebSocket) Read(ctx context.Context) (browser.WebSocketMessageType, []byte, error) {
	select {
	case item := <-connection.reads:
		return item.message, item.data, item.err
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	}
}

func (connection *strandScriptWebSocket) Write(_ context.Context, message browser.WebSocketMessageType, data []byte) error {
	connection.writes <- strandScriptWebSocketItem{message: message, data: append([]byte(nil), data...)}
	return nil
}

func (*strandScriptWebSocket) Close(_ uint16, _ string) error { return nil }
func (*strandScriptWebSocket) Protocol() string               { return "chat" }

type strandStorageLoader struct {
	*loader.Loader
	mutex sync.Mutex
	loads int
}

func (client *strandStorageLoader) Load(_ context.Context, rawURL string) (*loader.Response, error) {
	client.mutex.Lock()
	client.loads++
	load := client.loads
	client.mutex.Unlock()
	location, _ := url.Parse(rawURL)
	script := `localStorage.setItem("local", "local"); sessionStorage.setItem("session", "session"); document.cookie = "identity=strand; Path=/";`
	if load > 1 {
		script = `const firstKey = localStorage.key(0); document.getElementById("result").textContent = localStorage.getItem("local") + ":" + sessionStorage.getItem("session") + ":" + String(document.cookie.indexOf("identity=strand") >= 0) + ":" + String(localStorage.length === 1 && firstKey === "local");`
	}
	return &loader.Response{
		URL: location, StatusCode: http.StatusOK, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(`<!doctype html><html><body><div id="result"></div><script>` + script + `</script></body></html>`)),
	}, nil
}

type strandFetchLoader struct {
	mutex    sync.Mutex
	requests []loader.Request
	session  bool
}

func (client *strandFetchLoader) Load(_ context.Context, rawURL string) (*loader.Response, error) {
	location, _ := url.Parse(rawURL)
	return &loader.Response{
		URL: location, StatusCode: http.StatusOK, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(`<!doctype html><html><body><div id="result">pending</div><script>
const headers = new Headers({"X-Test": "yes"});
headers.append("X-List", "1");
headers.append("X-List", "2");
fetch("/api", {method: "POST", headers, body: "payload"}).then(response => {
  if (!response.ok || response.status !== 201 || response.headers.get("content-type") !== "application/json") throw new Error("bad metadata");
  return response.clone().json();
}).then(data => fetch("/session").then(response => response.text()).then(session => {
  document.getElementById("result").textContent = data.answer + ":" + session + ":" + headers.get("x-list");
}));
</script></body></html>`)),
	}, nil
}

func (client *strandFetchLoader) Do(_ context.Context, request loader.Request) (*loader.Response, error) {
	client.mutex.Lock()
	client.requests = append(client.requests, request)
	location, _ := url.Parse(request.URL)
	status, contentType, body := http.StatusOK, "", ""
	switch location.Path {
	case "/api":
		client.session = true
		status, contentType, body = http.StatusCreated, "application/json", `{"answer":42}`
	case "/session":
		if client.session {
			body = "strand"
		} else {
			status, body = http.StatusUnauthorized, "missing"
		}
	}
	client.mutex.Unlock()
	header := make(http.Header)
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	return &loader.Response{URL: location, StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
}
