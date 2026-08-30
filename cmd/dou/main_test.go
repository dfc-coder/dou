package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunTypeScriptHelloWorld(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `const name: string = "world"; console.log(`+"`hello ${name}`"+`)`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "hello world\n" {
		t.Fatalf("stdout = %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunDoesNotPromiseSemanticTypeChecking(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, filename, `const age: number = "hello"; console.log(age)`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "hello\n" {
		t.Fatalf("stdout = %q, want %q", got, "hello\n")
	}
}

func TestRunDoesNotCreateGeneratedJavaScript(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `console.log("hello")`)

	var stdout, stderr bytes.Buffer
	if status := run([]string{"run", filename}, &stdout, &stderr); status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}

	_, err := os.Stat(filepath.Join(dir, "main.js"))
	if !os.IsNotExist(err) {
		t.Fatalf("main.js exists or stat failed unexpectedly: %v", err)
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run([]string{"foo", "main.ts"}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), `unknown command "foo"`) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsMissingArgument(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run([]string{"run"}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), usage) {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunRejectsExtraArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run([]string{"run", "main.ts", "extra"}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
}

func TestRunRejectsMissingFile(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "missing.ts")
	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), filename) {
		t.Fatalf("stderr = %q, want filename", stderr.String())
	}
}

func TestRunRejectsNonTypeScriptFile(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "main.js")
	writeFile(t, filename, `console.log("hello")`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), ".ts") {
		t.Fatalf("stderr = %q, want .ts diagnostic", stderr.String())
	}
}

func TestRunReturnsFailureOnFrontendError(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "broken.ts")
	writeFile(t, filename, `const =`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), filename) {
		t.Fatalf("stderr = %q, want filename", stderr.String())
	}
}

func TestRunReturnsFailureOnRuntimeException(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "boom.ts")
	writeFile(t, filename, `throw new Error("boom")`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status == 0 {
		t.Fatal("status = 0, want failure")
	}
	if !strings.Contains(stderr.String(), "boom") {
		t.Fatalf("stderr = %q, want boom", stderr.String())
	}
	if strings.Contains(stderr.String(), "panic:") {
		t.Fatalf("stderr leaked Go panic: %q", stderr.String())
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
