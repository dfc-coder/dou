package runtime

import (
	"fmt"
	"math"
	"unicode/utf16"

	"github.com/dfc-coder/dou/internal/module"
)

// executePracticalInstruction contains the small execution primitives introduced
// by the Practical TypeScript Core milestone. They are deliberately generic VM
// operations rather than TypeScript-syntax-specific opcodes.
func (f *nativeFrame) executePracticalInstruction(ins module.NativeInstruction) (bool, error) {
	switch ins.Op {
	case module.NativeModulo:
		right, err := f.pop()
		if err != nil {
			return true, err
		}
		left, err := f.pop()
		if err != nil {
			return true, err
		}
		if left.Kind != NativeNumber || right.Kind != NativeNumber {
			return true, fmt.Errorf("%s: native runtime: arithmetic operands must be numbers", f.path)
		}
		f.push(NativeValue{Kind: NativeNumber, Number: math.Mod(left.Number, right.Number)})
		return true, nil

	case module.NativeLessThan,
		module.NativeLessThanOrEqual,
		module.NativeGreaterThan,
		module.NativeGreaterThanOrEqual:
		right, err := f.pop()
		if err != nil {
			return true, err
		}
		left, err := f.pop()
		if err != nil {
			return true, err
		}
		result, err := nativeRelational(ins.Op, left, right)
		if err != nil {
			return true, fmt.Errorf("%s: %w", f.path, err)
		}
		f.push(NativeValue{Kind: NativeBoolean, Boolean: result})
		return true, nil

	case module.NativeJumpIfFalse, module.NativeJumpIfTrue:
		if ins.Index < 0 || ins.Index > len(f.code) {
			return true, fmt.Errorf("%s: native runtime: invalid conditional jump target %d", f.path, ins.Index)
		}
		value, err := f.pop()
		if err != nil {
			return true, err
		}
		truthy := nativeTruthy(value)
		if (ins.Op == module.NativeJumpIfTrue && truthy) || (ins.Op == module.NativeJumpIfFalse && !truthy) {
			f.ip = ins.Index
		}
		return true, nil

	case module.NativeDup:
		if len(f.stack) == 0 {
			return true, fmt.Errorf("%s: native runtime: stack underflow", f.path)
		}
		f.push(f.stack[len(f.stack)-1])
		return true, nil
	}
	return false, nil
}

func nativeRelational(op module.NativeOp, left, right NativeValue) (bool, error) {
	if left.Kind == NativeNumber && right.Kind == NativeNumber {
		if math.IsNaN(left.Number) || math.IsNaN(right.Number) {
			return false, nil
		}
		switch op {
		case module.NativeLessThan:
			return left.Number < right.Number, nil
		case module.NativeLessThanOrEqual:
			return left.Number <= right.Number, nil
		case module.NativeGreaterThan:
			return left.Number > right.Number, nil
		case module.NativeGreaterThanOrEqual:
			return left.Number >= right.Number, nil
		}
	}
	if left.Kind == NativeString && right.Kind == NativeString {
		cmp := compareUTF16(left.String, right.String)
		switch op {
		case module.NativeLessThan:
			return cmp < 0, nil
		case module.NativeLessThanOrEqual:
			return cmp <= 0, nil
		case module.NativeGreaterThan:
			return cmp > 0, nil
		case module.NativeGreaterThanOrEqual:
			return cmp >= 0, nil
		}
	}
	return false, fmt.Errorf("native runtime: relational operands must both be numbers or both be strings")
}

func compareUTF16(left, right string) int {
	a := utf16.Encode([]rune(left))
	b := utf16.Encode([]rune(right))
	limit := len(a)
	if len(b) < limit {
		limit = len(b)
	}
	for i := 0; i < limit; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}
