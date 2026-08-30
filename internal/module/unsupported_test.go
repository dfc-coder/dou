package module

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildRejectsDefaultImport(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "value.ts"), `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `import value from "./value.ts"; console.log(value)`)

	_, err := Build(entry)
	if err == nil || !strings.Contains(err.Error(), "default imports") {
		t.Fatalf("Build() error = %v, want default import failure", err)
	}
}

func TestBuildRejectsAbsoluteImport(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "value.ts")
	writeModule(t, target, `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `import { value } from `+quoteTypeScript(target)+`; console.log(value)`)

	_, err := Build(entry)
	if err == nil || !strings.Contains(err.Error(), "relative") {
		t.Fatalf("Build() error = %v, want absolute import failure", err)
	}
}

func TestBuildRejectsDynamicImport(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "value.ts"), `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `const promise = import("./value.ts"); console.log(promise)`)

	_, err := Build(entry)
	if err == nil || !strings.Contains(err.Error(), "dynamic import") {
		t.Fatalf("Build() error = %v, want dynamic import failure", err)
	}
}

func TestBuildRejectsTopLevelAwait(t *testing.T) {
	entry := filepath.Join(t.TempDir(), "main.ts")
	writeModule(t, entry, `const value = await Promise.resolve(42); console.log(value)`)

	_, err := Build(entry)
	if err == nil {
		t.Fatal("Build() error = nil, want top-level await failure")
	}
}

func quoteTypeScript(value string) string {
	return `"` + strings.ReplaceAll(filepath.ToSlash(value), `"`, `\"`) + `"`
}
