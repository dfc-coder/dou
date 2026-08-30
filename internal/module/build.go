package module

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/dfc-coder/dou/internal/frontend"
	parse "github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

type visitState uint8

const (
	unseen visitState = iota
	visiting
	complete
)

type builder struct {
	states map[string]visitState
	nodes  map[string]*sourceModule
	order  []string
	stack  []string
}

type sourceModule struct {
	path           string
	body           []js.INode
	imports        []importRef
	dependencies   []string
	exports        []exportRef
	exportNames    map[string]struct{}
	locals         map[string]bool // true means the local binding is mutable
	importedLocals map[string]struct{}
}

type importRef struct {
	path     string
	imported string
	local    string
}

type exportRef struct {
	exported string
	local    string
}

type pendingExport struct {
	list []js.Alias
}

// Build reads, resolves, validates, and lowers the complete static module graph.
func Build(entry string) (Program, error) {
	entryPath, err := filepath.Abs(entry)
	if err != nil {
		return Program{}, fmt.Errorf("module: resolve entry %q: %w", entry, err)
	}
	if filepath.Ext(entryPath) != ".ts" {
		return Program{}, fmt.Errorf("module: entry must be a .ts file: %s", entry)
	}

	b := &builder{
		states: make(map[string]visitState),
		nodes:  make(map[string]*sourceModule),
	}
	if err := b.visit(entryPath); err != nil {
		return Program{}, err
	}
	if err := b.validateLinks(); err != nil {
		return Program{}, err
	}

	index := make(map[string]int, len(b.order))
	for i, path := range b.order {
		index[path] = i
	}

	program := Program{Modules: make([]Module, len(b.order))}
	for i, path := range b.order {
		m, err := renderModule(b.nodes[path], index, i)
		if err != nil {
			return Program{}, err
		}
		program.Modules[i] = m
	}
	return program, nil
}

func (b *builder) visit(path string) error {
	switch b.states[path] {
	case complete:
		return nil
	case visiting:
		return b.cycleError(path)
	}

	b.states[path] = visiting
	b.stack = append(b.stack, path)

	node, err := analyze(path)
	if err != nil {
		return err
	}
	b.nodes[path] = node

	// Imports are visited in source order, making sibling initialization stable.
	for _, dependency := range node.dependencies {
		if err := b.visit(dependency); err != nil {
			return err
		}
	}

	b.stack = b.stack[:len(b.stack)-1]
	b.states[path] = complete
	b.order = append(b.order, path)
	return nil
}

func (b *builder) cycleError(path string) error {
	start := 0
	for i, item := range b.stack {
		if item == path {
			start = i
			break
		}
	}
	cycle := append(append([]string{}, b.stack[start:]...), path)
	for i := range cycle {
		cycle[i] = filepath.Base(cycle[i])
	}
	return fmt.Errorf("module cycle: %s", strings.Join(cycle, " -> "))
}

func analyze(path string) (*sourceModule, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("module: read %s: %w", path, err)
	}

	code, err := frontend.Transform(path, source)
	if err != nil {
		return nil, err
	}

	ast, err := js.Parse(parse.NewInputBytes(code), js.Options{})
	if err != nil {
		return nil, fmt.Errorf("module: parse %s: %w", path, err)
	}
	if err := validateModuleAST(path, ast); err != nil {
		return nil, err
	}

	m := &sourceModule{
		path:           path,
		exportNames:    make(map[string]struct{}),
		locals:         make(map[string]bool),
		importedLocals: make(map[string]struct{}),
	}
	dependencySeen := make(map[string]struct{})
	var pending []pendingExport

	for _, statement := range ast.List {
		switch n := statement.(type) {
		case *js.ImportStmt:
			dependency, refs, err := analyzeImport(path, n)
			if err != nil {
				return nil, err
			}
			if _, ok := dependencySeen[dependency]; !ok {
				dependencySeen[dependency] = struct{}{}
				m.dependencies = append(m.dependencies, dependency)
			}
			for _, ref := range refs {
				ref.path = dependency
				m.imports = append(m.imports, ref)
				m.importedLocals[ref.local] = struct{}{}
			}

		case *js.ExportStmt:
			if n.Default {
				return nil, fmt.Errorf("module: %s: default exports are not supported in M1", path)
			}
			if n.Module != nil {
				return nil, fmt.Errorf("module: %s: re-exports are not supported in M1", path)
			}
			if n.Decl != nil {
				if err := m.addExportDeclaration(n.Decl); err != nil {
					return nil, fmt.Errorf("module: %s: %w", path, err)
				}
				m.body = append(m.body, n.Decl)
				continue
			}
			if isStarExport(n.List) {
				return nil, fmt.Errorf("module: %s: re-exports are not supported in M1", path)
			}
			pending = append(pending, pendingExport{list: n.List})

		default:
			m.body = append(m.body, statement)
			collectLocalBindings(statement, m.locals)
		}
	}

	for _, p := range pending {
		for _, alias := range p.list {
			if alias.Binding == nil {
				continue
			}

			local := string(alias.Binding)
			if alias.Name != nil {
				local = string(alias.Name)
			}
			exported := string(alias.Binding)

			if exported == "default" {
				return nil, fmt.Errorf("module: %s: default exports are not supported in M1", path)
			}
			if _, imported := m.importedLocals[local]; imported {
				return nil, fmt.Errorf("module: %s: re-exports are not supported in M1 (imported binding %q)", path, local)
			}
			mutable, exists := m.locals[local]
			if !exists {
				return nil, fmt.Errorf("module: %s: export %q refers to an unknown local binding", path, local)
			}
			if mutable {
				return nil, fmt.Errorf("module: %s: mutable runtime exports are not supported in M1", path)
			}
			if err := m.addExport(exported, local); err != nil {
				return nil, fmt.Errorf("module: %s: %w", path, err)
			}
		}
	}

	return m, nil
}

