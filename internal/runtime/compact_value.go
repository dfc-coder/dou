package runtime

import (
	"fmt"
	"math"
)

// Value is Dou's compact 32-bit runtime storage word. Immediate values live
// directly in the word; boxed values use a typed tag plus a handle into a
// Go-owned compactHeap. Real Go pointers remain visible to Go's GC.
type Value uint32

const (
	compactTagBits     = 4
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

// compactBox deliberately uses one reusable arena rather than one typed slice
// per value kind. A box is larger than Value, but only boxed values need one;
// undefined/null/bool/small integers remain allocation-free 4-byte values.
type compactBox struct {
	tag    compactTag
	number float64
	text   string
	ref    any
}

type compactHeap struct {
	boxes []compactBox
	free  []uint32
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
	return compactValue(tag, uint32(index+1)), nil
}

func compactHandleIndex(value Value, tag compactTag, length int) (int, bool) {
	if value.tag() != tag || value.payload() == 0 {
		return 0, false
	}
	index := int(value.payload() - 1)
	return index, index >= 0 && index < length
}

func compactImmediate(value NativeValue) (Value, bool) {
	switch value.Kind {
	case NativeUndefined:
		return compactSpecialValue(compactSpecialUndefined), true
	case NativeNull:
		return compactSpecialValue(compactSpecialNull), true
	case NativeBoolean:
		if value.Boolean {
			return compactSpecialValue(compactSpecialTrue), true
		}
		return compactSpecialValue(compactSpecialFalse), true
	case NativeNumber:
		if !math.IsNaN(value.Number) && !math.IsInf(value.Number, 0) && math.Trunc(value.Number) == value.Number && value.Number >= compactSmallIntMin && value.Number <= compactSmallIntMax {
			if compact, ok := compactSmallIntValue(int32(value.Number)); ok {
				return compact, true
			}
		}
	}
	return 0, false
}

func compactBoxTag(value NativeValue) (compactTag, error) {
	switch value.Kind {
	case NativeNumber:
		return compactTagNumber, nil
	case NativeString:
		return compactTagString, nil
	case NativeObjectValue:
		return compactTagObject, nil
	case NativeArrayValue:
		return compactTagArray, nil
	case NativeFunctionValue:
		return compactTagFunction, nil
	case NativePromiseValue:
		return compactTagPromise, nil
	case NativeUint8ArrayValue:
		return compactTagBytes, nil
	case NativeErrorValue:
		return compactTagError, nil
	case NativeBuiltinValue:
		return compactTagBuiltin, nil
	default:
		return 0, fmt.Errorf("native runtime: unsupported boxed compact value kind %d", value.Kind)
	}
}

func compactBoxFromNative(tag compactTag, value NativeValue) compactBox {
	box := compactBox{tag: tag}
	switch tag {
	case compactTagNumber:
		box.number = value.Number
	case compactTagString:
		box.text = value.String
	case compactTagObject:
		box.ref = value.Object
	case compactTagArray:
		box.ref = value.Array
	case compactTagFunction:
		box.ref = value.Function
	case compactTagPromise:
		box.ref = value.Promise
	case compactTagBytes:
		box.ref = value.Bytes
	case compactTagError:
		box.ref = value.Error
	case compactTagBuiltin:
		box.ref = value.Builtin
	}
	return box
}

func (heap *compactHeap) allocateBox(box compactBox) (Value, error) {
	var index int
	if len(heap.free) > 0 {
		last := len(heap.free) - 1
		index = int(heap.free[last])
		heap.free = heap.free[:last]
		heap.boxes[index] = box
	} else {
		index = len(heap.boxes)
		heap.boxes = append(heap.boxes, box)
	}
	return compactHandleValue(box.tag, index)
}

func (heap *compactHeap) encode(value NativeValue) (Value, error) {
	if immediate, ok := compactImmediate(value); ok {
		return immediate, nil
	}
	if heap == nil {
		return 0, fmt.Errorf("native runtime: boxed compact value requires heap")
	}
	tag, err := compactBoxTag(value)
	if err != nil {
		return 0, err
	}
	return heap.allocateBox(compactBoxFromNative(tag, value))
}

func (heap *compactHeap) boxed(value Value) (*compactBox, bool) {
	if heap == nil {
		return nil, false
	}
	index, ok := compactHandleIndex(value, value.tag(), len(heap.boxes))
	if !ok {
		return nil, false
	}
	box := &heap.boxes[index]
	if box.tag != value.tag() {
		return nil, false
	}
	return box, true
}

func (heap *compactHeap) release(value Value) {
	tag := value.tag()
	if tag == compactTagSpecial || tag == compactTagSmallInt || heap == nil {
		return
	}
	index, ok := compactHandleIndex(value, tag, len(heap.boxes))
	if !ok || heap.boxes[index].tag != tag {
		return
	}
	heap.boxes[index] = compactBox{}
	heap.free = append(heap.free, uint32(index))
}

func (heap *compactHeap) replace(old Value, next NativeValue) (Value, error) {
	if immediate, ok := compactImmediate(next); ok {
		heap.release(old)
		return immediate, nil
	}
	if heap == nil {
		return 0, fmt.Errorf("native runtime: boxed compact value requires heap")
	}
	nextTag, err := compactBoxTag(next)
	if err != nil {
		return 0, err
	}
	if old.tag() == nextTag {
		if box, ok := heap.boxed(old); ok {
			*box = compactBoxFromNative(nextTag, next)
			return old, nil
		}
	}
	heap.release(old)
	return heap.allocateBox(compactBoxFromNative(nextTag, next))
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
	}

	box, ok := heap.boxed(value)
	if !ok {
		return NativeValue{}, false
	}
	switch value.tag() {
	case compactTagNumber:
		return NativeValue{Kind: NativeNumber, Number: box.number}, true
	case compactTagString:
		return NativeValue{Kind: NativeString, String: box.text}, true
	case compactTagObject:
		object, ok := box.ref.(*nativeObject)
		return NativeValue{Kind: NativeObjectValue, Object: object}, ok
	case compactTagArray:
		array, ok := box.ref.(*nativeArray)
		return NativeValue{Kind: NativeArrayValue, Array: array}, ok
	case compactTagFunction:
		function, ok := box.ref.(*nativeFunction)
		return NativeValue{Kind: NativeFunctionValue, Function: function}, ok
	case compactTagPromise:
		promise, ok := box.ref.(*nativePromise)
		return NativeValue{Kind: NativePromiseValue, Promise: promise}, ok
	case compactTagBytes:
		bytes, ok := box.ref.(*nativeBytes)
		return NativeValue{Kind: NativeUint8ArrayValue, Bytes: bytes}, ok
	case compactTagError:
		nativeErr, ok := box.ref.(*nativeError)
		return NativeValue{Kind: NativeErrorValue, Error: nativeErr}, ok
	case compactTagBuiltin:
		builtin, ok := box.ref.(*nativeBuiltin)
		return NativeValue{Kind: NativeBuiltinValue, Builtin: builtin}, ok
	default:
		return NativeValue{}, false
	}
}

func encodeCompactOwned(heap **compactHeap, value NativeValue) (Value, error) {
	if immediate, ok := compactImmediate(value); ok {
		return immediate, nil
	}
	if *heap == nil {
		*heap = &compactHeap{}
	}
	return (*heap).encode(value)
}

func replaceCompactOwned(heap **compactHeap, old Value, next NativeValue) (Value, error) {
	if immediate, ok := compactImmediate(next); ok {
		if *heap != nil {
			(*heap).release(old)
		}
		return immediate, nil
	}
	if *heap == nil {
		*heap = &compactHeap{}
	}
	return (*heap).replace(old, next)
}

func decodeCompactOwned(heap *compactHeap, value Value) (NativeValue, bool) {
	return heap.decode(value)
}
