package engineparity

import (
	"context"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/nativeengine"
	"github.com/JediWattson/gossamer/internal/render"
)

func runStrandDocumentScript(t *testing.T, name, document, source string) {
	t.Helper()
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
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/css/"+name, staticParityDocumentLoader{
		document: document,
	})
	if err != nil {
		t.Fatalf("LoadPage %s: %v", name, err)
	}
	if _, err := page.QueueScript(browser.ScriptSource{
		URL:    "https://gossamer.test/css/" + name + ".js",
		Source: source,
	}); err != nil {
		t.Fatalf("QueueScript %s: %v", name, err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne %s: %v", name, err)
		}
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatalf("CollectGarbage %s: %v", name, err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page %s: %v", name, err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("%s teardown ownership = %#v", name, ledger)
	}
}

func TestStrandCSSComputedStyleWritingModeAndTableLayoutParity(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		document string
		source   string
	}{
		{
			name:     "BorderLineStylesAndGeometry",
			document: `<!doctype html><html><body style="margin:0"><div id=target style="width:40px;height:20px;border:6px dotted #6480a0"></div></body></html>`,
			source: `
				(() => {
					const target = document.getElementById("target");
					const retained = getComputedStyle(target);
					if (retained.borderTopStyle !== "dotted" || target.getBoundingClientRect().width !== 52) {
						throw new Error("initial dotted border style/geometry failed");
					}
					target.style.borderStyle = "double dashed groove inset";
					if (retained.borderTopStyle !== "double" || retained.borderRightStyle !== "dashed" ||
						retained.borderBottomStyle !== "groove" || retained.borderLeftStyle !== "inset" ||
						target.getBoundingClientRect().width !== 52) {
						throw new Error("live border-style shorthand failed");
					}
				})();
			`,
		},
		{
			name:     "VerticalAlignComputedStyleAndGeometry",
			document: `<!doctype html><html><body style="margin:0"><div style="font:20px/40px monospace"><span>strut</span><span id="target" style="display:inline-block;width:10px;height:10px;vertical-align:top"></span></div></body></html>`,
			source: `
				(() => {
					const target = document.getElementById("target");
					const retained = getComputedStyle(target);
					if (retained.verticalAlign !== "top" || retained.getPropertyValue("vertical-align") !== "top") {
						throw new Error("initial vertical-align = " + retained.verticalAlign);
					}
					const top = target.getBoundingClientRect();
					target.style.verticalAlign = "bottom";
					if (retained.verticalAlign !== "bottom") {
						throw new Error("retained vertical-align = " + retained.verticalAlign);
					}
					const bottom = target.getBoundingClientRect();
					if (!(bottom.y > top.y)) {
						throw new Error("bottom alignment did not move the atomic box: " + top.y + " -> " + bottom.y);
					}
				})();
			`,
		},
		{
			name:     "VerticalBlockGeometry",
			document: `<!doctype html><html><body style="margin:0"><section id=flow style="writing-mode:vertical-rl;width:120px;height:200px"><i id=first style="display:block;width:30px;height:50px"></i><i id=second style="display:block;width:40px;height:70px"></i></section></body></html>`,
			source: `
				(() => {
					const flow = document.getElementById("flow");
					const first = document.getElementById("first");
					const second = document.getElementById("second");
					const retained = getComputedStyle(flow);
					let a = first.getBoundingClientRect();
					let b = second.getBoundingClientRect();
					if (retained.writingMode !== "vertical-rl" || a.x <= b.x || a.y !== b.y || a.width !== 30 || a.height !== 50) {
						throw new Error("initial vertical block geometry failed: " + JSON.stringify({a, b}));
					}
					flow.style.writingMode = "vertical-lr";
					a = first.getBoundingClientRect();
					b = second.getBoundingClientRect();
					if (retained.writingMode !== "vertical-lr" || a.x >= b.x || a.y !== b.y || a.width !== 30 || a.height !== 50) {
						throw new Error("live vertical block geometry failed: " + JSON.stringify({a, b}));
					}
				})();
			`,
		},
		{
			name:     "JustifiedAtomicGeometry",
			document: `<!doctype html><html><body style="margin:0"><div id="container" style="width:60px;text-align:justify;font:10px monospace">a <span id="target" style="display:inline-block;width:10px;height:10px"></span> xxxxxxxx</div></body></html>`,
			source: `
				(() => {
					const container = document.getElementById("container");
					const target = document.getElementById("target");
					const justified = target.getBoundingClientRect();
					if (justified.right !== 60) {
						throw new Error("justified atomic right edge = " + justified.right);
					}
					container.style.textAlign = "left";
					const left = target.getBoundingClientRect();
					if (!(left.x < justified.x)) {
						throw new Error("live left alignment did not move atomic box: " + left.x + " vs " + justified.x);
					}
					container.style.textAlign = "justify";
					if (target.getBoundingClientRect().right !== 60) {
						throw new Error("live re-justification failed");
					}
				})();
			`,
		},
		{
			name: "WritingModeLiveAndAllReset",
			document: `<!doctype html><html><body>
				<section id=target style="writing-mode:vertical-rl"><div id=child></div></section>
				<div id=all style="writing-mode:vertical-rl;all:initial"></div>
			</body></html>`,
			source: `
				(() => {
					const target = document.getElementById("target");
					const child = document.getElementById("child");
					const retained = getComputedStyle(child);
					if (retained.writingMode !== "vertical-rl" || retained.getPropertyValue("writing-mode") !== "vertical-rl") {
						throw new Error("initial/inherited writing-mode failed: " + retained.writingMode);
					}
					target.style.writingMode = "vertical-lr";
					if (retained.writingMode !== "vertical-lr" || target.style["writing-mode"] !== "vertical-lr") {
						throw new Error("live writing-mode mutation failed: " + retained.writingMode);
					}
					if (getComputedStyle(document.getElementById("all")).writingMode !== "horizontal-tb") {
						throw new Error("all did not reset writing-mode");
					}
				})();
			`,
		},
		{
			name: "VerticalFlexGeometry",
			document: `<!doctype html><html><body style="margin:0">
				<section id=flex style="display:flex;writing-mode:vertical-rl;direction:ltr;width:120px;height:200px;align-items:flex-start"><i id=first style="flex:none;width:30px;height:70px"></i><i id=second style="flex:none;width:40px;height:50px"></i></section>
			</body></html>`,
			source: `
				(() => {
					const flex = document.getElementById("flex");
					const first = document.getElementById("first");
					const second = document.getElementById("second");
					const retained = getComputedStyle(flex);
					let a = first.getBoundingClientRect();
					let b = second.getBoundingClientRect();
					if (retained.writingMode !== "vertical-rl" || a.x <= b.x || a.y >= b.y || a.width !== 30 || a.height !== 70) {
						throw new Error("initial vertical Flex geometry failed: " + JSON.stringify({a, b}));
					}
					flex.style.writingMode = "vertical-lr";
					flex.style.direction = "rtl";
					a = first.getBoundingClientRect();
					b = second.getBoundingClientRect();
					if (retained.writingMode !== "vertical-lr" || a.x !== b.x || a.y <= b.y || a.width !== 30 || a.height !== 70) {
						throw new Error("live vertical Flex geometry failed: " + JSON.stringify({a, b}));
					}
				})();
			`,
		},
		{
			name:     "ComputedTextOrientation",
			document: `<!doctype html><html><body><span id="target" style="display:inline-block;writing-mode:vertical-rl;text-orientation:mixed;font-size:20px;line-height:24px">A漢</span></body></html>`,
			source: `
				(() => {
					const target = document.getElementById("target");
					const retained = getComputedStyle(target);
					const initialHeight = target.getBoundingClientRect().height;
					if (retained.textOrientation !== "mixed" || retained.getPropertyValue("text-orientation") !== "mixed") {
						throw new Error("initial text-orientation failed: " + retained.textOrientation);
					}
					target.style.textOrientation = "upright";
					if (retained.textOrientation !== "upright" || !("text-orientation" in retained) || target.getBoundingClientRect().height !== 40) {
						throw new Error("live upright text-orientation failed: " + retained.textOrientation);
					}
					target.style.setProperty("text-orientation", "sideways");
					if (retained.textOrientation !== "sideways" || target.getBoundingClientRect().height >= 40) {
						throw new Error("live sideways text-orientation failed: " + retained.textOrientation);
					}
					target.style.textOrientation = "rotate-left";
					if (retained.textOrientation !== "mixed" || target.getBoundingClientRect().height !== initialHeight) {
						throw new Error("invalid text-orientation was not discarded: " + retained.textOrientation);
					}
				})();
			`,
		},
		{
			name: "DirectionAndRTLTableGeometry",
			document: `<!doctype html><html><body style="margin:0">
				<table id=target dir=rtl style="table-layout:fixed;width:120px;border-spacing:0"><tr>
					<td id=first>first</td><td id=second>second</td>
				</tr></table><div id=all style="direction:rtl;all:initial"></div>
			</body></html>`,
			source: `
				(() => {
					const table = document.getElementById("target");
					const first = document.getElementById("first");
					const second = document.getElementById("second");
					const retained = getComputedStyle(table);
					if (retained.direction !== "rtl") {
						throw new Error("initial computed direction: " + retained.direction);
					}
					if (first.getBoundingClientRect().x <= second.getBoundingClientRect().x) {
						throw new Error("initial RTL table geometry: " + first.getBoundingClientRect().x + "/" + second.getBoundingClientRect().x);
					}
					table.setAttribute("dir", "ltr");
					if (retained.direction !== "ltr" || first.getBoundingClientRect().x >= second.getBoundingClientRect().x) {
						throw new Error("live LTR direction/table geometry failed");
					}
					table.style.direction = "rtl";
					if (retained.direction !== "rtl" || first.getBoundingClientRect().x <= second.getBoundingClientRect().x) {
						throw new Error("author direction override failed");
					}
					if (getComputedStyle(document.getElementById("all")).direction !== "rtl") {
						throw new Error("all reset direction");
					}
				})();
			`,
		},
		{
			name: "VerticalGridAndOrthogonalSubgrid",
			document: `<!doctype html><html><body style="margin:0">
				<section id=grid style="display:grid;writing-mode:vertical-rl;direction:ltr;width:120px;height:200px;grid-template-columns:50px 70px;grid-template-rows:40px 60px;column-gap:10px;row-gap:20px;justify-content:start;align-content:start"><i id=a style="grid-column:1;grid-row:1"></i><i id=b style="grid-column:2;grid-row:2"></i></section>
				<section id=parent style="display:grid;width:210px;grid-template-columns:80px 120px;grid-template-rows:50px 70px;column-gap:10px;row-gap:10px;justify-content:start;align-content:start"><div id=sub style="display:grid;writing-mode:vertical-rl;grid-column:1/span 2;grid-row:1/span 2;grid-template-columns:subgrid;grid-template-rows:subgrid"><i id=sa style="grid-column:1;grid-row:1"></i><i id=sb style="grid-column:2;grid-row:2"></i></div></section>
			</body></html>`,
			source: `
				(() => {
					const grid = document.getElementById("grid");
					const a = document.getElementById("a");
					const b = document.getElementById("b");
					const retained = getComputedStyle(grid);
					if (retained.gridTemplateColumns !== "50px 70px" || retained.gridTemplateRows !== "40px 60px" ||
						a.getBoundingClientRect().x <= b.getBoundingClientRect().x || a.getBoundingClientRect().y >= b.getBoundingClientRect().y) {
						throw new Error("initial vertical grid geometry failed");
					}
					grid.style.writingMode = "vertical-lr";
					grid.style.direction = "rtl";
					if (retained.writingMode !== "vertical-lr" || a.getBoundingClientRect().x >= b.getBoundingClientRect().x ||
						a.getBoundingClientRect().y <= b.getBoundingClientRect().y) {
						throw new Error("live vertical grid geometry failed");
					}
					const sub = document.getElementById("sub");
					const sa = document.getElementById("sa").getBoundingClientRect();
					const sb = document.getElementById("sb").getBoundingClientRect();
					const subStyle = getComputedStyle(sub);
					if (subStyle.gridTemplateColumns !== "subgrid [] [] []" || subStyle.gridTemplateRows !== "subgrid [] [] []" ||
						sa.x <= sb.x || sa.y >= sb.y || sa.width !== 120 || sa.height !== 50 || sb.width !== 80 || sb.height !== 70) {
						throw new Error("orthogonal subgrid geometry failed: " + JSON.stringify({columns: subStyle.gridTemplateColumns, rows: subStyle.gridTemplateRows, sa, sb}));
					}
				})();
			`,
		},
		{
			name: "AllShorthandComputedStyle",
			document: `<!doctype html><html><head><style>
				#target { color: #123456; display: block; width: 80px; }
			</style></head><body><div id="target">text</div></body></html>`,
			source: `
				(() => {
					const target = document.getElementById("target");
					const retained = getComputedStyle(target);
					if (retained.display !== "block") {
						throw new Error("computed declaration did not capture the initial cascade");
					}
					target.style.cssText = "--keep: #abcdef; all: initial";
					if (retained.color !== "rgb(0, 0, 0)" || retained.display !== "inline" ||
						retained.width !== "auto" || retained.getPropertyValue("--keep") !== "#abcdef") {
						throw new Error("retained computed declaration did not observe all:initial");
					}
					if (retained.getPropertyValue("all") !== "") {
						throw new Error("computed declaration exposed the all shorthand value");
					}
					for (let index = 0; index < retained.length; index++) {
						if (retained.item(index) === "all") {
							throw new Error("computed declaration enumerated the all shorthand");
						}
					}
				})();
			`,
		},
		{
			name: "ResolvedComputedStyleWidthAndHeight",
			document: `<!doctype html><html><body style="margin:0">
				<div id="target" style="width:25vw;height:25vh"></div>
				<div id="parent"><div id="percentage" style="height:50%"></div></div>
			</body></html>`,
			source: `
				(() => {
					const target = document.getElementById("target");
					const retained = getComputedStyle(target);
					if (retained.width !== "200px" || retained.height !== "150px") {
						throw new Error("initial used geometry was not resolved: " + retained.width + " x " + retained.height);
					}
					target.style.cssText = "width:50%;height:20px";
					if (retained.width !== "400px" || retained.height !== "20px") {
						throw new Error("retained declaration did not observe live geometry: " + retained.width + " x " + retained.height);
					}
					target.style.height = "50%";
					if (retained.height !== "50%") {
						throw new Error("indefinite percentage height was over-resolved: " + retained.height);
					}
					target.style.cssText = "display:inline;width:50px;height:20px";
					if (retained.width !== "50px" || retained.height !== "20px") {
						throw new Error("inline element did not retain computed dimensions: " + retained.width + " x " + retained.height);
					}

					const parent = document.getElementById("parent");
					const percentage = getComputedStyle(document.getElementById("percentage"));
					if (percentage.height !== "50%") {
						throw new Error("auto-height parent unexpectedly resolved percentage: " + percentage.height);
					}
					parent.style.height = "200px";
					if (percentage.height !== "100px") {
						throw new Error("definite parent did not resolve retained percentage: " + percentage.height);
					}
					parent.style.height = "300px";
					if (percentage.height !== "150px") {
						throw new Error("retained percentage did not observe parent mutation: " + percentage.height);
					}
					parent.style.height = "auto";
					if (percentage.height !== "50%") {
						throw new Error("percentage did not return to indefinite computed value: " + percentage.height);
					}
				})();
			`,
		},
		{
			name:     "SubgridComputedStyleAndGeometry",
			document: `<!doctype html><html><body style="margin:0"><section id="parent" style="display:grid;width:440px;grid-template-columns:[p1] 100px [p2] 100px [p3] 100px [p4] 100px [p5];column-gap:10px;grid-template-rows:20px"><div id="subgrid" style="display:grid;grid-column:1 / span 4;grid-template-columns:subgrid [a] repeat(auto-fill,[b]) [c];grid-template-rows:20px"><i id="first" style="grid-column:p1 / p2"></i><i id="last" style="grid-column:p4 / p5"></i></div></section></body></html>`,
			source: `
				(() => {
					const parent = document.getElementById("parent");
					const subgrid = document.getElementById("subgrid");
					const first = document.getElementById("first");
					const last = document.getElementById("last");
					const retained = getComputedStyle(subgrid);
					const parentStyle = getComputedStyle(parent);
					if (retained.gridTemplateColumns !== "subgrid [a] [b] [b] [b] [c]" || retained.columnGap !== "normal" || last.getBoundingClientRect().left !== 330) {
						throw new Error("initial subgrid: " + [retained.gridTemplateColumns, retained.columnGap, last.getBoundingClientRect().left]);
					}
					subgrid.style.columnGap = "0";
					if (retained.columnGap !== "0px" || last.getBoundingClientRect().left !== 325 || last.getBoundingClientRect().width !== 105) {
						throw new Error("live subgrid gap: " + [retained.columnGap, last.getBoundingClientRect().left, last.getBoundingClientRect().width]);
					}
					parent.style.cssText = "display:grid;width:500px;grid-template-columns:auto auto;justify-content:start;grid-template-rows:20px";
					subgrid.style.cssText = "display:grid;grid-column:1/span 2;grid-template-columns:subgrid;grid-template-rows:20px";
					first.style.cssText = "grid-column:1;width:120px";
					last.style.cssText = "grid-column:2;width:40px";
					if (parentStyle.gridTemplateColumns !== "120px 40px" || last.getBoundingClientRect().left !== 120) {
						throw new Error("intrinsic subgrid tracks: " + [parentStyle.gridTemplateColumns, last.getBoundingClientRect().left]);
					}
					parent.style.display = "block";
					if (retained.gridTemplateColumns !== "none") {
						throw new Error("orphan subgrid fallback: " + retained.gridTemplateColumns);
					}
				})();
			`,
		},
		{
			name:     "TableDisplayAndGeometry",
			document: `<!doctype html><html><body style="margin:0"><table id="target" style="border-spacing:0;empty-cells:hide;table-layout:fixed;caption-side:bottom"><colgroup><col style="width:40px"><col id="second" style="width:60px"></colgroup><tbody><tr><td id="cell">A</td><td>B</td></tr></tbody></table></body></html>`,
			source: `
				(() => {
					const table = document.getElementById("target");
					const cell = document.getElementById("cell");
					const second = document.getElementById("second");
					const retained = getComputedStyle(table);
					if (retained.display !== "table" || getComputedStyle(cell).display !== "table-cell") {
						throw new Error("table display roles: " + retained.display + " / " + getComputedStyle(cell).display);
					}
					if (retained.borderCollapse !== "separate" || retained.borderSpacing !== "0px" ||
						retained.emptyCells !== "hide" || retained.tableLayout !== "fixed" || retained.captionSide !== "bottom") {
						throw new Error("table computed properties: " + [retained.borderCollapse, retained.borderSpacing, retained.emptyCells, retained.tableLayout, retained.captionSide]);
					}
					if (retained.width !== "100px" || table.getBoundingClientRect().width !== 100) {
						throw new Error("initial table width: " + retained.width + " / " + table.getBoundingClientRect().width);
					}
					second.style.width = "80px";
					if (retained.width !== "120px" || table.getBoundingClientRect().width !== 120) {
						throw new Error("live table width: " + retained.width + " / " + table.getBoundingClientRect().width);
					}
					table.style.borderCollapse = "collapse";
					if (retained.borderCollapse !== "collapse" || retained.getPropertyValue("border-collapse") !== "collapse") {
						throw new Error("live collapsed border: " + retained.borderCollapse);
					}
					table.style.borderCollapse = "separate";
					table.style.borderSpacing = "4px 6px";
					if (retained.borderSpacing !== "4px 6px" || retained.getPropertyValue("border-spacing") !== "4px 6px") {
						throw new Error("live border spacing: " + retained.borderSpacing);
					}
				})();
			`,
		},
		{
			name:     "TablePercentageHeightSecondPass",
			document: `<!doctype html><html><body style="margin:0"><table id=table style="width:100px;height:120px;border-spacing:0"><tr id=percent-row style="height:25%"><td id=cell style="padding:0"><div id=child style="height:100%"><div style="height:10px"></div></div></td></tr><tr id=auto-row><td style="padding:0"><div style="height:10px"></div></td></tr></table></body></html>`,
			source: `
				(() => {
					const table = document.getElementById("table");
					const cell = document.getElementById("cell");
					const percentRow = document.getElementById("percent-row");
					const autoRow = document.getElementById("auto-row");
					const child = document.getElementById("child");
					const liveChild = getComputedStyle(child);
					const heights = () => [getComputedStyle(percentRow).height, getComputedStyle(autoRow).height, liveChild.height];
					if (heights().join(",") !== "30px,90px,30px") throw new Error("initial heights: " + heights());
					table.style.height = "200px";
					if (heights().join(",") !== "50px,150px,50px") throw new Error("updated heights: " + heights());
					cell.style.height = "100%";
					table.style.height = "auto";
					if (heights().join(",") !== "10px,10px,100%") throw new Error("auto heights: " + heights());
					table.style.height = "100%";
					if (heights().join(",") !== "10px,10px,10px") throw new Error("percentage table heights: " + heights());
				})();
			`,
		},
		{
			name:     "TablePercentageSizing",
			document: `<!doctype html><html><body style="margin:0"><table id=table style="width:400px;border-spacing:0"><tr><td id=percent style="width:25%;height:10px;padding:0"></td><td id=pixel style="width:100px;height:10px;padding:0"></td><td id=auto style="height:10px;padding:0"></td></tr></table><div id=outer style="width:500px"><div style="width:10%"><div id=inline-table style="display:inline-table;border-spacing:0"><div style="display:table-row"><div id=inline-percent style="display:table-cell;width:100%;padding:0"><span style="display:inline-block;width:100%;height:10px"></span></div><div id=inline-fixed style="display:table-cell;padding:0"><span style="display:inline-block;width:10px;height:10px"></span></div></div></div></div></div></body></html>`,
			source: `
				(() => {
					const percent = document.getElementById("percent");
					const pixel = document.getElementById("pixel");
					const auto = document.getElementById("auto");
					const live = getComputedStyle(percent);
					const widths = () => [live.width, getComputedStyle(pixel).width, getComputedStyle(auto).width];
					if (widths().join(",") !== "100px,100px,200px") throw new Error("initial sizing: " + widths());
					percent.style.width = "50%";
					if (widths().join(",") !== "200px,100px,100px") throw new Error("updated sizing: " + widths());
					percent.style.cssText = "width:80%;max-width:25%;height:10px;padding:0";
					if (widths().join(",") !== "100px,100px,200px") throw new Error("clamped sizing: " + widths());
					const outer = document.getElementById("outer");
					const inlineTable = document.getElementById("inline-table");
					const inlinePercent = document.getElementById("inline-percent");
					const inlineFixed = document.getElementById("inline-fixed");
					const inlineWidths = () => [getComputedStyle(inlineTable).width, getComputedStyle(inlinePercent).width, getComputedStyle(inlineFixed).width];
					if (inlineWidths().join(",") !== "50px,40px,10px") throw new Error("initial inline sizing: " + inlineWidths());
					outer.style.width = "1000px";
					if (inlineWidths().join(",") !== "100px,90px,10px") throw new Error("updated inline sizing: " + inlineWidths());
				})();
			`,
		},
		{
			name:     "TableTrackMerging",
			document: `<!doctype html><html><body style="margin:0"><table id=table style="border:10px solid #808080;border-spacing:20px"><col id=columns span=10 style="width:0"><tr><td id=first style="width:50px;height:50px;padding:0"></td><td id=second style="width:50px;height:50px;padding:0"></td></tr><tr><td style="width:50px;height:50px;padding:0"></td><td style="width:50px;height:50px;padding:0"></td></tr></table></body></html>`,
			source: `
				(() => {
					const table = document.getElementById("table");
					const columns = document.getElementById("columns");
					const first = document.getElementById("first");
					const second = document.getElementById("second");
					const style = getComputedStyle(table);
					if (style.width !== "160px" || table.getBoundingClientRect().width !== 180 || first.getBoundingClientRect().width !== 50 || second.getBoundingClientRect().left - first.getBoundingClientRect().left !== 70) {
						throw new Error("initial merged tracks: " + [style.width, table.getBoundingClientRect().width, first.getBoundingClientRect().width, second.getBoundingClientRect().left]);
					}
					columns.style.width = "30px";
					if (columns.style.width !== "30px" || getComputedStyle(columns).width !== "520px" || style.width !== "560px" || table.getBoundingClientRect().width !== 580) {
						throw new Error("constrained tracks: " + [getComputedStyle(columns).width, style.width, table.getBoundingClientRect().width]);
					}
					columns.style.width = "0px";
					if (style.width !== "160px" || table.getBoundingClientRect().width !== 180) {
						throw new Error("remerged tracks: " + style.width);
					}
				})();
			`,
		},
		{
			name:     "TableVisibilityCollapse",
			document: `<!doctype html><html><body style="margin:0"><table id="table" style="width:200px;table-layout:fixed;border-spacing:0"><col id="column" style="width:100px"><col style="width:100px"><tr id="row"><td id="first" style="height:20px;padding:0"></td><td id="second" style="height:20px;padding:0"></td></tr><tr><td style="height:30px;padding:0"></td><td style="height:30px;padding:0"></td></tr></table></body></html>`,
			source: `
				(() => {
					const table = document.getElementById("table");
					const column = document.getElementById("column");
					const row = document.getElementById("row");
					const first = document.getElementById("first");
					const second = document.getElementById("second");
					const tableStyle = getComputedStyle(table);
					const columnStyle = getComputedStyle(column);
					const rowStyle = getComputedStyle(row);
					if (tableStyle.width !== "200px" || first.getBoundingClientRect().width !== 100 || second.getBoundingClientRect().left !== 100) {
						throw new Error("initial table tracks: " + [tableStyle.width, first.getBoundingClientRect().width, second.getBoundingClientRect().left]);
					}
					column.style.visibility = "collapse";
					if (column.style.visibility !== "collapse" || columnStyle.visibility !== "collapse" || tableStyle.width !== "100px" || first.getBoundingClientRect().width !== 0 || second.getBoundingClientRect().left !== 0) {
						throw new Error("live column collapse: " + [column.style.visibility, columnStyle.visibility, tableStyle.width, first.getBoundingClientRect().width, second.getBoundingClientRect().left]);
					}
					const height = table.getBoundingClientRect().height;
					row.style.visibility = "collapse";
					if (row.style.visibility !== "collapse" || rowStyle.visibility !== "collapse" || table.getBoundingClientRect().height >= height) {
						throw new Error("live row collapse: " + [row.style.visibility, rowStyle.visibility, height, table.getBoundingClientRect().height]);
					}
				})();
			`,
		},
		{
			name: "VerticalTableGeometryAndComputedDimensions",
			document: `<!doctype html><html><body style="margin:0">
				<table id=target style="writing-mode:vertical-rl;direction:ltr;width:70px;height:130px;border-spacing:10px 5px">
					<col style="height:40px"><col style="height:60px">
					<tr id=first style="width:25px"><td id=a>A</td><td id=b>B</td></tr>
					<tr id=second style="width:30px"><td>C</td><td>D</td></tr>
				</table>
			</body></html>`,
			source: `
				(() => {
					const table = document.getElementById("target");
					const first = document.getElementById("first");
					const second = document.getElementById("second");
					const a = document.getElementById("a");
					const b = document.getElementById("b");
					const retained = getComputedStyle(table);
					let rect = table.getBoundingClientRect();
					if (retained.writingMode !== "vertical-rl" || retained.width !== "70px" || retained.height !== "130px" ||
						rect.width !== 70 || rect.height !== 130 || first.getBoundingClientRect().x <= second.getBoundingClientRect().x ||
						a.getBoundingClientRect().y >= b.getBoundingClientRect().y) {
						throw new Error("initial vertical table geometry failed");
					}
					table.style.writingMode = "vertical-lr";
					table.style.direction = "rtl";
					rect = table.getBoundingClientRect();
					if (retained.writingMode !== "vertical-lr" || rect.width !== 70 || rect.height !== 130 ||
						first.getBoundingClientRect().x >= second.getBoundingClientRect().x ||
						a.getBoundingClientRect().y <= b.getBoundingClientRect().y) {
						throw new Error("live vertical table geometry failed");
					}
				})();
			`,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runStrandDocumentScript(t, tc.name, tc.document, tc.source)
		})
	}
}

