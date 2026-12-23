package browser

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"unicode/utf16"

	"github.com/JediWattson/gossamer/internal/dom"
	"github.com/JediWattson/gossamer/internal/render"
)

// TextControlPresentation is a copied browser-owned view of one editable
// control. It is intentionally value-only so Graphite can paint native caret
// and selection feedback without retaining a DOM node.
type TextControlPresentation struct {
	Value           string
	SelectionStart  int
	SelectionEnd    int
	Direction       string
	Multiline       bool
	Password        bool
	ContentEditable bool
	CaretKnown      bool
	CaretX          float64
	CaretY          float64
	CaretHeight     float64
	CaretColor      color.NRGBA
}

func (page *Page) TextControlPresentation(handle NodeHandle) (TextControlPresentation, error) {
	if page == nil {
		return TextControlPresentation{}, fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	if page.closed {
		page.mutex.RUnlock()
		return TextControlPresentation{}, ErrPageClosed
	}
	if handle.Document != page.documentGeneration || handle.Node == dom.InvalidNodeID {
		page.mutex.RUnlock()
		return TextControlPresentation{}, ErrStaleNodeHandle
	}
	document := page.document
	frame := page.frame
	transforms := page.frameTransforms
	page.mutex.RUnlock()
	node, ok := document.Resolve(handle.Node)
	if !ok || node.Type != dom.ElementNode {
		return TextControlPresentation{}, dom.ErrWrongNodeKind
	}
	value, err := document.FormValue(handle.Node)
	if err == nil {
		start, end, direction, selErr := document.FormSelection(handle.Node)
		if selErr != nil {
			return TextControlPresentation{}, selErr
		}
		typeValue, _, _ := document.GetAttribute(handle.Node, "type")
		return TextControlPresentation{
			Value: value, SelectionStart: start, SelectionEnd: end, Direction: direction,
			Multiline: strings.EqualFold(node.Data, "textarea"),
			Password:  strings.EqualFold(typeValue, "password"),
		}, nil
	}
	editableHost := dom.ContentEditableHost(node)
	if editableHost == nil {
		return TextControlPresentation{}, err
	}
	return page.contentEditablePresentation(document, frame, transforms, handle, editableHost)
}

func (page *Page) contentEditablePresentation(
	document *dom.Document,
	frame *render.Frame,
	transforms map[*dom.Node]render.VisualTransform,
	handle NodeHandle,
	editableHost *dom.Node,
) (TextControlPresentation, error) {
	hostID, ok := document.ID(editableHost)
	if !ok {
		return TextControlPresentation{}, dom.ErrUnknownNode
	}
	hostHandle := NodeHandle{Document: handle.Document, Node: hostID}
	presentation := TextControlPresentation{
		ContentEditable: true,
		Multiline:       true,
		Direction:       "none",
	}
	if text, textErr := document.TextContent(hostID); textErr == nil {
		presentation.Value = text
	}
	var lineHeight float64
	if st, styleErr := page.ComputedStyle(hostHandle); styleErr == nil {
		c := st.Color()
		if c.A > 0 {
			presentation.CaretColor = c
		}
		if fs := st.FontSize(); fs > 0 {
			lineHeight = math.Max(12, fs*1.25)
		}
	}
	if lineHeight <= 0 {
		lineHeight = 18
	}
	if frame == nil || frame.Root == nil {
		return presentation, nil
	}
	roots := []*render.Box{frame.Root}

	sel, hasSel := document.Selection()
	if hasSel {
		if focusNode, ok := document.Resolve(sel.FocusNode); ok && domNodeContainedIn(editableHost, focusNode) {
			if focusNode.Type == dom.TextNode {
				if x, y, h, found := findTextCaretVisualRect(roots, transforms, focusNode, sel.FocusOffset); found {
					presentation.CaretKnown = true
					presentation.CaretX = x
					presentation.CaretY = y
					presentation.CaretHeight = h
					return presentation, nil
				}
			} else if focusNode.Type == dom.ElementNode {
				if x, y, h, found := findElementCaretVisualRect(roots, transforms, focusNode, sel.FocusOffset, lineHeight); found {
					presentation.CaretKnown = true
					presentation.CaretX = x
					presentation.CaretY = y
					presentation.CaretHeight = h
					return presentation, nil
				}
			}
		}
	}

	// Fallback: anchor caret at the editing host's content-box start.
	if hostBox := findBoxForNode(roots, editableHost); hostBox != nil {
		dx, dy := nodeVisualOffset(transforms, editableHost)
		h := lineHeight
		if hostBox.ContentBounds.Height > 4 && h > hostBox.ContentBounds.Height {
			h = hostBox.ContentBounds.Height
		}
		presentation.CaretKnown = true
		presentation.CaretX = hostBox.ContentBounds.X + dx
		presentation.CaretY = hostBox.ContentBounds.Y + dy
		presentation.CaretHeight = h
	}
	return presentation, nil
}

func (page *Page) placeCaretAtPointLocked(hostNode *dom.Node, x, y float64) bool {
	if page == nil || page.frame == nil || page.frame.Root == nil || page.document == nil || hostNode == nil {
		return false
	}
	transforms := page.frameTransforms
	type textCandidate struct {
		node   *dom.Node
		offset int
		distY  float64
		distX  float64
	}
	best := textCandidate{distY: math.MaxFloat64, distX: math.MaxFloat64}
	found := false

	// Track accumulated UTF-16 offset per text node across wrapped line fragments.
	accumulated := make(map[*dom.Node]int)
	var walk func(boxes []*render.Box)
	walk = func(boxes []*render.Box) {
		for _, box := range boxes {
			if box == nil {
				continue
			}
			for _, frag := range box.Fragments {
				if frag.Kind != render.TextFragmentKind || frag.Text.Pseudo != 0 || frag.Text.Node == nil {
					continue
				}
				if !domNodeContainedIn(hostNode, frag.Text.Node) {
					continue
				}
				units := utf16.Encode([]rune(frag.Text.Text))
				baseOffset := accumulated[frag.Text.Node]
				accumulated[frag.Text.Node] = baseOffset + len(units)

				dx, dy := nodeVisualOffset(transforms, frag.Text.Node)
				top := textFragmentTop(frag.Text) + dy
				bottom := top + frag.Text.Height
				left := frag.Text.X + dx
				right := left + frag.Text.Width

				var distY float64
				if y < top {
					distY = top - y
				} else if y > bottom {
					distY = y - bottom
				}
				var distX float64
				if x < left {
					distX = left - x
				} else if x > right {
					distX = x - right
				}
				if distY < best.distY-0.5 || (math.Abs(distY-best.distY) <= 0.5 && distX < best.distX) {
					localOffset := 0
					if frag.Text.Width > 0 && len(units) > 0 {
						ratio := (x - left) / frag.Text.Width
						if ratio < 0 {
							ratio = 0
						} else if ratio > 1 {
							ratio = 1
						}
						localOffset = int(math.Round(ratio * float64(len(units))))
					}
					best = textCandidate{
						node:   frag.Text.Node,
						offset: baseOffset + localOffset,
						distY:  distY,
						distX:  distX,
					}
					found = true
				}
			}
			walk(box.Children)
		}
	}
	walk([]*render.Box{page.frame.Root})
	if !found {
		return false
	}
	textID, ok := page.document.ID(best.node)
	if !ok {
		return false
	}
	return page.document.SetSelection(dom.DocumentSelection{
		AnchorNode: textID, AnchorOffset: best.offset,
		FocusNode: textID, FocusOffset: best.offset,
	})
}

func domNodeContainedIn(root, candidate *dom.Node) bool {
	for cur := candidate; cur != nil; cur = cur.Parent {
		if cur == root {
			return true
		}
	}
	return false
}

func nodeVisualOffset(transforms map[*dom.Node]render.VisualTransform, node *dom.Node) (float64, float64) {
	if transforms == nil || node == nil {
		return 0, 0
	}
	if t, ok := transforms[node]; ok {
		return -t.OffsetX, -t.OffsetY
	}
	for cur := node.Parent; cur != nil; cur = cur.Parent {
		if t, ok := transforms[cur]; ok {
			return -t.OffsetX, -t.OffsetY
		}
	}
	return 0, 0
}

func textFragmentTop(fragment render.TextFragment) float64 {
	baselineOffset := fragment.BaselineOffset
	if baselineOffset <= 0 || baselineOffset > fragment.Height {
		baselineOffset = fragment.Height
	}
	return fragment.BaselineY - baselineOffset
}

func findBoxForNode(boxes []*render.Box, target *dom.Node) *render.Box {
	for _, box := range boxes {
		if box == nil {
			continue
		}
		if box.Node == target && box.Pseudo == 0 {
			return box
		}
		if found := findBoxForNode(box.Children, target); found != nil {
			return found
		}
	}
	return nil
}

func findTextCaretVisualRect(
	boxes []*render.Box,
	transforms map[*dom.Node]render.VisualTransform,
	textNode *dom.Node,
	utf16Offset int,
) (float64, float64, float64, bool) {
	if utf16Offset < 0 {
		utf16Offset = 0
	}
	var fragments []render.TextFragment
	var collect func(list []*render.Box)
	collect = func(list []*render.Box) {
		for _, box := range list {
			if box == nil {
				continue
			}
			for _, frag := range box.Fragments {
				if frag.Kind == render.TextFragmentKind && frag.Text.Pseudo == 0 && frag.Text.Node == textNode {
					fragments = append(fragments, frag.Text)
				}
			}
			collect(box.Children)
		}
	}
	collect(boxes)
	if len(fragments) == 0 {
		return 0, 0, 0, false
	}
	dx, dy := nodeVisualOffset(transforms, textNode)
	consumed := 0
	for i, frag := range fragments {
		units := len(utf16.Encode([]rune(frag.Text)))
		if utf16Offset <= consumed+units || i == len(fragments)-1 {
			local := utf16Offset - consumed
			if local < 0 {
				local = 0
			}
			if local > units {
				local = units
			}
			x := frag.X + dx
			if units > 0 && frag.Width > 0 {
				x += frag.Width * (float64(local) / float64(units))
			}
			y := textFragmentTop(frag) + dy
			h := frag.Height
			if h < 10 {
				h = math.Max(12, frag.FontSize*1.25)
			}
			return x, y, h, true
		}
		consumed += units
	}
	return 0, 0, 0, false
}

func findElementCaretVisualRect(
	boxes []*render.Box,
	transforms map[*dom.Node]render.VisualTransform,
	element *dom.Node,
	childIndex int,
	defaultHeight float64,
) (float64, float64, float64, bool) {
	if childIndex > 0 && childIndex <= len(element.Children) {
		prev := element.Children[childIndex-1]
		if rect, ok := findNodeLastVisualRect(boxes, transforms, prev); ok {
			h := rect.Height
			if h < 10 {
				h = defaultHeight
			}
			return rect.X + rect.Width, rect.Y, h, true
		}
	}
	if childIndex >= 0 && childIndex < len(element.Children) {
		next := element.Children[childIndex]
		if !(next.Type == dom.ElementNode && strings.EqualFold(next.Data, "br")) {
			if rect, ok := findNodeFirstVisualRect(boxes, transforms, next); ok {
				h := rect.Height
				if h < 10 {
					h = defaultHeight
				}
				return rect.X, rect.Y, h, true
			}
		}
	}
	if box := findBoxForNode(boxes, element); box != nil {
		dx, dy := nodeVisualOffset(transforms, element)
		h := defaultHeight
		if box.ContentBounds.Height > 4 && h > box.ContentBounds.Height {
			h = box.ContentBounds.Height
		}
		return box.ContentBounds.X + dx, box.ContentBounds.Y + dy, h, true
	}
	return 0, 0, 0, false
}

func findNodeFirstVisualRect(boxes []*render.Box, transforms map[*dom.Node]render.VisualTransform, target *dom.Node) (render.Rect, bool) {
	var result render.Rect
	found := false
	var walk func(list []*render.Box)
	walk = func(list []*render.Box) {
		for _, box := range list {
			if found || box == nil {
				return
			}
			if box.Node == target && box.Pseudo == 0 && (box.Bounds.Width > 0 || box.Bounds.Height > 0) {
				dx, dy := nodeVisualOffset(transforms, target)
				result = render.Rect{X: box.Bounds.X + dx, Y: box.Bounds.Y + dy, Width: box.Bounds.Width, Height: box.Bounds.Height}
				found = true
				return
			}
			for _, frag := range box.Fragments {
				if frag.Kind == render.TextFragmentKind && frag.Text.Pseudo == 0 && domNodeContainedIn(target, frag.Text.Node) {
					dx, dy := nodeVisualOffset(transforms, frag.Text.Node)
					result = render.Rect{X: frag.Text.X + dx, Y: textFragmentTop(frag.Text) + dy, Width: frag.Text.Width, Height: frag.Text.Height}
					found = true
					return
				}
				if frag.Kind == render.ImageFragmentKind && domNodeContainedIn(target, frag.Image.Node) {
					dx, dy := nodeVisualOffset(transforms, frag.Image.Node)
					result = render.Rect{X: frag.Image.Bounds.X + dx, Y: frag.Image.Bounds.Y + dy, Width: frag.Image.Bounds.Width, Height: frag.Image.Bounds.Height}
					found = true
					return
				}
			}
			walk(box.Children)
		}
	}
	walk(boxes)
	return result, found
}

func findNodeLastVisualRect(boxes []*render.Box, transforms map[*dom.Node]render.VisualTransform, target *dom.Node) (render.Rect, bool) {
	var result render.Rect
	found := false
	var walk func(list []*render.Box)
	walk = func(list []*render.Box) {
		for _, box := range list {
			if box == nil {
				continue
			}
			if box.Node == target && box.Pseudo == 0 && (box.Bounds.Width > 0 || box.Bounds.Height > 0) {
				dx, dy := nodeVisualOffset(transforms, target)
				result = render.Rect{X: box.Bounds.X + dx, Y: box.Bounds.Y + dy, Width: box.Bounds.Width, Height: box.Bounds.Height}
				found = true
			}
			for _, frag := range box.Fragments {
				if frag.Kind == render.TextFragmentKind && frag.Text.Pseudo == 0 && domNodeContainedIn(target, frag.Text.Node) {
					dx, dy := nodeVisualOffset(transforms, frag.Text.Node)
					result = render.Rect{X: frag.Text.X + dx, Y: textFragmentTop(frag.Text) + dy, Width: frag.Text.Width, Height: frag.Text.Height}
					found = true
				}
				if frag.Kind == render.ImageFragmentKind && domNodeContainedIn(target, frag.Image.Node) {
					dx, dy := nodeVisualOffset(transforms, frag.Image.Node)
					result = render.Rect{X: frag.Image.Bounds.X + dx, Y: frag.Image.Bounds.Y + dy, Width: frag.Image.Bounds.Width, Height: frag.Image.Bounds.Height}
					found = true
				}
			}
			walk(box.Children)
		}
	}
	walk(boxes)
	return result, found
}

func utf16Encode(value string) []uint16 {
	return utf16.Encode([]rune(value))
}

// SelectedText returns the UTF-16 selection of a text form control. It is a
// copied value for native clipboard integration; native backends never retain
// a DOM pointer or mutate the document directly.
func (page *Page) SelectedText(handle NodeHandle) (string, error) {
	if page == nil {
		return "", fmt.Errorf("browser: nil page")
	}
	page.mutex.RLock()
	defer page.mutex.RUnlock()
	if page.closed {
		return "", ErrPageClosed
	}
	if handle.Document != page.documentGeneration || handle.Node == dom.InvalidNodeID {
		return "", ErrStaleNodeHandle
	}
	value, err := page.document.FormValue(handle.Node)
	if err != nil {
		return "", err
	}
	start, end, _, err := page.document.FormSelection(handle.Node)
	if err != nil {
		return "", err
	}
	units := utf16.Encode([]rune(value))
	start = clampSelectionOffset(start, len(units))
	end = clampSelectionOffset(end, len(units))
	if end < start {
		start, end = end, start
	}
	return string(utf16.Decode(units[start:end])), nil
}

func clampSelectionOffset(offset, length int) int {
	if offset < 0 {
		return 0
	}
	if offset > length {
		return length
	}
	return offset
}
