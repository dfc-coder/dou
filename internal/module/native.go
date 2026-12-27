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
	NativePushUninitialized
	NativeLoadLocal
	NativeStoreLocal
	NativeStoreVar
	NativeAssignLocal
	NativeMakeArray
	NativeMakeObject
	NativeLoadProperty
	NativeStoreProperty
	NativeLoadIndex
	NativeStoreIndex
	NativeMakeFunction
	NativeMakeClass
	NativeCall
	NativeConstruct
	NativeAdd
	NativeSubtract
	NativeMultiply
	NativeDivide
	NativeModulo
	NativeLessThan
	NativeLessThanOrEqual
	NativeGreaterThan
	NativeGreaterThanOrEqual
	NativeStrictEqual
	NativeStrictNotEqual
	NativeInstanceOf
	NativeTypeOf
	NativeNot
	NativeNegate
	NativeConsoleLog
	NativePop
	NativeTryStart
	NativeTryEnd
	NativeJump
	NativeJumpIfFalse
	NativeJumpIfTrue
	NativeDup
	NativeBindCaught
	NativeThrow
	NativeReturnValue
	NativeReturn
	NativeCallMethod
	NativeTypeOfName
	NativeExtendedBinary
	NativeExtendedUnary
	NativeUpdateLocal
	NativeTemplateString
	NativeEnterScope
	NativeLeaveScope
	NativeMarkConst
	NativeCloneScope
	NativeUpdateProperty
	NativeUpdateIndex
)

type NativeInstruction struct {
	Op         NativeOp
	Number     float64
	Text       string
	Bool       bool
	Count      int
	Index      int
	Names      []string
	Kinds      []string
	ConstNames []string
}

type NativeFunction struct {
	LexicalThis bool
	Name        string
	Params      []string
	Code        []NativeInstruction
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
		return NativeProgram{}, err
	}
	rootPath, err := filepath.EvalSymlinks(filepath.Dir(entryPath))
	if err != nil {
		return NativeProgram{}, err
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return NativeProgram{}, err
	}
	defer root.Close()
	return buildNativeWithFS(entryPath, &moduleFS{root: root, path: rootPath})
}

func buildNativeWithFS(entryPath string, fs *moduleFS) (NativeProgram, error) {
	if filepath.Ext(entryPath) != ".ts" {
		return NativeProgram{}, fmt.Errorf("native module: entry must be a .ts file: %s", entryPath)
	}

	b := &nativeBuilder{
		states: make(map[string]visitState),
		nodes:  make(map[string]*nativeSourceModule),
		fs:     fs,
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
	stars        []string
}

type nativeBuilder struct {
	fs     *moduleFS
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

	node, err := analyzeNativeIn(b.fs, path)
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

func analyzeNative(path string) (*nativeSourceModule, error) { return analyzeNativeIn(nil, path) }
func analyzeNativeIn(fs *moduleFS, path string) (*nativeSourceModule, error) {
	var source []byte
	var err error
	if fs != nil {
		source, err = fs.read(path)
	} else {
		source, err = os.ReadFile(path)
	}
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
	seenLocals := make(map[string]string)

	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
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
					return nil, fmt.Errorf("native module: %s: duplicate local binding %q", path, specifier.Local)
				}
				seenLocals[specifier.Local] = "import"
				node.imports = append(node.imports, nativeImportRef{
					path: dependency, imported: specifier.Imported, local: specifier.Local,
				})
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
		}
	}
	return node, nil
}

