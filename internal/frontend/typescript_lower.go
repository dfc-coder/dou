package frontend

import (
	"fmt"
	"strconv"
	"strings"
)

// LowerTypeScriptSourceFile lowers Microsoft's official TypeScript SourceFile
// AST into Dou's executable semantic representation. It never reparses source
// text into a TypeScript syntax tree; TypeScript owns grammar and AST shape.
//
// TS2 deliberately targets the runtime semantics Dou already implements. A
// syntactically valid TypeScript construct that has no Dou runtime lowering yet
// is reported as a lowering gap rather than being rejected as invalid syntax.
func LowerTypeScriptSourceFile(source *TypeScriptSourceFile) (NativeProgram, error) {
	if source == nil || source.Root <= 0 || source.Root >= len(source.Nodes) {
		return NativeProgram{}, fmt.Errorf("typescript lowering: invalid SourceFile")
	}
	root := source.Nodes[source.Root]
	if root.Kind != TypeScriptKindSourceFile {
		return NativeProgram{}, fmt.Errorf("typescript lowering: root kind %d is not SourceFile", root.Kind)
	}

	lowerer := typeScriptRuntimeLowerer{source: source}
	statementsList, err := lowerer.lastDirectNodeList(root)
	if err != nil {
		return NativeProgram{}, err
	}
	if statementsList == nil {
		return NativeProgram{}, nil
	}
	statements, err := lowerer.lowerStatementList(*statementsList)
	if err != nil {
		return NativeProgram{}, err
	}
	return NativeProgram{Statements: statements}, nil
}

type typeScriptRuntimeLowerer struct {
	source *TypeScriptSourceFile
}

func (l *typeScriptRuntimeLowerer) lowerStatementList(list TypeScriptNode) ([]Statement, error) {
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	statements := make([]Statement, 0, len(items))
	for _, item := range items {
		lowered, err := l.lowerStatement(item)
		if err != nil {
			return nil, err
		}
		statements = append(statements, lowered...)
	}
	return statements, nil
}

func (l *typeScriptRuntimeLowerer) lowerStatement(node TypeScriptNode) ([]Statement, error) {
	switch node.Kind {
	case TypeScriptKindEmptyStatement,
		TypeScriptKindInterfaceDeclaration,
		TypeScriptKindTypeAliasDeclaration:
		return nil, nil
	case TypeScriptKindImportDeclaration:
		statement, ok, err := l.lowerImport(node)
		if err != nil || !ok {
			return nil, err
		}
		return []Statement{statement}, nil
	case TypeScriptKindVariableStatement:
		return l.lowerVariableStatement(node)
	case TypeScriptKindFunctionDeclaration:
		statement, ok, err := l.lowerFunction(node)
		if err != nil || !ok {
			return nil, err
		}
		return []Statement{statement}, nil
	case TypeScriptKindClassDeclaration:
		statement, err := l.lowerClass(node)
		if err != nil {
			return nil, err
		}
		return []Statement{statement}, nil
	case TypeScriptKindIfStatement:
		statement, err := l.lowerIf(node)
		if err != nil {
			return nil, err
		}
		return []Statement{statement}, nil
	case TypeScriptKindWhileStatement:
		statement, err := l.lowerWhile(node)
		if err != nil {
			return nil, err
		}
		return []Statement{statement}, nil
	case TypeScriptKindForStatement:
		statement, err := l.lowerFor(node)
		if err != nil {
			return nil, err
		}
		return []Statement{statement}, nil
	case TypeScriptKindBreakStatement:
		if l.hasImmediateKind(node, TypeScriptKindIdentifier) {
			return nil, l.gap(node, "labeled break")
		}
		return []Statement{BreakStmt{}}, nil
	case TypeScriptKindContinueStatement:
		if l.hasImmediateKind(node, TypeScriptKindIdentifier) {
			return nil, l.gap(node, "labeled continue")
		}
		return []Statement{ContinueStmt{}}, nil
	case TypeScriptKindReturnStatement:
		value := Expression(UndefinedLiteral{})
		expression, ok, err := l.firstRuntimeExpressionChild(node)
		if err != nil {
			return nil, err
		}
		if ok {
			value, err = l.lowerExpression(expression)
			if err != nil {
				return nil, err
			}
		}
		return []Statement{ReturnStmt{Value: value}}, nil
	case TypeScriptKindThrowStatement:
		expression, ok, err := l.firstRuntimeExpressionChild(node)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, l.gap(node, "throw without expression")
		}
		value, err := l.lowerExpression(expression)
		if err != nil {
			return nil, err
		}
		return []Statement{ThrowStmt{Value: value}}, nil
	case TypeScriptKindTryStatement:
		statement, err := l.lowerTry(node)
		if err != nil {
			return nil, err
		}
		return []Statement{statement}, nil
	case TypeScriptKindExpressionStatement:
		expression, ok, err := l.firstRuntimeExpressionChild(node)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, l.gap(node, "expression statement")
		}
		value, err := l.lowerExpression(expression)
		if err != nil {
			return nil, err
		}
		return []Statement{ExprStmt{Expr: value}}, nil
	default:
		return nil, l.gap(node, "statement")
	}
}

