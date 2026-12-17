package runtime

import (
	"errors"
	"fmt"

	"github.com/dfc-coder/dou/internal/module"
)

const (
	nativeAsyncMarkerName  = "__dou_async_function__"
	nativeAwaitBuiltinName = "__dou_await__"
)

var errNativeSuspended = errors.New("native async frame suspended")

type nativePromiseState uint8

const (
	nativePromisePending nativePromiseState = iota
	nativePromiseFulfilled
	nativePromiseRejected
)

type nativePromiseReaction struct {
	onFulfilled func(NativeValue) error
	onRejected  func(NativeValue) error
}

type nativePromise struct {
	runtime   *nativeRuntime
	state     nativePromiseState
	result    NativeValue
	reactions []nativePromiseReaction
	handled   bool
}

func (r *nativeRuntime) newPromise() *nativePromise {
	return &nativePromise{runtime: r, state: nativePromisePending}
}

func nativePromiseValue(promise *nativePromise) NativeValue {
	return NativeValue{Kind: NativePromiseValue, Promise: promise}
}

func (r *nativeRuntime) queueMicrotask(task func() error) {
	r.microtasks = append(r.microtasks, task)
}

func (r *nativeRuntime) drainMicrotasks() error {
	for len(r.microtasks) > 0 {
		tasks := r.microtasks
		r.microtasks = nil
		for _, task := range tasks {
			if err := task(); err != nil {
				return err
			}
		}
	}

	// r.promises is intentionally only the current unhandled-rejection
	// candidate set. Settled/handled promises are not retained by the runtime.
	for _, promise := range r.promises {
		if promise.state == nativePromiseRejected && !promise.handled {
			r.promises = nil
			return fmt.Errorf("unhandled promise rejection: %s", nativeString(promise.result))
		}
	}
	r.promises = nil
	return nil
}

func (r *nativeRuntime) settlePromise(promise *nativePromise, state nativePromiseState, value NativeValue) {
	if promise == nil || promise.state != nativePromisePending {
		return
	}
	promise.state = state
	promise.result = value
	if state == nativePromiseRejected {
		r.promises = append(r.promises, promise)
	}

	reactions := promise.reactions
	promise.reactions = nil
	for _, reaction := range reactions {
		reaction := reaction
		r.queueMicrotask(func() error {
			if state == nativePromiseFulfilled {
				return reaction.onFulfilled(value)
			}
			return reaction.onRejected(value)
		})
	}
}

func (r *nativeRuntime) resolvePromise(promise *nativePromise, value NativeValue) {
	if promise == nil || promise.state != nativePromisePending {
		return
	}
	if value.Kind != NativePromiseValue || value.Promise == nil {
		if value.Kind == NativeObjectValue && value.Object != nil {
			if then, ok := value.Object.get("then"); ok && nativeCallable(then) {
				r.queueMicrotask(func() error {
					resolve, reject, settled := r.promiseResolvers(promise)
					frame := nativeFrame{runtime: r}
					_, err := frame.callWithThis(then, []NativeValue{resolve, reject}, value)
					if err != nil && !*settled {
						if reason, ok := nativeRejectionFromError(err); ok {
							*settled = true
							r.rejectPromise(promise, reason)
							return nil
						}
						return err
					}
					return nil
				})
				return
			}
		}
		r.settlePromise(promise, nativePromiseFulfilled, value)
		return
	}
	if value.Promise == promise {
		r.rejectPromise(promise, nativeErrorValue("TypeError", "promise cannot resolve to itself"))
		return
	}
	r.observePromise(
		value.Promise,
		func(result NativeValue) error {
			r.resolvePromise(promise, result)
			return nil
		},
		func(reason NativeValue) error {
			r.rejectPromise(promise, reason)
			return nil
		},
	)
}

func (r *nativeRuntime) rejectPromise(promise *nativePromise, reason NativeValue) {
	r.settlePromise(promise, nativePromiseRejected, reason)
}