func registerNativeDeclaration(path, name, kind string, exported bool, locals map[string]string, exports map[string]struct{}) error {
	if previous, exists := locals[name]; exists && (previous != "var" || kind != "var") {
		return fmt.Errorf("native module: %s: duplicate local binding %q", path, name)
	}
	locals[name] = kind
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
	varExports := collectVarNames(parsed.Statements)
	for _, name := range varExports {
		c.emit(NativeInstruction{Op: NativePushUndefined})
		c.emit(NativeInstruction{Op: NativeStoreVar, Text: name})
	}
	var exports []NativeExport
	for _, stmt := range parsed.Statements {
		if declaration, ok := stmt.(frontend.FunctionDecl); ok {
			index, err := c.addFunction(declaration.Name, declaration.Params, declaration.Body)
			if err != nil {
				return NativeModule{}, err
			}
			c.emit(NativeInstruction{Op: NativeMakeFunction, Index: index})
			c.emit(NativeInstruction{Op: NativeStoreLocal, Text: declaration.Name})
		}
	}
	for _, stmt := range parsed.Statements {
		switch declaration := stmt.(type) {
		case frontend.VarDecl:
			if declaration.Kind == "let" || declaration.Kind == "const" {
				if declaration.Kind == "const" {
					c.emit(NativeInstruction{Op: NativeMarkConst, Text: declaration.Name})
				}
				c.emit(NativeInstruction{Op: NativePushUninitialized})
				c.emit(NativeInstruction{Op: NativeStoreLocal, Text: declaration.Name})
			}
		case frontend.ClassDecl:
			c.emit(NativeInstruction{Op: NativePushUninitialized})
			c.emit(NativeInstruction{Op: NativeStoreLocal, Text: declaration.Name})
		}
	}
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

func collectFunctionDecls(statements []frontend.Statement) []frontend.FunctionDecl {
	var declarations []frontend.FunctionDecl
	var visit func(frontend.Statement)
	visit = func(statement frontend.Statement) {
		switch current := statement.(type) {
		case frontend.FunctionDecl:
			declarations = append(declarations, current)
		case frontend.BlockStmt:
			for _, nested := range current.Body {
				visit(nested)
			}
		case frontend.IfStmt:
			for _, nested := range current.Then {
				visit(nested)
			}
			for _, nested := range current.Else {
				visit(nested)
			}
		case frontend.WhileStmt:
			for _, nested := range current.Body {
				visit(nested)
			}
		case frontend.ForStmt:
			for _, nested := range current.Body {
				visit(nested)
			}
		case frontend.TryCatchStmt:
			for _, nested := range current.TryBody {
				visit(nested)
			}
			for _, nested := range current.CatchBody {
				visit(nested)
			}
			for _, nested := range current.FinallyBody {
				visit(nested)
			}
		}
	}
	for _, statement := range statements {
		visit(statement)
	}
	return declarations
}

func collectVarNames(statements []frontend.Statement) []string {
	seen := make(map[string]bool)
	var names []string
	var visit func(frontend.Statement)
	visit = func(statement frontend.Statement) {
		switch current := statement.(type) {
		case frontend.VarDecl:
			if current.Kind == "var" && !seen[current.Name] {
				seen[current.Name] = true
				names = append(names, current.Name)
			}
		case frontend.BlockStmt:
			for _, nested := range current.Body {
				visit(nested)
			}
		case frontend.IfStmt:
			for _, nested := range current.Then {
				visit(nested)
			}
			for _, nested := range current.Else {
				visit(nested)
			}
		case frontend.WhileStmt:
			for _, nested := range current.Body {
				visit(nested)
			}
		case frontend.ForStmt:
			for _, nested := range current.Init {
				visit(nested)
			}
			for _, nested := range current.Body {
				visit(nested)
			}
		case frontend.TryCatchStmt:
			for _, nested := range current.TryBody {
				visit(nested)
			}
			for _, nested := range current.CatchBody {
				visit(nested)
			}
			for _, nested := range current.FinallyBody {
				visit(nested)
			}
		}
	}
	for _, statement := range statements {
		visit(statement)
	}
	return names
}

type nativeLoopContext struct {
	cleanupDepth int
	scopeDepth   int
	breaks       []int
	continues    []int
}

type nativeCleanup struct {
	body       []frontend.Statement
	scopeDepth int
}

type nativeCompiler struct {
	filename   string
	code       []NativeInstruction
	functions  []NativeFunction
	classes    []NativeClass
	loops      []nativeLoopContext
	cleanups   []nativeCleanup
	scopeDepth int
}

func (c *nativeCompiler) emit(i NativeInstruction) { c.code = append(c.code, i) }

func (c *nativeCompiler) blockStatement(block frontend.BlockStmt) error {
	if !block.Scope {
		for _, child := range block.Body {
			if err := c.statement(child); err != nil {
				return err
			}
		}
		return nil
	}
	names := make([]string, 0)
	constNames := make([]string, 0)
	var collect func(frontend.Statement)
	collect = func(child frontend.Statement) {
		switch declaration := child.(type) {
		case frontend.VarDecl:
			if declaration.Kind == "let" || declaration.Kind == "const" {
				names = append(names, declaration.Name)
				if declaration.Kind == "const" {
					constNames = append(constNames, declaration.Name)
				}
			}
		case frontend.FunctionDecl:
			names = append(names, declaration.Name)
		case frontend.ClassDecl:
			names = append(names, declaration.Name)
		case frontend.IfStmt:
			for _, nested := range declaration.Then {
				collect(nested)
			}
			for _, nested := range declaration.Else {
				collect(nested)
			}
		case frontend.WhileStmt:
			for _, nested := range declaration.Body {
				collect(nested)
			}
		}
	}
	for _, child := range block.Body {
		collect(child)
	}
	if len(names) == 0 {
		for _, child := range block.Body {
			if err := c.statement(child); err != nil {
				return err
			}
		}
		return nil
	}
	c.emit(NativeInstruction{Op: NativeEnterScope, Names: names, ConstNames: constNames})
	c.scopeDepth++
	for _, declaration := range collectFunctionDecls(block.Body) {
		index, err := c.addFunction(declaration.Name, declaration.Params, declaration.Body)
		if err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeMakeFunction, Index: index})
		c.emit(NativeInstruction{Op: NativeStoreLocal, Text: declaration.Name})
	}
	for _, child := range block.Body {
		if err := c.statement(child); err != nil {
			return err
		}
	}
	c.scopeDepth--
	c.emit(NativeInstruction{Op: NativeLeaveScope})
	return nil
}

