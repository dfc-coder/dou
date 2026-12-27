package runtime

import (
	"fmt"
	"math"
	"strings"

	"github.com/dfc-coder/dou/internal/module"
)

// resumeLoop is a thin dispatcher: each operation lives in its own method, so
// only the active operation's frame sits on the Go stack. A fat inline switch
// costs ~11 KiB per JS call because Go gives every NativeValue temporary its
// own slot. Operations report JS exceptions by returning them; this loop is
// the single place that routes them to a handler.
func (f *nativeFrame) resumeLoop() (NativeValue, error) {
	var v NativeValue
	for f.ip < len(f.code) {
		ins := &f.code[f.ip]
		f.ip++

		var err error
		switch ins.Op {
		case module.NativePushNumber:
			v = NativeValue{Kind: NativeNumber, Number: ins.Number}
			f.push(v)
		case module.NativePushString:
			v = NativeValue{Kind: NativeString, String: ins.Text}
			f.push(v)
		case module.NativePushBoolean:
			v = NativeValue{Kind: NativeBoolean, Boolean: ins.Bool}
			f.push(v)
		case module.NativePushNull:
			v = NativeValue{Kind: NativeNull}
			f.push(v)
		case module.NativePushUndefined:
			v = NativeValue{Kind: NativeUndefined}
			f.push(v)
		case module.NativePushUninitialized:
			v = NativeValue{Kind: nativeUninitializedKind}
			f.push(v)
		case module.NativeLoadLocal:
			err = f.opLoadLocal(ins)
		case module.NativeStoreLocal, module.NativeStoreVar:
			err = f.opStoreLocal(ins)
		case module.NativeAssignLocal:
			err = f.opAssignLocal(ins)
		case module.NativeMakeArray:
			err = f.opMakeArray(ins)
		case module.NativeMakeObject:
			err = f.opMakeObject(ins)
		case module.NativeLoadProperty:
			err = f.opLoadProperty(ins)
		case module.NativeStoreProperty:
			err = f.opStoreProperty(ins)
		case module.NativeLoadIndex:
			err = f.opLoadIndex()
		case module.NativeStoreIndex:
			err = f.opStoreIndex()
		case module.NativeMakeFunction:
			err = f.opMakeFunction(ins)
		case module.NativeMakeClass:
			err = f.opMakeClass(ins)
		case module.NativeCall, module.NativeCallMethod:
			err = f.opCall(ins)
		case module.NativeConstruct:
			err = f.opConstruct(ins)
		case module.NativeAdd, module.NativeSubtract, module.NativeMultiply, module.NativeDivide:
			err = f.opBinary(ins)
		case module.NativeStrictEqual, module.NativeStrictNotEqual:
			err = f.opStrictEqual(ins)
		case module.NativeInstanceOf:
			err = f.opInstanceOf()
		case module.NativeTypeOfName:
			err = f.opTypeOfName(ins)
		case module.NativeUpdateLocal:
			err = f.opUpdateLocal(ins)
		case module.NativeUpdateProperty, module.NativeUpdateIndex:
			err = f.opUpdateMember(ins)
		case module.NativeExtendedUnary:
			err = f.opExtendedUnary(ins)
		case module.NativeExtendedBinary:
			err = f.opExtendedBinary(ins)
		case module.NativeTemplateString:
			err = f.opTemplateString()
		case module.NativeTypeOf:
			err = f.opTypeOf()
		case module.NativeNot:
			err = f.opNot()
		case module.NativeNegate:
			err = f.opNegate()
		case module.NativeConsoleLog:
			err = f.opConsoleLog(ins)
		case module.NativePop:
			_, err = f.pop()
		case module.NativeEnterScope:
			f.opEnterScope(ins)
		case module.NativeMarkConst:
			if f.env.constants == nil {
				f.env.constants = make(map[string]bool)
			}
			f.env.constants[ins.Text] = true
		case module.NativeCloneScope:
			err = f.opCloneScope()
		case module.NativeLeaveScope:
			err = f.opLeaveScope()
		case module.NativeTryStart:
			err = f.opTryStart(ins)
		case module.NativeTryEnd:
			err = f.opTryEnd()
		case module.NativeJump:
			err = f.opJump(ins)
		case module.NativeBindCaught:
			err = f.opBindCaught(ins)
		case module.NativeThrow:
			err = f.opThrow()
		case module.NativeReturnValue:
			return f.pop()
		case module.NativeReturn:
			return NativeValue{Kind: NativeUndefined}, nil
		default:
			err = f.opPractical(ins)
		}
		if err == nil {
			continue
		}
		if f.routeException(err, &f.ip) {
			continue
		}
		return NativeValue{}, err
	}
	return NativeValue{Kind: NativeUndefined}, nil
}

