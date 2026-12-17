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

		frame := nativeFrame{runtime: &r, module: m, path: m.Path, env: env}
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
}

type nativeFrame struct {
	runtime          *nativeRuntime
	module           *module.NativeModule
	path             string
	stack            []NativeValue
	env              *nativeEnv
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
		case module.NativeLoadLocal:
			if ins.Count > 0 {
				value, ok := f.env.getSlot(ins.Count - 1)
				if !ok {
					return NativeValue{}, fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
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
			f.push(value)
		case module.NativeStoreLocal:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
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
			for i := 0; i < ins.Count; i++ {
				key := f.stack[start+i*2]
				names[i] = nativePropertyKey(key)
				values[i] = f.stack[start+i*2+1]
			}
			f.stack = f.stack[:start]
			f.push(NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered(names, values)})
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
			value, err := nativeBinary(ins.Op, left, right)
			if err != nil {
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
			f.push(stringValue(nativeTypeOf(value)))
		case module.NativeExtendedUnary:
			value, err := f.pop()
			if err != nil {
				return NativeValue{}, err
			}
			if ins.Text == "+" {
				f.push(numberValue(nativeNumeric(value)))
			} else {
				f.push(numberValue(float64(^nativeInt32(value))))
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
			value, err := nativeExtendedBinary(ins.Text, left, right)
			if err != nil {
				if f.routeException(err, &f.ip) {
					continue
				}
				return NativeValue{}, err
			}
			f.push(value)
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
			f.push(numberValue(-nativeNumeric(value)))
		case module.NativeConsoleLog:
			if ins.Count < 0 || ins.Count > len(f.stack) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid console argument count", f.path)
			}
			args := make([]string, ins.Count)
			start := len(f.stack) - ins.Count
			for i := 0; i < ins.Count; i++ {
				args[i] = nativeString(f.stack[start+i])
			}
			f.stack = f.stack[:start]
			if _, err := fmt.Fprintln(f.runtime.stdout, strings.Join(args, " ")); err != nil {
				return NativeValue{}, fmt.Errorf("%s: console.log: %w", f.path, err)
			}
		case module.NativePop:
			if _, err := f.pop(); err != nil {
				return NativeValue{}, err
			}
		case module.NativeTryStart:
			if ins.Index < 0 || ins.Index >= len(f.code) {
				return NativeValue{}, fmt.Errorf("%s: native runtime: invalid catch target %d", f.path, ins.Index)
			}
			f.handlers = append(f.handlers, nativeHandler{catchIP: ins.Index, stackDepth: len(f.stack)})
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
			if ins.Count > 0 {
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
		child := nativeFrame{runtime: f.runtime, module: fn.module, path: fn.path, env: env}
		return child.execute(fn.code)
	case NativeBuiltinValue:
		return f.callBuiltin(callee.Builtin, args)
	}
	return NativeValue{}, nativeTypeError("value of type %s is not callable", nativeTypeName(callee))
}

func (f *nativeFrame) construct(callee NativeValue, args []NativeValue) (NativeValue, error) {
	if callee.Kind == NativeObjectValue && callee.Object != nil {
		if fn, ok := callee.Object.get("__dou_construct"); ok {
			return f.call(fn, args)
		}
	}
	if callee.Kind == NativeFunctionValue && callee.Function != nil && !callee.Function.lexicalThis && !isNativeAsyncFunction(callee.Function) {
		obj := nativeObjectValue(nil)
		obj.Object.set("__dou_class", callee)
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
		return nativeObjectAssign(args)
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
		result, ok := value.Object.get(property)
		if !ok {
			return NativeValue{Kind: NativeUndefined}, nil
		}
		return result, nil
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
		key := nativePropertyKey(index)
		result, ok := value.Object.get(key)
		if !ok {
			return NativeValue{Kind: NativeUndefined}, nil
		}
		return result, nil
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
		value.Object.set(nativePropertyKey(index), assigned)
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
	case "__dou_apply", "__dou_delete", "__dou_object_rest":
		return nativeBuiltinValue(name, NativeValue{}), true
	case "__dou_values":
		return nativeBuiltinValue("__dou_values", NativeValue{}), true
	case "__dou_keys":
		return nativeBuiltinValue("__dou_keys", NativeValue{}), true
	case "Object":
		props := map[string]NativeValue{}
		for _, k := range []string{"assign", "keys", "values", "entries", "hasOwn", "freeze", "isFrozen"} {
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

func nativeInstanceOf(value, constructor NativeValue) (bool, error) {
	if constructor.Kind == NativeObjectValue && constructor.Object != nil || constructor.Kind == NativeFunctionValue && constructor.Function != nil {
		if value.Kind != NativeObjectValue || value.Object == nil {
			return false, nil
		}
		class, ok := value.Object.get("__dou_class")
		return ok && nativeStrictEqual(class, constructor), nil
	}

	if constructor.Kind != NativeBuiltinValue || constructor.Builtin == nil {
		return false, nativeTypeError("right-hand side of instanceof is not a constructor")
	}
	name := constructor.Builtin.name
	switch name {
	case "Error":
		return value.Kind == NativeErrorValue, nil
	case "TypeError", "RangeError", "SyntaxError":
		return value.Kind == NativeErrorValue && value.Error != nil && value.Error.name == name, nil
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
		if math.IsInf(value.Number, 1) {
			return "Infinity"
		}
		if math.IsInf(value.Number, -1) {
			return "-Infinity"
		}
		if value.Number == 0 {
			return "0"
		}
		if math.Trunc(value.Number) == value.Number {
			return strconv.FormatFloat(value.Number, 'f', -1, 64)
		}
		return strconv.FormatFloat(value.Number, 'g', -1, 64)
	case NativeString:
		return value.String
	case NativeFunctionValue:
		if value.Function == nil {
			return "function"
		}
		return "function " + value.Function.name
	case NativeObjectValue:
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