func (c *nativeCompiler) statement(stmt frontend.Statement) error {
	switch s := stmt.(type) {
	case frontend.BlockStmt:
		return c.blockStatement(s)
	case frontend.ImportDecl:
		return nil
	case frontend.VarDecl:
		if s.Kind == "var" {
			if _, uninitialized := s.Value.(frontend.UndefinedLiteral); uninitialized {
				return nil
			}
			if err := c.expression(s.Value); err != nil {
				return err
			}
			c.emit(NativeInstruction{Op: NativeStoreVar, Text: s.Name})
			return nil
		}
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
	case frontend.IfStmt:
		return c.ifStatement(s)
	case frontend.WhileStmt:
		return c.whileStatement(s)
	case frontend.ForStmt:
		return c.forStatement(s)
	case frontend.BreakStmt:
		return c.loopJump(true)
	case frontend.ContinueStmt:
		return c.loopJump(false)
	case frontend.ReturnStmt:
		if err := c.expression(s.Value); err != nil {
			return err
		}
		if len(c.cleanups) > 0 {
			name := fmt.Sprintf("__dou_return_%d", len(c.code))
			c.emit(NativeInstruction{Op: NativeStoreVar, Text: name})
			if err := c.unwind(0, c.scopeDepth); err != nil {
				return err
			}
			c.emit(NativeInstruction{Op: NativeLoadLocal, Text: name})
		}
		c.emit(NativeInstruction{Op: NativeReturnValue})
		return nil
	case frontend.ThrowStmt:
		if err := c.expression(s.Value); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeThrow})
		return nil
	case frontend.TryCatchStmt:
		return c.tryCatch(s)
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

