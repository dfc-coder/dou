package runtime

import (
	"io"

	"github.com/dfc-coder/dou/internal/module"
)

// Run executes a compiled Dou TypeScript program using the sole native runtime.
// Module evaluation supports suspension for TypeScript top-level await.
func Run(program module.NativeProgram, stdout io.Writer, programArgs ...string) error {
	return runProgram(program, stdout, programArgs...)
}
