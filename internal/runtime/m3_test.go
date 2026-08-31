package runtime

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDouFSNamespaceExists(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `console.log(typeof dou.fs, typeof dou.fs.readText, typeof dou.fs.writeText, typeof dou.sleep)`
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "object function function function\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestReadTextReturnsUTF8String(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "input.txt")
	want := "道 — café — hello\n"
	if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`
async function main() {
  const value = await dou.fs.readText(%q)
  console.log(typeof value)
  console.log(value)
}
main()
`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "string\n"+want {
		t.Fatalf("stdout = %q", got)
	}
}

func TestReadTextEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`dou.fs.readText(%q).then(value => console.log(value === ""))`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestReadTextPreservesContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preserve.txt")
	want := "  first\r\nsecond\n"
	if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`dou.fs.readText(%q).then(value => console.log(value === %q))`, path, want)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestWriteTextCreatesFileAndReturnsUndefined(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output.txt")
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`
async function main() {
  const value = await dou.fs.writeText(%q, "hello")
  console.log(value === undefined)
}
main()
`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\n" {
		t.Fatalf("stdout = %q", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(data); got != "hello" {
		t.Fatalf("file = %q", got)
	}
}

func TestWriteTextTruncatesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output.txt")
	if err := os.WriteFile(path, []byte("long old value"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	r := newTestRuntime(t, &bytes.Buffer{})
	source := fmt.Sprintf(`dou.fs.writeText(%q, "new")`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(data); got != "new" {
		t.Fatalf("file = %q", got)
	}
}

func TestWriteTextEmptyContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "output.txt")
	if err := os.WriteFile(path, []byte("value"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	r := newTestRuntime(t, &bytes.Buffer{})
	if err := r.Run(singleModule("main.ts", fmt.Sprintf(`dou.fs.writeText(%q, "")`, path))); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("size = %d, want 0", info.Size())
	}
}

func TestReadTextMissingFileRejectsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.txt")
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`
async function main() {
  try {
    await dou.fs.readText(%q)
  } catch (err) {
    console.log(err instanceof Error)
    console.log(err.name)
  }
}
main()
`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\nError\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestReadTextRejectsInvalidUTF8(t *testing.T) {
	path := filepath.Join(t.TempDir(), "binary.dat")
	if err := os.WriteFile(path, []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`dou.fs.readText(%q).catch(err => console.log(err.message))`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); !strings.Contains(got, "UTF-8") {
		t.Fatalf("stdout = %q, want UTF-8", got)
	}
}

func TestWriteTextMissingParentRejectsError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing-parent", "output.txt")
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`dou.fs.writeText(%q, "hello").catch(err => console.log(err.name))`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "Error\n" {
		t.Fatalf("stdout = %q", got)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("missing parent unexpectedly exists or stat failed: %v", err)
	}
}

func TestReadTextPromiseAll(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(a, []byte("A"), 0o600); err != nil {
		t.Fatalf("WriteFile(a) error = %v", err)
	}
	if err := os.WriteFile(b, []byte("B"), 0o600); err != nil {
		t.Fatalf("WriteFile(b) error = %v", err)
	}

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`
Promise.all([dou.fs.readText(%q), dou.fs.readText(%q)])
  .then(values => console.log(values[0] + values[1]))
`, a, b)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "AB\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestWriteTextPromiseAll(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	r := newTestRuntime(t, &bytes.Buffer{})
	source := fmt.Sprintf(`Promise.all([dou.fs.writeText(%q, "A"), dou.fs.writeText(%q, "B")])`, a, b)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	for path, want := range map[string]string{a: "A", b: "B"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", path, err)
		}
		if got := string(data); got != want {
			t.Fatalf("file %q = %q, want %q", path, got, want)
		}
	}
}

func TestSequentialWritesPreserveCallerOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "value.txt")
	r := newTestRuntime(t, &bytes.Buffer{})
	source := fmt.Sprintf(`
async function main() {
  await dou.fs.writeText(%q, "A")
  await dou.fs.writeText(%q, "B")
}
main()
`, path, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(data); got != "B" {
		t.Fatalf("file = %q, want B", got)
	}
}

func TestFilesystemErrorDoesNotDependOnMutableGlobalError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.txt")
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`
const NativeError = Error
globalThis.Error = 1
dou.fs.readText(%q).catch(err => {
  console.log(err instanceof NativeError)
  console.log(err.name)
})
`, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\nError\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestReadTextAbsolutePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absolute.txt")
	if !filepath.IsAbs(path) {
		t.Fatalf("TempDir path = %q, want absolute", path)
	}
	if err := os.WriteFile(path, []byte("absolute"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	if err := r.Run(singleModule("main.ts", fmt.Sprintf(`dou.fs.readText(%q).then(console.log)`, path))); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "absolute\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestUnicodeTextRoundTripsThroughFilesystem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unicode.txt")
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := fmt.Sprintf(`
async function main() {
  const original = "道 — café — hello"
  await dou.fs.writeText(%q, original)
  const result = await dou.fs.readText(%q)
  console.log(result === original)
}
main()
`, path, path)
	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestIgnoredWriteCompletesBeforeSuccessfulRunReturns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ignored.txt")
	r := newTestRuntime(t, &bytes.Buffer{})
	if err := r.Run(singleModule("main.ts", fmt.Sprintf(`dou.fs.writeText(%q, "done")`, path))); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if got := string(data); got != "done" {
		t.Fatalf("file = %q, want done", got)
	}
}
