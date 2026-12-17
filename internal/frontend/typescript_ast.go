package frontend

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"unicode/utf8"
)

// TypeScriptSyntaxKind uses the numeric SyntaxKinds of the pinned protocol 8
// compiler as the lowering contract. Protocol 10 is normalized at decode time;
// only kinds used by Dou lowering are named here.
type TypeScriptSyntaxKind uint32

const (
	TypeScriptKindNumericLiteral           TypeScriptSyntaxKind = 8
	TypeScriptKindStringLiteral            TypeScriptSyntaxKind = 10
	TypeScriptKindIdentifier               TypeScriptSyntaxKind = 79
	TypeScriptKindTypeReference            TypeScriptSyntaxKind = 184
	TypeScriptKindArrayType                TypeScriptSyntaxKind = 189
	TypeScriptKindUnionType                TypeScriptSyntaxKind = 193
	TypeScriptKindIntersectionType         TypeScriptSyntaxKind = 194
	TypeScriptKindConditionalType          TypeScriptSyntaxKind = 195
	TypeScriptKindMappedType               TypeScriptSyntaxKind = 201
	TypeScriptKindPropertyAccessExpression TypeScriptSyntaxKind = 212
	TypeScriptKindCallExpression           TypeScriptSyntaxKind = 214
	TypeScriptKindAwaitExpression          TypeScriptSyntaxKind = 224
	TypeScriptKindVariableStatement        TypeScriptSyntaxKind = 244
	TypeScriptKindExpressionStatement      TypeScriptSyntaxKind = 245
	TypeScriptKindFunctionDeclaration      TypeScriptSyntaxKind = 263
	TypeScriptKindInterfaceDeclaration     TypeScriptSyntaxKind = 265
	TypeScriptKindTypeAliasDeclaration     TypeScriptSyntaxKind = 266
	TypeScriptKindImportDeclaration        TypeScriptSyntaxKind = 273
	TypeScriptKindSourceFile               TypeScriptSyntaxKind = 307
	TypeScriptKindNodeList                 TypeScriptSyntaxKind = math.MaxUint32
)

const (
	typeScriptASTProtocolVersion  = 8
	typeScriptASTHeaderSize       = 44
	typeScriptASTProtocolV10      = 10
	typeScriptASTHeaderV10Size    = 64
	typeScriptHeaderBinderDataV10 = 60
	typeScriptASTNodeSize         = 28

	// The pinned Microsoft encoder stores ProtocolVersion in the high byte of
	// HeaderOffsetMetadata. Its own decoder reads HeaderOffsetMetadata+3.
	typeScriptHeaderProtocolVersion = 3
	typeScriptHeaderStringOffsets   = 24
	typeScriptHeaderStringData      = 28
	typeScriptHeaderExtendedData    = 32
	typeScriptHeaderStructured      = 36
	typeScriptHeaderNodes           = 40

	typeScriptNodeKind   = 0
	typeScriptNodePos    = 4
	typeScriptNodeEnd    = 8
	typeScriptNodeNext   = 12
	typeScriptNodeParent = 16
	typeScriptNodeData   = 20
	typeScriptNodeFlags  = 24

	typeScriptNodeDataTypeMask    uint32 = 0xc0000000
	typeScriptNodeDataString      uint32 = 0x40000000
	typeScriptNodeDataExtended    uint32 = 0x80000000
	typeScriptNodeStringIndexMask uint32 = 0x00ffffff
)

// TypeScriptNode is the structural portion of a node returned by Microsoft's
// binary SourceFile API. Pos and End are TypeScript UTF-16 source positions.
type TypeScriptNode struct {
	Index  int
	Kind   TypeScriptSyntaxKind
	Pos    int
	End    int
	Next   int
	Parent int
	Data   uint32
	Flags  uint32
}

// TypeScriptSourceFile is Dou's read-only view of Microsoft's official AST.
// It intentionally preserves Microsoft node identity and source positions
// instead of converting the tree into a second Dou syntax tree.
type TypeScriptSourceFile struct {
	FileName string
	Path     string
	Text     string
	Root     int
	Nodes    []TypeScriptNode

	stringOffsets []uint32
	stringData    []byte
	extendedData  []byte
}

