package module

import (
	"fmt"

	"github.com/tdewolff/parse/v2/js"
)

type unsupportedVisitor struct {
	dynamicImport bool
}

func (v *unsupportedVisitor) Enter(node js.INode) js.IVisitor {
	call, ok := node.(*js.CallExpr)
	if !ok {
		return v
	}
	literal, ok := call.X.(*js.LiteralExpr)
	if ok && literal.TokenType == js.ImportToken {
		v.dynamicImport = true
		return nil
	}
	return v
}

func (*unsupportedVisitor) Exit(js.INode) {}

func validateModuleAST(path string, ast *js.AST) error {
	visitor := &unsupportedVisitor{}
	js.Walk(visitor, ast)
	if visitor.dynamicImport {
		return fmt.Errorf("module: %s: dynamic import() is not supported in M1", path)
	}
	return nil
}
