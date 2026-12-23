package style

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/JediWattson/gossamer/internal/css"
)

// propertyInvalidationClass records which downstream stages can observe a
// computed-value change. The current renderer still rebuilds the whole style
// and layout tree, but keeping this metadata beside the property definition
// prevents a later incremental invalidator from growing a second property
// registry.
type propertyInvalidationClass uint8

const (
	propertyInvalidatesLayout propertyInvalidationClass = 1 << iota
	propertyInvalidatesPaint
)

type propertyKind uint8

const (
	propertyAlignContent propertyKind = iota
	propertyAlignItems
	propertyAlignSelf
	propertyAspectRatio
	propertyBackgroundColor
	propertyBackgroundImage
	propertyBackgroundPosition
	propertyBackgroundRepeat
	propertyBackgroundSize
	propertyBorderColor
	propertyBorderCollapse
	propertyBorderRadius
	propertyBorderSpacing
	propertyBorderStyle
	propertyBorderWidth
	propertyBoxSizing
	propertyBoxShadow
	propertyCaptionSide
	propertyColor
	propertyContent
	propertyCursor
	propertyDirection
	propertyDisplay
	propertyEmptyCells
	propertyFlexBasis
	propertyFlexDirection
	propertyFlexGrow
	propertyFlexShrink
	propertyFontFamily
	propertyFontSize
	propertyFontStyle
	propertyFontWeight
	propertyGridAutoColumns
	propertyGridAutoFlow
	propertyGridAutoRows
	propertyGridColumnEnd
	propertyGridColumnStart
	propertyGridRowEnd
	propertyGridRowStart
	propertyGridTemplateAreas
	propertyGridTemplateColumns
	propertyGridTemplateRows
	propertyHeight
	propertyInset
	propertyJustifyContent
	propertyJustifyItems
	propertyJustifySelf
	propertyLineHeight
	propertyListStyleType
	propertyLogicalBorderColor
	propertyLogicalBorderStyle
	propertyLogicalBorderWidth
	propertyLogicalInset
	propertyLogicalMargin
	propertyLogicalPadding
	propertyMargin
	propertyMaxHeight
	propertyMaxWidth
	propertyMinHeight
	propertyMinWidth
	propertyObjectFit
	propertyObjectPosition
	propertyOpacity
	propertyOrder
	propertyOverflowX
	propertyOverflowY
	propertyPadding
	propertyPosition
	propertyGap
	propertyRotate
	propertyScale
	propertyTableLayout
	propertyTextAlign
	propertyTextDecorationLine
	propertyTextOrientation
	propertyTransform
	propertyTransformOrigin
	propertyTranslate
	propertyVerticalAlign
	propertyVisibility
	propertyPointerEvents
	propertyWhiteSpace
	propertyWritingMode
	propertyWidth
	propertyZIndex
)

type propertyEdge uint8

const (
	propertyNoEdge propertyEdge = iota
	propertyTop
	propertyRight
	propertyBottom
	propertyLeft
)

type propertyCorner uint8

const (
	propertyNoCorner propertyCorner = iota
	propertyTopLeft
	propertyTopRight
	propertyBottomRight
	propertyBottomLeft
)

type propertyLogicalEdge uint8

const (
	propertyNoLogicalEdge propertyLogicalEdge = iota
	propertyBlockStart
	propertyBlockEnd
	propertyInlineStart
	propertyInlineEnd
)

// propertyDefinition is the single source of truth for every ordinary
// longhand represented by ComputedStyle. Its kind and edge select the grammar,
// computer, copier, and serializer below; inherited and invalidation are
// declarative metadata used directly by cascade and CSSOM.
type propertyDefinition struct {
	name      string
	kind      propertyKind
	edge      propertyEdge
	corner    propertyCorner
	logical   propertyLogicalEdge
	inherited bool
	// Font-size computes before other em-dependent longhands. Direction and
	// writing-mode compute before logical properties map into physical slots.
	computeEarly bool
	// CSS excludes direction and unicode-bidi from all.
	excludedFromAll bool
	invalidation    propertyInvalidationClass
}

