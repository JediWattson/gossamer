package engineparity

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/nativeengine"
	"github.com/JediWattson/gossamer/internal/render"
)

type staticParityDocumentLoader struct {
	document string
}

func (client staticParityDocumentLoader) Load(_ context.Context, rawURL string) (*loader.Response, error) {
	location, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	return &loader.Response{
		URL:        location,
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body:       io.NopCloser(strings.NewReader(client.document)),
	}, nil
}

type countingParityHistoryLoader struct {
	mutex     sync.Mutex
	documents map[string]string
	loads     map[string]int
}

func (client *countingParityHistoryLoader) Load(_ context.Context, rawURL string) (*loader.Response, error) {
	location, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	client.mutex.Lock()
	if client.loads == nil {
		client.loads = make(map[string]int)
	}
	client.loads[location.Path]++
	document := client.documents[location.Path]
	client.mutex.Unlock()
	return &loader.Response{
		URL:        location,
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body:       io.NopCloser(strings.NewReader(document)),
	}, nil
}

func (client *countingParityHistoryLoader) loadCount(path string) int {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	return client.loads[path]
}

func parityFrameContainsText(frame *render.Frame, needle string) bool {
	if frame == nil {
		return false
	}
	for _, command := range frame.DisplayList.Commands {
		if command.Kind == render.DrawTextCommand && strings.Contains(command.Text, needle) {
			return true
		}
	}
	return false
}

func TestStrandBackForwardCacheRestoresRealmRegionAndPersistedEvents(t *testing.T) {
	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer func() {
		if err := browserRuntime.Close(); err != nil {
			t.Errorf("Close browser: %v", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := &countingParityHistoryLoader{documents: map[string]string{
		"/a": `<!doctype html><html><body><main id="state">A</main></body></html>`,
		"/b": `<!doctype html><html><body><main>B</main></body></html>`,
	}}
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/a", client)
	if err != nil {
		t.Fatalf("LoadPage A: %v", err)
	}
	aRealm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no A realm")
	}
	if !aRealm.BFCacheEligible() {
		t.Fatal("fresh Strand realm should be BFCache-eligible")
	}
	aGeneration := page.DocumentGeneration()
	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/a/cache.js",
		Source: `
			globalThis.__cacheToken = {identity: 42};
			globalThis.__cacheEvents = [];
			document.getElementById("state").textContent = "A mutated";
			addEventListener("pagehide", event => __cacheEvents.push("pagehide:" + event.persisted));
			addEventListener("pageshow", event => __cacheEvents.push("pageshow:" + event.persisted));
		`,
	}); err != nil {
		t.Fatalf("QueueScript A state: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run A state: %v", err)
	}

	navigation, err := page.Navigate(ctx, "https://gossamer.test/b", client)
	if err != nil {
		t.Fatalf("Navigate B: %v", err)
	}
	if err := page.WaitNavigation(ctx, navigation); err != nil {
		t.Fatalf("WaitNavigation B: %v", err)
	}
	if page.BackForwardCacheSize() != 1 {
		t.Fatalf("cache size after A -> B = %d, want 1", page.BackForwardCacheSize())
	}
	// Trigger a checkpoint GC on active Page B to prove region-scoped
	// collection does not disturb BFCache-suspended Page A's regions.
	if bRealm, ok := engine.LatestRealm(); !ok || bRealm == aRealm {
		t.Fatal("expected distinct B realm")
	} else if err := bRealm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage on B while A is BFCached: %v", err)
	}

	back, err := page.Back(ctx, nil)
	if err != nil {
		t.Fatalf("Back: %v", err)
	}
	if err := page.WaitNavigation(ctx, back); err != nil {
		t.Fatalf("WaitNavigation back: %v", err)
	}
	if page.DocumentGeneration() != aGeneration {
		t.Fatalf("restored A generation = %d, want %d", page.DocumentGeneration(), aGeneration)
	}
	if got := client.loadCount("/a"); got != 1 {
		t.Fatalf("A network loads = %d, want 1", got)
	}
	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/a/assert-cache.js",
		Source: `
			if (__cacheToken.identity !== 42 || document.getElementById("state").textContent !== "A mutated" ||
				__cacheEvents.join("|") !== "pagehide:true|pageshow:true") {
				throw new Error("restored A realm/DOM/event state mismatch: " + __cacheEvents.join("|"));
			}
		`,
	}); err != nil {
		t.Fatalf("QueueScript restored assertion: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run restored assertion: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if profile := engine.Profile(); profile.RealmsCreated != profile.RealmsClosed {
		t.Fatalf("Strand realms after BFCache teardown created=%d closed=%d", profile.RealmsCreated, profile.RealmsClosed)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("BFCache Strand teardown ownership = %#v", ledger)
	}
}

