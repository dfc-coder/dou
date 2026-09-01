package runtime

import (
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/dop251/goja"
)

func validateProgramArgs(args []string) error {
	for i, arg := range args {
		if !utf8.ValidString(arg) {
			return fmt.Errorf("runtime: program argument %d is not valid UTF-8", i)
		}
	}
	return nil
}

func (r *Runtime) installRunArgs(args []string) error {
	if r.dou == nil {
		panic("runtime: dou object is not installed")
	}

	items := make([]interface{}, len(args))
	for i, arg := range args {
		items[i] = arg
	}
	if err := r.dou.Set("args", r.vm.NewArray(items...)); err != nil {
		return fmt.Errorf("runtime: install dou.args for run: %w", err)
	}
	return nil
}

func (r *Runtime) envGet(call goja.FunctionCall) goja.Value {
	name := r.primitiveUTF8String(call.Argument(0), "dou.env.get", "name")
	value, ok := os.LookupEnv(name)
	if !ok {
		return goja.Undefined()
	}
	if !utf8.ValidString(value) {
		panic(r.newError(fmt.Sprintf("dou.env.get %q: value is not valid UTF-8", name)))
	}
	return r.vm.ToValue(value)
}
