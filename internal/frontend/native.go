package frontend

import (
	"fmt"
	"strconv"
	"unicode"
	"unicode/utf8"
)

type NativeProgram struct {
	Statements []Statement
}

type Statement interface{ isStatement() }
type Expression interface{ isExpression() }

type VarDecl struct {
	Name  string
	Value Expression
}

func (VarDecl) isStatement() {}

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

type BinaryExpr struct {
	Op    string
	Left  Expression
	Right Expression
}

func (BinaryExpr) isExpression() {}

type MemberExpr struct {
	Object   Expression
	Property string
}

func (MemberExpr) isExpression() {}

type CallExpr struct {
	Callee Expression
	Args   []Expression
}

func (CallExpr) isExpression() {}

type tokenKind uint8

const (
	tokenEOF tokenKind = iota
	tokenIdentifier
	tokenNumber
	tokenString
	tokenConst
	tokenTrue
	tokenFalse
	tokenNull
	tokenUndefined
	tokenAssign
	tokenColon
	tokenSemicolon
	tokenComma
	tokenDot
	tokenLParen
	tokenRParen
	tokenPlus
	tokenMinus
	tokenStar
	tokenSlash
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
	for l.pos < len(l.source) {
		r, size := utf8.DecodeRune(l.source[l.pos:])
		if r == utf8.RuneError && size == 1 {
			return token{}, l.err("invalid UTF-8")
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
		break
	}

	if l.pos >= len(l.source) {
		return token{kind: tokenEOF, line: l.line, col: l.col}, nil
	}

	startPos, line, col := l.pos, l.line, l.col
	r, size := utf8.DecodeRune(l.source[l.pos:])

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
		quote := r
		l.advanceRune(r, size)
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

	l.advanceRune(r, size)
	kinds := map[rune]tokenKind{
		'=': tokenAssign, ':': tokenColon, ';': tokenSemicolon, ',': tokenComma,
		'.': tokenDot, '(': tokenLParen, ')': tokenRParen, '+': tokenPlus,
		'-': tokenMinus, '*': tokenStar, '/': tokenSlash,
	}
	kind, ok := kinds[r]
	if !ok {
		return token{}, l.errAt(line, col, fmt.Sprintf("unexpected character %q", r))
	}
	return token{kind: kind, text: string(r), line: line, col: col}, nil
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
	var program NativeProgram
	for p.current.kind != tokenEOF {
		stmt, err := p.parseStatement()
		if err != nil {
			return NativeProgram{}, err
		}
		program.Statements = append(program.Statements, stmt)
		if p.current.kind == tokenSemicolon {
			if err := p.advance(); err != nil {
				return NativeProgram{}, err
			}
		}
	}
	return program, nil
}

func (p *parser) parseStatement() (Statement, error) {
	if p.current.kind == tokenConst {
		return p.parseConst()
	}
	expr, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return ExprStmt{Expr: expr}, nil
}

func (p *parser) parseConst() (Statement, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.current.kind != tokenIdentifier {
		return nil, p.errorf("expected identifier after const")
	}
	name := p.current.text
	if err := p.advance(); err != nil {
		return nil, err
	}

	if p.current.kind == tokenColon {
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.current.kind != tokenIdentifier {
			return nil, p.errorf("expected type name after ':'")
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	if p.current.kind != tokenAssign {
		return nil, p.errorf("expected '=' in const declaration")
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return VarDecl{Name: name, Value: value}, nil
}

func (p *parser) parseExpression() (Expression, error) { return p.parseAdditive() }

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
	left, err := p.parsePostfix()
	if err != nil {
		return nil, err
	}
	for p.current.kind == tokenStar || p.current.kind == tokenSlash {
		op := p.current.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parsePostfix()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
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
			if p.current.kind != tokenIdentifier {
				return nil, p.errorf("expected property name after '.'")
			}
			expr = MemberExpr{Object: expr, Property: p.current.text}
			if err := p.advance(); err != nil {
				return nil, err
			}
		case tokenLParen:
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
			expr = CallExpr{Callee: expr, Args: args}
		default:
			return expr, nil
		}
	}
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
	default:
		return nil, p.errorf("expected expression")
	}
}

func (p *parser) advance() error {
	tok, err := p.lex.next()
	if err != nil {
		return err
	}
	p.current = tok
	return nil
}

func (p *parser) errorf(format string, args ...any) error {
	return fmt.Errorf("%s:%d:%d: %s", p.filename, p.current.line, p.current.col, fmt.Sprintf(format, args...))
}