func (r *nativeRuntime) observePromise(
	promise *nativePromise,
	onFulfilled func(NativeValue) error,
	onRejected func(NativeValue) error,
) {
	if promise == nil {
		return
	}
	promise.handled = true
	reaction := nativePromiseReaction{onFulfilled: onFulfilled, onRejected: onRejected}
	if promise.state == nativePromisePending {
		promise.reactions = append(promise.reactions, reaction)
		return
	}
	result := promise.result
	state := promise.state
	r.queueMicrotask(func() error {
		if state == nativePromiseFulfilled {
			return onFulfilled(result)
		}
		return onRejected(result)
	})
}

func (r *nativeRuntime) promiseFromValue(value NativeValue) *nativePromise {
	if value.Kind == NativePromiseValue && value.Promise != nil {
		return value.Promise
	}
	promise := r.newPromise()
	r.resolvePromise(promise, value)
	return promise
}

func nativeErrorValue(name, message string) NativeValue {
	return NativeValue{Kind: NativeErrorValue, Error: &nativeError{name: name, message: message}}
}

func nativeRejectionFromError(err error) (NativeValue, bool) {
	var exception nativeException
	if !errors.As(err, &exception) {
		return NativeValue{}, false
	}
	return exception.value, true
}

func isNativeAsyncFunction(function *nativeFunction) bool {
	if function == nil || len(function.code) < 2 {
		return false
	}
	return function.code[0].Op == module.NativeLoadLocal &&
		function.code[0].Text == nativeAsyncMarkerName &&
		function.code[1].Op == module.NativePop
}

func (f *nativeFrame) startAsyncFunction(function *nativeFunction, args []NativeValue, receiver NativeValue) (NativeValue, error) {
	completion := f.runtime.newPromise()
	env := newNativeEnv(function.closure)
	env.applySlotLayout(function.layout)
	if !function.lexicalThis {
		env.set("this", receiver)
	}
	for i, name := range function.params {
		value := NativeValue{Kind: NativeUndefined}
		if i < len(args) {
			value = args[i]
		}
		env.set(name, value)
	}
	arguments := nativeArgumentsValue(args)
	env.set("__dou_arguments", arguments)
	if !function.lexicalThis {
		env.set("arguments", arguments)
	}
	frame := &nativeFrame{
		runtime:    f.runtime,
		module:     function.module,
		path:       function.path,
		env:        env,
		rootEnv:    env,
		code:       function.code,
		completion: completion,
	}
	value, err := frame.resume()
	if errors.Is(err, errNativeSuspended) {
		return nativePromiseValue(completion), nil
	}
	if err != nil {
		if reason, ok := nativeRejectionFromError(err); ok {
			f.runtime.rejectPromise(completion, reason)
			return nativePromiseValue(completion), nil
		}
		return NativeValue{}, err
	}
	f.runtime.resolvePromise(completion, value)
	return nativePromiseValue(completion), nil
}

func (f *nativeFrame) suspendAwait(value NativeValue) error {
	if f.completion == nil {
		return nativeTypeError("await is only valid inside an async function")
	}
	promise := f.runtime.promiseFromValue(value)
	f.runtime.observePromise(
		promise,
		func(result NativeValue) error {
			f.push(result)
			return f.resumeAsync()
		},
		func(reason NativeValue) error {
			err := nativeException{value: reason}
			if f.routeException(err, &f.ip) {
				return f.resumeAsync()
			}
			f.runtime.rejectPromise(f.completion, reason)
			return nil
		},
	)
	return errNativeSuspended
}

func (f *nativeFrame) resumeAsync() error {
	value, err := f.resume()
	if errors.Is(err, errNativeSuspended) {
		return nil
	}
	if err != nil {
		if reason, ok := nativeRejectionFromError(err); ok {
			f.runtime.rejectPromise(f.completion, reason)
			return nil
		}
		return err
	}
	f.runtime.resolvePromise(f.completion, value)
	return nil
}

