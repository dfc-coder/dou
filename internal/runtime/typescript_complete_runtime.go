package runtime

import "strconv"

func nativeArgumentsValue(args []NativeValue) NativeValue {
	values := append([]NativeValue(nil), args...)
	return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: values}}
}

func (f *nativeFrame) nativeApply(args []NativeValue) (NativeValue, error) {
	if len(args) != 2 {
		return NativeValue{}, nativeTypeError("internal apply requires callee and argument array")
	}
	if args[1].Kind != NativeArrayValue || args[1].Array == nil {
		return NativeValue{}, nativeTypeError("internal apply arguments must be an array")
	}
	values := append([]NativeValue(nil), args[1].Array.elements...)
	return f.call(args[0], values)
}

func nativeObjectAssign(args []NativeValue) (NativeValue, error) {
	if len(args) == 0 || args[0].Kind != NativeObjectValue || args[0].Object == nil {
		return NativeValue{}, nativeTypeError("Object.assign target must be an object")
	}
	target := args[0]
	for _, source := range args[1:] {
		switch source.Kind {
		case NativeUndefined, NativeNull:
			continue
		case NativeObjectValue:
			if source.Object == nil {
				continue
			}
			source.Object.rangeValues(func(name string, value NativeValue) bool {
				if len(name) < 2 || name[:2] != "__" {
					target.Object.set(name, value)
				}
				return true
			})
		case NativeArrayValue:
			if source.Array == nil {
				continue
			}
			for i, value := range source.Array.elements {
				target.Object.set(strconv.Itoa(i), value)
			}
		case NativeString:
			for i, value := range []rune(source.String) {
				target.Object.set(strconv.Itoa(i), NativeValue{Kind: NativeString, String: string(value)})
			}
		case NativeUint8ArrayValue:
			if source.Bytes == nil {
				continue
			}
			for i, value := range source.Bytes.data {
				target.Object.set(strconv.Itoa(i), NativeValue{Kind: NativeNumber, Number: float64(value)})
			}
		default:
			continue
		}
	}
	return target, nil
}
