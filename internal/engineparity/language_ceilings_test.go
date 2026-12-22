package engineparity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/nativeengine"
)

func TestStrandGeneratorsMultiYieldDelegationAndControlFlow(t *testing.T) {
	t.Parallel()
	runStrandCompatScript(t, "generators-multi-yield", `
		// 1. Multi-yield + next(v) round-trip + final return value
		function* calc(start) {
			const a = yield start + 1;
			const b = yield (a * 2);
			return a + b;
		}
		const g1 = calc(10);
		const r1 = g1.next();
		const r2 = g1.next(5);
		const r3 = g1.next(7);
		const r4 = g1.next(99);
		if (r1.value !== 11 || r1.done !== false) throw new Error("r1=" + JSON.stringify(r1));
		if (r2.value !== 10 || r2.done !== false) throw new Error("r2=" + JSON.stringify(r2));
		if (r3.value !== 12 || r3.done !== true) throw new Error("r3=" + JSON.stringify(r3));
		if (r4.value !== undefined || r4.done !== true) throw new Error("r4=" + JSON.stringify(r4));

		// 2. Loops, labeled break/continue, switch with yield in case tests
		function* controlFlow(limit) {
			let i = 0;
			outer: while (i < limit) {
				i++;
				switch (yield ("sw:" + i)) {
					case (yield "caseA"):
						yield "hitA";
						continue outer;
					case "stop":
						break outer;
					default:
						yield "def:" + i;
				}
			}
			for (let j = 0; j < 2; j++) {
				yield "for:" + j;
			}
			return "done";
		}
		const g2 = controlFlow(5);
		const out2 = [];
		out2.push(g2.next().value);          // sw:1
		out2.push(g2.next("matchA").value);  // caseA
		out2.push(g2.next("matchA").value);  // hitA
		out2.push(g2.next().value);          // sw:2
		out2.push(g2.next("stop").value);    // caseA (evaluated before "stop")
		out2.push(g2.next("other").value);   // for:0 (broke outer!)
		out2.push(g2.next().value);          // for:1
		const end2 = g2.next();
		if (out2.join("|") !== "sw:1|caseA|hitA|sw:2|caseA|for:0|for:1" || end2.value !== "done" || !end2.done) {
			throw new Error("controlFlow=" + out2.join("|") + " end=" + JSON.stringify(end2));
		}

		// 3. Multi-yield expressions, short-circuit, method receiver this, lexical this, closures
		function* exprs() {
			const sum = (yield 1) + (yield 2);
			const tpl = `+"`"+`${yield "x"}-${yield "y"}`+"`"+`;
			let skipped = true;
			const sc1 = (yield false) && (skipped = false, yield "bad");
			const sc2 = (yield null) ?? (yield "fallback");
			const box = { base: 100, add(a, b) { return this.base + a + b; } };
			const meth = box.add(yield 3, yield 4);
			const arr = [0, 0];
			arr[yield 1] = yield 42;
			let captured = 1;
			const reader = () => captured + this.tag;
			yield reader;
			captured = 9;
			return { sum, tpl, skipped, sc1, sc2, meth, arr1: arr[1], cap: reader() };
		}
		const g3 = exprs.call({ tag: 10 });
		g3.next();                // yield 1
		g3.next(10);              // yield 2
		g3.next(20);              // yield "x"
		g3.next("A");             // yield "y"
		g3.next("B");             // yield false
		g3.next(false);           // yield null
		g3.next(null);            // yield "fallback"
		g3.next("FB");            // yield 3
		g3.next(5);               // yield 4
		g3.next(6);               // yield 1 (arr index)
		g3.next(1);               // yield 42
		const readerStep = g3.next(77); // yield reader
		const before = readerStep.value();
		const res3 = g3.next().value;
		if (before !== 11 || res3.sum !== 30 || res3.tpl !== "A-B" || !res3.skipped || res3.sc1 !== false || res3.sc2 !== "FB" || res3.meth !== 111 || res3.arr1 !== 77 || res3.cap !== 19) {
			throw new Error("exprs=" + JSON.stringify(res3) + " before=" + before);
		}

		// 4. yield* delegation (arrays, nested generators, return value, throw, return)
		function* inner() {
			try {
				const x = yield "in1";
				yield "in2:" + x;
			} catch (e) {
				yield "caught:" + e;
			} finally {
				yield "inFin";
			}
			return "innerDone";
		}
		function* outer() {
			yield* [1, 2];
			const ret = yield* inner();
			return "outer:" + ret;
		}
		const g4 = outer();
		const seq4 = [
			g4.next().value,         // 1
			g4.next().value,         // 2
			g4.next().value,         // in1
			g4.throw("boom").value,  // caught:boom
			g4.next().value,         // inFin
		];
		const end4 = g4.next();
		if (seq4.join(",") !== "1,2,in1,caught:boom,inFin" || end4.value !== "outer:innerDone" || !end4.done) {
			throw new Error("yield*=" + seq4.join(",") + " end=" + JSON.stringify(end4));
		}

		// yield* forwarding return() into inner finally that yields once more:
		// resuming with .next() finishes inner with "early", which becomes the
		// result of yield* inner(), so outer resumes and returns "outer:early".
		const g4b = outer();
		g4b.next(); g4b.next(); g4b.next(); // paused at "in1"
		const retMid = g4b.return("early");
		const retEnd = g4b.next();
		if (retMid.value !== "inFin" || retMid.done !== false || retEnd.value !== "outer:early" || retEnd.done !== true) {
			throw new Error("yield* return=" + JSON.stringify([retMid, retEnd]));
		}
		// yield* forwarding return() when inner completes immediately ends outer directly:
		function* plainInner() { yield "p1"; yield "p2"; }
		function* plainOuter() { const r = yield* plainInner(); return "after:" + r; }
		const g4c = plainOuter();
		g4c.next();
		const retDirect = g4c.return("stopDirect");
		if (retDirect.value !== "stopDirect" || retDirect.done !== true) {
			throw new Error("yield* direct return=" + JSON.stringify(retDirect));
		}

		// 5. Nested try/catch/finally + return()/throw() + re-entrancy TypeError
		const trace5 = [];
		function* nestedTry() {
			try {
				try {
					yield "step1";
				} finally {
					trace5.push("innerFin");
					yield "fromInnerFin";
				}
			} finally {
				trace5.push("outerFin");
			}
		}
		const g5 = nestedTry();
		const s5a = g5.next();
		const s5b = g5.return("stopNow");
		const s5c = g5.next();
		if (s5a.value !== "step1" || s5b.value !== "fromInnerFin" || s5b.done !== false || s5c.value !== "stopNow" || s5c.done !== true || trace5.join(",") !== "innerFin,outerFin") {
			throw new Error("nestedTry=" + JSON.stringify([s5a, s5b, s5c, trace5]));
		}

		// SuspendedStart return/throw
		const gStart = calc(1);
		const sr = gStart.return(55);
		if (sr.value !== 55 || !sr.done || !gStart.next().done) throw new Error("suspendedStart return failed");

		// Re-entrancy guard
		let reentrantErr = "";
		let gSelf;
		function* reentrant() {
			try { gSelf.next(); } catch (e) { reentrantErr = e.name; }
			yield 1;
		}
		gSelf = reentrant();
		gSelf.next();
		if (reentrantErr !== "TypeError") throw new Error("reentrantErr=" + reentrantErr);

		// 6. Class & object generator methods + for-of iterator closing on break
		let closed = false;
		class NumRange {
			constructor(n) { this.n = n; }
			*values() {
				try {
					for (let i = 0; i < this.n; i++) yield i;
				} finally {
					closed = true;
				}
			}
		}
		const taken = [];
		for (const v of new NumRange(10).values()) {
			taken.push(v);
			if (v === 2) break;
		}
		if (taken.join(",") !== "0,1,2" || !closed) {
			throw new Error("classGen=" + taken.join(",") + " closed=" + closed);
		}
	`)
}

