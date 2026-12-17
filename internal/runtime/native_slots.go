package runtime

import "github.com/dfc-coder/dou/internal/module"

type nativeSlotLayout struct {
	names []string
	index map[string]int
	// Call-frame slots, -1 when absent. Resolved once per function so a call
	// binds parameters by index instead of hashing names.
	paramSlots    []int
	thisSlot      int
	argumentsSlot int
	restArgsSlot  int
}

// newNativeFunctionLayout builds the slot layout for a function: parameters,
// `this` (not for arrows) and the arguments object only when some code
// reachable from the function reads it.
func newNativeFunctionLayout(m *module.NativeModule, fn *module.NativeFunction) *nativeSlotLayout {
	uses := usesArguments(m, fn.Code, map[int]bool{})
	initial := append([]string(nil), fn.Params...)
	if !fn.LexicalThis {
		initial = append(initial, "this")
	}
	if uses {
		initial = append(initial, "__dou_arguments")
		if !fn.LexicalThis {
			initial = append(initial, "arguments")
		}
	}
	layout := newNativeSlotLayout(initial, fn.Code)
	layout.paramSlots = make([]int, len(fn.Params))
	for i, name := range fn.Params {
		layout.paramSlots[i] = layout.index[name]
	}
	layout.thisSlot, layout.argumentsSlot, layout.restArgsSlot = -1, -1, -1
	if !fn.LexicalThis {
		layout.thisSlot = layout.index["this"]
	}
	if uses {
		layout.restArgsSlot = layout.index["__dou_arguments"]
		if !fn.LexicalThis {
			layout.argumentsSlot = layout.index["arguments"]
		}
	}
	return layout
}

// usesArguments reports whether code, or any function or class method created
// by it, mentions `arguments` or the internal rest-parameter source. It is
// conservative: an arrow function reads its enclosing function's arguments, so
// nested functions count.
func usesArguments(m *module.NativeModule, code []module.NativeInstruction, seen map[int]bool) bool {
	for i := range code {
		ins := &code[i]
		switch ins.Op {
		case module.NativeMakeFunction:
			if ins.Index >= 0 && ins.Index < len(m.Functions) && !seen[ins.Index] {
				seen[ins.Index] = true
				if usesArguments(m, m.Functions[ins.Index].Code, seen) {
					return true
				}
			}
		case module.NativeMakeClass:
			if ins.Index < 0 || ins.Index >= len(m.Classes) {
				continue
			}
			for _, method := range m.Classes[ins.Index].StaticMethods {
				if method.Function >= 0 && method.Function < len(m.Functions) && !seen[method.Function] {
					seen[method.Function] = true
					if usesArguments(m, m.Functions[method.Function].Code, seen) {
						return true
					}
				}
			}
		}
		if ins.Text == "arguments" || ins.Text == "__dou_arguments" {
			return true
		}
	}
	return false
}

// functionLayout returns the cached layout of fn. The VM has a single owner
// goroutine, so the cache needs no lock.
func (r *nativeRuntime) functionLayout(m *module.NativeModule, fn *module.NativeFunction) *nativeSlotLayout {
	if layout, ok := r.layouts[fn]; ok {
		return layout
	}
	layout := newNativeFunctionLayout(m, fn)
	if r.layouts == nil {
		r.layouts = make(map[*module.NativeFunction]*nativeSlotLayout)
	}
	r.layouts[fn] = layout
	return layout
}

// newCallEnv creates the environment of a function call with parameters, `this`
// and (when used) `arguments` bound by slot index.
func (r *nativeRuntime) newCallEnv(fn *nativeFunction, args []NativeValue, receiver NativeValue) *nativeEnv {
	layout := fn.layout
	env := newCallScope(fn.closure, layout)
	for i, slot := range layout.paramSlots {
		if i < len(args) {
			env.slots[slot] = args[i]
		} else {
			env.slots[slot] = NativeValue{Kind: NativeUndefined}
		}
	}
	if layout.thisSlot >= 0 {
		env.slots[layout.thisSlot] = receiver
	}
	if layout.restArgsSlot >= 0 {
		arguments := nativeArgumentsValue(args)
		env.slots[layout.restArgsSlot] = arguments
		if layout.argumentsSlot >= 0 {
			env.slots[layout.argumentsSlot] = arguments
		}
	}
	return env
}

func newNativeSlotLayout(initial []string, code []module.NativeInstruction) *nativeSlotLayout {
	layout := &nativeSlotLayout{index: make(map[string]int)}
	add := func(name string) {
		if name == "" {
			return
		}
		if _, exists := layout.index[name]; exists {
			return
		}
		layout.index[name] = len(layout.names)
		layout.names = append(layout.names, name)
	}
	for _, name := range initial {
		add(name)
	}
	scopedNames := make(map[string]bool)
	for _, ins := range code {
		if ins.Op == module.NativeEnterScope {
			for _, name := range ins.Names {
				scopedNames[name] = true
			}
		}
	}
	for _, ins := range code {
		switch ins.Op {
		case module.NativeStoreLocal, module.NativeStoreVar, module.NativeBindCaught:
			if !scopedNames[ins.Text] {
				add(ins.Text)
			}
		}
	}
	for i := range code {
		switch code[i].Op {
		case module.NativeLoadLocal, module.NativeStoreLocal, module.NativeAssignLocal, module.NativeUpdateLocal, module.NativeBindCaught:
			if slot, ok := layout.index[code[i].Text]; ok {
				// Count is unused by lexical instructions. Zero means slow-path
				// lookup; slot+1 keeps slot zero representable.
				code[i].Count = slot + 1
			}
		}
	}
	return layout
}

func (e *nativeEnv) applySlotLayout(layout *nativeSlotLayout) {
	if layout == nil {
		return
	}
	e.slotNames = layout.index
	e.slots = make([]NativeValue, len(layout.names)) // zero value is undefined
}

func (e *nativeEnv) getSlot(index int) (NativeValue, bool) {
	if e == nil || index < 0 || index >= len(e.slots) {
		return NativeValue{}, false
	}
	return e.slots[index], true
}

func (e *nativeEnv) setSlot(index int, value NativeValue) bool {
	if e == nil || index < 0 || index >= len(e.slots) {
		return false
	}
	e.slots[index] = value
	return true
}

// Environments with few slots are allocated together with their slots, so a
// typical call costs one allocation instead of two.
type nativeEnv2 struct {
	nativeEnv
	arr [2]NativeValue
}

type nativeEnv4 struct {
	nativeEnv
	arr [4]NativeValue
}

type nativeEnv8 struct {
	nativeEnv
	arr [8]NativeValue
}

// newCallScope returns an environment whose slots are all undefined (the zero
// value of NativeValue).
func newCallScope(parent *nativeEnv, layout *nativeSlotLayout) *nativeEnv {
	n := len(layout.names)
	var env *nativeEnv
	switch {
	case n <= 2:
		s := &nativeEnv2{}
		env = &s.nativeEnv
		env.slots = s.arr[:n]
	case n <= 4:
		s := &nativeEnv4{}
		env = &s.nativeEnv
		env.slots = s.arr[:n]
	case n <= 8:
		s := &nativeEnv8{}
		env = &s.nativeEnv
		env.slots = s.arr[:n]
	default:
		env = &nativeEnv{slots: make([]NativeValue, n)}
	}
	env.parent = parent
	env.slotNames = layout.index
	return env
}
