package frontend

const (
	nativeAsyncMarker  = "__dou_async_function__"
	nativeAwaitBuiltin = "__dou_await__"
)

func isContextualKeyword(tok token, word string) bool {
	return tok.kind == tokenIdentifier && tok.text == word
}

func (p *parser) parseAsyncFunction(exported bool) (Statement, error) {
	if !isContextualKeyword(p.current, "async") {
		return nil, p.errorf("expected async")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenFunction {
		return nil, p.errorf("native async currently supports async function declarations only")
	}
	stmt, err := p.parseFunction(exported)
	if err != nil {
		return nil, err
	}
	fn, ok := stmt.(FunctionDecl)
	if !ok {
		return nil, p.errorf("invalid async function declaration")
	}
	marker := ExprStmt{Expr: Identifier{Name: nativeAsyncMarker}}
	fn.Body = append([]Statement{marker}, fn.Body...)
	return fn, nil
}

func nativeAwaitExpression(value Expression) Expression {
	return CallExpr{
		Callee: Identifier{Name: nativeAwaitBuiltin},
		Args:   []Expression{value},
	}
}
