package module

import (
	"fmt"
	"path/filepath"
	"strings"
)

type visitState uint8

const (
	unseen visitState = iota
	visiting
	complete
)

// Build reads, resolves, validates, and compiles the complete TypeScript program.
func Build(entry string) (NativeProgram, error) {
	return BuildNativeChecked(entry)
}

func resolve(importer, specifier string) (string, error) {
	if filepath.IsAbs(filepath.FromSlash(specifier)) || (!strings.HasPrefix(specifier, "./") && !strings.HasPrefix(specifier, "../")) {
		return "", fmt.Errorf("module: %s: unsupported module specifier %q; imports must be relative", importer, specifier)
	}
	if !strings.HasSuffix(specifier, ".ts") {
		return "", fmt.Errorf("module: %s: module specifier %q must include an explicit .ts extension", importer, specifier)
	}
	candidate := filepath.Join(filepath.Dir(importer), filepath.FromSlash(specifier))
	resolved, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("module: %s: resolve %q: %w", importer, specifier, err)
	}
	return resolved, nil
}
