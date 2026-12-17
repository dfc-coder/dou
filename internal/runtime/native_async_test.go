package runtime

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dfc-coder/dou/internal/module"
)

func TestNativePromiseContinuationRemainsAsynchronous(t *testing.T) {
	program := compileNativeAsyncTest(t, `
console.log("A")
Promise.resolve().then(() => console.log("C"))
console.log("B")
`)
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "A\nB\nC\n" {
		t.Fatalf("stdout = %q, want A B C", got)
	}
}

func TestNativeAsyncFunctionAwaitsAndReturnsPromise(t *testing.T) {
	program := compileNativeAsyncTest(t, `
async function answer() {
  const value = await Promise.resolve(20)
  return value + 22
}
answer().then(value => console.log(value))
`)
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q, want 42", got)
	}
}

func TestNativePromiseAllResumesAwait(t *testing.T) {
	program := compileNativeAsyncTest(t, `
async function main() {
  const values = await Promise.all([Promise.resolve(20), Promise.resolve(22)])
  console.log(values[0] + values[1])
}
main()
`)
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "42\n" {
		t.Fatalf("stdout = %q, want 42", got)
	}
}

func TestNativeAsyncRejectionCanBeCaught(t *testing.T) {
	program := compileNativeAsyncTest(t, `
async function fail() {
  throw new Error("boom")
}
fail().catch(err => console.log(err.message))
`)
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "boom\n" {
		t.Fatalf("stdout = %q, want boom", got)
	}
}

func TestNativeAwaitRejectedPromiseRoutesIntoCatch(t *testing.T) {
	program := compileNativeAsyncTest(t, `
async function main() {
  try {
    await Promise.reject(new TypeError("boom"))
  } catch (err) {
    console.log(err.name, err.message)
  }
}
main()
`)
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "TypeError boom\n" {
		t.Fatalf("stdout = %q, want TypeError boom", got)
	}
}

func TestNativeHandledContinuationFailureDoesNotEndRun(t *testing.T) {
	program := compileNativeAsyncTest(t, `
Promise.resolve()
  .then(() => { throw new Error("handled") })
  .catch(() => console.log("caught"))
`)
	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "caught\n" {
		t.Fatalf("stdout = %q, want caught", got)
	}
}

func TestNativeUnhandledAsyncFailureEndsRun(t *testing.T) {
	program := compileNativeAsyncTest(t, `
async function fail() {
  await Promise.resolve()
  throw new Error("async boom")
}
fail()
`)
	err := RunNative(program, &bytes.Buffer{})
	if err == nil {
		t.Fatal("RunNative() error = nil, want unhandled rejection")
	}
	if !strings.Contains(err.Error(), "async boom") {
		t.Fatalf("RunNative() error = %q, want async boom", err)
	}
}

func compileNativeAsyncTest(t *testing.T, source string) module.NativeProgram {
	t.Helper()
	program, err := module.CompileNative("main.ts", []byte(source))
	if err != nil {
		t.Fatalf("CompileNative() error = %v", err)
	}
	return program
}
