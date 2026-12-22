# Conformance, production boot, leak, and performance gate

The conformance gate turns the browser/runtime boundary into one repeatable
release check on Strand. It combines focused Web Platform behavior, pinned
production React and Solid fixtures, forced per-Realm collection, cross-Realm
structured clone, form navigation, and repeated document replacement.

Run it with standard Go tooling:

```sh
go test ./...
go test -race ./internal/engineparity ./internal/nativeengine ./internal/runtime/...
```

The gate has three layers:

1. focused Go tests cover constraint validation, successful controls, GET and
   POST submission, structured-clone transfer, `postMessage`, queue ownership,
   stale document generations, native clipboard/composition routing, and root
   scrollbar dragging;
2. the same ownership-critical Go slices run under the race detector; and
3. Strand runs focused WPT-aligned DOM/EventTarget/collection/form behavior,
   the real React 19.2.7 compatibility gate, the HTTP-loaded Vite-shaped
   production boot/module/lifecycle gate, deterministic Graphite
   shell/input/viewport and clipboard/composition sessions, forced GC,
   form-to-navigation teardown, and the replacement stress test.

Engine-parity tests additionally run production Solid and React artifacts,
split Vite module graphs, native microtask scheduling, Range/Selection, and the
renderer DOM surface under Strand.

The local Web Platform subset is deliberately narrow. It exercises supported
behavior using testharness-style assertions, but it does not claim that the
complete upstream WPT runner or unsupported platform APIs pass.

## Regression budgets

The stress test performs 25 successful JavaScript `requestSubmit()` cycles and
100 additional document replacements. Every replacement creates a fresh Strand
Realm and Go document generation, closes the previous Realm (or caches/evicts
it via BFCache), invalidates its wrappers, updates history/location, and paints
the new document.

The committed budgets are:

| Boundary | Budget |
| --- | --- |
| Wall time | Replacements complete within the test wall budget |
| Realms | `RealmsCreated == RealmsClosed` and `LiveRealms == 0` after Page teardown |
| Native ownership | Zero live and zero persistent ownership-ledger objects |
| Coverage proof | At least 25 evaluations and submit events plus periodic GC |

The Go ownership ledger is the authoritative zero-after-teardown assertion.

```sh
go test ./...
go test -race ./...
```
