package memory

import (
	"fmt"
	"runtime"
	"testing"
	"unsafe"
)

func TestCompactInternalPayloadSizes(t *testing.T) {
	if size := unsafe.Sizeof(objectHeader{}); size != 40 {
		t.Fatalf("objectHeader size = %d, want 40", size)
	}
	if size := unsafe.Sizeof(objectStorage{}); size != 40 {
		t.Fatalf("objectStorage size = %d, want 40", size)
	}
	if size := unsafe.Sizeof(contextStorage{}); size != 40 {
		t.Fatalf("contextStorage size = %d, want 40", size)
	}
	if size := unsafe.Sizeof(compactMapEntry{}); size != 16 {
		t.Fatalf("compactMapEntry size = %d, want 16", size)
	}
}

func TestSharedShapesDeduplicateAndRebuildOnReconfigureOrDelete(t *testing.T) {
	t.Parallel()

	store := NewStore(nil)
	defer store.Close()
	owner := lookupTestOwner(3001)
	region := lookupTestRegion(t, store, owner)

	kIndex, err := store.AllocString(owner, region, "index")
	if err != nil {
		t.Fatal(err)
	}
	kPayload, err := store.AllocString(owner, region, "payload")
	if err != nil {
		t.Fatal(err)
	}

	objects := make([]Ref, 100)
	for i := range objects {
		obj, err := store.AllocObject(owner, region)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetProperty(owner, obj, kIndex, NumberValue(float64(i))); err != nil {
			t.Fatal(err)
		}
		if err := store.SetProperty(owner, obj, kPayload, BoolValue(i%2 == 0)); err != nil {
			t.Fatal(err)
		}
		objects[i] = obj
	}

	store.mutex.Lock()
	shapeCount := len(store.shapes)
	store.mutex.Unlock()
	if shapeCount != 3 {
		t.Fatalf("shape count for 100 homogeneous 2-prop objects = %d, want 3", shapeCount)
	}

	for i, obj := range objects {
		v, found, err := store.GetOwnProperty(owner, obj, kIndex)
		if err != nil || !found || v.Number() != float64(i) {
			t.Fatalf("obj[%d].index = (%#v, %t, %v), want %d", i, v, found, err, i)
		}
		p, found, err := store.GetOwnProperty(owner, obj, kPayload)
		if err != nil || !found || p.Bool() != (i%2 == 0) {
			t.Fatalf("obj[%d].payload = (%#v, %t, %v), want %t", i, p, found, err, i%2 == 0)
		}
	}

	getter, err := store.AllocNativeFunction(owner, region, NullValue(), NullValue(), 0, 17)
	if err != nil {
		t.Fatal(err)
	}
	// Reconfigure objects[0].index from data -> accessor, then delete objects[1].index.
	if err := store.DefineProperty(owner, objects[0], kIndex, AccessorProperty(RefValue(getter), UndefinedValue(), true, true)); err != nil {
		t.Fatal(err)
	}
	if deleted, err := store.DeleteProperty(owner, objects[1], kIndex); err != nil || !deleted {
		t.Fatalf("DeleteProperty = (%t, %v)", deleted, err)
	}
	if desc, found, err := store.GetOwnPropertyDescriptor(owner, objects[0], kIndex); err != nil || !found || desc.Kind != PropertyAccessor || desc.Getter().Ref() != getter {
		t.Fatalf("reconfigured accessor = (%#v, %t, %v)", desc, found, err)
	}
	if v, found, err := store.GetOwnProperty(owner, objects[0], kPayload); err != nil || !found || !v.Bool() {
		t.Fatalf("obj[0].payload after reconfigure = (%#v, %t, %v)", v, found, err)
	}
	if _, found, err := store.GetOwnProperty(owner, objects[1], kIndex); err != nil || found {
		t.Fatalf("obj[1].index after delete = (%t, %v)", found, err)
	}
	if v, found, err := store.GetOwnProperty(owner, objects[1], kPayload); err != nil || !found || v.Bool() {
		t.Fatalf("obj[1].payload after delete = (%#v, %t, %v)", v, found, err)
	}
	if err := store.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
}

