// Package render turns DOM documents into backend-neutral display lists.
package render

import (
	"image"
	"image/color"
	"math"
	"sync/atomic"

	"github.com/JediWattson/gossamer/internal/css"
	"github.com/JediWattson/gossamer/internal/dom"
	computed "github.com/JediWattson/gossamer/internal/style"
)

// Viewport defines the CSS-pixel dimensions of a rendered page.
type Viewport struct {
	Width  int
	Height int
}

// DefaultViewport is the initial headless browser viewport.
var DefaultViewport = Viewport{Width: 800, Height: 600}

// Resources contains decoded navigation resources consumed while styling,
// laying out, and painting a document. Author stylesheets and images are keyed
// by the DOM element that initiated the request so duplicate URLs remain
// distinct consumers. User and user-agent sheets retain their slice order
// within their respective cascade origins.
type Resources struct {
	Stylesheets          map[*dom.Node]css.Stylesheet
	InlineDeclarations   map[*dom.Node][]css.SourcedDeclaration
	UserStylesheets      []css.Stylesheet
	UserAgentStylesheets []css.Stylesheet
	SelectorState        computed.SelectorState
	Images               map[*dom.Node]image.Image
	// BackgroundImages is keyed by element and authored URL so layered CSS
	// backgrounds can retain more than one decoded resource per element.
	BackgroundImages map[*dom.Node]map[string]image.Image
	// Fonts contains validated, normalized SFNT data loaded from @font-face
	// rules. Slice order is stable across layout and display-list replay.
	Fonts []WebFontFace
}

// WebFontFace is one loaded @font-face source. Data must contain normalized
// TrueType or OpenType SFNT bytes and is treated as immutable while retained
// by a frame.
type WebFontFace struct {
	Family        string
	Style         FontStyle
	WeightMin     int
	WeightMax     int
	Source        string
	Data          []byte
	UnicodeRanges []css.UnicodeRange
}

// Rect is an axis-aligned rectangle in CSS pixels.
type Rect struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Edges contains the used top, right, bottom, and left CSS-pixel widths of a
// box-model layer.
type Edges struct {
	Top    float64
	Right  float64
	Bottom float64
	Left   float64
}

// FontWeight selects the initial supported font faces. The alias preserves the
// renderer API while computed-value ownership lives in internal/style.
type FontWeight = computed.FontWeight

const (
	FontWeightNormal = computed.FontWeightNormal
	FontWeightBold   = computed.FontWeightBold
)

type FontStyle = computed.FontStyle

const (
	FontStyleNormal  = computed.FontStyleNormal
	FontStyleItalic  = computed.FontStyleItalic
	FontStyleOblique = computed.FontStyleOblique
)

type FontFamily = computed.FontFamily

const (
	FontFamilySerif     = computed.FontFamilySerif
	FontFamilySansSerif = computed.FontFamilySansSerif
	FontFamilyMonospace = computed.FontFamilyMonospace
	FontFamilySystemUI  = computed.FontFamilySystemUI
)