func TestStrandAsyncGeneratorsAndForAwaitOf(t *testing.T) {
	t.Parallel()
	runStrandCompatScript(t, "async-generators", `
		const results = [];

		async function* asyncNums(n) {
			for (let i = 1; i <= n; i++) {
				const v = await Promise.resolve(i * 10);
				yield v;
			}
			return "fin";
		}

		async function* delegator() {
			yield* asyncNums(2);
			yield* [Promise.resolve(30), 40];
		}

		async function* withFinally(flag) {
			try {
				yield await Promise.resolve("a");
				yield await Promise.resolve("b");
				yield await Promise.resolve("c");
			} catch (e) {
				yield "caught:" + e;
			} finally {
				await Promise.resolve();
				flag.closed = true;
			}
		}

		class Stream {
			async *emit() {
				yield Promise.resolve("s1");
				yield await Promise.resolve("s2");
			}
		}

		globalThis.__asyncGenStatus = "pending";
		async function run() {
			if (typeof Symbol.asyncIterator !== "symbol") throw new Error("missing Symbol.asyncIterator");

			// 1. for-await-of over async generator with yield*
			const items = [];
			for await (const x of delegator()) {
				items.push(x);
			}
			if (items.join(",") !== "10,20,30,40") throw new Error("items=" + items.join(","));
			results.push("delegator");

			// 2. for-await-of over sync array of Promises
			const syncAwaited = [];
			for await (const v of [Promise.resolve("p1"), "p2", Promise.resolve("p3")]) {
				syncAwaited.push(v);
			}
			if (syncAwaited.join(",") !== "p1,p2,p3") throw new Error("syncAwaited=" + syncAwaited.join(","));
			results.push("syncPromises");

			// 3. for-await-of break triggers async generator finally (via .return())
			const flag = { closed: false };
			const partial = [];
			for await (const v of withFinally(flag)) {
				partial.push(v);
				if (v === "a") break;
			}
			if (partial.join(",") !== "a" || !flag.closed) {
				throw new Error("breakClose=" + partial.join(",") + " closed=" + flag.closed);
			}
			results.push("breakClose");

			// 4. throw() into async generator caught + finally
			const flag2 = { closed: false };
			const ag = withFinally(flag2);
			const t1 = await ag.next();
			const t2 = await ag.throw("err1");
			const t3 = await ag.next();
			if (t1.value !== "a" || t2.value !== "caught:err1" || !t3.done || !flag2.closed) {
				throw new Error("throw=" + JSON.stringify([t1, t2, t3, flag2]));
			}
			results.push("throw");

			// 5. Concurrent queued next() requests execute strictly in FIFO order
			const qg = asyncNums(3);
			const [q1, q2, q3, q4] = await Promise.all([qg.next(), qg.next(), qg.next(), qg.next()]);
			if (q1.value !== 10 || q2.value !== 20 || q3.value !== 30 || q4.value !== "fin" || !q4.done) {
				throw new Error("queue=" + JSON.stringify([q1, q2, q3, q4]));
			}
			results.push("queue");

			// 6. Class async generator method + for-await inside async function*
			async function* relay() {
				const st = new Stream();
				for await (const s of st.emit()) {
					yield s + "!";
				}
			}
			const relayed = [];
			for await (const r of relay()) relayed.push(r);
			if (relayed.join(",") !== "s1!,s2!") throw new Error("relayed=" + relayed.join(","));
			results.push("classRelay");

			globalThis.__asyncGenStatus = results.join(",");
		}
		run().catch((e) => {
			globalThis.__asyncGenStatus = "ERR:" + (e && e.message ? e.message : String(e));
		});
		setTimeout(() => {
			if (globalThis.__asyncGenStatus !== "delegator,syncPromises,breakClose,throw,queue,classRelay") {
				throw new Error("asyncGenStatus=" + globalThis.__asyncGenStatus);
			}
		}, 0);
	`)
}

