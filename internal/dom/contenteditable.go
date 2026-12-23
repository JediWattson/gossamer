package dom

import (
	"fmt"
	"strings"
	"unicode/utf16"
)

// DocumentSelection records the document's active DOM selection / caret
// boundaries using stable NodeIDs and UTF-16 / child-index offsets.
type DocumentSelection struct {
	AnchorNode   NodeID
	AnchorOffset int
	FocusNode    NodeID
	FocusOffset  int
}

// IsInert reports whether node or any ancestor element carries the HTML inert
// boolean attribute.
func IsInert(node *Node) bool {
	if node == nil {
		return false
	}
	current := node
	if current.Type != ElementNode {
		current = current.Parent
	}
	for ; current != nil && current.Type == ElementNode; current = current.Parent {
		if current.NamespaceURI != "" && current.NamespaceURI != HTMLNamespace {
			continue
		}
		if _, found := rawElementAttribute(current, "inert"); found {
			return true
		}
	}
	return false
}

// IsContentEditable reports whether node is editable via HTML's contenteditable
// attribute inheritance rules.
func IsContentEditable(node *Node) bool {
	if node == nil {
		return false
	}
	current := node
	if current.Type != ElementNode {
		current = current.Parent
	}
	for ; current != nil && current.Type == ElementNode; current = current.Parent {
		if current.NamespaceURI != "" && current.NamespaceURI != HTMLNamespace {
			continue
		}
		value, found := rawElementAttribute(current, "contenteditable")
		if !found {
			continue
		}
		switch strings.ToLower(value) {
		case "", "true", "plaintext-only":
			return true
		case "false":
			return false
		}
	}
	return false
}

// ContentEditableHost returns the outermost contiguous contenteditable element
// enclosing node, or nil if node is not editable.
func ContentEditableHost(node *Node) *Node {
	if !IsContentEditable(node) {
		return nil
	}
	current := node
	if current.Type != ElementNode {
		current = current.Parent
	}
	var host *Node
	for ; current != nil && current.Type == ElementNode; current = current.Parent {
		if !IsContentEditable(current) {
			break
		}
		host = current
	}
	return host
}

func rawElementAttribute(node *Node, name string) (string, bool) {
	if node == nil || node.Type != ElementNode {
		return "", false
	}
	for _, attr := range node.Attributes {
		if strings.EqualFold(attr.Name, name) {
			return attr.Value, true
		}
	}
	return "", false
}

// Selection returns the document's current DOM selection / caret if set and
// still valid in this document.
func (document *Document) Selection() (DocumentSelection, bool) {
	if document == nil || document.store == nil {
		return DocumentSelection{}, false
	}
	document.store.mutex.RLock()
	defer document.store.mutex.RUnlock()
	if !document.hasSelection {
		return DocumentSelection{}, false
	}
	if _, ok := document.store.resolveLocked(document.selection.AnchorNode); !ok {
		return DocumentSelection{}, false
	}
	if _, ok := document.store.resolveLocked(document.selection.FocusNode); !ok {
		return DocumentSelection{}, false
	}
	return document.selection, true
}

// SetSelection updates the document's active DOM selection / caret.
func (document *Document) SetSelection(sel DocumentSelection) bool {
	if document == nil || document.store == nil {
		return false
	}
	document.store.mutex.Lock()
	defer document.store.mutex.Unlock()
	anchor, okA := document.store.resolveLocked(sel.AnchorNode)
	focus, okF := document.store.resolveLocked(sel.FocusNode)
	if !okA || !okF {
		return false
	}
	sel.AnchorOffset = clampNodeOffsetLocked(anchor, sel.AnchorOffset)
	sel.FocusOffset = clampNodeOffsetLocked(focus, sel.FocusOffset)
	document.selection = sel
	document.hasSelection = true
	return true
}

// ClearSelection removes the active DOM selection / caret.
func (document *Document) ClearSelection() {
	if document == nil || document.store == nil {
		return
	}
	document.store.mutex.Lock()
	defer document.store.mutex.Unlock()
	document.selection = DocumentSelection{}
	document.hasSelection = false
}

// CollapseSelectionToEnd places a collapsed caret at the end of hostID's
// editable content (positioned before a lone/trailing <br> sentinel if present).
func (document *Document) CollapseSelectionToEnd(hostID NodeID) (DocumentSelection, bool) {
	if document == nil || document.store == nil {
		return DocumentSelection{}, false
	}
	document.store.mutex.Lock()
	defer document.store.mutex.Unlock()
	host, ok := document.store.resolveLocked(hostID)
	if !ok || host.Type != ElementNode {
		return DocumentSelection{}, false
	}
	sel := document.collapseToEndLocked(host)
	document.selection = sel
	document.hasSelection = true
	return sel, true
}

