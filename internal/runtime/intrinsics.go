package runtime

import (
	"fmt"
	"math"
	"strings"

	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

const nativeBuiltinBase uint64 = 1 << 63

const (
	nativeFunctionPrototype uint64 = nativeBuiltinBase + iota
	nativeObjectConstructor
	nativeFunctionConstructor
	nativeArrayConstructor
	nativeErrorConstructor
	nativeTypeErrorConstructor
	nativeRangeErrorConstructor
	nativeReferenceErrorConstructor
	nativeObjectCreate
	nativeObjectDefineProperty
	nativeObjectGetPrototypeOf
	nativeObjectSetPrototypeOf
	nativeObjectKeys
	nativeObjectGetOwnPropertyDescriptor
	nativeObjectPrototypeToString
	nativeObjectPrototypeValueOf
	nativeArrayPush
	nativeArrayPop
	nativeArrayJoin
	nativeArraySlice
	nativeStringConstructor
	nativeStringToString
	nativeStringValueOf
	nativeStringCharAt
	nativeStringIncludes
	nativeStringIndexOf
	nativeStringSlice
	nativeStringToUpperCase
	nativeStringToLowerCase
	nativeStringTrim
	nativeStringSplit
	nativeStringValues
	nativeIteratorNext
	nativeArrayMap
	nativeArrayFilter
	nativeArrayForEach
	nativeArrayIncludes
	nativeArrayIndexOf
	nativeArrayKeys
	nativeArrayValues
	nativeArrayEntries
	nativeMapConstructor
	nativeMapGet
	nativeMapSet
	nativeMapHas
	nativeMapDelete
	nativeMapClear
	nativeMapSize
	nativeMapKeys
	nativeMapValues
	nativeMapEntries
	nativeMapForEach
	nativeSetConstructor
	nativeSetAdd
	nativeSetHas
	nativeSetDelete
	nativeSetClear
	nativeSetSize
	nativeSetValues
	nativeSetEntries
	nativeSetForEach
	nativePromiseConstructor
	nativePromiseResolveFunction
	nativePromiseRejectFunction
	nativePromiseResolve
	nativePromiseReject
	nativePromiseThen
	nativePromiseCatch
	nativePromiseFinally
	nativePromiseFinallyFulfill
	nativePromiseFinallyReject
	nativePromiseFinallyReturn
	nativePromiseFinallyThrow
	nativeQueueMicrotask
	nativeSymbolConstructor
	nativeSymbolFor
	nativeSymbolToString
	nativeSymbolValueOf
	nativeSymbolDescription
	nativeIteratorIdentity
	nativeObjectAssign
	nativeObjectGetOwnPropertyNames
	nativeObjectIs
	nativeObjectPrototypeHasOwnProperty
	nativeArrayIsArray
	nativeFunctionCall
	nativeFunctionApply
	nativeFunctionBind
	nativeBoundFunction
	nativeMathCLZ32
	nativeMathFloor
	nativeMathLog
	nativeMathMin
	nativeMathRandom
	nativeDateConstructor
	nativeDateNow
	nativeDateParse
	nativeDateUTC
	nativeGlobalIsNaN
	nativeNumberConstructor
	nativeNumberToString
	nativeNumberValueOf
	nativeRegExpConstructor
	nativeRegExpTest
	nativeRegExpToString
	nativeWeakMapConstructor
	nativeWeakMapGet
	nativeWeakMapSet
	nativeWeakMapHas
	nativeWeakMapDelete
	nativeWeakSetConstructor
	nativeWeakSetAdd
	nativeWeakSetHas
	nativeWeakSetDelete
	nativeArrayConcat
	nativeArrayShift
	nativeArrayUnshift
	nativeArraySplice
	nativeObjectDefineProperties
	nativePromiseAll
	nativePromiseAllFulfill
	nativePromiseAllSettled
	nativePromiseAllSettledFulfill
	nativePromiseAllSettledReject
	nativePromiseRace
	nativeStringEndsWith
	nativeObjectGetOwnPropertyDescriptors
	nativeObjectIsFrozen
	nativeProxyConstructor
	nativeReflectOwnKeys
	nativeReflectGetOwnPropertyDescriptor
	nativeArrayReduce
	nativeArraySome
	nativeArrayEvery
	nativeArrayFind
	nativeArrayFindIndex
	nativeStringReplace
	nativeStringStartsWith
	nativeMathRound
	nativeMathCeil
	nativeMathAbs
	nativeMathMax
	nativeStringPadStart
	nativeStringPadEnd
	nativeGlobalParseInt
	nativeGlobalParseFloat
	nativeGlobalIsFinite
	nativeNumberIsFinite
	nativeNumberIsNaN
	nativeNumberIsInteger
	nativeNumberIsSafeInteger
	nativeMathCbrt
	nativeMathSqrt
	nativeMathTrunc
	nativeMathSign
	nativeMathPow
	nativeMathAtan2
	nativeMathCos
	nativeMathSin
	nativeMathHypot
	nativeRegExpExec
	nativeStringMatch
	nativeObjectEntries
	nativeObjectValues
	nativeObjectFreeze
	nativeObjectFromEntries
	nativeObjectHasOwn
	nativeArrayAt
	nativeStringAt
	nativeFinalizationRegistryConstructor
	nativeFinalizationRegistryRegister
	nativeFinalizationRegistryUnregister
	nativeEncodeURIComponent
	nativeDecodeURIComponent
	nativeBooleanConstructor
	nativeArraySort
	nativeArrayFrom
	nativeArrayFill
	nativeJSONParse
	nativeJSONStringify
	nativeStringSubstring
	nativeStringLastIndexOf
	nativeDateGetTime
	nativeDateToISOString
	nativeDateToLocaleTimeString
	nativeDateGetHours
	nativeDateGetUTCMonth
	nativeDateGetUTCDate
	nativeArrayReverse
	nativeStringCharCodeAt
	nativeStringCodePointAt
	nativeStringTrimStart
	nativeStringTrimEnd
	nativeStringFromCharCode
	nativeStringFromCodePoint
	nativeIntlDisplayNamesConstructor
	nativeIntlDisplayNamesOf
	nativeIntlCollatorConstructor
	nativeIntlCollatorCompareGetter
	nativeIntlCollatorCompare
	nativeIntlCollatorResolvedOptions
	nativeIntlNumberFormatConstructor
	nativeIntlNumberFormatFormatGetter
	nativeIntlNumberFormatFormat
	nativeIntlNumberFormatFormatToParts
	nativeIntlNumberFormatResolvedOptions
	nativeIntlNumberFormatSupportedLocalesOf
	nativeIntlDateTimeFormatConstructor
	nativeIntlDateTimeFormatFormatGetter
	nativeIntlDateTimeFormatFormat
	nativeIntlDateTimeFormatFormatToParts
	nativeIntlDateTimeFormatResolvedOptions
	nativeIntlDateTimeFormatSupportedLocalesOf
	nativeArrayFlat
	nativeArrayFlatMap
	nativeStringSearch
	nativeStringReplaceAll
	nativeStringMatchAll
	nativeReflectGet
	nativeReflectApply
	nativeStringConcat
	nativeBigIntConstructor
	nativeEncodeURI
	nativeDecodeURI
	nativeURIErrorConstructor
	nativeObjectPrototypeToLocaleString
	nativeArrayToLocaleString
	nativeNumberToLocaleString
	nativeDateToLocaleString
	nativeDateToLocaleDateString
	nativeSyntaxErrorConstructor
	nativeEvalErrorConstructor
	nativeAggregateErrorConstructor
	nativePromiseAny
	nativePromiseAnyReject
	nativePromiseWithResolvers
	nativeObjectGetOwnPropertySymbols
	nativeObjectSeal
	nativeObjectPreventExtensions
	nativeObjectIsSealed
	nativeObjectIsExtensible
	nativeProxyRevocable
	nativeProxyRevoke
	nativeReflectSet
	nativeReflectHas
	nativeReflectDeleteProperty
	nativeReflectConstruct
	nativeReflectDefineProperty
	nativeReflectGetPrototypeOf
	nativeReflectSetPrototypeOf
	nativeReflectIsExtensible
	nativeReflectPreventExtensions
	nativeArrayReduceRight
	nativeArrayFindLast
	nativeArrayFindLastIndex
	nativeArrayCopyWithin
	nativeArrayToReversed
	nativeArrayToSorted
	nativeArrayToSpliced
	nativeArrayWith
	nativeWeakRefConstructor
	nativeWeakRefDeref
	nativeBigIntToString
	nativeBigIntValueOf
	nativeBigIntToLocaleString
	nativeBigIntAsIntN
	nativeBigIntAsUintN
)

// Intrinsics is one task-local instantiation of the native ECMAScript
// environment. The Refs are ordinary RegionStore graph nodes; N11 will decide
// how a browser Realm transfers this graph between event-loop tasks.
type Intrinsics struct {
	Global memory.Ref

	ObjectPrototype         memory.Ref
	FunctionPrototype       memory.Ref
	ArrayPrototype          memory.Ref
	StringPrototype         memory.Ref
	IteratorPrototype       memory.Ref
	ErrorPrototype          memory.Ref
	EvalErrorPrototype      memory.Ref
	TypeErrorPrototype      memory.Ref
	RangeErrorPrototype     memory.Ref
	ReferenceErrorPrototype memory.Ref
	SyntaxErrorPrototype    memory.Ref
	URIErrorPrototype       memory.Ref
	AggregateErrorPrototype memory.Ref
	MapPrototype            memory.Ref
	SetPrototype            memory.Ref
	PromisePrototype        memory.Ref
	SymbolPrototype         memory.Ref
	DatePrototype           memory.Ref
	MathObject              memory.Ref
	NumberPrototype         memory.Ref
	BigIntPrototype         memory.Ref
	RegExpPrototype         memory.Ref
	WeakMapPrototype        memory.Ref
	WeakSetPrototype        memory.Ref

	ObjectConstructor         memory.Ref
	FunctionConstructor       memory.Ref
	ArrayConstructor          memory.Ref
	StringConstructor         memory.Ref
	MapConstructor            memory.Ref
	SetConstructor            memory.Ref
	PromiseConstructor        memory.Ref
	QueueMicrotask            memory.Ref
	ErrorConstructor          memory.Ref
	EvalErrorConstructor      memory.Ref
	TypeErrorConstructor      memory.Ref
	RangeErrorConstructor     memory.Ref
	ReferenceErrorConstructor memory.Ref
	SyntaxErrorConstructor    memory.Ref
	URIErrorConstructor       memory.Ref
	AggregateErrorConstructor memory.Ref
	SymbolConstructor         memory.Ref
	SymbolRegistry            memory.Ref
	SymbolIterator            memory.Ref
	SymbolAsyncIterator       memory.Ref
	SymbolToStringTag         memory.Ref
	DateConstructor           memory.Ref
	IsNaN                     memory.Ref
	NumberConstructor         memory.Ref
	BigIntConstructor         memory.Ref
	RegExpConstructor         memory.Ref
	WeakMapConstructor        memory.Ref
	WeakSetConstructor        memory.Ref
}

const intrinsicRootCount = 53

// Roots returns every Ref needed to carry one intrinsic environment across an
// explicit ownership boundary. The ordering is private to this package and is
// consumed only by RestoreIntrinsics.
func (intrinsics *Intrinsics) Roots() []memory.Ref {
	if intrinsics == nil {
		return nil
	}
	roots := intrinsics.rootArray()
	return append([]memory.Ref(nil), roots[:]...)
}

// VisitRefs exposes intrinsic heap handles as borrowed roots without allocating
// the transport slice returned by Roots.
func (intrinsics *Intrinsics) VisitRefs(visit func(memory.Ref) error) error {
	if intrinsics == nil || visit == nil {
		return nil
	}
	roots := intrinsics.rootArray()
	for _, ref := range roots {
		if ref == (memory.Ref{}) {
			continue
		}
		if err := visit(ref); err != nil {
			return err
		}
	}
	return nil
}

func (intrinsics *Intrinsics) rootArray() [intrinsicRootCount]memory.Ref {
	return [intrinsicRootCount]memory.Ref{
		intrinsics.Global,
		intrinsics.ObjectPrototype,
		intrinsics.FunctionPrototype,
		intrinsics.ArrayPrototype,
		intrinsics.StringPrototype,
		intrinsics.IteratorPrototype,
		intrinsics.ErrorPrototype,
		intrinsics.TypeErrorPrototype,
		intrinsics.RangeErrorPrototype,
		intrinsics.ReferenceErrorPrototype,
		intrinsics.MapPrototype,
		intrinsics.SetPrototype,
		intrinsics.PromisePrototype,
		intrinsics.ObjectConstructor,
		intrinsics.FunctionConstructor,
		intrinsics.ArrayConstructor,
		intrinsics.StringConstructor,
		intrinsics.MapConstructor,
		intrinsics.SetConstructor,
		intrinsics.PromiseConstructor,
		intrinsics.QueueMicrotask,
		intrinsics.ErrorConstructor,
		intrinsics.TypeErrorConstructor,
		intrinsics.RangeErrorConstructor,
		intrinsics.ReferenceErrorConstructor,
		intrinsics.SymbolPrototype,
		intrinsics.SymbolConstructor,
		intrinsics.SymbolRegistry,
		intrinsics.SymbolIterator,
		intrinsics.DatePrototype,
		intrinsics.MathObject,
		intrinsics.DateConstructor,
		intrinsics.IsNaN,
		intrinsics.NumberPrototype,
		intrinsics.NumberConstructor,
		intrinsics.RegExpPrototype,
		intrinsics.RegExpConstructor,
		intrinsics.WeakMapPrototype,
		intrinsics.WeakSetPrototype,
		intrinsics.WeakMapConstructor,
		intrinsics.WeakSetConstructor,
		intrinsics.SymbolToStringTag,
		intrinsics.BigIntConstructor,
		intrinsics.URIErrorPrototype,
		intrinsics.URIErrorConstructor,
		intrinsics.SyntaxErrorPrototype,
		intrinsics.SyntaxErrorConstructor,
		intrinsics.EvalErrorPrototype,
		intrinsics.EvalErrorConstructor,
		intrinsics.AggregateErrorPrototype,
		intrinsics.AggregateErrorConstructor,
		intrinsics.SymbolAsyncIterator,
		intrinsics.BigIntPrototype,
	}
}

// RestoreIntrinsics rebuilds the Go index over a graph copied from Roots.
// Copying remains a RegionStore operation; this helper only restores names.
func RestoreIntrinsics(roots []memory.Ref) (*Intrinsics, error) {
	if len(roots) != intrinsicRootCount {
		return nil, fmt.Errorf("runtime: intrinsic root count %d, want %d", len(roots), intrinsicRootCount)
	}
	for index, ref := range roots {
		if ref == (memory.Ref{}) {
			return nil, fmt.Errorf("runtime: intrinsic root %d is empty", index)
		}
	}
	return &Intrinsics{
		Global:                    roots[0],
		ObjectPrototype:           roots[1],
		FunctionPrototype:         roots[2],
		ArrayPrototype:            roots[3],
		StringPrototype:           roots[4],
		IteratorPrototype:         roots[5],
		ErrorPrototype:            roots[6],
		TypeErrorPrototype:        roots[7],
		RangeErrorPrototype:       roots[8],
		ReferenceErrorPrototype:   roots[9],
		MapPrototype:              roots[10],
		SetPrototype:              roots[11],
		PromisePrototype:          roots[12],
		ObjectConstructor:         roots[13],
		FunctionConstructor:       roots[14],
		ArrayConstructor:          roots[15],
		StringConstructor:         roots[16],
		MapConstructor:            roots[17],
		SetConstructor:            roots[18],
		PromiseConstructor:        roots[19],
		QueueMicrotask:            roots[20],
		ErrorConstructor:          roots[21],
		TypeErrorConstructor:      roots[22],
		RangeErrorConstructor:     roots[23],
		ReferenceErrorConstructor: roots[24],
		SymbolPrototype:           roots[25],
		SymbolConstructor:         roots[26],
		SymbolRegistry:            roots[27],
		SymbolIterator:            roots[28],
		DatePrototype:             roots[29],
		MathObject:                roots[30],
		DateConstructor:           roots[31],
		IsNaN:                     roots[32],
		NumberPrototype:           roots[33],
		NumberConstructor:         roots[34],
		RegExpPrototype:           roots[35],
		RegExpConstructor:         roots[36],
		WeakMapPrototype:          roots[37],
		WeakSetPrototype:          roots[38],
		WeakMapConstructor:        roots[39],
		WeakSetConstructor:        roots[40],
		SymbolToStringTag:         roots[41],
		BigIntConstructor:         roots[42],
		URIErrorPrototype:         roots[43],
		URIErrorConstructor:       roots[44],
		SyntaxErrorPrototype:      roots[45],
		SyntaxErrorConstructor:    roots[46],
		EvalErrorPrototype:        roots[47],
		EvalErrorConstructor:      roots[48],
		AggregateErrorPrototype:   roots[49],
		AggregateErrorConstructor: roots[50],
		SymbolAsyncIterator:       roots[51],
		BigIntPrototype:           roots[52],
	}, nil
}

// Bootstrap installs canonical prototypes, constructors, and global bindings
// in the current task region. It must run before loading a source Program so
// loaded Functions receive Function.prototype and constructor metadata.
func (interpreter *Interpreter) Bootstrap(context *TaskContext) (*Intrinsics, error) {
	if interpreter == nil {
		return nil, fmt.Errorf("runtime: nil interpreter")
	}
	if context == nil || context.Realm == nil {
		return nil, fmt.Errorf("runtime: nil task context")
	}
	if context.intrinsics != nil {
		return context.intrinsics, nil
	}
	if err := interpreter.installBuiltinCallbacks(); err != nil {
		return nil, err
	}

	intrinsics := &Intrinsics{}
	var err error
	intrinsics.ObjectPrototype, err = context.NewHeapObject()
	if err != nil {
		return nil, err
	}
	if err := context.SetPrototype(intrinsics.ObjectPrototype, memory.NullValue()); err != nil {
		return nil, err
	}

	emptyName, err := context.NewString("")
	if err != nil {
		return nil, err
	}
	intrinsics.FunctionPrototype, err = context.Realm.store.AllocNativeFunction(
		context.Owner, context.MemoryRegion, memory.RefValue(emptyName), memory.NullValue(), 0, nativeFunctionPrototype,
	)
	if err != nil {
		return nil, err
	}
	if err := context.SetPrototype(intrinsics.FunctionPrototype, memory.RefValue(intrinsics.ObjectPrototype)); err != nil {
		return nil, err
	}

	intrinsics.ArrayPrototype, err = context.NewArray(0)
	if err != nil {
		return nil, err
	}
	if err := context.SetPrototype(intrinsics.ArrayPrototype, memory.RefValue(intrinsics.ObjectPrototype)); err != nil {
		return nil, err
	}
	for _, target := range []*memory.Ref{
		&intrinsics.StringPrototype,
		&intrinsics.IteratorPrototype,
		&intrinsics.ErrorPrototype,
		&intrinsics.EvalErrorPrototype,
		&intrinsics.TypeErrorPrototype,
		&intrinsics.RangeErrorPrototype,
		&intrinsics.ReferenceErrorPrototype,
		&intrinsics.SyntaxErrorPrototype,
		&intrinsics.URIErrorPrototype,
		&intrinsics.AggregateErrorPrototype,
		&intrinsics.MapPrototype,
		&intrinsics.SetPrototype,
		&intrinsics.PromisePrototype,
		&intrinsics.SymbolPrototype,
		&intrinsics.DatePrototype,
		&intrinsics.NumberPrototype,
		&intrinsics.BigIntPrototype,
		&intrinsics.RegExpPrototype,
		&intrinsics.WeakMapPrototype,
		&intrinsics.WeakSetPrototype,
	} {
		*target, err = context.NewHeapObject()
		if err != nil {
			return nil, err
		}
	}
	for _, target := range []memory.Ref{intrinsics.StringPrototype, intrinsics.IteratorPrototype, intrinsics.ErrorPrototype, intrinsics.MapPrototype, intrinsics.SetPrototype, intrinsics.PromisePrototype, intrinsics.SymbolPrototype, intrinsics.DatePrototype, intrinsics.NumberPrototype, intrinsics.BigIntPrototype, intrinsics.RegExpPrototype, intrinsics.WeakMapPrototype, intrinsics.WeakSetPrototype} {
		if err := context.SetPrototype(target, memory.RefValue(intrinsics.ObjectPrototype)); err != nil {
			return nil, err
		}
	}
	for _, target := range []memory.Ref{
		intrinsics.EvalErrorPrototype,
		intrinsics.TypeErrorPrototype,
		intrinsics.RangeErrorPrototype,
		intrinsics.ReferenceErrorPrototype,
		intrinsics.SyntaxErrorPrototype,
		intrinsics.URIErrorPrototype,
		intrinsics.AggregateErrorPrototype,
	} {
		if err := context.SetPrototype(target, memory.RefValue(intrinsics.ErrorPrototype)); err != nil {
			return nil, err
		}
	}

	intrinsics.Global, err = context.NewContext(memory.NullValue())
	if err != nil {
		return nil, err
	}
	context.intrinsics = intrinsics

	if err := intrinsics.installConstructors(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installSymbolBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installNumericBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installRegExpBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installWeakCollectionBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installURIBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installObjectBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installFunctionBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installArrayBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installCollectionBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installSymbolIteratorAliases(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installPromiseBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installErrorPrototypes(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	proxyConstructor, reflectObject, err := intrinsics.installProxyBuiltins(context)
	if err != nil {
		context.intrinsics = nil
		return nil, err
	}
	jsonObject, err := intrinsics.installJSONBuiltins(context)
	if err != nil {
		context.intrinsics = nil
		return nil, err
	}
	if err := intrinsics.installIntlBuiltins(context); err != nil {
		context.intrinsics = nil
		return nil, err
	}
	for _, global := range []struct {
		name  string
		value memory.Value
	}{
		{"undefined", memory.UndefinedValue()},
		{"NaN", memory.NumberValue(math.NaN())},
		{"Infinity", memory.NumberValue(math.Inf(1))},
		{"Object", memory.RefValue(intrinsics.ObjectConstructor)},
		{"Function", memory.RefValue(intrinsics.FunctionConstructor)},
		{"Array", memory.RefValue(intrinsics.ArrayConstructor)},
		{"String", memory.RefValue(intrinsics.StringConstructor)},
		{"Map", memory.RefValue(intrinsics.MapConstructor)},
		{"Set", memory.RefValue(intrinsics.SetConstructor)},
		{"Promise", memory.RefValue(intrinsics.PromiseConstructor)},
		{"queueMicrotask", memory.RefValue(intrinsics.QueueMicrotask)},
		{"Error", memory.RefValue(intrinsics.ErrorConstructor)},
		{"EvalError", memory.RefValue(intrinsics.EvalErrorConstructor)},
		{"TypeError", memory.RefValue(intrinsics.TypeErrorConstructor)},
		{"RangeError", memory.RefValue(intrinsics.RangeErrorConstructor)},
		{"ReferenceError", memory.RefValue(intrinsics.ReferenceErrorConstructor)},
		{"SyntaxError", memory.RefValue(intrinsics.SyntaxErrorConstructor)},
		{"URIError", memory.RefValue(intrinsics.URIErrorConstructor)},
		{"AggregateError", memory.RefValue(intrinsics.AggregateErrorConstructor)},
		{"Symbol", memory.RefValue(intrinsics.SymbolConstructor)},
		{"Math", memory.RefValue(intrinsics.MathObject)},
		{"Date", memory.RefValue(intrinsics.DateConstructor)},
		{"isNaN", memory.RefValue(intrinsics.IsNaN)},
		{"Number", memory.RefValue(intrinsics.NumberConstructor)},
		{"BigInt", memory.RefValue(intrinsics.BigIntConstructor)},
		{"RegExp", memory.RefValue(intrinsics.RegExpConstructor)},
		{"WeakMap", memory.RefValue(intrinsics.WeakMapConstructor)},
		{"WeakSet", memory.RefValue(intrinsics.WeakSetConstructor)},
		{"Proxy", memory.RefValue(proxyConstructor)},
		{"Reflect", memory.RefValue(reflectObject)},
		{"JSON", memory.RefValue(jsonObject)},
	} {
		if err := intrinsics.defineGlobal(context, global.name, global.value); err != nil {
			context.intrinsics = nil
			return nil, err
		}
	}
	return intrinsics, nil
}

func (interpreter *Interpreter) installBuiltinCallbacks() error {
	interpreter.builtinOnce.Do(func() {
		interpreter.builtinErr = interpreter.registerBuiltinCallbacks()
	})
	return interpreter.builtinErr
}

func (interpreter *Interpreter) registerBuiltinCallbacks() error {
	callbacks := map[uint64]nativeFunction{
		nativeFunctionPrototype:                    builtinFunctionPrototype,
		nativeObjectConstructor:                    builtinObjectConstructor,
		nativeFunctionConstructor:                  builtinFunctionConstructor,
		nativeArrayConstructor:                     builtinArrayConstructor,
		nativeErrorConstructor:                     builtinErrorConstructor(memory.ErrorGeneric),
		nativeTypeErrorConstructor:                 builtinErrorConstructor(memory.ErrorType),
		nativeRangeErrorConstructor:                builtinErrorConstructor(memory.ErrorRange),
		nativeReferenceErrorConstructor:            builtinErrorConstructor(memory.ErrorReference),
		nativeObjectCreate:                         builtinObjectCreate,
		nativeObjectDefineProperty:                 builtinObjectDefineProperty,
		nativeObjectDefineProperties:               builtinObjectDefineProperties,
		nativePromiseAll:                           builtinPromiseAll,
		nativePromiseAllFulfill:                    builtinPromiseAllFulfill,
		nativePromiseAllSettled:                    builtinPromiseAllSettled,
		nativePromiseAllSettledFulfill:             builtinPromiseAllSettledFulfill,
		nativePromiseAllSettledReject:              builtinPromiseAllSettledReject,
		nativePromiseRace:                          builtinPromiseRace,
		nativeObjectGetPrototypeOf:                 builtinObjectGetPrototypeOf,
		nativeObjectSetPrototypeOf:                 builtinObjectSetPrototypeOf,
		nativeObjectKeys:                           builtinObjectKeys,
		nativeObjectGetOwnPropertyDescriptor:       builtinObjectGetOwnPropertyDescriptor,
		nativeObjectPrototypeToString:              builtinObjectPrototypeToString,
		nativeObjectPrototypeValueOf:               builtinObjectPrototypeValueOf,
		nativeArrayPush:                            builtinArrayPush,
		nativeArrayPop:                             builtinArrayPop,
		nativeArrayJoin:                            builtinArrayJoin,
		nativeArraySlice:                           builtinArraySlice,
		nativeStringConstructor:                    builtinStringConstructor,
		nativeStringToString:                       builtinStringToString,
		nativeStringValueOf:                        builtinStringToString,
		nativeStringCharAt:                         builtinStringCharAt,
		nativeStringCharCodeAt:                     builtinStringCharCodeAt,
		nativeStringCodePointAt:                    builtinStringCodePointAt,
		nativeStringFromCharCode:                   builtinStringFromCharCode,
		nativeStringFromCodePoint:                  builtinStringFromCodePoint,
		nativeIntlDisplayNamesConstructor:          builtinIntlDisplayNamesConstructor,
		nativeIntlDisplayNamesOf:                   builtinIntlDisplayNamesOf,
		nativeIntlCollatorConstructor:              builtinIntlCollatorConstructor,
		nativeIntlCollatorCompareGetter:            builtinIntlCollatorCompareGetter,
		nativeIntlCollatorCompare:                  builtinIntlCollatorCompare,
		nativeIntlCollatorResolvedOptions:          builtinIntlCollatorResolvedOptions,
		nativeIntlNumberFormatConstructor:          builtinIntlNumberFormatConstructor,
		nativeIntlNumberFormatFormatGetter:         builtinIntlNumberFormatFormatGetter,
		nativeIntlNumberFormatFormat:               builtinIntlNumberFormatFormat,
		nativeIntlNumberFormatFormatToParts:        builtinIntlNumberFormatFormatToParts,
		nativeIntlNumberFormatResolvedOptions:      builtinIntlNumberFormatResolvedOptions,
		nativeIntlNumberFormatSupportedLocalesOf:   builtinIntlNumberFormatSupportedLocalesOf,
		nativeIntlDateTimeFormatConstructor:        builtinIntlDateTimeFormatConstructor,
		nativeIntlDateTimeFormatFormatGetter:       builtinIntlDateTimeFormatFormatGetter,
		nativeIntlDateTimeFormatFormat:             builtinIntlDateTimeFormatFormat,
		nativeIntlDateTimeFormatFormatToParts:      builtinIntlDateTimeFormatFormatToParts,
		nativeIntlDateTimeFormatResolvedOptions:    builtinIntlDateTimeFormatResolvedOptions,
		nativeIntlDateTimeFormatSupportedLocalesOf: builtinIntlDateTimeFormatSupportedLocalesOf,
		nativeArrayFlat:                            builtinArrayFlat,
		nativeArrayFlatMap:                         builtinArrayFlatMap,
		nativeArrayReduceRight:                     builtinArrayReduceRight,
		nativeArrayFindLast:                        builtinArrayFindLast,
		nativeArrayFindLastIndex:                   builtinArrayFindLastIndex,
		nativeArrayCopyWithin:                      builtinArrayCopyWithin,
		nativeArrayToReversed:                      builtinArrayToReversed,
		nativeArrayToSorted:                        builtinArrayToSorted,
		nativeArrayToSpliced:                       builtinArrayToSpliced,
		nativeArrayWith:                            builtinArrayWith,
		nativeWeakRefConstructor:                   builtinWeakRefConstructor,
		nativeWeakRefDeref:                         builtinWeakRefDeref,
		nativeStringSearch:                         builtinStringSearch,
		nativeStringReplaceAll:                     builtinStringReplaceAll,
		nativeStringMatchAll:                       builtinStringMatchAll,
		nativeStringIncludes:                       builtinStringIncludes,
		nativeStringEndsWith:                       builtinStringEndsWith,
		nativeStringIndexOf:                        builtinStringIndexOf,
		nativeStringSlice:                          builtinStringSlice,
		nativeStringToUpperCase:                    builtinStringToUpperCase,
		nativeStringToLowerCase:                    builtinStringToLowerCase,
		nativeStringTrim:                           builtinStringTrim,
		nativeStringTrimStart:                      builtinStringTrimStart,
		nativeStringTrimEnd:                        builtinStringTrimEnd,
		nativeStringSplit:                          builtinStringSplit,
		nativeStringValues:                         builtinStringValues,
		nativeIteratorNext:                         builtinIteratorNext,
		nativeArrayMap:                             builtinArrayMap,
		nativeArrayFilter:                          builtinArrayFilter,
		nativeArrayForEach:                         builtinArrayForEach,
		nativeArrayIncludes:                        builtinArrayIncludes,
		nativeArrayIndexOf:                         builtinArrayIndexOf,
		nativeArrayKeys:                            builtinArrayKeys,
		nativeArrayValues:                          builtinArrayValues,
		nativeArrayEntries:                         builtinArrayEntries,
		nativeMapConstructor:                       builtinMapConstructor,
		nativeMapGet:                               builtinMapGet,
		nativeMapSet:                               builtinMapSet,
		nativeMapHas:                               builtinMapHas,
		nativeMapDelete:                            builtinMapDelete,
		nativeMapClear:                             builtinMapClear,
		nativeMapSize:                              builtinMapSize,
		nativeMapKeys:                              builtinMapKeys,
		nativeMapValues:                            builtinMapValues,
		nativeMapEntries:                           builtinMapEntries,
		nativeMapForEach:                           builtinMapForEach,
		nativeSetConstructor:                       builtinSetConstructor,
		nativeSetAdd:                               builtinSetAdd,
		nativeSetHas:                               builtinSetHas,
		nativeSetDelete:                            builtinSetDelete,
		nativeSetClear:                             builtinSetClear,
		nativeSetSize:                              builtinSetSize,
		nativeSetValues:                            builtinSetValues,
		nativeSetEntries:                           builtinSetEntries,
		nativeSetForEach:                           builtinSetForEach,
		nativePromiseConstructor:                   builtinPromiseConstructor,
		nativePromiseResolveFunction:               builtinPromiseResolveFunction,
		nativePromiseRejectFunction:                builtinPromiseRejectFunction,
		nativePromiseResolve:                       builtinPromiseResolve,
		nativePromiseReject:                        builtinPromiseReject,
		nativePromiseThen:                          builtinPromiseThen,
		nativePromiseCatch:                         builtinPromiseCatch,
		nativePromiseFinally:                       builtinPromiseFinally,
		nativePromiseFinallyFulfill:                builtinPromiseFinallyFulfill,
		nativePromiseFinallyReject:                 builtinPromiseFinallyReject,
		nativePromiseFinallyReturn:                 builtinPromiseFinallyReturn,
		nativePromiseFinallyThrow:                  builtinPromiseFinallyThrow,
		nativeQueueMicrotask:                       builtinQueueMicrotask,
		nativeSymbolConstructor:                    builtinSymbolConstructor,
		nativeSymbolFor:                            builtinSymbolFor,
		nativeSymbolToString:                       builtinSymbolToString,
		nativeSymbolValueOf:                        builtinSymbolValueOf,
		nativeSymbolDescription:                    builtinSymbolDescription,
		nativeIteratorIdentity:                     builtinIteratorIdentity,
		nativeObjectAssign:                         builtinObjectAssign,
		nativeObjectGetOwnPropertyNames:            builtinObjectGetOwnPropertyNames,
		nativeObjectIs:                             builtinObjectIs,
		nativeObjectPrototypeHasOwnProperty:        builtinObjectPrototypeHasOwnProperty,
		nativeObjectGetOwnPropertyDescriptors:      builtinObjectGetOwnPropertyDescriptors,
		nativeObjectIsFrozen:                       builtinObjectIsFrozen,
		nativeProxyConstructor:                     builtinProxyConstructor,
		nativeReflectOwnKeys:                       builtinReflectOwnKeys,
		nativeReflectGetOwnPropertyDescriptor:      builtinReflectGetOwnPropertyDescriptor,
		nativeReflectGet:                           builtinReflectGet,
		nativeReflectApply:                         builtinReflectApply,
		nativeStringConcat:                         builtinStringConcat,
		nativeBigIntConstructor:                    builtinBigIntConstructor,
		nativeBigIntToString:                       builtinBigIntToString,
		nativeBigIntValueOf:                        builtinBigIntValueOf,
		nativeBigIntToLocaleString:                 builtinBigIntToLocaleString,
		nativeBigIntAsIntN:                         builtinBigIntAsIntN,
		nativeBigIntAsUintN:                        builtinBigIntAsUintN,
		nativeArrayReduce:                          builtinArrayReduce,
		nativeArraySome:                            builtinArraySome,
		nativeArrayEvery:                           builtinArrayEvery,
		nativeArrayFind:                            builtinArrayFind,
		nativeArrayFindIndex:                       builtinArrayFindIndex,
		nativeStringReplace:                        builtinStringReplace,
		nativeStringStartsWith:                     builtinStringStartsWith,
		nativeMathRound:                            builtinMathRound,
		nativeMathCeil:                             builtinMathCeil,
		nativeMathAbs:                              builtinMathAbs,
		nativeMathMax:                              builtinMathMax,
		nativeStringPadStart:                       builtinStringPadStart,
		nativeStringPadEnd:                         builtinStringPadEnd,
		nativeGlobalParseInt:                       builtinGlobalParseInt,
		nativeGlobalParseFloat:                     builtinGlobalParseFloat,
		nativeGlobalIsFinite:                       builtinGlobalIsFinite,
		nativeNumberIsFinite:                       builtinNumberIsFinite,
		nativeNumberIsNaN:                          builtinNumberIsNaN,
		nativeNumberIsInteger:                      builtinNumberIsInteger,
		nativeNumberIsSafeInteger:                  builtinNumberIsSafeInteger,
		nativeMathCbrt:                             builtinMathUnary(math.Cbrt),
		nativeMathSqrt:                             builtinMathUnary(math.Sqrt),
		nativeMathTrunc:                            builtinMathUnary(math.Trunc),
		nativeMathSign:                             builtinMathSign,
		nativeMathPow:                              builtinMathPow,
		nativeMathAtan2:                            builtinMathAtan2,
		nativeMathCos:                              builtinMathUnary(math.Cos),
		nativeMathSin:                              builtinMathUnary(math.Sin),
		nativeMathHypot:                            builtinMathHypot,
		nativeRegExpExec:                           builtinRegExpExec,
		nativeStringMatch:                          builtinStringMatch,
		nativeObjectEntries:                        builtinObjectEntries,
		nativeObjectValues:                         builtinObjectValues,
		nativeObjectFreeze:                         builtinObjectFreeze,
		nativeObjectFromEntries:                    builtinObjectFromEntries,
		nativeObjectHasOwn:                         builtinObjectHasOwn,
		nativeArrayAt:                              builtinArrayAt,
		nativeStringAt:                             builtinStringAt,
		nativeFinalizationRegistryConstructor:      builtinFinalizationRegistryConstructor,
		nativeFinalizationRegistryRegister:         builtinFinalizationRegistryRegister,
		nativeFinalizationRegistryUnregister:       builtinFinalizationRegistryUnregister,
		nativeEncodeURIComponent:                   builtinEncodeURIComponent,
		nativeDecodeURIComponent:                   builtinDecodeURIComponent,
		nativeEncodeURI:                            builtinEncodeURI,
		nativeDecodeURI:                            builtinDecodeURI,
		nativeURIErrorConstructor:                  builtinErrorConstructor(memory.ErrorURI),
		nativeBooleanConstructor:                   builtinBooleanConstructor,
		nativeArraySort:                            builtinArraySort,
		nativeArrayFrom:                            builtinArrayFrom,
		nativeArrayFill:                            builtinArrayFill,
		nativeJSONParse:                            builtinJSONParse,
		nativeJSONStringify:                        builtinJSONStringify,
		nativeStringSubstring:                      builtinStringSubstring,
		nativeStringLastIndexOf:                    builtinStringLastIndexOf,
		nativeDateGetTime:                          builtinDateGetTime,
		nativeDateToISOString:                      builtinDateToISOString,
		nativeDateToLocaleTimeString:               builtinDateToLocaleTimeString,
		nativeDateGetHours:                         builtinDateGetHours,
		nativeDateGetUTCMonth:                      builtinDateGetUTCMonth,
		nativeDateGetUTCDate:                       builtinDateGetUTCDate,
		nativeArrayReverse:                         builtinArrayReverse,
		nativeArrayIsArray:                         builtinArrayIsArray,
		nativeFunctionCall:                         builtinFunctionCall,
		nativeFunctionApply:                        builtinFunctionApply,
		nativeFunctionBind:                         builtinFunctionBind,
		nativeBoundFunction:                        builtinBoundFunction,
		nativeMathCLZ32:                            builtinMathCLZ32,
		nativeMathFloor:                            builtinMathFloor,
		nativeMathLog:                              builtinMathLog,
		nativeMathMin:                              builtinMathMin,
		nativeMathRandom:                           builtinMathRandom,
		nativeDateConstructor:                      builtinDateConstructor,
		nativeDateNow:                              builtinDateNow,
		nativeDateParse:                            builtinDateParse,
		nativeDateUTC:                              builtinDateUTC,
		nativeGlobalIsNaN:                          builtinGlobalIsNaN,
		nativeNumberConstructor:                    builtinNumberConstructor,
		nativeNumberToString:                       builtinNumberToString,
		nativeNumberValueOf:                        builtinNumberValueOf,
		nativeRegExpConstructor:                    builtinRegExpConstructor,
		nativeRegExpTest:                           builtinRegExpTest,
		nativeRegExpToString:                       builtinRegExpToString,
		nativeWeakMapConstructor:                   builtinWeakMapConstructor,
		nativeWeakMapGet:                           builtinWeakMapGet,
		nativeWeakMapSet:                           builtinWeakMapSet,
		nativeWeakMapHas:                           builtinWeakMapHas,
		nativeWeakMapDelete:                        builtinWeakMapDelete,
		nativeWeakSetConstructor:                   builtinWeakSetConstructor,
		nativeWeakSetAdd:                           builtinWeakSetAdd,
		nativeWeakSetHas:                           builtinWeakSetHas,
		nativeWeakSetDelete:                        builtinWeakSetDelete,
		nativeArrayConcat:                          builtinArrayConcat,
		nativeArrayShift:                           builtinArrayShift,
		nativeArrayUnshift:                         builtinArrayUnshift,
		nativeArraySplice:                          builtinArraySplice,
		nativeObjectPrototypeToLocaleString:        builtinObjectPrototypeToLocaleString,
		nativeArrayToLocaleString:                  builtinArrayToLocaleString,
		nativeNumberToLocaleString:                 builtinNumberToLocaleString,
		nativeDateToLocaleString:                   builtinDateToLocaleString,
		nativeDateToLocaleDateString:               builtinDateToLocaleDateString,
		nativeSyntaxErrorConstructor:               builtinErrorConstructor(memory.ErrorSyntax),
		nativeEvalErrorConstructor:                 builtinErrorConstructor(memory.ErrorEval),
		nativeAggregateErrorConstructor:            builtinAggregateErrorConstructor,
		nativePromiseAny:                           builtinPromiseAny,
		nativePromiseAnyReject:                     builtinPromiseAnyReject,
		nativePromiseWithResolvers:                 builtinPromiseWithResolvers,
		nativeObjectGetOwnPropertySymbols:          builtinObjectGetOwnPropertySymbols,
		nativeObjectSeal:                           builtinObjectSeal,
		nativeObjectPreventExtensions:              builtinObjectPreventExtensions,
		nativeObjectIsSealed:                       builtinObjectIsSealed,
		nativeObjectIsExtensible:                   builtinObjectIsExtensible,
		nativeProxyRevocable:                       builtinProxyRevocable,
		nativeProxyRevoke:                          builtinProxyRevoke,
		nativeReflectSet:                           builtinReflectSet,
		nativeReflectHas:                           builtinReflectHas,
		nativeReflectDeleteProperty:                builtinReflectDeleteProperty,
		nativeReflectConstruct:                     builtinReflectConstruct,
		nativeReflectDefineProperty:                builtinReflectDefineProperty,
		nativeReflectGetPrototypeOf:                builtinReflectGetPrototypeOf,
		nativeReflectSetPrototypeOf:                builtinReflectSetPrototypeOf,
		nativeReflectIsExtensible:                  builtinReflectIsExtensible,
		nativeReflectPreventExtensions:             builtinReflectPreventExtensions,
	}
	for id, callback := range callbacks {
		interpreter.nativeMutex.RLock()
		_, exists := interpreter.natives[id]
		interpreter.nativeMutex.RUnlock()
		if exists {
			continue
		}
		if err := interpreter.registerNative(id, callback); err != nil {
			return err
		}
	}
	return nil
}

func (intrinsics *Intrinsics) installConstructors(context *TaskContext) error {
	constructors := []struct {
		name        string
		arity       uint32
		id          uint64
		prototype   memory.Ref
		destination *memory.Ref
	}{
		{"Object", 1, nativeObjectConstructor, intrinsics.ObjectPrototype, &intrinsics.ObjectConstructor},
		{"Function", 1, nativeFunctionConstructor, intrinsics.FunctionPrototype, &intrinsics.FunctionConstructor},
		{"Array", 1, nativeArrayConstructor, intrinsics.ArrayPrototype, &intrinsics.ArrayConstructor},
		{"Error", 1, nativeErrorConstructor, intrinsics.ErrorPrototype, &intrinsics.ErrorConstructor},
		{"EvalError", 1, nativeEvalErrorConstructor, intrinsics.EvalErrorPrototype, &intrinsics.EvalErrorConstructor},
		{"TypeError", 1, nativeTypeErrorConstructor, intrinsics.TypeErrorPrototype, &intrinsics.TypeErrorConstructor},
		{"RangeError", 1, nativeRangeErrorConstructor, intrinsics.RangeErrorPrototype, &intrinsics.RangeErrorConstructor},
		{"ReferenceError", 1, nativeReferenceErrorConstructor, intrinsics.ReferenceErrorPrototype, &intrinsics.ReferenceErrorConstructor},
		{"SyntaxError", 1, nativeSyntaxErrorConstructor, intrinsics.SyntaxErrorPrototype, &intrinsics.SyntaxErrorConstructor},
		{"URIError", 1, nativeURIErrorConstructor, intrinsics.URIErrorPrototype, &intrinsics.URIErrorConstructor},
		{"AggregateError", 2, nativeAggregateErrorConstructor, intrinsics.AggregateErrorPrototype, &intrinsics.AggregateErrorConstructor},
		{"Date", 7, nativeDateConstructor, intrinsics.DatePrototype, &intrinsics.DateConstructor},
		{"RegExp", 2, nativeRegExpConstructor, intrinsics.RegExpPrototype, &intrinsics.RegExpConstructor},
		{"WeakMap", 0, nativeWeakMapConstructor, intrinsics.WeakMapPrototype, &intrinsics.WeakMapConstructor},
		{"WeakSet", 0, nativeWeakSetConstructor, intrinsics.WeakSetPrototype, &intrinsics.WeakSetConstructor},
	}
	for _, constructor := range constructors {
		name, err := context.NewString(constructor.name)
		if err != nil {
			return err
		}
		ref, err := context.Realm.store.AllocNativeConstructor(context.Owner, context.MemoryRegion, memory.RefValue(name), memory.NullValue(), constructor.arity, constructor.id)
		if err != nil {
			return err
		}
		if err := intrinsics.initializeFunctionWithPrototype(context, ref, memory.RefValue(name), constructor.arity, constructor.prototype); err != nil {
			return err
		}
		*constructor.destination = ref
	}
	return nil
}

func (intrinsics *Intrinsics) initializeFunction(context *TaskContext, function memory.Ref, name memory.Value, arity uint32, constructible bool) error {
	prototype := memory.Ref{}
	if constructible {
		var err error
		prototype, err = context.NewHeapObject()
		if err != nil {
			return err
		}
	}
	return intrinsics.initializeFunctionWithPrototype(context, function, name, arity, prototype)
}

func (intrinsics *Intrinsics) initializeFunctionWithPrototype(context *TaskContext, function memory.Ref, name memory.Value, arity uint32, prototype memory.Ref) error {
	if err := context.SetPrototype(function, memory.RefValue(intrinsics.FunctionPrototype)); err != nil {
		return err
	}
	nameValue := name
	if !nameValue.IsRef() {
		var err error
		nameValue, err = newStringValue(context, "")
		if err != nil {
			return err
		}
	}
	if err := defineData(context, function, "name", nameValue, false, false, true); err != nil {
		return err
	}
	if err := defineData(context, function, "length", memory.NumberValue(float64(arity)), false, false, true); err != nil {
		return err
	}
	if prototype != (memory.Ref{}) {
		if err := defineData(context, function, "prototype", memory.RefValue(prototype), true, false, false); err != nil {
			return err
		}
		if err := defineData(context, prototype, "constructor", memory.RefValue(function), true, false, true); err != nil {
			return err
		}
	}
	return nil
}

func (intrinsics *Intrinsics) installObjectBuiltins(context *TaskContext) error {
	for _, method := range []struct {
		target memory.Ref
		name   string
		arity  uint32
		id     uint64
	}{
		{intrinsics.ObjectConstructor, "create", 2, nativeObjectCreate},
		{intrinsics.ObjectConstructor, "defineProperty", 3, nativeObjectDefineProperty},
		{intrinsics.ObjectConstructor, "defineProperties", 2, nativeObjectDefineProperties},
		{intrinsics.ObjectConstructor, "getPrototypeOf", 1, nativeObjectGetPrototypeOf},
		{intrinsics.ObjectConstructor, "setPrototypeOf", 2, nativeObjectSetPrototypeOf},
		{intrinsics.ObjectConstructor, "keys", 1, nativeObjectKeys},
		{intrinsics.ObjectConstructor, "getOwnPropertyDescriptor", 2, nativeObjectGetOwnPropertyDescriptor},
		{intrinsics.ObjectConstructor, "assign", 2, nativeObjectAssign},
		{intrinsics.ObjectConstructor, "getOwnPropertyNames", 1, nativeObjectGetOwnPropertyNames},
		{intrinsics.ObjectConstructor, "getOwnPropertySymbols", 1, nativeObjectGetOwnPropertySymbols},
		{intrinsics.ObjectConstructor, "is", 2, nativeObjectIs},
		{intrinsics.ObjectConstructor, "getOwnPropertyDescriptors", 1, nativeObjectGetOwnPropertyDescriptors},
		{intrinsics.ObjectConstructor, "isFrozen", 1, nativeObjectIsFrozen},
		{intrinsics.ObjectConstructor, "isSealed", 1, nativeObjectIsSealed},
		{intrinsics.ObjectConstructor, "isExtensible", 1, nativeObjectIsExtensible},
		{intrinsics.ObjectConstructor, "entries", 1, nativeObjectEntries},
		{intrinsics.ObjectConstructor, "values", 1, nativeObjectValues},
		{intrinsics.ObjectConstructor, "freeze", 1, nativeObjectFreeze},
		{intrinsics.ObjectConstructor, "seal", 1, nativeObjectSeal},
		{intrinsics.ObjectConstructor, "preventExtensions", 1, nativeObjectPreventExtensions},
		{intrinsics.ObjectConstructor, "fromEntries", 1, nativeObjectFromEntries},
		{intrinsics.ObjectConstructor, "hasOwn", 2, nativeObjectHasOwn},
		{intrinsics.ObjectPrototype, "toString", 0, nativeObjectPrototypeToString},
		{intrinsics.ObjectPrototype, "toLocaleString", 0, nativeObjectPrototypeToLocaleString},
		{intrinsics.ObjectPrototype, "valueOf", 0, nativeObjectPrototypeValueOf},
		{intrinsics.ObjectPrototype, "hasOwnProperty", 1, nativeObjectPrototypeHasOwnProperty},
	} {
		function, err := intrinsics.newBuiltinMethod(context, method.name, method.arity, method.id)
		if err != nil {
			return err
		}
		if err := defineData(context, method.target, method.name, memory.RefValue(function), true, false, true); err != nil {
			return err
		}
	}
	return nil
}

func (intrinsics *Intrinsics) installArrayBuiltins(context *TaskContext) error {
	isArray, err := intrinsics.newBuiltinMethod(context, "isArray", 1, nativeArrayIsArray)
	if err != nil {
		return err
	}
	if err := defineData(context, intrinsics.ArrayConstructor, "isArray", memory.RefValue(isArray), true, false, true); err != nil {
		return err
	}
	from, err := intrinsics.newBuiltinMethod(context, "from", 1, nativeArrayFrom)
	if err != nil {
		return err
	}
	if err := defineData(context, intrinsics.ArrayConstructor, "from", memory.RefValue(from), true, false, true); err != nil {
		return err
	}
	for _, method := range []struct {
		name  string
		arity uint32
		id    uint64
	}{
		{"push", 1, nativeArrayPush},
		{"pop", 0, nativeArrayPop},
		{"join", 1, nativeArrayJoin},
		{"slice", 2, nativeArraySlice},
		{"concat", 1, nativeArrayConcat},
		{"shift", 0, nativeArrayShift},
		{"unshift", 1, nativeArrayUnshift},
		{"splice", 2, nativeArraySplice},
		{"map", 1, nativeArrayMap},
		{"filter", 1, nativeArrayFilter},
		{"forEach", 1, nativeArrayForEach},
		{"includes", 1, nativeArrayIncludes},
		{"indexOf", 1, nativeArrayIndexOf},
		{"keys", 0, nativeArrayKeys},
		{"values", 0, nativeArrayValues},
		{"entries", 0, nativeArrayEntries},
		{"reduce", 1, nativeArrayReduce},
		{"some", 1, nativeArraySome},
		{"every", 1, nativeArrayEvery},
		{"find", 1, nativeArrayFind},
		{"findIndex", 1, nativeArrayFindIndex},
		{"at", 1, nativeArrayAt},
		{"sort", 1, nativeArraySort},
		{"fill", 1, nativeArrayFill},
		{"reverse", 0, nativeArrayReverse},
		{"flat", 0, nativeArrayFlat},
		{"flatMap", 1, nativeArrayFlatMap},
		{"reduceRight", 1, nativeArrayReduceRight},
		{"findLast", 1, nativeArrayFindLast},
		{"findLastIndex", 1, nativeArrayFindLastIndex},
		{"copyWithin", 2, nativeArrayCopyWithin},
		{"toReversed", 0, nativeArrayToReversed},
		{"toSorted", 1, nativeArrayToSorted},
		{"toSpliced", 2, nativeArrayToSpliced},
		{"with", 2, nativeArrayWith},
		{"toLocaleString", 0, nativeArrayToLocaleString},
	} {
		function, err := intrinsics.newBuiltinMethod(context, method.name, method.arity, method.id)
		if err != nil {
			return err
		}
		if err := defineData(context, intrinsics.ArrayPrototype, method.name, memory.RefValue(function), true, false, true); err != nil {
			return err
		}
	}
	return nil
}

func (intrinsics *Intrinsics) installErrorPrototypes(context *TaskContext) error {
	for _, item := range []struct {
		prototype   memory.Ref
		name        string
		constructor memory.Ref
	}{
		{intrinsics.ErrorPrototype, "Error", intrinsics.ErrorConstructor},
		{intrinsics.EvalErrorPrototype, "EvalError", intrinsics.EvalErrorConstructor},
		{intrinsics.TypeErrorPrototype, "TypeError", intrinsics.TypeErrorConstructor},
		{intrinsics.RangeErrorPrototype, "RangeError", intrinsics.RangeErrorConstructor},
		{intrinsics.ReferenceErrorPrototype, "ReferenceError", intrinsics.ReferenceErrorConstructor},
		{intrinsics.SyntaxErrorPrototype, "SyntaxError", intrinsics.SyntaxErrorConstructor},
		{intrinsics.URIErrorPrototype, "URIError", intrinsics.URIErrorConstructor},
		{intrinsics.AggregateErrorPrototype, "AggregateError", intrinsics.AggregateErrorConstructor},
	} {
		name, err := newStringValue(context, item.name)
		if err != nil {
			return err
		}
		empty, err := newStringValue(context, "")
		if err != nil {
			return err
		}
		if err := defineData(context, item.prototype, "name", name, true, false, true); err != nil {
			return err
		}
		if err := defineData(context, item.prototype, "message", empty, true, false, true); err != nil {
			return err
		}
		if err := defineData(context, item.prototype, "constructor", memory.RefValue(item.constructor), true, false, true); err != nil {
			return err
		}
	}
	return nil
}

func (intrinsics *Intrinsics) newBuiltinMethod(context *TaskContext, name string, arity uint32, id uint64) (memory.Ref, error) {
	nameRef, err := context.NewString(name)
	if err != nil {
		return memory.Ref{}, err
	}
	function, err := context.Realm.store.AllocNativeFunction(context.Owner, context.MemoryRegion, memory.RefValue(nameRef), memory.NullValue(), arity, id)
	if err != nil {
		return memory.Ref{}, err
	}
	if err := intrinsics.initializeFunctionWithPrototype(context, function, memory.RefValue(nameRef), arity, memory.Ref{}); err != nil {
		return memory.Ref{}, err
	}
	return function, nil
}

func (intrinsics *Intrinsics) defineGlobal(context *TaskContext, name string, value memory.Value) error {
	nameRef, err := context.NewString(name)
	if err != nil {
		return err
	}
	mutable := name != "undefined" && name != "NaN" && name != "Infinity"
	if err := context.DeclareBinding(intrinsics.Global, nameRef, mutable); err != nil {
		return err
	}
	return context.InitializeBinding(intrinsics.Global, nameRef, value)
}

func defineData(context *TaskContext, object memory.Ref, name string, value memory.Value, writable, enumerable, configurable bool) error {
	nameRef, err := context.NewString(name)
	if err != nil {
		return err
	}
	return context.DefineProperty(object, nameRef, memory.DataProperty(value, writable, enumerable, configurable))
}

func newStringValue(context *TaskContext, text string) (memory.Value, error) {
	ref, err := context.NewString(text)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(ref), nil
}

func builtinFunctionPrototype(_ *execution, _ memory.Ref, _ memory.Function, _ memory.Value, _ []memory.Value) (memory.Value, error) {
	return memory.UndefinedValue(), nil
}

func builtinObjectConstructor(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if len(arguments) != 0 && arguments[0].Kind() != memory.ValueUndefined && arguments[0].Kind() != memory.ValueNull {
		if object, err := isObjectValue(execution.context, arguments[0]); err != nil {
			return memory.Value{}, err
		} else if object {
			return arguments[0], nil
		}
	}
	if this.IsRef() {
		return this, nil
	}
	object, err := execution.context.NewHeapObject()
	return memory.RefValue(object), err
}

func builtinFunctionConstructor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	if execution.interpreter == nil || execution.interpreter.config.FunctionCompiler == nil {
		return memory.Value{}, fmt.Errorf("%w: dynamic Function construction is not implemented", ErrOperandType)
	}
	params := ""
	body := ""
	if len(arguments) != 0 {
		parts := make([]string, len(arguments))
		for index, arg := range arguments {
			text, err := execution.toString(arg)
			if err != nil {
				return memory.Value{}, err
			}
			parts[index] = text
		}
		if len(parts) > 1 {
			params = strings.Join(parts[:len(parts)-1], ",")
		}
		body = parts[len(parts)-1]
	}
	fn, err := execution.interpreter.config.FunctionCompiler(execution.context, params, body)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(fn), nil
}

func builtinArrayConstructor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	length := uint32(0)
	if len(arguments) == 1 && arguments[0].Kind() == memory.ValueNumber {
		var err error
		length, err = requireUint32(arguments[0], "Array length", true)
		if err != nil {
			return memory.Value{}, err
		}
	}
	array, err := execution.context.NewArray(length)
	if err != nil {
		return memory.Value{}, err
	}
	if !(len(arguments) == 1 && arguments[0].Kind() == memory.ValueNumber) {
		for index, value := range arguments {
			if err := execution.context.SetArrayElement(array, uint32(index), value); err != nil {
				return memory.Value{}, err
			}
		}
	}
	return memory.RefValue(array), nil
}

func builtinErrorConstructor(kind memory.ErrorKind) nativeFunction {
	return func(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
		message := memory.NullValue()
		if len(arguments) != 0 && arguments[0].Kind() != memory.ValueUndefined {
			text, err := execution.toString(arguments[0])
			if err != nil {
				return memory.Value{}, err
			}
			ref, err := execution.context.NewString(text)
			if err != nil {
				return memory.Value{}, err
			}
			message = memory.RefValue(ref)
		}
		ref, err := execution.context.NewError(kind, message)
		if err != nil {
			return memory.Value{}, err
		}
		if len(arguments) >= 2 {
			if err := installErrorCause(execution, ref, arguments[1]); err != nil {
				return memory.Value{}, err
			}
		}
		return memory.RefValue(ref), nil
	}
}

func builtinAggregateErrorConstructor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	errorsArray, err := execution.context.NewArray(0)
	if err != nil {
		return memory.Value{}, err
	}
	if err := execution.appendIterableToArray(errorsArray, argument(arguments, 0)); err != nil {
		return memory.Value{}, err
	}
	message := memory.NullValue()
	if len(arguments) >= 2 && arguments[1].Kind() != memory.ValueUndefined {
		text, err := execution.toString(arguments[1])
		if err != nil {
			return memory.Value{}, err
		}
		ref, err := execution.context.NewString(text)
		if err != nil {
			return memory.Value{}, err
		}
		message = memory.RefValue(ref)
	}
	ref, err := execution.context.NewError(memory.ErrorAggregate, message)
	if err != nil {
		return memory.Value{}, err
	}
	snapshot, err := execution.context.DerefArray(errorsArray)
	if err != nil {
		return memory.Value{}, err
	}
	values := make([]memory.Value, snapshot.Length)
	for index := range values {
		values[index] = memory.UndefinedValue()
	}
	for _, element := range snapshot.Elements {
		if element.Index < snapshot.Length {
			values[element.Index] = element.Value
		}
	}
	if err := execution.context.SetAggregateErrors(ref, values); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, ref, "errors", memory.RefValue(errorsArray), true, false, true); err != nil {
		return memory.Value{}, err
	}
	if len(arguments) >= 3 {
		if err := installErrorCause(execution, ref, arguments[2]); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(ref), nil
}

func installErrorCause(execution *execution, errorRef memory.Ref, options memory.Value) error {
	if !options.IsRef() || execution.context.CheckObjectLike(options.Ref()) != nil {
		return nil
	}
	causeKey, err := execution.context.NewString("cause")
	if err != nil {
		return err
	}
	cause, found, err := execution.getProperty(options, memory.RefValue(causeKey))
	if err != nil || !found {
		return err
	}
	if err := execution.context.SetErrorCause(errorRef, cause); err != nil {
		return err
	}
	return defineData(execution.context, errorRef, "cause", cause, true, false, true)
}

func builtinObjectCreate(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	prototype := argument(arguments, 0)
	if prototype.Kind() != memory.ValueNull {
		if !prototype.IsRef() {
			return memory.Value{}, fmt.Errorf("%w: Object.create prototype must be null or an Object", ErrOperandType)
		}
		if err := execution.context.CheckObjectLike(prototype.Ref()); err != nil {
			return memory.Value{}, fmt.Errorf("%w: Object.create prototype: %v", ErrOperandType, err)
		}
	}
	object, err := execution.context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	if err := execution.context.SetPrototype(object, prototype); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(object), nil
}

func builtinObjectDefineProperty(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	object, err := requireObjectLike(execution.context, target, "Object.defineProperty target")
	if err != nil {
		return memory.Value{}, err
	}
	name, err := execution.propertyName(argument(arguments, 1))
	if err != nil {
		return memory.Value{}, err
	}
	ok, err := execution.definePropertyValue(target, name, argument(arguments, 2), true)
	if err != nil {
		return memory.Value{}, err
	}
	if !ok {
		return memory.Value{}, fmt.Errorf("%w: defineProperty rejected", ErrOperandType)
	}
	return memory.RefValue(object), nil
}

func builtinObjectDefineProperties(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	object, err := requireObjectLike(execution.context, argument(arguments, 0), "Object.defineProperties target")
	if err != nil {
		return memory.Value{}, err
	}
	descriptors := argument(arguments, 1)
	if _, err := requireObjectLike(execution.context, descriptors, "Object.defineProperties descriptors"); err != nil {
		return memory.Value{}, err
	}
	keys, err := enumerableOwnPropertyKeys(execution, descriptors)
	if err != nil {
		return memory.Value{}, err
	}
	type pendingDescriptor struct {
		name    memory.Ref
		partial partialPropertyDescriptor
	}
	pending := make([]pendingDescriptor, 0, len(keys))
	for _, key := range keys {
		value, found, err := execution.getProperty(descriptors, memory.RefValue(key))
		if err != nil {
			return memory.Value{}, err
		}
		if !found {
			continue
		}
		partial, err := parsePropertyDescriptor(execution, value)
		if err != nil {
			return memory.Value{}, err
		}
		pending = append(pending, pendingDescriptor{name: key, partial: partial})
	}
	for _, property := range pending {
		descriptor, err := resolvePropertyDescriptor(execution, object, property.name, property.partial)
		if err != nil {
			return memory.Value{}, err
		}
		if err := execution.context.DefineProperty(object, property.name, descriptor); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(object), nil
}

type partialPropertyDescriptor struct {
	value           memory.Value
	hasValue        bool
	getter          memory.Value
	hasGetter       bool
	setter          memory.Value
	hasSetter       bool
	writable        bool
	hasWritable     bool
	enumerable      bool
	hasEnumerable   bool
	configurable    bool
	hasConfigurable bool
}

func parsePropertyDescriptor(execution *execution, value memory.Value) (partialPropertyDescriptor, error) {
	descriptorRef, err := requireObjectLike(execution.context, value, "property descriptor")
	if err != nil {
		return partialPropertyDescriptor{}, err
	}
	var out partialPropertyDescriptor
	out.value, out.hasValue, err = builtinRead(execution, descriptorRef, "value")
	if err != nil {
		return partialPropertyDescriptor{}, err
	}
	out.getter, out.hasGetter, err = builtinRead(execution, descriptorRef, "get")
	if err != nil {
		return partialPropertyDescriptor{}, err
	}
	out.setter, out.hasSetter, err = builtinRead(execution, descriptorRef, "set")
	if err != nil {
		return partialPropertyDescriptor{}, err
	}
	if raw, found, readErr := builtinRead(execution, descriptorRef, "writable"); readErr != nil {
		return partialPropertyDescriptor{}, readErr
	} else if found {
		out.hasWritable = true
		out.writable, err = valueTruthy(execution.context, raw)
		if err != nil {
			return partialPropertyDescriptor{}, err
		}
	}
	if raw, found, readErr := builtinRead(execution, descriptorRef, "enumerable"); readErr != nil {
		return partialPropertyDescriptor{}, readErr
	} else if found {
		out.hasEnumerable = true
		out.enumerable, err = valueTruthy(execution.context, raw)
		if err != nil {
			return partialPropertyDescriptor{}, err
		}
	}
	if raw, found, readErr := builtinRead(execution, descriptorRef, "configurable"); readErr != nil {
		return partialPropertyDescriptor{}, readErr
	} else if found {
		out.hasConfigurable = true
		out.configurable, err = valueTruthy(execution.context, raw)
		if err != nil {
			return partialPropertyDescriptor{}, err
		}
	}
	if out.hasGetter || out.hasSetter {
		if out.hasValue || out.hasWritable {
			return partialPropertyDescriptor{}, fmt.Errorf("%w: mixed data and accessor descriptor", ErrOperandType)
		}
		if out.hasGetter && out.getter.Kind() != memory.ValueUndefined {
			if _, err := requireCallable(execution.context, out.getter); err != nil {
				return partialPropertyDescriptor{}, err
			}
		}
		if out.hasSetter && out.setter.Kind() != memory.ValueUndefined {
			if _, err := requireCallable(execution.context, out.setter); err != nil {
				return partialPropertyDescriptor{}, err
			}
		}
	}
	return out, nil
}

func resolvePropertyDescriptor(execution *execution, object, name memory.Ref, partial partialPropertyDescriptor) (memory.Property, error) {
	existing, found, err := execution.context.GetOwnPropertyDescriptor(object, name)
	if err != nil {
		return memory.Property{}, err
	}
	if !found {
		if partial.hasGetter || partial.hasSetter {
			getter := memory.UndefinedValue()
			if partial.hasGetter {
				getter = partial.getter
			}
			setter := memory.UndefinedValue()
			if partial.hasSetter {
				setter = partial.setter
			}
			return memory.AccessorProperty(getter, setter, partial.enumerable, partial.configurable), nil
		}
		val := memory.UndefinedValue()
		if partial.hasValue {
			val = partial.value
		}
		return memory.DataProperty(val, partial.writable, partial.enumerable, partial.configurable), nil
	}
	enumerable := existing.Enumerable
	if partial.hasEnumerable {
		enumerable = partial.enumerable
	}
	configurable := existing.Configurable
	if partial.hasConfigurable {
		configurable = partial.configurable
	}
	if !partial.hasGetter && !partial.hasSetter && !partial.hasValue && !partial.hasWritable {
		if existing.Kind == memory.PropertyAccessor {
			return memory.AccessorProperty(existing.Getter(), existing.Setter(), enumerable, configurable), nil
		}
		return memory.DataProperty(existing.Value(), existing.Writable, enumerable, configurable), nil
	}
	if partial.hasGetter || partial.hasSetter {
		getter := memory.UndefinedValue()
		setter := memory.UndefinedValue()
		if existing.Kind == memory.PropertyAccessor {
			getter = existing.Getter()
			setter = existing.Setter()
		}
		if partial.hasGetter {
			getter = partial.getter
		}
		if partial.hasSetter {
			setter = partial.setter
		}
		return memory.AccessorProperty(getter, setter, enumerable, configurable), nil
	}
	val := memory.UndefinedValue()
	writable := false
	if existing.Kind == memory.PropertyData {
		val = existing.Value()
		writable = existing.Writable
	}
	if partial.hasValue {
		val = partial.value
	}
	if partial.hasWritable {
		writable = partial.writable
	}
	return memory.DataProperty(val, writable, enumerable, configurable), nil
}

func builtinObjectGetPrototypeOf(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	return execution.objectGetPrototypeOf(argument(arguments, 0))
}

func (execution *execution) objectGetPrototypeOf(target memory.Value) (memory.Value, error) {
	seen := make(map[memory.Ref]bool)
	for {
		if target.Kind() == memory.ValueUndefined || target.Kind() == memory.ValueNull {
			return memory.Value{}, fmt.Errorf("%w: Object.getPrototypeOf target", ErrOperandType)
		}
		if proxyTarget, handler, proxy, err := execution.proxyRecord(target); err != nil {
			return memory.Value{}, err
		} else if proxy {
			if seen[target.Ref()] {
				return memory.Value{}, fmt.Errorf("%w: cyclic Proxy target", ErrOperandType)
			}
			seen[target.Ref()] = true
			if proto, handled, err := execution.proxyGetPrototypeOf(proxyTarget, handler); err != nil || handled {
				return proto, err
			}
			target = proxyTarget
			continue
		}
		switch target.Kind() {
		case memory.ValueNumber:
			return memory.RefValue(execution.context.intrinsics.NumberPrototype), nil
		case memory.ValueBool:
			return memory.RefValue(execution.context.intrinsics.ObjectPrototype), nil
		}
		ref, err := requireRef(target, "Object.getPrototypeOf target")
		if err != nil {
			return memory.Value{}, err
		}
		kind, err := execution.context.HeapKind(ref)
		if err != nil {
			return memory.Value{}, err
		}
		switch kind {
		case memory.HeapObject, memory.HeapArray, memory.HeapFunction, memory.HeapPromise,
			memory.HeapMap, memory.HeapSet, memory.HeapError, memory.HeapIterator:
			return execution.context.ObjectPrototype(ref)
		case memory.HeapString:
			return memory.RefValue(execution.context.intrinsics.StringPrototype), nil
		case memory.HeapSymbol:
			return memory.RefValue(execution.context.intrinsics.SymbolPrototype), nil
		case memory.HeapDate:
			return memory.RefValue(execution.context.intrinsics.DatePrototype), nil
		case memory.HeapRegExp:
			return memory.RefValue(execution.context.intrinsics.RegExpPrototype), nil
		case memory.HeapWeakMap:
			return memory.RefValue(execution.context.intrinsics.WeakMapPrototype), nil
		case memory.HeapWeakSet:
			return memory.RefValue(execution.context.intrinsics.WeakSetPrototype), nil
		case memory.HeapArrayBuffer:
			return execution.globalConstructorPrototype("ArrayBuffer")
		case memory.HeapTypedArray:
			view, err := execution.context.DerefTypedArray(ref)
			if err != nil {
				return memory.Value{}, err
			}
			if name, ok := typedArrayNameForElement(view.Element); ok {
				return execution.globalConstructorPrototype(name)
			}
			return memory.RefValue(execution.context.intrinsics.ObjectPrototype), nil
		case memory.HeapBigInt:
			return memory.RefValue(execution.context.intrinsics.BigIntPrototype), nil
		case memory.HeapHostObject:
			return memory.RefValue(execution.context.intrinsics.ObjectPrototype), nil
		default:
			return memory.Value{}, fmt.Errorf("%w: Object.getPrototypeOf target", ErrOperandType)
		}
	}
}

func (execution *execution) globalConstructorPrototype(name string) (memory.Value, error) {
	if execution.context == nil || execution.context.intrinsics == nil {
		return memory.NullValue(), nil
	}
	fallback := memory.RefValue(execution.context.intrinsics.ObjectPrototype)
	ctorKey, err := execution.context.NewString(name)
	if err != nil {
		return memory.Value{}, err
	}
	ctor, found, err := execution.context.ResolveBinding(execution.context.intrinsics.Global, ctorKey)
	if err != nil {
		return memory.Value{}, err
	}
	if !found || !ctor.IsRef() {
		return fallback, nil
	}
	protoKey, err := execution.context.NewString("prototype")
	if err != nil {
		return memory.Value{}, err
	}
	proto, found, err := execution.getProperty(ctor, memory.RefValue(protoKey))
	if err != nil {
		return memory.Value{}, err
	}
	if !found || (!proto.IsRef() && proto.Kind() != memory.ValueNull) {
		return fallback, nil
	}
	return proto, nil
}

func builtinObjectSetPrototypeOf(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	object, err := requireObjectLike(execution.context, target, "Object.setPrototypeOf target")
	if err != nil {
		return memory.Value{}, err
	}
	prototype := argument(arguments, 1)
	if prototype.Kind() != memory.ValueNull {
		if _, err := requireObjectLike(execution.context, prototype, "Object.setPrototypeOf prototype"); err != nil {
			return memory.Value{}, err
		}
	}
	ok, err := execution.setPrototypeOfValue(target, prototype, true)
	if err != nil {
		return memory.Value{}, err
	}
	if !ok {
		return memory.Value{}, fmt.Errorf("%w: setPrototypeOf rejected", ErrOperandType)
	}
	return memory.RefValue(object), nil
}

func builtinObjectKeys(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Object.keys target"); err != nil {
		return memory.Value{}, err
	}
	propertyKeys, err := enumerableOwnPropertyKeys(execution, target)
	if err != nil {
		return memory.Value{}, err
	}
	keys := make([]memory.Value, 0)
	for _, key := range propertyKeys {
		kind, err := execution.context.HeapKind(key)
		if err != nil {
			return memory.Value{}, err
		}
		if kind == memory.HeapString {
			keys = append(keys, memory.RefValue(key))
		}
	}
	array, err := execution.context.NewArray(uint32(len(keys)))
	if err != nil {
		return memory.Value{}, err
	}
	for index, key := range keys {
		if err := execution.context.SetArrayElement(array, uint32(index), key); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(array), nil
}

func builtinObjectGetOwnPropertyDescriptor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	target := argument(arguments, 0)
	if _, err := requireObjectLike(execution.context, target, "Object.getOwnPropertyDescriptor target"); err != nil {
		return memory.Value{}, err
	}
	name, err := execution.propertyName(argument(arguments, 1))
	if err != nil {
		return memory.Value{}, err
	}
	if proxyTarget, handler, proxy, err := execution.proxyRecord(target); err != nil {
		return memory.Value{}, err
	} else if proxy {
		value, _, err := execution.proxyOwnPropertyDescriptor(proxyTarget, handler, memory.RefValue(name))
		return value, err
	}
	return builtinObjectGetOwnPropertyDescriptorOrdinary(execution, target, memory.RefValue(name))
}

func builtinObjectGetOwnPropertyDescriptorOrdinary(execution *execution, target, key memory.Value) (memory.Value, error) {
	object, err := requireObjectLike(execution.context, target, "Object.getOwnPropertyDescriptor target")
	if err != nil {
		return memory.Value{}, err
	}
	name, err := execution.propertyName(key)
	if err != nil {
		return memory.Value{}, err
	}
	descriptor, found, err := execution.context.GetOwnPropertyDescriptor(object, name)
	if err != nil || !found {
		return memory.UndefinedValue(), err
	}
	result, err := execution.context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	if descriptor.Kind == memory.PropertyData {
		if err := defineData(execution.context, result, "value", descriptor.Value(), true, true, true); err != nil {
			return memory.Value{}, err
		}
		if err := defineData(execution.context, result, "writable", memory.BoolValue(descriptor.Writable), true, true, true); err != nil {
			return memory.Value{}, err
		}
	} else {
		if err := defineData(execution.context, result, "get", descriptor.Getter(), true, true, true); err != nil {
			return memory.Value{}, err
		}
		if err := defineData(execution.context, result, "set", descriptor.Setter(), true, true, true); err != nil {
			return memory.Value{}, err
		}
	}
	if err := defineData(execution.context, result, "enumerable", memory.BoolValue(descriptor.Enumerable), true, true, true); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, result, "configurable", memory.BoolValue(descriptor.Configurable), true, true, true); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(result), nil
}

