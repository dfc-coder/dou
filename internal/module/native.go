package module

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dfc-coder/dou/internal/frontend"
)

type NativeOp uint8

const (
	NativePushNumber NativeOp = iota
	NativePushString
	NativePushBoolean
	NativePushNull
	NativePushUndefined
	NativeLoadLocal
	NativeStoreLocal
	NativeLoadProperty
	NativeMakeFunction
	NativeMakeClass
	NativeCall
	NativeAdd
	NativeSubtract
	NativeMultiply
	NativeDivide
	NativeConsoleLog
	NativePop
	NativeReturnValue
	NativeReturn
)

type NativeInstruction struct {
	Op     NativeOp
	Number float64
	Text   string
	Bool   bool
	Count  int
	Index  int
}

type NativeFunction struct {
	Name   string
	Params []string
	Code   []NativeInstruction
}

type NativeClassMethod struct {
	Name     string
	Function int
}

type NativeClass struct {
	Name          string
	StaticMethods []NativeClassMethod
}

type NativeImport struct {
	Dependency int
	Imported   string
	Local      string
}

type NativeExport struct {
	Exported string
	Local    string
}

type NativeModule struct {
	Path         string
	Code         []NativeInstruction
	Dependencies []int
	Imports      []NativeImport
	Exports      []NativeExport
	Functions    []NativeFunction
	Classes      []NativeClass
}

type NativeProgram struct {
	Modules []NativeModule
}

func CompileNative(filename string, source []byte) (NativeProgram, error) {
	parsed, err := frontend.ParseNative(filename, source)
	if err != nil {
		return NativeProgram{}, err
	}
	m, err := compileNativeModule(filename, parsed, nil, nil)
	if err != nil {
		return NativeProgram{}, err
	}
	return NativeProgram{Modules: []NativeModule{m}}, nil
}

func BuildNative(entry string) (NativeProgram, error) {
	entryPath, err := filepath.Abs(entry)
	if err != nil {
		return NativeProgram{}, fmt.Errorf("native module: resolve entry %q: %w", entry, err)
	}
	if filepath.Ext(entryPath) != ".ts" {
		return NativeProgram{}, fmt.Errorf("native module: entry must be a .ts file: %s", entry)
	}

	b := &nativeBuilder{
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
				return NativeProgram{}, fmt.Errorf("native module: %s: invalid dependency order for %s", path, dep)
			}
			dependencies[j] = depIndex
		}

		imports := make([]NativeImport, 0, len(node.imports))
		for _, ref := range node.imports {
			imports = append(imports, NativeImport{
				Dependency: index[ref.path],
				Imported:   ref.imported,
				Local:      ref.local,
			})
		}
		m, err := compileNativeModule(path, node.program, dependencies, imports)
		if err != nil {
			return NativeProgram{}, err
		}
		program.Modules[i] = m
	}
	return program, nil
}

type nativeImportRef struct {
	path     string
	imported string
	local    string
}

type nativeSourceModule struct {
	path         string
	program      frontend.NativeProgram
	dependencies []string
	imports      []nativeImportRef
	exports      map[string]struct{}
}

type nativeBuilder struct {
	states map[string]visitState
	nodes  map[string]*nativeSourceModule
	order  []string
	stack  []string
}

func (b *nativeBuilder) visit(path string) error {
	switch b.states[path] {
	case complete:
		return nil
	case visiting:
		return b.cycleError(path)
	}

	b.states[path] = visiting
	b.stack = append(b.stack, path)

	node, err := analyzeNative(path)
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

func (b *nativeBuilder) cycleError(path string) error {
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
	return fmt.Errorf("native module cycle: %s", strings.Join(cycle, " -> "))
}

func analyzeNative(path string) (*nativeSourceModule, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("native module: read %s: %w", path, err)
	}
	program, err := frontend.ParseNative(path, source)
	if err != nil {
		return nil, err
	}

	node := &nativeSourceModule{
		path:    path,
		program: program,
		exports: make(map[string]struct{}),
	}
	seenDependencies := make(map[string]struct{})
	seenLocals := make(map[string]struct{})

	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
		case frontend.ImportDecl:
			dependency, err := resolve(path, s.Path)
			if err != nil {
				return nil, err
			}
			if _, ok := seenDependencies[dependency]; !ok {
				seenDependencies[dependency] = struct{}{}
				node.dependencies = append(node.dependencies, dependency)
			}
			for _, specifier := range s.Specifiers {
				if _, exists := seenLocals[specifier.Local]; exists {
					return nil, fmt.Errorf("native module: %s: duplicate local binding %q", path, specifier.Local)
				}
				seenLocals[specifier.Local] = struct{}{}
				node.imports = append(node.imports, nativeImportRef{
					path: dependency, imported: specifier.Imported, local: specifier.Local,
				})
			}
		case frontend.VarDecl:
			if err := registerNativeDeclaration(path, s.Name, s.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		case frontend.FunctionDecl:
			if err := registerNativeDeclaration(path, s.Name, s.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		case frontend.ClassDecl:
			if err := registerNativeDeclaration(path, s.Name, s.Exported, seenLocals, node.exports); err != nil {
				return nil, err
			}
		}
	}
	return node, nil
}