func (document *Document) collapseToEndLocked(host *Node) DocumentSelection {
	endIndex := len(host.Children)
	if endIndex > 0 && isTrailingBRElement(host.Children[endIndex-1]) {
		endIndex--
	}
	if endIndex > 0 {
		if lastText := lastEditableTextNode(host.Children[endIndex-1]); lastText != nil {
			textID := document.store.assignLocked(lastText)
			offset := len(utf16.Encode([]rune(lastText.Data)))
			return DocumentSelection{
				AnchorNode: textID, AnchorOffset: offset,
				FocusNode: textID, FocusOffset: offset,
			}
		}
	}
	hostID := document.store.assignLocked(host)
	return DocumentSelection{
		AnchorNode: hostID, AnchorOffset: endIndex,
		FocusNode: hostID, FocusOffset: endIndex,
	}
}

func isTrailingBRElement(node *Node) bool {
	return node != nil && node.Type == ElementNode && strings.EqualFold(node.Data, "br")
}

func lastEditableTextNode(node *Node) *Node {
	if node == nil {
		return nil
	}
	if node.Type == TextNode {
		return node
	}
	if node.Type != ElementNode || !IsContentEditable(node) {
		return nil
	}
	for i := len(node.Children) - 1; i >= 0; i-- {
		if text := lastEditableTextNode(node.Children[i]); text != nil {
			return text
		}
	}
	return nil
}

func firstEditableTextNode(node *Node) *Node {
	if node == nil {
		return nil
	}
	if node.Type == TextNode {
		return node
	}
	if node.Type != ElementNode || !IsContentEditable(node) {
		return nil
	}
	for i := 0; i < len(node.Children); i++ {
		if text := firstEditableTextNode(node.Children[i]); text != nil {
			return text
		}
	}
	return nil
}

func clampNodeOffsetLocked(node *Node, offset int) int {
	if offset < 0 {
		return 0
	}
	if node == nil {
		return 0
	}
	if node.Type == TextNode || node.Type == CommentNode {
		limit := len(utf16.Encode([]rune(node.Data)))
		if offset > limit {
			return limit
		}
		return offset
	}
	if offset > len(node.Children) {
		return len(node.Children)
	}
	return offset
}

func nodeContainedInLocked(root, candidate *Node) bool {
	for cur := candidate; cur != nil; cur = cur.Parent {
		if cur == root {
			return true
		}
	}
	return false
}

// ReplaceContentEditableSelection performs the native DOM edit associated with
// beforeinput on a contenteditable editing host and updates the document caret.
func (document *Document) ReplaceContentEditableSelection(hostID NodeID, data, inputType string) (DocumentSelection, error) {
	if document == nil || document.store == nil {
		return DocumentSelection{}, ErrInvalidDocument
	}
	document.store.mutex.Lock()
	defer document.store.mutex.Unlock()
	raw, ok := document.store.resolveLocked(hostID)
	if !ok {
		return DocumentSelection{}, fmt.Errorf("%w: %d", ErrUnknownNode, hostID)
	}
	host := ContentEditableHost(raw)
	if host == nil {
		return DocumentSelection{}, fmt.Errorf("%w: node %d is not contenteditable", ErrWrongNodeKind, hostID)
	}

	sel := document.activeSelectionInHostLocked(host)
	anchorNode, _ := document.store.resolveLocked(sel.AnchorNode)
	focusNode, _ := document.store.resolveLocked(sel.FocusNode)

	// Collapse non-collapsed selections inside the same text node first when editing.
	deleteSelectedRange := func() bool {
		if anchorNode == nil || focusNode == nil {
			return false
		}
		if anchorNode == focusNode && sel.AnchorOffset == sel.FocusOffset {
			return false
		}
		if anchorNode == focusNode && anchorNode.Type == TextNode {
			start, end := sel.AnchorOffset, sel.FocusOffset
			if end < start {
				start, end = end, start
			}
			units := utf16.Encode([]rune(anchorNode.Data))
			start = clampSelectionOffset(start, len(units))
			end = clampSelectionOffset(end, len(units))
			oldValue := anchorNode.Data
			updated := make([]uint16, 0, len(units)-(end-start))
			updated = append(updated, units[:start]...)
			updated = append(updated, units[end:]...)
			anchorNode.Data = string(utf16.Decode(updated))
			document.recordCharacterMutationLocked(anchorNode, oldValue)
			document.version.Add(1)
			sel = DocumentSelection{
				AnchorNode: sel.AnchorNode, AnchorOffset: start,
				FocusNode: sel.AnchorNode, FocusOffset: start,
			}
			return true
		}
		return false
	}

	switch inputType {
	case "", "insertText", "insertCompositionText", "insertReplacementText", "insertFromPaste", "insertFromDrop":
		deleteSelectedRange()
		sel = document.insertTextAtSelectionLocked(host, sel, data)
	case "insertLineBreak", "insertParagraph":
		deleteSelectedRange()
		sel = document.insertTextAtSelectionLocked(host, sel, "\n")
	case "deleteContentBackward":
		if !deleteSelectedRange() {
			sel = document.deleteBackwardAtSelectionLocked(host, sel)
		}
	case "deleteContentForward":
		if !deleteSelectedRange() {
			sel = document.deleteForwardAtSelectionLocked(host, sel)
		}
	case "deleteByCut", "deleteByDrag", "deleteContent", "deleteEntireSoftLine":
		deleteSelectedRange()
	default:
		return sel, nil
	}

	document.selection = sel
	document.hasSelection = true
	return sel, nil
}

