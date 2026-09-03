package runtime

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dfc-coder/dou/internal/module"
)

func runNativeSource(t *testing.T, source string) (string, error) {
	t.Helper()
	program, err := module.CompileNative("main.ts", []byte(source))
	if err != nil {
		return "", err
	}
	var stdout bytes.Buffer
	err = RunNative(program, &stdout)
	return stdout.String(), err
}

func TestNativeN3ArraysObjectsAndMutation(t *testing.T) {
	got, err := runNativeSource(t, `
const values = [10, 20, 30]
const point = { x: 12, y: 23 }
values[1] = 42
point.x = 35
console.log(values[1], values.length, point.x, Array.isArray(values), values.join("|"))
`)
	if err != nil {
		t.Fatalf("native execution failed: %v", err)
	}
	if got != "42 3 35 true 10|42|30\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeN3ArrowClosure(t *testing.T) {
	got, err := runNativeSource(t, `
function makeAdder(x: number) {
  return (y: number) => x + y
}
const add20 = makeAdder(20)
console.log(add20(22))
`)
	if err != nil {
		t.Fatalf("native execution failed: %v", err)
	}
	if got != "42\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeN3TemplateTypeofAndStrictEquality(t *testing.T) {
	got, err := runNativeSource(t, "\nconst name = \"world\"\nconst message = `hello ${name}`\nconsole.log(message, typeof message, message === \"hello world\", message !== \"other\")\n")
	if err != nil {
		t.Fatalf("native execution failed: %v", err)
	}
	if got != "hello world string true true\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeN3TryCatchAndErrorKinds(t *testing.T) {
	got, err := runNativeSource(t, `
try {
  throw new TypeError("boom")
} catch (err) {
  console.log(err.name, err.message, err instanceof Error, err instanceof TypeError, err instanceof RangeError)
}
`)
	if err != nil {
		t.Fatalf("native execution failed: %v", err)
	}
	if got != "TypeError boom true true false\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeN3BoxedPrimitiveConstructorsRemainObjects(t *testing.T) {
	got, err := runNativeSource(t, `
const boxedString = new String("NAME")
const boxedNumber = new Number(1)
console.log(typeof boxedString, boxedString instanceof String, typeof boxedNumber, boxedNumber instanceof Number)
`)
	if err != nil {
		t.Fatalf("native execution failed: %v", err)
	}
	if got != "object true object true\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeN3UncaughtThrowReturnsRuntimeError(t *testing.T) {
	got, err := runNativeSource(t, `throw new Error("boom")`)
	if err == nil {
		t.Fatal("error = nil, want uncaught native error")
	}
	if got != "" {
		t.Fatalf("stdout = %q", got)
	}
	if !strings.Contains(err.Error(), "Error: boom") || !strings.Contains(err.Error(), "main.ts") {
		t.Fatalf("error = %q", err)
	}
}
