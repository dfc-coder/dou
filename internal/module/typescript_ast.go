package module

import (
	"fmt"
	"strconv"

	"github.com/dfc-coder/dou/internal/frontend"
)

// CompileTypeScriptSourceFile is the first lowering path that consumes
// Microsoft's official SourceFile AST directly. It is intentionally small in
// TS1: TS2 expands node coverage before this replaces the bootstrap lowerer.
func CompileTypeScriptSourceFile(source *frontend.TypeScriptSourceFile) (NativeProgram, error) {
	if source == nil || source.Root <= 0 || source.Root >= len(source.Nodes) {
		return NativeProgram{}, fmt.Errorf("typescript lowering: invalid SourceFile")
	}
	if source.Nodes[source.Root].Kind != frontend.TypeScriptKindSourceFile {
		return NativeProgram{}, fmt.Errorf("typescript lowering: root is not a SourceFile")
	}

	compiler := typeScriptASTCompiler{source: source}
	if err := compiler.sourceFile(); err != nil {
		return NativeProgram{}, err
	}
	return NativeProgram{Modules: []NativeModule{{
		Path: source.FileName,
		Code: compiler.code,
	}}}, nil
}

type typeScriptASTCompiler struct {
	source *frontend.TypeScriptSourceFile
	code   []NativeInstruction
}

func (c *typeScriptASTCompiler) emit(instruction NativeInstruction) {
	c.code = append(c.code, instruction)
}

func (c *typeScriptASTCompiler) sourceFile() error {
	children, err := c.source.Children(c.source.Root)
	if err != nil {
		return err
	}

	var statements *frontend.TypeScriptNode
	for i := range children {
		if children[i].Kind == frontend.TypeScriptKindNodeList {
			statements = &children[i]
			break
		}
	}
	if statements == nil {
		return fmt.Errorf("typescript lowering: SourceFile has no statement list")
	}

	items, err := c.source.Children(statements.Index)
	if err != nil {
		return err
	}
	for _, statement := range items {
		if err := c.statement(statement); err != nil {
			return err
		}
	}
	return nil
}

func (c *typeScriptASTCompiler) statement(statement frontend.TypeScriptNode) error {
	switch statement.Kind {
	case frontend.TypeScriptKindTypeAliasDeclaration,
		frontend.TypeScriptKindInterfaceDeclaration:
		// Type-only declarations are already understood by Microsoft TypeScript.
		// They have no runtime effect and require no grammar logic in Dou.
		return nil
	case frontend.TypeScriptKindExpressionStatement:
		return c.expressionStatement(statement)
	default:
		return c.gap(statement, "statement")
	}
}

func (c *typeScriptASTCompiler) expressionStatement(statement frontend.TypeScriptNode) error {
	children, err := c.source.Children(statement.Index)
	if err != nil {
		return err
	}
	if len(children) != 1 {
		return fmt.Errorf("typescript lowering: expression statement %d has %d children", statement.Index, len(children))
	}
	call := children[0]
	if call.Kind != frontend.TypeScriptKindCallExpression {
		return c.gap(call, "expression")
	}
	return c.callExpression(call)
}

func (c *typeScriptASTCompiler) callExpression(call frontend.TypeScriptNode) error {
	children, err := c.source.Children(call.Index)
	if err != nil {
		return err
	}
	if len(children) < 2 {
		return fmt.Errorf("typescript lowering: call %d has incomplete AST children", call.Index)
	}

	callee := children[0]
	var arguments *frontend.TypeScriptNode
	for i := len(children) - 1; i >= 1; i-- {
		if children[i].Kind == frontend.TypeScriptKindNodeList {
			arguments = &children[i]
			break
		}
	}
	if arguments == nil {
		return fmt.Errorf("typescript lowering: call %d has no argument list", call.Index)
	}
	if !c.isConsoleLog(callee) {
		return c.gap(call, "call")
	}

	args, err := c.source.Children(arguments.Index)
	if err != nil {
		return err
	}
	for _, argument := range args {
		if err := c.expression(argument); err != nil {
			return err
		}
	}
	c.emit(NativeInstruction{Op: NativeConsoleLog, Count: len(args)})
	return nil
}

func (c *typeScriptASTCompiler) expression(expression frontend.TypeScriptNode) error {
	switch expression.Kind {
	case frontend.TypeScriptKindStringLiteral:
		value, err := c.source.StringValue(expression)
		if err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativePushString, Text: value})
		return nil
	case frontend.TypeScriptKindNumericLiteral:
		text, err := c.source.StringValue(expression)
		if err != nil {
			return err
		}
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return fmt.Errorf("typescript lowering: numeric literal %q: %w", text, err)
		}
		c.emit(NativeInstruction{Op: NativePushNumber, Number: value})
		return nil
	default:
		return c.gap(expression, "expression")
	}
}

func (c *typeScriptASTCompiler) isConsoleLog(node frontend.TypeScriptNode) bool {
	if node.Kind != frontend.TypeScriptKindPropertyAccessExpression {
		return false
	}
	children, err := c.source.Children(node.Index)
	if err != nil || len(children) != 2 {
		return false
	}
	if children[0].Kind != frontend.TypeScriptKindIdentifier || children[1].Kind != frontend.TypeScriptKindIdentifier {
		return false
	}
	object, err := c.source.StringValue(children[0])
	if err != nil {
		return false
	}
	property, err := c.source.StringValue(children[1])
	return err == nil && object == "console" && property == "log"
}

func (c *typeScriptASTCompiler) gap(node frontend.TypeScriptNode, category string) error {
	text, err := c.source.FullText(node)
	if err != nil {
		text = ""
	}
	return fmt.Errorf(
		"typescript lowering gap: unsupported %s kind %d at node %d (%q)",
		category,
		node.Kind,
		node.Index,
		text,
	)
}
