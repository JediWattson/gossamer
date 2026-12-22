package memory

import (
	"fmt"
	"math/bits"
	"unsafe"
)

const payloadSlabCapacity = 256

type payloadHandle struct {
	slab  uint32
	index uint16
}

type payloadSlab[T any] struct {
	values            [payloadSlabCapacity]T
	used              [payloadSlabCapacity / 64]uint64
	live              uint16
	availablePosition int32
}

type typedPayloadArena[T any] struct {
	slabs     []*payloadSlab[T]
	available []uint32
	freeSlabs []uint32
	live      uint64
}

type payloadArenaPhysical struct {
	slabs         uint64
	live          uint64
	reservedBytes uint64
	occupiedBytes uint64
}

func (arena *typedPayloadArena[T]) allocate() (*T, payloadHandle) {
	if len(arena.available) == 0 {
		arena.addSlab()
	}
	slabIndex := arena.available[len(arena.available)-1]
	slab := arena.slabs[slabIndex]
	valueIndex := -1
	for wordIndex, word := range slab.used {
		if word == ^uint64(0) {
			continue
		}
		valueIndex = wordIndex*64 + bits.TrailingZeros64(^word)
		break
	}
	if valueIndex < 0 || valueIndex >= payloadSlabCapacity {
		panic("memory: typed payload slab marked available without a free value")
	}
	wordIndex := valueIndex / 64
	bit := uint(valueIndex % 64)
	slab.used[wordIndex] |= uint64(1) << bit
	slab.live++
	arena.live++
	if int(slab.live) == payloadSlabCapacity {
		arena.removeAvailable(slabIndex)
	}
	value := &slab.values[valueIndex]
	var zero T
	*value = zero
	return value, payloadHandle{slab: slabIndex, index: uint16(valueIndex)}
}

func (arena *typedPayloadArena[T]) release(handle payloadHandle, value *T) error {
	if uint64(handle.slab) >= uint64(len(arena.slabs)) {
		return fmt.Errorf("memory: payload slab %d is out of range", handle.slab)
	}
	slab := arena.slabs[handle.slab]
	if slab == nil || int(handle.index) >= payloadSlabCapacity {
		return fmt.Errorf("memory: payload handle %d:%d is stale", handle.slab, handle.index)
	}
	wordIndex := int(handle.index) / 64
	bit := uint(handle.index % 64)
	mask := uint64(1) << bit
	if slab.used[wordIndex]&mask == 0 || value != &slab.values[handle.index] {
		return fmt.Errorf("memory: payload handle %d:%d does not own its value", handle.slab, handle.index)
	}
	wasFull := int(slab.live) == payloadSlabCapacity
	var zero T
	*value = zero
	slab.used[wordIndex] &^= mask
	slab.live--
	arena.live--
	if slab.live == 0 {
		if slab.availablePosition >= 0 {
			arena.removeAvailable(handle.slab)
		}
		arena.slabs[handle.slab] = nil
		arena.freeSlabs = append(arena.freeSlabs, handle.slab)
		if arena.live == 0 {
			arena.slabs = nil
			arena.available = nil
			arena.freeSlabs = nil
		}
		return nil
	}
	if wasFull {
		arena.appendAvailable(handle.slab)
	}
	return nil
}

func (arena *typedPayloadArena[T]) addSlab() {
	slab := &payloadSlab[T]{availablePosition: -1}
	var index uint32
	if len(arena.freeSlabs) != 0 {
		index = arena.freeSlabs[len(arena.freeSlabs)-1]
		arena.freeSlabs = arena.freeSlabs[:len(arena.freeSlabs)-1]
		arena.slabs[index] = slab
	} else {
		index = uint32(len(arena.slabs))
		arena.slabs = append(arena.slabs, slab)
	}
	arena.appendAvailable(index)
}

func (arena *typedPayloadArena[T]) appendAvailable(slabIndex uint32) {
	slab := arena.slabs[slabIndex]
	if slab == nil || slab.availablePosition >= 0 {
		panic("memory: invalid typed payload available insertion")
	}
	slab.availablePosition = int32(len(arena.available))
	arena.available = append(arena.available, slabIndex)
}