func TestSharedContextLayoutsDeduplicateAndPreserveTDZ(t *testing.T) {
	t.Parallel()

	store := NewStore(nil)
	defer store.Close()
	owner := lookupTestOwner(3002)
	region := lookupTestRegion(t, store, owner)

	kX, _ := store.AllocString(owner, region, "x")
	kY, _ := store.AllocString(owner, region, "y")

	contexts := make([]Ref, 100)
	for i := range contexts {
		ctx, err := store.AllocContext(owner, region, NullValue())
		if err != nil {
			t.Fatal(err)
		}
		if err := store.DeclareBinding(owner, ctx, kX, true); err != nil {
			t.Fatal(err)
		}
		if err := store.DeclareBinding(owner, ctx, kY, false); err != nil {
			t.Fatal(err)
		}
		if err := store.InitializeBinding(owner, ctx, kX, NumberValue(float64(i))); err != nil {
			t.Fatal(err)
		}
		if i%2 == 0 {
			// Explicitly initialized to undefined vs remaining in TDZ when i%2 == 1.
			if err := store.InitializeBinding(owner, ctx, kY, UndefinedValue()); err != nil {
				t.Fatal(err)
			}
		}
		contexts[i] = ctx
	}

	store.mutex.Lock()
	layoutCount := len(store.contextLayouts)
	store.mutex.Unlock()
	if layoutCount != 3 {
		t.Fatalf("contextLayout count for 100 2-var scopes = %d, want 3", layoutCount)
	}

	for i, ctx := range contexts {
		v, found, err := store.ResolveBinding(owner, ctx, kX)
		if err != nil || !found || v.Number() != float64(i) {
			t.Fatalf("ctx[%d].x = (%#v, %t, %v)", i, v, found, err)
		}
		yVal, found, yErr := store.ResolveBinding(owner, ctx, kY)
		if i%2 == 0 {
			if yErr != nil || !found || yVal.Kind() != ValueUndefined {
				t.Fatalf("ctx[%d].y initialized undefined = (%#v, %t, %v)", i, yVal, found, yErr)
			}
		} else if yErr == nil {
			t.Fatalf("ctx[%d].y expected TDZ error, got (%#v, %t)", i, yVal, found)
		}
	}
	if err := store.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkProfileObjectArrayMemoryFootprint(b *testing.B) {
	const count = 25000
	for iteration := 0; iteration < b.N; iteration++ {
		runtime.GC()
		var beforeStats runtime.MemStats
		runtime.ReadMemStats(&beforeStats)

		store := NewStore(nil)
		owner := lookupTestOwner(uint64(4000 + iteration))
		region := lookupTestRegion(b, store, owner)
		kIndex, _ := store.AllocString(owner, region, "index")
		kPayload, _ := store.AllocString(owner, region, "payload")
		payloadStr, _ := store.AllocString(owner, region, "v8-memory-compare-0123456789abcdef")

		arr, err := store.AllocArray(owner, region, 0)
		if err != nil {
			b.Fatal(err)
		}
		for i := 0; i < count; i++ {
			obj, err := store.AllocObject(owner, region)
			if err != nil {
				b.Fatal(err)
			}
			_ = store.SetProperty(owner, obj, kIndex, NumberValue(float64(i)))
			_ = store.SetProperty(owner, obj, kPayload, RefValue(payloadStr))
			_ = store.SetArrayElement(owner, arr, uint32(i), RefValue(obj))
		}

		phys := store.PhysicalStats()
		runtime.GC()
		var afterStats runtime.MemStats
		runtime.ReadMemStats(&afterStats)

		var goHeapDelta uint64
		if afterStats.HeapAlloc > beforeStats.HeapAlloc {
			goHeapDelta = afterStats.HeapAlloc - beforeStats.HeapAlloc
		}
		b.ReportMetric(float64(phys.AttributedBytes)/float64(count), "attributed_B/obj")
		b.ReportMetric(float64(phys.AttributedBytes)/(1024*1024), "attributed_MiB")
		b.ReportMetric(float64(goHeapDelta)/float64(count), "go_heap_B/obj")
		b.ReportMetric(float64(goHeapDelta)/(1024*1024), "go_heap_MiB")
		_ = fmt.Sprint(arr)
		_ = store.Close()
	}
}