// propertyDefinitions is kept in canonical byte order so CSSStyleDeclaration
// enumeration, all expansion, and deterministic test/debug output agree.
var propertyDefinitions = [...]propertyDefinition{
	{name: "align-content", kind: propertyAlignContent, invalidation: propertyInvalidatesLayout},
	{name: "align-items", kind: propertyAlignItems, invalidation: propertyInvalidatesLayout},
	{name: "align-self", kind: propertyAlignSelf, invalidation: propertyInvalidatesLayout},
	{name: "aspect-ratio", kind: propertyAspectRatio, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "background-color", kind: propertyBackgroundColor, invalidation: propertyInvalidatesPaint},
	{name: "background-image", kind: propertyBackgroundImage, invalidation: propertyInvalidatesPaint},
	{name: "background-position", kind: propertyBackgroundPosition, invalidation: propertyInvalidatesPaint},
	{name: "background-repeat", kind: propertyBackgroundRepeat, invalidation: propertyInvalidatesPaint},
	{name: "background-size", kind: propertyBackgroundSize, invalidation: propertyInvalidatesPaint},
	{name: "border-block-end-color", kind: propertyLogicalBorderColor, logical: propertyBlockEnd, invalidation: propertyInvalidatesPaint},
	{name: "border-block-end-style", kind: propertyLogicalBorderStyle, logical: propertyBlockEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-block-end-width", kind: propertyLogicalBorderWidth, logical: propertyBlockEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-block-start-color", kind: propertyLogicalBorderColor, logical: propertyBlockStart, invalidation: propertyInvalidatesPaint},
	{name: "border-block-start-style", kind: propertyLogicalBorderStyle, logical: propertyBlockStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-block-start-width", kind: propertyLogicalBorderWidth, logical: propertyBlockStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-bottom-color", kind: propertyBorderColor, edge: propertyBottom, invalidation: propertyInvalidatesPaint},
	{name: "border-bottom-left-radius", kind: propertyBorderRadius, corner: propertyBottomLeft, invalidation: propertyInvalidatesPaint},
	{name: "border-bottom-right-radius", kind: propertyBorderRadius, corner: propertyBottomRight, invalidation: propertyInvalidatesPaint},
	{name: "border-bottom-style", kind: propertyBorderStyle, edge: propertyBottom, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-bottom-width", kind: propertyBorderWidth, edge: propertyBottom, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-collapse", kind: propertyBorderCollapse, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-inline-end-color", kind: propertyLogicalBorderColor, logical: propertyInlineEnd, invalidation: propertyInvalidatesPaint},
	{name: "border-inline-end-style", kind: propertyLogicalBorderStyle, logical: propertyInlineEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-inline-end-width", kind: propertyLogicalBorderWidth, logical: propertyInlineEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-inline-start-color", kind: propertyLogicalBorderColor, logical: propertyInlineStart, invalidation: propertyInvalidatesPaint},
	{name: "border-inline-start-style", kind: propertyLogicalBorderStyle, logical: propertyInlineStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-inline-start-width", kind: propertyLogicalBorderWidth, logical: propertyInlineStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-left-color", kind: propertyBorderColor, edge: propertyLeft, invalidation: propertyInvalidatesPaint},
	{name: "border-left-style", kind: propertyBorderStyle, edge: propertyLeft, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-left-width", kind: propertyBorderWidth, edge: propertyLeft, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-right-color", kind: propertyBorderColor, edge: propertyRight, invalidation: propertyInvalidatesPaint},
	{name: "border-right-style", kind: propertyBorderStyle, edge: propertyRight, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-right-width", kind: propertyBorderWidth, edge: propertyRight, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-spacing", kind: propertyBorderSpacing, inherited: true, invalidation: propertyInvalidatesLayout},
	{name: "border-top-color", kind: propertyBorderColor, edge: propertyTop, invalidation: propertyInvalidatesPaint},
	{name: "border-top-left-radius", kind: propertyBorderRadius, corner: propertyTopLeft, invalidation: propertyInvalidatesPaint},
	{name: "border-top-right-radius", kind: propertyBorderRadius, corner: propertyTopRight, invalidation: propertyInvalidatesPaint},
	{name: "border-top-style", kind: propertyBorderStyle, edge: propertyTop, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "border-top-width", kind: propertyBorderWidth, edge: propertyTop, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "bottom", kind: propertyInset, edge: propertyBottom, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "box-shadow", kind: propertyBoxShadow, invalidation: propertyInvalidatesPaint},
	{name: "box-sizing", kind: propertyBoxSizing, invalidation: propertyInvalidatesLayout},
	{name: "caption-side", kind: propertyCaptionSide, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "color", kind: propertyColor, inherited: true, invalidation: propertyInvalidatesPaint},
	{name: "column-gap", kind: propertyGap, edge: propertyRight, invalidation: propertyInvalidatesLayout},
	{name: "content", kind: propertyContent, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "cursor", kind: propertyCursor, inherited: true, invalidation: propertyInvalidatesPaint},
	{name: "direction", kind: propertyDirection, inherited: true, computeEarly: true, excludedFromAll: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "display", kind: propertyDisplay, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "empty-cells", kind: propertyEmptyCells, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "flex-basis", kind: propertyFlexBasis, invalidation: propertyInvalidatesLayout},
	{name: "flex-direction", kind: propertyFlexDirection, invalidation: propertyInvalidatesLayout},
	{name: "flex-grow", kind: propertyFlexGrow, invalidation: propertyInvalidatesLayout},
	{name: "flex-shrink", kind: propertyFlexShrink, invalidation: propertyInvalidatesLayout},
	{name: "font-family", kind: propertyFontFamily, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "font-size", kind: propertyFontSize, inherited: true, computeEarly: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "font-style", kind: propertyFontStyle, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "font-weight", kind: propertyFontWeight, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "grid-auto-columns", kind: propertyGridAutoColumns, invalidation: propertyInvalidatesLayout},
	{name: "grid-auto-flow", kind: propertyGridAutoFlow, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "grid-auto-rows", kind: propertyGridAutoRows, invalidation: propertyInvalidatesLayout},
	{name: "grid-column-end", kind: propertyGridColumnEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "grid-column-start", kind: propertyGridColumnStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "grid-row-end", kind: propertyGridRowEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "grid-row-start", kind: propertyGridRowStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "grid-template-areas", kind: propertyGridTemplateAreas, invalidation: propertyInvalidatesLayout},
	{name: "grid-template-columns", kind: propertyGridTemplateColumns, invalidation: propertyInvalidatesLayout},
	{name: "grid-template-rows", kind: propertyGridTemplateRows, invalidation: propertyInvalidatesLayout},
	{name: "height", kind: propertyHeight, invalidation: propertyInvalidatesLayout},
	{name: "inset-block-end", kind: propertyLogicalInset, logical: propertyBlockEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "inset-block-start", kind: propertyLogicalInset, logical: propertyBlockStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "inset-inline-end", kind: propertyLogicalInset, logical: propertyInlineEnd, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "inset-inline-start", kind: propertyLogicalInset, logical: propertyInlineStart, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "justify-content", kind: propertyJustifyContent, invalidation: propertyInvalidatesLayout},
	{name: "justify-items", kind: propertyJustifyItems, invalidation: propertyInvalidatesLayout},
	{name: "justify-self", kind: propertyJustifySelf, invalidation: propertyInvalidatesLayout},
	{name: "left", kind: propertyInset, edge: propertyLeft, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "line-height", kind: propertyLineHeight, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "list-style-type", kind: propertyListStyleType, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "margin-block-end", kind: propertyLogicalMargin, logical: propertyBlockEnd, invalidation: propertyInvalidatesLayout},
	{name: "margin-block-start", kind: propertyLogicalMargin, logical: propertyBlockStart, invalidation: propertyInvalidatesLayout},
	{name: "margin-bottom", kind: propertyMargin, edge: propertyBottom, invalidation: propertyInvalidatesLayout},
	{name: "margin-inline-end", kind: propertyLogicalMargin, logical: propertyInlineEnd, invalidation: propertyInvalidatesLayout},
	{name: "margin-inline-start", kind: propertyLogicalMargin, logical: propertyInlineStart, invalidation: propertyInvalidatesLayout},
	{name: "margin-left", kind: propertyMargin, edge: propertyLeft, invalidation: propertyInvalidatesLayout},
	{name: "margin-right", kind: propertyMargin, edge: propertyRight, invalidation: propertyInvalidatesLayout},
	{name: "margin-top", kind: propertyMargin, edge: propertyTop, invalidation: propertyInvalidatesLayout},
	{name: "max-height", kind: propertyMaxHeight, invalidation: propertyInvalidatesLayout},
	{name: "max-width", kind: propertyMaxWidth, invalidation: propertyInvalidatesLayout},
	{name: "min-height", kind: propertyMinHeight, invalidation: propertyInvalidatesLayout},
	{name: "min-width", kind: propertyMinWidth, invalidation: propertyInvalidatesLayout},
	{name: "object-fit", kind: propertyObjectFit, invalidation: propertyInvalidatesPaint},
	{name: "object-position", kind: propertyObjectPosition, invalidation: propertyInvalidatesPaint},
	{name: "opacity", kind: propertyOpacity, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "order", kind: propertyOrder, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "overflow-x", kind: propertyOverflowX, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "overflow-y", kind: propertyOverflowY, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "padding-block-end", kind: propertyLogicalPadding, logical: propertyBlockEnd, invalidation: propertyInvalidatesLayout},
	{name: "padding-block-start", kind: propertyLogicalPadding, logical: propertyBlockStart, invalidation: propertyInvalidatesLayout},
	{name: "padding-bottom", kind: propertyPadding, edge: propertyBottom, invalidation: propertyInvalidatesLayout},
	{name: "padding-inline-end", kind: propertyLogicalPadding, logical: propertyInlineEnd, invalidation: propertyInvalidatesLayout},
	{name: "padding-inline-start", kind: propertyLogicalPadding, logical: propertyInlineStart, invalidation: propertyInvalidatesLayout},
	{name: "padding-left", kind: propertyPadding, edge: propertyLeft, invalidation: propertyInvalidatesLayout},
	{name: "padding-right", kind: propertyPadding, edge: propertyRight, invalidation: propertyInvalidatesLayout},
	{name: "padding-top", kind: propertyPadding, edge: propertyTop, invalidation: propertyInvalidatesLayout},
	{name: "pointer-events", kind: propertyPointerEvents, inherited: true, invalidation: propertyInvalidatesPaint},
	{name: "position", kind: propertyPosition, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "right", kind: propertyInset, edge: propertyRight, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "rotate", kind: propertyRotate, invalidation: propertyInvalidatesPaint},
	{name: "row-gap", kind: propertyGap, edge: propertyBottom, invalidation: propertyInvalidatesLayout},
	{name: "scale", kind: propertyScale, invalidation: propertyInvalidatesPaint},
	{name: "table-layout", kind: propertyTableLayout, invalidation: propertyInvalidatesLayout},
	{name: "text-align", kind: propertyTextAlign, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "text-decoration-line", kind: propertyTextDecorationLine, invalidation: propertyInvalidatesPaint},
	{name: "text-orientation", kind: propertyTextOrientation, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "top", kind: propertyInset, edge: propertyTop, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "transform", kind: propertyTransform, invalidation: propertyInvalidatesPaint},
	{name: "transform-origin", kind: propertyTransformOrigin, invalidation: propertyInvalidatesPaint},
	{name: "translate", kind: propertyTranslate, invalidation: propertyInvalidatesPaint},
	{name: "vertical-align", kind: propertyVerticalAlign, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	// collapse changes table row/column geometry; treating every visibility
	// mutation as layout+paint invalidation is the safe registry contract.
	{name: "visibility", kind: propertyVisibility, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "white-space", kind: propertyWhiteSpace, inherited: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "width", kind: propertyWidth, invalidation: propertyInvalidatesLayout},
	{name: "writing-mode", kind: propertyWritingMode, inherited: true, computeEarly: true, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
	{name: "z-index", kind: propertyZIndex, invalidation: propertyInvalidatesLayout | propertyInvalidatesPaint},
}

var computedPropertyNames = func() []string {
	names := make([]string, len(propertyDefinitions))
	for index := range propertyDefinitions {
		names[index] = propertyDefinitions[index].name
	}
	return names
}()

var allPropertyNames = func() []string {
	names := make([]string, 0, len(propertyDefinitions))
	for index := range propertyDefinitions {
		definition := propertyDefinitions[index]
		if !definition.excludedFromAll {
			names = append(names, definition.name)
		}
	}
	return names
}()

var propertyDefinitionByName = func() map[string]*propertyDefinition {
	byName := make(map[string]*propertyDefinition, len(propertyDefinitions))
	for index := range propertyDefinitions {
		definition := &propertyDefinitions[index]
		byName[definition.name] = definition
	}
	return byName
}()

var singlePropertyTargetByName = func() map[string][]string {
	targets := make(map[string][]string, len(propertyDefinitions))
	for index := range propertyDefinitions {
		name := propertyDefinitions[index].name
		targets[name] = []string{name}
	}
	return targets
}()

var inheritedPropertyDefinitions = func() []propertyDefinition {
	inherited := make([]propertyDefinition, 0, len(propertyDefinitions))
	for index := range propertyDefinitions {
		if propertyDefinitions[index].inherited {
			inherited = append(inherited, propertyDefinitions[index])
		}
	}
	return inherited
}()

var logicalBoxPropertyDefinitions = func() []propertyDefinition {
	logical := make([]propertyDefinition, 0, 24)
	for index := range propertyDefinitions {
		kind := propertyDefinitions[index].kind
		switch kind {
		case propertyLogicalPadding, propertyLogicalInset, propertyLogicalMargin,
			propertyLogicalBorderColor, propertyLogicalBorderStyle, propertyLogicalBorderWidth:
			logical = append(logical, propertyDefinitions[index])
		}
	}
	return logical
}()

var earlyPropertyDefinitions = func() []propertyDefinition {
	early := make([]propertyDefinition, 0, 4)
	for index := range propertyDefinitions {
		if propertyDefinitions[index].computeEarly {
			early = append(early, propertyDefinitions[index])
		}
	}
	return early
}()

var shorthandTargets = map[string][]string{
	"background":          {"background-color"},
	"border":              {"border-top-width", "border-right-width", "border-bottom-width", "border-left-width", "border-top-style", "border-right-style", "border-bottom-style", "border-left-style", "border-top-color", "border-right-color", "border-bottom-color", "border-left-color"},
	"border-block":        {"border-block-start-width", "border-block-start-style", "border-block-start-color", "border-block-end-width", "border-block-end-style", "border-block-end-color"},
	"border-block-end":    {"border-block-end-width", "border-block-end-style", "border-block-end-color"},
	"border-block-start":  {"border-block-start-width", "border-block-start-style", "border-block-start-color"},
	"border-bottom":       {"border-bottom-width", "border-bottom-style", "border-bottom-color"},
	"border-color":        {"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"},
	"border-inline":       {"border-inline-start-width", "border-inline-start-style", "border-inline-start-color", "border-inline-end-width", "border-inline-end-style", "border-inline-end-color"},
	"border-inline-end":   {"border-inline-end-width", "border-inline-end-style", "border-inline-end-color"},
	"border-inline-start": {"border-inline-start-width", "border-inline-start-style", "border-inline-start-color"},
	"border-left":         {"border-left-width", "border-left-style", "border-left-color"},
	"border-right":        {"border-right-width", "border-right-style", "border-right-color"},
	"border-radius":       {"border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius"},
	"border-style":        {"border-top-style", "border-right-style", "border-bottom-style", "border-left-style"},
	"border-top":          {"border-top-width", "border-top-style", "border-top-color"},
	"border-width":        {"border-top-width", "border-right-width", "border-bottom-width", "border-left-width"},
	"flex":                {"flex-grow", "flex-shrink", "flex-basis"},
	"font":                {"font-family", "font-size", "font-style", "font-weight", "line-height"},
	"gap":                 {"row-gap", "column-gap"},
	"grid-column":         {"grid-column-start", "grid-column-end"},
	"grid-area":           {"grid-row-start", "grid-column-start", "grid-row-end", "grid-column-end"},
	"grid-row":            {"grid-row-start", "grid-row-end"},
	"inset":               {"top", "right", "bottom", "left"},
	"inset-block":         {"inset-block-start", "inset-block-end"},
	"inset-inline":        {"inset-inline-start", "inset-inline-end"},
	"list-style":          {"list-style-type"},
	"margin":              {"margin-top", "margin-right", "margin-bottom", "margin-left"},
	"margin-block":        {"margin-block-start", "margin-block-end"},
	"margin-inline":       {"margin-inline-start", "margin-inline-end"},
	"overflow":            {"overflow-x", "overflow-y"},
	"padding":             {"padding-top", "padding-right", "padding-bottom", "padding-left"},
	"padding-block":       {"padding-block-start", "padding-block-end"},
	"padding-inline":      {"padding-inline-start", "padding-inline-end"},
	"text-decoration":     {"text-decoration-line"},
}

type propertyApplyContext struct {
	parentFontSize   float64
	parentFontWeight int
	parentColor      color.NRGBA
	viewport         Viewport
}

func lookupPropertyDefinition(name string) (*propertyDefinition, bool) {
	definition, ok := propertyDefinitionByName[name]
	return definition, ok
}

func declarationTargets(property string) []string {
	if strings.HasPrefix(property, "--") {
		return []string{property}
	}
	if property == "all" {
		return allPropertyNames
	}
	if targets, ok := singlePropertyTargetByName[property]; ok {
		return targets
	}
	return shorthandTargets[property]
}

func remapLogicalCandidates(style *computedStyle, candidatesByTarget map[string][]winningDeclaration) bool {
	if style == nil || len(candidatesByTarget) == 0 {
		return false
	}
	remapped := false
	for index := range logicalBoxPropertyDefinitions {
		definition := logicalBoxPropertyDefinitions[index]
		candidates := candidatesByTarget[definition.name]
		if len(candidates) == 0 {
			continue
		}
		remapped = true
		delete(candidatesByTarget, definition.name)
		physical := physicalBoxProperty(definition.kind, physicalEdgeForLogical(style.writingMode, style.direction, definition.logical))
		for candidateIndex := range candidates {
			candidates[candidateIndex].logicalTarget = definition.name
			candidates[candidateIndex].target = physical
		}
		candidatesByTarget[physical] = append(candidatesByTarget[physical], candidates...)
	}
	return remapped
}

func physicalBoxProperty(kind propertyKind, edge propertyEdge) string {
	switch kind {
	case propertyLogicalPadding:
		switch edge {
		case propertyTop:
			return "padding-top"
		case propertyRight:
			return "padding-right"
		case propertyBottom:
			return "padding-bottom"
		case propertyLeft:
			return "padding-left"
		}
	case propertyLogicalInset:
		switch edge {
		case propertyTop:
			return "top"
		case propertyRight:
			return "right"
		case propertyBottom:
			return "bottom"
		case propertyLeft:
			return "left"
		}
	case propertyLogicalMargin:
		switch edge {
		case propertyTop:
			return "margin-top"
		case propertyRight:
			return "margin-right"
		case propertyBottom:
			return "margin-bottom"
		case propertyLeft:
			return "margin-left"
		}
	case propertyLogicalBorderColor:
		switch edge {
		case propertyTop:
			return "border-top-color"
		case propertyRight:
			return "border-right-color"
		case propertyBottom:
			return "border-bottom-color"
		case propertyLeft:
			return "border-left-color"
		}
	case propertyLogicalBorderStyle:
		switch edge {
		case propertyTop:
			return "border-top-style"
		case propertyRight:
			return "border-right-style"
		case propertyBottom:
			return "border-bottom-style"
		case propertyLeft:
			return "border-left-style"
		}
	case propertyLogicalBorderWidth:
		switch edge {
		case propertyTop:
			return "border-top-width"
		case propertyRight:
			return "border-right-width"
		case propertyBottom:
			return "border-bottom-width"
		case propertyLeft:
			return "border-left-width"
		}
	}
	panic("style: logical box property has no physical edge")
}

func copyComputedProperty(destination *computedStyle, source computedStyle, property string) {
	if definition, ok := lookupPropertyDefinition(property); ok {
		definition.copy(destination, source)
	}
}

func (definition propertyDefinition) copy(destination *computedStyle, source computedStyle) {
	switch definition.kind {
	case propertyAlignContent:
		destination.alignContent = source.alignContent
		destination.alignContentOvf = source.alignContentOvf
	case propertyAlignItems:
		destination.alignItems = source.alignItems
		destination.alignItemsOvf = source.alignItemsOvf
	case propertyAlignSelf:
		destination.alignSelf = source.alignSelf
		destination.alignSelfOvf = source.alignSelfOvf
	case propertyAspectRatio:
		destination.aspectRatio = source.aspectRatio
	case propertyBackgroundColor:
		destination.background = source.background
	case propertyBackgroundImage:
		destination.backgroundImages = source.backgroundImages
	case propertyBackgroundPosition:
		destination.backgroundPosition = source.backgroundPosition
	case propertyBackgroundRepeat:
		destination.backgroundRepeat = source.backgroundRepeat
	case propertyBackgroundSize:
		destination.backgroundSize = source.backgroundSize
	case propertyBorderColor, propertyLogicalBorderColor:
		destinationSide := definition.borderSide(destination)
		sourceSide := definition.borderSide(&source)
		destinationSide.color = sourceSide.color
		destinationSide.hasColor = sourceSide.hasColor
	case propertyBorderCollapse:
		destination.borderCollapse = source.borderCollapse
	case propertyBorderRadius:
		*definition.borderRadius(destination) = *definition.borderRadius(&source)
	case propertyBorderSpacing:
		destination.borderSpacing = source.borderSpacing
	case propertyBorderStyle, propertyLogicalBorderStyle:
		definition.borderSide(destination).style = definition.borderSide(&source).style
	case propertyBorderWidth, propertyLogicalBorderWidth:
		definition.borderSide(destination).width = definition.borderSide(&source).width
	case propertyBoxSizing:
		destination.boxSizing = source.boxSizing
	case propertyBoxShadow:
		destination.boxShadows = source.boxShadows
	case propertyCaptionSide:
		destination.captionSide = source.captionSide
	case propertyColor:
		destination.color = source.color
	case propertyContent:
		destination.content = source.content
	case propertyCursor:
		destination.cursor = source.cursor
	case propertyDirection:
		destination.direction = source.direction
	case propertyWritingMode:
		destination.writingMode = source.writingMode
	case propertyTextOrientation:
		destination.textOrientation = source.textOrientation
	case propertyDisplay:
		destination.display = source.display
	case propertyEmptyCells:
		destination.emptyCells = source.emptyCells
	case propertyFlexBasis:
		destination.flexBasis = source.flexBasis
	case propertyFlexDirection:
		destination.flexDirection = source.flexDirection
	case propertyFlexGrow:
		destination.flexGrow = source.flexGrow
	case propertyFlexShrink:
		destination.flexShrink = source.flexShrink
	case propertyFontFamily:
		destination.fontFamily = source.fontFamily
		destination.fontFamilyValue = source.fontFamilyValue
	case propertyFontSize:
		destination.fontSize = source.fontSize
	case propertyFontStyle:
		destination.fontStyle = source.fontStyle
	case propertyFontWeight:
		destination.fontWeightValue = source.fontWeightValue
	case propertyGridAutoColumns:
		destination.gridAutoColumns = source.gridAutoColumns
	case propertyGridAutoFlow:
		destination.gridAutoFlow = source.gridAutoFlow
	case propertyGridAutoRows:
		destination.gridAutoRows = source.gridAutoRows
	case propertyGridColumnEnd:
		destination.gridColumnEnd = source.gridColumnEnd
	case propertyGridColumnStart:
		destination.gridColumnStart = source.gridColumnStart
	case propertyGridRowEnd:
		destination.gridRowEnd = source.gridRowEnd
	case propertyGridRowStart:
		destination.gridRowStart = source.gridRowStart
	case propertyGridTemplateAreas:
		destination.gridTemplateAreas = source.gridTemplateAreas
	case propertyGridTemplateColumns:
		destination.gridTemplateCols = source.gridTemplateCols
	case propertyGridTemplateRows:
		destination.gridTemplateRows = source.gridTemplateRows
	case propertyHeight:
		destination.height = source.height
	case propertyInset:
		*definition.boxLength(destination) = *definition.boxLength(&source)
	case propertyJustifyContent:
		destination.justifyContent = source.justifyContent
		destination.justifyContentOvf = source.justifyContentOvf
	case propertyJustifyItems:
		destination.justifyItems = source.justifyItems
		destination.justifyItemsOvf = source.justifyItemsOvf
	case propertyJustifySelf:
		destination.justifySelf = source.justifySelf
		destination.justifySelfOvf = source.justifySelfOvf
	case propertyLineHeight:
		destination.lineHeight = source.lineHeight
	case propertyListStyleType:
		destination.listStyleType = source.listStyleType
	case propertyLogicalInset, propertyLogicalMargin, propertyLogicalPadding:
		*definition.logicalBoxLength(destination) = *definition.logicalBoxLength(&source)
	case propertyMargin:
		*definition.boxLength(destination) = *definition.boxLength(&source)
	case propertyMaxHeight:
		destination.maxHeight = source.maxHeight
	case propertyMaxWidth:
		destination.maxWidth = source.maxWidth
	case propertyMinHeight:
		destination.minHeight = source.minHeight
	case propertyMinWidth:
		destination.minWidth = source.minWidth
	case propertyObjectFit:
		destination.objectFit = source.objectFit
	case propertyObjectPosition:
		destination.objectPosition = source.objectPosition
	case propertyOpacity:
		destination.opacity = source.opacity
	case propertyTranslate:
		destination.translate = source.translate
	case propertyRotate:
		destination.rotate = source.rotate
	case propertyScale:
		destination.scale = source.scale
	case propertyTransform:
		destination.transforms = source.transforms
	case propertyTransformOrigin:
		destination.transformOrigin = source.transformOrigin
	case propertyOrder:
		destination.order = source.order
	case propertyOverflowX:
		destination.overflowX = source.overflowX
	case propertyOverflowY:
		destination.overflowY = source.overflowY
	case propertyPadding:
		*definition.boxLength(destination) = *definition.boxLength(&source)
	case propertyPosition:
		destination.position = source.position
	case propertyGap:
		*definition.boxLength(destination) = *definition.boxLength(&source)
		if definition.edge == propertyBottom {
			destination.rowGapNormal = source.rowGapNormal
		} else {
			destination.columnGapNormal = source.columnGapNormal
		}
	case propertyTableLayout:
		destination.tableLayout = source.tableLayout
	case propertyTextAlign:
		destination.textAlign = source.textAlign
	case propertyTextDecorationLine:
		destination.textDecoration = source.textDecoration
		destination.underline = destination.ancestorUnderline || source.textDecoration == TextDecorationUnderline
	case propertyVerticalAlign:
		destination.verticalAlign = source.verticalAlign
	case propertyVisibility:
		destination.visibility = source.visibility
	case propertyPointerEvents:
		destination.pointerEvents = source.pointerEvents
	case propertyWhiteSpace:
		destination.whiteSpace = source.whiteSpace
	case propertyWidth:
		destination.width = source.width
	case propertyZIndex:
		destination.zIndex = source.zIndex
	}
}

func (definition propertyDefinition) resetToInitial(destination *computedStyle, viewport Viewport) {
	definition.copy(destination, cssInitialStyle(viewport))
}

func (definition propertyDefinition) valid(source string, viewport Viewport) bool {
	switch definition.kind {
	case propertyAlignContent:
		_, ok := parseContentAlignment(source, true)
		return ok
	case propertyJustifyContent:
		_, ok := parseContentAlignment(source, false)
		return ok
	case propertyAlignItems, propertyJustifyItems:
		_, ok := parseSelfAlignment(source, false)
		return ok
	case propertyAlignSelf, propertyJustifySelf:
		_, ok := parseSelfAlignment(source, true)
		return ok
	case propertyAspectRatio:
		_, ok := parseAspectRatio(source)
		return ok
	case propertyBackgroundColor:
		_, ok := parseComputedColor(source)
		return ok
	case propertyBackgroundImage:
		_, ok := parseBackgroundImageList(source, 1, viewport)
		return ok
	case propertyBackgroundPosition:
		_, ok := parseBackgroundPositionList(source, 1, viewport)
		return ok
	case propertyBackgroundRepeat:
		_, ok := parseBackgroundRepeatList(source)
		return ok
	case propertyBackgroundSize:
		_, ok := parseBackgroundSizeList(source, 1, viewport)
		return ok
	case propertyBorderColor, propertyLogicalBorderColor:
		_, ok := parseBorderColor(source)
		return ok
	case propertyBorderCollapse:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "separate" || keyword == "collapse")
	case propertyBorderRadius:
		_, ok := parseCornerRadius(source, 1, viewport)
		return ok
	case propertyBorderSpacing:
		_, ok := parseBorderSpacing(source, 1, viewport)
		return ok
	case propertyBorderStyle, propertyLogicalBorderStyle:
		_, ok := parseBorderStyle(source)
		return ok
	case propertyBorderWidth, propertyLogicalBorderWidth:
		_, ok := parseBorderWidth(source, 1, viewport)
		return ok
	case propertyBoxSizing:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "content-box" || keyword == "border-box")
	case propertyBoxShadow:
		_, ok := parseBoxShadowList(source, 1, viewport)
		return ok
	case propertyCaptionSide:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "top" || keyword == "bottom")
	case propertyColor:
		_, ok := parseComputedColor(source)
		return ok
	case propertyContent:
		_, ok := parseContentValue(source)
		return ok
	case propertyCursor:
		_, ok := parseCursor(source)
		return ok
	case propertyDirection:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "ltr" || keyword == "rtl")
	case propertyWritingMode:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "horizontal-tb" || keyword == "vertical-rl" || keyword == "vertical-lr")
	case propertyTextOrientation:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "mixed" || keyword == "upright" || keyword == "sideways")
	case propertyDisplay:
		keyword, ok := singleCSSKeyword(source)
		if !ok {
			return false
		}
		switch keyword {
		case "none", "block", "list-item", "inline", "inline-block", "flex", "inline-flex", "grid", "inline-grid",
			"table", "inline-table", "table-row-group", "table-header-group", "table-footer-group",
			"table-row", "table-cell", "table-column-group", "table-column", "table-caption":
			return true
		default:
			return false
		}
	case propertyEmptyCells:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "show" || keyword == "hide")
	case propertyFlexBasis:
		parsed, ok := parseLength(source, 1, 1, viewport)
		return ok && nonNegativeLength(parsed)
	case propertyFlexDirection:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "row" || keyword == "row-reverse" || keyword == "column" || keyword == "column-reverse")
	case propertyFlexGrow, propertyFlexShrink:
		token, ok := singleCSSNumber(source)
		return ok && token.Number >= 0
	case propertyFontFamily:
		_, _, ok := parseFontFamily(source)
		return ok
	case propertyFontSize:
		parsed, ok := parseLength(source, 1, 1, viewport)
		if !ok || parsed.unit == lengthAuto {
			return false
		}
		resolved := resolveLength(parsed, 1, viewport, 1)
		return resolved > 0 && isFinite(resolved)
	case propertyFontStyle:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "normal" || keyword == "italic" || keyword == "oblique")
	case propertyFontWeight:
		if keyword, ok := singleCSSKeyword(source); ok && (keyword == "bold" || keyword == "bolder" || keyword == "normal" || keyword == "lighter") {
			return true
		}
		token, ok := singleCSSNumber(source)
		return ok && token.Integer && token.Number >= 1 && token.Number <= 1000
	case propertyGridAutoColumns, propertyGridAutoRows:
		_, ok := parseGridAutoTrackList(source, 1, viewport)
		return ok
	case propertyGridAutoFlow:
		_, ok := parseGridAutoFlow(source)
		return ok
	case propertyGridColumnEnd, propertyGridColumnStart, propertyGridRowEnd, propertyGridRowStart:
		_, ok := parseGridLine(source)
		return ok
	case propertyGridTemplateAreas:
		_, ok := parseGridTemplateAreas(source)
		return ok
	case propertyGridTemplateColumns, propertyGridTemplateRows:
		_, ok := parseGridTrackList(source, 1, viewport)
		return ok
	case propertyHeight, propertyMinHeight, propertyMinWidth, propertyWidth:
		parsed, ok := parseLength(source, 1, 1, viewport)
		return ok && nonNegativeLength(parsed)
	case propertyInset, propertyLogicalInset:
		_, ok := parseLength(source, 1, 1, viewport)
		return ok
	case propertyLineHeight:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "normal" {
			return true
		}
		if token, ok := singleCSSNumber(source); ok {
			return token.Number > 0
		}
		parsed, ok := parseLength(source, 1, 1, viewport)
		if !ok || parsed.unit == lengthAuto {
			return false
		}
		resolved := resolveLength(parsed, 1, viewport, 1)
		return resolved > 0 && isFinite(resolved)
	case propertyListStyleType:
		_, ok := parseListStyleType(source)
		return ok
	case propertyMargin, propertyLogicalMargin:
		_, ok := parseLength(source, 1, 1, viewport)
		return ok
	case propertyMaxHeight, propertyMaxWidth:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "none" {
			return true
		}
		parsed, ok := parseLength(source, 1, 1, viewport)
		return ok && parsed.unit != lengthAuto && nonNegativeLength(parsed)
	case propertyObjectFit:
		keyword, ok := singleCSSKeyword(source)
		if !ok {
			return false
		}
		_, fitOK := parseObjectFit(keyword)
		return fitOK
	case propertyObjectPosition, propertyTransformOrigin:
		_, ok := parsePosition2D(source, 1, viewport)
		return ok
	case propertyOpacity:
		_, ok := singleCSSNumber(source)
		return ok
	case propertyTranslate:
		_, ok := parseTranslateValue(source, 1, viewport)
		return ok
	case propertyRotate:
		_, ok := parseRotateValue(source)
		return ok
	case propertyScale:
		_, ok := parseScaleValue(source)
		return ok
	case propertyTransform:
		_, ok := parseTransformList(source, 1, viewport)
		return ok
	case propertyOrder:
		token, ok := singleCSSNumber(source)
		return ok && token.Integer
	case propertyOverflowX, propertyOverflowY:
		keyword, ok := singleCSSKeyword(source)
		return ok && validOverflowKeyword(keyword)
	case propertyLogicalPadding, propertyPadding:
		parsed, ok := parseLength(source, 1, 1, viewport)
		return ok && parsed.unit != lengthAuto && nonNegativeLength(parsed)
	case propertyPosition:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "static" || keyword == "relative" || keyword == "absolute" || keyword == "fixed" || keyword == "sticky")
	case propertyGap:
		_, ok := parseGapValue(source, 1, viewport)
		return ok
	case propertyTableLayout:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "auto" || keyword == "fixed")
	case propertyTextAlign:
		keyword, ok := singleCSSKeyword(source)
		if !ok {
			return false
		}
		switch keyword {
		case "center", "right", "end", "left", "start", "justify":
			return true
		default:
			return false
		}
	case propertyTextDecorationLine:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "none" {
			return true
		}
		return valueContainsKeyword(source, "underline")
	case propertyVerticalAlign:
		if keyword, ok := singleCSSKeyword(source); ok {
			switch keyword {
			case "baseline", "sub", "super", "text-top", "text-bottom", "middle", "top", "bottom":
				return true
			}
		}
		parsed, ok := parseLength(source, 1, 1, viewport)
		return ok && parsed.unit != lengthAuto
	case propertyZIndex:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "auto" {
			return true
		}
		token, ok := singleCSSNumber(source)
		return ok && token.Integer
	case propertyVisibility:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "visible" || keyword == "hidden" || keyword == "collapse")
	case propertyPointerEvents:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "auto" || keyword == "none")
	case propertyWhiteSpace:
		keyword, ok := singleCSSKeyword(source)
		return ok && (keyword == "normal" || keyword == "nowrap" || keyword == "pre" || keyword == "pre-wrap" || keyword == "pre-line" || keyword == "break-spaces")
	default:
		return false
	}
}

