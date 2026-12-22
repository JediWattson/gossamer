package engineparity

import (
	"context"
	"testing"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/nativeengine"
)

func TestStrandArrayES2023Methods(t *testing.T) {
	runStrandCompatScript(t, "array-es2023", `
		// reduceRight
		const rr1 = ["a", "b", "c"].reduceRight((acc, v, i) => acc + v + i, "");
		if (rr1 !== "c2b1a0") throw new Error("reduceRight with init: " + rr1);
		const rr2 = [1, 2, 3, 4].reduceRight((acc, v) => acc - v);
		if (rr2 !== -2) throw new Error("reduceRight without init: " + rr2);
		let rrEmptyThrew = false;
		try { [].reduceRight((a, b) => a + b); } catch (e) { rrEmptyThrew = e instanceof TypeError; }
		if (!rrEmptyThrew) throw new Error("empty reduceRight should throw TypeError");
		const sparse = [1, , 3];
		const rrSparse = sparse.reduceRight((acc, v) => acc.concat(v), []);
		if (rrSparse.join(",") !== "3,1") throw new Error("sparse reduceRight: " + rrSparse.join(","));

		// findLast / findLastIndex
		const nums = [5, 12, 50, 130, 44];
		if (nums.findLast(x => x > 45) !== 130) throw new Error("findLast mismatch");
		if (nums.findLastIndex(x => x > 45) !== 3) throw new Error("findLastIndex mismatch");
		if (nums.findLast(x => x > 1000) !== undefined) throw new Error("findLast miss");
		if (nums.findLastIndex(x => x > 1000) !== -1) throw new Error("findLastIndex miss");

		// copyWithin
		const cw1 = [1, 2, 3, 4, 5];
		const cw1Ret = cw1.copyWithin(0, 3, 4);
		if (cw1Ret !== cw1 || cw1.join(",") !== "4,2,3,4,5") throw new Error("copyWithin 1: " + cw1.join(","));
		const cw2 = [1, 2, 3, 4, 5];
		cw2.copyWithin(1, 0, 4); // overlapping forward copy
		if (cw2.join(",") !== "1,1,2,3,4") throw new Error("copyWithin overlap: " + cw2.join(","));
		const cw3 = [1, 2, 3, 4, 5];
		cw3.copyWithin(-2, -3, -1);
		if (cw3.join(",") !== "1,2,3,3,4") throw new Error("copyWithin neg: " + cw3.join(","));

		// toReversed (non-mutating + dense holes)
		const origRev = [1, , 3];
		const rev = origRev.toReversed();
		if (origRev[0] !== 1 || (1 in origRev) || origRev[2] !== 3) throw new Error("toReversed mutated original");
		if (rev.length !== 3 || rev[0] !== 3 || !(1 in rev) || rev[1] !== undefined || rev[2] !== 1) {
			throw new Error("toReversed result mismatch");
		}

		// toSorted (non-mutating)
		const origSort = [10, 2, 30, 1];
		const sortedDefault = origSort.toSorted();
		const sortedNum = origSort.toSorted((a, b) => a - b);
		if (origSort.join(",") !== "10,2,30,1") throw new Error("toSorted mutated original");
		if (sortedDefault.join(",") !== "1,10,2,30") throw new Error("toSorted default: " + sortedDefault.join(","));
		if (sortedNum.join(",") !== "1,2,10,30") throw new Error("toSorted numeric: " + sortedNum.join(","));

		// toSpliced (non-mutating)
		const origSplice = ["Jan", "Mar", "Apr", "May"];
		const spliced1 = origSplice.toSpliced(1, 0, "Feb");
		const spliced2 = origSplice.toSpliced(2, 2, "Jun");
		if (origSplice.join(",") !== "Jan,Mar,Apr,May") throw new Error("toSpliced mutated original");
		if (spliced1.join(",") !== "Jan,Feb,Mar,Apr,May") throw new Error("toSpliced insert: " + spliced1.join(","));
		if (spliced2.join(",") !== "Jan,Mar,Jun") throw new Error("toSpliced replace: " + spliced2.join(","));

		// with (non-mutating + negative index + bounds check)
		const origWith = [1, 2, 3, 4];
		const withPos = origWith.with(1, 20);
		const withNeg = origWith.with(-1, 40);
		if (origWith.join(",") !== "1,2,3,4") throw new Error("with mutated original");
		if (withPos.join(",") !== "1,20,3,4") throw new Error("with pos: " + withPos.join(","));
		if (withNeg.join(",") !== "1,2,3,40") throw new Error("with neg: " + withNeg.join(","));
		let withRangeThrew = false;
		try { origWith.with(4, 99); } catch (e) { withRangeThrew = e instanceof RangeError; }
		if (!withRangeThrew) throw new Error("with out-of-bounds should throw RangeError");
		let withNegRangeThrew = false;
		try { origWith.with(-5, 99); } catch (e) { withNegRangeThrew = e instanceof RangeError; }
		if (!withNegRangeThrew) throw new Error("with negative out-of-bounds should throw RangeError");
	`)
}

