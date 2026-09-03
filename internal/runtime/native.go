package runtime

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/dfc-coder/dou/internal/module"
)

type NativeValueKind uint8

const (
	NativeUndefined NativeValueKind = iota
	NativeNull
	NativeBoolean
	NativeNumber
	NativeString
	NativeFunctionValue
	NativeObjectValue
)

type NativeValue struct {
	Kind     NativeValueKind
	Number   float64
	String   string
	Boolean  bool
	Function *nativeFunction
	Object   map[string]NativeValue
}

type nativeFunction struct {
	name    string
	path    string
	params  []string
	code    []module.NativeInstruction
	module  *module.NativeModule
	closure map[string]NativeValue
}

func RunNative(program module.NativeProgram, stdout io.Writer) error {
	r := nativeRuntime{
		stdout:  stdout,
		exports: make([]map[string]NativeValue, len(program.Modules)),
	}
	for i := range program.Modules {
		m := &program.Modules[i]
		locals := make(map[string]NativeValue)
		for _, imp := range m.Imports {
			if imp.Dependency < 0 || imp.Dependency >= i {
				return fmt.Errorf("%s: native runtime: invalid import dependency %d", m.Path, imp.Dependency)
			}
			value, ok := r.exports[imp.Dependency][imp.Imported]
			if !ok {
				return fmt.Errorf("%s: native runtime: missing export %q", m.Path, imp.Imported)
			}
			locals[imp.Local] = value
		}

		frame := nativeFrame{runtime: &r, module: m, path: m.Path, locals: locals}
		if _, err := frame.execute(m.Code); err != nil {
			return err
		}

		values := make(map[string]NativeValue, len(m.Exports))
		for _, exp := range m.Exports {
			value, ok := locals[exp.Local]
			if !ok {
				return fmt.Errorf("%s: native runtime: export local %q is not initialized", m.Path, exp.Local)
			}
			values[exp.Exported] = value
		}
		r.exports[i] = values
	}
	return nil
}

type nativeRuntime struct {
	stdout  io.Writer
	exports []map[string]NativeValue
}

type nativeFrame struct {
	runtime *nativeRuntime
	module  *module.NativeModule
	path    string
	stack   []NativeValue
	locals  map[string]NativeValue
}

func (f *nativeFrame) execute(code []module.NativeInstruction) (NativeValue, error) {
	for ip := 0; ip < len(code); ip++ {
		ins := code[ip]
		switch ins.Op {
		case module.NativePushNumber:
			f.push(NativeValue{Kind: NativeNumber, Number: ins.Number})
		case module.NativePushString:
			f.push(NativeValue{Kind: NativeString, String: ins.Text})
		case module.NativePushBoolean:
			f.push(NativeValue{Kind: NativeBoolean, Boolean: ins.Bool})
		case module.NativePushNull:
			f.push(NativeValue{Kind: NativeNull})
		case module.NativePushUndefined:
			f.push(NativeValue{Kind: NativeUndefined})
		case module.NativeLoadLocal:
			value, ok := f.locals[ins.Text]
			if !ok {
				return NativeValue{}, fmt.Errorf("%s: native runtime: %s is not defined", f.path, ins.Text)
			}
			f.push(value)
		case module.NativeStoreLocal:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			f.locals[ins.Text] = value
		case module.NativeLoadProperty:
			object, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if object.Kind != NativeObjectValue {
				return NativeValue{}, fmt.Errorf("%s: native runtime: cannot read property %q from %s", f.path, ins.Text, nativeTypeName(object))
			}
			value, ok := object.Object[ins.Text]
			if !ok {
				value = NativeValue{Kind: NativeUndefined}
			}
			f.push(value)
		case module.NativeMakeFunction:
			if ins.Index < 0 || ins.Index >= len(f.module.Functions) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid function index %d", f.path, ins.Index)
			}
			fn := f.module.Functions[ins.Index]
			f.push(NativeValue{Kind: NativeFunctionValue, Function: &nativeFunction{
				name: fn.Name, path: f.path, params: fn.Params, code: fn.Code, module: f.module, closure: f.locals,
			}})
		case module.NativeMakeClass:
			if ins.Index < 0 || ins.Index >= len(f.module.Classes) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid class index %d", f.path, ins.Index)
			}
			class := f.module.Classes[ins.Index]
			object := make(map[string]NativeValue, len(class.StaticMethods))
			for _, method := range class.StaticMethods {
				if method.Function < 0 || method.Function >= len(f.module.Functions) {
					return NativeValue{}, fmt.Errorf("%s: native runtime: invalid method function index %d", f.path, method.Function)
				}
				fn := f.module.Functions[method.Function]
				object[method.Name] = NativeValue{Kind: NativeFunctionValue, Function: &nativeFunction{
					name: fn.Name, path: f.path, params: fn.Params, code: fn.Code, module: f.module, closure: f.locals,
				}}
			}
			f.push(NativeValue{Kind: NativeObjectValue, Object: object})
		case module.NativeCall:
			if ins.Count < 0 || ins.Count > len(f.stack)-1 {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid call argument count", f.path)
			}
			args := make([]NativeValue, ins.Count)
			for i := ins.Count - 1; i >= 0; i-- {
				value, err := f.pop()
				if err != nil {
					return NativeValue{}, err
				}
				args[i] = value
			}
			callee, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			result, err := f.call(callee, args)
			if err != nil {
				return NativeValue{}, err
			}
			f.push(result)
		case module.NativeAdd, module.NativeSubtract, module.NativeMultiply, module.NativeDivide:
			right, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			left, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			value, err := nativeBinary(ins.Op, left, right)
			if err != nil {
				return NativeValue{}, fmt.Errorf("%s: %w", f.path, err)
			}
			f.push(value)
		case module.NativeConsoleLog:
			if ins.Count < 0 || ins.Count > len(f.stack) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid console argument count", f.path)
			}
			args := make([]string, ins.Count)
			start := len(f.stack) - ins.Count
			for i := 0; i < ins.Count; i++ {
				args[i] = nativeString(f.stack[start+i])
			}
			f.stack = f.stack[:start]
			if _, err := fmt.Fprintln(f.runtime.stdout, strings.Join(args, " ")); err != nil {
				return NativeValue{}, fmt.Errorf("%s: console.log: %w", f.path, err)
			}
		case module.NativePop:
			if _, err := f.pop(); err != nil {
				return NativeValue{}, err
			}
		case module.NativeReturnValue:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			return value, nil
		case module.NativeReturn:
			return NativeValue{Kind: NativeUndefined}, nil
		default:
			return NativeValue{}, fmt.Errorf("%s: native runtime: unknown opcode %d", f.path, ins.Op)
		}
	}
	return NativeValue{Kind: NativeUndefined}, nil
}

