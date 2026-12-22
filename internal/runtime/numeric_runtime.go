package runtime

import (
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

func (intrinsics *Intrinsics) installNumericBuiltins(context *TaskContext) error {
	numberConstructor, err := intrinsics.newBuiltinMethod(context, "Number", 1, nativeNumberConstructor)
	if err != nil {
		return err
	}
	intrinsics.NumberConstructor = numberConstructor
	bigIntConstructor, err := intrinsics.newBuiltinMethod(context, "BigInt", 1, nativeBigIntConstructor)
	if err != nil {
		return err
	}
	intrinsics.BigIntConstructor = bigIntConstructor
	if err := defineData(context, numberConstructor, "prototype", memory.RefValue(intrinsics.NumberPrototype), false, false, false); err != nil {
		return err
	}
	if err := defineData(context, intrinsics.NumberPrototype, "constructor", memory.RefValue(numberConstructor), true, false, true); err != nil {
		return err
	}
	if err := defineData(context, bigIntConstructor, "prototype", memory.RefValue(intrinsics.BigIntPrototype), false, false, false); err != nil {
		return err
	}
	if err := defineData(context, intrinsics.BigIntPrototype, "constructor", memory.RefValue(bigIntConstructor), true, false, true); err != nil {
		return err
	}
	bigIntTag, err := context.NewString("BigInt")
	if err != nil {
		return err
	}
	if err := context.DefineProperty(intrinsics.BigIntPrototype, intrinsics.SymbolToStringTag, memory.DataProperty(memory.RefValue(bigIntTag), false, false, true)); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, intrinsics.BigIntPrototype, []builtinMethod{
		{"toString", 0, nativeBigIntToString},
		{"toLocaleString", 0, nativeBigIntToLocaleString},
		{"valueOf", 0, nativeBigIntValueOf},
	}); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, bigIntConstructor, []builtinMethod{
		{"asIntN", 2, nativeBigIntAsIntN},
		{"asUintN", 2, nativeBigIntAsUintN},
	}); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, intrinsics.NumberPrototype, []builtinMethod{
		{"toString", 1, nativeNumberToString},
		{"toLocaleString", 0, nativeNumberToLocaleString},
		{"valueOf", 0, nativeNumberValueOf},
	}); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, numberConstructor, []builtinMethod{
		{"isFinite", 1, nativeNumberIsFinite},
		{"isNaN", 1, nativeNumberIsNaN},
		{"isInteger", 1, nativeNumberIsInteger},
		{"isSafeInteger", 1, nativeNumberIsSafeInteger},
		{"parseInt", 2, nativeGlobalParseInt},
		{"parseFloat", 1, nativeGlobalParseFloat},
	}); err != nil {
		return err
	}
	for _, constant := range []struct {
		name  string
		value float64
	}{
		{"EPSILON", math.Pow(2, -52)},
		{"MAX_SAFE_INTEGER", 1<<53 - 1},
		{"MAX_VALUE", math.MaxFloat64},
		{"MIN_SAFE_INTEGER", -(1<<53 - 1)},
		{"MIN_VALUE", math.SmallestNonzeroFloat64},
		{"NaN", math.NaN()},
		{"NEGATIVE_INFINITY", math.Inf(-1)},
		{"POSITIVE_INFINITY", math.Inf(1)},
	} {
		if err := defineData(context, numberConstructor, constant.name, memory.NumberValue(constant.value), false, false, false); err != nil {
			return err
		}
	}

	mathObject, err := context.NewHeapObject()
	if err != nil {
		return err
	}
	if err := context.SetPrototype(mathObject, memory.RefValue(intrinsics.ObjectPrototype)); err != nil {
		return err
	}
	intrinsics.MathObject = mathObject
	if err := installMethods(intrinsics, context, mathObject, []builtinMethod{
		{"clz32", 1, nativeMathCLZ32},
		{"floor", 1, nativeMathFloor},
		{"round", 1, nativeMathRound},
		{"ceil", 1, nativeMathCeil},
		{"abs", 1, nativeMathAbs},
		{"cbrt", 1, nativeMathCbrt},
		{"sqrt", 1, nativeMathSqrt},
		{"trunc", 1, nativeMathTrunc},
		{"sign", 1, nativeMathSign},
		{"log", 1, nativeMathLog},
		{"min", 2, nativeMathMin},
		{"max", 2, nativeMathMax},
		{"pow", 2, nativeMathPow},
		{"atan2", 2, nativeMathAtan2},
		{"cos", 1, nativeMathCos},
		{"sin", 1, nativeMathSin},
		{"hypot", 2, nativeMathHypot},
		{"random", 0, nativeMathRandom},
	}); err != nil {
		return err
	}
	if err := defineData(context, mathObject, "LN2", memory.NumberValue(math.Ln2), false, false, false); err != nil {
		return err
	}
	for _, constant := range []struct {
		name  string
		value float64
	}{
		{"E", math.E}, {"LN10", math.Ln10}, {"LOG2E", math.Log2E},
		{"LOG10E", math.Log10E}, {"PI", math.Pi}, {"SQRT1_2", math.Sqrt2 / 2}, {"SQRT2", math.Sqrt2},
	} {
		if err := defineData(context, mathObject, constant.name, memory.NumberValue(constant.value), false, false, false); err != nil {
			return err
		}
	}

	if err := installMethods(intrinsics, context, intrinsics.DateConstructor, []builtinMethod{
		{"now", 0, nativeDateNow},
		{"parse", 1, nativeDateParse},
		{"UTC", 7, nativeDateUTC},
	}); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, intrinsics.DatePrototype, []builtinMethod{
		{"getTime", 0, nativeDateGetTime},
		{"valueOf", 0, nativeDateGetTime},
		{"toISOString", 0, nativeDateToISOString},
		{"toJSON", 1, nativeDateToISOString},
		{"toLocaleString", 0, nativeDateToLocaleString},
		{"toLocaleDateString", 0, nativeDateToLocaleDateString},
		{"toLocaleTimeString", 0, nativeDateToLocaleTimeString},
		{"getHours", 0, nativeDateGetHours},
		{"getUTCMonth", 0, nativeDateGetUTCMonth},
		{"getUTCDate", 0, nativeDateGetUTCDate},
	}); err != nil {
		return err
	}
	isNaN, err := intrinsics.newBuiltinMethod(context, "isNaN", 1, nativeGlobalIsNaN)
	if err != nil {
		return err
	}
	intrinsics.IsNaN = isNaN
	for _, global := range []struct {
		name  string
		arity uint32
		id    uint64
	}{
		{"parseInt", 2, nativeGlobalParseInt},
		{"parseFloat", 1, nativeGlobalParseFloat},
		{"isFinite", 1, nativeGlobalIsFinite},
	} {
		callable, err := intrinsics.newBuiltinMethod(context, global.name, global.arity, global.id)
		if err != nil {
			return err
		}
		if err := intrinsics.defineGlobal(context, global.name, memory.RefValue(callable)); err != nil {
			return err
		}
	}
	return nil
}

