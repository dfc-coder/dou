package frontend

import (
	"fmt"
	"strconv"
	"strings"
)

// LowerCompleteTypeScriptSourceFile is the production completeness lowerer.
// It consumes only Microsoft's pinned official AST and normalizes rich
// TypeScript/ECMAScript syntax onto Dou's small semantic core.
func LowerCompleteTypeScriptSourceFile(source *TypeScriptSourceFile) (NativeProgram, error) {
	if source == nil || source.Root <= 0 || source.Root >= len(source.Nodes) {
		return NativeProgram{}, fmt.Errorf("typescript lowering: invalid SourceFile")
	}
	root := source.Nodes[source.Root]
	if root.Kind != TypeScriptKindSourceFile {
		return NativeProgram{}, fmt.Errorf("typescript lowering: root kind %d is not SourceFile", root.Kind)
	}
	base := &typeScriptRuntimeLowerer{source: source}
	lowerer := &completeTypeScriptLowerer{
		source:      source,
		base:        base,
		classNames:  make(map[string]struct{}),
		dynamicSeen: make(map[string]string),
	}
	list, err := base.lastDirectNodeList(root)
	if err != nil {
		return NativeProgram{}, err
	}
	if list == nil {
		return NativeProgram{}, nil
	}
	items, err := source.Children(list.Index)
	if err != nil {
		return NativeProgram{}, err
	}
	// Class names are collected before lowering so `new C()` works even when a
	// declaration appears later in the source file.
	for _, item := range items {
		if item.Kind != TypeScriptKindClassDeclaration {
			continue
		}
		nameNode, ok, err := base.firstDirectChildOfKind(item, TypeScriptKindIdentifier)
		if err != nil || !ok {
			continue
		}
		name, err := source.StringValue(nameNode)
		if err == nil {
			lowerer.classNames[name] = struct{}{}
		}
	}
	statements, err := lowerer.lowerStatementItems(items)
	if err != nil {
		return NativeProgram{}, err
	}
	if len(lowerer.syntheticImports) > 0 {
		all := make([]Statement, 0, len(lowerer.syntheticImports)+len(statements))
		for _, imp := range lowerer.syntheticImports {
			all = append(all, imp)
		}
		all = append(all, statements...)
		statements = all
	}
	return NativeProgram{Statements: statements}, nil
}

type completeTypeScriptLowerer struct {
	source              *TypeScriptSourceFile
	base                *typeScriptRuntimeLowerer
	temp                int
	classNames          map[string]struct{}
	syntheticImports    []ImportDecl
	dynamicSeen         map[string]string
	derivedCtor         bool
	className           string
	staticMember        bool
	staticField         bool
	classOverride       string
	classDisplayName    string
	classDisplayNameSet bool
}

func (l *completeTypeScriptLowerer) child() *completeTypeScriptLowerer {
	return &completeTypeScriptLowerer{
		source:              l.source,
		base:                l.base,
		temp:                l.temp,
		classNames:          l.classNames,
		syntheticImports:    l.syntheticImports,
		dynamicSeen:         l.dynamicSeen,
		derivedCtor:         l.derivedCtor,
		className:           l.className,
		staticMember:        l.staticMember,
		staticField:         l.staticField,
		classOverride:       l.classOverride,
		classDisplayName:    l.classDisplayName,
		classDisplayNameSet: l.classDisplayNameSet,
	}
}

func (l *completeTypeScriptLowerer) sync(child *completeTypeScriptLowerer) {
	l.temp = child.temp
	l.syntheticImports = child.syntheticImports
	l.dynamicSeen = child.dynamicSeen
}

func (l *completeTypeScriptLowerer) tmp(prefix string) string {
	l.temp++
	return fmt.Sprintf("__dou_%s_%d", prefix, l.temp)
}

func (l *completeTypeScriptLowerer) lowerStatementItems(items []TypeScriptNode) ([]Statement, error) {
	out := make([]Statement, 0, len(items))
	for _, item := range items {
		statements, err := l.lowerStatement(item)
		if err != nil {
			return nil, err
		}
		out = append(out, statements...)
	}
	return out, nil
}

func (l *completeTypeScriptLowerer) lowerStatement(node TypeScriptNode) ([]Statement, error) {
	switch node.Kind {
	case TypeScriptKindEmptyStatement, TypeScriptKindInterfaceDeclaration, TypeScriptKindTypeAliasDeclaration:
		return nil, nil
	case TypeScriptKindImportDeclaration:
		imp, ok, err := l.lowerImport(node)
		if err != nil || !ok {
			return nil, err
		}
		return []Statement{imp}, nil
	case TypeScriptKindExportDeclaration:
		return l.lowerExportDeclaration(node)
	case TypeScriptKindExportAssignment:
		return l.lowerExportAssignment(node)
	case TypeScriptKindEnumDeclaration:
		return l.lowerEnum(node)
	case TypeScriptKindVariableStatement:
		return l.lowerVariableStatement(node)
	case TypeScriptKindBlock:
		body, err := l.lowerBlock(node)
		return oneStatement(BlockStmt{Body: body}, err)
	case TypeScriptKindFunctionDeclaration:
		stmt, ok, err := l.lowerFunction(node)
		if err != nil || !ok {
			return nil, err
		}
		return []Statement{stmt}, nil
	case TypeScriptKindClassDeclaration:
		return l.lowerClass(node)
	case TypeScriptKindIfStatement:
		stmt, err := l.lowerIf(node)
		return oneStatement(stmt, err)
	case TypeScriptKindWhileStatement:
		stmt, err := l.lowerWhile(node)
		return oneStatement(stmt, err)
	case TypeScriptKindDoStatement:
		return l.lowerDoStatement(node)
	case TypeScriptKindForStatement:
		stmt, err := l.lowerFor(node)
		return oneStatement(stmt, err)
	case TypeScriptKindForInStatement:
		return l.lowerForEachStatement(node, false)
	case TypeScriptKindForOfStatement:
		return l.lowerForEachStatement(node, true)
	case TypeScriptKindSwitchStatement:
		return l.lowerSwitch(node)
	case TypeScriptKindBreakStatement:
		if l.base.hasImmediateKind(node, TypeScriptKindIdentifier) {
			return nil, l.base.gap(node, "labeled break")
		}
		return []Statement{BreakStmt{}}, nil
	case TypeScriptKindContinueStatement:
		if l.base.hasImmediateKind(node, TypeScriptKindIdentifier) {
			return nil, l.base.gap(node, "labeled continue")
		}
		return []Statement{ContinueStmt{}}, nil
	case TypeScriptKindReturnStatement:
		value := Expression(UndefinedLiteral{})
		child, ok, err := l.firstExpressionChild(node)
		if err != nil {
			return nil, err
		}
		if ok {
			value, err = l.lowerExpression(child)
			if err != nil {
				return nil, err
			}
		}
		return []Statement{ReturnStmt{Value: value}}, nil
	case TypeScriptKindThrowStatement:
		child, ok, err := l.firstExpressionChild(node)
		if err != nil || !ok {
			if err == nil {
				err = l.base.gap(node, "throw without expression")
			}
			return nil, err
		}
		value, err := l.lowerExpression(child)
		if err != nil {
			return nil, err
		}
		return []Statement{ThrowStmt{Value: value}}, nil
	case TypeScriptKindTryStatement:
		stmt, err := l.lowerTry(node)
		return oneStatement(stmt, err)
	case TypeScriptKindExpressionStatement:
		child, ok, err := l.firstExpressionChild(node)
		if err != nil || !ok {
			if err == nil {
				err = l.base.gap(node, "expression statement")
			}
			return nil, err
		}
		value, err := l.lowerExpression(child)
		if err != nil {
			return nil, err
		}
		return []Statement{ExprStmt{Expr: value}}, nil
	default:
		return nil, l.base.gap(node, "statement")
	}
}

func oneStatement(stmt Statement, err error) ([]Statement, error) {
	if err != nil {
		return nil, err
	}
	return []Statement{stmt}, nil
}

func (l *completeTypeScriptLowerer) lowerImport(node TypeScriptNode) (ImportDecl, bool, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return ImportDecl{}, false, err
	}
	var pathNode, clause *TypeScriptNode
	for i := range children {
		switch children[i].Kind {
		case TypeScriptKindStringLiteral:
			pathNode = &children[i]
		case TypeScriptKindImportClause:
			clause = &children[i]
		}
	}
	if pathNode == nil {
		return ImportDecl{}, false, l.base.gap(node, "import module specifier")
	}
	path, err := l.source.StringValue(*pathNode)
	if err != nil {
		return ImportDecl{}, false, err
	}
	if clause == nil {
		return ImportDecl{Path: path}, true, nil
	}
	if clause.Data&0x01000000 != 0 { // pinned AST ImportClause isTypeOnly bit
		return ImportDecl{}, false, nil
	}
	children, err = l.source.Children(clause.Index)
	if err != nil {
		return ImportDecl{}, false, err
	}
	specifiers := make([]ImportSpecifier, 0, 4)
	typeOnly := false
	for _, child := range children {
		switch child.Kind {
		case TypeScriptKindIdentifier:
			name, err := l.source.StringValue(child)
			if err != nil {
				return ImportDecl{}, false, err
			}
			specifiers = append(specifiers, ImportSpecifier{Imported: "default", Local: name})
		case TypeScriptKindNamespaceImport:
			nameNode, ok, err := l.base.firstDirectChildOfKind(child, TypeScriptKindIdentifier)
			if err != nil || !ok {
				if err == nil {
					err = l.base.gap(child, "namespace import")
				}
				return ImportDecl{}, false, err
			}
			name, err := l.source.StringValue(nameNode)
			if err != nil {
				return ImportDecl{}, false, err
			}
			specifiers = append(specifiers, ImportSpecifier{Imported: "*", Local: name})
		case TypeScriptKindNamedImports:
			list, err := l.base.lastDirectNodeList(child)
			if err != nil {
				return ImportDecl{}, false, err
			}
			if list == nil {
				continue
			}
			items, err := l.source.Children(list.Index)
			if err != nil {
				return ImportDecl{}, false, err
			}
			for _, item := range items {
				if item.Kind == TypeScriptKindImportSpecifier && item.Data&0x01000000 != 0 {
					typeOnly = true
					continue
				}
				if item.Kind != TypeScriptKindImportSpecifier {
					continue
				}
				ids, err := l.base.directChildrenOfKind(item, TypeScriptKindIdentifier)
				if err != nil || len(ids) == 0 || len(ids) > 2 {
					if err == nil {
						err = l.base.gap(item, "import specifier")
					}
					return ImportDecl{}, false, err
				}
				imported, err := l.source.StringValue(ids[0])
				if err != nil {
					return ImportDecl{}, false, err
				}
				local := imported
				if len(ids) == 2 {
					local, err = l.source.StringValue(ids[1])
					if err != nil {
						return ImportDecl{}, false, err
					}
				}
				specifiers = append(specifiers, ImportSpecifier{Imported: imported, Local: local})
			}
		}
	}
	if typeOnly && len(specifiers) == 0 {
		return ImportDecl{}, false, nil
	}
	return ImportDecl{Path: path, Specifiers: specifiers}, true, nil
}