func (definition propertyDefinition) apply(style *computedStyle, source string, context propertyApplyContext) {
	switch definition.kind {
	case propertyAlignContent:
		if parsed, ok := parseContentAlignment(source, true); ok {
			style.alignContent = parsed.position
			style.alignContentOvf = parsed.overflow
		}
	case propertyAlignItems:
		if parsed, ok := parseSelfAlignment(source, false); ok {
			style.alignItems = parsed.position
			style.alignItemsOvf = parsed.overflow
		}
	case propertyAlignSelf:
		if parsed, ok := parseSelfAlignment(source, true); ok {
			style.alignSelf = parsed.position
			style.alignSelfOvf = parsed.overflow
		}
	case propertyAspectRatio:
		if parsed, ok := parseAspectRatio(source); ok {
			style.aspectRatio = parsed
		}
	case propertyBackgroundColor:
		if parsed, ok := parseComputedColor(source); ok {
			style.background = parsed
		}
	case propertyBackgroundImage:
		if parsed, ok := parseBackgroundImageList(source, style.fontSize, context.viewport); ok {
			style.backgroundImages = parsed
		}
	case propertyBackgroundPosition:
		if parsed, ok := parseBackgroundPositionList(source, style.fontSize, context.viewport); ok {
			style.backgroundPosition = parsed
		}
	case propertyBackgroundRepeat:
		if parsed, ok := parseBackgroundRepeatList(source); ok {
			style.backgroundRepeat = parsed
		}
	case propertyBackgroundSize:
		if parsed, ok := parseBackgroundSizeList(source, style.fontSize, context.viewport); ok {
			style.backgroundSize = parsed
		}
	case propertyBorderColor, propertyLogicalBorderColor:
		if parsed, ok := parseBorderColor(source); ok {
			applyBorderColor(definition.borderSide(style), parsed)
		}
	case propertyBorderCollapse:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "collapse" {
			style.borderCollapse = BorderCollapseCollapse
		} else {
			style.borderCollapse = BorderCollapseSeparate
		}
	case propertyBorderRadius:
		if parsed, ok := parseCornerRadius(source, style.fontSize, context.viewport); ok {
			*definition.borderRadius(style) = parsed
		}
	case propertyBorderSpacing:
		if parsed, ok := parseBorderSpacing(source, style.fontSize, context.viewport); ok {
			style.borderSpacing = parsed
		}
	case propertyBorderStyle, propertyLogicalBorderStyle:
		if parsed, ok := parseBorderStyle(source); ok {
			definition.borderSide(style).style = parsed
		}
	case propertyBorderWidth, propertyLogicalBorderWidth:
		if parsed, ok := parseBorderWidth(source, style.fontSize, context.viewport); ok {
			definition.borderSide(style).width = parsed
		}
	case propertyBoxSizing:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "border-box" {
			style.boxSizing = BoxSizingBorderBox
		} else {
			style.boxSizing = BoxSizingContentBox
		}
	case propertyBoxShadow:
		if parsed, ok := parseBoxShadowList(source, style.fontSize, context.viewport); ok {
			style.boxShadows = parsed
		}
	case propertyCaptionSide:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "bottom" {
			style.captionSide = CaptionSideBottom
		} else {
			style.captionSide = CaptionSideTop
		}
	case propertyColor:
		if parsed, ok := parseComputedColor(source); ok {
			style.color = parsed.resolve(context.parentColor)
		}
	case propertyContent:
		if parsed, ok := parseContentValue(source); ok {
			style.content = parsed
		}
	case propertyCursor:
		if parsed, ok := parseCursor(source); ok {
			style.cursor = parsed
		}
	case propertyDirection:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "rtl" {
			style.direction = DirectionRTL
		} else {
			style.direction = DirectionLTR
		}
	case propertyWritingMode:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "vertical-rl":
			style.writingMode = WritingModeVerticalRL
		case "vertical-lr":
			style.writingMode = WritingModeVerticalLR
		default:
			style.writingMode = WritingModeHorizontalTB
		}
	case propertyTextOrientation:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "upright":
			style.textOrientation = TextOrientationUpright
		case "sideways":
			style.textOrientation = TextOrientationSideways
		default:
			style.textOrientation = TextOrientationMixed
		}
	case propertyDisplay:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "none":
			style.display = displayNone
		case "block":
			style.display = displayBlock
		case "list-item":
			style.display = displayListItem
		case "flex":
			style.display = displayFlex
		case "inline-flex":
			style.display = displayInlineFlex
		case "grid":
			style.display = displayGrid
		case "inline-grid":
			style.display = displayInlineGrid
		case "inline":
			style.display = displayInline
		case "inline-block":
			style.display = displayInlineBlock
		case "table":
			style.display = DisplayTable
		case "inline-table":
			style.display = DisplayInlineTable
		case "table-row-group":
			style.display = DisplayTableRowGroup
		case "table-header-group":
			style.display = DisplayTableHeaderGroup
		case "table-footer-group":
			style.display = DisplayTableFooterGroup
		case "table-row":
			style.display = DisplayTableRow
		case "table-cell":
			style.display = DisplayTableCell
		case "table-column-group":
			style.display = DisplayTableColumnGroup
		case "table-column":
			style.display = DisplayTableColumn
		case "table-caption":
			style.display = DisplayTableCaption
		}
	case propertyEmptyCells:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "hide" {
			style.emptyCells = EmptyCellsHide
		} else {
			style.emptyCells = EmptyCellsShow
		}
	case propertyFlexBasis:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && nonNegativeLength(parsed) {
			style.flexBasis = parsed
		}
	case propertyFlexDirection:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "row-reverse":
			style.flexDirection = FlexDirectionRowReverse
		case "column":
			style.flexDirection = FlexDirectionColumn
		case "column-reverse":
			style.flexDirection = FlexDirectionColumnReverse
		default:
			style.flexDirection = FlexDirectionRow
		}
	case propertyFlexGrow:
		if token, ok := singleCSSNumber(source); ok && token.Number >= 0 {
			style.flexGrow = token.Number
		}
	case propertyFlexShrink:
		if token, ok := singleCSSNumber(source); ok && token.Number >= 0 {
			style.flexShrink = token.Number
		}
	case propertyFontFamily:
		if serialized, selected, ok := parseFontFamily(source); ok {
			style.fontFamilyValue = serialized
			style.fontFamily = selected
		}
	case propertyFontSize:
		if parsed, ok := parseLength(source, context.parentFontSize, context.parentFontSize, context.viewport); ok && parsed.unit != lengthAuto {
			resolved := resolveLength(parsed, context.parentFontSize, context.viewport, context.parentFontSize)
			if resolved > 0 && isFinite(resolved) {
				style.fontSize = resolved
			}
		}
	case propertyFontStyle:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "italic" {
			style.fontStyle = FontStyleItalic
		} else if keyword == "oblique" {
			style.fontStyle = FontStyleOblique
		} else {
			style.fontStyle = FontStyleNormal
		}
	case propertyFontWeight:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "bold":
			style.fontWeightValue = 700
		case "bolder":
			style.fontWeightValue = relativeFontWeight(context.parentFontWeight, true)
		case "normal":
			style.fontWeightValue = 400
		case "lighter":
			style.fontWeightValue = relativeFontWeight(context.parentFontWeight, false)
		default:
			if token, ok := singleCSSNumber(source); ok && token.Integer && token.Number >= 1 && token.Number <= 1000 {
				style.fontWeightValue = int(token.Number)
			}
		}
	case propertyGridAutoColumns:
		if parsed, ok := parseGridAutoTrackList(source, style.fontSize, context.viewport); ok {
			style.gridAutoColumns = parsed
		}
	case propertyGridAutoFlow:
		if parsed, ok := parseGridAutoFlow(source); ok {
			style.gridAutoFlow = parsed
		}
	case propertyGridAutoRows:
		if parsed, ok := parseGridAutoTrackList(source, style.fontSize, context.viewport); ok {
			style.gridAutoRows = parsed
		}
	case propertyGridColumnEnd:
		if parsed, ok := parseGridLine(source); ok {
			style.gridColumnEnd = parsed
		}
	case propertyGridColumnStart:
		if parsed, ok := parseGridLine(source); ok {
			style.gridColumnStart = parsed
		}
	case propertyGridRowEnd:
		if parsed, ok := parseGridLine(source); ok {
			style.gridRowEnd = parsed
		}
	case propertyGridRowStart:
		if parsed, ok := parseGridLine(source); ok {
			style.gridRowStart = parsed
		}
	case propertyGridTemplateAreas:
		if parsed, ok := parseGridTemplateAreas(source); ok {
			style.gridTemplateAreas = parsed
		}
	case propertyGridTemplateColumns:
		if parsed, ok := parseGridTrackList(source, style.fontSize, context.viewport); ok {
			style.gridTemplateCols = parsed
		}
	case propertyGridTemplateRows:
		if parsed, ok := parseGridTrackList(source, style.fontSize, context.viewport); ok {
			style.gridTemplateRows = parsed
		}
	case propertyHeight:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && nonNegativeLength(parsed) {
			style.height = parsed
		}
	case propertyInset:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok {
			*definition.boxLength(style) = parsed
		}
	case propertyLogicalInset:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok {
			*definition.logicalBoxLength(style) = parsed
		}
	case propertyJustifyContent:
		if parsed, ok := parseContentAlignment(source, false); ok {
			style.justifyContent = parsed.position
			style.justifyContentOvf = parsed.overflow
		}
	case propertyJustifyItems:
		if parsed, ok := parseSelfAlignment(source, false); ok {
			style.justifyItems = parsed.position
			style.justifyItemsOvf = parsed.overflow
		}
	case propertyJustifySelf:
		if parsed, ok := parseSelfAlignment(source, true); ok {
			style.justifySelf = parsed.position
			style.justifySelfOvf = parsed.overflow
		}
	case propertyLineHeight:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "normal" {
			style.lineHeight = computedLineHeight{value: 1.2, normal: true}
		} else if token, ok := singleCSSNumber(source); ok && token.Number > 0 {
			style.lineHeight = computedLineHeight{value: token.Number}
		} else if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && parsed.unit != lengthAuto {
			resolved := resolveLength(parsed, style.fontSize, context.viewport, style.lineHeight.pixels(style.fontSize))
			if resolved > 0 && isFinite(resolved) {
				style.lineHeight = computedLineHeight{value: resolved, absolute: true}
			}
		}
	case propertyListStyleType:
		if parsed, ok := parseListStyleType(source); ok {
			style.listStyleType = parsed
		}
	case propertyLogicalMargin:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok {
			*definition.logicalBoxLength(style) = parsed
		}
	case propertyLogicalPadding:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && parsed.unit != lengthAuto && nonNegativeLength(parsed) {
			*definition.logicalBoxLength(style) = parsed
		}
	case propertyMargin:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok {
			*definition.boxLength(style) = parsed
		}
	case propertyMaxHeight:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "none" {
			style.maxHeight = length{unit: lengthAuto}
		} else if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && parsed.unit != lengthAuto && nonNegativeLength(parsed) {
			style.maxHeight = parsed
		}
	case propertyMaxWidth:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "none" {
			style.maxWidth = length{unit: lengthAuto}
		} else if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && parsed.unit != lengthAuto && nonNegativeLength(parsed) {
			style.maxWidth = parsed
		}
	case propertyMinWidth:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "auto" {
			style.minWidth = px(0)
		} else if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && nonNegativeLength(parsed) {
			style.minWidth = parsed
		}
	case propertyMinHeight:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "auto" {
			style.minHeight = px(0)
		} else if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && nonNegativeLength(parsed) {
			style.minHeight = parsed
		}
	case propertyObjectFit:
		if keyword, ok := singleCSSKeyword(source); ok {
			if fit, fitOK := parseObjectFit(keyword); fitOK {
				style.objectFit = fit
			}
		}
	case propertyObjectPosition:
		if parsed, ok := parsePosition2D(source, style.fontSize, context.viewport); ok {
			style.objectPosition = parsed
		}
	case propertyOpacity:
		if token, ok := singleCSSNumber(source); ok {
			style.opacity = clamp(token.Number, 0, 1)
		}
	case propertyTranslate:
		if parsed, ok := parseTranslateValue(source, style.fontSize, context.viewport); ok {
			style.translate = parsed
		}
	case propertyRotate:
		if parsed, ok := parseRotateValue(source); ok {
			style.rotate = parsed
		}
	case propertyScale:
		if parsed, ok := parseScaleValue(source); ok {
			style.scale = parsed
		}
	case propertyTransform:
		if parsed, ok := parseTransformList(source, style.fontSize, context.viewport); ok {
			style.transforms = parsed
		}
	case propertyTransformOrigin:
		if parsed, ok := parsePosition2D(source, style.fontSize, context.viewport); ok {
			style.transformOrigin = parsed
		}
	case propertyOrder:
		if token, ok := singleCSSNumber(source); ok && token.Integer {
			style.order = int(token.Number)
		}
	case propertyOverflowX:
		if keyword, ok := singleCSSKeyword(source); ok {
			style.overflowX = parseOverflowMode(keyword)
		}
	case propertyOverflowY:
		if keyword, ok := singleCSSKeyword(source); ok {
			style.overflowY = parseOverflowMode(keyword)
		}
	case propertyPadding:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && parsed.unit != lengthAuto && nonNegativeLength(parsed) {
			*definition.boxLength(style) = parsed
		}
	case propertyPosition:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "relative":
			style.position = PositionRelative
		case "absolute":
			style.position = PositionAbsolute
		case "fixed":
			style.position = PositionFixed
		case "sticky":
			style.position = PositionSticky
		default:
			style.position = PositionStatic
		}
	case propertyGap:
		if parsed, ok := parseGapValue(source, style.fontSize, context.viewport); ok {
			*definition.boxLength(style) = parsed.length
			if definition.edge == propertyBottom {
				style.rowGapNormal = parsed.normal
			} else {
				style.columnGapNormal = parsed.normal
			}
		}
	case propertyTableLayout:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "fixed" {
			style.tableLayout = TableLayoutFixed
		} else {
			style.tableLayout = TableLayoutAuto
		}
	case propertyTextAlign:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "center":
			style.textAlign = alignCenter
		case "right":
			style.textAlign = alignRight
		case "end":
			style.textAlign = alignEnd
		case "left":
			style.textAlign = alignLeft
		case "start":
			style.textAlign = alignStart
		case "justify":
			style.textAlign = alignJustify
		}
	case propertyTextDecorationLine:
		if valueContainsKeyword(source, "underline") {
			style.textDecoration = TextDecorationUnderline
			style.underline = true
		} else if keyword, ok := singleCSSKeyword(source); ok && keyword == "none" {
			style.textDecoration = TextDecorationNone
			style.underline = style.ancestorUnderline
		}
	case propertyVerticalAlign:
		if keyword, ok := singleCSSKeyword(source); ok {
			mode := VerticalAlignBaseline
			switch keyword {
			case "sub":
				mode = VerticalAlignSub
			case "super":
				mode = VerticalAlignSuper
			case "text-top":
				mode = VerticalAlignTextTop
			case "text-bottom":
				mode = VerticalAlignTextBottom
			case "middle":
				mode = VerticalAlignMiddle
			case "top":
				mode = VerticalAlignTop
			case "bottom":
				mode = VerticalAlignBottom
			}
			style.verticalAlign = VerticalAlignment{mode: mode}
		} else if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && parsed.unit != lengthAuto {
			style.verticalAlign = VerticalAlignment{mode: VerticalAlignLength, offset: parsed}
		}
	case propertyVisibility:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "hidden" {
			style.visibility = VisibilityHidden
		} else if keyword == "collapse" {
			style.visibility = VisibilityCollapse
		} else {
			style.visibility = VisibilityVisible
		}
	case propertyPointerEvents:
		keyword, _ := singleCSSKeyword(source)
		if keyword == "none" {
			style.pointerEvents = PointerEventsNone
		} else {
			style.pointerEvents = PointerEventsAuto
		}
	case propertyWhiteSpace:
		keyword, _ := singleCSSKeyword(source)
		switch keyword {
		case "nowrap":
			style.whiteSpace = WhiteSpaceNoWrap
		case "pre":
			style.whiteSpace = WhiteSpacePre
		case "pre-wrap":
			style.whiteSpace = WhiteSpacePreWrap
		case "pre-line":
			style.whiteSpace = WhiteSpacePreLine
		case "break-spaces":
			style.whiteSpace = WhiteSpaceBreakSpaces
		default:
			style.whiteSpace = WhiteSpaceNormal
		}
	case propertyWidth:
		if parsed, ok := parseLength(source, style.fontSize, style.fontSize, context.viewport); ok && nonNegativeLength(parsed) {
			style.width = parsed
		}
	case propertyZIndex:
		if keyword, ok := singleCSSKeyword(source); ok && keyword == "auto" {
			style.zIndex = ZIndex{auto: true}
		} else if token, ok := singleCSSNumber(source); ok && token.Integer {
			style.zIndex = ZIndex{value: int(token.Number)}
		}
	}
}