func (l *typeScriptRuntimeLowerer) lowerImport(node TypeScriptNode) (ImportDecl, bool, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return ImportDecl{}, false, err
	}
	var pathNode *TypeScriptNode
	var clause *TypeScriptNode
	for i := range children {
		switch children[i].Kind {
		case TypeScriptKindStringLiteral:
			pathNode = &children[i]
		case TypeScriptKindImportClause:
			clause = &children[i]
		}
	}
	if pathNode == nil {
		return ImportDecl{}, false, l.gap(node, "import without module specifier")
	}
	path, err := l.source.StringValue(*pathNode)
	if err != nil {
		return ImportDecl{}, false, err
	}
	if clause == nil {
		return ImportDecl{Path: path}, true, nil
	}
	if l.hasImmediateKind(*clause, TypeScriptKindTypeKeyword) {
		return ImportDecl{}, false, nil
	}

	clauseChildren, err := l.source.Children(clause.Index)
	if err != nil {
		return ImportDecl{}, false, err
	}
	var named *TypeScriptNode
	for i := range clauseChildren {
		switch clauseChildren[i].Kind {
		case TypeScriptKindIdentifier:
			return ImportDecl{}, false, l.gap(node, "default import")
		case TypeScriptKindNamespaceImport:
			return ImportDecl{}, false, l.gap(node, "namespace import")
		case TypeScriptKindNamedImports:
			named = &clauseChildren[i]
		}
	}
	if named == nil {
		return ImportDecl{}, false, l.gap(node, "import clause")
	}

	list, err := l.lastDirectNodeList(*named)
	if err != nil {
		return ImportDecl{}, false, err
	}
	if list == nil {
		return ImportDecl{Path: path}, true, nil
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return ImportDecl{}, false, err
	}
	specifiers := make([]ImportSpecifier, 0, len(items))
	runtimeSpecifierSeen := false
	for _, item := range items {
		if item.Kind != TypeScriptKindImportSpecifier {
			return ImportDecl{}, false, l.gap(item, "named import member")
		}
		if l.hasImmediateKind(item, TypeScriptKindTypeKeyword) {
			continue
		}
		runtimeSpecifierSeen = true
		identifiers, err := l.directChildrenOfKind(item, TypeScriptKindIdentifier)
		if err != nil {
			return ImportDecl{}, false, err
		}
		if len(identifiers) == 0 || len(identifiers) > 2 {
			return ImportDecl{}, false, l.gap(item, "import specifier")
		}
		imported, err := l.source.StringValue(identifiers[0])
		if err != nil {
			return ImportDecl{}, false, err
		}
		local := imported
		if len(identifiers) == 2 {
			local, err = l.source.StringValue(identifiers[1])
			if err != nil {
				return ImportDecl{}, false, err
			}
		}
		specifiers = append(specifiers, ImportSpecifier{Imported: imported, Local: local})
	}
	if len(items) > 0 && !runtimeSpecifierSeen {
		return ImportDecl{}, false, nil
	}
	return ImportDecl{Path: path, Specifiers: specifiers}, true, nil
}

func (l *typeScriptRuntimeLowerer) lowerVariableStatement(node TypeScriptNode) ([]Statement, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	var declarationList *TypeScriptNode
	for i := range children {
		if children[i].Kind == TypeScriptKindVariableDeclarationList {
			declarationList = &children[i]
			break
		}
	}
	if declarationList == nil {
		return nil, l.gap(node, "variable statement")
	}
	return l.lowerVariableDeclarationList(*declarationList, l.hasImmediateKind(node, TypeScriptKindExportKeyword))
}

func (l *typeScriptRuntimeLowerer) lowerVariableDeclarationList(node TypeScriptNode, exported bool) ([]Statement, error) {
	kind := "var"
	if node.Flags&typeScriptNodeFlagConst != 0 {
		kind = "const"
	} else if node.Flags&typeScriptNodeFlagLet != 0 {
		kind = "let"
	}
	list, err := l.lastDirectNodeList(node)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, l.gap(node, "variable declaration list")
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	statements := make([]Statement, 0, len(items))
	for _, item := range items {
		if item.Kind != TypeScriptKindVariableDeclaration {
			return nil, l.gap(item, "variable declaration")
		}
		nameNode, ok, err := l.firstDirectChildOfKind(item, TypeScriptKindIdentifier)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, l.gap(item, "destructuring variable declaration")
		}
		name, err := l.source.StringValue(nameNode)
		if err != nil {
			return nil, err
		}
		initializerNode, ok, err := l.lastRuntimeExpressionChild(item)
		if err != nil {
			return nil, err
		}
		if !ok || initializerNode.Index == nameNode.Index {
			if kind == "const" {
				return nil, l.gap(item, "constant declaration without initializer")
			}
			statements = append(statements, VarDecl{Name: name, Value: UndefinedLiteral{}, Kind: kind, Exported: exported})
			continue
		}
		value, err := l.lowerExpression(initializerNode)
		if err != nil {
			return nil, err
		}
		statements = append(statements, VarDecl{Name: name, Value: value, Kind: kind, Exported: exported})
	}
	return statements, nil
}

func (l *typeScriptRuntimeLowerer) lowerFunction(node TypeScriptNode) (FunctionDecl, bool, error) {
	nameNode, ok, err := l.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	if !ok {
		return FunctionDecl{}, false, l.gap(node, "anonymous function declaration")
	}
	name, err := l.source.StringValue(nameNode)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	if l.hasImmediateKind(node, TypeScriptKindAsteriskToken) {
		return FunctionDecl{}, false, l.gap(node, "generator function")
	}
	bodyNode, ok, err := l.firstDirectChildOfKind(node, TypeScriptKindBlock)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	if !ok {
		// TypeScript overload signatures have no runtime body.
		return FunctionDecl{}, false, nil
	}
	params, err := l.lowerParameters(node)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	body, err := l.lowerBlock(bodyNode)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	if l.hasImmediateKind(node, TypeScriptKindAsyncKeyword) {
		body = markNativeAsyncBody(body)
	}
	return FunctionDecl{
		Name:     name,
		Params:   params,
		Body:     body,
		Exported: l.hasImmediateKind(node, TypeScriptKindExportKeyword),
	}, true, nil
}