func (l *completeTypeScriptLowerer) lowerExportDeclaration(node TypeScriptNode) ([]Statement, error) {
	if node.Data&0x01000000 != 0 {
		return nil, nil
	}
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	var named, pathNode *TypeScriptNode
	for i := range children {
		switch children[i].Kind {
		case TypeScriptKindNamedExports:
			named = &children[i]
		case TypeScriptKindStringLiteral:
			pathNode = &children[i]
		}
	}
	if named == nil {
		if pathNode == nil {
			return nil, l.base.gap(node, "export declaration")
		}
		path, err := l.source.StringValue(*pathNode)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if child.Kind == TypeScriptKindNamespaceExport {
				id, ok, err := l.base.firstDirectChildOfKind(child, TypeScriptKindIdentifier)
				if err != nil || !ok {
					return nil, l.base.gap(child, "namespace export")
				}
				name, err := l.source.StringValue(id)
				if err != nil {
					return nil, err
				}
				local := l.tmp("reexport_namespace")
				return []Statement{ImportDecl{Path: path, Specifiers: []ImportSpecifier{{Imported: "*", Local: local}}}, ExportAliasDecl{Local: local, Exported: name}}, nil
			}
		}
		return []Statement{ExportStarDecl{Path: path}}, nil
	}
	list, err := l.base.lastDirectNodeList(*named)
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
	path := ""
	if pathNode != nil {
		path, err = l.source.StringValue(*pathNode)
		if err != nil {
			return nil, err
		}
	}
	out := make([]Statement, 0, len(items)*2)
	for _, item := range items {
		if item.Kind != TypeScriptKindExportSpecifier || item.Data&0x01000000 != 0 {
			continue
		}
		ids, err := l.base.directChildrenOfKind(item, TypeScriptKindIdentifier)
		if err != nil || len(ids) == 0 || len(ids) > 2 {
			if err == nil {
				err = l.base.gap(item, "export specifier")
			}
			return nil, err
		}
		local, err := l.source.StringValue(ids[0])
		if err != nil {
			return nil, err
		}
		exported := local
		if len(ids) == 2 {
			exported, err = l.source.StringValue(ids[1])
			if err != nil {
				return nil, err
			}
		}
		if path != "" {
			hidden := l.tmp("reexport")
			out = append(out, ImportDecl{Path: path, Specifiers: []ImportSpecifier{{Imported: local, Local: hidden}}})
			local = hidden
		}
		out = append(out, ExportAliasDecl{Local: local, Exported: exported})
	}
	return out, nil
}

func (l *completeTypeScriptLowerer) lowerExportAssignment(node TypeScriptNode) ([]Statement, error) {
	child, ok, err := l.firstExpressionChild(node)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "default export")
		}
		return nil, err
	}
	value, err := l.lowerExpression(child)
	if err != nil {
		return nil, err
	}
	name := l.tmp("default_export")
	return []Statement{
		VarDecl{Name: name, Value: value},
		ExportAliasDecl{Local: name, Exported: "default"},
	}, nil
}

func (l *completeTypeScriptLowerer) lowerVariableStatement(node TypeScriptNode) ([]Statement, error) {
	list, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindVariableDeclarationList)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "variable statement")
		}
		return nil, err
	}
	return l.lowerVariableDeclarationList(list, l.base.hasImmediateKind(node, TypeScriptKindExportKeyword))
}

func (l *completeTypeScriptLowerer) lowerVariableDeclarationList(node TypeScriptNode, exported bool) ([]Statement, error) {
	kind := "var"
	if node.Flags&typeScriptNodeFlagConst != 0 {
		kind = "const"
	} else if node.Flags&typeScriptNodeFlagLet != 0 {
		kind = "let"
	}
	list, err := l.base.lastDirectNodeList(node)
	if err != nil || list == nil {
		if err == nil {
			err = l.base.gap(node, "variable declaration list")
		}
		return nil, err
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	out := make([]Statement, 0, len(items))
	for _, item := range items {
		if item.Kind != TypeScriptKindVariableDeclaration {
			return nil, l.base.gap(item, "variable declaration")
		}
		children, err := l.source.Children(item.Index)
		if err != nil {
			return nil, err
		}
		var nameNode *TypeScriptNode
		for i := range children {
			if children[i].Kind == TypeScriptKindIdentifier || children[i].Kind == TypeScriptKindObjectBindingPattern || children[i].Kind == TypeScriptKindArrayBindingPattern {
				nameNode = &children[i]
				break
			}
		}
		if nameNode == nil {
			return nil, l.base.gap(item, "binding name")
		}
		initializerNode, ok, err := l.lastExpressionChild(item)
		if err != nil {
			return nil, err
		}
		var value Expression = UndefinedLiteral{}
		if ok && initializerNode.Index != nameNode.Index {
			if initializerNode.Kind == TypeScriptKindClassExpression && nameNode.Kind == TypeScriptKindIdentifier {
				l.classOverride, err = l.source.StringValue(*nameNode)
				if err != nil {
					return nil, err
				}
				value, err = l.lowerExpression(initializerNode)
				l.classOverride = ""
			} else {
				value, err = l.lowerExpression(initializerNode)
			}
			if err != nil {
				return nil, err
			}
		}
		if nameNode.Kind == TypeScriptKindIdentifier {
			name, err := l.source.StringValue(*nameNode)
			if err != nil {
				return nil, err
			}
			out = append(out, VarDecl{Name: name, Value: value, Kind: kind, Exported: exported})
			continue
		}
		temp := l.tmp("destructure")
		out = append(out, VarDecl{Name: temp, Value: value})
		bindings, err := l.destructure(*nameNode, Identifier{Name: temp}, kind, exported)
		if err != nil {
			return nil, err
		}
		out = append(out, bindings...)
	}
	return out, nil
}

func (l *completeTypeScriptLowerer) destructure(pattern TypeScriptNode, source Expression, kind string, exported bool) ([]Statement, error) {
	list, err := l.base.lastDirectNodeList(pattern)
	if err != nil || list == nil {
		if err == nil {
			err = l.base.gap(pattern, "binding pattern")
		}
		return nil, err
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	out := []Statement{}
	excluded := []Expression{source}
	position := 0
	for _, item := range items {
		if item.Kind == TypeScriptKindOmittedExpression {
			position++
			continue
		}
		if item.Kind != TypeScriptKindBindingElement {
			return nil, l.base.gap(item, "binding element")
		}
		if l.base.hasImmediateKind(item, TypeScriptKindDotDotDotToken) {
			id, ok, err := l.base.firstDirectChildOfKind(item, TypeScriptKindIdentifier)
			if err != nil || !ok {
				return nil, l.base.gap(item, "rest binding name")
			}
			name, err := l.source.StringValue(id)
			if err != nil {
				return nil, err
			}
			var rest Expression
			if pattern.Kind == TypeScriptKindArrayBindingPattern {
				rest = CallExpr{Callee: MemberExpr{Object: source, Property: "slice"}, Args: []Expression{NumberLiteral{Value: float64(position)}}}
			} else {
				rest = CallExpr{Callee: Identifier{Name: "__dou_object_rest"}, Args: excluded}
			}
			out = append(out, VarDecl{Name: name, Value: rest, Kind: kind, Exported: exported})
			continue
		}
		children, err := l.source.Children(item.Index)
		if err != nil {
			return nil, err
		}
		var target *TypeScriptNode
		ids := []TypeScriptNode{}
		for i := range children {
			if children[i].Kind == TypeScriptKindIdentifier && !(item.Data&8 != 0 && i == len(children)-1) {
				ids = append(ids, children[i])
			}
			if children[i].Kind == TypeScriptKindObjectBindingPattern || children[i].Kind == TypeScriptKindArrayBindingPattern {
				target = &children[i]
			}
		}
		var selected Expression
		if pattern.Kind == TypeScriptKindArrayBindingPattern {
			selected = IndexExpr{Object: source, Index: NumberLiteral{Value: float64(position)}}
			position++
		} else {
			property := ""
			if target != nil {
				if len(ids) > 0 {
					property, err = l.source.StringValue(ids[0])
				}
			} else if len(ids) == 1 {
				property, err = l.source.StringValue(ids[0])
			} else if len(ids) >= 2 {
				property, err = l.source.StringValue(ids[0])
			}
			if err != nil || property == "" {
				if err == nil {
					err = l.base.gap(item, "object binding property")
				}
				return nil, err
			}
			excluded = append(excluded, StringLiteral{Value: property})
			selected = MemberExpr{Object: source, Property: property}
		}
		// Binding defaults use undefined, not nullish semantics.
		initializer, hasInitializer, err := l.lastExpressionChild(item)
		if err != nil {
			return nil, err
		}
		if hasInitializer && item.Data&8 != 0 {
			fallback, err := l.lowerExpression(initializer)
			if err != nil {
				return nil, err
			}
			t := l.tmp("binding")
			selected = CallExpr{Callee: ArrowFunction{Params: []string{t}, Body: []Statement{ReturnStmt{Value: ConditionalExpr{
				Condition: BinaryExpr{Op: "===", Left: Identifier{Name: t}, Right: UndefinedLiteral{}},
				Then:      fallback, Else: Identifier{Name: t},
			}}}}, Args: []Expression{selected}}
		}
		if target != nil {
			t := l.tmp("nested")
			out = append(out, VarDecl{Name: t, Value: selected})
			nested, err := l.destructure(*target, Identifier{Name: t}, kind, exported)
			if err != nil {
				return nil, err
			}
			out = append(out, nested...)
			continue
		}
		if len(ids) == 0 {
			return nil, l.base.gap(item, "binding target")
		}
		nameNode := ids[len(ids)-1]
		name, err := l.source.StringValue(nameNode)
		if err != nil {
			return nil, err
		}
		out = append(out, VarDecl{Name: name, Value: selected, Kind: kind, Exported: exported})
	}
	return out, nil
}

func (l *completeTypeScriptLowerer) lowerFunction(node TypeScriptNode) (FunctionDecl, bool, error) {
	if l.base.hasImmediateKind(node, TypeScriptKindAsteriskToken) {
		return FunctionDecl{}, false, l.base.gap(node, "generator declaration")
	}
	nameNode, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "function name")
		}
		return FunctionDecl{}, false, err
	}
	name, err := l.source.StringValue(nameNode)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	bodyNode, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindBlock)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	if !ok {
		return FunctionDecl{}, false, nil // overload signature
	}
	params, prelude, err := l.lowerParameters(node)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	body, err := l.lowerBlock(bodyNode)
	if err != nil {
		return FunctionDecl{}, false, err
	}
	body = append(prelude, body...)
	if l.base.hasImmediateKind(node, TypeScriptKindAsyncKeyword) {
		body = markNativeAsyncBody(body)
	}
	return FunctionDecl{Name: name, Params: params, Body: body, Exported: l.base.hasImmediateKind(node, TypeScriptKindExportKeyword)}, true, nil
}