func (f *nativeFrame) opPractical(ins *module.NativeInstruction) error {
	handled, err := f.executePracticalInstruction(ins)
	if err != nil {
		return err
	}
	if !handled {
		return fmt.Errorf("%s: native runtime: unknown opcode %d", f.path, ins.Op)
	}
	return nil
}

func nativeTDZError(name string) error {
	return nativeReferenceError("Cannot access '" + name + "' before initialization")
}

func (f *nativeFrame) opLoadLocal(ins *module.NativeInstruction) error {
	var value NativeValue
	var ok bool
	if f.env == f.rootEnv && ins.Count > 0 {
		if value, ok = f.env.getSlot(ins.Count - 1); !ok {
			return fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
		}
	} else {
		if value, ok = f.env.get(ins.Text); !ok {
			value, ok = f.runtime.global(ins.Text)
		}
		if !ok {
			return nativeReferenceError(ins.Text + " is not defined")
		}
	}
	if value.Kind == nativeUninitializedKind {
		return nativeTDZError(ins.Text)
	}
	f.push(value)
	return nil
}

func (f *nativeFrame) opStoreLocal(ins *module.NativeInstruction) error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	if ins.Op == module.NativeStoreVar {
		if slot, ok := f.rootEnv.slotNames[ins.Text]; ok {
			f.rootEnv.setSlot(slot, value)
		} else {
			f.rootEnv.set(ins.Text, value)
		}
		return nil
	}
	if f.env == f.rootEnv && ins.Count > 0 {
		if !f.env.setSlot(ins.Count-1, value) {
			return fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
		}
		return nil
	}
	f.env.set(ins.Text, value)
	return nil
}

// resolveLocal finds the binding an assignment or update targets: the frame's
// own slot when the instruction carries one, otherwise a single walk of the
// environment chain. The owning environment decides TDZ and const, so a
// parameter that shadows an outer const stays assignable.
func (f *nativeFrame) resolveLocal(ins *module.NativeInstruction) (*nativeEnv, int, error) {
	if f.env == f.rootEnv && ins.Count > 0 {
		if ins.Count > len(f.env.slots) {
			return nil, 0, fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
		}
		return f.env, ins.Count - 1, nil
	}
	env, slot := f.env.resolve(ins.Text)
	return env, slot, nil
}

func (f *nativeFrame) opAssignLocal(ins *module.NativeInstruction) error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	env, slot, err := f.resolveLocal(ins)
	if err != nil {
		return err
	}
	if env == nil {
		return nativeReferenceError(ins.Text + " is not defined")
	}
	if env.read(slot, ins.Text).Kind == nativeUninitializedKind {
		return nativeTDZError(ins.Text)
	}
	if env.constants[ins.Text] {
		return nativeTypeError("Assignment to constant variable.")
	}
	env.write(slot, ins.Text, value)
	f.push(value)
	return nil
}

func (f *nativeFrame) opMakeArray(ins *module.NativeInstruction) error {
	if ins.Count < 0 || ins.Count > len(f.stack) {
		return fmt.Errorf("%s: native runtime: invalid array element count", f.path)
	}
	elements := make([]NativeValue, ins.Count)
	copy(elements, f.stack[len(f.stack)-ins.Count:])
	f.stack = f.stack[:len(f.stack)-ins.Count]
	f.push(NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: elements}})
	return nil
}

func (f *nativeFrame) opMakeObject(ins *module.NativeInstruction) error {
	if ins.Count < 0 || ins.Count*2 > len(f.stack) {
		return fmt.Errorf("%s: native runtime: invalid object property count", f.path)
	}
	start := len(f.stack) - ins.Count*2
	names := make([]string, ins.Count)
	values := make([]NativeValue, ins.Count)
	for i := 0; i < ins.Count; i++ {
		name, err := f.toPropertyKey(f.stack[start+i*2])
		if err != nil {
			return err
		}
		names[i] = name
		values[i] = f.stack[start+i*2+1]
	}
	f.stack = f.stack[:start]
	object := newNativeObject(nil)
	for i, name := range names {
		kind := ""
		if i < len(ins.Kinds) {
			kind = ins.Kinds[i]
		}
		if kind == "get" || kind == "set" {
			defineNativeAccessor(object, name, kind, values[i])
			continue
		}
		object.set(name, values[i])
	}
	f.push(NativeValue{Kind: NativeObjectValue, Object: object})
	return nil
}

