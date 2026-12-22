package runtime

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/JediWattson/gossamer/internal/runtime/memory"
	"golang.org/x/text/language"
)

const (
	intlNumberFormatConfigProperty      = "[[Intl.NumberFormatConfig]]"
	intlNumberFormatBoundFormatProperty = "[[Intl.NumberFormatBoundFormat]]"
	intlDateTimeConfigProperty          = "[[Intl.DateTimeFormatConfig]]"
	intlDateTimeBoundFormatProperty     = "[[Intl.DateTimeFormatBoundFormat]]"
)

type intlPart struct {
	Type  string
	Value string
}

func (intrinsics *Intrinsics) installIntlFormatBuiltins(context *TaskContext, intlObject memory.Ref) error {
	if err := intrinsics.installIntlNumberFormat(context, intlObject); err != nil {
		return err
	}
	return intrinsics.installIntlDateTimeFormat(context, intlObject)
}

func (intrinsics *Intrinsics) installIntlNumberFormat(context *TaskContext, intlObject memory.Ref) error {
	prototype, err := context.NewHeapObject()
	if err != nil {
		return err
	}
	if err := context.SetPrototype(prototype, memory.RefValue(intrinsics.ObjectPrototype)); err != nil {
		return err
	}
	name, err := context.NewString("NumberFormat")
	if err != nil {
		return err
	}
	ctor, err := context.Realm.store.AllocNativeConstructor(
		context.Owner, context.MemoryRegion, memory.RefValue(name), memory.NullValue(), 0, nativeIntlNumberFormatConstructor,
	)
	if err != nil {
		return err
	}
	if err := intrinsics.initializeFunctionWithPrototype(context, ctor, memory.RefValue(name), 0, prototype); err != nil {
		return err
	}
	if err := installAccessorGetter(intrinsics, context, prototype, "format", nativeIntlNumberFormatFormatGetter); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, prototype, []builtinMethod{
		{"formatToParts", 1, nativeIntlNumberFormatFormatToParts},
		{"resolvedOptions", 0, nativeIntlNumberFormatResolvedOptions},
	}); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, ctor, []builtinMethod{
		{"supportedLocalesOf", 1, nativeIntlNumberFormatSupportedLocalesOf},
	}); err != nil {
		return err
	}
	tagValue, err := newStringValue(context, "Intl.NumberFormat")
	if err != nil {
		return err
	}
	if err := context.DefineProperty(prototype, intrinsics.SymbolToStringTag, memory.DataProperty(tagValue, false, false, true)); err != nil {
		return err
	}
	return defineData(context, intlObject, "NumberFormat", memory.RefValue(ctor), true, false, true)
}

func (intrinsics *Intrinsics) installIntlDateTimeFormat(context *TaskContext, intlObject memory.Ref) error {
	prototype, err := context.NewHeapObject()
	if err != nil {
		return err
	}
	if err := context.SetPrototype(prototype, memory.RefValue(intrinsics.ObjectPrototype)); err != nil {
		return err
	}
	name, err := context.NewString("DateTimeFormat")
	if err != nil {
		return err
	}
	ctor, err := context.Realm.store.AllocNativeConstructor(
		context.Owner, context.MemoryRegion, memory.RefValue(name), memory.NullValue(), 0, nativeIntlDateTimeFormatConstructor,
	)
	if err != nil {
		return err
	}
	if err := intrinsics.initializeFunctionWithPrototype(context, ctor, memory.RefValue(name), 0, prototype); err != nil {
		return err
	}
	if err := installAccessorGetter(intrinsics, context, prototype, "format", nativeIntlDateTimeFormatFormatGetter); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, prototype, []builtinMethod{
		{"formatToParts", 1, nativeIntlDateTimeFormatFormatToParts},
		{"resolvedOptions", 0, nativeIntlDateTimeFormatResolvedOptions},
	}); err != nil {
		return err
	}
	if err := installMethods(intrinsics, context, ctor, []builtinMethod{
		{"supportedLocalesOf", 1, nativeIntlDateTimeFormatSupportedLocalesOf},
	}); err != nil {
		return err
	}
	tagValue, err := newStringValue(context, "Intl.DateTimeFormat")
	if err != nil {
		return err
	}
	if err := context.DefineProperty(prototype, intrinsics.SymbolToStringTag, memory.DataProperty(tagValue, false, false, true)); err != nil {
		return err
	}
	return defineData(context, intlObject, "DateTimeFormat", memory.RefValue(ctor), true, false, true)
}

func installAccessorGetter(intrinsics *Intrinsics, context *TaskContext, target memory.Ref, propName string, nativeID uint64) error {
	getterName, err := newStringValue(context, "get "+propName)
	if err != nil {
		return err
	}
	getter, err := context.Realm.store.AllocNativeFunction(
		context.Owner, context.MemoryRegion, getterName, memory.NullValue(), 0, nativeID,
	)
	if err != nil {
		return err
	}
	if err := intrinsics.initializeFunction(context, getter, getterName, 0, false); err != nil {
		return err
	}
	key, err := context.NewString(propName)
	if err != nil {
		return err
	}
	return context.DefineProperty(target, key, memory.AccessorProperty(memory.RefValue(getter), memory.UndefinedValue(), false, true))
}

func resolveIntlLocaleTag(execution *execution, value memory.Value, fallback string) (string, error) {
	if value.Kind() == memory.ValueUndefined {
		return fallback, nil
	}
	candidate := value
	if value.IsRef() {
		if array, err := execution.context.DerefArray(value.Ref()); err == nil {
			if array.Length == 0 {
				return fallback, nil
			}
			for i := uint32(0); i < array.Length; i++ {
				elem, present, err := execution.context.ArrayElement(value.Ref(), i)
				if err != nil {
					return "", err
				}
				if !present || elem.Kind() == memory.ValueUndefined {
					continue
				}
				tagText, err := execution.toString(elem)
				if err != nil {
					return "", err
				}
				tag, err := language.Parse(tagText)
				if err != nil {
					return "", fmt.Errorf("%w: invalid language tag %q", memory.ErrInvalidIndex, tagText)
				}
				return canonicalizeLocaleTag(tag), nil
			}
			return fallback, nil
		}
	}
	tagText, err := execution.toString(candidate)
	if err != nil {
		return "", err
	}
	tag, err := language.Parse(tagText)
	if err != nil {
		return "", fmt.Errorf("%w: invalid language tag %q", memory.ErrInvalidIndex, tagText)
	}
	return canonicalizeLocaleTag(tag), nil
}

func canonicalizeLocaleTag(tag language.Tag) string {
	s := tag.String()
	if s == "" || s == "und" {
		return "en-US"
	}
	return s
}

func builtinIntlSupportedLocalesOf(execution *execution, arguments []memory.Value) (memory.Value, error) {
	arg := argument(arguments, 0)
	result, err := execution.context.NewArray(0)
	if err != nil {
		return memory.Value{}, err
	}
	if arg.Kind() == memory.ValueUndefined {
		return memory.RefValue(result), nil
	}
	var tags []string
	if arg.IsRef() {
		if arr, err := execution.context.DerefArray(arg.Ref()); err == nil {
			for i := uint32(0); i < arr.Length; i++ {
				elem, present, err := execution.context.ArrayElement(arg.Ref(), i)
				if err != nil {
					return memory.Value{}, err
				}
				if !present {
					continue
				}
				text, err := execution.toString(elem)
				if err != nil {
					return memory.Value{}, err
				}
				tag, err := language.Parse(text)
				if err != nil {
					return memory.Value{}, fmt.Errorf("%w: invalid language tag %q", memory.ErrInvalidIndex, text)
				}
				tags = append(tags, canonicalizeLocaleTag(tag))
			}
		} else {
			text, err := execution.toString(arg)
			if err != nil {
				return memory.Value{}, err
			}
			tag, err := language.Parse(text)
			if err != nil {
				return memory.Value{}, fmt.Errorf("%w: invalid language tag %q", memory.ErrInvalidIndex, text)
			}
			tags = append(tags, canonicalizeLocaleTag(tag))
		}
	} else {
		text, err := execution.toString(arg)
		if err != nil {
			return memory.Value{}, err
		}
		tag, err := language.Parse(text)
		if err != nil {
			return memory.Value{}, fmt.Errorf("%w: invalid language tag %q", memory.ErrInvalidIndex, text)
		}
		tags = append(tags, canonicalizeLocaleTag(tag))
	}
	seen := make(map[string]struct{}, len(tags))
	idx := uint32(0)
	for _, t := range tags {
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		v, err := newStringValue(execution.context, t)
		if err != nil {
			return memory.Value{}, err
		}
		if err := execution.context.SetArrayElement(result, idx, v); err != nil {
			return memory.Value{}, err
		}
		idx++
	}
	return memory.RefValue(result), nil
}

