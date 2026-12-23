package nativeengine

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/dom"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
	"github.com/JediWattson/gossamer/internal/runtime/ownership"
)

type canonicalCacheEntry struct {
	key   string
	value memory.Ref
}

type canonicalCache struct {
	ref     memory.Ref
	wrapper bool
	entries []canonicalCacheEntry
}

type evacuatedMutationObserver struct {
	id           uint64
	callback     browser.ValueHandle
	wrapper      memory.Ref
	function     memory.Ref
	resize       bool
	intersection bool
}

type evacuatedEventListener struct {
	key      eventListenerKey
	listener eventListener
	wrapper  memory.Ref
	function memory.Ref
}

// CollectGarbage runs the native owner-local tracing collector between tasks.
// Canonical identity caches are evacuated before tracing so they do not turn
// weak wrapper identity into lifetime ownership. Surviving values are restored
// under newly allocated keys after the checkpoint.
func (realm *Realm) CollectGarbage(lifetimes ...browser.NodeWrapperLifetimeHost) error {
	if realm == nil {
		return ErrRealmClosed
	}
	var listenerLifetime browser.NodeEventListenerLifetimeHost
	var observerLifetime browser.NodeObserverLifetimeHost
	var connectedHost browser.NodeConnectedHost
	if len(lifetimes) != 0 {
		listenerLifetime, _ = lifetimes[0].(browser.NodeEventListenerLifetimeHost)
		observerLifetime, _ = lifetimes[0].(browser.NodeObserverLifetimeHost)
		connectedHost, _ = lifetimes[0].(browser.NodeConnectedHost)
	}
	var externalRoots []memory.Ref
	if len(lifetimes) != 0 {
		if roots, ok := lifetimes[0].(browser.NativeMemoryRootHost); ok {
			externalRoots = roots.NativeMemoryRoots()
		}
	}
	realm.mutex.Lock()
	handles, err := realm.collectGarbageLocked(len(lifetimes) != 0, listenerLifetime, observerLifetime, connectedHost, externalRoots)
	realm.mutex.Unlock()
	if err != nil {
		return err
	}
	if len(handles) == 0 {
		return nil
	}
	if len(lifetimes) == 0 || lifetimes[0] == nil {
		return fmt.Errorf("nativeengine: host cannot release %d collected DOM wrappers", len(handles))
	}
	return lifetimes[0].ReleaseNodeWrappers(handles)
}