func (l *typeScriptRuntimeLowerer) lowerClass(node TypeScriptNode) (ClassDecl, error) {
	nameNode, ok, err := l.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
	if err != nil {
		return ClassDecl{}, err
	}
	if !ok {
		return ClassDecl{}, l.gap(node, "anonymous class declaration")
	}
	name, err := l.source.StringValue(nameNode)
	if err != nil {
		return ClassDecl{}, err
	}
	membersList, err := l.lastDirectNodeList(node)
	if err != nil {
		return ClassDecl{}, err
	}
	if membersList == nil {
		return ClassDecl{Name: name, Exported: l.hasImmediateKind(node, TypeScriptKindExportKeyword)}, nil
	}
	members, err := l.source.Children(membersList.Index)
	if err != nil {
		return ClassDecl{}, err
	}
	methods := make([]MethodDecl, 0, len(members))
	for _, member := range members {
		if member.Kind != TypeScriptKindMethodDeclaration {
			return ClassDecl{}, l.gap(member, "class member")
		}
		if !l.hasImmediateKind(member, TypeScriptKindStaticKeyword) {
			return ClassDecl{}, l.gap(member, "instance method")
		}
		method, err := l.lowerMethod(name, member)
		if err != nil {
			return ClassDecl{}, err
		}
		methods = append(methods, method)
	}
	return ClassDecl{
		Name:          name,
		StaticMethods: methods,
		Exported:      l.hasImmediateKind(node, TypeScriptKindExportKeyword),
	}, nil
}

func (l *typeScriptRuntimeLowerer) lowerMethod(className string, node TypeScriptNode) (MethodDecl, error) {
	if l.hasImmediateKind(node, TypeScriptKindAsteriskToken) {
		return MethodDecl{}, l.gap(node, "generator method")
	}
	nameNode, ok, err := l.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
	if err != nil {
		return MethodDecl{}, err
	}
	if !ok {
		return MethodDecl{}, l.gap(node, "computed method name")
	}
	name, err := l.source.StringValue(nameNode)
	if err != nil {
		return MethodDecl{}, err
	}
	bodyNode, ok, err := l.firstDirectChildOfKind(node, TypeScriptKindBlock)
	if err != nil {
		return MethodDecl{}, err
	}
	if !ok {
		return MethodDecl{}, l.gap(node, "method without body")
	}
	params, err := l.lowerParameters(node)
	if err != nil {
		return MethodDecl{}, err
	}
	body, err := l.lowerBlock(bodyNode)
	if err != nil {
		return MethodDecl{}, err
	}
	if l.hasImmediateKind(node, TypeScriptKindAsyncKeyword) {
		body = markNativeAsyncBody(body)
	}
	_ = className
	return MethodDecl{Name: name, Params: params, Body: body}, nil
}

func (l *typeScriptRuntimeLowerer) lowerParameters(node TypeScriptNode) ([]string, error) {
	list, err := l.lastDirectNodeList(node)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, nil
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	// The last direct NodeList of function-like nodes is the parameter list.
	// A non-empty list that is not made of Parameter nodes is therefore a
	// lowering gap rather than something Dou tries to reinterpret.
	for _, item := range items {
		if item.Kind != TypeScriptKindParameter {
			return nil, l.gap(*list, "parameter list")
		}
	}
	params := make([]string, 0, len(items))
	for _, parameter := range items {
		if l.hasImmediateKind(parameter, TypeScriptKindDotDotDotToken) {
			return nil, l.gap(parameter, "rest parameter")
		}
		nameNode, ok, err := l.firstDirectChildOfKind(parameter, TypeScriptKindIdentifier)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, l.gap(parameter, "destructuring parameter")
		}
		name, err := l.source.StringValue(nameNode)
		if err != nil {
			return nil, err
		}
		if name == "this" {
			continue
		}
		// Parameter initializers have runtime semantics not represented by the
		// current Dou function model.
		if initializer, ok, err := l.lastRuntimeExpressionChild(parameter); err != nil {
			return nil, err
		} else if ok && initializer.Index != nameNode.Index {
			return nil, l.gap(parameter, "parameter initializer")
		}
		params = append(params, name)
	}
	return params, nil
}

func (l *typeScriptRuntimeLowerer) lowerBlock(node TypeScriptNode) ([]Statement, error) {
	list, err := l.lastDirectNodeList(node)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return nil, nil
	}
	return l.lowerStatementList(*list)
}

func (l *typeScriptRuntimeLowerer) lowerStatementBody(node TypeScriptNode) ([]Statement, error) {
	if node.Kind == TypeScriptKindBlock {
		body, err := l.lowerBlock(node)
		if err != nil {
			return nil, err
		}
		return []Statement{BlockStmt{Body: body, Scope: true}}, nil
	}
	return l.lowerStatement(node)
}

func (l *typeScriptRuntimeLowerer) lowerIf(node TypeScriptNode) (IfStmt, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return IfStmt{}, err
	}
	var conditionNode *TypeScriptNode
	bodies := make([]TypeScriptNode, 0, 2)
	for i := range children {
		child := children[i]
		if conditionNode == nil && isTypeScriptRuntimeExpression(child.Kind) {
			conditionNode = &children[i]
			continue
		}
		if isTypeScriptRuntimeStatementBody(child.Kind) {
			bodies = append(bodies, child)
		}
	}
	if conditionNode == nil || len(bodies) == 0 || len(bodies) > 2 {
		return IfStmt{}, l.gap(node, "if statement")
	}
	condition, err := l.lowerExpression(*conditionNode)
	if err != nil {
		return IfStmt{}, err
	}
	thenBody, err := l.lowerStatementBody(bodies[0])
	if err != nil {
		return IfStmt{}, err
	}
	var elseBody []Statement
	if len(bodies) == 2 {
		elseBody, err = l.lowerStatementBody(bodies[1])
		if err != nil {
			return IfStmt{}, err
		}
	}
	return IfStmt{Condition: condition, Then: thenBody, Else: elseBody}, nil
}