func (document *Document) activeSelectionInHostLocked(host *Node) DocumentSelection {
	if document.hasSelection {
		anchor, okA := document.store.resolveLocked(document.selection.AnchorNode)
		focus, okF := document.store.resolveLocked(document.selection.FocusNode)
		if okA && okF && nodeContainedInLocked(host, anchor) && nodeContainedInLocked(host, focus) {
			return DocumentSelection{
				AnchorNode:   document.selection.AnchorNode,
				AnchorOffset: clampNodeOffsetLocked(anchor, document.selection.AnchorOffset),
				FocusNode:    document.selection.FocusNode,
				FocusOffset:  clampNodeOffsetLocked(focus, document.selection.FocusOffset),
			}
		}
	}
	return document.collapseToEndLocked(host)
}

func (document *Document) insertTextAtSelectionLocked(host *Node, sel DocumentSelection, text string) DocumentSelection {
	if text == "" {
		return sel
	}
	node, ok := document.store.resolveLocked(sel.FocusNode)
	if !ok || !nodeContainedInLocked(host, node) {
		sel = document.collapseToEndLocked(host)
		node, _ = document.store.resolveLocked(sel.FocusNode)
	}
	insertUnits := utf16.Encode([]rune(text))
	if node != nil && node.Type == TextNode {
		units := utf16.Encode([]rune(node.Data))
		offset := clampSelectionOffset(sel.FocusOffset, len(units))
		oldValue := node.Data
		updated := make([]uint16, 0, len(units)+len(insertUnits))
		updated = append(updated, units[:offset]...)
		updated = append(updated, insertUnits...)
		updated = append(updated, units[offset:]...)
		node.Data = string(utf16.Decode(updated))
		document.recordCharacterMutationLocked(node, oldValue)
		document.version.Add(1)
		nextOffset := offset + len(insertUnits)
		return DocumentSelection{
			AnchorNode: sel.FocusNode, AnchorOffset: nextOffset,
			FocusNode: sel.FocusNode, FocusOffset: nextOffset,
		}
	}

	parent := host
	if node != nil && node.Type == ElementNode && IsContentEditable(node) {
		parent = node
	}
	idx := clampNodeOffsetLocked(parent, sel.FocusOffset)
	if idx > 0 && parent.Children[idx-1].Type == TextNode {
		prev := parent.Children[idx-1]
		units := utf16.Encode([]rune(prev.Data))
		oldValue := prev.Data
		updated := make([]uint16, 0, len(units)+len(insertUnits))
		updated = append(updated, units...)
		updated = append(updated, insertUnits...)
		prev.Data = string(utf16.Decode(updated))
		document.recordCharacterMutationLocked(prev, oldValue)
		document.version.Add(1)
		prevID := document.store.assignLocked(prev)
		return DocumentSelection{
			AnchorNode: prevID, AnchorOffset: len(updated),
			FocusNode: prevID, FocusOffset: len(updated),
		}
	}

	textNode := NewText(text)
	textNode.Parent = parent
	before := append([]*Node(nil), parent.Children...)
	parent.Children = append(parent.Children, nil)
	copy(parent.Children[idx+1:], parent.Children[idx:])
	parent.Children[idx] = textNode
	after := append([]*Node(nil), parent.Children...)
	document.recordChildMutationLocked(parent, before, after, nil)
	document.version.Add(1)
	textID := document.store.assignLocked(textNode)
	return DocumentSelection{
		AnchorNode: textID, AnchorOffset: len(insertUnits),
		FocusNode: textID, FocusOffset: len(insertUnits),
	}
}

