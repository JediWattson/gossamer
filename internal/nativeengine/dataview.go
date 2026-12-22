package nativeengine

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"

	browserruntime "github.com/JediWattson/gossamer/internal/runtime"
	"github.com/JediWattson/gossamer/internal/runtime/memory"
)

const (
	nativeDataViewConstructor uint64 = 18_500 + iota
	nativeDataViewBufferGet
	nativeDataViewByteOffsetGet
	nativeDataViewByteLengthGet
	nativeDataViewGetInt8
	nativeDataViewGetUint8
	nativeDataViewGetInt16
	nativeDataViewGetUint16
	nativeDataViewGetInt32
	nativeDataViewGetUint32
	nativeDataViewGetFloat32
	nativeDataViewGetFloat64
	nativeDataViewSetInt8
	nativeDataViewSetUint8
	nativeDataViewSetInt16
	nativeDataViewSetUint16
	nativeDataViewSetInt32
	nativeDataViewSetUint32
	nativeDataViewSetFloat32
	nativeDataViewSetFloat64
)

const (
	bindingDataViewPrototype   = "\x00gossamer.dataview.prototype"
	bindingDataViewConstructor = "\x00gossamer.dataview.constructor"
	dataViewBufferProperty     = "\x00gossamer.dataview.buffer"
	dataViewByteOffsetProperty = "\x00gossamer.dataview.byteOffset"
	dataViewByteLengthProperty = "\x00gossamer.dataview.byteLength"
)

func (realm *Realm) newDataViewConstructor(context *browserruntime.TaskContext) (memory.Ref, memory.Ref, error) {
	name, err := newString(context, "DataView")
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	constructor, err := context.NewNativeConstructor(name, memory.RefValue(realm.active.Global), 1, nativeDataViewConstructor)
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	prototype, err := constructorPrototype(context, constructor, "DataView")
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	if err := context.SetPrototype(prototype, memory.RefValue(realm.active.ObjectPrototype)); err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	for _, accessor := range []struct {
		name string
		id   uint64
	}{
		{"buffer", nativeDataViewBufferGet},
		{"byteOffset", nativeDataViewByteOffsetGet},
		{"byteLength", nativeDataViewByteLengthGet},
	} {
		getter, err := realm.newAccessorFunction(context, "get "+accessor.name, accessor.id, 0)
		if err != nil {
			return memory.Ref{}, memory.Ref{}, err
		}
		if err := defineAccessor(context, prototype, accessor.name, memory.RefValue(getter), memory.UndefinedValue()); err != nil {
			return memory.Ref{}, memory.Ref{}, err
		}
	}
	for _, method := range []struct {
		name  string
		arity uint32
		id    uint64
	}{
		{"getInt8", 1, nativeDataViewGetInt8},
		{"getUint8", 1, nativeDataViewGetUint8},
		{"getInt16", 1, nativeDataViewGetInt16},
		{"getUint16", 1, nativeDataViewGetUint16},
		{"getInt32", 1, nativeDataViewGetInt32},
		{"getUint32", 1, nativeDataViewGetUint32},
		{"getFloat32", 1, nativeDataViewGetFloat32},
		{"getFloat64", 1, nativeDataViewGetFloat64},
		{"setInt8", 2, nativeDataViewSetInt8},
		{"setUint8", 2, nativeDataViewSetUint8},
		{"setInt16", 2, nativeDataViewSetInt16},
		{"setUint16", 2, nativeDataViewSetUint16},
		{"setInt32", 2, nativeDataViewSetInt32},
		{"setUint32", 2, nativeDataViewSetUint32},
		{"setFloat32", 2, nativeDataViewSetFloat32},
		{"setFloat64", 2, nativeDataViewSetFloat64},
	} {
		fn, err := realm.newNativeFunction(context, method.name, method.arity, method.id)
		if err != nil {
			return memory.Ref{}, memory.Ref{}, err
		}
		if err := defineData(context, prototype, method.name, memory.RefValue(fn), true, false, true); err != nil {
			return memory.Ref{}, memory.Ref{}, err
		}
	}
	tagValue, err := newString(context, "DataView")
	if err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	if err := context.DefineProperty(prototype, realm.active.SymbolToStringTag, memory.DataProperty(tagValue, false, false, true)); err != nil {
		return memory.Ref{}, memory.Ref{}, err
	}
	return constructor, prototype, nil
}