func (l *completeTypeScriptLowerer) lowerParameters(node TypeScriptNode) ([]string, []Statement, error) {
	lists, err := l.base.directChildrenOfKind(node, TypeScriptKindNodeList)
	if err != nil || len(lists) == 0 {
		return nil, nil, err
	}
	var list *TypeScriptNode
	for i := range lists {
		items, err := l.source.Children(lists[i].Index)
		if err != nil {
			return nil, nil, err
		}
		if len(items) == 0 || items[0].Kind == TypeScriptKindParameter {
			candidate := lists[i]
			list = &candidate
		}
	}
	if list == nil {
		return nil, nil, nil
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, nil, err
	}
	params := []string{}
	prelude := []Statement{}
	for _, parameter := range items {
		if parameter.Kind != TypeScriptKindParameter {
			continue
		}
		children, err := l.source.Children(parameter.Index)
		if err != nil {
			return nil, nil, err
		}
		var binding *TypeScriptNode
		for i := range children {
			if children[i].Kind == TypeScriptKindIdentifier || children[i].Kind == TypeScriptKindObjectBindingPattern || children[i].Kind == TypeScriptKindArrayBindingPattern {
				binding = &children[i]
				break
			}
		}
		if binding == nil {
			return nil, nil, l.base.gap(parameter, "parameter binding")
		}
		isRest := l.base.hasImmediateKind(parameter, TypeScriptKindDotDotDotToken)
		paramName := ""
		if binding.Kind == TypeScriptKindIdentifier {
			paramName, err = l.source.StringValue(*binding)
			if err != nil {
				return nil, nil, err
			}
			// TypeScript's explicit this parameter is type-only. The receiver
			// is supplied independently by the runtime, not by arguments.
			if paramName == "this" {
				continue
			}
		} else {
			paramName = l.tmp("param")
		}
		if isRest {
			if binding.Kind != TypeScriptKindIdentifier {
				return nil, nil, l.base.gap(parameter, "rest binding pattern")
			}
			rest := l.restPrelude(paramName, len(params))
			prelude = append(prelude, rest...)
			continue
		}
		params = append(params, paramName)
		initializer, hasInitializer, err := l.lastExpressionChild(parameter)
		if err != nil {
			return nil, nil, err
		}
		if hasInitializer && initializer.Index != binding.Index {
			fallback, err := l.lowerExpression(initializer)
			if err != nil {
				return nil, nil, err
			}
			prelude = append(prelude, IfStmt{
				Condition: BinaryExpr{Op: "===", Left: Identifier{Name: paramName}, Right: UndefinedLiteral{}},
				Then:      []Statement{ExprStmt{Expr: AssignmentExpr{Target: Identifier{Name: paramName}, Value: fallback}}},
			})
		}
		if binding.Kind != TypeScriptKindIdentifier {
			bindings, err := l.destructure(*binding, Identifier{Name: paramName}, "", false)
			if err != nil {
				return nil, nil, err
			}
			prelude = append(prelude, bindings...)
		}
	}
	return params, prelude, nil
}

func (l *completeTypeScriptLowerer) restPrelude(name string, start int) []Statement {
	i := l.tmp("rest_i")
	return []Statement{
		VarDecl{Name: name, Value: ArrayLiteral{}},
		ForStmt{
			Init:      []Statement{VarDecl{Name: i, Value: NumberLiteral{Value: float64(start)}}},
			Condition: BinaryExpr{Op: "<", Left: Identifier{Name: i}, Right: MemberExpr{Object: Identifier{Name: "__dou_arguments"}, Property: "length"}},
			Post:      UpdateExpr{Target: Identifier{Name: i}, Delta: 1},
			Body:      []Statement{ExprStmt{Expr: CallExpr{Callee: MemberExpr{Object: Identifier{Name: name}, Property: "push"}, Args: []Expression{IndexExpr{Object: Identifier{Name: "__dou_arguments"}, Index: Identifier{Name: i}}}}}},
		},
	}
}

