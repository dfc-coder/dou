package runtime

import (
	"strings"
	"testing"
)

func TestNativePromiseLifecycleDoesNotRetainFulfilledPromises(t *testing.T) {
	runtime := &nativeRuntime{}
	for i := 0; i < 10_000; i++ {
		promise := runtime.newPromise()
		runtime.resolvePromise(promise, NativeValue{Kind: NativeNumber, Number: float64(i)})
	}

	if got := len(runtime.promises); got != 0 {
		t.Fatalf("retained promise candidates = %d, want 0", got)
	}
	if err := runtime.drainMicrotasks(); err != nil {
		t.Fatalf("drainMicrotasks() error = %v", err)
	}
}

func TestNativePromiseLifecycleDropsHandledRejections(t *testing.T) {
	runtime := &nativeRuntime{}
	promise := runtime.newPromise()
	runtime.rejectPromise(promise, nativeErrorValue("Error", "handled"))
	runtime.observePromise(
		promise,
		func(NativeValue) error { return nil },
		func(NativeValue) error { return nil },
	)

	if err := runtime.drainMicrotasks(); err != nil {
		t.Fatalf("drainMicrotasks() error = %v", err)
	}
	if got := len(runtime.promises); got != 0 {
		t.Fatalf("retained rejection candidates = %d, want 0", got)
	}
}

func TestNativePromiseLifecycleReportsUnhandledRejection(t *testing.T) {
	runtime := &nativeRuntime{}
	promise := runtime.newPromise()
	runtime.rejectPromise(promise, nativeErrorValue("Error", "boom"))

	err := runtime.drainMicrotasks()
	if err == nil || !strings.Contains(err.Error(), "unhandled promise rejection: Error: boom") {
		t.Fatalf("drainMicrotasks() error = %v", err)
	}
	if got := len(runtime.promises); got != 0 {
		t.Fatalf("retained rejection candidates after report = %d, want 0", got)
	}
}
