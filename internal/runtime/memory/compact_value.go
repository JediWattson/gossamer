package memory

import "math"

// compactValue stores an IEEE-754 float64 or a NaN-boxed JS sentinel/Ref in 8
// pointer-free bytes inside Store-managed heap containers. Numeric NaNs are
// canonicalized to 0x7ff8000000000000, leaving the negative quiet-NaN space
// (0xfff8000000000000..0xffffffffffffffff) available for tagged payloads without
// overlapping +0.0, -0.0, +-Inf, or any finite double.
//
// Encoding:
//   - 0x0000000000000000: Undefined (Go zero value)
//   - 0xfff8000000000001: +0.0
//   - 0xfff8000000000002: Null
//   - 0xfff8000000000003: Bool(false)
//   - 0xfff8000000000004: Bool(true)
//   - 0xfff8000000000005: Hole (sparse Array missing element sentinel)
//   - 0xfff8000000000006: Uninitialized (lexical binding TDZ sentinel)
//   - 0xfffa000000000000 | index: Overflow Ref stored in Store.overflowRefs
//   - 0xfffc000000000000 | packed(Region:19, Slot:19, Gen:12): Inline Ref
//   - All other bit patterns: raw IEEE-754 float64 (including -0.0 and NaN 0x7ff8...)
type compactValue uint64

const (
	compactUndefined     compactValue = 0
	compactTagPrefix     uint64       = 0xfff8000000000000
	compactPositiveZero  compactValue = 0xfff8000000000001
	compactNull          compactValue = 0xfff8000000000002
	compactFalse         compactValue = 0xfff8000000000003
	compactTrue          compactValue = 0xfff8000000000004
	compactHole          compactValue = 0xfff8000000000005
	compactUninitialized compactValue = 0xfff8000000000006

	compactOverflowRefPrefix uint64 = 0xfffa000000000000
	compactInlineRefPrefix   uint64 = 0xfffc000000000000
	compactSubtagMask        uint64 = 0xfffe000000000000
	compactInlineMask        uint64 = 0xfffc000000000000
	compactOverflowIndexMask uint64 = 0x0001ffffffffffff

	compactInlineRegionBits = 19
	compactInlineSlotBits   = 19
	compactInlineGenBits    = 12

	compactInlineMaxRegion = (uint64(1) << compactInlineRegionBits) - 1
	compactInlineMaxSlot   = (uint32(1) << compactInlineSlotBits) - 1
	compactInlineMaxGen    = (uint32(1) << compactInlineGenBits) - 1

	compactInlineSlotShift   = compactInlineGenBits
	compactInlineRegionShift = compactInlineGenBits + compactInlineSlotBits
	compactInlineGenMask     = uint64(compactInlineMaxGen)
	compactInlineSlotMask    = uint64(compactInlineMaxSlot)
	compactInlineRegionMask  = compactInlineMaxRegion

	compactCanonicalNaNBits uint64 = 0x7ff8000000000000
)

func refFitsInlineCompact(ref Ref) bool {
	return uint64(ref.Region) <= compactInlineMaxRegion &&
		ref.Slot <= compactInlineMaxSlot &&
		ref.Gen <= compactInlineMaxGen
}

func packInlineCompactRef(ref Ref) compactValue {
	payload := (uint64(ref.Region) << compactInlineRegionShift) |
		(uint64(ref.Slot) << compactInlineSlotShift) |
		uint64(ref.Gen)
	return compactValue(compactInlineRefPrefix | payload)
}

func unpackInlineCompactRef(value compactValue) Ref {
	bits := uint64(value)
	return Ref{
		Region: RegionID((bits >> compactInlineRegionShift) & compactInlineRegionMask),
		Slot:   uint32((bits >> compactInlineSlotShift) & compactInlineSlotMask),
		Gen:    uint32(bits & compactInlineGenMask),
	}
}