func TestStrandChUnitsLogicalMarginsBordersAndVisualViewport(t *testing.T) {
	t.Parallel()
	runStrandDocumentScript(t, "ChUnitsLogicalMarginsBordersAndVisualViewport", `<!doctype html>
		<html style="--sidebar: 28ch; --page-start: calc(8px + var(--sidebar) + 8px)">
		<body style="margin:0; font-size:16px">
			<aside id="sidebar" style="position:fixed; inset:8px auto 8px 8px; width:var(--sidebar); border-block-start:2px solid rgb(10, 20, 30)"></aside>
			<main id="surface" style="position:fixed; inset-inline:0; top:0; left:var(--page-start); height:100dvh">
				<div id="centered" style="width:400px; height:40px; margin-inline:auto; border-inline-end:3px solid rgb(40, 50, 60)"></div>
			</main>
		</body></html>`,
		`(() => {
			if (window.visualViewport !== visualViewport) {
				throw new Error("visualViewport identity mismatch");
			}
			if (visualViewport.width !== window.innerWidth || visualViewport.height !== window.innerHeight || visualViewport.scale !== 1) {
				throw new Error("visualViewport dimensions mismatch: " + visualViewport.width + "x" + visualViewport.height);
			}
			const sidebar = document.getElementById("sidebar").getBoundingClientRect();
			const surface = document.getElementById("surface").getBoundingClientRect();
			const centered = document.getElementById("centered").getBoundingClientRect();
			// 28ch at 16px = 28 * 8 = 224px; page-start = 8 + 224 + 8 = 240px.
			if (sidebar.width !== 224) {
				throw new Error("sidebar width = " + sidebar.width + ", want 224");
			}
			if (surface.x !== 240 || surface.width !== window.innerWidth - 240 || surface.height !== window.innerHeight) {
				throw new Error("surface rect = " + JSON.stringify(surface));
			}
			const expectedCenteredX = 240 + (surface.width - 403) / 2;
			if (centered.width !== 403 || Math.abs(centered.x - expectedCenteredX) > 0.01) {
				throw new Error("margin-inline:auto centered = " + JSON.stringify(centered) + ", want x=" + expectedCenteredX);
			}
			if (getComputedStyle(document.getElementById("sidebar")).borderTopWidth !== "2px" ||
				getComputedStyle(document.getElementById("centered")).borderRightWidth !== "3px") {
				throw new Error("logical border serialization failed");
			}
		})()`,
	)
}

