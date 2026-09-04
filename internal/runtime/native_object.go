package runtime

import (
	"sort"
	"sync"
	"sync/atomic"
)

type nativeShape struct {
	id    uint32
	names []string
	index map[string]int
}

type nativeShapeSignature struct {
	hash  uint64
	count uint32
}

type nativeShapeTransitionKey struct {
	shapeID uint32
	name    string
}

type nativeObject struct {
	shape *nativeShape
	slots []Value
	heap  compactHeap
}

var (
	nativeNextShapeID uint32
	nativeShapeStore  = struct {
		sync.RWMutex
		buckets map[nativeShapeSignature][]*nativeShape
	}{buckets: make(map[nativeShapeSignature][]*nativeShape)}
	nativeShapeTransitions sync.Map
)

func nativeShapeHash(names []string) nativeShapeSignature {
	// Allocation-free FNV-1a signature. Hash collisions are resolved by exact
	// name comparison before a shape is reused, so this is only an index key.
	const (
		offset64 = uint64(1469598103934665603)
		prime64  = uint64(1099511628211)
	)
	hash := offset64
	for _, name := range names {
		for i := 0; i < len(name); i++ {
			hash ^= uint64(name[i])
			hash *= prime64
		}
		hash ^= 0xff
		hash *= prime64
	}
	return nativeShapeSignature{hash: hash, count: uint32(len(names))}
}

func nativeShapeNamesEqual(shape *nativeShape, names []string) bool {
	if shape == nil || len(shape.names) != len(names) {
		return false
	}
	for i, name := range names {
		if shape.names[i] != name {
			return false
		}
	}
	return true
}

func nativeShapeFor(names []string) *nativeShape {
	signature := nativeShapeHash(names)

	nativeShapeStore.RLock()
	for _, shape := range nativeShapeStore.buckets[signature] {
		if nativeShapeNamesEqual(shape, names) {
			nativeShapeStore.RUnlock()
			return shape
		}
	}
	nativeShapeStore.RUnlock()

	ownedNames := append([]string(nil), names...)
	index := make(map[string]int, len(ownedNames))
	for i, name := range ownedNames {
		index[name] = i
	}
	shape := &nativeShape{
		id:    atomic.AddUint32(&nativeNextShapeID, 1),
		names: ownedNames,
		index: index,
	}

	nativeShapeStore.Lock()
	defer nativeShapeStore.Unlock()
	// Recheck after taking the write lock. Shape construction is rare and this
	// keeps equivalent layouts canonical under concurrent runtime creation.
	for _, existing := range nativeShapeStore.buckets[signature] {
		if nativeShapeNamesEqual(existing, names) {
			return existing
		}
	}
	nativeShapeStore.buckets[signature] = append(nativeShapeStore.buckets[signature], shape)
	return shape
}

func (s *nativeShape) slot(name string) (int, bool) {
	if s == nil {
		return 0, false
	}
	// The miss path uses Go's optimized string hash table. Hot property sites
	// are intended to resolve to a shape/slot pair and bypass this lookup.
	index, ok := s.index[name]
	return index, ok
}

func (s *nativeShape) transition(name string) *nativeShape {
	if s == nil {
		return nativeShapeFor([]string{name})
	}
	key := nativeShapeTransitionKey{shapeID: s.id, name: name}
	if cached, ok := nativeShapeTransitions.Load(key); ok {
		return cached.(*nativeShape)
	}
	names := make([]string, len(s.names)+1)
	copy(names, s.names)
	names[len(s.names)] = name
	next := nativeShapeFor(names)
	actual, _ := nativeShapeTransitions.LoadOrStore(key, next)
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
	object := &nativeObject{
		shape: nativeShapeFor(names),
		slots: make([]Value, len(values)),
	}

	boxed := 0
	for _, value := range values {
		if _, immediate := compactImmediate(value); !immediate {
			boxed++
		}
	}
	if boxed > 0 {
		object.heap.boxes = make([]compactBox, 0, boxed)
	}

	for i, value := range values {
		compact, err := object.heap.encode(value)
		if err != nil {
			panic(err)
		}
		object.slots[i] = compact
	}
	return object
}

func nativeObjectValue(entries map[string]NativeValue) NativeValue {
	return NativeValue{Kind: NativeObjectValue, Object: newNativeObject(entries)}
}

func (o *nativeObject) get(name string) (NativeValue, bool) {
	if o == nil || o.shape == nil {
		return NativeValue{}, false
	}
	index, ok := o.shape.slot(name)
	if !ok {
		return NativeValue{}, false
	}
	return o.getSlot(index)
}

func (o *nativeObject) getSlot(index int) (NativeValue, bool) {
	if o == nil || index < 0 || index >= len(o.slots) {
		return NativeValue{}, false
	}
	return decodeCompactOwned(&o.heap, o.slots[index])
}

func (o *nativeObject) set(name string, value NativeValue) {
	if o == nil {
		return
	}
	if o.shape != nil {
		if index, ok := o.shape.slot(name); ok {
			compact, err := o.heap.replace(o.slots[index], value)
			if err != nil {
				panic(err)
			}
			o.slots[index] = compact
			return
		}
	}

	compact, err := o.heap.encode(value)
	if err != nil {
		panic(err)
	}
	o.shape = o.shape.transition(name)
	o.slots = append(o.slots, compact)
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
		if i >= len(o.slots) {
			return
		}
		value, ok := decodeCompactOwned(&o.heap, o.slots[i])
		if !ok || !fn(name, value) {
			return
		}
	}
}
