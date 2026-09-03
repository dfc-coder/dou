package runtime

import (
	"io"

	"github.com/dfc-coder/dou/internal/module"
)

// Run executes a compiled Dou TypeScript program using the sole native runtime.
func Run(program module.NativeProgram, stdout io.Writer, programArgs ...string) error {
	return RunNative(program, stdout, programArgs...)
}
