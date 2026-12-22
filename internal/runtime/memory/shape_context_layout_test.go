package memory

import (
	"fmt"
	"math"
	"runtime"
	"testing"
	"unsafe"

	"github.com/JediWattson/gossamer/internal/runtime/ownership"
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
	if size := unsafe.Sizeof(functionStorage{}); size != 184 {
		t.Fatalf("functionStorage size = %d, want 184", size)
	}
	if size := unsafe.Sizeof(promiseStorage{}); size != 80 {
		t.Fatalf("promiseStorage size = %d, want 80", size)
	}
	if size := unsafe.Sizeof(compactPromiseReaction{}); size != 24 {
		t.Fatalf("compactPromiseReaction size = %d, want 24", size)
	}
	if size := unsafe.Sizeof(errorStorage{}); size != 96 {
		t.Fatalf("errorStorage size = %d, want 96", size)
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

func TestShapesAndContextLayoutsStayBoundedAcrossTaskRegionsAndDistinctStringRefs(t *testing.T) {
	t.Parallel()

	store := NewStore(nil)
	defer store.Close()
	owner := lookupTestOwner(3003)
	realmRegion := lookupTestRegion(t, store, owner)
	realmPayloadKey, err := store.AllocString(owner, realmRegion, "payload")
	if err != nil {
		t.Fatal(err)
	}

	// Run 40 sequential task scratch regions where each task allocates fresh
	// HeapString refs for "id" and "label" and mixes in the persistent Realm
	// "payload" key, then destroys the scratch region.
	for task := 0; task < 40; task++ {
		scratch, err := store.NewRegionWithLifetime(owner, ownership.OwnerTask)
		if err != nil {
			t.Fatal(err)
		}
		for item := 0; item < 5; item++ {
			kID, _ := store.AllocString(owner, scratch, "id")
			kLabel, _ := store.AllocString(owner, scratch, "label")
			obj, err := store.AllocObject(owner, scratch)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.SetProperty(owner, obj, kID, NumberValue(float64(item))); err != nil {
				t.Fatal(err)
			}
			if err := store.SetProperty(owner, obj, realmPayloadKey, BoolValue(item%2 == 0)); err != nil {
				t.Fatal(err)
			}
			if err := store.SetProperty(owner, obj, kLabel, NumberValue(float64(task))); err != nil {
				t.Fatal(err)
			}

			bx, _ := store.AllocString(owner, scratch, "x")
			by, _ := store.AllocString(owner, scratch, "y")
			ctx, err := store.AllocContext(owner, scratch, NullValue())
			if err != nil {
				t.Fatal(err)
			}
			if err := store.DeclareBinding(owner, ctx, bx, true); err != nil {
				t.Fatal(err)
			}
			if err := store.DeclareBinding(owner, ctx, by, false); err != nil {
				t.Fatal(err)
			}
			if err := store.InitializeBinding(owner, ctx, bx, NumberValue(float64(item))); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.CheckInvariants(); err != nil {
			t.Fatalf("task %d before destroy: %v", task, err)
		}
		if err := store.DestroyRegion(owner, scratch); err != nil {
			t.Fatalf("task %d destroy: %v", task, err)
		}
	}

	// Once a persistent Realm object establishes the same shape, subsequent task
	// objects share the exact Realm shape ID directly.
	realmIDKey, _ := store.AllocString(owner, realmRegion, "id")
	realmLabelKey, _ := store.AllocString(owner, realmRegion, "label")
	realmObj, err := store.AllocObject(owner, realmRegion)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.SetProperty(owner, realmObj, realmIDKey, NumberValue(1))
	_ = store.SetProperty(owner, realmObj, realmPayloadKey, BoolValue(true))
	_ = store.SetProperty(owner, realmObj, realmLabelKey, NumberValue(2))

	scratch, err := store.NewRegionWithLifetime(owner, ownership.OwnerTask)
	if err != nil {
		t.Fatal(err)
	}
	taskIDKey, _ := store.AllocString(owner, scratch, "id")
	taskPayloadKey, _ := store.AllocString(owner, scratch, "payload")
	taskLabelKey, _ := store.AllocString(owner, scratch, "label")
	taskObj, _ := store.AllocObject(owner, scratch)
	_ = store.SetProperty(owner, taskObj, taskIDKey, NumberValue(10))
	_ = store.SetProperty(owner, taskObj, taskPayloadKey, BoolValue(false))
	_ = store.SetProperty(owner, taskObj, taskLabelKey, NumberValue(20))

	store.mutex.Lock()
	_, realmSlot, _ := store.slotLocked(realmObj)
	_, taskSlot, _ := store.slotLocked(taskObj)
	realmShape := realmSlot.object().header.shape
	taskShape := taskSlot.object().header.shape
	shapeCount := len(store.shapes)
	layoutCount := len(store.contextLayouts)
	store.mutex.Unlock()

	if taskShape != realmShape {
		t.Fatalf("task object shape %d != realm object shape %d", taskShape, realmShape)
	}
	if shapeCount > 8 {
		t.Fatalf("unbounded shape growth across 40 tasks: got %d shapes", shapeCount)
	}
	if layoutCount != 3 {
		t.Fatalf("context layout count across 40 tasks = %d, want 3", layoutCount)
	}
	if err := store.DestroyRegion(owner, scratch); err != nil {
		t.Fatal(err)
	}

	// Verify PhysicalStats attributes shape, context-layout, and overflow-ref tables.
	store.mutex.Lock()
	_ = store.packRefLocked(Ref{Region: math.MaxUint64, Slot: 1, Gen: 1})
	store.mutex.Unlock()
	phys := store.PhysicalStats()
	if phys.ShapeCount == 0 || phys.ShapeTableBytes == 0 || phys.ContextLayoutCount == 0 || phys.ContextLayoutBytes == 0 || phys.OverflowRefEntries != 1 || phys.OverflowRefBytes == 0 {
		t.Fatalf("PhysicalStats missing table attribution: %#v", phys)
	}
	expectedAttributed := phys.ReservedSlotBytes + phys.PayloadBytes + phys.FreeListBytes + phys.WeakTargetUseBytes + phys.ShapeTableBytes + phys.ContextLayoutBytes + phys.OverflowRefBytes
	if phys.AttributedBytes != expectedAttributed {
		t.Fatalf("AttributedBytes = %d, want %d", phys.AttributedBytes, expectedAttributed)
	}
	if err := store.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
}

func TestScopedScratchRegionDoesNotBorrowSiblingRealmKeys(t *testing.T) {
	t.Parallel()

	store := NewStore(nil)
	defer store.Close()
	owner := lookupTestOwner(3004)
	realmA := lookupTestRegion(t, store, owner)
	realmB := lookupTestRegion(t, store, owner)

	aKey, err := store.AllocString(owner, realmA, "\x00gossamer.host.record")
	if err != nil {
		t.Fatal(err)
	}
	aObj, err := store.AllocObject(owner, realmA)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetProperty(owner, aObj, aKey, NumberValue(1)); err != nil {
		t.Fatal(err)
	}
	aCtx, err := store.AllocContext(owner, realmA, NullValue())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DeclareBinding(owner, aCtx, aKey, true); err != nil {
		t.Fatal(err)
	}

	scratchB, err := store.NewScopedRegionWithLifetime(owner, ownership.OwnerTask, realmB)
	if err != nil {
		t.Fatal(err)
	}
	bKey, err := store.AllocString(owner, scratchB, "\x00gossamer.host.record")
	if err != nil {
		t.Fatal(err)
	}
	bObj, err := store.AllocObject(owner, scratchB)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetProperty(owner, bObj, bKey, NumberValue(2)); err != nil {
		t.Fatal(err)
	}
	bCtx, err := store.AllocContext(owner, scratchB, NullValue())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DeclareBinding(owner, bCtx, bKey, true); err != nil {
		t.Fatal(err)
	}
	bHolder, err := store.AllocObject(owner, realmB)
	if err != nil {
		t.Fatal(err)
	}
	bFieldObj, _ := store.AllocString(owner, realmB, "obj")
	bFieldCtx, _ := store.AllocString(owner, realmB, "ctx")
	if err := store.SetProperty(owner, bHolder, bFieldObj, RefValue(bObj)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetProperty(owner, bHolder, bFieldCtx, RefValue(bCtx)); err != nil {
		t.Fatal(err)
	}
	promotedB, _, err := store.PromoteEscapesRegion(owner, scratchB)
	if err != nil {
		t.Fatalf("PromoteEscapesRegion: %v", err)
	}
	if err := store.DestroyRegion(owner, scratchB); err != nil {
		t.Fatalf("DestroyRegion(scratchB): %v", err)
	}

	if err := store.DestroyRegions(owner, realmA); err != nil {
		t.Fatalf("DestroyRegions(realmA) failed with sibling reference: %v", err)
	}
	if err := store.DestroyRegions(owner, realmB, promotedB); err != nil {
		t.Fatalf("DestroyRegions(realmB, promotedB): %v", err)
	}
	if err := store.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
}

func TestBranchingTransitionsKeepCapacityBounded(t *testing.T) {
	t.Parallel()

	store := NewStore(nil)
	defer store.Close()
	owner := lookupTestOwner(3005)
	region := lookupTestRegion(t, store, owner)

	const propCount = 40
	obj, err := store.AllocObject(owner, region)
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]Ref, propCount)
	for i := 0; i < propCount; i++ {
		k, err := store.AllocString(owner, region, fmt.Sprintf("p%d", i))
		if err != nil {
			t.Fatal(err)
		}
		keys[i] = k
		if err := store.SetProperty(owner, obj, k, NumberValue(float64(i))); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < propCount; i++ {
		if err := store.DefineProperty(owner, obj, keys[i], DataProperty(NumberValue(float64(i)), false, true, false)); err != nil {
			t.Fatalf("freeze prop %d: %v", i, err)
		}
	}
	store.mutex.Lock()
	for id, shape := range store.shapes {
		maxAllowed := len(shape.props) * 2
		if maxAllowed < 8 {
			maxAllowed = 8
		}
		if cap(shape.props) > maxAllowed {
			store.mutex.Unlock()
			t.Fatalf("shape %d len=%d cap=%d exceeds bounded cap %d", id, len(shape.props), cap(shape.props), maxAllowed)
		}
	}
	store.mutex.Unlock()

	for branch := 1; branch <= 35; branch++ {
		ctx, err := store.AllocContext(owner, region, NullValue())
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < branch; i++ {
			name := fmt.Sprintf("c%d", i)
			if i == branch-1 {
				name = fmt.Sprintf("branch_%d", branch)
			}
			k, _ := store.AllocString(owner, region, name)
			if err := store.DeclareBinding(owner, ctx, k, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	store.mutex.Lock()
	for id, layout := range store.contextLayouts {
		maxAllowed := len(layout.bindings) * 2
		if maxAllowed < 8 {
			maxAllowed = 8
		}
		if cap(layout.bindings) > maxAllowed {
			store.mutex.Unlock()
			t.Fatalf("contextLayout %d len=%d cap=%d exceeds bounded cap %d", id, len(layout.bindings), cap(layout.bindings), maxAllowed)
		}
	}
	store.mutex.Unlock()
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

func TestShapeAndContextLayoutSharedTailBranchingAndLookupHandoff(t *testing.T) {
	t.Parallel()

	store := NewStore(nil)
	defer store.Close()
	owner := lookupTestOwner(2041)
	region := lookupTestRegion(t, store, owner)

	// Build a chain well past semanticLookupIndexThreshold, then branch two
	// siblings off the same parent shape/layout to verify sharedTail copy-on-branch
	// never clobbers the first branch and lookup handoff stays exact for both
	// parent and child lookups.
	parentObj, _ := store.AllocObject(owner, region)
	branchA, _ := store.AllocObject(owner, region)
	branchB, _ := store.AllocObject(owner, region)
	parentCtx, _ := store.AllocContext(owner, region, NullValue())
	ctxBranchA, _ := store.AllocContext(owner, region, NullValue())
	ctxBranchB, _ := store.AllocContext(owner, region, NullValue())

	const sharedProps = 24
	sharedNames := make([]Ref, sharedProps)
	for i := 0; i < sharedProps; i++ {
		name, _ := store.AllocString(owner, region, fmt.Sprintf("k%02d", i))
		sharedNames[i] = name
		for _, obj := range []Ref{parentObj, branchA, branchB} {
			if err := store.SetProperty(owner, obj, name, NumberValue(float64(i))); err != nil {
				t.Fatal(err)
			}
		}
		for _, ctx := range []Ref{parentCtx, ctxBranchA, ctxBranchB} {
			if err := store.DeclareBinding(owner, ctx, name, true); err != nil {
				t.Fatal(err)
			}
			if err := store.InitializeBinding(owner, ctx, name, NumberValue(float64(i))); err != nil {
				t.Fatal(err)
			}
		}
	}

	kAlpha, _ := store.AllocString(owner, region, "alpha")
	kBeta, _ := store.AllocString(owner, region, "beta")
	if err := store.SetProperty(owner, branchA, kAlpha, NumberValue(101)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetProperty(owner, branchB, kBeta, NumberValue(202)); err != nil {
		t.Fatal(err)
	}
	if err := store.DeclareBinding(owner, ctxBranchA, kAlpha, true); err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeBinding(owner, ctxBranchA, kAlpha, NumberValue(101)); err != nil {
		t.Fatal(err)
	}
	if err := store.DeclareBinding(owner, ctxBranchB, kBeta, true); err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeBinding(owner, ctxBranchB, kBeta, NumberValue(202)); err != nil {
		t.Fatal(err)
	}

	// Verify branchA still sees alpha and NOT beta, branchB sees beta and NOT alpha,
	// and parentObj/parentCtx still resolve all shared keys cleanly even after lookup handoff.
	if prop, found, err := store.GetOwnProperty(owner, branchA, kAlpha); err != nil || !found || prop.Number() != 101 {
		t.Fatalf("branchA.alpha = %#v found=%v err=%v", prop, found, err)
	}
	if _, found, err := store.GetOwnProperty(owner, branchA, kBeta); err != nil || found {
		t.Fatalf("branchA.beta leaked: found=%v err=%v", found, err)
	}
	if prop, found, err := store.GetOwnProperty(owner, branchB, kBeta); err != nil || !found || prop.Number() != 202 {
		t.Fatalf("branchB.beta = %#v found=%v err=%v", prop, found, err)
	}
	if _, found, err := store.GetOwnProperty(owner, branchB, kAlpha); err != nil || found {
		t.Fatalf("branchB.alpha leaked: found=%v err=%v", found, err)
	}
	if prop, found, err := store.GetOwnProperty(owner, parentObj, sharedNames[12]); err != nil || !found || prop.Number() != 12 {
		t.Fatalf("parentObj.k12 = %#v found=%v err=%v", prop, found, err)
	}
	if val, found, err := store.ResolveBinding(owner, ctxBranchA, kAlpha); err != nil || !found || val.Number() != 101 {
		t.Fatalf("ctxBranchA.alpha = %v found=%v err=%v", val, found, err)
	}
	if _, found, err := store.ResolveBinding(owner, ctxBranchA, kBeta); err != nil || found {
		t.Fatalf("ctxBranchA.beta leaked: found=%v err=%v", found, err)
	}
	if val, found, err := store.ResolveBinding(owner, ctxBranchB, kBeta); err != nil || !found || val.Number() != 202 {
		t.Fatalf("ctxBranchB.beta = %v found=%v err=%v", val, found, err)
	}
	if val, found, err := store.ResolveBinding(owner, parentCtx, sharedNames[12]); err != nil || !found || val.Number() != 12 {
		t.Fatalf("parentCtx.k12 = %v found=%v err=%v", val, found, err)
	}
	if err := store.CheckInvariants(); err != nil {
		t.Fatal(err)
	}
}