func makePartsArray(context *TaskContext, parts []intlPart) (memory.Value, error) {
	arr, err := context.NewArray(uint32(len(parts)))
	if err != nil {
		return memory.Value{}, err
	}
	for i, part := range parts {
		obj, err := context.NewHeapObject()
		if err != nil {
			return memory.Value{}, err
		}
		if err := context.SetPrototype(obj, memory.RefValue(context.intrinsics.ObjectPrototype)); err != nil {
			return memory.Value{}, err
		}
		typeVal, err := newStringValue(context, part.Type)
		if err != nil {
			return memory.Value{}, err
		}
		valVal, err := newStringValue(context, part.Value)
		if err != nil {
			return memory.Value{}, err
		}
		if err := defineData(context, obj, "type", typeVal, true, true, true); err != nil {
			return memory.Value{}, err
		}
		if err := defineData(context, obj, "value", valVal, true, true, true); err != nil {
			return memory.Value{}, err
		}
		if err := context.SetArrayElement(arr, uint32(i), memory.RefValue(obj)); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(arr), nil
}

func joinIntlParts(parts []intlPart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Value)
	}
	return b.String()
}

func intlOptionString(execution *execution, options memory.Value, key string) (string, bool, error) {
	v, ok, err := execution.namedProperty(options, key)
	if err != nil || !ok || v.Kind() == memory.ValueUndefined {
		return "", false, err
	}
	s, err := execution.toString(v)
	return s, true, err
}

func intlOptionInt(execution *execution, options memory.Value, key string, minVal, maxVal int) (int, bool, error) {
	v, ok, err := execution.namedProperty(options, key)
	if err != nil || !ok || v.Kind() == memory.ValueUndefined {
		return 0, false, err
	}
	n, err := execution.toNumber(v)
	if err != nil {
		return 0, false, err
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false, fmt.Errorf("%w: %s out of range", memory.ErrInvalidIndex, key)
	}
	iv := int(math.Floor(n))
	if iv < minVal || iv > maxVal {
		return 0, false, fmt.Errorf("%w: %s %d out of range [%d, %d]", memory.ErrInvalidIndex, key, iv, minVal, maxVal)
	}
	return iv, true, nil
}

// ---------- Intl.NumberFormat ----------

type intlNumberFormatConfig struct {
	locale                string
	style                 string
	currency              string
	currencyDisplay       string
	unit                  string
	unitDisplay           string
	minimumIntegerDigits  int
	minimumFractionDigits int
	maximumFractionDigits int
	explicitMaxFrac       bool
	useGrouping           string // "auto", "always", "min2", "false"
	notation              string // "standard", "scientific", "engineering", "compact"
	compactDisplay        string // "short", "long"
	signDisplay           string // "auto", "never", "always", "exceptZero", "negative"
}

func (cfg intlNumberFormatConfig) serialize() string {
	return strings.Join([]string{
		cfg.locale,
		cfg.style,
		cfg.currency,
		cfg.currencyDisplay,
		cfg.unit,
		cfg.unitDisplay,
		strconv.Itoa(cfg.minimumIntegerDigits),
		strconv.Itoa(cfg.minimumFractionDigits),
		strconv.Itoa(cfg.maximumFractionDigits),
		strconv.FormatBool(cfg.explicitMaxFrac),
		cfg.useGrouping,
		cfg.notation,
		cfg.compactDisplay,
		cfg.signDisplay,
	}, "\x1f")
}

func parseNumberFormatConfig(raw string) (intlNumberFormatConfig, error) {
	fields := strings.Split(raw, "\x1f")
	if len(fields) != 14 {
		return intlNumberFormatConfig{}, fmt.Errorf("%w: Intl.NumberFormat receiver", ErrOperandType)
	}
	minInt, _ := strconv.Atoi(fields[6])
	minFrac, _ := strconv.Atoi(fields[7])
	maxFrac, _ := strconv.Atoi(fields[8])
	explicitMax, _ := strconv.ParseBool(fields[9])
	return intlNumberFormatConfig{
		locale:                fields[0],
		style:                 fields[1],
		currency:              fields[2],
		currencyDisplay:       fields[3],
		unit:                  fields[4],
		unitDisplay:           fields[5],
		minimumIntegerDigits:  minInt,
		minimumFractionDigits: minFrac,
		maximumFractionDigits: maxFrac,
		explicitMaxFrac:       explicitMax,
		useGrouping:           fields[10],
		notation:              fields[11],
		compactDisplay:        fields[12],
		signDisplay:           fields[13],
	}, nil
}

func builtinIntlNumberFormatConstructor(execution *execution, functionRef memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	protoValue, found, err := execution.namedProperty(memory.RefValue(functionRef), "prototype")
	if err != nil || !found || !protoValue.IsRef() {
		if err != nil {
			return memory.Value{}, err
		}
		return memory.Value{}, fmt.Errorf("runtime: Intl.NumberFormat prototype missing")
	}
	var targetRef memory.Ref
	if this.IsRef() && inheritsFromPrototype(execution.context, this.Ref(), protoValue.Ref()) {
		targetRef = this.Ref()
	} else {
		obj, err := execution.context.NewHeapObject()
		if err != nil {
			return memory.Value{}, err
		}
		if err := execution.context.SetPrototype(obj, protoValue); err != nil {
			return memory.Value{}, err
		}
		targetRef = obj
	}

	locale, err := resolveIntlLocaleTag(execution, argument(arguments, 0), "en-US")
	if err != nil {
		return memory.Value{}, err
	}
	cfg := intlNumberFormatConfig{
		locale:               locale,
		style:                "decimal",
		currencyDisplay:      "symbol",
		unitDisplay:          "short",
		minimumIntegerDigits: 1,
		useGrouping:          "auto",
		notation:             "standard",
		compactDisplay:       "short",
		signDisplay:          "auto",
	}

	hasMinFrac := false
	hasMaxFrac := false
	optionsArg := argument(arguments, 1)
	if optionsArg.Kind() != memory.ValueUndefined {
		options, err := requireObjectLike(execution.context, optionsArg, "Intl.NumberFormat options")
		if err != nil {
			return memory.Value{}, err
		}
		optRef := memory.RefValue(options)
		if v, ok, err := intlOptionString(execution, optRef, "style"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "decimal", "currency", "percent", "unit":
				cfg.style = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid Intl.NumberFormat style %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "currency"); err != nil {
			return memory.Value{}, err
		} else if ok {
			upper := strings.ToUpper(v)
			if !isValidISO4217(upper) {
				return memory.Value{}, fmt.Errorf("%w: invalid currency code %q", memory.ErrInvalidIndex, v)
			}
			cfg.currency = upper
		}
		if v, ok, err := intlOptionString(execution, optRef, "currencyDisplay"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "symbol", "narrowSymbol", "code", "name":
				cfg.currencyDisplay = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid currencyDisplay %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "unit"); err != nil {
			return memory.Value{}, err
		} else if ok {
			cfg.unit = v
		}
		if v, ok, err := intlOptionString(execution, optRef, "unitDisplay"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "short", "narrow", "long":
				cfg.unitDisplay = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid unitDisplay %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "notation"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "standard", "scientific", "engineering", "compact":
				cfg.notation = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid notation %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "compactDisplay"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "short", "long":
				cfg.compactDisplay = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid compactDisplay %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "signDisplay"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "auto", "never", "always", "exceptZero", "negative":
				cfg.signDisplay = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid signDisplay %q", memory.ErrInvalidIndex, v)
			}
		}
		if ugVal, ok, err := execution.namedProperty(optRef, "useGrouping"); err != nil {
			return memory.Value{}, err
		} else if ok && ugVal.Kind() != memory.ValueUndefined {
			switch ugVal.Kind() {
			case memory.ValueBool:
				if ugVal.Bool() {
					cfg.useGrouping = "always"
				} else {
					cfg.useGrouping = "false"
				}
			default:
				s, err := execution.toString(ugVal)
				if err != nil {
					return memory.Value{}, err
				}
				switch s {
				case "always", "auto", "min2", "false":
					cfg.useGrouping = s
				default:
					return memory.Value{}, fmt.Errorf("%w: invalid useGrouping %q", memory.ErrInvalidIndex, s)
				}
			}
		}
		if n, ok, err := intlOptionInt(execution, optRef, "minimumIntegerDigits", 1, 21); err != nil {
			return memory.Value{}, err
		} else if ok {
			cfg.minimumIntegerDigits = n
		}
		if n, ok, err := intlOptionInt(execution, optRef, "minimumFractionDigits", 0, 20); err != nil {
			return memory.Value{}, err
		} else if ok {
			cfg.minimumFractionDigits = n
			hasMinFrac = true
		}
		if n, ok, err := intlOptionInt(execution, optRef, "maximumFractionDigits", 0, 20); err != nil {
			return memory.Value{}, err
		} else if ok {
			cfg.maximumFractionDigits = n
			hasMaxFrac = true
			cfg.explicitMaxFrac = true
		}
	}

	if cfg.style == "currency" && cfg.currency == "" {
		return memory.Value{}, fmt.Errorf("%w: currency is required when style is currency", ErrOperandType)
	}
	if cfg.style == "unit" && cfg.unit == "" {
		return memory.Value{}, fmt.Errorf("%w: unit is required when style is unit", ErrOperandType)
	}

	defaultMinFrac := 0
	defaultMaxFrac := 3
	switch cfg.style {
	case "currency":
		digits := currencyMinorDigits(cfg.currency)
		defaultMinFrac = digits
		defaultMaxFrac = digits
	case "percent":
		defaultMinFrac = 0
		defaultMaxFrac = 0
	}
	if cfg.notation == "compact" && !hasMinFrac && !hasMaxFrac {
		defaultMinFrac = 0
		defaultMaxFrac = 1
	}
	if !hasMinFrac {
		cfg.minimumFractionDigits = defaultMinFrac
	}
	if !hasMaxFrac {
		cfg.maximumFractionDigits = defaultMaxFrac
		if cfg.maximumFractionDigits < cfg.minimumFractionDigits {
			cfg.maximumFractionDigits = cfg.minimumFractionDigits
		}
	}
	if cfg.minimumFractionDigits > cfg.maximumFractionDigits {
		return memory.Value{}, fmt.Errorf("%w: minimumFractionDigits (%d) exceeds maximumFractionDigits (%d)", memory.ErrInvalidIndex, cfg.minimumFractionDigits, cfg.maximumFractionDigits)
	}

	serialized, err := newStringValue(execution.context, cfg.serialize())
	if err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, targetRef, intlNumberFormatConfigProperty, serialized, false, false, false); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(targetRef), nil
}