func (c *nativeCompiler) ifStatement(stmt frontend.IfStmt) error {
	if err := c.expression(stmt.Condition); err != nil {
		return err
	}
	falseJump := len(c.code)
	c.emit(NativeInstruction{Op: NativeJumpIfFalse})
	for _, nested := range stmt.Then {
		if err := c.statement(nested); err != nil {
			return err
		}
	}
	if len(stmt.Else) == 0 {
		c.code[falseJump].Index = len(c.code)
		return nil
	}
	endJump := len(c.code)
	c.emit(NativeInstruction{Op: NativeJump})
	c.code[falseJump].Index = len(c.code)
	for _, nested := range stmt.Else {
		if err := c.statement(nested); err != nil {
			return err
		}
	}
	c.code[endJump].Index = len(c.code)
	return nil
}

func (c *nativeCompiler) whileStatement(stmt frontend.WhileStmt) error {
	conditionStart := len(c.code)
	if err := c.expression(stmt.Condition); err != nil {
		return err
	}
	exitJump := len(c.code)
	c.emit(NativeInstruction{Op: NativeJumpIfFalse})
	loopIndex := len(c.loops)
	c.loops = append(c.loops, nativeLoopContext{cleanupDepth: len(c.cleanups), scopeDepth: c.scopeDepth})
	for _, nested := range stmt.Body {
		if err := c.statement(nested); err != nil {
			return err
		}
	}
	c.patchLoopContinues(loopIndex, conditionStart)
	c.emit(NativeInstruction{Op: NativeJump, Index: conditionStart})
	end := len(c.code)
	c.code[exitJump].Index = end
	c.patchLoopBreaks(loopIndex, end)
	c.loops = c.loops[:loopIndex]
	return nil
}

func (c *nativeCompiler) forStatement(stmt frontend.ForStmt) error {
	if stmt.Scope {
		names, constNames := make([]string, 0), make([]string, 0)
		for _, init := range stmt.Init {
			if declaration, ok := init.(frontend.VarDecl); ok && (declaration.Kind == "let" || declaration.Kind == "const") {
				names = append(names, declaration.Name)
				if declaration.Kind == "const" {
					constNames = append(constNames, declaration.Name)
				}
			}
		}
		if len(names) != 0 {
			c.emit(NativeInstruction{Op: NativeEnterScope, Names: names, ConstNames: constNames})
			c.scopeDepth++
		}
	}
	loopScopeDepth := c.scopeDepth
	for _, init := range stmt.Init {
		if err := c.statement(init); err != nil {
			return err
		}
	}
	conditionStart := len(c.code)
	exitJump := -1
	if stmt.Condition != nil {
		if err := c.expression(stmt.Condition); err != nil {
			return err
		}
		exitJump = len(c.code)
		c.emit(NativeInstruction{Op: NativeJumpIfFalse})
	}
	loopIndex := len(c.loops)
	c.loops = append(c.loops, nativeLoopContext{cleanupDepth: len(c.cleanups), scopeDepth: loopScopeDepth})
	for _, nested := range stmt.Body {
		if err := c.statement(nested); err != nil {
			return err
		}
	}
	postStart := len(c.code)
	c.patchLoopContinues(loopIndex, postStart)
	if stmt.PerIteration {
		c.emit(NativeInstruction{Op: NativeCloneScope})
	}
	if stmt.Post != nil {
		if err := c.expression(stmt.Post); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativePop})
	}
	c.emit(NativeInstruction{Op: NativeJump, Index: conditionStart})
	end := len(c.code)
	if exitJump >= 0 {
		c.code[exitJump].Index = end
	}
	c.patchLoopBreaks(loopIndex, end)
	c.loops = c.loops[:loopIndex]
	if stmt.Scope && len(stmt.Init) != 0 {
		c.emit(NativeInstruction{Op: NativeLeaveScope})
		c.scopeDepth--
	}
	return nil
}

