package frontend

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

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
	Exported bool
}

func (VarDecl) isStatement() {}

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

type ReturnStmt struct{ Value Expression }

func (ReturnStmt) isStatement() {}

type ThrowStmt struct{ Value Expression }

func (ThrowStmt) isStatement() {}

type TryCatchStmt struct {
	TryBody   []Statement
	CatchName string
	CatchBody []Statement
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
	Name  string
	Value Expression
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

type UnaryExpr struct {
	Op    string
	Value Expression
}

func (UnaryExpr) isExpression() {}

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

type tokenKind uint8

const (
	tokenEOF tokenKind = iota
	tokenIdentifier
	tokenNumber
	tokenString
	tokenTemplate
	tokenConst
	tokenLet
	tokenImport
	tokenExport
	tokenFrom
	tokenAs
	tokenFunction
	tokenClass
	tokenStatic
	tokenReturn
	tokenThrow
	tokenTry
	tokenCatch
	tokenTypeof
	tokenNew
	tokenInstanceof
	tokenTrue
	tokenFalse
	tokenNull
	tokenUndefined
	tokenAssign
	tokenArrow
	tokenStrictEqual
	tokenStrictNotEqual
	tokenColon
	tokenSemicolon
	tokenComma
	tokenDot
	tokenLParen
	tokenRParen
	tokenLBrace
	tokenRBrace
	tokenLBracket
	tokenRBracket
	tokenPlus
	tokenMinus
	tokenStar
	tokenSlash
	tokenBang
	tokenLess
	tokenGreater
)

type token struct {
	kind tokenKind
	text string
	line int
	col  int
}

type lexer struct {
	filename string
	source   []byte
	pos      int
	line     int
	col      int
}

func newLexer(filename string, source []byte) *lexer {
	return &lexer{filename: filename, source: source, line: 1, col: 1}
}

func (l *lexer) next() (token, error) {
	if err := l.skipSpaceAndComments(); err != nil {
		return token{}, err
	}
	if l.pos >= len(l.source) {
		return token{kind: tokenEOF, line: l.line, col: l.col}, nil
	}

	startPos, line, col := l.pos, l.line, l.col
	r, size := utf8.DecodeRune(l.source[l.pos:])
	if r == utf8.RuneError && size == 1 {
		return token{}, l.err("invalid UTF-8")
	}

	if unicode.IsLetter(r) || r == '_' || r == '$' {
		l.advanceRune(r, size)
		for l.pos < len(l.source) {
			rr, ss := utf8.DecodeRune(l.source[l.pos:])
			if !(unicode.IsLetter(rr) || unicode.IsDigit(rr) || rr == '_' || rr == '$') {
				break
			}
			l.advanceRune(rr, ss)
		}
		text := string(l.source[startPos:l.pos])
		kind := tokenIdentifier
		switch text {
		case "const":
			kind = tokenConst
		case "let":
			kind = tokenLet
		case "import":
			kind = tokenImport
		case "export":
			kind = tokenExport
		case "from":
			kind = tokenFrom
		case "as":
			kind = tokenAs
		case "function":
			kind = tokenFunction
		case "class":
			kind = tokenClass
		case "static":
			kind = tokenStatic
		case "return":
			kind = tokenReturn
		case "throw":
			kind = tokenThrow
		case "try":
			kind = tokenTry
		case "catch":
			kind = tokenCatch
		case "typeof":
			kind = tokenTypeof
		case "new":
			kind = tokenNew
		case "instanceof":
			kind = tokenInstanceof
		case "true":
			kind = tokenTrue
		case "false":
			kind = tokenFalse
		case "null":
			kind = tokenNull
		case "undefined":
			kind = tokenUndefined
		}
		return token{kind: kind, text: text, line: line, col: col}, nil
	}

	if unicode.IsDigit(r) {
		l.advanceRune(r, size)
		dot := false
		for l.pos < len(l.source) {
			rr, ss := utf8.DecodeRune(l.source[l.pos:])
			if unicode.IsDigit(rr) {
				l.advanceRune(rr, ss)
				continue
			}
			if rr == '.' && !dot {
				dot = true
				l.advanceRune(rr, ss)
				continue
			}
			break
		}
		return token{kind: tokenNumber, text: string(l.source[startPos:l.pos]), line: line, col: col}, nil
	}

	if r == '"' || r == '\'' {
		return l.scanString(r, size, line, col)
	}
	if r == '`' {
		return l.scanTemplate(size, line, col)
	}

	if l.matchBytes("===") {
		return token{kind: tokenStrictEqual, text: "===", line: line, col: col}, nil
	}
	if l.matchBytes("!==") {
		return token{kind: tokenStrictNotEqual, text: "!==", line: line, col: col}, nil
	}
	if l.matchBytes("=>") {
		return token{kind: tokenArrow, text: "=>", line: line, col: col}, nil
	}

	l.advanceRune(r, size)
	kinds := map[rune]tokenKind{
		'=': tokenAssign, ':': tokenColon, ';': tokenSemicolon, ',': tokenComma,
		'.': tokenDot, '(': tokenLParen, ')': tokenRParen, '{': tokenLBrace,
		'}': tokenRBrace, '[': tokenLBracket, ']': tokenRBracket, '+': tokenPlus,
		'-': tokenMinus, '*': tokenStar, '/': tokenSlash, '!': tokenBang,
		'<': tokenLess, '>': tokenGreater,
	}
	kind, ok := kinds[r]
	if !ok {
		return token{}, l.errAt(line, col, fmt.Sprintf("unexpected character %q", r))
	}
	return token{kind: kind, text: string(r), line: line, col: col}, nil
}

func (l *lexer) skipSpaceAndComments() error {
	for l.pos < len(l.source) {
		r, size := utf8.DecodeRune(l.source[l.pos:])
		if r == utf8.RuneError && size == 1 {
			return l.err("invalid UTF-8")
		}
		if unicode.IsSpace(r) {
			l.advanceRune(r, size)
			continue
		}
		if r == '/' && l.peekByte(1) == '/' {
			l.advanceRune(r, size)
			l.advanceRune('/', 1)
			for l.pos < len(l.source) {
				rr, ss := utf8.DecodeRune(l.source[l.pos:])
				l.advanceRune(rr, ss)
				if rr == '\n' {
					break
				}
			}
			continue
		}
		return nil
	}
	return nil
}

func (l *lexer) scanString(quote rune, size, line, col int) (token, error) {
	l.advanceRune(quote, size)
	var value []rune
	for l.pos < len(l.source) {
		rr, ss := utf8.DecodeRune(l.source[l.pos:])
		l.advanceRune(rr, ss)
		if rr == quote {
			return token{kind: tokenString, text: string(value), line: line, col: col}, nil
		}
		if rr == '\\' {
			if l.pos >= len(l.source) {
				return token{}, l.errAt(line, col, "unterminated string")
			}
			esc, es := utf8.DecodeRune(l.source[l.pos:])
			l.advanceRune(esc, es)
			switch esc {
			case 'n':
				value = append(value, '\n')
			case 'r':
				value = append(value, '\r')
			case 't':
				value = append(value, '\t')
			case '\\', '\'', '"':
				value = append(value, esc)
			default:
				return token{}, l.errAt(line, col, fmt.Sprintf("unsupported escape \\%c", esc))
			}
			continue
		}
		value = append(value, rr)
	}
	return token{}, l.errAt(line, col, "unterminated string")
}

func (l *lexer) scanTemplate(size, line, col int) (token, error) {
	l.advanceRune('`', size)
	var value []rune
	for l.pos < len(l.source) {
		rr, ss := utf8.DecodeRune(l.source[l.pos:])
		l.advanceRune(rr, ss)
		if rr == '`' {
			return token{kind: tokenTemplate, text: string(value), line: line, col: col}, nil
		}
		if rr == '\\' && l.pos < len(l.source) {
			esc, es := utf8.DecodeRune(l.source[l.pos:])
			l.advanceRune(esc, es)
			switch esc {
			case 'n':
				value = append(value, '\n')
			case 'r':
				value = append(value, '\r')
			case 't':
				value = append(value, '\t')
			case '`', '\\':
				value = append(value, esc)
			default:
				value = append(value, '\\', esc)
			}
			continue
		}
		value = append(value, rr)
	}
	return token{}, l.errAt(line, col, "unterminated template literal")
}

func (l *lexer) matchBytes(text string) bool {
	if !strings.HasPrefix(string(l.source[l.pos:]), text) {
		return false
	}
	for _, r := range text {
		l.advanceRune(r, utf8.RuneLen(r))
	}
	return true
}

func (l *lexer) peekByte(offset int) byte {
	p := l.pos + offset
	if p < 0 || p >= len(l.source) {
		return 0
	}
	return l.source[p]
}

func (l *lexer) advanceRune(r rune, size int) {
	l.pos += size
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
}

func (l *lexer) err(message string) error { return l.errAt(l.line, l.col, message) }

func (l *lexer) errAt(line, col int, message string) error {
	return fmt.Errorf("%s:%d:%d: %s", l.filename, line, col, message)
}

type parser struct {
	filename string
	lex      *lexer
	current  token
}

func ParseNative(filename string, source []byte) (NativeProgram, error) {
	p := &parser{filename: filename, lex: newLexer(filename, source)}
	if err := p.advance(); err != nil {
		return NativeProgram{}, err
	}
	statements, err := p.parseStatements(tokenEOF)
	if err != nil {
		return NativeProgram{}, err
	}
	return NativeProgram{Statements: statements}, nil
}

func (p *parser) parseStatements(until tokenKind) ([]Statement, error) {
	var statements []Statement
	for p.current.kind != until && p.current.kind != tokenEOF {
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		statements = append(statements, stmt)
		for p.current.kind == tokenSemicolon {
			if err := p.advance(); err != nil {
				return nil, err
			}
		}
	}
	if until != tokenEOF && p.current.kind != until {
		return nil, p.errorf("expected closing delimiter")
	}
	return statements, nil
}

func (p *parser) parseStatement() (Statement, error) {
	if isContextualKeyword(p.current, "async") {
		return p.parseAsyncFunction(false)
	}
	switch p.current.kind {
	case tokenImport:
		return p.parseImport()
	case tokenExport:
		if err := p.advance(); err != nil {
			return nil, err
		}
		if isContextualKeyword(p.current, "async") {
			return p.parseAsyncFunction(true)
		}
		return p.parseDeclaration(true)
	case tokenConst, tokenLet, tokenFunction, tokenClass:
		return p.parseDeclaration(false)
	case tokenReturn:
		return p.parseReturn()
	case tokenThrow:
		return p.parseThrow()
	case tokenTry:
		return p.parseTryCatch()
	default:
		expr, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return ExprStmt{Expr: expr}, nil
	}
}

func (p *parser) parseDeclaration(exported bool) (Statement, error) {
	switch p.current.kind {
	case tokenConst, tokenLet:
		return p.parseVariable(exported)
	case tokenFunction:
		return p.parseFunction(exported)
	case tokenClass:
		return p.parseClass(exported)
	default:
		return nil, p.errorf("expected const, let, function, or class declaration")
	}
}

func (p *parser) parseImport() (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind == tokenString {
		path := p.current.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		return ImportDecl{Path: path}, nil
	}
	if p.current.kind != tokenLBrace {
		return nil, p.errorf("native imports must be named imports or side-effect imports")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	var specifiers []ImportSpecifier
	for p.current.kind != tokenRBrace {
		if p.current.kind != tokenIdentifier {
			return nil, p.errorf("expected imported name")
		}
		imported := p.current.text
		local := imported
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.current.kind == tokenAs {
			if err := p.advance(); err != nil {
				return nil, err
			}
			if p.current.kind != tokenIdentifier {
				return nil, p.errorf("expected local name after as")
			}
			local = p.current.text
			if err := p.advance(); err != nil {
				return nil, err
			}
		}
		specifiers = append(specifiers, ImportSpecifier{Imported: imported, Local: local})
		if p.current.kind != tokenComma {
			break
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	if p.current.kind != tokenRBrace {
		return nil, p.errorf("expected '}' in import")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenFrom {
		return nil, p.errorf("expected from in import")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenString {
		return nil, p.errorf("expected module path string")
	}
	path := p.current.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	return ImportDecl{Path: path, Specifiers: specifiers}, nil
}

func (p *parser) parseVariable(exported bool) (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenIdentifier {
		return nil, p.errorf("expected identifier after variable declaration")
	}
	name := p.current.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	if err := p.parseOptionalType(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenAssign {
		return nil, p.errorf("expected '=' in variable declaration")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return VarDecl{Name: name, Value: value, Exported: exported}, nil
}

func (p *parser) parseFunction(exported bool) (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenIdentifier {
		return nil, p.errorf("expected function name")
	}
	name := p.current.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	params, err := p.parseParams()
	if err != nil {
		return nil, err
	}
	if err := p.parseOptionalType(); err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return FunctionDecl{Name: name, Params: params, Body: body, Exported: exported}, nil
}

func (p *parser) parseClass(exported bool) (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenIdentifier {
		return nil, p.errorf("expected class name")
	}
	name := p.current.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenLBrace {
		return nil, p.errorf("expected '{' after class name")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	var methods []MethodDecl
	for p.current.kind != tokenRBrace {
		if p.current.kind != tokenStatic {
			return nil, p.errorf("native classes currently support static methods only")
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.current.kind != tokenIdentifier {
			return nil, p.errorf("expected static method name")
		}
		methodName := p.current.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		params, err := p.parseParams()
		if err != nil {
			return nil, err
		}
		if err := p.parseOptionalType(); err != nil {
			return nil, err
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		methods = append(methods, MethodDecl{Name: methodName, Params: params, Body: body})
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return ClassDecl{Name: name, StaticMethods: methods, Exported: exported}, nil
}

func (p *parser) parseReturn() (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind == tokenSemicolon || p.current.kind == tokenRBrace {
		return ReturnStmt{Value: UndefinedLiteral{}}, nil
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return ReturnStmt{Value: value}, nil
}

func (p *parser) parseThrow() (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return ThrowStmt{Value: value}, nil
}

func (p *parser) parseTryCatch() (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	tryBody, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	if p.current.kind != tokenCatch {
		return nil, p.errorf("expected catch after try block")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenLParen {
		return nil, p.errorf("expected '(' after catch")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenIdentifier {
		return nil, p.errorf("expected catch binding")
	}
	name := p.current.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenRParen {
		return nil, p.errorf("expected ')' after catch binding")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	catchBody, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return TryCatchStmt{TryBody: tryBody, CatchName: name, CatchBody: catchBody}, nil
}

func (p *parser) parseParams() ([]string, error) {
	if p.current.kind != tokenLParen {
		return nil, p.errorf("expected '('")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	var params []string
	for p.current.kind != tokenRParen {
		if p.current.kind != tokenIdentifier {
			return nil, p.errorf("expected parameter name")
		}
		params = append(params, p.current.text)
		if err := p.advance(); err != nil {
			return nil, err
		}
		if err := p.parseOptionalType(); err != nil {
			return nil, err
		}
		if p.current.kind != tokenComma {
			break
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	if p.current.kind != tokenRParen {
		return nil, p.errorf("expected ')' after parameters")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return params, nil
}

func (p *parser) parseOptionalType() error {
	if p.current.kind != tokenColon {
		return nil
	}
	if err := p.advance(); err != nil {
		return err
	}
	return p.parseTypeReference()
}

func (p *parser) parseTypeReference() error {
	if p.current.kind != tokenIdentifier {
		return p.errorf("expected type name after ':'")
	}
	if err := p.advance(); err != nil {
		return err
	}

	for p.current.kind == tokenDot {
		if err := p.advance(); err != nil {
			return err
		}
		if p.current.kind != tokenIdentifier {
			return p.errorf("expected type name after '.'")
		}
		if err := p.advance(); err != nil {
			return err
		}
	}

	if p.current.kind == tokenLess {
		if err := p.advance(); err != nil {
			return err
		}
		for {
			if err := p.parseTypeReference(); err != nil {
				return err
			}
			if p.current.kind != tokenComma {
				break
			}
			if err := p.advance(); err != nil {
				return err
			}
		}
		if p.current.kind != tokenGreater {
			return p.errorf("expected '>' after generic type arguments")
		}
		if err := p.advance(); err != nil {
			return err
		}
	}

	for p.current.kind == tokenLBracket {
		if err := p.advance(); err != nil {
			return err
		}
		if p.current.kind != tokenRBracket {
			return p.errorf("expected ']' in array type")
		}
		if err := p.advance(); err != nil {
			return err
		}
	}

	return nil
}

func (p *parser) parseBlock() ([]Statement, error) {
	if p.current.kind != tokenLBrace {
		return nil, p.errorf("expected '{'")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	body, err := p.parseStatements(tokenRBrace)
	if err != nil {
		return nil, err
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return body, nil
}

func (p *parser) parseExpression() (Expression, error) {
	if arrow, ok, err := p.tryParseArrow(); ok || err != nil {
		return arrow, err
	}
	return p.parseAssignment()
}

func (p *parser) tryParseArrow() (Expression, bool, error) {
	if p.current.kind == tokenIdentifier {
		next, err := p.peek()
		if err != nil {
			return nil, false, err
		}
		if next.kind != tokenArrow {
			return nil, false, nil
		}
		name := p.current.text
		if err := p.advance(); err != nil {
			return nil, true, err
		}
		return p.finishArrow([]string{name})
	}
	if p.current.kind == tokenLParen && p.looksLikeArrowParams() {
		params, err := p.parseParams()
		if err != nil {
			return nil, true, err
		}
		return p.finishArrow(params)
	}
	return nil, false, nil
}

func (p *parser) finishArrow(params []string) (Expression, bool, error) {
	if p.current.kind != tokenArrow {
		return nil, true, p.errorf("expected '=>' in arrow function")
	}
	if err := p.advance(); err != nil {
		return nil, true, err
	}
	if p.current.kind == tokenLBrace {
		body, err := p.parseBlock()
		return ArrowFunction{Params: params, Body: body}, true, err
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, true, err
	}
	return ArrowFunction{Params: params, Body: []Statement{ReturnStmt{Value: value}}}, true, nil
}

func (p *parser) looksLikeArrowParams() bool {
	lx := *p.lex
	tok, err := lx.next()
	if err != nil {
		return false
	}
	if tok.kind == tokenRParen {
		next, err := lx.next()
		return err == nil && next.kind == tokenArrow
	}
	for {
		if tok.kind != tokenIdentifier {
			return false
		}
		tok, err = lx.next()
		if err != nil {
			return false
		}
		if tok.kind == tokenColon {
			tok, err = skipLexerTypeReference(&lx)
			if err != nil {
				return false
			}
		}
		if tok.kind == tokenRParen {
			next, err := lx.next()
			return err == nil && next.kind == tokenArrow
		}
		if tok.kind != tokenComma {
			return false
		}
		tok, err = lx.next()
		if err != nil {
			return false
		}
	}
}

func skipLexerTypeReference(lx *lexer) (token, error) {
	tok, err := lx.next()
	if err != nil {
		return token{}, err
	}
	if tok.kind != tokenIdentifier {
		return token{}, fmt.Errorf("expected type name")
	}

	tok, err = lx.next()
	if err != nil {
		return token{}, err
	}
	for tok.kind == tokenDot {
		tok, err = lx.next()
		if err != nil {
			return token{}, err
		}
		if tok.kind != tokenIdentifier {
			return token{}, fmt.Errorf("expected type name after '.'")
		}
		tok, err = lx.next()
		if err != nil {
			return token{}, err
		}
	}

	if tok.kind == tokenLess {
		for {
			tok, err = skipLexerTypeReference(lx)
			if err != nil {
				return token{}, err
			}
			if tok.kind != tokenComma {
				break
			}
		}
		if tok.kind != tokenGreater {
			return token{}, fmt.Errorf("expected '>' after generic type arguments")
		}
		tok, err = lx.next()
		if err != nil {
			return token{}, err
		}
	}

	for tok.kind == tokenLBracket {
		tok, err = lx.next()
		if err != nil {
			return token{}, err
		}
		if tok.kind != tokenRBracket {
			return token{}, fmt.Errorf("expected ']' in array type")
		}
		tok, err = lx.next()
		if err != nil {
			return token{}, err
		}
	}

	return tok, nil
}

func (p *parser) parseAssignment() (Expression, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}
	if p.current.kind != tokenAssign {
		return left, nil
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	right, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	switch left.(type) {
	case Identifier, MemberExpr, IndexExpr:
		return AssignmentExpr{Target: left, Value: right}, nil
	default:
		return nil, p.errorf("invalid assignment target")
	}
}

func (p *parser) parseEquality() (Expression, error) {
	left, err := p.parseInstanceof()
	if err != nil {
		return nil, err
	}
	for p.current.kind == tokenStrictEqual || p.current.kind == tokenStrictNotEqual {
		op := p.current.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseInstanceof()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseInstanceof() (Expression, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	for p.current.kind == tokenInstanceof {
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: "instanceof", Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseAdditive() (Expression, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.current.kind == tokenPlus || p.current.kind == tokenMinus {
		op := p.current.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseMultiplicative() (Expression, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.current.kind == tokenStar || p.current.kind == tokenSlash {
		op := p.current.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseUnary() (Expression, error) {
	if isContextualKeyword(p.current, "await") {
		if err := p.advance(); err != nil {
			return nil, err
		}
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return nativeAwaitExpression(value), nil
	}
	switch p.current.kind {
	case tokenTypeof, tokenBang, tokenMinus:
		op := p.current.text
		if p.current.kind == tokenTypeof {
			op = "typeof"
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return UnaryExpr{Op: op, Value: value}, nil
	case tokenNew:
		return p.parseNew()
	default:
		return p.parsePostfix()
	}
}

func (p *parser) parseNew() (Expression, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	callee, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for p.current.kind == tokenDot {
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.current.kind != tokenIdentifier {
			return nil, p.errorf("expected property after '.'")
		}
		callee = MemberExpr{Object: callee, Property: p.current.text}
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	args, err := p.parseCallArguments()
	if err != nil {
		return nil, err
	}
	return NewExpr{Callee: callee, Args: args}, nil
}

func (p *parser) parsePostfix() (Expression, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.current.kind {
		case tokenDot:
			if err := p.advance(); err != nil {
				return nil, err
			}
			if p.current.kind != tokenIdentifier && p.current.kind != tokenCatch {
				return nil, p.errorf("expected property name after '.'")
			}
			expr = MemberExpr{Object: expr, Property: p.current.text}
			if err := p.advance(); err != nil {
				return nil, err
			}
		case tokenLBracket:
			if err := p.advance(); err != nil {
				return nil, err
			}
			index, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if p.current.kind != tokenRBracket {
				return nil, p.errorf("expected ']' after index")
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			expr = IndexExpr{Object: expr, Index: index}
		case tokenLParen:
			args, err := p.parseCallArguments()
			if err != nil {
				return nil, err
			}
			expr = CallExpr{Callee: expr, Args: args}
		default:
			return expr, nil
		}
	}
}

func (p *parser) parseCallArguments() ([]Expression, error) {
	if p.current.kind != tokenLParen {
		return nil, nil
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	var args []Expression
	if p.current.kind != tokenRParen {
		for {
			arg, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
			if p.current.kind != tokenComma {
				break
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
		}
	}
	if p.current.kind != tokenRParen {
		return nil, p.errorf("expected ')' after arguments")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return args, nil
}

func (p *parser) parsePrimary() (Expression, error) {
	tok := p.current
	switch tok.kind {
	case tokenNumber:
		n, err := strconv.ParseFloat(tok.text, 64)
		if err != nil {
			return nil, p.errorf("invalid number")
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		return NumberLiteral{Value: n}, nil
	case tokenString:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return StringLiteral{Value: tok.text}, nil
	case tokenTemplate:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return p.parseTemplate(tok.text)
	case tokenTrue, tokenFalse:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return BoolLiteral{Value: tok.kind == tokenTrue}, nil
	case tokenNull:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return NullLiteral{}, nil
	case tokenUndefined:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return UndefinedLiteral{}, nil
	case tokenIdentifier:
		if err := p.advance(); err != nil {
			return nil, err
		}
		return Identifier{Name: tok.text}, nil
	case tokenLParen:
		if err := p.advance(); err != nil {
			return nil, err
		}
		expr, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		if p.current.kind != tokenRParen {
			return nil, p.errorf("expected ')'")
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		return expr, nil
	case tokenLBracket:
		return p.parseArrayLiteral()
	case tokenLBrace:
		return p.parseObjectLiteral()
	default:
		return nil, p.errorf("expected expression")
	}
}

func (p *parser) parseArrayLiteral() (Expression, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	var elements []Expression
	for p.current.kind != tokenRBracket {
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		elements = append(elements, value)
		if p.current.kind != tokenComma {
			break
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	if p.current.kind != tokenRBracket {
		return nil, p.errorf("expected ']' after array literal")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return ArrayLiteral{Elements: elements}, nil
}

func (p *parser) parseObjectLiteral() (Expression, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	var properties []ObjectProperty
	for p.current.kind != tokenRBrace {
		if p.current.kind != tokenIdentifier && p.current.kind != tokenString {
			return nil, p.errorf("expected object property name")
		}
		name := p.current.text
		kind := p.current.kind
		if err := p.advance(); err != nil {
			return nil, err
		}
		var value Expression
		if p.current.kind == tokenColon {
			if err := p.advance(); err != nil {
				return nil, err
			}
			parsed, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			value = parsed
		} else if kind == tokenIdentifier {
			value = Identifier{Name: name}
		} else {
			return nil, p.errorf("string object property requires ':'")
		}
		properties = append(properties, ObjectProperty{Name: name, Value: value})
		if p.current.kind != tokenComma {
			break
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	if p.current.kind != tokenRBrace {
		return nil, p.errorf("expected '}' after object literal")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return ObjectLiteral{Properties: properties}, nil
}

func (p *parser) parseTemplate(raw string) (Expression, error) {
	var parts []TemplatePart
	for len(raw) > 0 {
		start := strings.Index(raw, "${")
		if start < 0 {
			parts = append(parts, TemplatePart{Text: raw})
			break
		}
		if start > 0 {
			parts = append(parts, TemplatePart{Text: raw[:start]})
		}
		end := findTemplateExpressionEnd(raw, start+2)
		if end < 0 {
			return nil, fmt.Errorf("%s: unterminated template interpolation", p.filename)
		}
		expr, err := parseEmbeddedExpression(p.filename, raw[start+2:end])
		if err != nil {
			return nil, err
		}
		parts = append(parts, TemplatePart{Expr: expr})
		raw = raw[end+1:]
	}
	if len(parts) == 0 {
		parts = append(parts, TemplatePart{Text: ""})
	}
	return TemplateLiteral{Parts: parts}, nil
}

func findTemplateExpressionEnd(raw string, start int) int {
	depth := 0
	for i := start; i < len(raw); i++ {
		switch raw[i] {
		case '{':
			depth++
		case '}':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

func parseEmbeddedExpression(filename, source string) (Expression, error) {
	p := &parser{filename: filename, lex: newLexer(filename, []byte(source))}
	if err := p.advance(); err != nil {
		return nil, err
	}
	expr, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if p.current.kind != tokenEOF {
		return nil, p.errorf("unexpected token in template interpolation")
	}
	return expr, nil
}

func (p *parser) peek() (token, error) {
	copy := *p.lex
	return copy.next()
}

func (p *parser) advance() error {
	tok, err := p.lex.next()
	if err != nil {
		return err
	}
	p.current = tok
	return nil
}

func (p *parser) errorf(format string, args ...interface{}) error {
	return fmt.Errorf("%s:%d:%d: %s", p.filename, p.current.line, p.current.col, fmt.Sprintf(format, args...))
}
