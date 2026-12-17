package runtime

import (
	"math"
	"time"
)

const nativeMaxLiveTimers = 1 << 18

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
	delay := time.Duration(math.Trunc(ms)) * time.Millisecond
	if len(host.timers) >= nativeMaxLiveTimers {
		return NativeValue{}, nativeRangeError("Too many pending timers")
	}
	host.nextTimerID++
	timer := &nativeTimer{id: host.nextTimerID, delay: delay, interval: interval, clearable: true}
	if len(args) > 2 {
		values := append([]NativeValue(nil), args[2:]...)
		timer.callback = func() error { _, err := f.call(callback, values); return err }
	} else {
		timer.callback = func() error { _, err := f.call(callback, nil); return err }
	}
	f.addTimer(timer)
	return numberValue(float64(timer.id)), nil
}

func (f *nativeFrame) addTimer(timer *nativeTimer) {
	host := f.runtime.host
	host.timerSeq++
	timer.seq = host.timerSeq
	timer.deadline = time.Now().Add(timer.delay)
	host.timers[timer.id] = timer
	host.timerHeap.push(timer)
	host.ref()
}

func (f *nativeFrame) nativeClearTimer(id int) {
	host := f.runtime.host
	if host == nil {
		return
	}
	if timer, ok := host.timers[id]; ok && timer.clearable {
		delete(host.timers, id)
		if timer.index >= 0 {
			host.timerHeap.remove(timer.index)
		}
		host.unref()
	}
}