// Box is retained layout geometry for painting and future hit testing.
type Box struct {
	Node          *dom.Node
	Pseudo        css.PseudoElement
	Bounds        Rect
	ContentBounds Rect
	Padding       Edges
	Border        Edges
	Children      []*Box
	Fragments     []InlineFragment
	Text          []TextFragment
	flow          []flowItem
	positioned    bool
	zIndex        int
	zIndexAuto    bool
	style         computedStyle
	hasStyle      bool
	paintOpacity  float64
	hasOpacity    bool
	// percentHeightResolved distinguishes a percentage-dependent specified
	// height that had a definite containing-block base from the same value
	// computing to auto in an indefinite-height containing block. CSSOM uses
	// this bit to decide whether layout may replace the computed percentage
	// with a used pixel height.
	percentHeightResolved bool
	// A table-root element generates an anonymous principal wrapper around a
	// distinct table-root box and its caption boxes. The wrapper owns outer
	// flow, positioning, opacity, and CSSOM offset/client/scroll geometry; the
	// root owns the element's border, padding, background, and computed used
	// width/height. tableClientRects excludes the anonymous wrapper as required
	// by CSSOM View.
	tableRoot        *Box
	tableClientRects []Rect
	tableWrapper     bool
	// The table-root and wrapper intentionally share the originating DOM node.
	// Only the wrapper is the principal layout/geometry box, while the root
	// remains the painted and hit-testable table border box.
	skipLayoutIndex   bool
	skipGeometryIndex bool
	hitTransparent    bool
	// Table formatting can paint a grid independently of the wrapper occupied
	// by captions, clip structural backgrounds to cell tracks, suppress empty
	// cell decorations, and draw harmonized collapsed borders after its cells.
	decorationBounds    Rect
	hasDecorationBounds bool
	backgroundRects     []Rect
	suppressDecorations bool
	suppressBorders     bool
	// clipBounds constrains this box and all descendant paint/hit testing. Table
	// cells use it after visibility:collapse removes one or more spanned tracks
	// without relaying out the cell's contents.
	clipBounds          Rect
	hasClipBounds       bool
	tableRowsCollapsed  bool
	afterPaint          []boxPaintRect
	gridColumnSizes     []float64
	gridRowSizes        []float64
	gridColumnLineNames [][]string
	gridRowLineNames    [][]string
	gridColumnSubgrid   bool
	gridRowSubgrid      bool
}

type boxPaintRect struct {
	Node   *dom.Node
	Pseudo css.PseudoElement
	Rect   Rect
	Color  color.NRGBA
	Style  borderStyle
	Edge   borderPaintEdge
}

type flowItem struct {
	fragment InlineFragment
	box      *Box
}

// InlineFragmentKind identifies one atomic inline layout result.
type InlineFragmentKind uint8

const (
	TextFragmentKind InlineFragmentKind = iota
	ImageFragmentKind
)

// InlineFragment preserves DOM/layout order across text and replaced content.
// Exactly one of Text or Image is populated according to Kind.
type InlineFragment struct {
	Kind  InlineFragmentKind
	Text  TextFragment
	Image ImageFragment
}

// TextFragment is one positioned run of text.
type TextFragment struct {
	Node      *dom.Node
	Pseudo    css.PseudoElement
	Text      string
	X         float64
	BaselineY float64
	// BaselineOffset is the distance from the fragment's top edge to its
	// alphabetic baseline. Older synthetic fragments leave it zero and use
	// Height as the conservative bounds fallback.
	BaselineOffset    float64
	Width             float64
	Height            float64
	FontSize          float64
	FontFamily        FontFamily
	FontWeight        FontWeight
	FontStyle         FontStyle
	WebFont           uint32
	Color             color.NRGBA
	Visible           bool
	Underline         bool
	pointerEventsNone bool
	// paintOpacity retains the cumulative inline opacity separately from Color
	// so paint-only color changes can reuse glyph geometry exactly.
	paintOpacity float64
	// Vertical table layout is performed once in logical coordinates. These
	// private fields retain the original horizontal glyph run while exposing a
	// transformed physical bounds rectangle to hit testing and painting.
	verticalOrientation textPaintOrientation
	paintOrientation    textPaintOrientation
	paintBounds         Rect
	logicalWidth        float64
	logicalHeight       float64
	logicalBaseline     float64
}

func textFragmentBounds(fragment TextFragment) Rect {
	if fragment.paintOrientation != textPaintHorizontal {
		return fragment.paintBounds
	}
	baselineOffset := fragment.BaselineOffset
	if baselineOffset <= 0 || baselineOffset > fragment.Height {
		baselineOffset = fragment.Height
	}
	return Rect{
		X:      fragment.X,
		Y:      fragment.BaselineY - baselineOffset,
		Width:  fragment.Width,
		Height: fragment.Height,
	}
}

// ImageFragment is one positioned decoded image.
type ImageFragment struct {
	Node                  *dom.Node
	Image                 image.Image
	Bounds                Rect
	Opacity               float64
	insets                Edges
	percentHeightResolved bool
	pointerEventsNone     bool
}

// CommandKind identifies a display-list operation.
type CommandKind uint8

