package frontend

import (
	"strings"
	"testing"
)

func TestTransformRemovesTypeAnnotations(t *testing.T) {
	code, err := Transform("main.ts", []byte(`const age: number = 40`))
	if err != nil {
		t.Fatalf("Transform() error = %v", err)
	}
	if strings.Contains(string(code), ": number") {
		t.Fatalf("Transform() kept TypeScript annotation: %s", code)
	}
}

func TestTransformAcceptsBasicTypeScript(t *testing.T) {
	source := []byte(`
interface User {
  name: string
}

const user: User = { name: "Ada" }
console.log(user.name)
`)

	code, err := Transform("main.ts", source)
	if err != nil {
		t.Fatalf("Transform() error = %v", err)
	}
	if !strings.Contains(string(code), `console.log(user.name)`) {
		t.Fatalf("Transform() output does not contain executable program: %s", code)
	}
}

func TestTransformRejectsInvalidSyntax(t *testing.T) {
	_, err := Transform("broken.ts", []byte(`const =`))
	if err == nil {
		t.Fatal("Transform() error = nil, want syntax error")
	}
	if !strings.Contains(err.Error(), "broken.ts") {
		t.Fatalf("Transform() error = %q, want source filename", err)
	}
}

func TestTransformPreservesDouClassifiedForms(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "top-level await",
			source: `const value = await Promise.resolve(42); console.log(value)`,
			want:   "await Promise.resolve(42)",
		},
		{
			name:   "dynamic import",
			source: `const promise = import("./value.ts"); console.log(promise)`,
			want:   `import("./value.ts")`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := Transform("main.ts", []byte(tt.source))
			if err != nil {
				t.Fatalf("Transform() error = %v", err)
			}
			if !strings.Contains(string(code), tt.want) {
				t.Fatalf("Transform() output = %q, want containing %q", code, tt.want)
			}
		})
	}
}

func TestTransformPreservesRuntimeImportsForModuleValidation(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{name: "named import", source: `import { value } from "./value.ts"`, want: `from "./value.ts"`},
		{name: "side effect import", source: `import "./setup.ts"`, want: `import "./setup.ts"`},
		{name: "bare import", source: `import { value } from "some-package"`, want: `from "some-package"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := Transform("main.ts", []byte(tt.source))
			if err != nil {
				t.Fatalf("Transform() error = %v", err)
			}
			if !strings.Contains(string(code), tt.want) {
				t.Fatalf("Transform() output = %q, want containing %q", code, tt.want)
			}
		})
	}
}

func TestTransformKeepsRuntimeExportInformationDetectable(t *testing.T) {
	tests := []struct {
		name   string
		source string
		wants  []string
	}{
		{name: "named const", source: `export const value = 42`, wants: []string{"value", "export"}},
		{name: "default", source: `export default 42`, wants: []string{"default", "export"}},
		{name: "let", source: `export let value = 42`, wants: []string{"let value", "export"}},
		{name: "var", source: `export var value = 42`, wants: []string{"var value", "export"}},
		{name: "re-export", source: `export { value } from "./value.ts"`, wants: []string{"value", "./value.ts", "export"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, err := Transform("main.ts", []byte(tt.source))
			if err != nil {
				t.Fatalf("Transform() error = %v", err)
			}
			for _, want := range tt.wants {
				if !strings.Contains(string(code), want) {
					t.Fatalf("Transform() output = %q, want containing %q", code, want)
				}
			}
		})
	}
}

func TestTransformRemovesTypeOnlyImports(t *testing.T) {
	code, err := Transform("main.ts", []byte(`import type { User } from "./user.ts"; const name: string = "Ada"`))
	if err != nil {
		t.Fatalf("Transform() error = %v", err)
	}
	if strings.Contains(string(code), "./user.ts") || strings.Contains(string(code), "import type") {
		t.Fatalf("Transform() retained type-only import: %s", code)
	}
}
