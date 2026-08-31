package runtime

import (
	"fmt"
	"os"
	"unicode/utf8"

	"github.com/dop251/goja"
)

func (r *Runtime) readText(call goja.FunctionCall) goja.Value {
	path := r.primitiveUTF8String(call.Argument(0), "dou.fs.readText", "path")
	if r.run == nil {
		panic("runtime: dou.fs.readText without active run")
	}

	state := r.run
	promise, resolve, reject := r.vm.NewPromise()
	r.Ref()
	state.workers.Add(1)

	go func() {
		defer state.workers.Done()

		data, err := os.ReadFile(path)
		if err == nil && !utf8.Valid(data) {
			err = fmt.Errorf("file is not valid UTF-8")
		}
		text := string(data)

		state.post(r, func(*goja.Runtime) error {
			defer r.Unref()
			if err != nil {
				return reject(r.newError(fmt.Sprintf("dou.fs.readText %q: %v", path, err)))
			}
			return resolve(r.vm.ToValue(text))
		})
	}()

	return r.vm.ToValue(promise)
}

func (r *Runtime) writeText(call goja.FunctionCall) goja.Value {
	path := r.primitiveUTF8String(call.Argument(0), "dou.fs.writeText", "path")
	text := r.primitiveUTF8String(call.Argument(1), "dou.fs.writeText", "text")
	if r.run == nil {
		panic("runtime: dou.fs.writeText without active run")
	}

	state := r.run
	promise, resolve, reject := r.vm.NewPromise()
	r.Ref()
	state.workers.Add(1)

	go func() {
		defer state.workers.Done()

		err := os.WriteFile(path, []byte(text), 0o666)
		state.post(r, func(*goja.Runtime) error {
			defer r.Unref()
			if err != nil {
				return reject(r.newError(fmt.Sprintf("dou.fs.writeText %q: %v", path, err)))
			}
			return resolve(goja.Undefined())
		})
	}()

	return r.vm.ToValue(promise)
}

func (r *Runtime) primitiveUTF8String(value goja.Value, api, subject string) string {
	text, ok := value.(goja.String)
	if !ok {
		panic(r.vm.NewTypeError("%s: %s must be a string", api, subject))
	}
	if !wellFormedUTF16(text) {
		r.throwRangeError(fmt.Sprintf("%s: %s must be valid Unicode", api, subject))
	}
	return text.String()
}

func wellFormedUTF16(value goja.String) bool {
	for i := 0; i < value.Length(); i++ {
		unit := value.CharAt(i)
		switch {
		case unit >= 0xD800 && unit <= 0xDBFF:
			if i+1 >= value.Length() {
				return false
			}
			next := value.CharAt(i + 1)
			if next < 0xDC00 || next > 0xDFFF {
				return false
			}
			i++
		case unit >= 0xDC00 && unit <= 0xDFFF:
			return false
		}
	}
	return true
}