const (
	FillRectCommand CommandKind = iota
	FillEllipseCommand
	DrawTextCommand
	BeginOpacityCommand
	EndOpacityCommand
	DrawImageCommand
	DrawRoundedBorderCommand
	DrawBoxShadowCommand
	DrawGradientCommand
	BeginTransformCommand
	EndTransformCommand
	BeginClipCommand
	EndClipCommand
)

// CornerRadius is one used elliptical radius in CSS pixels.
type CornerRadius struct {
	X float64
	Y float64
}

// CornerRadii are normalized used radii in top-left, top-right,
// bottom-right, bottom-left order.
type CornerRadii struct {
	TopLeft     CornerRadius
	TopRight    CornerRadius
	BottomRight CornerRadius
	BottomLeft  CornerRadius
}

func (radii CornerRadii) empty() bool {
	return radii == (CornerRadii{})
}

// RoundedClip is one retained rounded-rectangle clip. Commands can carry
// multiple clips so nested overflow containers remain an intersection rather
// than being flattened into one incorrect radius.
type RoundedClip struct {
	Rect  Rect
	Radii CornerRadii
}

const maxCommandRoundedClips = 8

// AffineTransform is a two-dimensional matrix in CSS matrix(a,b,c,d,e,f)
// order. It maps (x,y) to (a*x+c*y+e, b*x+d*y+f).
type AffineTransform struct {
	A float64
	B float64
	C float64
	D float64
	E float64
	F float64
}

func identityTransform() AffineTransform { return AffineTransform{A: 1, D: 1} }

func multiplyTransforms(left, right AffineTransform) AffineTransform {
	return AffineTransform{
		A: left.A*right.A + left.C*right.B,
		B: left.B*right.A + left.D*right.B,
		C: left.A*right.C + left.C*right.D,
		D: left.B*right.C + left.D*right.D,
		E: left.A*right.E + left.C*right.F + left.E,
		F: left.B*right.E + left.D*right.F + left.F,
	}
}

func translatedTransform(x, y float64) AffineTransform {
	return AffineTransform{A: 1, D: 1, E: x, F: y}
}

func translateTransformCoordinates(transform AffineTransform, offsetX, offsetY float64) AffineTransform {
	return multiplyTransforms(
		translatedTransform(-offsetX, -offsetY),
		multiplyTransforms(transform, translatedTransform(offsetX, offsetY)),
	)
}

// GradientKind identifies the retained raster gradient algorithm.
type GradientKind uint8

const (
	LinearGradient GradientKind = iota + 1
	RadialGradient
)

type GradientStop struct {
	Offset float64
	Color  color.NRGBA
}

const maxPaintGradientStops = 16

// Command is a backend-neutral paint operation.
type Command struct {
	Kind CommandKind
	// Node identifies the DOM owner of this paint operation. It is retained
	// only with the Frame and lets Page project immutable document-space paint
	// through mutable scroll offsets without rebuilding layout.
	Node *dom.Node
	// Pseudo identifies generated paint owned by Node. Zero is principal DOM
	// content.
	Pseudo css.PseudoElement

	Rect  Rect
	Color color.NRGBA
	Radii CornerRadii

	BorderWidths Edges
	BorderColors [4]color.NRGBA
	BorderStyles [4]computed.BorderStyle

	ShadowOffsetX float64
	ShadowOffsetY float64
	ShadowBlur    float64
	ShadowSpread  float64
	ShadowInset   bool

	GradientKind      GradientKind
	GradientAngle     float64
	GradientRepeating bool
	GradientStops     [maxPaintGradientStops]GradientStop
	GradientStopCount uint8

	Transform AffineTransform

	Text             string
	X                float64
	BaselineY        float64
	FontSize         float64
	FontFamily       FontFamily
	FontWeight       FontWeight
	FontStyle        FontStyle
	WebFont          uint32
	Opacity          float64
	Image            image.Image
	HasClip          bool
	Clip             Rect
	RoundedClips     [maxCommandRoundedClips]RoundedClip
	RoundedClipCount uint8

	textOrientation textPaintOrientation
	textBounds      Rect
	textWidth       float64
	textHeight      float64
	textBaseline    float64
}

type textPaintOrientation uint8

const (
	textPaintHorizontal textPaintOrientation = iota
	textPaintSidewaysRight
	textPaintUpright
)

