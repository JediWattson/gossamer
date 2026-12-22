package memory

import (
	"errors"
	"fmt"

	"github.com/JediWattson/gossamer/internal/runtime/ownership"
)

func (store *Store) AllocContext(owner ownership.OwnerID, regionID RegionID, parent Value) (Ref, error) {
	if store == nil {
		return Ref{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	ref, err := store.allocKindLocked(owner, regionID, HeapContext, false)
	if err != nil {
		return Ref{}, err
	}
	_, slot, _ := store.slotLocked(ref)
	slot.context().parent = compactNull
	if parent.Kind() == ValueNull {
		return ref, nil
	}
	if err := store.setContextParentLocked(owner, ref, parent, false); err != nil {
		_ = store.freeLocked(owner, ref, true)
		return Ref{}, err
	}
	return ref, nil
}

func (store *Store) DerefContext(owner ownership.OwnerID, ref Ref) (Context, error) {
	if store == nil {
		return Context{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, ref)
	if err != nil {
		return Context{}, err
	}
	if slot.Kind != HeapContext {
		return Context{}, typeError(ref, slot.Kind, HeapContext)
	}
	return store.cloneContextSnapshotLocked(*slot.context()), nil
}

func (store *Store) SetContextParent(owner ownership.OwnerID, context Ref, parent Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.setContextParentLocked(owner, context, parent, false)
}

func (store *Store) setContextParentLocked(owner ownership.OwnerID, context Ref, parent Value, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, context, internal)
	if err != nil {
		return err
	}
	if slot.Kind != HeapContext {
		return typeError(context, slot.Kind, HeapContext)
	}
	if parent.Kind() != ValueNull {
		if !parent.IsRef() {
			return fmt.Errorf("%w: Context parent must be null or a Context Ref", ErrTypeMismatch)
		}
		_, parentSlot, lookupErr := store.slotLocked(parent.Ref())
		if lookupErr != nil {
			return lookupErr
		}
		if parentSlot.Kind != HeapContext {
			return typeError(parent.Ref(), parentSlot.Kind, HeapContext)
		}
		if err := store.rejectContextCycleLocked(context, parent.Ref()); err != nil {
			return err
		}
	}
	oldParent := store.unpackValueLocked(slot.context().parent)
	parent, err = store.replaceValueLocked(owner, region, slot, oldParent, parent, internal)
	if err != nil {
		return err
	}
	slot.context().parent = store.packValueLocked(parent)
	return nil
}

func (store *Store) DeclareBinding(owner ownership.OwnerID, context, name Ref, mutable bool) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.declareBindingLocked(owner, context, name, mutable, false)
}

// DeclareIndirectBinding creates an immutable live alias. Reads follow the
// target Context slot every time; assignment through the importing binding is
// rejected without mutating the exporter.
func (store *Store) DeclareIndirectBinding(owner ownership.OwnerID, context, name, targetContext, targetName Ref) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.declareIndirectBindingLocked(owner, context, name, targetContext, targetName, false)
}

func (store *Store) declareIndirectBindingLocked(owner ownership.OwnerID, context, name, targetContext, targetName Ref, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, context, internal)
	if err != nil {
		return err
	}
	if slot.Kind != HeapContext {
		return typeError(context, slot.Kind, HeapContext)
	}
	nameText, err := store.stringTextLocked(owner, name, internal)
	if err != nil {
		return err
	}
	if index, err := store.findBindingLocked(slot, nameText); err != nil {
		return err
	} else if index >= 0 {
		return fmt.Errorf("%w: %q", ErrBindingExists, nameText)
	}
	_, targetSlot, err := store.readSlotLocked(owner, targetContext)
	if err != nil {
		return err
	}
	if targetSlot.Kind != HeapContext {
		return typeError(targetContext, targetSlot.Kind, HeapContext)
	}
	if _, err := store.stringTextLocked(owner, targetName, internal); err != nil {
		return err
	}

	canonicalName := store.canonicalBindingNameForTransitionLocked(owner, region, slot.context().layout, name, nameText, false, true)
	prepared := make([]Value, 0, 3)
	for _, value := range []Value{RefValue(canonicalName), RefValue(targetContext), RefValue(targetName)} {
		linked, linkErr := store.replaceValueLocked(owner, region, slot, Value{}, value, internal)
		if linkErr != nil {
			for index := len(prepared) - 1; index >= 0; index-- {
				_, _ = store.replaceValueLocked(owner, region, slot, prepared[index], Value{}, internal)
			}
			return linkErr
		}
		prepared = append(prepared, linked)
	}
	ctx := slot.context()
	ctx.layout = store.transitionContextLayoutLocked(ctx.layout, prepared[0].Ref(), nameText, false, true)
	ctx.values = append(ctx.values, store.packRefLocked(prepared[1].Ref()), store.packRefLocked(prepared[2].Ref()))
	return nil
}

