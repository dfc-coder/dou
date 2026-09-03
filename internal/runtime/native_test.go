package runtime

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/dfc-coder/dou/internal/module"
)

func TestNativeCoreExecutesTypeScriptWithoutJavaScript(t *testing.T) {
	program, err := module.CompileNative("main.ts", []byte(`
const x: number = 20
const y: number = 22
console.log(x + y)
`))
	if err != nil {
		t.Fatalf("CompileNative() error = %v", err)
	}

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeCoreStringAddition(t *testing.T) {
	program, err := module.CompileNative("main.ts", []byte(`
const name: string = "world"
console.log("hello " + name)
`))
	if err != nil {
		t.Fatalf("CompileNative() error = %v", err)
	}

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "hello world\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeModulesExecuteDependencyBeforeImporter(t *testing.T) {
	dir := t.TempDir()
	writeNativeRuntimeFile(t, filepath.Join(dir, "setup.ts"), `console.log("setup")`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeRuntimeFile(t, entry, `import "./setup.ts"; console.log("main")`)

	program, err := module.BuildNative(entry)
	if err != nil {
		t.Fatalf("BuildNative() error = %v", err)
	}
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "setup\nmain\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeModulesImportConstAlias(t *testing.T) {
	dir := t.TempDir()
	writeNativeRuntimeFile(t, filepath.Join(dir, "value.ts"), `export const value: number = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeRuntimeFile(t, entry, `import { value as answer } from "./value.ts"; console.log(answer)`)

	program, err := module.BuildNative(entry)
	if err != nil {
		t.Fatalf("BuildNative() error = %v", err)
	}
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeModulesExecuteExportedFunction(t *testing.T) {
	dir := t.TempDir()
	writeNativeRuntimeFile(t, filepath.Join(dir, "math.ts"), `
export function add(a: number, b: number): number {
  return a + b
}
`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeRuntimeFile(t, entry, `import { add } from "./math.ts"; console.log(add(20, 22))`)

	program, err := module.BuildNative(entry)
	if err != nil {
		t.Fatalf("BuildNative() error = %v", err)
	}
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeModulesExecuteExportedClassStaticMethod(t *testing.T) {
	dir := t.TempDir()
	writeNativeRuntimeFile(t, filepath.Join(dir, "math.ts"), `
export class MathService {
  static add(a: number, b: number): number {
    return a + b
  }
}
`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeRuntimeFile(t, entry, `import { MathService } from "./math.ts"; console.log(MathService.add(12, 23))`)

	program, err := module.BuildNative(entry)
	if err != nil {
		t.Fatalf("BuildNative() error = %v", err)
	}
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "35\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeSharedModuleInitializesOnce(t *testing.T) {
	dir := t.TempDir()
	writeNativeRuntimeFile(t, filepath.Join(dir, "shared.ts"), `console.log("shared"); export const value = 1`)
	writeNativeRuntimeFile(t, filepath.Join(dir, "a.ts"), `import { value } from "./shared.ts"; export const a = value`)
	writeNativeRuntimeFile(t, filepath.Join(dir, "b.ts"), `import { value } from "./shared.ts"; export const b = value`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeRuntimeFile(t, entry, `import { a } from "./a.ts"; import { b } from "./b.ts"; console.log(a, b)`)

	program, err := module.BuildNative(entry)
	if err != nil {
		t.Fatalf("BuildNative() error = %v", err)
	}
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "shared\n1 1\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func writeNativeRuntimeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}