func (realm *Realm) collectGarbageLocked(
	drainWrappers bool,
	listenerLifetime browser.NodeEventListenerLifetimeHost,
	observerLifetime browser.NodeObserverLifetimeHost,
	connectedHost browser.NodeConnectedHost,
	externalRoots []memory.Ref,
) ([]browser.NodeHandle, error) {
	if realm.closed {
		return nil, ErrRealmClosed
	}
	if realm.activeTask != 0 {
		return nil, ErrCheckpointRequired
	}
	if realm.runtime == nil || realm.persistent == nil {
		return nil, nil
	}

	store := realm.runtime.Store()
	owner := realm.runtime.Owner()
	caches := []canonicalCache{
		{ref: realm.persistentWrapperCache, wrapper: true},
		{ref: realm.persistentFacadeCache},
		{ref: realm.persistentCollectionCache},
	}
	for index := range caches {
		entries, err := snapshotCanonicalCache(store, owner, caches[index].ref)
		if err != nil {
			return nil, err
		}
		caches[index].entries = entries
	}
	for _, cache := range caches {
		if err := store.MapClear(owner, cache.ref); err != nil {
			return nil, err
		}
	}
	observers, err := realm.evacuateMutationObserversLocked(store, owner)
	if err != nil {
		return nil, err
	}
	listeners, connectedListenerRoots, err := realm.evacuateEventListenersLocked(store, owner, caches[0].entries, connectedHost)
	if err != nil {
		return nil, err
	}
	if len(connectedListenerRoots) != 0 {
		externalRoots = append(append([]memory.Ref(nil), externalRoots...), connectedListenerRoots...)
	}

	_, collectErr := realm.runtime.CollectNativeRegionsWithOptionalRoots(realm.ownedRegionsLocked(), externalRoots, realm.persistent.Roots()...)
	if collectErr == nil && len(realm.promotedRegions) != 0 {
		kept := realm.promotedRegions[:0]
		for _, id := range realm.promotedRegions {
			if meta, metaErr := store.RegionMetadata(id); metaErr == nil && meta.State != memory.RegionDestroyed {
				kept = append(kept, id)
			}
		}
		realm.promotedRegions = kept
	}
	collected, restoreErr := realm.restoreCanonicalCachesLocked(caches)
	observerRestoreErr := realm.restoreMutationObserversLocked(store, owner, observers, observerLifetime)
	listenerRestoreErr := realm.restoreEventListenersLocked(store, owner, listeners, listenerLifetime)
	if collectErr != nil || restoreErr != nil || observerRestoreErr != nil || listenerRestoreErr != nil {
		return nil, errors.Join(collectErr, restoreErr, observerRestoreErr, listenerRestoreErr)
	}
	realm.collectedWrappers = append(realm.collectedWrappers, collected...)
	if realm.verifyHeapInvariants {
		verifier := realm.heapInvariantVerifier
		if verifier == nil {
			verifier = (*memory.Store).CheckInvariants
		}
		if err := verifier(store); err != nil {
			return nil, fmt.Errorf("nativeengine: verify heap after collection: %w", err)
		}
	}
	if !drainWrappers || len(realm.collectedWrappers) == 0 {
		return nil, nil
	}
	handles := append([]browser.NodeHandle(nil), realm.collectedWrappers...)
	realm.collectedWrappers = nil
	return handles, nil
}

func (realm *Realm) evacuateMutationObserversLocked(store *memory.Store, owner ownership.OwnerID) ([]evacuatedMutationObserver, error) {
	observers := make([]evacuatedMutationObserver, 0, len(realm.mutationObservers)+len(realm.resizeObservers)+len(realm.intersectionObservers))
	for id, state := range realm.mutationObservers {
		observerKey := memory.NumberValue(float64(id))
		wrapper, found, err := store.MapGet(owner, realm.persistentObserverCache, observerKey)
		if err != nil || !found || !wrapper.IsRef() {
			return nil, errors.Join(err, fmt.Errorf("nativeengine: MutationObserver %d lost its wrapper", id))
		}
		callbackKey := memory.NumberValue(float64(state.Callback))
		function, found, err := store.MapGet(owner, realm.persistentCallbackCache, callbackKey)
		if err != nil || !found || !function.IsRef() {
			return nil, errors.Join(err, fmt.Errorf("nativeengine: MutationObserver %d lost callback %d", id, state.Callback))
		}
		observers = append(observers, evacuatedMutationObserver{
			id: id, callback: state.Callback, wrapper: wrapper.Ref(), function: function.Ref(),
		})
		if _, err := store.MapDelete(owner, realm.persistentCallbackCache, callbackKey); err != nil {
			return nil, err
		}
	}
	for id, state := range realm.resizeObservers {
		observerKey := resizeObserverCacheKey(id)
		wrapper, found, err := store.MapGet(owner, realm.persistentObserverCache, observerKey)
		if err != nil || !found || !wrapper.IsRef() {
			return nil, errors.Join(err, fmt.Errorf("nativeengine: ResizeObserver %d lost its wrapper", id))
		}
		callbackKey := memory.NumberValue(float64(state.Callback))
		function, found, err := store.MapGet(owner, realm.persistentCallbackCache, callbackKey)
		if err != nil || !found || !function.IsRef() {
			return nil, errors.Join(err, fmt.Errorf("nativeengine: ResizeObserver %d lost callback %d", id, state.Callback))
		}
		observers = append(observers, evacuatedMutationObserver{
			id: id, callback: state.Callback, wrapper: wrapper.Ref(), function: function.Ref(), resize: true,
		})
		if _, err := store.MapDelete(owner, realm.persistentCallbackCache, callbackKey); err != nil {
			return nil, err
		}
	}
	for id, state := range realm.intersectionObservers {
		keyRef, err := store.AllocString(owner, realm.persistentRegion, "io:"+strconv.FormatUint(id, 10))
		if err != nil {
			return nil, err
		}
		wrapper, found, getErr := store.MapGet(owner, realm.persistentObserverCache, memory.RefValue(keyRef))
		freeErr := store.Free(owner, keyRef)
		if getErr != nil || freeErr != nil || !found || !wrapper.IsRef() {
			return nil, errors.Join(getErr, freeErr, fmt.Errorf("nativeengine: IntersectionObserver %d lost its wrapper", id))
		}
		callbackKey := memory.NumberValue(float64(state.Callback))
		function, found, err := store.MapGet(owner, realm.persistentCallbackCache, callbackKey)
		if err != nil || !found || !function.IsRef() {
			return nil, errors.Join(err, fmt.Errorf("nativeengine: IntersectionObserver %d lost callback %d", id, state.Callback))
		}
		observers = append(observers, evacuatedMutationObserver{
			id: id, callback: state.Callback, wrapper: wrapper.Ref(), function: function.Ref(), intersection: true,
		})
		if _, err := store.MapDelete(owner, realm.persistentCallbackCache, callbackKey); err != nil {
			return nil, err
		}
	}
	if err := store.MapClear(owner, realm.persistentObserverCache); err != nil {
		return nil, err
	}
	return observers, nil
}