func (definition propertyDefinition) serialize(computed ComputedStyle) string {
	switch definition.kind {
	case propertyAlignContent:
		return serializeContentAlignment(computed.alignContent, computed.alignContentOvf)
	case propertyAlignItems:
		return serializeSelfAlignment(computed.alignItems, computed.alignItemsOvf)
	case propertyAlignSelf:
		return serializeSelfAlignment(computed.alignSelf, computed.alignSelfOvf)
	case propertyAspectRatio:
		return serializeAspectRatio(computed.aspectRatio)
	case propertyBackgroundColor:
		background, _ := computed.Background()
		return serializeComputedColor(background)
	case propertyBackgroundImage:
		return serializeBackgroundImageList(computed.backgroundImages, computed.color)
	case propertyBackgroundPosition:
		return serializeBackgroundPositionList(computed.backgroundPosition)
	case propertyBackgroundRepeat:
		return serializeBackgroundRepeatList(computed.backgroundRepeat)
	case propertyBackgroundSize:
		return serializeBackgroundSizeList(computed.backgroundSize)
	case propertyBorderColor, propertyLogicalBorderColor:
		return serializeComputedBorderColor(*definition.borderSide(&computed), computed.color)
	case propertyBorderCollapse:
		if computed.borderCollapse == BorderCollapseCollapse {
			return "collapse"
		}
		return "separate"
	case propertyBorderRadius:
		return serializeComputedCornerRadius(*definition.borderRadius(&computed))
	case propertyBorderSpacing:
		horizontal := serializeComputedLength(computed.borderSpacing.horizontal)
		vertical := serializeComputedLength(computed.borderSpacing.vertical)
		if horizontal == vertical {
			return horizontal
		}
		return horizontal + " " + vertical
	case propertyBorderStyle, propertyLogicalBorderStyle:
		return serializeComputedBorderStyle(definition.borderSide(&computed).style)
	case propertyBorderWidth, propertyLogicalBorderWidth:
		return serializeComputedBorderWidth(*definition.borderSide(&computed))
	case propertyBoxSizing:
		if computed.boxSizing == BoxSizingBorderBox {
			return "border-box"
		}
		return "content-box"
	case propertyBoxShadow:
		return serializeBoxShadowList(computed.boxShadows, computed.color)
	case propertyCaptionSide:
		if computed.captionSide == CaptionSideBottom {
			return "bottom"
		}
		return "top"
	case propertyColor:
		return serializeComputedColor(computed.color)
	case propertyContent:
		return serializeContentValue(computed.content)
	case propertyCursor:
		return serializeCursor(computed.cursor)
	case propertyDirection:
		if computed.direction == DirectionRTL {
			return "rtl"
		}
		return "ltr"
	case propertyWritingMode:
		switch computed.writingMode {
		case WritingModeVerticalRL:
			return "vertical-rl"
		case WritingModeVerticalLR:
			return "vertical-lr"
		default:
			return "horizontal-tb"
		}
	case propertyTextOrientation:
		switch computed.textOrientation {
		case TextOrientationUpright:
			return "upright"
		case TextOrientationSideways:
			return "sideways"
		default:
			return "mixed"
		}
	case propertyDisplay:
		return serializeComputedDisplay(computed.display)
	case propertyEmptyCells:
		if computed.emptyCells == EmptyCellsHide {
			return "hide"
		}
		return "show"
	case propertyFlexBasis:
		return serializeComputedLength(computed.flexBasis)
	case propertyFlexDirection:
		switch computed.flexDirection {
		case FlexDirectionRowReverse:
			return "row-reverse"
		case FlexDirectionColumn:
			return "column"
		case FlexDirectionColumnReverse:
			return "column-reverse"
		default:
			return "row"
		}
	case propertyFlexGrow:
		return serializeComputedNumber(computed.flexGrow)
	case propertyFlexShrink:
		return serializeComputedNumber(computed.flexShrink)
	case propertyFontFamily:
		return computed.fontFamilyValue
	case propertyFontSize:
		return serializeComputedNumber(computed.fontSize) + "px"
	case propertyFontStyle:
		if computed.fontStyle == FontStyleItalic {
			return "italic"
		}
		if computed.fontStyle == FontStyleOblique {
			return "oblique"
		}
		return "normal"
	case propertyFontWeight:
		return strconv.Itoa(computed.fontWeightValue)
	case propertyGridAutoColumns:
		return serializeGridTrackList(computed.gridAutoColumns)
	case propertyGridAutoFlow:
		return serializeGridAutoFlow(computed.gridAutoFlow)
	case propertyGridAutoRows:
		return serializeGridTrackList(computed.gridAutoRows)
	case propertyGridColumnEnd:
		return serializeGridLine(computed.gridColumnEnd)
	case propertyGridColumnStart:
		return serializeGridLine(computed.gridColumnStart)
	case propertyGridRowEnd:
		return serializeGridLine(computed.gridRowEnd)
	case propertyGridRowStart:
		return serializeGridLine(computed.gridRowStart)
	case propertyGridTemplateAreas:
		return serializeGridTemplateAreas(computed.gridTemplateAreas)
	case propertyGridTemplateColumns:
		return serializeGridTrackList(computed.gridTemplateCols)
	case propertyGridTemplateRows:
		return serializeGridTrackList(computed.gridTemplateRows)
	case propertyHeight:
		return serializeComputedLength(computed.height)
	case propertyInset:
		return serializeComputedLength(*definition.boxLength(&computed))
	case propertyJustifyContent:
		return serializeContentAlignment(computed.justifyContent, computed.justifyContentOvf)
	case propertyJustifyItems:
		return serializeSelfAlignment(computed.justifyItems, computed.justifyItemsOvf)
	case propertyJustifySelf:
		return serializeSelfAlignment(computed.justifySelf, computed.justifySelfOvf)
	case propertyLineHeight:
		if computed.lineHeight.normal {
			return "normal"
		}
		value := serializeComputedNumber(computed.lineHeight.value)
		if computed.lineHeight.absolute {
			value += "px"
		}
		return value
	case propertyListStyleType:
		return serializeComputedListStyle(computed.listStyleType)
	case propertyLogicalInset, propertyLogicalMargin, propertyLogicalPadding:
		return serializeComputedLength(*definition.logicalBoxLength(&computed))
	case propertyMargin, propertyPadding:
		return serializeComputedLength(*definition.boxLength(&computed))
	case propertyMaxHeight:
		if computed.maxHeight.unit == LengthAuto {
			return "none"
		}
		return serializeComputedLength(computed.maxHeight)
	case propertyMaxWidth:
		if computed.maxWidth.unit == LengthAuto {
			return "none"
		}
		return serializeComputedLength(computed.maxWidth)
	case propertyMinWidth:
		return serializeComputedLength(computed.minWidth)
	case propertyMinHeight:
		return serializeComputedLength(computed.minHeight)
	case propertyObjectFit:
		return serializeObjectFit(computed.objectFit)
	case propertyObjectPosition:
		return serializePosition2D(computed.objectPosition)
	case propertyOpacity:
		return serializeComputedNumber(computed.opacity)
	case propertyTranslate:
		return serializeTranslateValue(computed.translate)
	case propertyRotate:
		return serializeRotateValue(computed.rotate)
	case propertyScale:
		return serializeScaleValue(computed.scale)
	case propertyTransform:
		return serializeTransformList(computed.transforms)
	case propertyTransformOrigin:
		return serializePosition2D(computed.transformOrigin)
	case propertyOrder:
		return strconv.Itoa(computed.order)
	case propertyOverflowX:
		return serializeOverflowMode(computed.overflowX)
	case propertyOverflowY:
		return serializeOverflowMode(computed.overflowY)
	case propertyPosition:
		switch computed.position {
		case PositionRelative:
			return "relative"
		case PositionAbsolute:
			return "absolute"
		case PositionFixed:
			return "fixed"
		case PositionSticky:
			return "sticky"
		default:
			return "static"
		}
	case propertyGap:
		if definition.edge == propertyBottom && computed.rowGapNormal || definition.edge == propertyRight && computed.columnGapNormal {
			return "normal"
		}
		return serializeComputedLength(*definition.boxLength(&computed))
	case propertyTableLayout:
		if computed.tableLayout == TableLayoutFixed {
			return "fixed"
		}
		return "auto"
	case propertyTextAlign:
		return serializeComputedTextAlignment(computed.textAlign)
	case propertyTextDecorationLine:
		if computed.textDecoration == TextDecorationUnderline {
			return "underline"
		}
		return "none"
	case propertyVerticalAlign:
		switch computed.verticalAlign.mode {
		case VerticalAlignSub:
			return "sub"
		case VerticalAlignSuper:
			return "super"
		case VerticalAlignTextTop:
			return "text-top"
		case VerticalAlignTextBottom:
			return "text-bottom"
		case VerticalAlignMiddle:
			return "middle"
		case VerticalAlignTop:
			return "top"
		case VerticalAlignBottom:
			return "bottom"
		case VerticalAlignLength:
			return serializeComputedLength(computed.verticalAlign.offset)
		default:
			return "baseline"
		}
	case propertyVisibility:
		switch computed.visibility {
		case VisibilityHidden:
			return "hidden"
		case VisibilityCollapse:
			return "collapse"
		default:
			return "visible"
		}
	case propertyPointerEvents:
		if computed.pointerEvents == PointerEventsNone {
			return "none"
		}
		return "auto"
	case propertyWhiteSpace:
		switch computed.whiteSpace {
		case WhiteSpaceNoWrap:
			return "nowrap"
		case WhiteSpacePre:
			return "pre"
		case WhiteSpacePreWrap:
			return "pre-wrap"
		case WhiteSpacePreLine:
			return "pre-line"
		case WhiteSpaceBreakSpaces:
			return "break-spaces"
		default:
			return "normal"
		}
	case propertyWidth:
		return serializeComputedLength(computed.width)
	case propertyZIndex:
		if computed.zIndex.auto {
			return "auto"
		}
		return strconv.Itoa(computed.zIndex.value)
	default:
		return ""
	}
}