func builtinBigIntConstructor(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if this.IsRef() {
		return memory.Value{}, ErrNotConstructor
	}
	value := argument(arguments, 0)
	if value.Kind() == memory.ValueUndefined || value.Kind() == memory.ValueNull {
		return memory.Value{}, fmt.Errorf("%w: BigInt requires an integer-compatible value", ErrOperandType)
	}
	primitive, err := execution.toPrimitive(value, hintNumber)
	if err != nil {
		return memory.Value{}, err
	}
	if primitive.IsRef() {
		kind, kindErr := execution.context.HeapKind(primitive.Ref())
		if kindErr != nil {
			return memory.Value{}, kindErr
		}
		switch kind {
		case memory.HeapBigInt:
			return primitive, nil
		case memory.HeapString:
			text, textErr := execution.context.DerefString(primitive.Ref())
			if textErr != nil {
				return memory.Value{}, textErr
			}
			text = strings.TrimSpace(text)
			if text == "" {
				text = "0"
			}
			base := 10
			unsigned := strings.TrimPrefix(strings.TrimPrefix(text, "+"), "-")
			if strings.HasPrefix(strings.ToLower(unsigned), "0x") || strings.HasPrefix(strings.ToLower(unsigned), "0o") || strings.HasPrefix(strings.ToLower(unsigned), "0b") {
				base = 0
			}
			integer, parseErr := execution.context.ParseBigInt(text, base)
			if parseErr != nil {
				return memory.Value{}, fmt.Errorf("%w: invalid BigInt string", ErrOperandType)
			}
			return memory.RefValue(integer), nil
		default:
			return memory.Value{}, fmt.Errorf("%w: value cannot be converted to BigInt", ErrOperandType)
		}
	}
	switch primitive.Kind() {
	case memory.ValueBool:
		text := "0"
		if primitive.Bool() {
			text = "1"
		}
		integer, parseErr := execution.context.ParseBigInt(text, 10)
		return memory.RefValue(integer), parseErr
	case memory.ValueNumber:
		number := primitive.Number()
		if math.IsNaN(number) || math.IsInf(number, 0) || number != math.Trunc(number) {
			return memory.Value{}, fmt.Errorf("%w: Number is not an integer", ErrOperandType)
		}
		integer, parseErr := execution.context.ParseBigInt(strconv.FormatFloat(number, 'f', -1, 64), 10)
		return memory.RefValue(integer), parseErr
	default:
		return memory.Value{}, fmt.Errorf("%w: value cannot be converted to BigInt", ErrOperandType)
	}
}