func (document *Document) deleteBackwardAtSelectionLocked(host *Node, sel DocumentSelection) DocumentSelection {
	node, ok := document.store.resolveLocked(sel.FocusNode)
	if !ok || !nodeContainedInLocked(host, node) {
		return sel
	}
	if node.Type == TextNode {
		units := utf16.Encode([]rune(node.Data))
		offset := clampSelectionOffset(sel.FocusOffset, len(units))
		if offset > 0 {
			start := offset - 1
			if start > 0 && units[start] >= 0xdc00 && units[start] <= 0xdfff && units[start-1] >= 0xd800 && units[start-1] <= 0xdbff {
				start--
			}
			oldValue := node.Data
			updated := make([]uint16, 0, len(units)-(offset-start))
			updated = append(updated, units[:start]...)
			updated = append(updated, units[offset:]...)
			node.Data = string(utf16.Decode(updated))
			document.recordCharacterMutationLocked(node, oldValue)
			document.version.Add(1)
			return DocumentSelection{
				AnchorNode: sel.FocusNode, AnchorOffset: start,
				FocusNode: sel.FocusNode, FocusOffset: start,
			}
		}
		// Caret at offset 0 of a text node: step to parent before this text node.
		parent := node.Parent
		if parent == nil || !nodeContainedInLocked(host, parent) {
			return sel
		}
		idx := childIndexOf(parent, node)
		if idx <= 0 {
			return sel
		}
		parentID := document.store.assignLocked(parent)
		return document.deleteChildBeforeIndexLocked(host, parent, parentID, idx)
	}
	if node.Type == ElementNode {
		idx := clampNodeOffsetLocked(node, sel.FocusOffset)
		if idx <= 0 {
			return sel
		}
		return document.deleteChildBeforeIndexLocked(host, node, sel.FocusNode, idx)
	}
	return sel
}

func (document *Document) deleteChildBeforeIndexLocked(host, parent *Node, parentID NodeID, idx int) DocumentSelection {
	target := parent.Children[idx-1]
	if target.Type == TextNode {
		units := utf16.Encode([]rune(target.Data))
		if len(units) > 0 {
			start := len(units) - 1
			if start > 0 && units[start] >= 0xdc00 && units[start] <= 0xdfff && units[start-1] >= 0xd800 && units[start-1] <= 0xdbff {
				start--
			}
			oldValue := target.Data
			target.Data = string(utf16.Decode(units[:start]))
			document.recordCharacterMutationLocked(target, oldValue)
			document.version.Add(1)
			targetID := document.store.assignLocked(target)
			return DocumentSelection{
				AnchorNode: targetID, AnchorOffset: start,
				FocusNode: targetID, FocusOffset: start,
			}
		}
	}
	if err := document.removeChildLocked(parent, target); err == nil {
		document.version.Add(1)
		nextIdx := idx - 1
		if nextIdx > 0 && parent.Children[nextIdx-1].Type == TextNode {
			prev := parent.Children[nextIdx-1]
			prevID := document.store.assignLocked(prev)
			prevLen := len(utf16.Encode([]rune(prev.Data)))
			return DocumentSelection{
				AnchorNode: prevID, AnchorOffset: prevLen,
				FocusNode: prevID, FocusOffset: prevLen,
			}
		}
		return DocumentSelection{
			AnchorNode: parentID, AnchorOffset: nextIdx,
			FocusNode: parentID, FocusOffset: nextIdx,
		}
	}
	return document.collapseToEndLocked(host)
}

