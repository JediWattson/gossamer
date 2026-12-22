package memory

type Set struct {
	ObjectHeader
	Values []Value
}

type setStorage struct {
	header objectHeader
	values []compactValue
}

func (store *Store) cloneSetSnapshotLocked(set setStorage) Set {
	var values []Value
	if len(set.values) > 0 {
		values = make([]Value, len(set.values))
		for index, packed := range set.values {
			values[index] = store.unpackValueLocked(packed)
		}
	}
	return Set{ObjectHeader: store.snapshotObjectHeaderLocked(set.header), Values: values}
}
