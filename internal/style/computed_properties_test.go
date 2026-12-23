package style

import (
	"image/color"
	"slices"
	"testing"

	"github.com/JediWattson/gossamer/internal/css"
	"github.com/JediWattson/gossamer/internal/dom"
)

func TestComputedPropertyValueSerializesEverySupportedLonghand(t *testing.T) {
	computed := ComputedStyle{
		display:         DisplayBlock,
		direction:       DirectionRTL,
		writingMode:     WritingModeVerticalRL,
		textOrientation: TextOrientationUpright,
		flexDirection:   FlexDirectionColumn,
		justifyContent:  JustifySpaceBetween,
		justifyItems:    AlignEndItems,
		justifySelf:     AlignSelfStart,
		alignItems:      AlignCenterItems,
		alignContent:    JustifySpaceEvenly,
		alignSelf:       AlignFlexEnd,
		rowGap:          Length{value: 6, unit: LengthPX},
		columnGap:       Length{value: 7, unit: LengthPX},
		flexGrow:        2,
		flexShrink:      3,
		flexBasis:       Length{value: 25, unit: LengthPercent},
		order:           -1,
		color:           color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff},
		background:      computedColorValue{value: color.NRGBA{R: 10, G: 20, B: 30, A: 128}},
		fontFamily:      FontFamilyMonospace,
		fontFamilyValue: `"Go Mono", monospace`,
		fontSize:        18.5,
		fontStyle:       FontStyleItalic,
		fontWeightValue: 725,
		lineHeight:      LineHeight{value: 21.25, absolute: true},
		textDecoration:  TextDecorationUnderline,
		textAlign:       AlignRight,
		listStyleType:   ListStyleSquare,
		opacity:         0.5,
		boxSizing:       BoxSizingBorderBox,
		visibility:      VisibilityHidden,
		pointerEvents:   PointerEventsNone,
		cursor:          CursorPointer,
		whiteSpace:      WhiteSpacePreWrap,
		width:           Length{unit: LengthAuto},
		height:          Length{value: 12, unit: LengthPX},
		minHeight:       Length{value: 20, unit: LengthPX},
		maxHeight:       Length{value: 80, unit: LengthVH},
		minWidth:        Length{value: 25, unit: LengthPercent},
		maxWidth:        Length{value: 75, unit: LengthVW},
		paddingTop:      Length{value: 4, unit: LengthVH},
		paddingRight:    Length{value: 3, unit: LengthVW},
		paddingBottom:   Length{value: 2.5, unit: LengthPercent},
		paddingLeft:     Length{value: 1.25, unit: LengthPX},
		borderTop: BorderSide{
			width:    Length{value: 1, unit: LengthPX},
			style:    BorderStyleSolid,
			color:    computedColorValue{value: color.NRGBA{R: 255, A: 255}},
			hasColor: true,
		},
		borderRight: BorderSide{
			width: Length{value: 2, unit: LengthVW},
			style: BorderStyleHidden,
		},
		borderBottom: BorderSide{
			width:    Length{value: 3, unit: LengthVH},
			style:    BorderStyleNone,
			color:    computedColorValue{value: color.NRGBA{G: 128, A: 255}},
			hasColor: true,
		},
		borderLeft: BorderSide{
			width: Length{value: 4.5, unit: LengthPX},
			style: BorderStyleSolid,
		},
		marginTop:    Length{value: -1.5, unit: LengthPX},
		marginRight:  Length{value: 10, unit: LengthPercent},
		marginBottom: Length{value: 2, unit: LengthVH},
		marginLeft:   Length{unit: LengthAuto},
		aspectRatio:  AspectRatio{HasRatio: true, Numerator: 16, Denominator: 9},
	}

	want := map[string]string{
		"align-content":        "space-evenly",
		"align-items":          "center",
		"align-self":           "flex-end",
		"aspect-ratio":         "16 / 9",
		"background-color":     "rgba(10, 20, 30, 0.5)",
		"border-bottom-color":  "rgb(0, 128, 0)",
		"border-bottom-style":  "none",
		"border-bottom-width":  "0px",
		"border-left-color":    "rgb(18, 52, 86)",
		"border-left-style":    "solid",
		"border-left-width":    "4.5px",
		"border-right-color":   "rgb(18, 52, 86)",
		"border-right-style":   "hidden",
		"border-right-width":   "0px",
		"border-top-color":     "rgb(255, 0, 0)",
		"border-top-style":     "solid",
		"border-top-width":     "1px",
		"bottom":               "auto",
		"box-sizing":           "border-box",
		"color":                "rgb(18, 52, 86)",
		"column-gap":           "7px",
		"cursor":               "pointer",
		"direction":            "rtl",
		"display":              "block",
		"flex-basis":           "25%",
		"flex-direction":       "column",
		"flex-grow":            "2",
		"flex-shrink":          "3",
		"font-family":          `"Go Mono", monospace`,
		"font-size":            "18.5px",
		"font-style":           "italic",
		"font-weight":          "725",
		"height":               "12px",
		"justify-content":      "space-between",
		"justify-items":        "end",
		"justify-self":         "self-start",
		"left":                 "auto",
		"line-height":          "21.25px",
		"list-style-type":      "square",
		"margin-bottom":        "2vh",
		"margin-left":          "auto",
		"margin-right":         "10%",
		"margin-top":           "-1.5px",
		"max-height":           "80vh",
		"max-width":            "75vw",
		"min-height":           "20px",
		"min-width":            "25%",
		"opacity":              "0.5",
		"order":                "-1",
		"padding-bottom":       "2.5%",
		"padding-left":         "1.25px",
		"padding-right":        "3vw",
		"padding-top":          "4vh",
		"position":             "static",
		"right":                "auto",
		"row-gap":              "6px",
		"text-align":           "right",
		"text-decoration-line": "underline",
		"text-orientation":     "upright",
		"top":                  "auto",
		"visibility":           "hidden",
		"white-space":          "pre-wrap",
		"width":                "auto",
		"writing-mode":         "vertical-rl",
		"z-index":              "0",
	}

	for property, expected := range want {
		t.Run(property, func(t *testing.T) {
			got, ok := ComputedPropertyValue(computed, property)
			if !ok || got != expected {
				t.Fatalf("ComputedPropertyValue(%q) = %q, %t, want %q, true", property, got, ok, expected)
			}
		})
	}

	if got, ok := ComputedPropertyValue(computed, "CoLoR"); !ok || got != "rgb(18, 52, 86)" {
		t.Fatalf("ASCII-insensitive color lookup = %q, %t", got, ok)
	}
	for _, unsupported := range []string{"", " color", "margin", "background", "border-top", "COLOR\u212A"} {
		if got, ok := ComputedPropertyValue(computed, unsupported); ok || got != "" {
			t.Errorf("unsupported lookup %q = %q, %t, want empty, false", unsupported, got, ok)
		}
	}
}

