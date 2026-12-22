package runtime

import (
	"errors"
	"fmt"

	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

const (
	proxyTargetProperty  = "\x00gossamer.proxy.target"
	proxyHandlerProperty = "\x00gossamer.proxy.handler"
)

func (intrinsics *Intrinsics) installProxyBuiltins(context *TaskContext) (memory.Ref, memory.Ref, error) {
	name, err := context.NewString("Proxy")
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	constructor, err := context.NewNativeConstructor(memory.RefValue(name), memory.NullValue(), 2, nativeProxyConstructor)
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	revocable, err := intrinsics.newBuiltinMethod(context, "revocable", 2, nativeProxyRevocable)
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	if err := defineData(context, constructor, "revocable", memory.RefValue(revocable), true, false, true); err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	reflectObject, err := context.NewHeapObject()
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	for _, method := range []struct {
		name  string
		arity uint32
		id    uint64
	}{
		{"get", 2, nativeReflectGet},
		{"set", 3, nativeReflectSet},
		{"has", 2, nativeReflectHas},
		{"deleteProperty", 2, nativeReflectDeleteProperty},
		{"apply", 3, nativeReflectApply},
		{"construct", 2, nativeReflectConstruct},
		{"ownKeys", 1, nativeReflectOwnKeys},
		{"getOwnPropertyDescriptor", 2, nativeReflectGetOwnPropertyDescriptor},
		{"defineProperty", 3, nativeReflectDefineProperty},
		{"getPrototypeOf", 1, nativeReflectGetPrototypeOf},
		{"setPrototypeOf", 2, nativeReflectSetPrototypeOf},
		{"isExtensible", 1, nativeReflectIsExtensible},
		{"preventExtensions", 1, nativeReflectPreventExtensions},
	} {
		callable, methodErr := intrinsics.newBuiltinMethod(context, method.name, method.arity, method.id)
		if methodErr != nil {
			return memory.Ref{}, memory.Ref{}, methodErr
		}
		if methodErr := defineData(context, reflectObject, method.name, memory.RefValue(callable), true, false, true); methodErr != nil {
			return memory.Ref{}, memory.Ref{}, methodErr
		}
	}
	return constructor, reflectObject, nil
}

func allocateProxyObject(execution *execution, targetVal, handlerVal memory.Value, revocable bool) (memory.Ref, error) {
	target, err := requireObjectLike(execution.context, targetVal, "Proxy target")
	if err != nil {
		return memory.Ref{}, err
	}
	handler, err := requireObjectLike(execution.context, handlerVal, "Proxy handler")
	if err != nil {
		return memory.Ref{}, err
	}
	proxy, err := execution.context.NewHeapObject()
	if err != nil {
		return memory.Ref{}, err
	}
	targetHeader, err := execution.context.DerefObjectHeader(target)
	if err != nil {
		return memory.Ref{}, err
	}
	if err := execution.context.SetPrototype(proxy, targetHeader.Prototype); err != nil {
		return memory.Ref{}, err
	}
	if err := defineData(execution.context, proxy, proxyTargetProperty, memory.RefValue(target), revocable, false, false); err != nil {
		return memory.Ref{}, err
	}
	if err := defineData(execution.context, proxy, proxyHandlerProperty, memory.RefValue(handler), revocable, false, false); err != nil {
		return memory.Ref{}, err
	}
	return proxy, nil
}

func builtinProxyConstructor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	proxy, err := allocateProxyObject(execution, argument(arguments, 0), argument(arguments, 1), false)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(proxy), nil
}

func builtinProxyRevocable(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	proxy, err := allocateProxyObject(execution, argument(arguments, 0), argument(arguments, 1), true)
	if err != nil {
		return memory.Value{}, err
	}
	revokeName, err := execution.context.NewString("")
	if err != nil {
		return memory.Value{}, err
	}
	revoke, err := execution.context.NewBoundNativeFunction(
		memory.RefValue(revokeName), memory.NullValue(), 0, nativeProxyRevoke, memory.RefValue(proxy),
	)
	if err != nil {
		return memory.Value{}, err
	}
	result, err := execution.context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, result, "proxy", memory.RefValue(proxy), true, true, true); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, result, "revoke", memory.RefValue(revoke), true, true, true); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(result), nil
}

