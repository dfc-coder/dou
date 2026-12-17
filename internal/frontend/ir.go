package frontend

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// NativeProgram is Dou's executable semantic representation before instruction
// compilation. Despite the historical name, it is not a parser AST and does not
// own TypeScript grammar. Microsoft TypeScript is the sole syntax authority.
type NativeProgram struct {
	Statements []Statement
}

type Statement interface{ isStatement() }
type Expression interface{ isExpression() }

type ImportSpecifier struct {
	Imported string
	Local    string
}

type ImportDecl struct {
	Path       string
	Specifiers []ImportSpecifier
}

func (ImportDecl) isStatement() {}

type VarDecl struct {
	Name     string
	Value    Expression
	Kind     string
	Exported bool
}

func (VarDecl) isStatement() {}

type BlockStmt struct {
	Body  []Statement
	Scope bool
}

func (BlockStmt) isStatement() {}

type FunctionDecl struct {
	Name     string
	Params   []string
	Body     []Statement
	Exported bool
}

func (FunctionDecl) isStatement() {}

type MethodDecl struct {
	Name   string
	Params []string
	Body   []Statement
}

type ClassDecl struct {
	Name          string
	StaticMethods []MethodDecl
	Exported      bool
}

func (ClassDecl) isStatement() {}

type IfStmt struct {
	Condition Expression
	Then      []Statement
	Else      []Statement
}

func (IfStmt) isStatement() {}

type WhileStmt struct {
	Condition Expression
	Body      []Statement
}

func (WhileStmt) isStatement() {}

type ForStmt struct {
	Init         []Statement
	Condition    Expression
	Post         Expression
	Body         []Statement
	Scope        bool
	PerIteration bool
}

func (ForStmt) isStatement() {}

type BreakStmt struct{}

func (BreakStmt) isStatement() {}

type ContinueStmt struct{}

func (ContinueStmt) isStatement() {}

type ReturnStmt struct{ Value Expression }

func (ReturnStmt) isStatement() {}

type ThrowStmt struct{ Value Expression }

func (ThrowStmt) isStatement() {}

type TryCatchStmt struct {
	TryBody     []Statement
	CatchName   string
	CatchBody   []Statement
	FinallyBody []Statement
	HasFinally  bool
	CatchScope  bool
}

func (TryCatchStmt) isStatement() {}

type ExprStmt struct{ Expr Expression }

func (ExprStmt) isStatement() {}

type NumberLiteral struct{ Value float64 }

func (NumberLiteral) isExpression() {}

type StringLiteral struct{ Value string }

func (StringLiteral) isExpression() {}

type BoolLiteral struct{ Value bool }

func (BoolLiteral) isExpression() {}

type NullLiteral struct{}

func (NullLiteral) isExpression() {}

type UndefinedLiteral struct{}

func (UndefinedLiteral) isExpression() {}

type Identifier struct{ Name string }

func (Identifier) isExpression() {}

type ArrayLiteral struct{ Elements []Expression }

func (ArrayLiteral) isExpression() {}

type ObjectProperty struct {
	Key   Expression
	Name  string
	Value Expression
	Kind  string
}

type ObjectLiteral struct{ Properties []ObjectProperty }

func (ObjectLiteral) isExpression() {}

type TemplatePart struct {
	Text string
	Expr Expression
}

type TemplateLiteral struct{ Parts []TemplatePart }

func (TemplateLiteral) isExpression() {}

type BinaryExpr struct {
	Op    string
	Left  Expression
	Right Expression
}

func (BinaryExpr) isExpression() {}

type ConditionalExpr struct {
	Condition Expression
	Then      Expression
	Else      Expression
}

func (ConditionalExpr) isExpression() {}

type UnaryExpr struct {
	Op    string
	Value Expression
}

func (UnaryExpr) isExpression() {}

type UpdateExpr struct {
	Target Expression
	Delta  int
	Prefix bool
}

func (UpdateExpr) isExpression() {}

type AssignmentExpr struct {
	Target Expression
	Value  Expression
}

func (AssignmentExpr) isExpression() {}

type MemberExpr struct {
	Object   Expression
	Property string
}

func (MemberExpr) isExpression() {}

type IndexExpr struct {
	Object Expression
	Index  Expression
}

func (IndexExpr) isExpression() {}

type CallExpr struct {
	Callee Expression
	Args   []Expression
}

func (CallExpr) isExpression() {}

type NewExpr struct {
	Callee Expression
	Args   []Expression
}

func (NewExpr) isExpression() {}

type ArrowFunction struct {
	Params []string
	Body   []Statement
}

func (ArrowFunction) isExpression() {}

type FunctionExpr struct {
	Params []string
	Body   []Statement
}

func (FunctionExpr) isExpression() {}

const (
	nativeAsyncMarker  = "__dou_async_function__"
	nativeAwaitBuiltin = "__dou_await__"
)

func nativeAwaitExpression(value Expression) Expression {
	return CallExpr{
		Callee: Identifier{Name: nativeAwaitBuiltin},
		Args:   []Expression{value},
	}
}

// ParseNative is retained only as an internal compatibility adapter for older
// tests/helpers. It does not lex or parse TypeScript. The source is materialized
// when necessary, parsed by the pinned Microsoft TypeScript frontend, and then
// lowered through the same official-AST path as production.
func ParseNative(filename string, source []byte) (NativeProgram, error) {
	path, cleanup, err := materializeTypeScriptSource(filename, source)
	if err != nil {
		return NativeProgram{}, err
	}
	defer cleanup()

	parsed, err := LoadTypeScriptSourceFile(path)
	if err != nil {
		return NativeProgram{}, err
	}
	return LowerTypeScriptSourceFile(parsed)
}

func materializeTypeScriptSource(filename string, source []byte) (string, func(), error) {
	if filename != "" {
		if current, err := os.ReadFile(filename); err == nil && bytes.Equal(current, source) {
			return filename, func() {}, nil
		}
	}

	dir, err := os.MkdirTemp("", "dou-typescript-source-")
	if err != nil {
		return "", nil, fmt.Errorf("typescript frontend: create temporary source directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	name := filepath.Base(filename)
	if name == "." || name == string(filepath.Separator) || filepath.Ext(name) != ".ts" {
		name = "main.ts"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, source, 0o600); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("typescript frontend: materialize source %s: %w", filename, err)
	}
	return path, cleanup, nil
}