func (store *Store) declareBindingLocked(owner ownership.OwnerID, context, name Ref, mutable, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, context, internal)
	if err != nil {
		return err
	}
	if slot.Kind != HeapContext {
		return typeError(context, slot.Kind, HeapContext)
	}
	nameText, err := store.stringTextLocked(owner, name, internal)
	if err != nil {
		return err
	}
	if index, err := store.findBindingLocked(slot, nameText); err != nil {
		return err
	} else if index >= 0 {
		return fmt.Errorf("%w: %q", ErrBindingExists, nameText)
	}
	canonicalName := store.canonicalBindingNameForTransitionLocked(owner, region, slot.context().layout, name, nameText, mutable, false)
	preparedName, err := store.replaceValueLocked(owner, region, slot, Value{}, RefValue(canonicalName), internal)
	if err != nil {
		return err
	}
	ctx := slot.context()
	ctx.layout = store.transitionContextLayoutLocked(ctx.layout, preparedName.Ref(), nameText, mutable, false)
	ctx.values = append(ctx.values, compactUninitialized)
	return nil
}

func (store *Store) InitializeBinding(owner ownership.OwnerID, context, name Ref, value Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.initializeBindingLocked(owner, context, name, value, false)
}

func (store *Store) initializeBindingLocked(owner ownership.OwnerID, context, name Ref, value Value, internal bool) error {
	region, slot, err := store.writeSlotLocked(owner, context, internal)
	if err != nil {
		return err
	}
	if slot.Kind != HeapContext {
		return typeError(context, slot.Kind, HeapContext)
	}
	nameText, err := store.stringTextLocked(owner, name, internal)
	if err != nil {
		return err
	}
	index, err := store.findBindingLocked(slot, nameText)
	if err != nil {
		return err
	}
	if index < 0 {
		return fmt.Errorf("%w: %q", ErrBindingNotFound, nameText)
	}
	ctx := slot.context()
	desc := store.contextLayoutAt(ctx.layout).bindings[index]
	if desc.indirect {
		return fmt.Errorf("%w: %q is an indirect binding", ErrImmutableBinding, nameText)
	}
	if ctx.values[desc.offset] != compactUninitialized {
		return fmt.Errorf("%w: %q is already initialized", ErrBindingExists, nameText)
	}
	value, err = store.replaceValueLocked(owner, region, slot, Value{}, value, internal)
	if err != nil {
		return err
	}
	ctx.values[desc.offset] = store.packValueLocked(value)
	return nil
}

// SetBinding updates the nearest initialized mutable binding in the parent
// chain.
func (store *Store) SetBinding(owner ownership.OwnerID, context, name Ref, value Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	contextRef, region, slot, index, err := store.resolveBindingSlotLocked(owner, context, name)
	if err != nil {
		return err
	}
	return store.setBindingLocationLocked(owner, BindingLocation{Context: contextRef, Index: uint32(index)}, region, slot, value)
}