func (l *typeScriptRuntimeLowerer) lowerWhile(node TypeScriptNode) (WhileStmt, error) {
	conditionNode, ok, err := l.firstRuntimeExpressionChild(node)
	if err != nil {
		return WhileStmt{}, err
	}
	if !ok {
		return WhileStmt{}, l.gap(node, "while condition")
	}
	children, err := l.source.Children(node.Index)
	if err != nil {
		return WhileStmt{}, err
	}
	var bodyNode *TypeScriptNode
	for i := range children {
		if isTypeScriptRuntimeStatementBody(children[i].Kind) {
			candidate := children[i]
			bodyNode = &candidate
		}
	}
	if bodyNode == nil {
		return WhileStmt{}, l.gap(node, "while body")
	}
	condition, err := l.lowerExpression(conditionNode)
	if err != nil {
		return WhileStmt{}, err
	}
	body, err := l.lowerStatementBody(*bodyNode)
	if err != nil {
		return WhileStmt{}, err
	}
	return WhileStmt{Condition: condition, Body: body}, nil
}

func (l *typeScriptRuntimeLowerer) lowerFor(node TypeScriptNode) (ForStmt, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return ForStmt{}, err
	}
	var declarationList *TypeScriptNode
	var bodyNode *TypeScriptNode
	expressions := make([]TypeScriptNode, 0, 3)
	for i := range children {
		child := children[i]
		switch {
		case child.Kind == TypeScriptKindVariableDeclarationList:
			candidate := child
			declarationList = &candidate
		case isTypeScriptRuntimeExpression(child.Kind):
			expressions = append(expressions, child)
		case isTypeScriptRuntimeStatementBody(child.Kind):
			candidate := child
			bodyNode = &candidate
		}
	}
	if bodyNode == nil {
		return ForStmt{}, l.gap(node, "for body")
	}

	var init []Statement
	var condition Expression = BoolLiteral{Value: true}
	var post Expression
	if declarationList != nil {
		init, err = l.lowerVariableDeclarationList(*declarationList, false)
		if err != nil {
			return ForStmt{}, err
		}
		switch len(expressions) {
		case 0:
		case 1:
			condition, err = l.lowerExpression(expressions[0])
		case 2:
			condition, err = l.lowerExpression(expressions[0])
			if err == nil {
				post, err = l.lowerExpression(expressions[1])
			}
		default:
			return ForStmt{}, l.gap(node, "for expression layout")
		}
	} else {
		switch len(expressions) {
		case 0:
		case 3:
			initializer, lowerErr := l.lowerExpression(expressions[0])
			if lowerErr != nil {
				return ForStmt{}, lowerErr
			}
			init = []Statement{ExprStmt{Expr: initializer}}
			condition, err = l.lowerExpression(expressions[1])
			if err == nil {
				post, err = l.lowerExpression(expressions[2])
			}
		default:
			return ForStmt{}, l.gap(node, "for expression layout")
		}
	}
	if err != nil {
		return ForStmt{}, err
	}
	body, err := l.lowerStatementBody(*bodyNode)
	if err != nil {
		return ForStmt{}, err
	}
	return ForStmt{Init: init, Condition: condition, Post: post, Body: body}, nil
}

func (l *typeScriptRuntimeLowerer) lowerTry(node TypeScriptNode) (TryCatchStmt, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return TryCatchStmt{}, err
	}
	var tryBlock *TypeScriptNode
	var catchClause *TypeScriptNode
	for i := range children {
		switch children[i].Kind {
		case TypeScriptKindBlock:
			if tryBlock == nil {
				tryBlock = &children[i]
			} else {
				return TryCatchStmt{}, l.gap(node, "finally block")
			}
		case TypeScriptKindCatchClause:
			catchClause = &children[i]
		}
	}
	if tryBlock == nil || catchClause == nil {
		return TryCatchStmt{}, l.gap(node, "try statement without catch")
	}
	tryBody, err := l.lowerBlock(*tryBlock)
	if err != nil {
		return TryCatchStmt{}, err
	}
	catchChildren, err := l.source.Children(catchClause.Index)
	if err != nil {
		return TryCatchStmt{}, err
	}
	catchName := "__dou_caught__"
	var catchBlock *TypeScriptNode
	for i := range catchChildren {
		switch catchChildren[i].Kind {
		case TypeScriptKindVariableDeclaration:
			nameNode, ok, err := l.firstDirectChildOfKind(catchChildren[i], TypeScriptKindIdentifier)
			if err != nil {
				return TryCatchStmt{}, err
			}
			if !ok {
				return TryCatchStmt{}, l.gap(catchChildren[i], "catch binding")
			}
			catchName, err = l.source.StringValue(nameNode)
			if err != nil {
				return TryCatchStmt{}, err
			}
		case TypeScriptKindBlock:
			catchBlock = &catchChildren[i]
		}
	}
	if catchBlock == nil {
		return TryCatchStmt{}, l.gap(*catchClause, "catch block")
	}
	catchBody, err := l.lowerBlock(*catchBlock)
	if err != nil {
		return TryCatchStmt{}, err
	}
	return TryCatchStmt{TryBody: tryBody, CatchName: catchName, CatchBody: catchBody}, nil
}

