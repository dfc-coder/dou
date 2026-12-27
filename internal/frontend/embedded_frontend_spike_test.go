//go:build embedded_frontend_spike

package frontend

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/doubridge"
)

func TestEmbeddedFrontendSpike(t *testing.T) {
	const name = "/virtual.ts"
	const source = "export function twice(n: number): number { return n * 2; }"

	data, err := doubridge.ParseTypeScript(name, source)
	if err != nil {
		t.Fatal(err)
	}
	file, err := decodeTypeScriptSourceFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if file.FileName != name || file.Text != source {
		t.Fatalf("unexpected source file: name=%q text=%q", file.FileName, file.Text)
	}
	if file.Root <= 0 || file.Root >= len(file.Nodes) || file.Nodes[file.Root].Kind != TypeScriptKindSourceFile {
		t.Fatal("missing official SourceFile root")
	}
	found := false
	for _, node := range file.Nodes {
		if node.Kind == TypeScriptKindFunctionDeclaration {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("missing official function declaration")
	}

	if _, err := doubridge.ParseTypeScript(name, "const broken = ;"); err == nil {
		t.Fatal("expected a parse diagnostic")
	}
	if _, err := doubridge.ParseTypeScript("relative.ts", source); err == nil {
		t.Fatal("expected invalid filename error")
	}
}
