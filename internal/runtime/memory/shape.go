package memory

import "fmt"

const (
	objectHeaderNonExtensible uint8 = 1 << iota
	objectHeaderImmutablePrototype
)

// objectHeader is the compact 40-byte internal object identity carried by every
// property-bearing heap payload. Named properties live in shared Store shapes;
// per-object storage holds only the 8-byte prototype, property slot values in
// packed 8-byte compactValue elements, a 32-bit shape ID, and integrity bits.
type objectHeader struct {
	prototype compactValue
	values    []compactValue
	shape     uint32
	flags     uint8
}

func (header objectHeader) nonExtensible() bool {
	return header.flags&objectHeaderNonExtensible != 0
}

func (header objectHeader) immutablePrototype() bool {
	return header.flags&objectHeaderImmutablePrototype != 0
}

func (header *objectHeader) setIntegrity(nonExtensible, immutablePrototype bool) {
	var flags uint8
	if nonExtensible {
		flags |= objectHeaderNonExtensible
	}
	if immutablePrototype {
		flags |= objectHeaderImmutablePrototype
	}
	header.flags = flags
}

const (
	shapePropAccessor     uint8 = 1 << 0
	shapePropWritable     uint8 = 1 << 1
	shapePropEnumerable   uint8 = 1 << 2
	shapePropConfigurable uint8 = 1 << 3
)

type shapeProperty struct {
	name   Ref
	key    propertyKey
	offset uint32
	flags  uint8
}

func (prop shapeProperty) kind() PropertyKind {
	if prop.flags&shapePropAccessor != 0 {
		return PropertyAccessor
	}
	return PropertyData
}

func (prop shapeProperty) writable() bool     { return prop.flags&shapePropWritable != 0 }
func (prop shapeProperty) enumerable() bool   { return prop.flags&shapePropEnumerable != 0 }
func (prop shapeProperty) configurable() bool { return prop.flags&shapePropConfigurable != 0 }

func (prop shapeProperty) valueCount() uint32 {
	if prop.flags&shapePropAccessor != 0 {
		return 2
	}
	return 1
}

type shapeTransitionKey struct {
	name  Ref
	flags uint8
}

// objectShape describes the shared property layout for objects following the
// same property addition sequence. Shapes are append-only once created except
// for outgoing transitions and a lazily materialized lookup map.
type objectShape struct {
	parent      uint32
	slotCount   uint32
	props       []shapeProperty
	transitions map[shapeTransitionKey]uint32
	lookup      map[propertyKey]uint32
}

var emptyObjectShape objectShape

func packShapePropertyFlags(descriptor Property) uint8 {
	var flags uint8
	if descriptor.Kind == PropertyAccessor {
		flags |= shapePropAccessor
	} else if descriptor.Writable {
		flags |= shapePropWritable
	}
	if descriptor.Enumerable {
		flags |= shapePropEnumerable
	}
	if descriptor.Configurable {
		flags |= shapePropConfigurable
	}
	return flags
}

func (store *Store) ensureShapesInitializedLocked() {
	if len(store.shapes) == 0 {
		store.shapes = append(store.shapes, objectShape{})
	}
}

func (store *Store) shapeAt(id uint32) *objectShape {
	if store == nil || uint64(id) >= uint64(len(store.shapes)) {
		return &emptyObjectShape
	}
	return &store.shapes[id]
}

func (store *Store) transitionShapeLocked(parentID uint32, name Ref, key propertyKey, flags uint8) uint32 {
	store.ensureShapesInitializedLocked()
	parent := &store.shapes[parentID]
	tKey := shapeTransitionKey{name: name, flags: flags}
	if nextID, exists := parent.transitions[tKey]; exists {
		return nextID
	}
	prop := shapeProperty{
		name:   name,
		key:    key,
		offset: parent.slotCount,
		flags:  flags,
	}
	props := make([]shapeProperty, len(parent.props)+1)
	copy(props, parent.props)
	props[len(parent.props)] = prop
	nextID := uint32(len(store.shapes))
	store.shapes = append(store.shapes, objectShape{
		parent:    parentID,
		slotCount: parent.slotCount + prop.valueCount(),
		props:     props,
	})
	if store.shapes[parentID].transitions == nil {
		store.shapes[parentID].transitions = make(map[shapeTransitionKey]uint32, 4)
	}
	store.shapes[parentID].transitions[tKey] = nextID
	return nextID
}

