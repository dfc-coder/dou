package module

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildCreatesDependencyFirstProgram(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "math.ts"), `
export function add(a: number, b: number) {
  return a + b
}
`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `
import { add } from "./math.ts"
console.log(add(20, 22))
`)

	program, err := Build(entry)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(program.Modules) != 2 {
		t.Fatalf("len(Modules) = %d, want 2", len(program.Modules))
	}
	if got := filepath.Base(program.Modules[0].Path); got != "math.ts" {
		t.Fatalf("Modules[0] = %q, want math.ts", got)
	}
	if got := filepath.Base(program.Modules[1].Path); got != "main.ts" {
		t.Fatalf("Modules[1] = %q, want main.ts", got)
	}
	if !reflect.DeepEqual(program.Modules[1].Dependencies, []int{0}) {
		t.Fatalf("main dependencies = %v, want [0]", program.Modules[1].Dependencies)
	}
	code := string(program.Modules[1].Code)
	if strings.Contains(code, "import ") || strings.Contains(code, "export ") {
		t.Fatalf("wrapper retained module syntax: %s", code)
	}
	if !strings.Contains(code, `const add = __dou_imports[0]["add"];`) {
		t.Fatalf("wrapper missing import binding: %s", code)
	}
}

func TestBuildResolvesNestedImportsRelativeToImporter(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "shared", "value.ts"), `export const value = 42`)
	writeModule(t, filepath.Join(dir, "feature", "service.ts"), `
import { value } from "../shared/value.ts"
export const answer = value
`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `import { answer } from "./feature/service.ts"; console.log(answer)`)

	program, err := Build(entry)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	got := []string{
		filepath.Base(program.Modules[0].Path),
		filepath.Base(program.Modules[1].Path),
		filepath.Base(program.Modules[2].Path),
	}
	if !reflect.DeepEqual(got, []string{"value.ts", "service.ts", "main.ts"}) {
		t.Fatalf("module order = %v", got)
	}
}

func TestBuildPreservesSiblingImportOrder(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "a.ts"), `export const a = 1`)
	writeModule(t, filepath.Join(dir, "b.ts"), `export const b = 2`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `
import { b } from "./b.ts"
import { a } from "./a.ts"
console.log(a, b)
`)

	program, err := Build(entry)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	got := []string{filepath.Base(program.Modules[0].Path), filepath.Base(program.Modules[1].Path)}
	if !reflect.DeepEqual(got, []string{"b.ts", "a.ts"}) {
		t.Fatalf("sibling order = %v, want [b.ts a.ts]", got)
	}
}

func TestBuildDeduplicatesSharedDependency(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "shared.ts"), `export const value = 1`)
	writeModule(t, filepath.Join(dir, "a.ts"), `import { value } from "./shared.ts"; export const a = value`)
	writeModule(t, filepath.Join(dir, "b.ts"), `import { value } from "./shared.ts"; export const b = value`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `import { a } from "./a.ts"; import { b } from "./b.ts"; console.log(a, b)`)

	program, err := Build(entry)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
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

func TestBuildAcceptsSingleQuotedSpecifier(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "value.ts"), `export const value = 42`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `import { value } from './value.ts'; console.log(value)`)

	if _, err := Build(entry); err != nil {
		t.Fatalf("Build() error = %v", err)
	}
}

func TestBuildRejectsUnsupportedSpecifierForms(t *testing.T) {
	tests := []struct {
		name       string
		importLine string
		want       string
	}{
		{name: "missing extension", importLine: `import { value } from "./value"`, want: ".ts"},
		{name: "bare", importLine: `import { value } from "some-package"`, want: "relative"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeModule(t, filepath.Join(dir, "value.ts"), `export const value = 42`)
			entry := filepath.Join(dir, "main.ts")
			writeModule(t, entry, tt.importLine)

			_, err := Build(entry)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Build() error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestBuildRejectsDefaultNamespaceMutableAndReExports(t *testing.T) {
	tests := []struct {
		name  string
		entry string
		other string
		want  string
	}{
		{name: "default export", entry: `export default 42`, want: "default exports"},
		{name: "export let", entry: `export let value = 42`, want: "mutable runtime exports"},
		{name: "export var", entry: `export var value = 42`, want: "mutable runtime exports"},
		{name: "namespace import", entry: `import * as values from "./other.ts"; console.log(values)`, other: `export const value = 42`, want: "namespace imports"},
		{name: "re-export", entry: `export { value } from "./other.ts"`, other: `export const value = 42`, want: "re-exports"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			entry := filepath.Join(dir, "main.ts")
			writeModule(t, entry, tt.entry)
			if tt.other != "" {
				writeModule(t, filepath.Join(dir, "other.ts"), tt.other)
			}

			_, err := Build(entry)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Build() error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestBuildRejectsMissingNamedExport(t *testing.T) {
	dir := t.TempDir()
	writeModule(t, filepath.Join(dir, "math.ts"), `export const add = 1`)
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `import { subtract } from "./math.ts"; console.log(subtract)`)

	_, err := Build(entry)
	if err == nil {
		t.Fatal("Build() error = nil, want missing export failure")
	}
	if !strings.Contains(err.Error(), "subtract") || !strings.Contains(err.Error(), "math.ts") {
		t.Fatalf("Build() error = %q", err)
	}
}

func TestBuildRejectsDirectAndIndirectCycles(t *testing.T) {
	t.Run("direct", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, filepath.Join(dir, "a.ts"), `import "./b.ts"`)
		writeModule(t, filepath.Join(dir, "b.ts"), `import "./a.ts"`)

		_, err := Build(filepath.Join(dir, "a.ts"))
		if err == nil || !strings.Contains(err.Error(), "a.ts -> b.ts -> a.ts") {
			t.Fatalf("Build() error = %v", err)
		}
	})

	t.Run("indirect", func(t *testing.T) {
		dir := t.TempDir()
		writeModule(t, filepath.Join(dir, "main.ts"), `import "./a.ts"`)
		writeModule(t, filepath.Join(dir, "a.ts"), `import "./b.ts"`)
		writeModule(t, filepath.Join(dir, "b.ts"), `import "./c.ts"`)
		writeModule(t, filepath.Join(dir, "c.ts"), `import "./a.ts"`)

		_, err := Build(filepath.Join(dir, "main.ts"))
		if err == nil || !strings.Contains(err.Error(), "a.ts -> b.ts -> c.ts -> a.ts") {
			t.Fatalf("Build() error = %v", err)
		}
	})
}

func TestBuildSupportsLocalNamedExportAlias(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "main.ts")
	writeModule(t, entry, `
const value = 42
export { value as answer }
console.log(value)
`)

	program, err := Build(entry)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	code := string(program.Modules[0].Code)
	if !strings.Contains(code, `"answer":value`) {
		t.Fatalf("wrapper missing aliased export: %s", code)
	}
}

func writeModule(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