func (definition propertyDefinition) borderSide(style *computedStyle) *borderSide {
	edge := definition.edge
	if edge == propertyNoEdge && definition.logical != propertyNoLogicalEdge {
		edge = physicalEdgeForLogical(style.writingMode, style.direction, definition.logical)
	}
	switch edge {
	case propertyTop:
		return &style.borderTop
	case propertyRight:
		return &style.borderRight
	case propertyBottom:
		return &style.borderBottom
	case propertyLeft:
		return &style.borderLeft
	default:
		panic("style: border property has no edge")
	}
}

func (definition propertyDefinition) borderRadius(style *computedStyle) *CornerRadius {
	switch definition.corner {
	case propertyTopLeft:
		return &style.borderRadii.topLeft
	case propertyTopRight:
		return &style.borderRadii.topRight
	case propertyBottomRight:
		return &style.borderRadii.bottomRight
	case propertyBottomLeft:
		return &style.borderRadii.bottomLeft
	default:
		panic("style: border-radius property has no corner")
	}
}

func (definition propertyDefinition) boxLength(style *computedStyle) *length {
	switch definition.kind {
	case propertyGap:
		if definition.edge == propertyBottom {
			return &style.rowGap
		}
		if definition.edge == propertyRight {
			return &style.columnGap
		}
	case propertyInset:
		switch definition.edge {
		case propertyTop:
			return &style.top
		case propertyRight:
			return &style.right
		case propertyBottom:
			return &style.bottom
		case propertyLeft:
			return &style.left
		}
	case propertyMargin:
		switch definition.edge {
		case propertyTop:
			return &style.marginTop
		case propertyRight:
			return &style.marginRight
		case propertyBottom:
			return &style.marginBottom
		case propertyLeft:
			return &style.marginLeft
		}
	case propertyPadding:
		switch definition.edge {
		case propertyTop:
			return &style.paddingTop
		case propertyRight:
			return &style.paddingRight
		case propertyBottom:
			return &style.paddingBottom
		case propertyLeft:
			return &style.paddingLeft
		}
	}
	panic("style: box property has no edge")
}

