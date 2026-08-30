package runtime

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dop251/goja"
)

func TestLoopRunsEntryOnOwner(t *testing.T) {
	vm := goja.New()
	loop := newEventLoop(vm)

	err := loop.run(func(got *goja.Runtime) error {
		if got != vm {
			t.Fatal("entry received a different Goja runtime")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
}

func TestLoopPostExecutesQueuedTask(t *testing.T) {
	loop := newEventLoop(goja.New())
	loop.ref()

	done := make(chan struct{})
	go func() {
		loop.post(func(*goja.Runtime) error {
			defer loop.unref()
			close(done)
			return nil
		})
	}()

	if err := loop.run(func(*goja.Runtime) error { return nil }); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	<-done
}

func TestLoopPreservesSequentialPostOrder(t *testing.T) {
	loop := newEventLoop(goja.New())
	loop.ref()

	var got []int
	go func() {
		loop.post(func(*goja.Runtime) error {
			got = append(got, 1)
			return nil
		})
		loop.post(func(*goja.Runtime) error {
			got = append(got, 2)
			loop.unref()
			return nil
		})
	}()

	if err := loop.run(func(*goja.Runtime) error { return nil }); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !reflect.DeepEqual(got, []int{1, 2}) {
		t.Fatalf("posted order = %v, want [1 2]", got)
	}
}

func TestLoopRefKeepsRuntimeAlive(t *testing.T) {
	loop := newEventLoop(goja.New())
	loop.ref()
	release := make(chan struct{})

	go func() {
		<-release
		loop.post(func(*goja.Runtime) error {
			loop.unref()
			return nil
		})
	}()

	if err := loop.run(func(*goja.Runtime) error {
		close(release)
		return nil
	}); err != nil {
		t.Fatalf("run() error = %v", err)
	}
}

func TestLoopExitsWhenIdle(t *testing.T) {
	loop := newEventLoop(goja.New())
	called := false

	if err := loop.run(func(*goja.Runtime) error {
		called = true
		return nil
	}); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !called {
		t.Fatal("entry was not executed")
	}
}

func TestLoopCompletionRunsBeforeFinalUnref(t *testing.T) {
	loop := newEventLoop(goja.New())
	loop.ref()
	completed := false

	loop.post(func(*goja.Runtime) error {
		completed = true
		loop.unref()
		return nil
	})

	if err := loop.run(func(*goja.Runtime) error { return nil }); err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if !completed {
		t.Fatal("completion did not execute")
	}
	if loop.refs != 0 {
		t.Fatalf("refs = %d, want 0", loop.refs)
	}
}

func TestLoopPropagatesTaskError(t *testing.T) {
	loop := newEventLoop(goja.New())
	want := errors.New("task failed")
	loop.post(func(*goja.Runtime) error { return want })

	err := loop.run(func(*goja.Runtime) error { return nil })
	if !errors.Is(err, want) {
		t.Fatalf("run() error = %v, want %v", err, want)
	}
}