func TestStrandWeakRefLiveDeadAndGCReclamation(t *testing.T) {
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
	page, err := browserRuntime.LoadPage(ctx, "https://gossamer.test/compat/weakref", staticParityDocumentLoader{
		document: `<!doctype html><html><body>weakref</body></html>`,
	})
	if err != nil {
		t.Fatalf("LoadPage: %v", err)
	}

	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/compat/weakref-1.js",
		Source: `
			if (typeof WeakRef !== "function" || window.WeakRef !== WeakRef) {
				throw new Error("WeakRef global missing");
			}
			let primThrew = false;
			try { new WeakRef(42); } catch (e) { primThrew = e instanceof TypeError; }
			if (!primThrew) throw new Error("WeakRef(42) must throw TypeError");
			let nullThrew = false;
			try { new WeakRef(null); } catch (e) { nullThrew = e instanceof TypeError; }
			if (!nullThrew) throw new Error("WeakRef(null) must throw TypeError");

			window.__strong = { label: "keep-me" };
			window.__wrAlive = new WeakRef(window.__strong);
			if (window.__wrAlive.deref() !== window.__strong) {
				throw new Error("live WeakRef deref mismatch");
			}
			if (Object.prototype.toString.call(window.__wrAlive) !== "[object WeakRef]") {
				throw new Error("WeakRef toStringTag mismatch");
			}

			(function () {
				const ephemeral = { label: "collect-me", payload: [1, 2, 3] };
				window.__wrDead = new WeakRef(ephemeral);
				if (window.__wrDead.deref() !== ephemeral) {
					throw new Error("ephemeral WeakRef deref before GC mismatch");
				}
			})();
		`,
	}); err != nil {
		t.Fatalf("QueueScript 1: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne 1: %v", err)
		}
	}

	realm, ok := engine.LatestRealm()
	if !ok {
		t.Fatal("LatestRealm missing")
	}
	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage 1: %v", err)
	}

	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/compat/weakref-2.js",
		Source: `
			if (window.__wrDead.deref() !== undefined) {
				throw new Error("expected unreachable WeakRef target to be reclaimed after GC");
			}
			if (window.__wrAlive.deref() !== window.__strong || window.__wrAlive.deref().label !== "keep-me") {
				throw new Error("expected strongly reachable WeakRef target to survive GC");
			}
			window.__strong = null;
		`,
	}); err != nil {
		t.Fatalf("QueueScript 2: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne 2: %v", err)
		}
	}

	if err := realm.CollectGarbage(page); err != nil {
		t.Fatalf("CollectGarbage 2: %v", err)
	}

	if _, err := page.QueueScript(browser.ScriptSource{
		URL: "https://gossamer.test/compat/weakref-3.js",
		Source: `
			if (window.__wrAlive.deref() !== undefined) {
				throw new Error("expected released WeakRef target to be reclaimed after second GC");
			}
		`,
	}); err != nil {
		t.Fatalf("QueueScript 3: %v", err)
	}
	for page.Realm.Tasks.Len() != 0 {
		if err := page.Realm.RunOne(ctx); err != nil {
			t.Fatalf("RunOne 3: %v", err)
		}
	}

	if err := page.Close(); err != nil {
		t.Fatalf("Close page: %v", err)
	}
	if ledger := browserRuntime.Ledger().Stats(); ledger.LiveObjects != 0 || ledger.PersistentObjects != 0 {
		t.Fatalf("weakref teardown ownership = %#v", ledger)
	}
}

