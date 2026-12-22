package memory

import (
	"strings"
	"unsafe"

	"github.com/JediWattson/gossamer/internal/runtime/ownership"
)

// RegionState describes whether storage is mutable, moving through a queue,
// globally readable, or gone.
type RegionState uint8

const (
	RegionPrivate RegionState = iota
	RegionInTransit
	RegionPublished
	RegionDestroyed
)

// Cell is the deliberately small object used to prove the heap semantics.
type Cell struct {
	Fields []Value
}

type cellStorage struct {
	fields []compactValue
}

// HeapKind identifies the concrete payload stored in a generation-checked
// slot. Refs stay untyped so the Store can reject type confusion at deref.
type HeapKind uint8

const (
	HeapInvalid HeapKind = iota
	HeapCell
	HeapString
	HeapObject
	HeapArray
	HeapContext
	HeapFunction
	HeapPromise
	HeapBigInt
	HeapSymbol
	HeapArrayBuffer
	HeapTypedArray
	HeapMap
	HeapSet
	HeapDate
	HeapRegExp
	HeapError
	HeapWeakMap
	HeapWeakSet
	HeapIterator
	HeapHostObject
)

// StringObject is the first real typed native-heap payload. Text is immutable;
// cloning a graph clones its backing bytes into the destination region.
type StringObject struct {
	Text string
}

// slotPayload is the compact bridge from stable slot metadata into one typed
// arena entry. The direct pointer keeps hot payload access to one indirection;
// the handle proves arena ownership during release and invariant checks.
type slotPayload struct {
	handle  payloadHandle
	pointer unsafe.Pointer
}

// Slot holds one generation-checked typed heap payload. Vacant slots retain
// only this compact stable record, so stale Refs remain invalid without one
// separately allocated payload facade per live value.
type Slot struct {
	payload    slotPayload
	Generation uint32
	incoming   uint32
	Kind       HeapKind
	Occupied   bool
}

func payloadPointer[T any](slot *Slot) *T {
	if slot == nil || slot.payload.pointer == nil {
		return nil
	}
	return (*T)(slot.payload.pointer)
}

func (slot *Slot) cell() *cellStorage          { return payloadPointer[cellStorage](slot) }
func (slot *Slot) stringObject() *StringObject { return payloadPointer[StringObject](slot) }
func (slot *Slot) object() *objectStorage      { return payloadPointer[objectStorage](slot) }
func (slot *Slot) array() *arrayStorage        { return payloadPointer[arrayStorage](slot) }
func (slot *Slot) context() *contextStorage    { return payloadPointer[contextStorage](slot) }
func (slot *Slot) function() *functionStorage  { return payloadPointer[functionStorage](slot) }
func (slot *Slot) promise() *promiseStorage    { return payloadPointer[promiseStorage](slot) }
func (slot *Slot) bigInt() *BigInt             { return payloadPointer[BigInt](slot) }
func (slot *Slot) symbol() *Symbol             { return payloadPointer[Symbol](slot) }
func (slot *Slot) arrayBuffer() *ArrayBuffer   { return payloadPointer[ArrayBuffer](slot) }
func (slot *Slot) typedArray() *TypedArray     { return payloadPointer[TypedArray](slot) }
func (slot *Slot) nativeMap() *mapStorage      { return payloadPointer[mapStorage](slot) }
func (slot *Slot) nativeSet() *setStorage      { return payloadPointer[setStorage](slot) }
func (slot *Slot) date() *Date                 { return payloadPointer[Date](slot) }
func (slot *Slot) regExp() *RegExp             { return payloadPointer[RegExp](slot) }
func (slot *Slot) errorObject() *errorStorage  { return payloadPointer[errorStorage](slot) }
func (slot *Slot) weakMap() *WeakMap           { return payloadPointer[WeakMap](slot) }
func (slot *Slot) weakSet() *WeakSet           { return payloadPointer[WeakSet](slot) }
func (slot *Slot) iterator() *iteratorStorage  { return payloadPointer[iteratorStorage](slot) }
func (slot *Slot) hostObject() *HostObject     { return payloadPointer[HostObject](slot) }

func clonedPayloadPointer[T any](value T) unsafe.Pointer {
	return unsafe.Pointer(&value)
}

// Region is a snapshot-compatible physical allocation region. Store methods
// return copies so callers cannot mutate slots around the write barrier.
type Region struct {
	ID       RegionID
	Owner    ownership.OwnerID
	Lifetime ownership.OwnerKind
	State    RegionState
	Slots    []Slot

	claim           ownership.RegionID
	canonicalParent RegionID
	free            []uint32
}

