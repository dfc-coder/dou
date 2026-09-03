package runtime

import (
	"fmt"
	"math"
	"strings"
)

type nativeBytes struct {
	data []byte
}

var nativeEmptyBytes = &nativeBytes{}

func nativeBytesValue(data []byte) NativeValue {
	if len(data) == 0 {
		return NativeValue{Kind: NativeUint8ArrayValue, Bytes: nativeEmptyBytes}
	}
	return NativeValue{Kind: NativeUint8ArrayValue, Bytes: &nativeBytes{data: data}}
}

func constructNativeUint8Array(args []NativeValue) (NativeValue, error) {
	if len(args) == 0 || args[0].Kind == NativeUndefined {
		return nativeBytesValue(nil), nil
	}

	source := args[0]
	switch source.Kind {
	case NativeNumber:
		if math.IsNaN(source.Number) || math.IsInf(source.Number, 0) || source.Number < 0 || math.Trunc(source.Number) != source.Number {
			return NativeValue{}, nativeRangeError("Uint8Array: length must be a non-negative finite integer")
		}
		maxInt := int(^uint(0) >> 1)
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
		return NativeValue{}, nativeTypeError("Uint8Array: source must be a length, array, or Uint8Array")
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