// VisualTransform projects one node-owned command into viewport space.
// Offsets are subtracted from document coordinates. Clip is already expressed
// in viewport coordinates and represents the intersection of scrollports that
// contain the command.
type VisualTransform struct {
	OffsetX float64
	OffsetY float64
	HasClip bool
	Clip    Rect
}

// DisplayList is an ordered set of paint operations for a viewport.
type DisplayList struct {
	Viewport         Viewport
	Commands         []Command
	backgroundImages map[*dom.Node]map[string]image.Image
}

// Frame contains reusable layout geometry and its paint operations.
type Frame struct {
	Viewport       Viewport
	Root           *Box
	Layout         *LayoutSnapshot
	ComputedStyles *computed.Snapshot
	DisplayList    DisplayList
	Fonts          []WebFontFace
	paintArtifact  PaintArtifactID
}

// PaintArtifactID identifies one immutable ordered set of paint operations.
// Visual scroll projections preserve the ID; rebuilding paint or composing a
// child frame creates a new one. Zero identifies synthetic or unstamped frames
// and is never eligible for retained framebuffer reuse.
type PaintArtifactID uint64

var paintArtifactSequence atomic.Uint64

func newPaintArtifactID() PaintArtifactID {
	for {
		if id := PaintArtifactID(paintArtifactSequence.Add(1)); id != 0 {
			return id
		}
	}
}

// PaintArtifactID returns the immutable paint identity carried by frame.
func (frame *Frame) PaintArtifactID() PaintArtifactID {
	if frame == nil {
		return 0
	}
	return frame.paintArtifact
}

// EmbedFrame returns a shallow parent-frame copy whose display list contains
// child translated into bounds and clipped to that iframe content box. Layout
// ownership remains separate: the parent retains its own geometry while the
// child keeps its independently rendered document snapshot.
func EmbedFrame(parent, child *Frame, bounds Rect) *Frame {
	if parent == nil || child == nil || bounds.Width <= 0 || bounds.Height <= 0 {
		return parent
	}
	result := *parent
	result.paintArtifact = newPaintArtifactID()
	result.DisplayList = parent.DisplayList
	result.DisplayList.Commands = make([]Command, 0, len(parent.DisplayList.Commands)+len(child.DisplayList.Commands)+2)
	result.DisplayList.Commands = append(result.DisplayList.Commands, parent.DisplayList.Commands...)
	result.DisplayList.Commands = append(result.DisplayList.Commands, Command{Kind: BeginClipCommand, Rect: bounds})
	fontOffset := uint32(len(parent.Fonts))
	for _, source := range child.DisplayList.Commands {
		command := source
		translateCommand(&command, bounds.X, bounds.Y)
		if command.Kind == DrawTextCommand && command.WebFont != 0 {
			command.WebFont += fontOffset
		}
		result.DisplayList.Commands = append(result.DisplayList.Commands, command)
	}
	result.DisplayList.Commands = append(result.DisplayList.Commands, Command{Kind: EndClipCommand})
	result.Fonts = append(append([]WebFontFace(nil), parent.Fonts...), child.Fonts...)
	return &result
}

func translateCommand(command *Command, x, y float64) {
	if command == nil || (x == 0 && y == 0) {
		return
	}
	switch command.Kind {
	case FillRectCommand, FillEllipseCommand, DrawImageCommand, DrawRoundedBorderCommand, DrawBoxShadowCommand, DrawGradientCommand, BeginClipCommand:
		command.Rect.X += x
		command.Rect.Y += y
	case BeginTransformCommand:
		command.Transform = multiplyTransforms(translatedTransform(x, y), command.Transform)
	case DrawTextCommand:
		command.X += x
		command.BaselineY += y
		command.textBounds.X += x
		command.textBounds.Y += y
		if command.textOrientation != textPaintHorizontal {
			command.Rect.X += x
			command.Rect.Y += y
		}
	}
	if command.HasClip {
		command.Clip.X += x
		command.Clip.Y += y
	}
	for index := 0; index < int(command.RoundedClipCount); index++ {
		command.RoundedClips[index].Rect.X += x
		command.RoundedClips[index].Rect.Y += y
	}
}