// RegionMetadata is the allocation-free ownership/state view used by hot
// execution paths. Region remains the deep snapshot API for diagnostics and
// tests that explicitly need slot payloads.
type RegionMetadata struct {
	ID           RegionID
	Owner        ownership.OwnerID
	Lifetime     ownership.OwnerKind
	State        RegionState
	Slots        int
	SlotCapacity int
}

func (store *Store) cloneCellSnapshotLocked(cell cellStorage) Cell {
	fields := make([]Value, len(cell.fields))
	for index, packed := range cell.fields {
		fields[index] = store.unpackValueLocked(packed)
	}
	return Cell{Fields: fields}
}

func cloneString(value StringObject) StringObject {
	return StringObject{Text: strings.Clone(value.Text)}
}

func (store *Store) cloneSlot(slot Slot) Slot {
	result := Slot{
		Generation: slot.Generation,
		Kind:       slot.Kind,
		Occupied:   slot.Occupied,
	}
	if slot.payload.pointer == nil {
		return result
	}
	switch slot.Kind {
	case HeapCell:
		result.payload.pointer = clonedPayloadPointer(store.cloneCellSnapshotLocked(*slot.cell()))
	case HeapString:
		result.payload.pointer = clonedPayloadPointer(cloneString(*slot.stringObject()))
	case HeapObject:
		result.payload.pointer = clonedPayloadPointer(store.cloneObjectSnapshotLocked(*slot.object()))
	case HeapArray:
		result.payload.pointer = clonedPayloadPointer(store.cloneArraySnapshotLocked(slot.array()))
	case HeapContext:
		result.payload.pointer = clonedPayloadPointer(store.cloneContextSnapshotLocked(*slot.context()))
	case HeapFunction:
		result.payload.pointer = clonedPayloadPointer(store.cloneFunctionSnapshotLocked(*slot.function()))
	case HeapPromise:
		result.payload.pointer = clonedPayloadPointer(store.clonePromiseSnapshotLocked(*slot.promise()))
	case HeapBigInt:
		result.payload.pointer = clonedPayloadPointer(cloneBigInt(*slot.bigInt()))
	case HeapSymbol:
		result.payload.pointer = clonedPayloadPointer(cloneSymbol(*slot.symbol()))
	case HeapArrayBuffer:
		result.payload.pointer = clonedPayloadPointer(cloneArrayBuffer(*slot.arrayBuffer()))
	case HeapTypedArray:
		result.payload.pointer = clonedPayloadPointer(cloneTypedArray(*slot.typedArray()))
	case HeapMap:
		result.payload.pointer = clonedPayloadPointer(store.cloneMapSnapshotLocked(*slot.nativeMap()))
	case HeapSet:
		result.payload.pointer = clonedPayloadPointer(store.cloneSetSnapshotLocked(*slot.nativeSet()))
	case HeapDate:
		result.payload.pointer = clonedPayloadPointer(*slot.date())
	case HeapRegExp:
		result.payload.pointer = clonedPayloadPointer(cloneRegExp(*slot.regExp()))
	case HeapError:
		result.payload.pointer = clonedPayloadPointer(store.cloneErrorSnapshotLocked(*slot.errorObject()))
	case HeapWeakMap:
		result.payload.pointer = clonedPayloadPointer(cloneWeakMap(*slot.weakMap()))
	case HeapWeakSet:
		result.payload.pointer = clonedPayloadPointer(cloneWeakSet(*slot.weakSet()))
	case HeapIterator:
		result.payload.pointer = clonedPayloadPointer(store.cloneIteratorSnapshotLocked(*slot.iterator()))
	case HeapHostObject:
		result.payload.pointer = clonedPayloadPointer(*slot.hostObject())
	}
	return result
}

