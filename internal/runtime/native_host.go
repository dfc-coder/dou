package runtime

import (
	"context"
	"fmt"
	"math"
	"os"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	nativeMaxSleepMilliseconds  = int64(math.MaxInt64) / int64(time.Millisecond)
	nativeHostTaskQueueCapacity = 1024
)

type nativeHostTask func() error

type nativeHostRunState struct {
	mu      sync.Mutex
	closed  bool
	done    chan struct{}
	ctx     context.Context
	cancel  context.CancelFunc
	workers sync.WaitGroup
}

func newNativeHostRunState() *nativeHostRunState {
	ctx, cancel := context.WithCancel(context.Background())
	return &nativeHostRunState{done: make(chan struct{}), ctx: ctx, cancel: cancel}
}

func (s *nativeHostRunState) post(host *nativeHostRuntime, task nativeHostTask) bool {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return false
	}
	done := s.done
	s.mu.Unlock()

	// Bounded queue provides backpressure instead of letting bursts grow an
	// unbounded pending slice. Producers block outside the runtime owner and
	// wake as soon as the owner consumes work.
	select {
	case host.tasks <- task:
		return true
	case <-done:
		return false
	}
}

func (s *nativeHostRunState) close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}
	s.closed = true
	s.cancel()
	close(s.done)
}

type nativeHostRuntime struct {
	tasks            chan nativeHostTask
	refs             int
	state            *nativeHostRunState
	dou              NativeValue
	nextHTTPServerID int
	httpServers      map[int]*nativeHTTPServer
}

func newNativeHostRuntime(args []string) *nativeHostRuntime {
	host := &nativeHostRuntime{
		tasks:       make(chan nativeHostTask, nativeHostTaskQueueCapacity),
		state:       newNativeHostRunState(),
		httpServers: make(map[int]*nativeHTTPServer),
	}

	argValues := make([]NativeValue, len(args))
	for i, arg := range args {
		argValues[i] = NativeValue{Kind: NativeString, String: arg}
	}

	env := NativeValue{Kind: NativeObjectValue, Object: map[string]NativeValue{
		"get": nativeBuiltinValue("dou.env.get", NativeValue{}),
	}}
	fs := NativeValue{Kind: NativeObjectValue, Object: map[string]NativeValue{
		"readText":  nativeBuiltinValue("dou.fs.readText", NativeValue{}),
		"writeText": nativeBuiltinValue("dou.fs.writeText", NativeValue{}),
		"readFile":  nativeBuiltinValue("dou.fs.readFile", NativeValue{}),
		"writeFile": nativeBuiltinValue("dou.fs.writeFile", NativeValue{}),
	}}
	host.dou = NativeValue{Kind: NativeObjectValue, Object: map[string]NativeValue{
		"args":  {Kind: NativeArrayValue, Array: &nativeArray{elements: argValues}},
		"env":   env,
		"sleep": nativeBuiltinValue("dou.sleep", NativeValue{}),
		"fs":    fs,
		"http":  nativeHTTPHostValue(),
	}}
	return host
}

func (h *nativeHostRuntime) ref() {
	h.refs++
}

func (h *nativeHostRuntime) unref() {
	if h.refs == 0 {
		panic("native runtime: unbalanced host unref")
	}
	h.refs--
}

func (h *nativeHostRuntime) finish(failed bool) {
	if failed {
		h.state.close()
		h.state.workers.Wait()
		return
	}
	h.state.workers.Wait()
	h.state.close()
}

func (r *nativeRuntime) global(name string) (NativeValue, bool) {
	if r.host != nil {
		switch name {
		case "dou":
			return r.host.dou, true
		case "NaN":
			return NativeValue{Kind: NativeNumber, Number: math.NaN()}, true
		case "Infinity":
			return NativeValue{Kind: NativeNumber, Number: math.Inf(1)}, true
		}
	}
	if value, ok := nativeWebGlobal(name); ok {
		return value, true
	}
	return nativeGlobal(name)
}