func (l *typeScriptRuntimeLowerer) lowerExpression(node TypeScriptNode) (Expression, error) {
	switch node.Kind {
	case TypeScriptKindNumericLiteral:
		text, err := l.source.StringValue(node)
		if err != nil {
			return nil, err
		}
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, fmt.Errorf("typescript lowering: numeric literal %q: %w", text, err)
		}
		return NumberLiteral{Value: value}, nil
	case TypeScriptKindStringLiteral:
		value, err := l.source.StringValue(node)
		if err != nil {
			return nil, err
		}
		return StringLiteral{Value: value}, nil
	case TypeScriptKindNoSubstitutionTemplateLiteral:
		value, err := l.source.StringValue(node)
		if err != nil {
			return nil, err
		}
		return TemplateLiteral{Parts: []TemplatePart{{Text: value}}}, nil
	case TypeScriptKindTrueKeyword:
		return BoolLiteral{Value: true}, nil
	case TypeScriptKindFalseKeyword:
		return BoolLiteral{Value: false}, nil
	case TypeScriptKindNullKeyword:
		return NullLiteral{}, nil
	case TypeScriptKindIdentifier:
		name, err := l.source.StringValue(node)
		if err != nil {
			return nil, err
		}
		if name == "undefined" {
			return UndefinedLiteral{}, nil
		}
		return Identifier{Name: name}, nil
	case TypeScriptKindArrayLiteralExpression:
		return l.lowerArray(node)
	case TypeScriptKindObjectLiteralExpression:
		return l.lowerObject(node)
	case TypeScriptKindTemplateExpression:
		return l.lowerTemplate(node)
	case TypeScriptKindBinaryExpression:
		return l.lowerBinary(node)
	case TypeScriptKindConditionalExpression:
		return l.lowerConditional(node)
	case TypeScriptKindTypeOfExpression:
		operand, ok, err := l.firstRuntimeExpressionChild(node)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, l.gap(node, "typeof operand")
		}
		value, err := l.lowerExpression(operand)
		if err != nil {
			return nil, err
		}
		return UnaryExpr{Op: "typeof", Value: value}, nil
	case TypeScriptKindPrefixUnaryExpression:
		return l.lowerPrefixUnary(node)
	case TypeScriptKindPostfixUnaryExpression:
		return l.lowerPostfixUnary(node)
	case TypeScriptKindPropertyAccessExpression:
		return l.lowerPropertyAccess(node)
	case TypeScriptKindElementAccessExpression:
		return l.lowerElementAccess(node)
	case TypeScriptKindCallExpression:
		return l.lowerCall(node)
	case TypeScriptKindNewExpression:
		return l.lowerNew(node)
	case TypeScriptKindParenthesizedExpression,
		TypeScriptKindTypeAssertionExpression,
		TypeScriptKindAsExpression,
		TypeScriptKindNonNullExpression,
		TypeScriptKindSatisfiesExpression:
		inner, ok, err := l.firstRuntimeExpressionChild(node)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, l.gap(node, "runtime expression wrapper")
		}
		return l.lowerExpression(inner)
	case TypeScriptKindAwaitExpression:
		inner, ok, err := l.firstRuntimeExpressionChild(node)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, l.gap(node, "await operand")
		}
		value, err := l.lowerExpression(inner)
		if err != nil {
			return nil, err
		}
		return nativeAwaitExpression(value), nil
	case TypeScriptKindArrowFunction:
		return l.lowerArrow(node)
	case TypeScriptKindOmittedExpression:
		return UndefinedLiteral{}, nil
	default:
		return nil, l.gap(node, "expression")
	}
}

func (l *typeScriptRuntimeLowerer) lowerArray(node TypeScriptNode) (Expression, error) {
	list, err := l.lastDirectNodeList(node)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return ArrayLiteral{}, nil
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	elements := make([]Expression, 0, len(items))
	for _, item := range items {
		value, err := l.lowerExpression(item)
		if err != nil {
			return nil, err
		}
		elements = append(elements, value)
	}
	return ArrayLiteral{Elements: elements}, nil
}

func (l *typeScriptRuntimeLowerer) lowerObject(node TypeScriptNode) (Expression, error) {
	list, err := l.lastDirectNodeList(node)
	if err != nil {
		return nil, err
	}
	if list == nil {
		return ObjectLiteral{}, nil
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	properties := make([]ObjectProperty, 0, len(items))
	for _, item := range items {
		switch item.Kind {
		case TypeScriptKindPropertyAssignment:
			children, err := l.source.Children(item.Index)
			if err != nil {
				return nil, err
			}
			if len(children) < 2 {
				return nil, l.gap(item, "object property")
			}
			name, err := l.propertyName(children[0])
			if err != nil {
				return nil, err
			}
			initializer, ok, err := l.lastRuntimeExpressionChild(item)
			if err != nil {
				return nil, err
			}
			if !ok || initializer.Index == children[0].Index {
				return nil, l.gap(item, "object property initializer")
			}
			value, err := l.lowerExpression(initializer)
			if err != nil {
				return nil, err
			}
			properties = append(properties, ObjectProperty{Name: name, Value: value})
		case TypeScriptKindShorthandPropertyAssignment:
			nameNode, ok, err := l.firstDirectChildOfKind(item, TypeScriptKindIdentifier)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, l.gap(item, "shorthand object property")
			}
			name, err := l.source.StringValue(nameNode)
			if err != nil {
				return nil, err
			}
			properties = append(properties, ObjectProperty{Name: name, Value: Identifier{Name: name}})
		default:
			return nil, l.gap(item, "object literal member")
		}
	}
	return ObjectLiteral{Properties: properties}, nil
}

