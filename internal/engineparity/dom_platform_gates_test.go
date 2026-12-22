package engineparity

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/nativeengine"
	"github.com/JediWattson/gossamer/internal/render"
)

func strandFrameContainsText(frame *render.Frame, text string) bool {
	if frame == nil {
		return false
	}
	for _, command := range frame.DisplayList.Commands {
		if command.Kind == render.DrawTextCommand && strings.Contains(command.Text, text) {
			return true
		}
	}
	return false
}

func TestStrandGetComputedStyleIsFreshLiveAndReadOnly(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(
		ctx,
		"https://gossamer.test/computed-style",
		staticParityDocumentLoader{document: `<!doctype html><html><head><style>
			.parent { color: #123456; }
			.target { display: block; width: 25%; background-color: #010203; --accent: ready; }
			.target::before { content:"generated"; color:#008000; }
		</style></head><body class="parent"><div id="target" class="target">text</div><span id="atomic" style="display:inline-block"><span style="display:block;width:40px;height:10px"></span></span></body></html>`},
	)
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/computed-style.js",
		Source: `
			(() => {
				const target = document.getElementById("target");
				const computed = getComputedStyle(target);
				if (!(computed instanceof CSSStyleDeclaration) ||
					!(target.style instanceof CSSStyleDeclaration) ||
					Object.getPrototypeOf(computed) !== CSSStyleDeclaration.prototype) {
					throw new Error("CSSStyleDeclaration prototype identity is incorrect");
				}
				if (computed === getComputedStyle(target)) {
					throw new Error("getComputedStyle did not return a fresh declaration");
				}
				if (computed.display !== "block" || computed.color !== "rgb(18, 52, 86)" ||
					computed.width !== "196px" || computed.getPropertyValue("--accent") !== "ready" ||
					computed["background-color"] !== "rgb(1, 2, 3)" || computed["--accent"] !== "ready" ||
					computed.getPropertyValue("not-a-property") !== "" ||
					computed.getPropertyPriority("color") !== "" || computed.cssText !== "") {
					throw new Error("computed cascade or serialization is incorrect");
				}
				if (computed.length < 30 || computed.item(computed.length) !== "") {
					throw new Error("computed property enumeration is incomplete");
				}
				const atomicElement = document.getElementById("atomic");
				const atomic = getComputedStyle(atomicElement);
				if (atomic.display !== "inline-block" || atomic.width !== "40px" || atomic.height !== "10px") {
					throw new Error("inline-block used geometry is not exposed through computed style");
				}
				atomicElement.style.width = "55px";
				if (atomic.width !== "55px") {
					throw new Error("retained inline-block computed style did not relayout synchronously");
				}
				atomicElement.style.removeProperty("width");
				if (atomic.width !== "40px") {
					throw new Error("inline-block shrink-to-fit geometry was not restored");
				}
				if (computed[0] !== computed.item(0) || computed[computed.length] !== undefined ||
					!(0 in computed) || !Object.keys(computed).includes("0") ||
					!("background-color" in computed) || !("--accent" in computed)) {
					throw new Error("computed indexed or dashed-name access is incomplete");
				}
				let foundColor = false;
				let foundAccent = false;
				for (let index = 0; index < computed.length; index++) {
					foundColor ||= computed.item(index) === "color";
					foundAccent ||= computed.item(index) === "--accent";
				}
				if (!foundColor || !foundAccent) {
					throw new Error("computed property names are not exposed");
				}

				target.style["margin-top"] = "3px";
				if (target.style["margin-top"] !== "3px" || computed["margin-top"] !== "3px") {
					throw new Error("dashed inline style access is not live");
				}
				target.style.color = "#abcdef";
				target.style.setProperty("--accent", "updated");
				if (computed.color !== "rgb(171, 205, 239)" ||
					computed.getPropertyValue("--accent") !== "updated") {
					throw new Error("retained computed declaration is not live");
				}

				const mustReject = (operation) => {
					let rejected = false;
					try {
						operation();
					} catch (error) {
						rejected = error instanceof TypeError && /read-only/.test(error.message);
					}
					if (!rejected) throw new Error("computed style mutation was not clearly rejected");
				};
				mustReject(() => { computed.color = "red"; });
				mustReject(() => { computed[0] = "replacement"; });
				mustReject(() => { computed["background-color"] = "red"; });
				mustReject(() => { computed["--accent"] = "blocked"; });
				mustReject(() => { computed.cssText = "color: red"; });
				mustReject(() => computed.setProperty("color", "red"));
				mustReject(() => computed.removeProperty("color"));
				if (computed.color !== "rgb(171, 205, 239)" || computed[0] !== computed.item(0)) {
					throw new Error("rejected mutation changed computed style");
				}

				const pseudo = getComputedStyle(target, "::before");
				if (!(pseudo instanceof CSSStyleDeclaration) || pseudo.length < 30 ||
					pseudo.getPropertyValue("color") !== "rgb(0, 128, 0)" ||
					pseudo.content !== '"generated"' || !("content" in pseudo)) {
					throw new Error("generated pseudo computed style is incorrect");
				}
				if (getComputedStyle(target, null).color !== "rgb(171, 205, 239)" ||
					getComputedStyle(target, "").color !== "rgb(171, 205, 239)" ||
					getComputedStyle(target, "::gossamer-unsupported").length !== 0 ||
					getComputedStyle(target, ":before").content !== '"generated"') {
					throw new Error("valid computed-style pseudo boundary is incorrect");
				}
				document.querySelector("style").textContent +=
					'#target::before { content:"updated"; color:#0000ff }';
				if (pseudo.content !== '"updated"' || pseudo.color !== "rgb(0, 0, 255)") {
					throw new Error("retained pseudo declaration is not live");
				}
				mustReject(() => { pseudo.color = "red"; });
				mustReject(() => pseudo.setProperty("content", '"blocked"'));
				for (const invalidPseudo of [
					"before", ":hover", "::", "::1before", " ::before",
					"::before:hover", "::before trailing", "::part", "::part(icon)",
					"::slotted", "::slotted(*)",
				]) {
					let invalidPseudoRejected = false;
					try {
						getComputedStyle(target, invalidPseudo);
					} catch (error) {
						invalidPseudoRejected = error instanceof TypeError;
					}
					if (!invalidPseudoRejected) {
						throw new Error("getComputedStyle accepted invalid pseudo: " + invalidPseudo);
					}
				}
				let wrongTargetRejected = false;
				try {
					getComputedStyle(document);
				} catch (error) {
					wrongTargetRejected = error instanceof TypeError;
				}
				if (!wrongTargetRejected) throw new Error("getComputedStyle accepted a non-Element");
				globalThis.__heldComputedStyle = computed;
				globalThis.__heldPseudoStyle = pseudo;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run computed-style script: %v", err)
		}
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("computed-style realm is unavailable")
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with held computed style: %v", err)
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/computed-style-later-task.js",
		Source: `
			(() => {
				const target = document.getElementById("target");
				target.style["background-color"] = "#040506";
				if (__heldComputedStyle["background-color"] !== "rgb(4, 5, 6)" ||
					__heldComputedStyle[0] !== __heldComputedStyle.item(0)) {
					throw new Error("held computed declaration is not live across Page tasks");
				}
				target.remove();
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript later computed-style task: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run later computed-style task: %v", err)
		}
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with held detached computed style: %v", err)
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/computed-style-detached.js",
		Source: `
			if (__heldComputedStyle.length !== 0 || __heldComputedStyle.cssText !== "" ||
				__heldComputedStyle.getPropertyValue("background-color") !== "" ||
				__heldPseudoStyle.length !== 0 || __heldPseudoStyle.content !== "") {
				throw new Error("held computed declaration lost its detached-node anchor");
			}
			globalThis.__heldComputedStyle = undefined;
			globalThis.__heldPseudoStyle = undefined;
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript detached computed-style task: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run detached computed-style task: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after computed-style release: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("computed-style teardown ownership = %#v", ledger)
	}
}

func TestStrandLiveDOMFacadesReflectionIterationAndLifetime(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(
		ctx,
		"https://gossamer.test/live-facades",
		staticParityDocumentLoader{document: `<!doctype html><html><body><main id="mount"><span id="first" name="named-first" class="a b" data-user-id="7"></span>gap</main></body></html>`},
	)
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no live document realm")
	}
	documentStore := page.Document().Store()

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/live-facades/assertions.js",
		Source: `
			(() => {
				const mount = document.getElementById("mount");
				const first = document.getElementById("first");
				const nodes = mount.childNodes;
				const elements = mount.children;
				if (nodes !== mount.childNodes || elements !== mount.children ||
					!(nodes instanceof NodeList) || Object.getPrototypeOf(nodes) !== NodeList.prototype ||
					!(elements instanceof HTMLCollection) ||
					Object.getPrototypeOf(elements) !== HTMLCollection.prototype) {
					throw new Error("live child facades are not SameObject interface instances");
				}
				if (nodes.length !== 2 || elements.length !== 1 ||
					nodes.item(0) !== first || nodes[0] !== first || nodes.item(99) !== null ||
					elements.item(0) !== first || elements.namedItem("first") !== first ||
					elements.namedItem("named-first") !== first || elements.first !== first ||
					elements.namedItem("missing") !== null) {
					throw new Error("indexed or named collection lookup is incorrect");
				}
				if (Object.keys(nodes).join(",") !== "0,1" ||
					[...nodes].map(node => node.nodeName).join(",") !== "SPAN,#text" ||
					[...nodes.keys()].join(",") !== "0,1" ||
					[...nodes.entries()].map(([index, node]) => index + ":" + node.nodeName).join(",") !== "0:SPAN,1:#text") {
					throw new Error("NodeList indexed properties or iterators are incorrect");
				}
				const visited = [];
				nodes.forEach((node, index, owner) => visited.push(index + ":" + node.nodeName + ":" + (owner === nodes)));
				if (visited.join(",") !== "0:SPAN:true,1:#text:true") {
					throw new Error("NodeList forEach is incorrect");
				}

				const liveIterator = nodes.values();
				if (liveIterator[Symbol.iterator]() !== liveIterator || liveIterator.next().value !== first) {
					throw new Error("DOM iterator identity is incorrect");
				}
				const last = document.createElement("strong");
				last.id = "last";
				last.setAttribute("name", "named-last");
				mount.appendChild(last);
				if (nodes.length !== 3 || elements.length !== 2 || nodes[2] !== last ||
					elements[1] !== last || elements.last !== last || elements["named-last"] !== last ||
					liveIterator.next().value.nodeType !== 3 || liveIterator.next().value !== last ||
					!liveIterator.next().done) {
					throw new Error("child collections or an existing iterator did not stay live");
				}
				last.remove();
				if (nodes.length !== 2 || elements.length !== 1 || nodes[2] !== undefined || elements.last !== undefined) {
					throw new Error("live child collections did not observe removal");
				}

				if (first.classList !== first.classList || !(first.classList instanceof DOMTokenList) ||
					first.classList.length !== 2 || first.classList[0] !== "a" ||
					[...first.classList].join(" ") !== "a b" || first.classList.toString() !== "a b") {
					throw new Error("classList identity, indices, or iteration is incorrect");
				}
				const classList = first.classList;
				first.setAttribute("class", "x y");
				if (classList.value !== "x y" || !classList.contains("x")) {
					throw new Error("classList did not observe attribute mutation");
				}
				classList.add("z", "x");
				classList.remove("y");
				if (!classList.toggle("enabled") || classList.toggle("enabled") ||
					!classList.toggle("forced", true) || classList.toggle("forced", false) ||
					!classList.replace("x", "primary") || classList.replace("missing", "nope") ||
					first.getAttribute("class") !== "primary z") {
					throw new Error("classList mutation did not reflect to the class attribute");
				}
				classList.value = "raw  tokens";
				if (first.className !== "raw  tokens" || classList.value !== "raw  tokens" ||
					classList.toString() !== "raw  tokens" || [...classList].join(",") !== "raw,tokens") {
					throw new Error("classList.value did not preserve reflected attribute semantics");
				}

				const initialNames = first.getAttributeNames();
				if (initialNames.join(",") !== "id,name,class,data-user-id") {
					throw new Error("attribute names lost insertion order: " + initialNames.join(","));
				}
				const dataset = first.dataset;
				if (dataset !== first.dataset || !(dataset instanceof DOMStringMap) || dataset.userId !== "7") {
					throw new Error("dataset identity or initial reflection is incorrect");
				}
				dataset.buildNumber = 9;
				first.setAttribute("data-live-state", "ready");
				if (first.getAttribute("data-build-number") !== "9" || dataset.liveState !== "ready" ||
					Object.keys(dataset).join(",") !== "userId,buildNumber,liveState") {
					throw new Error("dataset writes, liveness, or enumeration are incorrect");
				}
				delete dataset.userId;
				if (first.hasAttribute("data-user-id") || dataset.userId !== undefined ||
					first.getAttributeNames().join(",") !== "id,name,class,data-build-number,data-live-state") {
					throw new Error("dataset deletion or attribute-name enumeration is incorrect");
				}
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript assertions: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run facade assertions: %v", err)
		}
	}

	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage before facade lifetime baseline: %v", err)
	}
	baselineLiveNodes := documentStore.LiveLen()
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/live-facades/hold-collection.js",
		Source: `
			globalThis.__heldCollection = (() => {
				const parent = document.createElement("section");
				parent.appendChild(document.createElement("i"));
				return parent.childNodes;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript held collection: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run held collection script: %v", err)
		}
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with held collection: %v", err)
	}
	if got := documentStore.LiveLen(); got != baselineLiveNodes+2 {
		t.Fatalf("held NodeList native subtree live nodes = %d, want %d", got, baselineLiveNodes+2)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/live-facades/release-collection.js",
		Source: `
			(() => {
				if (!(__heldCollection instanceof NodeList) || __heldCollection.length !== 1 ||
					__heldCollection[0].tagName !== "I") {
					throw new Error("held NodeList lost its detached native subtree after GC");
				}
				globalThis.__heldCollection = undefined;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript release collection: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run release collection script: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after collection release: %v", err)
	}
	if got := documentStore.LiveLen(); got != baselineLiveNodes {
		t.Fatalf("live nodes after NodeList release = %d, want baseline %d", got, baselineLiveNodes)
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/live-facades/hold-token-list.js",
		Source: `
			globalThis.__heldTokenList = (() => {
				const element = document.createElement("aside");
				element.className = "held alive";
				return element.classList;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript held token list: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run held token list script: %v", err)
		}
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with held token list: %v", err)
	}
	if got := documentStore.LiveLen(); got != baselineLiveNodes+1 {
		t.Fatalf("held DOMTokenList native element live nodes = %d, want %d", got, baselineLiveNodes+1)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/live-facades/release-token-list.js",
		Source: `
			(() => {
				if (!(__heldTokenList instanceof DOMTokenList) || __heldTokenList.value !== "held alive") {
					throw new Error("held classList lost its detached element after GC");
				}
				__heldTokenList.add("after-gc");
				if (__heldTokenList.value !== "held alive after-gc") {
					throw new Error("held classList could not mutate after GC");
				}
				globalThis.__heldTokenList = undefined;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript release token list: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run release token list script: %v", err)
		}
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after token list release: %v", err)
	}
	if got := documentStore.LiveLen(); got != baselineLiveNodes {
		t.Fatalf("live nodes after DOMTokenList release = %d, want baseline %d", got, baselineLiveNodes)
	}

	if err := page.Close(); err != nil {
		t.Fatalf("Close facade page: %v", err)
	}
	if stats := browserRuntime.Ledger().Stats(); stats.LiveObjects != 0 || stats.PersistentObjects != 0 {
		t.Fatalf("facade teardown ownership = %#v", stats)
	}
}

func TestStrandAtomicConvenienceMutationsAndDOMExceptions(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/dom-mutations", staticParityDocumentLoader{
		document: `<!doctype html><html><body><main id="root"><p id="first">A</p><p id="second">B</p></main></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no live document realm")
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/dom-mutations/assert.js",
		Source: `
			(() => {
				const root = document.getElementById("root");
				const first = document.getElementById("first");
				const second = document.getElementById("second");
				const strong = document.createElement("strong");
				strong.textContent = "S";
				root.prepend("zero", strong);
				first.before("before");
				first.after("after");
				second.replaceWith(first, "tail");
				if (root.textContent !== "zeroSbeforeafterAtail" ||
					root.querySelectorAll("p").length !== 1 ||
					second.parentNode !== null || first.parentNode !== root) {
					throw new Error("convenience mutation order or identity failed: " + root.textContent);
				}

				const before = root.innerHTML;
				const invalid = document.createElement("section");
				let failures = 0;
				try { document.append(invalid); } catch (error) {
					if (!(error instanceof DOMException) || error.name !== "HierarchyRequestError" ||
						error.code !== DOMException.HIERARCHY_REQUEST_ERR ||
						Object.prototype.toString.call(error) !== "[object DOMException]") throw error;
					failures++;
				}
				if (invalid.parentNode !== null || root.innerHTML !== before) {
					throw new Error("failed hierarchy mutation changed the tree");
				}
				try { root.removeChild(document.body); } catch (error) {
					if (!(error instanceof DOMException) || error.name !== "NotFoundError") throw error;
					failures++;
				}
				try { document.createElement("bad name"); } catch (error) {
					if (!(error instanceof DOMException) || error.name !== "InvalidCharacterError") throw error;
					failures++;
				}
				try { root.querySelector("["); } catch (error) {
					if (!(error instanceof DOMException) || error.name !== "SyntaxError") throw error;
					failures++;
				}
				if (failures !== 4) throw new Error("missing typed DOM failures: " + failures);

				root.replaceChildren("done", strong);
				if (root.textContent !== "doneS" || strong.parentNode !== root) {
					throw new Error("replaceChildren failed");
				}
				strong.remove();
				if (root.textContent !== "done" || strong.parentNode !== null) {
					throw new Error("remove failed");
				}
				globalThis.__heldMutationNode = strong;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run DOM mutation assertions: %v", err)
		}
	}
	if !strandFrameContainsText(page.Frame(), "done") {
		t.Fatal("convenience mutation did not reach paint")
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with held detached node: %v", err)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL:    "https://gossamer.test/dom-mutations/release.js",
		Source: `globalThis.__heldMutationNode = undefined;`,
	})
	if err != nil {
		t.Fatalf("QueueScript release: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("release held node: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after release: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("DOM mutations teardown ownership = %#v", ledger)
	}
}

func TestStrandCoordinatedFormStateAndLiveControlCollections(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/forms", staticParityDocumentLoader{
		document: `<!doctype html><html><body>
			<form id="account">
				<input id="first" name="choice" type="radio" checked>
				<input id="second" name="choice" type="radio">
				<textarea id="notes" name="notes">default notes</textarea>
				<select id="kind" name="kind">
					<option id="one" value="one">One</option>
					<option id="two" value="two" selected>Two</option>
				</select>
				<button id="save" name="save">Save</button>
			</form>
			<input id="external" name="external" form="account" value="outside">
		</body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no live form realm")
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/forms/assert.js",
		Source: `
			(() => {
				const form = document.getElementById("account");
				const first = document.getElementById("first");
				const second = document.getElementById("second");
				const notes = document.getElementById("notes");
				const select = document.getElementById("kind");
				const one = document.getElementById("one");
				const two = document.getElementById("two");
				const external = document.getElementById("external");
				const elements = form.elements;
				const options = select.options;

				if (!(elements instanceof HTMLCollection) || form.elements !== elements ||
					elements.length !== 6 || elements.namedItem("notes") !== notes ||
					elements.external !== external || elements[3] !== select ||
					!(options instanceof HTMLCollection) || select.options !== options ||
					options.length !== 2 || options[1] !== two || options.namedItem("one") !== one) {
					throw new Error("live form collection shape or canonical identity failed");
				}
				if (first.form !== form || notes.form !== form || select.form !== form ||
					external.form !== form || document.createElement("input").form !== null) {
					throw new Error("form owner association failed");
				}
				if (!first.checked || second.checked || notes.value !== "default notes" ||
					select.value !== "two" || select.selectedIndex !== 1 || one.selected || !two.selected ||
					!two.defaultSelected) {
					throw new Error("initial control state failed");
				}

				second.checked = true;
				if (first.checked || !second.checked) throw new Error("radio coordination failed");
				notes.value = "user notes";
				select.value = "one";
				if (select.selectedIndex !== 0 || !one.selected || two.selected ||
					select.value !== "one" || !two.defaultSelected) {
					throw new Error("select current/default state split failed");
				}
				one.selected = false;
				if (select.selectedIndex !== -1 || select.value !== "") {
					throw new Error("explicit empty selection failed");
				}
				const three = document.createElement("option");
				three.id = "three";
				three.value = "three";
				three.textContent = "Three";
				select.append(three);
				if (options.length !== 3 || options[2] !== three || options.three !== three) {
					throw new Error("select.options is not live");
				}

				form.reset();
				if (!first.checked || second.checked || notes.value !== "default notes" ||
					select.value !== "two" || select.selectedIndex !== 1 || !two.selected) {
					throw new Error("form.reset did not restore markup defaults");
				}

				form.remove();
				if (elements.length !== 5 || elements[2] !== notes || options.length !== 3) {
					throw new Error("detached live form collections lost their owner subtree");
				}
				globalThis.__heldFormElements = elements;
				globalThis.__heldFormOptions = options;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run form assertions: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with live form collections: %v", err)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/forms/release.js",
		Source: `
			if (__heldFormElements.namedItem("notes").value !== "default notes" ||
				__heldFormOptions[1].value !== "two") {
				throw new Error("collection-only reachability lost native form state");
			}
			globalThis.__heldFormElements = undefined;
			globalThis.__heldFormOptions = undefined;
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript release: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("release live form collections: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after collection release: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("form collections teardown ownership = %#v", ledger)
	}
}

func TestStrandTextSelectionBeforeInputEditingAndComposition(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/editing", staticParityDocumentLoader{
		document: `<!doctype html><html><body><input id="editor" value="A😀BC"><textarea id="area">line</textarea></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/editing/setup.js",
		Source: `
			(() => {
				const editor = document.getElementById("editor");
				const area = document.getElementById("area");
				for (const name of ["selectionStart", "selectionEnd", "selectionDirection"]) {
					const descriptor = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, name);
					if (!descriptor || typeof descriptor.get !== "function" || typeof descriptor.set !== "function") {
						throw new Error(name + " descriptor is incomplete");
					}
				}
				editor.setSelectionRange(1, 3, "backward");
				if (editor.selectionStart !== 1 || editor.selectionEnd !== 3 ||
					editor.selectionDirection !== "backward") {
					throw new Error("UTF-16 selection range failed");
				}
				area.select();
				if (area.selectionStart !== 0 || area.selectionEnd !== 4) {
					throw new Error("textarea.select() failed");
				}
				globalThis.__editLog = [];
				editor.addEventListener("beforeinput", event => {
					if (!(event instanceof InputEvent) || !event.isTrusted) {
						throw new Error("beforeinput interface failed");
					}
					__editLog.push("before:" + event.inputType + ":" + event.data + ":" + event.isComposing + ":" + editor.value + ":" + editor.selectionStart + "-" + editor.selectionEnd);
					if (event.data === "NO") event.preventDefault();
				});
				editor.addEventListener("input", event => {
					if (!(event instanceof InputEvent) || event.cancelable) {
						throw new Error("input interface failed");
					}
					__editLog.push("input:" + event.inputType + ":" + event.data + ":" + event.isComposing + ":" + editor.value + ":" + editor.selectionStart + "-" + editor.selectionEnd);
				});
				for (const type of ["compositionstart", "compositionupdate", "compositionend"]) {
					editor.addEventListener(type, event => {
						if (!(event instanceof CompositionEvent) || !(event instanceof Event) || !event.isTrusted) {
							throw new Error(type + " interface failed");
						}
						__editLog.push(type + ":" + event.data);
					});
				}
				const synthetic = new CompositionEvent("compositionupdate", {data:"synthetic"});
				if (synthetic.data !== "synthetic" || synthetic.isTrusted) {
					throw new Error("CompositionEvent constructor failed");
				}
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript setup: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run editing setup: %v", err)
	}
	editorID, found := page.Document().ElementByID("editor")
	if !found {
		t.Fatal("editor input is missing")
	}
	target := browser.NodeHandle{Document: page.DocumentGeneration(), Node: editorID}
	events := []browser.InputEvent{
		{Type: browser.InputCompositionStart, Target: target, Data: "候"},
		{Type: browser.InputBeforeInput, Target: target, Data: "Z", InputType: "insertText", IsComposing: true},
		{Type: browser.InputBeforeInput, Target: target, Data: "NO", InputType: "insertText", IsComposing: true},
		{Type: browser.InputBeforeInput, Target: target, InputType: "deleteContentBackward", IsComposing: true},
		{Type: browser.InputCompositionUpdate, Target: target, Data: "候補"},
		{Type: browser.InputBeforeInput, Target: target, Data: "候", InputType: "insertCompositionText", IsComposing: true},
		{Type: browser.InputCompositionEnd, Target: target, Data: "候"},
	}
	for _, event := range events {
		if _, err := page.QueueInputEvent(event); err != nil {
			t.Fatalf("QueueInputEvent(%s): %v", event.Type, err)
		}
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("run editing input: %v", err)
		}
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/editing/assert.js",
		Source: `
			const editor = document.getElementById("editor");
			if (editor.value !== "A候BC" || editor.selectionStart !== 2 || editor.selectionEnd !== 2) {
				throw new Error("native editing result: " + editor.value + " @ " + editor.selectionStart);
			}
			const expected = [
				"compositionstart:候",
				"before:insertText:Z:true:A😀BC:1-3",
				"input:insertText:Z:true:AZBC:2-2",
				"before:insertText:NO:true:AZBC:2-2",
				"before:deleteContentBackward::true:AZBC:2-2",
				"input:deleteContentBackward::true:ABC:1-1",
				"compositionupdate:候補",
				"before:insertCompositionText:候:true:ABC:1-1",
				"input:insertCompositionText:候:true:A候BC:2-2",
				"compositionend:候",
			];
			if (__editLog.join("|") !== expected.join("|")) {
				throw new Error("editing event order: " + __editLog.join("|"));
			}
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript assertions: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run editing assertions: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("editing teardown ownership = %#v", ledger)
	}
}

func TestStrandMutationObserverFiltersRecordsAndOwnsDetachedTargets(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/observer", staticParityDocumentLoader{
		document: `<!doctype html><html><body><div id="root"><span id="old">before</span></div></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no observer realm")
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/observer/mutate.js",
		Source: `
			(() => {
				const root = document.getElementById("root");
				const old = document.getElementById("old");
				globalThis.__observerCallbacks = 0;
				globalThis.__observerRecords = [];
				const observer = new MutationObserver((records, deliveredObserver) => {
					if (deliveredObserver !== observer) throw new Error("observer callback identity failed");
					__observerCallbacks++;
					for (const record of records) {
						if (!(record instanceof MutationRecord) || !(record.addedNodes instanceof NodeList) ||
							!(record.removedNodes instanceof NodeList)) {
							throw new Error("MutationRecord interface failed");
						}
						__observerRecords.push({
							type: record.type,
							target: record.target,
							added: Array.from(record.addedNodes),
							removed: Array.from(record.removedNodes),
							attributeName: record.attributeName,
							oldValue: record.oldValue,
						});
					}
				});
				observer.observe(root, {
					childList: true,
					subtree: true,
					attributes: true,
					attributeOldValue: true,
					attributeFilter: ["data-state"],
					characterData: true,
					characterDataOldValue: true,
				});
				old.setAttribute("ignored", "x");
				old.setAttribute("data-state", "one");
				old.setAttribute("data-state", "two");
				old.firstChild.data = "after";
				const added = document.createElement("b");
				added.id = "added";
				root.append(added);
				old.remove();
				root.append(old);

				const manual = new MutationObserver(() => { throw new Error("takeRecords callback ran"); });
				manual.observe(old, {attributes:true, attributeOldValue:true});
				old.setAttribute("title", "manual");
				const taken = manual.takeRecords();
				if (taken.length !== 1 || taken[0].type !== "attributes" ||
					taken[0].target !== old || taken[0].attributeName !== "title" || taken[0].oldValue !== null) {
					throw new Error("takeRecords did not synchronously drain native records");
				}
				manual.disconnect();
				old.setAttribute("title", "disconnected");
				if (__observerCallbacks !== 0) throw new Error("observer delivered before the checkpoint");

				const detached = document.createElement("aside");
				detached.id = "detached-observed";
				globalThis.__detachedObserver = new MutationObserver(records => {
					globalThis.__detachedDelivery = records[0].target.id;
				});
				__detachedObserver.observe(detached, {attributes:true});
				detached.setAttribute("data-held", "yes");
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript mutations: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run observer mutations: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with observer-only detached target: %v", err)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/observer/assert.js",
		Source: `
			if (__observerCallbacks !== 1) throw new Error("observer callback count: " + __observerCallbacks);
			if (__detachedDelivery !== "detached-observed") throw new Error("detached observer target was not retained");
			const attributes = __observerRecords.filter(record => record.type === "attributes");
			const character = __observerRecords.filter(record => record.type === "characterData");
			const children = __observerRecords.filter(record => record.type === "childList");
			if (attributes.length !== 2 || attributes[0].attributeName !== "data-state" ||
				attributes[0].oldValue !== null || attributes[1].oldValue !== "one") {
				throw new Error("attribute filters or oldValue failed");
			}
			if (character.length !== 1 || character[0].oldValue !== "before" ||
				character[0].target.data !== "after") {
				throw new Error("characterData record failed");
			}
			if (children.length !== 3 || children[0].added[0].id !== "added" ||
				children[1].removed[0].id !== "old" || children[2].added[0] !== document.getElementById("old")) {
				throw new Error("childList records or wrapper identity failed");
			}
			__detachedObserver.disconnect();
			globalThis.__detachedObserver = undefined;
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript assertions: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run observer assertions: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after observer disconnect: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("observer teardown ownership = %#v", ledger)
	}
}

func TestStrandTemplateConstructionRangeAndTraversalObjects(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/construction", staticParityDocumentLoader{
		document: `<!doctype html><html><body><template id="card"><span data-part="inside">one</span></template><div id="range"><i>a</i><b>b</b><u>c</u></div></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no construction realm")
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/construction/assert.js",
		Source: `
			(() => {
				const template = document.getElementById("card");
				const content = template.content;
				if (!(content instanceof DocumentFragment) || template.content !== content ||
					template.childNodes.length !== 0 || content.firstElementChild.localName !== "span" ||
					template.innerHTML !== '<span data-part="inside">one</span>') {
					throw new Error("template content parsing or SameObject identity failed");
				}
				template.innerHTML = "<em>two</em><strong>three</strong>";
				if (content.children.length !== 2 || template.content !== content ||
					template.innerHTML !== "<em>two</em><strong>three</strong>") {
					throw new Error("template innerHTML did not mutate the inert fragment");
				}
				const clonedTemplate = template.cloneNode(true);
				if (clonedTemplate.content === content || clonedTemplate.content.children.length !== 2 ||
					clonedTemplate.content.firstElementChild === content.firstElementChild) {
					throw new Error("deep template cloning aliased source content");
				}

				const textHost = document.createElement("div");
				const text = document.createTextNode("A😀B");
				textHost.append(text, document.createTextNode("C"), document.createTextNode(""));
				const tail = text.splitText(3);
				if (text.data !== "A😀" || tail.data !== "B" || text.nextSibling !== tail) {
					throw new Error("Text.splitText did not use UTF-16 offsets");
				}
				textHost.normalize();
				if (textHost.childNodes.length !== 1 || textHost.firstChild !== text || text.data !== "A😀BC") {
					throw new Error("Node.normalize did not merge adjacent text nodes");
				}

				const imported = document.importNode(template, true);
				if (imported === template || imported.content.children.length !== 2) {
					throw new Error("Document.importNode did not clone template content");
				}
				const adoptionParent = document.createElement("section");
				const adopted = document.createElement("aside");
				adoptionParent.append(adopted);
				if (document.adoptNode(adopted) !== adopted || adopted.parentNode !== null ||
					adoptionParent.childNodes.length !== 0) {
					throw new Error("same-document adoptNode did not detach and preserve identity");
				}

				const rangeRoot = document.getElementById("range");
				const range = document.createRange();
				if (!(range instanceof Range)) throw new Error("Range interface missing");
				range.setStart(rangeRoot, 0);
				range.setEnd(rangeRoot, 2);
				if (range.startContainer !== rangeRoot || range.startOffset !== 0 || range.endOffset !== 2 ||
					range.collapsed || range.commonAncestorContainer !== rangeRoot) {
					throw new Error("Range boundary state failed");
				}
				const rangeClone = range.cloneRange();
				const clonedContents = range.cloneContents();
				if (rangeClone.startContainer !== rangeRoot || clonedContents.children.length !== 2 ||
					clonedContents.firstElementChild === rangeRoot.firstElementChild || range.collapsed) {
					throw new Error("Range cloning failed");
				}
				const extractRoot = document.createElement("div");
				extractRoot.innerHTML = "<q>x</q><q>y</q><q>z</q>";
				const extractedY = extractRoot.children[1];
				const extractRange = document.createRange();
				extractRange.setStart(extractRoot, 1);
				extractRange.setEnd(extractRoot, 3);
				const extracted = extractRange.extractContents();
				if (extractRoot.children.length !== 1 || extracted.children.length !== 2 ||
					extracted.firstElementChild !== extractedY || !extractRange.collapsed) {
					throw new Error("Range.extractContents did not move selected children");
				}
				const inserted = document.createElement("mark");
				range.collapse(true);
				range.insertNode(inserted);
				if (rangeRoot.firstElementChild !== inserted) throw new Error("Range.insertNode failed");

				const traversalRoot = document.createElement("div");
				traversalRoot.innerHTML = '<section id="one"><span id="nested"></span></section><section id="skip"><b id="kept"></b></section>';
				const filter = node => node.id === "skip" ? NodeFilter.FILTER_SKIP : NodeFilter.FILTER_ACCEPT;
				const walker = document.createTreeWalker(traversalRoot, NodeFilter.SHOW_ELEMENT, filter);
				if (!(walker instanceof TreeWalker) || walker.root !== traversalRoot ||
					walker.currentNode !== traversalRoot || walker.whatToShow !== NodeFilter.SHOW_ELEMENT ||
					walker.filter !== filter) {
					throw new Error("TreeWalker interface state failed");
				}
				const walked = [];
				for (let node = walker.nextNode(); node; node = walker.nextNode()) walked.push(node.id);
				if (walked.join(",") !== "one,nested,kept") throw new Error("TreeWalker order: " + walked);
				walker.currentNode = traversalRoot.firstElementChild;
				if (walker.firstChild().id !== "nested" || walker.parentNode().id !== "one" ||
					walker.nextSibling().id !== "kept") {
					throw new Error("TreeWalker relation methods failed");
				}
				const iterator = document.createNodeIterator(traversalRoot, NodeFilter.SHOW_ELEMENT);
				if (!(iterator instanceof NodeIterator) || iterator.referenceNode !== traversalRoot ||
					!iterator.pointerBeforeReferenceNode || iterator.nextNode() !== traversalRoot ||
					iterator.pointerBeforeReferenceNode || iterator.nextNode().id !== "one") {
					throw new Error("NodeIterator cursor semantics failed");
				}
				iterator.detach();

				globalThis.__constructionContent = content;
				globalThis.__constructionRange = rangeClone;
				globalThis.__constructionWalker = document.createTreeWalker(traversalRoot, NodeFilter.SHOW_ELEMENT);
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript assertions: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run construction assertions: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with facade-only roots: %v", err)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/construction/gc.js",
		Source: `
			if (__constructionContent.firstElementChild.localName !== "em" ||
				__constructionRange.startContainer.id !== "range" ||
				__constructionWalker.root.children.length !== 2) {
				throw new Error("construction facade lost its native root across GC");
			}
			globalThis.__constructionContent = undefined;
			globalThis.__constructionRange = undefined;
			globalThis.__constructionWalker = undefined;
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript GC assertion: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run construction GC assertion: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after construction release: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("construction teardown ownership = %#v", ledger)
	}
}

func TestStrandFormSubmissionNavigatesCachesAndEvictsOldRealm(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/form-start", staticParityDocumentLoader{
		document: `<!doctype html><html><body>
			<form id="search" action="/results">
				<input id="query" name="q" required>
				<input name="tag" value="memory">
				<input name="tag" value="regions">
				<button id="go" name="commit" value="yes">Go</button>
			</form>
			<form id="novalidate-search" novalidate>
				<input id="novalidate-query" required>
			</form>
		</body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	oldRealm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no live form submission realm")
	}
	page.SetFormNavigationLoader(staticParityDocumentLoader{
		document: `<!doctype html><html><body><p>submitted result</p></body></html>`,
	})
	initialNavigation := page.Navigation().ID

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/form-start/form-api.js",
		Source: `
			(() => {
				const form = document.getElementById("search");
				const query = document.getElementById("query");
				const button = document.getElementById("go");
				const data = new FormData(form, button);
				if (!(data instanceof FormData) || Object.prototype.toString.call(data) !== "[object FormData]" ||
					data.get("q") !== "" || data.getAll("tag").join(",") !== "memory,regions" ||
					data.get("commit") !== "yes" || !data.has("tag") ||
					JSON.stringify([...data]) !== JSON.stringify([["q", ""], ["tag", "memory"], ["tag", "regions"], ["commit", "yes"]])) {
					throw new Error("FormData did not snapshot successful controls");
				}
				data.append("tag", "queues");
				data.set("q", "gossamer");
				data.delete("commit");
				const visited = [];
				data.forEach((value, name, owner) => {
					if (owner !== data) throw new Error("FormData forEach owner mismatch");
					visited.push(name + "=" + value);
				});
				if (data.get("q") !== "gossamer" || data.has("commit") ||
					data.getAll("tag").join(",") !== "memory,regions,queues" || visited.length !== 4 ||
					[...data.keys()].join(",") !== "q,tag,tag,tag" ||
					[...data.values()].join(",") !== "gossamer,memory,regions,queues") {
					throw new Error("FormData mutation or iteration failed");
				}

				let invalid = 0;
				query.addEventListener("invalid", event => {
					if (event.bubbles || !event.cancelable || event.target !== query) {
						throw new Error("invalid event shape failed");
					}
					invalid++;
				});
				if (query.matches(":user-valid") || query.matches(":user-invalid")) {
					throw new Error("untouched required input matched a user-validity pseudo");
				}
				if (form.checkValidity() || invalid !== 1) throw new Error("checkValidity accepted required input");
				if (query.matches(":user-invalid")) throw new Error("checkValidity changed user validity");
				form.requestSubmit(button);
				if (invalid !== 2) throw new Error("requestSubmit skipped invalid dispatch");
				if (!query.matches(":user-invalid") || query.matches(":user-valid")) {
					throw new Error("requestSubmit did not expose :user-invalid");
				}
				form.reset();
				if (query.matches(":user-valid") || query.matches(":user-invalid")) {
					throw new Error("form reset did not clear user validity");
				}

				const novalidateForm = document.getElementById("novalidate-search");
				const novalidateQuery = document.getElementById("novalidate-query");
				novalidateForm.addEventListener("submit", event => event.preventDefault());
				novalidateForm.requestSubmit();
				if (!novalidateQuery.matches(":user-invalid")) {
					throw new Error("novalidate requestSubmit did not set user validity");
				}

				query.value = "gossamer";
				if (query.matches(":user-valid") || query.matches(":user-invalid")) {
					throw new Error("programmatic value setter changed user validity");
				}
				globalThis.__gossamerFormSubmitted = 0;
				globalThis.__gossamerFormCanceled = 0;
				globalThis.__gossamerFormDefaultStates = [];
				form.addEventListener("submit", event => {
					__gossamerFormSubmitted++;
					__gossamerFormDefaultStates.push(event.defaultPrevented);
				});
				form.addEventListener("submit", event => {
					if (!event.bubbles || !event.cancelable || event.submitter !== button) {
						throw new Error("submit event shape failed");
					}
					__gossamerFormCanceled++;
					event.preventDefault();
				}, {once: true});
				form.requestSubmit(button);
				if (__gossamerFormSubmitted !== 1) throw new Error("cancelable submit event did not run");
				if (!query.matches(":user-valid") || query.matches(":user-invalid")) {
					throw new Error("successful requestSubmit did not expose :user-valid");
				}
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript form API: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run form API assertions: %v", err)
	}
	if page.Navigation().ID != initialNavigation {
		t.Fatal("invalid or canceled Strand requestSubmit navigated")
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("drain canceled submission paint: %v", err)
		}
	}

	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/form-start/submit.js",
		Source: `
			const form = document.getElementById("search");
			form.requestSubmit(document.getElementById("go"));
			if (__gossamerFormSubmitted !== 2 || __gossamerFormCanceled !== 1 || __gossamerFormDefaultStates[1]) throw new Error("successful submit event did not run");
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript submit: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run successful requestSubmit: %v", err)
	}
	navigation := page.Navigation().ID
	if navigation == initialNavigation {
		t.Fatal("successful Strand requestSubmit did not schedule navigation")
	}
	if err := page.WaitNavigation(ctx, navigation); err != nil {
		t.Fatalf("WaitNavigation: %v", err)
	}
	if got := page.URL().String(); got != "https://gossamer.test/results?q=gossamer&tag=memory&tag=regions&commit=yes" {
		t.Fatalf("form navigation URL = %q", got)
	}
	if !strandFrameContainsText(page.Frame(), "submitted result") {
		t.Fatal("form navigation response did not reach paint")
	}
	if oldRealm.Profile().Closed {
		t.Fatal("eligible form source Realm was closed instead of retained in back-forward cache")
	}
	if err := page.EvictBackForwardCache(); err != nil {
		t.Fatalf("EvictBackForwardCache: %v", err)
	}
	if !oldRealm.Profile().Closed {
		t.Fatal("evicted old Realm remained open after EvictBackForwardCache")
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("form submission teardown ownership = %#v", ledger)
	}
}

func TestStrandReactDOMCompatibilityGate(t *testing.T) {
	t.Parallel()

	reactBundle, err := os.ReadFile("../v8engine/testdata/react-19.2.7.production.js")
	if err != nil {
		t.Fatalf("read React fixture: %v", err)
	}
	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/react-dom-gate", staticParityDocumentLoader{
		document: `<!doctype html><html><body><main id="root"></main></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no React DOM gate realm")
	}
	initialLiveNodes := page.Document().Store().LiveLen()
	runOne := func(label string) {
		t.Helper()
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
	}
	queueScript := func(label, source string) {
		t.Helper()
		if _, err := page.QueueScript(browser.ScriptSource{
			URL:    "https://gossamer.test/react-dom-gate/" + label + ".js",
			Source: source,
		}); err != nil {
			t.Fatalf("queue %s: %v", label, err)
		}
		runOne(label)
	}
	drain := func(label string) {
		t.Helper()
		for attempt := 0; attempt < 64 && page.Realm.Tasks.Len() != 0; attempt++ {
			runOne(label)
		}
		if page.Realm.Tasks.Len() != 0 {
			t.Fatalf("%s: task queue did not drain", label)
		}
	}

	queueScript("react", string(reactBundle))
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after React load: %v", err)
	}
	frameworkBaselineLiveNodes := page.Document().Store().LiveLen()
	if frameworkBaselineLiveNodes > initialLiveNodes+1 {
		t.Fatalf("React bundle retained %d probe nodes, want at most one", frameworkBaselineLiveNodes-initialLiveNodes)
	}

	queueScript("mount", `
		(() => {
			const h = React.createElement;
			const rootElement = document.getElementById("root");
			globalThis.__reactGateRecords = [];
			globalThis.__reactGateObserver = new MutationObserver(records => {
				for (const record of records) __reactGateRecords.push(record.type + ":" + record.target.nodeName);
			});
			__reactGateObserver.observe(rootElement, {
				childList: true,
				subtree: true,
				attributes: true,
				characterData: true,
			});
			function App() {
				const [model, setModel] = React.useState({
					name: "Ada",
					notes: "hello",
					enabled: false,
					choice: "alpha",
					pick: "one",
					order: ["a", "b", "c"],
					tick: 0,
				});
				globalThis.__reactGateUpdate = update => ReactDOM.flushSync(() => {
					setModel(current => typeof update === "function" ? update(current) : update);
				});
				return h("form", {id: "gate-form"},
					h("input", {
						id: "gate-name", name: "name", value: model.name,
						onInput: event => __reactGateUpdate(current => ({...current, name: event.currentTarget.value})),
					}),
					h("textarea", {
						id: "gate-notes", name: "notes", value: model.notes,
						onInput: event => __reactGateUpdate(current => ({...current, notes: event.currentTarget.value})),
					}),
					h("input", {
						id: "gate-enabled", name: "enabled", type: "checkbox", checked: model.enabled,
						onChange: event => __reactGateUpdate(current => ({...current, enabled: event.currentTarget.checked})),
					}),
					h("input", {
						id: "gate-alpha", name: "choice", type: "radio", value: "alpha",
						checked: model.choice === "alpha",
						onChange: event => event.currentTarget.checked && __reactGateUpdate(current => ({...current, choice: "alpha"})),
					}),
					h("input", {
						id: "gate-beta", name: "choice", type: "radio", value: "beta",
						checked: model.choice === "beta",
						onChange: event => event.currentTarget.checked && __reactGateUpdate(current => ({...current, choice: "beta"})),
					}),
					h("select", {
						id: "gate-pick", name: "pick", value: model.pick,
						onChange: event => __reactGateUpdate(current => ({...current, pick: event.currentTarget.value})),
					},
						h("option", {value: "one"}, "One"),
						h("option", {value: "two"}, "Two")),
					h("output", {id: "gate-state"},
						[model.name, model.notes, model.enabled, model.choice, model.pick].join("|")),
					h("ul", {id: "gate-list"}, model.order.map(key =>
						h("li", {id: "gate-item-" + key, key}, key))),
					h("span", {id: "gate-ephemeral", key: "tick-" + model.tick}, String(model.tick))
				);
			}
			globalThis.__reactGateErrors = [];
			globalThis.__reactGateRoot = ReactDOM.createRoot(rootElement, {
				onUncaughtError: error => __reactGateErrors.push(error && error.message ? error.name + ": " + error.message : String(error)),
				onRecoverableError: error => __reactGateErrors.push(error && error.message ? error.name + ": " + error.message : String(error)),
			});
			ReactDOM.flushSync(() => __reactGateRoot.render(h(App)));
			if (__reactGateErrors.length || document.getElementById("gate-state").textContent !== "Ada|hello|false|alpha|one" ||
				document.getElementById("gate-form").elements.length !== 6) {
				throw new Error("initial React DOM compatibility render failed: " + __reactGateErrors.join(";"));
			}
			globalThis.__reactGateA = document.getElementById("gate-item-a");
			globalThis.__reactGateB = document.getElementById("gate-item-b");
			globalThis.__reactGateC = document.getElementById("gate-item-c");
		})();
	`)
	drain("initial React compatibility render")

	queueScript("selection", `
		document.getElementById("gate-name").setSelectionRange(3, 3);
		document.getElementById("gate-notes").setSelectionRange(5, 5);
	`)
	for _, input := range []struct {
		id   string
		data string
	}{
		{id: "gate-name", data: "!"},
		{id: "gate-notes", data: "!"},
	} {
		node, found := page.Document().ElementByID(input.id)
		if !found {
			t.Fatalf("React controlled field %s is missing", input.id)
		}
		if _, err := page.QueueInputEvent(browser.InputEvent{
			Type:      browser.InputInput,
			Target:    browser.NodeHandle{Document: page.DocumentGeneration(), Node: node},
			Data:      input.data,
			InputType: "insertText",
		}); err != nil {
			t.Fatalf("queue React input for %s: %v", input.id, err)
		}
		runOne("dispatch React input " + input.id)
	}

	for _, id := range []string{"gate-enabled", "gate-beta"} {
		node, found := page.Document().ElementByID(id)
		if !found {
			t.Fatalf("React click control %s is missing", id)
		}
		if _, err := page.QueueInputEvent(browser.InputEvent{
			Type:   browser.InputClick,
			Target: browser.NodeHandle{Document: page.DocumentGeneration(), Node: node},
		}); err != nil {
			t.Fatalf("queue React click for %s: %v", id, err)
		}
		runOne("dispatch React click " + id)
	}

	queueScript("select-value", `document.getElementById("gate-pick").value = "two";`)
	selectID, found := page.Document().ElementByID("gate-pick")
	if !found {
		t.Fatal("React controlled select is missing")
	}
	if _, err := page.QueueInputEvent(browser.InputEvent{
		Type:   browser.InputChange,
		Target: browser.NodeHandle{Document: page.DocumentGeneration(), Node: selectID},
	}); err != nil {
		t.Fatalf("queue React select change: %v", err)
	}
	runOne("dispatch React select change")

	queueScript("controlled-assert", `
		if (__reactGateErrors.length ||
			document.getElementById("gate-state").textContent !== "Ada!|hello!|true|beta|two" ||
			document.getElementById("gate-name").value !== "Ada!" ||
			document.getElementById("gate-notes").value !== "hello!" ||
			!document.getElementById("gate-enabled").checked ||
			!document.getElementById("gate-beta").checked ||
			document.getElementById("gate-alpha").checked ||
			document.getElementById("gate-pick").value !== "two") {
			throw new Error("controlled React form state diverged: " + document.getElementById("gate-state").textContent + ":" + __reactGateErrors.join(";"));
		}
		if (__reactGateRecords.length === 0) throw new Error("MutationObserver saw no React commits");
		__reactGateRecords.length = 0;
	`)

	queueScript("keyed-reorder", `
		__reactGateUpdate(current => ({...current, order: ["c", "a", "d"], tick: current.tick + 1}));
		const list = document.getElementById("gate-list");
		if (Array.from(list.children).map(node => node.id).join(",") !== "gate-item-c,gate-item-a,gate-item-d" ||
			document.getElementById("gate-item-c") !== __reactGateC ||
			document.getElementById("gate-item-a") !== __reactGateA ||
			__reactGateB.parentNode !== null || document.getElementById("gate-item-b") !== null) {
			throw new Error("keyed React reconciliation lost native identity");
		}
	`)
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with held detached keyed node: %v", err)
	}
	queueScript("churn", `
		if (__reactGateB.textContent !== "b") throw new Error("held keyed wrapper lost detached native state");
		globalThis.__reactGateB = undefined;
		for (let tick = 2; tick <= 40; tick++) {
			__reactGateUpdate(current => ({
				...current,
				tick,
				order: tick % 2 === 0 ? ["a", "d", "c"] : ["c", "a", "d"],
			}));
		}
		if (document.getElementById("gate-ephemeral").textContent !== "40" || __reactGateErrors.length) {
			throw new Error("React churn failed: " + __reactGateErrors.join(";"));
		}
	`)
	drain("React compatibility churn")
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after React churn: %v", err)
	}

	queueScript("unmount", `
		__reactGateObserver.disconnect();
		globalThis.__reactGateObserver = undefined;
		globalThis.__reactGateRecords = undefined;
		globalThis.__reactGateUpdate = undefined;
		globalThis.__reactGateA = undefined;
		globalThis.__reactGateC = undefined;
		ReactDOM.flushSync(() => __reactGateRoot.unmount());
		globalThis.__reactGateRoot = undefined;
		if (document.getElementById("root").childNodes.length !== 0) {
			throw new Error("React compatibility unmount left native children connected");
		}
	`)
	drain("React compatibility unmount")
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after React compatibility unmount: %v", err)
	}
	if got := page.Document().Store().LiveLen(); got > frameworkBaselineLiveNodes+24 {
		t.Fatalf("React compatibility gate retained detached nodes: got %d, framework baseline %d", got, frameworkBaselineLiveNodes)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close React compatibility page: %v", err)
	}
	if _, live := engine.LatestRealm(); live {
		t.Fatal("React compatibility Realm remained registered after teardown")
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("React compatibility teardown ownership = %#v", ledger)
	}
}

