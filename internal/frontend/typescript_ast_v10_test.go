package frontend

import (
	"strings"
	"testing"
)

func TestTypeScriptV10NodeNormalization(t *testing.T) {
	for _, tc := range []struct {
		name     string
		kind     TypeScriptSyntaxKind
		data     uint32
		wantKind TypeScriptSyntaxKind
		wantData uint32
		wantErr  bool
	}{
		{"identifier", 79, 0, 79, 0, false},
		{"infer", 139, 0, 140, 0, false},
		{"number", 149, 0, 150, 0, false},
		{"of", 164, 0, 165, 0, false},
		{"defer", 165, 0, 166, 0, false},
		{"source keyword", 166, 0, 0, 0, true},
		{"qualified name", 167, 0, 167, 0, false},
		{"type import", 274, 1 << 24, 274, 1 << 24, false},
		{"source import", 274, 3 << 24, 0, 0, true},
		{"default clause child mask", 298, 1, 298, 2, false},
		{"default clause flags preserved", 298, 0x01000001, 298, 0x01000002, false},
		{"source file", 307, typeScriptNodeDataExtended, 307, typeScriptNodeDataExtended, false},
		{"node list", TypeScriptKindNodeList, 2, TypeScriptKindNodeList, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := TypeScriptNode{Kind: tc.kind, Data: tc.data}
			err := normalizeTypeScriptV10Node(&node)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error %v", err, tc.wantErr)
			}
			if err == nil && (node.Kind != tc.wantKind || node.Data != tc.wantData) {
				t.Fatalf("kind/data = %d/%#x, want %d/%#x", node.Kind, node.Data, tc.wantKind, tc.wantData)
			}
		})
	}
}

func TestTypeScriptV10HeaderValidation(t *testing.T) {
	data := make([]byte, typeScriptASTHeaderSize)
	data[typeScriptHeaderProtocolVersion] = typeScriptASTProtocolV10
	if _, err := decodeTypeScriptSourceFile(data); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("short protocol 10 header: %v", err)
	}
	data = make([]byte, typeScriptASTHeaderV10Size)
	data[typeScriptHeaderProtocolVersion] = typeScriptASTProtocolV10
	data[typeScriptHeaderBinderDataV10] = 1
	if _, err := decodeTypeScriptSourceFile(data); err == nil || !strings.Contains(err.Error(), "binder data") {
		t.Fatalf("unexpected binder payload: %v", err)
	}
}