func (arena *typedPayloadArena[T]) removeAvailable(slabIndex uint32) {
	slab := arena.slabs[slabIndex]
	position := int(slab.availablePosition)
	if position < 0 || position >= len(arena.available) || arena.available[position] != slabIndex {
		panic("memory: invalid typed payload available removal")
	}
	lastPosition := len(arena.available) - 1
	lastIndex := arena.available[lastPosition]
	arena.available[position] = lastIndex
	arena.available = arena.available[:lastPosition]
	slab.availablePosition = -1
	if position != lastPosition {
		arena.slabs[lastIndex].availablePosition = int32(position)
	}
}

func (arena *typedPayloadArena[T]) pointer(handle payloadHandle) *T {
	if uint64(handle.slab) >= uint64(len(arena.slabs)) || int(handle.index) >= payloadSlabCapacity {
		return nil
	}
	slab := arena.slabs[handle.slab]
	if slab == nil {
		return nil
	}
	wordIndex := int(handle.index) / 64
	bit := uint(handle.index % 64)
	if slab.used[wordIndex]&(uint64(1)<<bit) == 0 {
		return nil
	}
	return &slab.values[handle.index]
}

func (arena *typedPayloadArena[T]) physical() payloadArenaPhysical {
	result := payloadArenaPhysical{live: arena.live}
	var value T
	for _, slab := range arena.slabs {
		if slab != nil {
			result.slabs++
		}
	}
	result.reservedBytes = result.slabs * uint64(unsafe.Sizeof(payloadSlab[T]{}))
	result.reservedBytes += uint64(cap(arena.slabs)) * uint64(unsafe.Sizeof((*payloadSlab[T])(nil)))
	result.reservedBytes += uint64(cap(arena.available)+cap(arena.freeSlabs)) * uint64(unsafe.Sizeof(uint32(0)))
	result.occupiedBytes = result.live * uint64(unsafe.Sizeof(value))
	return result
}

func (arena *typedPayloadArena[T]) check(expected uint64) error {
	derived := uint64(0)
	available := make(map[uint32]struct{}, len(arena.available))
	for position, slabIndex := range arena.available {
		if uint64(slabIndex) >= uint64(len(arena.slabs)) || arena.slabs[slabIndex] == nil {
			return fmt.Errorf("available payload slab %d is stale", slabIndex)
		}
		if _, duplicate := available[slabIndex]; duplicate {
			return fmt.Errorf("available payload slab %d is duplicated", slabIndex)
		}
		available[slabIndex] = struct{}{}
		if arena.slabs[slabIndex].availablePosition != int32(position) {
			return fmt.Errorf("available payload slab %d position is %d, want %d", slabIndex, arena.slabs[slabIndex].availablePosition, position)
		}
	}
	free := make(map[uint32]struct{}, len(arena.freeSlabs))
	for _, slabIndex := range arena.freeSlabs {
		if uint64(slabIndex) >= uint64(len(arena.slabs)) || arena.slabs[slabIndex] != nil {
			return fmt.Errorf("free payload slab %d is not empty", slabIndex)
		}
		if _, duplicate := free[slabIndex]; duplicate {
			return fmt.Errorf("free payload slab %d is duplicated", slabIndex)
		}
		free[slabIndex] = struct{}{}
	}
	for slabIndex, slab := range arena.slabs {
		if slab == nil {
			if _, exists := free[uint32(slabIndex)]; !exists {
				return fmt.Errorf("released payload slab %d is missing from free list", slabIndex)
			}
			continue
		}
		used := 0
		for _, word := range slab.used {
			used += bits.OnesCount64(word)
		}
		if used == 0 || used != int(slab.live) {
			return fmt.Errorf("payload slab %d live bits are %d, counter is %d", slabIndex, used, slab.live)
		}
		_, isAvailable := available[uint32(slabIndex)]
		if isAvailable != (used < payloadSlabCapacity) {
			return fmt.Errorf("payload slab %d available=%t with %d live values", slabIndex, isAvailable, used)
		}
		if !isAvailable && slab.availablePosition != -1 {
			return fmt.Errorf("full payload slab %d retains available position %d", slabIndex, slab.availablePosition)
		}
		derived += uint64(used)
	}
	if derived != arena.live || derived != expected {
		return fmt.Errorf("typed payload live count is %d/%d, want %d", derived, arena.live, expected)
	}
	return nil
}