func TestStrandStructuredCloneGraphsTypesAndTransfer(t *testing.T) {
	runStrandCompatScript(t, "structured-clone", `
		if (typeof structuredClone !== "function" || window.structuredClone !== structuredClone) {
			throw new Error("structuredClone global missing");
		}

		// Primitives + BigInt
		if (structuredClone(undefined) !== undefined) throw new Error("clone undefined");
		if (structuredClone(null) !== null) throw new Error("clone null");
		if (structuredClone(true) !== true) throw new Error("clone bool");
		if (structuredClone(42.5) !== 42.5) throw new Error("clone number");
		if (!Number.isNaN(structuredClone(NaN))) throw new Error("clone NaN");
		if (structuredClone("hello") !== "hello") throw new Error("clone string");
		if (structuredClone(900719925474099312345n) !== 900719925474099312345n) throw new Error("clone bigint");

		// Cyclic graph + shared reference identity
		const shared = { tag: "shared" };
		const root = { a: shared, b: shared, arr: [1, 2] };
		root.self = root;
		root.arr.push(root.arr);
		const cloned = structuredClone(root);
		if (cloned === root || cloned.self !== cloned) throw new Error("cyclic object clone failed");
		if (cloned.a === shared || cloned.a !== cloned.b || cloned.a.tag !== "shared") {
			throw new Error("shared identity clone failed");
		}
		if (cloned.arr === root.arr || cloned.arr[2] !== cloned.arr) {
			throw new Error("cyclic array clone failed");
		}

		// Date & RegExp
		const d = new Date(1700000000123);
		const dc = structuredClone(d);
		if (dc === d || !(dc instanceof Date) || dc.getTime() !== 1700000000123) {
			throw new Error("Date clone failed");
		}
		const re = /foo\d+/gi;
		const rec = structuredClone(re);
		if (rec === re || !(rec instanceof RegExp) || rec.source !== re.source || rec.flags !== re.flags) {
			throw new Error("RegExp clone failed");
		}

		// Map & Set (including cycles)
		const m = new Map();
		const mKey = { k: 1 };
		m.set(mKey, m);
		m.set("num", 7);
		const mc = structuredClone(m);
		if (mc === m || !(mc instanceof Map) || mc.size !== 2 || mc.get("num") !== 7) {
			throw new Error("Map clone failed");
		}
		let foundSelfMap = false;
		mc.forEach((v, k) => {
			if (typeof k === "object" && k !== mKey && k.k === 1 && v === mc) foundSelfMap = true;
		});
		if (!foundSelfMap) throw new Error("cyclic Map entry clone failed");

		const s = new Set([1, "two"]);
		s.add(s);
		const sc = structuredClone(s);
		if (sc === s || !(sc instanceof Set) || sc.size !== 3 || !sc.has(1) || !sc.has("two") || !sc.has(sc)) {
			throw new Error("cyclic Set clone failed");
		}

		// ArrayBuffer + TypedArray + DataView sharing the same underlying buffer
		const buf = new ArrayBuffer(16);
		const u8 = new Uint8Array(buf, 4, 8);
		u8[0] = 0x12;
		u8[1] = 0x34;
		const dv = new DataView(buf, 4, 8);
		const pack = structuredClone({ buf, u8, dv });
		if (pack.buf === buf || pack.buf.byteLength !== 16) throw new Error("ArrayBuffer clone failed");
		if (pack.u8.buffer !== pack.buf || pack.u8.byteOffset !== 4 || pack.u8.length !== 8) {
			throw new Error("TypedArray shared buffer clone failed");
		}
		if (pack.dv.buffer !== pack.buf || pack.dv.byteOffset !== 4 || pack.dv.byteLength !== 8) {
			throw new Error("DataView shared buffer clone failed");
		}
		if (pack.dv.getUint16(0, false) !== 0x1234) throw new Error("DataView cloned bytes mismatch");
		// Mutation isolation
		u8[0] = 0xff;
		if (pack.u8[0] !== 0x12) throw new Error("cloned buffer was not isolated from original");

		// Error with cause
		const err = new TypeError("boom", { cause: { code: 500 } });
		const errClone = structuredClone(err);
		if (errClone === err || !(errClone instanceof TypeError) || errClone.message !== "boom" || errClone.cause.code !== 500) {
			throw new Error("Error clone failed");
		}

		// Transfer list detaches source ArrayBuffer
		const tbuf = new ArrayBuffer(8);
		new Uint8Array(tbuf)[0] = 99;
		const transferred = structuredClone(tbuf, { transfer: [tbuf] });
		if (transferred.byteLength !== 8 || new Uint8Array(transferred)[0] !== 99) {
			throw new Error("transferred ArrayBuffer mismatch");
		}
		let detachedThrew = false;
		try { structuredClone(tbuf); } catch (e) { detachedThrew = e && e.name === "DataCloneError"; }
		if (!detachedThrew) throw new Error("cloning detached ArrayBuffer must throw DataCloneError");

		// Non-cloneable values throw DataCloneError
		const bad = [() => {}, Symbol("s"), document.body, new WeakRef({}), Promise.resolve(1)];
		for (let i = 0; i < bad.length; i++) {
			let threw = false;
			try { structuredClone(bad[i]); } catch (e) { threw = e && e.name === "DataCloneError"; }
			if (!threw) throw new Error("expected DataCloneError for bad[" + i + "]");
		}
	`)
}

