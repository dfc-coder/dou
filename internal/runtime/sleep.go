package runtime

import (
	"math"
	"time"

	"github.com/dop251/goja"
)

const maxSleepMilliseconds = int64(math.MaxInt64) / int64(time.Millisecond)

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
			state.post(r, completion)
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
			r.throwRangeError("dou.sleep: milliseconds exceeds the maximum supported duration")
		}
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			r.throwRangeError("dou.sleep: milliseconds must be finite")
		}
		if math.Trunc(n) != n {
			r.throwRangeError("dou.sleep: milliseconds must be an integer")
		}
		if n <= 0 {
			return 0, false
		}
		if n > float64(maxSleepMilliseconds) {
			r.throwRangeError("dou.sleep: milliseconds exceeds the maximum supported duration")
		}
		return int64(n), true
	default:
		panic(r.vm.NewTypeError("dou.sleep: milliseconds must be a number"))
	}
}