func builtinBigIntToString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	integer, ok, err := bigIntOperand(execution.context, this)
	if err != nil {
		return memory.Value{}, err
	}
	if !ok {
		return memory.Value{}, fmt.Errorf("%w: BigInt.prototype.toString requires a BigInt receiver", ErrOperandType)
	}
	radix := 10
	if len(arguments) > 0 && arguments[0].Kind() != memory.ValueUndefined {
		r, err := execution.toNumber(arguments[0])
		if err != nil {
			return memory.Value{}, err
		}
		if math.IsNaN(r) {
			r = 0
		} else if !math.IsInf(r, 0) {
			r = math.Trunc(r)
		}
		if r < 2 || r > 36 {
			return memory.Value{}, fmt.Errorf("%w: toString() radix must be between 2 and 36", memory.ErrInvalidIndex)
		}
		radix = int(r)
	}
	ref, err := execution.context.NewString(integer.Text(radix))
	return memory.RefValue(ref), err
}

func builtinBigIntValueOf(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	_, ok, err := bigIntOperand(execution.context, this)
	if err != nil {
		return memory.Value{}, err
	}
	if !ok {
		return memory.Value{}, fmt.Errorf("%w: BigInt.prototype.valueOf requires a BigInt receiver", ErrOperandType)
	}
	return this, nil
}

func builtinBigIntToLocaleString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	integer, ok, err := bigIntOperand(execution.context, this)
	if err != nil {
		return memory.Value{}, err
	}
	if !ok {
		return memory.Value{}, fmt.Errorf("%w: BigInt.prototype.toLocaleString requires a BigInt receiver", ErrOperandType)
	}
	ref, err := execution.context.NewString(integer.Text(10))
	return memory.RefValue(ref), err
}

func toIndexBits(execution *execution, value memory.Value) (uint64, error) {
	if value.Kind() == memory.ValueUndefined {
		return 0, nil
	}
	n, err := execution.toNumber(value)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(n) || n == 0 {
		return 0, nil
	}
	if math.IsInf(n, 0) {
		return 0, fmt.Errorf("%w: invalid bit width", memory.ErrInvalidIndex)
	}
	n = math.Trunc(n)
	if n < 0 || n > float64(1<<53-1) {
		return 0, fmt.Errorf("%w: invalid bit width", memory.ErrInvalidIndex)
	}
	return uint64(n), nil
}

