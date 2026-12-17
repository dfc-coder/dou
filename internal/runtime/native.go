package runtime

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/dfc-coder/dou/internal/module"
)

type NativeValueKind uint8

const (
	NativeUndefined NativeValueKind = iota
	NativeNull
	NativeBoolean
	NativeNumber
	NativeString
	NativeFunctionValue
	NativeObjectValue
	NativeArrayValue
	NativeUint8ArrayValue
	NativeErrorValue
	NativePromiseValue
	NativeBuiltinValue
	nativeUninitializedKind
)

type NativeValue struct {
	Kind     NativeValueKind
	Number   float64
	String   string
	Boolean  bool
	Function *nativeFunction
	Object   *nativeObject
	Array    *nativeArray
	Bytes    *nativeBytes
	Error    *nativeError
	Promise  *nativePromise
	Builtin  *nativeBuiltin
}

type nativeArray struct {
	props    map[string]NativeValue
	frozen   bool
	elements []NativeValue
}

type nativeError struct {
	name    string
	message string
}

type nativeBuiltin struct {
	invoke   func([]NativeValue) (NativeValue, error)
	name     string
	receiver NativeValue
}

type nativeFunction struct {
	lexicalThis bool
	name        string
	path        string
	params      []string
	code        []module.NativeInstruction
	module      *module.NativeModule
	closure     *nativeEnv
	layout      *nativeSlotLayout
}

type nativeEnv struct {
	slots     []NativeValue
	slotNames map[string]int
	dynamic   map[string]NativeValue
	constants map[string]bool
	parent    *nativeEnv
}

func newNativeEnv(parent *nativeEnv) *nativeEnv {
	return &nativeEnv{parent: parent}
}

func (e *nativeEnv) get(name string) (NativeValue, bool) {
	for env := e; env != nil; env = env.parent {
		if slot, ok := env.slotNames[name]; ok {
			return env.slots[slot], true
		}
		if env.dynamic != nil {
			if value, ok := env.dynamic[name]; ok {
				return value, true
			}
		}
	}
	return NativeValue{}, false
}

func (e *nativeEnv) set(name string, value NativeValue) {
	if slot, ok := e.slotNames[name]; ok {
		e.slots[slot] = value
		return
	}
	if e.dynamic == nil {
		e.dynamic = make(map[string]NativeValue)
	}
	e.dynamic[name] = value
}

func isNativeConstBinding(env *nativeEnv, name string) bool {
	for current := env; current != nil; current = current.parent {
		if current.constants[name] {
			return true
		}
	}
	return false
}

func (e *nativeEnv) assign(name string, value NativeValue) bool {
	for env := e; env != nil; env = env.parent {
		if slot, ok := env.slotNames[name]; ok {
			env.slots[slot] = value
			return true
		}
		if env.dynamic != nil {
			if _, ok := env.dynamic[name]; ok {
				env.dynamic[name] = value
				return true
			}
		}
	}
	return false
}

func RunNative(program module.NativeProgram, stdout io.Writer, programArgs ...string) (runErr error) {
	if err := validateProgramArgs(programArgs); err != nil {
		return err
	}

	r := nativeRuntime{
		stdout:  stdout,
		exports: make([]map[string]NativeValue, len(program.Modules)),
		host:    newNativeHostRuntime(programArgs),
	}
	defer func() {
		r.host.finish(runErr != nil)
	}()

	for i := range program.Modules {
		m := &program.Modules[i]
		importLocals := make([]string, len(m.Imports))
		for j := range m.Imports {
			importLocals[j] = m.Imports[j].Local
		}
		env := newNativeEnv(nil)
		env.applySlotLayout(newNativeSlotLayout(importLocals, m.Code))
		for _, imp := range m.Imports {
			if imp.Dependency < 0 || imp.Dependency >= i {
				return fmt.Errorf("%s: native runtime: invalid import dependency %d", m.Path, imp.Dependency)
			}
			value, ok := r.exports[imp.Dependency][imp.Imported]
			if !ok {
				return fmt.Errorf("%s: native runtime: missing export %q", m.Path, imp.Imported)
			}
			env.set(imp.Local, value)
		}

		frame := nativeFrame{runtime: &r, module: m, path: m.Path, env: env, rootEnv: env}
		if _, err := frame.execute(m.Code); err != nil {
			return err
		}

		values := make(map[string]NativeValue, len(m.Exports))
		for _, exp := range m.Exports {
			value, ok := env.get(exp.Local)
			if !ok {
				return fmt.Errorf("%s: native runtime: export local %q is not initialized", m.Path, exp.Local)
			}
			values[exp.Exported] = value
		}
		r.exports[i] = values
	}
	return r.runUntilIdle()
}

type nativeRuntime struct {
	stdout     io.Writer
	stderr     io.Writer
	exports    []map[string]NativeValue
	microtasks []func() error
	promises   []*nativePromise
	host       *nativeHostRuntime
}

type nativeHandler struct {
	stackDepth int
	catchIP    int
	env        *nativeEnv
}

type nativeFrame struct {
	runtime          *nativeRuntime
	module           *module.NativeModule
	path             string
	stack            []NativeValue
	env              *nativeEnv
	rootEnv          *nativeEnv
	handlers         []nativeHandler
	pendingException *NativeValue
	code             []module.NativeInstruction
	ip               int
	completion       *nativePromise
}

func (f *nativeFrame) execute(code []module.NativeInstruction) (NativeValue, error) {
	f.code = code
	f.ip = 0
	return f.resume()
}