// LoadTypeScriptSourceFile asks the pinned Microsoft native TypeScript compiler
// for its official SourceFile AST. No JavaScript emit is requested.
func LoadTypeScriptSourceFile(entry string) (*TypeScriptSourceFile, error) {
	return LoadTypeScriptSourceFileWithRoot(entry, filepath.Dir(entry))
}
func loadTypeScriptSourceFileSubprocess(entry, root string) (*TypeScriptSourceFile, error) {
	rootPath, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: resolve module root %q: %w", root, err)
	}
	entryPath, err := filepath.Abs(entry)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: resolve entry %q: %w", entry, err)
	}

	compiler, err := typeScriptCompilerPath()
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), typeScriptAPITimeout)
	defer cancel()

	client, err := startTypeScriptAPI(ctx, compiler, rootPath)
	if err != nil {
		return nil, err
	}
	defer client.close()

	if err := client.call("initialize", nil, nil); err != nil {
		return nil, fmt.Errorf("typescript frontend: initialize: %w", err)
	}

	var created createProgramResponse
	if err := client.call("createProgram", createProgramParams{
		RootFiles: []string{entryPath},
		CreateProgramOptions: createProgramOptions{
			CompilerOptions: map[string]any{"noLib": true, "allowJs": true, "moduleDetection": 3},
		},
	}, &created); err != nil {
		return nil, fmt.Errorf("typescript frontend: create program: %w", err)
	}
	if created.Project == nil || created.Project.ID == "" || created.Snapshot == 0 {
		return nil, errors.New("typescript frontend: Microsoft TypeScript returned an incomplete program handle")
	}
	defer func() {
		_ = client.call("release", map[string]any{"snapshot": created.Snapshot}, nil)
	}()

	var diagnostics []typeScriptDiagnostic
	if err := client.call("getSyntacticDiagnostics", map[string]any{
		"snapshot": created.Snapshot,
		"project":  created.Project.ID,
		"files":    []string{entryPath},
	}, &diagnostics); err != nil {
		return nil, fmt.Errorf("typescript frontend: syntactic diagnostics: %w", err)
	}
	if len(diagnostics) != 0 {
		return nil, formatTypeScriptDiagnostics(diagnostics)
	}

	var response *typeScriptSourceFileResponse
	if err := client.call("getSourceFile", map[string]any{
		"snapshot": created.Snapshot,
		"project":  created.Project.ID,
		"file":     entryPath,
	}, &response); err != nil {
		return nil, fmt.Errorf("typescript frontend: get source file: %w", err)
	}
	if response == nil || response.Data == "" {
		return nil, fmt.Errorf("typescript frontend: Microsoft TypeScript returned no SourceFile for %s", entryPath)
	}

	encoded, err := base64.StdEncoding.DecodeString(response.Data)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: decode SourceFile base64: %w", err)
	}
	return decodeTypeScriptSourceFile(encoded)
}

type typeScriptSourceFileResponse struct {
	Data string `json:"data"`
}