func (definition propertyDefinition) logicalBoxLength(style *computedStyle) *length {
	physicalKind := propertyKind(0)
	switch definition.kind {
	case propertyLogicalPadding:
		physicalKind = propertyPadding
	case propertyLogicalInset:
		physicalKind = propertyInset
	case propertyLogicalMargin:
		physicalKind = propertyMargin
	default:
		panic("style: property is not a logical box property")
	}
	physical := physicalEdgeForLogical(style.writingMode, style.direction, definition.logical)
	return propertyDefinition{kind: physicalKind, edge: physical}.boxLength(style)
}

func physicalEdgeForLogical(mode WritingMode, direction Direction, logical propertyLogicalEdge) propertyEdge {
	switch logical {
	case propertyBlockStart:
		switch mode {
		case WritingModeVerticalRL:
			return propertyRight
		case WritingModeVerticalLR:
			return propertyLeft
		default:
			return propertyTop
		}
	case propertyBlockEnd:
		switch mode {
		case WritingModeVerticalRL:
			return propertyLeft
		case WritingModeVerticalLR:
			return propertyRight
		default:
			return propertyBottom
		}
	case propertyInlineStart:
		if mode == WritingModeHorizontalTB {
			if direction == DirectionRTL {
				return propertyRight
			}
			return propertyLeft
		}
		if direction == DirectionRTL {
			return propertyBottom
		}
		return propertyTop
	case propertyInlineEnd:
		if mode == WritingModeHorizontalTB {
			if direction == DirectionRTL {
				return propertyLeft
			}
			return propertyRight
		}
		if direction == DirectionRTL {
			return propertyTop
		}
		return propertyBottom
	default:
		panic("style: logical property has no edge")
	}
}

func validCascadedDeclaration(declaration css.Declaration, viewport Viewport) bool {
	return validComputedDeclaration(declaration, viewport)
}

// SupportsDeclaration reports whether the current style engine recognizes a
// parsed declaration's property and value grammar. It is the browser-owned
// stylesheet graph's capability boundary for @supports import conditions;
// it performs no cascade or DOM-dependent computation.
func SupportsDeclaration(declaration css.Declaration) bool {
	if strings.HasPrefix(declaration.Property, "--") {
		return css.ValidCustomPropertyValue(declaration.Value)
	}
	// Tailwind v4 uses this legacy WebKit declaration solely as the positive
	// arm of a feature query that installs ordinary custom-property fallbacks
	// in engines without CSS @property registration. Gossamer needs that
	// fallback arm, so recognize the bounded probe without exposing a false
	// computed hyphens property.
	if declaration.Property == "-webkit-hyphens" {
		keyword, ok := singleCSSKeyword(declaration.Value)
		return ok && (keyword == "none" || keyword == "manual" || keyword == "auto")
	}
	if len(declarationTargets(declaration.Property)) == 0 {
		return false
	}
	if css.ContainsVarFunction(declaration.Value) {
		return css.ValidVariableFunctions(declaration.Value)
	}
	return validComputedDeclaration(declaration, Viewport{Width: 800, Height: 600, InitialFontSize: 16})
}

func validComputedDeclaration(declaration css.Declaration, viewport Viewport) bool {
	if definition, ok := lookupPropertyDefinition(declaration.Property); ok {
		return definition.valid(declaration.Value, viewport)
	}

	switch declaration.Property {
	case "all":
		return cssWideKeyword(declaration.Value) != ""
	case "font":
		_, _, _, _, _, ok := parseFontShorthand(declaration.Value, viewport)
		return ok
	case "flex":
		_, _, _, ok := parseFlexShorthand(declaration.Value, 1, viewport)
		return ok
	case "gap":
		_, _, ok := parseGapShorthand(declaration.Value, 1, viewport)
		return ok
	case "grid-column", "grid-row":
		_, _, ok := parseGridLineShorthand(declaration.Value)
		return ok
	case "grid-area":
		_, _, _, _, ok := parseGridAreaShorthand(declaration.Value)
		return ok
	case "background":
		_, ok := parseFirstComputedColor(declaration.Value)
		return ok
	case "padding":
		_, ok := parsePaddingLengths(declaration.Value, 1, viewport)
		return ok
	case "padding-block", "padding-inline":
		_, _, ok := parseLogicalPaddingShorthand(declaration.Value, 1, viewport)
		return ok
	case "inset-block", "inset-inline", "margin-block", "margin-inline":
		_, _, ok := parseLogicalBoxLengths(declaration.Value, 1, viewport, false)
		return ok
	case "border", "border-top", "border-right", "border-bottom", "border-left",
		"border-block", "border-block-start", "border-block-end",
		"border-inline", "border-inline-start", "border-inline-end":
		_, ok := parseBorderShorthand(declaration.Value, 1, viewport)
		return ok
	case "border-width":
		_, ok := parseBorderWidths(declaration.Value, 1, viewport)
		return ok
	case "border-style":
		_, ok := parseBorderStyles(declaration.Value)
		return ok
	case "border-color":
		_, ok := parseBorderColors(declaration.Value)
		return ok
	case "border-radius":
		_, ok := parseBorderRadiusShorthand(declaration.Value, 1, viewport)
		return ok
	case "text-decoration":
		if keyword, ok := singleCSSKeyword(declaration.Value); ok && keyword == "none" {
			return true
		}
		return valueContainsKeyword(declaration.Value, "underline")
	case "list-style":
		_, ok := parseListStyleType(declaration.Value)
		return ok
	case "margin", "inset":
		_, ok := parseBoxLengths(declaration.Value, 1, viewport)
		return ok
	case "overflow":
		_, _, ok := parseOverflowShorthand(declaration.Value)
		return ok
	default:
		return false
	}
}

func parseBorderSpacing(source string, fontSize float64, viewport Viewport) (BorderSpacing, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) < 1 || len(value.terms) > 2 {
		return BorderSpacing{}, false
	}
	parsed := [2]Length{}
	for index, term := range value.terms {
		candidate, candidateOK := parseLengthComponent(term, value.source, fontSize, viewport)
		if !candidateOK || candidate.unit == lengthAuto || candidate.DependsOnPercent() {
			return BorderSpacing{}, false
		}
		resolved := resolveLength(candidate, 0, viewport, math.NaN())
		if !isFinite(resolved) || resolved < 0 {
			return BorderSpacing{}, false
		}
		parsed[index] = px(resolved)
	}
	if len(value.terms) == 1 {
		parsed[1] = parsed[0]
	}
	return BorderSpacing{horizontal: parsed[0], vertical: parsed[1]}, true
}

func parseLogicalPaddingShorthand(source string, fontSize float64, viewport Viewport) (length, length, bool) {
	return parseLogicalBoxLengths(source, fontSize, viewport, true)
}

func parseLogicalBoxLengths(source string, fontSize float64, viewport Viewport, requirePadding bool) (length, length, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) < 1 || len(value.terms) > 2 {
		return length{}, length{}, false
	}
	valid := func(candidate length) bool {
		return !requirePadding || (candidate.unit != lengthAuto && nonNegativeLength(candidate))
	}
	start, ok := parseLengthComponent(value.terms[0], value.source, fontSize, viewport)
	if !ok || !valid(start) {
		return length{}, length{}, false
	}
	end := start
	if len(value.terms) == 2 {
		end, ok = parseLengthComponent(value.terms[1], value.source, fontSize, viewport)
		if !ok || !valid(end) {
			return length{}, length{}, false
		}
	}
	return start, end, true
}

func parseCornerRadius(source string, fontSize float64, viewport Viewport) (CornerRadius, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) < 1 || len(value.terms) > 2 {
		return CornerRadius{}, false
	}
	horizontal, ok := parseRadiusLength(value.terms[0], value.source, fontSize, viewport)
	if !ok {
		return CornerRadius{}, false
	}
	vertical := horizontal
	if len(value.terms) == 2 {
		vertical, ok = parseRadiusLength(value.terms[1], value.source, fontSize, viewport)
		if !ok {
			return CornerRadius{}, false
		}
	}
	return CornerRadius{horizontal: horizontal, vertical: vertical}, true
}

func parseBorderRadiusShorthand(source string, fontSize float64, viewport Viewport) ([4]CornerRadius, bool) {
	value, ok := parsePropertyValue(source)
	if !ok {
		return [4]CornerRadius{}, false
	}
	slash := -1
	for index, term := range value.terms {
		if componentIsDelimiter(term, "/") {
			if slash >= 0 {
				return [4]CornerRadius{}, false
			}
			slash = index
		}
	}
	horizontalTerms := value.terms
	var verticalTerms []css.ComponentValue
	if slash >= 0 {
		horizontalTerms = value.terms[:slash]
		verticalTerms = value.terms[slash+1:]
	}
	horizontal, ok := parseRadiusQuad(horizontalTerms, value.source, fontSize, viewport)
	if !ok {
		return [4]CornerRadius{}, false
	}
	vertical := horizontal
	if slash >= 0 {
		vertical, ok = parseRadiusQuad(verticalTerms, value.source, fontSize, viewport)
		if !ok {
			return [4]CornerRadius{}, false
		}
	}
	return [4]CornerRadius{
		{horizontal: horizontal[0], vertical: vertical[0]},
		{horizontal: horizontal[1], vertical: vertical[1]},
		{horizontal: horizontal[2], vertical: vertical[2]},
		{horizontal: horizontal[3], vertical: vertical[3]},
	}, true
}

