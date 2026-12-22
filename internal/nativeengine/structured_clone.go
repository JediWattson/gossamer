package nativeengine

import (
	"fmt"

	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

const nativeGlobalStructuredClone uint64 = 20_600

func (realm *Realm) globalStructuredClone(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	value := argument(arguments, 0)
	var transfers []memory.Ref
	transferSeen := make(map[memory.Ref]struct{})
	if len(arguments) >= 2 && arguments[1].Kind() != memory.ValueUndefined && arguments[1].Kind() != memory.ValueNull {
		options := arguments[1]
		if !options.IsRef() {
			return memory.Value{}, fmt.Errorf("%w: structuredClone options must be an object", browserruntime.ErrOperandType)
		}
		transferKey, err := context.NewString("transfer")
		if err != nil {
			return memory.Value{}, err
		}
		_, desc, found, err := context.ResolvePropertyDescriptor(options.Ref(), transferKey)
		if err != nil {
			return memory.Value{}, err
		}
		if found {
			transferVal := desc.Value()
			if desc.Kind == memory.PropertyAccessor && desc.Getter().IsRef() {
				transferVal, err = realm.interpreter.CallWithoutCheckpoint(context, desc.Getter().Ref(), options)
				if err != nil {
					return memory.Value{}, err
				}
			}
			if transferVal.Kind() != memory.ValueUndefined {
				if !transferVal.IsRef() {
					return memory.Value{}, fmt.Errorf("%w: structuredClone transfer must be iterable", browserruntime.ErrOperandType)
				}
				kind, err := context.HeapKind(transferVal.Ref())
				if err != nil {
					return memory.Value{}, err
				}
				if kind != memory.HeapArray {
					return memory.Value{}, realm.throwDataCloneError(context, "structuredClone transfer list must be an array")
				}
				arr, err := context.DerefArray(transferVal.Ref())
				if err != nil {
					return memory.Value{}, err
				}
				for i := uint32(0); i < arr.Length; i++ {
					elem, present, err := context.ArrayElement(transferVal.Ref(), i)
					if err != nil {
						return memory.Value{}, err
					}
					if !present || !elem.IsRef() {
						return memory.Value{}, realm.throwDataCloneError(context, "value in transfer list is not transferable")
					}
					itemKind, err := context.HeapKind(elem.Ref())
					if err != nil {
						return memory.Value{}, err
					}
					if itemKind != memory.HeapArrayBuffer {
						return memory.Value{}, realm.throwDataCloneError(context, "value in transfer list is not transferable")
					}
					if _, dup := transferSeen[elem.Ref()]; dup {
						return memory.Value{}, realm.throwDataCloneError(context, "duplicate ArrayBuffer in transfer list")
					}
					buf, err := context.DerefArrayBuffer(elem.Ref())
					if err != nil {
						return memory.Value{}, err
					}
					if buf.Detached {
						return memory.Value{}, realm.throwDataCloneError(context, "ArrayBuffer in transfer list is already detached")
					}
					transferSeen[elem.Ref()] = struct{}{}
					transfers = append(transfers, elem.Ref())
				}
			}
		}
	}

	memo := make(map[memory.Ref]memory.Ref)
	cloned, err := realm.structuredCloneValue(context, value, memo)
	if err != nil {
		return memory.Value{}, err
	}
	for _, bufRef := range transfers {
		if err := context.DetachArrayBuffer(bufRef); err != nil {
			return memory.Value{}, err
		}
	}
	return cloned, nil
}

func (realm *Realm) throwDataCloneError(context *browserruntime.TaskContext, message string) error {
	exc, err := realm.newDOMExceptionValue(context, "DataCloneError", message)
	if err != nil {
		return err
	}
	return browserruntime.Throw(exc)
}

func (realm *Realm) structuredCloneValue(context *browserruntime.TaskContext, value memory.Value, memo map[memory.Ref]memory.Ref) (memory.Value, error) {
	switch value.Kind() {
	case memory.ValueUndefined, memory.ValueNull, memory.ValueBool, memory.ValueNumber:
		return value, nil
	case memory.ValueReference:
	default:
		return memory.Value{}, realm.throwDataCloneError(context, "value cannot be cloned")
	}
	ref := value.Ref()
	if existing, ok := memo[ref]; ok {
		return memory.RefValue(existing), nil
	}
	kind, err := context.HeapKind(ref)
	if err != nil {
		return memory.Value{}, err
	}
	switch kind {
	case memory.HeapString, memory.HeapBigInt:
		return value, nil

	case memory.HeapDate:
		date, err := context.DerefDate(ref)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewDate(date.Milliseconds)
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		return memory.RefValue(cloned), nil

	case memory.HeapRegExp:
		re, err := context.DerefRegExp(ref)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewRegExp(re.Pattern, re.Flags.String())
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		return memory.RefValue(cloned), nil

	case memory.HeapArrayBuffer:
		buf, err := context.DerefArrayBuffer(ref)
		if err != nil {
			return memory.Value{}, err
		}
		if buf.Detached {
			return memory.Value{}, realm.throwDataCloneError(context, "cannot clone detached ArrayBuffer")
		}
		copied := make([]byte, len(buf.Bytes))
		copy(copied, buf.Bytes)
		cloned, err := context.NewArrayBuffer(copied)
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		return memory.RefValue(cloned), nil

	case memory.HeapTypedArray:
		ta, err := context.DerefTypedArray(ref)
		if err != nil {
			return memory.Value{}, err
		}
		clonedBufVal, err := realm.structuredCloneValue(context, memory.RefValue(ta.Buffer), memo)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewTypedArray(clonedBufVal.Ref(), ta.Element, ta.ByteOffset, ta.Length)
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		return memory.RefValue(cloned), nil

	case memory.HeapArray:
		arr, err := context.DerefArray(ref)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewArray(arr.Length)
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		for _, elem := range arr.Elements {
			clonedElem, err := realm.structuredCloneValue(context, elem.Value, memo)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.SetArrayElement(cloned, elem.Index, clonedElem); err != nil {
				return memory.Value{}, err
			}
		}
		for _, prop := range arr.Properties {
			if !prop.Enumerable {
				continue
			}
			keyKind, err := context.HeapKind(prop.Name)
			if err != nil || keyKind != memory.HeapString {
				continue
			}
			propVal, err := realm.readCloneableProperty(context, value, prop)
			if err != nil {
				return memory.Value{}, err
			}
			clonedProp, err := realm.structuredCloneValue(context, propVal, memo)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.SetProperty(cloned, prop.Name, clonedProp); err != nil {
				return memory.Value{}, err
			}
		}
		return memory.RefValue(cloned), nil

	case memory.HeapMap:
		m, err := context.DerefMap(ref)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewMap()
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		for _, entry := range m.Entries {
			clonedKey, err := realm.structuredCloneValue(context, entry.Key, memo)
			if err != nil {
				return memory.Value{}, err
			}
			clonedVal, err := realm.structuredCloneValue(context, entry.Value, memo)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.MapSet(cloned, clonedKey, clonedVal); err != nil {
				return memory.Value{}, err
			}
		}
		return memory.RefValue(cloned), nil

	case memory.HeapSet:
		s, err := context.DerefSet(ref)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewSet()
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		for _, entry := range s.Values {
			clonedVal, err := realm.structuredCloneValue(context, entry, memo)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.SetAdd(cloned, clonedVal); err != nil {
				return memory.Value{}, err
			}
		}
		return memory.RefValue(cloned), nil

	case memory.HeapError:
		errObj, err := context.DerefError(ref)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewError(errObj.Kind, errObj.Message)
		if err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		if errObj.Stack.Kind() != memory.ValueUndefined {
			_ = context.SetErrorStack(cloned, errObj.Stack)
		}
		causeKey, err := context.NewString("cause")
		if err != nil {
			return memory.Value{}, err
		}
		if causeVal, found, err := context.GetOwnProperty(ref, causeKey); err == nil && found {
			clonedCause, err := realm.structuredCloneValue(context, causeVal, memo)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.DefineProperty(cloned, causeKey, memory.DataProperty(clonedCause, true, false, true)); err != nil {
				return memory.Value{}, err
			}
		}
		return memory.RefValue(cloned), nil

	case memory.HeapObject:
		if isDataView(context, ref) {
			bufRef, byteOffset, byteLength, err := requireDataView(context, value)
			if err != nil {
				return memory.Value{}, realm.throwDataCloneError(context, err.Error())
			}
			clonedBufVal, err := realm.structuredCloneValue(context, memory.RefValue(bufRef), memo)
			if err != nil {
				return memory.Value{}, err
			}
			clonedView, err := realm.dataViewConstructor(context, memory.UndefinedValue(), []memory.Value{
				clonedBufVal,
				memory.NumberValue(float64(byteOffset)),
				memory.NumberValue(float64(byteLength)),
			})
			if err != nil {
				return memory.Value{}, err
			}
			memo[ref] = clonedView.Ref()
			return clonedView, nil
		}
		if hasHostRecord(context, ref) || hasInternalSlot(context, ref, "[[WeakRefTarget]]") || ref == realm.bindings.window || ref == realm.bindings.document || ref == realm.bindings.location || ref == realm.bindings.history {
			return memory.Value{}, realm.throwDataCloneError(context, "host platform object cannot be cloned")
		}
		header, err := context.DerefObjectHeader(ref)
		if err != nil {
			return memory.Value{}, err
		}
		cloned, err := context.NewHeapObject()
		if err != nil {
			return memory.Value{}, err
		}
		if err := context.SetPrototype(cloned, memory.RefValue(realm.active.ObjectPrototype)); err != nil {
			return memory.Value{}, err
		}
		memo[ref] = cloned
		for _, prop := range header.Properties {
			if !prop.Enumerable {
				continue
			}
			keyKind, err := context.HeapKind(prop.Name)
			if err != nil || keyKind != memory.HeapString {
				continue
			}
			propVal, err := realm.readCloneableProperty(context, value, prop)
			if err != nil {
				return memory.Value{}, err
			}
			clonedProp, err := realm.structuredCloneValue(context, propVal, memo)
			if err != nil {
				return memory.Value{}, err
			}
			if err := context.SetProperty(cloned, prop.Name, clonedProp); err != nil {
				return memory.Value{}, err
			}
		}
		return memory.RefValue(cloned), nil

	default:
		return memory.Value{}, realm.throwDataCloneError(context, fmt.Sprintf("%s value cannot be cloned", kind))
	}
}

func (realm *Realm) readCloneableProperty(context *browserruntime.TaskContext, receiver memory.Value, prop memory.Property) (memory.Value, error) {
	if prop.Kind == memory.PropertyAccessor {
		if prop.Getter().IsRef() {
			return realm.interpreter.CallWithoutCheckpoint(context, prop.Getter().Ref(), receiver)
		}
		return memory.UndefinedValue(), nil
	}
	return prop.Value(), nil
}

func hasHostRecord(context *browserruntime.TaskContext, ref memory.Ref) bool {
	return hasInternalSlot(context, ref, hostRecordProperty)
}

func hasInternalSlot(context *browserruntime.TaskContext, ref memory.Ref, name string) bool {
	key, err := context.NewString(name)
	if err != nil {
		return false
	}
	val, found, err := context.GetOwnProperty(ref, key)
	return err == nil && found && val.IsRef()
}
