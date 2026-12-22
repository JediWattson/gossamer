package memory

import (
	"bytes"
	"fmt"
	"math"

	"github.com/JediWattson/gossamer/internal/runtime/ownership"
)

func (store *Store) AllocMap(owner ownership.OwnerID, regionID RegionID) (Ref, error) {
	if store == nil {
		return Ref{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.allocKindLocked(owner, regionID, HeapMap, false)
}

func (store *Store) DerefMap(owner ownership.OwnerID, ref Ref) (Map, error) {
	if store == nil {
		return Map{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return Map{}, err
	}
	if slot.Kind != HeapMap {
		return Map{}, typeError(ref, slot.Kind, HeapMap)
	}
	return store.cloneMapSnapshotLocked(*slot.nativeMap()), nil
}

// MapLen returns the entry count without cloning the map's backing slice. It
// is primarily used by low-frequency heap profiling and cache telemetry.
func (store *Store) MapLen(owner ownership.OwnerID, ref Ref) (int, error) {
	if store == nil {
		return 0, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return 0, err
	}
	if slot.Kind != HeapMap {
		return 0, typeError(ref, slot.Kind, HeapMap)
	}
	return len(slot.nativeMap().entries), nil
}

func (store *Store) MapSet(owner ownership.OwnerID, ref Ref, key, value Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.mapSetLocked(owner, ref, key, value, false)
}

func (store *Store) mapSetLocked(owner ownership.OwnerID, ref Ref, key, value Value, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, ref, internal)
	if err != nil {
		return err
	}
	if slot.Kind != HeapMap {
		return typeError(ref, slot.Kind, HeapMap)
	}
	key, err = store.prepareEscapingValueLocked(region, key, internal)
	if err != nil {
		return err
	}
	value, err = store.prepareEscapingValueLocked(region, value, internal)
	if err != nil {
		return err
	}
	if err := store.validateValueAccessLocked(owner, key, internal); err != nil {
		return err
	}
	index, err := store.findMapEntryLocked(slot, key)
	if err != nil {
		return err
	}
	if index >= 0 {
		old := store.unpackValueLocked(slot.nativeMap().entries[index].value)
		value, err = store.replaceValueLocked(owner, region, slot, old, value, internal)
		if err != nil {
			return err
		}
		slot.nativeMap().entries[index].value = store.packValueLocked(value)
		return nil
	}
	key, err = store.replaceValueLocked(owner, region, slot, Value{}, key, internal)
	if err != nil {
		return err
	}
	value, err = store.replaceValueLocked(owner, region, slot, Value{}, value, internal)
	if err != nil {
		_, _ = store.replaceValueLocked(owner, region, slot, key, Value{}, true)
		return err
	}
	slot.nativeMap().entries = append(slot.nativeMap().entries, compactMapEntry{
		key:   store.packValueLocked(key),
		value: store.packValueLocked(value),
	})
	return nil
}

func (store *Store) MapGet(owner ownership.OwnerID, ref Ref, key Value) (Value, bool, error) {
	if store == nil {
		return Value{}, false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return Value{}, false, err
	}
	if slot.Kind != HeapMap {
		return Value{}, false, typeError(ref, slot.Kind, HeapMap)
	}
	if err := store.validateValueAccessLocked(owner, key, false); err != nil {
		return Value{}, false, err
	}
	index, err := store.findMapEntryLocked(slot, key)
	if err != nil {
		return Value{}, false, err
	}
	if index < 0 {
		return Value{}, false, nil
	}
	return store.unpackValueLocked(slot.nativeMap().entries[index].value), true, nil
}

func (store *Store) MapDelete(owner ownership.OwnerID, ref Ref, key Value) (bool, error) {
	if store == nil {
		return false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	region, slot, err := store.writeSlotLocked(owner, ref, false)
	if err != nil {
		return false, err
	}
	if slot.Kind != HeapMap {
		return false, typeError(ref, slot.Kind, HeapMap)
	}
	if err := store.validateValueAccessLocked(owner, key, false); err != nil {
		return false, err
	}
	index, err := store.findMapEntryLocked(slot, key)
	if err != nil || index < 0 {
		return false, err
	}
	entry := slot.nativeMap().entries[index]
	entryKey := store.unpackValueLocked(entry.key)
	entryVal := store.unpackValueLocked(entry.value)
	if _, err := store.replaceValueLocked(owner, region, slot, entryKey, Value{}, false); err != nil {
		return false, err
	}
	if _, err := store.replaceValueLocked(owner, region, slot, entryVal, Value{}, false); err != nil {
		_, _ = store.replaceValueLocked(owner, region, slot, Value{}, entryKey, true)
		return false, err
	}
	entries := slot.nativeMap().entries
	copy(entries[index:], entries[index+1:])
	entries[len(entries)-1] = compactMapEntry{}
	slot.nativeMap().entries = entries[:len(entries)-1]
	return true, nil
}

func (store *Store) MapClear(owner ownership.OwnerID, ref Ref) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	region, slot, err := store.writeSlotLocked(owner, ref, false)
	if err != nil {
		return err
	}
	if slot.Kind != HeapMap {
		return typeError(ref, slot.Kind, HeapMap)
	}
	values := make([]Value, 0, len(slot.nativeMap().entries)*2)
	for _, entry := range slot.nativeMap().entries {
		if entry.key.isRef() {
			values = append(values, store.unpackValueLocked(entry.key))
		}
		if entry.value.isRef() {
			values = append(values, store.unpackValueLocked(entry.value))
		}
	}
	unlinked := make([]Value, 0, len(values))
	for _, value := range values {
		if _, err := store.replaceValueLocked(owner, region, slot, value, Value{}, false); err != nil {
			for index := len(unlinked) - 1; index >= 0; index-- {
				_, _ = store.replaceValueLocked(owner, region, slot, Value{}, unlinked[index], true)
			}
			return err
		}
		unlinked = append(unlinked, value)
	}
	slot.nativeMap().entries = nil
	return nil
}

func (store *Store) validateValueAccessLocked(owner ownership.OwnerID, value Value, internal bool) error {
	if !value.IsRef() {
		return nil
	}
	_, _, err := store.readSlotLocked(owner, value.Ref())
	if err != nil && internal {
		_, _, err = store.slotLocked(value.Ref())
	}
	return err
}

func (store *Store) findMapEntryLocked(slot *Slot, key Value) (int, error) {
	for index, entry := range slot.nativeMap().entries {
		equal, err := store.sameValueZeroLocked(store.unpackValueLocked(entry.key), key)
		if err != nil {
			return -1, err
		}
		if equal {
			return index, nil
		}
	}
	return -1, nil
}

func (store *Store) sameValueZeroLocked(left, right Value) (bool, error) {
	if left.Kind() != right.Kind() {
		return false, nil
	}
	switch left.Kind() {
	case ValueUndefined, ValueNull:
		return true, nil
	case ValueBool:
		return left.Bool() == right.Bool(), nil
	case ValueNumber:
		return left.Number() == right.Number() || (math.IsNaN(left.Number()) && math.IsNaN(right.Number())), nil
	case ValueReference:
		if left.Ref() == right.Ref() {
			return true, nil
		}
		_, leftSlot, err := store.slotLocked(left.Ref())
		if err != nil {
			return false, err
		}
		_, rightSlot, err := store.slotLocked(right.Ref())
		if err != nil {
			return false, err
		}
		if leftSlot.Kind != rightSlot.Kind {
			return false, nil
		}
		switch leftSlot.Kind {
		case HeapString:
			return leftSlot.stringObject().Text == rightSlot.stringObject().Text, nil
		case HeapBigInt:
			return leftSlot.bigInt().Negative == rightSlot.bigInt().Negative && bytes.Equal(leftSlot.bigInt().Magnitude, rightSlot.bigInt().Magnitude), nil
		case HeapSymbol:
			return leftSlot.symbol().ID == rightSlot.symbol().ID, nil
		default:
			return false, nil
		}
	default:
		return false, nil
	}
}