func (l *completeTypeScriptLowerer) lowerClass(node TypeScriptNode) ([]Statement, error) {
	nameNode, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
	if err != nil {
		return nil, err
	}
	name := l.classOverride
	if ok {
		name, err = l.source.StringValue(nameNode)
		if err != nil {
			return nil, err
		}
	} else if name == "" {
		name = l.tmp("class")
	}
	membersList, err := l.base.lastDirectNodeList(node)
	if err != nil {
		return nil, err
	}
	var ctor *TypeScriptNode
	var fields, staticFields, methods []TypeScriptNode
	if membersList != nil {
		members, e := l.source.Children(membersList.Index)
		if e != nil {
			return nil, e
		}
		for i := range members {
			m := members[i]
			switch m.Kind {
			case TypeScriptKindConstructor:
				c := m
				ctor = &c
			case TypeScriptKindIndexSignature:
				continue
			case TypeScriptKindPropertyDeclaration:
				if l.base.hasImmediateKind(m, TypeScriptKindDeclareKeyword) || l.base.hasImmediateKind(m, TypeScriptKindAbstractKeyword) {
					continue
				}
				if l.base.hasImmediateKind(m, TypeScriptKindAccessorKeyword) {
					return nil, l.base.gap(m, "accessor class field")
				}
				if l.base.hasImmediateKind(m, TypeScriptKindStaticKeyword) {
					staticFields = append(staticFields, m)
				} else {
					fields = append(fields, m)
				}
			case TypeScriptKindMethodDeclaration, TypeScriptKindGetAccessor, TypeScriptKindSetAccessor:
				if _, hasBody, _ := l.base.firstDirectChildOfKind(m, TypeScriptKindBlock); !hasBody {
					continue
				}
				methods = append(methods, m)
			case TypeScriptKindHeritageClause:
				continue
			default:
				return nil, l.base.gap(m, "class member")
			}
		}
	}
	var ctorFn Expression = UndefinedLiteral{}
	ctorBody := []Statement{}
	params := []string{}
	var parameterPrelude []Statement
	derivedCtor := classHeritage(l.source, node) != nil
	if ctor != nil {
		params, parameterPrelude, err = l.lowerParameters(*ctor)
		if err != nil {
			return nil, err
		}
		block, yes, e := l.base.firstDirectChildOfKind(*ctor, TypeScriptKindBlock)
		if e != nil || !yes {
			if e == nil {
				e = l.base.gap(*ctor, "constructor body")
			}
			return nil, e
		}
		child := l.child()
		child.derivedCtor = derivedCtor
		child.className = name
		ctorBody, e = child.lowerBlock(block)
		l.sync(child)
		if e != nil {
			return nil, e
		}
		ctorBody = append(parameterPrelude, ctorBody...)
	}
	fieldBody := []Statement{}
	parameterPropertyFields := []Statement{}
	for _, f := range fields {
		key, val, e := l.lowerClassField(f, "")
		if e != nil {
			return nil, e
		}
		fieldBody = append(fieldBody, ExprStmt{Expr: AssignmentExpr{Target: MemberExpr{Object: Identifier{Name: "this"}, Property: key}, Value: val}})
	}
	if ctor != nil {
		lists, e := l.base.directChildrenOfKind(*ctor, TypeScriptKindNodeList)
		if e != nil {
			return nil, e
		}
		for _, list := range lists {
			ps, e := l.source.Children(list.Index)
			if e != nil {
				return nil, e
			}
			paramAssignments := []Statement{}
			for _, p := range ps {
				if p.Kind != TypeScriptKindParameter {
					continue
				}
				if !l.base.hasImmediateKind(p, TypeScriptKindPrivateKeyword) && !l.base.hasImmediateKind(p, TypeScriptKindPublicKeyword) && !l.base.hasImmediateKind(p, TypeScriptKindProtectedKeyword) && !l.base.hasImmediateKind(p, TypeScriptKindReadonlyKeyword) {
					continue
				}
				id, yes, e := l.base.firstDirectChildOfKind(p, TypeScriptKindIdentifier)
				if e != nil || !yes {
					continue
				}
				k, e := l.source.StringValue(id)
				if e != nil {
					return nil, e
				}
				parameterPropertyFields = append(parameterPropertyFields, ExprStmt{Expr: AssignmentExpr{Target: MemberExpr{Object: Identifier{Name: "this"}, Property: k}, Value: UndefinedLiteral{}}})
				paramAssignments = append(paramAssignments, ExprStmt{Expr: AssignmentExpr{Target: MemberExpr{Object: Identifier{Name: "this"}, Property: k}, Value: Identifier{Name: k}}})
			}
			if len(paramAssignments) > 0 {
				if derivedCtor {
					inserted := false
					for i, stmt := range ctorBody {
						block, ok := stmt.(BlockStmt)
						if !ok {
							continue
						}
						for j, nested := range block.Body {
							if expr, ok := nested.(ExprStmt); ok {
								if call, ok := expr.Expr.(CallExpr); ok {
									if callee, ok := call.Callee.(Identifier); ok && callee.Name == "__dou_super_call" {
										at := j + 1
										block.Body = append(block.Body[:at], append(paramAssignments, block.Body[at:]...)...)
										ctorBody[i] = block
										inserted = true
										break
									}
								}
							}
						}
						if inserted {
							break
						}
					}
					if !inserted {
						return nil, l.base.gap(*ctor, "parameter properties with non-top-level super")
					}
				} else {
					at := len(parameterPrelude)
					ctorBody = append(ctorBody[:at], append(paramAssignments, ctorBody[at:]...)...)
				}
			}
		}
	}
	if ctor != nil {
		ctorFn = FunctionExpr{Params: params, Body: ctorBody}
	}
	fieldBody = append(parameterPropertyFields, fieldBody...)
	fieldsFn := Expression(UndefinedLiteral{})
	if len(fieldBody) > 0 {
		fieldsFn = FunctionExpr{Body: fieldBody}
	}
	parent := Expression(UndefinedLiteral{})
	heritage := classHeritage(l.source, node)
	hasParent := heritage != nil
	if heritage != nil {
		parent, err = l.lowerExpression(*heritage)
		if err != nil {
			return nil, err
		}
	}
	displayName := name
	if l.classDisplayNameSet {
		displayName = l.classDisplayName
	}
	create := CallExpr{Callee: Identifier{Name: "__dou_make_class"}, Args: []Expression{StringLiteral{Value: displayName}, parent, ctorFn, fieldsFn, BoolLiteral{Value: hasParent}}}
	out := []Statement{VarDecl{Name: name, Value: create, Kind: "let", Exported: l.base.hasImmediateKind(node, TypeScriptKindExportKeyword)}}
	for _, m := range methods {
		memberLowerer := l.child()
		memberLowerer.className = name
		memberLowerer.staticMember = l.base.hasImmediateKind(m, TypeScriptKindStaticKeyword)
		key, fn, e := memberLowerer.lowerClassMethod(m, "")
		l.sync(memberLowerer)
		if e != nil {
			return nil, e
		}
		static := l.base.hasImmediateKind(m, TypeScriptKindStaticKeyword)
		target := Expression(Identifier{Name: name})
		if m.Kind == TypeScriptKindGetAccessor || m.Kind == TypeScriptKindSetAccessor {
			getter, setter := Expression(UndefinedLiteral{}), Expression(UndefinedLiteral{})
			if m.Kind == TypeScriptKindGetAccessor {
				getter = fn
			} else {
				setter = fn
			}
			out = append(out, ExprStmt{Expr: CallExpr{Callee: Identifier{Name: "__dou_accessor"}, Args: []Expression{target, StringLiteral{Value: key}, getter, setter, BoolLiteral{Value: static}}}})
		} else {
			out = append(out, ExprStmt{Expr: CallExpr{Callee: Identifier{Name: "__dou_method"}, Args: []Expression{target, StringLiteral{Value: key}, fn, BoolLiteral{Value: static}}}})
		}
	}
	for _, f := range staticFields {
		key, val, e := l.lowerClassField(f, name)
		if e != nil {
			return nil, e
		}
		out = append(out, ExprStmt{Expr: AssignmentExpr{Target: MemberExpr{Object: Identifier{Name: name}, Property: key}, Value: val}})
	}
	return out, nil
}

func mustChildren(source *TypeScriptSourceFile, node TypeScriptNode) []TypeScriptNode {
	children, _ := source.Children(node.Index)
	return children
}

func classHeritage(source *TypeScriptSourceFile, classNode TypeScriptNode) *TypeScriptNode {
	var findClause func(TypeScriptNode) *TypeScriptNode
	findClause = func(node TypeScriptNode) *TypeScriptNode {
		if node.Kind == TypeScriptKindHeritageClause {
			if node.Data == 1 {
				for _, clauseChild := range mustChildren(source, node) {
					if clauseChild.Kind != TypeScriptKindNodeList {
						continue
					}
					for _, item := range mustChildren(source, clauseChild) {
						if item.Kind != TypeScriptKindExpressionWithTypeArguments {
							continue
						}
						children := mustChildren(source, item)
						if len(children) == 0 {
							return nil
						}
						expression := children[0]
						return &expression
					}
				}
				return nil
			}
			return nil
		}
		for _, child := range mustChildren(source, node) {
			if found := findClause(child); found != nil {
				return found
			}
		}
		return nil
	}
	return findClause(classNode)
}

func (l *completeTypeScriptLowerer) lowerClassField(field TypeScriptNode, thisName string) (string, Expression, error) {
	children, err := l.source.Children(field.Index)
	if err != nil {
		return "", nil, err
	}
	var name TypeScriptNode
	for _, child := range children {
		switch child.Kind {
		case TypeScriptKindIdentifier, TypeScriptKindStringLiteral, TypeScriptKindNumericLiteral, TypeScriptKindComputedPropertyName, TypeScriptKindPrivateIdentifier:
			name = child
		}
		if name.Index != 0 {
			break
		}
	}
	if name.Index == 0 {
		return "", nil, l.base.gap(field, "class field")
	}
	if name.Kind == TypeScriptKindComputedPropertyName {
		return "", nil, l.base.gap(name, "computed class field name")
	}
	if name.Kind == TypeScriptKindPrivateIdentifier {
		return "", nil, l.base.gap(name, "private class field")
	}
	key, err := l.base.propertyName(name)
	if err != nil {
		return "", nil, err
	}
	init, ok, err := l.lastExpressionChild(field)
	if err != nil {
		return "", nil, err
	}
	if !ok || init.Index == name.Index {
		return key, UndefinedLiteral{}, nil
	}
	child := l.child()
	if thisName != "" {
		child.className = thisName
		child.staticMember = true
		child.staticField = true
	}
	value, err := child.lowerExpression(init)
	l.sync(child)
	return key, value, err
}

func (l *completeTypeScriptLowerer) lowerClassMethod(node TypeScriptNode, thisName string) (string, Expression, error) {
	nameNode, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "method name")
		}
		return "", nil, err
	}
	name, err := l.source.StringValue(nameNode)
	if err != nil {
		return "", nil, err
	}
	params, prelude, err := l.lowerParameters(node)
	if err != nil {
		return "", nil, err
	}
	block, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindBlock)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "method body")
		}
		return "", nil, err
	}
	child := l.child()
	body, err := child.lowerBlock(block)
	l.sync(child)
	if err != nil {
		return "", nil, err
	}
	body = append(prelude, body...)
	if l.base.hasImmediateKind(node, TypeScriptKindAsyncKeyword) {
		body = markNativeAsyncBody(body)
	}
	return name, FunctionExpr{Params: params, Body: body}, nil
}

func (l *completeTypeScriptLowerer) lowerEnum(node TypeScriptNode) ([]Statement, error) {
	nameNode, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "enum name")
		}
		return nil, err
	}
	name, err := l.source.StringValue(nameNode)
	if err != nil {
		return nil, err
	}
	list, err := l.base.lastDirectNodeList(node)
	if err != nil || list == nil {
		if err == nil {
			err = l.base.gap(node, "enum members")
		}
		return nil, err
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	properties := []ObjectProperty{}
	nextNumeric := float64(0)
	hasNumeric := true
	for _, item := range items {
		if item.Kind != TypeScriptKindEnumMember {
			continue
		}
		children, err := l.source.Children(item.Index)
		if err != nil {
			return nil, err
		}
		var memberName string
		var memberNameNode *TypeScriptNode
		for i := range children {
			child := children[i]
			if child.Kind == TypeScriptKindIdentifier || child.Kind == TypeScriptKindStringLiteral || child.Kind == TypeScriptKindNumericLiteral {
				memberName, err = l.base.propertyName(child)
				memberNameNode = &children[i]
				break
			}
		}
		if err != nil || memberName == "" {
			if err == nil {
				err = l.base.gap(item, "enum member name")
			}
			return nil, err
		}
		initializer, ok, err := l.lastExpressionChild(item)
		if err != nil {
			return nil, err
		}
		if ok && memberNameNode != nil && initializer.Index == memberNameNode.Index {
			ok = false
		}
		var value Expression
		if ok {
			value, err = l.lowerExpression(initializer)
			if err != nil {
				return nil, err
			}
			switch literal := value.(type) {
			case NumberLiteral:
				nextNumeric = literal.Value + 1
				hasNumeric = true
			case StringLiteral:
				hasNumeric = false
			default:
				hasNumeric = false
			}
		} else {
			if !hasNumeric {
				return nil, l.base.gap(item, "enum auto-increment after non-numeric member")
			}
			value = NumberLiteral{Value: nextNumeric}
			nextNumeric++
		}
		properties = append(properties, ObjectProperty{Name: memberName, Value: value})
		if number, ok := value.(NumberLiteral); ok {
			properties = append(properties, ObjectProperty{Name: strconv.FormatFloat(number.Value, 'f', -1, 64), Value: StringLiteral{Value: memberName}})
		}
	}
	return []Statement{VarDecl{Name: name, Value: ObjectLiteral{Properties: properties}, Exported: l.base.hasImmediateKind(node, TypeScriptKindExportKeyword)}}, nil
}

