package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunM4RejectsTopLevelAwaitAsDouRule(t *testing.T) {
	mainFile := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, mainFile, `const value = await Promise.resolve(42); console.log(value)`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want top-level await failure")
	}
	if !strings.Contains(stderr.String(), "top-level await is not supported by Dou") {
		t.Fatalf("stderr = %q, want Dou-owned top-level await failure", stderr.String())
	}
	if strings.Contains(strings.ToLower(stderr.String()), "es2015") {
		t.Fatalf("stderr leaked internal target: %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
}

func TestRunM4InvalidDependencyStartsNoFilesystemSideEffect(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "should-not-exist.txt")

	writeFile(t, filepath.Join(dir, "worker.ts"), fmt.Sprintf(`dou.fs.writeText(%q, "bad")`, output))
	writeFile(t, filepath.Join(dir, "invalid.ts"), `await Promise.resolve()`)
	mainFile := filepath.Join(dir, "main.ts")
	writeFile(t, mainFile, `
import "./worker.ts"
import "./invalid.ts"
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want program-contract failure")
	}
	if !strings.Contains(stderr.String(), "top-level await is not supported by Dou") {
		t.Fatalf("stderr = %q, want top-level await failure", stderr.String())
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
