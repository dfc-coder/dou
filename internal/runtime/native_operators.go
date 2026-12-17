package runtime

import "math"

func nativeInt32(v NativeValue) int32 {
	n := nativeNumeric(v)
	if math.IsNaN(n) || math.IsInf(n, 0) || n == 0 {
		return 0
	}
	n = math.Mod(math.Trunc(n), 4294967296)
	if n < 0 {
		n += 4294967296
	}
	return int32(uint32(n))
}
func nativeLooseEqual(a, b NativeValue) bool {
	if a.Kind == b.Kind {
		return nativeStrictEqual(a, b)
	}
	if a.Kind == NativeNull && b.Kind == NativeUndefined || a.Kind == NativeUndefined && b.Kind == NativeNull {
		return true
	}
	if a.Kind == NativeBoolean {
		return nativeLooseEqual(numberValue(nativeNumeric(a)), b)
	}
	if b.Kind == NativeBoolean {
		return nativeLooseEqual(a, numberValue(nativeNumeric(b)))
	}
	if a.Kind == NativeNumber && b.Kind == NativeString || a.Kind == NativeString && b.Kind == NativeNumber {
		return nativeNumeric(a) == nativeNumeric(b)
	}
	if a.Kind == NativeArrayValue && (b.Kind == NativeString || b.Kind == NativeNumber) {
		return nativeLooseEqual(stringValue(nativeString(a)), b)
	}
	if b.Kind == NativeArrayValue && (a.Kind == NativeString || a.Kind == NativeNumber) {
		return nativeLooseEqual(a, stringValue(nativeString(b)))
	}
	return false
}
func nativeExtendedBinary(op string, a, b NativeValue) (NativeValue, error) {
	switch op {
	case "==":
		return boolValue(nativeLooseEqual(a, b)), nil
	case "!=":
		return boolValue(!nativeLooseEqual(a, b)), nil
	case "**":
		return numberValue(math.Pow(nativeNumeric(a), nativeNumeric(b))), nil
	case "&":
		return numberValue(float64(nativeInt32(a) & nativeInt32(b))), nil
	case "|":
		return numberValue(float64(nativeInt32(a) | nativeInt32(b))), nil
	case "^":
		return numberValue(float64(nativeInt32(a) ^ nativeInt32(b))), nil
	case "<<":
		return numberValue(float64(nativeInt32(a) << (uint32(nativeInt32(b)) & 31))), nil
	case ">>":
		return numberValue(float64(nativeInt32(a) >> (uint32(nativeInt32(b)) & 31))), nil
	case ">>>":
		return numberValue(float64(uint32(nativeInt32(a)) >> (uint32(nativeInt32(b)) & 31))), nil
	case "in":
		key := nativePropertyKey(a)
		switch b.Kind {
		case NativeObjectValue:
			if b.Object != nil {
				_, ok := b.Object.get(key)
				return boolValue(ok), nil
			}
		case NativeArrayValue:
			if b.Array != nil {
				if key == "length" {
					return boolValue(true), nil
				}
				if i, ok := nativeKeyIndex(key); ok {
					return boolValue(i < uint64(len(b.Array.elements))), nil
				}
				_, ok := nativeStandardProperty(b, key)
				return boolValue(ok), nil
			}
		}
		return NativeValue{}, nativeTypeError("right operand of in must be an object")
	}
	return NativeValue{}, nativeTypeError("unsupported operator %s", op)
}
func nativeDelete(args []NativeValue) (NativeValue, error) {
	obj, key := arg(args, 0), nativePropertyKey(arg(args, 1))
	if obj.Kind == NativeObjectValue && obj.Object != nil {
		o := obj.Object
		if _, ok := o.get(key); !ok {
			return boolValue(true), nil
		}
		if o.frozen {
			return NativeValue{}, nativeTypeError("cannot delete frozen property")
		}
		names := []string{}
		values := []NativeValue{}
		o.rangeValues(func(name string, value NativeValue) bool {
			if name != key {
				names = append(names, name)
				values = append(values, value)
			}
			return true
		})
		replacement := newNativeObjectOrdered(names, values)
		replacement.data = o.data
		*o = *replacement
		return boolValue(true), nil
	}
	// Sparse arrays require a hole representation, not an undefined value.
	return NativeValue{}, nativeTypeError("delete currently supports ordinary object properties")
}
