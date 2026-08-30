package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunAwaitsDouSleep(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `
async function main() {
  console.log("before")
  await dou.sleep(1)
  console.log("after")
}
main()
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "before\nafter\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunUsesDouSleepFromImportedModule(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "worker.ts"), `
export async function work() {
  await dou.sleep(1)
  return "done"
}
`)
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `
import { work } from "./worker.ts"
work().then(value => console.log(value))
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunDouSleepZeroPreservesPromiseOrdering(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, filename, `
console.log("A")
dou.sleep(0).then(() => console.log("C"))
console.log("B")
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "A\nB\nC\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunDouSleepPromiseAll(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, filename, `
async function main() {
  await Promise.all([dou.sleep(1), dou.sleep(1), dou.sleep(1)])
  console.log("done")
}
main()
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunDouSleepInvalidDurationIsJavaScriptError(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, filename, `dou.sleep(0.5)`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), "RangeError") || !strings.Contains(stderr.String(), "dou.sleep") {
		t.Fatalf("stderr = %q, want RangeError from dou.sleep", stderr.String())
	}
	if strings.Contains(stderr.String(), "panic:") {
		t.Fatalf("stderr leaked Go panic: %q", stderr.String())
	}
}

func TestRunUnhandledAsyncContinuationFailure(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, filename, `
dou.sleep(1).then(() => {
  throw new Error("async boom")
})
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), "async boom") {
		t.Fatalf("stderr = %q, want async boom", stderr.String())
	}
	if strings.Contains(stderr.String(), "panic:") {
		t.Fatalf("stderr leaked Go panic: %q", stderr.String())
	}
}

func TestRunEntryFailureDoesNotWaitForSleep(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, filename, `dou.sleep(2000); throw new Error("boom")`)

	var stdout, stderr bytes.Buffer
	started := time.Now()
	status := run([]string{"run", filename}, &stdout, &stderr)
	elapsed := time.Since(started)

	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), "boom") {
		t.Fatalf("stderr = %q, want boom", stderr.String())
	}
	if elapsed >= time.Second {
		t.Fatalf("run took %v, want error before sleep duration", elapsed)
	}
}

func TestRunM1GraphFailureStartsNoSleep(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "worker.ts"), `
dou.sleep(2000).then(() => console.log("should-not-run"))
import "./missing.ts"
`)
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `import "./worker.ts"`)

	var stdout, stderr bytes.Buffer
	started := time.Now()
	status := run([]string{"run", filename}, &stdout, &stderr)
	elapsed := time.Since(started)

	if status == 0 {
		t.Fatal("status = 0, want graph failure")
	}
	if !strings.Contains(stderr.String(), "missing.ts") {
		t.Fatalf("stderr = %q, want missing.ts", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if elapsed >= time.Second {
		t.Fatalf("run took %v, graph validation should not start sleep", elapsed)
	}
}