func (value compactValue) isTagged() bool {
	return (uint64(value) & compactTagPrefix) == compactTagPrefix
}

func (value compactValue) isRef() bool {
	bits := uint64(value)
	return (bits&compactInlineMask) == compactInlineRefPrefix ||
		(bits&compactSubtagMask) == compactOverflowRefPrefix
}

func (value compactValue) isInlineRef() bool {
	return (uint64(value) & compactInlineMask) == compactInlineRefPrefix
}

func (value compactValue) isOverflowRef() bool {
	return (uint64(value) & compactSubtagMask) == compactOverflowRefPrefix
}

func (value compactValue) overflowIndex() uint64 {
	return uint64(value) & compactOverflowIndexMask
}

func packPrimitiveOrInlineValue(value Value) (compactValue, bool) {
	switch value.Kind() {
	case ValueUndefined:
		return compactUndefined, true
	case ValueNull:
		return compactNull, true
	case ValueBool:
		if value.Bool() {
			return compactTrue, true
		}
		return compactFalse, true
	case ValueNumber:
		number := value.Number()
		if number == 0 && !math.Signbit(number) {
			return compactPositiveZero, true
		}
		if math.IsNaN(number) {
			return compactValue(compactCanonicalNaNBits), true
		}
		return compactValue(math.Float64bits(number)), true
	case ValueReference:
		ref := value.Ref()
		if refFitsInlineCompact(ref) {
			return packInlineCompactRef(ref), true
		}
		return 0, false
	default:
		return compactUndefined, true
	}
}

func (store *Store) packRefLocked(ref Ref) compactValue {
	if refFitsInlineCompact(ref) {
		return packInlineCompactRef(ref)
	}
	if store == nil {
		panic("memory: overflow Ref cannot be packed without a Store")
	}
	if store.overflowRefIndex == nil {
		store.overflowRefIndex = make(map[Ref]uint64)
	}
	if index, exists := store.overflowRefIndex[ref]; exists {
		return compactValue(compactOverflowRefPrefix | index)
	}
	index := uint64(len(store.overflowRefs))
	store.overflowRefs = append(store.overflowRefs, ref)
	store.overflowRefIndex[ref] = index
	return compactValue(compactOverflowRefPrefix | index)
}

func (store *Store) packValueLocked(value Value) compactValue {
	if packed, ok := packPrimitiveOrInlineValue(value); ok {
		return packed
	}
	return store.packRefLocked(value.Ref())
}

func (store *Store) unpackRefLocked(value compactValue) Ref {
	if value.isInlineRef() {
		return unpackInlineCompactRef(value)
	}
	if value.isOverflowRef() {
		if store == nil {
			panic("memory: overflow Ref cannot be unpacked without a Store")
		}
		return store.overflowRefs[value.overflowIndex()]
	}
	return Ref{}
}

func (store *Store) unpackValueLocked(value compactValue) Value {
	if value == compactUndefined || value == compactHole || value == compactUninitialized {
		return UndefinedValue()
	}
	if value.isTagged() {
		if value.isInlineRef() {
			return RefValue(unpackInlineCompactRef(value))
		}
		if value.isOverflowRef() {
			return RefValue(store.unpackRefLocked(value))
		}
		switch value {
		case compactPositiveZero:
			return NumberValue(0)
		case compactNull:
			return NullValue()
		case compactFalse:
			return BoolValue(false)
		case compactTrue:
			return BoolValue(true)
		default:
			return UndefinedValue()
		}
	}
	return NumberValue(math.Float64frombits(uint64(value)))
}

func (store *Store) rewriteCompactValueLocked(value compactValue, replacements map[Ref]Ref) compactValue {
	if !value.isRef() || len(replacements) == 0 {
		return value
	}
	ref := store.unpackRefLocked(value)
	if replacement, exists := replacements[ref]; exists {
		return store.packRefLocked(replacement)
	}
	return value
}