func (l *completeTypeScriptLowerer) lowerBlock(node TypeScriptNode) ([]Statement, error) {
	list, err := l.base.lastDirectNodeList(node)
	if err != nil || list == nil {
		return nil, err
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	body, err := l.lowerStatementItems(items)
	if err != nil {
		return nil, err
	}
	return []Statement{BlockStmt{Body: body, Scope: true}}, nil
}

func (l *completeTypeScriptLowerer) lowerBody(node TypeScriptNode) ([]Statement, error) {
	if node.Kind == TypeScriptKindBlock {
		return l.lowerBlock(node)
	}
	return l.lowerStatement(node)
}

func (l *completeTypeScriptLowerer) lowerIf(node TypeScriptNode) (IfStmt, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return IfStmt{}, err
	}
	var condition *TypeScriptNode
	bodies := []TypeScriptNode{}
	for i := range children {
		if condition == nil && isCompleteRuntimeExpression(children[i].Kind) {
			condition = &children[i]
			continue
		}
		if isTypeScriptRuntimeStatementBody(children[i].Kind) {
			bodies = append(bodies, children[i])
		}
	}
	if condition == nil || len(bodies) == 0 || len(bodies) > 2 {
		return IfStmt{}, l.base.gap(node, "if statement")
	}
	cond, err := l.lowerExpression(*condition)
	if err != nil {
		return IfStmt{}, err
	}
	thenBody, err := l.lowerBody(bodies[0])
	if err != nil {
		return IfStmt{}, err
	}
	var elseBody []Statement
	if len(bodies) == 2 {
		elseBody, err = l.lowerBody(bodies[1])
	}
	return IfStmt{Condition: cond, Then: thenBody, Else: elseBody}, err
}

func (l *completeTypeScriptLowerer) lowerWhile(node TypeScriptNode) (WhileStmt, error) {
	condition, ok, err := l.firstExpressionChild(node)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "while condition")
		}
		return WhileStmt{}, err
	}
	children, err := l.source.Children(node.Index)
	if err != nil {
		return WhileStmt{}, err
	}
	var body *TypeScriptNode
	for i := range children {
		if isTypeScriptRuntimeStatementBody(children[i].Kind) {
			candidate := children[i]
			body = &candidate
		}
	}
	if body == nil {
		return WhileStmt{}, l.base.gap(node, "while body")
	}
	cond, err := l.lowerExpression(condition)
	if err != nil {
		return WhileStmt{}, err
	}
	statements, err := l.lowerBody(*body)
	return WhileStmt{Condition: cond, Body: statements}, err
}

func (l *completeTypeScriptLowerer) containsClosure(node TypeScriptNode) (bool, error) {
	if node.Kind == TypeScriptKindArrowFunction || node.Kind == TypeScriptKindFunctionExpression || node.Kind == TypeScriptKindClassExpression {
		return true, nil
	}
	children, err := l.source.Children(node.Index)
	if err != nil {
		return false, err
	}
	for _, child := range children {
		found, err := l.containsClosure(child)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func (l *completeTypeScriptLowerer) lowerFor(node TypeScriptNode) (ForStmt, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return ForStmt{}, err
	}
	var declarations, body *TypeScriptNode
	expressions := []TypeScriptNode{}
	for i := range children {
		child := children[i]
		switch {
		case child.Kind == TypeScriptKindVariableDeclarationList:
			candidate := child
			declarations = &candidate
		case isCompleteRuntimeExpression(child.Kind):
			expressions = append(expressions, child)
		case isTypeScriptRuntimeStatementBody(child.Kind):
			candidate := child
			body = &candidate
		}
	}
	if body == nil {
		return ForStmt{}, l.base.gap(node, "for body")
	}
	init := []Statement{}
	condition := Expression(BoolLiteral{Value: true})
	var post Expression
	if declarations != nil {
		init, err = l.lowerVariableDeclarationList(*declarations, false)
		if err != nil {
			return ForStmt{}, err
		}
		if len(expressions) > 0 {
			condition, err = l.lowerExpression(expressions[0])
		}
		if err == nil && len(expressions) > 1 {
			post, err = l.lowerExpression(expressions[1])
		}
	} else {
		if len(expressions) == 3 {
			first, e := l.lowerExpression(expressions[0])
			if e != nil {
				return ForStmt{}, e
			}
			init = []Statement{ExprStmt{Expr: first}}
			condition, err = l.lowerExpression(expressions[1])
			if err == nil {
				post, err = l.lowerExpression(expressions[2])
			}
		} else if len(expressions) != 0 {
			return ForStmt{}, l.base.gap(node, "for expression layout")
		}
	}
	if err != nil {
		return ForStmt{}, err
	}
	bodyStatements, err := l.lowerBody(*body)
	scope := declarations != nil && declarations.Flags&(typeScriptNodeFlagLet|typeScriptNodeFlagConst) != 0
	perIteration := false
	if scope {
		perIteration, err = l.containsClosure(node)
	}
	return ForStmt{Init: init, Condition: condition, Post: post, Body: bodyStatements, Scope: scope, PerIteration: perIteration}, err
}

func (l *completeTypeScriptLowerer) lowerSwitch(node TypeScriptNode) ([]Statement, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	var discriminant, caseBlock *TypeScriptNode
	for i := range children {
		if discriminant == nil && isCompleteRuntimeExpression(children[i].Kind) {
			discriminant = &children[i]
		}
		if children[i].Kind == TypeScriptKindCaseBlock {
			caseBlock = &children[i]
		}
	}
	if discriminant == nil || caseBlock == nil {
		return nil, l.base.gap(node, "switch statement")
	}
	value, err := l.lowerExpression(*discriminant)
	if err != nil {
		return nil, err
	}
	list, err := l.base.lastDirectNodeList(*caseBlock)
	if err != nil || list == nil {
		return nil, err
	}
	clauses, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	discName := l.tmp("switch_value")
	startName := l.tmp("switch_start")
	out := []Statement{
		VarDecl{Name: discName, Value: value},
		VarDecl{Name: startName, Value: NumberLiteral{Value: -1}},
	}
	defaultIndex := -1
	type loweredClause struct{ body []Statement }
	lowered := make([]loweredClause, len(clauses))
	for i, clause := range clauses {
		clauseChildren, err := l.source.Children(clause.Index)
		if err != nil {
			return nil, err
		}
		var statementList *TypeScriptNode
		var caseExpr *TypeScriptNode
		for j := range clauseChildren {
			if clauseChildren[j].Kind == TypeScriptKindNodeList {
				statementList = &clauseChildren[j]
			} else if caseExpr == nil && isCompleteRuntimeExpression(clauseChildren[j].Kind) {
				caseExpr = &clauseChildren[j]
			}
		}
		if clause.Kind == TypeScriptKindDefaultClause {
			defaultIndex = i
		} else if clause.Kind == TypeScriptKindCaseClause && caseExpr != nil {
			caseValue, err := l.lowerExpression(*caseExpr)
			if err != nil {
				return nil, err
			}
			out = append(out, IfStmt{
				Condition: BinaryExpr{Op: "&&",
					Left:  BinaryExpr{Op: "===", Left: Identifier{Name: startName}, Right: NumberLiteral{Value: -1}},
					Right: BinaryExpr{Op: "===", Left: Identifier{Name: discName}, Right: caseValue}},
				Then: []Statement{ExprStmt{Expr: AssignmentExpr{Target: Identifier{Name: startName}, Value: NumberLiteral{Value: float64(i)}}}},
			})
		}
		if statementList != nil {
			items, err := l.source.Children(statementList.Index)
			if err != nil {
				return nil, err
			}
			body, err := l.lowerStatementItems(items)
			if err != nil {
				return nil, err
			}
			lowered[i].body = body
		}
	}
	if defaultIndex >= 0 {
		out = append(out, IfStmt{
			Condition: BinaryExpr{Op: "===", Left: Identifier{Name: startName}, Right: NumberLiteral{Value: -1}},
			Then:      []Statement{ExprStmt{Expr: AssignmentExpr{Target: Identifier{Name: startName}, Value: NumberLiteral{Value: float64(defaultIndex)}}}},
		})
	}
	loopBody := []Statement{}
	for i, clause := range lowered {
		loopBody = append(loopBody, IfStmt{
			Condition: BinaryExpr{Op: "&&",
				Left:  BinaryExpr{Op: "!==", Left: Identifier{Name: startName}, Right: NumberLiteral{Value: -1}},
				Right: BinaryExpr{Op: "<=", Left: Identifier{Name: startName}, Right: NumberLiteral{Value: float64(i)}}},
			Then: clause.body,
		})
	}
	loopBody = append(loopBody, BreakStmt{})
	out = append(out, WhileStmt{Condition: BoolLiteral{Value: true}, Body: loopBody})
	return []Statement{BlockStmt{Body: out, Scope: true}}, nil
}

func (l *completeTypeScriptLowerer) lowerTry(node TypeScriptNode) (TryCatchStmt, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return TryCatchStmt{}, err
	}
	var tryBlock, catchClause, finallyBlock *TypeScriptNode
	for i := range children {
		switch children[i].Kind {
		case TypeScriptKindBlock:
			if tryBlock == nil {
				tryBlock = &children[i]
			} else {
				finallyBlock = &children[i]
			}
		case TypeScriptKindCatchClause:
			catchClause = &children[i]
		}
	}
	if tryBlock == nil || (catchClause == nil && finallyBlock == nil) {
		return TryCatchStmt{}, l.base.gap(node, "try without catch")
	}
	tryBody, err := l.lowerBlock(*tryBlock)
	if err != nil {
		return TryCatchStmt{}, err
	}
	var finallyBody []Statement
	if finallyBlock != nil {
		finallyBody, err = l.lowerBlock(*finallyBlock)
		if err != nil {
			return TryCatchStmt{}, err
		}
	}
	if catchClause == nil {
		return TryCatchStmt{TryBody: tryBody, FinallyBody: finallyBody, HasFinally: true}, nil
	}
	children, err = l.source.Children(catchClause.Index)
	if err != nil {
		return TryCatchStmt{}, err
	}
	name := l.tmp("caught")
	var block *TypeScriptNode
	for i := range children {
		if children[i].Kind == TypeScriptKindVariableDeclaration {
			id, ok, err := l.base.firstDirectChildOfKind(children[i], TypeScriptKindIdentifier)
			if err != nil {
				return TryCatchStmt{}, err
			}
			if ok {
				name, err = l.source.StringValue(id)
				if err != nil {
					return TryCatchStmt{}, err
				}
			}
		}
		if children[i].Kind == TypeScriptKindBlock {
			block = &children[i]
		}
	}
	if block == nil {
		return TryCatchStmt{}, l.base.gap(*catchClause, "catch block")
	}
	catchBody, err := l.lowerBlock(*block)
	return TryCatchStmt{TryBody: tryBody, CatchName: name, CatchBody: catchBody, FinallyBody: finallyBody, HasFinally: finallyBlock != nil, CatchScope: true}, err
}

