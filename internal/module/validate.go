package module

import (
	"fmt"

	"github.com/tdewolff/parse/v2/js"
)

type unsupportedVisitor struct {
	functionDepth  int
	dynamicImport  bool
	topLevelAwait bool
}

func (v *unsupportedVisitor) Enter(node js.INode) js.IVisitor {
	switch n := node.(type) {
	case *js.FuncDecl, *js.MethodDecl, *js.ArrowFunc:
		v.functionDepth++

	case *js.CallExpr:
		literal, ok := n.X.(*js.LiteralExpr)
		if ok && literal.TokenType == js.ImportToken {
			v.dynamicImport = true
			return nil
		}

	case *js.UnaryExpr:
		if n.Op == js.AwaitToken && v.functionDepth == 0 {
			v.topLevelAwait = true
		}

	case *js.ForOfStmt:
		if n.Await && v.functionDepth == 0 {
			v.topLevelAwait = true
		}
	}

	return v
}

func (v *unsupportedVisitor) Exit(node js.INode) {
	switch node.(type) {
	case *js.FuncDecl, *js.MethodDecl, *js.ArrowFunc:
		v.functionDepth--
		if v.functionDepth < 0 {
			panic("module: unsupported visitor function depth underflow")
		}
	}
}

func validateModuleAST(path string, ast *js.AST) error {
	visitor := &unsupportedVisitor{}
	js.Walk(visitor, ast)

	if visitor.topLevelAwait {
		return fmt.Errorf("module: %s: top-level await is not supported by Dou", path)
	}
	if visitor.dynamicImport {
		return fmt.Errorf("module: %s: dynamic import() is not supported by Dou", path)
	}
	return nil
}
