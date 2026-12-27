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
func nativeExtendedBinary(op string, a, b NativeValue) (NativeValue, error) {
	switch op {
	case "**":
		return numberValue(nativeExponentiate(nativeNumeric(a), nativeNumeric(b))), nil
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
				return boolValue(b.Object.hasProperty(key)), nil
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
		desc, ok := nativeOwnDescriptor(o, key)
		if !ok {
			return boolValue(true), nil
		}
		if !desc.configurable {
			return NativeValue{}, nativeTypeError("cannot delete non-configurable property")
		}
		names := []string{}
		values := []NativeValue{}
		if o.shape != nil {
			for i, name := range o.shape.names {
				if name != key {
					value, _ := o.getSlot(i)
					names = append(names, name)
					values = append(values, value)
				}
			}
		}
		replacement := newNativeObjectOrdered(names, values)
		replacement.data = o.data
		replacement.properties = o.properties
		if props := replacement.properties; props != nil {
			delete(props.accessors, key)
			delete(props.nonEnumerable, key)
			delete(props.nonWritable, key)
			delete(props.nonConfigurable, key)
		}
		*o = *replacement
		return boolValue(true), nil
	}
	// Sparse arrays require a hole representation, not an undefined value.
	return NativeValue{}, nativeTypeError("delete currently supports ordinary object properties")
}
