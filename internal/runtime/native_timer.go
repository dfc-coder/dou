package runtime

import (
	"math"
	"time"
)

type nativeTimer struct {
	id       int
	callback NativeValue
	args     []NativeValue
	delay    time.Duration
	interval bool
	cancel   chan struct{}
}

func (f *nativeFrame) nativeStartTimer(args []NativeValue, interval bool) (NativeValue, error) {
	callback := arg(args, 0)
	if !nativeCallable(callback) {
		return NativeValue{}, nativeTypeError("timer callback must be callable")
	}
	host := f.runtime.host
	if host == nil {
		return NativeValue{}, nativeTypeError("timer requires host runtime")
	}
	ms := nativeNumeric(arg(args, 1))
	if math.IsNaN(ms) || ms < 1 || ms > 2147483647 {
		ms = 1
	}
	host.nextTimerID++
	timer := &nativeTimer{id: host.nextTimerID, callback: callback, delay: time.Duration(math.Trunc(ms)) * time.Millisecond, interval: interval, cancel: make(chan struct{})}
	if len(args) > 2 {
		timer.args = append([]NativeValue(nil), args[2:]...)
	}
	host.timers[timer.id] = timer
	host.ref()
	f.scheduleNativeTimer(timer)
	return numberValue(float64(timer.id)), nil
}
func (f *nativeFrame) nativeClearTimer(id int) {
	host := f.runtime.host
	if host == nil {
		return
	}
	if timer, ok := host.timers[id]; ok {
		delete(host.timers, id)
		close(timer.cancel)
		host.unref()
	}
}
func (f *nativeFrame) scheduleNativeTimer(timer *nativeTimer) {
	host := f.runtime.host
	state := host.state
	state.workers.Add(1)
	go func() {
		defer state.workers.Done()
		t := time.NewTimer(timer.delay)
		defer t.Stop()
		select {
		case <-timer.cancel:
		case <-state.done:
		case <-t.C:
			state.post(host, func() error {
				if host.timers[timer.id] != timer {
					return nil
				}
				if !timer.interval {
					f.nativeClearTimer(timer.id)
				}
				_, err := f.call(timer.callback, timer.args)
				if err == nil && timer.interval && host.timers[timer.id] == timer {
					f.scheduleNativeTimer(timer)
				}
				return err
			})
		}
	}()
}