func (f *nativeFrame) callPromiseBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	if builtin == nil {
		return NativeValue{}, false, nil
	}
	switch builtin.name {
	case "Promise.resolve":
		value := NativeValue{Kind: NativeUndefined}
		if len(args) > 0 {
			value = args[0]
		}
		if value.Kind == NativePromiseValue && value.Promise != nil {
			return value, true, nil
		}
		promise := f.runtime.newPromise()
		f.runtime.resolvePromise(promise, value)
		return nativePromiseValue(promise), true, nil
	case "Promise.reject":
		reason := NativeValue{Kind: NativeUndefined}
		if len(args) > 0 {
			reason = args[0]
		}
		promise := f.runtime.newPromise()
		f.runtime.rejectPromise(promise, reason)
		return nativePromiseValue(promise), true, nil
	case "Promise.all", "Promise.race", "Promise.allSettled":
		values, err := nativeIterableValues([]NativeValue{arg(args, 0)})
		if err != nil {
			promise := f.runtime.newPromise()
			reason, ok := nativeRejectionFromError(err)
			if !ok {
				return NativeValue{}, true, err
			}
			f.runtime.rejectPromise(promise, reason)
			return nativePromiseValue(promise), true, nil
		}
		return f.promiseAggregate(values, builtin.name), true, nil
	case "Promise.finally":
		return f.promiseFinally(builtin.receiver, arg(args, 0)), true, nil
	case "Promise.then":
		return f.promiseThen(builtin.receiver, args, false)
	case "Promise.catch":
		return f.promiseThen(builtin.receiver, args, true)
	default:
		return NativeValue{}, false, nil
	}
}

func (f *nativeFrame) promiseThen(receiver NativeValue, args []NativeValue, catchOnly bool) (NativeValue, bool, error) {
	if receiver.Kind != NativePromiseValue || receiver.Promise == nil {
		return NativeValue{}, true, nativeTypeError("Promise continuation receiver is invalid")
	}
	onFulfilled := NativeValue{Kind: NativeUndefined}
	onRejected := NativeValue{Kind: NativeUndefined}
	if catchOnly {
		if len(args) > 0 {
			onRejected = args[0]
		}
	} else {
		if len(args) > 0 {
			onFulfilled = args[0]
		}
		if len(args) > 1 {
			onRejected = args[1]
		}
	}

	next := f.runtime.newPromise()
	f.runtime.observePromise(
		receiver.Promise,
		func(value NativeValue) error {
			return f.runPromiseHandler(next, onFulfilled, value, false)
		},
		func(reason NativeValue) error {
			return f.runPromiseHandler(next, onRejected, reason, true)
		},
	)
	return nativePromiseValue(next), true, nil
}

func (f *nativeFrame) runPromiseHandler(
	next *nativePromise,
	handler NativeValue,
	input NativeValue,
	rejected bool,
) error {
	if !nativeCallable(handler) {
		if rejected {
			f.runtime.rejectPromise(next, input)
		} else {
			f.runtime.resolvePromise(next, input)
		}
		return nil
	}
	result, err := f.call(handler, []NativeValue{input})
	if err != nil {
		if reason, ok := nativeRejectionFromError(err); ok {
			f.runtime.rejectPromise(next, reason)
			return nil
		}
		return err
	}
	f.runtime.resolvePromise(next, result)
	return nil
}

func (f *nativeFrame) promiseAggregate(array NativeValue, mode string) NativeValue {
	out := f.runtime.newPromise()
	results := make([]NativeValue, len(array.Array.elements))
	remaining := len(results)
	if remaining == 0 && mode != "Promise.race" {
		f.runtime.resolvePromise(out, arrayValue(results))
	}
	finish := func(i int, v NativeValue, rejected bool) error {
		if out.state != nativePromisePending {
			return nil
		}
		if mode == "Promise.race" {
			if rejected {
				f.runtime.rejectPromise(out, v)
			} else {
				f.runtime.resolvePromise(out, v)
			}
			return nil
		}
		if mode == "Promise.allSettled" {
			names := []string{"status", "value"}
			status := "fulfilled"
			if rejected {
				names[1] = "reason"
				status = "rejected"
			}
			v = NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered(names, []NativeValue{stringValue(status), v})}
		} else if rejected {
			f.runtime.rejectPromise(out, v)
			return nil
		}
		results[i] = v
		remaining--
		if remaining == 0 {
			f.runtime.resolvePromise(out, arrayValue(results))
		}
		return nil
	}
	for i, v := range array.Array.elements {
		i := i
		f.runtime.observePromise(f.runtime.promiseFromValue(v), func(v NativeValue) error { return finish(i, v, false) }, func(v NativeValue) error { return finish(i, v, true) })
	}
	return nativePromiseValue(out)
}

