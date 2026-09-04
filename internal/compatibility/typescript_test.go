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

func supportedCase(name string, files map[string]string, output string) compatibilityCase {
	return compatibilityCase{name: name, files: files, wantOutput: output}
}

func gapCase(name string, files map[string]string) compatibilityCase {
	return compatibilityCase{name: name, files: files, wantGap: "typescript lowering gap"}
}

// TestTypeScriptCompatibilityBaseline is the executable compatibility inventory
// for the pinned Microsoft TypeScript revision. Supported cases must execute;
// known gaps must remain explicit lowering/runtime gaps rather than being
// mistaken for syntax restrictions.
func TestTypeScriptCompatibilityBaseline(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}

	cases := []compatibilityCase{
		supportedCase("advanced type-only syntax", map[string]string{"main.ts": `
type Box<T> = { readonly [K in keyof T]?: T[K] }
type Result<T> = T extends string ? { value: T } : never
interface Shape<T extends object> { value: T }
console.log("types")
`}, "types\n"),
		supportedCase("named import alias", map[string]string{
			"value.ts": `export const value: number = 42`,
			"main.ts":  `import { value as answer } from "./value.ts"; console.log(answer)`,
		}, "42\n"),
		supportedCase("top-level await", map[string]string{
			"main.ts": `console.log(await Promise.resolve(42))`,
		}, "42\n"),
		supportedCase("closures arrays objects and templates", map[string]string{
			"main.ts": "const values: Array<number> = [10, 20, 30]\nconst point = { x: 12, y: 23 }\nvalues[1] = 42\npoint.x = 35\nconst add = (x: number) => (y: number) => x + y\nconsole.log(values[1], point.x, `answer=${add(20)(22)}`)",
		}, "42 35 answer=42\n"),
		supportedCase("try catch and errors", map[string]string{
			"main.ts": `try { throw new TypeError("boom") } catch (err) { console.log(err.name, err.message) }`,
		}, "TypeError boom\n"),
		supportedCase("if statement and truthiness", map[string]string{
			"main.ts": `if (0) { console.log("bad") } else if ("dou") { console.log("yes") }`,
		}, "yes\n"),
		supportedCase("while statement", map[string]string{
			"main.ts": `let i = 0; while (i < 3) { i++ } console.log(i)`,
		}, "3\n"),
		supportedCase("for statement", map[string]string{
			"main.ts": `for (let i = 0; i < 3; i++) { console.log(i) }`,
		}, "0\n1\n2\n"),
		supportedCase("practical control flow", map[string]string{
			"main.ts": `
let total = 0
for (let i = 0; i < 6; i++) {
  if (i === 2) continue
  if (i === 5) break
  total = total + i
}
let calls = 0
function hit() { calls = calls + 1; return true }
false && hit()
true || hit()
const label = total >= 8 ? "ok" : "bad"
console.log(total, calls, label, 7 % 4)
`,
		}, "8 0 ok 3\n"),

		supportedCase("default import", map[string]string{
			"value.ts": `const value = 42; export default value`,
			"main.ts":  `import value from "./value.ts"; console.log(value)`,
		}, "42\n"),
		supportedCase("namespace import", map[string]string{
			"value.ts": `export const value = 42`,
			"main.ts":  `import * as values from "./value.ts"; console.log(values.value)`,
		}, "42\n"),
		supportedCase("destructuring", map[string]string{
			"main.ts": `const [a, b] = [20, 22]; const { x } = { x: 1 }; console.log(a + b, x)`,
		}, "42 1\n"),
		supportedCase("switch statement", map[string]string{
			"main.ts": `let out = ""; switch (2) { case 1: out = out + "a"; break; case 2: out = out + "b"; case 3: out = out + "c"; break; default: out = "d" } console.log(out)`,
		}, "bc\n"),
		supportedCase("optional chaining", map[string]string{
			"main.ts": `const value = { x: 42 }; const none: any = null; console.log(value?.x, none?.x)`,
		}, "42 undefined\n"),
		supportedCase("nullish coalescing", map[string]string{
			"main.ts": `console.log(null ?? 42, 0 ?? 7, undefined ?? 9)`,
		}, "42 0 9\n"),
		supportedCase("spread", map[string]string{
			"main.ts": `const values = [1, 2]; const copy = [0, ...values, 3]; const base = { a: 1 }; const merged = { ...base, b: 2 }; function add(a: number, b: number, c: number) { return a + b + c } console.log(copy.length, copy[2], merged.a, add(...[1, 2, 3]))`,
		}, "4 2 1 6\n"),
		supportedCase("rest parameter", map[string]string{
			"main.ts": `function count(first: number, ...values: number[]) { return first + values.length } console.log(count(40, 1, 2))`,
		}, "42\n"),
		supportedCase("instance class method", map[string]string{
			"main.ts": `class Value { get() { return 42 } } console.log(new Value().get())`,
		}, "42\n"),
		supportedCase("constructor", map[string]string{
			"main.ts": `class Value { value: number; constructor(value: number) { this.value = value } } console.log(new Value(42).value)`,
		}, "42\n"),
		supportedCase("runtime enum", map[string]string{
			"main.ts": `enum Answer { Zero, Value = 42, Next } console.log(Answer.Zero, Answer.Value, Answer.Next, Answer[42])`,
		}, "0 42 43 Value\n"),
		supportedCase("export list", map[string]string{
			"value.ts": `const value = 42; export { value }`,
			"main.ts":  `import { value } from "./value.ts"; console.log(value)`,
		}, "42\n"),
		supportedCase("dynamic import", map[string]string{
			"value.ts": `export const value = 42`,
			"main.ts":  `const loaded = await import("./value.ts"); console.log(loaded.value)`,
		}, "42\n"),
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

	if supported == 0 || gaps != 0 {
		t.Fatalf("invalid compatibility baseline: supported=%d gaps=%d; canonical gaps must be zero", supported, gaps)
	}
	t.Logf("TypeScript compatibility baseline: %d supported fixtures, %d explicit gaps", supported, gaps)
}