func (l *typeScriptRuntimeLowerer) lowerTemplate(node TypeScriptNode) (Expression, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	var head *TypeScriptNode
	var spans *TypeScriptNode
	for i := range children {
		switch children[i].Kind {
		case TypeScriptKindTemplateHead:
			head = &children[i]
		case TypeScriptKindNodeList:
			spans = &children[i]
		}
	}
	if head == nil || spans == nil {
		return nil, l.gap(node, "template expression")
	}
	headText, err := l.source.StringValue(*head)
	if err != nil {
		return nil, err
	}
	parts := []TemplatePart{{Text: headText}}
	spanItems, err := l.source.Children(spans.Index)
	if err != nil {
		return nil, err
	}
	for _, span := range spanItems {
		if span.Kind != TypeScriptKindTemplateSpan {
			return nil, l.gap(span, "template span")
		}
		spanChildren, err := l.source.Children(span.Index)
		if err != nil {
			return nil, err
		}
		var expressionNode *TypeScriptNode
		var literalNode *TypeScriptNode
		for i := range spanChildren {
			if expressionNode == nil && isTypeScriptRuntimeExpression(spanChildren[i].Kind) {
				expressionNode = &spanChildren[i]
			}
			if spanChildren[i].Kind == TypeScriptKindTemplateMiddle || spanChildren[i].Kind == TypeScriptKindTemplateTail {
				literalNode = &spanChildren[i]
			}
		}
		if expressionNode == nil || literalNode == nil {
			return nil, l.gap(span, "template span")
		}
		value, err := l.lowerExpression(*expressionNode)
		if err != nil {
			return nil, err
		}
		literal, err := l.source.StringValue(*literalNode)
		if err != nil {
			return nil, err
		}
		parts = append(parts, TemplatePart{Expr: value}, TemplatePart{Text: literal})
	}
	return TemplateLiteral{Parts: parts}, nil
}

func (l *typeScriptRuntimeLowerer) lowerBinary(node TypeScriptNode) (Expression, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	operatorIndex := -1
	operator := ""
	for i, child := range children {
		if op, ok := typeScriptBinaryOperator(child.Kind); ok {
			operatorIndex = i
			operator = op
			break
		}
	}
	if operatorIndex < 0 {
		return nil, l.gap(node, "binary operator")
	}
	var leftNode, rightNode *TypeScriptNode
	for i := operatorIndex - 1; i >= 0; i-- {
		if isTypeScriptRuntimeExpression(children[i].Kind) {
			leftNode = &children[i]
			break
		}
	}
	for i := operatorIndex + 1; i < len(children); i++ {
		if isTypeScriptRuntimeExpression(children[i].Kind) {
			rightNode = &children[i]
			break
		}
	}
	if leftNode == nil || rightNode == nil {
		return nil, l.gap(node, "binary operands")
	}
	left, err := l.lowerExpression(*leftNode)
	if err != nil {
		return nil, err
	}
	right, err := l.lowerExpression(*rightNode)
	if err != nil {
		return nil, err
	}
	if operator == "=" {
		switch left.(type) {
		case Identifier, MemberExpr, IndexExpr:
			return AssignmentExpr{Target: left, Value: right}, nil
		default:
			return nil, l.gap(node, "assignment target")
		}
	}
	return BinaryExpr{Op: operator, Left: left, Right: right}, nil
}

func (l *typeScriptRuntimeLowerer) lowerConditional(node TypeScriptNode) (Expression, error) {
	children, err := l.runtimeExpressionChildren(node)
	if err != nil {
		return nil, err
	}
	if len(children) != 3 {
		return nil, l.gap(node, "conditional expression")
	}
	condition, err := l.lowerExpression(children[0])
	if err != nil {
		return nil, err
	}
	thenValue, err := l.lowerExpression(children[1])
	if err != nil {
		return nil, err
	}
	elseValue, err := l.lowerExpression(children[2])
	if err != nil {
		return nil, err
	}
	return ConditionalExpr{Condition: condition, Then: thenValue, Else: elseValue}, nil
}

func (l *typeScriptRuntimeLowerer) lowerPrefixUnary(node TypeScriptNode) (Expression, error) {
	operandNode, ok, err := l.firstRuntimeExpressionChild(node)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, l.gap(node, "prefix unary operand")
	}
	operand, err := l.lowerExpression(operandNode)
	if err != nil {
		return nil, err
	}
	text, err := l.source.FullText(node)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	switch {
	case strings.HasPrefix(text, "++"):
		return UpdateExpr{Target: operand, Delta: 1, Prefix: true}, nil
	case strings.HasPrefix(text, "--"):
		return UpdateExpr{Target: operand, Delta: -1, Prefix: true}, nil
	case strings.HasPrefix(text, "!"):
		return UnaryExpr{Op: "!", Value: operand}, nil
	case strings.HasPrefix(text, "-"):
		return UnaryExpr{Op: "-", Value: operand}, nil
	default:
		return nil, l.gap(node, "prefix unary operator")
	}
}

func (l *typeScriptRuntimeLowerer) lowerPostfixUnary(node TypeScriptNode) (Expression, error) {
	operandNode, ok, err := l.firstRuntimeExpressionChild(node)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, l.gap(node, "postfix unary operand")
	}
	operand, err := l.lowerExpression(operandNode)
	if err != nil {
		return nil, err
	}
	text, err := l.source.FullText(node)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	switch {
	case strings.HasSuffix(text, "++"):
		return UpdateExpr{Target: operand, Delta: 1}, nil
	case strings.HasSuffix(text, "--"):
		return UpdateExpr{Target: operand, Delta: -1}, nil
	default:
		return nil, l.gap(node, "postfix unary operator")
	}
}

func (l *typeScriptRuntimeLowerer) lowerPropertyAccess(node TypeScriptNode) (Expression, error) {
	if l.hasImmediateKind(node, TypeScriptKindQuestionDotToken) {
		return nil, l.gap(node, "optional property access")
	}
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	if len(children) < 2 || !isTypeScriptRuntimeExpression(children[0].Kind) {
		return nil, l.gap(node, "property access")
	}
	object, err := l.lowerExpression(children[0])
	if err != nil {
		return nil, err
	}
	var nameNode *TypeScriptNode
	for i := len(children) - 1; i >= 1; i-- {
		if children[i].Kind == TypeScriptKindIdentifier {
			nameNode = &children[i]
			break
		}
	}
	if nameNode == nil {
		return nil, l.gap(node, "property name")
	}
	property, err := l.source.StringValue(*nameNode)
	if err != nil {
		return nil, err
	}
	return MemberExpr{Object: object, Property: property}, nil
}