func decodeTypeScriptSourceFile(data []byte) (*TypeScriptSourceFile, error) {
	if len(data) < typeScriptASTHeaderSize {
		return nil, fmt.Errorf("typescript frontend: SourceFile AST header is truncated: %d bytes", len(data))
	}
	version := data[typeScriptHeaderProtocolVersion]
	headerSize := typeScriptASTHeaderSize
	switch version {
	case typeScriptASTProtocolVersion:
	case typeScriptASTProtocolV10:
		headerSize = typeScriptASTHeaderV10Size
		if len(data) < headerSize {
			return nil, fmt.Errorf("typescript frontend: SourceFile AST protocol 10 header is truncated: %d bytes", len(data))
		}
		// The direct EncodeSourceFile API has no appended binder payload. Do not
		// interpret binder metadata as AST nodes if another encoder includes it.
		if readTypeScriptUint32(data, typeScriptHeaderBinderDataV10) != 0 {
			return nil, errors.New("typescript frontend: SourceFile AST binder data is not supported")
		}
	default:
		return nil, fmt.Errorf(
			"typescript frontend: unsupported SourceFile AST protocol %d; expected %d or %d",
			version,
			typeScriptASTProtocolVersion,
			typeScriptASTProtocolV10,
		)
	}

	stringOffsetsAt := int(readTypeScriptUint32(data, typeScriptHeaderStringOffsets))
	stringDataAt := int(readTypeScriptUint32(data, typeScriptHeaderStringData))
	extendedDataAt := int(readTypeScriptUint32(data, typeScriptHeaderExtendedData))
	structuredAt := int(readTypeScriptUint32(data, typeScriptHeaderStructured))
	nodesAt := int(readTypeScriptUint32(data, typeScriptHeaderNodes))

	if !(headerSize <= stringOffsetsAt &&
		stringOffsetsAt <= stringDataAt &&
		stringDataAt <= extendedDataAt &&
		extendedDataAt <= structuredAt &&
		structuredAt <= nodesAt &&
		nodesAt <= len(data)) {
		return nil, errors.New("typescript frontend: invalid SourceFile AST section offsets")
	}
	if (stringDataAt-stringOffsetsAt)%8 != 0 {
		return nil, errors.New("typescript frontend: invalid SourceFile string-offset table")
	}
	if (len(data)-nodesAt)%typeScriptASTNodeSize != 0 {
		return nil, errors.New("typescript frontend: invalid SourceFile node section length")
	}

	offsetCount := (stringDataAt - stringOffsetsAt) / 4
	if offsetCount < 2 {
		return nil, errors.New("typescript frontend: SourceFile string table is empty")
	}
	stringOffsets := make([]uint32, offsetCount)
	for i := range stringOffsets {
		stringOffsets[i] = readTypeScriptUint32(data, stringOffsetsAt+i*4)
	}
	stringData := data[stringDataAt:extendedDataAt]
	// Microsoft stores independent [start,end] pairs. Pairs are not globally
	// monotonic because node strings may point back into the original file text.
	for i := 0; i < len(stringOffsets); i += 2 {
		start := stringOffsets[i]
		end := stringOffsets[i+1]
		if start > end || int(end) > len(stringData) {
			return nil, errors.New("typescript frontend: invalid SourceFile string boundaries")
		}
	}

	nodeCount := (len(data) - nodesAt) / typeScriptASTNodeSize
	if nodeCount < 2 {
		return nil, errors.New("typescript frontend: SourceFile AST has no root node")
	}
	nodes := make([]TypeScriptNode, nodeCount)
	for i := 1; i < nodeCount; i++ {
		base := nodesAt + i*typeScriptASTNodeSize
		node := TypeScriptNode{
			Index:  i,
			Kind:   TypeScriptSyntaxKind(readTypeScriptUint32(data, base+typeScriptNodeKind)),
			Pos:    int(readTypeScriptUint32(data, base+typeScriptNodePos)),
			End:    int(readTypeScriptUint32(data, base+typeScriptNodeEnd)),
			Next:   int(readTypeScriptUint32(data, base+typeScriptNodeNext)),
			Parent: int(readTypeScriptUint32(data, base+typeScriptNodeParent)),
			Data:   readTypeScriptUint32(data, base+typeScriptNodeData),
			Flags:  readTypeScriptUint32(data, base+typeScriptNodeFlags),
		}
		if version == typeScriptASTProtocolV10 {
			if err := normalizeTypeScriptV10Node(&node); err != nil {
				return nil, err
			}
		}
		if node.Next < 0 || node.Next >= nodeCount || node.Parent < 0 || node.Parent >= nodeCount {
			return nil, fmt.Errorf("typescript frontend: SourceFile node %d has invalid links", i)
		}
		nodes[i] = node
	}

	root := nodes[1]
	if root.Kind != TypeScriptKindSourceFile {
		return nil, fmt.Errorf("typescript frontend: SourceFile root kind = %d, want %d", root.Kind, TypeScriptKindSourceFile)
	}
	if root.Data&typeScriptNodeDataTypeMask != typeScriptNodeDataExtended {
		return nil, errors.New("typescript frontend: SourceFile root has no extended metadata")
	}

	extendedData := data[extendedDataAt:structuredAt]
	extendedOffset := int(root.Data & typeScriptNodeStringIndexMask)
	if extendedOffset < 0 || extendedOffset+12 > len(extendedData) {
		return nil, errors.New("typescript frontend: SourceFile extended metadata is truncated")
	}

	view := &TypeScriptSourceFile{
		Root:          1,
		Nodes:         nodes,
		stringOffsets: stringOffsets,
		stringData:    stringData,
		extendedData:  extendedData,
	}
	textIndex := readTypeScriptUint32(extendedData, extendedOffset)
	fileNameIndex := readTypeScriptUint32(extendedData, extendedOffset+4)
	pathIndex := readTypeScriptUint32(extendedData, extendedOffset+8)

	var err error
	view.Text, err = view.stringAt(textIndex)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: SourceFile text: %w", err)
	}
	view.FileName, err = view.stringAt(fileNameIndex)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: SourceFile filename: %w", err)
	}
	view.Path, err = view.stringAt(pathIndex)
	if err != nil {
		return nil, fmt.Errorf("typescript frontend: SourceFile path: %w", err)
	}
	if !utf8.ValidString(view.Text) || !utf8.ValidString(view.FileName) || !utf8.ValidString(view.Path) {
		return nil, errors.New("typescript frontend: SourceFile contains invalid UTF-8")
	}
	return view, nil
}

