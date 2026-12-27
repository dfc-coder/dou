package module

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dfc-coder/dou/internal/frontend"
)

// BuildTypeScript builds the complete module graph from Microsoft's official
// TypeScript SourceFile ASTs. No Dou TypeScript lexer/parser participates in
// this path.
func BuildTypeScript(entry string) (NativeProgram, error) {
	entryPath, err := filepath.Abs(entry)
	if err != nil {
		return NativeProgram{}, fmt.Errorf("typescript module: resolve entry %q: %w", entry, err)
	}
	if filepath.Ext(entryPath) != ".ts" {
		return NativeProgram{}, fmt.Errorf("typescript module: entry must be a .ts file: %s", entry)
	}

	builder := &typeScriptBuilder{
		states: make(map[string]visitState),
		nodes:  make(map[string]*nativeSourceModule),
	}
	if err := builder.visit(entryPath); err != nil {
		return NativeProgram{}, err
	}
	if err := builder.validateLinks(); err != nil {
		return NativeProgram{}, err
	}

	index := make(map[string]int, len(builder.order))
	for i, path := range builder.order {
		index[path] = i
	}

	program := NativeProgram{Modules: make([]NativeModule, len(builder.order))}
	for i, path := range builder.order {
		node := builder.nodes[path]
		dependencies := make([]int, len(node.dependencies))
		for j, dependency := range node.dependencies {
			dependencyIndex, ok := index[dependency]
			if !ok || dependencyIndex >= i {
				return NativeProgram{}, fmt.Errorf("typescript module: %s: invalid dependency order for %s", path, dependency)
			}
			dependencies[j] = dependencyIndex
		}

		imports := make([]NativeImport, 0, len(node.imports))
		for _, ref := range node.imports {
			imports = append(imports, NativeImport{
				Dependency: index[ref.path],
				Imported:   ref.imported,
				Local:      ref.local,
			})
		}
		compiled, err := compileNativeModule(path, node.program, dependencies, imports)
		if err != nil {
			return NativeProgram{}, err
		}
		program.Modules[i] = compiled
	}
	return program, nil
}

type typeScriptBuilder struct {
	states map[string]visitState
	nodes  map[string]*nativeSourceModule
	order  []string
	stack  []string
}

func (b *typeScriptBuilder) visit(path string) error {
	switch b.states[path] {
	case complete:
		return nil
	case visiting:
		return b.cycleError(path)
	}

	b.states[path] = visiting
	b.stack = append(b.stack, path)

	node, err := analyzeTypeScript(path)
	if err != nil {
		return err
	}
	b.nodes[path] = node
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

func (b *typeScriptBuilder) cycleError(path string) error {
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
	return fmt.Errorf("typescript module cycle: %s", strings.Join(cycle, " -> "))
}

func analyzeTypeScript(path string) (*nativeSourceModule, error) {
	source, err := frontend.LoadTypeScriptSourceFile(path)
	if err != nil {
		return nil, err
	}
	if err := frontend.ValidateTypeScriptRuntimeContract(source); err != nil {
		return nil, err
	}
	program, err := frontend.LowerTypeScriptSourceFile(source)
	if err != nil {
		return nil, fmt.Errorf("typescript module: %s: %w", path, err)
	}

	node := &nativeSourceModule{
		path:    path,
		program: program,
		exports: make(map[string]struct{}),
	}
	seenDependencies := make(map[string]struct{})
	seenLocals := make(map[string]string)

	for _, statement := range program.Statements {
		switch current := statement.(type) {
		case frontend.ImportDecl:
			dependency, err := resolve(path, current.Path)
			if err != nil {
				return nil, err
			}
			if _, ok := seenDependencies[dependency]; !ok {
				seenDependencies[dependency] = struct{}{}
				node.dependencies = append(node.dependencies, dependency)
			}
			for _, specifier := range current.Specifiers {
				if _, exists := seenLocals[specifier.Local]; exists {
					return nil, fmt.Errorf("typescript module: %s: duplicate local binding %q", path, specifier.Local)
				}
				seenLocals[specifier.Local] = "import"
				node.imports = append(node.imports, nativeImportRef{
					path: dependency, imported: specifier.Imported, local: specifier.Local,
				})
			}
		case frontend.VarDecl:
			if err := registerNativeDeclaration(path, current.Name, current.Kind, current.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		case frontend.FunctionDecl:
			if err := registerNativeDeclaration(path, current.Name, "function", current.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		case frontend.ClassDecl:
			if err := registerNativeDeclaration(path, current.Name, "class", current.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		}
	}
	return node, nil
}

func (b *typeScriptBuilder) validateLinks() error {
	for _, path := range b.order {
		node := b.nodes[path]
		for _, ref := range node.imports {
			target := b.nodes[ref.path]
			if target == nil {
				return fmt.Errorf("typescript module: %s: unresolved dependency %s", path, ref.path)
			}
			if _, ok := target.exports[ref.imported]; !ok {
				return fmt.Errorf("typescript module: %s: import %q from %s: named export not found", path, ref.imported, filepath.Base(ref.path))
			}
		}
	}
	return nil
}