type payloadAllocator struct {
	cells        typedPayloadArena[cellStorage]
	strings      typedPayloadArena[StringObject]
	objects      typedPayloadArena[objectStorage]
	arrays       typedPayloadArena[arrayStorage]
	contexts     typedPayloadArena[contextStorage]
	functions    typedPayloadArena[functionStorage]
	promises     typedPayloadArena[promiseStorage]
	bigInts      typedPayloadArena[BigInt]
	symbols      typedPayloadArena[Symbol]
	arrayBuffers typedPayloadArena[ArrayBuffer]
	typedArrays  typedPayloadArena[TypedArray]
	maps         typedPayloadArena[mapStorage]
	sets         typedPayloadArena[setStorage]
	dates        typedPayloadArena[Date]
	regExps      typedPayloadArena[RegExp]
	errors       typedPayloadArena[errorStorage]
	weakMaps     typedPayloadArena[WeakMap]
	weakSets     typedPayloadArena[WeakSet]
	iterators    typedPayloadArena[iteratorStorage]
	hostObjects  typedPayloadArena[HostObject]
}

func (allocator *payloadAllocator) allocate(kind HeapKind) slotPayload {
	var payload slotPayload
	switch kind {
	case HeapCell:
		value, handle := allocator.cells.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapString:
		value, handle := allocator.strings.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapObject:
		value, handle := allocator.objects.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapArray:
		value, handle := allocator.arrays.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapContext:
		value, handle := allocator.contexts.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapFunction:
		value, handle := allocator.functions.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapPromise:
		value, handle := allocator.promises.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapBigInt:
		value, handle := allocator.bigInts.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapSymbol:
		value, handle := allocator.symbols.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapArrayBuffer:
		value, handle := allocator.arrayBuffers.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapTypedArray:
		value, handle := allocator.typedArrays.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapMap:
		value, handle := allocator.maps.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapSet:
		value, handle := allocator.sets.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapDate:
		value, handle := allocator.dates.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapRegExp:
		value, handle := allocator.regExps.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapError:
		value, handle := allocator.errors.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapWeakMap:
		value, handle := allocator.weakMaps.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapWeakSet:
		value, handle := allocator.weakSets.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapIterator:
		value, handle := allocator.iterators.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	case HeapHostObject:
		value, handle := allocator.hostObjects.allocate()
		payload = slotPayload{handle: handle, pointer: unsafe.Pointer(value)}
	default:
		panic(fmt.Sprintf("memory: cannot allocate invalid heap kind %d", kind))
	}
	return payload
}

func typedPayloadPointer[T any](payload *slotPayload) *T {
	if payload == nil || payload.pointer == nil {
		return nil
	}
	return (*T)(payload.pointer)
}

