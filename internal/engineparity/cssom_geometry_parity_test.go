package engineparity

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/nativeengine"
)

func TestStrandDocumentTitleFeedsLiveTabMetadata(t *testing.T) {
	t.Parallel()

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
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/app/index.html", staticParityDocumentLoader{
		document: `<!doctype html><html><head><base href="/assets/"><link rel="icon" href="app.png"></head><body></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no presentation realm")
	}
	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/app/title.js",
		Source: `
			if (document.title !== "") throw new Error("unexpected initial title");
			document.title = "  Live   Gossamer App  ";
			if (document.title !== "Live Gossamer App") throw new Error("document.title is not live");
			const title = document.querySelector("title");
			if (!title || title.textContent !== "  Live   Gossamer App  ") throw new Error("title element was not created");
		`,
	}); err != nil {
		t.Fatalf("QueueScript: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run title script: %v", err)
	}
	metadata := page.Metadata()
	if metadata.Title != "Live Gossamer App" {
		t.Fatalf("tab metadata title = %q", metadata.Title)
	}
	if metadata.FaviconURL == nil || metadata.FaviconURL.String() != "https://gossamer.test/assets/app.png" {
		t.Fatalf("tab metadata favicon = %v", metadata.FaviconURL)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("presentation teardown ownership = %#v", ledger)
	}
}

func TestStrandGridComputedStyleAndGeometryStayLive(t *testing.T) {
	t.Parallel()
	runStrandDocumentScript(
		t,
		"grid-layout",
		`<!doctype html><html><body style="margin:0"><section id="grid" style="display:grid;width:300px;grid-template-columns:50px 1fr 2fr;grid-template-rows:40px;grid-auto-rows:20px;grid-auto-flow:row dense;gap:10px"><div id="first" style="grid-column:1 / span 2"></div><div id="second"></div></section></body></html>`,
		`
			(() => {
				const grid = document.getElementById("grid");
				const first = document.getElementById("first");
				const second = document.getElementById("second");
				const retained = getComputedStyle(grid);
				if (retained.display !== "grid" || retained.gridTemplateColumns !== "50px 76.66666666666667px 153.33333333333334px" ||
					retained.gridTemplateRows !== "40px" || retained.gridAutoRows !== "20px" ||
					retained.gridAutoFlow !== "row dense" || retained.gap !== "") {
					throw new Error("grid computed properties: " + [retained.display, retained.gridTemplateColumns, retained.gridTemplateRows, retained.gridAutoRows, retained.gridAutoFlow, retained.gap]);
				}
				if (getComputedStyle(first).gridColumnStart !== "1" || getComputedStyle(first).gridColumnEnd !== "span 2") {
					throw new Error("grid placement properties");
				}
				const initialFirst = first.getBoundingClientRect();
				const initialSecond = second.getBoundingClientRect();
				if (initialFirst.width < 130 || initialSecond.left <= initialFirst.right) {
					throw new Error("initial grid geometry: " + [initialFirst.width, initialSecond.left, initialFirst.right]);
				}
				grid.style.gridTemplateColumns = "100px 1fr 1fr";
				grid.style.columnGap = "20px";
				if (retained.gridTemplateColumns !== "100px 80px 80px" || retained.columnGap !== "20px" || second.getBoundingClientRect().left !== 220) {
					throw new Error("live grid mutation: " + [retained.gridTemplateColumns, retained.columnGap, second.getBoundingClientRect().left]);
				}
				grid.style.gridTemplateColumns = "minmax(160px, 1fr) 1fr";
				grid.style.gridAutoColumns = "fit-content(25%) 20px";
				grid.style.columnGap = "0";
				if (retained.gridTemplateColumns !== "160px 140px" || retained.gridAutoColumns !== "fit-content(25%) 20px") {
					throw new Error("live minmax tracks: " + [retained.gridTemplateColumns, retained.gridAutoColumns]);
				}
				grid.style.height = "100px";
				grid.style.justifyContent = "center";
				grid.style.alignContent = "end";
				grid.style["justify-items"] = "end";
				grid.style.alignItems = "start";
				first.style.width = "20px";
				first.style.height = "10px";
				const aligned = first.getBoundingClientRect();
				if (retained.justifyContent !== "center" || retained.alignContent !== "end" || retained["align-content"] !== "end" || retained.justifyItems !== "end" || retained["justify-items"] !== "end" || retained.alignItems !== "start" || aligned.left !== 280 || aligned.top !== 30) {
					throw new Error("live grid alignment: " + [retained.justifyContent, retained.alignContent, retained.justifyItems, retained.alignItems, aligned.left, aligned.top]);
				}
				grid.style.gridTemplateColumns = "[first content-start] 100px [middle] 200px [last content-end]";
				first.style.gridColumnStart = "content";
				first.style.gridColumnEnd = "content";
				if (retained.gridTemplateColumns !== "[first content-start] 100px [middle] 200px [last content-end]" ||
					getComputedStyle(first).gridColumnStart !== "content" || getComputedStyle(first)["grid-column-end"] !== "content") {
					throw new Error("named grid lines: " + [retained.gridTemplateColumns, getComputedStyle(first).gridColumnStart, getComputedStyle(first)["grid-column-end"]]);
				}
				grid.style["grid-template-columns"] = "repeat(2, [slot] 150px [edge])";
				first.style.gridColumnStart = "slot";
				first.style.gridColumnEnd = "edge";
				if (retained["grid-template-columns"] !== "[slot] 150px [edge slot] 150px [edge]") {
					throw new Error("repeated named lines: " + retained["grid-template-columns"]);
				}
				grid.style.cssText = 'display:grid;width:300px;grid-template-areas:"head head" "nav main";grid-auto-columns:100px 200px;grid-auto-rows:20px 40px';
				first.style.cssText = "grid-area:main";
				const areaStyle = getComputedStyle(first);
				const areaRect = first.getBoundingClientRect();
				if (retained.gridTemplateAreas !== '"head head" "nav main"' ||
					areaStyle.gridRowStart !== "main" || areaStyle.gridColumnStart !== "main" ||
					areaStyle.gridRowEnd !== "main" || areaStyle.gridColumnEnd !== "main" ||
					areaRect.left !== 100 || areaRect.top !== 20 || areaRect.width !== 200 || areaRect.height !== 40) {
					throw new Error("named grid areas: " + [retained.gridTemplateAreas, areaStyle.gridRowStart, areaStyle.gridColumnStart, areaStyle.gridRowEnd, areaStyle.gridColumnEnd, areaRect.left, areaRect.top, areaRect.width, areaRect.height]);
				}
				grid.style["grid-template-areas"] = '"head main" "head main"';
				const movedArea = first.getBoundingClientRect();
				if (retained["grid-template-areas"] !== '"head main" "head main"' || movedArea.left !== 100 || movedArea.top !== 0 || movedArea.width !== 200 || movedArea.height !== 60) {
					throw new Error("live named grid areas: " + [retained["grid-template-areas"], movedArea.left, movedArea.top, movedArea.width, movedArea.height]);
				}
				grid.style.cssText = "display:grid;width:430px;column-gap:10px;grid-template-columns:repeat(auto-fit,100px)";
				first.style.cssText = "";
				second.style.cssText = "";
				const fitted = second.getBoundingClientRect();
				if (retained.gridTemplateColumns !== "100px 100px 0px 0px" || fitted.left !== 110 || fitted.width !== 100) {
					throw new Error("auto-fit grid tracks: " + [retained.gridTemplateColumns, fitted.left, fitted.width]);
				}
				grid.style.gridTemplateColumns = "repeat(auto-fill,100px)";
				if (retained["grid-template-columns"] !== "100px 100px 100px 100px") {
					throw new Error("live auto-fill grid tracks: " + retained["grid-template-columns"]);
				}
				second.style.display = "none";
				grid.style.cssText = "display:grid;width:100px;height:100px;grid-template-columns:150px;grid-template-rows:150px;justify-content:safe center;align-content:safe center";
				first.style.cssText = "grid-column:1;grid-row:1";
				const safeGrid = grid.getBoundingClientRect();
				const safeContent = first.getBoundingClientRect();
				if (retained.justifyContent !== "safe center" || retained.alignContent !== "safe center" ||
					safeContent.left !== safeGrid.left || safeContent.top !== safeGrid.top) {
					throw new Error("safe grid content alignment: " + [retained.justifyContent, retained.alignContent, safeContent.left - safeGrid.left, safeContent.top - safeGrid.top]);
				}
				grid.style.justifyContent = "unsafe center";
				grid.style.alignContent = "unsafe center";
				const unsafeContent = first.getBoundingClientRect();
				if (retained.justifyContent !== "unsafe center" || retained.alignContent !== "unsafe center" ||
					unsafeContent.left - safeGrid.left !== -25 || unsafeContent.top - safeGrid.top !== -25) {
					throw new Error("unsafe grid content alignment: " + [retained.justifyContent, retained.alignContent, unsafeContent.left - safeGrid.left, unsafeContent.top - safeGrid.top]);
				}
				grid.style.cssText = "display:grid;width:100px;height:100px;grid-template-columns:100px;grid-template-rows:100px";
				first.style.cssText = "grid-column:1;grid-row:1;width:150px;height:150px;justify-self:safe center;align-self:safe center";
				const retainedItem = getComputedStyle(first);
				const safeSelf = first.getBoundingClientRect();
				if (retainedItem.justifySelf !== "safe center" || retainedItem.alignSelf !== "safe center" ||
					safeSelf.left !== safeGrid.left || safeSelf.top !== safeGrid.top) {
					throw new Error("safe grid self alignment: " + [retainedItem.justifySelf, retainedItem.alignSelf, safeSelf.left - safeGrid.left, safeSelf.top - safeGrid.top]);
				}
				first.style.justifySelf = "unsafe center";
				first.style.alignSelf = "unsafe center";
				const unsafeSelf = first.getBoundingClientRect();
				if (retainedItem.justifySelf !== "unsafe center" || retainedItem.alignSelf !== "unsafe center" ||
					unsafeSelf.left - safeGrid.left !== -25 || unsafeSelf.top - safeGrid.top !== -25) {
					throw new Error("unsafe grid self alignment: " + [retainedItem.justifySelf, retainedItem.alignSelf, unsafeSelf.left - safeGrid.left, unsafeSelf.top - safeGrid.top]);
				}
				second.style.display = "block";
				grid.style.cssText = "display:grid;width:200px;grid-template-columns:100px 100px;grid-template-rows:auto;align-items:baseline";
				first.style.cssText = "grid-column:1;width:20px;height:20px";
				second.style.cssText = "display:block;grid-column:2;width:20px;height:40px";
				const baselineGrid = grid.getBoundingClientRect();
				const baselineFirst = first.getBoundingClientRect();
				const baselineSecond = second.getBoundingClientRect();
				if (retained.alignItems !== "baseline" || baselineGrid.height !== 40 ||
					baselineFirst.bottom !== baselineSecond.bottom || baselineFirst.top - baselineGrid.top !== 20) {
					throw new Error("grid baseline alignment: " + [retained.alignItems, baselineGrid.height, baselineFirst.top - baselineGrid.top, baselineFirst.bottom, baselineSecond.bottom]);
				}
				grid.style.height = "100px";
				grid.style.gridTemplateRows = "100px";
				grid.style.alignItems = "last baseline";
				const lastBaselineFirst = first.getBoundingClientRect();
				const lastBaselineSecond = second.getBoundingClientRect();
				if (retained.alignItems !== "last baseline" || lastBaselineFirst.bottom !== baselineGrid.top + 100 ||
					lastBaselineSecond.bottom !== baselineGrid.top + 100) {
					throw new Error("grid last baseline alignment: " + [retained.alignItems, lastBaselineFirst.bottom, lastBaselineSecond.bottom, baselineGrid.top]);
				}
				grid.style.gridTemplateRows = "20px";
				grid.style.alignItems = "start";
				grid.style.alignContent = "last baseline";
				const baselineContent = first.getBoundingClientRect();
				if (retained.alignContent !== "last baseline" || baselineContent.top - baselineGrid.top !== 80) {
					throw new Error("grid baseline content fallback: " + [retained.alignContent, baselineContent.top - baselineGrid.top]);
				}
			})();
		`,
	)
}

func TestStrandIndeterminateStateIsLiveAndRestylesSynchronously(t *testing.T) {
	t.Parallel()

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
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/indeterminate", staticParityDocumentLoader{document: `<!doctype html>
		<html><head><style>
			#check { color: black }
			#check:indeterminate { color: green }
			input[type=radio] { width: 10px }
			input[type=radio]:indeterminate { width: 30px }
			progress { height: 10px }
			progress:indeterminate { height: 30px }
		</style></head><body>
			<input id="check" type="checkbox">
			<input id="first" type="radio" name="pick">
			<input id="second" type="radio" name="pick">
			<progress id="progress"></progress>
		</body></html>`})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/indeterminate/assert.js",
		Source: `
			(() => {
				const check = document.getElementById("check");
				const first = document.getElementById("first");
				const second = document.getElementById("second");
				const progress = document.getElementById("progress");
				const descriptor = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "indeterminate");
				if (!descriptor || typeof descriptor.get !== "function" || typeof descriptor.set !== "function") {
					throw new Error("HTMLInputElement.indeterminate descriptor is incomplete");
				}
				if (check.indeterminate || !first.matches(":indeterminate") ||
					!second.matches(":indeterminate") || !progress.matches(":indeterminate")) {
					throw new Error("initial indeterminate state is wrong");
				}
				check.indeterminate = true;
				if (!check.indeterminate || !check.matches(":indeterminate") ||
					getComputedStyle(check).color !== "rgb(0, 128, 0)") {
					throw new Error("live checkbox indeterminateness did not restyle");
				}
				globalThis.__indeterminateDuringCanceledClick = true;
				check.addEventListener("click", event => {
					__indeterminateDuringCanceledClick = check.indeterminate;
					event.preventDefault();
				});
				first.checked = true;
				if (first.matches(":indeterminate") || second.matches(":indeterminate") ||
					getComputedStyle(second).width !== "10px") {
					throw new Error("live radio checkedness did not update group state");
				}
				progress.setAttribute("value", "0.5");
				if (progress.matches(":indeterminate") || getComputedStyle(progress).height !== "10px") {
					throw new Error("progress value presence did not update indeterminate state");
				}
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run indeterminate assertions: %v", err)
	}
	if page.Dirty() {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("render indeterminate assertions: %v", err)
		}
	}
	checkboxID, ok := page.Document().ElementByID("check")
	if !ok {
		t.Fatal("checkbox has no stable ID")
	}
	if _, err := page.QueueInputEvent(browser.InputEvent{
		Type:   browser.InputClick,
		Target: browser.NodeHandle{Document: page.DocumentGeneration(), Node: checkboxID},
	}); err != nil {
		t.Fatalf("QueueInputEvent: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run canceled checkbox click: %v", err)
	}
	if page.Dirty() {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("render canceled checkbox click: %v", err)
		}
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/indeterminate/click-assert.js",
		Source: `
			const check = document.getElementById("check");
			if (__indeterminateDuringCanceledClick || !check.indeterminate ||
				!check.matches(":indeterminate")) {
				throw new Error("checkbox activation did not clear then restore canceled indeterminateness");
			}
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript click assertion: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run click assertion: %v", err)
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
		t.Fatalf("indeterminate teardown ownership = %#v", ledger)
	}
}

func TestStrandReactFlexLayoutGeometryAndDelegatedHitTesting(t *testing.T) {
	t.Parallel()

	reactBundle, err := os.ReadFile("../v8engine/testdata/react-19.2.7.production.js")
	if err != nil {
		t.Fatal(err)
	}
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
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/flex", staticParityDocumentLoader{
		document: `<!doctype html><html><body style="margin:0"><main id="root"></main></body></html>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	runOne := func(label string) {
		t.Helper()
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	queue := func(label, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{URL: "https://gossamer.test/flex/" + label + ".js", Source: source}); err != nil {
			t.Fatal(err)
		}
		runOne(label)
	}
	drain := func(label string) {
		t.Helper()
		for attempt := 0; attempt < 64 && page.Realm.Tasks.Len() != 0; attempt++ {
			runOne(label)
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}

	queue("react", string(reactBundle))
	queue("mount", `
		(() => {
			const h = React.createElement;
			globalThis.__flexClick = "";
			function App() {
				React.useLayoutEffect(() => {
					const row = document.getElementById("flex-row");
					const a = document.getElementById("flex-a").getBoundingClientRect();
					const b = document.getElementById("flex-b").getBoundingClientRect();
					const c = document.getElementById("flex-c").getBoundingClientRect();
					const rowStyle = getComputedStyle(row);
					if (rowStyle.display !== "flex" || rowStyle.columnGap !== "10px" ||
						rowStyle.alignItems !== "center" || b.x !== 0 || b.y !== 30 || b.width !== 90 ||
						a.x !== 100 || a.y !== 40 || c.x !== 160 || c.y !== 35 || c.width !== 140) {
						throw new Error("React flex layout effect geometry diverged");
					}
					globalThis.__flexPoint = c.toJSON();
				}, []);
				const clicked = event => { globalThis.__flexClick = event.target.id; };
				return h("section", {id:"flex-row", style:{display:"flex", width:"300px", height:"100px", columnGap:"10px", alignItems:"center"}},
					h("button", {id:"flex-a", onClick:clicked, style:{display:"block", width:"50px", height:"20px", order:"2"}}, "a"),
					h("button", {id:"flex-b", onClick:clicked, style:{display:"block", flex:"1 1 40px", height:"40px", order:"1"}}, "b"),
					h("button", {id:"flex-c", onClick:clicked, style:{display:"block", flex:"2 1 40px", height:"30px", order:"3"}}, "c"));
			}
			globalThis.__flexRoot = ReactDOM.createRoot(document.getElementById("root"));
			ReactDOM.flushSync(() => __flexRoot.render(h(App)));
		})();
	`)
	drain("flex mount")
	cID, found := page.Document().ElementByID("flex-c")
	if !found {
		t.Fatal("flex-c is missing after React mount")
	}
	if hit, ok := page.HitTest(200, 50); !ok || hit.Node != cID {
		t.Fatalf("flex hit = %#v, %t; want node %d", hit, ok, cID)
	}
	if _, err := page.QueueClick(200, 50, 0); err != nil {
		t.Fatal(err)
	}
	runOne("flex delegated click")
	queue("assert", `
		if (__flexClick !== "flex-c" || __flexPoint.x !== 160 || __flexPoint.width !== 140) {
			throw new Error("flex geometry and delegated hit target diverged: " + __flexClick);
		}
		ReactDOM.flushSync(() => __flexRoot.unmount());
		globalThis.__flexRoot = undefined;
		globalThis.__flexPoint = undefined;
	`)
	drain("flex unmount")
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("flex layout teardown ownership = %#v", ledger)
	}
}