func defineNativeAccessor(object *nativeObject, name, kind string, fn NativeValue) {
	if object.properties == nil {
		object.properties = &nativeObjectProperties{}
	}
	if object.properties.accessors == nil {
		object.properties.accessors = make(map[string]nativeAccessor)
	}
	accessor := object.properties.accessors[name]
	if kind == "get" {
		accessor.getter = fn
	} else {
		accessor.setter = fn
	}
	object.properties.accessors[name] = accessor
	if _, exists := object.get(name); !exists {
		object.set(name, NativeValue{Kind: NativeUndefined})
	}
}

func (f *nativeFrame) opLoadProperty(ins *module.NativeInstruction) error {
	object, err := f.pop()
	if err != nil {
		return err
	}
	value, err := f.loadProperty(object, ins.Text)
	if err != nil {
		return err
	}
	f.push(value)
	return nil
}

func (f *nativeFrame) opStoreProperty(ins *module.NativeInstruction) error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	object, err := f.pop()
	if err != nil {
		return err
	}
	if err := f.storeProperty(object, ins.Text, value); err != nil {
		return err
	}
	f.push(value)
	return nil
}

func (f *nativeFrame) opLoadIndex() error {
	index, err := f.pop()
	if err != nil {
		return err
	}
	object, err := f.pop()
	if err != nil {
		return err
	}
	value, err := f.loadIndex(object, index)
	if err != nil {
		return err
	}
	f.push(value)
	return nil
}

func (f *nativeFrame) opStoreIndex() error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	index, err := f.pop()
	if err != nil {
		return err
	}
	object, err := f.pop()
	if err != nil {
		return err
	}
	if err := f.storeIndex(object, index, value); err != nil {
		return err
	}
	f.push(value)
	return nil
}

func (f *nativeFrame) newFunctionValue(fn *module.NativeFunction) NativeValue {
	return NativeValue{Kind: NativeFunctionValue, Function: &nativeFunction{
		lexicalThis: fn.LexicalThis, name: fn.Name, path: f.path, params: fn.Params, code: fn.Code, module: f.module, closure: f.env,
		layout: f.runtime.functionLayout(f.module, fn),
	}}
}

func (f *nativeFrame) opMakeFunction(ins *module.NativeInstruction) error {
	if ins.Index < 0 || ins.Index >= len(f.module.Functions) {
		return fmt.Errorf("%s: native runtime: invalid function index %d", f.path, ins.Index)
	}
	f.push(f.newFunctionValue(&f.module.Functions[ins.Index]))
	return nil
}

func (f *nativeFrame) opMakeClass(ins *module.NativeInstruction) error {
	if ins.Index < 0 || ins.Index >= len(f.module.Classes) {
		return fmt.Errorf("%s: native runtime: invalid class index %d", f.path, ins.Index)
	}
	class := f.module.Classes[ins.Index]
	entries := make(map[string]NativeValue, len(class.StaticMethods))
	for _, method := range class.StaticMethods {
		if method.Function < 0 || method.Function >= len(f.module.Functions) {
			return fmt.Errorf("%s: native runtime: invalid method function index %d", f.path, method.Function)
		}
		entries[method.Name] = f.newFunctionValue(&f.module.Functions[method.Function])
	}
	f.push(nativeObjectValue(entries))
	return nil
}

func (f *nativeFrame) opCall(ins *module.NativeInstruction) error {
	callee, args, err := f.popCall(ins.Count)
	if err != nil {
		return err
	}
	if callee.Kind == NativeBuiltinValue && callee.Builtin != nil && callee.Builtin.name == nativeAwaitBuiltinName {
		if len(args) != 1 {
			return nativeTypeError("await requires one value")
		}
		return f.suspendAwait(args[0])
	}
	receiver := NativeValue{}
	if ins.Op == module.NativeCallMethod {
		if receiver, err = f.pop(); err != nil {
			return err
		}
	}
	result, err := f.callWithThis(callee, args, receiver)
	if err != nil {
		return err
	}
	f.push(result)
	return nil
}