func (allocator *payloadAllocator) release(kind HeapKind, payload *slotPayload) error {
	if payload == nil {
		return fmt.Errorf("memory: %s slot has no payload", kind)
	}
	switch kind {
	case HeapCell:
		return allocator.cells.release(payload.handle, typedPayloadPointer[cellStorage](payload))
	case HeapString:
		return allocator.strings.release(payload.handle, typedPayloadPointer[StringObject](payload))
	case HeapObject:
		return allocator.objects.release(payload.handle, typedPayloadPointer[objectStorage](payload))
	case HeapArray:
		return allocator.arrays.release(payload.handle, typedPayloadPointer[arrayStorage](payload))
	case HeapContext:
		return allocator.contexts.release(payload.handle, typedPayloadPointer[contextStorage](payload))
	case HeapFunction:
		return allocator.functions.release(payload.handle, typedPayloadPointer[functionStorage](payload))
	case HeapPromise:
		return allocator.promises.release(payload.handle, typedPayloadPointer[promiseStorage](payload))
	case HeapBigInt:
		return allocator.bigInts.release(payload.handle, typedPayloadPointer[BigInt](payload))
	case HeapSymbol:
		return allocator.symbols.release(payload.handle, typedPayloadPointer[Symbol](payload))
	case HeapArrayBuffer:
		return allocator.arrayBuffers.release(payload.handle, typedPayloadPointer[ArrayBuffer](payload))
	case HeapTypedArray:
		return allocator.typedArrays.release(payload.handle, typedPayloadPointer[TypedArray](payload))
	case HeapMap:
		return allocator.maps.release(payload.handle, typedPayloadPointer[mapStorage](payload))
	case HeapSet:
		return allocator.sets.release(payload.handle, typedPayloadPointer[setStorage](payload))
	case HeapDate:
		return allocator.dates.release(payload.handle, typedPayloadPointer[Date](payload))
	case HeapRegExp:
		return allocator.regExps.release(payload.handle, typedPayloadPointer[RegExp](payload))
	case HeapError:
		return allocator.errors.release(payload.handle, typedPayloadPointer[errorStorage](payload))
	case HeapWeakMap:
		return allocator.weakMaps.release(payload.handle, typedPayloadPointer[WeakMap](payload))
	case HeapWeakSet:
		return allocator.weakSets.release(payload.handle, typedPayloadPointer[WeakSet](payload))
	case HeapIterator:
		return allocator.iterators.release(payload.handle, typedPayloadPointer[iteratorStorage](payload))
	case HeapHostObject:
		return allocator.hostObjects.release(payload.handle, typedPayloadPointer[HostObject](payload))
	default:
		return fmt.Errorf("memory: cannot release invalid heap kind %d", kind)
	}
}

func combinePayloadPhysical(values ...payloadArenaPhysical) payloadArenaPhysical {
	var result payloadArenaPhysical
	for _, value := range values {
		result.slabs += value.slabs
		result.live += value.live
		result.reservedBytes += value.reservedBytes
		result.occupiedBytes += value.occupiedBytes
	}
	return result
}

func (allocator *payloadAllocator) physical() payloadArenaPhysical {
	return combinePayloadPhysical(
		allocator.cells.physical(), allocator.strings.physical(), allocator.objects.physical(), allocator.arrays.physical(),
		allocator.contexts.physical(), allocator.functions.physical(), allocator.promises.physical(), allocator.bigInts.physical(),
		allocator.symbols.physical(), allocator.arrayBuffers.physical(), allocator.typedArrays.physical(), allocator.maps.physical(),
		allocator.sets.physical(), allocator.dates.physical(), allocator.regExps.physical(), allocator.errors.physical(),
		allocator.weakMaps.physical(), allocator.weakSets.physical(), allocator.iterators.physical(), allocator.hostObjects.physical(),
	)
}

func checkPayloadPointer[T any](arena *typedPayloadArena[T], payload *slotPayload, value *T) error {
	if want := arena.pointer(payload.handle); want == nil || want != value {
		return fmt.Errorf("typed payload handle %d:%d resolves to %p, slot has %p", payload.handle.slab, payload.handle.index, want, value)
	}
	return nil
}

