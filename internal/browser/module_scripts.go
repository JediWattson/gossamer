package browser

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/JediWattson/gossamer/internal/js/lexer"
	"github.com/JediWattson/gossamer/internal/resource"
)

const maxConcurrentModuleFetches = 24

type moduleGraphEdge struct {
	specifier string
	resolved  string
	err       error
}

type fetchedModuleNode struct {
	source ScriptSource
	edges  []moduleGraphEdge
	err    error
}

func loadModuleGraph(ctx context.Context, pipeline *resource.Pipeline, root ScriptSource) (ModuleGraph, error) {
	if strings.TrimSpace(root.URL) == "" {
		return ModuleGraph{}, fmt.Errorf("browser: module root has no URL")
	}
	if err := ctx.Err(); err != nil {
		return ModuleGraph{}, err
	}

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		claimed = map[string]bool{root.URL: true}
		nodes   = make(map[string]*fetchedModuleNode)
		sem     = make(chan struct{}, maxConcurrentModuleFetches)
	)

	var scanAndEnqueue func(key string, source ScriptSource)
	var enqueueFetch func(resolved *url.URL)

	enqueueFetch = func(resolved *url.URL) {
		targetKey := resolved.String()
		mu.Lock()
		if claimed[targetKey] {
			mu.Unlock()
			return
		}
		claimed[targetKey] = true
		mu.Unlock()

		if pipeline == nil {
			mu.Lock()
			nodes[targetKey] = &fetchedModuleNode{err: ErrResourceLoaderUnavailable}
			mu.Unlock()
			return
		}

		wg.Add(1)
		go func(refURL *url.URL, key string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				nodes[key] = &fetchedModuleNode{err: ctx.Err()}
				mu.Unlock()
				return
			}
			if err := ctx.Err(); err != nil {
				mu.Lock()
				nodes[key] = &fetchedModuleNode{err: err}
				mu.Unlock()
				return
			}
			asset, fetchErr := pipeline.Fetch(ctx, resource.Reference{Kind: resource.Script, URL: refURL})
			if fetchErr != nil {
				mu.Lock()
				nodes[key] = &fetchedModuleNode{err: fetchErr}
				mu.Unlock()
				return
			}
			if !usableAsset(asset) {
				mu.Lock()
				nodes[key] = &fetchedModuleNode{err: fmt.Errorf("browser: unusable module response status %d", asset.StatusCode)}
				mu.Unlock()
				return
			}
			if !isJavaScriptAsset(asset) {
				mu.Lock()
				nodes[key] = &fetchedModuleNode{err: fmt.Errorf("browser: module response has unsupported MIME type")}
				mu.Unlock()
				return
			}
			dependencyURL := key
			if asset.URL != nil {
				finalURL := cloneURL(asset.URL)
				finalURL.Fragment = refURL.Fragment
				dependencyURL = finalURL.String()
			}
			scanAndEnqueue(key, ScriptSource{URL: dependencyURL, Source: string(asset.Bytes())})
		}(cloneURL(resolved), targetKey)
	}

	scanAndEnqueue = func(key string, source ScriptSource) {
		specifiers, scanErr := moduleSpecifiers(source.Source)
		if scanErr != nil {
			mu.Lock()
			node := &fetchedModuleNode{
				source: source,
				err:    fmt.Errorf("browser: scan module %q: %w", source.URL, scanErr),
			}
			nodes[key] = node
			if source.URL != key {
				nodes[source.URL] = node
			}
			mu.Unlock()
			return
		}
		edges := make([]moduleGraphEdge, 0, len(specifiers))
		toFetch := make([]*url.URL, 0, len(specifiers))
		for _, specifier := range specifiers {
			resolved, resolveErr := resolveModuleSpecifier(source.URL, specifier)
			if resolveErr != nil {
				edges = append(edges, moduleGraphEdge{specifier: specifier, err: resolveErr})
				break
			}
			edges = append(edges, moduleGraphEdge{specifier: specifier, resolved: resolved.String()})
			toFetch = append(toFetch, resolved)
		}
		node := &fetchedModuleNode{source: source, edges: edges}
		mu.Lock()
		nodes[key] = node
		if source.URL != key {
			claimed[source.URL] = true
			if _, exists := nodes[source.URL]; !exists {
				nodes[source.URL] = node
			}
		}
		mu.Unlock()

		for _, resolved := range toFetch {
			enqueueFetch(resolved)
		}
	}

	scanAndEnqueue(root.URL, root)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return ModuleGraph{}, err
	}

	graph := ModuleGraph{RootURL: root.URL}
	visited := make(map[string]bool, len(nodes))
	var assemble func(lookupKey string) error
	assemble = func(lookupKey string) error {
		node, ok := nodes[lookupKey]
		if !ok {
			return ErrResourceLoaderUnavailable
		}
		if node.err != nil {
			return node.err
		}
		if visited[node.source.URL] {
			return nil
		}
		visited[node.source.URL] = true
		graph.Sources = append(graph.Sources, node.source)
		for _, edge := range node.edges {
			if edge.err != nil {
				return edge.err
			}
			if visited[edge.resolved] {
				graph.Resolutions = append(graph.Resolutions, ModuleResolution{
					Referrer: node.source.URL, Specifier: edge.specifier, URL: edge.resolved,
				})
				continue
			}
			dep, depOK := nodes[edge.resolved]
			if !depOK {
				return ErrResourceLoaderUnavailable
			}
			if dep.err != nil {
				return dep.err
			}
			graph.Resolutions = append(graph.Resolutions, ModuleResolution{
				Referrer: node.source.URL, Specifier: edge.specifier, URL: dep.source.URL,
			})
			if err := assemble(edge.resolved); err != nil {
				return err
			}
		}
		return nil
	}
	if err := assemble(root.URL); err != nil {
		return ModuleGraph{}, err
	}
	return graph, nil
}

