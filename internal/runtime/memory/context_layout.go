package memory

import "fmt"

type contextBindingDescriptor struct {
	name     Ref
	text     string
	offset   uint32
	mutable  bool
	indirect bool
}

func (desc contextBindingDescriptor) valueCount() uint32 {
	if desc.indirect {
		return 2
	}
	return 1
}

type contextTransitionKey struct {
	name     Ref
	mutable  bool
	indirect bool
}

// contextLayout describes the shared lexical slot layout for Context records
// following the same binding declaration sequence.
type contextLayout struct {
	parent      uint32
	slotCount   uint32
	bindings    []contextBindingDescriptor
	transitions map[contextTransitionKey]uint32
	lookup      map[string]uint32
}

// contextStorage is the compact internal HeapContext payload stored in
// typedPayloadArena. Direct bindings occupy 1 compactValue slot (using
// compactUninitialized for TDZ); indirect bindings occupy 2 slots
// ([targetContext, targetName]).
type contextStorage struct {
	parent compactValue
	values []compactValue
	layout uint32
}

var emptyContextLayout contextLayout

func (store *Store) ensureContextLayoutsInitializedLocked() {
	if len(store.contextLayouts) == 0 {
		store.contextLayouts = append(store.contextLayouts, contextLayout{})
	}
}

func (store *Store) contextLayoutAt(id uint32) *contextLayout {
	if store == nil || uint64(id) >= uint64(len(store.contextLayouts)) {
		return &emptyContextLayout
	}
	return &store.contextLayouts[id]
}

func (store *Store) transitionContextLayoutLocked(parentID uint32, name Ref, text string, mutable, indirect bool) uint32 {
	store.ensureContextLayoutsInitializedLocked()
	parent := &store.contextLayouts[parentID]
	tKey := contextTransitionKey{name: name, mutable: mutable, indirect: indirect}
	if nextID, exists := parent.transitions[tKey]; exists {
		return nextID
	}
	desc := contextBindingDescriptor{
		name:     name,
		text:     text,
		offset:   parent.slotCount,
		mutable:  mutable,
		indirect: indirect,
	}
	bindings := make([]contextBindingDescriptor, len(parent.bindings)+1)
	copy(bindings, parent.bindings)
	bindings[len(parent.bindings)] = desc
	nextID := uint32(len(store.contextLayouts))
	store.contextLayouts = append(store.contextLayouts, contextLayout{
		parent:    parentID,
		slotCount: parent.slotCount + desc.valueCount(),
		bindings:  bindings,
	})
	if store.contextLayouts[parentID].transitions == nil {
		store.contextLayouts[parentID].transitions = make(map[contextTransitionKey]uint32, 4)
	}
	store.contextLayouts[parentID].transitions[tKey] = nextID
	return nextID
}

func (store *Store) findContextBindingLocked(context *contextStorage, name Ref, nameText string) (int, error) {
	layout := store.contextLayoutAt(context.layout)
	if len(layout.bindings) >= semanticLookupIndexThreshold {
		if err := store.ensureContextLayoutLookupLocked(context.layout); err != nil {
			return -1, err
		}
		layout = store.contextLayoutAt(context.layout)
		index, found := layout.lookup[nameText]
		if !found {
			return -1, nil
		}
		return store.validateContextLayoutLookupLocked(layout, index, nameText)
	}
	for index, desc := range layout.bindings {
		if (name != (Ref{}) && desc.name == name) || desc.text == nameText {
			return index, nil
		}
	}
	return -1, nil
}

func (store *Store) ensureContextLayoutLookupLocked(layoutID uint32) error {
	layout := &store.contextLayouts[layoutID]
	if layout.lookup != nil {
		return nil
	}
	lookup := make(map[string]uint32, len(layout.bindings))
	for index, desc := range layout.bindings {
		lookup[desc.text] = uint32(index)
	}
	layout.lookup = lookup
	return nil
}

func (store *Store) validateContextLayoutLookupLocked(layout *contextLayout, index uint32, name string) (int, error) {
	if uint64(index) >= uint64(len(layout.bindings)) {
		return -1, fmt.Errorf("%w: binding lookup %q points outside Context", ErrInvariantViolation, name)
	}
	actual := layout.bindings[index].text
	if actual != name {
		return -1, fmt.Errorf("%w: binding lookup %q points to %q", ErrInvariantViolation, name, actual)
	}
	return int(index), nil
}

func (store *Store) cloneContextSnapshotLocked(context contextStorage) Context {
	layout := store.contextLayoutAt(context.layout)
	var bindings []Binding
	if len(layout.bindings) > 0 {
		bindings = make([]Binding, len(layout.bindings))
		for index, desc := range layout.bindings {
			binding := Binding{
				Name:     desc.name,
				Mutable:  desc.mutable,
				Indirect: desc.indirect,
			}
			if desc.indirect {
				binding.Initialized = true
				binding.Target = store.unpackRefLocked(context.values[desc.offset])
				binding.TargetName = store.unpackRefLocked(context.values[desc.offset+1])
			} else if context.values[desc.offset] != compactUninitialized {
				binding.Initialized = true
				binding.Value = store.unpackValueLocked(context.values[desc.offset])
			}
			bindings[index] = binding
		}
	}
	return Context{
		Parent:   store.unpackValueLocked(context.parent),
		Bindings: bindings,
	}
}