func (allocator *payloadAllocator) checkSlot(kind HeapKind, payload *slotPayload) error {
	if payload == nil {
		return fmt.Errorf("%s slot has no payload facade", kind)
	}
	switch kind {
	case HeapCell:
		return checkPayloadPointer(&allocator.cells, payload, typedPayloadPointer[cellStorage](payload))
	case HeapString:
		return checkPayloadPointer(&allocator.strings, payload, typedPayloadPointer[StringObject](payload))
	case HeapObject:
		return checkPayloadPointer(&allocator.objects, payload, typedPayloadPointer[objectStorage](payload))
	case HeapArray:
		return checkPayloadPointer(&allocator.arrays, payload, typedPayloadPointer[arrayStorage](payload))
	case HeapContext:
		return checkPayloadPointer(&allocator.contexts, payload, typedPayloadPointer[contextStorage](payload))
	case HeapFunction:
		return checkPayloadPointer(&allocator.functions, payload, typedPayloadPointer[functionStorage](payload))
	case HeapPromise:
		return checkPayloadPointer(&allocator.promises, payload, typedPayloadPointer[promiseStorage](payload))
	case HeapBigInt:
		return checkPayloadPointer(&allocator.bigInts, payload, typedPayloadPointer[BigInt](payload))
	case HeapSymbol:
		return checkPayloadPointer(&allocator.symbols, payload, typedPayloadPointer[Symbol](payload))
	case HeapArrayBuffer:
		return checkPayloadPointer(&allocator.arrayBuffers, payload, typedPayloadPointer[ArrayBuffer](payload))
	case HeapTypedArray:
		return checkPayloadPointer(&allocator.typedArrays, payload, typedPayloadPointer[TypedArray](payload))
	case HeapMap:
		return checkPayloadPointer(&allocator.maps, payload, typedPayloadPointer[mapStorage](payload))
	case HeapSet:
		return checkPayloadPointer(&allocator.sets, payload, typedPayloadPointer[setStorage](payload))
	case HeapDate:
		return checkPayloadPointer(&allocator.dates, payload, typedPayloadPointer[Date](payload))
	case HeapRegExp:
		return checkPayloadPointer(&allocator.regExps, payload, typedPayloadPointer[RegExp](payload))
	case HeapError:
		return checkPayloadPointer(&allocator.errors, payload, typedPayloadPointer[errorStorage](payload))
	case HeapWeakMap:
		return checkPayloadPointer(&allocator.weakMaps, payload, typedPayloadPointer[WeakMap](payload))
	case HeapWeakSet:
		return checkPayloadPointer(&allocator.weakSets, payload, typedPayloadPointer[WeakSet](payload))
	case HeapIterator:
		return checkPayloadPointer(&allocator.iterators, payload, typedPayloadPointer[iteratorStorage](payload))
	case HeapHostObject:
		return checkPayloadPointer(&allocator.hostObjects, payload, typedPayloadPointer[HostObject](payload))
	default:
		return fmt.Errorf("invalid heap kind %d", kind)
	}
}

func (allocator *payloadAllocator) check(stats Stats) error {
	checks := []struct {
		kind HeapKind
		err  error
	}{
		{HeapCell, allocator.cells.check(stats.LiveCells)},
		{HeapString, allocator.strings.check(stats.LiveStrings)},
		{HeapObject, allocator.objects.check(stats.LiveObjects)},
		{HeapArray, allocator.arrays.check(stats.LiveArrays)},
		{HeapContext, allocator.contexts.check(stats.LiveContexts)},
		{HeapFunction, allocator.functions.check(stats.LiveFunctions)},
		{HeapPromise, allocator.promises.check(stats.LivePromises)},
		{HeapBigInt, allocator.bigInts.check(stats.LiveBigInts)},
		{HeapSymbol, allocator.symbols.check(stats.LiveSymbols)},
		{HeapArrayBuffer, allocator.arrayBuffers.check(stats.LiveArrayBuffers)},
		{HeapTypedArray, allocator.typedArrays.check(stats.LiveTypedArrays)},
		{HeapMap, allocator.maps.check(stats.LiveMaps)},
		{HeapSet, allocator.sets.check(stats.LiveSets)},
		{HeapDate, allocator.dates.check(stats.LiveDates)},
		{HeapRegExp, allocator.regExps.check(stats.LiveRegExps)},
		{HeapError, allocator.errors.check(stats.LiveErrors)},
		{HeapWeakMap, allocator.weakMaps.check(stats.LiveWeakMaps)},
		{HeapWeakSet, allocator.weakSets.check(stats.LiveWeakSets)},
		{HeapIterator, allocator.iterators.check(stats.LiveIterators)},
		{HeapHostObject, allocator.hostObjects.check(stats.LiveHostObjects)},
	}
	for _, check := range checks {
		if check.err != nil {
			return fmt.Errorf("%s arena: %w", check.kind, check.err)
		}
	}
	return nil
}
