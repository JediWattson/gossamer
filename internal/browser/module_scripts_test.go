package browser

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/resource"
)

func TestModuleSpecifiersIncludesLiteralDynamicImportsAndIgnoresNestedText(t *testing.T) {
	t.Parallel()
	source := `
		import React, {useState} from "./vendor.js";
		import "./side-effect.js";
		export {helper} from '../shared/helper.js';
		export * from "/assets/runtime.js";
		const nested = () => import("./lazy.js");
		const templateImport = () => import(` + "`./template-lazy.js`" + `);
		const computedImport = name => import(` + "`./${name}.js`" + `);
		const nestedTemplate = value => ` + "`outer ${value ? `input` : {\"datetime-local\": true}}`" + `;
		const text = "import './not-a-module.js'";
		const template = ` + "`import './also-not.js'`" + `;
		function body() { const importName = "ignored"; }
	`
	got, err := moduleSpecifiers(source)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"./vendor.js", "./side-effect.js", "../shared/helper.js", "/assets/runtime.js", "./lazy.js", "./template-lazy.js"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("module specifiers = %#v, want %#v", got, want)
	}
}

func TestModuleSpecifiersToleratesPrivateNames(t *testing.T) {
	t.Parallel()
	source := `
		class FrameReader {
			#reader;
			#closed = false;
			read() { return this.#closed ? undefined : this.#reader.read(); }
		}
		import "./after-private-names.js";
	`
	got, err := moduleSpecifiers(source)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"./after-private-names.js"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("module specifiers = %#v, want %#v", got, want)
	}
}

func TestResolveModuleSpecifierRejectsBareAndNonHTTPModules(t *testing.T) {
	t.Parallel()
	resolved, err := resolveModuleSpecifier("https://example.test/app/main.js", "../vendor.js?hash=1")
	if err != nil || resolved.String() != "https://example.test/vendor.js?hash=1" {
		t.Fatalf("resolved = %v, err=%v", resolved, err)
	}
	for _, specifier := range []string{"react", "data:text/javascript,export default 1"} {
		if _, err := resolveModuleSpecifier("https://example.test/app.js", specifier); err == nil {
			t.Fatalf("specifier %q was accepted", specifier)
		}
	}
}

type delayedModuleMapFetcher struct {
	sources       map[string]string
	delay         time.Duration
	inFlight      atomic.Int32
	peakInFlight  atomic.Int32
	totalRequests atomic.Int32
}

func (f *delayedModuleMapFetcher) LoadResource(ctx context.Context, rawURL string, _ loader.Destination) (*loader.Response, error) {
	cur := f.inFlight.Add(1)
	for {
		prev := f.peakInFlight.Load()
		if cur <= prev || f.peakInFlight.CompareAndSwap(prev, cur) {
			break
		}
	}
	defer f.inFlight.Add(-1)
	f.totalRequests.Add(1)

	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	body, ok := f.sources[rawURL]
	if !ok {
		return &loader.Response{URL: parsed, StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
	}
	return &loader.Response{
		URL:        parsed,
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/javascript"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func TestLoadModuleGraphFetchesConcurrentlyInDeterministicOrder(t *testing.T) {
	t.Parallel()
	const leafCount = 12
	sources := map[string]string{
		"https://example.test/shared.js": `export const shared = 1;`,
	}
	rootSrc := ""
	wantOrder := []string{"https://example.test/root.js"}
	for i := 0; i < leafCount; i++ {
		leafURL := fmt.Sprintf("https://example.test/leaf-%02d.js", i)
		sources[leafURL] = `import {shared} from "./shared.js"; export const v = shared;`
		rootSrc += fmt.Sprintf("import './leaf-%02d.js';\n", i)
		wantOrder = append(wantOrder, leafURL)
		if i == 0 {
			wantOrder = append(wantOrder, "https://example.test/shared.js")
		}
	}
	fetcher := &delayedModuleMapFetcher{sources: sources, delay: 25 * time.Millisecond}
	pipeline := resource.NewPipeline(fetcher, resource.PipelineOptions{})

	graph, err := loadModuleGraph(context.Background(), pipeline, ScriptSource{
		URL:    "https://example.test/root.js",
		Source: rootSrc,
	})
	if err != nil {
		t.Fatalf("loadModuleGraph: %v", err)
	}
	if fetcher.peakInFlight.Load() < 2 {
		t.Fatalf("expected concurrent module fetches, peakInFlight = %d", fetcher.peakInFlight.Load())
	}
	if got := int(fetcher.totalRequests.Load()); got != leafCount+1 {
		t.Fatalf("total module fetches = %d, want %d (shared module must be deduplicated)", got, leafCount+1)
	}
	gotOrder := make([]string, len(graph.Sources))
	for i, s := range graph.Sources {
		gotOrder[i] = s.URL
	}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Fatalf("graph.Sources order = %#v, want %#v", gotOrder, wantOrder)
	}
}
