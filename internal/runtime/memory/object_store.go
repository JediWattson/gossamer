package memory

import (
	"fmt"

	"github.com/JediWattson/gossamer/internal/runtime/ownership"
)

// AllocObject creates an empty native object with a null prototype.
func (store *Store) AllocObject(owner ownership.OwnerID, regionID RegionID) (Ref, error) {
	if store == nil {
		return Ref{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	ref, err := store.allocKindLocked(owner, regionID, HeapObject, false)
	if err != nil {
		return Ref{}, err
	}
	_, slot, _ := store.slotLocked(ref)
	slot.object().header.prototype = compactNull
	return ref, nil
}

func (store *Store) DerefObject(owner ownership.OwnerID, ref Ref) (Object, error) {
	if store == nil {
		return Object{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return Object{}, err
	}
	if slot.Kind != HeapObject {
		return Object{}, typeError(ref, slot.Kind, HeapObject)
	}
	return store.cloneObjectSnapshotLocked(*slot.object()), nil
}

// DerefObjectHeader returns the prototype and named own properties for any
// JavaScript object-like payload.
func (store *Store) DerefObjectHeader(owner ownership.OwnerID, ref Ref) (ObjectHeader, error) {
	if store == nil {
		return ObjectHeader{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return ObjectHeader{}, err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return ObjectHeader{}, objectHeaderTypeError(ref, slot.Kind)
	}
	return store.snapshotObjectHeaderLocked(*header), nil
}

// CheckObjectLike validates that ref is an accessible object-like payload
// without materializing a defensive ObjectHeader snapshot.
func (store *Store) CheckObjectLike(owner ownership.OwnerID, ref Ref) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return err
	}
	if _, ok := objectHeaderForSlot(slot); !ok {
		return objectHeaderTypeError(ref, slot.Kind)
	}
	return nil
}

// ObjectPrototype returns the direct prototype Value of any object-like payload
// without cloning its own properties.
func (store *Store) ObjectPrototype(owner ownership.OwnerID, ref Ref) (Value, error) {
	if store == nil {
		return Value{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return Value{}, err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return Value{}, objectHeaderTypeError(ref, slot.Kind)
	}
	return store.unpackValueLocked(header.prototype), nil
}

// SetPrototype replaces object's direct prototype. The value must be null or
// reference another native Object.
func (store *Store) SetPrototype(owner ownership.OwnerID, object Ref, prototype Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.setPrototypeLocked(owner, object, prototype, false)
}

func (store *Store) setPrototypeLocked(owner ownership.OwnerID, object Ref, prototype Value, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, object, internal)
	if err != nil {
		return err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return objectHeaderTypeError(object, slot.Kind)
	}
	if header.immutablePrototype() && !internal {
		currentPrototype := store.unpackValueLocked(header.prototype)
		if prototype == currentPrototype {
			return nil
		}
		return fmt.Errorf("%w: immutable Object prototype", ErrReadOnlyProperty)
	}
	if prototype.Kind() != ValueNull {
		if !prototype.IsRef() {
			return fmt.Errorf("%w: Object prototype must be null or an Object Ref", ErrTypeMismatch)
		}
		_, prototypeSlot, lookupErr := store.slotLocked(prototype.Ref())
		if lookupErr != nil {
			return lookupErr
		}
		if _, ok := objectHeaderForSlot(prototypeSlot); !ok {
			return objectHeaderTypeError(prototype.Ref(), prototypeSlot.Kind)
		}
		if err := store.rejectPrototypeCycleLocked(object, prototype.Ref()); err != nil {
			return err
		}
	}
	prototype, err = store.replaceValueLocked(owner, region, slot, store.unpackValueLocked(header.prototype), prototype, internal)
	if err != nil {
		return err
	}
	header.prototype = store.packValueLocked(prototype)
	return nil
}

// SetObjectIntegrity applies the storage flags needed by exotic immutable
// objects after their initial properties and prototype have been installed.
func (store *Store) SetObjectIntegrity(owner ownership.OwnerID, object Ref, nonExtensible, immutablePrototype bool) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.setObjectIntegrityLocked(owner, object, nonExtensible, immutablePrototype, false)
}

func (store *Store) setObjectIntegrityLocked(owner ownership.OwnerID, object Ref, nonExtensible, immutablePrototype, internal bool) error {
	_, slot, err := store.writeSlotLocked(owner, object, internal)
	if err != nil {
		return err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return objectHeaderTypeError(object, slot.Kind)
	}
	header.setIntegrity(nonExtensible, immutablePrototype)
	return nil
}

// SetProperty inserts or replaces an own property. Name must reference a
// native String or Symbol. Equal String contents address the same property;
// Symbols address properties by semantic identity even after graph copying.
func (store *Store) SetProperty(owner ownership.OwnerID, object, name Ref, value Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.setPropertyLocked(owner, object, name, value, false)
}

func (store *Store) setPropertyLocked(owner ownership.OwnerID, object, name Ref, value Value, internal bool) error {
	_, slot, err := store.writeSlotLocked(owner, object, internal)
	if err != nil {
		return err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return objectHeaderTypeError(object, slot.Kind)
	}
	key, err := store.propertyKeyLocked(name)
	if err != nil {
		return err
	}
	index, err := store.findPropertyLocked(slot, key)
	if err != nil {
		return err
	}
	if index >= 0 {
		shape := store.shapeAt(header.shape)
		prop := shape.props[index]
		if prop.kind() == PropertyAccessor {
			return fmt.Errorf("%w: %s", ErrAccessorProperty, key)
		}
		if !prop.writable() && !internal {
			return fmt.Errorf("%w: %s", ErrReadOnlyProperty, key)
		}
		previous := store.propertyFromShapeLocked(*header, prop)
		descriptor := previous
		descriptor.Name = Ref{}
		descriptor.SetValue(value)
		return store.definePropertyLocked(owner, object, name, descriptor, internal)
	}
	return store.definePropertyLocked(owner, object, name, DataProperty(value, true, true, true), internal)
}

// DefineProperty creates or replaces an own data/accessor descriptor. Getter
// and setter values must be Undefined or Function Refs.
func (store *Store) DefineProperty(owner ownership.OwnerID, object, name Ref, descriptor Property) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.definePropertyLocked(owner, object, name, descriptor, false)
}

