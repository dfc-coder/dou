package frontend

import "fmt"

// ValidateNativeSourceContract enforces source-level rules that are part of
// Dou's program contract and must fail before program execution begins.
func ValidateNativeSourceContract(filename string, source []byte) error {
	lex := newLexer(filename, source)
	for {
		tok, err := lex.next()
		if err != nil {
			return err
		}
		if tok.kind == tokenEOF {
			return nil
		}
		if tok.kind != tokenExport {
			continue
		}

		next, err := lex.next()
		if err != nil {
			return err
		}
		if next.kind == tokenLet {
			return fmt.Errorf(
				"%s:%d:%d: mutable runtime exports are not supported by Dou",
				filename,
				next.line,
				next.col,
			)
		}
	}
}