func (realm *Realm) restoreMutationObserversLocked(
	store *memory.Store,
	owner ownership.OwnerID,
	observers []evacuatedMutationObserver,
	lifetime browser.NodeObserverLifetimeHost,
) error {
	for _, observer := range observers {
		if _, err := store.Kind(owner, observer.wrapper); err != nil {
			if errors.Is(err, memory.ErrStaleRef) {
				if observer.resize {
					state := realm.resizeObservers[observer.id]
					delete(realm.resizeObservers, observer.id)
					if state != nil && len(state.Observations) != 0 {
						if lifetime == nil {
							return fmt.Errorf("nativeengine: browser host does not expose observer target lifetimes")
						}
						for _, observation := range state.Observations {
							if releaseErr := lifetime.ReleaseNodeObserverTarget(observation.Target); releaseErr != nil {
								return releaseErr
							}
						}
					}
				} else if observer.intersection {
					state := realm.intersectionObservers[observer.id]
					delete(realm.intersectionObservers, observer.id)
					if state != nil && len(state.Observations) != 0 {
						if lifetime == nil {
							return fmt.Errorf("nativeengine: browser host does not expose observer target lifetimes")
						}
						for _, observation := range state.Observations {
							if releaseErr := lifetime.ReleaseNodeObserverTarget(observation.Target); releaseErr != nil {
								return releaseErr
							}
						}
					}
				} else {
					state := realm.mutationObservers[observer.id]
					delete(realm.mutationObservers, observer.id)
					if state != nil && state.Target != (browser.NodeHandle{}) {
						if lifetime == nil {
							return fmt.Errorf("nativeengine: browser host does not expose observer target lifetimes")
						}
						if releaseErr := lifetime.ReleaseNodeObserverTarget(state.Target); releaseErr != nil {
							return releaseErr
						}
					}
				}
				continue
			}
			return err
		}
		label := "MutationObserver"
		observerKey := memory.NumberValue(float64(observer.id))
		if observer.resize {
			label = "ResizeObserver"
			observerKey = resizeObserverCacheKey(observer.id)
		} else if observer.intersection {
			label = "IntersectionObserver"
			keyRef, err := store.AllocString(owner, realm.persistentRegion, "io:"+strconv.FormatUint(observer.id, 10))
			if err != nil {
				return err
			}
			observerKey = memory.RefValue(keyRef)
		}
		if _, err := store.Kind(owner, observer.function); err != nil {
			return fmt.Errorf("nativeengine: live %s %d lost callback: %w", label, observer.id, err)
		}
		if err := store.MapSet(owner, realm.persistentObserverCache, observerKey, memory.RefValue(observer.wrapper)); err != nil {
			return err
		}
		if err := store.MapSet(owner, realm.persistentCallbackCache, memory.NumberValue(float64(observer.callback)), memory.RefValue(observer.function)); err != nil {
			return err
		}
	}
	return nil
}