func TestStrandAsyncAwaitLiftedCompilerCeilings(t *testing.T) {
	t.Parallel()
	runStrandCompatScript(t, "async-ceilings", `
		const p = (v) => Promise.resolve(v);

		async function earlyReturnForOf(flag) {
			const gen = (function*() {
				try {
					yield 1;
					yield 2;
					yield 3;
				} finally {
					flag.closed = true;
				}
			})();
			for (const x of gen) {
				const doubled = await p(x * 2);
				if (doubled === 4) return doubled;
			}
			return -1;
		}

		async function blockEarlyReturn(early) {
			let out = "init";
			{
				const a = await p("blk");
				if (early) return a + ":early";
				out = a + ":fall";
			}
			return out + ":" + (await p("after"));
		}

		globalThis.__ceilingsStatus = "pending";
		async function run() {
			// 1. await in for-of and for-in iterables
			const vals = [];
			for (const x of await p([10, 20, 30])) {
				vals.push(await p(x + 1));
			}
			const keys = [];
			for (const k in await p({ a: 1, b: 2 })) {
				keys.push(k + ":" + (await p(k.toUpperCase())));
			}
			if (vals.join(",") !== "11,21,31" || keys.join(",") !== "a:A,b:B") {
				throw new Error("forInOf=" + vals.join(",") + " / " + keys.join(","));
			}

			// 2. early return inside async for-of closes iterator
			const flag = { closed: false };
			const er = await earlyReturnForOf(flag);
			if (er !== 4 || !flag.closed) throw new Error("earlyReturnForOf=" + er + " closed=" + flag.closed);

			// 3. await in switch case tests
			let swOut = "";
			switch (await p("beta")) {
				case await p("alpha"):
					swOut = "A";
					break;
				case await p("beta"):
					swOut = await p("B");
					break;
				default:
					swOut = "D";
			}
			if (swOut !== "B") throw new Error("swOut=" + swOut);

			// 4. await in assignment targets, compound/logical assign, update expr
			const target = { count: 5 };
			target[await p("k")] = await p(99);
			(await p(target)).count += await p(10);
			const preInc = ++target[await p("count")];
			let scHit = 0;
			const bump = async (v) => { scHit++; return v; };
			let la1 = "kept";
			la1 ??= await bump("nope");
			let la2 = null;
			la2 ??= await bump("filled");
			let la3 = false;
			la3 &&= await bump("nope2");
			if (target.k !== 99 || target.count !== 16 || preInc !== 16 || la1 !== "kept" || la2 !== "filled" || la3 !== false || scHit !== 1) {
				throw new Error("assign=" + JSON.stringify({ target, preInc, la1, la2, la3, scHit }));
			}

			// 5. await in template literals, computed members, short-circuit, method receiver this
			const tpl = `+"`"+`hello ${await p("world")} #${await p(7)}`+"`"+`;
			const dict = { greet: "yo", mul: 3, calc(x) { return this.mul * x; } };
			const mem = dict[await p("greet")];
			const recvRes = dict.calc(await p(8));
			let scEval = 0;
			const side = async (v) => { scEval++; return v; };
			const s1 = false && (await side("bad"));
			const s2 = true || (await side("bad"));
			const s3 = "ok" ?? (await side("bad"));
			const s4 = null ?? (await side("yes"));
			if (tpl !== "hello world #7" || mem !== "yo" || recvRes !== 24 || s1 !== false || s2 !== true || s3 !== "ok" || s4 !== "yes" || scEval !== 1) {
				throw new Error("exprs=" + JSON.stringify({ tpl, mem, recvRes, s1, s2, s3, s4, scEval }));
			}

			// 6. await inside bare blocks (with & without early return)
			const b1 = await blockEarlyReturn(true);
			const b2 = await blockEarlyReturn(false);
			if (b1 !== "blk:early" || b2 !== "blk:fall:after") {
				throw new Error("blocks=" + b1 + " / " + b2);
			}

			globalThis.__ceilingsStatus = "all-ceilings-ok";
		}
		run().catch((e) => {
			globalThis.__ceilingsStatus = "ERR:" + (e && e.message ? e.message : String(e));
		});
		setTimeout(() => {
			if (globalThis.__ceilingsStatus !== "all-ceilings-ok") {
				throw new Error("ceilingsStatus=" + globalThis.__ceilingsStatus);
			}
		}, 0);
	`)
}

