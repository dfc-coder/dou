package runtime

import (
	"fmt"
	"math"
	"strings"
)

type nativeBytes struct {
	data   []byte
	buffer *nativeObject
	offset int
}

func nativeBytesValue(data []byte) NativeValue {
	return NativeValue{Kind: NativeUint8ArrayValue, Bytes: &nativeBytes{data: data}}
}

func constructNativeUint8Array(args []NativeValue) (NativeValue, error) {
	if len(args) == 0 || args[0].Kind == NativeUndefined {
		return nativeBytesValue(nil), nil
	}

	source := args[0]
	switch source.Kind {
	case NativeObjectValue:
		if source.Object != nil {
			if buffer, ok := source.Object.data.(*nativeArrayBuffer); ok {
				offset := nativeInteger(arg(args, 1))
				length := nativeIntegerArg(args, 2, len(buffer.data)-offset)
				if offset < 0 || offset > len(buffer.data) || length < 0 || length > len(buffer.data)-offset {
					return NativeValue{}, nativeRangeError("Uint8Array view outside buffer")
				}
				return NativeValue{Kind: NativeUint8ArrayValue, Bytes: &nativeBytes{data: buffer.data[offset : offset+length], buffer: source.Object, offset: offset}}, nil
			}
		}
		return NativeValue{}, nativeTypeError("Uint8Array: unsupported object source")
	case NativeNumber:
		if math.IsNaN(source.Number) || math.IsInf(source.Number, 0) || source.Number < 0 || math.Trunc(source.Number) != source.Number {
			return NativeValue{}, nativeRangeError("Uint8Array: length must be a non-negative finite integer")
		}
		maxInt := nativeMaxArrayLength
		if source.Number > float64(maxInt) {
			return NativeValue{}, nativeRangeError("Uint8Array: length exceeds the maximum supported size")
		}
		return nativeBytesValue(make([]byte, int(source.Number))), nil
	case NativeArrayValue:
		if source.Array == nil {
			return NativeValue{}, nativeTypeError("Uint8Array: invalid array source")
		}
		data := make([]byte, len(source.Array.elements))
		for i, value := range source.Array.elements {
			converted, err := nativeNumberToUint8(value)
			if err != nil {
				return NativeValue{}, err
			}
			data[i] = converted
		}
		return nativeBytesValue(data), nil
	case NativeUint8ArrayValue:
		if source.Bytes == nil {
			return NativeValue{}, nativeTypeError("Uint8Array: invalid byte source")
		}
		data := append([]byte(nil), source.Bytes.data...)
		return nativeBytesValue(data), nil
	default:
		return NativeValue{}, nativeTypeError("Uint8Array: source must be a length, array, ArrayBuffer, or Uint8Array")
	}
}

func nativeNumberToUint8(value NativeValue) (byte, error) {
	if value.Kind != NativeNumber {
		return 0, nativeTypeError("Uint8Array: array elements must be numbers")
	}
	n := value.Number
	if math.IsNaN(n) || math.IsInf(n, 0) || n == 0 {
		return 0, nil
	}
	n = math.Trunc(n)
	n = math.Mod(n, 256)
	if n < 0 {
		n += 256
	}
	return byte(n), nil
}

func nativeBytesProperty(value NativeValue, property string) (NativeValue, bool, error) {
	if value.Kind != NativeUint8ArrayValue {
		return NativeValue{}, false, nil
	}
	if value.Bytes == nil {
		return NativeValue{}, true, nativeTypeError("invalid Uint8Array")
	}
	switch property {
	case "buffer":
		return nativeBytesBuffer(value), true, nil
	case "byteOffset":
		return numberValue(float64(value.Bytes.offset)), true, nil
	case "slice", "subarray", "set", "join":
		return nativeBuiltinValue("Uint8Array."+property, value), true, nil
	case "length", "byteLength":
		return NativeValue{Kind: NativeNumber, Number: float64(len(value.Bytes.data))}, true, nil
	default:
		return NativeValue{Kind: NativeUndefined}, true, nil
	}
}

func nativeBytesLoadIndex(value, index NativeValue) (NativeValue, bool, error) {
	if value.Kind != NativeUint8ArrayValue {
		return NativeValue{}, false, nil
	}
	if value.Bytes == nil {
		return NativeValue{}, true, nativeTypeError("invalid Uint8Array")
	}
	i, err := nativeArrayIndex(index)
	if err != nil {
		return NativeValue{}, true, err
	}
	if i < 0 || i >= len(value.Bytes.data) {
		return NativeValue{Kind: NativeUndefined}, true, nil
	}
	return NativeValue{Kind: NativeNumber, Number: float64(value.Bytes.data[i])}, true, nil
}

