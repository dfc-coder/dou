package compatibility

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dfc-coder/dou/internal/frontend"
	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

type compatibilityCase struct {
	name       string
	files      map[string]string
	wantOutput string
	wantGap    string
}

// TestTypeScriptCompatibilityBaseline is the TS4 executable compatibility
// inventory for the pinned Microsoft TypeScript revision. Supported cases must
// execute; known gaps must remain explicit lowering/runtime gaps rather than
// being mistaken for syntax restrictions.
func TestTypeScriptCompatibilityBaseline(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}

	cases := []compatibilityCase{
		{
			name: "advanced type-only syntax",
			files: map[string]string{"main.ts": `
type Box<T> = { readonly [K in keyof T]?: T[K] }
type Result<T> = T extends string ? { value: T } : never
interface Shape<T extends object> { value: T }
console.log("types")
`},
			wantOutput: "types\n",
		},
		{
			name: "named import alias",
			files: map[string]string{
				"value.ts": `export const value: number = 42`,
				"main.ts":  `import { value as answer } from "./value.ts"; console.log(answer)`,
			},
			wantOutput: "42\n",
		},
		{
			name: "top-level await",
			files: map[string]string{"main.ts": `console.log(await Promise.resolve(42))`},
			wantOutput: "42\n",
		},
		{
			name: "closures arrays objects and templates",
			files: map[string]string{"main.ts": "const values: Array<number> = [10, 20, 30]\nconst point = { x: 12, y: 23 }\nvalues[1] = 42\npoint.x = 35\nconst add = (x: number) => (y: number) => x + y\nconsole.log(values[1], point.x, `answer=${add(20)(22)}`)"},
			wantOutput: "42 35 answer=42\n",
		},
		{
			name: "try catch and errors",
			files: map[string]string{"main.ts": `try { throw new TypeError("boom") } catch (err) { console.log(err.name, err.message) }`},
			wantOutput: "TypeError boom\n",
		},
		{
			name: "default import",
			files: map[string]string{
				"value.ts": `export const value = 42`,
				"main.ts":  `import value from "./value.ts"; console.log(value)`,
			},
			wantGap: "typescript lowering gap",
		},
		{
			name: "namespace import",
			files: map[string]string{
				"value.ts": `export const value = 42`,
				"main.ts":  `import * as values from "./value.ts"; console.log(values.value)`,
			},
			wantGap: "typescript lowering gap",
		},
		{
			name: "destructuring",
			files: map[string]string{"main.ts": `const [a, b] = [20, 22]; console.log(a + b)`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "if statement",
			files: map[string]string{"main.ts": `if (true) { console.log("yes") }`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "while statement",
			files: map[string]string{"main.ts": `let i = 0; while (i !== 1) { i = 1 } console.log(i)`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "for statement",
			files: map[string]string{"main.ts": `for (let i = 0; i !== 1; i = 1) { console.log(i) }`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "switch statement",
			files: map[string]string{"main.ts": `const x = 1; switch (x) { case 1: console.log("one"); break }`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "optional chaining",
			files: map[string]string{"main.ts": `const value = { x: 42 }; console.log(value?.x)`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "nullish coalescing",
			files: map[string]string{"main.ts": `const value = null ?? 42; console.log(value)`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "spread",
			files: map[string]string{"main.ts": `const values = [1, 2]; const copy = [...values]; console.log(copy.length)`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "rest parameter",
			files: map[string]string{"main.ts": `function count(...values: number[]) { return values.length } console.log(count(1, 2))`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "instance class method",
			files: map[string]string{"main.ts": `class Value { get() { return 42 } } console.log(new Value().get())`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "constructor",
			files: map[string]string{"main.ts": `class Value { constructor() {} } console.log(new Value())`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "runtime enum",
			files: map[string]string{"main.ts": `enum Answer { Value = 42 } console.log(Answer.Value)`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "export list",
			files: map[string]string{"main.ts": `const value = 42; export { value }`},
			wantGap: "typescript lowering gap",
		},
		{
			name: "dynamic import",
			files: map[string]string{
				"value.ts": `export const value = 42`,
				"main.ts":  `const loaded = import("./value.ts"); console.log(loaded)`,
			},
			wantGap: "typescript lowering gap",
		},
	}

	supported := 0
	gaps := 0
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, source := range tt.files {
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatalf("MkdirAll() error = %v", err)
				}
				if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
					t.Fatalf("WriteFile(%s) error = %v", name, err)
				}
			}

			program, err := module.Build(filepath.Join(dir, "main.ts"))
			if tt.wantGap != "" {
				gaps++
				if err == nil {
					t.Fatalf("Build() error = nil, want compatibility gap containing %q", tt.wantGap)
				}
				if !strings.Contains(err.Error(), tt.wantGap) {
					t.Fatalf("Build() error = %q, want containing %q", err, tt.wantGap)
				}
				return
			}

			supported++
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			var stdout bytes.Buffer
			if err := runtime.Run(program, &stdout); err != nil {
				t.Fatalf("runtime.Run() error = %v", err)
			}
			if got := stdout.String(); got != tt.wantOutput {
				t.Fatalf("stdout = %q, want %q", got, tt.wantOutput)
			}
		})
	}

	if supported == 0 || gaps == 0 {
		t.Fatalf("invalid compatibility baseline: supported=%d gaps=%d", supported, gaps)
	}
	t.Logf("TypeScript compatibility baseline: %d supported fixtures, %d explicit gaps", supported, gaps)
}
