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