func builtinObjectPrototypeToString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	tag := "Object"
	if this.Kind() == memory.ValueUndefined {
		tag = "Undefined"
	} else if this.Kind() == memory.ValueNull {
		tag = "Null"
	} else if this.Kind() == memory.ValueBool {
		tag = "Boolean"
	} else if this.Kind() == memory.ValueNumber {
		tag = "Number"
	} else if this.IsRef() {
		kind, err := execution.context.HeapKind(this.Ref())
		if err != nil {
			return memory.Value{}, err
		}
		switch kind {
		case memory.HeapString:
			tag = "String"
		case memory.HeapArray:
			tag = "Array"
		case memory.HeapFunction:
			tag = "Function"
		case memory.HeapError:
			tag = "Error"
		case memory.HeapMap:
			tag = "Map"
		case memory.HeapSet:
			tag = "Set"
		case memory.HeapPromise:
			tag = "Promise"
		case memory.HeapRegExp:
			tag = "RegExp"
		case memory.HeapDate:
			tag = "Date"
		case memory.HeapSymbol:
			tag = "Symbol"
		case memory.HeapBigInt:
			tag = "BigInt"
		}
		if intrinsics := execution.context.intrinsics; intrinsics != nil && intrinsics.SymbolToStringTag != (memory.Ref{}) {
			custom, found, err := execution.getProperty(this, memory.RefValue(intrinsics.SymbolToStringTag))
			if err != nil {
				return memory.Value{}, err
			}
			if found && custom.IsRef() {
				customKind, err := execution.context.HeapKind(custom.Ref())
				if err != nil {
					return memory.Value{}, err
				}
				if customKind == memory.HeapString {
					tag, err = execution.context.DerefString(custom.Ref())
					if err != nil {
						return memory.Value{}, err
					}
				}
			}
		}
	}
	ref, err := execution.context.NewString("[object " + tag + "]")
	return memory.RefValue(ref), err
}