func loadIntlNumberFormatConfig(execution *execution, value memory.Value) (intlNumberFormatConfig, error) {
	if !value.IsRef() {
		return intlNumberFormatConfig{}, fmt.Errorf("%w: Intl.NumberFormat receiver", ErrOperandType)
	}
	rawVal, found, err := execution.namedProperty(value, intlNumberFormatConfigProperty)
	if err != nil {
		return intlNumberFormatConfig{}, err
	}
	if !found {
		return intlNumberFormatConfig{}, fmt.Errorf("%w: Intl.NumberFormat receiver", ErrOperandType)
	}
	raw, err := execution.toString(rawVal)
	if err != nil {
		return intlNumberFormatConfig{}, err
	}
	return parseNumberFormatConfig(raw)
}

func builtinIntlNumberFormatFormatGetter(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := loadIntlNumberFormatConfig(execution, this); err != nil {
		return memory.Value{}, err
	}
	if cached, found, err := execution.namedProperty(this, intlNumberFormatBoundFormatProperty); err != nil {
		return memory.Value{}, err
	} else if found && cached.IsRef() {
		return cached, nil
	}
	name, err := newStringValue(execution.context, "format")
	if err != nil {
		return memory.Value{}, err
	}
	bound, err := execution.context.NewBoundNativeFunction(name, memory.NullValue(), 1, nativeIntlNumberFormatFormat, this)
	if err != nil {
		return memory.Value{}, err
	}
	boundVal := memory.RefValue(bound)
	if err := defineData(execution.context, this.Ref(), intlNumberFormatBoundFormatProperty, boundVal, false, false, false); err != nil {
		return memory.Value{}, err
	}
	return boundVal, nil
}

func numberFormatInputFloat(execution *execution, value memory.Value) (float64, error) {
	if value.IsRef() {
		if kind, err := execution.context.HeapKind(value.Ref()); err == nil && kind == memory.HeapBigInt {
			bi, err := execution.context.DerefBigInt(value.Ref())
			if err != nil {
				return 0, err
			}
			integer := new(big.Int).SetBytes(bi.Magnitude)
			if bi.Negative {
				integer.Neg(integer)
			}
			f, _ := new(big.Float).SetInt(integer).Float64()
			return f, nil
		}
	}
	return execution.toNumber(value)
}

