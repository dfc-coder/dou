package runtime

import (
	"bytes"
	"testing"
)

func TestM4NativeRuntimeSurface(t *testing.T) {
	var stdout bytes.Buffer
	r := newTestRuntime(t, &stdout)

	source := `
console.log(Object.keys(console).sort().join(","))
console.log(Object.keys(dou).sort().join(","))
console.log(Object.keys(dou.fs).sort().join(","))
`

	if err := r.Run(singleModule("m4-surface.ts", source)); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	const want = "log\nfs,sleep\nreadText,writeText\n"
	if got := stdout.String(); got != want {
		t.Fatalf("native surface = %q, want %q", got, want)
	}
}
