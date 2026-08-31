package runtime

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dop251/goja"
)

func TestDouSleepPositiveResolvesWithUndefined(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
async function main() {
  const value = await dou.sleep(1)
  console.log(value === undefined)
}
main()
`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\n" {
		t.Fatalf("stdout = %q, want true", got)
	}
}

func TestDouSleepKeepsRuntimeAliveWhenPromiseIsIgnored(t *testing.T) {
	r := newTestRuntime(t, &bytes.Buffer{})
	started := time.Now()

	if err := r.Run(singleModule("main.ts", `dou.sleep(30)`)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if elapsed := time.Since(started); elapsed < 20*time.Millisecond {
		t.Fatalf("Run returned after %v, want ignored sleep to keep runtime alive", elapsed)
	}
	if r.loop.refs != 0 {
		t.Fatalf("refs = %d, want 0", r.loop.refs)
	}
}

func TestDouSleepPositiveContinuationRuns(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	if err := r.Run(singleModule("main.ts", `dou.sleep(1).then(() => console.log("done"))`)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q, want done", got)
	}
}

func TestDouSleepNonPositiveStartsNoHostLifetime(t *testing.T) {
	for _, milliseconds := range []int64{0, -1} {
		t.Run(fmt.Sprintf("%d", milliseconds), func(t *testing.T) {
			r := newTestRuntime(t, &bytes.Buffer{})
			value := r.sleep(goja.FunctionCall{Arguments: []goja.Value{r.vm.ToValue(milliseconds)}})

			promise, ok := value.Export().(*goja.Promise)
			if !ok {
				t.Fatalf("sleep() returned %T, want Promise", value.Export())
			}
			if promise.State() != goja.PromiseStateFulfilled {
				t.Fatalf("Promise state = %v, want fulfilled", promise.State())
			}
			if r.loop.refs != 0 {
				t.Fatalf("refs = %d, want 0", r.loop.refs)
			}
			if r.run != nil {
				t.Fatal("non-positive sleep unexpectedly required an active run")
			}
		})
	}
}

func TestDouSleepFulfilledPromiseContinuationRemainsAsynchronous(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
console.log("A")
dou.sleep(0).then(() => console.log("C"))
console.log("B")
`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "A\nB\nC\n" {
		t.Fatalf("stdout = %q, want A B C", got)
	}
}

func TestDouSleepValidatesDuration(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		wantError  string
	}{
		{name: "string", expression: `"10"`, wantError: "TypeError"},
		{name: "fraction", expression: `0.5`, wantError: "RangeError"},
		{name: "NaN", expression: `NaN`, wantError: "RangeError"},
		{name: "infinity", expression: `Infinity`, wantError: "RangeError"},
		{name: "overflow", expression: fmt.Sprintf("%d", maxSleepMilliseconds+1), wantError: "RangeError"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout bytes.Buffer
			r := newTestRuntime(t, &stdout)
			source := fmt.Sprintf(`
try {
  dou.sleep(%s)
} catch (err) {
  console.log(err.name)
}
`, tt.expression)

			if err := r.Run(singleModule("main.ts", source)); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if got := strings.TrimSpace(stdout.String()); got != tt.wantError {
				t.Fatalf("stdout = %q, want %q", got, tt.wantError)
			}
			if r.loop.refs != 0 {
				t.Fatalf("refs = %d, want 0", r.loop.refs)
			}
		})
	}
}

func TestDouSleepMultipleOutstandingOperationsComplete(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
async function main() {
  await Promise.all([dou.sleep(1), dou.sleep(1), dou.sleep(1)])
  console.log("done")
}
main()
`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q, want done", got)
	}
	if r.loop.refs != 0 {
		t.Fatalf("refs = %d, want 0", r.loop.refs)
	}
}

func TestFatalRunCancelsOutstandingSleep(t *testing.T) {
	r := newTestRuntime(t, &bytes.Buffer{})
	started := time.Now()

	err := r.Run(singleModule("main.ts", `dou.sleep(2000); throw new Error("boom")`))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Run() error = %v, want boom", err)
	}
	if elapsed := time.Since(started); elapsed >= time.Second {
		t.Fatalf("fatal Run took %v, want cancellation before sleep duration", elapsed)
	}
	if r.loop.refs != 0 {
		t.Fatalf("refs = %d after failed run, want 0", r.loop.refs)
	}
}

func TestFailedRunLeavesNoStaleSleepCompletion(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	if err := r.Run(singleModule("first.ts", `dou.sleep(1000); throw new Error("first failed")`)); err == nil {
		t.Fatal("first Run() error = nil, want failure")
	}
	if err := r.Run(singleModule("second.ts", `console.log("second")`)); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if got := stdout.String(); got != "second\n" {
		t.Fatalf("stdout = %q, want only second run output", got)
	}
}

func TestUnhandledAsyncContinuationFailureEndsRun(t *testing.T) {
	r := newTestRuntime(t, &bytes.Buffer{})

	err := r.Run(singleModule("main.ts", `
dou.sleep(1).then(() => {
  throw new Error("async boom")
})
`))
	if err == nil {
		t.Fatal("Run() error = nil, want unhandled rejection")
	}
	if !strings.Contains(err.Error(), "async boom") {
		t.Fatalf("Run() error = %q, want async boom", err)
	}
}

func TestHandledAsyncContinuationFailureDoesNotEndRun(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
dou.sleep(1)
  .then(() => { throw new Error("handled") })
  .catch(() => console.log("caught"))
`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "caught\n" {
		t.Fatalf("stdout = %q, want caught", got)
	}
}
