package module

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/dfc-coder/dou/internal/frontend"
)

// BuildCompleteTypeScript is the production module graph for the completeness
// lowerer. It keeps module linking explicit while accepting the full ES import
// forms normalized by the official-AST frontend.
func BuildCompleteTypeScript(entry string) (NativeProgram, error) {
	return buildCompleteTypeScript(entry, nil)
}
func buildCompleteTypeScript(entry string, fs *moduleFS) (NativeProgram, error) {
	entryPath, err := filepath.Abs(entry)
	if err != nil {
		return NativeProgram{}, fmt.Errorf("typescript module: resolve entry %q: %w", entry, err)
	}
	if filepath.Ext(entryPath) != ".ts" && filepath.Ext(entryPath) != ".tsx" {
		return NativeProgram{}, fmt.Errorf("typescript module: entry must be a .ts or .tsx file: %s", entry)
	}
	b := &completeTypeScriptBuilder{
		fs:     fs,
		states: make(map[string]visitState),
		nodes:  make(map[string]*nativeSourceModule),
	}
	if err := b.visit(entryPath); err != nil {
		return NativeProgram{}, err
	}
	if err := b.validateLinks(); err != nil {
		return NativeProgram{}, err
	}
	index := make(map[string]int, len(b.order))
	for i, path := range b.order {
		index[path] = i
	}
	program := NativeProgram{Modules: make([]NativeModule, len(b.order))}
	for i, path := range b.order {
		node := b.nodes[path]
		dependencies := make([]int, len(node.dependencies))
		for j, dep := range node.dependencies {
			depIndex, ok := index[dep]
			if !ok || depIndex >= i {
				return NativeProgram{}, fmt.Errorf("typescript module: %s: invalid dependency order for %s", path, dep)
			}
			dependencies[j] = depIndex
		}
		imports := make([]NativeImport, 0, len(node.imports))
		for _, ref := range node.imports {
			imports = append(imports, NativeImport{Dependency: index[ref.path], Imported: ref.imported, Local: ref.local})
		}
		m, err := compileCompleteNativeModule(path, node.program, dependencies, imports)
		if err != nil {
			return NativeProgram{}, err
		}
		program.Modules[i] = m
	}
	return program, nil
}

type completeTypeScriptBuilder struct {
	fs     *moduleFS
	states map[string]visitState
	nodes  map[string]*nativeSourceModule
	order  []string
	stack  []string
}

func (b *completeTypeScriptBuilder) visit(path string) error {
	switch b.states[path] {
	case complete:
		return nil
	case visiting:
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
		return fmt.Errorf("typescript module cycle: %v", cycle)
	}
	b.states[path] = visiting
	b.stack = append(b.stack, path)
	node, err := analyzeCompleteTypeScriptIn(b.fs, path)
	if err != nil {
		return err
	}
	b.nodes[path] = node
	for _, dep := range node.dependencies {
		if err := b.visit(dep); err != nil {
			return err
		}
	}
	// Expand star exports only after all dependencies are analyzed, retaining explicit
	// local exports and excluding default. Reject ambiguous star bindings.
	seen := map[string]string{}
	for _, dep := range node.stars {
		names := make([]string, 0, len(b.nodes[dep].exports))
		for name := range b.nodes[dep].exports {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if name == "default" {
				continue
			}
			if previous, ok := seen[name]; ok {
				if previous != dep {
					return fmt.Errorf("typescript module: ambiguous star export %q in %s", name, path)
				}
				continue
			}
			if _, ok := node.exports[name]; ok {
				continue
			}
			seen[name] = dep
			local := fmt.Sprintf("__dou_star_%d", len(node.imports))
			node.imports = append(node.imports, nativeImportRef{path: dep, imported: name, local: local})
			node.program.Statements = append(node.program.Statements, frontend.ExportAliasDecl{Local: local, Exported: name})
			node.exports[name] = struct{}{}
		}
	}
	b.stack = b.stack[:len(b.stack)-1]
	b.states[path] = complete
	b.order = append(b.order, path)
	return nil
}