func builtinIntlNumberFormatFormat(execution *execution, _ memory.Ref, function memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	receiver := this
	if len(function.Captures) > 0 && function.Captures[0].IsRef() {
		receiver = function.Captures[0]
	}
	cfg, err := loadIntlNumberFormatConfig(execution, receiver)
	if err != nil {
		return memory.Value{}, err
	}
	num, err := numberFormatInputFloat(execution, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	parts := formatNumberParts(cfg, num)
	return newStringValue(execution.context, joinIntlParts(parts))
}

func builtinIntlNumberFormatFormatToParts(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	cfg, err := loadIntlNumberFormatConfig(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	num, err := numberFormatInputFloat(execution, argument(arguments, 0))
	if err != nil {
		return memory.Value{}, err
	}
	parts := formatNumberParts(cfg, num)
	return makePartsArray(execution.context, parts)
}

func builtinIntlNumberFormatResolvedOptions(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	cfg, err := loadIntlNumberFormatConfig(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	obj, err := execution.context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	if err := execution.context.SetPrototype(obj, memory.RefValue(execution.context.intrinsics.ObjectPrototype)); err != nil {
		return memory.Value{}, err
	}
	setStr := func(k, v string) error {
		sv, err := newStringValue(execution.context, v)
		if err != nil {
			return err
		}
		return defineData(execution.context, obj, k, sv, true, true, true)
	}
	if err := setStr("locale", cfg.locale); err != nil {
		return memory.Value{}, err
	}
	if err := setStr("numberingSystem", "latn"); err != nil {
		return memory.Value{}, err
	}
	if err := setStr("style", cfg.style); err != nil {
		return memory.Value{}, err
	}
	if cfg.style == "currency" {
		if err := setStr("currency", cfg.currency); err != nil {
			return memory.Value{}, err
		}
		if err := setStr("currencyDisplay", cfg.currencyDisplay); err != nil {
			return memory.Value{}, err
		}
	}
	if cfg.style == "unit" {
		if err := setStr("unit", cfg.unit); err != nil {
			return memory.Value{}, err
		}
		if err := setStr("unitDisplay", cfg.unitDisplay); err != nil {
			return memory.Value{}, err
		}
	}
	if err := defineData(execution.context, obj, "minimumIntegerDigits", memory.NumberValue(float64(cfg.minimumIntegerDigits)), true, true, true); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, obj, "minimumFractionDigits", memory.NumberValue(float64(cfg.minimumFractionDigits)), true, true, true); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, obj, "maximumFractionDigits", memory.NumberValue(float64(cfg.maximumFractionDigits)), true, true, true); err != nil {
		return memory.Value{}, err
	}
	if cfg.useGrouping == "false" {
		if err := defineData(execution.context, obj, "useGrouping", memory.BoolValue(false), true, true, true); err != nil {
			return memory.Value{}, err
		}
	} else {
		if err := setStr("useGrouping", cfg.useGrouping); err != nil {
			return memory.Value{}, err
		}
	}
	if err := setStr("notation", cfg.notation); err != nil {
		return memory.Value{}, err
	}
	if cfg.notation == "compact" {
		if err := setStr("compactDisplay", cfg.compactDisplay); err != nil {
			return memory.Value{}, err
		}
	}
	if err := setStr("signDisplay", cfg.signDisplay); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(obj), nil
}

func builtinIntlNumberFormatSupportedLocalesOf(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	return builtinIntlSupportedLocalesOf(execution, arguments)
}

type numberLocaleSymbols struct {
	group          string
	decimal        string
	currencySuffix bool
	percentSpace   bool
}

func numberSymbolsForLocale(locale string) numberLocaleSymbols {
	lower := strings.ToLower(locale)
	parts := strings.Split(lower, "-")
	lang := parts[0]
	region := ""
	if len(parts) > 1 {
		region = parts[len(parts)-1]
	}
	if region == "ch" && (lang == "de" || lang == "fr" || lang == "it") {
		return numberLocaleSymbols{group: "\u2019", decimal: ".", currencySuffix: false}
	}
	switch lang {
	case "de":
		return numberLocaleSymbols{group: ".", decimal: ",", currencySuffix: true, percentSpace: true}
	case "fr":
		return numberLocaleSymbols{group: "\u202f", decimal: ",", currencySuffix: true, percentSpace: true}
	case "es":
		if region == "mx" || region == "us" {
			return numberLocaleSymbols{group: ",", decimal: ".", currencySuffix: false}
		}
		return numberLocaleSymbols{group: ".", decimal: ",", currencySuffix: true, percentSpace: true}
	case "it":
		return numberLocaleSymbols{group: ".", decimal: ",", currencySuffix: true}
	case "nl":
		return numberLocaleSymbols{group: ".", decimal: ",", currencySuffix: false}
	case "pt":
		if region == "br" {
			return numberLocaleSymbols{group: ".", decimal: ",", currencySuffix: false}
		}
		return numberLocaleSymbols{group: "\u00a0", decimal: ",", currencySuffix: true}
	case "sv", "fi", "nb", "nn", "no", "pl", "ru", "uk", "cs", "sk", "hu":
		return numberLocaleSymbols{group: "\u00a0", decimal: ",", currencySuffix: true, percentSpace: true}
	case "da", "tr", "el", "vi", "id", "ro":
		return numberLocaleSymbols{group: ".", decimal: ",", currencySuffix: true}
	default:
		return numberLocaleSymbols{group: ",", decimal: ".", currencySuffix: false}
	}
}

func isValidISO4217(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

func currencyMinorDigits(code string) int {
	switch code {
	case "JPY", "KRW", "VND", "CLP", "ISK", "HUF", "TWD", "UGX":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	default:
		return 2
	}
}

func currencyDisplayString(code, display string) string {
	switch display {
	case "code":
		return code
	case "name":
		switch code {
		case "USD":
			return "US dollars"
		case "EUR":
			return "euros"
		case "GBP":
			return "British pounds"
		case "JPY":
			return "Japanese yen"
		case "CAD":
			return "Canadian dollars"
		case "AUD":
			return "Australian dollars"
		case "CHF":
			return "Swiss francs"
		case "CNY":
			return "Chinese yuan"
		case "INR":
			return "Indian rupees"
		default:
			return code
		}
	case "narrowSymbol":
		switch code {
		case "USD", "CAD", "AUD", "NZD", "MXN", "SGD", "HKD":
			return "$"
		case "EUR":
			return "€"
		case "GBP":
			return "£"
		case "JPY", "CNY":
			return "¥"
		case "INR":
			return "₹"
		case "KRW":
			return "₩"
		case "BRL":
			return "R$"
		default:
			return code
		}
	default: // "symbol"
		switch code {
		case "USD":
			return "$"
		case "EUR":
			return "€"
		case "GBP":
			return "£"
		case "JPY":
			return "¥"
		case "CAD":
			return "CA$"
		case "AUD":
			return "A$"
		case "CHF":
			return "CHF"
		case "CNY":
			return "CN¥"
		case "INR":
			return "₹"
		case "KRW":
			return "₩"
		case "BRL":
			return "R$"
		case "MXN":
			return "MX$"
		case "SEK", "NOK", "DKK":
			return "kr"
		case "PLN":
			return "zł"
		case "RUB":
			return "₽"
		case "TRY":
			return "₺"
		default:
			return code
		}
	}
}

func unitDisplayString(unit, display string, plural bool) string {
	type unitForms struct{ short, narrow, singular, plural string }
	table := map[string]unitForms{
		"meter":              {"m", "m", "meter", "meters"},
		"kilometer":          {"km", "km", "kilometer", "kilometers"},
		"centimeter":         {"cm", "cm", "centimeter", "centimeters"},
		"millimeter":         {"mm", "mm", "millimeter", "millimeters"},
		"mile":               {"mi", "mi", "mile", "miles"},
		"foot":               {"ft", "ft", "foot", "feet"},
		"inch":               {"in", "in", "inch", "inches"},
		"kilogram":           {"kg", "kg", "kilogram", "kilograms"},
		"gram":               {"g", "g", "gram", "grams"},
		"pound":              {"lb", "lb", "pound", "pounds"},
		"ounce":              {"oz", "oz", "ounce", "ounces"},
		"liter":              {"L", "L", "liter", "liters"},
		"milliliter":         {"mL", "mL", "milliliter", "milliliters"},
		"second":             {"sec", "s", "second", "seconds"},
		"millisecond":        {"ms", "ms", "millisecond", "milliseconds"},
		"minute":             {"min", "m", "minute", "minutes"},
		"hour":               {"hr", "h", "hour", "hours"},
		"day":                {"day", "d", "day", "days"},
		"week":               {"wk", "w", "week", "weeks"},
		"month":              {"mth", "m", "month", "months"},
		"year":               {"yr", "y", "year", "years"},
		"byte":               {"byte", "B", "byte", "bytes"},
		"kilobyte":           {"kB", "kB", "kilobyte", "kilobytes"},
		"megabyte":           {"MB", "MB", "megabyte", "megabytes"},
		"gigabyte":           {"GB", "GB", "gigabyte", "gigabytes"},
		"terabyte":           {"TB", "TB", "terabyte", "terabytes"},
		"percent":            {"%", "%", "percent", "percent"},
		"celsius":            {"°C", "°C", "degree Celsius", "degrees Celsius"},
		"fahrenheit":         {"°F", "°F", "degree Fahrenheit", "degrees Fahrenheit"},
		"degree":             {"deg", "°", "degree", "degrees"},
		"kilometer-per-hour": {"km/h", "km/h", "kilometer per hour", "kilometers per hour"},
		"mile-per-hour":      {"mph", "mph", "mile per hour", "miles per hour"},
	}
	forms, ok := table[unit]
	if !ok {
		return unit
	}
	switch display {
	case "narrow":
		return forms.narrow
	case "long":
		if plural {
			return forms.plural
		}
		return forms.singular
	default:
		if unit == "day" && plural {
			return "days"
		}
		return forms.short
	}
}

func formatNumberParts(cfg intlNumberFormatConfig, value float64) []intlPart {
	if math.IsNaN(value) {
		return []intlPart{{Type: "nan", Value: "NaN"}}
	}
	syms := numberSymbolsForLocale(cfg.locale)
	isNeg := math.Signbit(value)
	isZero := value == 0
	absVal := math.Abs(value)

	if cfg.style == "percent" && !math.IsInf(absVal, 0) {
		absVal *= 100
	}

	var signParts []intlPart
	switch cfg.signDisplay {
	case "never":
	case "always":
		if isNeg {
			signParts = append(signParts, intlPart{Type: "minusSign", Value: "-"})
		} else {
			signParts = append(signParts, intlPart{Type: "plusSign", Value: "+"})
		}
	case "exceptZero":
		if !isZero {
			if isNeg {
				signParts = append(signParts, intlPart{Type: "minusSign", Value: "-"})
			} else {
				signParts = append(signParts, intlPart{Type: "plusSign", Value: "+"})
			}
		}
	case "negative":
		if isNeg && !isZero {
			signParts = append(signParts, intlPart{Type: "minusSign", Value: "-"})
		}
	default: // "auto"
		if isNeg {
			signParts = append(signParts, intlPart{Type: "minusSign", Value: "-"})
		}
	}

	var numParts []intlPart
	if math.IsInf(absVal, 0) {
		numParts = append(numParts, intlPart{Type: "infinity", Value: "∞"})
	} else {
		compactSuffix := ""
		exponent := 0
		hasExponent := false
		scaled := absVal
		minFrac := cfg.minimumFractionDigits
		maxFrac := cfg.maximumFractionDigits

		switch cfg.notation {
		case "compact":
			scale, suffix := compactScale(absVal, cfg.compactDisplay)
			if scale > 1 {
				scaled = absVal / scale
				compactSuffix = suffix
			}
		case "scientific", "engineering":
			if absVal != 0 {
				exp := int(math.Floor(math.Log10(absVal)))
				if cfg.notation == "engineering" {
					rem := exp % 3
					if rem < 0 {
						rem += 3
					}
					exp -= rem
				}
				exponent = exp
				scaled = absVal / math.Pow10(exp)
			}
			hasExponent = true
		}

		formatted := formatHalfExpand(scaled, maxFrac)
		intPart := formatted
		fracPart := ""
		if dot := strings.IndexByte(formatted, '.'); dot >= 0 {
			intPart = formatted[:dot]
			fracPart = formatted[dot+1:]
		}
		for len(fracPart) > minFrac && len(fracPart) > 0 && fracPart[len(fracPart)-1] == '0' {
			fracPart = fracPart[:len(fracPart)-1]
		}
		if len(intPart) < cfg.minimumIntegerDigits {
			intPart = strings.Repeat("0", cfg.minimumIntegerDigits-len(intPart)) + intPart
		}

		useGroup := false
		switch cfg.useGrouping {
		case "false":
			useGroup = false
		case "min2":
			useGroup = len(intPart) >= 5
		default:
			useGroup = len(intPart) >= 4
		}
		if cfg.notation == "scientific" || cfg.notation == "engineering" || (cfg.notation == "compact" && compactSuffix != "") {
			useGroup = false
		}

		if useGroup {
			firstGroup := len(intPart) % 3
			if firstGroup == 0 {
				firstGroup = 3
			}
			numParts = append(numParts, intlPart{Type: "integer", Value: intPart[:firstGroup]})
			for i := firstGroup; i < len(intPart); i += 3 {
				numParts = append(numParts, intlPart{Type: "group", Value: syms.group})
				numParts = append(numParts, intlPart{Type: "integer", Value: intPart[i : i+3]})
			}
		} else {
			numParts = append(numParts, intlPart{Type: "integer", Value: intPart})
		}
		if len(fracPart) > 0 {
			numParts = append(numParts, intlPart{Type: "decimal", Value: syms.decimal})
			numParts = append(numParts, intlPart{Type: "fraction", Value: fracPart})
		}
		if compactSuffix != "" {
			if cfg.compactDisplay == "long" {
				numParts = append(numParts, intlPart{Type: "literal", Value: " "})
			}
			numParts = append(numParts, intlPart{Type: "compact", Value: compactSuffix})
		}
		if hasExponent {
			numParts = append(numParts, intlPart{Type: "exponentSeparator", Value: "E"})
			if exponent < 0 {
				numParts = append(numParts, intlPart{Type: "exponentMinusSign", Value: "-"})
				exponent = -exponent
			}
			numParts = append(numParts, intlPart{Type: "exponentInteger", Value: strconv.Itoa(exponent)})
		}
	}

	var out []intlPart
	switch cfg.style {
	case "currency":
		currText := currencyDisplayString(cfg.currency, cfg.currencyDisplay)
		if cfg.currencyDisplay == "name" {
			out = append(out, signParts...)
			out = append(out, numParts...)
			out = append(out, intlPart{Type: "literal", Value: " "})
			out = append(out, intlPart{Type: "currency", Value: currText})
		} else if syms.currencySuffix {
			out = append(out, signParts...)
			out = append(out, numParts...)
			out = append(out, intlPart{Type: "literal", Value: "\u00a0"})
			out = append(out, intlPart{Type: "currency", Value: currText})
		} else {
			out = append(out, signParts...)
			out = append(out, intlPart{Type: "currency", Value: currText})
			if cfg.currencyDisplay == "code" || currText == cfg.currency {
				out = append(out, intlPart{Type: "literal", Value: "\u00a0"})
			}
			out = append(out, numParts...)
		}
	case "percent":
		out = append(out, signParts...)
		out = append(out, numParts...)
		if syms.percentSpace {
			out = append(out, intlPart{Type: "literal", Value: "\u00a0"})
		}
		out = append(out, intlPart{Type: "percentSign", Value: "%"})
	case "unit":
		unitText := unitDisplayString(cfg.unit, cfg.unitDisplay, absVal != 1)
		out = append(out, signParts...)
		out = append(out, numParts...)
		if cfg.unitDisplay != "narrow" && unitText != "%" && unitText != "°" {
			out = append(out, intlPart{Type: "literal", Value: " "})
		}
		out = append(out, intlPart{Type: "unit", Value: unitText})
	default:
		out = append(out, signParts...)
		out = append(out, numParts...)
	}
	return out
}

func formatHalfExpand(absVal float64, maxFrac int) string {
	raw := strconv.FormatFloat(absVal, 'f', -1, 64)
	intPart := raw
	fracPart := ""
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		intPart = raw[:dot]
		fracPart = raw[dot+1:]
	}
	if maxFrac < 0 {
		maxFrac = 0
	}
	if len(fracPart) <= maxFrac {
		if maxFrac == 0 {
			return intPart
		}
		return intPart + "." + fracPart + strings.Repeat("0", maxFrac-len(fracPart))
	}
	roundUp := fracPart[maxFrac] >= '5'
	digits := []byte(intPart + fracPart[:maxFrac])
	if roundUp {
		carry := byte(1)
		for i := len(digits) - 1; i >= 0 && carry > 0; i-- {
			d := (digits[i] - '0') + carry
			if d >= 10 {
				digits[i] = '0'
				carry = 1
			} else {
				digits[i] = '0' + d
				carry = 0
			}
		}
		if carry > 0 {
			digits = append([]byte{'1'}, digits...)
		}
	}
	if maxFrac == 0 {
		return string(digits)
	}
	split := len(digits) - maxFrac
	return string(digits[:split]) + "." + string(digits[split:])
}

func compactScale(absVal float64, display string) (float64, string) {
	if absVal >= 1e12 {
		if display == "long" {
			return 1e12, "trillion"
		}
		return 1e12, "T"
	}
	if absVal >= 1e9 {
		if display == "long" {
			return 1e9, "billion"
		}
		return 1e9, "B"
	}
	if absVal >= 1e6 {
		if display == "long" {
			return 1e6, "million"
		}
		return 1e6, "M"
	}
	if absVal >= 1e3 {
		if display == "long" {
			return 1e3, "thousand"
		}
		return 1e3, "K"
	}
	return 1, ""
}

// ---------- Intl.DateTimeFormat ----------

type intlDateTimeConfig struct {
	locale                 string
	timeZone               string
	dateStyle              string
	timeStyle              string
	weekday                string
	era                    string
	year                   string
	month                  string
	day                    string
	hour                   string
	minute                 string
	second                 string
	fractionalSecondDigits int
	timeZoneName           string
	hourCycle              string // "", "h11", "h12", "h23", "h24"
	hasHour12              bool
	hour12                 bool
}

func (cfg intlDateTimeConfig) serialize() string {
	return strings.Join([]string{
		cfg.locale,
		cfg.timeZone,
		cfg.dateStyle,
		cfg.timeStyle,
		cfg.weekday,
		cfg.era,
		cfg.year,
		cfg.month,
		cfg.day,
		cfg.hour,
		cfg.minute,
		cfg.second,
		strconv.Itoa(cfg.fractionalSecondDigits),
		cfg.timeZoneName,
		cfg.hourCycle,
		strconv.FormatBool(cfg.hasHour12),
		strconv.FormatBool(cfg.hour12),
	}, "\x1f")
}

func parseDateTimeConfig(raw string) (intlDateTimeConfig, error) {
	fields := strings.Split(raw, "\x1f")
	if len(fields) != 17 {
		return intlDateTimeConfig{}, fmt.Errorf("%w: Intl.DateTimeFormat receiver", ErrOperandType)
	}
	fracDigits, _ := strconv.Atoi(fields[12])
	hasH12, _ := strconv.ParseBool(fields[15])
	h12, _ := strconv.ParseBool(fields[16])
	return intlDateTimeConfig{
		locale:                 fields[0],
		timeZone:               fields[1],
		dateStyle:              fields[2],
		timeStyle:              fields[3],
		weekday:                fields[4],
		era:                    fields[5],
		year:                   fields[6],
		month:                  fields[7],
		day:                    fields[8],
		hour:                   fields[9],
		minute:                 fields[10],
		second:                 fields[11],
		fractionalSecondDigits: fracDigits,
		timeZoneName:           fields[13],
		hourCycle:              fields[14],
		hasHour12:              hasH12,
		hour12:                 h12,
	}, nil
}

func resolveTimeZone(name string) (*time.Location, string, error) {
	if name == "" {
		loc := time.Local
		if loc == nil {
			return time.UTC, "UTC", nil
		}
		tzName := loc.String()
		if tzName == "" || tzName == "Local" {
			return loc, "UTC", nil
		}
		return loc, tzName, nil
	}
	if strings.EqualFold(name, "UTC") || strings.EqualFold(name, "Etc/UTC") || strings.EqualFold(name, "Etc/GMT") || strings.EqualFold(name, "GMT") {
		return time.UTC, "UTC", nil
	}
	if loc, canonical, ok := parseOffsetTimeZone(name); ok {
		return loc, canonical, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, "", fmt.Errorf("%w: invalid time zone %q", memory.ErrInvalidIndex, name)
	}
	return loc, loc.String(), nil
}

func parseOffsetTimeZone(name string) (*time.Location, string, bool) {
	if len(name) != 6 || (name[0] != '+' && name[0] != '-') || name[3] != ':' {
		return nil, "", false
	}
	hours, err1 := strconv.Atoi(name[1:3])
	mins, err2 := strconv.Atoi(name[4:6])
	if err1 != nil || err2 != nil || hours > 23 || mins > 59 {
		return nil, "", false
	}
	offset := (hours*60 + mins) * 60
	if name[0] == '-' {
		offset = -offset
	}
	return time.FixedZone(name, offset), name, true
}

func builtinIntlDateTimeFormatConstructor(execution *execution, functionRef memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	protoValue, found, err := execution.namedProperty(memory.RefValue(functionRef), "prototype")
	if err != nil || !found || !protoValue.IsRef() {
		if err != nil {
			return memory.Value{}, err
		}
		return memory.Value{}, fmt.Errorf("runtime: Intl.DateTimeFormat prototype missing")
	}
	var targetRef memory.Ref
	if this.IsRef() && inheritsFromPrototype(execution.context, this.Ref(), protoValue.Ref()) {
		targetRef = this.Ref()
	} else {
		obj, err := execution.context.NewHeapObject()
		if err != nil {
			return memory.Value{}, err
		}
		if err := execution.context.SetPrototype(obj, protoValue); err != nil {
			return memory.Value{}, err
		}
		targetRef = obj
	}

	locale, err := resolveIntlLocaleTag(execution, argument(arguments, 0), "en-US")
	if err != nil {
		return memory.Value{}, err
	}
	cfg := intlDateTimeConfig{locale: locale}
	requestedTZ := ""
	hasComponent := false

	optionsArg := argument(arguments, 1)
	if optionsArg.Kind() != memory.ValueUndefined {
		options, err := requireObjectLike(execution.context, optionsArg, "Intl.DateTimeFormat options")
		if err != nil {
			return memory.Value{}, err
		}
		optRef := memory.RefValue(options)
		if v, ok, err := intlOptionString(execution, optRef, "timeZone"); err != nil {
			return memory.Value{}, err
		} else if ok {
			requestedTZ = v
		}
		if v, ok, err := intlOptionString(execution, optRef, "dateStyle"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "full", "long", "medium", "short":
				cfg.dateStyle = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid dateStyle %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "timeStyle"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "full", "long", "medium", "short":
				cfg.timeStyle = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid timeStyle %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "weekday"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "narrow", "short", "long":
				cfg.weekday = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid weekday %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "era"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "narrow", "short", "long":
				cfg.era = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid era %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "year"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "numeric", "2-digit":
				cfg.year = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid year %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "month"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "numeric", "2-digit", "narrow", "short", "long":
				cfg.month = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid month %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "day"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "numeric", "2-digit":
				cfg.day = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid day %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "hour"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "numeric", "2-digit":
				cfg.hour = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid hour %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "minute"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "numeric", "2-digit":
				cfg.minute = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid minute %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "second"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "numeric", "2-digit":
				cfg.second = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid second %q", memory.ErrInvalidIndex, v)
			}
		}
		if n, ok, err := intlOptionInt(execution, optRef, "fractionalSecondDigits", 1, 3); err != nil {
			return memory.Value{}, err
		} else if ok {
			cfg.fractionalSecondDigits = n
			hasComponent = true
		}
		if v, ok, err := intlOptionString(execution, optRef, "timeZoneName"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "short", "long", "shortOffset", "longOffset", "shortGeneric", "longGeneric":
				cfg.timeZoneName = v
				hasComponent = true
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid timeZoneName %q", memory.ErrInvalidIndex, v)
			}
		}
		if v, ok, err := intlOptionString(execution, optRef, "hourCycle"); err != nil {
			return memory.Value{}, err
		} else if ok {
			switch v {
			case "h11", "h12", "h23", "h24":
				cfg.hourCycle = v
			default:
				return memory.Value{}, fmt.Errorf("%w: invalid hourCycle %q", memory.ErrInvalidIndex, v)
			}
		}
		if h12Val, ok, err := execution.namedProperty(optRef, "hour12"); err != nil {
			return memory.Value{}, err
		} else if ok && h12Val.Kind() != memory.ValueUndefined {
			h12, err := valueTruthy(execution.context, h12Val)
			if err != nil {
				return memory.Value{}, err
			}
			cfg.hasHour12 = true
			cfg.hour12 = h12
		}
	}

	if (cfg.dateStyle != "" || cfg.timeStyle != "") && hasComponent {
		return memory.Value{}, fmt.Errorf("%w: cannot combine dateStyle/timeStyle with component options", ErrOperandType)
	}

	_, canonicalTZ, err := resolveTimeZone(requestedTZ)
	if err != nil {
		return memory.Value{}, err
	}
	cfg.timeZone = canonicalTZ

	if !hasComponent && cfg.dateStyle == "" && cfg.timeStyle == "" {
		cfg.year = "numeric"
		cfg.month = "numeric"
		cfg.day = "numeric"
	}

	hasTime := cfg.hour != "" || cfg.timeStyle != ""
	if hasTime {
		if cfg.hasHour12 {
			if cfg.hour12 {
				cfg.hourCycle = "h12"
			} else {
				cfg.hourCycle = "h23"
			}
		} else if cfg.hourCycle != "" {
			cfg.hasHour12 = true
			cfg.hour12 = cfg.hourCycle == "h11" || cfg.hourCycle == "h12"
		} else {
			if localeUses12Hour(cfg.locale) {
				cfg.hourCycle = "h12"
				cfg.hasHour12 = true
				cfg.hour12 = true
			} else {
				cfg.hourCycle = "h23"
				cfg.hasHour12 = true
				cfg.hour12 = false
			}
		}
	}

	serialized, err := newStringValue(execution.context, cfg.serialize())
	if err != nil {
		return memory.Value{}, err
	}
	if err := defineData(execution.context, targetRef, intlDateTimeConfigProperty, serialized, false, false, false); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(targetRef), nil
}

