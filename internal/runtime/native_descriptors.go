package runtime

import "math"

// Descriptor metadata is allocated only for objects whose attributes differ
// from ordinary assignment. The compact object storage remains authoritative
// for property values.
type nativePropertyDescriptor struct {
	value, getter, setter              NativeValue
	writable, enumerable, configurable bool
	accessor                           bool
}

type nativeDescriptorFields struct {
	descriptor                                                nativePropertyDescriptor
	value, writable, enumerable, configurable, getter, setter bool
}

func nativeFlag(values map[string]struct{}, key string) bool {
	_, ok := values[key]
	return ok
}

func nativeSetFlag(values *map[string]struct{}, key string, enabled bool) {
	if !enabled {
		delete(*values, key)
		return
	}
	if *values == nil {
		*values = make(map[string]struct{})
	}
	(*values)[key] = struct{}{}
}

func nativeOwnDescriptor(object *nativeObject, key string) (nativePropertyDescriptor, bool) {
	if object == nil {
		return nativePropertyDescriptor{}, false
	}
	value, exists := object.get(key)
	desc := nativePropertyDescriptor{value: value, writable: !object.frozen, enumerable: true, configurable: !object.frozen}
	if props := object.properties; props != nil {
		desc.writable = desc.writable && !nativeFlag(props.nonWritable, key)
		desc.enumerable = !nativeFlag(props.nonEnumerable, key)
		desc.configurable = desc.configurable && !nativeFlag(props.nonConfigurable, key)
		if accessor, ok := props.accessors[key]; ok {
			desc.accessor = true
			desc.getter, desc.setter = accessor.getter, accessor.setter
			exists = true
		}
	}
	return desc, exists
}

func nativeSameValue(a, b NativeValue) bool {
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == NativeNumber {
		if math.IsNaN(a.Number) && math.IsNaN(b.Number) {
			return true
		}
		if a.Number == 0 && b.Number == 0 {
			return math.Signbit(a.Number) == math.Signbit(b.Number)
		}
	}
	return nativeStrictEqual(a, b)
}

// Read descriptor fields in specification order. Inherited fields and getter
// side effects are observed by the usual property access path.
func (f *nativeFrame) readNativeDescriptor(value NativeValue) (nativeDescriptorFields, error) {
	var fields nativeDescriptorFields
	if value.Kind != NativeObjectValue || value.Object == nil {
		return fields, nativeTypeError("property descriptor must be an object")
	}
	for _, name := range []string{"enumerable", "configurable", "value", "writable", "get", "set"} {
		if !value.Object.hasProperty(name) {
			continue
		}
		item, err := f.loadProperty(value, name)
		if err != nil {
			return fields, err
		}
		switch name {
		case "enumerable":
			fields.enumerable = true
			fields.descriptor.enumerable = nativeTruthy(item)
		case "configurable":
			fields.configurable = true
			fields.descriptor.configurable = nativeTruthy(item)
		case "value":
			fields.value = true
			fields.descriptor.value = item
		case "writable":
			fields.writable = true
			fields.descriptor.writable = nativeTruthy(item)
		case "get", "set":
			if item.Kind != NativeUndefined && !nativeCallable(item) {
				return fields, nativeTypeError("invalid property accessor")
			}
			if name == "get" {
				fields.getter = true
				fields.descriptor.getter = item
			} else {
				fields.setter = true
				fields.descriptor.setter = item
			}
		}
	}
	if (fields.getter || fields.setter) && (fields.value || fields.writable) {
		return fields, nativeTypeError("invalid mixed property descriptor")
	}
	return fields, nil
}

func (f *nativeFrame) nativeDefineProperty(args []NativeValue) (NativeValue, error) {
	target := arg(args, 0)
	if target.Kind != NativeObjectValue || target.Object == nil {
		return NativeValue{}, nativeTypeError("Object.defineProperty requires an ordinary object")
	}
	key, err := f.toPropertyKey(arg(args, 1))
	if err != nil {
		return NativeValue{}, err
	}
	fields, err := f.readNativeDescriptor(arg(args, 2))
	if err != nil {
		return NativeValue{}, err
	}
	object := target.Object
	current, exists := nativeOwnDescriptor(object, key)
	data := fields.value || fields.writable
	accessor := fields.getter || fields.setter
	next := current
	if !exists {
		if object.frozen {
			return NativeValue{}, nativeTypeError("cannot define property on frozen object")
		}
		next = nativePropertyDescriptor{accessor: accessor}
	} else if (data && current.accessor) || (accessor && !current.accessor) {
		if !current.configurable {
			return NativeValue{}, nativeTypeError("cannot redefine non-configurable property")
		}
		next = nativePropertyDescriptor{
			accessor: accessor, enumerable: current.enumerable, configurable: current.configurable,
		}
	}
	if exists && !current.configurable {
		d := fields.descriptor
		if fields.configurable && d.configurable ||
			fields.enumerable && d.enumerable != current.enumerable ||
			!current.accessor && !current.writable && (fields.writable && d.writable || fields.value && !nativeSameValue(d.value, current.value)) ||
			current.accessor && (fields.getter && !nativeSameValue(d.getter, current.getter) || fields.setter && !nativeSameValue(d.setter, current.setter)) {
			return NativeValue{}, nativeTypeError("cannot redefine non-configurable property")
		}
	}
	d := fields.descriptor
	if fields.value {
		next.value = d.value
	}
	if fields.writable {
		next.writable = d.writable
	}
	if fields.enumerable {
		next.enumerable = d.enumerable
	}
	if fields.configurable {
		next.configurable = d.configurable
	}
	if fields.getter {
		next.getter = d.getter
	}
	if fields.setter {
		next.setter = d.setter
	}
	if object.properties == nil {
		object.properties = &nativeObjectProperties{}
	}
	props := object.properties
	if next.accessor {
		if props.accessors == nil {
			props.accessors = make(map[string]nativeAccessor)
		}
		props.accessors[key] = nativeAccessor{getter: next.getter, setter: next.setter}
		object.set(key, NativeValue{})
	} else {
		delete(props.accessors, key)
		object.set(key, next.value)
	}
	nativeSetFlag(&props.nonEnumerable, key, !next.enumerable)
	nativeSetFlag(&props.nonWritable, key, !next.accessor && !next.writable)
	nativeSetFlag(&props.nonConfigurable, key, !next.configurable)
	return target, nil
}

func (f *nativeFrame) nativeGetOwnPropertyDescriptor(args []NativeValue) (NativeValue, error) {
	target := arg(args, 0)
	if target.Kind != NativeObjectValue || target.Object == nil {
		return NativeValue{}, nativeTypeError("Object.getOwnPropertyDescriptor currently requires an ordinary object")
	}
	key, err := f.toPropertyKey(arg(args, 1))
	if err != nil {
		return NativeValue{}, err
	}
	desc, exists := nativeOwnDescriptor(target.Object, key)
	if !exists {
		return NativeValue{}, nil
	}
	var names []string
	var values []NativeValue
	if desc.accessor {
		names = []string{"get", "set", "enumerable", "configurable"}
		values = []NativeValue{desc.getter, desc.setter, boolValue(desc.enumerable), boolValue(desc.configurable)}
	} else {
		names = []string{"value", "writable", "enumerable", "configurable"}
		values = []NativeValue{desc.value, boolValue(desc.writable), boolValue(desc.enumerable), boolValue(desc.configurable)}
	}
	return NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered(names, values)}, nil
}
