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
}

func TestB2ValueSizeReport(t *testing.T) {
	nativeSize := unsafe.Sizeof(NativeValue{})
	compactSize := unsafe.Sizeof(Value(0))
	if compactSize != 4 {
		t.Fatalf("compact Value size = %d, want 4", compactSize)
	}
	t.Logf("NativeValue=%d bytes Value=%d bytes density=%.1fx", nativeSize, compactSize, float64(nativeSize)/float64(compactSize))
}