func (c *nativeCompiler) loopJump(isBreak bool) error {
	if len(c.loops) == 0 {
		kind := "continue"
		if isBreak {
			kind = "break"
		}
		return fmt.Errorf("%s: %s outside loop", c.filename, kind)
	}
	loop := c.loops[len(c.loops)-1]
	if err := c.unwind(loop.cleanupDepth, loop.scopeDepth); err != nil {
		return err
	}
	index := len(c.code)
	c.emit(NativeInstruction{Op: NativeJump})
	loopContext := &c.loops[len(c.loops)-1]
	if isBreak {
		loopContext.breaks = append(loopContext.breaks, index)
	} else {
		loopContext.continues = append(loopContext.continues, index)
	}
	return nil
}

func (c *nativeCompiler) patchLoopBreaks(loopIndex, target int) {
	for _, index := range c.loops[loopIndex].breaks {
		c.code[index].Index = target
	}
}

func (c *nativeCompiler) patchLoopContinues(loopIndex, target int) {
	for _, index := range c.loops[loopIndex].continues {
		c.code[index].Index = target
	}
}

// unwind emits scope and finally cleanup while keeping compile-time state at
// the original statement for code emitted after an unreachable abrupt exit.
func (c *nativeCompiler) unwind(cleanupDepth, targetScopeDepth int) error {
	savedDepth, savedCleanups := c.scopeDepth, c.cleanups
	defer func() {
		c.scopeDepth, c.cleanups = savedDepth, savedCleanups
	}()
	for i := len(savedCleanups) - 1; i >= cleanupDepth; i-- {
		c.emit(NativeInstruction{Op: NativeTryEnd})
		c.cleanups = savedCleanups[:i:i]
		for c.scopeDepth > savedCleanups[i].scopeDepth {
			c.emit(NativeInstruction{Op: NativeLeaveScope})
			c.scopeDepth--
		}
		for _, stmt := range savedCleanups[i].body {
			if err := c.statement(stmt); err != nil {
				return err
			}
		}
	}
	for c.scopeDepth > targetScopeDepth {
		c.emit(NativeInstruction{Op: NativeLeaveScope})
		c.scopeDepth--
	}
	return nil
}
func (c *nativeCompiler) tryCatch(stmt frontend.TryCatchStmt) error {
	if stmt.HasFinally {
		tryIndex := len(c.code)
		c.emit(NativeInstruction{Op: NativeTryStart})
		c.cleanups = append(c.cleanups, nativeCleanup{body: stmt.FinallyBody, scopeDepth: c.scopeDepth})
		inner := stmt
		inner.HasFinally = false
		inner.FinallyBody = nil
		if stmt.CatchName != "" {
			if err := c.tryCatch(inner); err != nil {
				return err
			}
		} else {
			for _, nested := range stmt.TryBody {
				if err := c.statement(nested); err != nil {
					return err
				}
			}
		}
		c.cleanups = c.cleanups[:len(c.cleanups)-1]
		c.emit(NativeInstruction{Op: NativeTryEnd})
		for _, nested := range stmt.FinallyBody {
			if err := c.statement(nested); err != nil {
				return err
			}
		}
		jump := len(c.code)
		c.emit(NativeInstruction{Op: NativeJump})
		c.code[tryIndex].Index = len(c.code)
		name := fmt.Sprintf("__dou_finally_%d", tryIndex)
		c.emit(NativeInstruction{Op: NativeBindCaught, Text: name})
		for _, nested := range stmt.FinallyBody {
			if err := c.statement(nested); err != nil {
				return err
			}
		}
		c.emit(NativeInstruction{Op: NativeLoadLocal, Text: name})
		c.emit(NativeInstruction{Op: NativeThrow})
		c.code[jump].Index = len(c.code)
		return nil
	}
	tryIndex := len(c.code)
	c.emit(NativeInstruction{Op: NativeTryStart})
	c.cleanups = append(c.cleanups, nativeCleanup{scopeDepth: c.scopeDepth})
	for _, nested := range stmt.TryBody {
		if err := c.statement(nested); err != nil {
			return err
		}
	}
	c.cleanups = c.cleanups[:len(c.cleanups)-1]
	c.emit(NativeInstruction{Op: NativeTryEnd})
	jump := len(c.code)
	c.emit(NativeInstruction{Op: NativeJump})
	c.code[tryIndex].Index = len(c.code)
	catchNames := []string(nil)
	if stmt.CatchName != "" {
		catchNames = append(catchNames, stmt.CatchName)
		c.emit(NativeInstruction{Op: NativeEnterScope, Names: catchNames})
		c.scopeDepth++
	}
	c.emit(NativeInstruction{Op: NativeBindCaught, Text: stmt.CatchName})
	for _, nested := range stmt.CatchBody {
		if err := c.statement(nested); err != nil {
			return err
		}
	}
	if stmt.CatchName != "" {
		c.scopeDepth--
		c.emit(NativeInstruction{Op: NativeLeaveScope})
	}
	c.code[jump].Index = len(c.code)
	return nil
}