func builtinProxyRevoke(execution *execution, _ memory.Ref, function memory.Function, _ memory.Value, _ []memory.Value) (memory.Value, error) {
	if len(function.Captures) != 1 || !function.Captures[0].IsRef() {
		return memory.Value{}, fmt.Errorf("%w: Proxy revoke has invalid capture", ErrNativeFunction)
	}
	proxy := function.Captures[0].Ref()
	targetKey, err := execution.context.NewString(proxyTargetProperty)
	if err != nil {
		return memory.Value{}, err
	}
	handlerKey, err := execution.context.NewString(proxyHandlerProperty)
	if err != nil {
		return memory.Value{}, err
	}
	if err := execution.context.SetProperty(proxy, targetKey, memory.NullValue()); err != nil {
		return memory.Value{}, err
	}
	if err := execution.context.SetProperty(proxy, handlerKey, memory.NullValue()); err != nil {
		return memory.Value{}, err
	}
	return memory.UndefinedValue(), nil
}

func builtinReflectOwnKeys(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.ownKeys target"); err != nil {
		return memory.Value{}, err
	}
	keys, err := execution.ownPropertyKeys(target)
	if err != nil {
		return memory.Value{}, err
	}
	return valuesArray(execution.context, keys)
}

func builtinReflectGetOwnPropertyDescriptor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	if _, err := requireObjectLike(execution.context, argument(arguments, 0), "Reflect.getOwnPropertyDescriptor target"); err != nil {
		return memory.Value{}, err
	}
	return builtinObjectGetOwnPropertyDescriptor(execution, memory.Ref{}, memory.Function{}, memory.UndefinedValue(), arguments)
}

func builtinReflectGet(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.get target"); err != nil {
		return memory.Value{}, err
	}
	receiver := target
	if len(arguments) >= 3 {
		receiver = arguments[2]
	}
	value, found, err := execution.getPropertyWithReceiver(target, argument(arguments, 1), receiver)
	if err != nil {
		return memory.Value{}, err
	}
	if !found {
		return memory.UndefinedValue(), nil
	}
	return value, nil
}

func builtinReflectSet(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.set target"); err != nil {
		return memory.Value{}, err
	}
	key := argument(arguments, 1)
	value := argument(arguments, 2)
	receiver := target
	if len(arguments) >= 4 {
		receiver = arguments[3]
	}
	if proxyTarget, handler, proxy, err := execution.proxyRecord(target); err != nil {
		return memory.Value{}, err
	} else if proxy {
		trap, found, trapErr := execution.proxyTrap(handler, "set")
		if trapErr != nil {
			return memory.Value{}, trapErr
		}
		if found {
			keyRef, keyErr := execution.propertyName(key)
			if keyErr != nil {
				return memory.Value{}, keyErr
			}
			callable, _ := requireRef(trap, "Proxy set trap")
			result, callErr := execution.call(callable, handler, []memory.Value{proxyTarget, memory.RefValue(keyRef), value, receiver}, callAny)
			if callErr != nil {
				return memory.Value{}, callErr
			}
			accepted, truthyErr := valueTruthy(execution.context, result)
			return memory.BoolValue(accepted), truthyErr
		}
		target = proxyTarget
	}
	err := execution.setPropertyValue(target, key, value)
	if err != nil {
		if errors.Is(err, memory.ErrReadOnlyProperty) || errors.Is(err, memory.ErrNonConfigurable) {
			return memory.BoolValue(false), nil
		}
		return memory.Value{}, err
	}
	return memory.BoolValue(true), nil
}

func builtinReflectHas(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.has target"); err != nil {
		return memory.Value{}, err
	}
	present, err := execution.hasProperty(target, argument(arguments, 1))
	return memory.BoolValue(present), err
}

func builtinReflectDeleteProperty(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.deleteProperty target"); err != nil {
		return memory.Value{}, err
	}
	deleted, err := execution.deletePropertyValue(target, argument(arguments, 1))
	return memory.BoolValue(deleted), err
}