func analyzeCompleteTypeScript(path string) (*nativeSourceModule, error) {
	return analyzeCompleteTypeScriptIn(nil, path)
}
func analyzeCompleteTypeScriptIn(fs *moduleFS, path string) (*nativeSourceModule, error) {
	if fs != nil {
		if _, err := fs.read(path); err != nil {
			return nil, err
		}
	}
	var source *frontend.TypeScriptSourceFile
	var err error
	if fs != nil {
		source, err = frontend.LoadTypeScriptSourceFileWithRoot(path, fs.path)
	} else {
		source, err = frontend.LoadTypeScriptSourceFile(path)
	}
	if err != nil {
		return nil, err
	}
	if err := frontend.ValidateTypeScriptRuntimeContract(source); err != nil {
		return nil, err
	}
	program, err := frontend.LowerCompleteTypeScriptSourceFile(source)
	if err != nil {
		return nil, err
	}
	node := &nativeSourceModule{path: path, program: program, exports: make(map[string]struct{})}
	seenDependencies := make(map[string]struct{})
	seenLocals := make(map[string]string)
	aliases := []frontend.ExportAliasDecl{}
	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
		case frontend.ExportStarDecl:
			dependency, err := resolveIn(fs, path, s.Path)
			if err != nil {
				return nil, err
			}
			if _, ok := seenDependencies[dependency]; !ok {
				seenDependencies[dependency] = struct{}{}
				node.dependencies = append(node.dependencies, dependency)
			}
			node.stars = append(node.stars, dependency)
		case frontend.ImportDecl:
			dependency, err := resolveIn(fs, path, s.Path)
			if err != nil {
				return nil, err
			}
			if _, ok := seenDependencies[dependency]; !ok {
				seenDependencies[dependency] = struct{}{}
				node.dependencies = append(node.dependencies, dependency)
			}
			for _, specifier := range s.Specifiers {
				if _, exists := seenLocals[specifier.Local]; exists {
					return nil, fmt.Errorf("typescript module: %s: duplicate local binding %q", path, specifier.Local)
				}
				seenLocals[specifier.Local] = "import"
				node.imports = append(node.imports, nativeImportRef{path: dependency, imported: specifier.Imported, local: specifier.Local})
			}
		case frontend.VarDecl:
			if err := registerNativeDeclaration(path, s.Name, s.Kind, s.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		case frontend.FunctionDecl:
			if err := registerNativeDeclaration(path, s.Name, "function", s.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		case frontend.ClassDecl:
			if err := registerNativeDeclaration(path, s.Name, "class", s.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		case frontend.ExportAliasDecl:
			aliases = append(aliases, s)
		}
	}
	for _, alias := range aliases {
		if _, ok := seenLocals[alias.Local]; !ok {
			return nil, fmt.Errorf("typescript module: %s: export local %q is not declared", path, alias.Local)
		}
		if _, exists := node.exports[alias.Exported]; exists {
			return nil, fmt.Errorf("typescript module: %s: duplicate export %q", path, alias.Exported)
		}
		node.exports[alias.Exported] = struct{}{}
	}
	return node, nil
}

func (b *completeTypeScriptBuilder) validateLinks() error {
	for _, path := range b.order {
		node := b.nodes[path]
		for _, ref := range node.imports {
			target := b.nodes[ref.path]
			if target == nil {
				return fmt.Errorf("typescript module: %s: unresolved dependency %s", path, ref.path)
			}
			if ref.imported == "*" {
				continue
			}
			if _, ok := target.exports[ref.imported]; !ok {
				return fmt.Errorf("typescript module: %s: import %q from %s: export not found", path, ref.imported, filepath.Base(ref.path))
			}
		}
	}
	return nil
}

func compileCompleteNativeModule(filename string, parsed frontend.NativeProgram, dependencies []int, imports []NativeImport) (NativeModule, error) {
	filtered := frontend.NativeProgram{Statements: make([]frontend.Statement, 0, len(parsed.Statements))}
	aliases := []frontend.ExportAliasDecl{}
	for _, stmt := range parsed.Statements {
		if _, ok := stmt.(frontend.ExportStarDecl); ok {
			continue
		}
		if alias, ok := stmt.(frontend.ExportAliasDecl); ok {
			aliases = append(aliases, alias)
			continue
		}
		filtered.Statements = append(filtered.Statements, stmt)
	}
	m, err := compileNativeModule(filename, filtered, dependencies, imports)
	if err != nil {
		return NativeModule{}, err
	}
	for _, alias := range aliases {
		m.Exports = append(m.Exports, NativeExport{Exported: alias.Exported, Local: alias.Local})
	}
	return m, nil
}