func TestStrandBackForwardCacheRejectsBeforeUnloadAndActiveTimer(t *testing.T) {
	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer func() {
		if err := browserRuntime.Close(); err != nil {
			t.Errorf("Close browser: %v", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/elig", staticParityDocumentLoader{
		document: `<!doctype html><html><body>elig</body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("missing realm")
	}
	run := func(name, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{URL: "https://gossamer.test/" + name + ".js", Source: source}); err != nil {
			t.Fatalf("QueueScript %s: %v", name, err)
		}
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne %s: %v", name, err)
		}
	}
	if !realm.BFCacheEligible() {
		t.Fatal("expected initial realm to be BFCache-eligible")
	}
	run("add-beforeunload", `
		globalThis.__onBeforeUnload = () => {};
		addEventListener("beforeunload", __onBeforeUnload);
	`)
	if realm.BFCacheEligible() {
		t.Fatal("realm with beforeunload listener must not be BFCache-eligible")
	}
	run("remove-beforeunload", `removeEventListener("beforeunload", __onBeforeUnload);`)
	if !realm.BFCacheEligible() {
		t.Fatal("realm after removing beforeunload listener should be BFCache-eligible")
	}
	run("add-timer", `globalThis.__tid = setTimeout(() => {}, 60000);`)
	if realm.BFCacheEligible() {
		t.Fatal("realm with active timer must not be BFCache-eligible")
	}
	run("clear-timer", `clearTimeout(__tid);`)
	if !realm.BFCacheEligible() {
		t.Fatal("realm after clearing timer should be BFCache-eligible")
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if realm.BFCacheEligible() {
		t.Fatal("closed realm must not be BFCache-eligible")
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("BFCache eligibility teardown ownership = %#v", ledger)
	}
}

func TestStrandNavigationLifecycleCancellationAndOrdering(t *testing.T) {
	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer func() {
		if err := browserRuntime.Close(); err != nil {
			t.Errorf("Close browser: %v", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/lifecycle/start", staticParityDocumentLoader{
		document: `<!doctype html><html><body>departure</body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	oldRealm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no departure realm")
	}
	generation := page.DocumentGeneration()
	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/lifecycle/setup.js",
		Source: `
			globalThis.__cancelDeparture = true;
			addEventListener("beforeunload", event => {
				if (__cancelDeparture) event.preventDefault();
			});
			addEventListener("pagehide", event => {
				const events = history.state?.events || [];
				events.push("pagehide:" + event.persisted);
				history.replaceState({events}, "", "");
			});
			addEventListener("unload", () => {
				const events = history.state?.events || [];
				events.push("unload");
				history.replaceState({events}, "", "");
			});
		`,
	}); err != nil {
		t.Fatalf("QueueScript setup: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run setup: %v", err)
	}

	destination := staticParityDocumentLoader{document: `<!doctype html><html><body>
		<script>globalThis.__arrivalEvents=[]; addEventListener("pageshow", event => __arrivalEvents.push("pageshow:" + event.persisted));</script>
		arrival
	</body></html>`}
	canceledNavigation, err := page.Navigate(ctx, "https://gossamer.test/lifecycle/next", destination)
	if err != nil {
		t.Fatalf("Navigate canceled candidate: %v", err)
	}
	if err := page.WaitNavigation(ctx, canceledNavigation); !errors.Is(err, browser.ErrNavigationCanceled) {
		t.Fatalf("canceled navigation error = %v", err)
	}
	if page.DocumentGeneration() != generation || page.URL().String() != "https://gossamer.test/lifecycle/start" {
		t.Fatalf("canceled navigation replaced page generation=%d URL=%q", page.DocumentGeneration(), page.URL())
	}
	if snapshot := page.SessionHistorySnapshot(); snapshot.Length != 1 || snapshot.StateJSON != "null" {
		t.Fatalf("canceled navigation history = %#v", snapshot)
	}
	if _, err := page.QueueScript(browser.ScriptSource{
		URL:    "https://gossamer.test/lifecycle/allow.js",
		Source: `globalThis.__cancelDeparture = false`,
	}); err != nil {
		t.Fatalf("QueueScript allow departure: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run allow departure: %v", err)
	}

	navigation, err := page.Navigate(ctx, "https://gossamer.test/lifecycle/next", destination)
	if err != nil {
		t.Fatalf("Navigate allowed candidate: %v", err)
	}
	if err := page.WaitNavigation(ctx, navigation); err != nil {
		t.Fatalf("allowed navigation: %v", err)
	}
	entries, current := page.History()
	if current != 1 || len(entries) != 2 || entries[0].StateJSON != `{"events":["pagehide:false","unload"]}` {
		t.Fatalf("departure lifecycle history = %#v current=%d", entries, current)
	}
	if !oldRealm.Profile().Closed {
		t.Fatal("departed Strand realm was not closed after navigation")
	}
	if _, err := page.QueueScript(browser.ScriptSource{
		URL:    "https://gossamer.test/lifecycle/assert.js",
		Source: `if (__arrivalEvents.join("|") !== "pageshow:false") throw new Error("pageshow lifecycle mismatch: " + __arrivalEvents);`,
	}); err != nil {
		t.Fatalf("QueueScript arrival assertion: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run arrival assertion: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("navigation lifecycle teardown ownership = %#v", ledger)
	}
}

func TestStrandSessionHistoryLocationAndWindowEvents(t *testing.T) {
	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer func() {
		if err := browserRuntime.Close(); err != nil {
			t.Errorf("Close browser: %v", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(
		ctx,
		"https://gossamer.test/history?base=1#start",
		staticParityDocumentLoader{document: `<!doctype html><html><body><main>history</main></body></html>`},
	)
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no history realm")
	}
	generation := page.DocumentGeneration()

	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/history/setup.js",
		Source: `
			if (history !== window.history || location !== window.location ||
				document.location !== location || !(history instanceof History) ||
				!(location instanceof Location)) {
				throw new Error("History/Location identity or prototype mismatch");
			}
			if (location.href !== "https://gossamer.test/history?base=1#start" ||
				location.origin !== "https://gossamer.test" ||
				location.protocol !== "https:" || location.host !== "gossamer.test" ||
				location.hostname !== "gossamer.test" || location.port !== "" ||
				location.pathname !== "/history" || location.search !== "?base=1" ||
				location.hash !== "#start" || String(location) !== location.href) {
				throw new Error("Location component mismatch");
			}
			let circular = {}; circular.self = circular;
			try { history.pushState(circular, "", ""); throw new Error("missing DataCloneError"); }
			catch (error) { if (error.name !== "DataCloneError") throw error; }
			try { history.pushState(null, "", "https://other.test/"); throw new Error("missing SecurityError"); }
			catch (error) { if (error.name !== "SecurityError") throw error; }
			globalThis.__historyEvents = [];
			addEventListener("popstate", event => {
				if (event.target !== window || event.currentTarget !== window) throw new Error("popstate Window target mismatch");
				__historyEvents.push("pop:" + event.state.step);
			});
			window.addEventListener("hashchange", event => {
				if (event.target !== window || event.currentTarget !== window) throw new Error("hashchange Window target mismatch");
				__historyEvents.push("hash:" + event.oldURL + ">" + event.newURL);
			});
			history.pushState({step: 1}, "", "?route=one#one");
			history.pushState({step: 2}, "", "#two");
			if (history.length !== 3 || history.state.step !== 2 ||
				location.href !== "https://gossamer.test/history?route=one#two") {
				throw new Error("pushState did not synchronously update live state");
			}
			history.back();
		`,
	}); err != nil {
		t.Fatalf("QueueScript setup: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run setup: %v", err)
	}
	navigation := page.Navigation().ID
	if navigation == 0 {
		t.Fatal("history.back did not schedule traversal")
	}
	if err := page.WaitNavigation(ctx, navigation); err != nil {
		t.Fatalf("WaitNavigation(back): %v", err)
	}
	if page.DocumentGeneration() != generation {
		t.Fatal("same-document Strand history traversal replaced the document generation")
	}

	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/history/assert.js",
		Source: `
			const expected = [
				"pop:1",
				"hash:https://gossamer.test/history?route=one#two>https://gossamer.test/history?route=one#one",
			];
			if (__historyEvents.length !== expected.length ||
				__historyEvents.some((value, index) => value !== expected[index])) {
				throw new Error("history event order mismatch: " + __historyEvents.join("|"));
			}
			if (history.state.step !== 1 || location.hash !== "#one" ||
				history.scrollRestoration !== "auto") {
				throw new Error("traversal did not restore live History/Location state");
			}
			history.scrollRestoration = "manual";
			if (history.scrollRestoration !== "manual") throw new Error("scrollRestoration setter failed");
		`,
	}); err != nil {
		t.Fatalf("QueueScript assertions: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run assertions: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("session-history teardown ownership = %#v", ledger)
	}
}