func (c *nativeCompiler) addFunction(name string, params []string, body []frontend.Statement) (int, error) {
	child := nativeCompiler{filename: c.filename}
	bodyStart := 0
	if len(body) > 0 {
		if marker, ok := body[0].(frontend.ExprStmt); ok {
			if identifier, ok := marker.Expr.(frontend.Identifier); ok && identifier.Name == "__dou_async_function__" {
				if err := child.statement(body[0]); err != nil {
					return 0, err
				}
				bodyStart = 1
			}
		}
	}
	parameterNames := make(map[string]bool, len(params))
	for _, name := range params {
		parameterNames[name] = true
	}
	for _, name := range collectVarNames(body[bodyStart:]) {
		if parameterNames[name] {
			continue
		}
		child.emit(NativeInstruction{Op: NativePushUndefined})
		child.emit(NativeInstruction{Op: NativeStoreVar, Text: name})
	}
	for _, stmt := range body[bodyStart:] {
		if err := child.statement(stmt); err != nil {
			return 0, err
		}
	}
	child.emit(NativeInstruction{Op: NativePushUndefined})
	child.emit(NativeInstruction{Op: NativeReturnValue})

	functionBase := len(c.functions)
	classBase := len(c.classes)
	child.relocate(functionBase, classBase)
	c.functions = append(c.functions, child.functions...)
	c.classes = append(c.classes, child.classes...)
	index := len(c.functions)
	c.functions = append(c.functions, NativeFunction{Name: name, Params: params, Code: child.code})
	return index, nil
}

