package runtime

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

func TestRunExecutesJavaScript(t *testing.T) {
	var stdout bytes.Buffer
	r := New(&stdout)

	if err := r.Run("main.ts", []byte(`console.log("hello")`)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "hello\n" {
		t.Fatalf("stdout = %q, want %q", got, "hello\n")
	}
}

func TestRunConsoleLogFormatsPrimitiveArguments(t *testing.T) {
	var stdout bytes.Buffer
	r := New(&stdout)

	if err := r.Run("main.ts", []byte(`console.log("answer", 42, true, null, undefined)`)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "answer 42 true null undefined\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunPropagatesUncaughtException(t *testing.T) {
	r := New(&bytes.Buffer{})

	err := r.Run("main.ts", []byte(`throw new Error("boom")`))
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

func TestRuntimeResolvesPromiseThroughPostedCompletion(t *testing.T) {
	var stdout bytes.Buffer
	r := New(&stdout)

	source := []byte(`
var resolveExternal;
var promise = new Promise(function(resolve) {
  resolveExternal = resolve;
});
promise.then(function(value) {
  console.log(value);
});
`)

	// This task runs after the entry script on the owner. It takes the liveness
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

	if err := r.Run("promise.ts", source); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q, want %q", got, "done\n")
	}
}