func TestComputedPropertyValueSerializesInitialAndAlternateEnums(t *testing.T) {
	tests := []struct {
		name     string
		computed ComputedStyle
		property string
		want     string
	}{
		{name: "transparent background", property: "background-color", want: "rgba(0, 0, 0, 0)"},
		{name: "normal line height", computed: ComputedStyle{lineHeight: LineHeight{normal: true}}, property: "line-height", want: "normal"},
		{name: "explicit unitless line height", computed: ComputedStyle{lineHeight: LineHeight{value: 1.2}}, property: "line-height", want: "1.2"},
		{name: "negative zero", computed: ComputedStyle{opacity: -0.0}, property: "opacity", want: "0"},
		{name: "number precision", computed: ComputedStyle{opacity: 1.0 / 3.0}, property: "opacity", want: "0.3333333333333333"},
		{name: "small nonzero number", computed: ComputedStyle{opacity: 0.0000001}, property: "opacity", want: "0.0000001"},
		{name: "normal font weight", computed: ComputedStyle{fontWeightValue: 400}, property: "font-weight", want: "400"},
		{name: "normal font style", property: "font-style", want: "normal"},
		{name: "oblique font style", computed: ComputedStyle{fontStyle: FontStyleOblique}, property: "font-style", want: "oblique"},
		{name: "inline display", property: "display", want: "inline"},
		{name: "ltr direction", property: "direction", want: "ltr"},
		{name: "rtl direction", computed: ComputedStyle{direction: DirectionRTL}, property: "direction", want: "rtl"},
		{name: "horizontal writing mode", property: "writing-mode", want: "horizontal-tb"},
		{name: "vertical rl writing mode", computed: ComputedStyle{writingMode: WritingModeVerticalRL}, property: "writing-mode", want: "vertical-rl"},
		{name: "vertical lr writing mode", computed: ComputedStyle{writingMode: WritingModeVerticalLR}, property: "writing-mode", want: "vertical-lr"},
		{name: "mixed text orientation", property: "text-orientation", want: "mixed"},
		{name: "upright text orientation", computed: ComputedStyle{textOrientation: TextOrientationUpright}, property: "text-orientation", want: "upright"},
		{name: "sideways text orientation", computed: ComputedStyle{textOrientation: TextOrientationSideways}, property: "text-orientation", want: "sideways"},
		{name: "inline block display", computed: ComputedStyle{display: DisplayInlineBlock}, property: "display", want: "inline-block"},
		{name: "list item display", computed: ComputedStyle{display: DisplayListItem}, property: "display", want: "list-item"},
		{name: "table display", computed: ComputedStyle{display: DisplayTable}, property: "display", want: "table"},
		{name: "inline table display", computed: ComputedStyle{display: DisplayInlineTable}, property: "display", want: "inline-table"},
		{name: "table row group display", computed: ComputedStyle{display: DisplayTableRowGroup}, property: "display", want: "table-row-group"},
		{name: "table header group display", computed: ComputedStyle{display: DisplayTableHeaderGroup}, property: "display", want: "table-header-group"},
		{name: "table footer group display", computed: ComputedStyle{display: DisplayTableFooterGroup}, property: "display", want: "table-footer-group"},
		{name: "table row display", computed: ComputedStyle{display: DisplayTableRow}, property: "display", want: "table-row"},
		{name: "table cell display", computed: ComputedStyle{display: DisplayTableCell}, property: "display", want: "table-cell"},
		{name: "table column group display", computed: ComputedStyle{display: DisplayTableColumnGroup}, property: "display", want: "table-column-group"},
		{name: "table column display", computed: ComputedStyle{display: DisplayTableColumn}, property: "display", want: "table-column"},
		{name: "table caption display", computed: ComputedStyle{display: DisplayTableCaption}, property: "display", want: "table-caption"},
		{name: "none display", computed: ComputedStyle{display: DisplayNone}, property: "display", want: "none"},
		{name: "center align", computed: ComputedStyle{textAlign: AlignCenter}, property: "text-align", want: "center"},
		{name: "left align", property: "text-align", want: "left"},
		{name: "start align", computed: ComputedStyle{textAlign: AlignStart}, property: "text-align", want: "start"},
		{name: "end align", computed: ComputedStyle{textAlign: AlignEnd}, property: "text-align", want: "end"},
		{name: "justify align", computed: ComputedStyle{textAlign: AlignJustify}, property: "text-align", want: "justify"},
		{name: "circle list", computed: ComputedStyle{listStyleType: ListStyleCircle}, property: "list-style-type", want: "circle"},
		{name: "decimal list", computed: ComputedStyle{listStyleType: ListStyleDecimal}, property: "list-style-type", want: "decimal"},
		{name: "none list", computed: ComputedStyle{listStyleType: ListStyleNone}, property: "list-style-type", want: "none"},
		{name: "disc list", property: "list-style-type", want: "disc"},
		{name: "no decoration", property: "text-decoration-line", want: "none"},
		{name: "auto max width", computed: ComputedStyle{maxWidth: Length{unit: LengthAuto}}, property: "max-width", want: "none"},
		{name: "auto max height", computed: ComputedStyle{maxHeight: Length{unit: LengthAuto}}, property: "max-height", want: "none"},
		{name: "content box sizing", property: "box-sizing", want: "content-box"},
		{name: "visible visibility", property: "visibility", want: "visible"},
		{name: "normal white space", property: "white-space", want: "normal"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := ComputedPropertyValue(test.computed, test.property)
			if !ok || got != test.want {
				t.Fatalf("ComputedPropertyValue(%q) = %q, %t, want %q, true", test.property, got, ok, test.want)
			}
		})
	}
}

