from pathlib import Path


def replace_once(path: str, old: str, new: str) -> None:
    p = Path(path)
    text = p.read_text()
    if old not in text:
        raise SystemExit(f"expected patch anchor not found in {path}: {old[:120]!r}")
    p.write_text(text.replace(old, new, 1))


replace_once(
    "internal/runtime/native.go",
    "\t\tfor i, name := range fn.params {\n\t\t\tvalue := NativeValue{Kind: NativeUndefined}\n\t\t\tif i < len(args) {\n\t\t\t\tvalue = args[i]\n\t\t\t}\n\t\t\tenv.set(name, value)\n\t\t}\n\t\tchild := nativeFrame{runtime: f.runtime, module: fn.module, path: fn.path, env: env}\n",
    "\t\tfor i, name := range fn.params {\n\t\t\tvalue := NativeValue{Kind: NativeUndefined}\n\t\t\tif i < len(args) {\n\t\t\t\tvalue = args[i]\n\t\t\t}\n\t\t\tenv.set(name, value)\n\t\t}\n\t\tenv.set(\"arguments\", nativeArgumentsValue(args))\n\t\tchild := nativeFrame{runtime: f.runtime, module: fn.module, path: fn.path, env: env}\n",
)

replace_once(
    "internal/runtime/native_async.go",
    "\tfor i, name := range function.params {\n\t\tvalue := NativeValue{Kind: NativeUndefined}\n\t\tif i < len(args) {\n\t\t\tvalue = args[i]\n\t\t}\n\t\tenv.set(name, value)\n\t}\n\tframe := &nativeFrame{\n",
    "\tfor i, name := range function.params {\n\t\tvalue := NativeValue{Kind: NativeUndefined}\n\t\tif i < len(args) {\n\t\t\tvalue = args[i]\n\t\t}\n\t\tenv.set(name, value)\n\t}\n\tenv.set(\"arguments\", nativeArgumentsValue(args))\n\tframe := &nativeFrame{\n",
)

replace_once(
    "internal/runtime/native.go",
    "\tcase nativeAwaitBuiltinName:\n\t\treturn nativeBuiltinValue(nativeAwaitBuiltinName, NativeValue{}), true\n\tcase \"Error\", \"TypeError\", \"RangeError\", \"String\", \"Number\", \"Array\", \"Promise\", \"Uint8Array\":\n",
    "\tcase nativeAwaitBuiltinName:\n\t\treturn nativeBuiltinValue(nativeAwaitBuiltinName, NativeValue{}), true\n\tcase \"__dou_apply\":\n\t\treturn nativeBuiltinValue(\"__dou_apply\", NativeValue{}), true\n\tcase \"Object\":\n\t\treturn nativeObjectValue(map[string]NativeValue{\n\t\t\t\"assign\": nativeBuiltinValue(\"Object.assign\", NativeValue{}),\n\t\t}), true\n\tcase \"Error\", \"TypeError\", \"RangeError\", \"String\", \"Number\", \"Array\", \"Promise\", \"Uint8Array\":\n",
)

replace_once(
    "internal/runtime/native.go",
    "\tswitch builtin.name {\n\tcase \"Error\", \"TypeError\", \"RangeError\":\n",
    "\tswitch builtin.name {\n\tcase \"__dou_apply\":\n\t\treturn f.nativeApply(args)\n\tcase \"Object.assign\":\n\t\treturn nativeObjectAssign(args)\n\tcase \"Error\", \"TypeError\", \"RangeError\":\n",
)

