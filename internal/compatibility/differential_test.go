package compatibility

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/dfc-coder/dou/internal/frontend"
	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

// TestECMAScriptDifferential compares the same executable source in Dou and a
// reference engine. Node is a test tool, never a Dou runtime dependency.
func TestECMAScriptDifferential(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js reference executable is not installed")
	}
	cases := []struct {
		name   string
		source string
	}{
		{"falsy while", `let n = 0; while (false) { n++ } while (0) { n++ } while ("") { n++ } while (null) { n++ } while (undefined) { n++ } console.log(n)`},
		{"short circuit", `let n = 0; function hit() { n++; return 7 } false && hit(); true || hit(); console.log(n, true && 3, false || 4)`},
		{"conditional", `let n = 0; function hit() { n++; return 9 } console.log(true ? 5 : hit(), false ? hit() : 6, n)`},
		{"loop control", `let n = 0; for (let i = 0; i < 6; i++) { if (i === 2) continue; if (i === 5) break; n = n + i } console.log(n)`},
		{"exception", `try { throw new TypeError("boom") } catch (err) { console.log(err.name, err.message) }`},
		{"promise", `console.log(await Promise.resolve(42))`},
		{"nullish selection", `let n = 0; function hit() { n++; return 17 } console.log(null ?? hit(), 0 ?? hit(), n)`},
		{"compound assignment lvalue", `let hits = 0; const box = {value: 2}; function get() { hits++; return box } get().value += 40; let n = 0; n ||= 3; n &&= 4; n ??= 9; console.log(box.value, hits, n)`},
		{"extended loops", `let n = 0; for (const x of [2, 3]) { n += x } do { n++ } while (n < 7); console.log(n)`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			want, err := exec.CommandContext(ctx, node, "--input-type=module", "--eval", tc.source).Output()
			if err != nil {
				t.Fatalf("reference execution failed: %v", err)
			}
			entry := filepath.Join(t.TempDir(), "main.ts")
			if err := os.WriteFile(entry, []byte(tc.source), 0o600); err != nil {
				t.Fatal(err)
			}
			program, err := module.Build(entry)
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := runtime.Run(program, &got); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("Dou stdout = %q; reference = %q", got.Bytes(), want)
			}
		})
	}
}