func builtinBigIntAsUintN(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	bitsWidth, err := toIndexBits(execution, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	integer, ok, err := bigIntOperand(execution.context, argument(arguments, 1))
	if err != nil {
		return memory.Value{}, err
	}
	if !ok {
		return memory.Value{}, fmt.Errorf("%w: BigInt.asUintN requires a BigInt", ErrOperandType)
	}
	if bitsWidth == 0 {
		return newComputedBigInt(execution.context, new(big.Int))
	}
	if bitsWidth > maximumComputedBigIntBytes*8 {
		return memory.Value{}, fmt.Errorf("%w: BigInt bit width too large", memory.ErrInvalidIndex)
	}
	mod := new(big.Int).Lsh(big.NewInt(1), uint(bitsWidth))
	result := new(big.Int).Mod(integer, mod)
	return newComputedBigInt(execution.context, result)
}

func builtinBigIntAsIntN(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	bitsWidth, err := toIndexBits(execution, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	integer, ok, err := bigIntOperand(execution.context, argument(arguments, 1))
	if err != nil {
		return memory.Value{}, err
	}
	if !ok {
		return memory.Value{}, fmt.Errorf("%w: BigInt.asIntN requires a BigInt", ErrOperandType)
	}
	if bitsWidth == 0 {
		return newComputedBigInt(execution.context, new(big.Int))
	}
	if bitsWidth > maximumComputedBigIntBytes*8 {
		return memory.Value{}, fmt.Errorf("%w: BigInt bit width too large", memory.ErrInvalidIndex)
	}
	mod := new(big.Int).Lsh(big.NewInt(1), uint(bitsWidth))
	half := new(big.Int).Lsh(big.NewInt(1), uint(bitsWidth-1))
	result := new(big.Int).Mod(integer, mod)
	if result.Cmp(half) >= 0 {
		result.Sub(result, mod)
	}
	return newComputedBigInt(execution.context, result)
}

func builtinMathCLZ32(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(float64(bits.LeadingZeros32(toUint32(number)))), nil
}

func builtinMathFloor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(math.Floor(number)), nil
}

func builtinMathRound(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(math.Floor(number + 0.5)), nil
}

func builtinMathCeil(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(math.Ceil(number)), nil
}

func builtinMathAbs(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(math.Abs(number)), nil
}

func builtinMathUnary(operation func(float64) float64) nativeFunction {
	return func(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
		number, err := execution.toNumber(argument(arguments, 0))
		if err != nil {
			return memory.Value{}, err
		}
		return memory.NumberValue(operation(number)), nil
	}
}

func builtinMathSign(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	if math.IsNaN(number) || number == 0 {
		return memory.NumberValue(number), nil
	}
	if number < 0 {
		return memory.NumberValue(-1), nil
	}
	return memory.NumberValue(1), nil
}

func builtinMathPow(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	base, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	exponent, err := execution.toNumber(argument(arguments, 1))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(math.Pow(base, exponent)), nil
}

func builtinMathAtan2(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	y, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	x, err := execution.toNumber(argument(arguments, 1))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(math.Atan2(y, x)), nil
}

func builtinMathHypot(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	result := 0.0
	for _, argument := range arguments {
		number, err := execution.toNumber(argument)
		if err != nil {
			return memory.Value{}, err
		}
		result = math.Hypot(result, number)
	}
	return memory.NumberValue(result), nil
}

func builtinMathLog(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(math.Log(number)), nil
}

func builtinMathMin(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	result := math.Inf(1)
	for _, argument := range arguments {
		number, err := execution.toNumber(argument)
		if err != nil {
			return memory.Value{}, err
		}
		result = math.Min(result, number)
	}
	return memory.NumberValue(result), nil
}

func builtinMathMax(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	result := math.Inf(-1)
	for _, argument := range arguments {
		number, err := execution.toNumber(argument)
		if err != nil {
			return memory.Value{}, err
		}
		result = math.Max(result, number)
	}
	return memory.NumberValue(result), nil
}

func builtinMathRandom(_ *execution, _ memory.Ref, _ memory.Function, _ memory.Value, _ []memory.Value) (memory.Value, error) {
	return memory.NumberValue(rand.Float64()), nil
}

func builtinDateConstructor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	milliseconds := float64(time.Now().UnixMilli())
	if len(arguments) != 0 {
		primitive, err := execution.toPrimitive(arguments[0], hintDefault)
		if err != nil {
			return memory.Value{}, err
		}
		if primitive.IsRef() {
			kind, kindErr := execution.context.HeapKind(primitive.Ref())
			if kindErr != nil {
				return memory.Value{}, kindErr
			}
			if kind == memory.HeapString {
				text, textErr := execution.context.DerefString(primitive.Ref())
				if textErr != nil {
					return memory.Value{}, textErr
				}
				milliseconds = parseDateString(text)
			} else {
				milliseconds, err = execution.toNumber(primitive)
				if err != nil {
					return memory.Value{}, err
				}
			}
		} else {
			milliseconds, err = execution.toNumber(primitive)
			if err != nil {
				return memory.Value{}, err
			}
		}
	}
	date, err := execution.context.NewDate(milliseconds)
	return memory.RefValue(date), err
}

func builtinDateNow(_ *execution, _ memory.Ref, _ memory.Function, _ memory.Value, _ []memory.Value) (memory.Value, error) {
	return memory.NumberValue(float64(time.Now().UnixMilli())), nil
}