func (r *nativeRuntime) runUntilIdle() error {
	if err := r.drainMicrotasks(); err != nil {
		return err
	}
	if r.host == nil {
		return nil
	}

	for {
		// Drain all work already available before blocking. This keeps a burst
		// inside one owner turn without allocating/switching pending slices.
		for {
			select {
			case task := <-r.host.tasks:
				if err := task(); err != nil {
					return err
				}
				if err := r.drainMicrotasks(); err != nil {
					return err
				}
			default:
				goto drained
			}
		}

	drained:
		// Every worker that can post future work owns a host ref. Therefore no
		// future task can appear once refs reaches zero and the queue is empty.
		if r.host.refs == 0 {
			return nil
		}

		task := <-r.host.tasks
		if err := task(); err != nil {
			return err
		}
		if err := r.drainMicrotasks(); err != nil {
			return err
		}
	}
}

func (f *nativeFrame) callHostBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	if builtin == nil {
		return NativeValue{}, false, nil
	}
	if value, handled, err := callNativeWebBuiltin(builtin, args); handled {
		return value, true, err
	}
	if value, handled, err := f.callHTTPHostBuiltin(builtin, args); handled {
		return value, true, err
	}

	switch builtin.name {
	case "dou.sleep":
		value, err := f.nativeSleep(args)
		return value, true, err
	case "dou.env.get":
		value, err := f.nativeEnvGet(args)
		return value, true, err
	case "dou.fs.readText":
		value, err := f.nativeReadText(args)
		return value, true, err
	case "dou.fs.writeText":
		value, err := f.nativeWriteText(args)
		return value, true, err
	case "dou.fs.readFile":
		value, err := f.nativeReadFile(args)
		return value, true, err
	case "dou.fs.writeFile":
		value, err := f.nativeWriteFile(args)
		return value, true, err
	default:
		return NativeValue{}, false, nil
	}
}

func (f *nativeFrame) nativeSleep(args []NativeValue) (NativeValue, error) {
	if len(args) == 0 || args[0].Kind != NativeNumber {
		return NativeValue{}, nativeTypeError("dou.sleep: milliseconds must be a number")
	}

	milliseconds := args[0].Number
	if math.IsNaN(milliseconds) || math.IsInf(milliseconds, 0) {
		return NativeValue{}, nativeRangeError("dou.sleep: milliseconds must be finite")
	}
	if math.Trunc(milliseconds) != milliseconds {
		return NativeValue{}, nativeRangeError("dou.sleep: milliseconds must be an integer")
	}
	if milliseconds > float64(nativeMaxSleepMilliseconds) {
		return NativeValue{}, nativeRangeError("dou.sleep: milliseconds exceeds the maximum supported duration")
	}

	promise := f.runtime.newPromise()
	value := nativePromiseValue(promise)
	if milliseconds <= 0 {
		f.runtime.resolvePromise(promise, NativeValue{Kind: NativeUndefined})
		return value, nil
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.sleep without host runtime", f.path)
	}

	host := f.runtime.host
	state := host.state
	host.ref()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		timer := time.NewTimer(time.Duration(int64(milliseconds)) * time.Millisecond)
		defer timer.Stop()

		select {
		case <-timer.C:
			state.post(host, func() error {
				defer host.unref()
				f.runtime.resolvePromise(promise, NativeValue{Kind: NativeUndefined})
				return nil
			})
		case <-state.done:
		}
	}()
	return value, nil
}

func (f *nativeFrame) nativeEnvGet(args []NativeValue) (NativeValue, error) {
	name, err := nativeHostStringArg(args, 0, "dou.env.get", "name")
	if err != nil {
		return NativeValue{}, err
	}
	value, ok := os.LookupEnv(name)
	if !ok {
		return NativeValue{Kind: NativeUndefined}, nil
	}
	if !utf8.ValidString(value) {
		return NativeValue{}, nativeHostError(fmt.Sprintf("dou.env.get %q: value is not valid UTF-8", name))
	}
	return NativeValue{Kind: NativeString, String: value}, nil
}

func (f *nativeFrame) nativeReadText(args []NativeValue) (NativeValue, error) {
	path, err := nativeHostStringArg(args, 0, "dou.fs.readText", "path")
	if err != nil {
		return NativeValue{}, err
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.fs.readText without host runtime", f.path)
	}

	host := f.runtime.host
	state := host.state
	promise := f.runtime.newPromise()
	host.ref()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		data, readErr := os.ReadFile(path)
		if readErr == nil && !utf8.Valid(data) {
			readErr = fmt.Errorf("file is not valid UTF-8")
		}
		text := string(data)
		state.post(host, func() error {
			defer host.unref()
			if readErr != nil {
				f.runtime.rejectPromise(promise, nativeErrorValue("Error", fmt.Sprintf("dou.fs.readText %q: %v", path, readErr)))
				return nil
			}
			f.runtime.resolvePromise(promise, NativeValue{Kind: NativeString, String: text})
			return nil
		})
	}()
	return nativePromiseValue(promise), nil
}