// normalizeTypeScriptV10Node translates only the wire-level changes verified
// against Microsoft's kind_generated.go and encoder_generated.go at
// 936387e23bdb49cda89ab1bd81b8e04b2a7eb077. It does not lower new syntax.
// Protocol 10 removes ImmediateKeyword (139) and adds SourceKeyword (166).
// InferKeyword through DeferKeyword move down one; all other kinds keep their
// numbers. DefaultClause now has only a Statements child (bit 0, formerly bit 1).
func normalizeTypeScriptV10Node(node *TypeScriptNode) error {
	switch {
	case node.Kind >= 139 && node.Kind <= 165:
		node.Kind++
	case node.Kind == 166:
		return fmt.Errorf("typescript frontend: source-phase import keyword is not supported (node %d)", node.Index)
	}
	switch node.Kind {
	case 274: // ImportClause: new phase modifier 3 is source-phase import.
		if node.Data&typeScriptNodeDataTypeMask == 0 && (node.Data>>24)&0x3f == 3 {
			return fmt.Errorf("typescript frontend: source-phase imports are not supported (node %d)", node.Index)
		}
	case 298: // DefaultClause: map its child mask back to protocol 8.
		if node.Data&typeScriptNodeDataTypeMask == 0 {
			node.Data = (node.Data &^ 1) | ((node.Data & 1) << 1)
		}
	}
	return nil
}

// Children returns the direct structural children of node index in Microsoft AST
// order. NodeList nodes are preserved because their list boundary is meaningful
// to lowering.
func (s *TypeScriptSourceFile) Children(index int) ([]TypeScriptNode, error) {
	if s == nil || index <= 0 || index >= len(s.Nodes) {
		return nil, fmt.Errorf("typescript frontend: invalid AST node index %d", index)
	}
	if index+1 >= len(s.Nodes) || s.Nodes[index+1].Parent != index {
		return nil, nil
	}

	children := make([]TypeScriptNode, 0, 4)
	next := index + 1
	for next != 0 {
		if next <= 0 || next >= len(s.Nodes) {
			return nil, fmt.Errorf("typescript frontend: node %d child link points to %d", index, next)
		}
		child := s.Nodes[next]
		if child.Parent != index {
			return nil, fmt.Errorf("typescript frontend: node %d child %d has parent %d", index, next, child.Parent)
		}
		children = append(children, child)
		next = child.Next
	}
	return children, nil
}

// StringValue returns Microsoft's decoded text payload for identifier and
// literal nodes. It does not reparse source code.
func (s *TypeScriptSourceFile) StringValue(node TypeScriptNode) (string, error) {
	switch node.Data & typeScriptNodeDataTypeMask {
	case typeScriptNodeDataString:
		return s.stringAt(node.Data & typeScriptNodeStringIndexMask)
	case typeScriptNodeDataExtended:
		offset := int(node.Data & typeScriptNodeStringIndexMask)
		if offset < 0 || offset+4 > len(s.extendedData) {
			return "", fmt.Errorf("typescript frontend: node %d extended text is truncated", node.Index)
		}
		textIndex := readTypeScriptUint32(s.extendedData, offset)
		return s.stringAt(textIndex)
	default:
		return "", fmt.Errorf("typescript frontend: node %d kind %d has no string payload", node.Index, node.Kind)
	}
}

// FullText returns the exact source slice covered by Microsoft's UTF-16 Pos/End
// range without treating those positions as UTF-8 byte offsets.
func (s *TypeScriptSourceFile) FullText(node TypeScriptNode) (string, error) {
	start, err := typeScriptUTF16ToByteOffset(s.Text, node.Pos)
	if err != nil {
		return "", fmt.Errorf("typescript frontend: node %d start: %w", node.Index, err)
	}
	end, err := typeScriptUTF16ToByteOffset(s.Text, node.End)
	if err != nil {
		return "", fmt.Errorf("typescript frontend: node %d end: %w", node.Index, err)
	}
	if start > end {
		return "", fmt.Errorf("typescript frontend: node %d has inverted source range", node.Index)
	}
	return s.Text[start:end], nil
}

func (s *TypeScriptSourceFile) stringAt(index uint32) (string, error) {
	if s == nil || int(index)+1 >= len(s.stringOffsets) {
		return "", fmt.Errorf("string index %d is out of range", index)
	}
	start := s.stringOffsets[index]
	end := s.stringOffsets[index+1]
	if start > end || int(end) > len(s.stringData) {
		return "", fmt.Errorf("string index %d has invalid bounds", index)
	}
	return string(s.stringData[start:end]), nil
}

func readTypeScriptUint32(data []byte, offset int) uint32 {
	if offset < 0 || offset+4 > len(data) {
		return 0
	}
	return binary.LittleEndian.Uint32(data[offset : offset+4])
}

func typeScriptUTF16ToByteOffset(text string, position int) (int, error) {
	if position < 0 {
		return 0, fmt.Errorf("negative UTF-16 position %d", position)
	}
	units := 0
	for byteOffset, r := range text {
		if units == position {
			return byteOffset, nil
		}
		if r <= 0xffff {
			units++
		} else {
			units += 2
		}
		if units > position {
			return 0, fmt.Errorf("UTF-16 position %d splits a surrogate pair", position)
		}
	}
	if units == position {
		return len(text), nil
	}
	return 0, fmt.Errorf("UTF-16 position %d exceeds source length %d", position, units)
}