func (document *Document) deleteForwardAtSelectionLocked(host *Node, sel DocumentSelection) DocumentSelection {
	node, ok := document.store.resolveLocked(sel.FocusNode)
	if !ok || !nodeContainedInLocked(host, node) {
		return sel
	}
	if node.Type == TextNode {
		units := utf16.Encode([]rune(node.Data))
		offset := clampSelectionOffset(sel.FocusOffset, len(units))
		if offset < len(units) {
			end := offset + 1
			if end < len(units) && units[offset] >= 0xd800 && units[offset] <= 0xdbff && units[end] >= 0xdc00 && units[end] <= 0xdfff {
				end++
			}
			oldValue := node.Data
			updated := make([]uint16, 0, len(units)-(end-offset))
			updated = append(updated, units[:offset]...)
			updated = append(updated, units[end:]...)
			node.Data = string(utf16.Decode(updated))
			document.recordCharacterMutationLocked(node, oldValue)
			document.version.Add(1)
			return DocumentSelection{
				AnchorNode: sel.FocusNode, AnchorOffset: offset,
				FocusNode: sel.FocusNode, FocusOffset: offset,
			}
		}
		parent := node.Parent
		if parent == nil || !nodeContainedInLocked(host, parent) {
			return sel
		}
		idx := childIndexOf(parent, node)
		if idx < 0 || idx+1 >= len(parent.Children) {
			return sel
		}
		return document.deleteChildAtIndexLocked(parent, document.store.assignLocked(parent), idx+1)
	}
	if node.Type == ElementNode {
		idx := clampNodeOffsetLocked(node, sel.FocusOffset)
		if idx >= len(node.Children) {
			return sel
		}
		return document.deleteChildAtIndexLocked(node, sel.FocusNode, idx)
	}
	return sel
}

func (document *Document) deleteChildAtIndexLocked(parent *Node, parentID NodeID, idx int) DocumentSelection {
	target := parent.Children[idx]
	if isTrailingBRElement(target) && idx == len(parent.Children)-1 {
		return DocumentSelection{
			AnchorNode: parentID, AnchorOffset: idx,
			FocusNode: parentID, FocusOffset: idx,
		}
	}
	if target.Type == TextNode {
		units := utf16.Encode([]rune(target.Data))
		if len(units) > 0 {
			end := 1
			if end < len(units) && units[0] >= 0xd800 && units[0] <= 0xdbff && units[1] >= 0xdc00 && units[1] <= 0xdfff {
				end = 2
			}
			oldValue := target.Data
			target.Data = string(utf16.Decode(units[end:]))
			document.recordCharacterMutationLocked(target, oldValue)
			document.version.Add(1)
			targetID := document.store.assignLocked(target)
			return DocumentSelection{
				AnchorNode: targetID, AnchorOffset: 0,
				FocusNode: targetID, FocusOffset: 0,
			}
		}
	}
	if err := document.removeChildLocked(parent, target); err == nil {
		document.version.Add(1)
	}
	return DocumentSelection{
		AnchorNode: parentID, AnchorOffset: idx,
		FocusNode: parentID, FocusOffset: idx,
	}
}