func (realm *Realm) dataViewConstructor(context *browserruntime.TaskContext, _ memory.Value, arguments []memory.Value) (memory.Value, error) {
	bufferVal := argument(arguments, 0)
	if !bufferVal.IsRef() {
		return memory.Value{}, fmt.Errorf("%w: DataView requires an ArrayBuffer", browserruntime.ErrOperandType)
	}
	kind, err := context.HeapKind(bufferVal.Ref())
	if err != nil {
		return memory.Value{}, err
	}
	if kind != memory.HeapArrayBuffer {
		return memory.Value{}, fmt.Errorf("%w: DataView requires an ArrayBuffer", browserruntime.ErrOperandType)
	}
	buffer, err := context.DerefArrayBuffer(bufferVal.Ref())
	if err != nil {
		return memory.Value{}, err
	}
	if buffer.Detached {
		return memory.Value{}, fmt.Errorf("%w: ArrayBuffer is detached", browserruntime.ErrOperandType)
	}
	totalLen := uint64(len(buffer.Bytes))
	byteOffset := uint64(0)
	if len(arguments) >= 2 && arguments[1].Kind() != memory.ValueUndefined {
		offset, err := dataViewIndex(context, arguments[1], "DataView byteOffset")
		if err != nil {
			return memory.Value{}, throwRangeError(context, err.Error())
		}
		byteOffset = offset
	}
	if byteOffset > totalLen {
		return memory.Value{}, throwRangeError(context, "Start offset is outside the bounds of the buffer")
	}
	byteLength := totalLen - byteOffset
	if len(arguments) >= 3 && arguments[2].Kind() != memory.ValueUndefined {
		length, err := dataViewIndex(context, arguments[2], "DataView byteLength")
		if err != nil {
			return memory.Value{}, throwRangeError(context, err.Error())
		}
		if byteOffset+length > totalLen {
			return memory.Value{}, throwRangeError(context, "Invalid DataView length")
		}
		byteLength = length
	}
	view, err := context.NewHeapObject()
	if err != nil {
		return memory.Value{}, err
	}
	if err := context.SetPrototype(view, memory.RefValue(realm.bindings.dataViewPrototype)); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(context, view, dataViewBufferProperty, bufferVal, false, false, false); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(context, view, dataViewByteOffsetProperty, memory.NumberValue(float64(byteOffset)), false, false, false); err != nil {
		return memory.Value{}, err
	}
	if err := defineData(context, view, dataViewByteLengthProperty, memory.NumberValue(float64(byteLength)), false, false, false); err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(view), nil
}

func isDataView(context *browserruntime.TaskContext, ref memory.Ref) bool {
	key, err := context.NewString(dataViewBufferProperty)
	if err != nil {
		return false
	}
	val, found, err := context.GetOwnProperty(ref, key)
	return err == nil && found && val.IsRef()
}

func requireDataView(context *browserruntime.TaskContext, value memory.Value) (buffer memory.Ref, byteOffset, byteLength uint64, err error) {
	if !value.IsRef() {
		return memory.Ref{}, 0, 0, fmt.Errorf("%w: incompatible DataView receiver", browserruntime.ErrOperandType)
	}
	bufKey, err := context.NewString(dataViewBufferProperty)
	if err != nil {
		return memory.Ref{}, 0, 0, err
	}
	bufVal, found, err := context.GetOwnProperty(value.Ref(), bufKey)
	if err != nil || !found || !bufVal.IsRef() {
		return memory.Ref{}, 0, 0, fmt.Errorf("%w: incompatible DataView receiver", browserruntime.ErrOperandType)
	}
	offKey, err := context.NewString(dataViewByteOffsetProperty)
	if err != nil {
		return memory.Ref{}, 0, 0, err
	}
	offVal, found, err := context.GetOwnProperty(value.Ref(), offKey)
	if err != nil || !found || offVal.Kind() != memory.ValueNumber {
		return memory.Ref{}, 0, 0, fmt.Errorf("%w: incompatible DataView receiver", browserruntime.ErrOperandType)
	}
	lenKey, err := context.NewString(dataViewByteLengthProperty)
	if err != nil {
		return memory.Ref{}, 0, 0, err
	}
	lenVal, found, err := context.GetOwnProperty(value.Ref(), lenKey)
	if err != nil || !found || lenVal.Kind() != memory.ValueNumber {
		return memory.Ref{}, 0, 0, fmt.Errorf("%w: incompatible DataView receiver", browserruntime.ErrOperandType)
	}
	return bufVal.Ref(), uint64(offVal.Number()), uint64(lenVal.Number()), nil
}