func TestStrandIntlNumberFormat(t *testing.T) {
	runStrandCompatScript(t, "intl-number-format", `
		if (typeof Intl !== "object" || typeof Intl.NumberFormat !== "function") {
			throw new Error("Intl.NumberFormat missing");
		}

		// Basic decimal & bound format getter
		const nfEn = new Intl.NumberFormat("en-US");
		const { format } = nfEn;
		if (format(1234567.89) !== "1,234,567.89") throw new Error("en-US decimal: " + format(1234567.89));
		if (format(-42) !== "-42") throw new Error("en-US negative: " + format(-42));
		if (format(NaN) !== "NaN") throw new Error("NaN: " + format(NaN));
		if (format(Infinity) !== "∞" || format(-Infinity) !== "-∞") throw new Error("Infinity mismatch");
		if (format(1234567n) !== "1,234,567") throw new Error("BigInt format: " + format(1234567n));

		// Callable without new + locale separators
		const nfDe = Intl.NumberFormat("de-DE", { style: "currency", currency: "EUR" });
		const deCur = nfDe.format(1234.5);
		if (deCur !== "1.234,50\u00a0€") throw new Error("de-DE EUR: " + JSON.stringify(deCur));

		const nfUsd = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" });
		if (nfUsd.format(1234.5) !== "$1,234.50") throw new Error("en-US USD: " + nfUsd.format(1234.5));
		if (nfUsd.format(-9.5) !== "-$9.50") throw new Error("en-US neg USD: " + nfUsd.format(-9.5));

		const nfJpy = new Intl.NumberFormat("en-US", { style: "currency", currency: "JPY" });
		if (nfJpy.format(1500) !== "¥1,500") throw new Error("JPY 0 minor digits: " + nfJpy.format(1500));

		// Percent, unit, compact, signDisplay, useGrouping
		const nfPct = new Intl.NumberFormat("en-US", { style: "percent", minimumFractionDigits: 1 });
		if (nfPct.format(0.256) !== "25.6%") throw new Error("percent: " + nfPct.format(0.256));

		const nfUnit = new Intl.NumberFormat("en-US", { style: "unit", unit: "kilometer", unitDisplay: "short" });
		if (nfUnit.format(42) !== "42 km") throw new Error("unit: " + nfUnit.format(42));

		const nfCompact = new Intl.NumberFormat("en-US", { notation: "compact" });
		if (nfCompact.format(1250000) !== "1.3M") throw new Error("compact: " + nfCompact.format(1250000));

		const nfSign = new Intl.NumberFormat("en-US", { signDisplay: "exceptZero", useGrouping: false, minimumIntegerDigits: 3 });
		if (nfSign.format(5) !== "+005" || nfSign.format(0) !== "000") {
			throw new Error("signDisplay/minInt: " + nfSign.format(5) + " / " + nfSign.format(0));
		}

		// formatToParts exact match + part types
		const parts = nfUsd.formatToParts(-1234.56);
		if (parts.map(p => p.value).join("") !== nfUsd.format(-1234.56)) {
			throw new Error("formatToParts join mismatch");
		}
		const types = parts.map(p => p.type).join(",");
		if (types !== "minusSign,currency,integer,group,integer,decimal,fraction") {
			throw new Error("formatToParts types: " + types);
		}

		// resolvedOptions & supportedLocalesOf
		const opts = nfUsd.resolvedOptions();
		if (opts.locale !== "en-US" || opts.style !== "currency" || opts.currency !== "USD" ||
			opts.minimumFractionDigits !== 2 || opts.maximumFractionDigits !== 2 || opts.numberingSystem !== "latn") {
			throw new Error("resolvedOptions mismatch: " + JSON.stringify(opts));
		}
		const supported = Intl.NumberFormat.supportedLocalesOf(["en-US", "de-DE"]);
		if (supported.join(",") !== "en-US,de-DE") throw new Error("supportedLocalesOf: " + supported.join(","));

		// Validation errors
		let missingCurrThrew = false;
		try { new Intl.NumberFormat("en-US", { style: "currency" }); } catch (e) { missingCurrThrew = e instanceof TypeError; }
		if (!missingCurrThrew) throw new Error("currency style without currency must throw TypeError");
		let badRangeThrew = false;
		try { new Intl.NumberFormat("en-US", { minimumFractionDigits: 4, maximumFractionDigits: 2 }); } catch (e) { badRangeThrew = e instanceof RangeError; }
		if (!badRangeThrew) throw new Error("minFrac > maxFrac must throw RangeError");
	`)
}