func nativeBytesStoreIndex(value, index, assigned NativeValue) (bool, error) {
	if value.Kind != NativeUint8ArrayValue {
		return false, nil
	}
	if value.Bytes == nil {
		return true, nativeTypeError("invalid Uint8Array")
	}
	i, err := nativeArrayIndex(index)
	if err != nil {
		return true, err
	}
	if i < 0 || i >= len(value.Bytes.data) {
		return true, nil
	}
	converted, err := nativeNumberToUint8(assigned)
	if err != nil {
		return true, err
	}
	value.Bytes.data[i] = converted
	return true, nil
}

func nativeBytesString(value NativeValue) string {
	if value.Bytes == nil || len(value.Bytes.data) == 0 {
		return ""
	}
	parts := make([]string, len(value.Bytes.data))
	for i, item := range value.Bytes.data {
		parts[i] = fmt.Sprintf("%d", item)
	}
	return strings.Join(parts, ",")
}

func nativeBytesSnapshot(value NativeValue, api string) ([]byte, error) {
	if value.Kind != NativeUint8ArrayValue || value.Bytes == nil {
		return nil, nativeTypeError("%s: data must be a Uint8Array", api)
	}
	return append([]byte(nil), value.Bytes.data...), nil
}

type nativeArrayBuffer struct{ data []byte }

func nativeBytesBuffer(value NativeValue) NativeValue {
	b := value.Bytes
	if b.buffer == nil {
		b.buffer = nativeBackedObject(&nativeArrayBuffer{data: b.data}).Object
	}
	return NativeValue{Kind: NativeObjectValue, Object: b.buffer}
}
func constructNativeArrayBuffer(args []NativeValue) (NativeValue, error) {
	n := nativeInteger(arg(args, 0))
	if n < 0 || n > nativeMaxArrayLength {
		return NativeValue{}, nativeRangeError("invalid or excessive ArrayBuffer length")
	}
	return nativeBackedObject(&nativeArrayBuffer{data: make([]byte, n)}), nil
}
func (f *nativeFrame) nativeBytesBuiltin(b *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	if b.name == "ArrayBuffer.isView" {
		return boolValue(arg(args, 0).Kind == NativeUint8ArrayValue), true, nil
	}
	if b.name == "ArrayBuffer.slice" && b.receiver.Kind == NativeObjectValue && b.receiver.Object != nil {
		buf := b.receiver.Object.data.(*nativeArrayBuffer)
		start := nativeSliceIndex(nativeIntegerArg(args, 0, 0), len(buf.data))
		end := nativeSliceIndex(nativeIntegerArg(args, 1, len(buf.data)), len(buf.data))
		if end < start {
			end = start
		}
		return nativeBackedObject(&nativeArrayBuffer{data: append([]byte(nil), buf.data[start:end]...)}), true, nil
	}
	if b.receiver.Kind != NativeUint8ArrayValue || b.receiver.Bytes == nil {
		return NativeValue{}, false, nil
	}
	bytes := b.receiver.Bytes
	switch b.name {
	case "Uint8Array.slice", "Uint8Array.subarray":
		start := nativeSliceIndex(nativeIntegerArg(args, 0, 0), len(bytes.data))
		end := nativeSliceIndex(nativeIntegerArg(args, 1, len(bytes.data)), len(bytes.data))
		if end < start {
			end = start
		}
		if b.name == "Uint8Array.slice" {
			return nativeBytesValue(append([]byte(nil), bytes.data[start:end]...)), true, nil
		}
		buf := nativeBytesBuffer(b.receiver)
		return NativeValue{Kind: NativeUint8ArrayValue, Bytes: &nativeBytes{data: bytes.data[start:end], offset: bytes.offset + start, buffer: buf.Object}}, true, nil
	case "Uint8Array.set":
		offset := nativeIntegerArg(args, 1, 0)
		values, err := nativeIterableValues([]NativeValue{arg(args, 0)})
		if err != nil {
			return NativeValue{}, true, err
		}
		if offset < 0 || offset > len(bytes.data) || len(values.Array.elements) > len(bytes.data)-offset {
			return NativeValue{}, true, nativeRangeError("Uint8Array.set outside view")
		}
		for i, v := range values.Array.elements {
			byteValue, err := nativeNumberToUint8(v)
			if err != nil {
				return NativeValue{}, true, err
			}
			bytes.data[offset+i] = byteValue
		}
		return NativeValue{}, true, nil
	case "Uint8Array.join":
		sep := ","
		if v := arg(args, 0); v.Kind != NativeUndefined {
			sep = nativeString(v)
		}
		parts := make([]string, len(bytes.data))
		for i, v := range bytes.data {
			parts[i] = fmt.Sprint(v)
		}
		return stringValue(strings.Join(parts, sep)), true, nil
	}
	return NativeValue{}, false, nil
}
