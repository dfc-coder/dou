//go:build linux

package runtime

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestM5InvalidUTF8EnvironmentValueThrowsJavaScriptError(t *testing.T) {
	const name = "DOU_M5_INVALID_UTF8"
	old, existed := os.LookupEnv(name)
	if err := os.Setenv(name, string([]byte{0xff})); err != nil {
		t.Skipf("host rejected invalid UTF-8 environment value: %v", err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(name, old)
		} else {
			_ = os.Unsetenv(name)
		}
	})

	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)
	source := `
try {
  dou.env.get("DOU_M5_INVALID_UTF8")
} catch (err) {
  console.log(err.name)
  console.log(err.message.includes("value is not valid UTF-8"))
  console.log(err.message.includes("ÿ"))
}
`

	if err := r.Run(singleModule("main.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != "Error\ntrue\nfalse" {
		t.Fatalf("stdout = %q", stdout.String())
	}
}