func (store *Store) findShapePropertyLocked(header *objectHeader, key propertyKey) (int, error) {
	shape := store.shapeAt(header.shape)
	if len(shape.props) >= semanticLookupIndexThreshold {
		if err := store.ensureShapeLookupLocked(header.shape); err != nil {
			return -1, err
		}
		shape = store.shapeAt(header.shape)
		index, found := shape.lookup[key]
		if !found {
			return -1, nil
		}
		return store.validateShapeLookupLocked(shape, index, key)
	}
	for index, prop := range shape.props {
		if prop.key == key {
			return index, nil
		}
	}
	return -1, nil
}

func (store *Store) ensureShapeLookupLocked(shapeID uint32) error {
	shape := &store.shapes[shapeID]
	if shape.lookup != nil {
		return nil
	}
	lookup := make(map[propertyKey]uint32, len(shape.props))
	for index, prop := range shape.props {
		lookup[prop.key] = uint32(index)
	}
	shape.lookup = lookup
	return nil
}

func (store *Store) validateShapeLookupLocked(shape *objectShape, index uint32, key propertyKey) (int, error) {
	if uint64(index) >= uint64(len(shape.props)) {
		return -1, fmt.Errorf("%w: property lookup %s points outside Object", ErrInvariantViolation, key)
	}
	actual := shape.props[index].key
	if actual != key {
		return -1, fmt.Errorf("%w: property lookup %s points to %s", ErrInvariantViolation, key, actual)
	}
	return int(index), nil
}

func (store *Store) propertyFromShapeLocked(header objectHeader, prop shapeProperty) Property {
	result := Property{
		Name:         prop.name,
		Kind:         prop.kind(),
		Writable:     prop.writable(),
		Enumerable:   prop.enumerable(),
		Configurable: prop.configurable(),
	}
	if prop.kind() == PropertyData {
		result.values[0] = store.unpackValueLocked(header.values[prop.offset])
	} else {
		result.values[0] = store.unpackValueLocked(header.values[prop.offset])
		result.values[1] = store.unpackValueLocked(header.values[prop.offset+1])
	}
	return result
}

func (store *Store) snapshotObjectHeaderLocked(header objectHeader) ObjectHeader {
	shape := store.shapeAt(header.shape)
	var properties []Property
	if len(shape.props) > 0 {
		properties = make([]Property, len(shape.props))
		for index, prop := range shape.props {
			properties[index] = store.propertyFromShapeLocked(header, prop)
		}
	}
	return ObjectHeader{
		Prototype:          store.unpackValueLocked(header.prototype),
		Properties:         properties,
		NonExtensible:      header.nonExtensible(),
		ImmutablePrototype: header.immutablePrototype(),
	}
}

func (store *Store) rebuildObjectHeaderShapeLocked(header *objectHeader, skipIndex, replaceIndex int, replaceFlags uint8, replacePacked [2]compactValue) {
	oldShape := store.shapeAt(header.shape)
	newShapeID := uint32(0)
	// Walk property additions from the root empty shape so deletions and
	// attribute reconfigurations share existing canonical shape chains.
	totalSlots := 0
	for index, prop := range oldShape.props {
		if index == skipIndex {
			continue
		}
		flags := prop.flags
		if index == replaceIndex {
			flags = replaceFlags
		}
		newShapeID = store.transitionShapeLocked(newShapeID, prop.name, prop.key, flags)
		if flags&shapePropAccessor != 0 {
			totalSlots += 2
		} else {
			totalSlots++
		}
	}
	if totalSlots == 0 {
		header.shape = 0
		header.values = nil
		return
	}
	newValues := make([]compactValue, 0, totalSlots)
	for index, prop := range oldShape.props {
		if index == skipIndex {
			continue
		}
		if index == replaceIndex {
			if replaceFlags&shapePropAccessor != 0 {
				newValues = append(newValues, replacePacked[0], replacePacked[1])
			} else {
				newValues = append(newValues, replacePacked[0])
			}
			continue
		}
		count := int(prop.valueCount())
		newValues = append(newValues, header.values[prop.offset:prop.offset+uint32(count)]...)
	}
	header.shape = newShapeID
	header.values = newValues
}

func objectHeaderStorageEmpty(header objectHeader) bool {
	return header.prototype == compactUndefined && len(header.values) == 0 && header.shape == 0 && header.flags == 0
}

func objectHeaderForSlot(slot *Slot) (*objectHeader, bool) {
	if slot == nil {
		return nil, false
	}
	switch slot.Kind {
	case HeapObject:
		return &slot.object().header, true
	case HeapArray:
		return &slot.array().header, true
	case HeapFunction:
		return &slot.function().header, true
	case HeapPromise:
		return &slot.promise().header, true
	case HeapMap:
		return &slot.nativeMap().header, true
	case HeapSet:
		return &slot.nativeSet().header, true
	case HeapError:
		return &slot.errorObject().header, true
	case HeapIterator:
		return &slot.iterator().header, true
	default:
		return nil, false
	}
}