func TestStrandVisualViewportDispatchesResizeEvent(t *testing.T) {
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
			t.Errorf("Close runtime: %v", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/css/visual-viewport-resize", staticParityDocumentLoader{
		document: `<!doctype html><html><body></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	runAll := func(name, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{
			URL:    "https://gossamer.test/css/" + name + ".js",
			Source: source,
		}); err != nil {
			t.Fatalf("QueueScript %s: %v", name, err)
		}
		for page.Realm.Tasks.Len() != 0 {
			if err := page.Realm.RunOne(ctx); err != nil {
				t.Fatalf("RunOne %s: %v", name, err)
			}
		}
	}
	runAll("visual-viewport-resize-init", `
		window.__vvSizes = [];
		const onResize = (event) => {
			if (event.target !== window.visualViewport) {
				throw new Error("visualViewport resize target mismatch");
			}
			window.__vvSizes.push(window.visualViewport.width + "x" + window.visualViewport.height);
		};
		window.__vvOnResize = onResize;
		window.visualViewport.addEventListener("resize", onResize);
	`)
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatalf("CollectGarbage with visualViewport listener: %v", err)
		}
	}
	if _, err := page.QueueViewportResize(render.Viewport{Width: 1200, Height: 760}); err != nil {
		t.Fatalf("QueueViewportResize: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne resize 1: %v", err)
		}
	}
	runAll("visual-viewport-resize-check", `
		if (window.__vvSizes.join(",") !== "1200x760") {
			throw new Error("unexpected visualViewport resize log: " + window.__vvSizes.join(","));
		}
		window.visualViewport.removeEventListener("resize", window.__vvOnResize);
	`)
	if _, err := page.QueueViewportResize(render.Viewport{Width: 900, Height: 500}); err != nil {
		t.Fatalf("QueueViewportResize 2: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne resize 2: %v", err)
		}
	}
	runAll("visual-viewport-resize-removed", `
		if (window.__vvSizes.length !== 1) {
			throw new Error("visualViewport listener was not removed: " + window.__vvSizes.join(","));
		}
	`)
}