func dataViewToNumber(context *browserruntime.TaskContext, value memory.Value) float64 {
	switch value.Kind() {
	case memory.ValueNumber:
		return value.Number()
	case memory.ValueBool:
		if value.Bool() {
			return 1
		}
		return 0
	case memory.ValueNull:
		return 0
	case memory.ValueUndefined:
		return math.NaN()
	case memory.ValueReference:
		if kind, err := context.HeapKind(value.Ref()); err == nil && kind == memory.HeapString {
			if text, err := context.DerefString(value.Ref()); err == nil {
				trimmed := strings.TrimSpace(text)
				if trimmed == "" {
					return 0
				}
				if parsed, parseErr := strconv.ParseFloat(trimmed, 64); parseErr == nil {
					return parsed
				}
			}
		}
		return math.NaN()
	default:
		return math.NaN()
	}
}

func dataViewIndex(context *browserruntime.TaskContext, value memory.Value, label string) (uint64, error) {
	n := dataViewToNumber(context, value)
	if math.IsNaN(n) {
		return 0, nil
	}
	if math.IsInf(n, 0) || n < 0 {
		return 0, fmt.Errorf("%s out of range", label)
	}
	truncated := math.Trunc(n)
	if truncated > float64(1<<53-1) {
		return 0, fmt.Errorf("%s out of range", label)
	}
	return uint64(truncated), nil
}

func throwRangeError(context *browserruntime.TaskContext, message string) error {
	msgRef, err := context.NewString(message)
	if err != nil {
		return err
	}
	errRef, err := context.NewError(memory.ErrorRange, memory.RefValue(msgRef))
	if err != nil {
		return err
	}
	return browserruntime.Throw(memory.RefValue(errRef))
}

func dataViewLittleEndian(arguments []memory.Value, index int) bool {
	if index >= len(arguments) {
		return false
	}
	return valueTruthy(arguments[index])
}

func valueTruthy(v memory.Value) bool {
	switch v.Kind() {
	case memory.ValueUndefined, memory.ValueNull:
		return false
	case memory.ValueBool:
		return v.Bool()
	case memory.ValueNumber:
		return v.Number() != 0 && !math.IsNaN(v.Number())
	default:
		return true
	}
}

func (realm *Realm) dataViewBufferGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	buf, _, _, err := requireDataView(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.RefValue(buf), nil
}

func (realm *Realm) dataViewByteOffsetGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	_, off, _, err := requireDataView(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(float64(off)), nil
}

func (realm *Realm) dataViewByteLengthGet(context *browserruntime.TaskContext, this memory.Value, _ []memory.Value) (memory.Value, error) {
	_, _, length, err := requireDataView(context, this)
	if err != nil {
		return memory.Value{}, err
	}
	return memory.NumberValue(float64(length)), nil
}

func dataViewReadBytes(context *browserruntime.TaskContext, this memory.Value, offsetArg memory.Value, width uint64) ([]byte, error) {
	buf, viewOffset, viewLength, err := requireDataView(context, this)
	if err != nil {
		return nil, err
	}
	offset, err := dataViewIndex(context, offsetArg, "DataView offset")
	if err != nil || offset+width > viewLength {
		return nil, throwRangeError(context, "Offset is outside the bounds of the DataView")
	}
	bytes, err := context.ReadArrayBuffer(buf, viewOffset+offset, width)
	if err != nil {
		return nil, throwRangeError(context, err.Error())
	}
	return bytes, nil
}

