package runtime

import (
	"fmt"
	"sync"

	"github.com/dop251/goja"
)

type task func(*goja.Runtime) error

type eventLoop struct {
	vm *goja.Runtime

	mu      sync.Mutex
	pending []task
	wake    chan struct{}

	refs      int
	unhandled []*goja.Promise
}

func newEventLoop(vm *goja.Runtime) *eventLoop {
	return &eventLoop{
		vm:   vm,
		wake: make(chan struct{}, 1),
	}
}

// post may be called from any goroutine. The task always executes on the owner.
func (l *eventLoop) post(fn task) {
	l.mu.Lock()
	l.pending = append(l.pending, fn)
	l.mu.Unlock()

	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// ref marks host work that will produce future work for the owner.
// It is owner-only by contract.
func (l *eventLoop) ref() {
	l.refs++
}

// unref releases a reference previously acquired with ref.
// It is owner-only by contract.
func (l *eventLoop) unref() {
	if l.refs == 0 {
		panic("runtime: unbalanced unref")
	}
	l.refs--
}

func (l *eventLoop) takePending() []task {
	l.mu.Lock()
	tasks := l.pending
	l.pending = nil
	l.mu.Unlock()
	return tasks
}

func (l *eventLoop) hasPending() bool {
	l.mu.Lock()
	has := len(l.pending) > 0
	l.mu.Unlock()
	return has
}

func (l *eventLoop) trackPromiseRejection(p *goja.Promise, operation goja.PromiseRejectionOperation) {
	switch operation {
	case goja.PromiseRejectionReject:
		for _, existing := range l.unhandled {
			if existing == p {
				return
			}
		}
		l.unhandled = append(l.unhandled, p)
	case goja.PromiseRejectionHandle:
		for i, existing := range l.unhandled {
			if existing == p {
				copy(l.unhandled[i:], l.unhandled[i+1:])
				l.unhandled[len(l.unhandled)-1] = nil
				l.unhandled = l.unhandled[:len(l.unhandled)-1]
				return
			}
		}
	default:
		panic(fmt.Sprintf("runtime: unknown promise rejection operation %d", operation))
	}
}

func (l *eventLoop) unhandledPromiseError() error {
	if len(l.unhandled) == 0 {
		return nil
	}
	reason := l.unhandled[0].Result()
	if reason == nil {
		return fmt.Errorf("runtime: unhandled promise rejection")
	}
	return fmt.Errorf("runtime: unhandled promise rejection: %s", reason.String())
}

func (l *eventLoop) resetAfterFailure() {
	l.mu.Lock()
	l.pending = nil
	l.mu.Unlock()
	l.refs = 0
	l.unhandled = nil

	select {
	case <-l.wake:
	default:
	}
}

func (l *eventLoop) run(entry task) error {
	if err := entry(l.vm); err != nil {
		return err
	}
	if err := l.unhandledPromiseError(); err != nil {
		return err
	}

	for {
		for _, fn := range l.takePending() {
			if err := fn(l.vm); err != nil {
				return err
			}
			if err := l.unhandledPromiseError(); err != nil {
				return err
			}
		}

		if l.refs == 0 && !l.hasPending() {
			return nil
		}

		if l.hasPending() {
			continue
		}

		<-l.wake
	}
}