func analyzeImport(importer string, n *js.ImportStmt) (string, []importRef, error) {
	specifier, err := unquoteModule(n.Module)
	if err != nil {
		return "", nil, fmt.Errorf("module: %s: invalid module specifier %s: %w", importer, n.Module, err)
	}
	dependency, err := resolve(importer, specifier)
	if err != nil {
		return "", nil, err
	}

	if n.Default != nil {
		return "", nil, fmt.Errorf("module: %s: default imports are not supported in M1", importer)
	}

	refs := make([]importRef, 0, len(n.List))
	for _, alias := range n.List {
		if alias.Binding == nil {
			continue
		}
		if len(alias.Name) == 1 && alias.Name[0] == '*' {
			return "", nil, fmt.Errorf("module: %s: namespace imports are not supported in M1", importer)
		}
		imported := string(alias.Binding)
		if alias.Name != nil {
			imported = string(alias.Name)
		}
		refs = append(refs, importRef{imported: imported, local: string(alias.Binding)})
	}
	return dependency, refs, nil
}

func resolve(importer, specifier string) (string, error) {
	if filepath.IsAbs(filepath.FromSlash(specifier)) || (!strings.HasPrefix(specifier, "./") && !strings.HasPrefix(specifier, "../")) {
		return "", fmt.Errorf("module: %s: unsupported module specifier %q; M1 imports must be relative", importer, specifier)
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

func unquoteModule(raw []byte) (string, error) {
	if len(raw) < 2 {
		return "", fmt.Errorf("expected quoted string")
	}
	if raw[0] == '"' {
		return strconv.Unquote(string(raw))
	}
	if raw[0] != '\'' || raw[len(raw)-1] != '\'' {
		return "", fmt.Errorf("expected quoted string")
	}

	inner := string(raw[1 : len(raw)-1])
	var converted strings.Builder
	converted.WriteByte('"')
	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '"':
			converted.WriteString(`\"`)
		case '\\':
			if i+1 < len(inner) && inner[i+1] == '\'' {
				converted.WriteByte('\'')
				i++
			} else {
				converted.WriteByte('\\')
			}
		default:
			converted.WriteByte(inner[i])
		}
	}
	converted.WriteByte('"')
	return strconv.Unquote(converted.String())
}

func (m *sourceModule) addExportDeclaration(decl js.IExpr) error {
	switch n := decl.(type) {
	case *js.VarDecl:
		if n.TokenType == js.LetToken || n.TokenType == js.VarToken {
			return fmt.Errorf("mutable runtime exports are not supported in M1")
		}
		if n.TokenType != js.ConstToken {
			return fmt.Errorf("unsupported export declaration")
		}
		for _, item := range n.List {
			v, ok := item.Binding.(*js.Var)
			if !ok {
				return fmt.Errorf("exported const bindings must use simple names in M1")
			}
			name := string(v.Name())
			m.locals[name] = false
			if err := m.addExport(name, name); err != nil {
				return err
			}
		}
		return nil

	case *js.FuncDecl:
		if n.Name == nil {
			return fmt.Errorf("exported functions must be named in M1")
		}
		name := string(n.Name.Name())
		m.locals[name] = false
		return m.addExport(name, name)

	case *js.ClassDecl:
		if n.Name == nil {
			return fmt.Errorf("exported classes must be named in M1")
		}
		name := string(n.Name.Name())
		m.locals[name] = false
		return m.addExport(name, name)
	}
	return fmt.Errorf("unsupported export declaration")
}

