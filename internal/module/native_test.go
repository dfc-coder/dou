package module

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildNativeOrdersDependenciesAndLinksNamedImports(t *testing.T) {
	dir := t.TempDir()
	writeNativeFile(t, filepath.Join(dir, "value.ts"), `export const value: number = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeFile(t, entry, `import { value as answer } from "./value.ts"; console.log(answer)`)

	program, err := BuildNative(entry)
	if err != nil {
		t.Fatalf("BuildNative() error = %v", err)
	}
	if len(program.Modules) != 2 {
		t.Fatalf("modules = %d, want 2", len(program.Modules))
	}
	if got := filepath.Base(program.Modules[0].Path); got != "value.ts" {
		t.Fatalf("first module = %q, want value.ts", got)
	}
	main := program.Modules[1]
	if len(main.Imports) != 1 {
		t.Fatalf("imports = %d, want 1", len(main.Imports))
	}
	if main.Imports[0].Dependency != 0 || main.Imports[0].Imported != "value" || main.Imports[0].Local != "answer" {
		t.Fatalf("import = %#v", main.Imports[0])
	}
}

func TestBuildNativeRejectsCycle(t *testing.T) {
	dir := t.TempDir()
	writeNativeFile(t, filepath.Join(dir, "a.ts"), `import "./b.ts"`)
	writeNativeFile(t, filepath.Join(dir, "b.ts"), `import "./a.ts"`)

	_, err := BuildNative(filepath.Join(dir, "a.ts"))
	if err == nil || !strings.Contains(err.Error(), "native module cycle") {
		t.Fatalf("BuildNative() error = %v, want cycle", err)
	}
}

func TestBuildNativeRejectsMissingNamedExport(t *testing.T) {
	dir := t.TempDir()
	writeNativeFile(t, filepath.Join(dir, "value.ts"), `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeFile(t, entry, `import { missing } from "./value.ts"; console.log(missing)`)

	_, err := BuildNative(entry)
	if err == nil || !strings.Contains(err.Error(), `import "missing"`) {
		t.Fatalf("BuildNative() error = %v, want missing named export", err)
	}
}

func TestBuildNativeDeduplicatesSharedDependency(t *testing.T) {
	dir := t.TempDir()
	writeNativeFile(t, filepath.Join(dir, "shared.ts"), `export const value = 1`)
	writeNativeFile(t, filepath.Join(dir, "a.ts"), `import { value } from "./shared.ts"; export const a = value`)
	writeNativeFile(t, filepath.Join(dir, "b.ts"), `import { value } from "./shared.ts"; export const b = value`)
	entry := filepath.Join(dir, "main.ts")
	writeNativeFile(t, entry, `import { a } from "./a.ts"; import { b } from "./b.ts"; console.log(a + b)`)

	program, err := BuildNative(entry)
	if err != nil {
		t.Fatalf("BuildNative() error = %v", err)
	}
	if len(program.Modules) != 4 {
		t.Fatalf("modules = %d, want 4", len(program.Modules))
	}
	count := 0
	for _, m := range program.Modules {
		if filepath.Base(m.Path) == "shared.ts" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("shared module count = %d, want 1", count)
	}
}

func writeNativeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}

func TestBuildNativeAllowsRepeatedVarButRejectsLexicalConflict(t *testing.T) {
	entry := filepath.Join(t.TempDir(), "main.ts")
	writeNativeFile(t, entry, `var x = 1; var x; var x = 2; export var y = x`)
	if _, err := BuildNative(entry); err != nil {
		t.Fatalf("repeated var: %v", err)
	}
	writeNativeFile(t, entry, `var x = 1; let x = 2`)
	if _, err := BuildNative(entry); err == nil {
		t.Fatal("var/let conflict accepted")
	}
}