func builtinReflectApply(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target, err := requireCallable(execution.context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	argumentList := argument(arguments, 2)
	if _, err := requireObjectLike(execution.context, argumentList, "Reflect.apply argumentsList"); err != nil {
		return memory.Value{}, err
	}
	callArguments, err := createListFromArrayLike(execution, argumentList)
	if err != nil {
		return memory.Value{}, err
	}
	return execution.call(target, argument(arguments, 1), callArguments, callAny)
}

func builtinReflectConstruct(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireCallable(execution.context, target); err != nil {
		return memory.Value{}, fmt.Errorf("%w: Reflect.construct target is not a constructor", ErrNotConstructor)
	}
	argumentList := argument(arguments, 1)
	if _, err := requireObjectLike(execution.context, argumentList, "Reflect.construct argumentsList"); err != nil {
		return memory.Value{}, err
	}
	callArguments, err := createListFromArrayLike(execution, argumentList)
	if err != nil {
		return memory.Value{}, err
	}
	newTarget := target
	if len(arguments) >= 3 {
		newTarget = arguments[2]
		if _, err := requireCallable(execution.context, newTarget); err != nil {
			return memory.Value{}, fmt.Errorf("%w: Reflect.construct newTarget is not a constructor", ErrNotConstructor)
		}
	}
	return execution.constructValue(target, callArguments, newTarget)
}

func builtinReflectDefineProperty(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.defineProperty target"); err != nil {
		return memory.Value{}, err
	}
	name, err := execution.propertyName(argument(arguments, 1))
	if err != nil {
		return memory.Value{}, err
	}
	ok, err := execution.definePropertyValue(target, name, argument(arguments, 2), false)
	return memory.BoolValue(ok), err
}

func builtinReflectGetPrototypeOf(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.getPrototypeOf target"); err != nil {
		return memory.Value{}, err
	}
	return execution.objectGetPrototypeOf(target)
}

func builtinReflectSetPrototypeOf(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.setPrototypeOf target"); err != nil {
		return memory.Value{}, err
	}
	prototype := argument(arguments, 1)
	if prototype.Kind() != memory.ValueNull {
		if _, err := requireObjectLike(execution.context, prototype, "Reflect.setPrototypeOf prototype"); err != nil {
			return memory.Value{}, err
		}
	}
	ok, err := execution.setPrototypeOfValue(target, prototype, false)
	return memory.BoolValue(ok), err
}

func builtinReflectIsExtensible(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.isExtensible target"); err != nil {
		return memory.Value{}, err
	}
	extensible, err := execution.isExtensible(target)
	return memory.BoolValue(extensible), err
}

func builtinReflectPreventExtensions(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Reflect.preventExtensions target"); err != nil {
		return memory.Value{}, err
	}
	prevented, err := execution.preventExtensions(target)
	return memory.BoolValue(prevented), err
}

func (execution *execution) proxyRecord(value memory.Value) (target, handler memory.Value, proxy bool, err error) {
	if !value.IsRef() {
		return memory.Value{}, memory.Value{}, false, nil
	}
	target, handler, proxy, err = execution.context.ProxyPair(value.Ref(), proxyTargetProperty, proxyHandlerProperty)
	if err != nil || !proxy {
		return memory.Value{}, memory.Value{}, false, err
	}
	if target.Kind() == memory.ValueNull || handler.Kind() == memory.ValueNull {
		return memory.Value{}, memory.Value{}, false, fmt.Errorf("%w: Cannot perform operation on a Proxy that has been revoked", ErrOperandType)
	}
	if !target.IsRef() || !handler.IsRef() {
		return memory.Value{}, memory.Value{}, false, fmt.Errorf("%w: corrupt Proxy record", ErrOperandType)
	}
	return target, handler, true, nil
}

func (execution *execution) proxyApply(target, handler, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if _, err := requireCallable(execution.context, target); err != nil {
		return memory.Value{}, fmt.Errorf("%w: Proxy target is not callable", ErrNotCallable)
	}
	trap, found, err := execution.proxyTrap(handler, "apply")
	if err != nil {
		return memory.Value{}, err
	}
	if !found {
		return execution.call(target.Ref(), this, arguments, callAny)
	}
	argArray, err := execution.context.NewArray(uint32(len(arguments)))
	if err != nil {
		return memory.Value{}, err
	}
	for index, arg := range arguments {
		if err := execution.context.SetArrayElement(argArray, uint32(index), arg); err != nil {
			return memory.Value{}, err
		}
	}
	callable, _ := requireRef(trap, "Proxy apply trap")
	return execution.call(callable, handler, []memory.Value{target, this, memory.RefValue(argArray)}, callAny)
}