func loadIntlDateTimeConfig(execution *execution, value memory.Value) (intlDateTimeConfig, error) {
	if !value.IsRef() {
		return intlDateTimeConfig{}, fmt.Errorf("%w: Intl.DateTimeFormat receiver", ErrOperandType)
	}
	rawVal, found, err := execution.namedProperty(value, intlDateTimeConfigProperty)
	if err != nil {
		return intlDateTimeConfig{}, err
	}
	if !found {
		return intlDateTimeConfig{}, fmt.Errorf("%w: Intl.DateTimeFormat receiver", ErrOperandType)
	}
	raw, err := execution.toString(rawVal)
	if err != nil {
		return intlDateTimeConfig{}, err
	}
	return parseDateTimeConfig(raw)
}

func builtinIntlDateTimeFormatFormatGetter(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	if _, err := loadIntlDateTimeConfig(execution, this); err != nil {
		return memory.Value{}, err
	}
	if cached, found, err := execution.namedProperty(this, intlDateTimeBoundFormatProperty); err != nil {
		return memory.Value{}, err
	} else if found && cached.IsRef() {
		return cached, nil
	}
	name, err := newStringValue(execution.context, "format")
	if err != nil {
		return memory.Value{}, err
	}
	bound, err := execution.context.NewBoundNativeFunction(name, memory.NullValue(), 1, nativeIntlDateTimeFormatFormat, this)
	if err != nil {
		return memory.Value{}, err
	}
	boundVal := memory.RefValue(bound)
	if err := defineData(execution.context, this.Ref(), intlDateTimeBoundFormatProperty, boundVal, false, false, false); err != nil {
		return memory.Value{}, err
	}
	return boundVal, nil
}