func TestStrandTopLevelAwaitInESModules(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<!doctype html><html><body>
				<div id="out"></div>
				<script>window.__order = [];</script>
				<script type="module" src="/main.js"></script>
			</body></html>`))
		case "/leaf.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(`
				window.__order.push("leaf:start");
				export function helper(v) { return v * 2; }
				export const delayed = await new Promise((resolve) => setTimeout(() => resolve(21), 5));
				export let mutableVal = await Promise.resolve("ready");
				export default helper(delayed);
				window.__order.push("leaf:end");
			`))
		case "/mid.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(`
				import defVal, { delayed, mutableVal, helper } from "./leaf.js";
				window.__order.push("mid:run");
				export const combined = defVal + ":" + delayed + ":" + mutableVal + ":" + helper(3);
			`))
		case "/dynamic.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(`
				export const tag = await Promise.resolve("dyn-ok");
			`))
		case "/failing.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(`
				await Promise.resolve();
				throw new Error("tla-boom");
			`))
		case "/main.js":
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte(`
				import { combined } from "./mid.js";
				window.__order.push("main:start");
				const dyn = await import("./dynamic.js");
				let caught = "";
				try {
					await import("./failing.js");
				} catch (e) {
					caught = e && e.message ? e.message : String(e);
				}
				window.__order.push("main:end");
				document.getElementById("out").textContent = combined + "|" + dyn.tag + "|" + caught + "|" + window.__order.join(">");
			`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	engine := nativeengine.New(nativeengine.Config{})
	defer func() {
		if err := engine.Close(); err != nil {
			t.Errorf("Close engine: %v", err)
		}
	}()
	browserRuntime, err := browser.NewWithEngine(engine)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer func() {
		if err := browserRuntime.Close(); err != nil {
			t.Errorf("Close browser: %v", err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, server.URL+"/", loader.New(server.Client()))
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}

	// Drain pending timers/microtasks from top-level await setTimeout.
	for i := 0; i < 40; i++ {
		if page.Realm.Tasks.Len() == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		if page.Realm.Tasks.Len() != 0 {
			if err := page.Realm.RunOne(ctx); err != nil {
				t.Fatalf("RunOne(%d): %v", i, err)
			}
		}
		if parityFrameContainsText(page.Frame(), "main:end") {
			break
		}
	}

	if _, err := page.QueueScript(browser.ScriptSource{
		URL: server.URL + "/verify.js",
		Source: `
			const want = "42:21:ready:6|dyn-ok|tla-boom|leaf:start>leaf:end>mid:run>main:start>main:end";
			const got = document.getElementById("out").textContent;
			if (got !== want) {
				throw new Error("TLA mismatch: got=" + got + " order=" + JSON.stringify(window.__order) + " want=" + want);
			}
		`,
	}); err != nil {
		t.Fatalf("QueueScript verify: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne verify: %v", err)
		}
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatalf("CollectGarbage: %v", err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("TLA teardown ownership = %#v", ledger)
	}
}
