package runtime

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/dfc-coder/dou/internal/module"
	"github.com/dop251/goja"
)

// Runtime owns one Goja VM and serializes every interaction with it through its loop.
type Runtime struct {
	vm               *goja.Runtime
	loop             *eventLoop
	stdout           io.Writer
	errorConstructor goja.Value
	rangeError       goja.Value
	dou              *goja.Object
	run              *runState
}

type runState struct {
	mu      sync.Mutex
	closed  bool
	done    chan struct{}
	workers sync.WaitGroup
}

func newRunState() *runState {
	return &runState{done: make(chan struct{})}
}

func (s *runState) post(r *Runtime, fn task) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return false
	}

	r.loop.post(fn)
	return true
}

func (s *runState) close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		panic("runtime: run state closed twice")
	}

	s.closed = true
	close(s.done)
}

// New creates a ready-to-run Dou runtime.
func New(stdout io.Writer) (*Runtime, error) {
	vm := goja.New()
	errorConstructor := vm.Get("Error")
	if _, ok := goja.AssertFunction(errorConstructor); !ok {
		panic("runtime: Error constructor is not callable")
	}
	rangeError := vm.Get("RangeError")
	if _, ok := goja.AssertFunction(rangeError); !ok {
		panic("runtime: RangeError constructor is not callable")
	}

	r := &Runtime{
		vm:               vm,
		stdout:           stdout,
		errorConstructor: errorConstructor,
		rangeError:       rangeError,
	}
	r.loop = newEventLoop(vm)
	vm.SetPromiseRejectionTracker(r.loop.trackPromiseRejection)

	if err := r.installConsole(); err != nil {
		return nil, err
	}
	if err := r.installDou(); err != nil {
		return nil, err
	}

	return r, nil
}

// Run compiles the complete program before executing any module on the runtime owner.
func (r *Runtime) Run(program module.Program, programArgs ...string) error {
	if err := validateProgramArgs(programArgs); err != nil {
		return err
	}

	compiled := make([]*goja.Program, len(program.Modules))
	for i, m := range program.Modules {
		p, err := goja.Compile(m.Path, string(m.Code), false)
		if err != nil {
			return fmt.Errorf("runtime: compile %s: %w", m.Path, err)
		}
		compiled[i] = p
	}

	if r.run != nil {
		panic("runtime: Run called while another run is active")
	}
	state := newRunState()
	r.run = state

	err := r.loop.run(func(vm *goja.Runtime) error {
		if err := r.installRunArgs(programArgs); err != nil {
			return err
		}

		exports := make([]goja.Value, len(program.Modules))

		for i, m := range program.Modules {
			items := make([]interface{}, len(m.Dependencies))
			for j, dependency := range m.Dependencies {
				if dependency < 0 || dependency >= i {
					panic(fmt.Sprintf("runtime: invalid dependency index %d for module %d", dependency, i))
				}
				items[j] = exports[dependency]
			}

			value, err := vm.RunProgram(compiled[i])
			if err != nil {
				return err
			}
			wrapper, ok := goja.AssertFunction(value)
			if !ok {
				panic(fmt.Sprintf("runtime: module wrapper %s is not callable", m.Path))
			}

			result, err := wrapper(goja.Undefined(), vm.NewArray(items...))
			if err != nil {
				return err
			}
			if goja.IsUndefined(result) || goja.IsNull(result) {
				panic(fmt.Sprintf("runtime: module wrapper %s returned no exports object", m.Path))
			}
			exports[i] = result
		}
		return nil
	})

	if err != nil {
		state.close()
		r.loop.resetAfterFailure()
	} else {
		state.workers.Wait()
		state.close()
	}
	r.run = nil
	return err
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

func (r *Runtime) installConsole() error {
	console := r.vm.NewObject()
	if err := console.Set("log", r.consoleLog); err != nil {
		return fmt.Errorf("runtime: install console.log: %w", err)
	}
	if err := r.vm.Set("console", console); err != nil {
		return fmt.Errorf("runtime: install console: %w", err)
	}
	return nil
}

func (r *Runtime) consoleLog(call goja.FunctionCall) goja.Value {
	parts := make([]string, len(call.Arguments))
	for i, arg := range call.Arguments {
		parts[i] = arg.String()
	}

	if _, err := fmt.Fprintln(r.stdout, strings.Join(parts, " ")); err != nil {
		panic(r.vm.NewGoError(fmt.Errorf("console.log: %w", err)))
	}

	return goja.Undefined()
}

func (r *Runtime) newError(message string) goja.Value {
	constructor, ok := goja.AssertFunction(r.errorConstructor)
	if !ok {
		panic("runtime: preserved Error constructor is not callable")
	}
	value, err := constructor(goja.Undefined(), r.vm.ToValue(message))
	if err != nil {
		panic(err)
	}
	return value
}

func (r *Runtime) throwRangeError(message string) {
	constructor, ok := goja.AssertFunction(r.rangeError)
	if !ok {
		panic("runtime: preserved RangeError constructor is not callable")
	}
	value, err := constructor(goja.Undefined(), r.vm.ToValue(message))
	if err != nil {
		panic(err)
	}
	panic(value)
}