func (l *typeScriptRuntimeLowerer) lowerElementAccess(node TypeScriptNode) (Expression, error) {
	if l.hasImmediateKind(node, TypeScriptKindQuestionDotToken) {
		return nil, l.gap(node, "optional element access")
	}
	children, err := l.runtimeExpressionChildren(node)
	if err != nil {
		return nil, err
	}
	if len(children) != 2 {
		return nil, l.gap(node, "element access")
	}
	object, err := l.lowerExpression(children[0])
	if err != nil {
		return nil, err
	}
	index, err := l.lowerExpression(children[1])
	if err != nil {
		return nil, err
	}
	return IndexExpr{Object: object, Index: index}, nil
}

func (l *typeScriptRuntimeLowerer) lowerCall(node TypeScriptNode) (Expression, error) {
	if l.hasImmediateKind(node, TypeScriptKindQuestionDotToken) {
		return nil, l.gap(node, "optional call")
	}
	calleeNode, ok, err := l.firstRuntimeExpressionChild(node)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, l.gap(node, "call target")
	}
	callee, err := l.lowerExpression(calleeNode)
	if err != nil {
		return nil, err
	}
	args, err := l.lowerArgumentList(node)
	if err != nil {
		return nil, err
	}
	return CallExpr{Callee: callee, Args: args}, nil
}

func (l *typeScriptRuntimeLowerer) lowerNew(node TypeScriptNode) (Expression, error) {
	calleeNode, ok, err := l.firstRuntimeExpressionChild(node)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, l.gap(node, "new target")
	}
	callee, err := l.lowerExpression(calleeNode)
	if err != nil {
		return nil, err
	}
	args, err := l.lowerArgumentList(node)
	if err != nil {
		return nil, err
	}
	return NewExpr{Callee: callee, Args: args}, nil
}

func (l *typeScriptRuntimeLowerer) lowerArgumentList(node TypeScriptNode) ([]Expression, error) {
	lists, err := l.directChildrenOfKind(node, TypeScriptKindNodeList)
	if err != nil {
		return nil, err
	}
	if len(lists) == 0 {
		return nil, nil
	}
	// Type arguments, when present, precede runtime arguments. The last direct
	// NodeList is therefore the argument list in the official AST.
	list := lists[len(lists)-1]
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	args := make([]Expression, 0, len(items))
	for _, item := range items {
		if !isTypeScriptRuntimeExpression(item.Kind) {
			// A last list containing types means this NewExpression has no
			// parenthesized argument list.
			return nil, nil
		}
		value, err := l.lowerExpression(item)
		if err != nil {
			return nil, err
		}
		args = append(args, value)
	}
	return args, nil
}

func (l *typeScriptRuntimeLowerer) lowerArrow(node TypeScriptNode) (Expression, error) {
	params, err := l.lowerParameters(node)
	if err != nil {
		return nil, err
	}
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	var body []Statement
	for i := len(children) - 1; i >= 0; i-- {
		if children[i].Kind == TypeScriptKindBlock {
			body, err = l.lowerBlock(children[i])
			if err != nil {
				return nil, err
			}
			break
		}
		if isTypeScriptRuntimeExpression(children[i].Kind) {
			value, err := l.lowerExpression(children[i])
			if err != nil {
				return nil, err
			}
			body = []Statement{ReturnStmt{Value: value}}
			break
		}
	}
	if body == nil {
		return nil, l.gap(node, "arrow body")
	}
	if l.hasImmediateKind(node, TypeScriptKindAsyncKeyword) {
		body = markNativeAsyncBody(body)
	}
	return ArrowFunction{Params: params, Body: body}, nil
}

func markNativeAsyncBody(body []Statement) []Statement {
	marker := ExprStmt{Expr: Identifier{Name: nativeAsyncMarker}}
	result := make([]Statement, 0, len(body)+1)
	result = append(result, marker)
	result = append(result, body...)
	return result
}

func typeScriptBinaryOperator(kind TypeScriptSyntaxKind) (string, bool) {
	switch kind {
	case TypeScriptKindEqualsEqualsToken:
		return "==", true
	case TypeScriptKindExclamationEqualsToken:
		return "!=", true
	case TypeScriptKindAsteriskAsteriskToken:
		return "**", true
	case TypeScriptKindLessThanLessThanToken:
		return "<<", true
	case TypeScriptKindGreaterThanGreaterThanToken:
		return ">>", true
	case TypeScriptKindGreaterThanGreaterThanGreaterThanToken:
		return ">>>", true
	case TypeScriptKindAmpersandToken:
		return "&", true
	case TypeScriptKindBarToken:
		return "|", true
	case TypeScriptKindCaretToken:
		return "^", true
	case TypeScriptKindInKeyword:
		return "in", true

	case TypeScriptKindPlusToken:
		return "+", true
	case TypeScriptKindMinusToken:
		return "-", true
	case TypeScriptKindAsteriskToken:
		return "*", true
	case TypeScriptKindSlashToken:
		return "/", true
	case TypeScriptKindPercentToken:
		return "%", true
	case TypeScriptKindLessThanToken:
		return "<", true
	case TypeScriptKindLessThanEqualsToken:
		return "<=", true
	case TypeScriptKindGreaterThanToken:
		return ">", true
	case TypeScriptKindGreaterThanEqualsToken:
		return ">=", true
	case TypeScriptKindEqualsEqualsEqualsToken:
		return "===", true
	case TypeScriptKindExclamationEqualsEqualsToken:
		return "!==", true
	case TypeScriptKindAmpersandAmpersandToken:
		return "&&", true
	case TypeScriptKindBarBarToken:
		return "||", true
	case TypeScriptKindInstanceOfKeyword:
		return "instanceof", true
	case TypeScriptKindEqualsToken:
		return "=", true
	default:
		return "", false
	}
}

