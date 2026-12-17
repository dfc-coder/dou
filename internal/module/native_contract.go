package module

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dfc-coder/dou/internal/frontend"
)

// BuildNativeChecked builds the complete native program and enforces Dou-owned
// program-contract rules before any module is executed.
func BuildNativeChecked(entry string) (NativeProgram, error) {
	program, err := BuildNative(entry)
	if err != nil {
		return NativeProgram{}, err
	}
	if err := ValidateNativeContract(program); err != nil {
		return NativeProgram{}, err
	}
	return program, nil
}

func ValidateNativeContract(program NativeProgram) error {
	for _, module := range program.Modules {
		rootPath, err := filepath.EvalSymlinks(filepath.Dir(module.Path))
		if err != nil {
			return err
		}
		root, err := os.OpenRoot(rootPath)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(rootPath, module.Path)
		if err != nil {
			root.Close()
			return fmt.Errorf("module root: %w", err)
		}
		file, err := root.Open(rel)
		if err != nil {
			root.Close()
			return fmt.Errorf("module root: read %s: %w", module.Path, err)
		}
		source, err := io.ReadAll(file)
		file.Close()
		root.Close()
		if err != nil {
			return fmt.Errorf("native module: read %s for contract validation: %w", module.Path, err)
		}
		if err := frontend.ValidateNativeSourceContract(module.Path, source); err != nil {
			return err
		}
	}
	return nil
}
