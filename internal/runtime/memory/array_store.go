package memory

import (
	"fmt"
	"math"
	"sort"

	"github.com/JediWattson/gossamer/internal/runtime/ownership"
)

const (
	maxDenseArrayHoleGap = 32
	maxDenseArrayIndex   = 1 << 24
)

func (store *Store) AllocArray(owner ownership.OwnerID, regionID RegionID, length uint32) (Ref, error) {
	if store == nil {
		return Ref{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	ref, err := store.allocKindLocked(owner, regionID, HeapArray, false)
	if err != nil {
		return Ref{}, err
	}
	_, slot, _ := store.slotLocked(ref)
	slot.array().length = length
	return ref, nil
}

func (store *Store) DerefArray(owner ownership.OwnerID, ref Ref) (Array, error) {
	if store == nil {
		return Array{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return Array{}, err
	}
	if slot.Kind != HeapArray {
		return Array{}, typeError(ref, slot.Kind, HeapArray)
	}
	return store.cloneArraySnapshotLocked(slot.array()), nil
}

// ArrayLength returns the uint32 length of array without cloning its elements
// or own-property descriptors.
func (store *Store) ArrayLength(owner ownership.OwnerID, ref Ref) (uint32, error) {
	if store == nil {
		return 0, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return 0, err
	}
	if slot.Kind != HeapArray {
		return 0, typeError(ref, slot.Kind, HeapArray)
	}
	return slot.array().length, nil
}

func (store *Store) ArrayElement(owner ownership.OwnerID, array Ref, index uint32) (Value, bool, error) {
	if store == nil {
		return Value{}, false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, array)
	if err != nil {
		return Value{}, false, err
	}
	if slot.Kind != HeapArray {
		return Value{}, false, typeError(array, slot.Kind, HeapArray)
	}
	packed, present := arrayGetCompactLocked(slot.array(), index)
	if !present {
		return Value{}, false, nil
	}
	return store.unpackValueLocked(packed), true, nil
}

func (store *Store) SetArrayElement(owner ownership.OwnerID, array Ref, index uint32, value Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.setArrayElementLocked(owner, array, index, value, false)
}

func (store *Store) setArrayElementLocked(owner ownership.OwnerID, array Ref, index uint32, value Value, internal bool) error {
	if index == math.MaxUint32 {
		return fmt.Errorf("%w: %d cannot advance uint32 length", ErrInvalidIndex, index)
	}
	region, slot, err := store.writeSlotLocked(owner, array, internal)
	if err != nil {
		return err
	}
	if slot.Kind != HeapArray {
		return typeError(array, slot.Kind, HeapArray)
	}
	arr := slot.array()
	var old Value
	if oldPacked, present := arrayGetCompactLocked(arr, index); present {
		old = store.unpackValueLocked(oldPacked)
	}
	value, err = store.replaceValueLocked(owner, region, slot, old, value, internal)
	if err != nil {
		return err
	}
	packed := store.packValueLocked(value)
	denseLen := uint32(len(arr.dense))
	if index < denseLen {
		arr.dense[index] = packed
	} else if uint64(index) < maxDenseArrayIndex && index-denseLen <= maxDenseArrayHoleGap {
		newLen := int(index) + 1
		if cap(arr.dense) >= newLen {
			arr.dense = arr.dense[:newLen]
		} else {
			// Grow via append so repeated pushes get amortized slice capacity.
			for len(arr.dense) < newLen-1 {
				arr.dense = append(arr.dense, compactHole)
			}
			arr.dense = append(arr.dense, packed)
		}
		for fill := int(denseLen); fill < newLen-1; fill++ {
			arr.dense[fill] = compactHole
		}
		arr.dense[index] = packed
		if len(arr.sparse) > 0 && arr.sparse[0].index < uint32(newLen) {
			consumed := 0
			for consumed < len(arr.sparse) && arr.sparse[consumed].index < uint32(newLen) {
				entry := arr.sparse[consumed]
				if entry.index != index {
					arr.dense[entry.index] = entry.value
				}
				consumed++
			}
			copy(arr.sparse, arr.sparse[consumed:])
			clear(arr.sparse[len(arr.sparse)-consumed:])
			arr.sparse = arr.sparse[:len(arr.sparse)-consumed]
		}
	} else {
		position, present := sparseArrayPosition(arr.sparse, index)
		if present {
			arr.sparse[position].value = packed
		} else {
			arr.sparse = append(arr.sparse, sparseArrayElement{})
			copy(arr.sparse[position+1:], arr.sparse[position:])
			arr.sparse[position] = sparseArrayElement{index: index, value: packed}
		}
	}
	if next := index + 1; next > arr.length {
		arr.length = next
	}
	return nil
}

func (store *Store) DeleteArrayElement(owner ownership.OwnerID, array Ref, index uint32) (bool, error) {
	if store == nil {
		return false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.deleteArrayElementLocked(owner, array, index, false)
}

func (store *Store) deleteArrayElementLocked(owner ownership.OwnerID, array Ref, index uint32, internal bool) (bool, error) {
	region, slot, err := store.writeSlotLocked(owner, array, internal)
	if err != nil {
		return false, err
	}
	if slot.Kind != HeapArray {
		return false, typeError(array, slot.Kind, HeapArray)
	}
	arr := slot.array()
	if index < uint32(len(arr.dense)) {
		oldPacked := arr.dense[index]
		if oldPacked == compactHole {
			return false, nil
		}
		old := store.unpackValueLocked(oldPacked)
		if _, err := store.replaceValueLocked(owner, region, slot, old, Value{}, internal); err != nil {
			return false, err
		}
		arr.dense[index] = compactHole
		for len(arr.dense) > 0 && arr.dense[len(arr.dense)-1] == compactHole {
			arr.dense[len(arr.dense)-1] = 0
			arr.dense = arr.dense[:len(arr.dense)-1]
		}
		return true, nil
	}
	position, present := sparseArrayPosition(arr.sparse, index)
	if !present {
		return false, nil
	}
	old := store.unpackValueLocked(arr.sparse[position].value)
	if _, err := store.replaceValueLocked(owner, region, slot, old, Value{}, internal); err != nil {
		return false, err
	}
	copy(arr.sparse[position:], arr.sparse[position+1:])
	arr.sparse[len(arr.sparse)-1] = sparseArrayElement{}
	arr.sparse = arr.sparse[:len(arr.sparse)-1]
	return true, nil
}

func (store *Store) SetArrayLength(owner ownership.OwnerID, array Ref, length uint32) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.setArrayLengthLocked(owner, array, length, false)
}

func (store *Store) setArrayLengthLocked(owner ownership.OwnerID, array Ref, length uint32, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, array, internal)
	if err != nil {
		return err
	}
	if slot.Kind != HeapArray {
		return typeError(array, slot.Kind, HeapArray)
	}
	arr := slot.array()
	if length >= arr.length {
		arr.length = length
		return nil
	}
	firstSparseRemoved := sort.Search(len(arr.sparse), func(index int) bool {
		return arr.sparse[index].index >= length
	})
	var unlinked []Value
	if int(length) < len(arr.dense) {
		for index := int(length); index < len(arr.dense); index++ {
			if arr.dense[index] == compactHole {
				continue
			}
			old := store.unpackValueLocked(arr.dense[index])
			if _, err := store.replaceValueLocked(owner, region, slot, old, Value{}, internal); err != nil {
				for _, value := range unlinked {
					_, _ = store.replaceValueLocked(owner, region, slot, Value{}, value, true)
				}
				return err
			}
			unlinked = append(unlinked, old)
		}
	}
	for _, element := range arr.sparse[firstSparseRemoved:] {
		old := store.unpackValueLocked(element.value)
		if _, err := store.replaceValueLocked(owner, region, slot, old, Value{}, internal); err != nil {
			for _, value := range unlinked {
				_, _ = store.replaceValueLocked(owner, region, slot, Value{}, value, true)
			}
			return err
		}
		unlinked = append(unlinked, old)
	}
	if int(length) < len(arr.dense) {
		clear(arr.dense[length:])
		arr.dense = arr.dense[:length]
		for len(arr.dense) > 0 && arr.dense[len(arr.dense)-1] == compactHole {
			arr.dense[len(arr.dense)-1] = 0
			arr.dense = arr.dense[:len(arr.dense)-1]
		}
	}
	clear(arr.sparse[firstSparseRemoved:])
	arr.sparse = arr.sparse[:firstSparseRemoved]
	arr.length = length
	return nil
}

func arrayGetCompactLocked(arr *arrayStorage, index uint32) (compactValue, bool) {
	if index < uint32(len(arr.dense)) {
		packed := arr.dense[index]
		return packed, packed != compactHole
	}
	if len(arr.sparse) > 0 {
		position, present := sparseArrayPosition(arr.sparse, index)
		if present {
			return arr.sparse[position].value, true
		}
	}
	return 0, false
}

func sparseArrayPosition(elements []sparseArrayElement, index uint32) (int, bool) {
	position := sort.Search(len(elements), func(position int) bool {
		return elements[position].index >= index
	})
	return position, position < len(elements) && elements[position].index == index
}
