package module

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dfc-coder/dou/internal/frontend"
)

type visitState uint8

const (
	unseen visitState = iota
	visiting
	complete
)

// Build reads, validates, resolves, and compiles the complete TypeScript program.
// Microsoft's native TypeScript compiler is the syntax authority and supplies
// the AST consumed by Dou lowering. No JavaScript emit or JavaScript parser
// participates in the production build path.
func Build(entry string) (NativeProgram, error) {
	if err := frontend.ValidateTypeScriptProgram(entry); err != nil {
		return NativeProgram{}, err
	}
	program, err := BuildCompleteTypeScript(entry)
	if err != nil {
		return NativeProgram{}, fmt.Errorf("dou TypeScript lowering: %w", err)
	}
	return program, nil
}

func resolve(importer, specifier string) (string, error) {
	if filepath.IsAbs(filepath.FromSlash(specifier)) || (!strings.HasPrefix(specifier, "./") && !strings.HasPrefix(specifier, "../")) {
		return "", fmt.Errorf("module: %s: unsupported module specifier %q; imports must be relative", importer, specifier)
	}
	if !strings.HasSuffix(specifier, ".ts") && !strings.HasSuffix(specifier, ".tsx") {
		return "", fmt.Errorf("module: %s: module specifier %q must include an explicit .ts or .tsx extension", importer, specifier)
	}
	candidate := filepath.Join(filepath.Dir(importer), filepath.FromSlash(specifier))
	resolved, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("module: %s: resolve %q: %w", importer, specifier, err)
	}
	return resolved, nil
}
