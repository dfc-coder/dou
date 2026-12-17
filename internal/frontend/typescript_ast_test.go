package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadTypeScriptSourceFileUsesOfficialAST(t *testing.T) {
	if os.Getenv(TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", TypeScriptCompilerEnv)
	}

	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	source := `
type Box<T> = { value: T }
const message: Box<string> = { value: "hello" }
console.log("hello")
`
	if err := os.WriteFile(filename, []byte(source), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	file, err := LoadTypeScriptSourceFile(filename)
	if err != nil {
		t.Fatalf("LoadTypeScriptSourceFile() error = %v", err)
	}
	if file.Root != 1 {
		t.Fatalf("Root = %d, want 1", file.Root)
	}
	if file.Nodes[file.Root].Kind != TypeScriptKindSourceFile {
		t.Fatalf("root kind = %d, want SourceFile", file.Nodes[file.Root].Kind)
	}
	if file.Text != source {
		t.Fatalf("Text = %q, want exact source", file.Text)
	}
	if filepath.Clean(file.FileName) != filepath.Clean(filename) {
		t.Fatalf("FileName = %q, want %q", file.FileName, filename)
	}

	rootChildren, err := file.Children(file.Root)
	if err != nil {
		t.Fatalf("Children(root) error = %v", err)
	}
	if len(rootChildren) == 0 || rootChildren[0].Kind != TypeScriptKindNodeList {
		t.Fatalf("root children = %#v, want leading NodeList", rootChildren)
	}

	statements, err := file.Children(rootChildren[0].Index)
	if err != nil {
		t.Fatalf("Children(statements) error = %v", err)
	}
	if len(statements) != 3 {
		t.Fatalf("statement count = %d, want 3", len(statements))
	}
	if statements[0].Kind != TypeScriptKindTypeAliasDeclaration {
		t.Fatalf("statement[0] kind = %d, want TypeAliasDeclaration", statements[0].Kind)
	}
	if statements[1].Kind != TypeScriptKindVariableStatement {
		t.Fatalf("statement[1] kind = %d, want VariableStatement", statements[1].Kind)
	}
	if statements[2].Kind != TypeScriptKindExpressionStatement {
		t.Fatalf("statement[2] kind = %d, want ExpressionStatement", statements[2].Kind)
	}

	fullText, err := file.FullText(statements[0])
	if err != nil {
		t.Fatalf("FullText(type alias) error = %v", err)
	}
	if strings.TrimSpace(fullText) != "type Box<T> = { value: T }" {
		t.Fatalf("type alias text = %q", fullText)
	}
}

func TestTypeScriptSourceFileUTF16Ranges(t *testing.T) {
	text := "const value = \"🙂\"\n"
	start, err := typeScriptUTF16ToByteOffset(text, 15)
	if err != nil {
		t.Fatalf("start offset error = %v", err)
	}
	end, err := typeScriptUTF16ToByteOffset(text, 17)
	if err != nil {
		t.Fatalf("end offset error = %v", err)
	}
	if got := text[start:end]; got != "🙂" {
		t.Fatalf("UTF-16 slice = %q, want emoji", got)
	}
}