func TestStrandIntlDateTimeFormat(t *testing.T) {
	runStrandCompatScript(t, "intl-datetime-format", `
		if (typeof Intl !== "object" || typeof Intl.DateTimeFormat !== "function") {
			throw new Error("Intl.DateTimeFormat missing");
		}

		const sample = new Date(Date.UTC(2025, 0, 15, 14, 5, 9, 420));

		// Default numeric date in UTC + bound format getter
		const dtfDefault = new Intl.DateTimeFormat("en-US", { timeZone: "UTC" });
		const { format } = dtfDefault;
		if (format(sample) !== "1/15/2025") throw new Error("default en-US date: " + format(sample));
		if (format(sample.getTime()) !== "1/15/2025") throw new Error("epoch ms format mismatch");

		// Textual components + 24-hour clock + fractional seconds + timeZoneName
		const dtfFull = Intl.DateTimeFormat("en-US", {
			timeZone: "UTC",
			weekday: "short",
			year: "numeric",
			month: "short",
			day: "numeric",
			hour: "2-digit",
			minute: "2-digit",
			second: "2-digit",
			fractionalSecondDigits: 2,
			hour12: false,
			timeZoneName: "short",
		});
		const fullStr = dtfFull.format(sample);
		if (fullStr !== "Wed, Jan 15, 2025, 14:05:09.42 UTC") {
			throw new Error("full format mismatch: " + fullStr);
		}
		const parts = dtfFull.formatToParts(sample);
		if (parts.map(p => p.value).join("") !== fullStr) {
			throw new Error("DateTimeFormat formatToParts join mismatch");
		}
		const byType = {};
		for (let i = 0; i < parts.length; i++) byType[parts[i].type] = parts[i].value;
		if (byType.weekday !== "Wed" || byType.month !== "Jan" || byType.day !== "15" ||
			byType.year !== "2025" || byType.hour !== "14" || byType.minute !== "05" ||
			byType.second !== "09" || byType.fractionalSecond !== "42" || byType.timeZoneName !== "UTC") {
			throw new Error("DateTimeFormat part values mismatch: " + JSON.stringify(byType));
		}

		// Time zones: fixed offset + IANA
		const dtfOffset = new Intl.DateTimeFormat("en-US", {
			timeZone: "+05:30",
			hour: "2-digit",
			minute: "2-digit",
			hour12: false,
		});
		if (dtfOffset.format(sample) !== "19:35") {
			throw new Error("offset tz mismatch: " + dtfOffset.format(sample));
		}
		const dtfTokyo = new Intl.DateTimeFormat("ja-JP", {
			timeZone: "Asia/Tokyo",
			year: "numeric",
			month: "2-digit",
			day: "2-digit",
			hour: "2-digit",
			minute: "2-digit",
			hour12: false,
		});
		if (dtfTokyo.format(sample) !== "2025/01/15, 23:05") {
			throw new Error("Asia/Tokyo mismatch: " + dtfTokyo.format(sample));
		}

		// dateStyle / timeStyle
		const dtfStyle = new Intl.DateTimeFormat("en-US", {
			timeZone: "UTC",
			dateStyle: "medium",
			timeStyle: "short",
		});
		if (dtfStyle.format(sample) !== "Jan 15, 2025, 2:05 PM") {
			throw new Error("dateStyle/timeStyle mismatch: " + dtfStyle.format(sample));
		}

		// Localized German date
		const dtfDe = new Intl.DateTimeFormat("de-DE", {
			timeZone: "UTC",
			year: "numeric",
			month: "long",
			day: "numeric",
		});
		if (dtfDe.format(sample) !== "15. Januar 2025") {
			throw new Error("de-DE date mismatch: " + dtfDe.format(sample));
		}

		// resolvedOptions & supportedLocalesOf
		const opts = dtfFull.resolvedOptions();
		if (opts.locale !== "en-US" || opts.calendar !== "gregory" || opts.timeZone !== "UTC" ||
			opts.hour12 !== false || opts.hourCycle !== "h23" || opts.fractionalSecondDigits !== 2) {
			throw new Error("DateTimeFormat resolvedOptions mismatch: " + JSON.stringify(opts));
		}
		const supported = Intl.DateTimeFormat.supportedLocalesOf(["en-US", "ja-JP"]);
		if (supported.join(",") !== "en-US,ja-JP") throw new Error("supportedLocalesOf mismatch");

		// Validation errors
		let badTZ = false;
		try { new Intl.DateTimeFormat("en-US", { timeZone: "Mars/Olympus_Mons" }); } catch (e) { badTZ = e instanceof RangeError; }
		if (!badTZ) throw new Error("invalid timeZone must throw RangeError");

		let styleConflict = false;
		try { new Intl.DateTimeFormat("en-US", { dateStyle: "short", year: "numeric" }); } catch (e) { styleConflict = e instanceof TypeError; }
		if (!styleConflict) throw new Error("dateStyle + year must throw TypeError");

		let invalidDate = false;
		try { dtfDefault.format(new Date(NaN)); } catch (e) { invalidDate = e instanceof RangeError; }
		if (!invalidDate) throw new Error("format(Invalid Date) must throw RangeError");
	`)
}
