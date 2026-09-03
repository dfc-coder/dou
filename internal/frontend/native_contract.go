package frontend

// ValidateNativeSourceContract is retained for internal compatibility with the
// pre-TS3 module helpers. It does not lex or parse TypeScript; contract checks
// are evaluated from Microsoft's official SourceFile AST.
func ValidateNativeSourceContract(filename string, source []byte) error {
	path, cleanup, err := materializeTypeScriptSource(filename, source)
	if err != nil {
		return err
	}
	defer cleanup()

	parsed, err := LoadTypeScriptSourceFile(path)
	if err != nil {
		return err
	}
	return ValidateTypeScriptRuntimeContract(parsed)
}