func (c *nativeCompiler) relocate(functionBase, classBase int) {
	for i := range c.classes {
		for j := range c.classes[i].StaticMethods {
			c.classes[i].StaticMethods[j].Function += functionBase
		}
	}
	for i := range c.code {
		switch c.code[i].Op {
		case NativeMakeFunction:
			c.code[i].Index += functionBase
		case NativeMakeClass:
			c.code[i].Index += classBase
		}
	}
	for i := range c.functions {
		for j := range c.functions[i].Code {
			switch c.functions[i].Code[j].Op {
			case NativeMakeFunction:
				c.functions[i].Code[j].Index += functionBase
			case NativeMakeClass:
				c.functions[i].Code[j].Index += classBase
			}
		}
	}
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
	case frontend.ArrayLiteral:
		for _, element := range e.Elements {
			if err := c.expression(element); err != nil {
				return err
			}
		}
		c.emit(NativeInstruction{Op: NativeMakeArray, Count: len(e.Elements)})
	case frontend.ObjectLiteral:
		kinds := make([]string, len(e.Properties))
		for i, property := range e.Properties {
			kinds[i] = property.Kind
			if property.Key != nil {
				if err := c.expression(property.Key); err != nil {
					return err
				}
			} else {
				c.emit(NativeInstruction{Op: NativePushString, Text: property.Name})
			}
			if err := c.expression(property.Value); err != nil {
				return err
			}
		}
		c.emit(NativeInstruction{Op: NativeMakeObject, Count: len(e.Properties), Kinds: kinds})
	case frontend.TemplateLiteral:
		c.emit(NativeInstruction{Op: NativePushString, Text: ""})
		for _, part := range e.Parts {
			if part.Expr != nil {
				if err := c.expression(part.Expr); err != nil {
					return err
				}
			} else {
				c.emit(NativeInstruction{Op: NativePushString, Text: part.Text})
			}
			if part.Expr != nil {
				c.emit(NativeInstruction{Op: NativeTemplateString})
			}
			c.emit(NativeInstruction{Op: NativeAdd})
		}
	case frontend.BinaryExpr:
		if e.Op == "&&" || e.Op == "||" {
			return c.logical(e)
		}
		if err := c.expression(e.Left); err != nil {
			return err
		}
		if err := c.expression(e.Right); err != nil {
			return err
		}
		op, ok := map[string]NativeOp{
			"+": NativeAdd, "-": NativeSubtract, "*": NativeMultiply, "/": NativeDivide, "%": NativeModulo,
			"<": NativeLessThan, "<=": NativeLessThanOrEqual, ">": NativeGreaterThan, ">=": NativeGreaterThanOrEqual,
			"===": NativeStrictEqual, "!==": NativeStrictNotEqual, "instanceof": NativeInstanceOf,
		}[e.Op]
		if !ok {
			switch e.Op {
			case "==", "!=", "**", "&", "|", "^", "<<", ">>", ">>>", "in":
				c.emit(NativeInstruction{Op: NativeExtendedBinary, Text: e.Op})
				return nil
			}
			return fmt.Errorf("%s: unsupported native binary operator %q", c.filename, e.Op)
		}
		c.emit(NativeInstruction{Op: op})
	case frontend.ConditionalExpr:
		return c.conditional(e)
	case frontend.UnaryExpr:
		if e.Op == "typeof" {
			if id, ok := e.Value.(frontend.Identifier); ok {
				c.emit(NativeInstruction{Op: NativeTypeOfName, Text: id.Name})
				return nil
			}
		}
		if err := c.expression(e.Value); err != nil {
			return err
		}
		switch e.Op {
		case "typeof":
			c.emit(NativeInstruction{Op: NativeTypeOf})
		case "!":
			c.emit(NativeInstruction{Op: NativeNot})
		case "-":
			c.emit(NativeInstruction{Op: NativeNegate})
		case "+", "~":
			c.emit(NativeInstruction{Op: NativeExtendedUnary, Text: e.Op})
		default:
			return fmt.Errorf("%s: unsupported native unary operator %q", c.filename, e.Op)
		}
	case frontend.UpdateExpr:
		return c.update(e)
	case frontend.AssignmentExpr:
		return c.assignment(e)
	case frontend.MemberExpr:
		if err := c.expression(e.Object); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeLoadProperty, Text: e.Property})
	case frontend.IndexExpr:
		if err := c.expression(e.Object); err != nil {
			return err
		}
		if err := c.expression(e.Index); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeLoadIndex})
	case frontend.CallExpr:
		op := NativeCall
		switch callee := e.Callee.(type) {
		case frontend.MemberExpr:
			if err := c.expression(callee.Object); err != nil {
				return err
			}
			c.emit(NativeInstruction{Op: NativeDup})
			c.emit(NativeInstruction{Op: NativeLoadProperty, Text: callee.Property})
			op = NativeCallMethod
		case frontend.IndexExpr:
			if err := c.expression(callee.Object); err != nil {
				return err
			}
			c.emit(NativeInstruction{Op: NativeDup})
			if err := c.expression(callee.Index); err != nil {
				return err
			}
			c.emit(NativeInstruction{Op: NativeLoadIndex})
			op = NativeCallMethod
		default:
			if err := c.expression(e.Callee); err != nil {
				return err
			}
		}
		for _, arg := range e.Args {
			if err := c.expression(arg); err != nil {
				return err
			}
		}
		c.emit(NativeInstruction{Op: op, Count: len(e.Args)})
	case frontend.NewExpr:
		if err := c.expression(e.Callee); err != nil {
			return err
		}
		for _, arg := range e.Args {
			if err := c.expression(arg); err != nil {
				return err
			}
		}
		c.emit(NativeInstruction{Op: NativeConstruct, Count: len(e.Args)})
	case frontend.ArrowFunction:
		index, err := c.addFunction("<arrow>", e.Params, e.Body)
		if err != nil {
			return err
		}
		c.functions[index].LexicalThis = true
		c.emit(NativeInstruction{Op: NativeMakeFunction, Index: index})
	case frontend.FunctionExpr:
		index, err := c.addFunction("<function>", e.Params, e.Body)
		if err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeMakeFunction, Index: index})
	default:
		return fmt.Errorf("%s: unsupported native expression %T", c.filename, expr)
	}
	return nil
}

