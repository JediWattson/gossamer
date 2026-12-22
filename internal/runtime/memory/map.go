package memory

// MapEntry is one insertion-ordered SameValueZero key/value pair.
type MapEntry struct {
	Key   Value
	Value Value
}

type Map struct {
	ObjectHeader
	Entries []MapEntry
}

type compactMapEntry struct {
	key   compactValue
	value compactValue
}

type mapStorage struct {
	header  objectHeader
	entries []compactMapEntry
}

func (store *Store) cloneMapSnapshotLocked(value mapStorage) Map {
	var entries []MapEntry
	if len(value.entries) > 0 {
		entries = make([]MapEntry, len(value.entries))
		for index, entry := range value.entries {
			entries[index] = MapEntry{
				Key:   store.unpackValueLocked(entry.key),
				Value: store.unpackValueLocked(entry.value),
			}
		}
	}
	return Map{ObjectHeader: store.snapshotObjectHeaderLocked(value.header), Entries: entries}
}