func (execution *execution) constructValue(callee memory.Value, arguments []memory.Value, newTarget memory.Value) (memory.Value, error) {
	if proxyTarget, handler, proxy, err := execution.proxyRecord(callee); err != nil {
		return memory.Value{}, err
	} else if proxy {
		trap, found, trapErr := execution.proxyTrap(handler, "construct")
		if trapErr != nil {
			return memory.Value{}, trapErr
		}
		if !found {
			return execution.constructValue(proxyTarget, arguments, newTarget)
		}
		argArray, err := execution.context.NewArray(uint32(len(arguments)))
		if err != nil {
			return memory.Value{}, err
		}
		for index, arg := range arguments {
			if err := execution.context.SetArrayElement(argArray, uint32(index), arg); err != nil {
				return memory.Value{}, err
			}
		}
		callable, _ := requireRef(trap, "Proxy construct trap")
		result, err := execution.call(callable, handler, []memory.Value{proxyTarget, memory.RefValue(argArray), newTarget}, callAny)
		if err != nil {
			return memory.Value{}, err
		}
		if _, err := requireObjectLike(execution.context, result, "Proxy construct trap result"); err != nil {
			return memory.Value{}, err
		}
		return result, nil
	}
	calleeRef, err := requireRef(callee, "constructor")
	if err != nil {
		return memory.Value{}, fmt.Errorf("%w: %v", ErrNotConstructor, err)
	}
	descriptor, err := execution.context.LoadFunction(calleeRef)
	if err != nil {
		return memory.Value{}, fmt.Errorf("%w: %v", ErrNotConstructor, err)
	}
	if !descriptor.Constructible {
		return memory.Value{}, ErrNotConstructor
	}
	constructed, err := execution.context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	prototypeName, err := execution.context.NewString("prototype")
	if err != nil {
		return memory.Value{}, err
	}
	prototype, present, err := execution.getProperty(newTarget, memory.RefValue(prototypeName))
	if err != nil {
		return memory.Value{}, err
	}
	if present && prototype.IsRef() {
		if headerErr := execution.context.CheckObjectLike(prototype.Ref()); headerErr == nil {
			if err := execution.context.SetPrototype(constructed, prototype); err != nil {
				return memory.Value{}, err
			}
		}
	}
	result, err := execution.call(calleeRef, memory.RefValue(constructed), arguments, callAny)
	if err != nil {
		return memory.Value{}, err
	}
	if result.IsRef() && execution.context.CheckObjectLike(result.Ref()) == nil {
		return result, nil
	}
	return memory.RefValue(constructed), nil
}

