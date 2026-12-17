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

func (f *nativeFrame) nativeObjectAssign(args []NativeValue) (NativeValue, error) {
	if len(args) == 0 || args[0].Kind != NativeObjectValue || args[0].Object == nil {
		return NativeValue{}, nativeTypeError("Object.assign target must be an object")
	}
	target := args[0]
	if target.Object.frozen {
		return NativeValue{}, nativeTypeError("cannot assign to frozen object")
	}
	for _, source := range args[1:] {
		switch source.Kind {
		case NativeUndefined, NativeNull:
			continue
		case NativeObjectValue:
			if source.Object == nil {
				continue
			}
			var copyErr error
			source.Object.rangeValues(func(name string, _ NativeValue) bool {
				if nativeInternalProperty(name) {
					return true
				}
				value, err := f.loadProperty(source, name)
				if err != nil {
					copyErr = err
					return false
				}
				if err := f.storeProperty(target, name, value); err != nil {
					copyErr = err
					return false
				}
				return true
			})
			if copyErr != nil {
				return NativeValue{}, copyErr
			}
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

func nativeIterableValues(args []NativeValue) (NativeValue, error) {
	if len(args) != 1 {
		return NativeValue{}, nativeTypeError("internal values materializer requires one value")
	}
	value := args[0]
	if items, ok := nativeCollectionIterable(value); ok {
		return arrayValue(items), nil
	}
	var elements []NativeValue
	switch value.Kind {
	case NativeArrayValue:
		if value.Array != nil {
			elements = append(elements, value.Array.elements...)
		}
	case NativeString:
		for _, item := range []rune(value.String) {
			elements = append(elements, NativeValue{Kind: NativeString, String: string(item)})
		}
	case NativeUint8ArrayValue:
		if value.Bytes != nil {
			elements = make([]NativeValue, len(value.Bytes.data))
			for i, item := range value.Bytes.data {
				elements[i] = NativeValue{Kind: NativeNumber, Number: float64(item)}
			}
		}
	default:
		return NativeValue{}, nativeTypeError("value is not iterable")
	}
	return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: elements}}, nil
}

func nativeEnumerableKeys(args []NativeValue) (NativeValue, error) {
	if len(args) != 1 {
		return NativeValue{}, nativeTypeError("internal keys materializer requires one value")
	}
	value := args[0]
	keys := make([]NativeValue, 0)
	switch value.Kind {
	case NativeObjectValue:
		if value.Object != nil {
			value.Object.rangeValues(func(name string, _ NativeValue) bool {
				if !nativeInternalProperty(name) {
					keys = append(keys, NativeValue{Kind: NativeString, String: name})
				}
				return true
			})
		}
	case NativeArrayValue:
		if value.Array != nil {
			keys = make([]NativeValue, len(value.Array.elements))
			for i := range value.Array.elements {
				keys[i] = NativeValue{Kind: NativeString, String: strconv.Itoa(i)}
			}
		}
	case NativeString:
		for i := range []rune(value.String) {
			keys = append(keys, NativeValue{Kind: NativeString, String: strconv.Itoa(i)})
		}
	case NativeUint8ArrayValue:
		if value.Bytes != nil {
			keys = make([]NativeValue, len(value.Bytes.data))
			for i := range value.Bytes.data {
				keys[i] = NativeValue{Kind: NativeString, String: strconv.Itoa(i)}
			}
		}
	case NativeUndefined, NativeNull:
		return NativeValue{}, nativeTypeError("cannot enumerate null or undefined")
	}
	return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: keys}}, nil
}

func nativeInternalProperty(name string) bool {
	return name == "__boxedType" || name == "__boxedValue" || name == "__webType"
}
func (f *nativeFrame) nativeObjectRest(args []NativeValue) (NativeValue, error) {
	source := arg(args, 0)
	keys, err := f.nativeObjectBuiltin("Object.keys", []NativeValue{source})
	if err != nil {
		return NativeValue{}, err
	}
	excluded := map[string]bool{}
	for _, k := range args[1:] {
		excluded[nativePropertyKey(k)] = true
	}
	out := nativeObjectValue(nil)
	for _, key := range keys.Array.elements {
		if excluded[key.String] {
			continue
		}
		var v NativeValue
		if source.Kind == NativeObjectValue {
			v, _ = source.Object.get(key.String)
		} else {
			v, err = f.loadIndex(source, numberValue(nativeNumeric(key)))
			if err != nil {
				return NativeValue{}, err
			}
		}
		out.Object.set(key.String, v)
	}
	return out, nil
}
