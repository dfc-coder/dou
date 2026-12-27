package runtime

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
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
	permissions      *Permissions
	httpClient       *http.Client
	tasks            chan nativeHostTask
	refs             int
	pendingOps       int
	outgoingRequests int
	state            *nativeHostRunState
	dou              NativeValue
	nextHTTPServerID int
	nextTimerID      int
	timers           map[int]*nativeTimer
	timerHeap        nativeTimerHeap
	timer            *time.Timer
	timerSeq         uint64
	httpServers      map[int]*nativeHTTPServer
}

func mustGetwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return string(os.PathSeparator)
	}
	return wd
}

func newNativeHostRuntime(args []string, permissions *Permissions) *nativeHostRuntime {
	host := &nativeHostRuntime{
		tasks:       make(chan nativeHostTask, nativeHostTaskQueueCapacity),
		state:       newNativeHostRunState(),
		permissions: permissions,
		httpServers: make(map[int]*nativeHTTPServer),
		timers:      make(map[int]*nativeTimer),
	}

	argValues := make([]NativeValue, len(args))
	for i, arg := range args {
		argValues[i] = NativeValue{Kind: NativeString, String: arg}
	}

	env := nativeObjectValue(map[string]NativeValue{
		"get": nativeBuiltinValue("dou.env.get", NativeValue{}),
	})
	fs := nativeObjectValue(map[string]NativeValue{
		"readText":  nativeBuiltinValue("dou.fs.readText", NativeValue{}),
		"writeText": nativeBuiltinValue("dou.fs.writeText", NativeValue{}),
		"readFile":  nativeBuiltinValue("dou.fs.readFile", NativeValue{}),
		"writeFile": nativeBuiltinValue("dou.fs.writeFile", NativeValue{}),
	})
	host.dou = nativeObjectValue(map[string]NativeValue{
		"args":  {Kind: NativeArrayValue, Array: &nativeArray{elements: argValues}},
		"env":   env,
		"sleep": nativeBuiltinValue("dou.sleep", NativeValue{}),
		"fs":    fs,
		"http":  nativeHTTPHostValue(),
	})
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

func (h *nativeHostRuntime) finish(_ bool) {
	if h.timer != nil {
		h.timer.Stop()
	}
	// Closing state releases host I/O workers still posting tasks.
	h.state.close()
	h.state.workers.Wait()
}

// Builtin identities are stable within a runtime, never shared across runtimes.
func (r *nativeRuntime) global(name string) (NativeValue, bool) {
	if value, ok := r.globals[name]; ok {
		return value, true
	}
	value, ok := r.resolveGlobal(name)
	if ok && (value.Kind == NativeBuiltinValue || value.Kind == NativeObjectValue) {
		if r.globals == nil {
			r.globals = make(map[string]NativeValue)
		}
		r.globals[name] = value
	}
	return value, ok
}

func (r *nativeRuntime) resolveGlobal(name string) (NativeValue, bool) {
	if r.host != nil {
		switch name {
		case "dou":
			return r.host.dou, true
		case "setTimeout", "clearTimeout", "setInterval", "clearInterval", "queueMicrotask":
			return nativeBuiltinValue(name, NativeValue{}), true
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

	return r.runEventLoop(func() bool { return false }, true)
}

// nativeHostTaskBatch bounds host tasks run before timers get another turn.
const nativeHostTaskBatch = 64

// runHostTasks runs up to nativeHostTaskBatch queued host tasks without
// blocking, draining microtasks after each, and reports how many ran.
func (r *nativeRuntime) runHostTasks(done func() bool) (int, error) {
	for ran := 0; ran < nativeHostTaskBatch; ran++ {
		select {
		case task := <-r.host.tasks:
			if err := task(); err != nil {
				return ran + 1, err
			}
			if err := r.drainMicrotasks(); err != nil {
				return ran + 1, err
			}
			if done() {
				return ran + 1, nil
			}
		default:
			return ran, nil
		}
	}
	return nativeHostTaskBatch, nil
}

func (r *nativeRuntime) runEventLoop(done func() bool, returnWhenIdle bool) error {
	host := r.host
	for {
		if err := r.drainMicrotasks(); err != nil {
			return err
		}
		if done() {
			return nil
		}
		// Snapshot "now" once: an interval slower than its period re-arms in the
		// past and would otherwise stay due forever, starving host tasks.
		batchEnd := time.Now()
		for len(host.timerHeap.entries) > 0 && !host.timerHeap.entries[0].deadline.After(batchEnd) {
			timer := host.timerHeap.pop()
			if host.timers[timer.id] != timer {
				continue
			}
			started := time.Now()
			if !timer.interval {
				delete(host.timers, timer.id)
				host.unref()
			}
			err := timer.callback()
			if err != nil {
				if timer.interval && host.timers[timer.id] == timer {
					delete(host.timers, timer.id)
					host.unref()
				}
				return err
			}
			if timer.interval && host.timers[timer.id] == timer {
				host.timerSeq++
				timer.seq = host.timerSeq
				timer.deadline = started.Add(timer.delay)
				host.timerHeap.push(timer)
			}
			if err := r.drainMicrotasks(); err != nil {
				return err
			}
			if done() {
				return nil
			}
		}
		// Bounded batch: a saturating host-task stream must not starve timers.
		ran, err := r.runHostTasks(done)
		if err != nil || done() {
			return err
		}
		if ran == nativeHostTaskBatch {
			continue
		}
		if host.refs == 0 && returnWhenIdle {
			return nil
		}
		if host.refs == 0 && !returnWhenIdle {
			return fmt.Errorf("native runtime: top-level await cannot make progress")
		}
		var timerC <-chan time.Time
		if len(host.timerHeap.entries) > 0 {
			delay := time.Until(host.timerHeap.entries[0].deadline)
			if delay < 0 {
				delay = 0
			}
			if host.timer == nil {
				host.timer = time.NewTimer(delay)
			} else {
				host.timer.Stop()
				host.timer.Reset(delay)
			}
			timerC = host.timer.C
		} else if host.timer != nil {
			host.timer.Stop()
		}
		var deadlineC <-chan time.Time
		var deadlineTimer *time.Timer
		if r.limits.MaxTime > 0 {
			remaining := r.limits.MaxTime - time.Since(r.started)
			if remaining <= 0 {
				return nativeBudgetError{limit: "max-time"}
			}
			deadlineTimer = time.NewTimer(remaining)
			deadlineC = deadlineTimer.C
		}
		select {
		case task := <-host.tasks:
			if deadlineTimer != nil {
				deadlineTimer.Stop()
			}
			if err := task(); err != nil {
				return err
			}
		case <-timerC:
			if deadlineTimer != nil {
				deadlineTimer.Stop()
			}
		case <-deadlineC:
			return nativeBudgetError{limit: "max-time"}
		case <-host.state.done:
			if deadlineTimer != nil {
				deadlineTimer.Stop()
			}
			return nil
		}
	}
}

func (f *nativeFrame) callHostBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	if builtin == nil {
		return NativeValue{}, false, nil
	}
	if value, handled, err := f.callNativeWebBuiltin(builtin, args); handled {
		return value, true, err
	}
	if value, handled, err := f.callHTTPHostBuiltin(builtin, args); handled {
		return value, true, err
	}

	switch builtin.name {
	case "setTimeout", "setInterval":
		v, err := f.nativeStartTimer(args, builtin.name == "setInterval")
		return v, true, err
	case "clearTimeout", "clearInterval":
		f.nativeClearTimer(nativeInteger(arg(args, 0)))
		return NativeValue{}, true, nil
	case "queueMicrotask":
		callback := arg(args, 0)
		if !nativeCallable(callback) {
			return NativeValue{}, true, nativeTypeError("queueMicrotask requires a callback")
		}
		f.runtime.queueMicrotask(func() error { _, err := f.call(callback, nil); return err })
		return NativeValue{}, true, nil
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
	if len(host.timers) >= nativeMaxLiveTimers {
		return NativeValue{}, nativeRangeError("Too many pending timers")
	}
	host.nextTimerID++
	timer := &nativeTimer{
		id:    host.nextTimerID,
		delay: time.Duration(int64(milliseconds)) * time.Millisecond,
		callback: func() error {
			f.runtime.resolvePromise(promise, NativeValue{Kind: NativeUndefined})
			return nil
		},
	}
	f.addTimer(timer)
	return value, nil
}

func (f *nativeFrame) nativeEnvGet(args []NativeValue) (NativeValue, error) {
	name, err := nativeHostStringArg(args, 0, "dou.env.get", "name")
	if err != nil {
		return NativeValue{}, err
	}
	if err := f.runtime.host.permissions.CheckEnv("dou.env.get", name); err != nil {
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
	target, err := host.permissions.CheckRead("dou.fs.readText", path)
	if err != nil {
		return NativeValue{}, err
	}
	if err := host.beginOp(); err != nil {
		return NativeValue{}, err
	}
	state := host.state
	promise := f.runtime.newPromise()
	readLimit := f.runtime.allocLimit()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		data, readErr := readTargetCapped(target, readLimit)
		if readErr == nil && !utf8.Valid(data) {
			readErr = fmt.Errorf("file is not valid UTF-8")
		}
		text := string(data)
		state.post(host, func() error {
			defer host.endOp()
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
	target, err := host.permissions.CheckWrite("dou.fs.writeText", path)
	if err != nil {
		return NativeValue{}, err
	}
	if err := host.beginOp(); err != nil {
		return NativeValue{}, err
	}
	state := host.state
	promise := f.runtime.newPromise()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		writeErr := writeTarget(target, []byte(text))
		state.post(host, func() error {
			defer host.endOp()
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
	target, err := host.permissions.CheckRead("dou.fs.readFile", path)
	if err != nil {
		return NativeValue{}, err
	}
	if err := host.beginOp(); err != nil {
		return NativeValue{}, err
	}
	state := host.state
	promise := f.runtime.newPromise()
	readLimit := f.runtime.allocLimit()
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()

		data, readErr := readTargetCapped(target, readLimit)
		state.post(host, func() error {
			defer host.endOp()
			if readErr != nil {
				f.runtime.rejectPromise(promise, nativeErrorValue("Error", fmt.Sprintf("dou.fs.readFile %q: %v", path, readErr)))
				return nil
			}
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
	target, err := host.permissions.CheckWrite("dou.fs.writeFile", path)
	if err != nil {
		return NativeValue{}, err
	}
	if err := host.beginOp(); err != nil {
		return NativeValue{}, err
	}
	state := host.state
	promise := f.runtime.newPromise()
	state.workers.Add(1)
	go func(data []byte) {
		defer state.workers.Done()

		writeErr := writeTarget(target, data)
		state.post(host, func() error {
			defer host.endOp()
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

// beginOp reserves a pending host operation slot and keeps the loop alive until
// endOp. Over the quota it fails without enqueueing anything.
func (h *nativeHostRuntime) beginOp() error {
	if h.pendingOps >= nativeMaxPendingHostOps {
		return nativeRangeError("Too many pending host operations")
	}
	h.pendingOps++
	h.ref()
	return nil
}

func (h *nativeHostRuntime) endOp() {
	h.pendingOps--
	h.unref()
}

// readTargetCapped reads a whole file but refuses to hold more than limit bytes,
// so /dev/zero or a huge file cannot exhaust memory.
func readTargetCapped(target fsTarget, limit int) ([]byte, error) {
	file, err := target.open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("file exceeds the %d byte read limit", limit)
	}
	return data, nil
}

func writeTarget(target fsTarget, data []byte) error {
	file, err := target.create()
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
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
