package engineparity

import (
	"context"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/nativeengine"
)

func runStrandCompatScript(t *testing.T, name, source string) {
	t.Helper()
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/compat/"+name, staticParityDocumentLoader{
		document: `<!doctype html><html><body>compat</body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage %s: %v", name, err)
	}
	if _, err := page.QueueScript(browser.ScriptSource{
		URL:    "https://gossamer.test/compat/" + name + ".js",
		Source: source,
	}); err != nil {
		t.Fatalf("QueueScript %s: %v", name, err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne %s: %v", name, err)
		}
	}
	if realm, ok := engine.LatestRealm(); ok {
		if err := realm.CollectGarbage(page); err != nil {
			t.Fatalf("CollectGarbage %s: %v", name, err)
		}
	}
	if err := page.Close(); err != nil {
		t.Fatalf("Close page %s: %v", name, err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("%s teardown ownership = %#v", name, ledger)
	}
}

func TestStrandStandardErrorConstructorsAndCause(t *testing.T) {
	runStrandCompatScript(t, "errors", `
		const root = new Error("root");
		const se = new SyntaxError("bad token", { cause: root });
		if (!(se instanceof SyntaxError) || !(se instanceof Error) ||
			se.name !== "SyntaxError" || se.message !== "bad token" || se.cause !== root ||
			window.SyntaxError !== SyntaxError) {
			throw new Error("SyntaxError mismatch");
		}
		const ee = new EvalError("eval failed", { cause: 42 });
		if (!(ee instanceof EvalError) || !(ee instanceof Error) ||
			ee.name !== "EvalError" || ee.message !== "eval failed" || ee.cause !== 42 ||
			window.EvalError !== EvalError) {
			throw new Error("EvalError mismatch");
		}
		const ae = new AggregateError([se, ee], "multiple", { cause: root });
		if (!(ae instanceof AggregateError) || !(ae instanceof Error) ||
			ae.name !== "AggregateError" || ae.message !== "multiple" || ae.cause !== root ||
			!Array.isArray(ae.errors) || ae.errors.length !== 2 ||
			ae.errors[0] !== se || ae.errors[1] !== ee ||
			window.AggregateError !== AggregateError) {
			throw new Error("AggregateError mismatch");
		}
	`)
}

func TestStrandPromiseAnyAndWithResolvers(t *testing.T) {
	runStrandCompatScript(t, "promise-combinators", `
		globalThis.__results = {};

		const d1 = Promise.withResolvers();
		const d2 = Promise.withResolvers();
		d1.promise.then(v => { __results.withResolversFulfilled = v; });
		d2.promise.catch(r => { __results.withResolversRejected = r; });
		d1.resolve("ok-1");
		d2.reject("err-2");

		Promise.any([Promise.reject("a"), Promise.resolve("winner"), Promise.resolve("late")])
			.then(v => { __results.anyWinner = v; });

		Promise.any([Promise.reject("r0"), Promise.reject("r1")])
			.catch(err => {
				__results.anyAllRejected = (err instanceof AggregateError) &&
					err.errors.length === 2 && err.errors[0] === "r0" && err.errors[1] === "r1";
			});

		Promise.any([])
			.catch(err => {
				__results.anyEmpty = (err instanceof AggregateError) && err.errors.length === 0;
			});

		queueMicrotask(() => {
			queueMicrotask(() => {
				queueMicrotask(() => {
					if (__results.withResolversFulfilled !== "ok-1" ||
						__results.withResolversRejected !== "err-2" ||
						__results.anyWinner !== "winner" ||
						__results.anyAllRejected !== true ||
						__results.anyEmpty !== true) {
						throw new Error("Promise combinators mismatch: " + JSON.stringify(__results));
					}
				});
			});
		});
	`)
}

func TestStrandObjectIntegrityAndSymbols(t *testing.T) {
	runStrandCompatScript(t, "object-integrity", `
		const s1 = Symbol("one");
		const s2 = Symbol("two");
		const obj = { a: 1, [s1]: 10 };
		Object.defineProperty(obj, s2, { value: 20, enumerable: false, configurable: true, writable: true });
		const syms = Object.getOwnPropertySymbols(obj);
		if (syms.length !== 2 || syms[0] !== s1 || syms[1] !== s2) {
			throw new Error("Object.getOwnPropertySymbols mismatch");
		}

		if (!Object.isExtensible(obj) || Object.isSealed(obj) || Object.isFrozen(obj)) {
			throw new Error("initial extensibility/sealed state wrong");
		}
		if (Object.isExtensible(42) || !Object.isSealed(42) || !Object.isFrozen("hi")) {
			throw new Error("primitive integrity checks wrong");
		}

		const sealed = Object.seal({ x: 1 });
		if (Object.isExtensible(sealed) || !Object.isSealed(sealed) || Object.isFrozen(sealed)) {
			throw new Error("sealed object state wrong");
		}
		sealed.x = 2;
		if (sealed.x !== 2) {
			throw new Error("sealed writable property should still be mutable");
		}
		if (Reflect.defineProperty(sealed, "y", { value: 3 }) !== false) {
			throw new Error("adding property to sealed object should fail");
		}

		const nonExt = Object.preventExtensions({ k: 5 });
		if (Object.isExtensible(nonExt) || Object.isSealed(nonExt)) {
			throw new Error("preventExtensions state wrong");
		}
		if (Reflect.set(nonExt, "extra", 9) !== false || "extra" in nonExt) {
			throw new Error("Reflect.set on non-extensible object should return false");
		}
	`)
}

func TestStrandReflectCompleteAndProxyTraps(t *testing.T) {
	runStrandCompatScript(t, "reflect-proxy", `
		// Reflect full 13-method surface
		const base = { a: 1 };
		const proto = { inherited: 99 };
		if (!Reflect.set(base, "b", 2) || base.b !== 2) throw new Error("Reflect.set failed");
		if (!Reflect.has(base, "a") || Reflect.has(base, "missing")) throw new Error("Reflect.has failed");
		if (!Reflect.deleteProperty(base, "b") || "b" in base) throw new Error("Reflect.deleteProperty failed");
		if (!Reflect.defineProperty(base, "c", { value: 3, enumerable: true, configurable: true, writable: false })) {
			throw new Error("Reflect.defineProperty failed");
		}
		if (Reflect.set(base, "c", 4) !== false || base.c !== 3) throw new Error("Reflect.set read-only failed");
		if (!Reflect.setPrototypeOf(base, proto) || Reflect.getPrototypeOf(base) !== proto || base.inherited !== 99) {
			throw new Error("Reflect get/setPrototypeOf failed");
		}
		if (!Reflect.isExtensible(base) || !Reflect.preventExtensions(base) || Reflect.isExtensible(base)) {
			throw new Error("Reflect isExtensible/preventExtensions failed");
		}
		if (Reflect.setPrototypeOf(base, {}) !== false) {
			throw new Error("Reflect.setPrototypeOf on non-extensible object must return false");
		}

		// Reflect.construct with custom newTarget
		function Box(v) { this.v = v; }
		function AltProto() {}
		AltProto.prototype.tag = "alt";
		const boxed = Reflect.construct(Box, [7], AltProto);
		if (boxed.v !== 7 || Object.getPrototypeOf(boxed) !== AltProto.prototype || boxed.tag !== "alt") {
			throw new Error("Reflect.construct with newTarget failed");
		}

		// Proxy apply + construct + typeof function
		function Adder(x, y) { if (this) this.sum = x + y; return x + y; }
		const fnProxy = new Proxy(Adder, {
			apply(target, thisArg, args) {
				return Reflect.apply(target, thisArg, args) * 10;
			},
			construct(target, args, newTarget) {
				const inst = Reflect.construct(target, args, newTarget);
				inst.proxied = true;
				return inst;
			},
		});
		if (typeof fnProxy !== "function") throw new Error("typeof callable Proxy !== function");
		if (fnProxy(2, 3) !== 50) throw new Error("Proxy apply trap failed");
		const created = new fnProxy(4, 5);
		if (created.sum !== 9 || created.proxied !== true) throw new Error("Proxy construct trap failed");

		// Proxy defineProperty / setPrototypeOf / isExtensible / preventExtensions traps
		const log = [];
		const target = {};
		const trapped = new Proxy(target, {
			defineProperty(t, k, d) { log.push("def:" + String(k)); return Reflect.defineProperty(t, k, d); },
			setPrototypeOf(t, p) { log.push("setProto"); return Reflect.setPrototypeOf(t, p); },
			isExtensible(t) { log.push("isExt"); return Reflect.isExtensible(t); },
			preventExtensions(t) { log.push("prevExt"); return Reflect.preventExtensions(t); },
		});
		Object.defineProperty(trapped, "p", { value: 1, configurable: true, enumerable: true, writable: true });
		Object.setPrototypeOf(trapped, proto);
		if (!Object.isExtensible(trapped)) throw new Error("trapped isExtensible failed");
		Object.preventExtensions(trapped);
		if (log.join(",") !== "def:p,setProto,isExt,prevExt") {
			throw new Error("Proxy trap log mismatch: " + log.join(","));
		}

		// Proxy.revocable
		const { proxy, revoke } = Proxy.revocable({ k: 123 }, {});
		if (proxy.k !== 123) throw new Error("revocable proxy before revoke failed");
		revoke();
		revoke(); // idempotent
		let threw = false;
		try { void proxy.k; } catch (e) { threw = e instanceof TypeError; }
		if (!threw) throw new Error("revoked proxy access did not throw TypeError");
	`)
}

func TestStrandDynamicFunctionConstructor(t *testing.T) {
	runStrandCompatScript(t, "dynamic-function", `
		globalThis.__dynBase = 100;
		const add = new Function("a", "b", "return a + b + __dynBase;");
		if (typeof add !== "function" || !(add instanceof Function) || add(3, 4) !== 107) {
			throw new Error("new Function basic execution failed");
		}
		const multi = Function("x, y", "z", "return x * y + z;");
		if (multi(3, 5, 2) !== 17) {
			throw new Error("Function comma-separated params failed");
		}
		const getGlobal = (() => {}).constructor("return globalThis");
		if (getGlobal() !== globalThis) {
			throw new Error("Function.prototype.constructor globalThis idiom failed");
		}
		const empty = new Function();
		if (empty() !== undefined) {
			throw new Error("empty new Function() failed");
		}
		let syntaxThrew = false;
		try { new Function("return {{{"); } catch (e) { syntaxThrew = e instanceof SyntaxError; }
		if (!syntaxThrew) {
			throw new Error("invalid dynamic Function body did not throw SyntaxError");
		}
	`)
}

func TestStrandDataViewOverArrayBuffer(t *testing.T) {
	runStrandCompatScript(t, "dataview", `
		const buf = new ArrayBuffer(20);
		const dv = new DataView(buf, 4, 16);
		if (!(dv instanceof DataView) || !ArrayBuffer.isView(dv) ||
			dv.buffer !== buf || dv.byteOffset !== 4 || dv.byteLength !== 16 ||
			Object.prototype.toString.call(dv) !== "[object DataView]") {
			throw new Error("DataView metadata or brand mismatch");
		}

		dv.setInt8(0, -12);
		dv.setUint8(1, 250);
		dv.setInt16(2, -1234, false); // big-endian
		dv.setUint16(4, 0x1234, true); // little-endian
		dv.setInt32(6, -0x01020304, false);
		dv.setUint32(10, 0xdeadbeef, true);
		if (dv.getInt8(0) !== -12 || dv.getUint8(1) !== 250 ||
			dv.getInt16(2, false) !== -1234 || dv.getUint16(4, true) !== 0x1234 ||
			dv.getUint16(4, false) !== 0x3412 ||
			dv.getInt32(6, false) !== -0x01020304 || dv.getUint32(10, true) !== 0xdeadbeef) {
			throw new Error("DataView integer read/write or endianness mismatch");
		}

		// Verify shared ArrayBuffer memory with Uint8Array
		const bytes = new Uint8Array(buf);
		if (bytes[4 + 4] !== 0x34 || bytes[4 + 5] !== 0x12) {
			throw new Error("DataView did not write into shared ArrayBuffer backing store");
		}

		// Float32 / Float64
		dv.setFloat32(0, 1.5, true);
		dv.setFloat64(8, Math.PI, false);
		if (dv.getFloat32(0, true) !== 1.5 || dv.getFloat64(8, false) !== Math.PI) {
			throw new Error("DataView float32/float64 mismatch");
		}

		// Bounds & type checks
		let rangeThrew = false;
		try { dv.getUint32(14); } catch (e) { rangeThrew = e instanceof RangeError; }
		if (!rangeThrew) throw new Error("DataView out-of-bounds read did not throw RangeError");

		let ctorRangeThrew = false;
		try { new DataView(buf, 16, 8); } catch (e) { ctorRangeThrew = e instanceof RangeError; }
		if (!ctorRangeThrew) throw new Error("DataView out-of-bounds ctor did not throw RangeError");

		let typeThrew = false;
		try { new DataView({}); } catch (e) { typeThrew = e instanceof TypeError; }
		if (!typeThrew) throw new Error("DataView non-ArrayBuffer did not throw TypeError");
	`)
}

func TestStrandBigIntPrototypeClassStaticsAndTypedArrayMethods(t *testing.T) {
	runStrandCompatScript(t, "bigint-class-typedarray", `
		// BigInt.prototype methods and BigInt.asIntN / BigInt.asUintN
		if ((255n).toString(2) !== "11111111") throw new Error("BigInt toString(2)");
		if ((-255n).toString(16) !== "-ff") throw new Error("BigInt toString(16)");
		if ((42n).valueOf() !== 42n) throw new Error("BigInt valueOf");
		if ((123456n).toLocaleString() !== "123456") throw new Error("BigInt toLocaleString");
		if (Object.prototype.toString.call(1n) !== "[object BigInt]") throw new Error("BigInt toStringTag");
		if (Object.getPrototypeOf(1n) !== BigInt.prototype) throw new Error("BigInt prototype");
		if (BigInt.asUintN(8, 257n) !== 1n || BigInt.asUintN(8, -1n) !== 255n) throw new Error("BigInt.asUintN");
		if (BigInt.asIntN(8, 128n) !== -128n || BigInt.asIntN(8, 127n) !== 127n) throw new Error("BigInt.asIntN");
		let badRadix = false;
		try { (10n).toString(1); } catch (e) { badRadix = e instanceof RangeError; }
		if (!badRadix) throw new Error("BigInt invalid radix must throw RangeError");

		// Class inner binding + methods visible inside static field initializers
		class Point {
			static BASE = new Point(3, 4);
			static ZERO = Point.origin();
			constructor(x, y) {
				this.x = x;
				this.y = y;
				Object.freeze(this);
			}
			static origin() { return new Point(0, 0); }
			normSq() { return this.x * this.x + this.y * this.y; }
		}
		if (Point.BASE.normSq() !== 25 || Point.ZERO.x !== 0 || Point.ZERO.y !== 0) {
			throw new Error("class static self-reference failed");
		}
		const Alias = class NamedInner {
			static ONE = new NamedInner(7);
			constructor(v) { this.v = v; }
		};
		if (Alias.ONE.v !== 7) throw new Error("named class expression static self-reference failed");

		// TypedArray.prototype methods
		const bytes = new Uint8Array([1, 2, 3, 4]);
		const rev = bytes.reverse();
		if (rev !== bytes || bytes.join(",") !== "4,3,2,1") throw new Error("Uint8Array.reverse/join");
		if (bytes.at(-1) !== 1 || bytes.indexOf(3) !== 1 || bytes.lastIndexOf(2) !== 2 || !bytes.includes(4)) {
			throw new Error("Uint8Array.at/indexOf/lastIndexOf/includes");
		}
		const doubled = bytes.map((x) => x * 2);
		if (!(doubled instanceof Uint8Array) || doubled.join(",") !== "8,6,4,2") throw new Error("Uint8Array.map");
		const evens = bytes.filter((x) => x % 2 === 0);
		if (evens.join(",") !== "4,2") throw new Error("Uint8Array.filter");
		if (!bytes.every((x) => x > 0) || !bytes.some((x) => x === 3)) throw new Error("Uint8Array.every/some");
		if (bytes.find((x) => x < 3) !== 2 || bytes.findIndex((x) => x < 3) !== 2) throw new Error("Uint8Array.find");
		if (bytes.reduce((a, b) => a + b, 0) !== 10 || bytes.reduceRight((a, b) => a * 10 + b, 0) !== 1234) {
			throw new Error("Uint8Array.reduce/reduceRight");
		}
		bytes.sort();
		if (bytes.join(",") !== "1,2,3,4") throw new Error("Uint8Array.sort");
		bytes.copyWithin(0, 2);
		if (bytes.join(",") !== "3,4,3,4") throw new Error("Uint8Array.copyWithin");

		// Freezing a 35-property object must stay fast and bounded
		const big = {};
		for (let i = 0; i < 35; i++) big["k" + i] = i;
		Object.freeze(big);
		if (!Object.isFrozen(big) || big.k34 !== 34) throw new Error("Object.freeze 35-prop object");
	`)
}