func TestComputedColorAlphaSerializationPreservesEightBitValues(t *testing.T) {
	for _, test := range []struct {
		alpha uint8
		want  string
	}{
		{alpha: 128, want: "rgba(1, 2, 3, 0.5)"},
		{alpha: 236, want: "rgba(1, 2, 3, 0.9254901960784314)"},
		{alpha: 1, want: "rgba(1, 2, 3, 0.00392156862745098)"},
	} {
		got := serializeComputedColor(color.NRGBA{R: 1, G: 2, B: 3, A: test.alpha})
		if got != test.want {
			t.Errorf("alpha %d serialization = %q, want %q", test.alpha, got, test.want)
		}
	}
}

func TestComputedPropertyValueUsesResolvedBorderAndMaxWidths(t *testing.T) {
	computed := cssInitialStyle(Environment{})
	for _, property := range []string{
		"border-top-width",
		"border-right-width",
		"border-bottom-width",
		"border-left-width",
	} {
		if got, ok := ComputedPropertyValue(computed, property); !ok || got != "0px" {
			t.Errorf("initial %s = %q, %t, want 0px, true", property, got, ok)
		}
	}
	if got, ok := ComputedPropertyValue(computed, "max-width"); !ok || got != "none" {
		t.Errorf("initial max-width = %q, %t, want none, true", got, ok)
	}
}

