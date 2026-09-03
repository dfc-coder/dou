package module

import (
	"fmt"

	"github.com/dfc-coder/dou/internal/frontend"
)

type NativeOp uint8

const (
	NativePushNumber NativeOp = iota
	NativePushString
	NativePushBoolean
	NativePushNull
	NativePushUndefined
	NativeLoadLocal
	NativeStoreLocal
	NativeAdd
	NativeSubtract
	NativeMultiply
	NativeDivide
	NativeConsoleLog
	NativePop
	NativeReturn
)

type NativeInstruction struct {
	Op     NativeOp
	Number float64
	Text   string
	Bool   bool
	Count  int
}

type NativeProgram struct {
	Path string
	Code []NativeInstruction
}

func CompileNative(filename string, source []byte) (NativeProgram, error) {
	parsed, err := frontend.ParseNative(filename, source)
	if err != nil {
		return NativeProgram{}, err
	}
	c := nativeCompiler{filename: filename}
	for _, stmt := range parsed.Statements {
		if err := c.statement(stmt); err != nil {
			return NativeProgram{}, err
		}
	}
	c.emit(NativeInstruction{Op: NativeReturn})
	return NativeProgram{Path: filename, Code: c.code}, nil
}

type nativeCompiler struct {
	filename string
	code     []NativeInstruction
}

func (c *nativeCompiler) emit(i NativeInstruction) { c.code = append(c.code, i) }

func (c *nativeCompiler) statement(stmt frontend.Statement) error {
	switch s := stmt.(type) {
	case frontend.VarDecl:
		if err := c.expression(s.Value); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeStoreLocal, Text: s.Name})
		return nil
	case frontend.ExprStmt:
		if call, ok := s.Expr.(frontend.CallExpr); ok && isConsoleLog(call.Callee) {
			for _, arg := range call.Args {
				if err := c.expression(arg); err != nil {
					return err
				}
			}
			c.emit(NativeInstruction{Op: NativeConsoleLog, Count: len(call.Args)})
			return nil
		}
		if err := c.expression(s.Expr); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativePop})
		return nil
	default:
		return fmt.Errorf("%s: unsupported native statement %T", c.filename, stmt)
	}
}

func (c *nativeCompiler) expression(expr frontend.Expression) error {
	switch e := expr.(type) {
	case frontend.NumberLiteral:
		c.emit(NativeInstruction{Op: NativePushNumber, Number: e.Value})
	case frontend.StringLiteral:
		c.emit(NativeInstruction{Op: NativePushString, Text: e.Value})
	case frontend.BoolLiteral:
		c.emit(NativeInstruction{Op: NativePushBoolean, Bool: e.Value})
	case frontend.NullLiteral:
		c.emit(NativeInstruction{Op: NativePushNull})
	case frontend.UndefinedLiteral:
		c.emit(NativeInstruction{Op: NativePushUndefined})
	case frontend.Identifier:
		c.emit(NativeInstruction{Op: NativeLoadLocal, Text: e.Name})
	case frontend.BinaryExpr:
		if err := c.expression(e.Left); err != nil {
			return err
		}
		if err := c.expression(e.Right); err != nil {
			return err
		}
		op := map[string]NativeOp{
			"+": NativeAdd,
			"-": NativeSubtract,
			"*": NativeMultiply,
			"/": NativeDivide,
		}[e.Op]
		c.emit(NativeInstruction{Op: op})
	case frontend.CallExpr:
		return fmt.Errorf("%s: native call expressions are not supported yet except console.log", c.filename)
	case frontend.MemberExpr:
		return fmt.Errorf("%s: native member expressions are not supported as values yet", c.filename)
	default:
		return fmt.Errorf("%s: unsupported native expression %T", c.filename, expr)
	}
	return nil
}

func isConsoleLog(expr frontend.Expression) bool {
	member, ok := expr.(frontend.MemberExpr)
	if !ok || member.Property != "log" {
		return false
	}
	id, ok := member.Object.(frontend.Identifier)
	return ok && id.Name == "console"
}
