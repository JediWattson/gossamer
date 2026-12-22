package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/dom"
	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/render"
	"github.com/JediWattson/gossamer/internal/resource"
)

func TestImageResourceGraphDecodesDataURLAndRejectsStaleResults(t *testing.T) {
	t.Parallel()

	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetNRGBA(0, 0, color.NRGBA{R: 0xef, G: 0x4f, B: 0x91, A: 0xff})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixel); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())

	root := dom.NewDocument()
	html := dom.NewElement("html")
	body := dom.NewElement("body")
	imageNode := dom.NewElement("img", dom.Attribute{Name: "src", Value: dataURL})
	root.AppendChild(html)
	html.AppendChild(body)
	body.AppendChild(imageNode)
	location, _ := url.Parse("https://images.test/app/")
	browser, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer browser.Close()
	page, err := browser.NewPage(root, location)
	if err != nil {
		t.Fatal(err)
	}
	imageID, _ := page.document.ID(imageNode)

	page.mutex.Lock()
	requests, changed, err := page.syncImagesLocked()
	decoded := page.resources.images[imageID]
	page.mutex.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 0 || !changed || decoded == nil {
		t.Fatalf("data image sync = requests:%d changed:%t decoded:%v", len(requests), changed, decoded != nil)
	}
	if got := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA); got != (color.NRGBA{R: 0xef, G: 0x4f, B: 0x91, A: 0xff}) {
		t.Fatalf("decoded data image pixel = %#v", got)
	}

	page.mutex.Lock()
	if err := page.document.SetAttribute(imageID, "src", "first.png"); err != nil {
		page.mutex.Unlock()
		t.Fatal(err)
	}
	first, _, err := page.syncImagesLocked()
	page.mutex.Unlock()
	if err != nil || len(first) != 1 {
		t.Fatalf("first external sync = %#v, %v", first, err)
	}

	page.mutex.Lock()
	if err := page.document.SetAttribute(imageID, "src", "second.png"); err != nil {
		page.mutex.Unlock()
		t.Fatal(err)
	}
	second, _, err := page.syncImagesLocked()
	if err != nil || len(second) != 1 {
		page.mutex.Unlock()
		t.Fatalf("second external sync = %#v, %v", second, err)
	}
	oldApplied := page.resources.apply(navigationResourceResult{
		target: NodeHandle{Document: page.documentGeneration, Node: imageID}, kind: resource.Image,
		image: pixel, imageGeneration: first[0].imageGeneration, imageSource: first[0].imageSource,
	})
	newApplied := page.resources.apply(navigationResourceResult{
		target: NodeHandle{Document: page.documentGeneration, Node: imageID}, kind: resource.Image,
		image: pixel, imageGeneration: second[0].imageGeneration, imageSource: second[0].imageSource,
	})
	page.mutex.Unlock()
	if oldApplied || !newApplied {
		t.Fatalf("stale applied = %t, current applied = %t", oldApplied, newApplied)
	}

	page.mutex.Lock()
	if err := page.document.RemoveAttribute(imageID, "src"); err != nil {
		page.mutex.Unlock()
		t.Fatal(err)
	}
	_, changed, err = page.syncImagesLocked()
	_, imageRemains := page.resources.images[imageID]
	_, sourceRemains := page.resources.imageSources[imageID]
	page.mutex.Unlock()
	if err != nil || !changed || imageRemains || sourceRemains {
		t.Fatalf("removed image sync = changed:%t image:%t source:%t err:%v", changed, imageRemains, sourceRemains, err)
	}
}