func (realm *Realm) evacuateEventListenersLocked(store *memory.Store, owner ownership.OwnerID, wrappers []canonicalCacheEntry, connectedHost browser.NodeConnectedHost) ([]evacuatedEventListener, []memory.Ref, error) {
	byTarget := make(map[eventTargetID]memory.Ref, len(wrappers))
	for _, entry := range wrappers {
		handle, err := parseNodeCacheKey(entry.key)
		if err != nil {
			return nil, nil, err
		}
		byTarget[nodeEventTarget(handle)] = entry.value
	}
	listeners := make([]evacuatedEventListener, 0)
	var connectedRoots []memory.Ref
	seenConnected := make(map[eventTargetID]struct{})
	for key, registered := range realm.listeners {
		if key.Target.isHostObject() {
			// Window and visualViewport listeners live for the Realm and retain their callbacks.
			continue
		}
		wrapper, found := byTarget[key.Target]
		if !found {
			return nil, nil, fmt.Errorf("nativeengine: event target %#v lost its wrapper", key.Target)
		}
		if connectedHost != nil {
			if _, already := seenConnected[key.Target]; already {
				continue
			}
			if connected, connErr := connectedHost.IsNodeConnected(key.Target.nodeHandle()); connErr == nil && connected {
				seenConnected[key.Target] = struct{}{}
				connectedRoots = append(connectedRoots, wrapper)
				continue
			}
		}
		for _, listener := range registered {
			callbackKey := memory.NumberValue(float64(listener.Handle))
			function, found, err := store.MapGet(owner, realm.persistentCallbackCache, callbackKey)
			if err != nil || !found || !function.IsRef() {
				return nil, nil, errors.Join(err, fmt.Errorf("nativeengine: event listener %d lost its callback", listener.Handle))
			}
			listeners = append(listeners, evacuatedEventListener{
				key: key, listener: listener, wrapper: wrapper, function: function.Ref(),
			})
			if _, err := store.MapDelete(owner, realm.persistentCallbackCache, callbackKey); err != nil {
				return nil, nil, err
			}
		}
	}
	return listeners, connectedRoots, nil
}

