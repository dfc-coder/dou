package runtime

import "time"

type nativeTimerHeap struct {
	entries []*nativeTimer
}

func (h *nativeTimerHeap) less(i, j int) bool {
	a, b := h.entries[i], h.entries[j]
	if a.deadline.Equal(b.deadline) {
		return a.seq < b.seq
	}
	return a.deadline.Before(b.deadline)
}

func (h *nativeTimerHeap) push(timer *nativeTimer) {
	timer.index = len(h.entries)
	h.entries = append(h.entries, timer)
	h.up(timer.index)
}

func (h *nativeTimerHeap) pop() *nativeTimer {
	if len(h.entries) == 0 {
		return nil
	}
	return h.remove(0)
}

func (h *nativeTimerHeap) remove(index int) *nativeTimer {
	last := len(h.entries) - 1
	h.swap(index, last)
	timer := h.entries[last]
	h.entries[last] = nil
	h.entries = h.entries[:last]
	timer.index = -1
	if index < len(h.entries) {
		if index > 0 && h.less(index, (index-1)/2) {
			h.up(index)
		} else {
			h.down(index)
		}
	}
	return timer
}

func (h *nativeTimerHeap) up(i int) {
	for i > 0 {
		parent := (i - 1) / 2
		if !h.less(i, parent) {
			return
		}
		h.swap(i, parent)
		i = parent
	}
}

func (h *nativeTimerHeap) down(i int) {
	for {
		left := i*2 + 1
		if left >= len(h.entries) {
			return
		}
		best := left
		right := left + 1
		if right < len(h.entries) && h.less(right, left) {
			best = right
		}
		if !h.less(best, i) {
			return
		}
		h.swap(i, best)
		i = best
	}
}

func (h *nativeTimerHeap) swap(i, j int) {
	h.entries[i], h.entries[j] = h.entries[j], h.entries[i]
	h.entries[i].index = i
	h.entries[j].index = j
}

type nativeTimer struct {
	id        int
	seq       uint64
	deadline  time.Time
	delay     time.Duration
	interval  bool
	clearable bool
	callback  func() error
	index     int
}
