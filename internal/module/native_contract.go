package module

import (
	"fmt"
	"os"

	"github.com/dfc-coder/dou/internal/frontend"
)

const nativeAwaitRuntimeBinding = "__dou_await__"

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
		source, err := os.ReadFile(module.Path)
		if err != nil {
			return fmt.Errorf("native module: read %s for contract validation: %w", module.Path, err)
		}
		if err := frontend.ValidateNativeSourceContract(module.Path, source); err != nil {
			return err
		}

		for _, instruction := range module.Code {
			if instruction.Op == NativeLoadLocal && instruction.Text == nativeAwaitRuntimeBinding {
				return fmt.Errorf("%s: top-level await is not supported by Dou", module.Path)
			}
		}
	}
	return nil
}
