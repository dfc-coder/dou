//go:build embedded_typescript

package frontend

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/doubridge"
)

// TestEmbeddedProgram verifies the real compiler Program, AST decoder, and
// production frontend entry points without invoking an external compiler.
func TestEmbeddedProgram(t *testing.T) {
	ctx := context.Background()
	project := t.TempDir()
	root := filepath.Join(project, "root")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entry := filepath.Join(root, "main.ts")
	dep := filepath.Join(root, "value.ts")
	outside := filepath.Join(project, "outside.ts")
	const valid = "import { value } from './value.ts'; console.log(value);"
	write(entry, valid)
	write(dep, "export const value: number = 42;")
	write(outside, "const syntax_error = ;")

	t.Run("program resolves modules and returns official AST", func(t *testing.T) {
		p, err := doubridge.OpenProgram(ctx, root, entry)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()

		files := p.SourceFileNames()
		if !slices.Contains(files, filepath.ToSlash(entry)) || !slices.Contains(files, filepath.ToSlash(dep)) {
			t.Fatalf("program files = %v, want entry and dependency", files)
		}
		diagnostics, err := p.SyntacticDiagnostics(ctx, "")
		if err != nil || len(diagnostics) != 0 {
			t.Fatalf("diagnostics = %v, error = %v", diagnostics, err)
		}
		if err := ValidateTypeScriptProgramWithRoot(entry, root); err != nil {
			t.Fatal(err)
		}
		file, err := LoadTypeScriptSourceFileWithRoot(entry, root)
		if err != nil {
			t.Fatal(err)
		}
		if file.Text != valid || file.Nodes[file.Root].Kind != TypeScriptKindSourceFile {
			t.Fatalf("unexpected official AST: %q", file.Text)
		}
	})

	t.Run("dependency syntax diagnostics", func(t *testing.T) {
		write(dep, "export const value = ;")
		if err := ValidateTypeScriptProgramWithRoot(entry, root); err == nil || !strings.Contains(err.Error(), "value.ts:1:") || !strings.Contains(err.Error(), "TS") {
			t.Fatalf("dependency diagnostics = %v", err)
		}
		write(dep, "export const value: number = 42;")
	})

	t.Run("entry and imports cannot escape root", func(t *testing.T) {
		if p, err := doubridge.OpenProgram(ctx, root, outside); err == nil {
			p.Close()
			t.Fatal("accepted entry outside module root")
		}
		write(entry, "import '../outside.ts'; import './escaped.ts';")
		if err := os.Symlink("../outside.ts", filepath.Join(root, "escaped.ts")); err != nil {
			t.Fatal(err)
		}
		p, err := doubridge.OpenProgram(ctx, root, entry)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()

		files := p.SourceFileNames()
		if slices.Contains(files, filepath.ToSlash(outside)) || slices.Contains(files, filepath.ToSlash(filepath.Join(root, "escaped.ts"))) {
			t.Fatalf("program resolved an escaped file: %v", files)
		}
		if _, err := p.SourceFile(ctx, outside); err == nil {
			t.Fatal("retrieved AST outside module root")
		}
		if diagnostics, err := p.SyntacticDiagnostics(ctx, ""); err != nil || len(diagnostics) != 0 {
			t.Fatalf("outside syntax leaked into program: %v, %v", diagnostics, err)
		}
	})

	t.Run("relative symlink inside root", func(t *testing.T) {
		link := filepath.Join(root, "alias.ts")
		if err := os.Symlink("value.ts", link); err != nil {
			t.Fatal(err)
		}
		write(entry, "import { value } from './alias.ts'; console.log(value);")
		p, err := doubridge.OpenProgram(ctx, root, entry)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		if files := p.SourceFileNames(); !slices.Contains(files, filepath.ToSlash(link)) && !slices.Contains(files, filepath.ToSlash(dep)) {
			t.Fatalf("program did not resolve internal symlink: %v", files)
		}
	})
}
