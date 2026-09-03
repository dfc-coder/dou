package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunM4SupportsTopLevelAwait(t *testing.T) {
	mainFile := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, mainFile, `const value = await Promise.resolve(42); console.log(value)`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q, want %q", got, "42\n")
	}
}

func TestRunM4WaitsForAsyncDependencyBeforeImporter(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "dependency.ts"), `
await dou.sleep(1)
export const value: string = "ready"
`)
	mainFile := filepath.Join(dir, "main.ts")
	writeFile(t, mainFile, `
import { value } from "./dependency.ts"
console.log(value)
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "ready\n" {
		t.Fatalf("stdout = %q, want %q", got, "ready\n")
	}
}

func TestRunM4InvalidDependencyStartsNoFilesystemSideEffect(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "should-not-exist.txt")

	writeFile(t, filepath.Join(dir, "worker.ts"), fmt.Sprintf(`dou.fs.writeText(%q, "bad")`, output))
	writeFile(t, filepath.Join(dir, "invalid.ts"), `const = 42`)
	mainFile := filepath.Join(dir, "main.ts")
	writeFile(t, mainFile, `
import "./worker.ts"
import "./invalid.ts"
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want complete-program validation failure")
	}
	if strings.TrimSpace(stderr.String()) == "" {
		t.Fatal("stderr is empty, want TypeScript syntax diagnostic")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("filesystem side effect occurred or stat failed: %v", err)
	}
}

func TestRunM4PreservesAsyncFunctionAwait(t *testing.T) {
	mainFile := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, mainFile, `
async function main() {
  const value = await Promise.resolve(42)
  console.log(value)
}
main()
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q, want %q", got, "42\n")
	}
}
