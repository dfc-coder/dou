package frontend

func (l *completeTypeScriptLowerer) lowerDoStatement(node TypeScriptNode) ([]Statement, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	var conditionNode *TypeScriptNode
	var bodyNode *TypeScriptNode
	for i := range children {
		child := children[i]
		if isCompleteRuntimeExpression(child.Kind) {
			candidate := child
			conditionNode = &candidate
		}
		if isTypeScriptRuntimeStatementBody(child.Kind) {
			candidate := child
			bodyNode = &candidate
		}
	}
	if conditionNode == nil || bodyNode == nil {
		return nil, l.base.gap(node, "do statement")
	}
	condition, err := l.lowerExpression(*conditionNode)
	if err != nil {
		return nil, err
	}
	body, err := l.lowerBody(*bodyNode)
	if err != nil {
		return nil, err
	}
	first := l.tmp("do_first")
	loopBody := make([]Statement, 0, len(body)+1)
	loopBody = append(loopBody, ExprStmt{Expr: AssignmentExpr{Target: Identifier{Name: first}, Value: BoolLiteral{Value: false}}})
	loopBody = append(loopBody, body...)
	return []Statement{
		VarDecl{Name: first, Value: BoolLiteral{Value: true}},
		WhileStmt{
			Condition: BinaryExpr{Op: "||", Left: Identifier{Name: first}, Right: condition},
			Body:      loopBody,
		},
	}, nil
}

func (l *completeTypeScriptLowerer) lowerForEachStatement(node TypeScriptNode, values bool) ([]Statement, error) {
	children, err := l.source.Children(node.Index)
	if err != nil {
		return nil, err
	}
	var declarationList *TypeScriptNode
	var bodyNode *TypeScriptNode
	expressions := make([]TypeScriptNode, 0, 2)
	for i := range children {
		child := children[i]
		switch {
		case child.Kind == TypeScriptKindVariableDeclarationList:
			candidate := child
			declarationList = &candidate
		case isCompleteRuntimeExpression(child.Kind):
			expressions = append(expressions, child)
		case isTypeScriptRuntimeStatementBody(child.Kind):
			candidate := child
			bodyNode = &candidate
		}
	}
	if bodyNode == nil {
		return nil, l.base.gap(node, "for-each body")
	}
	var targetNode TypeScriptNode
	var sourceNode TypeScriptNode
	if declarationList != nil {
		if len(expressions) != 1 {
			return nil, l.base.gap(node, "for-each source")
		}
		sourceNode = expressions[0]
		list, err := l.base.lastDirectNodeList(*declarationList)
		if err != nil || list == nil {
			if err == nil {
				err = l.base.gap(*declarationList, "for-each declaration")
			}
			return nil, err
		}
		items, err := l.source.Children(list.Index)
		if err != nil || len(items) != 1 || items[0].Kind != TypeScriptKindVariableDeclaration {
			if err == nil {
				err = l.base.gap(*declarationList, "for-each declaration count")
			}
			return nil, err
		}
		declChildren, err := l.source.Children(items[0].Index)
		if err != nil {
			return nil, err
		}
		found := false
		for _, child := range declChildren {
			if child.Kind == TypeScriptKindIdentifier || child.Kind == TypeScriptKindArrayBindingPattern || child.Kind == TypeScriptKindObjectBindingPattern {
				targetNode = child
				found = true
				break
			}
		}
		if !found {
			return nil, l.base.gap(items[0], "for-each binding")
		}
	} else {
		if len(expressions) != 2 {
			return nil, l.base.gap(node, "for-each assignment")
		}
		targetNode = expressions[0]
		sourceNode = expressions[1]
	}

	source, err := l.lowerExpression(sourceNode)
	if err != nil {
		return nil, err
	}
	materializer := "__dou_keys"
	if values {
		materializer = "__dou_values"
	}
	itemsName := l.tmp("iter_items")
	indexName := l.tmp("iter_index")
	current := IndexExpr{Object: Identifier{Name: itemsName}, Index: Identifier{Name: indexName}}

	var binding []Statement
	if declarationList != nil {
		binding, err = l.bindingStatements(targetNode, current, false)
	} else {
		target, lowerErr := l.lowerExpression(targetNode)
		if lowerErr != nil {
			return nil, lowerErr
		}
		switch target.(type) {
		case Identifier, MemberExpr, IndexExpr:
			binding = []Statement{ExprStmt{Expr: AssignmentExpr{Target: target, Value: current}}}
		default:
			return nil, l.base.gap(targetNode, "for-each assignment target")
		}
	}
	if err != nil {
		return nil, err
	}
	body, err := l.lowerBody(*bodyNode)
	if err != nil {
		return nil, err
	}
	loopBody := append(binding, body...)
	if declarationList != nil && declarationList.Flags&(typeScriptNodeFlagLet|typeScriptNodeFlagConst) != 0 {
		kind := "let"
		if declarationList.Flags&typeScriptNodeFlagConst != 0 {
			kind = "const"
		}
		for i, statement := range loopBody {
			if declaration, ok := statement.(VarDecl); ok {
				declaration.Kind = kind
				loopBody[i] = declaration
			}
		}
		loopBody = []Statement{BlockStmt{Body: loopBody, Scope: true}}
	}
	return []Statement{
		VarDecl{Name: itemsName, Value: CallExpr{Callee: Identifier{Name: materializer}, Args: []Expression{source}}},
		ForStmt{
			Init:      []Statement{VarDecl{Name: indexName, Value: NumberLiteral{Value: 0}}},
			Condition: BinaryExpr{Op: "<", Left: Identifier{Name: indexName}, Right: MemberExpr{Object: Identifier{Name: itemsName}, Property: "length"}},
			Post:      UpdateExpr{Target: Identifier{Name: indexName}, Delta: 1},
			Body:      loopBody,
		},
	}, nil
}

