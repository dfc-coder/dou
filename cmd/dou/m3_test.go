package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunReadsAndWritesTextFiles(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.txt")
	output := filepath.Join(dir, "output.txt")
	writeFile(t, input, "hello from M3")
	mainFile := filepath.Join(dir, "main.ts")
	writeFile(t, mainFile, fmt.Sprintf(`
async function main() {
  const text = await dou.fs.readText(%q)
  await dou.fs.writeText(%q, text)
  console.log(text)
}
main()
`, input, output))

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", "--allow-read", "--allow-write", mainFile}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "hello from M3\n" {
		t.Fatalf("stdout = %q", got)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(data); got != "hello from M3" {
		t.Fatalf("output = %q", got)
	}
}

func TestRunUsesDouFSFromImportedModule(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data.txt")
	writeFile(t, data, "done")
	writeFile(t, filepath.Join(dir, "reader.ts"), fmt.Sprintf(`
export async function read() {
  return await dou.fs.readText(%q)
}
`, data))
	mainFile := filepath.Join(dir, "main.ts")
	writeFile(t, mainFile, `
import { read } from "./reader.ts"
read().then(value => console.log(value))
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", "--allow-read", "--allow-write", mainFile}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunDouFSUsesProcessWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "data.txt"), "cwd")
	mainFile := filepath.Join(dir, "src", "main.ts")
	writeFile(t, mainFile, `dou.fs.readText("./data.txt").then(value => console.log(value))`)

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir() error = %v", err)
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			t.Errorf("restore Chdir() error = %v", err)
		}
	}()

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", "--allow-read", "--allow-write", mainFile}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "cwd\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunUnhandledFilesystemFailureIsProcessFailure(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.txt")
	mainFile := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, mainFile, fmt.Sprintf(`dou.fs.readText(%q)`, missing))

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), "dou.fs.readText") {
		t.Fatalf("stderr = %q, want dou.fs.readText", stderr.String())
	}
	if strings.Contains(stderr.String(), "panic:") {
		t.Fatalf("stderr leaked Go panic: %q", stderr.String())
	}
}

func TestRunDouFSInvalidArgumentIsJavaScriptError(t *testing.T) {
	mainFile := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, mainFile, `dou.fs.readText(42)`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), "TypeError") || !strings.Contains(stderr.String(), "dou.fs.readText") {
		t.Fatalf("stderr = %q, want TypeError from dou.fs.readText", stderr.String())
	}
	if strings.Contains(stderr.String(), "panic:") {
		t.Fatalf("stderr leaked Go panic: %q", stderr.String())
	}
}

func TestRunM1GraphFailureStartsNoFilesystemSideEffect(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "should-not-exist.txt")
	writeFile(t, filepath.Join(dir, "worker.ts"), fmt.Sprintf(`
dou.fs.writeText(%q, "bad")
import "./missing.ts"
`, output))
	mainFile := filepath.Join(dir, "main.ts")
	writeFile(t, mainFile, `import "./worker.ts"`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", mainFile}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want graph failure")
	}
	if !strings.Contains(stderr.String(), "missing.ts") {
		t.Fatalf("stderr = %q, want missing.ts", stderr.String())
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("filesystem side effect occurred or stat failed: %v", err)
	}
}

func TestRunDouFSPromiseAll(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	writeFile(t, a, "A")
	writeFile(t, b, "B")
	mainFile := filepath.Join(dir, "main.ts")
	writeFile(t, mainFile, fmt.Sprintf(`
Promise.all([dou.fs.readText(%q), dou.fs.readText(%q)])
  .then(values => console.log(values.join("")))
`, a, b))

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", "--allow-read", "--allow-write", mainFile}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "AB\n" {
		t.Fatalf("stdout = %q", got)
	}
}
