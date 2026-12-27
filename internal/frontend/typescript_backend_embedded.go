//go:build embedded_typescript

package frontend

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/microsoft/TypeScript/tsc/doubridge"
)

// ValidateTypeScriptProgramWithRoot validates the complete official Program
// using direct Go calls. This backend is experimental and is not a runtime
// selector; the default production build remains unchanged.
func ValidateTypeScriptProgramWithRoot(entry, root string) error {
	ctx, cancel := context.WithTimeout(context.Background(), typeScriptAPITimeout)
	defer cancel()

	program, err := doubridge.OpenProgram(ctx, root, entry)
	if err != nil {
		return fmt.Errorf("typescript frontend: create program: %w", err)
	}
	defer program.Close()

	diagnostics, err := program.SyntacticDiagnostics(ctx, "")
	if err != nil {
		return fmt.Errorf("typescript frontend: syntactic diagnostics: %w", err)
	}
	return formatEmbeddedDiagnostics(diagnostics)
}

// LoadTypeScriptSourceFileWithRoot retrieves the official encoded SourceFile
// directly from the compiler Program; the existing decoder remains unchanged.
func LoadTypeScriptSourceFileWithRoot(entry, root string) (*TypeScriptSourceFile, error) {
	entryPath, err := filepath.Abs(entry)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: resolve entry %q: %w", entry, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), typeScriptAPITimeout)
	defer cancel()

	program, err := doubridge.OpenProgram(ctx, root, entryPath)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: create program: %w", err)
	}
	defer program.Close()

	diagnostics, err := program.SyntacticDiagnostics(ctx, entryPath)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: syntactic diagnostics: %w", err)
	}
	if err := formatEmbeddedDiagnostics(diagnostics); err != nil {
		return nil, err
	}

	data, err := program.SourceFile(ctx, entryPath)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: get SourceFile: %w", err)
	}
	return decodeTypeScriptSourceFile(data)
}

func formatEmbeddedDiagnostics(diagnostics []doubridge.Diagnostic) error {
	if len(diagnostics) == 0 {
		return nil
	}
	parts := make([]string, 0, len(diagnostics))
	for _, d := range diagnostics {
		location := d.FileName
		if location == "" {
			location = "TypeScript"
		}
		if d.Line > 0 {
			location = fmt.Sprintf("%s:%d:%d", location, d.Line, d.Column)
		}
		parts = append(parts, fmt.Sprintf("%s: TS%d: %s", location, d.Code, d.Message))
	}
	return errors.New(strings.Join(parts, "\n"))
}