func TestStrandResizeAndIntersectionObserversRetainTargetsAndTeardown(t *testing.T) {
	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	page, err := browserRuntime.LoadPage(context.Background(), "https://gossamer.test/observers", staticParityDocumentLoader{
		document: `<!doctype html><html><body style="margin:0"><div style="height:120px"></div><div id="target" style="display:block;width:40px;height:20px">target</div><div style="height:120px"></div></body></html>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := page.SetViewport(render.Viewport{Width: 200, Height: 100}); err != nil {
		t.Fatal(err)
	}
	runOne := func(label string) {
		t.Helper()
		if err := page.Realm.RunOne(context.Background()); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	drain := func(label string) {
		t.Helper()
		for attempt := 0; attempt < 32 && page.Realm.Tasks.Len() != 0; attempt++ {
			runOne(label)
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}
	queue := func(label, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{URL: "https://gossamer.test/observers/" + label + ".js", Source: source}); err != nil {
			t.Fatal(err)
		}
		runOne(label)
	}

	queue("observe", `
		globalThis.__resizeEntries = [];
		globalThis.__intersectionEntries = [];
		globalThis.__observedTarget = document.getElementById("target");
		globalThis.__resizeObserver = new ResizeObserver((entries, observer) => {
			if (observer !== __resizeObserver) throw new Error("ResizeObserver callback identity failed");
			for (const entry of entries) {
				if ((__observedTarget !== undefined && entry.target !== __observedTarget) || !(entry.contentRect instanceof DOMRect) ||
					entry.contentBoxSize[0].inlineSize !== entry.contentRect.width ||
					entry.borderBoxSize.length !== 1) {
					throw new Error("ResizeObserverEntry shape failed");
				}
				__resizeEntries.push([entry.contentRect.width, entry.contentRect.height]);
			}
		});
		globalThis.__intersectionObserver = new IntersectionObserver((entries, observer) => {
			if (observer !== __intersectionObserver) throw new Error("IntersectionObserver callback identity failed");
			for (const entry of entries) {
				if ((__observedTarget !== undefined && entry.target !== __observedTarget) || !(entry.boundingClientRect instanceof DOMRect) ||
					!(entry.rootBounds instanceof DOMRect) || !(entry.intersectionRect instanceof DOMRect)) {
					throw new Error("IntersectionObserverEntry shape failed");
				}
				__intersectionEntries.push([entry.isIntersecting, entry.intersectionRatio, entry.time]);
			}
		}, {threshold: [0, 0.5, 1]});
		if (__intersectionObserver.root !== null ||
			__intersectionObserver.rootMargin !== "0px 0px 0px 0px" ||
			__intersectionObserver.thresholds.join(",") !== "0,0.5,1") {
			throw new Error("IntersectionObserver option reflection failed");
		}
		__resizeObserver.observe(__observedTarget);
		__intersectionObserver.observe(__observedTarget);
	`)
	queue("assert-initial", `
		if (__resizeEntries.length !== 1 || __resizeEntries[0][0] !== 40 || __resizeEntries[0][1] !== 20 ||
			__intersectionEntries.length !== 1 || __intersectionEntries[0][0] !== false ||
			__resizeObserver.takeRecords().length !== 0 || __intersectionObserver.takeRecords().length !== 0) {
			throw new Error("initial observer delivery failed: resize=" + JSON.stringify(__resizeEntries) + " io=" + JSON.stringify(__intersectionEntries));
		}
		__observedTarget.style.width = "80px";
		__observedTarget.style.height = "30px";
	`)
	queue("assert-resize", `
		if (__resizeEntries.length !== 2 || __resizeEntries[1][0] !== 80 || __resizeEntries[1][1] !== 30) {
			throw new Error("resize observer did not see same-task geometry: " + JSON.stringify(__resizeEntries));
		}
		__observedTarget.scrollIntoView();
	`)
	drain("observer scroll and render")
	queue("assert-intersection", `
		const last = __intersectionEntries[__intersectionEntries.length - 1];
		if (__intersectionEntries.length < 2 || last[0] !== true || last[1] <= 0 || last[2] < 0) {
			throw new Error("intersection observer did not follow root scrolling: " + JSON.stringify(__intersectionEntries));
		}
		__observedTarget.remove();
		globalThis.__observedTarget = undefined;
	`)
	if realm, ok := engine.LatestRealm(); !ok {
		t.Fatal("observer realm missing")
	} else if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with observer-only target: %v", err)
	}
	queue("disconnect", `
		__resizeObserver.disconnect();
		__intersectionObserver.disconnect();
		globalThis.__resizeObserver = undefined;
		globalThis.__intersectionObserver = undefined;
		globalThis.__resizeEntries = undefined;
		globalThis.__intersectionEntries = undefined;
	`)
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatalf("CollectGarbage after observer disconnect: %v", err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("layout observer teardown ownership = %#v", ledger)
	}
}

func TestStrandAnimationFramesPerformanceClockAndViewportResize(t *testing.T) {
	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatal(err)
	}
	defer browserRuntime.Close()
	page, err := browserRuntime.LoadPage(context.Background(), "https://gossamer.test/animation", staticParityDocumentLoader{
		document: `<!doctype html><html><body style="margin:0"><div id="target" style="display:block;width:10px;height:10px"></div></body></html>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	runOne := func(label string) {
		t.Helper()
		if err := page.Realm.RunOne(context.Background()); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	drain := func(label string) {
		t.Helper()
		for attempt := 0; attempt < 32 && page.Realm.Tasks.Len() != 0; attempt++ {
			runOne(label)
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}
	queue := func(label, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{URL: "https://gossamer.test/" + label + ".js", Source: source}); err != nil {
			t.Fatal(err)
		}
		runOne(label)
	}

	queue("schedule-animation", `
		globalThis.__frameTimes = [];
		globalThis.__frameMicrotasks = 0;
		const before = performance.now();
		const canceled = requestAnimationFrame(() => { throw new Error("canceled frame ran"); });
		cancelAnimationFrame(canceled);
		requestAnimationFrame(timestamp => {
			__frameTimes.push(timestamp);
			document.getElementById("target").style.width = "40px";
			queueMicrotask(() => __frameMicrotasks++);
		});
		requestAnimationFrame(timestamp => __frameTimes.push(timestamp));
		if (performance.now() < before || __frameTimes.length !== 0) {
			throw new Error("performance clock or frame scheduling was synchronous");
		}
	`)
	drain("animation batch and render")
	queue("assert-animation", `
		if (__frameTimes.length !== 2 || __frameTimes[0] !== __frameTimes[1] ||
			__frameTimes[0] <= 0 || __frameMicrotasks !== 1 ||
			document.getElementById("target").getBoundingClientRect().width !== 40) {
			throw new Error("animation batch, microtask, or frame render failed");
		}
		globalThis.__resizeEvents = 0;
		globalThis.__resizeFrameWidth = 0;
		document.documentElement.addEventListener("resize", () => {
			__resizeEvents++;
			requestAnimationFrame(() => { __resizeFrameWidth = innerWidth; });
		});
	`)
	if _, err := page.QueueViewportResize(render.Viewport{Width: 640, Height: 360}); err != nil {
		t.Fatal(err)
	}
	drain("viewport resize, animation, and render")
	queue("assert-resize", `
		if (__resizeEvents !== 1 || __resizeFrameWidth !== 640 || innerHeight !== 360) {
			throw new Error("viewport resize ordering failed");
		}
	`)
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("animation teardown ownership = %#v", ledger)
	}
}

func TestStrandBootsHTTPViteShapedProductionReactPage(t *testing.T) {
	files := make(map[string][]byte)
	for route, path := range map[string]string{
		"/":                                  "../v8engine/testdata/vite-react/index.html",
		"/assets/react-19.2.7.production.js": "../v8engine/testdata/react-19.2.7.production.js",
		"/src/defer.js":                      "../v8engine/testdata/vite-react/src/defer.js",
		"/src/main.js":                       "../v8engine/testdata/vite-react/src/main.js",
		"/src/App.js":                        "../v8engine/testdata/vite-react/src/App.js",
	} {
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read production fixture %s: %v", path, err)
		}
		files[route] = contents
	}
	var requestMutex sync.Mutex
	requests := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestMutex.Lock()
		requests[request.URL.Path]++
		requestMutex.Unlock()
		contents, found := files[request.URL.Path]
		if !found {
			http.NotFound(writer, request)
			return
		}
		if request.URL.Path == "/" {
			writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		} else {
			writer.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		_, _ = writer.Write(contents)
	}))
	defer server.Close()

	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, server.URL+"/", loader.New(server.Client()))
	if err != nil {
		t.Fatalf("LoadPage production React fixture: %v", err)
	}
	if snapshot := page.Navigation(); snapshot.State != browser.NavigationComplete ||
		snapshot.ScriptsTotal != 5 || snapshot.ScriptsPending != 0 || snapshot.ScriptsFailed != 0 {
		t.Fatalf("production React navigation = %#v", snapshot)
	}
	if !parityFrameContainsText(page.Frame(), "Gossamer production React") ||
		!parityFrameContainsText(page.Frame(), "Count") {
		t.Fatal("production React module commit did not reach the final navigation frame")
	}
	requestMutex.Lock()
	mainRequests := requests["/src/main.js"]
	appRequests := requests["/src/App.js"]
	requestMutex.Unlock()
	if mainRequests != 1 || appRequests != 1 {
		t.Fatalf("module graph HTTP requests main=%d app=%d, want one cached request each", mainRequests, appRequests)
	}

	assertScript := func(label, source string) {
		t.Helper()
		if _, queueErr := page.QueueScript(browser.ScriptSource{
			URL: server.URL + "/assert-" + label + ".js", Source: source,
		}); queueErr != nil {
			t.Fatalf("queue %s: %v", label, queueErr)
		}
		for page.Realm.Tasks.Len() != 0 {
			if runErr := page.Realm.RunOne(ctx); runErr != nil {
				t.Fatalf("run %s: %v", label, runErr)
			}
		}
	}
	assertScript("boot", `
		if (document.readyState !== "complete")
			throw new Error("document did not reach complete: " + document.readyState);
		const expected = "inline:loading,defer:interactive,module:interactive,DOMContentLoaded:interactive,load:complete";
		if (__gossamerBootOrder.join(",") !== expected)
			throw new Error("lifecycle order diverged: " + __gossamerBootOrder.join(","));
		if (__gossamerModuleRuns !== 1)
			throw new Error("duplicate module tag re-evaluated its cached module: " + __gossamerModuleRuns);
		if (document.getElementById("production-app").dataset.count !== "0")
			throw new Error("production React initial state did not commit");
	`)

	buttonID, found := page.Document().ElementByID("production-increment")
	if !found {
		t.Fatal("production React button is not connected")
	}
	if _, err := page.QueueInputEvent(browser.InputEvent{
		Type: browser.InputClick,
		Target: browser.NodeHandle{
			Document: page.DocumentGeneration(),
			Node:     buttonID,
		},
	}); err != nil {
		t.Fatalf("queue production React click: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("dispatch production React click: %v", err)
		}
	}
	appID, found := page.Document().ElementByID("production-app")
	if !found {
		t.Fatal("production React app disappeared after its update")
	}
	if count, present, err := page.Document().GetAttribute(appID, "data-count"); err != nil || !present || count != "1" {
		t.Fatalf("production React count = %q, present=%t, err=%v", count, present, err)
	}
	buttonText, err := page.Document().TextContent(buttonID)
	if err != nil || strings.TrimSpace(buttonText) != "Count 1" {
		t.Fatalf("production React button text = %q, err=%v", buttonText, err)
	}

	assertScript("unmount", `
		ReactDOM.flushSync(() => __gossamerReactRoot.unmount());
		globalThis.__gossamerReactRoot = undefined;
		globalThis.__gossamerBootOrder = undefined;
		if (document.getElementById("root").childNodes.length !== 0)
			throw new Error("production React unmount left native children connected");
	`)
	realm, live := engine.LatestRealm()
	if !live {
		t.Fatal("production React realm disappeared before teardown")
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after production React unmount: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("close production React page: %v", err)
	}
	if _, live := engine.LatestRealm(); live {
		t.Fatal("production React realm remained registered after page close")
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("production React teardown ownership = %#v", ledger)
	}
}