func (f *nativeFrame) call(callee NativeValue, args []NativeValue) (NativeValue, error) {
	if callee.Kind != NativeFunctionValue || callee.Function == nil {
		return NativeValue{}, fmt.Errorf("%s: native runtime: value of type %s is not callable", f.path, nativeTypeName(callee))
	}
	fn := callee.Function
	locals := cloneNativeLocals(fn.closure)
	for i, name := range fn.params {
		value := NativeValue{Kind: NativeUndefined}
		if i < len(args) {
			value = args[i]
		}
		locals[name] = value
	}
	child := nativeFrame{runtime: f.runtime, module: fn.module, path: fn.path, locals: locals}
	return child.execute(fn.code)
}

func cloneNativeLocals(source map[string]NativeValue) map[string]NativeValue {
	result := make(map[string]NativeValue, len(source))
	for name, value := range source {
		result[name] = value
	}
	return result
}

func (f *nativeFrame) push(value NativeValue) {
	f.stack = append(f.stack, value)
}

func (f *nativeFrame) pop() (NativeValue, error) {
	if len(f.stack) == 0 {
		return NativeValue{}, fmt.Errorf("%s: native runtime: stack underflow", f.path)
	}
	i := len(f.stack) - 1
	value := f.stack[i]
	f.stack = f.stack[:i]
	return value, nil
}

func nativeBinary(op module.NativeOp, left, right NativeValue) (NativeValue, error) {
	if op == module.NativeAdd && (left.Kind == NativeString || right.Kind == NativeString) {
		return NativeValue{Kind: NativeString, String: nativeString(left) + nativeString(right)}, nil
	}
	if left.Kind != NativeNumber || right.Kind != NativeNumber {
		return NativeValue{}, fmt.Errorf("native runtime: arithmetic operands must be numbers")
	}
	switch op {
	case module.NativeAdd:
		return NativeValue{Kind: NativeNumber, Number: left.Number + right.Number}, nil
	case module.NativeSubtract:
		return NativeValue{Kind: NativeNumber, Number: left.Number - right.Number}, nil
	case module.NativeMultiply:
		return NativeValue{Kind: NativeNumber, Number: left.Number * right.Number}, nil
	case module.NativeDivide:
		return NativeValue{Kind: NativeNumber, Number: left.Number / right.Number}, nil
	default:
		return NativeValue{}, fmt.Errorf("native runtime: unsupported arithmetic opcode %d", op)
	}
}

func nativeString(value NativeValue) string {
	switch value.Kind {
	case NativeUndefined:
		return "undefined"
	case NativeNull:
		return "null"
	case NativeBoolean:
		return strconv.FormatBool(value.Boolean)
	case NativeNumber:
		if math.Trunc(value.Number) == value.Number {
			return strconv.FormatFloat(value.Number, 'f', -1, 64)
		}
		return strconv.FormatFloat(value.Number, 'g', -1, 64)
	case NativeString:
		return value.String
	case NativeFunctionValue:
		return "function " + value.Function.name
	case NativeObjectValue:
		return "[object Object]"
	default:
		return "<invalid>"
	}
}

func nativeTypeName(value NativeValue) string {
	switch value.Kind {
	case NativeUndefined:
		return "undefined"
	case NativeNull:
		return "null"
	case NativeBoolean:
		return "boolean"
	case NativeNumber:
		return "number"
	case NativeString:
		return "string"
	case NativeFunctionValue:
		return "function"
	case NativeObjectValue:
		return "object"
	default:
		return "invalid"
	}
}
