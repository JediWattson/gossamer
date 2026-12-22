package memory

// PromiseState is monotonic: Pending may become Fulfilled or Rejected exactly
// once.
type PromiseState uint8

const (
	PromisePending PromiseState = iota
	PromiseFulfilled
	PromiseRejected
)

// PromiseReaction retains optional Function handlers and an optional
// downstream Promise. Each field is null or the named heap kind.
type PromiseReaction struct {
	OnFulfilled Value
	OnRejected  Value
	Downstream  Value
}

// Promise stores settlement and reactions but performs no scheduling. Realm
// code explicitly drains reactions and queues their Functions.
type Promise struct {
	ObjectHeader
	State     PromiseState
	Result    Value
	Reactions []PromiseReaction
	Handled   bool
}

type PromiseSettlement struct {
	State     PromiseState
	Result    Value
	Reactions []PromiseReaction
}

type compactPromiseReaction struct {
	onFulfilled compactValue
	onRejected  compactValue
	downstream  compactValue
}

type promiseStorage struct {
	header    objectHeader
	result    compactValue
	reactions []compactPromiseReaction
	State     PromiseState
	Handled   bool
}

func (store *Store) unpackPromiseReactionsLocked(packed []compactPromiseReaction) []PromiseReaction {
	if len(packed) == 0 {
		return nil
	}
	reactions := make([]PromiseReaction, len(packed))
	for index, reaction := range packed {
		reactions[index] = PromiseReaction{
			OnFulfilled: store.unpackValueLocked(reaction.onFulfilled),
			OnRejected:  store.unpackValueLocked(reaction.onRejected),
			Downstream:  store.unpackValueLocked(reaction.downstream),
		}
	}
	return reactions
}

func (store *Store) clonePromiseSnapshotLocked(promise promiseStorage) Promise {
	return Promise{
		ObjectHeader: store.snapshotObjectHeaderLocked(promise.header),
		State:        promise.State,
		Result:       store.unpackValueLocked(promise.result),
		Reactions:    store.unpackPromiseReactionsLocked(promise.reactions),
		Handled:      promise.Handled,
	}
}