func parseRadiusQuad(terms []css.ComponentValue, source string, fontSize float64, viewport Viewport) ([4]length, bool) {
	if len(terms) < 1 || len(terms) > 4 {
		return [4]length{}, false
	}
	parsed := make([]length, len(terms))
	for index, term := range terms {
		value, ok := parseRadiusLength(term, source, fontSize, viewport)
		if !ok {
			return [4]length{}, false
		}
		parsed[index] = value
	}
	switch len(parsed) {
	case 1:
		return [4]length{parsed[0], parsed[0], parsed[0], parsed[0]}, true
	case 2:
		return [4]length{parsed[0], parsed[1], parsed[0], parsed[1]}, true
	case 3:
		return [4]length{parsed[0], parsed[1], parsed[2], parsed[1]}, true
	default:
		return [4]length{parsed[0], parsed[1], parsed[2], parsed[3]}, true
	}
}

func parseRadiusLength(component css.ComponentValue, source string, fontSize float64, viewport Viewport) (length, bool) {
	parsed, ok := parseLengthComponent(component, source, fontSize, viewport)
	return parsed, ok && parsed.unit != lengthAuto && nonNegativeLength(parsed)
}

type gapValue struct {
	length length
	normal bool
}

func parseGapValue(source string, fontSize float64, viewport Viewport) (gapValue, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) != 1 {
		return gapValue{}, false
	}
	return parseGapComponent(value.terms[0], value.source, fontSize, viewport)
}

func parseGapComponent(component css.ComponentValue, source string, fontSize float64, viewport Viewport) (gapValue, bool) {
	if keyword, ok := componentKeyword(component); ok && keyword == "normal" {
		return gapValue{length: px(0), normal: true}, true
	}
	parsed, ok := parseLengthComponent(component, source, fontSize, viewport)
	if !ok || parsed.unit == lengthAuto || !nonNegativeLength(parsed) {
		return gapValue{}, false
	}
	return gapValue{length: parsed}, true
}

func parseGapShorthand(source string, fontSize float64, viewport Viewport) (gapValue, gapValue, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) < 1 || len(value.terms) > 2 {
		return gapValue{}, gapValue{}, false
	}
	row, ok := parseGapComponent(value.terms[0], value.source, fontSize, viewport)
	if !ok {
		return gapValue{}, gapValue{}, false
	}
	column := row
	if len(value.terms) == 2 {
		column, ok = parseGapComponent(value.terms[1], value.source, fontSize, viewport)
		if !ok {
			return gapValue{}, gapValue{}, false
		}
	}
	return row, column, true
}

func parseFlexShorthand(source string, fontSize float64, viewport Viewport) (float64, float64, length, bool) {
	if keyword, ok := singleCSSKeyword(source); ok {
		switch keyword {
		case "none":
			return 0, 0, length{unit: lengthAuto}, true
		case "auto":
			return 1, 1, length{unit: lengthAuto}, true
		case "initial":
			return 0, 1, length{unit: lengthAuto}, true
		}
	}
	parts := strings.Fields(source)
	if len(parts) < 1 || len(parts) > 3 {
		return 0, 0, length{}, false
	}
	readNumber := func(value string) (float64, bool) {
		token, ok := singleCSSNumber(value)
		return token.Number, ok && token.Number >= 0
	}
	readBasis := func(value string) (length, bool) {
		parsed, ok := parseLength(value, fontSize, fontSize, viewport)
		return parsed, ok && nonNegativeLength(parsed)
	}
	grow, ok := readNumber(parts[0])
	if !ok {
		basis, basisOK := readBasis(parts[0])
		return 1, 1, basis, basisOK && len(parts) == 1
	}
	shrink := 1.0
	basis := px(0)
	if len(parts) == 1 {
		return grow, shrink, basis, true
	}
	if second, numberOK := readNumber(parts[1]); numberOK {
		shrink = second
		if len(parts) == 3 {
			parsed, basisOK := readBasis(parts[2])
			return grow, shrink, parsed, basisOK
		}
		return grow, shrink, basis, true
	}
	parsed, basisOK := readBasis(parts[1])
	return grow, shrink, parsed, basisOK && len(parts) == 2
}

func applyDeclaration(style *computedStyle, property, source string, context propertyApplyContext) {
	if definition, ok := lookupPropertyDefinition(property); ok {
		definition.apply(style, source, context)
		return
	}

	switch property {
	case "background":
		if parsed, ok := parseFirstComputedColor(source); ok {
			style.background = parsed
		}
	case "padding":
		if values, ok := parsePaddingLengths(source, style.fontSize, context.viewport); ok {
			style.paddingTop, style.paddingRight, style.paddingBottom, style.paddingLeft = values[0], values[1], values[2], values[3]
		}
	case "padding-block", "padding-inline":
		if start, end, ok := parseLogicalPaddingShorthand(source, style.fontSize, context.viewport); ok {
			applyLogicalBoxShorthand(style, propertyLogicalPadding, property == "padding-inline", start, end)
		}
	case "inset-block", "inset-inline":
		if start, end, ok := parseLogicalBoxLengths(source, style.fontSize, context.viewport, false); ok {
			applyLogicalBoxShorthand(style, propertyLogicalInset, property == "inset-inline", start, end)
		}
	case "margin-block", "margin-inline":
		if start, end, ok := parseLogicalBoxLengths(source, style.fontSize, context.viewport, false); ok {
			applyLogicalBoxShorthand(style, propertyLogicalMargin, property == "margin-inline", start, end)
		}
	case "flex":
		if grow, shrink, basis, ok := parseFlexShorthand(source, style.fontSize, context.viewport); ok {
			style.flexGrow, style.flexShrink, style.flexBasis = grow, shrink, basis
		}
	case "gap":
		if row, column, ok := parseGapShorthand(source, style.fontSize, context.viewport); ok {
			style.rowGap, style.columnGap = row.length, column.length
			style.rowGapNormal, style.columnGapNormal = row.normal, column.normal
		}
	case "grid-column":
		if start, end, ok := parseGridLineShorthand(source); ok {
			style.gridColumnStart, style.gridColumnEnd = start, end
		}
	case "grid-row":
		if start, end, ok := parseGridLineShorthand(source); ok {
			style.gridRowStart, style.gridRowEnd = start, end
		}
	case "grid-area":
		if rowStart, columnStart, rowEnd, columnEnd, ok := parseGridAreaShorthand(source); ok {
			style.gridRowStart, style.gridColumnStart = rowStart, columnStart
			style.gridRowEnd, style.gridColumnEnd = rowEnd, columnEnd
		}
	case "border":
		if parsed, ok := parseBorderShorthand(source, style.fontSize, context.viewport); ok {
			style.borderTop, style.borderRight, style.borderBottom, style.borderLeft = parsed, parsed, parsed, parsed
		}
	case "border-top", "border-right", "border-bottom", "border-left":
		if parsed, ok := parseBorderShorthand(source, style.fontSize, context.viewport); ok {
			switch property {
			case "border-top":
				style.borderTop = parsed
			case "border-right":
				style.borderRight = parsed
			case "border-bottom":
				style.borderBottom = parsed
			case "border-left":
				style.borderLeft = parsed
			}
		}
	case "border-block", "border-block-start", "border-block-end",
		"border-inline", "border-inline-start", "border-inline-end":
		if parsed, ok := parseBorderShorthand(source, style.fontSize, context.viewport); ok {
			switch property {
			case "border-block":
				*propertyDefinition{logical: propertyBlockStart}.borderSide(style) = parsed
				*propertyDefinition{logical: propertyBlockEnd}.borderSide(style) = parsed
			case "border-block-start":
				*propertyDefinition{logical: propertyBlockStart}.borderSide(style) = parsed
			case "border-block-end":
				*propertyDefinition{logical: propertyBlockEnd}.borderSide(style) = parsed
			case "border-inline":
				*propertyDefinition{logical: propertyInlineStart}.borderSide(style) = parsed
				*propertyDefinition{logical: propertyInlineEnd}.borderSide(style) = parsed
			case "border-inline-start":
				*propertyDefinition{logical: propertyInlineStart}.borderSide(style) = parsed
			case "border-inline-end":
				*propertyDefinition{logical: propertyInlineEnd}.borderSide(style) = parsed
			}
		}
	case "border-width":
		if parsed, ok := parseBorderWidths(source, style.fontSize, context.viewport); ok {
			style.borderTop.width, style.borderRight.width, style.borderBottom.width, style.borderLeft.width = parsed[0], parsed[1], parsed[2], parsed[3]
		}
	case "border-style":
		if parsed, ok := parseBorderStyles(source); ok {
			style.borderTop.style, style.borderRight.style, style.borderBottom.style, style.borderLeft.style = parsed[0], parsed[1], parsed[2], parsed[3]
		}
	case "border-color":
		if parsed, ok := parseBorderColors(source); ok {
			applyBorderColor(&style.borderTop, parsed[0])
			applyBorderColor(&style.borderRight, parsed[1])
			applyBorderColor(&style.borderBottom, parsed[2])
			applyBorderColor(&style.borderLeft, parsed[3])
		}
	case "border-radius":
		if parsed, ok := parseBorderRadiusShorthand(source, style.fontSize, context.viewport); ok {
			style.borderRadii = borderRadii{
				topLeft: parsed[0], topRight: parsed[1],
				bottomRight: parsed[2], bottomLeft: parsed[3],
			}
		}
	case "text-decoration":
		if valueContainsKeyword(source, "underline") {
			style.textDecoration = TextDecorationUnderline
			style.underline = true
		} else if keyword, ok := singleCSSKeyword(source); ok && keyword == "none" {
			style.textDecoration = TextDecorationNone
			style.underline = style.ancestorUnderline
		}
	case "list-style":
		if parsed, ok := parseListStyleType(source); ok {
			style.listStyleType = parsed
		}
	case "margin":
		if values, ok := parseBoxLengths(source, style.fontSize, context.viewport); ok {
			style.marginTop, style.marginRight, style.marginBottom, style.marginLeft = values[0], values[1], values[2], values[3]
		}
	case "inset":
		if values, ok := parseBoxLengths(source, style.fontSize, context.viewport); ok {
			style.top, style.right, style.bottom, style.left = values[0], values[1], values[2], values[3]
		}
	case "overflow":
		if x, y, ok := parseOverflowShorthand(source); ok {
			style.overflowX = x
			style.overflowY = y
		}
	}
}

func applyLogicalBoxShorthand(style *computedStyle, kind propertyKind, inline bool, start, end length) {
	startEdge, endEdge := propertyBlockStart, propertyBlockEnd
	if inline {
		startEdge, endEdge = propertyInlineStart, propertyInlineEnd
	}
	*propertyDefinition{kind: kind, logical: startEdge}.logicalBoxLength(style) = start
	*propertyDefinition{kind: kind, logical: endEdge}.logicalBoxLength(style) = end
}

func validOverflowKeyword(keyword string) bool {
	switch keyword {
	case "visible", "hidden", "scroll", "auto", "clip":
		return true
	default:
		return false
	}
}

func parseCursorKeyword(keyword string) (Cursor, bool) {
	switch keyword {
	case "auto":
		return CursorAuto, true
	case "default":
		return CursorDefault, true
	case "none":
		return CursorNone, true
	case "context-menu":
		return CursorContextMenu, true
	case "help":
		return CursorHelp, true
	case "pointer":
		return CursorPointer, true
	case "progress":
		return CursorProgress, true
	case "wait":
		return CursorWait, true
	case "cell":
		return CursorCell, true
	case "crosshair":
		return CursorCrosshair, true
	case "text":
		return CursorText, true
	case "vertical-text":
		return CursorVerticalText, true
	case "alias":
		return CursorAlias, true
	case "copy":
		return CursorCopy, true
	case "move":
		return CursorMove, true
	case "no-drop":
		return CursorNoDrop, true
	case "not-allowed":
		return CursorNotAllowed, true
	case "grab":
		return CursorGrab, true
	case "grabbing":
		return CursorGrabbing, true
	case "e-resize":
		return CursorEResize, true
	case "n-resize":
		return CursorNResize, true
	case "ne-resize":
		return CursorNEResize, true
	case "nw-resize":
		return CursorNWResize, true
	case "s-resize":
		return CursorSResize, true
	case "se-resize":
		return CursorSEResize, true
	case "sw-resize":
		return CursorSWResize, true
	case "w-resize":
		return CursorWResize, true
	case "ew-resize":
		return CursorEWResize, true
	case "ns-resize":
		return CursorNSResize, true
	case "nesw-resize":
		return CursorNESWResize, true
	case "nwse-resize":
		return CursorNWSEResize, true
	case "col-resize":
		return CursorColResize, true
	case "row-resize":
		return CursorRowResize, true
	case "all-scroll":
		return CursorAllScroll, true
	case "zoom-in":
		return CursorZoomIn, true
	case "zoom-out":
		return CursorZoomOut, true
	default:
		return CursorAuto, false
	}
}

