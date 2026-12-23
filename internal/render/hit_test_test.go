package render_test

import (
	"strings"
	"testing"

	"github.com/JediWattson/gossamer/internal/dom"
	htmlparser "github.com/JediWattson/gossamer/internal/html"
	"github.com/JediWattson/gossamer/internal/render"
)

func TestHitTestReturnsPaintedTextAndRejectsOutsideViewport(t *testing.T) {
	t.Parallel()

	document, err := htmlparser.Parse(strings.NewReader(`
		<html><body style="margin:0"><button style="display:block;width:120px;height:40px">click me</button></body></html>
	`))
	if err != nil {
		t.Fatal(err)
	}
	frame, err := render.Render(document, render.Viewport{Width: 200, Height: 100})
	if err != nil {
		t.Fatal(err)
	}
	node := render.HitTest(frame, 4, 10)
	if node == nil {
		t.Fatal("HitTest() returned nil inside button")
	}
	for node.Type != dom.ElementNode && node.Parent != nil {
		node = node.Parent
	}
	if node.Type != dom.ElementNode || node.Data != "button" {
		t.Fatalf("HitTest() normalized node = %#v, want button", node)
	}
	if node := render.HitTest(frame, -1, 10); node != nil {
		t.Fatalf("HitTest() outside viewport = %#v, want nil", node)
	}
}

func TestHitTestPointerEventsNonePassthroughAndAutoOverride(t *testing.T) {
	t.Parallel()

	document, err := htmlparser.Parse(strings.NewReader(`
		<html><body style="margin:0;position:relative">
			<textarea id="composer" style="position:absolute;left:0;top:0;width:200px;height:60px">msg</textarea>
			<div id="overlay" style="position:absolute;left:0;top:0;width:200px;height:60px;pointer-events:none">
				overlay text
				<button id="pill" style="position:absolute;left:120px;top:10px;width:60px;height:20px;pointer-events:auto">send</button>
			</div>
		</body></html>
	`))
	if err != nil {
		t.Fatal(err)
	}
	frame, err := render.Render(document, render.Viewport{Width: 240, Height: 100})
	if err != nil {
		t.Fatal(err)
	}

	wantComposer := findStaticPageElementByID(document, "composer")
	wantPill := findStaticPageElementByID(document, "pill")

	normalizeElement := func(node *dom.Node) *dom.Node {
		for node != nil && node.Type != dom.ElementNode {
			node = node.Parent
		}
		return node
	}

	composer := normalizeElement(render.HitTest(frame, 10, 8))
	if composer != wantComposer {
		t.Fatalf("HitTest(10, 8) through pointer-events:none overlay = %#v, want #composer", composer)
	}
	visualComposer := normalizeElement(render.HitTestVisual(frame, 10, 8, nil))
	if visualComposer != wantComposer {
		t.Fatalf("HitTestVisual(10, 8) through pointer-events:none overlay = %#v, want #composer", visualComposer)
	}

	pill := normalizeElement(render.HitTest(frame, 130, 18))
	if pill != wantPill {
		t.Fatalf("HitTest(130, 18) on pointer-events:auto child = %#v, want #pill", pill)
	}
	visualPill := normalizeElement(render.HitTestVisual(frame, 130, 18, nil))
	if visualPill != wantPill {
		t.Fatalf("HitTestVisual(130, 18) on pointer-events:auto child = %#v, want #pill", visualPill)
	}
}

func TestHitTestVisibilityHiddenPassthroughVisibleChildAndInertSubtree(t *testing.T) {
	t.Parallel()

	document, err := htmlparser.Parse(strings.NewReader(`
		<html><body style="margin:0;position:relative">
			<div id="chat" style="position:fixed;inset:0;width:240px;height:120px">chat message</div>
			<main id="drawer" style="position:fixed;inset:0;width:240px;height:120px;visibility:hidden">
				hidden places row
				<button id="visible-badge" style="position:absolute;left:140px;top:10px;width:70px;height:24px;visibility:visible">badge</button>
			</main>
			<section id="inert-modal" inert style="position:fixed;left:0;top:60px;width:240px;height:60px">
				inert text
				<button id="inert-btn" style="position:absolute;left:10px;top:10px;width:80px;height:30px">cannot click</button>
			</section>
		</body></html>
	`))
	if err != nil {
		t.Fatal(err)
	}
	frame, err := render.Render(document, render.Viewport{Width: 240, Height: 120})
	if err != nil {
		t.Fatal(err)
	}

	wantChat := findStaticPageElementByID(document, "chat")
	wantBadge := findStaticPageElementByID(document, "visible-badge")

	normalizeElement := func(node *dom.Node) *dom.Node {
		for node != nil && node.Type != dom.ElementNode {
			node = node.Parent
		}
		return node
	}

	// Point under visibility:hidden #drawer (including its hidden text) passes through to #chat.
	if got := normalizeElement(render.HitTest(frame, 20, 12)); got != wantChat {
		t.Fatalf("HitTest(20, 12) through visibility:hidden drawer = %#v, want #chat", got)
	}
	if got := normalizeElement(render.HitTestVisual(frame, 20, 12, nil)); got != wantChat {
		t.Fatalf("HitTestVisual(20, 12) through visibility:hidden drawer = %#v, want #chat", got)
	}

	// Explicit visibility:visible descendant inside visibility:hidden parent still hits.
	if got := normalizeElement(render.HitTest(frame, 160, 20)); got != wantBadge {
		t.Fatalf("HitTest(160, 20) on visibility:visible child = %#v, want #visible-badge", got)
	}
	if got := normalizeElement(render.HitTestVisual(frame, 160, 20, nil)); got != wantBadge {
		t.Fatalf("HitTestVisual(160, 20) on visibility:visible child = %#v, want #visible-badge", got)
	}

	// Inert subtree (both text and button) passes through to #chat.
	if got := normalizeElement(render.HitTest(frame, 30, 80)); got != wantChat {
		t.Fatalf("HitTest(30, 80) through [inert] modal = %#v, want #chat", got)
	}
	if got := normalizeElement(render.HitTestVisual(frame, 30, 80, nil)); got != wantChat {
		t.Fatalf("HitTestVisual(30, 80) through [inert] modal = %#v, want #chat", got)
	}
}