func (store *Store) definePropertyLocked(owner ownership.OwnerID, object, name Ref, descriptor Property, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, object, internal)
	if err != nil {
		return err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return objectHeaderTypeError(object, slot.Kind)
	}
	key, err := store.propertyKeyLocked(name)
	if err != nil {
		return err
	}
	descriptor.Name = Ref{}
	if descriptor.Kind == PropertyAccessor {
		descriptor.Writable = false
	}
	if err := store.validatePropertyDescriptorLocked(descriptor); err != nil {
		return err
	}
	index, err := store.findPropertyLocked(slot, key)
	if err != nil {
		return err
	}
	if index >= 0 {
		shape := store.shapeAt(header.shape)
		prop := shape.props[index]
		previous := store.propertyFromShapeLocked(*header, prop)
		if !internal {
			if err := compatiblePropertyDescriptor(previous, descriptor); err != nil {
				return fmt.Errorf("%w: %s", err, key)
			}
		}
		prepared, err := store.replacePropertyValuesLocked(owner, region, slot, previous, descriptor, internal)
		if err != nil {
			return err
		}
		newFlags := packShapePropertyFlags(descriptor)
		var packed [2]compactValue
		if descriptor.Kind == PropertyData {
			packed[0] = store.packValueLocked(prepared.Value())
		} else {
			packed[0] = store.packValueLocked(prepared.Getter())
			packed[1] = store.packValueLocked(prepared.Setter())
		}
		if newFlags == prop.flags {
			header.values[prop.offset] = packed[0]
			if newFlags&shapePropAccessor != 0 {
				header.values[prop.offset+1] = packed[1]
			}
			return nil
		}
		store.rebuildObjectHeaderShapeLocked(header, -1, index, newFlags, packed)
		return nil
	}
	if header.nonExtensible() && !internal {
		return fmt.Errorf("%w: Object is not extensible", ErrReadOnlyProperty)
	}
	newFlags := packShapePropertyFlags(descriptor)
	canonicalName := store.canonicalPropertyNameForTransitionLocked(owner, region, header.shape, name, key, newFlags)
	preparedName, err := store.replaceValueLocked(owner, region, slot, Value{}, RefValue(canonicalName), internal)
	if err != nil {
		return err
	}
	prepared, err := store.replacePropertyValuesLocked(owner, region, slot, Property{}, descriptor, internal)
	if err != nil {
		_, _ = store.replaceValueLocked(owner, region, slot, preparedName, Value{}, true)
		return err
	}
	header.shape = store.transitionShapeLocked(header.shape, preparedName.Ref(), key, newFlags)
	if descriptor.Kind == PropertyData {
		header.values = append(header.values, store.packValueLocked(prepared.Value()))
	} else {
		header.values = append(header.values, store.packValueLocked(prepared.Getter()), store.packValueLocked(prepared.Setter()))
	}
	return nil
}

