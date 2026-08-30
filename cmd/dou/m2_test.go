package main

import (
	"bytes"
	"path/filepath"
	"testing"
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