func dataViewWriteBytes(context *browserruntime.TaskContext, this memory.Value, offsetArg memory.Value, payload []byte) error {
	buf, viewOffset, viewLength, err := requireDataView(context, this)
	if err != nil {
		return err
	}
	offset, err := dataViewIndex(context, offsetArg, "DataView offset")
	if err != nil || offset+uint64(len(payload)) > viewLength {
		return throwRangeError(context, "Offset is outside the bounds of the DataView")
	}
	if err := context.WriteArrayBuffer(buf, viewOffset+offset, payload); err != nil {
		return throwRangeError(context, err.Error())
	}
	return nil
}

func dataViewOrder(littleEndian bool) binary.ByteOrder {
	if littleEndian {
		return binary.LittleEndian
	}
	return binary.BigEndian
}

func (realm *Realm) dataViewGet(width uint64, decode func([]byte, binary.ByteOrder) float64) func(*browserruntime.TaskContext, memory.Value, []memory.Value) (memory.Value, error) {
	return func(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
		bytes, err := dataViewReadBytes(context, this, argument(arguments, 0), width)
		if err != nil {
			return memory.Value{}, err
		}
		return memory.NumberValue(decode(bytes, dataViewOrder(dataViewLittleEndian(arguments, 1)))), nil
	}
}

func (realm *Realm) dataViewSet(width uint64, encode func([]byte, binary.ByteOrder, float64)) func(*browserruntime.TaskContext, memory.Value, []memory.Value) (memory.Value, error) {
	return func(context *browserruntime.TaskContext, this memory.Value, arguments []memory.Value) (memory.Value, error) {
		payload := make([]byte, width)
		encode(payload, dataViewOrder(dataViewLittleEndian(arguments, 2)), dataViewToNumber(context, argument(arguments, 1)))
		if err := dataViewWriteBytes(context, this, argument(arguments, 0), payload); err != nil {
			return memory.Value{}, err
		}
		return memory.UndefinedValue(), nil
	}
}

func toInt32Bits(v float64) uint32 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v == 0 {
		return 0
	}
	return uint32(int64(math.Mod(math.Trunc(v), 4294967296)))
}

func dataViewDecodeInt8(b []byte, _ binary.ByteOrder) float64   { return float64(int8(b[0])) }
func dataViewDecodeUint8(b []byte, _ binary.ByteOrder) float64  { return float64(b[0]) }
func dataViewDecodeInt16(b []byte, o binary.ByteOrder) float64  { return float64(int16(o.Uint16(b))) }
func dataViewDecodeUint16(b []byte, o binary.ByteOrder) float64 { return float64(o.Uint16(b)) }
func dataViewDecodeInt32(b []byte, o binary.ByteOrder) float64  { return float64(int32(o.Uint32(b))) }
func dataViewDecodeUint32(b []byte, o binary.ByteOrder) float64 { return float64(o.Uint32(b)) }
func dataViewDecodeFloat32(b []byte, o binary.ByteOrder) float64 {
	return float64(math.Float32frombits(o.Uint32(b)))
}
func dataViewDecodeFloat64(b []byte, o binary.ByteOrder) float64 {
	return math.Float64frombits(o.Uint64(b))
}
func dataViewEncodeInt8(b []byte, _ binary.ByteOrder, v float64)  { b[0] = byte(toInt32Bits(v)) }
func dataViewEncodeUint8(b []byte, _ binary.ByteOrder, v float64) { b[0] = byte(toInt32Bits(v)) }
func dataViewEncodeInt16(b []byte, o binary.ByteOrder, v float64) {
	o.PutUint16(b, uint16(toInt32Bits(v)))
}
func dataViewEncodeUint16(b []byte, o binary.ByteOrder, v float64) {
	o.PutUint16(b, uint16(toInt32Bits(v)))
}
func dataViewEncodeInt32(b []byte, o binary.ByteOrder, v float64)  { o.PutUint32(b, toInt32Bits(v)) }
func dataViewEncodeUint32(b []byte, o binary.ByteOrder, v float64) { o.PutUint32(b, toInt32Bits(v)) }
func dataViewEncodeFloat32(b []byte, o binary.ByteOrder, v float64) {
	o.PutUint32(b, math.Float32bits(float32(v)))
}
func dataViewEncodeFloat64(b []byte, o binary.ByteOrder, v float64) {
	o.PutUint64(b, math.Float64bits(v))
}