func registerNativeDeclaration(path, name string, exported bool, locals, exports map[string]struct{}) error {
	if _, exists := locals[name]; exists {
		return fmt.Errorf("native module: %s: duplicate local binding %q", path, name)
	}
	locals[name] = struct{}{}
	if !exported {
		return nil
	}
	if _, exists := exports[name]; exists {
		return fmt.Errorf("native module: %s: duplicate export %q", path, name)
	}
	exports[name] = struct{}{}
	return nil
}

func (b *nativeBuilder) validateLinks() error {
	for _, path := range b.order {
		node := b.nodes[path]
		for _, ref := range node.imports {
			target := b.nodes[ref.path]
			if target == nil {
				return fmt.Errorf("native module: %s: unresolved dependency %s", path, ref.path)
			}
			if _, ok := target.exports[ref.imported]; !ok {
				return fmt.Errorf("native module: %s: import %q from %s: named export not found", path, ref.imported, filepath.Base(ref.path))
			}
		}
	}
	return nil
}

func compileNativeModule(filename string, parsed frontend.NativeProgram, dependencies []int, imports []NativeImport) (NativeModule, error) {
	c := nativeCompiler{filename: filename}
	var exports []NativeExport
	for _, stmt := range parsed.Statements {
		switch s := stmt.(type) {
		case frontend.ImportDecl:
			continue
		case frontend.VarDecl:
			if s.Exported {
				exports = append(exports, NativeExport{Exported: s.Name, Local: s.Name})
			}
		case frontend.FunctionDecl:
			if s.Exported {
				exports = append(exports, NativeExport{Exported: s.Name, Local: s.Name})
			}
		case frontend.ClassDecl:
			if s.Exported {
				exports = append(exports, NativeExport{Exported: s.Name, Local: s.Name})
			}
		}
		if err := c.statement(stmt); err != nil {
			return NativeModule{}, err
		}
	}
	c.emit(NativeInstruction{Op: NativeReturn})
	return NativeModule{
		Path:         filename,
		Code:         c.code,
		Dependencies: dependencies,
		Imports:      imports,
		Exports:      exports,
		Functions:    c.functions,
		Classes:      c.classes,
	}, nil
}

type nativeCompiler struct {
	filename  string
	code      []NativeInstruction
	functions []NativeFunction
	classes   []NativeClass
}

func (c *nativeCompiler) emit(i NativeInstruction) { c.code = append(c.code, i) }

func (c *nativeCompiler) statement(stmt frontend.Statement) error {
	switch s := stmt.(type) {
	case frontend.ImportDecl:
		return nil
	case frontend.VarDecl:
		if err := c.expression(s.Value); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeStoreLocal, Text: s.Name})
		return nil
	case frontend.FunctionDecl:
		index, err := c.addFunction(s.Name, s.Params, s.Body)
		if err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeMakeFunction, Index: index})
		c.emit(NativeInstruction{Op: NativeStoreLocal, Text: s.Name})
		return nil
	case frontend.ClassDecl:
		classIndex, err := c.addClass(s)
		if err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeMakeClass, Index: classIndex})
		c.emit(NativeInstruction{Op: NativeStoreLocal, Text: s.Name})
		return nil
	case frontend.ReturnStmt:
		if err := c.expression(s.Value); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeReturnValue})
		return nil
	case frontend.ExprStmt:
		if call, ok := s.Expr.(frontend.CallExpr); ok && isConsoleLog(call.Callee) {
			for _, arg := range call.Args {
				if err := c.expression(arg); err != nil {
					return err
				}
			}
			c.emit(NativeInstruction{Op: NativeConsoleLog, Count: len(call.Args)})
			return nil
		}
		if err := c.expression(s.Expr); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativePop})
		return nil
	default:
		return fmt.Errorf("%s: unsupported native statement %T", c.filename, stmt)
	}
}