func builtinObjectPrototypeValueOf(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := requireObjectLike(execution.context, this, "Object.prototype.valueOf receiver"); err != nil {
		return memory.Value{}, err
	}
	return this, nil
}

func builtinObjectPrototypeToLocaleString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if this.Kind() == memory.ValueUndefined || this.Kind() == memory.ValueNull {
		return memory.Value{}, fmt.Errorf("%w: Object.prototype.toLocaleString receiver", ErrOperandType)
	}
	if this.Kind() == memory.ValueBool {
		text, err := execution.toString(this)
		if err != nil {
			return memory.Value{}, err
		}
		return newStringValue(execution.context, text)
	}
	methodKey, err := execution.context.NewString("toString")
	if err != nil {
		return memory.Value{}, err
	}
	method, found, err := execution.getProperty(this, memory.RefValue(methodKey))
	if err != nil {
		return memory.Value{}, err
	}
	if !found {
		return memory.Value{}, ErrNotCallable
	}
	callable, err := requireCallable(execution.context, method)
	if err != nil {
		return memory.Value{}, err
	}
	return execution.call(callable, this, nil, callAny)
}

func builtinArrayToLocaleString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	array, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(array)
	if err != nil {
		return memory.Value{}, err
	}
	methodKey, err := execution.context.NewString("toLocaleString")
	if err != nil {
		return memory.Value{}, err
	}
	var builder strings.Builder
	for index := uint32(0); index < arrayLength; index++ {
		if index != 0 {
			builder.WriteByte(',')
		}
		value, found, err := execution.context.ArrayElement(array, index)
		if err != nil {
			return memory.Value{}, err
		}
		if !found || value.Kind() == memory.ValueUndefined || value.Kind() == memory.ValueNull {
			continue
		}
		if value.Kind() == memory.ValueBool {
			part, err := execution.toString(value)
			if err != nil {
				return memory.Value{}, err
			}
			builder.WriteString(part)
			continue
		}
		method, methodFound, err := execution.getProperty(value, memory.RefValue(methodKey))
		if err != nil {
			return memory.Value{}, err
		}
		if !methodFound {
			return memory.Value{}, ErrNotCallable
		}
		callable, err := requireCallable(execution.context, method)
		if err != nil {
			return memory.Value{}, err
		}
		localized, err := execution.call(callable, value, arguments, callAny)
		if err != nil {
			return memory.Value{}, err
		}
		part, err := execution.toString(localized)
		if err != nil {
			return memory.Value{}, err
		}
		builder.WriteString(part)
	}
	return newStringValue(execution.context, builder.String())
}