func (store *Store) SetBindingAt(owner ownership.OwnerID, location BindingLocation, value Value) error {
	if store == nil {
		return fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	region, slot, err := store.writeSlotLocked(owner, location.Context, false)
	if err != nil {
		return err
	}
	if slot.Kind != HeapContext {
		return typeError(location.Context, slot.Kind, HeapContext)
	}
	if uint64(location.Index) >= uint64(len(store.contextLayoutAt(slot.context().layout).bindings)) {
		return fmt.Errorf("%w: Context binding index %d", ErrBindingNotFound, location.Index)
	}
	return store.setBindingLocationLocked(owner, location, region, slot, value)
}

func (store *Store) setBindingLocationLocked(owner ownership.OwnerID, location BindingLocation, region *Region, slot *Slot, value Value) error {
	ctx := slot.context()
	desc := store.contextLayoutAt(ctx.layout).bindings[location.Index]
	if desc.indirect {
		return fmt.Errorf("%w: %q", ErrImmutableBinding, desc.text)
	}
	if ctx.values[desc.offset] == compactUninitialized {
		return fmt.Errorf("%w: %q", ErrBindingUninitialized, desc.text)
	}
	if !desc.mutable {
		return fmt.Errorf("%w: %q", ErrImmutableBinding, desc.text)
	}
	if region.State == RegionPublished {
		return fmt.Errorf("%w: R%d", ErrImmutableRegion, region.ID)
	}
	if region.Owner != owner {
		return store.accessError(region, owner)
	}
	oldValue := store.unpackValueLocked(ctx.values[desc.offset])
	value, err := store.replaceValueLocked(owner, region, slot, oldValue, value, false)
	if err != nil {
		return err
	}
	ctx.values[desc.offset] = store.packValueLocked(value)
	return nil
}

func (store *Store) ResolveBinding(owner ownership.OwnerID, context, name Ref) (Value, bool, error) {
	if store == nil {
		return Value{}, false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	contextRef, _, slot, index, err := store.resolveBindingSlotLocked(owner, context, name)
	if errors.Is(err, ErrBindingNotFound) {
		return Value{}, false, nil
	}
	if err != nil {
		return Value{}, false, err
	}
	value, err := store.resolveBindingValueLocked(owner, contextRef, slot, index, nil)
	return value, true, err
}

func (store *Store) ResolveBindingLocation(owner ownership.OwnerID, context, name Ref) (BindingLocation, Value, bool, error) {
	if store == nil {
		return BindingLocation{}, Value{}, false, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	contextRef, _, slot, index, err := store.resolveBindingSlotLocked(owner, context, name)
	if errors.Is(err, ErrBindingNotFound) {
		return BindingLocation{}, Value{}, false, nil
	}
	if err != nil {
		return BindingLocation{}, Value{}, false, err
	}
	value, err := store.resolveBindingValueLocked(owner, contextRef, slot, index, nil)
	return BindingLocation{Context: contextRef, Index: uint32(index)}, value, true, err
}

func (store *Store) ResolveBindingAt(owner ownership.OwnerID, location BindingLocation) (Value, error) {
	if store == nil {
		return Value{}, fmt.Errorf("memory: nil store")
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	_, slot, err := store.readSlotLocked(owner, location.Context)
	if err != nil {
		return Value{}, err
	}
	if slot.Kind != HeapContext {
		return Value{}, typeError(location.Context, slot.Kind, HeapContext)
	}
	if uint64(location.Index) >= uint64(len(store.contextLayoutAt(slot.context().layout).bindings)) {
		return Value{}, fmt.Errorf("%w: Context binding index %d", ErrBindingNotFound, location.Index)
	}
	return store.resolveBindingValueLocked(owner, location.Context, slot, int(location.Index), nil)
}

type bindingLocation struct {
	context Ref
	index   int
}

func (store *Store) resolveBindingValueLocked(owner ownership.OwnerID, context Ref, slot *Slot, index int, seen map[bindingLocation]struct{}) (Value, error) {
	ctx := slot.context()
	desc := store.contextLayoutAt(ctx.layout).bindings[index]
	if !desc.indirect {
		if ctx.values[desc.offset] == compactUninitialized {
			return Value{}, fmt.Errorf("%w: %q", ErrBindingUninitialized, desc.text)
		}
		return store.unpackValueLocked(ctx.values[desc.offset]), nil
	}
	if seen == nil {
		seen = make(map[bindingLocation]struct{})
	}
	location := bindingLocation{context: context, index: index}
	if _, duplicate := seen[location]; duplicate {
		return Value{}, ErrBindingCycle
	}
	seen[location] = struct{}{}
	target := store.unpackRefLocked(ctx.values[desc.offset])
	targetName := store.unpackRefLocked(ctx.values[desc.offset+1])
	targetContext, _, targetSlot, targetIndex, err := store.resolveBindingSlotLocked(owner, target, targetName)
	if err != nil {
		return Value{}, err
	}
	return store.resolveBindingValueLocked(owner, targetContext, targetSlot, targetIndex, seen)
}

func (store *Store) resolveBindingSlotLocked(owner ownership.OwnerID, context Ref, name Ref) (Ref, *Region, *Slot, int, error) {
	nameText, err := store.stringTextLocked(owner, name, false)
	if err != nil {
		return Ref{}, nil, nil, -1, err
	}
	current := context
	for {
		region, slot, err := store.readSlotLocked(owner, current)
		if err != nil {
			return Ref{}, nil, nil, -1, err
		}
		if slot.Kind != HeapContext {
			return Ref{}, nil, nil, -1, typeError(current, slot.Kind, HeapContext)
		}
		index, err := store.findBindingRefLocked(slot, name, nameText)
		if err != nil {
			return Ref{}, nil, nil, -1, err
		}
		if index >= 0 {
			return current, region, slot, index, nil
		}
		parent := store.unpackValueLocked(slot.context().parent)
		if parent.Kind() == ValueNull {
			return Ref{}, nil, nil, -1, fmt.Errorf("%w: %q", ErrBindingNotFound, name)
		}
		current = parent.Ref()
	}
}

func (store *Store) findBindingRefLocked(slot *Slot, name Ref, nameText string) (int, error) {
	return store.findContextBindingLocked(slot.context(), name, nameText)
}

func (store *Store) rejectContextCycleLocked(context, parent Ref) error {
	seen := make(map[Ref]struct{})
	current := parent
	for {
		if current == context {
			return fmt.Errorf("%w: %s -> %s", ErrContextCycle, context, parent)
		}
		if _, duplicate := seen[current]; duplicate {
			return ErrContextCycle
		}
		seen[current] = struct{}{}
		_, slot, err := store.slotLocked(current)
		if err != nil {
			return err
		}
		if slot.Kind != HeapContext {
			return typeError(current, slot.Kind, HeapContext)
		}
		nextParent := store.unpackValueLocked(slot.context().parent)
		if nextParent.Kind() == ValueNull {
			return nil
		}
		current = nextParent.Ref()
	}
}

func (store *Store) findBindingLocked(slot *Slot, name string) (int, error) {
	return store.findContextBindingLocked(slot.context(), Ref{}, name)
}

const semanticLookupIndexThreshold = 8