func (l *completeTypeScriptLowerer) lowerExpression(node TypeScriptNode) (Expression, error) {
	switch node.Kind {
	case TypeScriptKindThisKeyword:
		if l.staticField {
			return Identifier{Name: l.className}, nil
		}
		if l.derivedCtor {
			return CallExpr{Callee: Identifier{Name: "__dou_this"}, Args: []Expression{Identifier{Name: "this"}}}, nil
		}
		return Identifier{Name: "this"}, nil
	case TypeScriptKindClassExpression:
		nameNode, named, err := l.base.firstDirectChildOfKind(node, TypeScriptKindIdentifier)
		if err != nil {
			return nil, err
		}
		name := ""
		inferredName := ""
		if named {
			name, err = l.source.StringValue(nameNode)
			if err != nil {
				return nil, err
			}
			inferredName = name
		} else if l.classOverride != "" {
			name = l.classOverride
			inferredName = name
		} else {
			name = l.tmp("class")
		}
		inner := l.child()
		inner.classOverride = name
		inner.classDisplayName = inferredName
		inner.classDisplayNameSet = true
		inner.className = name
		statements, err := inner.lowerClass(node)
		l.sync(inner)
		if err != nil {
			return nil, err
		}
		statements = append(statements, ReturnStmt{Value: Identifier{Name: name}})
		return CallExpr{Callee: FunctionExpr{Body: statements}}, nil
	case TypeScriptKindArrayLiteralExpression:
		return l.lowerArray(node)
	case TypeScriptKindObjectLiteralExpression:
		return l.lowerObject(node)
	case TypeScriptKindBinaryExpression:
		return l.lowerBinary(node)
	case TypeScriptKindConditionalExpression:
		children, err := l.expressionChildren(node)
		if err != nil || len(children) != 3 {
			if err == nil {
				err = l.base.gap(node, "conditional expression")
			}
			return nil, err
		}
		cond, err := l.lowerExpression(children[0])
		if err != nil {
			return nil, err
		}
		thenValue, err := l.lowerExpression(children[1])
		if err != nil {
			return nil, err
		}
		elseValue, err := l.lowerExpression(children[2])
		return ConditionalExpr{Condition: cond, Then: thenValue, Else: elseValue}, err
	case TypeScriptKindPropertyAccessExpression:
		return l.lowerPropertyAccess(node)
	case TypeScriptKindElementAccessExpression:
		return l.lowerElementAccess(node)
	case TypeScriptKindCallExpression:
		return l.lowerCall(node)
	case TypeScriptKindNewExpression:
		return l.lowerNew(node)
	case TypeScriptKindArrowFunction:
		return l.lowerArrow(node)
	case TypeScriptKindFunctionExpression:
		return l.lowerFunctionExpression(node)
	case TypeScriptKindRegularExpressionLiteral:
		text, err := l.source.FullText(node)
		if err != nil {
			return nil, err
		}
		text = strings.TrimSpace(text)
		last := strings.LastIndex(text, "/")
		if last <= 0 {
			return nil, l.base.gap(node, "regular expression literal")
		}
		return NewExpr{Callee: Identifier{Name: "RegExp"}, Args: []Expression{StringLiteral{Value: text[1:last]}, StringLiteral{Value: text[last+1:]}}}, nil
	case TypeScriptKindDeleteExpression:
		child, ok, err := l.firstExpressionChild(node)
		if err != nil || !ok {
			return nil, l.base.gap(node, "delete target")
		}
		value, err := l.lowerExpression(child)
		if err != nil {
			return nil, err
		}
		switch target := value.(type) {
		case MemberExpr:
			return CallExpr{Callee: Identifier{Name: "__dou_delete"}, Args: []Expression{target.Object, StringLiteral{Value: target.Property}}}, nil
		case IndexExpr:
			return CallExpr{Callee: Identifier{Name: "__dou_delete"}, Args: []Expression{target.Object, target.Index}}, nil
		}
		return nil, l.base.gap(node, "delete target")

	case TypeScriptKindParenthesizedExpression, TypeScriptKindTypeAssertionExpression, TypeScriptKindAsExpression, TypeScriptKindNonNullExpression, TypeScriptKindSatisfiesExpression:
		child, ok, err := l.firstExpressionChild(node)
		if err != nil || !ok {
			if err == nil {
				err = l.base.gap(node, "runtime expression wrapper")
			}
			return nil, err
		}
		return l.lowerExpression(child)
	case TypeScriptKindAwaitExpression:
		child, ok, err := l.firstExpressionChild(node)
		if err != nil || !ok {
			if err == nil {
				err = l.base.gap(node, "await operand")
			}
			return nil, err
		}
		value, err := l.lowerExpression(child)
		if err != nil {
			return nil, err
		}
		return nativeAwaitExpression(value), nil
	case TypeScriptKindTypeOfExpression:
		child, ok, err := l.firstExpressionChild(node)
		if err != nil || !ok {
			if err == nil {
				err = l.base.gap(node, "typeof operand")
			}
			return nil, err
		}
		value, err := l.lowerExpression(child)
		return UnaryExpr{Op: "typeof", Value: value}, err
	case TypeScriptKindPrefixUnaryExpression, TypeScriptKindPostfixUnaryExpression:
		// Existing unary/update lowering is safe because its operand is atomic in
		// the current semantic core. Rich nested targets are handled by assignment
		// lowering below.
		if node.Kind == TypeScriptKindPrefixUnaryExpression {
			child, ok, err := l.firstExpressionChild(node)
			if err != nil || !ok {
				return nil, l.base.gap(node, "prefix unary operand")
			}
			v, err := l.lowerExpression(child)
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
				return UpdateExpr{Target: v, Delta: 1, Prefix: true}, nil
			case strings.HasPrefix(text, "--"):
				return UpdateExpr{Target: v, Delta: -1, Prefix: true}, nil
			case strings.HasPrefix(text, "!"):
				return UnaryExpr{Op: "!", Value: v}, nil
			case strings.HasPrefix(text, "-"):
				return UnaryExpr{Op: "-", Value: v}, nil
			case strings.HasPrefix(text, "+"):
				return UnaryExpr{Op: "+", Value: v}, nil
			case strings.HasPrefix(text, "~"):
				return UnaryExpr{Op: "~", Value: v}, nil
			}
		}
		return l.base.lowerExpression(node)
	default:
		return l.base.lowerExpression(node)
	}
}

func (l *completeTypeScriptLowerer) lowerBinary(node TypeScriptNode) (Expression, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	opIndex := -1
	op := ""
	for i, child := range children {
		if child.Kind == TypeScriptKindQuestionQuestionToken {
			opIndex, op = i, "??"
			break
		}
		if candidate, ok := completeAssignmentOperator(child.Kind); ok {
			opIndex, op = i, candidate
			break
		}
		if candidate, ok := typeScriptBinaryOperator(child.Kind); ok {
			opIndex, op = i, candidate
			break
		}
	}
	if opIndex < 0 {
		return nil, l.base.gap(node, "binary operator")
	}
	var leftNode, rightNode *TypeScriptNode
	for i := opIndex - 1; i >= 0; i-- {
		if isCompleteRuntimeExpression(children[i].Kind) {
			leftNode = &children[i]
			break
		}
	}
	for i := opIndex + 1; i < len(children); i++ {
		if isCompleteRuntimeExpression(children[i].Kind) {
			rightNode = &children[i]
			break
		}
	}
	if leftNode == nil || rightNode == nil {
		return nil, l.base.gap(node, "binary operands")
	}
	left, err := l.lowerExpression(*leftNode)
	if err != nil {
		return nil, err
	}
	right, err := l.lowerExpression(*rightNode)
	if err != nil {
		return nil, err
	}
	if op == "??" {
		name := l.tmp("nullish")
		id := Identifier{Name: name}
		return CallExpr{Callee: ArrowFunction{Params: []string{name}, Body: []Statement{ReturnStmt{Value: ConditionalExpr{
			Condition: BinaryExpr{Op: "||", Left: BinaryExpr{Op: "===", Left: id, Right: NullLiteral{}}, Right: BinaryExpr{Op: "===", Left: id, Right: UndefinedLiteral{}}},
			Then:      right, Else: id,
		}}}}, Args: []Expression{left}}, nil
	}
	if op == "=" {
		switch left.(type) {
		case Identifier, MemberExpr, IndexExpr:
			return AssignmentExpr{Target: left, Value: right}, nil
		default:
			return nil, l.base.gap(node, "assignment target")
		}
	}
	switch op {
	case "+=", "-=", "*=", "/=", "%=", "**=", "<<=", ">>=", ">>>=", "&=", "|=", "^=", "&&=", "||=", "??=":
		value, err := l.lowerCompoundAssignment(left, right, op)
		if err != nil {
			return nil, err
		}
		if value == nil {
			return nil, l.base.gap(node, "compound assignment target")
		}
		return value, nil
	}
	return BinaryExpr{Op: op, Left: left, Right: right}, nil
}

