package runtime

import (
	"fmt"
	"io"
	"strings"

	"github.com/dop251/goja"
)

// Runtime owns one Goja VM and serializes every interaction with it through its loop.
type Runtime struct {
	vm     *goja.Runtime
	loop   *eventLoop
	stdout io.Writer
}

// New creates a ready-to-run Dou runtime.
func New(stdout io.Writer) *Runtime {
	vm := goja.New()
	r := &Runtime{
		vm:     vm,
		stdout: stdout,
	}
	r.loop = newEventLoop(vm)
	r.installConsole()
	return r
}

// Run executes JavaScript on the runtime owner and waits until the runtime is idle.
func (r *Runtime) Run(filename string, source []byte) error {
	return r.loop.run(func(vm *goja.Runtime) error {
		_, err := vm.RunScript(filename, string(source))
		return err
	})
}

// Post queues work from any goroutine for execution by the Goja owner.
func (r *Runtime) Post(fn func(*goja.Runtime) error) {
	r.loop.post(task(fn))
}

// Ref keeps the runtime alive for host work that has not posted its completion yet.
// Call it only from owner-side code before starting background work.
func (r *Runtime) Ref() {
	r.loop.ref()
}

// Unref releases one runtime reference. Call it only from owner-side code,
// normally at the end of a completion previously queued with Post.
func (r *Runtime) Unref() {
	r.loop.unref()
}

func (r *Runtime) installConsole() {
	console := r.vm.NewObject()
	if err := console.Set("log", func(call goja.FunctionCall) goja.Value {
		parts := make([]string, len(call.Arguments))
		for i, arg := range call.Arguments {
			parts[i] = arg.String()
		}
		fmt.Fprintln(r.stdout, strings.Join(parts, " "))
		return goja.Undefined()
	}); err != nil {
		panic(fmt.Errorf("runtime: install console.log: %w", err))
	}
	if err := r.vm.Set("console", console); err != nil {
		panic(fmt.Errorf("runtime: install console: %w", err))
	}
}