func resolveModuleSpecifier(referrer, specifier string) (*url.URL, error) {
	base, err := url.Parse(referrer)
	if err != nil || !base.IsAbs() {
		return nil, fmt.Errorf("browser: invalid module referrer %q", referrer)
	}
	trimmed := strings.TrimSpace(specifier)
	if trimmed == "" {
		return nil, fmt.Errorf("browser: empty module specifier from %q", referrer)
	}
	reference, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("browser: invalid module specifier %q from %q: %w", specifier, referrer, err)
	}
	if reference.Scheme == "" && !strings.HasPrefix(trimmed, "/") &&
		!strings.HasPrefix(trimmed, "./") && !strings.HasPrefix(trimmed, "../") &&
		!strings.HasPrefix(trimmed, "//") {
		return nil, fmt.Errorf("browser: bare module specifier %q is unsupported", specifier)
	}
	resolved := base.ResolveReference(reference)
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return nil, fmt.Errorf("browser: unsupported module URL %q", resolved)
	}
	return resolved, nil
}

func moduleSpecifiers(source string) ([]string, error) {
	var result []string
	braceDepth := 0
	parenDepth := 0
	// Track dynamic import("specifier") at any depth:
	// 0 = idle, 1 = saw import, 2 = saw import(, 3 = saw import("spec"
	dynState := 0
	var dynSpec string
	// Track top-level import/export clauses:
	// clauseMode: 0 = none, 1 = right after top-level import, 2 = right after top-level export,
	// 3 = scanning clause for `from`, 4 = saw `from` at top-level waiting for string.
	clauseMode := 0
	err := lexer.ForEachSurfaceToken(source, func(token lexer.Token) bool {
		// Dynamic import("...") state machine runs at every nesting depth.
		switch dynState {
		case 1:
			if token.Kind == lexer.LeftParen {
				dynState = 2
			} else if token.Kind == lexer.Import {
				dynState = 1
			} else {
				dynState = 0
			}
		case 2:
			if token.Kind == lexer.String || token.Kind == lexer.TemplateTail {
				dynSpec = token.Text
				dynState = 3
			} else if token.Kind == lexer.Import {
				dynState = 1
			} else {
				dynState = 0
			}
		case 3:
			if token.Kind == lexer.RightParen {
				result = append(result, dynSpec)
				dynState = 0
			} else if token.Kind == lexer.Import {
				dynState = 1
			} else {
				dynState = 0
			}
		default:
			if token.Kind == lexer.Import {
				dynState = 1
			}
		}

		// Update delimiter depth.
		switch token.Kind {
		case lexer.LeftBrace:
			braceDepth++
			if clauseMode == 1 || clauseMode == 2 {
				clauseMode = 3
			} else if clauseMode == 4 {
				clauseMode = 3
			}
			return true
		case lexer.RightBrace:
			if braceDepth > 0 {
				braceDepth--
			}
			if clauseMode == 4 {
				clauseMode = 3
			}
			return true
		case lexer.LeftParen:
			parenDepth++
			if clauseMode == 1 {
				// import(...) is a dynamic import, not a static import clause.
				clauseMode = 0
			} else if clauseMode == 4 {
				clauseMode = 3
			}
			return true
		case lexer.RightParen:
			if parenDepth > 0 {
				parenDepth--
			}
			if clauseMode == 4 {
				clauseMode = 3
			}
			return true
		case lexer.Semicolon:
			if braceDepth == 0 && parenDepth == 0 {
				clauseMode = 0
			}
			return true
		}

		if braceDepth != 0 || parenDepth != 0 {
			return true
		}

		switch clauseMode {
		case 1:
			// Token immediately following top-level `import`.
			if token.Kind == lexer.String || token.Kind == lexer.TemplateTail {
				result = append(result, token.Text)
				clauseMode = 0
				return true
			}
			if token.Kind == lexer.Dot {
				// import.meta
				clauseMode = 0
				return true
			}
			clauseMode = 3
		case 2:
			// Token immediately following top-level `export`.
			switch token.Kind {
			case lexer.Const, lexer.Let, lexer.Var, lexer.Function, lexer.Class, lexer.Default:
				clauseMode = 0
				return true
			case lexer.Identifier:
				if token.Text == "async" {
					clauseMode = 0
					return true
				}
			}
			clauseMode = 3
		case 4:
			if token.Kind == lexer.String || token.Kind == lexer.TemplateTail {
				result = append(result, token.Text)
				clauseMode = 0
				return true
			}
			clauseMode = 3
		}

		if token.Kind == lexer.Import {
			clauseMode = 1
			return true
		}
		if token.Kind == lexer.Export {
			clauseMode = 2
			return true
		}
		if clauseMode == 3 && token.Kind == lexer.Identifier && token.Text == "from" {
			clauseMode = 4
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
