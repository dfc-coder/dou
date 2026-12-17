package runtime

import (
	"testing"
	"unsafe"

	"github.com/dfc-coder/dou/internal/module"
)

func TestB2LexicalLayoutSpecializesOwnedBindingsOnly(t *testing.T) {
	code := []module.NativeInstruction{
		{Op: module.NativeStoreLocal, Text: "local"},
		{Op: module.NativeLoadLocal, Text: "local"},
		{Op: module.NativeLoadLocal, Text: "captured"},
	}
	layout := newNativeSlotLayout([]string{"arg"}, code)

	if got := layout.index["arg"]; got != 0 {
		t.Fatalf("arg slot = %d, want 0", got)
	}
	if got := layout.index["local"]; got != 1 {
		t.Fatalf("local slot = %d, want 1", got)
	}
	if code[0].Count != 2 || code[1].Count != 2 {
		t.Fatalf("local instructions = %d/%d, want slot marker 2", code[0].Count, code[1].Count)
	}
	if code[2].Count != 0 {
		t.Fatalf("captured binding received local slot marker %d", code[2].Count)
	}
}

func TestB2ShapesAreSharedAcrossEquivalentObjects(t *testing.T) {
	first := newNativeObjectOrdered(
		[]string{"id", "name"},
		[]NativeValue{{Kind: NativeNumber, Number: 1}, {Kind: NativeString, String: "Ada"}},
	)
	second := newNativeObjectOrdered(
		[]string{"id", "name"},
		[]NativeValue{{Kind: NativeNumber, Number: 2}, {Kind: NativeString, String: "Grace"}},
	)
	if first.shape != second.shape {
		t.Fatal("equivalent objects do not share shape")
	}
	name, ok := second.get("name")
	if !ok || name.Kind != NativeString || name.String != "Grace" {
		t.Fatalf("name = %#v, %v", name, ok)
	}

	oldShape := first.shape
	first.set("active", NativeValue{Kind: NativeBoolean, Boolean: true})
	if first.shape == oldShape {
		t.Fatal("adding a property did not transition object shape")
	}
	if second.shape != oldShape {
		t.Fatal("shape transition mutated shared old shape")
	}

	third := newNativeObjectOrdered(
		[]string{"id", "name"},
		[]NativeValue{{Kind: NativeNumber, Number: 3}, {Kind: NativeString, String: "Lin"}},
	)
	third.set("active", NativeValue{Kind: NativeBoolean, Boolean: false})
	if third.shape != first.shape {
		t.Fatal("equivalent hidden-class transition was not reused")
	}
}

func TestB2ObjectSlotsUseFourByteValues(t *testing.T) {
	object := newNativeObjectOrdered(
		[]string{"id", "name", "active"},
		[]NativeValue{
			{Kind: NativeNumber, Number: 1},
			{Kind: NativeString, String: "Ada"},
			{Kind: NativeBoolean, Boolean: true},
		},
	)
	id, _ := object.compactSlot(0)
	active, _ := object.compactSlot(2)
	if got := unsafe.Sizeof(id); got != 4 {
		t.Fatalf("object slot size = %d, want 4", got)
	}
	if id.tag() != compactTagSmallInt {
		t.Fatalf("id tag = %d, want small integer", id.tag())
	}
	if active != compactSpecialValue(compactSpecialTrue) {
		t.Fatalf("active = %#x, want inline true", active)
	}
	if len(object.out) != 0 {
		t.Fatalf("small object allocated out-of-line slots: %d", len(object.out))
	}
}

func TestB2ObjectSpillsAfterInlineCapacity(t *testing.T) {
	names := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
	values := make([]NativeValue, len(names))
	for i := range values {
		values[i] = NativeValue{Kind: NativeNumber, Number: float64(i)}
	}
	object := newNativeObjectOrdered(names, values)
	if len(object.out) != len(names) {
		t.Fatalf("out-of-line slots = %d, want %d", len(object.out), len(names))
	}
	last, ok := object.get("i")
	if !ok || last.Kind != NativeNumber || last.Number != 8 {
		t.Fatalf("last property = %#v, %v", last, ok)
	}
}

func TestB2ObjectStableBoxedWritesReuseStorage(t *testing.T) {
	object := newNativeObjectOrdered(
		[]string{"name"},
		[]NativeValue{{Kind: NativeString, String: "Ada"}},
	)
	if len(object.heap.boxes) != 1 {
		t.Fatalf("initial compact heap boxes = %d, want 1", len(object.heap.boxes))
	}
	for i := 0; i < 1000; i++ {
		object.set("name", NativeValue{Kind: NativeString, String: "Grace"})
	}
	if got := len(object.heap.boxes); got != 1 {
		t.Fatalf("stable property writes grew compact heap to %d boxes, want 1", got)
	}
	name, ok := object.get("name")
	if !ok || name.String != "Grace" {
		t.Fatalf("name = %#v, %v", name, ok)
	}
}

func TestB2ShapeLookupUsesCanonicalIndex(t *testing.T) {
	shape := nativeShapeFor([]string{"id", "name", "active"})
	if slot, ok := shape.slot("name"); !ok || slot != 1 {
		t.Fatalf("shape.slot(name) = %d, %v; want 1, true", slot, ok)
	}
	if _, ok := shape.slot("missing"); ok {
		t.Fatal("shape.slot(missing) unexpectedly succeeded")
	}
}

func TestB2ValueSizeReport(t *testing.T) {
	nativeSize := unsafe.Sizeof(NativeValue{})
	compactSize := unsafe.Sizeof(Value(0))
	if compactSize != 4 {
		t.Fatalf("compact Value size = %d, want 4", compactSize)
	}
	t.Logf("NativeValue=%d bytes Value=%d bytes density=%.1fx", nativeSize, compactSize, float64(nativeSize)/float64(compactSize))
}
