package runtime

import "github.com/dfc-coder/dou/internal/module"

type nativeSlotLayout struct {
	names []string
	index map[string]int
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
		case module.NativeLoadLocal, module.NativeStoreLocal, module.NativeAssignLocal, module.NativeBindCaught:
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
	e.slots = make([]NativeValue, len(layout.names))
	for i := range e.slots {
		e.slots[i] = NativeValue{Kind: NativeUndefined}
	}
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
