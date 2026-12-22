package memory

import (
	"math"
	"testing"
	"unsafe"
)

func TestCompactValueRoundTripsPrimitivesInlineRefsAndOverflowRefs(t *testing.T) {
	if size := unsafe.Sizeof(compactValue(0)); size != 8 {
		t.Fatalf("compactValue size = %d bytes, want 8", size)
	}

	store := NewStore(nil)
	defer store.Close()

	values := []Value{
		UndefinedValue(),
		NullValue(),
		BoolValue(false),
		BoolValue(true),
		NumberValue(0),
		NumberValue(math.Copysign(0, -1)),
		NumberValue(1),
		NumberValue(-42.5),
		NumberValue(math.Inf(1)),
		NumberValue(math.Inf(-1)),
		NumberValue(math.NaN()),
		RefValue(Ref{}),
		RefValue(Ref{Region: 1, Slot: 2, Gen: 3}),
		RefValue(Ref{Region: RegionID(compactInlineMaxRegion), Slot: compactInlineMaxSlot, Gen: compactInlineMaxGen}),
		RefValue(Ref{Region: RegionID(compactInlineMaxRegion + 1), Slot: 0, Gen: 1}),
		RefValue(Ref{Region: 1, Slot: compactInlineMaxSlot + 1, Gen: 1}),
		RefValue(Ref{Region: 1, Slot: 2, Gen: compactInlineMaxGen + 1}),
		RefValue(Ref{Region: math.MaxUint64, Slot: math.MaxUint32, Gen: math.MaxUint32}),
	}

	for index, input := range values {
		packed := store.packValueLocked(input)
		got := store.unpackValueLocked(packed)
		if input.Kind() != got.Kind() {
			t.Fatalf("case %d (%v): kind = %v, want %v", index, input, got.Kind(), input.Kind())
		}
		if input != got {
			t.Fatalf("case %d: round-tripped %#v != input %#v", index, got, input)
		}
	}

	// Verify positive and negative zero stay distinct in compactValue form too.
	if store.packValueLocked(NumberValue(0)) == store.packValueLocked(NumberValue(math.Copysign(0, -1))) {
		t.Fatal("+0 and -0 collapsed in compactValue")
	}

	// Overflow refs are deduplicated in Store.
	bigRef := Ref{Region: math.MaxUint64 - 7, Slot: 99, Gen: 12345}
	first := store.packRefLocked(bigRef)
	second := store.packRefLocked(bigRef)
	if first != second {
		t.Fatalf("duplicate overflow ref packed differently: %#x vs %#x", first, second)
	}
	if len(store.overflowRefs) != 5 {
		t.Fatalf("overflow ref table count = %d, want 5", len(store.overflowRefs))
	}
}