func (f *nativeFrame) opConstruct(ins *module.NativeInstruction) error {
	callee, args, err := f.popCall(ins.Count)
	if err != nil {
		return err
	}
	result, err := f.construct(callee, args)
	if err != nil {
		return err
	}
	f.push(result)
	return nil
}

func (f *nativeFrame) popPair() (left, right NativeValue, err error) {
	if right, err = f.pop(); err != nil {
		return NativeValue{}, NativeValue{}, err
	}
	if left, err = f.pop(); err != nil {
		return NativeValue{}, NativeValue{}, err
	}
	return left, right, nil
}

func (f *nativeFrame) opBinary(ins *module.NativeInstruction) error {
	left, right, err := f.popPair()
	if err != nil {
		return err
	}
	value, err := f.binary(ins.Op, left, right)
	if err != nil {
		return fmt.Errorf("%s: %w", f.path, err)
	}
	f.push(value)
	return nil
}

func (f *nativeFrame) opStrictEqual(ins *module.NativeInstruction) error {
	left, right, err := f.popPair()
	if err != nil {
		return err
	}
	equal := nativeStrictEqual(left, right)
	if ins.Op == module.NativeStrictNotEqual {
		equal = !equal
	}
	f.push(NativeValue{Kind: NativeBoolean, Boolean: equal})
	return nil
}

func (f *nativeFrame) opInstanceOf() error {
	left, right, err := f.popPair()
	if err != nil {
		return err
	}
	result, err := nativeInstanceOf(left, right)
	if err != nil {
		return fmt.Errorf("%s: %w", f.path, err)
	}
	f.push(NativeValue{Kind: NativeBoolean, Boolean: result})
	return nil
}

func (f *nativeFrame) opTypeOfName(ins *module.NativeInstruction) error {
	value, ok := f.env.get(ins.Text)
	if !ok {
		value, _ = f.runtime.global(ins.Text)
	}
	if value.Kind == nativeUninitializedKind {
		return nativeTDZError(ins.Text)
	}
	f.push(stringValue(nativeTypeOf(value)))
	return nil
}

func (f *nativeFrame) opUpdateLocal(ins *module.NativeInstruction) error {
	env, slot, err := f.resolveLocal(ins)
	if err != nil {
		return err
	}
	if env == nil {
		return nativeReferenceError(ins.Text + " is not defined")
	}
	value := env.read(slot, ins.Text)
	if value.Kind == nativeUninitializedKind {
		return nativeTDZError(ins.Text)
	}
	n := value.Number
	if value.Kind != NativeNumber {
		if n, err = f.toNumber(value); err != nil {
			return err
		}
	}
	if env.constants[ins.Text] {
		return nativeTypeError("Assignment to constant variable.")
	}
	updated := numberValue(n + ins.Number)
	env.write(slot, ins.Text, updated)
	if ins.Bool {
		f.push(updated)
	} else {
		f.push(numberValue(n))
	}
	return nil
}

func (f *nativeFrame) opUpdateMember(ins *module.NativeInstruction) error {
	indexed := ins.Op == module.NativeUpdateIndex
	var key NativeValue
	if indexed {
		index, err := f.pop()
		if err != nil {
			return err
		}
		name, err := f.toPropertyKey(index)
		if err != nil {
			return err
		}
		key = stringValue(name)
	}
	object, err := f.pop()
	if err != nil {
		return err
	}
	var previous NativeValue
	if indexed {
		previous, err = f.loadIndex(object, key)
	} else {
		previous, err = f.loadProperty(object, ins.Text)
	}
	if err != nil {
		return err
	}
	number, err := f.toNumber(previous)
	if err != nil {
		return err
	}
	updated := numberValue(number + ins.Number)
	if indexed {
		err = f.storeIndex(object, key, updated)
	} else {
		err = f.storeProperty(object, ins.Text, updated)
	}
	if err != nil {
		return err
	}
	if ins.Bool {
		f.push(updated)
	} else {
		f.push(numberValue(number))
	}
	return nil
}

func (f *nativeFrame) opExtendedUnary(ins *module.NativeInstruction) error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	n, err := f.toNumber(value)
	if err != nil {
		return err
	}
	switch ins.Text {
	case "++":
		n++
	case "--":
		n--
	case "+":
	default:
		n = float64(^nativeInt32(numberValue(n)))
	}
	f.push(numberValue(n))
	return nil
}