func (c *nativeCompiler) logical(expr frontend.BinaryExpr) error {
	if err := c.expression(expr.Left); err != nil {
		return err
	}
	c.emit(NativeInstruction{Op: NativeDup})
	jump := len(c.code)
	if expr.Op == "&&" {
		c.emit(NativeInstruction{Op: NativeJumpIfFalse})
	} else {
		c.emit(NativeInstruction{Op: NativeJumpIfTrue})
	}
	c.emit(NativeInstruction{Op: NativePop})
	if err := c.expression(expr.Right); err != nil {
		return err
	}
	c.code[jump].Index = len(c.code)
	return nil
}

func (c *nativeCompiler) conditional(expr frontend.ConditionalExpr) error {
	if err := c.expression(expr.Condition); err != nil {
		return err
	}
	falseJump := len(c.code)
	c.emit(NativeInstruction{Op: NativeJumpIfFalse})
	if err := c.expression(expr.Then); err != nil {
		return err
	}
	endJump := len(c.code)
	c.emit(NativeInstruction{Op: NativeJump})
	c.code[falseJump].Index = len(c.code)
	if err := c.expression(expr.Else); err != nil {
		return err
	}
	c.code[endJump].Index = len(c.code)
	return nil
}

func (c *nativeCompiler) update(expr frontend.UpdateExpr) error {
	ins := NativeInstruction{Number: float64(expr.Delta), Bool: expr.Prefix}
	switch target := expr.Target.(type) {
	case frontend.Identifier:
		ins.Op, ins.Text = NativeUpdateLocal, target.Name
	case frontend.MemberExpr:
		if err := c.expression(target.Object); err != nil {
			return err
		}
		ins.Op, ins.Text = NativeUpdateProperty, target.Property
	case frontend.IndexExpr:
		if err := c.expression(target.Object); err != nil {
			return err
		}
		if err := c.expression(target.Index); err != nil {
			return err
		}
		ins.Op = NativeUpdateIndex
	default:
		return fmt.Errorf("%s: unsupported native update target %T", c.filename, expr.Target)
	}
	c.emit(ins)
	return nil
}

func (c *nativeCompiler) assignment(expr frontend.AssignmentExpr) error {
	switch target := expr.Target.(type) {
	case frontend.Identifier:
		if err := c.expression(expr.Value); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeAssignLocal, Text: target.Name})
	case frontend.MemberExpr:
		if err := c.expression(target.Object); err != nil {
			return err
		}
		if err := c.expression(expr.Value); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeStoreProperty, Text: target.Property})
	case frontend.IndexExpr:
		if err := c.expression(target.Object); err != nil {
			return err
		}
		if err := c.expression(target.Index); err != nil {
			return err
		}
		if err := c.expression(expr.Value); err != nil {
			return err
		}
		c.emit(NativeInstruction{Op: NativeStoreIndex})
	default:
		return fmt.Errorf("%s: unsupported native assignment target %T", c.filename, expr.Target)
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