func TestStrandReactPositionedLayoutStackingAndFixedGeometry(t *testing.T) {
	t.Parallel()

	reactBundle, err := os.ReadFile("../v8engine/testdata/react-19.2.7.production.js")
	if err != nil {
		t.Fatal(err)
	}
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
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/positioned", staticParityDocumentLoader{
		document: `<!doctype html><html><body style="margin:0"><main id="root"></main></body></html>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	runOne := func(label string) {
		t.Helper()
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	queue := func(label, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{URL: "https://gossamer.test/positioned/" + label + ".js", Source: source}); err != nil {
			t.Fatal(err)
		}
		runOne(label)
	}
	drain := func(label string) {
		t.Helper()
		for attempt := 0; attempt < 64 && page.Realm.Tasks.Len() != 0; attempt++ {
			runOne(label)
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}

	queue("react", string(reactBundle))
	queue("mount", `
		(() => {
			const h = React.createElement;
			globalThis.__positionedClick = "";
			function App() {
				React.useLayoutEffect(() => {
					const container = document.getElementById("position-container");
					const high = document.getElementById("position-high");
					const fixed = document.getElementById("position-fixed");
					const highStyle = getComputedStyle(high);
					if (highStyle.position !== "absolute" || highStyle.zIndex !== "5" ||
						getComputedStyle(container).position !== "relative") {
						throw new Error("positioned computed styles diverged");
					}
					const before = fixed.getBoundingClientRect();
					window.scrollTo(0, 120);
					const after = fixed.getBoundingClientRect();
					if (before.x !== 5 || before.y !== 6 || after.x !== before.x || after.y !== before.y) {
						throw new Error("fixed geometry moved with root scrolling");
					}
					window.scrollTo(0, 0);
					globalThis.__positionedPoint = high.getBoundingClientRect().toJSON();
				}, []);
				const clicked = event => { globalThis.__positionedClick = event.target.id; };
				return h(React.Fragment, null,
					h("section", {id:"position-container", style:{display:"block", position:"relative", width:"200px", height:"160px"}},
						h("button", {id:"position-low", onClick:clicked, style:{display:"block", position:"absolute", left:"20px", top:"30px", width:"100px", height:"60px", zIndex:"1"}}, "low"),
						h("button", {id:"position-high", onClick:clicked, style:{display:"block", position:"absolute", left:"40px", top:"40px", width:"100px", height:"60px", zIndex:"5"}}, "high")),
					h("div", {style:{display:"block", height:"800px"}}),
					h("button", {id:"position-fixed", style:{display:"block", position:"fixed", left:"5px", top:"6px", width:"30px", height:"20px"}}, "fixed"));
			}
			globalThis.__positionedRoot = ReactDOM.createRoot(document.getElementById("root"));
			ReactDOM.flushSync(() => __positionedRoot.render(h(App)));
		})();
	`)
	drain("positioned mount and scroll")
	highID, found := page.Document().ElementByID("position-high")
	if !found {
		t.Fatal("position-high is missing")
	}
	if hit, ok := page.HitTest(50, 50); !ok || hit.Node != highID {
		t.Fatalf("positioned overlap hit = %#v, %t; want node %d", hit, ok, highID)
	}
	if _, err := page.QueueClick(50, 50, 0); err != nil {
		t.Fatal(err)
	}
	runOne("positioned overlap click")
	queue("assert", `
		if (__positionedClick !== "position-high" || __positionedPoint.x !== 40 || __positionedPoint.y !== 40) {
			throw new Error("positioned paint, geometry, and hit testing diverged: " + __positionedClick);
		}
		ReactDOM.flushSync(() => __positionedRoot.unmount());
		globalThis.__positionedRoot = undefined;
		globalThis.__positionedPoint = undefined;
	`)
	drain("positioned unmount")
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatal(err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("positioned layout teardown ownership = %#v", ledger)
	}
}

func TestStrandCSSOMViewRootScrollAndReactMeasurement(t *testing.T) {
	t.Parallel()

	reactBundle, err := os.ReadFile("../v8engine/testdata/react-19.2.7.production.js")
	if err != nil {
		t.Fatalf("read React fixture: %v", err)
	}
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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/cssom-view", staticParityDocumentLoader{
		document: `<!doctype html><html><body style="margin:0"><main id="root"></main></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no CSSOM View realm")
	}
	runOne := func(label string) {
		t.Helper()
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	queueScript := func(label, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{
			URL:    "https://gossamer.test/cssom-view/" + label + ".js",
			Source: source,
		}); err != nil {
			t.Fatalf("queue %s: %v", label, err)
		}
		runOne(label)
	}
	drain := func(label string) {
		t.Helper()
		for attempt := 0; attempt < 64 && page.Realm.Tasks.Len() != 0; attempt++ {
			runOne(label)
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}

	queueScript("react", string(reactBundle))
	queueScript("mount", `
		(() => {
			const h = React.createElement;
			globalThis.__scrollEvents = 0;
			globalThis.__scrollMicrotasks = 0;
			globalThis.__scrollListener = event => {
				if (event.target !== document.documentElement || event.bubbles || event.cancelable) {
					throw new Error("root scroll event shape diverged");
				}
				__scrollEvents++;
				queueMicrotask(() => __scrollMicrotasks++);
			};
			document.documentElement.addEventListener("scroll", __scrollListener);
			function MeasuredList() {
				React.useLayoutEffect(() => {
					const last = document.getElementById("measure-item-29");
					const before = last.getBoundingClientRect();
					if (before === last.getBoundingClientRect()) throw new Error("DOMRect was cached");
					if (!(before instanceof DOMRect) || before.height !== 40 ||
						before.bottom !== before.y + before.height || before.toJSON().height !== 40 ||
						last.getClientRects().length !== 1) {
						throw new Error("DOMRect geometry surface failed");
					}
					globalThis.__heldGeometryRect = before;
					globalThis.__beforeScrollY = before.y;
					last.scrollIntoView();
					globalThis.__syncScrollY = scrollY;
					globalThis.__afterScrollY = last.getBoundingClientRect().y;
				}, []);
				return h("section", {id: "measured-list"},
					Array.from({length: 30}, (_, index) => h("div", {
						id: "measure-item-" + index,
						key: index,
						style: {display: "block", height: "40px"},
					}, "row " + index)));
			}
			globalThis.__geometryRoot = ReactDOM.createRoot(document.getElementById("root"));
			ReactDOM.flushSync(() => __geometryRoot.render(h(MeasuredList)));
			if (innerWidth !== 800 || innerHeight !== 600 || __syncScrollY <= 0 ||
				pageYOffset !== scrollY || document.documentElement.scrollTop !== scrollY ||
				document.scrollingElement !== document.documentElement ||
				__afterScrollY >= __beforeScrollY || document.documentElement.clientHeight !== innerHeight ||
				document.documentElement.scrollHeight <= innerHeight) {
				throw new Error("synchronous React measurement or root scrolling failed");
			}
			window.scrollBy(0, -20);
			if (scrollY !== __syncScrollY - 20) throw new Error("scrollBy failed");
			if (__scrollEvents !== 0) throw new Error("scroll event fired inside the mutating task");
		})();
	`)
	drain("scroll event and render")
	queueScript("assert", `
		if (__scrollEvents !== 1 || __scrollMicrotasks !== 1 ||
			__heldGeometryRect.height !== 40 || __heldGeometryRect.toJSON().width !== 800) {
			throw new Error("coalesced scroll delivery or retained DOMRect failed");
		}
	`)
	queueScript("nested-scroll", `
		(() => {
			const scroller = document.createElement("div");
			scroller.id = "nested-scroller";
			scroller.setAttribute("style", "display:block;height:40px;overflow:auto");
			const spacer = document.createElement("div");
			spacer.setAttribute("style", "display:block;height:60px");
			const target = document.createElement("button");
			target.id = "nested-target";
			target.setAttribute("style", "display:block;height:30px");
			target.textContent = "nested";
			scroller.append(spacer, target);
			document.body.appendChild(scroller);
			globalThis.__nestedScrollEvents = 0;
			globalThis.__nestedScroller = scroller;
			globalThis.__nestedTarget = target;
			scroller.addEventListener("scroll", event => {
				if (event.target !== scroller || event.bubbles || event.cancelable) {
					throw new Error("element scroll event shape diverged");
				}
				__nestedScrollEvents++;
			});
			const before = target.getBoundingClientRect().y;
			scroller.scrollTop = 60;
			if (scroller.scrollTop !== 50 || target.getBoundingClientRect().y !== before - 50 ||
				scroller.clientHeight !== 40 || scroller.scrollHeight < 90 || __nestedScrollEvents !== 0) {
				throw new Error("synchronous element scrolling failed");
			}
		})();
	`)
	drain("element scroll event and render")
	queueScript("nested-assert", `
		if (__nestedScrollEvents !== 1 || __nestedScroller.scrollTop !== 50) {
			throw new Error("element scroll delivery was not coalesced");
		}
	`)
	queueScript("table-wrapper", `
		(() => {
			const table = document.createElement("table");
			table.setAttribute("style", "border-spacing:0;width:20px;height:30px");
			const caption = document.createElement("caption");
			caption.setAttribute("style", "width:10px;height:20px;padding:0");
			table.appendChild(caption);
			document.body.appendChild(table);
			const rect = table.getBoundingClientRect();
			const rects = table.getClientRects();
			if (rects.length !== 2 || !(rects[0] instanceof DOMRect) ||
				rects[0].width !== 20 || rects[0].height !== 30 ||
				rects[1].width !== 10 || rects[1].height !== 20 ||
				rects[0].y !== rects[1].bottom || rect.width !== 20 || rect.height !== 50 ||
				table.offsetWidth !== 20 || table.offsetHeight !== 50 ||
				table.clientWidth !== 20 || table.clientHeight !== 50) {
				throw new Error("table wrapper CSSOM geometry failed");
			}
			table.remove();
		})();
	`)
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with retained DOMRect: %v", err)
	}
	queueScript("after-gc", `
		if (!(__heldGeometryRect instanceof DOMRect) || __heldGeometryRect.height !== 40) {
			throw new Error("DOMRect did not survive independently of its source wrapper");
		}
		document.documentElement.removeEventListener("scroll", __scrollListener);
		globalThis.__scrollListener = undefined;
		globalThis.__heldGeometryRect = undefined;
		globalThis.__nestedScroller.remove();
		globalThis.__nestedScroller = undefined;
		globalThis.__nestedTarget = undefined;
		ReactDOM.flushSync(() => __geometryRoot.unmount());
		globalThis.__geometryRoot = undefined;
	`)
	drain("React geometry unmount")
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after geometry unmount: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close CSSOM View page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("CSSOM View teardown ownership = %#v", ledger)
	}
}