Path("internal/runtime/typescript_complete_runtime.go").write_text(
    '''package runtime

import "strconv"

func nativeArgumentsValue(args []NativeValue) NativeValue {
	values := append([]NativeValue(nil), args...)
	return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: values}}
}

func (f *nativeFrame) nativeApply(args []NativeValue) (NativeValue, error) {
	if len(args) != 2 {
		return NativeValue{}, nativeTypeError("internal apply requires callee and argument array")
	}
	if args[1].Kind != NativeArrayValue || args[1].Array == nil {
		return NativeValue{}, nativeTypeError("internal apply arguments must be an array")
	}
	values := append([]NativeValue(nil), args[1].Array.elements...)
	return f.call(args[0], values)
}

func nativeObjectAssign(args []NativeValue) (NativeValue, error) {
	if len(args) == 0 || args[0].Kind != NativeObjectValue || args[0].Object == nil {
		return NativeValue{}, nativeTypeError("Object.assign target must be an object")
	}
	target := args[0]
	for _, source := range args[1:] {
		switch source.Kind {
		case NativeUndefined, NativeNull:
			continue
		case NativeObjectValue:
			if source.Object == nil {
				continue
			}
			source.Object.rangeValues(func(name string, value NativeValue) bool {
				if len(name) < 2 || name[:2] != "__" {
					target.Object.set(name, value)
				}
				return true
			})
		case NativeArrayValue:
			if source.Array == nil {
				continue
			}
			for i, value := range source.Array.elements {
				target.Object.set(strconv.Itoa(i), value)
			}
		case NativeString:
			for i, value := range []rune(source.String) {
				target.Object.set(strconv.Itoa(i), NativeValue{Kind: NativeString, String: string(value)})
			}
		case NativeUint8ArrayValue:
			if source.Bytes == nil {
				continue
			}
			for i, value := range source.Bytes.data {
				target.Object.set(strconv.Itoa(i), NativeValue{Kind: NativeNumber, Number: float64(value)})
			}
		default:
			continue
		}
	}
	return target, nil
}
'''
)

test_path = Path("internal/compatibility/typescript_test.go")
test = test_path.read_text()
start = test.index('\n\t\tgapCase("default import"')
end = test.index('\n\t}\n\n\tsupported := 0', start)
supported = r'''
		supportedCase("default import", map[string]string{
			"value.ts": `const value = 42; export default value`,
			"main.ts":  `import value from "./value.ts"; console.log(value)`,
		}, "42\n"),
		supportedCase("namespace import", map[string]string{
			"value.ts": `export const value = 42`,
			"main.ts":  `import * as values from "./value.ts"; console.log(values.value)`,
		}, "42\n"),
		supportedCase("destructuring", map[string]string{
			"main.ts": `const [a, b] = [20, 22]; const { x } = { x: 1 }; console.log(a + b, x)`,
		}, "42 1\n"),
		supportedCase("switch statement", map[string]string{
			"main.ts": `let out = ""; switch (2) { case 1: out = out + "a"; break; case 2: out = out + "b"; case 3: out = out + "c"; break; default: out = "d" } console.log(out)`,
		}, "bc\n"),
		supportedCase("optional chaining", map[string]string{
			"main.ts": `const value = { x: 42 }; const none: any = null; console.log(value?.x, none?.x)`,
		}, "42 undefined\n"),
		supportedCase("nullish coalescing", map[string]string{
			"main.ts": `console.log(null ?? 42, 0 ?? 7, undefined ?? 9)`,
		}, "42 0 9\n"),
		supportedCase("spread", map[string]string{
			"main.ts": `const values = [1, 2]; const copy = [0, ...values, 3]; const base = { a: 1 }; const merged = { ...base, b: 2 }; function add(a: number, b: number, c: number) { return a + b + c } console.log(copy.length, copy[2], merged.a, add(...[1, 2, 3]))`,
		}, "4 2 1 6\n"),
		supportedCase("rest parameter", map[string]string{
			"main.ts": `function count(first: number, ...values: number[]) { return first + values.length } console.log(count(40, 1, 2))`,
		}, "42\n"),
		supportedCase("instance class method", map[string]string{
			"main.ts": `class Value { get() { return 42 } } console.log(new Value().get())`,
		}, "42\n"),
		supportedCase("constructor", map[string]string{
			"main.ts": `class Value { value: number; constructor(value: number) { this.value = value } } console.log(new Value(42).value)`,
		}, "42\n"),
		supportedCase("runtime enum", map[string]string{
			"main.ts": `enum Answer { Zero, Value = 42, Next } console.log(Answer.Zero, Answer.Value, Answer.Next, Answer[42])`,
		}, "0 42 43 Value\n"),
		supportedCase("export list", map[string]string{
			"value.ts": `const value = 42; export { value }`,
			"main.ts":  `import { value } from "./value.ts"; console.log(value)`,
		}, "42\n"),
		supportedCase("dynamic import", map[string]string{
			"value.ts": `export const value = 42`,
			"main.ts":  `const loaded = await import("./value.ts"); console.log(loaded.value)`,
		}, "42\n"),
'''
test_path.write_text(test[:start] + "\n" + supported.rstrip() + test[end:])