func (f *nativeFrame) resume() (NativeValue, error) {
	for f.ip < len(f.code) {
		ins := f.code[f.ip]
		f.ip++

		switch ins.Op {
		case module.NativePushNumber:
			f.push(NativeValue{Kind: NativeNumber, Number: ins.Number})
		case module.NativePushString:
			f.push(NativeValue{Kind: NativeString, String: ins.Text})
		case module.NativePushBoolean:
			f.push(NativeValue{Kind: NativeBoolean, Boolean: ins.Bool})
		case module.NativePushNull:
			f.push(NativeValue{Kind: NativeNull})
		case module.NativePushUndefined:
			f.push(NativeValue{Kind: NativeUndefined})
		case module.NativePushUninitialized:
			f.push(NativeValue{Kind: nativeUninitializedKind})
		case module.NativeLoadLocal:
			if f.env != f.rootEnv {
				value, ok := f.env.get(ins.Text)
				if !ok {
					value, ok = f.runtime.global(ins.Text)
				}
				if !ok {
					err := nativeException{value: nativeErrorValue("ReferenceError", ins.Text+" is not defined")}
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				if value.Kind == nativeUninitializedKind {
					err := nativeException{value: nativeErrorValue("ReferenceError", "Cannot access '"+ins.Text+"' before initialization")}
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				f.push(value)
				continue
			}
			if ins.Count > 0 {
				value, ok := f.env.getSlot(ins.Count - 1)
				if !ok {
					return NativeValue{}, fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
				}
				if value.Kind == nativeUninitializedKind {
					err := nativeException{value: nativeErrorValue("ReferenceError", "Cannot access '"+ins.Text+"' before initialization")}
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				f.push(value)
				continue
			}
			value, ok := f.env.get(ins.Text)
			if !ok {
				value, ok = f.runtime.global(ins.Text)
			}
			if !ok {
				err := nativeException{value: nativeErrorValue("ReferenceError", ins.Text+" is not defined")}
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			if value.Kind == nativeUninitializedKind {
				err := nativeException{value: nativeErrorValue("ReferenceError", "Cannot access '"+ins.Text+"' before initialization")}
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
		case module.NativeStoreLocal, module.NativeStoreVar:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if ins.Op == module.NativeStoreVar {
				if slot, ok := f.rootEnv.slotNames[ins.Text]; ok {
					f.rootEnv.setSlot(slot, value)
				} else {
					f.rootEnv.set(ins.Text, value)
				}
				continue
			}
			if f.env != f.rootEnv {
				f.env.set(ins.Text, value)
				continue
			}
			if ins.Count > 0 {
				if !f.env.setSlot(ins.Count-1, value) {
					return NativeValue{}, fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
				}
				continue
			}
			f.env.set(ins.Text, value)
		case module.NativeAssignLocal:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if current, ok := f.env.get(ins.Text); ok && current.Kind == nativeUninitializedKind {
				err := nativeException{value: nativeErrorValue("ReferenceError", "Cannot access '"+ins.Text+"' before initialization")}
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			if isNativeConstBinding(f.env, ins.Text) {
				err := nativeTypeError("Assignment to constant variable.")
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			if f.env != f.rootEnv {
				if !f.env.assign(ins.Text, value) {
					err := nativeException{value: nativeErrorValue("ReferenceError", ins.Text+" is not defined")}
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				f.push(value)
				continue
			}
			if ins.Count > 0 {
				if !f.env.setSlot(ins.Count-1, value) {
					return NativeValue{}, fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
				}
				f.push(value)
				continue
			}
			if !f.env.assign(ins.Text, value) {
				err := nativeException{value: nativeErrorValue("ReferenceError", ins.Text+" is not defined")}
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
		case module.NativeMakeArray:
			if ins.Count < 0 || ins.Count > len(f.stack) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid array element count", f.path)
			}
			elements := make([]NativeValue, ins.Count)
			copy(elements, f.stack[len(f.stack)-ins.Count:])
			f.stack = f.stack[:len(f.stack)-ins.Count]
			f.push(NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: elements}})
		case module.NativeMakeObject:
			if ins.Count < 0 || ins.Count*2 > len(f.stack) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid object property count", f.path)
			}
			start := len(f.stack) - ins.Count*2
			names := make([]string, ins.Count)
			values := make([]NativeValue, ins.Count)
			routedKeyException := false
			for i := 0; i < ins.Count; i++ {
				key := f.stack[start+i*2]
				var keyErr error
				names[i], keyErr = f.toPropertyKey(key)
				if keyErr != nil {
					if f.routeException(keyErr, &f.ip) {
						routedKeyException = true
						break
					}
					return NativeValue{}, keyErr
				}
				values[i] = f.stack[start+i*2+1]
			}
			if routedKeyException {
				continue
			}
			f.stack = f.stack[:start]
			object := newNativeObject(nil)
			for i, name := range names {
				kind := ""
				if i < len(ins.Kinds) {
					kind = ins.Kinds[i]
				}
				if kind == "get" || kind == "set" {
					if object.properties == nil {
						object.properties = &nativeObjectProperties{}
					}
					if object.properties.accessors == nil {
						object.properties.accessors = make(map[string]nativeAccessor)
					}
					accessor := object.properties.accessors[name]
					if kind == "get" {
						accessor.getter = values[i]
					} else {
						accessor.setter = values[i]
					}
					object.properties.accessors[name] = accessor
					if _, exists := object.get(name); !exists {
						object.set(name, NativeValue{Kind: NativeUndefined})
					}
					continue
				}
				object.set(name, values[i])
			}
			f.push(NativeValue{Kind: NativeObjectValue, Object: object})
		case module.NativeLoadProperty:
			object, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			value, err := f.loadProperty(object, ins.Text)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
		case module.NativeStoreProperty:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			object, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if err := f.storeProperty(object, ins.Text, value); err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
		case module.NativeLoadIndex:
			index, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			object, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			value, err := f.loadIndex(object, index)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
		case module.NativeStoreIndex:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			index, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			object, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if err := f.storeIndex(object, index, value); err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
		case module.NativeMakeFunction:
			if ins.Index < 0 || ins.Index >= len(f.module.Functions) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid function index %d", f.path, ins.Index)
			}
			fn := &f.module.Functions[ins.Index]
			code := fn.Code
			f.push(NativeValue{Kind: NativeFunctionValue, Function: &nativeFunction{
				lexicalThis: fn.LexicalThis, name: fn.Name, path: f.path, params: fn.Params, code: code, module: f.module, closure: f.env,
				layout: newNativeSlotLayout(fn.Params, code),
			}})
		case module.NativeMakeClass:
			if ins.Index < 0 || ins.Index >= len(f.module.Classes) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid class index %d", f.path, ins.Index)
			}
			class := f.module.Classes[ins.Index]
			entries := make(map[string]NativeValue, len(class.StaticMethods))
			for _, method := range class.StaticMethods {
				if method.Function < 0 || method.Function >= len(f.module.Functions) {
					return NativeValue{}, fmt.Errorf("%s: native runtime: invalid method function index %d", f.path, method.Function)
				}
				fn := &f.module.Functions[method.Function]
				code := fn.Code
				entries[method.Name] = NativeValue{Kind: NativeFunctionValue, Function: &nativeFunction{
					lexicalThis: fn.LexicalThis, name: fn.Name, path: f.path, params: fn.Params, code: code, module: f.module, closure: f.env,
					layout: newNativeSlotLayout(fn.Params, code),
				}}
			}
			f.push(nativeObjectValue(entries))
		case module.NativeCall, module.NativeCallMethod:
			callee, args, err := f.popCall(ins.Count)
			if err != nil {
				return NativeValue{}, err
			}
			if callee.Kind == NativeBuiltinValue && callee.Builtin != nil && callee.Builtin.name == nativeAwaitBuiltinName {
				if len(args) != 1 {
					err := nativeTypeError("await requires one value")
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				if err := f.suspendAwait(args[0]); err != nil {
					if errors.Is(err, errNativeSuspended) {
						return NativeValue{Kind: NativeUndefined}, err
					}
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				continue
			}
			receiver := NativeValue{}
			if ins.Op == module.NativeCallMethod {
				receiver, err = f.pop()
				if err != nil {
					return NativeValue{}, err
				}
			}
			result, err := f.callWithThis(callee, args, receiver)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(result)
		case module.NativeConstruct:
			callee, args, err := f.popCall(ins.Count)
			if err != nil {
				return NativeValue{}, err
			}
			result, err := f.construct(callee, args)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(result)
		case module.NativeAdd, module.NativeSubtract, module.NativeMultiply, module.NativeDivide:
			right, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			left, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			value, err := f.binary(ins.Op, left, right)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, fmt.Errorf("%s: %w", f.path, err)
			}
			f.push(value)
		case module.NativeStrictEqual, module.NativeStrictNotEqual:
			right, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			left, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			equal := nativeStrictEqual(left, right)
			if ins.Op == module.NativeStrictNotEqual {
				equal = !equal
			}
			f.push(NativeValue{Kind: NativeBoolean, Boolean: equal})
		case module.NativeInstanceOf:
			right, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			left, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			result, err := nativeInstanceOf(left, right)
			if err != nil {
				return NativeValue{}, fmt.Errorf("%s: %w", f.path, err)
			}
			f.push(NativeValue{Kind: NativeBoolean, Boolean: result})
		case module.NativeTypeOfName:
			value, ok := f.env.get(ins.Text)
			if !ok {
				value, _ = f.runtime.global(ins.Text)
			}
			if value.Kind == nativeUninitializedKind {
				err := nativeException{value: nativeErrorValue("ReferenceError", "Cannot access '"+ins.Text+"' before initialization")}
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(stringValue(nativeTypeOf(value)))
		case module.NativeUpdateLocal:
			value, ok := f.env.get(ins.Text)
			if !ok || value.Kind == nativeUninitializedKind {
				err := nativeException{value: nativeErrorValue("ReferenceError", "Cannot access '"+ins.Text+"' before initialization")}
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			if isNativeConstBinding(f.env, ins.Text) {
				err := nativeTypeError("Assignment to constant variable.")
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			n, err := f.toNumber(value)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			updated := numberValue(n + ins.Number)
			if !f.env.assign(ins.Text, updated) {
				err := nativeException{value: nativeErrorValue("ReferenceError", ins.Text+" is not defined")}
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			if ins.Bool {
				f.push(updated)
			} else {
				f.push(numberValue(n))
			}
		case module.NativeExtendedUnary:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if ins.Text == "++" || ins.Text == "--" {
				n, err := f.toNumber(value)
				if err != nil {
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				if ins.Text == "++" {
					n++
				} else {
					n--
				}
				f.push(numberValue(n))
			} else if ins.Text == "+" {
				n, err := f.toNumber(value)
				if err != nil {
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				f.push(numberValue(n))
			} else {
				n, err := f.toNumber(value)
				if err != nil {
					if f.routeException(err, &f.ip) {
						continue
					}
					return NativeValue{}, err
				}
				f.push(numberValue(float64(^nativeInt32(numberValue(n)))))
			}
		case module.NativeExtendedBinary:
			right, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			left, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			value, err := f.extendedBinary(ins.Text, left, right)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
		case module.NativeTemplateString:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			s, err := f.toString(value)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(stringValue(s))
		case module.NativeTypeOf:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			f.push(NativeValue{Kind: NativeString, String: nativeTypeOf(value)})
		case module.NativeNot:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			f.push(NativeValue{Kind: NativeBoolean, Boolean: !nativeTruthy(value)})
		case module.NativeNegate:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			n, err := f.toNumber(value)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(numberValue(-n))
		case module.NativeConsoleLog:
			if ins.Count < 0 || ins.Count > len(f.stack) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid console argument count", f.path)
			}
			args := make([]string, ins.Count)
			start := len(f.stack) - ins.Count
			for i := 0; i < ins.Count; i++ {
				value := f.stack[start+i]
				if value.Kind == NativeNumber && value.Number == 0 && math.Signbit(value.Number) {
					args[i] = "-0"
				} else {
					args[i] = nativeString(value)
				}
			}
			f.stack = f.stack[:start]
			if _, err := fmt.Fprintln(f.runtime.stdout, strings.Join(args, " ")); err != nil {
				return NativeValue{}, fmt.Errorf("%s: console.log: %w", f.path, err)
			}
		case module.NativePop:
			if _, err := f.pop(); err != nil {
				return NativeValue{}, err
			}
		case module.NativeEnterScope:
			scope := newNativeEnv(f.env)
			scope.slotNames = make(map[string]int, len(ins.Names))
			scope.slots = make([]NativeValue, len(ins.Names))
			for i, name := range ins.Names {
				scope.slotNames[name] = i
				scope.slots[i] = NativeValue{Kind: nativeUninitializedKind}
			}
			for _, name := range ins.ConstNames {
				if scope.constants == nil {
					scope.constants = make(map[string]bool)
				}
				scope.constants[name] = true
			}
			f.env = scope
		case module.NativeMarkConst:
			if f.env.constants == nil {
				f.env.constants = make(map[string]bool)
			}
			f.env.constants[ins.Text] = true
		case module.NativeCloneScope:
			if f.env == nil || f.env.parent == nil {
				return NativeValue{}, fmt.Errorf("%s: native runtime: cannot clone root scope", f.path)
			}
			clone := newNativeEnv(f.env.parent)
			clone.slotNames = f.env.slotNames
			clone.slots = append([]NativeValue(nil), f.env.slots...)
			if len(f.env.constants) != 0 {
				clone.constants = make(map[string]bool, len(f.env.constants))
				for name, constant := range f.env.constants {
					clone.constants[name] = constant
				}
			}
			if len(f.env.dynamic) != 0 {
				clone.dynamic = make(map[string]NativeValue, len(f.env.dynamic))
				for name, value := range f.env.dynamic {
					clone.dynamic[name] = value
				}
			}
			f.env = clone
		case module.NativeLeaveScope:
			if f.env == nil || f.env.parent == nil {
				return NativeValue{}, fmt.Errorf("%s: native runtime: scope stack underflow", f.path)
			}
			f.env = f.env.parent
		case module.NativeTryStart:
			if ins.Index < 0 || ins.Index >= len(f.code) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid catch target %d", f.path, ins.Index)
			}
			f.handlers = append(f.handlers, nativeHandler{catchIP: ins.Index, stackDepth: len(f.stack), env: f.env})
		case module.NativeTryEnd:
			if len(f.handlers) == 0 {
				return NativeValue{}, fmt.Errorf("%s: native runtime: try stack underflow", f.path)
			}
			f.handlers = f.handlers[:len(f.handlers)-1]
		case module.NativeJump:
			if ins.Index < 0 || ins.Index > len(f.code) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid jump target %d", f.path, ins.Index)
			}
			f.ip = ins.Index
		case module.NativeBindCaught:
			if f.pendingException == nil {
				return NativeValue{}, fmt.Errorf("%s: native runtime: catch has no pending exception", f.path)
			}
			if ins.Count > 0 && f.env == f.rootEnv {
				if !f.env.setSlot(ins.Count-1, *f.pendingException) {
					return NativeValue{}, fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
				}
			} else {
				f.env.set(ins.Text, *f.pendingException)
			}
			f.pendingException = nil
		case module.NativeThrow:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if f.routeException(nativeException{value: value}, &f.ip) {
				continue
			}
			return NativeValue{}, fmt.Errorf("%s: %w", f.path, nativeException{value: value})
		case module.NativeReturnValue:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			return value, nil
		case module.NativeReturn:
			return NativeValue{Kind: NativeUndefined}, nil
		default:
			handled, err := f.executePracticalInstruction(ins)
			if err != nil {
				return NativeValue{}, err
			}
			if handled {
				continue
			}
			return NativeValue{}, fmt.Errorf("%s: native runtime: unknown opcode %d", f.path, ins.Op)
		}
	}
	return NativeValue{Kind: NativeUndefined}, nil
}

func (f *nativeFrame) popCall(count int) (NativeValue, []NativeValue, error) {
	if count < 0 || count > len(f.stack)-1 {
		return NativeValue{}, nil, fmt.Errorf("%s: native runtime: invalid call argument count", f.path)
	}
	args := make([]NativeValue, count)
	for i := count - 1; i >= 0; i-- {
		value, err := f.pop()
		if err != nil {
			return NativeValue{}, nil, err
		}
		args[i] = value
	}
	callee, err := f.pop()
	if err != nil {
		return NativeValue{}, nil, err
	}
	return callee, args, nil
}

func (f *nativeFrame) call(callee NativeValue, args []NativeValue) (NativeValue, error) {
	return f.callWithThis(callee, args, NativeValue{})
}
func (f *nativeFrame) callWithThis(callee NativeValue, args []NativeValue, receiver NativeValue) (NativeValue, error) {
	if callee.Kind == NativeObjectValue && callee.Object != nil {
		if class, ok := callee.Object.data.(*nativeClass); ok {
			return NativeValue{}, nativeTypeError("Class constructor %s cannot be invoked without 'new'", class.name)
		}
	}
	switch callee.Kind {
	case NativeFunctionValue:
		if callee.Function == nil {
			break
		}
		fn := callee.Function
		if isNativeAsyncFunction(fn) {
			return f.startAsyncFunction(fn, args, receiver)
		}
		env := newNativeEnv(fn.closure)
		env.applySlotLayout(fn.layout)
		if !fn.lexicalThis {
			env.set("this", receiver)
		}
		for i, name := range fn.params {
			value := NativeValue{Kind: NativeUndefined}
			if i < len(args) {
				value = args[i]
			}
			env.set(name, value)
		}
		arguments := nativeArgumentsValue(args)
		env.set("__dou_arguments", arguments)
		if !fn.lexicalThis {
			env.set("arguments", arguments)
		}
		child := nativeFrame{runtime: f.runtime, module: fn.module, path: fn.path, env: env, rootEnv: env}
		return child.execute(fn.code)
	case NativeBuiltinValue:
		return f.callBuiltin(callee.Builtin, args)
	}
	return NativeValue{}, nativeTypeError("value of type %s is not callable", nativeTypeName(callee))
}

func (f *nativeFrame) construct(callee NativeValue, args []NativeValue) (NativeValue, error) {
	if callee.Kind == NativeObjectValue && callee.Object != nil {
		if class, ok := callee.Object.data.(*nativeClass); ok {
			obj := nativeObjectValue(nil)
			obj.Object.properties = &nativeObjectProperties{proto: class.prototype}
			result, err := f.constructClass(class, args, obj)
			if err != nil {
				return NativeValue{}, err
			}
			if isNativeObjectResult(result) {
				return result, nil
			}
			return obj, nil
		}
	}
	if callee.Kind == NativeFunctionValue && callee.Function != nil && !callee.Function.lexicalThis && !isNativeAsyncFunction(callee.Function) {
		obj := nativeObjectValue(nil)
		result, err := f.callWithThis(callee, args, obj)
		if err != nil {
			return NativeValue{}, err
		}
		switch result.Kind {
		case NativeObjectValue, NativeArrayValue, NativeFunctionValue, NativePromiseValue, NativeBuiltinValue, NativeErrorValue, NativeUint8ArrayValue:
			return result, nil
		}
		return obj, nil
	}

	if callee.Kind != NativeBuiltinValue || callee.Builtin == nil {
		return NativeValue{}, nativeTypeError("value of type %s is not constructible", nativeTypeName(callee))
	}
	if v, handled, err := f.constructRuntimeObject(callee.Builtin.name, args); handled {
		return v, err
	}
	if callee.Builtin.name == "Promise" {
		return f.constructPromise(args)
	}
	if callee.Builtin.name == "Array" {
		return nativeConstructArray(args)
	}
	if value, handled, err := constructNativeWeb(callee, args); handled {
		return value, err
	}
	name := callee.Builtin.name
	message := ""
	if len(args) > 0 && args[0].Kind != NativeUndefined {
		message = nativeString(args[0])
	}
	switch name {
	case "Error", "TypeError", "RangeError":
		return nativeErrorValue(name, message), nil
	case "String":
		value := ""
		if len(args) > 0 {
			value = nativeString(args[0])
		}
		return nativeObjectValue(map[string]NativeValue{
			"__boxedType":  {Kind: NativeString, String: "String"},
			"__boxedValue": {Kind: NativeString, String: value},
		}), nil
	case "Number":
		value := float64(0)
		if len(args) > 0 {
			if args[0].Kind != NativeNumber {
				return NativeValue{}, nativeTypeError("Number wrapper requires a number in the native subset")
			}
			value = args[0].Number
		}
		return nativeObjectValue(map[string]NativeValue{
			"__boxedType":  {Kind: NativeString, String: "Number"},
			"__boxedValue": {Kind: NativeNumber, Number: value},
		}), nil
	case "Uint8Array":
		return constructNativeUint8Array(args)
	default:
		return NativeValue{}, nativeTypeError("%s is not constructible", name)
	}
}

type nativeClass struct {
	name         string
	ctor, fields NativeValue
	parent       *nativeClass
	errorBase    string
	prototype    *nativeObject
	classObject  *nativeObject
}

func parentPrototype(parent *nativeClass) *nativeObject {
	if parent == nil {
		return nil
	}
	return parent.prototype
}

func isNativeObjectResult(value NativeValue) bool {
	switch value.Kind {
	case NativeObjectValue, NativeArrayValue, NativeFunctionValue, NativePromiseValue, NativeBuiltinValue, NativeErrorValue, NativeUint8ArrayValue:
		return true
	default:
		return false
	}
}

func (f *nativeFrame) constructClass(class *nativeClass, args []NativeValue, receiver NativeValue) (NativeValue, error) {
	if class.errorBase != "" && class.parent == nil {
		if len(args) > 0 && args[0].Kind != NativeUndefined {
			if err := f.storeProperty(receiver, "message", stringValue(nativeString(args[0]))); err != nil {
				return NativeValue{}, err
			}
			if receiver.Object.properties == nil {
				receiver.Object.properties = &nativeObjectProperties{}
			}
			if receiver.Object.properties.nonEnumerable == nil {
				receiver.Object.properties.nonEnumerable = map[string]struct{}{}
			}
			receiver.Object.properties.nonEnumerable["message"] = struct{}{}
		}
	}
	if class.parent != nil {
		if class.ctor.Kind == NativeUndefined {
			if _, err := f.constructClass(class.parent, args, receiver); err != nil {
				return NativeValue{}, err
			}
		} else {
			receiver.Object.properties.superPending = true
			if _, err := f.callWithThis(class.ctor, args, receiver); err != nil {
				return NativeValue{}, err
			}
			if receiver.Object.properties.superPending {
				return NativeValue{}, nativeReferenceError("Must call super constructor in derived class before accessing 'this' or returning from derived constructor")
			}
			return receiver, nil
		}
	}
	if class.fields.Kind != NativeUndefined {
		if _, err := f.callWithThis(class.fields, nil, receiver); err != nil {
			return NativeValue{}, err
		}
	}
	if class.ctor.Kind != NativeUndefined {
		result, err := f.callWithThis(class.ctor, args, receiver)
		if err != nil {
			return NativeValue{}, err
		}
		if isNativeObjectResult(result) {
			return result, nil
		}
	}
	return receiver, nil
}

func (f *nativeFrame) nativeSuperGet(args []NativeValue) (NativeValue, error) {
	class, ok := arg(args, 0).Object.data.(*nativeClass)
	if !ok || class == nil {
		return NativeValue{}, nativeTypeError("Super property is not available")
	}
	static := arg(args, 1).Kind == NativeBoolean && arg(args, 1).Boolean
	receiver := arg(args, 2)
	name := nativePropertyKey(arg(args, 3))
	var start *nativeObject
	if static {
		start = class.classObject.prototype()
	} else {
		start = class.prototype.prototype()
	}
	for current := start; current != nil; current = current.prototype() {
		if current.properties != nil {
			if accessor, found := current.properties.accessors[name]; found {
				if accessor.getter.Kind == NativeUndefined {
					return NativeValue{Kind: NativeUndefined}, nil
				}
				return f.callWithThis(accessor.getter, nil, receiver)
			}
		}
		if value, found := current.get(name); found {
			return value, nil
		}
	}
	return NativeValue{Kind: NativeUndefined}, nil
}

func (f *nativeFrame) nativeSuperCallMethod(args []NativeValue) (NativeValue, error) {
	value, err := f.nativeSuperGet(args[:4])
	if err != nil {
		return NativeValue{}, err
	}
	if value.Kind != NativeFunctionValue {
		return NativeValue{}, nativeTypeError("(intermediate value).%s is not a function", nativePropertyKey(arg(args, 3)))
	}
	return f.callWithThis(value, args[4:], arg(args, 2))
}

func (f *nativeFrame) nativeSuperCall(args []NativeValue) (NativeValue, error) {
	classValue, receiver := arg(args, 0), arg(args, 1)
	class, ok := classValue.Object.data.(*nativeClass)
	if !ok || class.parent == nil {
		return NativeValue{}, nativeTypeError("Super constructor is not available")
	}
	if receiver.Kind != NativeObjectValue || receiver.Object.properties == nil || !receiver.Object.properties.superPending {
		return NativeValue{}, nativeReferenceError("Super constructor may only be called once")
	}
	if _, err := f.constructClass(class.parent, args[2:], receiver); err != nil {
		return NativeValue{}, err
	}
	receiver.Object.properties.superPending = false
	if class.fields.Kind != NativeUndefined {
		if _, err := f.callWithThis(class.fields, nil, receiver); err != nil {
			return NativeValue{}, err
		}
	}
	return NativeValue{Kind: NativeUndefined}, nil
}

func (f *nativeFrame) nativeMakeClass(args []NativeValue) (NativeValue, error) {
	name := nativeString(arg(args, 0))
	var parent *nativeClass
	var parentValue = arg(args, 1)
	if len(args) > 4 && args[4].Kind == NativeBoolean && args[4].Boolean {
		switch parentValue.Kind {
		case NativeNull:
		case NativeObjectValue:
			if parentValue.Object != nil {
				parent, _ = parentValue.Object.data.(*nativeClass)
			}
			if parent == nil {
				return NativeValue{}, nativeTypeError("Class extends value %s is not a constructor or null", nativeString(parentValue))
			}
		case NativeBuiltinValue:
			builtinName := parentValue.Builtin.name
			if isNativeErrorFamily(builtinName) {
				parentPrototype := nativeErrorPrototype(builtinName)
				parent = &nativeClass{name: builtinName, errorBase: builtinName, prototype: parentPrototype}
			} else {
				return NativeValue{}, fmt.Errorf("class extends %s is not supported yet", builtinName)
			}
		default:
			return NativeValue{}, nativeTypeError("Class extends value %s is not a constructor or null", nativeString(parentValue))
		}
	}
	class := &nativeClass{name: name, ctor: arg(args, 2), fields: arg(args, 3), parent: parent, prototype: nativeObjectValue(nil).Object}
	if parent != nil {
		class.errorBase = parent.errorBase
		class.prototype.properties = &nativeObjectProperties{proto: parentPrototype(parent)}
	} else if isNativeErrorFamily(nativeString(parentValue)) && len(args) > 4 && args[4].Kind == NativeBoolean && args[4].Boolean {
		class.errorBase = nativeString(parentValue)
		class.prototype.properties = &nativeObjectProperties{proto: nativeErrorPrototype(class.errorBase)}
	}
	value := nativeObjectValue(nil)
	if parent != nil {
		value.Object.properties = &nativeObjectProperties{proto: parent.classObject}
	}
	value.Object.data = class
	class.classObject = value.Object
	value.Object.set("name", NativeValue{Kind: NativeString, String: name})
	value.Object.set("prototype", NativeValue{Kind: NativeObjectValue, Object: class.prototype})
	if value.Object.properties == nil {
		value.Object.properties = &nativeObjectProperties{}
	}
	value.Object.properties.nonEnumerable = map[string]struct{}{"name": {}, "prototype": {}}
	class.prototype.set("constructor", value)
	if class.prototype.properties == nil {
		class.prototype.properties = &nativeObjectProperties{}
	}
	class.prototype.properties.nonEnumerable = map[string]struct{}{"constructor": {}}
	return value, nil
}

func classTarget(target NativeValue, isStatic bool) (*nativeObject, error) {
	if target.Kind != NativeObjectValue || target.Object == nil {
		return nil, nativeTypeError("class target is not a class")
	}
	class, ok := target.Object.data.(*nativeClass)
	if !ok {
		return nil, nativeTypeError("class target is not a class")
	}
	if isStatic {
		return target.Object, nil
	}
	return class.prototype, nil
}

func (f *nativeFrame) nativeClassMethod(args []NativeValue, _ bool) (NativeValue, error) {
	target := arg(args, 0)
	name := nativePropertyKey(arg(args, 1))
	fn := arg(args, 2)
	isStatic := arg(args, 3).Kind == NativeBoolean && arg(args, 3).Boolean
	object, err := classTarget(target, isStatic)
	if err != nil {
		return NativeValue{}, err
	}
	object.set(name, fn)
	if object.properties == nil {
		object.properties = &nativeObjectProperties{}
	}
	if object.properties.nonEnumerable == nil {
		object.properties.nonEnumerable = map[string]struct{}{}
	}
	object.properties.nonEnumerable[name] = struct{}{}
	return NativeValue{Kind: NativeUndefined}, nil
}

func (f *nativeFrame) nativeClassAccessor(args []NativeValue) (NativeValue, error) {
	target := arg(args, 0)
	name := nativePropertyKey(arg(args, 1))
	getter, setter := arg(args, 2), arg(args, 3)
	isStatic := arg(args, 4).Kind == NativeBoolean && arg(args, 4).Boolean
	object, err := classTarget(target, isStatic)
	if err != nil {
		return NativeValue{}, err
	}
	if object.properties == nil {
		object.properties = &nativeObjectProperties{}
	}
	if object.properties.accessors == nil {
		object.properties.accessors = map[string]nativeAccessor{}
	}
	pair := object.properties.accessors[name]
	if getter.Kind != NativeUndefined {
		pair.getter = getter
	}
	if setter.Kind != NativeUndefined {
		pair.setter = setter
	}
	object.properties.accessors[name] = pair
	if object.properties.nonEnumerable == nil {
		object.properties.nonEnumerable = map[string]struct{}{}
	}
	object.properties.nonEnumerable[name] = struct{}{}
	return NativeValue{Kind: NativeUndefined}, nil
}

func (f *nativeFrame) callBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, error) {
	if builtin == nil {
		return NativeValue{}, nativeTypeError("invalid builtin")
	}
	if builtin.invoke != nil {
		return builtin.invoke(args)
	}
	if value, handled, err := f.nativeBytesBuiltin(builtin, args); handled {
		return value, err
	}
	if value, handled, err := f.callRuntimeObjectBuiltin(builtin, args); handled {
		return value, err
	}
	if value, handled, err := f.callStandardBuiltin(builtin, args); handled {
		return value, err
	}
	if value, handled, err := f.callHostBuiltin(builtin, args); handled {
		return value, err
	}
	if value, handled, err := f.callPromiseBuiltin(builtin, args); handled {
		return value, err
	}
	switch builtin.name {
	case "Error.prototype.toString":
		family := nativeErrorFamily(builtin.receiver)
		if family == "" {
			return NativeValue{}, nativeTypeError("Error.prototype.toString called on incompatible receiver")
		}
		return stringValue(nativeErrorString(builtin.receiver, family)), nil
	case "__dou_make_class":
		return f.nativeMakeClass(args)
	case "__dou_this":
		if len(args) > 0 && args[0].Kind == NativeObjectValue && args[0].Object.properties != nil && args[0].Object.properties.superPending {
			return NativeValue{}, nativeReferenceError("Must call super constructor in derived class before accessing 'this' or returning from derived constructor")
		}
		return arg(args, 0), nil
	case "__dou_super_call":
		return f.nativeSuperCall(args)
	case "__dou_super_get":
		return f.nativeSuperGet(args)
	case "__dou_super_call_method":
		return f.nativeSuperCallMethod(args)
	case "__dou_method":
		return f.nativeClassMethod(args, false)
	case "__dou_accessor":
		return f.nativeClassAccessor(args)
	case "__dou_apply":
		return f.nativeApply(args)
	case "__dou_delete":
		return nativeDelete(args)
	case "__dou_object_rest":
		return f.nativeObjectRest(args)
	case "__dou_values":
		return nativeIterableValues(args)
	case "__dou_keys":
		return nativeEnumerableKeys(args)
	case "Object.assign":
		return f.nativeObjectAssign(args)
	case "Error", "TypeError", "RangeError":
		return f.construct(NativeValue{Kind: NativeBuiltinValue, Builtin: builtin}, args)
	case "console.log", "console.warn", "console.error":
		parts := make([]string, len(args))
		for i, value := range args {
			parts[i] = nativeString(value)
		}
		writer := f.runtime.stdout
		if builtin.name != "console.log" && f.runtime.stderr != nil {
			writer = f.runtime.stderr
		}
		if _, err := fmt.Fprintln(writer, strings.Join(parts, " ")); err != nil {
			return NativeValue{}, fmt.Errorf("%s: console.log: %w", f.path, err)
		}
		return NativeValue{Kind: NativeUndefined}, nil
	case "Array.isArray":
		isArray := len(args) > 0 && args[0].Kind == NativeArrayValue
		return NativeValue{Kind: NativeBoolean, Boolean: isArray}, nil
	default:
		return NativeValue{}, nativeTypeError("unsupported builtin %s", builtin.name)
	}
}

func (f *nativeFrame) loadProperty(value NativeValue, property string) (NativeValue, error) {
	if family := nativeErrorFamily(value); family != "" && property == "toString" {
		return NativeValue{Kind: NativeBuiltinValue, Builtin: &nativeBuiltin{name: "Error.prototype.toString", receiver: value}}, nil
	}
	if result, ok := nativeRuntimeObjectProperty(value, property); ok {
		return result, nil
	}
	if result, ok := nativeStandardProperty(value, property); ok {
		return result, nil
	}
	if result, handled, err := nativeWebProperty(value, property); handled {
		return result, err
	}
	if result, handled, err := nativeBytesProperty(value, property); handled {
		return result, err
	}
	if result, ok := nativePromiseProperty(value, property); ok {
		return result, nil
	}
	if result, ok := nativePromiseStaticProperty(value, property); ok {
		return result, nil
	}
	switch value.Kind {
	case NativeObjectValue:
		if value.Object == nil {
			return NativeValue{Kind: NativeUndefined}, nil
		}
		for current := value.Object; current != nil; current = current.prototype() {
			if current.properties != nil {
				if accessor, ok := current.properties.accessors[property]; ok {
					if accessor.getter.Kind == NativeUndefined {
						return NativeValue{Kind: NativeUndefined}, nil
					}
					return f.callWithThis(accessor.getter, nil, value)
				}
			}
			if result, ok := current.get(property); ok {
				return result, nil
			}
		}
		return NativeValue{Kind: NativeUndefined}, nil
	case NativeArrayValue:
		if value.Array == nil {
			return NativeValue{}, nativeTypeError("invalid array")
		}
		if index, ok := nativeKeyIndex(property); ok {
			if index < uint64(len(value.Array.elements)) {
				return value.Array.elements[index], nil
			}
			return NativeValue{}, nil
		}
		if prop, ok := value.Array.props[property]; ok {
			return prop, nil
		}
		switch property {
		case "length":
			return NativeValue{Kind: NativeNumber, Number: float64(len(value.Array.elements))}, nil
		default:
			return NativeValue{Kind: NativeUndefined}, nil
		}
	case NativeString:
		if property == "length" {
			return NativeValue{Kind: NativeNumber, Number: float64(len([]rune(value.String)))}, nil
		}
		return NativeValue{Kind: NativeUndefined}, nil
	case NativeErrorValue:
		if value.Error == nil {
			return NativeValue{}, nativeTypeError("invalid error value")
		}
		switch property {
		case "name":
			return NativeValue{Kind: NativeString, String: value.Error.name}, nil
		case "message":
			return NativeValue{Kind: NativeString, String: value.Error.message}, nil
		default:
			return NativeValue{Kind: NativeUndefined}, nil
		}
	case NativeBuiltinValue:
		if value.Builtin != nil && value.Builtin.name == "Array" && property == "isArray" {
			return nativeBuiltinValue("Array.isArray", NativeValue{}), nil
		}
		return NativeValue{Kind: NativeUndefined}, nil
	default:
		return NativeValue{}, nativeTypeError("cannot read property %q from %s", property, nativeTypeName(value))
	}
}

func (f *nativeFrame) storeProperty(value NativeValue, property string, assigned NativeValue) error {
	if value.Kind == NativeArrayValue && value.Array != nil && property == "length" {
		n := nativeNumeric(assigned)
		if value.Array.frozen {
			return nativeTypeError("cannot mutate frozen array")
		}
		if math.IsNaN(n) || n < 0 || math.Trunc(n) != n || n > nativeMaxArrayLength {
			return nativeRangeError("invalid or excessive array length")
		}
		i := int(n)
		if i < len(value.Array.elements) {
			clear(value.Array.elements[i:])
			value.Array.elements = value.Array.elements[:i]
		} else {
			value.Array.elements = append(value.Array.elements, make([]NativeValue, i-len(value.Array.elements))...)
		}
		return nil
	}
	if value.Kind == NativeArrayValue && value.Array != nil {
		if value.Array.frozen {
			return nativeTypeError("cannot mutate frozen array")
		}
		if index, ok := nativeKeyIndex(property); ok {
			return f.storeIndex(value, numberValue(float64(index)), assigned)
		}
		if value.Array.props == nil {
			value.Array.props = map[string]NativeValue{}
		}
		value.Array.props[property] = assigned
		return nil
	}
	if value.Kind != NativeObjectValue || value.Object == nil {
		return nativeTypeError("cannot write property %q on %s", property, nativeTypeName(value))
	}
	if value.Object.frozen {
		return nativeTypeError("cannot mutate frozen object")
	}
	for current := value.Object; current != nil; current = current.prototype() {
		if current.properties != nil {
			if accessor, ok := current.properties.accessors[property]; ok {
				if accessor.setter.Kind == NativeUndefined {
					return nativeTypeError("Cannot set property %s of #%s which has only a getter", property, nativeReceiverClassName(value))
				}
				_, err := f.callWithThis(accessor.setter, []NativeValue{assigned}, value)
				return err
			}
		}
		if _, own := current.get(property); own {
			if current != value.Object {
				break
			}
			value.Object.set(property, assigned)
			return nil
		}
	}
	value.Object.set(property, assigned)
	return nil
}

func (f *nativeFrame) loadIndex(value, index NativeValue) (NativeValue, error) {
	if result, handled, err := nativeBytesLoadIndex(value, index); handled {
		return result, err
	}
	switch value.Kind {
	case NativeArrayValue:
		if index.Kind == NativeString {
			if _, ok := nativeKeyIndex(index.String); !ok {
				return f.loadProperty(value, index.String)
			}
		}
		i, err := nativeArrayIndex(index)
		if err != nil {
			return NativeValue{}, err
		}
		if i < 0 || value.Array == nil || i >= len(value.Array.elements) {
			return NativeValue{Kind: NativeUndefined}, nil
		}
		return value.Array.elements[i], nil
	case NativeObjectValue:
		if value.Object == nil {
			return NativeValue{Kind: NativeUndefined}, nil
		}
		key, err := f.toPropertyKey(index)
		if err != nil {
			return NativeValue{}, err
		}
		return f.loadProperty(value, key)
	case NativeString:
		i, err := nativeArrayIndex(index)
		if err != nil {
			return NativeValue{}, err
		}
		runes := []rune(value.String)
		if i < 0 || i >= len(runes) {
			return NativeValue{Kind: NativeUndefined}, nil
		}
		return NativeValue{Kind: NativeString, String: string(runes[i])}, nil
	default:
		return NativeValue{}, nativeTypeError("cannot index %s", nativeTypeName(value))
	}
}

func (f *nativeFrame) storeIndex(value, index, assigned NativeValue) error {
	if handled, err := nativeBytesStoreIndex(value, index, assigned); handled {
		return err
	}
	switch value.Kind {
	case NativeArrayValue:
		if index.Kind == NativeString {
			if _, ok := nativeKeyIndex(index.String); !ok {
				return f.storeProperty(value, index.String, assigned)
			}
		}
		i, err := nativeArrayIndex(index)
		if err != nil {
			return err
		}
		if i < 0 || i >= nativeMaxArrayLength || value.Array == nil {
			return nativeTypeError("invalid or excessive array index")
		}
		if value.Array.frozen {
			return nativeTypeError("cannot mutate frozen array")
		}
		for len(value.Array.elements) <= i {
			value.Array.elements = append(value.Array.elements, NativeValue{Kind: NativeUndefined})
		}
		value.Array.elements[i] = assigned
		return nil
	case NativeObjectValue:
		if value.Object == nil {
			return nativeTypeError("cannot assign index on object")
		}
		if value.Object.frozen {
			return nativeTypeError("cannot mutate frozen object")
		}
		key, err := f.toPropertyKey(index)
		if err != nil {
			return err
		}
		value.Object.set(key, assigned)
		return nil
	default:
		return nativeTypeError("cannot assign index on %s", nativeTypeName(value))
	}
}

func nativeArrayIndex(value NativeValue) (int, error) {
	if value.Kind == NativeString {
		if n, ok := nativeKeyIndex(value.String); ok {
			return int(n), nil
		}
	}
	if value.Kind != NativeNumber || math.Trunc(value.Number) != value.Number || math.IsInf(value.Number, 0) || math.IsNaN(value.Number) || value.Number > float64(math.MaxInt) || value.Number < float64(math.MinInt) {
		return 0, nativeTypeError("array index must be an integer number")
	}
	return int(value.Number), nil
}

func nativePropertyKey(value NativeValue) string {
	if value.Kind == NativeString {
		return value.String
	}
	return nativeString(value)
}

func nativeGlobal(name string) (NativeValue, bool) {
	if value, ok := nativeRuntimeObjectGlobal(name); ok {
		return value, true
	}
	if value, ok := nativeStandardGlobal(name); ok {
		return value, true
	}
	switch name {
	case nativeAsyncMarkerName:
		return NativeValue{Kind: NativeUndefined}, true
	case nativeAwaitBuiltinName:
		return nativeBuiltinValue(nativeAwaitBuiltinName, NativeValue{}), true
	case "__dou_make_class", "__dou_method", "__dou_accessor", "__dou_apply", "__dou_delete", "__dou_object_rest", "__dou_this", "__dou_super_call", "__dou_super_get", "__dou_super_call_method":
		return nativeBuiltinValue(name, NativeValue{}), true
	case "__dou_values":
		return nativeBuiltinValue("__dou_values", NativeValue{}), true
	case "__dou_keys":
		return nativeBuiltinValue("__dou_keys", NativeValue{}), true
	case "Object":
		props := map[string]NativeValue{}
		for _, k := range []string{"assign", "keys", "values", "entries", "hasOwn", "freeze", "isFrozen", "is"} {
			props[k] = nativeBuiltinValue("Object."+k, NativeValue{})
		}
		return nativeObjectValue(props), true
	case "Error", "TypeError", "RangeError", "String", "Number", "Array", "Promise", "Uint8Array":
		return nativeBuiltinValue(name, NativeValue{}), true
	case "console":
		return nativeObjectValue(map[string]NativeValue{
			"log":   nativeBuiltinValue("console.log", NativeValue{}),
			"warn":  nativeBuiltinValue("console.warn", NativeValue{}),
			"error": nativeBuiltinValue("console.error", NativeValue{}),
		}), true
	default:
		return NativeValue{}, false
	}
}

func nativeBuiltinValue(name string, receiver NativeValue) NativeValue {
	return NativeValue{Kind: NativeBuiltinValue, Builtin: &nativeBuiltin{name: name, receiver: receiver}}
}

type nativeException struct{ value NativeValue }

func (e nativeException) Error() string {
	if e.value.Kind == NativeErrorValue && e.value.Error != nil {
		if e.value.Error.message == "" {
			return e.value.Error.name
		}
		return e.value.Error.name + ": " + e.value.Error.message
	}
	return nativeString(e.value)
}

func (f *nativeFrame) routeException(err error, ip *int) bool {
	var exception nativeException
	if !errors.As(err, &exception) || len(f.handlers) == 0 {
		return false
	}
	handler := f.handlers[len(f.handlers)-1]
	f.handlers = f.handlers[:len(f.handlers)-1]
	f.env = handler.env
	if len(f.stack) > handler.stackDepth {
		f.stack = f.stack[:handler.stackDepth]
	}
	value := exception.value
	f.pendingException = &value
	*ip = handler.catchIP
	return true
}

func nativeTypeError(format string, args ...interface{}) error {
	return nativeException{value: nativeErrorValue("TypeError", fmt.Sprintf(format, args...))}
}

func nativeReferenceError(message string) error {
	return nativeException{value: nativeErrorValue("ReferenceError", message)}
}

func (f *nativeFrame) push(value NativeValue) { f.stack = append(f.stack, value) }

func (f *nativeFrame) pop() (NativeValue, error) {
	if len(f.stack) == 0 {
		return NativeValue{}, fmt.Errorf("%s: native runtime: stack underflow", f.path)
	}
	i := len(f.stack) - 1
	value := f.stack[i]
	f.stack = f.stack[:i]
	return value, nil
}

func nativeBinary(op module.NativeOp, left, right NativeValue) (NativeValue, error) {
	if op == module.NativeAdd && (left.Kind == NativeString || right.Kind == NativeString) {
		return NativeValue{Kind: NativeString, String: nativeString(left) + nativeString(right)}, nil
	}
	a, b := nativeNumeric(left), nativeNumeric(right)
	switch op {
	case module.NativeAdd:
		return NativeValue{Kind: NativeNumber, Number: a + b}, nil
	case module.NativeSubtract:
		return NativeValue{Kind: NativeNumber, Number: a - b}, nil
	case module.NativeMultiply:
		return NativeValue{Kind: NativeNumber, Number: a * b}, nil
	case module.NativeDivide:
		return NativeValue{Kind: NativeNumber, Number: a / b}, nil
	default:
		return NativeValue{}, fmt.Errorf("native runtime: unsupported arithmetic opcode %d", op)
	}
}

func nativeStrictEqual(left, right NativeValue) bool {
	if left.Kind != right.Kind {
		return false
	}
	switch left.Kind {
	case NativeUndefined, NativeNull:
		return true
	case NativeBoolean:
		return left.Boolean == right.Boolean
	case NativeNumber:
		return left.Number == right.Number
	case NativeString:
		return left.String == right.String
	case NativeFunctionValue:
		return left.Function == right.Function
	case NativeObjectValue:
		return left.Object == right.Object
	case NativeArrayValue:
		return left.Array == right.Array
	case NativeUint8ArrayValue:
		return left.Bytes == right.Bytes
	case NativeErrorValue:
		return left.Error == right.Error
	case NativePromiseValue:
		return left.Promise == right.Promise
	case NativeBuiltinValue:
		return left.Builtin == right.Builtin
	default:
		return false
	}
}

func nativeReceiverClassName(value NativeValue) string {
	if value.Kind == NativeObjectValue && value.Object != nil {
		for current := value.Object.prototype(); current != nil; current = current.prototype() {
			if ctor, ok := current.get("constructor"); ok && ctor.Kind == NativeObjectValue && ctor.Object != nil {
				if class, ok := ctor.Object.data.(*nativeClass); ok {
					return "<" + class.name + ">"
				}
			}
		}
	}
	return "<Object>"
}

func nativeInstanceOf(value, constructor NativeValue) (bool, error) {
	if constructor.Kind == NativeObjectValue && constructor.Object != nil {
		if class, ok := constructor.Object.data.(*nativeClass); ok {
			if value.Kind != NativeObjectValue || value.Object == nil {
				return false, nil
			}
			for current := value.Object; current != nil; current = current.prototype() {
				if current == class.prototype {
					return true, nil
				}
			}
			return false, nil
		}
	}
	if constructor.Kind == NativeObjectValue && constructor.Object != nil || constructor.Kind == NativeFunctionValue && constructor.Function != nil {
		return false, nil
	}

	if constructor.Kind != NativeBuiltinValue || constructor.Builtin == nil {
		return false, nativeTypeError("right-hand side of instanceof is not a constructor")
	}
	name := constructor.Builtin.name
	switch name {
	case "Error":
		return value.Kind == NativeErrorValue || nativeErrorFamily(value) != "", nil
	case "TypeError", "RangeError", "SyntaxError":
		return value.Kind == NativeErrorValue && value.Error != nil && value.Error.name == name || nativeErrorFamily(value) == name, nil
	case "String", "Number":
		if value.Kind != NativeObjectValue || value.Object == nil {
			return false, nil
		}
		boxed, ok := value.Object.get("__boxedType")
		return ok && boxed.Kind == NativeString && boxed.String == name, nil
	case "Array":
		return value.Kind == NativeArrayValue, nil
	case "Promise":
		return value.Kind == NativePromiseValue, nil
	case "Map", "Set", "Date", "RegExp", "ArrayBuffer":
		if value.Kind != NativeObjectValue || value.Object == nil {
			return false, nil
		}
		switch d := value.Object.data.(type) {
		case *nativeCollection:
			return name == "Map" && d.isMap || name == "Set" && !d.isMap, nil
		case *nativeDate:
			return name == "Date", nil
		case *nativeRegExp:
			return name == "RegExp", nil
		case *nativeArrayBuffer:
			return name == "ArrayBuffer", nil
		}
		return false, nil
	case "Uint8Array":
		return value.Kind == NativeUint8ArrayValue && value.Bytes != nil, nil
	case "TextEncoder", "TextDecoder":
		if value.Kind != NativeObjectValue || value.Object == nil {
			return false, nil
		}
		kind, ok := value.Object.get("__webType")
		return ok && kind.Kind == NativeString && kind.String == name, nil
	default:
		return false, nativeTypeError("unsupported instanceof constructor %s", name)
	}
}

func nativeTruthy(value NativeValue) bool {
	switch value.Kind {
	case NativeUndefined, NativeNull:
		return false
	case NativeBoolean:
		return value.Boolean
	case NativeNumber:
		return value.Number != 0 && !math.IsNaN(value.Number)
	case NativeString:
		return value.String != ""
	default:
		return true
	}
}

func nativeString(value NativeValue) string {
	switch value.Kind {
	case NativeUndefined:
		return "undefined"
	case NativeNull:
		return "null"
	case NativeBoolean:
		return strconv.FormatBool(value.Boolean)
	case NativeNumber:
		return nativeNumberString(value.Number)
	case NativeString:
		return value.String
	case NativeFunctionValue:
		if value.Function == nil {
			return "function"
		}
		return "function " + value.Function.name
	case NativeObjectValue:
		if family := nativeErrorFamily(value); family != "" {
			return nativeErrorString(value, family)
		}
		return "[object Object]"
	case NativeArrayValue:
		if value.Array == nil {
			return ""
		}
		parts := make([]string, len(value.Array.elements))
		for i, item := range value.Array.elements {
			if item.Kind != NativeNull && item.Kind != NativeUndefined {
				parts[i] = nativeString(item)
			}
		}
		return strings.Join(parts, ",")
	case NativeUint8ArrayValue:
		return nativeBytesString(value)
	case NativeErrorValue:
		if value.Error == nil {
			return "Error"
		}
		if value.Error.message == "" {
			return value.Error.name
		}
		return value.Error.name + ": " + value.Error.message
	case NativePromiseValue:
		return "[object Promise]"
	case NativeBuiltinValue:
		if value.Builtin == nil {
			return "function"
		}
		return "function " + value.Builtin.name
	default:
		return "<invalid>"
	}
}

func nativeTypeOf(value NativeValue) string {
	if value.Kind == NativeObjectValue && value.Object != nil {
		if _, ok := value.Object.data.(*nativeClass); ok {
			return "function"
		}
	}
	switch value.Kind {
	case NativeUndefined:
		return "undefined"
	case NativeBoolean:
		return "boolean"
	case NativeNumber:
		return "number"
	case NativeString:
		return "string"
	case NativeFunctionValue, NativeBuiltinValue:
		return "function"
	default:
		return "object"
	}
}

func nativeTypeName(value NativeValue) string {
	if value.Kind == NativeObjectValue && value.Object != nil {
		if _, ok := value.Object.data.(*nativeClass); ok {
			return "function"
		}
	}
	switch value.Kind {
	case NativeUndefined:
		return "undefined"
	case NativeNull:
		return "null"
	case NativeBoolean:
		return "boolean"
	case NativeNumber:
		return "number"
	case NativeString:
		return "string"
	case NativeFunctionValue, NativeBuiltinValue:
		return "function"
	case NativeArrayValue, NativeUint8ArrayValue, NativeObjectValue, NativeErrorValue, NativePromiseValue:
		return "object"
	default:
		return "invalid"
	}
}