func (f *nativeFrame) opExtendedBinary(ins *module.NativeInstruction) error {
	left, right, err := f.popPair()
	if err != nil {
		return err
	}
	value, err := f.extendedBinary(ins.Text, left, right)
	if err != nil {
		return err
	}
	f.push(value)
	return nil
}

func (f *nativeFrame) opTemplateString() error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	s, err := f.toString(value)
	if err != nil {
		return err
	}
	f.push(stringValue(s))
	return nil
}

func (f *nativeFrame) opTypeOf() error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	f.push(NativeValue{Kind: NativeString, String: nativeTypeOf(value)})
	return nil
}

func (f *nativeFrame) opNot() error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	f.push(NativeValue{Kind: NativeBoolean, Boolean: !nativeTruthy(value)})
	return nil
}

func (f *nativeFrame) opNegate() error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	n, err := f.toNumber(value)
	if err != nil {
		return err
	}
	f.push(numberValue(-n))
	return nil
}

func (f *nativeFrame) opConsoleLog(ins *module.NativeInstruction) error {
	if ins.Count < 0 || ins.Count > len(f.stack) {
		return fmt.Errorf("%s: native runtime: invalid console argument count", f.path)
	}
	args := make([]string, ins.Count)
	start := len(f.stack) - ins.Count
	for i := range args {
		value := f.stack[start+i]
		if value.Kind == NativeNumber && value.Number == 0 && math.Signbit(value.Number) {
			args[i] = "-0"
		} else {
			args[i] = nativeString(value)
		}
	}
	f.stack = f.stack[:start]
	if _, err := fmt.Fprintln(f.runtime.stdout, strings.Join(args, " ")); err != nil {
		return fmt.Errorf("%s: console.log: %w", f.path, err)
	}
	return nil
}

func (f *nativeFrame) opEnterScope(ins *module.NativeInstruction) {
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
}

func (f *nativeFrame) opCloneScope() error {
	if f.env == nil || f.env.parent == nil {
		return fmt.Errorf("%s: native runtime: cannot clone root scope", f.path)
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
	return nil
}

func (f *nativeFrame) opLeaveScope() error {
	if f.env == nil || f.env.parent == nil {
		return fmt.Errorf("%s: native runtime: scope stack underflow", f.path)
	}
	f.env = f.env.parent
	return nil
}

func (f *nativeFrame) opTryStart(ins *module.NativeInstruction) error {
	if ins.Index < 0 || ins.Index >= len(f.code) {
		return fmt.Errorf("%s: native runtime: invalid catch target %d", f.path, ins.Index)
	}
	f.handlers = append(f.handlers, nativeHandler{catchIP: ins.Index, stackDepth: len(f.stack), env: f.env})
	return nil
}

func (f *nativeFrame) opTryEnd() error {
	if len(f.handlers) == 0 {
		return fmt.Errorf("%s: native runtime: try stack underflow", f.path)
	}
	f.handlers = f.handlers[:len(f.handlers)-1]
	return nil
}

func (f *nativeFrame) opJump(ins *module.NativeInstruction) error {
	if ins.Index < 0 || ins.Index > len(f.code) {
		return fmt.Errorf("%s: native runtime: invalid jump target %d", f.path, ins.Index)
	}
	if ins.Index < f.ip {
		if err := f.runtime.tick(); err != nil {
			return err
		}
	}
	f.ip = ins.Index
	return nil
}

func (f *nativeFrame) opBindCaught(ins *module.NativeInstruction) error {
	if f.pendingException == nil {
		return fmt.Errorf("%s: native runtime: catch has no pending exception", f.path)
	}
	if ins.Count > 0 && f.env == f.rootEnv {
		if !f.env.setSlot(ins.Count-1, *f.pendingException) {
			return fmt.Errorf("%s: native runtime: invalid lexical slot %d", f.path, ins.Count-1)
		}
	} else {
		f.env.set(ins.Text, *f.pendingException)
	}
	f.pendingException = nil
	return nil
}

func (f *nativeFrame) opThrow() error {
	value, err := f.pop()
	if err != nil {
		return err
	}
	return fmt.Errorf("%s: %w", f.path, nativeException{value: value})
}