func TestComputedPropertiesCustomLookupAndDeterministicEnumeration(t *testing.T) {
	parent := css.ResolveCustomProperties(css.CustomProperties{}, map[string]string{
		"--base": "red",
		"--gone": "old",
	})
	properties := css.ResolveCustomProperties(parent, map[string]string{
		"--Theme": "warm",
		"--alias": "var(--base)",
		"--empty": "",
		"--gone":  "initial",
	})
	computed := ComputedStyle{customProperties: properties}

	for _, test := range []struct {
		name   string
		want   string
		wantOK bool
	}{
		{name: "--Theme", want: "warm", wantOK: true},
		{name: "--alias", want: "red", wantOK: true},
		{name: "--base", want: "red", wantOK: true},
		{name: "--empty", want: "", wantOK: true},
		{name: "--theme", want: "", wantOK: false},
		{name: "--gone", want: "", wantOK: false},
		{name: "--missing", want: "", wantOK: false},
	} {
		got, ok := ComputedPropertyValue(computed, test.name)
		if got != test.want || ok != test.wantOK {
			t.Errorf("ComputedPropertyValue(%q) = %q, %t, want %q, %t", test.name, got, ok, test.want, test.wantOK)
		}
	}

	wantNames := append([]string(nil), computedPropertyNames[:]...)
	wantNames = append(wantNames, "--Theme", "--alias", "--base", "--empty")
	gotNames := ComputedPropertyNames(computed)
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("ComputedPropertyNames() = %q, want %q", gotNames, wantNames)
	}
	gotNames[0] = "mutated"
	if next := ComputedPropertyNames(computed); !slices.Equal(next, wantNames) {
		t.Fatalf("ComputedPropertyNames() after caller mutation = %q, want %q", next, wantNames)
	}
}

func TestComputedPropertyRegistryIsSortedAndComplete(t *testing.T) {
	if !slices.IsSorted(computedPropertyNames[:]) {
		t.Fatalf("computed property registry is not sorted: %q", computedPropertyNames)
	}
	computed := cssInitialStyle(Environment{})
	for _, property := range computedPropertyNames {
		if _, ok := ComputedPropertyValue(computed, property); !ok {
			t.Errorf("enumerated property %q has no serializer", property)
		}
	}
	if got := ComputedPropertyNames(ComputedStyle{}); !slices.Equal(got, computedPropertyNames[:]) {
		t.Fatalf("zero-value property names = %q, want %q", got, computedPropertyNames)
	}
}

func TestCursorPropertyParsingInheritanceAndUserAgentLinkDefault(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		source string
		want   Cursor
		ok     bool
	}{
		{source: "pointer", want: CursorPointer, ok: true},
		{source: "NOT-ALLOWED", want: CursorNotAllowed, ok: true},
		{source: "grab", want: CursorGrab, ok: true},
		{source: "ew-resize", want: CursorEWResize, ok: true},
		{source: `url("hand.cur") 4 4, pointer`, want: CursorPointer, ok: true},
		{source: `url(a.png), url(b.png) 1 2, grabbing`, want: CursorGrabbing, ok: true},
		{source: `url(a.png)`, ok: false},
		{source: "not-a-cursor", ok: false},
	} {
		got, ok := parseCursor(tc.source)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseCursor(%q) = (%v, %t), want (%v, %t)", tc.source, got, ok, tc.want, tc.ok)
		}
	}

	doc := dom.NewDocument()
	html := dom.NewElement("html")
	head := dom.NewElement("head")
	styleEl := dom.NewElement("style")
	styleEl.AppendChild(dom.NewText(`.row { cursor: pointer; } .override { cursor: default; }`))
	head.AppendChild(styleEl)
	body := dom.NewElement("body")
	row := dom.NewElement("div", dom.Attribute{Name: "class", Value: "row"})
	title := dom.NewElement("h4")
	plain := dom.NewElement("span", dom.Attribute{Name: "class", Value: "override"})
	row.AppendChild(title)
	row.AppendChild(plain)
	link := dom.NewElement("a", dom.Attribute{Name: "href", Value: "/p/1"})
	linkChild := dom.NewElement("span")
	link.AppendChild(linkChild)
	body.AppendChild(row)
	body.AppendChild(link)
	html.AppendChild(head)
	html.AppendChild(body)
	doc.AppendChild(html)

	snap := Compute(doc, Input{
		Environment: Environment{Width: 800, Height: 600, InitialFontSize: 16},
	})
	for _, tc := range []struct {
		name string
		node *dom.Node
		want string
	}{
		{name: "inherited h4", node: title, want: "pointer"},
		{name: "explicit override", node: plain, want: "default"},
		{name: "ua a[href]", node: link, want: "pointer"},
		{name: "inherited a[href] child", node: linkChild, want: "pointer"},
	} {
		st, ok := snap.Lookup(tc.node)
		if !ok {
			t.Fatalf("missing style for %s", tc.name)
		}
		if got, _ := ComputedPropertyValue(st, "cursor"); got != tc.want {
			t.Errorf("%s cursor = %q, want %q", tc.name, got, tc.want)
		}
	}
}
