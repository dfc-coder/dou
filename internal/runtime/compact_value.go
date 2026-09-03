package runtime

import (
	"fmt"
	"math"
)

// Value is the B2 compact-value prototype. It is deliberately a handle/value
// word rather than a hidden Go pointer: Go's GC must continue seeing all real
// pointers through compactHeap's typed arenas.
type Value uint32

const (
	compactTagBits    = 4
	compactPayloadBits = 32 - compactTagBits
	compactPayloadMask = Value((1 << compactPayloadBits) - 1)
	compactTagShift    = compactPayloadBits
)

type compactTag uint32

const (
	compactTagSpecial compactTag = iota
	compactTagSmallInt
	compactTagNumber
	compactTagString
	compactTagObject
	compactTagArray
	compactTagFunction
	compactTagPromise
	compactTagBytes
	compactTagError
	compactTagBuiltin
)

type compactSpecial uint32

const (
	compactSpecialUndefined compactSpecial = iota
	compactSpecialNull
	compactSpecialFalse
	compactSpecialTrue
)

const (
	compactSmallIntMin = -(1 << (compactPayloadBits - 1))
	compactSmallIntMax = (1 << (compactPayloadBits - 1)) - 1
)

type compactHeap struct {
	numbers   []float64
	strings   []string
	objects   []*nativeObject
	arrays    []*nativeArray
	functions []*nativeFunction
	promises  []*nativePromise
	bytes     []*nativeBytes
	errors    []*nativeError
	builtins  []*nativeBuiltin
}

func compactSpecialValue(special compactSpecial) Value {
	return compactValue(compactTagSpecial, uint32(special))
}

func compactSmallIntValue(number int32) (Value, bool) {
	if number < compactSmallIntMin || number > compactSmallIntMax {
		return 0, false
	}
	payload := uint32(number) & uint32(compactPayloadMask)
	return compactValue(compactTagSmallInt, payload), true
}

func compactValue(tag compactTag, payload uint32) Value {
	return Value(uint32(tag)<<compactTagShift) | Value(payload)&compactPayloadMask
}

func (value Value) tag() compactTag {
	return compactTag(uint32(value) >> compactTagShift)
}

func (value Value) payload() uint32 {
	return uint32(value & compactPayloadMask)
}

func (value Value) smallInt() (int32, bool) {
	if value.tag() != compactTagSmallInt {
		return 0, false
	}
	payload := value.payload()
	if payload&(1<<(compactPayloadBits-1)) != 0 {
		payload |= ^uint32(compactPayloadMask)
	}
	return int32(payload), true
}

func compactHandleValue(tag compactTag, index int) (Value, error) {
	if index < 0 || uint64(index)+1 > uint64(compactPayloadMask) {
		return 0, fmt.Errorf("native runtime: compact %d handle overflow", tag)
	}
	// Zero is reserved as an invalid handle. The payload stores index+1.
	return compactValue(tag, uint32(index+1)), nil
}

func compactHandleIndex(value Value, tag compactTag, length int) (int, bool) {
	if value.tag() != tag || value.payload() == 0 {
		return 0, false
	}
	index := int(value.payload() - 1)
	return index, index >= 0 && index < length
}

