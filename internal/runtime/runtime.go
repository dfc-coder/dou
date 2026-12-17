package runtime

import (
	"io"

	"github.com/dfc-coder/dou/internal/module"
)

// Run executes a compiled Dou TypeScript program using the sole native runtime.
// Run, RunWithOutput and RunWithLimits grant no host permissions (dou.fs,
// dou.http and dou.env are denied); use RunWithPermissions to grant them.
// Module evaluation supports suspension for TypeScript top-level await.
func Run(program module.NativeProgram, stdout io.Writer, programArgs ...string) error {
	return runProgram(program, stdout, stdout, programArgs...)
}

// RunWithOutput preserves separate console output streams for CLI embedding.
func RunWithOutput(program module.NativeProgram, stdout, stderr io.Writer, programArgs ...string) error {
	return runProgram(program, stdout, stderr, programArgs...)
}

// RunWithLimits executes a program with resource limits and separate output streams.
func RunWithLimits(program module.NativeProgram, stdout, stderr io.Writer, limits Limits, programArgs ...string) error {
	return runProgramWithLimits(program, stdout, stderr, limits, nil, programArgs...)
}

// RunWithPermissions executes a program under the supplied immutable policy.
func RunWithPermissions(program module.NativeProgram, stdout, stderr io.Writer, limits Limits, permissions *Permissions, programArgs ...string) error {
	return runProgramWithLimits(program, stdout, stderr, limits, permissions, programArgs...)
}