func TestStrandRangeSelectionAndMutationAwareTraversal(t *testing.T) {
	t.Parallel()

	engine := nativeengine.New(nativeengine.Config{})
	defer engine.Close()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer browserRuntime.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/range-selection", staticParityDocumentLoader{
		document: `<!doctype html><html><body><div id="fixture"></div></body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}
	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("Strand engine has no Range/Selection realm")
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/range-selection/assert.js",
		Source: `
			(() => {
				const fixture = document.getElementById("fixture");
				fixture.innerHTML = '<div id="range-root"><p id="left">ab<strong id="strong">cd</strong></p><p id="right"><i id="italic">ef</i>gh</p></div>';
				const rangeRoot = document.getElementById("range-root");
				const left = document.getElementById("left");
				const right = document.getElementById("right");
				const strong = document.getElementById("strong");
				const range = document.createRange();
				range.setStart(left.firstChild, 1);
				range.setEnd(right.lastChild, 1);
				const cloned = range.cloneContents();
				if (cloned.children.length !== 2 || cloned.textContent !== "bcdefg" ||
					cloned.firstElementChild.localName !== "p" ||
					cloned.firstElementChild.children[0].localName !== "strong" ||
					cloned.firstElementChild.children[0] === strong ||
					range.commonAncestorContainer !== rangeRoot) {
					throw new Error("cross-container cloneContents failed");
				}

				const extractRoot = rangeRoot.cloneNode(true);
				fixture.append(extractRoot);
				const movedStrong = extractRoot.children[0].children[0];
				const movedItalic = extractRoot.children[1].children[0];
				const extractRange = document.createRange();
				extractRange.setStart(extractRoot.children[0].firstChild, 1);
				extractRange.setEnd(extractRoot.children[1].lastChild, 1);
				const extracted = extractRange.extractContents();
				if (extracted.textContent !== "bcdefg" ||
					extracted.children[0].children[0] !== movedStrong ||
					extracted.children[1].children[0] !== movedItalic ||
					extractRoot.textContent !== "ah" || !extractRange.collapsed) {
					throw new Error("cross-container extractContents lost structure or identity");
				}

				const insertionHost = document.createElement("div");
				const insertionText = document.createTextNode("A😀B");
				insertionHost.append(insertionText);
				const insertionRange = document.createRange();
				insertionRange.setStart(insertionText, 3);
				insertionRange.collapse(true);
				const mark = document.createElement("mark");
				insertionRange.insertNode(mark);
				if (insertionHost.childNodes.length !== 3 || insertionHost.childNodes[0].data !== "A😀" ||
					insertionHost.childNodes[1] !== mark || insertionHost.childNodes[2].data !== "B") {
					throw new Error("Range.insertNode did not split a UTF-16 text boundary");
				}

				const selection = getSelection();
				if (!(selection instanceof Selection) || selection !== document.getSelection() ||
					selection.rangeCount !== 0 || selection.type !== "None") {
					throw new Error("canonical Selection facade failed");
				}
				const selectionRoot = document.createElement("div");
				selectionRoot.innerHTML = "<span>start</span><b>end</b>";
				const selectionRange = document.createRange();
				selectionRange.setStart(selectionRoot.firstElementChild.firstChild, 1);
				selectionRange.setEnd(selectionRoot.lastElementChild.firstChild, 2);
				selection.addRange(selectionRange);
				if (selection.rangeCount !== 1 || selection.getRangeAt(0) !== selectionRange ||
					selection.anchorNode !== selectionRoot.firstElementChild.firstChild ||
					selection.anchorOffset !== 1 || selection.focusOffset !== 2 ||
					selection.toString() !== "tarten" || selection.type !== "Range") {
					throw new Error("Selection Range projection failed: " + selection.toString());
				}
				let boundsFailure = false;
				try { selection.getRangeAt(1); } catch (error) {
					boundsFailure = error instanceof DOMException && error.name === "IndexSizeError";
				}
				if (!boundsFailure) throw new Error("Selection.getRangeAt bounds were not typed");
				selection.collapse(selectionRoot.firstElementChild.firstChild, 2);
				if (!selection.isCollapsed || selection.type !== "Caret" || selection.anchorOffset !== 2) {
					throw new Error("Selection.collapse failed");
				}
				selection.selectAllChildren(selectionRoot);
				if (selection.toString() !== "startend") throw new Error("Selection.selectAllChildren failed");

				const deleteHost = document.createElement("div");
				const deleteText = document.createTextNode("A😀BC");
				deleteHost.append(deleteText);
				const deleteRange = document.createRange();
				deleteRange.setStart(deleteText, 1);
				deleteRange.setEnd(deleteText, 3);
				selection.removeAllRanges();
				selection.addRange(deleteRange);
				if (selection.toString() !== "😀") throw new Error("Selection UTF-16 text failed");
				selection.deleteFromDocument();
				if (deleteText.data !== "ABC" || !selection.isCollapsed) {
					throw new Error("Selection.deleteFromDocument failed");
				}

				const traversalRoot = document.createElement("div");
				traversalRoot.innerHTML = '<section id="reject"><b id="pruned">pruned</b></section><section id="skip"><i id="lifted">lifted</i></section><p id="keep">keep</p>';
				const filter = {
					acceptNode(node) {
						if (node.id === "reject") return NodeFilter.FILTER_REJECT;
						if (node.id === "skip") return NodeFilter.FILTER_SKIP;
						return NodeFilter.FILTER_ACCEPT;
					}
				};
				const walker = document.createTreeWalker(traversalRoot, NodeFilter.SHOW_ELEMENT, filter);
				if (walker.firstChild().id !== "lifted" || walker.nextSibling().id !== "keep" ||
					document.getElementById("pruned") !== null) {
					throw new Error("TreeWalker reject/skip logical tree failed");
				}
				walker.currentNode = traversalRoot;
				if (walker.nextNode().id !== "lifted") throw new Error("TreeWalker initial order failed");
				const late = document.createElement("aside");
				late.id = "late";
				traversalRoot.append(late);
				if (walker.nextNode().id !== "keep") throw new Error("TreeWalker lost cursor after insertion");
				traversalRoot.querySelector("#keep").remove();
				if (walker.nextNode() !== late) throw new Error("TreeWalker did not adjust a removed cursor");
				const iterator = document.createNodeIterator(traversalRoot, NodeFilter.SHOW_ELEMENT, filter);
				if (iterator.nextNode() !== traversalRoot || iterator.nextNode().id !== "pruned" ||
					iterator.nextNode().id !== "lifted" ||
					iterator.nextNode() !== late || iterator.nextNode() !== null) {
					throw new Error("mutation-aware NodeIterator order failed");
				}
				const textIterator = document.createNodeIterator(traversalRoot, NodeFilter.SHOW_TEXT);
				const firstText = textIterator.nextNode();
				if (!firstText || firstText.nodeType !== 3) {
					throw new Error("NodeIterator incorrectly exposed a filtered root");
				}

				const heldRoot = document.createElement("div");
				heldRoot.textContent = "held";
				const heldRange = document.createRange();
				heldRange.selectNodeContents(heldRoot);
				selection.removeAllRanges();
				selection.addRange(heldRange);
				globalThis.__heldSelection = selection;
			})();
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript assertions: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run range-selection assertions: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage with Selection-only detached root: %v", err)
	}
	_, err = page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/range-selection/gc.js",
		Source: `
			const selection = getSelection();
			if (selection !== __heldSelection || selection.toString() !== "held" ||
				selection.anchorNode.parentNode.textContent !== "held") {
				throw new Error("Selection did not retain its detached Range boundary across GC");
			}
			selection.removeAllRanges();
			globalThis.__heldSelection = undefined;
		`,
	})
	if err != nil {
		t.Fatalf("QueueScript GC assertions: %v", err)
	}
	if err := page.Realm.RunOne(ctx); err != nil {
		t.Fatalf("run range-selection GC assertions: %v", err)
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage after Selection release: %v", err)
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close range-selection page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("range-selection teardown ownership = %#v", ledger)
	}
}