func (store *Store) appendSlotReferences(values []Value, slot *Slot) []Value {
	if slot == nil || !slot.Occupied {
		return values
	}
	if slot.Kind == HeapCell {
		for _, packed := range slot.cell().fields {
			values = append(values, store.unpackValueLocked(packed))
		}
		return values
	}
	values = store.appendObjectHeaderReferences(values, slot)
	if slot.Kind == HeapObject {
		return values
	}
	if slot.Kind == HeapArray {
		arr := slot.array()
		for _, packed := range arr.dense {
			if packed == compactHole {
				continue
			}
			values = append(values, store.unpackValueLocked(packed))
		}
		for _, element := range arr.sparse {
			values = append(values, store.unpackValueLocked(element.value))
		}
		return values
	}
	if slot.Kind == HeapContext {
		ctx := slot.context()
		values = append(values, store.unpackValueLocked(ctx.parent))
		layout := store.contextLayoutAt(ctx.layout)
		for _, desc := range layout.bindings {
			values = append(values, RefValue(desc.name))
			if desc.indirect {
				values = append(values, store.unpackValueLocked(ctx.values[desc.offset]), store.unpackValueLocked(ctx.values[desc.offset+1]))
			} else if ctx.values[desc.offset] != compactUninitialized {
				values = append(values, store.unpackValueLocked(ctx.values[desc.offset]))
			}
		}
		return values
	}
	if slot.Kind == HeapFunction {
		fn := slot.function()
		values = append(values, store.unpackValueLocked(fn.name), store.unpackValueLocked(fn.environment))
		if fn.ThisMode == FunctionThisLexical {
			values = append(values, store.unpackValueLocked(fn.lexicalThis))
		}
		values = append(values, fn.Constants...)
		for _, packed := range fn.captures {
			values = append(values, store.unpackValueLocked(packed))
		}
		return values
	}
	if slot.Kind == HeapPromise {
		p := slot.promise()
		if p.State != PromisePending {
			values = append(values, store.unpackValueLocked(p.result))
		}
		for _, reaction := range p.reactions {
			values = append(values,
				store.unpackValueLocked(reaction.onFulfilled),
				store.unpackValueLocked(reaction.onRejected),
				store.unpackValueLocked(reaction.downstream),
			)
		}
		return values
	}
	if slot.Kind == HeapSymbol {
		return append(values, slot.symbol().Description)
	}
	if slot.Kind == HeapTypedArray {
		if slot.typedArray().Buffer == (Ref{}) {
			return values
		}
		return append(values, RefValue(slot.typedArray().Buffer))
	}
	if slot.Kind == HeapMap {
		for _, entry := range slot.nativeMap().entries {
			values = append(values, store.unpackValueLocked(entry.key), store.unpackValueLocked(entry.value))
		}
		return values
	}
	if slot.Kind == HeapSet {
		for _, packed := range slot.nativeSet().values {
			values = append(values, store.unpackValueLocked(packed))
		}
		return values
	}
	if slot.Kind == HeapRegExp {
		if slot.regExp().Pattern == (Ref{}) {
			return values
		}
		return append(values, RefValue(slot.regExp().Pattern))
	}
	if slot.Kind == HeapError {
		errObj := slot.errorObject()
		values = append(values, store.unpackValueLocked(errObj.message), store.unpackValueLocked(errObj.stack))
		if errObj.HasCause {
			values = append(values, store.unpackValueLocked(errObj.cause))
		}
		for _, packed := range errObj.errors {
			values = append(values, store.unpackValueLocked(packed))
		}
		return values
	}
	if slot.Kind == HeapIterator {
		return append(values, RefValue(slot.iterator().Target))
	}
	return values
}

func (store *Store) appendObjectHeaderReferences(values []Value, slot *Slot) []Value {
	header, ok := objectHeaderForSlot(slot)
	if !ok {
		return values
	}
	values = append(values, store.unpackValueLocked(header.prototype))
	shape := store.shapeAt(header.shape)
	for _, prop := range shape.props {
		values = append(values, RefValue(prop.name))
	}
	for _, packed := range header.values {
		values = append(values, store.unpackValueLocked(packed))
	}
	return values
}