func TestResponsiveImageSourceSelectsDensityAndWidthCandidates(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, fallback, srcset, sizes string
		scale                         float64
		viewport                      int
		want                          string
	}{
		{name: "retina density", fallback: "fallback.png", srcset: "one.png 1x, two.png 2x, three.png 3x", scale: 2, viewport: 800, want: "two.png"},
		{name: "fractional rounds up", fallback: "fallback.png", srcset: "one.png 1x, two.png 2x", scale: 1.5, viewport: 800, want: "two.png"},
		{name: "largest fallback", fallback: "fallback.png", srcset: "one.png 1x, two.png 2x", scale: 3, viewport: 800, want: "two.png"},
		{name: "sizes width", fallback: "fallback.png", srcset: "small.png 400w, medium.png 800w, large.png 1200w", sizes: "50vw", scale: 2, viewport: 800, want: "medium.png"},
		{name: "matching media size", fallback: "fallback.png", srcset: "small.png 400w, large.png 1200w", sizes: "(max-width: 600px) 100vw, 50vw", scale: 2, viewport: 500, want: "large.png"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := selectResponsiveImageSource(test.fallback, test.srcset, test.sizes, test.scale, test.viewport); got != test.want {
				t.Fatalf("selected source = %q, want %q", got, test.want)
			}
		})
	}
}

func TestResponsiveImageConsumerTracksDeviceScaleChanges(t *testing.T) {
	t.Parallel()
	imageNode := dom.NewElement("img",
		dom.Attribute{Name: "src", Value: "fallback.png"},
		dom.Attribute{Name: "srcset", Value: "one.png 1x, two.png 2x"},
	)
	if got, ok := imageConsumerSource(imageNode, 1, 800); !ok || got != "one.png" {
		t.Fatalf("1x source = %q, %t", got, ok)
	}
	if got, ok := imageConsumerSource(imageNode, 2, 800); !ok || got != "two.png" {
		t.Fatalf("2x source = %q, %t", got, ok)
	}
}

func TestCSSBackgroundDataURLDecodesBeforePaint(t *testing.T) {
	t.Parallel()

	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetNRGBA(0, 0, color.NRGBA{R: 0x24, G: 0x68, B: 0xac, A: 0xff})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixel); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	secondPixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	secondPixel.SetNRGBA(0, 0, color.NRGBA{R: 0xef, G: 0x91, B: 0x37, A: 0xff})
	var secondEncoded bytes.Buffer
	if err := png.Encode(&secondEncoded, secondPixel); err != nil {
		t.Fatal(err)
	}
	secondDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(secondEncoded.Bytes())

	root := dom.NewDocument()
	html := dom.NewElement("html")
	body := dom.NewElement("body", dom.Attribute{Name: "style", Value: "margin:0"})
	target := dom.NewElement("div", dom.Attribute{Name: "style", Value: `width:8px;height:8px;background-image:url("` + dataURL + `"),url("` + secondDataURL + `")`})
	root.AppendChild(html)
	html.AppendChild(body)
	body.AppendChild(target)

	runtime, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	page, err := runtime.NewPage(root, &url.URL{Scheme: "https", Host: "background.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := page.SetViewport(render.Viewport{Width: 16, Height: 16}); err != nil {
		t.Fatal(err)
	}
	if err := page.Render(); err != nil {
		t.Fatal(err)
	}
	frame := page.Frame()
	if frame == nil {
		t.Fatal("background image render did not publish a frame")
	}
	painted := 0
	for _, command := range frame.DisplayList.Commands {
		if command.Kind == render.DrawImageCommand && command.Node == target {
			painted++
		}
	}
	if painted != 2 {
		t.Fatalf("decoded CSS background layers painted = %d, want 2", painted)
	}
	canvas, err := render.Rasterize(frame)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(canvas.At(4, 4)).(color.NRGBA); got != (color.NRGBA{R: 0x24, G: 0x68, B: 0xac, A: 0xff}) {
		t.Fatalf("painted CSS background pixel = %#v", got)
	}
}

func TestInitialDataImageIsDecodedBeforeNavigationRender(t *testing.T) {
	t.Parallel()

	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixel); err != nil {
		t.Fatal(err)
	}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes())
	root := dom.NewDocument()
	html := dom.NewElement("html")
	imageNode := dom.NewElement("img", dom.Attribute{Name: "src", Value: dataURL})
	root.AppendChild(html)
	html.AppendChild(imageNode)
	document, err := dom.IndexDocument(root)
	if err != nil {
		t.Fatal(err)
	}
	location, _ := url.Parse("https://images.test/")
	resources := newPageResources()
	if err := resources.decodeInitialInlineImages(document, location, 1, render.DefaultViewport.Width); err != nil {
		t.Fatal(err)
	}
	imageID, _ := document.ID(imageNode)
	if resources.images[imageID] == nil {
		t.Fatal("initial data image was not decoded")
	}
}

