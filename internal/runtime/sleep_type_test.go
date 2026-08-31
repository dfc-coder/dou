package runtime

import (
	"bytes"
	"testing"
)

func TestDouSleepRejectsNumberObjects(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
try {
  dou.sleep(new Number(1))
} catch (err) {
  console.log(err.name)
}
`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "TypeError\n" {
		t.Fatalf("stdout = %q, want TypeError", got)
	}
}

func TestDouSleepRejectsMissingDuration(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
try {
  dou.sleep()
} catch (err) {
  console.log(err.name)
}
`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "TypeError\n" {
		t.Fatalf("stdout = %q, want TypeError", got)
	}
}

func TestDouSleepRangeErrorDoesNotDependOnMutableGlobalBinding(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
globalThis.RangeError = 1
try {
  dou.sleep(0.5)
} catch (err) {
  console.log(err.name)
}
`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "RangeError\n" {
		t.Fatalf("stdout = %q, want RangeError", got)
	}
}
