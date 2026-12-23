package window

import (
	"image"
	"strings"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/dom"
	computed "github.com/JediWattson/gossamer/internal/style"
)

func (shell *graphiteShell) cursorAt(page *browser.Page, event Event) Cursor {
	if shell == nil {
		return pageCursorAt(page, event.X, event.Y)
	}
	layout := shell.layout()
	point := image.Pt(int(event.X), int(event.Y))
	if point.In(layout.address) {
		return CursorText
	}
	for _, target := range []image.Rectangle{
		layout.newTab, layout.tabOverflowBack, layout.tabOverflowNext,
		layout.back, layout.forward, layout.reload, layout.railDisclosure, layout.errorRetry,
	} {
		if !target.Empty() && point.In(target) {
			return CursorPointer
		}
	}
	for _, tab := range layout.tabs {
		if (!tab.body.Empty() && point.In(tab.body)) || (!tab.close.Empty() && point.In(tab.close)) {
			return CursorPointer
		}
	}
	if point.In(layout.content) && !point.In(layout.inspector) {
		return pageCursorAt(page, event.X-float64(layout.content.Min.X), event.Y-float64(layout.content.Min.Y))
	}
	return CursorDefault
}

func pageCursorAt(page *browser.Page, x, y float64) Cursor {
	if page == nil {
		return CursorDefault
	}
	handle, ok := page.HitTest(x, y)
	if !ok {
		return CursorDefault
	}
	if style, err := page.ComputedStyle(handle); err == nil {
		if mapped, explicit := mapStyleCursor(style.Cursor()); explicit {
			return mapped
		}
	}
	node, ok := page.Resolve(handle)
	if !ok || node.Type != dom.ElementNode {
		return CursorDefault
	}
	if cursor, matched := interactiveAncestorCursor(node); matched {
		return cursor
	}
	if dom.IsContentEditable(node) {
		return CursorText
	}
	switch strings.ToLower(node.Data) {
	case "input":
		return inputElementCursor(node)
	case "textarea", "p", "span", "label", "li", "h1", "h2", "h3", "h4", "h5", "h6":
		return CursorText
	}
	return CursorDefault
}

func mapStyleCursor(cursor computed.Cursor) (Cursor, bool) {
	switch cursor {
	case computed.CursorAuto:
		return CursorDefault, false
	case computed.CursorPointer:
		return CursorPointer, true
	case computed.CursorText, computed.CursorVerticalText:
		return CursorText, true
	case computed.CursorEResize, computed.CursorWResize, computed.CursorEWResize, computed.CursorColResize:
		return CursorResizeHorizontal, true
	case computed.CursorNResize, computed.CursorSResize, computed.CursorNSResize, computed.CursorRowResize:
		return CursorResizeVertical, true
	case computed.CursorGrab:
		return CursorGrab, true
	case computed.CursorGrabbing:
		return CursorGrabbing, true
	case computed.CursorNotAllowed, computed.CursorNoDrop:
		return CursorNotAllowed, true
	case computed.CursorCrosshair:
		return CursorCrosshair, true
	case computed.CursorCopy:
		return CursorCopy, true
	case computed.CursorAlias:
		return CursorAlias, true
	case computed.CursorContextMenu:
		return CursorContextMenu, true
	default:
		return CursorDefault, true
	}
}

func interactiveAncestorCursor(node *dom.Node) (Cursor, bool) {
	for current := node; current != nil; current = current.Parent {
		if current.Type != dom.ElementNode {
			continue
		}
		switch strings.ToLower(current.Data) {
		case "a":
			if hasElementAttribute(current, "href") {
				return CursorPointer, true
			}
		case "button", "select", "summary":
			if hasElementAttribute(current, "disabled") {
				return CursorDefault, true
			}
			return CursorPointer, true
		case "input":
			return inputElementCursor(current), true
		}
	}
	return CursorDefault, false
}

func inputElementCursor(node *dom.Node) Cursor {
	if hasElementAttribute(node, "disabled") {
		return CursorDefault
	}
	inputType := "text"
	for _, attribute := range node.Attributes {
		if strings.EqualFold(attribute.Name, "type") && attribute.Value != "" {
			inputType = strings.ToLower(attribute.Value)
		}
	}
	switch inputType {
	case "button", "checkbox", "color", "file", "image", "radio", "range", "reset", "submit":
		return CursorPointer
	default:
		return CursorText
	}
}

func hasElementAttribute(node *dom.Node, name string) bool {
	for _, attribute := range node.Attributes {
		if strings.EqualFold(attribute.Name, name) {
			return true
		}
	}
	return false
}