func builtinDateParse(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	if len(arguments) == 0 {
		return memory.NumberValue(math.NaN()), nil
	}
	text, err := execution.toString(arguments[0])
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(parseDateString(text)), nil
}

func builtinDateUTC(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	if len(arguments) == 0 {
		return memory.NumberValue(math.NaN()), nil
	}
	vals := [7]float64{0, 0, 1, 0, 0, 0, 0}
	limit := len(arguments)
	if limit > 7 {
		limit = 7
	}
	for i := 0; i < limit; i++ {
		n, err := execution.toNumber(arguments[i])
		if err != nil {
			return memory.Value{}, err
		}
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return memory.NumberValue(math.NaN()), nil
		}
		vals[i] = math.Trunc(n)
	}
	year := int(vals[0])
	if year >= 0 && year <= 99 {
		year += 1900
	}
	t := time.Date(
		year,
		time.Month(int(vals[1])+1),
		int(vals[2]),
		int(vals[3]),
		int(vals[4]),
		int(vals[5]),
		int(vals[6])*int(time.Millisecond),
		time.UTC,
	)
	ms := float64(t.UnixMilli())
	if math.Abs(ms) > 8.64e15 {
		return memory.NumberValue(math.NaN()), nil
	}
	return memory.NumberValue(ms), nil
}

func parseDateString(text string) float64 {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return math.NaN()
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04Z07:00",
		"2006-01-02T15:04",
		"2006-01-02",
		time.RFC1123Z,
		time.RFC1123,
	} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return float64(parsed.UnixMilli())
		}
	}
	return math.NaN()
}

func requireDate(execution *execution, this memory.Value) (memory.Date, error) {
	ref, err := requireKind(execution.context, this, memory.HeapDate, "Date receiver")
	if err != nil {
		return memory.Date{}, err
	}
	return execution.context.DerefDate(ref)
}

func builtinDateGetTime(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	date, err := requireDate(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(date.Milliseconds), nil
}

func builtinDateToISOString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	date, err := requireDate(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	if math.IsNaN(date.Milliseconds) || math.IsInf(date.Milliseconds, 0) {
		return memory.Value{}, fmt.Errorf("%w: invalid Date", memory.ErrInvalidIndex)
	}
	formatted := time.UnixMilli(int64(date.Milliseconds)).UTC().Format("2006-01-02T15:04:05.000Z")
	return newStringValue(execution.context, formatted)
}

func builtinDateToLocaleString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	return formatLocaleDate(execution, this, arguments, "1/2/2006, 3:04:05 PM")
}

func builtinDateToLocaleDateString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	return formatLocaleDate(execution, this, arguments, "1/2/2006")
}

func builtinDateToLocaleTimeString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	return formatLocaleDate(execution, this, arguments, "3:04 PM")
}

