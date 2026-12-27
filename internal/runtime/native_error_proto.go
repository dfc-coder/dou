package runtime

import "sync"

var nativeErrorPrototypes struct {
	sync.Once
	values map[string]*nativeObject
}

func isNativeErrorFamily(name string) bool {
	switch name {
	case "Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError":
		return true
	default:
		return false
	}
}

func nativeErrorPrototype(name string) *nativeObject {
	nativeErrorPrototypes.Do(func() {
		nativeErrorPrototypes.values = make(map[string]*nativeObject)
		for _, family := range []string{"Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError"} {
			prototype := nativeObjectValue(nil).Object
			prototype.data = &nativeErrorPrototypeFamily{name: family}
			prototype.set("name", stringValue(family))
			prototype.set("toString", NativeValue{Kind: NativeBuiltinValue, Builtin: &nativeBuiltin{name: "Error.prototype.toString"}})
			if prototype.properties == nil {
				prototype.properties = &nativeObjectProperties{}
			}
			prototype.properties.nonEnumerable = map[string]struct{}{"name": {}, "toString": {}}
			nativeErrorPrototypes.values[family] = prototype
		}
	})
	return nativeErrorPrototypes.values[name]
}

type nativeErrorPrototypeFamily struct {
	name string
}

func nativeErrorFamily(value NativeValue) string {
	if value.Kind != NativeObjectValue || value.Object == nil {
		return ""
	}
	for current := value.Object; current != nil; current = current.prototype() {
		if family, ok := current.data.(*nativeErrorPrototypeFamily); ok {
			return family.name
		}
	}
	return ""
}

func nativeErrorString(value NativeValue, family string) string {
	name := family
	if value.Object != nil {
		if ownName, ok := value.Object.get("name"); ok {
			name = nativeString(ownName)
		}
	}
	message := ""
	if value.Object != nil {
		if ownMessage, ok := value.Object.get("message"); ok {
			message = nativeString(ownMessage)
		}
	}
	if name == "" {
		return message
	}
	if message == "" {
		return name
	}
	return name + ": " + message
}