// MoveContentEditableCaret moves the collapsed caret inside hostID by one step
// ("left", "right", "home", or "end").
func (document *Document) MoveContentEditableCaret(hostID NodeID, direction string) (DocumentSelection, bool) {
	if document == nil || document.store == nil {
		return DocumentSelection{}, false
	}
	document.store.mutex.Lock()
	defer document.store.mutex.Unlock()
	raw, ok := document.store.resolveLocked(hostID)
	if !ok {
		return DocumentSelection{}, false
	}
	host := ContentEditableHost(raw)
	if host == nil {
		return DocumentSelection{}, false
	}
	sel := document.activeSelectionInHostLocked(host)
	switch direction {
	case "home":
		if first := firstEditableTextNode(host); first != nil {
			id := document.store.assignLocked(first)
			sel = DocumentSelection{AnchorNode: id, AnchorOffset: 0, FocusNode: id, FocusOffset: 0}
		} else {
			id := document.store.assignLocked(host)
			sel = DocumentSelection{AnchorNode: id, AnchorOffset: 0, FocusNode: id, FocusOffset: 0}
		}
	case "end":
		sel = document.collapseToEndLocked(host)
	case "left":
		node, ok := document.store.resolveLocked(sel.FocusNode)
		if !ok {
			return DocumentSelection{}, false
		}
		if node.Type == TextNode {
			units := utf16.Encode([]rune(node.Data))
			offset := clampSelectionOffset(sel.FocusOffset, len(units))
			if offset > 0 {
				offset--
				if offset > 0 && units[offset] >= 0xdc00 && units[offset] <= 0xdfff && units[offset-1] >= 0xd800 && units[offset-1] <= 0xdbff {
					offset--
				}
				sel = DocumentSelection{AnchorNode: sel.FocusNode, AnchorOffset: offset, FocusNode: sel.FocusNode, FocusOffset: offset}
			} else if node.Parent != nil && nodeContainedInLocked(host, node.Parent) {
				idx := childIndexOf(node.Parent, node)
				if idx > 0 {
					prev := node.Parent.Children[idx-1]
					if text := lastEditableTextNode(prev); text != nil {
						id := document.store.assignLocked(text)
						length := len(utf16.Encode([]rune(text.Data)))
						sel = DocumentSelection{AnchorNode: id, AnchorOffset: length, FocusNode: id, FocusOffset: length}
					} else {
						parentID := document.store.assignLocked(node.Parent)
						sel = DocumentSelection{AnchorNode: parentID, AnchorOffset: idx - 1, FocusNode: parentID, FocusOffset: idx - 1}
					}
				}
			}
		} else if node.Type == ElementNode {
			idx := clampNodeOffsetLocked(node, sel.FocusOffset)
			if idx > 0 {
				prev := node.Children[idx-1]
				if text := lastEditableTextNode(prev); text != nil {
					id := document.store.assignLocked(text)
					units := utf16.Encode([]rune(text.Data))
					next := len(units)
					if next > 0 {
						next--
						if next > 0 && units[next] >= 0xdc00 && units[next] <= 0xdfff && units[next-1] >= 0xd800 && units[next-1] <= 0xdbff {
							next--
						}
					}
					sel = DocumentSelection{AnchorNode: id, AnchorOffset: next, FocusNode: id, FocusOffset: next}
				} else {
					sel = DocumentSelection{AnchorNode: sel.FocusNode, AnchorOffset: idx - 1, FocusNode: sel.FocusNode, FocusOffset: idx - 1}
				}
			}
		}
	case "right":
		node, ok := document.store.resolveLocked(sel.FocusNode)
		if !ok {
			return DocumentSelection{}, false
		}
		if node.Type == TextNode {
			units := utf16.Encode([]rune(node.Data))
			offset := clampSelectionOffset(sel.FocusOffset, len(units))
			if offset < len(units) {
				offset++
				if offset < len(units) && units[offset-1] >= 0xd800 && units[offset-1] <= 0xdbff && units[offset] >= 0xdc00 && units[offset] <= 0xdfff {
					offset++
				}
				sel = DocumentSelection{AnchorNode: sel.FocusNode, AnchorOffset: offset, FocusNode: sel.FocusNode, FocusOffset: offset}
			} else if node.Parent != nil && nodeContainedInLocked(host, node.Parent) {
				idx := childIndexOf(node.Parent, node)
				limit := len(node.Parent.Children)
				if limit > 0 && isTrailingBRElement(node.Parent.Children[limit-1]) {
					limit--
				}
				if idx >= 0 && idx+1 < limit {
					nextNode := node.Parent.Children[idx+1]
					if text := firstEditableTextNode(nextNode); text != nil {
						id := document.store.assignLocked(text)
						sel = DocumentSelection{AnchorNode: id, AnchorOffset: 0, FocusNode: id, FocusOffset: 0}
					} else {
						parentID := document.store.assignLocked(node.Parent)
						sel = DocumentSelection{AnchorNode: parentID, AnchorOffset: idx + 2, FocusNode: parentID, FocusOffset: idx + 2}
					}
				}
			}
		} else if node.Type == ElementNode {
			limit := len(node.Children)
			if limit > 0 && isTrailingBRElement(node.Children[limit-1]) {
				limit--
			}
			idx := clampNodeOffsetLocked(node, sel.FocusOffset)
			if idx < limit {
				nextNode := node.Children[idx]
				if text := firstEditableTextNode(nextNode); text != nil {
					id := document.store.assignLocked(text)
					units := utf16.Encode([]rune(text.Data))
					nextOffset := 0
					if len(units) > 0 {
						nextOffset = 1
						if nextOffset < len(units) && units[0] >= 0xd800 && units[0] <= 0xdbff && units[1] >= 0xdc00 && units[1] <= 0xdfff {
							nextOffset = 2
						}
					}
					sel = DocumentSelection{AnchorNode: id, AnchorOffset: nextOffset, FocusNode: id, FocusOffset: nextOffset}
				} else {
					sel = DocumentSelection{AnchorNode: sel.FocusNode, AnchorOffset: idx + 1, FocusNode: sel.FocusNode, FocusOffset: idx + 1}
				}
			}
		}
	default:
		return DocumentSelection{}, false
	}
	document.selection = sel
	document.hasSelection = true
	return sel, true
}

func childIndexOf(parent, child *Node) int {
	for i, c := range parent.Children {
		if c == child {
			return i
		}
	}
	return -1
}
