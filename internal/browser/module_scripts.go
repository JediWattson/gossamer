package browser

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/JediWattson/gossamer/internal/js/lexer"
	"github.com/JediWattson/gossamer/internal/resource"
)

func loadModuleGraph(ctx context.Context, pipeline *resource.Pipeline, root ScriptSource) (ModuleGraph, error) {
	if strings.TrimSpace(root.URL) == "" {
		return ModuleGraph{}, fmt.Errorf("browser: module root has no URL")
	}
	graph := ModuleGraph{RootURL: root.URL}
	visited := make(map[string]bool)
	var visit func(ScriptSource) error
	visit = func(source ScriptSource) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if visited[source.URL] {
			return nil
		}
		visited[source.URL] = true
		graph.Sources = append(graph.Sources, source)
		specifiers, err := moduleSpecifiers(source.Source)
		if err != nil {
			return fmt.Errorf("browser: scan module %q: %w", source.URL, err)
		}
		for _, specifier := range specifiers {
			resolved, err := resolveModuleSpecifier(source.URL, specifier)
			if err != nil {
				return err
			}
			graph.Resolutions = append(graph.Resolutions, ModuleResolution{
				Referrer: source.URL, Specifier: specifier, URL: resolved.String(),
			})
			if visited[resolved.String()] {
				continue
			}
			if pipeline == nil {
				return ErrResourceLoaderUnavailable
			}
			asset, fetchErr := pipeline.Fetch(ctx, resource.Reference{Kind: resource.Script, URL: resolved})
			if fetchErr != nil {
				return fetchErr
			}
			if !usableAsset(asset) {
				return fmt.Errorf("browser: unusable module response status %d", asset.StatusCode)
			}
			if !isJavaScriptAsset(asset) {
				return fmt.Errorf("browser: module response has unsupported MIME type")
			}
			dependencyURL := resolved.String()
			if asset.URL != nil {
				finalURL := cloneURL(asset.URL)
				finalURL.Fragment = resolved.Fragment
				dependencyURL = finalURL.String()
				graph.Resolutions[len(graph.Resolutions)-1].URL = dependencyURL
			}
			if err := visit(ScriptSource{URL: dependencyURL, Source: string(asset.Bytes())}); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(root); err != nil {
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