func builtinArrayPush(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	array, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(array)
	if err != nil {
		return memory.Value{}, err
	}
	for index, value := range arguments {
		position := uint64(arrayLength) + uint64(index)
		if position >= uint64(math.MaxUint32) {
			return memory.Value{}, memory.ErrInvalidIndex
		}
		if err := execution.context.SetArrayElement(array, uint32(position), value); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.NumberValue(float64(arrayLength) + float64(len(arguments))), nil
}

func builtinArrayPop(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	array, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(array)
	if err != nil || arrayLength == 0 {
		return memory.UndefinedValue(), err
	}
	index := arrayLength - 1
	value, found, err := execution.context.ArrayElement(array, index)
	if err != nil {
		return memory.Value{}, err
	}
	if _, err := execution.context.DeleteArrayElement(array, index); err != nil {
		return memory.Value{}, err
	}
	if err := execution.context.SetArrayLength(array, index); err != nil {
		return memory.Value{}, err
	}
	if !found {
		return memory.UndefinedValue(), nil
	}
	return value, nil
}

func builtinArrayJoin(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	array, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	separator := ","
	if len(arguments) != 0 && arguments[0].Kind() != memory.ValueUndefined {
		separator, err = execution.toString(arguments[0])
		if err != nil {
			return memory.Value{}, err
		}
	}
	arrayLength, err := execution.context.ArrayLength(array)
	if err != nil {
		return memory.Value{}, err
	}
	var builder strings.Builder
	for index := uint32(0); index < arrayLength; index++ {
		if index != 0 {
			builder.WriteString(separator)
		}
		value, found, err := execution.context.ArrayElement(array, index)
		if err != nil {
			return memory.Value{}, err
		}
		if !found || value.Kind() == memory.ValueUndefined || value.Kind() == memory.ValueNull {
			continue
		}
		part, err := execution.toString(value)
		if err != nil {
			return memory.Value{}, err
		}
		builder.WriteString(part)
	}
	ref, err := execution.context.NewString(builder.String())
	return memory.RefValue(ref), err
}

func builtinArraySlice(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	array, err := execution.arrayReceiver(this)
	if err != nil {
		return memory.Value{}, err
	}
	arrayLength, err := execution.context.ArrayLength(array)
	if err != nil {
		return memory.Value{}, err
	}
	start, err := relativeIndex(execution, argument(arguments, 0), arrayLength, 0)
	if err != nil {
		return memory.Value{}, err
	}
	endValue := memory.UndefinedValue()
	if len(arguments) > 1 {
		endValue = arguments[1]
	}
	end, err := relativeIndex(execution, endValue, arrayLength, arrayLength)
	if err != nil {
		return memory.Value{}, err
	}
	if end < start {
		end = start
	}
	result, err := execution.context.NewArray(end - start)
	if err != nil {
		return memory.Value{}, err
	}
	for source := start; source < end; source++ {
		value, found, err := execution.context.ArrayElement(array, source)
		if err != nil {
			return memory.Value{}, err
		}
		if found {
			if err := execution.context.SetArrayElement(result, source-start, value); err != nil {
				return memory.Value{}, err
			}
		}
	}
	return memory.RefValue(result), nil
}

func argument(arguments []memory.Value, index int) memory.Value {
	if index < 0 || index >= len(arguments) {
		return memory.UndefinedValue()
	}
	return arguments[index]
}

func requireObjectLike(context *TaskContext, value memory.Value, label string) (memory.Ref, error) {
	ref, err := requireRef(value, label)
	if err != nil {
		return memory.Ref{}, err
	}
	if err := context.CheckObjectLike(ref); err != nil {
		return memory.Ref{}, fmt.Errorf("%w: %s", ErrOperandType, label)
	}
	return ref, nil
}

func requireArray(context *TaskContext, value memory.Value) (memory.Ref, error) {
	ref, err := requireRef(value, "Array receiver")
	if err != nil {
		return memory.Ref{}, err
	}
	if kind, err := context.HeapKind(ref); err != nil {
		return memory.Ref{}, err
	} else if kind != memory.HeapArray {
		return memory.Ref{}, fmt.Errorf("%w: receiver is not an Array", ErrOperandType)
	}
	return ref, nil
}

func builtinRead(execution *execution, object memory.Ref, name string) (memory.Value, bool, error) {
	nameRef, err := execution.context.NewString(name)
	if err != nil {
		return memory.Value{}, false, err
	}
	return execution.getProperty(memory.RefValue(object), memory.RefValue(nameRef))
}

func builtinBool(execution *execution, object memory.Ref, name string) (bool, error) {
	value, found, err := builtinRead(execution, object, name)
	if err != nil {
		return false, err
	}
	if !found {
		return false, nil
	}
	truthy, err := valueTruthy(execution.context, value)
	return truthy, err
}

func relativeIndex(execution *execution, value memory.Value, length, fallback uint32) (uint32, error) {
	if value.Kind() == memory.ValueUndefined {
		return fallback, nil
	}
	number, err := execution.toNumber(value)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(number) {
		return 0, nil
	}
	integer := int64(math.Trunc(number))
	if integer < 0 {
		integer += int64(length)
		if integer < 0 {
			return 0, nil
		}
	}
	if integer > int64(length) {
		return length, nil
	}
	return uint32(integer), nil
}
