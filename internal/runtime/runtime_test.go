package runtime

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/dfc-coder/dou/internal/module"
	"github.com/dop251/goja"
)

func TestRunExecutesJavaScript(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	if err := r.Run(singleModule("main.ts", `console.log("hello")`)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "hello\n" {
		t.Fatalf("stdout = %q, want %q", got, "hello\n")
	}
}

func TestRunConsoleLogFormatsPrimitiveArguments(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	if err := r.Run(singleModule("main.ts", `console.log("answer", 42, true, null, undefined)`)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "answer 42 true null undefined\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestConsoleLogWriterFailureIsCatchableJavaScriptException(t *testing.T) {
	stdout := &failOnceWriter{}
	r := newTestRuntime(t, stdout)

	source := `
try {
  console.log("first")
} catch (err) {
  console.log("caught")
}
`

	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.buf.String(); got != "caught\n" {
		t.Fatalf("stdout = %q, want %q", got, "caught\n")
	}
}

func TestRunPropagatesUncaughtException(t *testing.T) {
	r := newTestRuntime(t, &bytes.Buffer{})

	err := r.Run(singleModule("main.ts", `throw new Error("boom")`))
	if err == nil {
		t.Fatal("Run() error = nil, want JavaScript exception")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Run() error = %q, want boom", err)
	}
	if !strings.Contains(err.Error(), "main.ts") {
		t.Fatalf("Run() error = %q, want source filename", err)
	}
}

func TestRunCompilesCompleteProgramBeforeExecution(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	program := module.Program{Modules: []module.Module{
		{Path: "first.ts", Code: wrapper(`console.log("first")`, `{}`)},
		{Path: "broken.ts", Code: []byte(`(function(__dou_imports) { const = })`)},
	}}

	if err := r.Run(program); err == nil {
		t.Fatal("Run() error = nil, want compile failure")
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
}

func TestRunExecutesDependenciesBeforeImporter(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	program := module.Program{Modules: []module.Module{
		{Path: "dependency.ts", Code: wrapper(`console.log("dependency"); const value = 42`, `{value:value}`)},
		{Path: "main.ts", Dependencies: []int{0}, Code: wrapper(`const value = __dou_imports[0]["value"]; console.log("main", value)`, `{}`)},
	}}

	if err := r.Run(program); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "dependency\nmain 42\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRuntimeResolvesPromiseThroughPostedCompletion(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
globalThis.resolveExternal = undefined;
var promise = new Promise(function(resolve) {
  globalThis.resolveExternal = resolve;
});
promise.then(function(value) {
  console.log(value);
});
`

	// This task runs after the entry module on the owner. It takes the liveness
	// reference before handing pure Go work to a worker goroutine.
	r.Post(func(*goja.Runtime) error {
		r.Ref()

		go func() {
			result := "done"

			// The worker never touches the VM or a Goja value. It only posts the
			// pure Go result back to the owner.
			r.Post(func(vm *goja.Runtime) error {
				defer r.Unref()

				resolve, ok := goja.AssertFunction(vm.Get("resolveExternal"))
				if !ok {
					return errors.New("resolveExternal is not callable")
				}
				_, err := resolve(goja.Undefined(), vm.ToValue(result))
				return err
			})
		}()

		return nil
	})

	if err := r.Run(singleModule("promise.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q, want %q", got, "done\n")
	}
}

func singleModule(filename, source string) module.Program {
	return module.Program{Modules: []module.Module{{
		Path: filename,
		Code: wrapper(source, `{}`),
	}}}
}

func wrapper(body, exports string) []byte {
	return []byte("(function(__dou_imports) {\n\"use strict\";\n" + body + "\nreturn " + exports + ";\n})")
}

func newTestRuntime(t *testing.T, stdout io.Writer) *Runtime {
	t.Helper()
	r, err := New(stdout)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return r
}

type failOnceWriter struct {
	failed bool
	buf    bytes.Buffer
}

func (w *failOnceWriter) Write(p []byte) (int, error) {
	if !w.failed {
		w.failed = true
		return 0, errors.New("write failed")
	}
	return w.buf.Write(p)
}