func (m *sourceModule) addExport(exported, local string) error {
	if _, exists := m.exportNames[exported]; exists {
		return fmt.Errorf("duplicate export %q", exported)
	}
	m.exportNames[exported] = struct{}{}
	m.exports = append(m.exports, exportRef{exported: exported, local: local})
	return nil
}

func collectLocalBindings(node js.INode, locals map[string]bool) {
	switch n := node.(type) {
	case *js.VarDecl:
		mutable := n.TokenType == js.LetToken || n.TokenType == js.VarToken
		for _, item := range n.List {
			collectBindingNames(item.Binding, locals, mutable)
		}
	case *js.FuncDecl:
		if n.Name != nil {
			locals[string(n.Name.Name())] = false
		}
	case *js.ClassDecl:
		if n.Name != nil {
			locals[string(n.Name.Name())] = false
		}
	}
}

func collectBindingNames(binding js.IBinding, locals map[string]bool, mutable bool) {
	if binding == nil {
		return
	}
	switch n := binding.(type) {
	case *js.Var:
		locals[string(n.Name())] = mutable
	case *js.BindingArray:
		for _, item := range n.List {
			collectBindingNames(item.Binding, locals, mutable)
		}
		collectBindingNames(n.Rest, locals, mutable)
	case *js.BindingObject:
		for _, item := range n.List {
			collectBindingNames(item.Value.Binding, locals, mutable)
		}
		if n.Rest != nil {
			locals[string(n.Rest.Name())] = mutable
		}
	}
}

func isStarExport(list []js.Alias) bool {
	return len(list) == 1 && ((len(list[0].Name) == 1 && list[0].Name[0] == '*') || (list[0].Name == nil && len(list[0].Binding) == 1 && list[0].Binding[0] == '*'))
}

func (b *builder) validateLinks() error {
	for _, path := range b.order {
		node := b.nodes[path]
		for _, ref := range node.imports {
			target := b.nodes[ref.path]
			if target == nil {
				return fmt.Errorf("module: %s: unresolved dependency %s", path, ref.path)
			}
			if _, ok := target.exportNames[ref.imported]; !ok {
				return fmt.Errorf("module: %s: import %q from %s: named export not found", path, ref.imported, filepath.Base(ref.path))
			}
		}
	}
	return nil
}

func renderModule(node *sourceModule, index map[string]int, moduleIndex int) (Module, error) {
	dependencies := make([]int, len(node.dependencies))
	dependencySlot := make(map[string]int, len(node.dependencies))
	for slot, path := range node.dependencies {
		dependencyIndex, ok := index[path]
		if !ok || dependencyIndex >= moduleIndex {
			return Module{}, fmt.Errorf("module: invalid dependency order for %s -> %s", node.path, path)
		}
		dependencies[slot] = dependencyIndex
		dependencySlot[path] = slot
	}

	var code bytes.Buffer
	code.WriteString("(function(__dou_imports) {\n\"use strict\";\n")
	for _, ref := range node.imports {
		slot, ok := dependencySlot[ref.path]
		if !ok {
			return Module{}, fmt.Errorf("module: missing dependency slot for %s", ref.path)
		}
		fmt.Fprintf(&code, "const %s = __dou_imports[%d][%s];\n", ref.local, slot, strconv.Quote(ref.imported))
	}

	for _, statement := range node.body {
		statement.JS(&code)
		if _, ok := statement.(*js.VarDecl); ok {
			code.WriteByte(';')
		}
		code.WriteByte('\n')
	}

	code.WriteString("return {")
	for i, ref := range node.exports {
		if i != 0 {
			code.WriteByte(',')
		}
		fmt.Fprintf(&code, "%s:%s", strconv.Quote(ref.exported), ref.local)
	}
	code.WriteString("};\n})")

	return Module{
		Path:         node.path,
		Code:         code.Bytes(),
		Dependencies: dependencies,
	}, nil
}