func dateTimeInputTime(execution *execution, value memory.Value, tzName string) (time.Time, error) {
	loc, _, err := resolveTimeZone(tzName)
	if err != nil {
		return time.Time{}, err
	}
	if value.Kind() == memory.ValueUndefined {
		return time.Now().In(loc), nil
	}
	var ms float64
	if value.IsRef() {
		if kind, err := execution.context.HeapKind(value.Ref()); err == nil && kind == memory.HeapDate {
			d, err := execution.context.DerefDate(value.Ref())
			if err != nil {
				return time.Time{}, err
			}
			ms = d.Milliseconds
		} else {
			ms, err = execution.toNumber(value)
			if err != nil {
				return time.Time{}, err
			}
		}
	} else {
		ms, err = execution.toNumber(value)
		if err != nil {
			return time.Time{}, err
		}
	}
	if math.IsNaN(ms) || math.IsInf(ms, 0) || math.Abs(ms) > 8.64e15 {
		return time.Time{}, fmt.Errorf("%w: Invalid time value", memory.ErrInvalidIndex)
	}
	return time.UnixMilli(int64(math.Trunc(ms))).In(loc), nil
}

func builtinIntlDateTimeFormatFormat(execution *execution, _ memory.Ref, function memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	receiver := this
	if len(function.Captures) > 0 && function.Captures[0].IsRef() {
		receiver = function.Captures[0]
	}
	cfg, err := loadIntlDateTimeConfig(execution, receiver)
	if err != nil {
		return memory.Value{}, err
	}
	t, err := dateTimeInputTime(execution, argument(arguments, 0), cfg.timeZone)
	if err != nil {
		return memory.Value{}, err
	}
	parts := formatDateTimeParts(cfg, t)
	return newStringValue(execution.context, joinIntlParts(parts))
}

