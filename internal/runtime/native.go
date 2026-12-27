package runtime

import (
	"errors"
	"fmt"
	"io"
	"math"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"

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
	properties  *nativeObject
}

// object lazily creates the ordinary function's own property storage. Calls
// that never inspect or construct a function do not allocate a prototype.
func (fn *nativeFunction) object() *nativeObject {
	if fn.properties == nil {
		fn.properties = newNativeObject(nil)
		if !fn.lexicalThis && !isNativeAsyncFunction(fn) {
			prototype := nativeObjectValue(map[string]NativeValue{
				"constructor": {Kind: NativeFunctionValue, Function: fn},
			})
			fn.properties.set("prototype", prototype)
		}
	}
	return fn.properties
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

// resolve finds the environment that owns name and its slot index, or -1 when
// the binding lives in the environment's dynamic map. It returns a nil
// environment when the name is not declared.
func (e *nativeEnv) resolve(name string) (*nativeEnv, int) {
	for env := e; env != nil; env = env.parent {
		if slot, ok := env.slotNames[name]; ok {
			return env, slot
		}
		if env.dynamic != nil {
			if _, ok := env.dynamic[name]; ok {
				return env, -1
			}
		}
	}
	return nil, 0
}

func (e *nativeEnv) read(slot int, name string) NativeValue {
	if slot >= 0 {
		return e.slots[slot]
	}
	return e.dynamic[name]
}

func (e *nativeEnv) write(slot int, name string, value NativeValue) {
	if slot >= 0 {
		e.slots[slot] = value
		return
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

func RunNative(program module.NativeProgram, stdout io.Writer, programArgs ...string) error {
	return RunNativeWithLimits(program, stdout, Limits{}, programArgs...)
}

func RunNativeWithLimits(program module.NativeProgram, stdout io.Writer, limits Limits, programArgs ...string) (runErr error) {
	if err := validateProgramArgs(programArgs); err != nil {
		return err
	}

	r := newNativeRuntime(stdout, nil, limits, nil, program, programArgs)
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

func newNativeRuntime(stdout, stderr io.Writer, limits Limits, permissions *Permissions, program module.NativeProgram, programArgs []string) nativeRuntime {
	if limits.MaxOutput > 0 {
		stdout = &limitedWriter{writer: stdout, limit: limits.MaxOutput}
	}
	maxDepth := nativeMaxCallDepth
	if limits.MaxStack > 0 {
		maxDepth = limits.MaxStack
	}
	r := nativeRuntime{
		stdout:       stdout,
		stderr:       stderr,
		maxCallDepth: maxDepth,
		limits:       limits,
		started:      time.Now(),
		heapSample:   []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}},
		layouts:      make(map[*module.NativeFunction]*nativeSlotLayout),
		exports:      make([]map[string]NativeValue, len(program.Modules)),
		host:         newNativeHostRuntime(programArgs, permissions),
	}
	r.fuel = r.fuelPeriod()
	return r
}

type nativeRuntime struct {
	stdout       io.Writer
	stderr       io.Writer
	exports      []map[string]NativeValue
	callDepth    int
	maxCallDepth int
	limits       Limits
	started      time.Time
	lastHeapGC   time.Time
	heapSample   []metrics.Sample
	fuel         int32
	microtasks   ring[func() error]
	layouts      map[*module.NativeFunction]*nativeSlotLayout
	stacks       [][]NativeValue
	globals      map[string]NativeValue
	promises     []*nativePromise
	host         *nativeHostRuntime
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

const nativeMaxCallDepth = 10000

func (f *nativeFrame) resume() (NativeValue, error) {
	r := f.runtime
	if err := r.tick(); err != nil {
		return NativeValue{}, err
	}
	r.callDepth++
	if r.callDepth > r.maxCallDepth {
		r.callDepth--
		return NativeValue{}, nativeException{value: nativeErrorValue("RangeError", "Maximum call stack size exceeded")}
	}
	value, err := f.resumeLoop()
	r.callDepth--
	return value, err
}

func (f *nativeFrame) popCall(count int) (NativeValue, []NativeValue, error) {
	if count < 0 || count > len(f.stack)-1 {
		return NativeValue{}, nil, fmt.Errorf("%s: native runtime: invalid call argument count", f.path)
	}
	if start := len(f.stack) - count; f.stack[start-1].Kind == NativeFunctionValue {
		// Script functions copy their arguments into slots, so the arguments can
		// be a view of the operand stack instead of a fresh slice.
		callee, args := f.stack[start-1], f.stack[start:len(f.stack):len(f.stack)]
		f.stack = f.stack[:start-1]
		return callee, args, nil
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
		env := f.runtime.newCallEnv(fn, args, receiver)
		child := nativeFrame{runtime: f.runtime, module: fn.module, path: fn.path, env: env, rootEnv: env, stack: f.runtime.takeStack()}
		value, err := child.execute(fn.code)
		f.runtime.releaseStack(child.stack)
		return value, err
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
		if proto, ok := callee.Function.object().get("prototype"); ok && proto.Kind == NativeObjectValue && proto.Object != nil {
			obj.Object.properties = &nativeObjectProperties{proto: proto.Object}
		}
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
		if len(args) == 1 && args[0].Kind == NativeNumber {
			if err := f.runtime.checkArrayLength(args[0].Number); err != nil {
				return NativeValue{}, err
			}
		}
		return nativeConstructArray(args)
	}
	if value, handled, err := constructNativeWeb(callee, args); handled {
		return value, err
	}
	name := callee.Builtin.name
	if isNativeErrorFamily(name) {
		message := ""
		if len(args) > 0 && args[0].Kind != NativeUndefined {
			var err error
			message, err = f.toString(args[0])
			if err != nil {
				return NativeValue{}, err
			}
		}
		return nativeErrorValue(name, message), nil
	}
	switch name {
	case "Object":
		value := arg(args, 0)
		if isNativeObjectResult(value) {
			return value, nil
		}
		switch value.Kind {
		case NativeString:
			return f.construct(nativeBuiltinValue("String", NativeValue{}), args)
		case NativeNumber:
			return f.construct(nativeBuiltinValue("Number", NativeValue{}), args)
		case NativeBoolean:
			return f.construct(nativeBuiltinValue("Boolean", NativeValue{}), args)
		default:
			return nativeObjectValue(nil), nil
		}
	case "Boolean":
		return nativeObjectValue(map[string]NativeValue{
			"__boxedType":  stringValue("Boolean"),
			"__boxedValue": boolValue(nativeTruthy(arg(args, 0))),
		}), nil
	case "String":
		value := ""
		if len(args) > 0 {
			var err error
			value, err = f.toString(args[0])
			if err != nil {
				return NativeValue{}, err
			}
		}
		return nativeObjectValue(map[string]NativeValue{
			"__boxedType":  {Kind: NativeString, String: "String"},
			"__boxedValue": {Kind: NativeString, String: value},
		}), nil
	case "Number":
		value := float64(0)
		if len(args) > 0 {
			var err error
			value, err = f.toNumber(args[0])
			if err != nil {
				return NativeValue{}, err
			}
		}
		return nativeObjectValue(map[string]NativeValue{
			"__boxedType":  {Kind: NativeString, String: "Number"},
			"__boxedValue": {Kind: NativeNumber, Number: value},
		}), nil
	case "Uint8Array":
		if len(args) > 0 && args[0].Kind == NativeNumber {
			if err := f.runtime.checkArrayLength(args[0].Number); err != nil {
				return NativeValue{}, nativeRangeError("Invalid typed array length")
			}
		}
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
	case "Object", "Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError":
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
	case NativeFunctionValue:
		if value.Function == nil {
			return NativeValue{Kind: NativeUndefined}, nil
		}
		if result, ok := value.Function.object().get(property); ok {
			return result, nil
		}
		if property == "name" {
			return stringValue(value.Function.name), nil
		}
		return NativeValue{Kind: NativeUndefined}, nil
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
		case "constructor":
			if constructor, ok := f.runtime.global(value.Error.name); ok {
				return constructor, nil
			}
			return NativeValue{}, nil
		default:
			return NativeValue{Kind: NativeUndefined}, nil
		}
	case NativeBuiltinValue:
		if value.Builtin != nil {
			if property == "name" {
				name := value.Builtin.name
				if i := strings.LastIndexByte(name, '.'); i >= 0 {
					name = name[i+1:]
				}
				return stringValue(name), nil
			}
			if value.Builtin.name == "Object" {
				switch property {
				case "assign", "keys", "values", "entries", "hasOwn", "freeze", "isFrozen", "is", "defineProperty", "getOwnPropertyDescriptor":
					return nativeBuiltinValue("Object."+property, NativeValue{}), nil
				}
			}
			if value.Builtin.name == "Array" && property == "isArray" {
				return nativeBuiltinValue("Array.isArray", NativeValue{}), nil
			}
		}
		return NativeValue{Kind: NativeUndefined}, nil
	default:
		return NativeValue{}, nativeTypeError("cannot read property %q from %s", property, nativeTypeName(value))
	}
}

func (f *nativeFrame) storeProperty(value NativeValue, property string, assigned NativeValue) error {
	if value.Kind == NativeFunctionValue && value.Function != nil {
		value.Function.object().set(property, assigned)
		return nil
	}
	if value.Kind == NativeArrayValue && value.Array != nil && property == "length" {
		n := nativeNumeric(assigned)
		if value.Array.frozen {
			return nativeTypeError("cannot mutate frozen array")
		}
		if math.IsNaN(n) || n < 0 || math.Trunc(n) != n || n > nativeMaxArrayLength {
			return nativeRangeError("invalid or excessive array length")
		}
		i := int(n)
		if i > len(value.Array.elements) {
			if err := f.runtime.checkArrayLength(n); err != nil {
				return err
			}
		}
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
			if current.frozen {
				return nativeTypeError("cannot mutate frozen object")
			}
			if current.properties != nil && nativeFlag(current.properties.nonWritable, property) {
				return nativeTypeError("cannot assign to read-only property %q", property)
			}
			if current != value.Object {
				break
			}
			value.Object.set(property, assigned)
			return nil
		}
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
	case NativeFunctionValue:
		key, err := f.toPropertyKey(index)
		if err != nil {
			return NativeValue{}, err
		}
		return f.loadProperty(value, key)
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
	case NativeFunctionValue:
		key, err := f.toPropertyKey(index)
		if err != nil {
			return err
		}
		return f.storeProperty(value, key, assigned)
	case NativeObjectValue:
		if value.Object == nil {
			return nativeTypeError("cannot assign index on object")
		}
		key, err := f.toPropertyKey(index)
		if err != nil {
			return err
		}
		return f.storeProperty(value, key, assigned)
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
	case "Object", "Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError", "String", "Number", "Array", "Promise", "Uint8Array":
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
	if constructor.Kind == NativeFunctionValue && constructor.Function != nil {
		if !isNativeObjectResult(value) {
			return false, nil
		}
		prototype, ok := constructor.Function.object().get("prototype")
		if !ok || prototype.Kind != NativeObjectValue || prototype.Object == nil {
			return false, nativeTypeError("Function has non-object prototype in instanceof check")
		}
		if value.Kind == NativeObjectValue && value.Object != nil {
			for current := value.Object.prototype(); current != nil; current = current.prototype() {
				if current == prototype.Object {
					return true, nil
				}
			}
		}
		return false, nil
	}
	if constructor.Kind == NativeObjectValue && constructor.Object != nil {
		return false, nil
	}

	if constructor.Kind != NativeBuiltinValue || constructor.Builtin == nil {
		return false, nativeTypeError("right-hand side of instanceof is not a constructor")
	}
	name := constructor.Builtin.name
	switch name {
	case "Error":
		return value.Kind == NativeErrorValue || nativeErrorFamily(value) != "", nil
	case "TypeError", "RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError":
		return value.Kind == NativeErrorValue && value.Error != nil && value.Error.name == name || nativeErrorFamily(value) == name, nil
	case "Object":
		return isNativeObjectResult(value), nil
	case "String", "Number", "Boolean":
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
