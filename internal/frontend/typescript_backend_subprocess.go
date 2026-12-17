//go:build !embedded_typescript

package frontend

func ValidateTypeScriptProgramWithRoot(entry, root string) error {
	return validateTypeScriptProgramSubprocess(entry, root)
}

func LoadTypeScriptSourceFileWithRoot(entry, root string) (*TypeScriptSourceFile, error) {
	return loadTypeScriptSourceFileSubprocess(entry, root)
}