func TestDynamicImageFetchQueuesRepaint(t *testing.T) {
	t.Parallel()

	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetNRGBA(0, 0, color.NRGBA{R: 0x42, G: 0x81, B: 0xc3, A: 0xff})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixel); err != nil {
		t.Fatal(err)
	}
	fetcher := &signalingImageFetcher{body: encoded.Bytes(), fetched: make(chan string, 1)}

	root := dom.NewDocument()
	html := dom.NewElement("html")
	body := dom.NewElement("body")
	imageNode := dom.NewElement("img",
		dom.Attribute{Name: "src", Value: "logo.png"},
		dom.Attribute{Name: "width", Value: "1"},
		dom.Attribute{Name: "height", Value: "1"},
	)
	root.AppendChild(html)
	html.AppendChild(body)
	body.AppendChild(imageNode)
	location, _ := url.Parse("https://images.test/app/")
	browser, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer browser.Close()
	page, err := browser.NewPage(root, location)
	if err != nil {
		t.Fatal(err)
	}
	page.mutex.Lock()
	page.resourceFetcher = fetcher
	page.mutex.Unlock()
	if err := page.syncAndLoadImages(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	select {
	case fetched := <-fetcher.fetched:
		if fetched != "https://images.test/app/logo.png" {
			t.Fatalf("fetched image = %q", fetched)
		}
	case <-ctx.Done():
		t.Fatal("dynamic image fetch did not start")
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	frame := page.Frame()
	if frame == nil {
		t.Fatal("dynamic image result did not publish a frame")
	}
	found := false
	for _, command := range frame.DisplayList.Commands {
		if command.Kind == render.DrawImageCommand {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("dynamic image result did not paint")
	}
}

func TestDynamicCSSBackgroundFetchQueuesRepaint(t *testing.T) {
	t.Parallel()

	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetNRGBA(0, 0, color.NRGBA{R: 0x36, G: 0x9a, B: 0x71, A: 0xff})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixel); err != nil {
		t.Fatal(err)
	}
	fetcher := &signalingImageFetcher{body: encoded.Bytes(), fetched: make(chan string, 1)}

	root := dom.NewDocument()
	html := dom.NewElement("html")
	body := dom.NewElement("body")
	target := dom.NewElement("div", dom.Attribute{Name: "style", Value: `width:4px;height:4px;background-image:url("textures/tile.png")`})
	root.AppendChild(html)
	html.AppendChild(body)
	body.AppendChild(target)
	runtime, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	page, err := runtime.NewPage(root, &url.URL{Scheme: "https", Host: "background.test", Path: "/app/index.html"})
	if err != nil {
		t.Fatal(err)
	}
	page.mutex.Lock()
	page.resourceFetcher = fetcher
	page.mutex.Unlock()
	if err := page.Render(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	select {
	case fetched := <-fetcher.fetched:
		if fetched != "https://background.test/app/textures/tile.png" {
			t.Fatalf("fetched CSS background = %q", fetched)
		}
	case <-ctx.Done():
		t.Fatal("dynamic CSS background fetch did not start")
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatal(err)
	}
	frame := page.Frame()
	found := false
	for _, command := range frame.DisplayList.Commands {
		if command.Kind == render.DrawImageCommand && command.Node == target {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("dynamic CSS background result did not repaint")
	}
}

func TestNavigationResourceSequenceSharesDecodedImageAndHonorsTotalPixelBudget(t *testing.T) {
	t.Parallel()

	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetNRGBA(0, 0, color.NRGBA{R: 0x42, G: 0x81, B: 0xc3, A: 0xff})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixel); err != nil {
		t.Fatal(err)
	}
	fetcher := &countingImageFetcher{body: encoded.Bytes(), calls: make(map[string]int)}
	pipeline := resource.NewPipeline(fetcher, resource.PipelineOptions{})
	sharedURL, _ := url.Parse("https://example.test/shared.png")
	laterURL, _ := url.Parse("https://example.test/later.png")
	requests := []navigationResourceRequest{
		{kind: resource.Image, url: sharedURL, node: 1},
		{kind: resource.Image, url: sharedURL, node: 2},
		{kind: resource.Image, url: laterURL, node: 3},
	}
	var results []navigationResourceResult
	err := loadNavigationResourceSequence(
		context.Background(),
		pipeline,
		1,
		requests,
		1,
		func(result navigationResourceResult) error {
			results = append(results, result)
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := fetcher.calls[sharedURL.String()]; got != 1 {
		t.Errorf("shared image fetches = %d, want 1", got)
	}
	if got := fetcher.calls[laterURL.String()]; got != 0 {
		t.Errorf("later image fetches = %d, want 0 after budget exhaustion", got)
	}
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	if results[0].image == nil || results[1].image == nil || results[0].image != results[1].image {
		t.Fatal("duplicate consumers did not share one decoded image")
	}
	if results[2].err == nil || results[2].image != nil {
		t.Fatalf("later result = %#v, want pixel-budget failure", results[2])
	}
}

func TestIsRenderedReferenceFiltersInactiveAndUnsupportedConsumers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		node      *dom.Node
		kind      resource.Kind
		attribute string
		want      bool
	}{
		{name: "stylesheet", node: dom.NewElement("link", dom.Attribute{Name: "rel", Value: "stylesheet"}), kind: resource.Stylesheet, attribute: "href", want: true},
		{name: "screen stylesheet", node: dom.NewElement("link", dom.Attribute{Name: "rel", Value: "stylesheet"}, dom.Attribute{Name: "media", Value: "screen"}), kind: resource.Stylesheet, attribute: "href", want: true},
		{name: "alternate stylesheet", node: dom.NewElement("link", dom.Attribute{Name: "rel", Value: "alternate stylesheet"}), kind: resource.Stylesheet, attribute: "href"},
		{name: "modulepreload link is not a stylesheet", node: dom.NewElement("link", dom.Attribute{Name: "rel", Value: "modulepreload"}, dom.Attribute{Name: "as", Value: "script"}), kind: resource.Stylesheet, attribute: "href"},
		{name: "manifest link is not a stylesheet", node: dom.NewElement("link", dom.Attribute{Name: "rel", Value: "manifest"}), kind: resource.Stylesheet, attribute: "href"},
		{name: "disabled stylesheet", node: dom.NewElement("link", dom.Attribute{Name: "rel", Value: "stylesheet"}, dom.Attribute{Name: "disabled"}), kind: resource.Stylesheet, attribute: "href"},
		{name: "print stylesheet fetched for render filtering", node: dom.NewElement("link", dom.Attribute{Name: "rel", Value: "stylesheet"}, dom.Attribute{Name: "media", Value: "print"}), kind: resource.Stylesheet, attribute: "href", want: true},
		{name: "image", node: dom.NewElement("img"), kind: resource.Image, attribute: "src", want: true},
		{name: "icon", node: dom.NewElement("link"), kind: resource.Image, attribute: "href"},
		{name: "video poster", node: dom.NewElement("video"), kind: resource.Image, attribute: "poster"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			reference := resource.Reference{Kind: test.kind, Node: test.node, Attribute: test.attribute}
			if got := isRenderedReference(reference); got != test.want {
				t.Errorf("isRenderedReference() = %t, want %t", got, test.want)
			}
		})
	}
}

type countingImageFetcher struct {
	mutex sync.Mutex
	body  []byte
	calls map[string]int
}

type signalingImageFetcher struct {
	body    []byte
	fetched chan string
}

func (fetcher *signalingImageFetcher) LoadResource(
	_ context.Context,
	rawURL string,
	_ loader.Destination,
) (*loader.Response, error) {
	fetcher.fetched <- rawURL
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	header := make(http.Header)
	header.Set("Content-Type", "image/png")
	return &loader.Response{
		URL: parsedURL, StatusCode: http.StatusOK, Header: header,
		Body: io.NopCloser(bytes.NewReader(fetcher.body)),
	}, nil
}

func (fetcher *countingImageFetcher) LoadResource(
	_ context.Context,
	rawURL string,
	_ loader.Destination,
) (*loader.Response, error) {
	fetcher.mutex.Lock()
	fetcher.calls[rawURL]++
	fetcher.mutex.Unlock()
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	header := make(http.Header)
	header.Set("Content-Type", "image/png")
	return &loader.Response{
		URL:        parsedURL,
		StatusCode: http.StatusOK,
		Header:     header,
		Body:       io.NopCloser(bytes.NewReader(fetcher.body)),
	}, nil
}

type barrierImageFetcher struct {
	countingImageFetcher
	slowURL     string
	slowStarted chan struct{}
	slowRelease chan struct{}
}

func (fetcher *barrierImageFetcher) LoadResource(
	ctx context.Context,
	rawURL string,
	destination loader.Destination,
) (*loader.Response, error) {
	if rawURL == fetcher.slowURL {
		close(fetcher.slowStarted)
		select {
		case <-fetcher.slowRelease:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return fetcher.countingImageFetcher.LoadResource(ctx, rawURL, destination)
}

func TestDynamicImageBatchFetchesConcurrentlyAndDeduplicatesSharedURLs(t *testing.T) {
	t.Parallel()

	pixel := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	pixel.SetNRGBA(0, 0, color.NRGBA{R: 0x22, G: 0x88, B: 0x44, A: 0xff})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, pixel); err != nil {
		t.Fatal(err)
	}
	slowURL, _ := url.Parse("https://example.test/slow.png")
	fastURL, _ := url.Parse("https://example.test/fast.png")
	fetcher := &barrierImageFetcher{
		countingImageFetcher: countingImageFetcher{body: encoded.Bytes(), calls: make(map[string]int)},
		slowURL:              slowURL.String(),
		slowStarted:          make(chan struct{}),
		slowRelease:          make(chan struct{}),
	}
	pipeline := resource.NewPipeline(fetcher, resource.PipelineOptions{})
	requests := []navigationResourceRequest{
		{kind: resource.Image, url: slowURL, node: 1},
		{kind: resource.Image, url: fastURL, node: 2},
		{kind: resource.Image, url: fastURL, node: 3},
	}

	delivered := make(chan navigationResourceResult, 3)
	done := make(chan error, 1)
	go func() {
		done <- loadDynamicImageBatch(context.Background(), pipeline, 1, requests, maxNavigationImagePixels, func(result navigationResourceResult) error {
			delivered <- result
			return nil
		})
	}()

	<-fetcher.slowStarted
	var firstTwo []navigationResourceResult
	for len(firstTwo) < 2 {
		select {
		case res := <-delivered:
			if res.target.Node == 1 {
				t.Fatalf("slow image delivered before barrier release")
			}
			firstTwo = append(firstTwo, res)
		case <-time.After(2 * time.Second):
			close(fetcher.slowRelease)
			t.Fatalf("timed out waiting for fast dynamic image while slow image blocked")
		}
	}
	if firstTwo[0].image == nil || firstTwo[0].image != firstTwo[1].image {
		t.Fatalf("expected duplicate fast URLs to share decoded image, got %#v and %#v", firstTwo[0], firstTwo[1])
	}
	close(fetcher.slowRelease)

	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-delivered:
		if res.target.Node != 1 || res.err != nil || res.image == nil {
			t.Fatalf("unexpected slow result: %#v", res)
		}
	default:
		t.Fatal("missing slow image result")
	}
	if got := fetcher.calls[fastURL.String()]; got != 1 {
		t.Fatalf("fast image fetch count = %d, want 1", got)
	}
	if got := fetcher.calls[slowURL.String()]; got != 1 {
		t.Fatalf("slow image fetch count = %d, want 1", got)
	}
}