func formatLocaleDate(execution *execution, this memory.Value, arguments []memory.Value, layout string) (memory.Value, error) {
	date, err := requireDate(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	if math.IsNaN(date.Milliseconds) || math.IsInf(date.Milliseconds, 0) {
		return newStringValue(execution.context, "Invalid Date")
	}
	instant := time.UnixMilli(int64(date.Milliseconds))
	if len(arguments) > 1 && arguments[1].IsRef() {
		tzKey, keyErr := execution.context.NewString("timeZone")
		if keyErr != nil {
			return memory.Value{}, keyErr
		}
		tzVal, found, getErr := execution.getProperty(arguments[1], memory.RefValue(tzKey))
		if getErr != nil {
			return memory.Value{}, getErr
		}
		if found && tzVal.Kind() != memory.ValueUndefined {
			tzName, strErr := execution.toString(tzVal)
			if strErr != nil {
				return memory.Value{}, strErr
			}
			if strings.EqualFold(tzName, "UTC") {
				instant = instant.UTC()
			} else if loc, locErr := time.LoadLocation(tzName); locErr == nil {
				instant = instant.In(loc)
			}
		}
	}
	return newStringValue(execution.context, instant.Format(layout))
}

func builtinDateGetHours(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	date, err := requireDate(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(float64(time.UnixMilli(int64(date.Milliseconds)).Hour())), nil
}

func builtinDateGetUTCMonth(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	date, err := requireDate(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(float64(time.UnixMilli(int64(date.Milliseconds)).UTC().Month() - 1)), nil
}

func builtinDateGetUTCDate(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	date, err := requireDate(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(float64(time.UnixMilli(int64(date.Milliseconds)).UTC().Day())), nil
}

func builtinGlobalIsNaN(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.BoolValue(math.IsNaN(number)), nil
}

func builtinGlobalIsFinite(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, err := execution.toNumber(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	return memory.BoolValue(!math.IsNaN(number) && !math.IsInf(number, 0)), nil
}

func builtinNumberIsFinite(_ *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	value := argument(arguments, 0)
	return memory.BoolValue(value.Kind() == memory.ValueNumber && !math.IsNaN(value.Number()) && !math.IsInf(value.Number(), 0)), nil
}

func builtinNumberIsNaN(_ *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	value := argument(arguments, 0)
	return memory.BoolValue(value.Kind() == memory.ValueNumber && math.IsNaN(value.Number())), nil
}

func isNumberInteger(value memory.Value) (float64, bool) {
	if value.Kind() != memory.ValueNumber {
		return 0, false
	}
	number := value.Number()
	if math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number {
		return 0, false
	}
	return number, true
}

func builtinNumberIsInteger(_ *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	_, ok := isNumberInteger(argument(arguments, 0))
	return memory.BoolValue(ok), nil
}

func builtinNumberIsSafeInteger(_ *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	number, ok := isNumberInteger(argument(arguments, 0))
	return memory.BoolValue(ok && math.Abs(number) <= 1<<53-1), nil
}

func builtinGlobalParseInt(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	text, err := execution.toString(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	text = strings.TrimSpace(text)
	sign := 1.0
	if strings.HasPrefix(text, "+") || strings.HasPrefix(text, "-") {
		if text[0] == '-' {
			sign = -1
		}
		text = text[1:]
	}
	radix := 0
	if len(arguments) > 1 && arguments[1].Kind() != memory.ValueUndefined {
		number, numberErr := execution.toNumber(arguments[1])
		if numberErr != nil {
			return memory.Value{}, numberErr
		}
		radix = int(toUint32(number))
		if radix != 0 && (radix < 2 || radix > 36) {
			return memory.NumberValue(math.NaN()), nil
		}
	}
	if radix == 0 {
		radix = 10
		if strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0X") {
			radix = 16
			text = text[2:]
		}
	} else if radix == 16 && (strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0X")) {
		text = text[2:]
	}
	result := 0.0
	digits := 0
	for _, character := range text {
		digit := -1
		switch {
		case character >= '0' && character <= '9':
			digit = int(character - '0')
		case character >= 'a' && character <= 'z':
			digit = int(character-'a') + 10
		case character >= 'A' && character <= 'Z':
			digit = int(character-'A') + 10
		}
		if digit < 0 || digit >= radix {
			break
		}
		result = result*float64(radix) + float64(digit)
		digits++
	}
	if digits == 0 {
		return memory.NumberValue(math.NaN()), nil
	}
	return memory.NumberValue(sign * result), nil
}

func builtinGlobalParseFloat(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	text, err := execution.toString(argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	text = strings.TrimSpace(text)
	for end := len(text); end > 0; end-- {
		if number, parseErr := strconv.ParseFloat(text[:end], 64); parseErr == nil {
			return memory.NumberValue(number), nil
		}
	}
	return memory.NumberValue(math.NaN()), nil
}

func builtinNumberConstructor(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	if len(arguments) == 0 {
		return memory.NumberValue(0), nil
	}
	if arguments[0].IsRef() {
		kind, err := execution.context.HeapKind(arguments[0].Ref())
		if err != nil {
			return memory.Value{}, err
		}
		if kind == memory.HeapBigInt {
			value, err := execution.context.DerefBigInt(arguments[0].Ref())
			if err != nil {
				return memory.Value{}, err
			}
			integer := new(big.Int).SetBytes(value.Magnitude)
			if value.Negative {
				integer.Neg(integer)
			}
			number, _ := new(big.Float).SetInt(integer).Float64()
			return memory.NumberValue(number), nil
		}
	}
	number, err := execution.toNumber(arguments[0])
	return memory.NumberValue(number), err
}

func builtinNumberToString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if this.Kind() != memory.ValueNumber {
		return memory.Value{}, ErrOperandType
	}
	radix := 10
	if len(arguments) != 0 && arguments[0].Kind() != memory.ValueUndefined {
		number, err := execution.toNumber(arguments[0])
		if err != nil {
			return memory.Value{}, err
		}
		radix = int(number)
		if radix < 2 || radix > 36 || number != float64(radix) {
			return memory.Value{}, ErrOperandType
		}
	}
	text := numberString(this.Number())
	if radix != 10 {
		text = formatNumberRadix(this.Number(), radix)
	}
	return newStringValue(execution.context, text)
}

func builtinNumberToLocaleString(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	if this.Kind() != memory.ValueNumber {
		return memory.Value{}, ErrOperandType
	}
	number := this.Number()
	if number == 0 {
		number = 0
	}
	if math.IsNaN(number) {
		return newStringValue(execution.context, "NaN")
	}
	if math.IsInf(number, 1) {
		return newStringValue(execution.context, "∞")
	}
	if math.IsInf(number, -1) {
		return newStringValue(execution.context, "-∞")
	}
	minFrac, maxFrac := -1, -1
	if len(arguments) > 1 && arguments[1].IsRef() {
		var err error
		if minFrac, err = optionalIntProperty(execution, arguments[1], "minimumFractionDigits"); err != nil {
			return memory.Value{}, err
		}
		if maxFrac, err = optionalIntProperty(execution, arguments[1], "maximumFractionDigits"); err != nil {
			return memory.Value{}, err
		}
	}
	var raw string
	if maxFrac >= 0 {
		raw = strconv.FormatFloat(number, 'f', maxFrac, 64)
	} else if math.Abs(number) < 1e21 {
		raw = strconv.FormatFloat(number, 'f', -1, 64)
	} else {
		raw = numberString(number)
	}
	if maxFrac < 0 && strings.ContainsAny(raw, "eE") {
		return newStringValue(execution.context, raw)
	}
	sign := ""
	if strings.HasPrefix(raw, "-") {
		sign = "-"
		raw = raw[1:]
	}
	intPart, fracPart, hasFrac := strings.Cut(raw, ".")
	if maxFrac >= 0 && hasFrac {
		for len(fracPart) > 0 && fracPart[len(fracPart)-1] == '0' && (minFrac < 0 || len(fracPart) > minFrac) {
			fracPart = fracPart[:len(fracPart)-1]
		}
		hasFrac = len(fracPart) > 0
	}
	if minFrac > 0 {
		for len(fracPart) < minFrac {
			fracPart += "0"
		}
		hasFrac = len(fracPart) > 0
	}
	var grouped strings.Builder
	grouped.WriteString(sign)
	for i := 0; i < len(intPart); i++ {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteByte(intPart[i])
	}
	if hasFrac {
		grouped.WriteByte('.')
		grouped.WriteString(fracPart)
	}
	return newStringValue(execution.context, grouped.String())
}

func optionalIntProperty(execution *execution, object memory.Value, key string) (int, error) {
	name, err := execution.context.NewString(key)
	if err != nil {
		return -1, err
	}
	value, found, err := execution.getProperty(object, memory.RefValue(name))
	if err != nil {
		return -1, err
	}
	if !found || value.Kind() == memory.ValueUndefined {
		return -1, nil
	}
	number, err := execution.toNumber(value)
	if err != nil {
		return -1, err
	}
	if math.IsNaN(number) || number < 0 {
		return -1, nil
	}
	return int(math.Trunc(number)), nil
}

func builtinNumberValueOf(_ *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if this.Kind() != memory.ValueNumber {
		return memory.Value{}, ErrOperandType
	}
	return this, nil
}

func formatNumberRadix(number float64, radix int) string {
	if math.IsNaN(number) || math.IsInf(number, 0) || number == 0 {
		return numberString(number)
	}
	sign := ""
	if number < 0 {
		sign = "-"
		number = -number
	}
	integer, fraction := math.Modf(number)
	integerText := strconv.FormatUint(uint64(integer), radix)
	if fraction == 0 {
		return sign + integerText
	}
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	var fractional strings.Builder
	for fractional.Len() < 16 && fraction != 0 {
		fraction *= float64(radix)
		digit := int(fraction)
		fraction -= float64(digit)
		fractional.WriteByte(digits[digit])
	}
	return sign + integerText + "." + fractional.String()
}
