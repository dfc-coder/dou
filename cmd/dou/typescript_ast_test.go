package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/dfc-coder/dou/internal/frontend"
	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

func TestOfficialTypeScriptASTLoweringExecutesOnDouRuntime(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}

	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	source := `
type Box<T> = T extends string ? { value: T } : never
console.log("official ast to dou runtime")
`
	if err := os.WriteFile(filename, []byte(source), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	parsed, err := frontend.LoadTypeScriptSourceFile(filename)
	if err != nil {
		t.Fatalf("LoadTypeScriptSourceFile() error = %v", err)
	}
	program, err := module.CompileTypeScriptSourceFile(parsed)
	if err != nil {
		t.Fatalf("CompileTypeScriptSourceFile() error = %v", err)
	}

	var stdout bytes.Buffer
	if err := runtime.Run(program, &stdout); err != nil {
		t.Fatalf("runtime.Run() error = %v", err)
	}
	if got := stdout.String(); got != "official ast to dou runtime\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestRunUsesOfficialASTForExistingDouRuntimeSemantics(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}

	filename := filepath.Join(t.TempDir(), "main.ts")
	writeFile(t, filename, `
type Result<T> = T extends string ? { value: T } : never
interface Shape<T> { readonly value: T }

const values: Array<number> = [10, 20, 30]
const point = { x: 12, y: 23 }
values[1] = 42
point.x = 35

const makeAdder = (x: number) => (y: number) => x + y
const answer = makeAdder(20)(22)
const message = `+"`"+`answer=${answer}`+"`"+`

console.log(values[1], point.x, message)
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", filename}, &stdout, &stderr)
	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "42 35 answer=42\n" {
		t.Fatalf("stdout = %q", got)
	}
}
