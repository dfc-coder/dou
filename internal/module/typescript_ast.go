package module

import (
	"fmt"

	"github.com/dfc-coder/dou/internal/frontend"
)

// CompileTypeScriptSourceFile compiles one Microsoft SourceFile AST directly
// into Dou's executable representation. The TypeScript grammar is not parsed a
// second time by Dou.
func CompileTypeScriptSourceFile(source *frontend.TypeScriptSourceFile) (NativeProgram, error) {
	if source == nil {
		return NativeProgram{}, fmt.Errorf("typescript lowering: invalid SourceFile")
	}
	parsed, err := frontend.LowerTypeScriptSourceFile(source)
	if err != nil {
		return NativeProgram{}, err
	}
	compiled, err := compileNativeModule(source.FileName, parsed, nil, nil)
	if err != nil {
		return NativeProgram{}, err
	}
	return NativeProgram{Modules: []NativeModule{compiled}}, nil
}
