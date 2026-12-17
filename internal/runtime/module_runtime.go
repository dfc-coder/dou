package runtime

import (
	"errors"
	"fmt"
	"io"

	"github.com/dfc-coder/dou/internal/module"
)

func runProgram(program module.NativeProgram, stdout, stderr io.Writer, programArgs ...string) (runErr error) {
	if err := validateProgramArgs(programArgs); err != nil {
		return err
	}

	r := nativeRuntime{
		stdout:  stdout,
		stderr:  stderr,
		exports: make([]map[string]NativeValue, len(program.Modules)),
		host:    newNativeHostRuntime(programArgs),
	}
	defer func() {
		r.host.finish(runErr != nil)
	}()

	for i := range program.Modules {
		m := &program.Modules[i]
		importLocals := make([]string, len(m.Imports))
		for j := range m.Imports {
			importLocals[j] = m.Imports[j].Local
		}
		env := newNativeEnv(nil)
		env.applySlotLayout(newNativeSlotLayout(importLocals, m.Code))
		for _, imp := range m.Imports {
			if imp.Dependency < 0 || imp.Dependency >= i {
				return fmt.Errorf("%s: native runtime: invalid import dependency %d", m.Path, imp.Dependency)
			}
			if imp.Imported == "*" {
				env.set(imp.Local, nativeNamespaceObject(r.exports[imp.Dependency]))
				continue
			}
			value, ok := r.exports[imp.Dependency][imp.Imported]
			if !ok {
				return fmt.Errorf("%s: native runtime: missing export %q", m.Path, imp.Imported)
			}
			env.set(imp.Local, value)
		}

		if err := r.evaluateModule(m, env); err != nil {
			return err
		}

		values := make(map[string]NativeValue, len(m.Exports))
		for _, exp := range m.Exports {
			value, ok := env.get(exp.Local)
			if !ok {
				return fmt.Errorf("%s: native runtime: export local %q is not initialized", m.Path, exp.Local)
			}
			values[exp.Exported] = value
		}
		r.exports[i] = values
	}

	return r.runUntilIdle()
}

func nativeNamespaceObject(exports map[string]NativeValue) NativeValue {
	entries := make(map[string]NativeValue, len(exports))
	for name, value := range exports {
		entries[name] = value
	}
	return nativeObjectValue(entries)
}

func (r *nativeRuntime) evaluateModule(m *module.NativeModule, env *nativeEnv) error {
	completion := r.newPromise()
	// The module evaluator consumes this promise itself, so a rejected module
	// completion must not be reported separately as an unhandled rejection.
	completion.handled = true

	frame := nativeFrame{
		runtime:    r,
		module:     m,
		path:       m.Path,
		env:        env,
		rootEnv:    env,
		completion: completion,
	}
	value, err := frame.execute(m.Code)
	if err == nil {
		r.resolvePromise(completion, value)
		return nil
	}
	if !errors.Is(err, errNativeSuspended) {
		return err
	}

	if err := r.waitForModuleCompletion(completion); err != nil {
		return fmt.Errorf("%s: module evaluation failed: %w", m.Path, err)
	}
	return nil
}

func (r *nativeRuntime) waitForModuleCompletion(completion *nativePromise) error {
	if completion == nil {
		return errors.New("native runtime: missing module completion promise")
	}
	completion.handled = true

	for completion.state == nativePromisePending {
		if err := r.drainMicrotasks(); err != nil {
			return err
		}
		if completion.state != nativePromisePending {
			break
		}
		if r.host == nil {
			return errors.New("native runtime: top-level await cannot make progress")
		}

		select {
		case task := <-r.host.tasks:
			if err := task(); err != nil {
				return err
			}
		default:
			if r.host.refs == 0 {
				return errors.New("native runtime: top-level await cannot make progress")
			}
			task := <-r.host.tasks
			if err := task(); err != nil {
				return err
			}
		}
	}

	if completion.state == nativePromiseRejected {
		return fmt.Errorf("top-level await rejected: %s", nativeString(completion.result))
	}
	return nil
}