func (l *completeTypeScriptLowerer) lowerPropertyAccess(node TypeScriptNode) (Expression, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	if len(children) < 2 {
		return nil, l.base.gap(node, "property access")
	}
	var objectNode, nameNode *TypeScriptNode
	for i := range children {
		if objectNode == nil && isCompleteRuntimeExpression(children[i].Kind) {
			objectNode = &children[i]
		}
		if children[i].Kind == TypeScriptKindIdentifier && objectNode != &children[i] {
			candidate := children[i]
			nameNode = &candidate
		}
	}
	if objectNode == nil || nameNode == nil {
		return nil, l.base.gap(node, "property access")
	}
	object, err := l.lowerExpression(*objectNode)
	if err != nil {
		return nil, err
	}
	property, err := l.source.StringValue(*nameNode)
	if err != nil {
		return nil, err
	}
	access := func(base Expression) Expression { return MemberExpr{Object: base, Property: property} }
	if !l.base.hasImmediateKind(node, TypeScriptKindQuestionDotToken) {
		return access(object), nil
	}
	return l.optionalValue(object, access), nil
}

func (l *completeTypeScriptLowerer) lowerElementAccess(node TypeScriptNode) (Expression, error) {
	children, err := l.expressionChildren(node)
	if err != nil || len(children) != 2 {
		if err == nil {
			err = l.base.gap(node, "element access")
		}
		return nil, err
	}
	object, err := l.lowerExpression(children[0])
	if err != nil {
		return nil, err
	}
	if !l.base.hasImmediateKind(node, TypeScriptKindQuestionDotToken) {
		index, err := l.lowerExpression(children[1])
		if err != nil {
			return nil, err
		}
		return IndexExpr{Object: object, Index: index}, nil
	}
	return l.optionalValue(object, func(base Expression) Expression {
		index, err := l.lowerExpression(children[1])
		if err != nil {
			return UndefinedLiteral{}
		}
		return IndexExpr{Object: base, Index: index}
	}), nil
}

func (l *completeTypeScriptLowerer) optionalValue(value Expression, use func(Expression) Expression) Expression {
	name := l.tmp("optional")
	id := Identifier{Name: name}
	return CallExpr{Callee: ArrowFunction{Params: []string{name}, Body: []Statement{ReturnStmt{Value: ConditionalExpr{
		Condition: BinaryExpr{Op: "||", Left: BinaryExpr{Op: "===", Left: id, Right: NullLiteral{}}, Right: BinaryExpr{Op: "===", Left: id, Right: UndefinedLiteral{}}},
		Then:      UndefinedLiteral{}, Else: use(id),
	}}}}, Args: []Expression{value}}
}

func (l *completeTypeScriptLowerer) lowerCall(node TypeScriptNode) (Expression, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		if child.Kind == TypeScriptKindImportKeyword {
			return l.lowerDynamicImport(node)
		}
	}
	superCallee, hasSuperCallee, superErr := l.base.firstDirectChildOfKind(node, TypeScriptKindSuperKeyword)
	if superErr != nil {
		return nil, superErr
	}
	if hasSuperCallee && superCallee.Kind == TypeScriptKindSuperKeyword && l.derivedCtor {
		args, spread, err := l.lowerArguments(node)
		if err != nil {
			return nil, err
		}
		if spread {
			return nil, l.base.gap(node, "spread super call")
		}
		callArgs := []Expression{Identifier{Name: l.className}, Identifier{Name: "this"}}
		callArgs = append(callArgs, args...)
		return CallExpr{Callee: Identifier{Name: "__dou_super_call"}, Args: callArgs}, nil
	}
	calleeNode, ok, err := l.firstExpressionChild(node)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "call target")
		}
		return nil, err
	}
	if calleeNode.Kind == TypeScriptKindPropertyAccessExpression {
		calleeChildren, childErr := l.source.Children(calleeNode.Index)
		if childErr == nil && len(calleeChildren) > 1 && calleeChildren[0].Kind == TypeScriptKindSuperKeyword {
			name, nameErr := l.source.StringValue(calleeChildren[len(calleeChildren)-1])
			if nameErr == nil {
				args, spread, argsErr := l.lowerArguments(node)
				if argsErr != nil {
					return nil, argsErr
				}
				if spread {
					return nil, l.base.gap(node, "spread super method call")
				}
				callArgs := []Expression{Identifier{Name: l.className}, BoolLiteral{Value: l.staticMember}, Identifier{Name: "this"}, StringLiteral{Value: name}}
				callArgs = append(callArgs, args...)
				return CallExpr{Callee: Identifier{Name: "__dou_super_call_method"}, Args: callArgs}, nil
			}
		}
	}
	callee, err := l.lowerExpression(calleeNode)
	if err != nil {
		return nil, err
	}
	args, spread, err := l.lowerArguments(node)
	if err != nil {
		return nil, err
	}
	if spread {
		return CallExpr{Callee: Identifier{Name: "__dou_apply"}, Args: []Expression{callee, l.buildSpreadArray(args)}}, nil
	}
	call := Expression(CallExpr{Callee: callee, Args: args})
	if l.base.hasImmediateKind(node, TypeScriptKindQuestionDotToken) {
		call = l.optionalValue(callee, func(base Expression) Expression { return CallExpr{Callee: base, Args: args} })
	}
	return call, nil
}

func (l *completeTypeScriptLowerer) lowerDynamicImport(node TypeScriptNode) (Expression, error) {
	lists, err := l.base.directChildrenOfKind(node, TypeScriptKindNodeList)
	if err != nil || len(lists) == 0 {
		return nil, l.base.gap(node, "dynamic import")
	}
	items, err := l.source.Children(lists[len(lists)-1].Index)
	if err != nil || len(items) != 1 || items[0].Kind != TypeScriptKindStringLiteral {
		return nil, l.base.gap(node, "non-literal dynamic import")
	}
	path, err := l.source.StringValue(items[0])
	if err != nil {
		return nil, err
	}
	local, ok := l.dynamicSeen[path]
	if !ok {
		local = l.tmp("dynamic_module")
		l.dynamicSeen[path] = local
		l.syntheticImports = append(l.syntheticImports, ImportDecl{Path: path, Specifiers: []ImportSpecifier{{Imported: "*", Local: local}}})
	}
	return CallExpr{Callee: MemberExpr{Object: Identifier{Name: "Promise"}, Property: "resolve"}, Args: []Expression{Identifier{Name: local}}}, nil
}

func (l *completeTypeScriptLowerer) lowerNew(node TypeScriptNode) (Expression, error) {
	calleeNode, ok, err := l.firstExpressionChild(node)
	if err != nil || !ok {
		if err == nil {
			err = l.base.gap(node, "new target")
		}
		return nil, err
	}
	callee, err := l.lowerExpression(calleeNode)
	if err != nil {
		return nil, err
	}
	args, spread, err := l.lowerArguments(node)
	if err != nil {
		return nil, err
	}

	if spread {
		return nil, l.base.gap(node, "spread arguments to native constructor")
	}
	return NewExpr{Callee: callee, Args: args}, nil
}

// Spread argument elements are represented by a private ObjectLiteral marker so
// the array builder can distinguish them without adding a syntax-specific VM op.
func spreadMarker(value Expression) Expression {
	return ObjectLiteral{Properties: []ObjectProperty{{Name: "__dou_spread", Value: value}}}
}

func (l *completeTypeScriptLowerer) lowerArguments(node TypeScriptNode) ([]Expression, bool, error) {
	lists, err := l.base.directChildrenOfKind(node, TypeScriptKindNodeList)
	if err != nil || len(lists) == 0 {
		return nil, false, err
	}
	items, err := l.source.Children(lists[len(lists)-1].Index)
	if err != nil {
		return nil, false, err
	}
	args := []Expression{}
	hasSpread := false
	for _, item := range items {
		if item.Kind == TypeScriptKindSpreadElement {
			child, ok, err := l.firstExpressionChild(item)
			if err != nil || !ok {
				return nil, false, l.base.gap(item, "spread argument")
			}
			value, err := l.lowerExpression(child)
			if err != nil {
				return nil, false, err
			}
			args = append(args, spreadMarker(value))
			hasSpread = true
			continue
		}
		if !isCompleteRuntimeExpression(item.Kind) {
			continue
		}
		value, err := l.lowerExpression(item)
		if err != nil {
			return nil, false, err
		}
		args = append(args, value)
	}
	return args, hasSpread, nil
}