func (realm *Realm) restoreEventListenersLocked(store *memory.Store, owner ownership.OwnerID, listeners []evacuatedEventListener, lifetime browser.NodeEventListenerLifetimeHost) error {
	deadTargets := make(map[eventTargetID]struct{})
	for _, evacuated := range listeners {
		if _, err := store.Kind(owner, evacuated.wrapper); err != nil {
			if !errors.Is(err, memory.ErrStaleRef) {
				return err
			}
			registered := realm.listeners[evacuated.key]
			for index, listener := range registered {
				if listener.Handle != evacuated.listener.Handle {
					continue
				}
				copy(registered[index:], registered[index+1:])
				registered[len(registered)-1] = eventListener{}
				registered = registered[:len(registered)-1]
				break
			}
			if len(registered) == 0 {
				delete(realm.listeners, evacuated.key)
			} else {
				realm.listeners[evacuated.key] = registered
			}
			if realm.listenerTargets[evacuated.key.Target] <= 1 {
				delete(realm.listenerTargets, evacuated.key.Target)
				deadTargets[evacuated.key.Target] = struct{}{}
			} else {
				realm.listenerTargets[evacuated.key.Target]--
			}
			continue
		}
		if _, err := store.Kind(owner, evacuated.function); err != nil {
			return fmt.Errorf("nativeengine: live event listener %d lost callback: %w", evacuated.listener.Handle, err)
		}
		if err := store.MapSet(owner, realm.persistentCallbackCache, memory.NumberValue(float64(evacuated.listener.Handle)), memory.RefValue(evacuated.function)); err != nil {
			return err
		}
	}
	if len(deadTargets) == 0 {
		return nil
	}
	if lifetime == nil {
		return fmt.Errorf("nativeengine: browser host does not expose event listener lifetimes")
	}
	for target := range deadTargets {
		if err := lifetime.ReleaseNodeEventTarget(target.nodeHandle()); err != nil {
			return err
		}
	}
	return nil
}

func snapshotCanonicalCache(store *memory.Store, owner ownership.OwnerID, ref memory.Ref) ([]canonicalCacheEntry, error) {
	if ref == (memory.Ref{}) {
		return nil, fmt.Errorf("nativeengine: canonical cache is unavailable")
	}
	cache, err := store.DerefMap(owner, ref)
	if err != nil {
		return nil, err
	}
	entries := make([]canonicalCacheEntry, 0, len(cache.Entries))
	for _, entry := range cache.Entries {
		if !entry.Key.IsRef() || !entry.Value.IsRef() {
			return nil, fmt.Errorf("nativeengine: canonical cache entry is not Ref-backed")
		}
		key, err := store.DerefString(owner, entry.Key.Ref())
		if err != nil {
			return nil, err
		}
		entries = append(entries, canonicalCacheEntry{key: key, value: entry.Value.Ref()})
	}
	return entries, nil
}

func (realm *Realm) restoreCanonicalCachesLocked(caches []canonicalCache) ([]browser.NodeHandle, error) {
	store := realm.runtime.Store()
	owner := realm.runtime.Owner()
	collected := make([]browser.NodeHandle, 0)
	for _, cache := range caches {
		for _, entry := range cache.entries {
			if _, err := store.Kind(owner, entry.value); err != nil {
				if !errors.Is(err, memory.ErrStaleRef) {
					return nil, err
				}
				if cache.wrapper {
					handle, err := parseNodeCacheKey(entry.key)
					if err != nil {
						return nil, err
					}
					delete(realm.canvas2DStates, handle)
					collected = append(collected, handle)
				}
				continue
			}
			key, err := store.AllocString(owner, realm.persistentRegion, entry.key)
			if err != nil {
				return nil, err
			}
			if err := store.MapSet(owner, cache.ref, memory.RefValue(key), memory.RefValue(entry.value)); err != nil {
				_ = store.Free(owner, key)
				return nil, err
			}
		}
	}
	return collected, nil
}

func parseNodeCacheKey(key string) (browser.NodeHandle, error) {
	documentText, nodeText, found := strings.Cut(key, ":")
	if !found {
		return browser.NodeHandle{}, fmt.Errorf("nativeengine: invalid node wrapper cache key %q", key)
	}
	document, err := strconv.ParseUint(documentText, 10, 64)
	if err != nil {
		return browser.NodeHandle{}, fmt.Errorf("nativeengine: invalid node wrapper document %q: %w", documentText, err)
	}
	node, err := strconv.ParseUint(nodeText, 10, 32)
	if err != nil {
		return browser.NodeHandle{}, fmt.Errorf("nativeengine: invalid node wrapper id %q: %w", nodeText, err)
	}
	return browser.NodeHandle{Document: browser.DocumentGeneration(document), Node: dom.NodeID(node)}, nil
}