func isTypeScriptRuntimeExpression(kind TypeScriptSyntaxKind) bool {
	switch kind {
	case TypeScriptKindNumericLiteral,
		TypeScriptKindStringLiteral,
		TypeScriptKindNoSubstitutionTemplateLiteral,
		TypeScriptKindIdentifier,
		TypeScriptKindFalseKeyword,
		TypeScriptKindNullKeyword,
		TypeScriptKindTrueKeyword,
		TypeScriptKindArrayLiteralExpression,
		TypeScriptKindObjectLiteralExpression,
		TypeScriptKindPropertyAccessExpression,
		TypeScriptKindElementAccessExpression,
		TypeScriptKindCallExpression,
		TypeScriptKindNewExpression,
		TypeScriptKindTypeAssertionExpression,
		TypeScriptKindParenthesizedExpression,
		TypeScriptKindArrowFunction,
		TypeScriptKindTypeOfExpression,
		TypeScriptKindAwaitExpression,
		TypeScriptKindPrefixUnaryExpression,
		TypeScriptKindPostfixUnaryExpression,
		TypeScriptKindBinaryExpression,
		TypeScriptKindConditionalExpression,
		TypeScriptKindTemplateExpression,
		TypeScriptKindOmittedExpression,
		TypeScriptKindAsExpression,
		TypeScriptKindNonNullExpression,
		TypeScriptKindSatisfiesExpression:
		return true
	default:
		return false
	}
}

func isTypeScriptRuntimeStatementBody(kind TypeScriptSyntaxKind) bool {
	switch kind {
	case TypeScriptKindBlock,
		TypeScriptKindEmptyStatement,
		TypeScriptKindVariableStatement,
		TypeScriptKindExpressionStatement,
		TypeScriptKindIfStatement,
		TypeScriptKindDoStatement,
		TypeScriptKindWhileStatement,
		TypeScriptKindForStatement,
		TypeScriptKindForInStatement,
		TypeScriptKindForOfStatement,
		TypeScriptKindContinueStatement,
		TypeScriptKindBreakStatement,
		TypeScriptKindReturnStatement,
		TypeScriptKindSwitchStatement,
		TypeScriptKindThrowStatement,
		TypeScriptKindTryStatement,
		TypeScriptKindFunctionDeclaration,
		TypeScriptKindClassDeclaration:
		return true
	default:
		return false
	}
}

func (l *typeScriptRuntimeLowerer) propertyName(node TypeScriptNode) (string, error) {
	switch node.Kind {
	case TypeScriptKindIdentifier, TypeScriptKindStringLiteral, TypeScriptKindNumericLiteral:
		return l.source.StringValue(node)
	default:
		return "", l.gap(node, "property name")
	}
}

func (l *typeScriptRuntimeLowerer) hasImmediateKind(node TypeScriptNode, kind TypeScriptSyntaxKind) bool {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return false
	}
	for _, child := range children {
		if child.Kind == kind {
			return true
		}
		if child.Kind != TypeScriptKindNodeList {
			continue
		}
		items, err := l.source.Children(child.Index)
		if err != nil {
			continue
		}
		for _, item := range items {
			if item.Kind == kind {
				return true
			}
		}
	}
	return false
}

func (l *typeScriptRuntimeLowerer) firstDirectChildOfKind(node TypeScriptNode, kind TypeScriptSyntaxKind) (TypeScriptNode, bool, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return TypeScriptNode{}, false, err
	}
	for _, child := range children {
		if child.Kind == kind {
			return child, true, nil
		}
	}
	return TypeScriptNode{}, false, nil
}

func (l *typeScriptRuntimeLowerer) directChildrenOfKind(node TypeScriptNode, kind TypeScriptSyntaxKind) ([]TypeScriptNode, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	result := make([]TypeScriptNode, 0, len(children))
	for _, child := range children {
		if child.Kind == kind {
			result = append(result, child)
		}
	}
	return result, nil
}

func (l *typeScriptRuntimeLowerer) lastDirectNodeList(node TypeScriptNode) (*TypeScriptNode, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	for i := len(children) - 1; i >= 0; i-- {
		if children[i].Kind == TypeScriptKindNodeList {
			result := children[i]
			return &result, nil
		}
	}
	return nil, nil
}

func (l *typeScriptRuntimeLowerer) runtimeExpressionChildren(node TypeScriptNode) ([]TypeScriptNode, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	result := make([]TypeScriptNode, 0, len(children))
	for _, child := range children {
		if isTypeScriptRuntimeExpression(child.Kind) {
			result = append(result, child)
		}
	}
	return result, nil
}

func (l *typeScriptRuntimeLowerer) firstRuntimeExpressionChild(node TypeScriptNode) (TypeScriptNode, bool, error) {
	children, err := l.runtimeExpressionChildren(node)
	if err != nil {
		return TypeScriptNode{}, false, err
	}
	if len(children) == 0 {
		return TypeScriptNode{}, false, nil
	}
	return children[0], true, nil
}

func (l *typeScriptRuntimeLowerer) lastRuntimeExpressionChild(node TypeScriptNode) (TypeScriptNode, bool, error) {
	children, err := l.runtimeExpressionChildren(node)
	if err != nil {
		return TypeScriptNode{}, false, err
	}
	if len(children) == 0 {
		return TypeScriptNode{}, false, nil
	}
	return children[len(children)-1], true, nil
}

func (l *typeScriptRuntimeLowerer) gap(node TypeScriptNode, category string) error {
	text, err := l.source.FullText(node)
	if err != nil {
		text = ""
	}
	text = strings.TrimSpace(text)
	if len(text) > 120 {
		text = text[:120] + "..."
	}
	return fmt.Errorf(
		"typescript lowering gap: unsupported %s kind %d at node %d (%q)",
		category,
		node.Kind,
		node.Index,
		text,
	)
}