// ScrollDisplayList returns a shallow frame copy whose paint commands are
// translated from document coordinates into viewport coordinates. Layout and
// stable node geometry remain immutable document-space snapshots.
func ScrollDisplayList(frame *Frame, x, y float64) *Frame {
	if frame == nil || (x == 0 && y == 0) {
		return frame
	}
	result := *frame
	result.DisplayList = frame.DisplayList
	result.DisplayList.Commands = append([]Command(nil), frame.DisplayList.Commands...)
	for index := range result.DisplayList.Commands {
		command := &result.DisplayList.Commands[index]
		switch command.Kind {
		case FillRectCommand, FillEllipseCommand, DrawImageCommand, DrawRoundedBorderCommand, DrawBoxShadowCommand, DrawGradientCommand, BeginClipCommand:
			command.Rect.X -= x
			command.Rect.Y -= y
		case BeginTransformCommand:
			command.Transform = translateTransformCoordinates(command.Transform, x, y)
		case DrawTextCommand:
			command.X -= x
			command.BaselineY -= y
			command.textBounds.X -= x
			command.textBounds.Y -= y
			if command.textOrientation != textPaintHorizontal {
				command.Rect.X -= x
				command.Rect.Y -= y
			}
		}
		if command.HasClip {
			command.Clip.X -= x
			command.Clip.Y -= y
		}
		for clipIndex := 0; clipIndex < int(command.RoundedClipCount); clipIndex++ {
			command.RoundedClips[clipIndex].Rect.X -= x
			command.RoundedClips[clipIndex].Rect.Y -= y
		}
	}
	return &result
}

// TransformDisplayList returns a shallow Frame copy with node-owned paint
// commands projected through Page-owned root and element scrolling state.
// Layout, boxes, and stable geometry remain immutable document-space data.
func TransformDisplayList(frame *Frame, transforms map[*dom.Node]VisualTransform) *Frame {
	if frame == nil || len(transforms) == 0 {
		return frame
	}
	result := *frame
	result.DisplayList = frame.DisplayList
	result.DisplayList.Commands = append([]Command(nil), frame.DisplayList.Commands...)
	for index := range result.DisplayList.Commands {
		command := &result.DisplayList.Commands[index]
		transform, ok := transforms[command.Node]
		if !ok || command.Node == nil {
			continue
		}
		switch command.Kind {
		case FillRectCommand, FillEllipseCommand, DrawImageCommand, DrawRoundedBorderCommand, DrawBoxShadowCommand, DrawGradientCommand, BeginClipCommand:
			command.Rect.X -= transform.OffsetX
			command.Rect.Y -= transform.OffsetY
		case BeginTransformCommand:
			command.Transform = translateTransformCoordinates(command.Transform, transform.OffsetX, transform.OffsetY)
		case DrawTextCommand:
			command.X -= transform.OffsetX
			command.BaselineY -= transform.OffsetY
			command.textBounds.X -= transform.OffsetX
			command.textBounds.Y -= transform.OffsetY
			if command.textOrientation != textPaintHorizontal {
				command.Rect.X -= transform.OffsetX
				command.Rect.Y -= transform.OffsetY
			}
		}
		if command.HasClip {
			command.Clip.X -= transform.OffsetX
			command.Clip.Y -= transform.OffsetY
		}
		for clipIndex := 0; clipIndex < int(command.RoundedClipCount); clipIndex++ {
			command.RoundedClips[clipIndex].Rect.X -= transform.OffsetX
			command.RoundedClips[clipIndex].Rect.Y -= transform.OffsetY
		}
		if transform.HasClip {
			if command.HasClip {
				command.Clip = intersectRects(command.Clip, transform.Clip)
			} else {
				command.HasClip = true
				command.Clip = transform.Clip
			}
		}
	}
	return &result
}

func intersectRects(left, right Rect) Rect {
	x := math.Max(left.X, right.X)
	y := math.Max(left.Y, right.Y)
	rightEdge := math.Min(left.X+left.Width, right.X+right.Width)
	bottomEdge := math.Min(left.Y+left.Height, right.Y+right.Height)
	return Rect{X: x, Y: y, Width: math.Max(0, rightEdge-x), Height: math.Max(0, bottomEdge-y)}
}
