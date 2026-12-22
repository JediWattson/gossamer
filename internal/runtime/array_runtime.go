package runtime

import (
	"fmt"
	"math"
	"strconv"

	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

func builtinArrayFill(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	start, err := relativeIndex(execution, argument(arguments, 1), arrayLength, 0)
	if err != nil {
		return memory.Value{}, err
	}
	end, err := relativeIndex(execution, argument(arguments, 2), arrayLength, arrayLength)
	if err != nil {
		return memory.Value{}, err
	}
	for index := start; index < end; index++ {
		key, err := execution.context.NewString(strconv.FormatUint(uint64(index), 10))
		if err != nil {
			return memory.Value{}, err
		}
		if err := execution.setPropertyValue(this, memory.RefValue(key), argument(arguments, 0)); err != nil {
			return memory.Value{}, err
		}
	}
	return this, nil
}

func builtinArrayReverse(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	for lower := uint32(0); lower < arrayLength/2; lower++ {
		upper := arrayLength - lower - 1
		lowerKey, err := execution.context.NewString(strconv.FormatUint(uint64(lower), 10))
		if err != nil {
			return memory.Value{}, err
		}
		upperKey, err := execution.context.NewString(strconv.FormatUint(uint64(upper), 10))
		if err != nil {
			return memory.Value{}, err
		}
		lowerValue, lowerExists, err := arrayProperty(execution, this, memory.RefValue(lowerKey))
		if err != nil {
			return memory.Value{}, err
		}
		upperValue, upperExists, err := arrayProperty(execution, this, memory.RefValue(upperKey))
		if err != nil {
			return memory.Value{}, err
		}
		switch {
		case lowerExists && upperExists:
			if err := execution.setPropertyValue(this, memory.RefValue(lowerKey), upperValue); err != nil {
				return memory.Value{}, err
			}
			if err := execution.setPropertyValue(this, memory.RefValue(upperKey), lowerValue); err != nil {
				return memory.Value{}, err
			}
		case upperExists:
			if err := execution.setPropertyValue(this, memory.RefValue(lowerKey), upperValue); err != nil {
				return memory.Value{}, err
			}
			if _, err := execution.deletePropertyValue(this, memory.RefValue(upperKey)); err != nil {
				return memory.Value{}, err
			}
		case lowerExists:
			if _, err := execution.deletePropertyValue(this, memory.RefValue(lowerKey)); err != nil {
				return memory.Value{}, err
			}
			if err := execution.setPropertyValue(this, memory.RefValue(upperKey), lowerValue); err != nil {
				return memory.Value{}, err
			}
		}
	}
	return this, nil
}

func builtinArrayFlat(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	depth := int64(1)
	if value := argument(arguments, 0); value.Kind() != memory.ValueUndefined {
		number, err := execution.toNumber(value)
		if err != nil {
			return memory.Value{}, err
		}
		switch {
		case math.IsNaN(number), number <= 0:
			depth = 0
		case math.IsInf(number, 1), number >= math.MaxInt64:
			depth = math.MaxInt64
		default:
			depth = int64(math.Trunc(number))
		}
	}

	result, err := execution.context.NewArray(0)
	if err != nil {
		return memory.Value{}, err
	}
	next := uint64(0)
	if err := flattenArrayInto(execution, result, arrayRef, depth, &next); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(result), nil
}

func builtinArrayFlatMap(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	callback, err := requireCallable(execution.context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	result, err := execution.context.NewArray(0)
	if err != nil {
		return memory.Value{}, err
	}
	next := uint64(0)
	thisArg := argument(arguments, 1)
	for index := uint32(0); index < arrayLength; index++ {
		value, found, err := execution.context.ArrayElement(arrayRef, index)
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			continue
		}
		mapped, err := execution.call(callback, thisArg, []memory.Value{
			value, memory.NumberValue(float64(index)), this,
		}, callAny)
		if err != nil {
			return memory.Value{}, err
		}
		if mapped.IsRef() {
			kind, err := execution.context.HeapKind(mapped.Ref())
			if err != nil {
				return memory.Value{}, err
			}
			if kind == memory.HeapArray {
				if err := flattenArrayInto(execution, result, mapped.Ref(), 0, &next); err != nil {
					return memory.Value{}, err
				}
				continue
			}
		}
		if err := appendFlatValue(execution, result, mapped, &next); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(result), nil
}

func flattenArrayInto(execution *execution, result, source memory.Ref, depth int64, next *uint64) error {
	array, err := execution.context.DerefArray(source)
	if err != nil {
		return err
	}
	for _, element := range array.Elements {
		value := element.Value
		if depth > 0 && value.IsRef() {
			kind, err := execution.context.HeapKind(value.Ref())
			if err != nil {
				return err
			}
			if kind == memory.HeapArray {
				nextDepth := depth - 1
				if depth == math.MaxInt64 {
					nextDepth = depth
				}
				if err := flattenArrayInto(execution, result, value.Ref(), nextDepth, next); err != nil {
					return err
				}
				continue
			}
		}
		if err := appendFlatValue(execution, result, value, next); err != nil {
			return err
		}
	}
	return nil
}

func appendFlatValue(execution *execution, result memory.Ref, value memory.Value, next *uint64) error {
	if *next >= math.MaxUint32 {
		return fmt.Errorf("%w: flattened Array result exceeds uint32 length", memory.ErrInvalidIndex)
	}
	if err := execution.context.SetArrayElement(result, uint32(*next), value); err != nil {
		return err
	}
	*next++
	return nil
}

func arrayProperty(execution *execution, receiver, key memory.Value) (memory.Value, bool, error) {
	found, err := execution.hasProperty(receiver, key)
	if err != nil || !found {
		return memory.Value{}, found, err
	}
	value, _, err := execution.getProperty(receiver, key)
	return value, true, err
}

func builtinArrayConcat(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	receiver, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	result, err := execution.context.NewArray(0)
	if err != nil {
		return memory.Value{}, err
	}
	offset := uint32(0)
	appendValue := func(value memory.Value) error {
		if arrayRef, err := execution.arrayReceiver(value); err == nil {
			array, err := execution.context.DerefArray(arrayRef)
			if err != nil {
				return err
			}
			if uint64(offset)+uint64(array.Length) > math.MaxUint32 {
				return ErrOperandType
			}
			for _, element := range array.Elements {
				if err := execution.context.SetArrayElement(result, offset+element.Index, element.Value); err != nil {
					return err
				}
			}
			offset += array.Length
			return execution.context.SetArrayLength(result, offset)
		}
		if offset == math.MaxUint32 {
			return ErrOperandType
		}
		if err := execution.context.SetArrayElement(result, offset, value); err != nil {
			return err
		}
		offset++
		return nil
	}
	if err := appendValue(memory.RefValue(receiver)); err != nil {
		return memory.Value{}, err
	}
	for _, value := range arguments {
		if err := appendValue(value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(result), nil
}

func builtinArrayShift(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	array, err := execution.context.DerefArray(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	if array.Length == 0 {
		return memory.UndefinedValue(), nil
	}
	first, found, err := execution.context.ArrayElement(arrayRef, 0)
	if err != nil {
		return memory.Value{}, err
	}
	if err := clearArrayElements(execution.context, arrayRef, array); err != nil {
		return memory.Value{}, err
	}
	if err := execution.context.SetArrayLength(arrayRef, array.Length-1); err != nil {
		return memory.Value{}, err
	}
	for _, element := range array.Elements {
		if element.Index == 0 {
			continue
		}
		if err := execution.context.SetArrayElement(arrayRef, element.Index-1, element.Value); err != nil {
			return memory.Value{}, err
		}
	}
	if !found {
		return memory.UndefinedValue(), nil
	}
	return first, nil
}

func builtinArrayUnshift(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	array, err := execution.context.DerefArray(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	if uint64(array.Length)+uint64(len(arguments)) > math.MaxUint32 {
		return memory.Value{}, ErrOperandType
	}
	if err := clearArrayElements(execution.context, arrayRef, array); err != nil {
		return memory.Value{}, err
	}
	newLength := array.Length + uint32(len(arguments))
	if err := execution.context.SetArrayLength(arrayRef, newLength); err != nil {
		return memory.Value{}, err
	}
	for index, value := range arguments {
		if err := execution.context.SetArrayElement(arrayRef, uint32(index), value); err != nil {
			return memory.Value{}, err
		}
	}
	offset := uint32(len(arguments))
	for _, element := range array.Elements {
		if err := execution.context.SetArrayElement(arrayRef, offset+element.Index, element.Value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.NumberValue(float64(newLength)), nil
}

func builtinArraySplice(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	array, err := execution.context.DerefArray(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	start, err := relativeIndex(execution, argument(arguments, 0), array.Length, 0)
	if err != nil {
		return memory.Value{}, err
	}
	deleteCount := array.Length - start
	if len(arguments) > 1 {
		count, err := integerArgument(execution, arguments, 1, 0)
		if err != nil {
			return memory.Value{}, err
		}
		if count < 0 {
			count = 0
		}
		if uint64(count) < uint64(deleteCount) {
			deleteCount = uint32(count)
		}
	}
	items := arguments[min(2, len(arguments)):]
	newLength64 := uint64(array.Length) - uint64(deleteCount) + uint64(len(items))
	if newLength64 > math.MaxUint32 {
		return memory.Value{}, ErrOperandType
	}
	removed, err := execution.context.NewArray(deleteCount)
	if err != nil {
		return memory.Value{}, err
	}
	for _, element := range array.Elements {
		if element.Index >= start && element.Index < start+deleteCount {
			if err := execution.context.SetArrayElement(removed, element.Index-start, element.Value); err != nil {
				return memory.Value{}, err
			}
		}
	}
	if err := clearArrayElements(execution.context, arrayRef, array); err != nil {
		return memory.Value{}, err
	}
	newLength := uint32(newLength64)
	if err := execution.context.SetArrayLength(arrayRef, newLength); err != nil {
		return memory.Value{}, err
	}
	for _, element := range array.Elements {
		switch {
		case element.Index < start:
			if err := execution.context.SetArrayElement(arrayRef, element.Index, element.Value); err != nil {
				return memory.Value{}, err
			}
		case element.Index >= start+deleteCount:
			destination := uint64(element.Index) - uint64(deleteCount) + uint64(len(items))
			if err := execution.context.SetArrayElement(arrayRef, uint32(destination), element.Value); err != nil {
				return memory.Value{}, err
			}
		}
	}
	for index, value := range items {
		if err := execution.context.SetArrayElement(arrayRef, start+uint32(index), value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(removed), nil
}

func clearArrayElements(context *TaskContext, ref memory.Ref, array memory.Array) error {
	for _, element := range array.Elements {
		if _, err := context.DeleteArrayElement(ref, element.Index); err != nil {
			return err
		}
	}
	return nil
}

func builtinArrayReduceRight(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	callback, err := requireCallable(execution.context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	accumulator := memory.UndefinedValue()
	hasAccumulator := len(arguments) > 1
	if hasAccumulator {
		accumulator = arguments[1]
	}
	for index := int64(arrayLength) - 1; index >= 0; index-- {
		value, found, err := execution.context.ArrayElement(arrayRef, uint32(index))
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			continue
		}
		if !hasAccumulator {
			accumulator = value
			hasAccumulator = true
			continue
		}
		accumulator, err = execution.call(callback, memory.UndefinedValue(), []memory.Value{
			accumulator, value, memory.NumberValue(float64(index)), this,
		}, callAny)
		if err != nil {
			return memory.Value{}, err
		}
	}
	if !hasAccumulator {
		return memory.Value{}, fmt.Errorf("%w: Reduce of empty array with no initial value", ErrOperandType)
	}
	return accumulator, nil
}

func builtinArrayFindLast(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	callback, err := requireCallable(execution.context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	thisArg := argument(arguments, 1)
	for index := int64(arrayLength) - 1; index >= 0; index-- {
		value, found, err := execution.context.ArrayElement(arrayRef, uint32(index))
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			value = memory.UndefinedValue()
		}
		result, err := execution.call(callback, thisArg, []memory.Value{
			value, memory.NumberValue(float64(index)), this,
		}, callAny)
		if err != nil {
			return memory.Value{}, err
		}
		matched, err := valueTruthy(execution.context, result)
		if err != nil {
			return memory.Value{}, err
		}
		if matched {
			return value, nil
		}
	}
	return memory.UndefinedValue(), nil
}

func builtinArrayFindLastIndex(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	callback, err := requireCallable(execution.context, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	thisArg := argument(arguments, 1)
	for index := int64(arrayLength) - 1; index >= 0; index-- {
		value, found, err := execution.context.ArrayElement(arrayRef, uint32(index))
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			value = memory.UndefinedValue()
		}
		result, err := execution.call(callback, thisArg, []memory.Value{
			value, memory.NumberValue(float64(index)), this,
		}, callAny)
		if err != nil {
			return memory.Value{}, err
		}
		matched, err := valueTruthy(execution.context, result)
		if err != nil {
			return memory.Value{}, err
		}
		if matched {
			return memory.NumberValue(float64(index)), nil
		}
	}
	return memory.NumberValue(-1), nil
}

func builtinArrayCopyWithin(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	to, err := relativeIndex(execution, argument(arguments, 0), arrayLength, 0)
	if err != nil {
		return memory.Value{}, err
	}
	from, err := relativeIndex(execution, argument(arguments, 1), arrayLength, 0)
	if err != nil {
		return memory.Value{}, err
	}
	final, err := relativeIndex(execution, argument(arguments, 2), arrayLength, arrayLength)
	if err != nil {
		return memory.Value{}, err
	}
	if final <= from || to >= arrayLength {
		return this, nil
	}
	count := final - from
	if remaining := arrayLength - to; remaining < count {
		count = remaining
	}
	fromIdx := int64(from)
	toIdx := int64(to)
	direction := int64(1)
	if from < to && to < from+count {
		direction = -1
		fromIdx += int64(count) - 1
		toIdx += int64(count) - 1
	}
	for remaining := count; remaining > 0; remaining-- {
		fromKey, err := execution.context.NewString(strconv.FormatInt(fromIdx, 10))
		if err != nil {
			return memory.Value{}, err
		}
		toKey, err := execution.context.NewString(strconv.FormatInt(toIdx, 10))
		if err != nil {
			return memory.Value{}, err
		}
		value, present, err := arrayProperty(execution, this, memory.RefValue(fromKey))
		if err != nil {
			return memory.Value{}, err
		}
		if present {
			if err := execution.setPropertyValue(this, memory.RefValue(toKey), value); err != nil {
				return memory.Value{}, err
			}
		} else {
			if _, err := execution.deletePropertyValue(this, memory.RefValue(toKey)); err != nil {
				return memory.Value{}, err
			}
		}
		fromIdx += direction
		toIdx += direction
	}
	return this, nil
}

func builtinArrayToReversed(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	result, err := execution.context.NewArray(arrayLength)
	if err != nil {
		return memory.Value{}, err
	}
	for k := uint32(0); k < arrayLength; k++ {
		from := arrayLength - 1 - k
		value, found, err := execution.context.ArrayElement(arrayRef, from)
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			value = memory.UndefinedValue()
		}
		if err := execution.context.SetArrayElement(result, k, value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(result), nil
}

func builtinArrayToSorted(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	var compare memory.Ref
	if candidate := argument(arguments, 0); candidate.Kind() != memory.ValueUndefined {
		var err error
		compare, err = requireCallable(execution.context, candidate)
		if err != nil {
			return memory.Value{}, err
		}
	}
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	values := make([]memory.Value, arrayLength)
	for i := uint32(0); i < arrayLength; i++ {
		val, found, err := execution.context.ArrayElement(arrayRef, i)
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			val = memory.UndefinedValue()
		}
		values[i] = val
		execution.context.trackNativeValue(val)
	}
	less := func(left, right memory.Value) (bool, error) {
		if left.Kind() == memory.ValueUndefined || right.Kind() == memory.ValueUndefined {
			return left.Kind() != memory.ValueUndefined && right.Kind() == memory.ValueUndefined, nil
		}
		if compare != (memory.Ref{}) {
			result, callErr := execution.call(compare, memory.UndefinedValue(), []memory.Value{left, right}, callAny)
			if callErr != nil {
				return false, callErr
			}
			number, numberErr := execution.toNumber(result)
			return numberErr == nil && number < 0, numberErr
		}
		leftText, leftErr := execution.toString(left)
		if leftErr != nil {
			return false, leftErr
		}
		rightText, rightErr := execution.toString(right)
		return leftText < rightText, rightErr
	}
	if err := stableSortValues(values, less); err != nil {
		return memory.Value{}, err
	}
	result, err := execution.context.NewArray(arrayLength)
	if err != nil {
		return memory.Value{}, err
	}
	for i, val := range values {
		if err := execution.context.SetArrayElement(result, uint32(i), val); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(result), nil
}

func builtinArrayToSpliced(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	start, err := relativeIndex(execution, argument(arguments, 0), arrayLength, 0)
	if err != nil {
		return memory.Value{}, err
	}
	var deleteCount uint32
	switch len(arguments) {
	case 0:
		deleteCount = 0
	case 1:
		deleteCount = arrayLength - start
	default:
		count, err := integerArgument(execution, arguments, 1, 0)
		if err != nil {
			return memory.Value{}, err
		}
		if count < 0 {
			count = 0
		}
		maxDelete := arrayLength - start
		if uint64(count) > uint64(maxDelete) {
			deleteCount = maxDelete
		} else {
			deleteCount = uint32(count)
		}
	}
	items := arguments[min(2, len(arguments)):]
	newLength64 := uint64(arrayLength) - uint64(deleteCount) + uint64(len(items))
	if newLength64 > math.MaxUint32 {
		return memory.Value{}, fmt.Errorf("%w: invalid array length", memory.ErrInvalidIndex)
	}
	result, err := execution.context.NewArray(uint32(newLength64))
	if err != nil {
		return memory.Value{}, err
	}
	dst := uint32(0)
	for i := uint32(0); i < start; i++ {
		val, found, err := execution.context.ArrayElement(arrayRef, i)
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			val = memory.UndefinedValue()
		}
		if err := execution.context.SetArrayElement(result, dst, val); err != nil {
			return memory.Value{}, err
		}
		dst++
	}
	for _, item := range items {
		if err := execution.context.SetArrayElement(result, dst, item); err != nil {
			return memory.Value{}, err
		}
		dst++
	}
	for i := start + deleteCount; i < arrayLength; i++ {
		val, found, err := execution.context.ArrayElement(arrayRef, i)
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			val = memory.UndefinedValue()
		}
		if err := execution.context.SetArrayElement(result, dst, val); err != nil {
			return memory.Value{}, err
		}
		dst++
	}
	return memory.RefValue(result), nil
}

func builtinArrayWith(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	arrayRef, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(arrayRef)
	if err != nil {
		return memory.Value{}, err
	}
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	var rel int64
	switch {
	case math.IsNaN(number) || number == 0:
		rel = 0
	case math.IsInf(number, 1):
		rel = math.MaxInt64
	case math.IsInf(number, -1):
		rel = math.MinInt64
	default:
		trunc := math.Trunc(number)
		if trunc > float64(math.MaxInt64/2) {
			rel = math.MaxInt64
		} else if trunc < float64(math.MinInt64/2) {
			rel = math.MinInt64
		} else {
			rel = int64(trunc)
		}
	}
	var actual int64
	if rel >= 0 {
		actual = rel
	} else if rel == math.MinInt64 {
		actual = -1
	} else {
		actual = int64(arrayLength) + rel
	}
	if actual < 0 || actual >= int64(arrayLength) {
		return memory.Value{}, fmt.Errorf("%w: invalid index for Array.prototype.with", memory.ErrInvalidIndex)
	}
	result, err := execution.context.NewArray(arrayLength)
	if err != nil {
		return memory.Value{}, err
	}
	replacement := argument(arguments, 1)
	for i := uint32(0); i < arrayLength; i++ {
		var val memory.Value
		if int64(i) == actual {
			val = replacement
		} else {
			var found bool
			val, found, err = execution.context.ArrayElement(arrayRef, i)
			if err != nil {
				return memory.Value{}, err
			}
			if !found {
				val = memory.UndefinedValue()
			}
		}
		if err := execution.context.SetArrayElement(result, i, val); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(result), nil
}