func (l *completeTypeScriptLowerer) buildSpreadArray(parts []Expression) Expression {
	out := l.tmp("spread_args")
	body := []Statement{VarDecl{Name: out, Value: ArrayLiteral{}}}
	for _, part := range parts {
		if marker, ok := part.(ObjectLiteral); ok && len(marker.Properties) == 1 && marker.Properties[0].Name == "__dou_spread" {
			source := l.tmp("spread_src")
			i := l.tmp("spread_i")
			body = append(body, VarDecl{Name: source, Value: marker.Properties[0].Value})
			body = append(body, ForStmt{
				Init:      []Statement{VarDecl{Name: i, Value: NumberLiteral{Value: 0}}},
				Condition: BinaryExpr{Op: "<", Left: Identifier{Name: i}, Right: MemberExpr{Object: Identifier{Name: source}, Property: "length"}},
				Post:      UpdateExpr{Target: Identifier{Name: i}, Delta: 1},
				Body:      []Statement{ExprStmt{Expr: CallExpr{Callee: MemberExpr{Object: Identifier{Name: out}, Property: "push"}, Args: []Expression{IndexExpr{Object: Identifier{Name: source}, Index: Identifier{Name: i}}}}}},
			})
		} else {
			body = append(body, ExprStmt{Expr: CallExpr{Callee: MemberExpr{Object: Identifier{Name: out}, Property: "push"}, Args: []Expression{part}}})
		}
	}
	body = append(body, ReturnStmt{Value: Identifier{Name: out}})
	return CallExpr{Callee: ArrowFunction{Body: body}}
}

func (l *completeTypeScriptLowerer) lowerArray(node TypeScriptNode) (Expression, error) {
	list, err := l.base.lastDirectNodeList(node)
	if err != nil || list == nil {
		return ArrayLiteral{}, err
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	parts := []Expression{}
	hasSpread := false
	for _, item := range items {
		if item.Kind == TypeScriptKindSpreadElement {
			child, ok, err := l.firstExpressionChild(item)
			if err != nil || !ok {
				return nil, l.base.gap(item, "array spread")
			}
			value, err := l.lowerExpression(child)
			if err != nil {
				return nil, err
			}
			parts = append(parts, spreadMarker(value))
			hasSpread = true
			continue
		}
		value, err := l.lowerExpression(item)
		if err != nil {
			return nil, err
		}
		parts = append(parts, value)
	}
	if !hasSpread {
		return ArrayLiteral{Elements: parts}, nil
	}
	return l.buildSpreadArray(parts), nil
}

func (l *completeTypeScriptLowerer) lowerObject(node TypeScriptNode) (Expression, error) {
	list, err := l.base.lastDirectNodeList(node)
	if err != nil || list == nil {
		return ObjectLiteral{}, err
	}
	items, err := l.source.Children(list.Index)
	if err != nil {
		return nil, err
	}
	segments := []Expression{}
	current := []ObjectProperty{}
	flush := func() {
		if len(current) > 0 {
			segments = append(segments, ObjectLiteral{Properties: current})
			current = nil
		}
	}
	for _, item := range items {
		switch item.Kind {
		case TypeScriptKindPropertyAssignment:
			children, err := l.source.Children(item.Index)
			if err != nil || len(children) < 2 {
				return nil, l.base.gap(item, "object property")
			}
			name := ""
			var key Expression
			if children[0].Kind == TypeScriptKindComputedPropertyName {
				keyNode, ok, err := l.firstExpressionChild(children[0])
				if err != nil || !ok {
					return nil, l.base.gap(item, "computed property")
				}
				key, err = l.lowerExpression(keyNode)
				if err != nil {
					return nil, err
				}
			} else {
				name, err = l.base.propertyName(children[0])
				if err != nil {
					return nil, err
				}
			}
			init, ok, err := l.lastExpressionChild(item)
			if err != nil || !ok {
				return nil, l.base.gap(item, "object property initializer")
			}
			value, err := l.lowerExpression(init)
			if err != nil {
				return nil, err
			}
			current = append(current, ObjectProperty{Name: name, Key: key, Value: value})
		case TypeScriptKindShorthandPropertyAssignment:
			id, ok, err := l.base.firstDirectChildOfKind(item, TypeScriptKindIdentifier)
			if err != nil || !ok {
				return nil, l.base.gap(item, "shorthand property")
			}
			name, err := l.source.StringValue(id)
			if err != nil {
				return nil, err
			}
			current = append(current, ObjectProperty{Name: name, Value: Identifier{Name: name}})
		case TypeScriptKindMethodDeclaration, TypeScriptKindGetAccessor, TypeScriptKindSetAccessor:
			children, err := l.source.Children(item.Index)
			if err != nil || len(children) == 0 {
				return nil, l.base.gap(item, "object method name")
			}
			name, err := l.base.propertyName(children[0])
			if err != nil {
				return nil, err
			}
			kind := ""
			if item.Kind == TypeScriptKindGetAccessor {
				kind = "get"
			} else if item.Kind == TypeScriptKindSetAccessor {
				kind = "set"
			}
			child := l.child()
			params, prelude, err := child.lowerParameters(item)
			if err != nil {
				return nil, err
			}
			block, ok, err := l.base.firstDirectChildOfKind(item, TypeScriptKindBlock)
			if err != nil || !ok {
				return nil, l.base.gap(item, "object method body")
			}
			body, err := child.lowerBlock(block)
			l.sync(child)
			if err != nil {
				return nil, err
			}
			body = append(prelude, body...)
			if l.base.hasImmediateKind(item, TypeScriptKindAsyncKeyword) {
				body = markNativeAsyncBody(body)
			}
			current = append(current, ObjectProperty{Name: name, Value: FunctionExpr{Params: params, Body: body}, Kind: kind})
		case TypeScriptKindSpreadAssignment:
			flush()
			child, ok, err := l.firstExpressionChild(item)
			if err != nil || !ok {
				return nil, l.base.gap(item, "object spread")
			}
			value, err := l.lowerExpression(child)
			if err != nil {
				return nil, err
			}
			segments = append(segments, value)
		default:
			return nil, l.base.gap(item, "object literal member")
		}
	}
	flush()
	if len(segments) == 1 {
		if object, ok := segments[0].(ObjectLiteral); ok {
			return object, nil
		}
	}
	args := []Expression{ObjectLiteral{}}
	args = append(args, segments...)
	return CallExpr{Callee: MemberExpr{Object: Identifier{Name: "Object"}, Property: "assign"}, Args: args}, nil
}

func (l *completeTypeScriptLowerer) lowerFunctionExpression(node TypeScriptNode) (Expression, error) {
	if l.base.hasImmediateKind(node, TypeScriptKindAsteriskToken) {
		return nil, l.base.gap(node, "generator function")
	}
	child := l.child()
	params, prelude, err := child.lowerParameters(node)
	if err != nil {
		return nil, err
	}
	block, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindBlock)
	if err != nil || !ok {
		return nil, l.base.gap(node, "function expression body")
	}
	body, err := child.lowerBlock(block)
	l.sync(child)
	if err != nil {
		return nil, err
	}
	body = append(prelude, body...)
	if l.base.hasImmediateKind(node, TypeScriptKindAsyncKeyword) {
		body = markNativeAsyncBody(body)
	}
	fn := FunctionExpr{Params: params, Body: body}
	if id, ok, err := l.base.firstDirectChildOfKind(node, TypeScriptKindIdentifier); err != nil {
		return nil, err
	} else if ok {
		name, err := l.source.StringValue(id)
		if err != nil {
			return nil, err
		}
		return CallExpr{Callee: ArrowFunction{Body: []Statement{VarDecl{Name: name, Value: fn}, ReturnStmt{Value: Identifier{Name: name}}}}}, nil
	}
	return fn, nil
}

func (l *completeTypeScriptLowerer) lowerArrow(node TypeScriptNode) (Expression, error) {
	params, prelude, err := l.lowerParameters(node)
	if err != nil {
		return nil, err
	}
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	body := []Statement{}
	found := false
	for i := len(children) - 1; i >= 0; i-- {
		if children[i].Kind == TypeScriptKindBlock {
			body, err = l.lowerBlock(children[i])
			found = true
			break
		}
		if isCompleteRuntimeExpression(children[i].Kind) {
			value, e := l.lowerExpression(children[i])
			if e != nil {
				return nil, e
			}
			body = []Statement{ReturnStmt{Value: value}}
			found = true
			break
		}
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, l.base.gap(node, "arrow body")
	}
	body = append(prelude, body...)
	if l.base.hasImmediateKind(node, TypeScriptKindAsyncKeyword) {
		body = markNativeAsyncBody(body)
	}
	return ArrowFunction{Params: params, Body: body}, nil
}

func (l *completeTypeScriptLowerer) firstExpressionChild(node TypeScriptNode) (TypeScriptNode, bool, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return TypeScriptNode{}, false, err
	}
	for _, child := range children {
		if isCompleteRuntimeExpression(child.Kind) {
			return child, true, nil
		}
	}
	return TypeScriptNode{}, false, nil
}

func (l *completeTypeScriptLowerer) lastExpressionChild(node TypeScriptNode) (TypeScriptNode, bool, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return TypeScriptNode{}, false, err
	}
	for i := len(children) - 1; i >= 0; i-- {
		if isCompleteRuntimeExpression(children[i].Kind) {
			return children[i], true, nil
		}
	}
	return TypeScriptNode{}, false, nil
}

func (l *completeTypeScriptLowerer) expressionChildren(node TypeScriptNode) ([]TypeScriptNode, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	out := []TypeScriptNode{}
	for _, child := range children {
		if isCompleteRuntimeExpression(child.Kind) {
			out = append(out, child)
		}
	}
	return out, nil
}

func isCompleteRuntimeExpression(kind TypeScriptSyntaxKind) bool {
	if isTypeScriptRuntimeExpression(kind) {
		return true
	}
	switch kind {
	case TypeScriptKindThisKeyword, TypeScriptKindSpreadElement, TypeScriptKindFunctionExpression, TypeScriptKindClassExpression, TypeScriptKindDeleteExpression, TypeScriptKindRegularExpressionLiteral:
		return true
	default:
		return false
	}
}
