package memory

import (
	"fmt"

	"github.com/JediWattson/gossamer/internal/runtime/ownership"
)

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

type contextSemanticTransitionKey struct {
	text     string
	mutable  bool
	indirect bool
}

// contextLayout describes the shared lexical slot layout for Context records
// following the same binding declaration sequence.
type contextLayout struct {
	parent              uint32
	slotCount           uint32
	sharedTail          bool
	bindings            []contextBindingDescriptor
	transitions         map[contextTransitionKey]uint32
	semanticTransitions map[contextSemanticTransitionKey]uint32
	lookup              map[string]uint32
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

func (store *Store) liveBindingNameRegionLocked(ref Ref) (*Region, bool) {
	if store == nil || len(store.regions) == 0 {
		return nil, false
	}
	region, slot, err := store.slotLocked(ref)
	if err != nil || slot.Kind != HeapString {
		return nil, false
	}
	return region, true
}

func (store *Store) contextLayoutHasDeadNameLocked(layoutID uint32) bool {
	if layoutID == 0 || uint64(layoutID) >= uint64(len(store.contextLayouts)) {
		return false
	}
	for _, desc := range store.contextLayouts[layoutID].bindings {
		if _, live := store.liveBindingNameRegionLocked(desc.name); !live {
			return true
		}
	}
	return false
}

func (store *Store) canonicalBindingNameForTransitionLocked(owner ownership.OwnerID, targetRegion *Region, parentID uint32, fallbackName Ref, text string, mutable, indirect bool) Ref {
	if store == nil || targetRegion == nil {
		return fallbackName
	}
	store.ensureContextLayoutsInitializedLocked()
	if uint64(parentID) >= uint64(len(store.contextLayouts)) {
		return fallbackName
	}
	parent := &store.contextLayouts[parentID]
	candID, exists := parent.semanticTransitions[contextSemanticTransitionKey{text: text, mutable: mutable, indirect: indirect}]
	if !exists || candID == 0 || uint64(candID) >= uint64(len(store.contextLayouts)) {
		return fallbackName
	}
	cand := &store.contextLayouts[candID]
	if len(cand.bindings) != len(parent.bindings)+1 {
		return fallbackName
	}
	candName := cand.bindings[len(parent.bindings)].name
	if candName == fallbackName {
		return fallbackName
	}
	candRegion, live := store.liveBindingNameRegionLocked(candName)
	if !live {
		return fallbackName
	}
	if candName.Region == fallbackName.Region {
		return candName
	}
	if fallbackName.Region == targetRegion.ID &&
		candRegion.State == RegionPrivate &&
		candRegion.Owner == owner &&
		candRegion.Lifetime > targetRegion.Lifetime &&
		(targetRegion.canonicalParent == 0 || candRegion.ID == targetRegion.canonicalParent) {
		return candName
	}
	return fallbackName
}

func (store *Store) transitionContextLayoutLocked(parentID uint32, name Ref, text string, mutable, indirect bool) uint32 {
	store.ensureContextLayoutsInitializedLocked()
	parent := &store.contextLayouts[parentID]
	tKey := contextTransitionKey{name: name, mutable: mutable, indirect: indirect}
	if nextID, exists := parent.transitions[tKey]; exists {
		return nextID
	}
	sKey := contextSemanticTransitionKey{text: text, mutable: mutable, indirect: indirect}
	if candID, exists := parent.semanticTransitions[sKey]; exists && store.contextLayoutHasDeadNameLocked(candID) {
		cand := &store.contextLayouts[candID]
		last := len(parent.bindings)
		if len(cand.bindings) == last+1 {
			oldName := cand.bindings[last].name
			delete(parent.transitions, contextTransitionKey{name: oldName, mutable: mutable, indirect: indirect})
			fresh := make([]contextBindingDescriptor, last+1)
			copy(fresh, parent.bindings)
			fresh[last] = contextBindingDescriptor{
				name:     name,
				text:     text,
				offset:   parent.slotCount,
				mutable:  mutable,
				indirect: indirect,
			}
			cand.bindings = fresh
			cand.sharedTail = false
			cand.lookup = nil
			clear(cand.transitions)
			if parent.transitions == nil {
				parent.transitions = make(map[contextTransitionKey]uint32, 4)
			}
			parent.transitions[tKey] = candID
			return candID
		}
	}
	desc := contextBindingDescriptor{
		name:     name,
		text:     text,
		offset:   parent.slotCount,
		mutable:  mutable,
		indirect: indirect,
	}
	last := len(parent.bindings)
	var bindings []contextBindingDescriptor
	if !parent.sharedTail && last < cap(parent.bindings) {
		parent.sharedTail = true
		bindings = parent.bindings[:last+1]
		bindings[last] = desc
	} else {
		nextCap := cap(parent.bindings) * 2
		if nextCap < 8 {
			nextCap = 8
		}
		if nextCap < last+1 {
			nextCap = last + 1
		}
		bindings = make([]contextBindingDescriptor, last+1, nextCap)
		copy(bindings, parent.bindings)
		bindings[last] = desc
	}
	var inheritedLookup map[string]uint32
	if parent.lookup != nil && len(parent.transitions) == 0 {
		inheritedLookup = parent.lookup
		parent.lookup = nil
		inheritedLookup[text] = uint32(last)
	}
	nextID := uint32(len(store.contextLayouts))
	store.contextLayouts = append(store.contextLayouts, contextLayout{
		parent:    parentID,
		slotCount: parent.slotCount + desc.valueCount(),
		bindings:  bindings,
		lookup:    inheritedLookup,
	})
	parent = &store.contextLayouts[parentID]
	if parent.transitions == nil {
		parent.transitions = make(map[contextTransitionKey]uint32, 4)
	}
	parent.transitions[tKey] = nextID
	if parent.semanticTransitions == nil {
		parent.semanticTransitions = make(map[contextSemanticTransitionKey]uint32, 4)
	}
	if prevID, exists := parent.semanticTransitions[sKey]; !exists {
		parent.semanticTransitions[sKey] = nextID
	} else if newRegion, newLive := store.liveBindingNameRegionLocked(name); newLive {
		prevLayout := &store.contextLayouts[prevID]
		prevRegion, prevLive := store.liveBindingNameRegionLocked(prevLayout.bindings[len(prevLayout.bindings)-1].name)
		if !prevLive || newRegion.Lifetime > prevRegion.Lifetime {
			parent.semanticTransitions[sKey] = nextID
		}
	}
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
