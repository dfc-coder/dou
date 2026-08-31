package runtime

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func TestDouFSRejectsInvalidArgumentsBeforeRun(t *testing.T) {
	tests := []struct {
		name string
		call func(*Runtime)
	}{
		{
			name: "read number path",
			call: func(r *Runtime) {
				r.readText(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue(42)}})
			},
		},
		{
			name: "read boxed path",
			call: func(r *Runtime) {
				boxed, err := r.vm.RunString(`new String("input.txt")`)
				if err != nil {
					t.Fatal(err)
				}
				r.readText(goja.FunctionCall{Arguments: []goja.Value{boxed}})
			},
		},
		{
			name: "read missing path",
			call: func(r *Runtime) {
				r.readText(goja.FunctionCall{})
			},
		},
		{
			name: "write number path",
			call: func(r *Runtime) {
				r.writeText(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue(42), r.vm.ToValue("text")}})
			},
		},
		{
			name: "write boxed path",
			call: func(r *Runtime) {
				boxed, err := r.vm.RunString(`new String("output.txt")`)
				if err != nil {
					t.Fatal(err)
				}
				r.writeText(goja.FunctionCall{Arguments: []goja.Value{boxed, r.vm.ToValue("text")}})
			},
		},
		{
			name: "write number content",
			call: func(r *Runtime) {
				r.writeText(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue("output.txt"), r.vm.ToValue(42)}})
			},
		},
		{
			name: "write boxed content",
			call: func(r *Runtime) {
				boxed, err := r.vm.RunString(`new String("text")`)
				if err != nil {
					t.Fatal(err)
				}
				r.writeText(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue("output.txt"), boxed}})
			},
		},
		{
			name: "write missing content",
			call: func(r *Runtime) {
				r.writeText(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue("output.txt")}})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRuntime(t, &bytes.Buffer{})
			requireJavaScriptPanic(t, "TypeError", func() { tt.call(r) })
			if r.run != nil {
				t.Fatal("invalid call unexpectedly required an active run")
			}
			if r.loop.refs != 0 {
				t.Fatalf("refs = %d, want 0", r.loop.refs)
			}
		})
	}
}

func TestDouFSRejectsIllFormedJavaScriptStrings(t *testing.T) {
	tests := []struct {
		name string
		call func(*Runtime, goja.Value)
	}{
		{
			name: "read path",
			call: func(r *Runtime, bad goja.Value) {
				r.readText(goja.FunctionCall{Arguments: []goja.Value{bad}})
			},
		},
		{
			name: "write path",
			call: func(r *Runtime, bad goja.Value) {
				r.writeText(goja.FunctionCall{Arguments: []goja.Value{bad, r.vm.ToValue("text")}})
			},
		},
		{
			name: "write content",
			call: func(r *Runtime, bad goja.Value) {
				r.writeText(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue("output.txt"), bad}})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRuntime(t, &bytes.Buffer{})
			bad, err := r.vm.RunString(`"\uD800"`)
			if err != nil {
				t.Fatalf("RunString() error = %v", err)
			}
			requireJavaScriptPanic(t, "RangeError", func() { tt.call(r, bad) })
			if r.run != nil {
				t.Fatal("invalid Unicode unexpectedly required an active run")
			}
			if r.loop.refs != 0 {
				t.Fatalf("refs = %d, want 0", r.loop.refs)
			}
		})
	}
}

func TestDouFSRangeErrorDoesNotDependOnMutableGlobalBinding(t *testing.T) {
	r := newTestRuntime(t, &bytes.Buffer{})
	if err := r.vm.Set("RangeError", 1); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	bad, err := r.vm.RunString(`"\uD800"`)
	if err != nil {
		t.Fatalf("RunString() error = %v", err)
	}
	requireJavaScriptPanic(t, "RangeError", func() {
		r.writeText(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue("output.txt"), bad}})
	})
}

func requireJavaScriptPanic(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("panic = nil, want %s", want)
		}
		value, ok := recovered.(goja.Value)
		if !ok {
			t.Fatalf("panic = %T %v, want JavaScript %s", recovered, recovered, want)
		}
		if got := value.String(); !strings.Contains(got, want) {
			t.Fatalf("panic = %q, want %s", got, want)
		}
	}()
	fn()
}
