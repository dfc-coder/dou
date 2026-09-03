package runtime

import (
	"bytes"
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
