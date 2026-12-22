package memory

// ArrayElement is one present entry in a sparse native Array snapshot returned
// by DerefArray.
type ArrayElement struct {
	Index uint32
	Value Value
}

// Array is the defensive snapshot view returned by DerefArray.
type Array struct {
	ObjectHeader
	Length   uint32
	Elements []ArrayElement
}

type sparseArrayElement struct {
	index uint32
	value compactValue
}

// arrayStorage owns a uint32 length and a hybrid dense+sparse compactValue
// backing store inside typedPayloadArena. Dense indices [0, len(dense)) are
// stored as 8-byte compactValues (with compactHole marking holes); sparse
// entries strictly satisfy index >= len(dense) in ascending order.
type arrayStorage struct {
	header objectHeader
	length uint32
	dense  []compactValue
	sparse []sparseArrayElement
}

func (store *Store) cloneArraySnapshotLocked(storage *arrayStorage) Array {
	count := len(storage.sparse)
	for _, entry := range storage.dense {
		if entry != compactHole {
			count++
		}
	}
	var elements []ArrayElement
	if count > 0 {
		elements = make([]ArrayElement, 0, count)
		for index, entry := range storage.dense {
			if entry == compactHole {
				continue
			}
			elements = append(elements, ArrayElement{
				Index: uint32(index),
				Value: store.unpackValueLocked(entry),
			})
		}
		for _, entry := range storage.sparse {
			elements = append(elements, ArrayElement{
				Index: entry.index,
				Value: store.unpackValueLocked(entry.value),
			})
		}
	}
	return Array{
		ObjectHeader: store.snapshotObjectHeaderLocked(storage.header),
		Length:       storage.length,
		Elements:     elements,
	}
}
