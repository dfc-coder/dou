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

func TestRunTypeScriptModules(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "math.ts"), `
export function add(a: number, b: number) {
  return a + b
}
`)
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `
import { add } from "./math.ts"
console.log(add(20, 22))
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q, want 42", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunTypeScriptClassExport(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "math.ts"), `
export class MathService {
  static add(a: number, b: number): number {
    return a + b
  }
}
`)
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `
import { MathService } from "./math.ts"
console.log(MathService.add(12, 23))
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "35\n" {
		t.Fatalf("stdout = %q, want 35", got)
	}
}

func TestRunTypeScriptNamedImportAlias(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "math.ts"), `export function add(a: number, b: number) { return a + b }`)
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `import { add as sum } from "./math.ts"; console.log(sum(20, 22))`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q, want 42", got)
	}
}

func TestRunInitializesDependenciesBeforeImporter(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "setup.ts"), `console.log("setup")`)
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `import "./setup.ts"; console.log("main")`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "setup\nmain\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunInitializesSharedDependencyOnce(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "shared.ts"), `console.log("shared"); export const value = 1`)
	writeFile(t, filepath.Join(dir, "a.ts"), `import { value } from "./shared.ts"; export const a = value`)
	writeFile(t, filepath.Join(dir, "b.ts"), `import { value } from "./shared.ts"; export const b = value`)
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `import { a } from "./a.ts"; import { b } from "./b.ts"; console.log(a, b)`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "shared\n1 1\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunValidatesCompleteModuleGraphBeforeExecution(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		wantError string
	}{
		{
			name: "missing transitive dependency",
			files: map[string]string{
				"main.ts": `import "./a.ts"; console.log("main")`,
				"a.ts":    `console.log("a"); import "./missing.ts"`,
			},
			wantError: "missing.ts",
		},
		{
			name: "transitive syntax error",
			files: map[string]string{
				"main.ts":   `import "./a.ts"; console.log("main")`,
				"a.ts":      `console.log("a"); import "./broken.ts"`,
				"broken.ts": `const =`,
			},
			wantError: "broken.ts",
		},
		{
			name: "cycle",
			files: map[string]string{
				"main.ts": `import "./a.ts"; console.log("main")`,
				"a.ts":    `console.log("a"); import "./b.ts"`,
				"b.ts":    `import "./a.ts"`,
			},
			wantError: "module cycle",
		},
		{
			name: "missing named export",
			files: map[string]string{
				"main.ts": `import { subtract } from "./math.ts"; console.log("main", subtract)`,
				"math.ts": `console.log("math"); export const add = 1`,
			},
			wantError: "subtract",
		},
		{
			name: "unsupported mutable export",
			files: map[string]string{
				"main.ts":  `import { value } from "./value.ts"; console.log(value)`,
				"value.ts": `console.log("value"); export let value = 1`,
			},
			wantError: "mutable runtime exports",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tt.files {
				writeFile(t, filepath.Join(dir, name), content)
			}

			var stdout, stderr bytes.Buffer
			status := run([]string{"run", filepath.Join(dir, "main.ts")}, &stdout, &stderr)
			if status == 0 {
				t.Fatalf("status = 0, want failure")
			}
			if !strings.Contains(stderr.String(), tt.wantError) {
				t.Fatalf("stderr = %q, want containing %q", stderr.String(), tt.wantError)
			}
			if stdout.Len() != 0 {
				t.Fatalf("stdout = %q, want empty", stdout.String())
			}
		})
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

func TestRunAcceptsProgramArguments(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `console.log(dou.args.join(","))`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename, "alpha", "42"}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "alpha,42\n" {
		t.Fatalf("stdout = %q, want %q", got, "alpha,42\n")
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
	real, err := filepath.EvalSymlinks(filename)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filepath.ToSlash(stderr.String()), filepath.ToSlash(real)) {
		t.Fatalf("stderr = %q, want canonical filename %q", stderr.String(), real)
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
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