func (f *nativeFrame) nativeWriteText(args []NativeValue) (NativeValue, error) {
	path, err := nativeHostStringArg(args, 0, "dou.fs.writeText", "path")
	if err != nil {
		return NativeValue{}, err
	}
	text, err := nativeHostStringArg(args, 1, "dou.fs.writeText", "text")
	if err != nil {
		return NativeValue{}, err
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.fs.writeText without host runtime", f.path)
	}

	host := f.runtime.host
	state := host.state
	promise := f.runtime.newPromise()
	host.ref()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		writeErr := os.WriteFile(path, []byte(text), 0o666)
		state.post(host, func() error {
			defer host.unref()
			if writeErr != nil {
				f.runtime.rejectPromise(promise, nativeErrorValue("Error", fmt.Sprintf("dou.fs.writeText %q: %v", path, writeErr)))
				return nil
			}
			f.runtime.resolvePromise(promise, NativeValue{Kind: NativeUndefined})
			return nil
		})
	}()
	return nativePromiseValue(promise), nil
}

func (f *nativeFrame) nativeReadFile(args []NativeValue) (NativeValue, error) {
	path, err := nativeHostStringArg(args, 0, "dou.fs.readFile", "path")
	if err != nil {
		return NativeValue{}, err
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.fs.readFile without host runtime", f.path)
	}

	host := f.runtime.host
	state := host.state
	promise := f.runtime.newPromise()
	host.ref()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		data, readErr := os.ReadFile(path)
		state.post(host, func() error {
			defer host.unref()
			if readErr != nil {
				f.runtime.rejectPromise(promise, nativeErrorValue("Error", fmt.Sprintf("dou.fs.readFile %q: %v", path, readErr)))
				return nil
			}
			// os.ReadFile owns data. The worker transfers that pure Go slice to
			// the runtime task; after this point the Uint8Array owns it.
			f.runtime.resolvePromise(promise, nativeBytesValue(data))
			return nil
		})
	}()
	return nativePromiseValue(promise), nil
}

func (f *nativeFrame) nativeWriteFile(args []NativeValue) (NativeValue, error) {
	path, err := nativeHostStringArg(args, 0, "dou.fs.writeFile", "path")
	if err != nil {
		return NativeValue{}, err
	}
	if len(args) < 2 {
		return NativeValue{}, nativeTypeError("dou.fs.writeFile: data must be a Uint8Array")
	}
	data, err := nativeBytesSnapshot(args[1], "dou.fs.writeFile")
	if err != nil {
		return NativeValue{}, err
	}
	if f.runtime.host == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: dou.fs.writeFile without host runtime", f.path)
	}

	host := f.runtime.host
	state := host.state
	promise := f.runtime.newPromise()
	host.ref()
	state.workers.Add(1)
	go func(data []byte) {
		defer state.workers.Done()

		// data is an invocation-time snapshot. Host workers never read mutable
		// runtime-owned Uint8Array storage.
		writeErr := os.WriteFile(path, data, 0o666)
		state.post(host, func() error {
			defer host.unref()
			if writeErr != nil {
				f.runtime.rejectPromise(promise, nativeErrorValue("Error", fmt.Sprintf("dou.fs.writeFile %q: %v", path, writeErr)))
				return nil
			}
			f.runtime.resolvePromise(promise, NativeValue{Kind: NativeUndefined})
			return nil
		})
	}(data)
	return nativePromiseValue(promise), nil
}

func nativeHostStringArg(args []NativeValue, index int, api, subject string) (string, error) {
	if index < 0 || index >= len(args) || args[index].Kind != NativeString {
		return "", nativeTypeError("%s: %s must be a string", api, subject)
	}
	return args[index].String, nil
}

func nativeRangeError(message string) error {
	return nativeException{value: nativeErrorValue("RangeError", message)}
}

func nativeHostError(message string) error {
	return nativeException{value: nativeErrorValue("Error", message)}
}
