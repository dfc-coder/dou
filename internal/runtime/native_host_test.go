package runtime

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dfc-coder/dou/internal/module"
)

func TestNativeInvocationContext(t *testing.T) {
	t.Setenv("DOU_NATIVE_HOST_TEST", "from-env")
	program := compileNativeHostTest(t, `
console.log(dou.args.join("|"))
console.log(dou.env.get("DOU_NATIVE_HOST_TEST"))
console.log(dou.env.get("DOU_NATIVE_HOST_MISSING") === undefined)
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout, "alpha", "42", "--verbose"); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "alpha|42|--verbose\nfrom-env\ntrue\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeRejectsInvalidProgramArgumentUTF8(t *testing.T) {
	program := compileNativeHostTest(t, `console.log("never")`)
	err := RunNative(program, io.Discard, string([]byte{0xff}))
	if err == nil || !strings.Contains(err.Error(), "not valid UTF-8") {
		t.Fatalf("RunNative() error = %v, want invalid UTF-8", err)
	}
}

func TestNativeSleepAwaitsAndResolvesUndefined(t *testing.T) {
	program := compileNativeHostTest(t, `
async function main() {
  const value = await dou.sleep(1)
  console.log(value === undefined)
}
main()
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "true\n" {
		t.Fatalf("stdout = %q, want true", got)
	}
}

func TestNativeIgnoredSleepKeepsRunAlive(t *testing.T) {
	program := compileNativeHostTest(t, `dou.sleep(30)`)
	started := time.Now()
	if err := RunNative(program, io.Discard); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if elapsed := time.Since(started); elapsed < 20*time.Millisecond {
		t.Fatalf("RunNative() returned after %v, want ignored sleep to keep run alive", elapsed)
	}
}

func TestNativeZeroSleepContinuationRemainsAsynchronous(t *testing.T) {
	program := compileNativeHostTest(t, `
console.log("A")
dou.sleep(0).then(() => console.log("C"))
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

func TestNativeSleepValidatesDuration(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		wantError  string
	}{
		{name: "string", expression: `"10"`, wantError: "TypeError"},
		{name: "boxed", expression: `new Number(10)`, wantError: "TypeError"},
		{name: "fraction", expression: `0.5`, wantError: "RangeError"},
		{name: "NaN", expression: `NaN`, wantError: "RangeError"},
		{name: "infinity", expression: `Infinity`, wantError: "RangeError"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			program := compileNativeHostTest(t, `
try {
  dou.sleep(`+tt.expression+`)
} catch (err) {
  console.log(err.name)
}
`)
			var stdout bytes.Buffer
			if err := RunNative(program, &stdout); err != nil {
				t.Fatalf("RunNative() error = %v", err)
			}
			if got := strings.TrimSpace(stdout.String()); got != tt.wantError {
				t.Fatalf("stdout = %q, want %q", got, tt.wantError)
			}
		})
	}
}

func TestNativePromiseAllMultipleSleeps(t *testing.T) {
	program := compileNativeHostTest(t, `
async function main() {
  await Promise.all([dou.sleep(1), dou.sleep(1), dou.sleep(1)])
  console.log("done")
}
main()
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "done\n" {
		t.Fatalf("stdout = %q, want done", got)
	}
}

func TestNativeFatalRunCancelsOutstandingSleep(t *testing.T) {
	program := compileNativeHostTest(t, `dou.sleep(2000); throw new Error("boom")`)
	started := time.Now()
	err := RunNative(program, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("RunNative() error = %v, want boom", err)
	}
	if elapsed := time.Since(started); elapsed >= time.Second {
		t.Fatalf("fatal native run took %v, want cancellation before sleep duration", elapsed)
	}
}

func TestNativeFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.txt")
	quoted := strconv.Quote(path)
	program := compileNativeHostTest(t, `
async function main() {
  await dou.fs.writeText(`+quoted+`, "hello π")
  const value = await dou.fs.readText(`+quoted+`)
  console.log(value)
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "hello π\n" {
		t.Fatalf("stdout = %q", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(data); got != "hello π" {
		t.Fatalf("file = %q", got)
	}
}

func TestNativeBinaryFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "payload.bin")
	quoted := strconv.Quote(path)
	program := compileNativeHostTest(t, `
async function main() {
  const source = new Uint8Array([0, 1, 127, 255])
  console.log(source instanceof Uint8Array, source.length, source.byteLength, source[0], source[3])
  await dou.fs.writeFile(`+quoted+`, source)
  const loaded = await dou.fs.readFile(`+quoted+`)
  console.log(loaded instanceof Uint8Array, loaded.length, loaded[0], loaded[1], loaded[2], loaded[3])
  loaded[1] = 300
  console.log(loaded[1])
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "true 4 4 0 255\ntrue 4 0 1 127 255\n44\n" {
		t.Fatalf("stdout = %q", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !bytes.Equal(data, []byte{0, 1, 127, 255}) {
		t.Fatalf("file = %v", data)
	}
}

func TestNativeWriteFileSnapshotsRuntimeBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.bin")
	program := compileNativeHostTest(t, `
async function main() {
  const source = new Uint8Array([1, 2, 3])
  const pending = dou.fs.writeFile(`+strconv.Quote(path)+`, source)
  source[0] = 9
  await pending
  const loaded = await dou.fs.readFile(`+strconv.Quote(path)+`)
  console.log(loaded[0], source[0])
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "1 9\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeReadFileAcceptsArbitraryBinary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid-utf8.bin")
	if err := os.WriteFile(path, []byte{0xff, 0x00, 0x80}, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	program := compileNativeHostTest(t, `
async function main() {
  const data = await dou.fs.readFile(`+strconv.Quote(path)+`)
  console.log(data.length, data[0], data[1], data[2])
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "3 255 0 128\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeUint8ArrayConstruction(t *testing.T) {
	program := compileNativeHostTest(t, `
const values = new Uint8Array([257, -1, NaN, Infinity])
const zeros = new Uint8Array(3)
console.log(values.length, values[0], values[1], values[2], values[3])
console.log(zeros.length, zeros[0], zeros[2])
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "4 1 255 0 0\n3 0 0\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestNativeReadTextRejectsInvalidUTF8(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.txt")
	if err := os.WriteFile(path, []byte{0xff}, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	program := compileNativeHostTest(t, `
async function main() {
  try {
    await dou.fs.readText(`+strconv.Quote(path)+`)
  } catch (err) {
    console.log(err.name)
  }
}
main()
`)

	var stdout bytes.Buffer
	if err := runAllowAll(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "Error\n" {
		t.Fatalf("stdout = %q, want Error", got)
	}
}

func TestNativeFileAPIsValidatePrimitiveStrings(t *testing.T) {
	program := compileNativeHostTest(t, `
try {
  dou.fs.readText(42)
} catch (err) {
  console.log(err.name)
}
try {
  dou.fs.writeText("x", new String("value"))
} catch (err) {
  console.log(err.name)
}
try {
  dou.fs.readFile(42)
} catch (err) {
  console.log(err.name)
}
try {
  dou.fs.writeFile("x", [1, 2, 3])
} catch (err) {
  console.log(err.name)
}
`)

	var stdout bytes.Buffer
	if err := RunNative(program, &stdout); err != nil {
		t.Fatalf("RunNative() error = %v", err)
	}
	if got := stdout.String(); got != "TypeError\nTypeError\nTypeError\nTypeError\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func compileNativeHostTest(t *testing.T, source string) module.NativeProgram {
	t.Helper()
	program, err := module.CompileNative("main.ts", []byte(source))
	if err != nil {
		t.Fatalf("CompileNative() error = %v", err)
	}
	return program
}

// runAllowAll runs a program with every host capability granted, for tests
// that exercise dou.fs, dou.http or dou.env themselves rather than the policy.
func runAllowAll(program module.NativeProgram, stdout io.Writer, args ...string) error {
	return RunWithPermissions(program, stdout, nil, Limits{}, AllowAll(), args...)
}