func (heap *compactHeap) encode(value NativeValue) (Value, error) {
	switch value.Kind {
	case NativeUndefined:
		return compactSpecialValue(compactSpecialUndefined), nil
	case NativeNull:
		return compactSpecialValue(compactSpecialNull), nil
	case NativeBoolean:
		if value.Boolean {
			return compactSpecialValue(compactSpecialTrue), nil
		}
		return compactSpecialValue(compactSpecialFalse), nil
	case NativeNumber:
		if !math.IsNaN(value.Number) && !math.IsInf(value.Number, 0) && math.Trunc(value.Number) == value.Number && value.Number >= compactSmallIntMin && value.Number <= compactSmallIntMax {
			if compact, ok := compactSmallIntValue(int32(value.Number)); ok {
				return compact, nil
			}
		}
		heap.numbers = append(heap.numbers, value.Number)
		return compactHandleValue(compactTagNumber, len(heap.numbers)-1)
	case NativeString:
		heap.strings = append(heap.strings, value.String)
		return compactHandleValue(compactTagString, len(heap.strings)-1)
	case NativeObjectValue:
		heap.objects = append(heap.objects, value.Object)
		return compactHandleValue(compactTagObject, len(heap.objects)-1)
	case NativeArrayValue:
		heap.arrays = append(heap.arrays, value.Array)
		return compactHandleValue(compactTagArray, len(heap.arrays)-1)
	case NativeFunctionValue:
		heap.functions = append(heap.functions, value.Function)
		return compactHandleValue(compactTagFunction, len(heap.functions)-1)
	case NativePromiseValue:
		heap.promises = append(heap.promises, value.Promise)
		return compactHandleValue(compactTagPromise, len(heap.promises)-1)
	case NativeUint8ArrayValue:
		heap.bytes = append(heap.bytes, value.Bytes)
		return compactHandleValue(compactTagBytes, len(heap.bytes)-1)
	case NativeErrorValue:
		heap.errors = append(heap.errors, value.Error)
		return compactHandleValue(compactTagError, len(heap.errors)-1)
	case NativeBuiltinValue:
		heap.builtins = append(heap.builtins, value.Builtin)
		return compactHandleValue(compactTagBuiltin, len(heap.builtins)-1)
	default:
		return 0, fmt.Errorf("native runtime: unsupported compact value kind %d", value.Kind)
	}
}

func (heap *compactHeap) decode(value Value) (NativeValue, bool) {
	switch value.tag() {
	case compactTagSpecial:
		switch compactSpecial(value.payload()) {
		case compactSpecialUndefined:
			return NativeValue{Kind: NativeUndefined}, true
		case compactSpecialNull:
			return NativeValue{Kind: NativeNull}, true
		case compactSpecialFalse:
			return NativeValue{Kind: NativeBoolean, Boolean: false}, true
		case compactSpecialTrue:
			return NativeValue{Kind: NativeBoolean, Boolean: true}, true
		default:
			return NativeValue{}, false
		}
	case compactTagSmallInt:
		number, ok := value.smallInt()
		return NativeValue{Kind: NativeNumber, Number: float64(number)}, ok
	case compactTagNumber:
		index, ok := compactHandleIndex(value, compactTagNumber, len(heap.numbers))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeNumber, Number: heap.numbers[index]}, true
	case compactTagString:
		index, ok := compactHandleIndex(value, compactTagString, len(heap.strings))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeString, String: heap.strings[index]}, true
	case compactTagObject:
		index, ok := compactHandleIndex(value, compactTagObject, len(heap.objects))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeObjectValue, Object: heap.objects[index]}, true
	case compactTagArray:
		index, ok := compactHandleIndex(value, compactTagArray, len(heap.arrays))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeArrayValue, Array: heap.arrays[index]}, true
	case compactTagFunction:
		index, ok := compactHandleIndex(value, compactTagFunction, len(heap.functions))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeFunctionValue, Function: heap.functions[index]}, true
	case compactTagPromise:
		index, ok := compactHandleIndex(value, compactTagPromise, len(heap.promises))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativePromiseValue, Promise: heap.promises[index]}, true
	case compactTagBytes:
		index, ok := compactHandleIndex(value, compactTagBytes, len(heap.bytes))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeUint8ArrayValue, Bytes: heap.bytes[index]}, true
	case compactTagError:
		index, ok := compactHandleIndex(value, compactTagError, len(heap.errors))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeErrorValue, Error: heap.errors[index]}, true
	case compactTagBuiltin:
		index, ok := compactHandleIndex(value, compactTagBuiltin, len(heap.builtins))
		if !ok { return NativeValue{}, false }
		return NativeValue{Kind: NativeBuiltinValue, Builtin: heap.builtins[index]}, true
	default:
		return NativeValue{}, false
	}
}