func parseCursor(source string) (Cursor, bool) {
	if keyword, ok := singleCSSKeyword(source); ok {
		return parseCursorKeyword(keyword)
	}
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) == 0 {
		return CursorAuto, false
	}
	groups, ok := splitComponentGroups(value.terms, 16)
	if !ok || len(groups) < 2 {
		return CursorAuto, false
	}
	// CSS UI: [ [ <url> | <url-set> ] [ <x> <y> ]? , ]* <keyword>
	for _, entry := range groups[:len(groups)-1] {
		if !validCursorURLGroup(entry) {
			return CursorAuto, false
		}
	}
	last := groups[len(groups)-1]
	if len(last) != 1 {
		return CursorAuto, false
	}
	keyword, ok := componentKeyword(last[0])
	if !ok {
		return CursorAuto, false
	}
	return parseCursorKeyword(keyword)
}

func validCursorURLGroup(terms []css.ComponentValue) bool {
	if len(terms) != 1 && len(terms) != 3 {
		return false
	}
	first := terms[0]
	isURL := false
	if token, ok := componentToken(first); ok && token.Kind == css.TokenURL {
		isURL = token.Value != ""
	} else if first.Kind == css.ComponentFunction && lowerASCIIValue(first.Token.Value) == "url" {
		values := effectNonWhitespaceComponents(first.Values)
		if len(values) == 1 {
			if token, ok := componentToken(values[0]); ok && (token.Kind == css.TokenString || token.Kind == css.TokenURL) && token.Value != "" {
				isURL = true
			}
		}
	}
	if !isURL {
		return false
	}
	if len(terms) == 3 {
		x, okX := componentToken(terms[1])
		y, okY := componentToken(terms[2])
		if !okX || !okY || x.Kind != css.TokenNumber || y.Kind != css.TokenNumber || !isFinite(x.Number) || !isFinite(y.Number) {
			return false
		}
	}
	return true
}

func serializeCursor(cursor Cursor) string {
	switch cursor {
	case CursorDefault:
		return "default"
	case CursorNone:
		return "none"
	case CursorContextMenu:
		return "context-menu"
	case CursorHelp:
		return "help"
	case CursorPointer:
		return "pointer"
	case CursorProgress:
		return "progress"
	case CursorWait:
		return "wait"
	case CursorCell:
		return "cell"
	case CursorCrosshair:
		return "crosshair"
	case CursorText:
		return "text"
	case CursorVerticalText:
		return "vertical-text"
	case CursorAlias:
		return "alias"
	case CursorCopy:
		return "copy"
	case CursorMove:
		return "move"
	case CursorNoDrop:
		return "no-drop"
	case CursorNotAllowed:
		return "not-allowed"
	case CursorGrab:
		return "grab"
	case CursorGrabbing:
		return "grabbing"
	case CursorEResize:
		return "e-resize"
	case CursorNResize:
		return "n-resize"
	case CursorNEResize:
		return "ne-resize"
	case CursorNWResize:
		return "nw-resize"
	case CursorSResize:
		return "s-resize"
	case CursorSEResize:
		return "se-resize"
	case CursorSWResize:
		return "sw-resize"
	case CursorWResize:
		return "w-resize"
	case CursorEWResize:
		return "ew-resize"
	case CursorNSResize:
		return "ns-resize"
	case CursorNESWResize:
		return "nesw-resize"
	case CursorNWSEResize:
		return "nwse-resize"
	case CursorColResize:
		return "col-resize"
	case CursorRowResize:
		return "row-resize"
	case CursorAllScroll:
		return "all-scroll"
	case CursorZoomIn:
		return "zoom-in"
	case CursorZoomOut:
		return "zoom-out"
	default:
		return "auto"
	}
}

type selfAlignmentValue struct {
	position AlignItems
	overflow OverflowAlignment
}

type contentAlignmentValue struct {
	position JustifyContent
	overflow OverflowAlignment
}

func parseAlignmentKeywords(source string) (string, OverflowAlignment, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) < 1 || len(value.terms) > 2 {
		return "", OverflowAlignmentDefault, false
	}
	overflow := OverflowAlignmentDefault
	keywordIndex := 0
	if len(value.terms) == 2 {
		prefix, prefixOK := componentKeyword(value.terms[0])
		if !prefixOK {
			return "", OverflowAlignmentDefault, false
		}
		switch prefix {
		case "safe":
			overflow = OverflowAlignmentSafe
		case "unsafe":
			overflow = OverflowAlignmentUnsafe
		default:
			return "", OverflowAlignmentDefault, false
		}
		keywordIndex = 1
	}
	keyword, ok := componentKeyword(value.terms[keywordIndex])
	return keyword, overflow, ok
}

func parseBaselinePosition(source string) (bool, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) < 1 || len(value.terms) > 2 {
		return false, false
	}
	first, ok := componentKeyword(value.terms[0])
	if !ok {
		return false, false
	}
	if len(value.terms) == 1 {
		return false, first == "baseline"
	}
	second, ok := componentKeyword(value.terms[1])
	if !ok {
		return false, false
	}
	switch {
	case first == "baseline" && second == "first", first == "first" && second == "baseline":
		return false, true
	case first == "baseline" && second == "last", first == "last" && second == "baseline":
		return true, true
	default:
		return false, false
	}
}

func parseSelfAlignment(source string, allowAuto bool) (selfAlignmentValue, bool) {
	if last, ok := parseBaselinePosition(source); ok {
		position := AlignBaseline
		if last {
			position = AlignLastBaseline
		}
		return selfAlignmentValue{position: position}, true
	}
	keyword, overflow, ok := parseAlignmentKeywords(source)
	if !ok {
		return selfAlignmentValue{}, false
	}
	parsed := selfAlignmentValue{overflow: overflow}
	switch keyword {
	case "auto":
		parsed.position = AlignAuto
		return parsed, allowAuto && overflow == OverflowAlignmentDefault
	case "normal":
		parsed.position = AlignNormal
		return parsed, allowAuto || overflow == OverflowAlignmentDefault
	case "stretch":
		parsed.position = AlignStretch
		return parsed, overflow == OverflowAlignmentDefault
	case "start":
		parsed.position = AlignStartItems
	case "end":
		parsed.position = AlignEndItems
	case "flex-start":
		parsed.position = AlignFlexStart
	case "flex-end":
		parsed.position = AlignFlexEnd
	case "self-start":
		parsed.position = AlignSelfStart
	case "self-end":
		parsed.position = AlignSelfEnd
	case "center":
		parsed.position = AlignCenterItems
	default:
		return selfAlignmentValue{}, false
	}
	return parsed, true
}

func serializeAlignmentOverflow(overflow OverflowAlignment) string {
	switch overflow {
	case OverflowAlignmentSafe:
		return "safe "
	case OverflowAlignmentUnsafe:
		return "unsafe "
	default:
		return ""
	}
}

func serializeSelfAlignment(alignment AlignItems, overflow OverflowAlignment) string {
	value := "center"
	switch alignment {
	case AlignAuto:
		value = "auto"
	case AlignNormal:
		value = "normal"
	case AlignStretch:
		value = "stretch"
	case AlignStartItems:
		value = "start"
	case AlignEndItems:
		value = "end"
	case AlignFlexStart:
		value = "flex-start"
	case AlignFlexEnd:
		value = "flex-end"
	case AlignSelfStart:
		value = "self-start"
	case AlignSelfEnd:
		value = "self-end"
	case AlignBaseline:
		value = "baseline"
	case AlignLastBaseline:
		value = "last baseline"
	}
	return serializeAlignmentOverflow(overflow) + value
}

func parseContentAlignment(source string, allowBaseline bool) (contentAlignmentValue, bool) {
	if last, ok := parseBaselinePosition(source); ok {
		if !allowBaseline {
			return contentAlignmentValue{}, false
		}
		position := JustifyBaseline
		if last {
			position = JustifyLastBaseline
		}
		return contentAlignmentValue{position: position}, true
	}
	keyword, overflow, ok := parseAlignmentKeywords(source)
	if !ok {
		return contentAlignmentValue{}, false
	}
	parsed := contentAlignmentValue{overflow: overflow}
	switch keyword {
	case "normal":
		parsed.position = JustifyNormal
		return parsed, overflow == OverflowAlignmentDefault
	case "stretch":
		parsed.position = JustifyStretch
		return parsed, overflow == OverflowAlignmentDefault
	case "start":
		parsed.position = JustifyStart
	case "end":
		parsed.position = JustifyEnd
	case "flex-start":
		parsed.position = JustifyFlexStart
	case "flex-end":
		parsed.position = JustifyFlexEnd
	case "center":
		parsed.position = JustifyCenter
	case "space-between":
		parsed.position = JustifySpaceBetween
		return parsed, overflow == OverflowAlignmentDefault
	case "space-around":
		parsed.position = JustifySpaceAround
		return parsed, overflow == OverflowAlignmentDefault
	case "space-evenly":
		parsed.position = JustifySpaceEvenly
		return parsed, overflow == OverflowAlignmentDefault
	default:
		return contentAlignmentValue{}, false
	}
	return parsed, true
}

func serializeContentAlignment(alignment JustifyContent, overflow OverflowAlignment) string {
	value := "normal"
	switch alignment {
	case JustifyStretch:
		value = "stretch"
	case JustifyStart:
		value = "start"
	case JustifyEnd:
		value = "end"
	case JustifyFlexStart:
		value = "flex-start"
	case JustifyFlexEnd:
		value = "flex-end"
	case JustifyCenter:
		value = "center"
	case JustifySpaceBetween:
		value = "space-between"
	case JustifySpaceAround:
		value = "space-around"
	case JustifySpaceEvenly:
		value = "space-evenly"
	case JustifyBaseline:
		value = "baseline"
	case JustifyLastBaseline:
		value = "last baseline"
	}
	return serializeAlignmentOverflow(overflow) + value
}

func parseOverflowShorthand(source string) (OverflowMode, OverflowMode, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) < 1 || len(value.terms) > 2 {
		return OverflowVisible, OverflowVisible, false
	}
	first, ok := componentKeyword(value.terms[0])
	if !ok || !validOverflowKeyword(first) {
		return OverflowVisible, OverflowVisible, false
	}
	second := first
	if len(value.terms) == 2 {
		second, ok = componentKeyword(value.terms[1])
		if !ok || !validOverflowKeyword(second) {
			return OverflowVisible, OverflowVisible, false
		}
	}
	return parseOverflowMode(first), parseOverflowMode(second), true
}

func parseOverflowMode(keyword string) OverflowMode {
	switch keyword {
	case "hidden":
		return OverflowHidden
	case "scroll":
		return OverflowScroll
	case "auto":
		return OverflowAuto
	case "clip":
		return OverflowClip
	default:
		return OverflowVisible
	}
}

func serializeOverflowMode(mode OverflowMode) string {
	switch mode {
	case OverflowHidden:
		return "hidden"
	case OverflowScroll:
		return "scroll"
	case OverflowAuto:
		return "auto"
	case OverflowClip:
		return "clip"
	default:
		return "visible"
	}
}

func parseAspectRatio(source string) (AspectRatio, bool) {
	value, ok := parsePropertyValue(source)
	if !ok || len(value.terms) == 0 {
		return AspectRatio{}, false
	}
	terms := value.terms
	var result AspectRatio
	autoBefore := false
	if kw, isKW := componentKeyword(terms[0]); isKW && kw == "auto" {
		result.Auto = true
		autoBefore = true
		terms = terms[1:]
	} else if len(terms) > 1 {
		if kw, isKW := componentKeyword(terms[len(terms)-1]); isKW && kw == "auto" {
			result.Auto = true
			terms = terms[:len(terms)-1]
		}
	}
	if len(terms) == 0 {
		if autoBefore {
			return AspectRatio{Auto: true}, true
		}
		return AspectRatio{}, false
	}
	numToken, isNum := componentToken(terms[0])
	if !isNum || numToken.Kind != css.TokenNumber || !isFinite(numToken.Number) || numToken.Number < 0 {
		return AspectRatio{}, false
	}
	result.HasRatio = true
	result.Numerator = numToken.Number
	switch len(terms) {
	case 1:
		result.Denominator = 1
		return result, true
	case 3:
		if !isValueDelimiter(terms[1], "/") {
			return AspectRatio{}, false
		}
		denToken, isDen := componentToken(terms[2])
		if !isDen || denToken.Kind != css.TokenNumber || !isFinite(denToken.Number) || denToken.Number < 0 {
			return AspectRatio{}, false
		}
		result.Denominator = denToken.Number
		return result, true
	default:
		return AspectRatio{}, false
	}
}

func serializeAspectRatio(ratio AspectRatio) string {
	if !ratio.HasRatio {
		return "auto"
	}
	formatted := serializeComputedNumber(ratio.Numerator) + " / " + serializeComputedNumber(ratio.Denominator)
	if ratio.Auto {
		return "auto " + formatted
	}
	return formatted
}