func (c *nativeCompiler) addFunction(name string, params []string, body []frontend.Statement) (int, error) {
	child := nativeCompiler{filename: c.filename}
	for _, stmt := range body {
		if err := child.statement(stmt); err != nil {
			return 0, err
		}
	}
	child.emit(NativeInstruction{Op: NativePushUndefined})
	child.emit(NativeInstruction{Op: NativeReturnValue})

	base := len(c.functions)
	for i := range child.classes {
		for j := range child.classes[i].StaticMethods {
			child.classes[i].StaticMethods[j].Function += base
		}
	}
	c.functions = append(c.functions, child.functions...)
	classBase := len(c.classes)
	c.classes = append(c.classes, child.classes...)
	for i := range child.code {
		if child.code[i].Op == NativeMakeFunction {
			child.code[i].Index += base
		}
		if child.code[i].Op == NativeMakeClass {
			child.code[i].Index += classBase
		}
	}
	index := len(c.functions)
	c.functions = append(c.functions, NativeFunction{Name: name, Params: params, Code: child.code})
	return index, nil
}

func (c *nativeCompiler) addClass(class frontend.ClassDecl) (int, error) {
	methods := make([]NativeClassMethod, 0, len(class.StaticMethods))
	for _, method := range class.StaticMethods {
		index, err := c.addFunction(class.Name+"."+method.Name, method.Params, method.Body)
		if err != nil {
			return 0, err
		}
		methods = append(methods, NativeClassMethod{Name: method.Name, Function: index})
	}
	index := len(c.classes)
	c.classes = append(c.classes, NativeClass{Name: class.Name, StaticMethods: methods})
	return index, nil
}

func (c *nativeCompiler) expression(expr frontend.Expression) error {
	switch e := expr.(type) {
	case frontend.NumberLiteral:
		c.emit(NativeInstruction{Op: NativePushNumber, Number: e.Value})
	case frontend.StringLiteral:
		c.emit(NativeInstruction{Op: NativePushString, Text: e.Value})
	case frontend.BoolLiteral:
		c.emit(NativeInstruction{Op: NativePushBoolean, Bool: e.Value})
	case frontend.NullLiteral:
		c.emit(NativeInstruction{Op: NativePushNull})
	case frontend.UndefinedLiteral:
		c.emit(NativeInstruction{Op: NativePushUndefined})
	case frontend.Identifier:
		c.emit(NativeInstruction{Op: NativeLoadLocal, Text: e.Name})
	case frontend.BinaryExpr:
		if err := c.expression(e.Left); err != nil {
			return err
		}
		if err := c.expression(e.Right); err != nil {
			return err
		}
		op := map[string]NativeOp{
			"+": NativeAdd,
			"-": NativeSubtract,
			"*": NativeMultiply,
			"/": NativeDivide,
		}[e.Op]
		c.emit(NativeInstruction{Op: op})
	case frontend.MemberExpr:
		if err := c.expression(e.Object); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeLoadProperty, Text: e.Property})
	case frontend.CallExpr:
		if err := c.expression(e.Callee); err != nil {
			return err
		}
		for _, arg := range e.Args {
			if err := c.expression(arg); err != nil {
				return err
			}
		}
		c.emit(NativeInstruction{Op: NativeCall, Count: len(e.Args)})
	default:
		return fmt.Errorf("%s: unsupported native expression %T", c.filename, expr)
	}
	return nil
}

func isConsoleLog(expr frontend.Expression) bool {
	member, ok := expr.(frontend.MemberExpr)
	if !ok || member.Property != "log" {
		return false
	}
	id, ok := member.Object.(frontend.Identifier)
	return ok && id.Name == "console"
}
