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
)

type NativeValue struct {
	Kind    NativeValueKind
	Number  float64
	String  string
	Boolean bool
}

func RunNative(program module.NativeProgram, stdout io.Writer) error {
	r := nativeRuntime{
		path:   program.Path,
		stdout: stdout,
		locals: make(map[string]NativeValue),
	}
	return r.run(program.Code)
}

type nativeRuntime struct {
	path   string
	stdout io.Writer
	stack  []NativeValue
	locals map[string]NativeValue
}

func (r *nativeRuntime) run(code []module.NativeInstruction) error {
	for ip := 0; ip < len(code); ip++ {
		ins := code[ip]
		switch ins.Op {
		case module.NativePushNumber:
			r.push(NativeValue{Kind: NativeNumber, Number: ins.Number})
		case module.NativePushString:
			r.push(NativeValue{Kind: NativeString, String: ins.Text})
		case module.NativePushBoolean:
			r.push(NativeValue{Kind: NativeBoolean, Boolean: ins.Bool})
		case module.NativePushNull:
			r.push(NativeValue{Kind: NativeNull})
		case module.NativePushUndefined:
			r.push(NativeValue{Kind: NativeUndefined})
		case module.NativeLoadLocal:
			value, ok := r.locals[ins.Text]
			if !ok {
				return fmt.Errorf("%s: native runtime: %s is not defined", r.path, ins.Text)
			}
			r.push(value)
		case module.NativeStoreLocal:
			value, err := r.pop()
			if err != nil {
				return err
			}
			r.locals[ins.Text] = value
		case module.NativeAdd, module.NativeSubtract, module.NativeMultiply, module.NativeDivide:
			right, err := r.pop()
			if err != nil {
				return err
			}
			left, err := r.pop()
			if err != nil {
				return err
			}
			value, err := nativeBinary(ins.Op, left, right)
			if err != nil {
				return fmt.Errorf("%s: %w", r.path, err)
			}
			r.push(value)
		case module.NativeConsoleLog:
			if ins.Count < 0 || ins.Count > len(r.stack) {
				return fmt.Errorf("%s: native runtime: invalid console argument count", r.path)
			}
			args := make([]string, ins.Count)
			start := len(r.stack) - ins.Count
			for i := 0; i < ins.Count; i++ {
				args[i] = nativeString(r.stack[start+i])
			}
			r.stack = r.stack[:start]
			if _, err := fmt.Fprintln(r.stdout, strings.Join(args, " ")); err != nil {
				return fmt.Errorf("%s: console.log: %w", r.path, err)
			}
		case module.NativePop:
			if _, err := r.pop(); err != nil {
				return err
			}
		case module.NativeReturn:
			return nil
		default:
			return fmt.Errorf("%s: native runtime: unknown opcode %d", r.path, ins.Op)
		}
	}
	return nil
}

func (r *nativeRuntime) push(value NativeValue) {
	r.stack = append(r.stack, value)
}

func (r *nativeRuntime) pop() (NativeValue, error) {
	if len(r.stack) == 0 {
		return NativeValue{}, fmt.Errorf("%s: native runtime: stack underflow", r.path)
	}
	i := len(r.stack) - 1
	value := r.stack[i]
	r.stack = r.stack[:i]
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
	default:
		return "<invalid>"
	}
}