func builtinIntlDateTimeFormatFormatToParts(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, arguments []memory.Value) (memory.Value, error) {
	cfg, err := loadIntlDateTimeConfig(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	t, err := dateTimeInputTime(execution, argument(arguments, 0), cfg.timeZone)
	if err != nil {
		return memory.Value{}, err
	}
	parts := formatDateTimeParts(cfg, t)
	return makePartsArray(execution.context, parts)
}

func builtinIntlDateTimeFormatResolvedOptions(execution *execution, _ memory.Ref, _ memory.Function, this memory.Value, _ []memory.Value) (memory.Value, error) {
	cfg, err := loadIntlDateTimeConfig(execution, this)
	if err != nil {
		return memory.Value{}, err
	}
	obj, err := execution.context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	if err := execution.context.SetPrototype(obj, memory.RefValue(execution.context.intrinsics.ObjectPrototype)); err != nil {
		return memory.Value{}, err
	}
	setStr := func(k, v string) error {
		if v == "" {
			return nil
		}
		sv, err := newStringValue(execution.context, v)
		if err != nil {
			return err
		}
		return defineData(execution.context, obj, k, sv, true, true, true)
	}
	for _, kv := range [][2]string{
		{"locale", cfg.locale},
		{"calendar", "gregory"},
		{"numberingSystem", "latn"},
		{"timeZone", cfg.timeZone},
		{"hourCycle", cfg.hourCycle},
	} {
		if err := setStr(kv[0], kv[1]); err != nil {
			return memory.Value{}, err
		}
	}
	if cfg.hasHour12 {
		if err := defineData(execution.context, obj, "hour12", memory.BoolValue(cfg.hour12), true, true, true); err != nil {
			return memory.Value{}, err
		}
	}
	for _, kv := range [][2]string{
		{"weekday", cfg.weekday},
		{"era", cfg.era},
		{"year", cfg.year},
		{"month", cfg.month},
		{"day", cfg.day},
		{"hour", cfg.hour},
		{"minute", cfg.minute},
		{"second", cfg.second},
		{"timeZoneName", cfg.timeZoneName},
		{"dateStyle", cfg.dateStyle},
		{"timeStyle", cfg.timeStyle},
	} {
		if err := setStr(kv[0], kv[1]); err != nil {
			return memory.Value{}, err
		}
	}
	if cfg.fractionalSecondDigits > 0 {
		if err := defineData(execution.context, obj, "fractionalSecondDigits", memory.NumberValue(float64(cfg.fractionalSecondDigits)), true, true, true); err != nil {
			return memory.Value{}, err
		}
	}
	return memory.RefValue(obj), nil
}

func builtinIntlDateTimeFormatSupportedLocalesOf(execution *execution, _ memory.Ref, _ memory.Function, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	return builtinIntlSupportedLocalesOf(execution, arguments)
}

func localeUses12Hour(locale string) bool {
	lower := strings.ToLower(locale)
	parts := strings.Split(lower, "-")
	lang := parts[0]
	region := ""
	if len(parts) > 1 {
		region = parts[len(parts)-1]
	}
	if lang == "en" {
		return region != "gb" && region != "ie"
	}
	return false
}

func effectiveDateTimeOptions(cfg intlDateTimeConfig) intlDateTimeConfig {
	eff := cfg
	switch cfg.dateStyle {
	case "full":
		eff.weekday = "long"
		eff.year = "numeric"
		eff.month = "long"
		eff.day = "numeric"
	case "long":
		eff.year = "numeric"
		eff.month = "long"
		eff.day = "numeric"
	case "medium":
		eff.year = "numeric"
		eff.month = "short"
		eff.day = "numeric"
	case "short":
		eff.year = "2-digit"
		eff.month = "numeric"
		eff.day = "numeric"
	}
	switch cfg.timeStyle {
	case "full":
		eff.hour = "numeric"
		eff.minute = "2-digit"
		eff.second = "2-digit"
		eff.timeZoneName = "long"
	case "long":
		eff.hour = "numeric"
		eff.minute = "2-digit"
		eff.second = "2-digit"
		eff.timeZoneName = "short"
	case "medium":
		eff.hour = "numeric"
		eff.minute = "2-digit"
		eff.second = "2-digit"
	case "short":
		eff.hour = "numeric"
		eff.minute = "2-digit"
	}
	return eff
}

func formatDateTimeParts(cfg intlDateTimeConfig, t time.Time) []intlPart {
	eff := effectiveDateTimeOptions(cfg)
	lower := strings.ToLower(cfg.locale)
	langParts := strings.Split(lower, "-")
	lang := langParts[0]
	region := ""
	if len(langParts) > 1 {
		region = langParts[len(langParts)-1]
	}

	var dateParts []intlPart
	hasDate := eff.weekday != "" || eff.era != "" || eff.year != "" || eff.month != "" || eff.day != ""
	hasTime := eff.hour != "" || eff.minute != "" || eff.second != "" || eff.fractionalSecondDigits > 0

	if hasDate {
		if eff.weekday != "" {
			dateParts = append(dateParts, intlPart{Type: "weekday", Value: localizedWeekday(lang, t.Weekday(), eff.weekday)})
			if eff.year != "" || eff.month != "" || eff.day != "" || eff.era != "" {
				dateParts = append(dateParts, intlPart{Type: "literal", Value: ", "})
			}
		}

		numericMonth := eff.month == "numeric" || eff.month == "2-digit"
		if numericMonth || (eff.month == "" && (eff.year != "" || eff.day != "")) {
			sep := "/"
			dmy := false
			ymd := false
			switch lang {
			case "de", "ru", "fi", "nb", "nn", "no", "pl", "cs", "sk", "tr":
				sep = "."
				dmy = true
			case "sv":
				sep = "-"
				ymd = true
			case "ja", "zh", "ko":
				sep = "/"
				ymd = true
			case "fr", "es", "it", "pt", "nl":
				sep = "/"
				dmy = true
			case "en":
				if region == "gb" || region == "au" || region == "nz" || region == "ie" || region == "in" {
					dmy = true
				}
			}
			var order []string
			switch {
			case ymd:
				order = []string{"year", "month", "day"}
			case dmy:
				order = []string{"day", "month", "year"}
			default:
				order = []string{"month", "day", "year"}
			}
			first := true
			for _, field := range order {
				var p *intlPart
				switch field {
				case "year":
					if eff.year != "" {
						v := formatYear(t.Year(), eff.year)
						p = &intlPart{Type: "year", Value: v}
					}
				case "month":
					if eff.month != "" {
						v := formatNumericComponent(int(t.Month()), eff.month)
						p = &intlPart{Type: "month", Value: v}
					}
				case "day":
					if eff.day != "" {
						v := formatNumericComponent(t.Day(), eff.day)
						p = &intlPart{Type: "day", Value: v}
					}
				}
				if p != nil {
					if !first {
						dateParts = append(dateParts, intlPart{Type: "literal", Value: sep})
					}
					dateParts = append(dateParts, *p)
					first = false
				}
			}
		} else {
			// Textual month ("short", "long", "narrow")
			monthText := localizedMonth(lang, t.Month(), eff.month)
			dmy := lang == "de" || lang == "fr" || lang == "es" || lang == "it" || lang == "pt" || lang == "nl" || lang == "ru" || (lang == "en" && region == "gb")
			ymd := lang == "ja" || lang == "zh" || lang == "ko"
			switch {
			case ymd:
				if eff.year != "" {
					dateParts = append(dateParts, intlPart{Type: "year", Value: formatYear(t.Year(), eff.year)})
					dateParts = append(dateParts, intlPart{Type: "literal", Value: "年"})
				}
				dateParts = append(dateParts, intlPart{Type: "month", Value: monthText})
				if eff.day != "" {
					dateParts = append(dateParts, intlPart{Type: "day", Value: formatNumericComponent(t.Day(), eff.day)})
					dateParts = append(dateParts, intlPart{Type: "literal", Value: "日"})
				}
			case dmy:
				if eff.day != "" {
					dateParts = append(dateParts, intlPart{Type: "day", Value: formatNumericComponent(t.Day(), eff.day)})
					if lang == "de" {
						dateParts = append(dateParts, intlPart{Type: "literal", Value: ". "})
					} else {
						dateParts = append(dateParts, intlPart{Type: "literal", Value: " "})
					}
				}
				dateParts = append(dateParts, intlPart{Type: "month", Value: monthText})
				if eff.year != "" {
					dateParts = append(dateParts, intlPart{Type: "literal", Value: " "})
					dateParts = append(dateParts, intlPart{Type: "year", Value: formatYear(t.Year(), eff.year)})
				}
			default:
				dateParts = append(dateParts, intlPart{Type: "month", Value: monthText})
				if eff.day != "" {
					dateParts = append(dateParts, intlPart{Type: "literal", Value: " "})
					dateParts = append(dateParts, intlPart{Type: "day", Value: formatNumericComponent(t.Day(), eff.day)})
				}
				if eff.year != "" {
					if eff.day != "" {
						dateParts = append(dateParts, intlPart{Type: "literal", Value: ", "})
					} else {
						dateParts = append(dateParts, intlPart{Type: "literal", Value: " "})
					}
					dateParts = append(dateParts, intlPart{Type: "year", Value: formatYear(t.Year(), eff.year)})
				}
			}
		}

		if eff.era != "" {
			if len(dateParts) > 0 {
				dateParts = append(dateParts, intlPart{Type: "literal", Value: " "})
			}
			eraText := "AD"
			if t.Year() <= 0 {
				eraText = "BC"
			}
			if eff.era == "long" {
				if t.Year() <= 0 {
					eraText = "Before Christ"
				} else {
					eraText = "Anno Domini"
				}
			} else if eff.era == "narrow" {
				if t.Year() <= 0 {
					eraText = "B"
				} else {
					eraText = "A"
				}
			}
			dateParts = append(dateParts, intlPart{Type: "era", Value: eraText})
		}
	}

	var timeParts []intlPart
	if hasTime {
		use12 := eff.hourCycle == "h12" || eff.hourCycle == "h11"
		dayPeriod := ""
		if eff.hour != "" {
			h := t.Hour()
			switch eff.hourCycle {
			case "h12":
				if h >= 12 {
					dayPeriod = "PM"
				} else {
					dayPeriod = "AM"
				}
				h = h % 12
				if h == 0 {
					h = 12
				}
			case "h11":
				if h >= 12 {
					dayPeriod = "PM"
				} else {
					dayPeriod = "AM"
				}
				h = h % 12
			case "h24":
				if h == 0 {
					h = 24
				}
			}
			timeParts = append(timeParts, intlPart{Type: "hour", Value: formatNumericComponent(h, eff.hour)})
		}
		if eff.minute != "" {
			if len(timeParts) > 0 {
				timeParts = append(timeParts, intlPart{Type: "literal", Value: ":"})
			}
			minStyle := eff.minute
			if eff.hour != "" {
				minStyle = "2-digit"
			}
			timeParts = append(timeParts, intlPart{Type: "minute", Value: formatNumericComponent(t.Minute(), minStyle)})
		}
		if eff.second != "" {
			if len(timeParts) > 0 {
				timeParts = append(timeParts, intlPart{Type: "literal", Value: ":"})
			}
			secStyle := eff.second
			if eff.minute != "" || eff.hour != "" {
				secStyle = "2-digit"
			}
			timeParts = append(timeParts, intlPart{Type: "second", Value: formatNumericComponent(t.Second(), secStyle)})
		}
		if eff.fractionalSecondDigits > 0 {
			if len(timeParts) > 0 {
				timeParts = append(timeParts, intlPart{Type: "literal", Value: "."})
			}
			ms := fmt.Sprintf("%03d", t.Nanosecond()/1_000_000)
			timeParts = append(timeParts, intlPart{Type: "fractionalSecond", Value: ms[:eff.fractionalSecondDigits]})
		}
		if use12 && dayPeriod != "" {
			timeParts = append(timeParts, intlPart{Type: "literal", Value: " "})
			timeParts = append(timeParts, intlPart{Type: "dayPeriod", Value: dayPeriod})
		}
	}

	var out []intlPart
	out = append(out, dateParts...)
	if len(dateParts) > 0 && len(timeParts) > 0 {
		out = append(out, intlPart{Type: "literal", Value: ", "})
	}
	out = append(out, timeParts...)

	if eff.timeZoneName != "" {
		if len(out) > 0 {
			out = append(out, intlPart{Type: "literal", Value: " "})
		}
		out = append(out, intlPart{Type: "timeZoneName", Value: formatTimeZoneName(t, cfg.timeZone, eff.timeZoneName)})
	}
	return out
}

func formatYear(year int, style string) string {
	if year <= 0 {
		year = 1 - year
	}
	if style == "2-digit" {
		return fmt.Sprintf("%02d", year%100)
	}
	return strconv.Itoa(year)
}

func formatNumericComponent(value int, style string) string {
	if style == "2-digit" {
		return fmt.Sprintf("%02d", value)
	}
	return strconv.Itoa(value)
}

func formatTimeZoneName(t time.Time, tzID, style string) string {
	zoneName, offsetSec := t.Zone()
	formatOffset := func(long bool) string {
		if offsetSec == 0 && !long {
			return "GMT"
		}
		sign := "+"
		abs := offsetSec
		if abs < 0 {
			sign = "-"
			abs = -abs
		}
		h := abs / 3600
		m := (abs % 3600) / 60
		if long {
			return fmt.Sprintf("GMT%s%02d:%02d", sign, h, m)
		}
		if m == 0 {
			return fmt.Sprintf("GMT%s%d", sign, h)
		}
		return fmt.Sprintf("GMT%s%d:%02d", sign, h, m)
	}
	switch style {
	case "shortOffset":
		return formatOffset(false)
	case "longOffset":
		return formatOffset(true)
	case "long", "longGeneric":
		if tzID == "UTC" {
			return "Coordinated Universal Time"
		}
		if zoneName != "" && zoneName != "UTC" {
			return zoneName
		}
		return formatOffset(true)
	default: // "short", "shortGeneric"
		if zoneName != "" {
			return zoneName
		}
		return formatOffset(false)
	}
}

func localizedMonth(lang string, m time.Month, style string) string {
	idx := int(m) - 1
	if idx < 0 || idx >= 12 {
		return ""
	}
	type monthSet struct {
		long  [12]string
		short [12]string
	}
	sets := map[string]monthSet{
		"en": {
			long:  [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
			short: [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"},
		},
		"de": {
			long:  [12]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
			short: [12]string{"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."},
		},
		"fr": {
			long:  [12]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
			short: [12]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."},
		},
		"es": {
			long:  [12]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"},
			short: [12]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sept", "oct", "nov", "dic"},
		},
		"it": {
			long:  [12]string{"gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno", "luglio", "agosto", "settembre", "ottobre", "novembre", "dicembre"},
			short: [12]string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"},
		},
		"pt": {
			long:  [12]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"},
			short: [12]string{"jan.", "fev.", "mar.", "abr.", "mai.", "jun.", "jul.", "ago.", "set.", "out.", "nov.", "dez."},
		},
		"ja": {
			long:  [12]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
			short: [12]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
		},
		"zh": {
			long:  [12]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
			short: [12]string{"1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"},
		},
	}
	set, ok := sets[lang]
	if !ok {
		set = sets["en"]
	}
	switch style {
	case "long":
		return set.long[idx]
	case "narrow":
		runes := []rune(set.long[idx])
		if len(runes) > 0 {
			return string(runes[0])
		}
		return ""
	default:
		return set.short[idx]
	}
}

func localizedWeekday(lang string, wd time.Weekday, style string) string {
	idx := int(wd)
	if idx < 0 || idx >= 7 {
		return ""
	}
	type wdSet struct {
		long  [7]string
		short [7]string
	}
	sets := map[string]wdSet{
		"en": {
			long:  [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"},
			short: [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
		},
		"de": {
			long:  [7]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"},
			short: [7]string{"So.", "Mo.", "Di.", "Mi.", "Do.", "Fr.", "Sa."},
		},
		"fr": {
			long:  [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"},
			short: [7]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."},
		},
		"es": {
			long:  [7]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"},
			short: [7]string{"dom", "lun", "mar", "mié", "jue", "vie", "sáb"},
		},
		"ja": {
			long:  [7]string{"日曜日", "月曜日", "火曜日", "水曜日", "木曜日", "金曜日", "土曜日"},
			short: [7]string{"日", "月", "火", "水", "木", "金", "土"},
		},
	}
	set, ok := sets[lang]
	if !ok {
		set = sets["en"]
	}
	switch style {
	case "long":
		return set.long[idx]
	case "narrow":
		runes := []rune(set.long[idx])
		if len(runes) > 0 {
			return string(runes[0])
		}
		return ""
	default:
		return set.short[idx]
	}
}