func nativeClosureBuiltin(name string, invoke func([]NativeValue) (NativeValue, error)) NativeValue {
	return NativeValue{Kind: NativeBuiltinValue, Builtin: &nativeBuiltin{name: name, invoke: invoke}}
}
func (r *nativeRuntime) promiseResolvers(p *nativePromise) (NativeValue, NativeValue, *bool) {
	done := false
	resolve := nativeClosureBuiltin("resolve", func(args []NativeValue) (NativeValue, error) {
		if !done {
			done = true
			r.resolvePromise(p, arg(args, 0))
		}
		return NativeValue{}, nil
	})
	reject := nativeClosureBuiltin("reject", func(args []NativeValue) (NativeValue, error) {
		if !done {
			done = true
			r.rejectPromise(p, arg(args, 0))
		}
		return NativeValue{}, nil
	})
	return resolve, reject, &done
}
func (f *nativeFrame) constructPromise(args []NativeValue) (NativeValue, error) {
	executor := arg(args, 0)
	if !nativeCallable(executor) {
		return NativeValue{}, nativeTypeError("Promise executor must be callable")
	}
	p := f.runtime.newPromise()
	resolve, reject, done := f.runtime.promiseResolvers(p)
	_, err := f.call(executor, []NativeValue{resolve, reject})
	if err != nil && !*done {
		if reason, ok := nativeRejectionFromError(err); ok {
			*done = true
			f.runtime.rejectPromise(p, reason)
		} else {
			return NativeValue{}, err
		}
	}
	return nativePromiseValue(p), nil
}
func (f *nativeFrame) promiseFinally(receiver, handler NativeValue) NativeValue {
	next := f.runtime.newPromise()
	finish := func(input NativeValue, rejected bool) error {
		propagate := func() error {
			if rejected {
				f.runtime.rejectPromise(next, input)
			} else {
				f.runtime.resolvePromise(next, input)
			}
			return nil
		}
		if !nativeCallable(handler) {
			return propagate()
		}
		res, err := f.call(handler, nil)
		if err != nil {
			if reason, ok := nativeRejectionFromError(err); ok {
				f.runtime.rejectPromise(next, reason)
				return nil
			}
			return err
		}
		f.runtime.observePromise(f.runtime.promiseFromValue(res), func(NativeValue) error { return propagate() }, func(reason NativeValue) error { f.runtime.rejectPromise(next, reason); return nil })
		return nil
	}
	f.runtime.observePromise(receiver.Promise, func(v NativeValue) error { return finish(v, false) }, func(v NativeValue) error { return finish(v, true) })
	return nativePromiseValue(next)
}

func nativeCallable(value NativeValue) bool {
	return value.Kind == NativeFunctionValue || value.Kind == NativeBuiltinValue
}

func nativePromiseProperty(value NativeValue, property string) (NativeValue, bool) {
	if value.Kind != NativePromiseValue || value.Promise == nil {
		return NativeValue{}, false
	}
	switch property {
	case "then":
		return nativeBuiltinValue("Promise.then", value), true
	case "catch":
		return nativeBuiltinValue("Promise.catch", value), true
	case "finally":
		return nativeBuiltinValue("Promise.finally", value), true
	default:
		return NativeValue{Kind: NativeUndefined}, true
	}
}

func nativePromiseStaticProperty(value NativeValue, property string) (NativeValue, bool) {
	if value.Kind != NativeBuiltinValue || value.Builtin == nil || value.Builtin.name != "Promise" {
		return NativeValue{}, false
	}
	switch property {
	case "resolve", "reject", "all", "race", "allSettled":
		return nativeBuiltinValue("Promise."+property, NativeValue{}), true
	default:
		return NativeValue{Kind: NativeUndefined}, true
	}
}
