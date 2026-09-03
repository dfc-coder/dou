package module

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildRejectsDefaultImportUntilLoweringSupportsIt(t *testing.T) {
	dir := t.TempDir()
	writeNativeFile(t, filepath.Join(dir, "value.ts"), `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeFile(t, entry, `import value from "./value.ts"; console.log(value)`)

	_, err := Build(entry)
	if err == nil {
		t.Fatal("Build() error = nil, want current lowering-gap failure")
	}
}

func TestBuildRejectsAbsoluteImportUntilLoweringSupportsIt(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "value.ts")
	writeNativeFile(t, target, `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeFile(t, entry, `import { value } from `+quoteTypeScript(target)+`; console.log(value)`)

	_, err := Build(entry)
	if err == nil || !strings.Contains(err.Error(), "relative") {
		t.Fatalf("Build() error = %v, want current absolute-import lowering gap", err)
	}
}

func TestBuildRejectsDynamicImportUntilLoweringSupportsIt(t *testing.T) {
	dir := t.TempDir()
	writeNativeFile(t, filepath.Join(dir, "value.ts"), `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeFile(t, entry, `const promise = import("./value.ts"); console.log(promise)`)

	_, err := Build(entry)
	if err == nil {
		t.Fatal("Build() error = nil, want current dynamic-import lowering gap")
	}
}

func TestBuildAllowsTopLevelAwait(t *testing.T) {
	entry := filepath.Join(t.TempDir(), "main.ts")
	writeNativeFile(t, entry, `const value = await Promise.resolve(42); console.log(value)`)

	if _, err := Build(entry); err != nil {
		t.Fatalf("Build() error = %v, want top-level await accepted", err)
	}
}

func TestBuildAllowsAwaitInsideAsyncFunction(t *testing.T) {
	entry := filepath.Join(t.TempDir(), "main.ts")
	writeNativeFile(t, entry, `
async function main() {
  const value = await Promise.resolve(42)
  console.log(value)
}
main()
`)

	if _, err := Build(entry); err != nil {
		t.Fatalf("Build() error = %v, want async function await accepted", err)
	}
}

func quoteTypeScript(value string) string {
	return `"` + strings.ReplaceAll(filepath.ToSlash(value), `"`, `\"`) + `"`
}
