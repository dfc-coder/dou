package runtime

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/dfc-coder/dou/internal/module"
)

func TestM5ProgramArgumentsAreExposedInOrder(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	if err := r.Run(
		singleModule("main.ts", `console.log(dou.args.join("|"))`),
		"alpha", "42", "--verbose",
	); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "alpha|42|--verbose\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestM5NoProgramArgumentsProducesEmptyArray(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	if err := r.Run(singleModule("main.ts", `console.log(Array.isArray(dou.args), dou.args.length)`)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true 0\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestM5JavaScriptArgumentMutationDoesNotMutateHostSlice(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	args := []string{"original"}

	if err := r.Run(singleModule("main.ts", `dou.args[0] = "changed"; dou.args.push("extra")`), args...); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(args) != 1 || args[0] != "original" {
		t.Fatalf("host args = %#v, want [original]", args)
	}
}

func TestM5EnvironmentLookupUsesProcessAuthority(t *testing.T) {
	t.Setenv("DOU_M5_VALUE", "configured")
	t.Setenv("DOU_M5_EMPTY", "")
	t.Setenv("AWS_SECRET_KEY", "secret")
	unsetEnv(t, "DOU_M5_MISSING")

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := `
console.log(dou.env.get("DOU_M5_VALUE"))
console.log(dou.env.get("DOU_M5_EMPTY") === "")
console.log(dou.env.get("DOU_M5_MISSING") === undefined)
console.log(dou.env.get("AWS_SECRET_KEY"))
`

	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "configured\ntrue\ntrue\nsecret\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestM5EnvironmentNameValidationIsSynchronous(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := `
for (const value of [123, new String("NAME")]) {
  try {
    dou.env.get(value)
  } catch (err) {
    console.log(err.name)
  }
}
try {
  dou.env.get("\uD800")
} catch (err) {
  console.log(err.name)
}
`

	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "TypeError\nTypeError\nRangeError\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func TestM5InvocationAccessIsSynchronous(t *testing.T) {
	t.Setenv("DOU_M5_SYNC", "value")

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := `
console.log(Array.isArray(dou.args))
console.log(dou.env.get("DOU_M5_SYNC") instanceof Promise)
`

	if err := r.Run(singleModule("main.ts", source), "arg"); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "true\nfalse\n" {
		t.Fatalf("stdout = %q", got)
	}
	if r.loop.refs != 0 {
		t.Fatalf("refs = %d, want 0", r.loop.refs)
	}
}

func TestM5InvalidUTF8ProgramArgumentFailsBeforeUserCode(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	err := r.Run(singleModule("main.ts", `console.log("should not run")`), string([]byte{0xff}))
	if err == nil {
		t.Fatal("Run() error = nil, want invalid UTF-8 failure")
	}
	if !strings.Contains(err.Error(), "program argument 0 is not valid UTF-8") {
		t.Fatalf("Run() error = %q", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
}

func TestM5ImportedModulesShareInvocationContext(t *testing.T) {
	t.Setenv("DOU_M5_SHARED", "shared-env")

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	program := module.Program{Modules: []module.Module{
		{
			Path: "dependency.ts",
			Code: wrapper(`console.log(dou.args[0], dou.env.get("DOU_M5_SHARED"))`, `{}`),
		},
		{
			Path:         "main.ts",
			Dependencies: []int{0},
			Code:         wrapper(`console.log(dou.args[0], dou.env.get("DOU_M5_SHARED"))`, `{}`),
		},
	}}

	if err := r.Run(program, "shared-arg"); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := stdout.String(); got != "shared-arg shared-env\nshared-arg shared-env\n" {
		t.Fatalf("stdout = %q", got)
	}
}

func unsetEnv(t *testing.T, name string) {
	t.Helper()
	old, existed := os.LookupEnv(name)
	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("Unsetenv(%q) error = %v", name, err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(name, old)
		} else {
			_ = os.Unsetenv(name)
		}
	})
}