func (execution *execution) definePropertyValue(target memory.Value, name memory.Ref, descriptorObj memory.Value, throwOnReject bool) (bool, error) {
	if proxyTarget, handler, proxy, err := execution.proxyRecord(target); err != nil {
		return false, err
	} else if proxy {
		trap, found, trapErr := execution.proxyTrap(handler, "defineProperty")
		if trapErr != nil {
			return false, trapErr
		}
		if found {
			callable, _ := requireRef(trap, "Proxy defineProperty trap")
			result, callErr := execution.call(callable, handler, []memory.Value{proxyTarget, memory.RefValue(name), descriptorObj}, callAny)
			if callErr != nil {
				return false, callErr
			}
			return valueTruthy(execution.context, result)
		}
		target = proxyTarget
	}
	object, err := requireObjectLike(execution.context, target, "defineProperty target")
	if err != nil {
		return false, err
	}
	partial, err := parsePropertyDescriptor(execution, descriptorObj)
	if err != nil {
		return false, err
	}
	descriptor, err := resolvePropertyDescriptor(execution, object, name, partial)
	if err != nil {
		return false, err
	}
	if err := execution.context.DefineProperty(object, name, descriptor); err != nil {
		if !throwOnReject && (errors.Is(err, memory.ErrReadOnlyProperty) || errors.Is(err, memory.ErrNonConfigurable)) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (execution *execution) setPrototypeOfValue(target, prototype memory.Value, throwOnReject bool) (bool, error) {
	if proxyTarget, handler, proxy, err := execution.proxyRecord(target); err != nil {
		return false, err
	} else if proxy {
		trap, found, trapErr := execution.proxyTrap(handler, "setPrototypeOf")
		if trapErr != nil {
			return false, trapErr
		}
		if found {
			callable, _ := requireRef(trap, "Proxy setPrototypeOf trap")
			result, callErr := execution.call(callable, handler, []memory.Value{proxyTarget, prototype}, callAny)
			if callErr != nil {
				return false, callErr
			}
			return valueTruthy(execution.context, result)
		}
		target = proxyTarget
	}
	object, err := requireObjectLike(execution.context, target, "setPrototypeOf target")
	if err != nil {
		return false, err
	}
	if err := execution.context.SetPrototype(object, prototype); err != nil {
		if !throwOnReject && (errors.Is(err, memory.ErrReadOnlyProperty) || errors.Is(err, memory.ErrPrototypeCycle)) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (execution *execution) proxyTrap(handler memory.Value, name string) (memory.Value, bool, error) {
	key, err := execution.context.NewString(name)
	if err != nil {
		return memory.Value{}, false, err
	}
	trap, found, err := execution.getProperty(handler, memory.RefValue(key))
	if err != nil || !found || trap.Kind() == memory.ValueUndefined || trap.Kind() == memory.ValueNull {
		return memory.Value{}, false, err
	}
	if _, err := requireCallable(execution.context, trap); err != nil {
		return memory.Value{}, false, err
	}
	return trap, true, nil
}

func (execution *execution) proxyGet(proxy, target, handler, key, receiver memory.Value) (memory.Value, bool, error) {
	trap, found, err := execution.proxyTrap(handler, "get")
	if err != nil {
		return memory.Value{}, false, err
	}
	if !found {
		return execution.getPropertyWithReceiver(target, key, receiver)
	}
	callable, _ := requireRef(trap, "Proxy get trap")
	value, err := execution.call(callable, handler, []memory.Value{target, key, receiver}, callAny)
	return value, true, err
}

func (execution *execution) proxySet(proxy, target, handler, key, value memory.Value) error {
	trap, found, err := execution.proxyTrap(handler, "set")
	if err != nil {
		return err
	}
	if !found {
		return execution.setPropertyValue(target, key, value)
	}
	callable, _ := requireRef(trap, "Proxy set trap")
	result, err := execution.call(callable, handler, []memory.Value{target, key, value, proxy}, callAny)
	if err != nil {
		return err
	}
	accepted, err := valueTruthy(execution.context, result)
	if err != nil {
		return err
	}
	if !accepted {
		return memory.ErrReadOnlyProperty
	}
	return nil
}

func (execution *execution) proxyHas(target, handler, key memory.Value) (bool, error) {
	trap, found, err := execution.proxyTrap(handler, "has")
	if err != nil {
		return false, err
	}
	if !found {
		return execution.hasProperty(target, key)
	}
	callable, _ := requireRef(trap, "Proxy has trap")
	result, err := execution.call(callable, handler, []memory.Value{target, key}, callAny)
	if err != nil {
		return false, err
	}
	return valueTruthy(execution.context, result)
}

func (execution *execution) proxyDelete(target, handler, key memory.Value) (bool, error) {
	trap, found, err := execution.proxyTrap(handler, "deleteProperty")
	if err != nil {
		return false, err
	}
	if !found {
		return execution.deletePropertyValue(target, key)
	}
	callable, _ := requireRef(trap, "Proxy deleteProperty trap")
	result, err := execution.call(callable, handler, []memory.Value{target, key}, callAny)
	if err != nil {
		return false, err
	}
	return valueTruthy(execution.context, result)
}

func (execution *execution) proxyOwnPropertyDescriptor(target, handler, key memory.Value) (memory.Value, bool, error) {
	trap, found, err := execution.proxyTrap(handler, "getOwnPropertyDescriptor")
	if err != nil {
		return memory.Value{}, false, err
	}
	if !found {
		return execution.ordinaryOwnPropertyDescriptor(target, key)
	}
	callable, _ := requireRef(trap, "Proxy getOwnPropertyDescriptor trap")
	result, err := execution.call(callable, handler, []memory.Value{target, key}, callAny)
	if err != nil {
		return memory.Value{}, false, err
	}
	if result.Kind() == memory.ValueUndefined {
		return result, false, nil
	}
	if _, err := requireObjectLike(execution.context, result, "Proxy property descriptor"); err != nil {
		return memory.Value{}, false, err
	}
	return result, true, nil
}

func (execution *execution) ordinaryOwnPropertyDescriptor(target, key memory.Value) (memory.Value, bool, error) {
	value, err := builtinObjectGetOwnPropertyDescriptorOrdinary(execution, target, key)
	return value, value.Kind() != memory.ValueUndefined, err
}

func (execution *execution) ownPropertyKeys(target memory.Value) ([]memory.Ref, error) {
	proxyTarget, handler, proxy, err := execution.proxyRecord(target)
	if err != nil {
		return nil, err
	}
	if proxy {
		trap, found, err := execution.proxyTrap(handler, "ownKeys")
		if err != nil {
			return nil, err
		}
		if found {
			callable, _ := requireRef(trap, "Proxy ownKeys trap")
			result, err := execution.call(callable, handler, []memory.Value{proxyTarget}, callAny)
			if err != nil {
				return nil, err
			}
			return propertyKeyList(execution.context, result)
		}
		target = proxyTarget
	}
	keys, err := ownStringPropertyKeys(execution, target, true)
	if err != nil {
		return nil, err
	}
	result := make([]memory.Ref, 0, len(keys))
	for _, key := range keys {
		result = append(result, key)
	}
	header, err := execution.context.DerefObjectHeader(target.Ref())
	if err != nil {
		return nil, err
	}
	for _, property := range header.Properties {
		kind, kindErr := execution.context.HeapKind(property.Name)
		if kindErr != nil {
			return nil, kindErr
		}
		if kind == memory.HeapSymbol {
			result = append(result, property.Name)
		}
	}
	return result, nil
}

func propertyKeyList(context *TaskContext, value memory.Value) ([]memory.Ref, error) {
	if !value.IsRef() {
		return nil, fmt.Errorf("%w: Proxy ownKeys result is not an Object", ErrOperandType)
	}
	kind, err := context.HeapKind(value.Ref())
	if err != nil {
		return nil, err
	}
	if kind != memory.HeapArray {
		return nil, fmt.Errorf("%w: Proxy ownKeys result is not an Array", ErrOperandType)
	}
	array, err := context.DerefArray(value.Ref())
	if err != nil {
		return nil, err
	}
	result := make([]memory.Ref, 0, len(array.Elements))
	for _, element := range array.Elements {
		if !element.Value.IsRef() {
			return nil, fmt.Errorf("%w: Proxy ownKeys returned a non-property key", ErrOperandType)
		}
		keyKind, kindErr := context.HeapKind(element.Value.Ref())
		if kindErr != nil {
			return nil, kindErr
		}
		if keyKind != memory.HeapString && keyKind != memory.HeapSymbol {
			return nil, fmt.Errorf("%w: Proxy ownKeys returned a non-property key", ErrOperandType)
		}
		result = append(result, element.Value.Ref())
	}
	return result, nil
}

func (execution *execution) arrayReceiver(value memory.Value) (memory.Ref, error) {
	seen := make(map[memory.Ref]bool)
	for {
		if !value.IsRef() {
			return memory.Ref{}, fmt.Errorf("%w: Array receiver", ErrOperandType)
		}
		if seen[value.Ref()] {
			return memory.Ref{}, fmt.Errorf("%w: cyclic Proxy target", ErrOperandType)
		}
		seen[value.Ref()] = true
		target, _, proxy, err := execution.proxyRecord(value)
		if err != nil {
			return memory.Ref{}, err
		}
		if !proxy {
			return requireArray(execution.context, value)
		}
		value = target
	}
}

func (execution *execution) proxyGetPrototypeOf(target, handler memory.Value) (memory.Value, bool, error) {
	trap, found, err := execution.proxyTrap(handler, "getPrototypeOf")
	if err != nil {
		return memory.Value{}, false, err
	}
	if !found {
		return memory.Value{}, false, nil
	}
	callable, _ := requireRef(trap, "Proxy getPrototypeOf trap")
	result, err := execution.call(callable, handler, []memory.Value{target}, callAny)
	if err != nil {
		return memory.Value{}, false, err
	}
	if result.Kind() == memory.ValueNull {
		return result, true, nil
	}
	if _, err := requireObjectLike(execution.context, result, "Proxy getPrototypeOf trap result"); err != nil {
		return memory.Value{}, false, err
	}
	return result, true, nil
}
