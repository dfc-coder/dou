package module

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dfc-coder/dou/internal/frontend"
)

func TestCompileTypeScriptSourceFileLowersOfficialASTWithoutBootstrapParser(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}

	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	source := `
type Result<T> = T extends string ? { value: T } : never
console.log("hello from official ast")
`
	if err := os.WriteFile(filename, []byte(source), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	parsed, err := frontend.LoadTypeScriptSourceFile(filename)
	if err != nil {
		t.Fatalf("LoadTypeScriptSourceFile() error = %v", err)
	}
	program, err := CompileTypeScriptSourceFile(parsed)
	if err != nil {
		t.Fatalf("CompileTypeScriptSourceFile() error = %v", err)
	}
	if len(program.Modules) != 1 {
		t.Fatalf("module count = %d, want 1", len(program.Modules))
	}
	code := program.Modules[0].Code
	if len(code) != 3 {
		t.Fatalf("instruction count = %d, want 3: %#v", len(code), code)
	}
	if code[0].Op != NativePushString || code[0].Text != "hello from official ast" {
		t.Fatalf("instruction[0] = %#v, want PushString", code[0])
	}
	if code[1].Op != NativeConsoleLog || code[1].Count != 1 {
		t.Fatalf("instruction[1] = %#v, want ConsoleLog(1)", code[1])
	}
	if code[2].Op != NativeReturn {
		t.Fatalf("instruction[2] = %#v, want Return", code[2])
	}
}