func (l *completeTypeScriptLowerer) bindingStatements(target TypeScriptNode, value Expression, exported bool) ([]Statement, error) {
	switch target.Kind {
	case TypeScriptKindIdentifier:
		name, err := l.source.StringValue(target)
		if err != nil {
			return nil, err
		}
		return []Statement{VarDecl{Name: name, Value: value, Exported: exported}}, nil
	case TypeScriptKindArrayBindingPattern, TypeScriptKindObjectBindingPattern:
		name := l.tmp("binding_source")
		out := []Statement{VarDecl{Name: name, Value: value}}
		bindings, err := l.destructure(target, Identifier{Name: name}, "", exported)
		if err != nil {
			return nil, err
		}
		return append(out, bindings...), nil
	default:
		return nil, l.base.gap(target, "binding target")
	}
}

func completeAssignmentOperator(kind TypeScriptSyntaxKind) (string, bool) {
	switch kind {
	case TypeScriptKindPlusEqualsToken:
		return "+=", true
	case TypeScriptKindMinusEqualsToken:
		return "-=", true
	case TypeScriptKindAsteriskEqualsToken:
		return "*=", true
	case TypeScriptKindSlashEqualsToken:
		return "/=", true
	case TypeScriptKindPercentEqualsToken:
		return "%=", true
	case TypeScriptKindAsteriskAsteriskEqualsToken:
		return "**=", true
	case TypeScriptKindLessThanLessThanEqualsToken:
		return "<<=", true
	case TypeScriptKindGreaterThanGreaterThanEqualsToken:
		return ">>=", true
	case TypeScriptKindGreaterThanGreaterThanGreaterThanEqualsToken:
		return ">>>=", true
	case TypeScriptKindAmpersandEqualsToken:
		return "&=", true
	case TypeScriptKindBarEqualsToken:
		return "|=", true
	case TypeScriptKindCaretEqualsToken:
		return "^=", true
	case TypeScriptKindBarBarEqualsToken:
		return "||=", true
	case TypeScriptKindAmpersandAmpersandEqualsToken:
		return "&&=", true
	case TypeScriptKindQuestionQuestionEqualsToken:
		return "??=", true
	default:
		return "", false
	}
}

func (l *completeTypeScriptLowerer) lowerCompoundAssignment(target, right Expression, operator string) (Expression, error) {
	stable := func(target Expression) Expression {
		oldName := l.tmp("assign_old")
		old := Identifier{Name: oldName}
		var result Expression
		switch operator {
		case "+=", "-=", "*=", "/=", "%=", "**=", "<<=", ">>=", ">>>=", "&=", "|=", "^=":
			result = AssignmentExpr{Target: target, Value: BinaryExpr{Op: operator[:len(operator)-1], Left: old, Right: right}}
		case "&&=":
			result = ConditionalExpr{Condition: old, Then: AssignmentExpr{Target: target, Value: right}, Else: old}
		case "||=":
			result = ConditionalExpr{Condition: old, Then: old, Else: AssignmentExpr{Target: target, Value: right}}
		case "??=":
			nullish := BinaryExpr{Op: "||", Left: BinaryExpr{Op: "===", Left: old, Right: NullLiteral{}}, Right: BinaryExpr{Op: "===", Left: old, Right: UndefinedLiteral{}}}
			result = ConditionalExpr{Condition: nullish, Then: AssignmentExpr{Target: target, Value: right}, Else: old}
		}
		return CallExpr{Callee: ArrowFunction{Params: []string{oldName}, Body: []Statement{ReturnStmt{Value: result}}}, Args: []Expression{target}}
	}

	switch t := target.(type) {
	case Identifier:
		return stable(t), nil
	case MemberExpr:
		objectName := l.tmp("assign_object")
		object := Identifier{Name: objectName}
		inner := stable(MemberExpr{Object: object, Property: t.Property})
		return CallExpr{Callee: ArrowFunction{Params: []string{objectName}, Body: []Statement{ReturnStmt{Value: inner}}}, Args: []Expression{t.Object}}, nil
	case IndexExpr:
		objectName := l.tmp("assign_object")
		indexName := l.tmp("assign_index")
		object := Identifier{Name: objectName}
		index := Identifier{Name: indexName}
		inner := stable(IndexExpr{Object: object, Index: index})
		return CallExpr{Callee: ArrowFunction{Params: []string{objectName, indexName}, Body: []Statement{ReturnStmt{Value: inner}}}, Args: []Expression{t.Object, t.Index}}, nil
	default:
		return nil, nil
	}
}
