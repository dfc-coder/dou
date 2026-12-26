package compatibility

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/dfc-coder/dou/internal/frontend"
	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

func TestTypeScriptExtendedRuntimeContract(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}
	cases := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "do while",
			source: `let i = 0; do { i++ } while (i < 3); console.log(i)`,
			want:   "3\n",
		},
		{
			name:   "for of arrays and strings",
			source: `let total = 0; for (const value of [1, 2, 3]) { total += value }; let text = ""; for (const ch of "ab") { text = text + ch }; console.log(total, text)`,
			want:   "6 ab\n",
		},
		{
			name:   "for in own keys",
			source: `const value = { a: 1, b: 2 }; let keys = ""; for (const key in value) { keys = keys + key }; console.log(keys)`,
			want:   "ab\n",
		},
		{
			name:   "explicit this parameter is erased",
			source: `function add(this: { base: number }, n: number, ...rest: number[]) { return this.base + n + rest[0] }; const o = { base: 10, add }; console.log(o.add(2, 3))`,
			want:   "15\n",
		},
		{
			name:   "compound assignment",
			source: `let x = 2; x += 3; x *= 4; let y: any = null; y ??= 7; let z = 0; z ||= 5; let q = 2; q &&= 8; const obj = { n: 1 }; obj.n += 41; console.log(x, y, z, q, obj.n)`,
			want:   "20 7 5 8 42\n",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			entry := filepath.Join(t.TempDir(), "main.ts")
			if err := os.WriteFile(entry, []byte(tt.source), 0o600); err != nil {
				t.Fatal(err)
			}
			program, err := module.Build(entry)
			if err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			var stdout bytes.Buffer
			if err := runtime.Run(program, &stdout); err != nil {
				t.Fatalf("runtime.Run() error = %v", err)
			}
			if got := stdout.String(); got != tt.want {
				t.Fatalf("stdout = %q, want %q", got, tt.want)
			}
		})
	}
}
