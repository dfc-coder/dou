package runtime

import (
	"errors"
	"fmt"
	"io"
	"math"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"
)

// Limits bounds execution when non-zero. Heap is best-effort and MaxStack only
// changes the catchable JavaScript call-depth limit.
type Limits struct {
	MaxTime   time.Duration
	MaxHeap   uint64
	MaxOutput int64
	MaxStack  int
}

type nativeBudgetError struct{ limit string }

func (e nativeBudgetError) Error() string { return "dou: limit exceeded: " + e.limit }

// IsLimitExceeded reports whether err is an uncatchable runtime budget stop.
func IsLimitExceeded(err error) bool {
	var budget nativeBudgetError
	return errors.As(err, &budget)
}

const nativeFuelPeriod int32 = 1 << 14
const nativeAllocationCap = 1 << 29

type limitedWriter struct {
	writer io.Writer
	limit  int64
	used   int64
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.limit <= 0 {
		return w.writer.Write(p)
	}
	remaining := w.limit - w.used
	if remaining <= 0 {
		return 0, nativeBudgetError{limit: "max-output"}
	}
	if int64(len(p)) > remaining {
		n, err := w.writer.Write(p[:remaining])
		w.used += int64(n)
		if err != nil {
			return n, err
		}
		return n, nativeBudgetError{limit: "max-output"}
	}
	n, err := w.writer.Write(p)
	w.used += int64(n)
	return n, err
}

// tick spends one unit of fuel on a back-edge or call. The fast path is a
// decrement and a compare; deadline and heap are only read when the fuel runs
// out. With no limits the fuel is so large that refuel is practically never
// reached.
func (r *nativeRuntime) tick() error {
	r.fuel--
	if r.fuel > 0 {
		return nil
	}
	return r.refuel()
}

func (r *nativeRuntime) refuel() error {
	r.fuel = r.fuelPeriod()
	return r.pollBudget()
}

func (r *nativeRuntime) fuelPeriod() int32 {
	if r.limits.MaxTime > 0 || r.limits.MaxHeap > 0 {
		return nativeFuelPeriod
	}
	return math.MaxInt32
}

func (r *nativeRuntime) pollBudget() error {
	if r.limits.MaxTime > 0 && time.Since(r.started) >= r.limits.MaxTime {
		return nativeBudgetError{limit: "max-time"}
	}
	if r.limits.MaxHeap == 0 {
		return nil
	}
	if r.heapObjects() <= r.limits.MaxHeap {
		return nil
	}
	// Over the limit: collect before deciding so garbage is not counted, but
	// force a GC at most every 20 ms so a program hovering near the limit
	// cannot turn every poll into a collection.
	if time.Since(r.lastHeapGC) < 20*time.Millisecond {
		return nil
	}
	runtime.GC()
	r.lastHeapGC = time.Now()
	if r.heapObjects() > r.limits.MaxHeap {
		return nativeBudgetError{limit: "max-heap"}
	}
	return nil
}

func (r *nativeRuntime) heapObjects() uint64 {
	metrics.Read(r.heapSample)
	return r.heapSample[0].Value.Uint64()
}

func (r *nativeRuntime) checkArrayLength(value float64) error {
	if value < 0 || math.IsNaN(value) || math.Trunc(value) != value || value > float64(r.allocLimit()) {
		return nativeRangeError("Invalid array length")
	}
	r.charge(int(value) >> 3)
	return nil
}

// charge makes allocation-heavy loops spend fuel in proportion to what they
// allocate, so the heap is sampled soon after a burst instead of a fixed
// number of back-edges later (a loop of 100 KB arrays would otherwise outrun
// the poll by gigabytes). Callers pass roughly one unit per 768 bytes.
func (r *nativeRuntime) charge(units int) {
	r.fuel -= int32(min(units, math.MaxInt32/2))
}

// allocLimit is the largest single allocation (elements or bytes) a program may
// request: a fixed cap, lowered to half of --max-heap when one is set.
func (r *nativeRuntime) allocLimit() int {
	limit := uint64(nativeAllocationCap)
	if r.limits.MaxHeap > 0 && r.limits.MaxHeap/2 < limit {
		limit = r.limits.MaxHeap / 2
	}
	return int(limit)
}

func (r *nativeRuntime) allocTooLarge(n int) bool {
	return n < 0 || n > r.allocLimit()
}

func (r *nativeRuntime) checkStringLength(n int) error {
	if r.allocTooLarge(n) {
		return nativeRangeError("Invalid string length")
	}
	r.charge(n >> 9)
	return nil
}

func ParseLimitSize(value string) (uint64, error) {
	value = strings.TrimSpace(value)
	units := []struct {
		suffix string
		scale  uint64
	}{{"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10}, {"GB", 1_000_000_000}, {"MB", 1_000_000}, {"KB", 1_000}, {"B", 1}}
	for _, unit := range units {
		if strings.HasSuffix(value, unit.suffix) {
			n, err := parsePositiveInt(strings.TrimSuffix(value, unit.suffix))
			if err != nil || n > int(^uint(0)>>1)/int(unit.scale) {
				return 0, fmt.Errorf("invalid size %q", value)
			}
			return uint64(n) * unit.scale, nil
		}
	}
	n, err := parsePositiveInt(value)
	return uint64(n), err
}

func parsePositiveInt(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid positive integer %q", value)
	}
	return n, nil
}
