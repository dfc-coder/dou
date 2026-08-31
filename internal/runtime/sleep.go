package runtime

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/dop251/goja"
)

const maxSleepMilliseconds = int64(math.MaxInt64) / int64(time.Millisecond)

type runState struct {
	done    chan struct{}
	workers sync.WaitGroup
}

func newRunState() *runState {
	return &runState{done: make(chan struct{})}
}

func (r *Runtime) installDou() error {
	dou := r.vm.NewObject()
	if err := dou.Set("sleep", r.sleep); err != nil {
		return fmt.Errorf("runtime: install dou.sleep: %w", err)
	}
	if err := r.vm.Set("dou", dou); err != nil {
		return fmt.Errorf("runtime: install dou: %w", err)
	}
	return nil
}

func (r *Runtime) sleep(call goja.FunctionCall) goja.Value {
	milliseconds, positive := r.sleepDuration(call.Argument(0))

	promise, resolve, _ := r.vm.NewPromise()
	promiseValue := r.vm.ToValue(promise)

	if !positive {
		if err := resolve(goja.Undefined()); err != nil {
			panic(err)
		}
		return promiseValue
	}

	if r.run == nil {
		panic("runtime: positive sleep without active run")
	}

	state := r.run
	r.Ref()
	state.workers.Add(1)

	completion := func(*goja.Runtime) error {
		defer r.Unref()
		return resolve(goja.Undefined())
	}

	go func() {
		defer state.workers.Done()

		timer := time.NewTimer(time.Duration(milliseconds) * time.Millisecond)
		defer timer.Stop()

		select {
		case <-timer.C:
			r.Post(completion)
		case <-state.done:
		}
	}()

	return promiseValue
}

func (r *Runtime) sleepDuration(value goja.Value) (int64, bool) {
	if _, object := value.(*goja.Object); object {
		panic(r.vm.NewTypeError("dou.sleep: milliseconds must be a number"))
	}

	switch n := value.Export().(type) {
	case int64:
		if n <= 0 {
			return 0, false
		}
		if n > maxSleepMilliseconds {
			r.throwSleepRangeError("milliseconds exceeds the maximum supported duration")
		}
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			r.throwSleepRangeError("milliseconds must be finite")
		}
		if math.Trunc(n) != n {
			r.throwSleepRangeError("milliseconds must be an integer")
		}
		if n <= 0 {
			return 0, false
		}
		if n > float64(maxSleepMilliseconds) {
			r.throwSleepRangeError("milliseconds exceeds the maximum supported duration")
		}
		return int64(n), true
	default:
		panic(r.vm.NewTypeError("dou.sleep: milliseconds must be a number"))
	}
}

func (r *Runtime) throwSleepRangeError(message string) {
	constructor, ok := goja.AssertFunction(r.rangeError)
	if !ok {
		panic("runtime: preserved RangeError constructor is not callable")
	}
	value, err := constructor(goja.Undefined(), r.vm.ToValue("dou.sleep: "+message))
	if err != nil {
		panic(err)
	}
	panic(value)
}
