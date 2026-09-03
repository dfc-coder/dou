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
