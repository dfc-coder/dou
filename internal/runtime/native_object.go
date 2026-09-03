package runtime

import (
	"sort"
	"strconv"
	"strings"
	"sync"
)

type nativeShape struct {
	names []string
	index map[string]int
}

type nativeObject struct {
	shape *nativeShape
	slots []NativeValue
}

var nativeShapeCache sync.Map

func nativeShapeKey(names []string) string {
	var builder strings.Builder
	for _, name := range names {
		builder.WriteString(strconv.Itoa(len(name)))
		builder.WriteByte(':')
		builder.WriteString(name)
		builder.WriteByte(';')
	}
	return builder.String()
}

func nativeShapeFor(names []string) *nativeShape {
	key := nativeShapeKey(names)
	if cached, ok := nativeShapeCache.Load(key); ok {
		return cached.(*nativeShape)
	}
	index := make(map[string]int, len(names))
	ownedNames := append([]string(nil), names...)
	for i, name := range ownedNames {
		index[name] = i
	}
	shape := &nativeShape{names: ownedNames, index: index}
	actual, _ := nativeShapeCache.LoadOrStore(key, shape)
	return actual.(*nativeShape)
}

func newNativeObject(entries map[string]NativeValue) *nativeObject {
	if len(entries) == 0 {
		return &nativeObject{shape: nativeShapeFor(nil)}
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	values := make([]NativeValue, len(names))
	for i, name := range names {
		values[i] = entries[name]
	}
	return newNativeObjectOrdered(names, values)
}

func newNativeObjectOrdered(names []string, values []NativeValue) *nativeObject {
	if len(names) != len(values) {
		panic("native runtime: object shape/value length mismatch")
	}
	return &nativeObject{
		shape: nativeShapeFor(names),
		slots: append([]NativeValue(nil), values...),
	}
}

func nativeObjectValue(entries map[string]NativeValue) NativeValue {
	return NativeValue{Kind: NativeObjectValue, Object: newNativeObject(entries)}
}

func (o *nativeObject) get(name string) (NativeValue, bool) {
	if o == nil || o.shape == nil {
		return NativeValue{}, false
	}
	index, ok := o.shape.index[name]
	if !ok || index < 0 || index >= len(o.slots) {
		return NativeValue{}, false
	}
	return o.slots[index], true
}

func (o *nativeObject) set(name string, value NativeValue) {
	if o == nil {
		return
	}
	if o.shape != nil {
		if index, ok := o.shape.index[name]; ok {
			o.slots[index] = value
			return
		}
	}

	names := make([]string, 0, len(o.slots)+1)
	if o.shape != nil {
		names = append(names, o.shape.names...)
	}
	names = append(names, name)
	o.shape = nativeShapeFor(names)
	o.slots = append(o.slots, value)
}

func (o *nativeObject) len() int {
	if o == nil {
		return 0
	}
	return len(o.slots)
}

func (o *nativeObject) rangeValues(fn func(string, NativeValue) bool) {
	if o == nil || o.shape == nil {
		return
	}
	for i, name := range o.shape.names {
		if i >= len(o.slots) || !fn(name, o.slots[i]) {
			return
		}
	}
}