func (store *Store) validatePropertyDescriptorLocked(descriptor Property) error {
	switch descriptor.Kind {
	case PropertyData:
		if descriptor.values[1].Kind() != ValueUndefined {
			return fmt.Errorf("%w: data property retains accessor state", ErrTypeMismatch)
		}
	case PropertyAccessor:
		for _, callable := range []Value{descriptor.Getter(), descriptor.Setter()} {
			if callable.Kind() == ValueUndefined {
				continue
			}
			if !callable.IsRef() {
				return fmt.Errorf("%w: accessor must be Undefined or a Function Ref", ErrTypeMismatch)
			}
			_, callableSlot, err := store.slotLocked(callable.Ref())
			if err != nil {
				return err
			}
			if callableSlot.Kind != HeapFunction {
				return typeError(callable.Ref(), callableSlot.Kind, HeapFunction)
			}
		}
	default:
		return fmt.Errorf("%w: property descriptor kind %d", ErrTypeMismatch, descriptor.Kind)
	}
	return nil
}

func compatiblePropertyDescriptor(previous, next Property) error {
	if previous.Configurable {
		return nil
	}
	if next.Configurable || next.Enumerable != previous.Enumerable || next.Kind != previous.Kind {
		return ErrNonConfigurable
	}
	if previous.Kind == PropertyData && !previous.Writable {
		if next.Writable || next.Value() != previous.Value() {
			return ErrReadOnlyProperty
		}
	}
	if previous.Kind == PropertyAccessor && (next.Getter() != previous.Getter() || next.Setter() != previous.Setter()) {
		return ErrNonConfigurable
	}
	return nil
}

func (store *Store) replacePropertyValuesLocked(owner ownership.OwnerID, region *Region, slot *Slot, previous, next Property, internal bool) (Property, error) {
	oldValues := [3]Value{previous.Value(), previous.Getter(), previous.Setter()}
	newValues := [3]Value{next.Value(), next.Getter(), next.Setter()}
	var prepared [3]Value
	for index := range newValues {
		value, err := store.replaceValueLocked(owner, region, slot, oldValues[index], newValues[index], internal)
		if err != nil {
			for rollback := index - 1; rollback >= 0; rollback-- {
				_, _ = store.replaceValueLocked(owner, region, slot, prepared[rollback], oldValues[rollback], true)
			}
			return Property{}, err
		}
		prepared[index] = value
	}
	if next.Kind == PropertyData {
		next.SetValue(prepared[0])
	} else {
		next.SetGetter(prepared[1])
		next.SetSetter(prepared[2])
	}
	return next, nil
}

func (store *Store) GetOwnProperty(owner ownership.OwnerID, object, name Ref) (Value, bool, error) {
	property, found, err := store.GetOwnPropertyDescriptor(owner, object, name)
	if err != nil || !found {
		return Value{}, found, err
	}
	if property.Kind != PropertyData {
		return Value{}, true, ErrAccessorProperty
	}
	return property.Value(), true, nil
}