func (store *Store) rewriteSlotReferences(slot *Slot, replacements map[Ref]Ref) {
	if slot == nil || !slot.Occupied || len(replacements) == 0 {
		return
	}
	rewriteValue := func(value Value) Value {
		if value.IsRef() {
			if replacement, exists := replacements[value.Ref()]; exists {
				return RefValue(replacement)
			}
		}
		return value
	}
	rewriteRef := func(ref Ref) Ref {
		if replacement, exists := replacements[ref]; exists {
			return replacement
		}
		return ref
	}
	if header, ok := objectHeaderForSlot(slot); ok {
		header.prototype = store.rewriteCompactValueLocked(header.prototype, replacements)
		for index := range header.values {
			header.values[index] = store.rewriteCompactValueLocked(header.values[index], replacements)
		}
		if header.shape != 0 {
			shape := store.shapeAt(header.shape)
			nameChanged := false
			for _, prop := range shape.props {
				if _, exists := replacements[prop.name]; exists {
					nameChanged = true
					break
				}
			}
			if nameChanged {
				newShapeID := uint32(0)
				for _, prop := range shape.props {
					newShapeID = store.transitionShapeLocked(newShapeID, rewriteRef(prop.name), prop.key, prop.flags)
				}
				header.shape = newShapeID
			}
		}
	}
	switch slot.Kind {
	case HeapCell:
		for index := range slot.cell().fields {
			slot.cell().fields[index] = store.rewriteCompactValueLocked(slot.cell().fields[index], replacements)
		}
	case HeapArray:
		arr := slot.array()
		for index := range arr.dense {
			arr.dense[index] = store.rewriteCompactValueLocked(arr.dense[index], replacements)
		}
		for index := range arr.sparse {
			arr.sparse[index].value = store.rewriteCompactValueLocked(arr.sparse[index].value, replacements)
		}
	case HeapContext:
		ctx := slot.context()
		ctx.parent = store.rewriteCompactValueLocked(ctx.parent, replacements)
		for index := range ctx.values {
			if ctx.values[index] != compactUninitialized {
				ctx.values[index] = store.rewriteCompactValueLocked(ctx.values[index], replacements)
			}
		}
		if ctx.layout != 0 {
			layout := store.contextLayoutAt(ctx.layout)
			nameChanged := false
			for _, desc := range layout.bindings {
				if _, exists := replacements[desc.name]; exists {
					nameChanged = true
					break
				}
			}
			if nameChanged {
				newLayoutID := uint32(0)
				for _, desc := range layout.bindings {
					newLayoutID = store.transitionContextLayoutLocked(newLayoutID, rewriteRef(desc.name), desc.text, desc.mutable, desc.indirect)
				}
				ctx.layout = newLayoutID
			}
		}
	case HeapFunction:
		fn := slot.function()
		fn.name = store.rewriteCompactValueLocked(fn.name, replacements)
		fn.environment = store.rewriteCompactValueLocked(fn.environment, replacements)
		if fn.ThisMode == FunctionThisLexical {
			fn.lexicalThis = store.rewriteCompactValueLocked(fn.lexicalThis, replacements)
		}
		for index := range fn.Constants {
			fn.Constants[index] = rewriteValue(fn.Constants[index])
		}
		for index := range fn.captures {
			fn.captures[index] = store.rewriteCompactValueLocked(fn.captures[index], replacements)
		}
	case HeapPromise:
		p := slot.promise()
		if p.State != PromisePending {
			p.result = store.rewriteCompactValueLocked(p.result, replacements)
		}
		for index := range p.reactions {
			reaction := &p.reactions[index]
			reaction.onFulfilled = store.rewriteCompactValueLocked(reaction.onFulfilled, replacements)
			reaction.onRejected = store.rewriteCompactValueLocked(reaction.onRejected, replacements)
			reaction.downstream = store.rewriteCompactValueLocked(reaction.downstream, replacements)
		}
	case HeapSymbol:
		slot.symbol().Description = rewriteValue(slot.symbol().Description)
	case HeapTypedArray:
		slot.typedArray().Buffer = rewriteRef(slot.typedArray().Buffer)
	case HeapMap:
		for index := range slot.nativeMap().entries {
			slot.nativeMap().entries[index].key = store.rewriteCompactValueLocked(slot.nativeMap().entries[index].key, replacements)
			slot.nativeMap().entries[index].value = store.rewriteCompactValueLocked(slot.nativeMap().entries[index].value, replacements)
		}
	case HeapSet:
		for index := range slot.nativeSet().values {
			slot.nativeSet().values[index] = store.rewriteCompactValueLocked(slot.nativeSet().values[index], replacements)
		}
	case HeapRegExp:
		slot.regExp().Pattern = rewriteRef(slot.regExp().Pattern)
	case HeapError:
		errObj := slot.errorObject()
		errObj.message = store.rewriteCompactValueLocked(errObj.message, replacements)
		errObj.stack = store.rewriteCompactValueLocked(errObj.stack, replacements)
		if errObj.HasCause {
			errObj.cause = store.rewriteCompactValueLocked(errObj.cause, replacements)
		}
		for index := range errObj.errors {
			errObj.errors[index] = store.rewriteCompactValueLocked(errObj.errors[index], replacements)
		}
	case HeapIterator:
		slot.iterator().Target = rewriteRef(slot.iterator().Target)
	}
}

func slotStorageEmpty(slot *Slot) bool {
	return slot != nil && slot.Kind == HeapInvalid && slot.payload == (slotPayload{})
}

func (store *Store) initializeSlotPayloadLocked(slot *Slot, kind HeapKind) {
	slot.payload = store.payloads.allocate(kind)
	slot.Kind = kind
	if header, ok := objectHeaderForSlot(slot); ok {
		header.prototype = compactNull
	}
	switch kind {
	case HeapContext:
		slot.context().parent = compactNull
	}
}

func (store *Store) clearSlotPayloadLocked(slot *Slot) error {
	if err := store.payloads.release(slot.Kind, &slot.payload); err != nil {
		return err
	}
	slot.Kind = HeapInvalid
	slot.payload = slotPayload{}
	return nil
}

func (store *Store) cloneRegion(region *Region) Region {
	result := Region{
		ID:       region.ID,
		Owner:    region.Owner,
		Lifetime: region.Lifetime,
		State:    region.State,
		Slots:    make([]Slot, len(region.Slots)),
	}
	for index, slot := range region.Slots {
		result.Slots[index] = store.cloneSlot(slot)
	}
	return result
}