func (store *Store) GetOwnPropertyDescriptor(owner ownership.OwnerID, object, name Ref) (Property, bool, error) {
	if store == nil {
		return Property{}, false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, object)
	if err != nil {
		return Property{}, false, err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return Property{}, false, objectHeaderTypeError(object, slot.Kind)
	}
	key, err := store.propertyKeyLocked(name)
	if err != nil {
		return Property{}, false, err
	}
	index, err := store.findPropertyLocked(slot, key)
	if err != nil {
		return Property{}, false, err
	}
	if index < 0 {
		return Property{}, false, nil
	}
	return store.propertyFromShapeLocked(*header, store.shapeAt(header.shape).props[index]), true, nil
}

// ResolvePropertyDescriptor returns the nearest named descriptor and the
// object-like Ref that owns it. The entire prototype walk happens under one
// Store lock and reads descriptors in place, avoiding a cloned Properties
// slice for every miss. No result is cached across calls: prototype mutation
// and own-property shadowing are therefore immediately visible.
func (store *Store) ResolvePropertyDescriptor(owner ownership.OwnerID, object, name Ref) (Ref, Property, bool, error) {
	if store == nil {
		return Ref{}, Property{}, false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()

	_, slot, err := store.readSlotLocked(owner, object)
	if err != nil {
		return Ref{}, Property{}, false, err
	}
	if _, ok := objectHeaderForSlot(slot); !ok {
		return Ref{}, Property{}, false, objectHeaderTypeError(object, slot.Kind)
	}
	key, err := store.propertyKeyLocked(name)
	if err != nil {
		return Ref{}, Property{}, false, err
	}

	current := object
	for visited := uint64(1); ; visited++ {
		header, ok := objectHeaderForSlot(slot)
		if !ok {
			return Ref{}, Property{}, false, objectHeaderTypeError(current, slot.Kind)
		}
		index, lookupErr := store.findPropertyLocked(slot, key)
		if lookupErr != nil {
			return Ref{}, Property{}, false, lookupErr
		}
		if index >= 0 {
			return current, store.propertyFromShapeLocked(*header, store.shapeAt(header.shape).props[index]), true, nil
		}
		prototype := store.unpackValueLocked(header.prototype)
		if prototype.Kind() == ValueNull {
			return Ref{}, Property{}, false, nil
		}
		if !prototype.IsRef() {
			return Ref{}, Property{}, false, fmt.Errorf("%w: Object prototype has kind %d", ErrTypeMismatch, prototype.Kind())
		}
		if visited >= store.stats.LiveSlots {
			return Ref{}, Property{}, false, ErrPrototypeCycle
		}
		current = prototype.Ref()
		_, slot, err = store.readSlotLocked(owner, current)
		if err != nil {
			return Ref{}, Property{}, false, err
		}
	}
}

func (store *Store) DeleteProperty(owner ownership.OwnerID, object, name Ref) (bool, error) {
	if store == nil {
		return false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	region, slot, err := store.writeSlotLocked(owner, object, false)
	if err != nil {
		return false, err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return false, objectHeaderTypeError(object, slot.Kind)
	}
	key, err := store.propertyKeyLocked(name)
	if err != nil {
		return false, err
	}
	index, err := store.findPropertyLocked(slot, key)
	if err != nil || index < 0 {
		return false, err
	}
	shape := store.shapeAt(header.shape)
	prop := shape.props[index]
	if !prop.configurable() {
		return false, nil
	}
	property := store.propertyFromShapeLocked(*header, prop)
	if _, err := store.replaceValueLocked(owner, region, slot, RefValue(property.Name), Value{}, false); err != nil {
		return false, err
	}
	for _, value := range []Value{property.Value(), property.Getter(), property.Setter()} {
		if _, err := store.replaceValueLocked(owner, region, slot, value, Value{}, false); err != nil {
			return false, err
		}
	}
	store.rebuildObjectHeaderShapeLocked(header, index, -1, 0, [2]compactValue{})
	return true, nil
}

func (store *Store) rejectPrototypeCycleLocked(object, prototype Ref) error {
	seen := make(map[Ref]struct{})
	current := prototype
	for {
		if current == object {
			return fmt.Errorf("%w: %s -> %s", ErrPrototypeCycle, object, prototype)
		}
		if _, duplicate := seen[current]; duplicate {
			return ErrPrototypeCycle
		}
		seen[current] = struct{}{}
		_, slot, err := store.slotLocked(current)
		if err != nil {
			return err
		}
		header, ok := objectHeaderForSlot(slot)
		if !ok {
			return objectHeaderTypeError(current, slot.Kind)
		}
		if header.prototype == compactNull {
			return nil
		}
		next := store.unpackValueLocked(header.prototype)
		if !next.IsRef() {
			return fmt.Errorf("%w: Object prototype has kind %d", ErrTypeMismatch, next.Kind())
		}
		current = next.Ref()
	}
}

func (store *Store) stringTextLocked(owner ownership.OwnerID, ref Ref, internal bool) (string, error) {
	_, slot, err := store.slotLocked(ref)
	if err != nil {
		return "", err
	}
	if slot.Kind != HeapString {
		return "", typeError(ref, slot.Kind, HeapString)
	}
	return slot.stringObject().Text, nil
}

type propertyKey struct {
	kind   HeapKind
	text   string
	symbol SymbolID
}

func (key propertyKey) String() string {
	if key.kind == HeapSymbol {
		return fmt.Sprintf("Symbol(%d)", key.symbol)
	}
	return fmt.Sprintf("%q", key.text)
}

func (store *Store) propertyKeyLocked(ref Ref) (propertyKey, error) {
	_, slot, err := store.slotLocked(ref)
	if err != nil {
		return propertyKey{}, err
	}
	switch slot.Kind {
	case HeapString:
		return propertyKey{kind: HeapString, text: slot.stringObject().Text}, nil
	case HeapSymbol:
		return propertyKey{kind: HeapSymbol, symbol: slot.symbol().ID}, nil
	default:
		return propertyKey{}, fmt.Errorf("%w: property key %s is a %s, want String or Symbol", ErrTypeMismatch, ref, slot.Kind)
	}
}

func (store *Store) findPropertyLocked(slot *Slot, key propertyKey) (int, error) {
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return -1, objectHeaderTypeError(Ref{}, slot.Kind)
	}
	return store.findShapePropertyLocked(header, key)
}

// ProtoPropertyIC caches a 1-hop inherited data property lookup on an
// execution-confined inline-cache slot.
type ProtoPropertyIC struct {
	Valid         bool
	ReceiverShape uint32
	HolderRef     Ref
	HolderShape   uint32
	PropIndex     uint32
}

// ProxyPair checks whether ref is an internal Proxy HeapObject and returns its
// target and handler Values in a single Store lock acquisition. Non-Proxy
// objects short-circuit in O(1) via their shape's hasInternalProxy bit.
func (store *Store) ProxyPair(owner ownership.OwnerID, ref Ref, targetName, handlerName string) (Value, Value, bool, error) {
	if store == nil {
		return Value{}, Value{}, false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil || slot.Kind != HeapObject {
		return Value{}, Value{}, false, err
	}
	header := &slot.object().header
	if !store.shapeAt(header.shape).hasInternalProxy {
		return Value{}, Value{}, false, nil
	}
	tIndex, err := store.findShapePropertyLocked(header, propertyKey{kind: HeapString, text: targetName})
	if err != nil || tIndex < 0 {
		return Value{}, Value{}, false, err
	}
	hIndex, err := store.findShapePropertyLocked(header, propertyKey{kind: HeapString, text: handlerName})
	if err != nil || hIndex < 0 {
		return Value{}, Value{}, false, err
	}
	shape := store.shapeAt(header.shape)
	tProp := shape.props[tIndex]
	hProp := shape.props[hIndex]
	if tProp.kind() != PropertyData || hProp.kind() != PropertyData {
		return Value{}, Value{}, false, nil
	}
	return store.unpackValueLocked(header.values[tProp.offset]),
		store.unpackValueLocked(header.values[hProp.offset]),
		true,
		nil
}

// TryGetPropertyIC resolves own and inherited data properties on ordinary
// non-Proxy objects under a single Store lock, consulting and updating ownHint
// (shapeID:32 | (propIndex+1):32) and protoHint (1-hop prototype cache).
// When handled is false, callers fall back to full generic property resolution
// (Proxy traps, accessors, indexed elements, interceptors, and miss hooks).
func (store *Store) TryGetPropertyIC(
	owner ownership.OwnerID,
	baseRef, keyRef Ref,
	ownHint uint64,
	protoHint *ProtoPropertyIC,
) (Value, bool, uint64, bool, error) {
	if store == nil {
		return Value{}, false, ownHint, true, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()

	_, slot, err := store.readSlotLocked(owner, baseRef)
	if err != nil {
		return Value{}, false, ownHint, true, err
	}
	switch slot.Kind {
	case HeapObject, HeapFunction, HeapPromise, HeapMap, HeapSet, HeapIterator, HeapArray:
	default:
		return Value{}, false, ownHint, false, nil
	}
	_, keySlot, keyErr := store.readSlotLocked(owner, keyRef)
	if keyErr != nil {
		return Value{}, false, ownHint, true, keyErr
	}
	if keySlot.Kind != HeapString && keySlot.Kind != HeapSymbol {
		return Value{}, false, ownHint, false, nil
	}
	if slot.Kind == HeapArray && keySlot.Kind == HeapString {
		text := keySlot.stringObject().Text
		if text == "length" {
			return NumberValue(float64(slot.array().length)), true, ownHint, true, nil
		}
		if len(text) > 0 && text[0] >= '0' && text[0] <= '9' {
			return Value{}, false, ownHint, false, nil
		}
	}

	header, _ := objectHeaderForSlot(slot)
	baseShape := store.shapeAt(header.shape)
	if baseShape.hasInternalProxy {
		return Value{}, false, ownHint, false, nil
	}

	if ownHint != 0 {
		hintShape := uint32(ownHint >> 32)
		hintIndex := uint32(ownHint) - 1
		if header.shape == hintShape && uint64(hintIndex) < uint64(len(baseShape.props)) {
			prop := baseShape.props[hintIndex]
			if prop.kind() == PropertyData && store.shapePropMatchesKeySlotLocked(prop, keyRef, keySlot) {
				return store.unpackValueLocked(header.values[prop.offset]), true, ownHint, true, nil
			}
		}
	}

	if protoHint != nil && protoHint.Valid && protoHint.ReceiverShape == header.shape && header.prototype != compactNull {
		if store.unpackRefLocked(header.prototype) == protoHint.HolderRef {
			if _, holderSlot, hErr := store.readSlotLocked(owner, protoHint.HolderRef); hErr == nil {
				if holderHeader, hOK := objectHeaderForSlot(holderSlot); hOK && holderHeader.shape == protoHint.HolderShape {
					holderShape := store.shapeAt(holderHeader.shape)
					if uint64(protoHint.PropIndex) < uint64(len(holderShape.props)) {
						prop := holderShape.props[protoHint.PropIndex]
						if prop.kind() == PropertyData && store.shapePropMatchesKeySlotLocked(prop, keyRef, keySlot) {
							return store.unpackValueLocked(holderHeader.values[prop.offset]), true, ownHint, true, nil
						}
					}
				}
			}
		}
	}

	key := propertyKeyFromValidSlot(keySlot)
	ownIndex, findErr := store.findShapePropertyLocked(header, key)
	if findErr != nil {
		return Value{}, false, ownHint, true, findErr
	}
	if ownIndex >= 0 {
		prop := store.shapeAt(header.shape).props[ownIndex]
		if prop.kind() != PropertyData {
			return Value{}, false, ownHint, false, nil
		}
		filled := (uint64(header.shape) << 32) | uint64(uint32(ownIndex)+1)
		return store.unpackValueLocked(header.values[prop.offset]), true, filled, true, nil
	}

	curHeader := header
	for hops, visited := 1, uint64(1); ; hops++ {
		if curHeader.prototype == compactNull {
			return Value{}, false, ownHint, false, nil
		}
		protoVal := store.unpackValueLocked(curHeader.prototype)
		if !protoVal.IsRef() {
			return Value{}, false, ownHint, true, fmt.Errorf("%w: Object prototype has kind %d", ErrTypeMismatch, protoVal.Kind())
		}
		if visited >= store.stats.LiveSlots {
			return Value{}, false, ownHint, true, ErrPrototypeCycle
		}
		visited++
		curRef := protoVal.Ref()
		_, curSlot, pErr := store.readSlotLocked(owner, curRef)
		if pErr != nil {
			return Value{}, false, ownHint, true, pErr
		}
		nextHeader, ok := objectHeaderForSlot(curSlot)
		if !ok {
			return Value{}, false, ownHint, true, objectHeaderTypeError(curRef, curSlot.Kind)
		}
		pIndex, pFindErr := store.findShapePropertyLocked(nextHeader, key)
		if pFindErr != nil {
			return Value{}, false, ownHint, true, pFindErr
		}
		if pIndex >= 0 {
			prop := store.shapeAt(nextHeader.shape).props[pIndex]
			if prop.kind() != PropertyData {
				return Value{}, false, ownHint, false, nil
			}
			if hops == 1 && protoHint != nil {
				*protoHint = ProtoPropertyIC{
					Valid:         true,
					ReceiverShape: header.shape,
					HolderRef:     curRef,
					HolderShape:   nextHeader.shape,
					PropIndex:     uint32(pIndex),
				}
			}
			return store.unpackValueLocked(nextHeader.values[prop.offset]), true, ownHint, true, nil
		}
		curHeader = nextHeader
	}
}

// SetOwnPropertyIC accelerates OpSetOwnPropertyConstant object-literal field
// definitions using a packed (fromShape:32 | toShape:32) transition hint.
func (store *Store) SetOwnPropertyIC(owner ownership.OwnerID, object, name Ref, value Value, transitionHint uint64) (uint64, error) {
	if store == nil {
		return transitionHint, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()

	region, slot, err := store.writeSlotLocked(owner, object, false)
	if err != nil {
		return transitionHint, err
	}
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return transitionHint, objectHeaderTypeError(object, slot.Kind)
	}

	toShape := uint32(transitionHint)
	fromShape := uint32(transitionHint >> 32)
	const defaultDataFlags = shapePropWritable | shapePropEnumerable | shapePropConfigurable
	if toShape != 0 && header.shape == fromShape && !header.nonExtensible() &&
		uint64(toShape) < uint64(len(store.shapes)) && uint64(fromShape) < uint64(len(store.shapes)) {
		src := &store.shapes[fromShape]
		dst := &store.shapes[toShape]
		if dst.parent == fromShape && len(dst.props) == len(src.props)+1 {
			added := dst.props[len(src.props)]
			if added.flags == defaultDataFlags {
				_, nameSlot, nameErr := store.slotLocked(name)
				if nameErr != nil {
					return transitionHint, nameErr
				}
				if (nameSlot.Kind == HeapString || nameSlot.Kind == HeapSymbol) &&
					store.shapePropMatchesKeySlotLocked(added, name, nameSlot) &&
					!store.shapeHasDeadNameLocked(toShape) {
					prefixMatch := true
					for i := range src.props {
						if dst.props[i].name != src.props[i].name {
							prefixMatch = false
							break
						}
					}
					candRegion, live := store.livePropertyKeyRegionLocked(added.name)
					compat := live && (added.name == name ||
						added.name.Region == name.Region ||
						(name.Region == region.ID &&
							candRegion.State == RegionPrivate &&
							candRegion.Owner == owner &&
							candRegion.Lifetime >= region.Lifetime))
					if prefixMatch && compat {
						preparedName, linkErr := store.replaceValueLocked(owner, region, slot, Value{}, RefValue(added.name), false)
						if linkErr != nil {
							return transitionHint, linkErr
						}
						if preparedName.Ref() == added.name {
							preparedVal, valErr := store.replaceValueLocked(owner, region, slot, Value{}, value, false)
							if valErr != nil {
								_, _ = store.replaceValueLocked(owner, region, slot, preparedName, Value{}, true)
								return transitionHint, valErr
							}
							header.shape = toShape
							header.values = append(header.values, store.packValueLocked(preparedVal))
							return transitionHint, nil
						}
						_, _ = store.replaceValueLocked(owner, region, slot, preparedName, Value{}, true)
					}
				}
			}
		}
	}

	prevShape := header.shape
	if err := store.setPropertyLocked(owner, object, name, value, false); err != nil {
		return transitionHint, err
	}
	if header.shape != prevShape {
		return (uint64(prevShape) << 32) | uint64(header.shape), nil
	}
	return transitionHint, nil
}

// TrySetPropertyIC updates an existing own data property on an ordinary
// non-Proxy object in a single Store lock acquisition using ownHint
// (shapeID:32 | (propIndex+1):32). When handled is false, callers fall back to
// full generic property assignment.
func (store *Store) TrySetPropertyIC(owner ownership.OwnerID, baseRef, keyRef Ref, value Value, ownHint uint64) (uint64, bool, error) {
	if store == nil {
		return ownHint, true, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()

	_, slot, err := store.readSlotLocked(owner, baseRef)
	if err != nil {
		return ownHint, true, err
	}
	switch slot.Kind {
	case HeapObject, HeapFunction, HeapPromise, HeapMap, HeapSet, HeapError, HeapIterator:
	default:
		return ownHint, false, nil
	}
	_, keySlot, keyErr := store.readSlotLocked(owner, keyRef)
	if keyErr != nil {
		return ownHint, true, keyErr
	}
	if keySlot.Kind != HeapString && keySlot.Kind != HeapSymbol {
		return ownHint, false, nil
	}
	header, _ := objectHeaderForSlot(slot)
	shape := store.shapeAt(header.shape)
	if shape.hasInternalProxy {
		return ownHint, false, nil
	}

	index := -1
	if ownHint != 0 {
		hintShape := uint32(ownHint >> 32)
		hintIndex := uint32(ownHint) - 1
		if header.shape == hintShape && uint64(hintIndex) < uint64(len(shape.props)) {
			if store.shapePropMatchesKeySlotLocked(shape.props[hintIndex], keyRef, keySlot) {
				index = int(hintIndex)
			}
		}
	}
	if index < 0 {
		foundIdx, findErr := store.findShapePropertyLocked(header, propertyKeyFromValidSlot(keySlot))
		if findErr != nil {
			return ownHint, true, findErr
		}
		index = foundIdx
	}
	if index < 0 {
		return ownHint, false, nil
	}

	prop := store.shapeAt(header.shape).props[index]
	if prop.kind() != PropertyData {
		return ownHint, false, nil
	}
	if !prop.writable() {
		return ownHint, true, fmt.Errorf("%w: %s", ErrReadOnlyProperty, prop.key)
	}
	region, wSlot, wErr := store.writeSlotLocked(owner, baseRef, false)
	if wErr != nil {
		return ownHint, true, wErr
	}
	wHeader, _ := objectHeaderForSlot(wSlot)
	filled := (uint64(wHeader.shape) << 32) | uint64(uint32(index)+1)
	oldVal := store.unpackValueLocked(wHeader.values[prop.offset])
	if oldVal == value {
		return filled, true, nil
	}
	preparedVal, repErr := store.replaceValueLocked(owner, region, wSlot, oldVal, value, false)
	if repErr != nil {
		return filled, true, repErr
	}
	wHeader.values[prop.offset] = store.packValueLocked(preparedVal)
	return filled, true, nil
}
