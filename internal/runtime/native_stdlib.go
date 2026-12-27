package runtime

import (
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Standard-library operations share the existing NativeValue representation,
// function invocation mechanism and object shapes; they do not invoke another JS engine.
const nativeMaxArrayLength = 1 << 24

func numberValue(n float64) NativeValue { return NativeValue{Kind: NativeNumber, Number: n} }
func boolValue(b bool) NativeValue      { return NativeValue{Kind: NativeBoolean, Boolean: b} }
func stringValue(s string) NativeValue  { return NativeValue{Kind: NativeString, String: s} }
func arrayValue(items []NativeValue) NativeValue {
	return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: items}}
}
func arg(args []NativeValue, index int) NativeValue {
	if index < len(args) {
		return args[index]
	}
	return NativeValue{Kind: NativeUndefined}
}
func nativeTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return r == '\uFEFF' || r == '\u0020' || r >= '\t' && r <= '\r' || r == '\u00A0' ||
			r == '\u1680' || r >= '\u2000' && r <= '\u200A' || r == '\u2028' ||
			r == '\u2029' || r == '\u202F' || r == '\u205F' || r == '\u3000'
	})
}
func nativeNumeric(value NativeValue) float64 {
	switch value.Kind {
	case NativeNumber:
		return value.Number
	case NativeBoolean:
		if value.Boolean {
			return 1
		}
		return 0
	case NativeNull:
		return 0
	case NativeString:
		return nativeStringNumeric(value.String)
	case NativeArrayValue:
		return nativeStringNumeric(nativeString(value))
	case NativeObjectValue:
		if value.Object != nil {
			if v, ok := value.Object.get("__boxedValue"); ok {
				return nativeNumeric(v)
			}
		}
	}
	return math.NaN()
}
func nativeInteger(v NativeValue) int {
	n := nativeNumeric(v)
	if math.IsNaN(n) || n == 0 {
		return 0
	}
	if n >= float64(math.MaxInt) {
		return math.MaxInt
	}
	if n <= float64(math.MinInt) {
		return math.MinInt
	}
	return int(math.Trunc(n))
}
func nativeIntegerArg(args []NativeValue, index, fallback int) int {
	v := arg(args, index)
	if v.Kind == NativeUndefined {
		return fallback
	}
	return nativeInteger(v)
}
func nativeSameValueZero(a, b NativeValue) bool {
	return nativeStrictEqual(a, b) || a.Kind == NativeNumber && b.Kind == NativeNumber && math.IsNaN(a.Number) && math.IsNaN(b.Number)
}
func nativeParseInt(args []NativeValue) NativeValue {
	s := nativeTrim(nativeString(arg(args, 0)))
	sign := 1.0
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	radix := nativeInteger(arg(args, 1))
	if radix != 0 && (radix < 2 || radix > 36) {
		return numberValue(math.NaN())
	}
	if (radix == 0 || radix == 16) && len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		radix = 16
		s = s[2:]
	}
	if radix == 0 {
		radix = 10
	}
	n := 0.0
	count := 0
	for _, r := range strings.ToLower(s) {
		d := strings.IndexRune("0123456789abcdefghijklmnopqrstuvwxyz", r)
		if d < 0 || d >= radix {
			break
		}
		n = n*float64(radix) + float64(d)
		count++
	}
	if count == 0 {
		return numberValue(math.NaN())
	}
	return numberValue(sign * n)
}
func nativeParseFloat(args []NativeValue) NativeValue {
	s := nativeTrim(nativeString(arg(args, 0)))
	for _, prefix := range []string{"Infinity", "+Infinity", "-Infinity"} {
		if strings.HasPrefix(s, prefix) {
			return numberValue(nativeNumeric(stringValue(prefix)))
		}
	}
	i := 0
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		i++
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return numberValue(math.NaN())
	}
	end := i
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i > start {
			end = i
		}
	}
	n, _ := strconv.ParseFloat(s[:end], 64)
	return numberValue(n)
}

func nativeStandardGlobal(name string) (NativeValue, bool) {
	switch name {
	case "Boolean", "parseInt", "parseFloat", "isNaN", "isFinite":
		return nativeBuiltinValue(name, NativeValue{}), true
	case "Math":
		props := map[string]NativeValue{
			"PI": numberValue(math.Pi), "E": numberValue(math.E), "LN2": numberValue(math.Ln2), "LN10": numberValue(math.Ln10),
			"SQRT2": numberValue(math.Sqrt2), "SQRT1_2": numberValue(1 / math.Sqrt2), "LOG2E": numberValue(math.Log2E), "LOG10E": numberValue(math.Log10E),
		}
		for _, k := range strings.Fields("abs floor ceil round trunc sign max min pow sqrt cbrt exp log log2 log10 sin cos tan asin acos atan atan2 hypot random") {
			props[k] = nativeBuiltinValue("Math."+k, NativeValue{})
		}
		return nativeObjectValue(props), true
	}
	return NativeValue{}, false
}

func nativeStandardProperty(value NativeValue, property string) (NativeValue, bool) {
	name := ""
	switch value.Kind {
	case NativeArrayValue:
		if strings.Contains(" pop push shift unshift map filter reduce reduceRight find findIndex includes indexOf lastIndexOf slice splice sort some every forEach concat reverse join flat flatMap fill at ", " "+property+" ") {
			name = "Array." + property
		}
	case NativeBuiltinValue:
		if value.Builtin == nil {
			break
		}
		switch value.Builtin.name {
		case "Array":
			if property == "from" || property == "of" || property == "isArray" {
				name = "Array." + property
			}
		case "Number":
			switch property {
			case "NaN":
				return numberValue(math.NaN()), true
			case "POSITIVE_INFINITY":
				return numberValue(math.Inf(1)), true
			case "NEGATIVE_INFINITY":
				return numberValue(math.Inf(-1)), true
			case "MAX_SAFE_INTEGER":
				return numberValue(9007199254740991), true
			case "MIN_SAFE_INTEGER":
				return numberValue(-9007199254740991), true
			case "EPSILON":
				return numberValue(math.Nextafter(1, 2) - 1), true
			case "isNaN", "isFinite", "isInteger", "isSafeInteger", "parseInt", "parseFloat":
				name = "Number." + property
			}
		}
	case NativeNumber:
		if property == "toString" || property == "toFixed" {
			name = "Number." + property
		}
	case NativeString:
		if strings.Contains(" trim trimStart trimEnd toUpperCase toLowerCase charAt charCodeAt indexOf lastIndexOf repeat replace replaceAll concat padStart padEnd at match search ", " "+property+" ") {
			name = "String." + property
		}
	case NativeBoolean:
		if property == "toString" {
			name = "Boolean.toString"
		}
	}
	if name != "" {
		return nativeBuiltinValue(name, value), true
	}
	return NativeValue{}, false
}

func (f *nativeFrame) callStandardBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	name := builtin.name
	switch name {
	case "Number":
		if len(args) == 0 {
			return numberValue(0), true, nil
		}
		n, err := f.toNumber(args[0])
		return numberValue(n), true, err
	case "String":
		if len(args) == 0 {
			return stringValue(""), true, nil
		}
		s, err := f.toString(args[0])
		return stringValue(s), true, err
	case "Boolean":
		return boolValue(nativeTruthy(arg(args, 0))), true, nil
	case "parseInt", "Number.parseInt":
		return nativeParseInt(args), true, nil
	case "parseFloat", "Number.parseFloat":
		return nativeParseFloat(args), true, nil
	case "isNaN":
		return boolValue(math.IsNaN(nativeNumeric(arg(args, 0)))), true, nil
	case "isFinite":
		n := nativeNumeric(arg(args, 0))
		return boolValue(!math.IsNaN(n) && !math.IsInf(n, 0)), true, nil
	case "Number.isNaN":
		v := arg(args, 0)
		return boolValue(v.Kind == NativeNumber && math.IsNaN(v.Number)), true, nil
	case "Number.isFinite", "Number.isInteger", "Number.isSafeInteger":
		v := arg(args, 0)
		ok := v.Kind == NativeNumber && !math.IsInf(v.Number, 0) && !math.IsNaN(v.Number)
		if name != "Number.isFinite" {
			ok = ok && math.Trunc(v.Number) == v.Number
		}
		if name == "Number.isSafeInteger" {
			ok = ok && math.Abs(v.Number) <= 9007199254740991
		}
		return boolValue(ok), true, nil
	case "Number.toString", "Boolean.toString":
		if name == "Number.toString" && arg(args, 0).Kind != NativeUndefined && nativeInteger(args[0]) != 10 {
			radix := nativeInteger(args[0])
			n := builtin.receiver.Number
			if radix < 2 || radix > 36 || math.Trunc(n) != n || math.Abs(n) > 9007199254740991 {
				return NativeValue{}, true, nativeRangeError("unsupported numeric radix conversion")
			}
			return stringValue(strconv.FormatInt(int64(n), radix)), true, nil
		}
		return stringValue(nativeString(builtin.receiver)), true, nil
	case "Number.toFixed":
		digits := nativeInteger(arg(args, 0))
		if digits < 0 || digits > 100 {
			return NativeValue{}, true, nativeRangeError("toFixed digits out of range")
		}
		n := builtin.receiver.Number
		if math.Abs(n) >= 1e21 || math.IsNaN(n) || math.IsInf(n, 0) {
			return stringValue(nativeString(builtin.receiver)), true, nil
		}
		return stringValue(strconv.FormatFloat(n, 'f', digits, 64)), true, nil
	case "Array":
		if len(args) == 1 && args[0].Kind == NativeNumber {
			if err := f.runtime.checkArrayLength(args[0].Number); err != nil {
				return NativeValue{}, true, err
			}
		}
		v, e := nativeConstructArray(args)
		return v, true, e
	case "Array.of":
		return arrayValue(append([]NativeValue(nil), args...)), true, nil
	case "Array.from":
		v, e := nativeIterableValues([]NativeValue{arg(args, 0)})
		if e != nil {
			return NativeValue{}, true, e
		}
		if arg(args, 1).Kind != NativeUndefined {
			if !nativeCallable(args[1]) {
				return NativeValue{}, true, nativeTypeError("Array.from mapper must be callable")
			}
			for i, item := range v.Array.elements {
				r, e := f.callWithThis(args[1], []NativeValue{item, numberValue(float64(i))}, arg(args, 2))
				if e != nil {
					return NativeValue{}, true, e
				}
				v.Array.elements[i] = r
			}
		}
		return v, true, nil
	case "Object.defineProperty":
		v, e := f.nativeDefineProperty(args)
		return v, true, e
	case "Object.getOwnPropertyDescriptor":
		v, e := f.nativeGetOwnPropertyDescriptor(args)
		return v, true, e
	case "Object.keys", "Object.values", "Object.entries", "Object.hasOwn", "Object.freeze", "Object.isFrozen", "Object.is":
		v, e := f.nativeObjectBuiltin(name, args)
		return v, true, e
	}
	switch {
	case strings.HasPrefix(name, "Math."):
		v, e := nativeMathBuiltin(name[5:], args)
		return v, true, e
	case strings.HasPrefix(name, "Array.") && builtin.receiver.Kind == NativeArrayValue:
		v, e := f.nativeArrayBuiltin(name[6:], builtin.receiver, args)
		return v, true, e
	case strings.HasPrefix(name, "String.") && builtin.receiver.Kind == NativeString:
		v, handled, e := f.nativeExtraStringBuiltin(name[7:], builtin.receiver.String, args)
		return v, handled, e
	}
	return NativeValue{}, false, nil
}

func nativeConstructArray(args []NativeValue) (NativeValue, error) {
	if len(args) == 1 && args[0].Kind == NativeNumber {
		n := args[0].Number
		if n < 0 || n > nativeMaxArrayLength || math.Trunc(n) != n || math.IsNaN(n) {
			return NativeValue{}, nativeRangeError("invalid or excessive array length")
		}
		return arrayValue(make([]NativeValue, int(n))), nil
	}
	return arrayValue(append([]NativeValue(nil), args...)), nil
}

func (f *nativeFrame) nativeArrayBuiltin(name string, receiver NativeValue, args []NativeValue) (NativeValue, error) {
	if receiver.Array == nil {
		return NativeValue{}, nativeTypeError("invalid array receiver")
	}
	a := receiver.Array
	items := a.elements
	n := len(items)
	first := arg(args, 0)
	switch name {
	case "push", "pop", "shift", "unshift", "splice", "sort", "reverse", "fill":
		if a.frozen {
			return NativeValue{}, nativeTypeError("cannot mutate a frozen array")
		}
	}
	switch name {
	case "join":
		sep := ","
		if first.Kind != NativeUndefined {
			sep = nativeString(first)
		}
		parts := make([]string, n)
		total := len(sep) * n
		for i, v := range items {
			if v.Kind != NativeNull && v.Kind != NativeUndefined {
				parts[i] = nativeString(v)
				total += len(parts[i])
			}
			if err := f.runtime.checkStringLength(total); err != nil {
				return NativeValue{}, err
			}
		}
		return stringValue(strings.Join(parts, sep)), nil
	case "push", "unshift":
		if len(args) > nativeMaxArrayLength-n {
			return NativeValue{}, nativeRangeError("array length exceeds native limit")
		}
		if name == "push" {
			a.elements = append(items, args...)
		} else {
			a.elements = append(append([]NativeValue(nil), args...), items...)
		}
		return numberValue(float64(len(a.elements))), nil
	case "pop", "shift":
		if n == 0 {
			return NativeValue{}, nil
		}
		i := n - 1
		if name == "shift" {
			i = 0
		}
		v := items[i]
		copy(items[i:], items[i+1:])
		items[n-1] = NativeValue{}
		a.elements = items[:n-1]
		return v, nil
	case "at":
		i := nativeInteger(first)
		if i < 0 {
			i += n
		}
		if i < 0 || i >= n {
			return NativeValue{}, nil
		}
		return items[i], nil
	case "includes", "indexOf", "lastIndexOf":
		if name == "lastIndexOf" {
			i := nativeIntegerArg(args, 1, n-1)
			if i < 0 {
				i += n
			}
			if i >= n {
				i = n - 1
			}
			for ; i >= 0; i-- {
				if nativeStrictEqual(items[i], first) {
					return numberValue(float64(i)), nil
				}
			}
			return numberValue(-1), nil
		}
		start := nativeSliceIndex(nativeIntegerArg(args, 1, 0), n)
		for i := start; i < n; i++ {
			equal := nativeStrictEqual(items[i], first)
			if name == "includes" {
				equal = nativeSameValueZero(items[i], first)
			}
			if equal {
				if name == "includes" {
					return boolValue(true), nil
				}
				return numberValue(float64(i)), nil
			}
		}
		if name == "includes" {
			return boolValue(false), nil
		}
		return numberValue(-1), nil
	case "slice":
		start := nativeSliceIndex(nativeIntegerArg(args, 0, 0), n)
		end := nativeSliceIndex(nativeIntegerArg(args, 1, n), n)
		if end < start {
			end = start
		}
		return arrayValue(append([]NativeValue(nil), items[start:end]...)), nil
	case "splice":
		start := nativeSliceIndex(nativeIntegerArg(args, 0, 0), n)
		count := n - start
		if len(args) == 0 {
			count = 0
		} else if len(args) >= 2 {
			count = nativeSubstringIndex(nativeInteger(args[1]), n-start)
		}
		insert := []NativeValue(nil)
		if len(args) > 2 {
			insert = args[2:]
		}
		if n-count+len(insert) > nativeMaxArrayLength {
			return NativeValue{}, nativeRangeError("array length exceeds native limit")
		}
		removed := append([]NativeValue(nil), items[start:start+count]...)
		next := make([]NativeValue, 0, n-count+len(insert))
		next = append(next, items[:start]...)
		next = append(next, insert...)
		next = append(next, items[start+count:]...)
		a.elements = next
		return arrayValue(removed), nil
	case "concat":
		out := append([]NativeValue(nil), items...)
		for _, v := range args {
			if v.Kind == NativeArrayValue && v.Array != nil {
				out = append(out, v.Array.elements...)
			} else {
				out = append(out, v)
			}
			if len(out) > nativeMaxArrayLength {
				return NativeValue{}, nativeRangeError("array length exceeds native limit")
			}
		}
		return arrayValue(out), nil
	case "reverse":
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
		return receiver, nil
	case "fill":
		start := nativeSliceIndex(nativeIntegerArg(args, 1, 0), n)
		end := nativeSliceIndex(nativeIntegerArg(args, 2, n), n)
		for i := start; i < end; i++ {
			items[i] = first
		}
		return receiver, nil
	case "sort":
		if first.Kind != NativeUndefined && !nativeCallable(first) {
			return NativeValue{}, nativeTypeError("sort comparator must be callable")
		}
		sorted := append([]NativeValue(nil), items...)
		var sortErr error
		sort.SliceStable(sorted, func(i, j int) bool {
			left, right := sorted[i], sorted[j]
			if sortErr != nil || left.Kind == NativeUndefined {
				return false
			}
			if right.Kind == NativeUndefined {
				return true
			}
			if first.Kind == NativeUndefined {
				return compareUTF16(nativeString(left), nativeString(right)) < 0
			}
			if r, e := f.call(first, []NativeValue{left, right}); e != nil {
				sortErr = e
				return false
			} else {
				return nativeNumeric(r) < 0
			}
		})
		if sortErr != nil {
			return NativeValue{}, sortErr
		}
		a.elements = sorted
		return receiver, nil
	case "flat":
		depth := nativeIntegerArg(args, 0, 1)
		var result []NativeValue
		var flatten func([]NativeValue, int, int) error
		flatten = func(vs []NativeValue, d, level int) error {
			if level > 128 {
				return nativeRangeError("array nesting is excessive")
			}
			for _, v := range vs {
				if d > 0 && v.Kind == NativeArrayValue && v.Array != nil {
					if err := flatten(v.Array.elements, d-1, level+1); err != nil {
						return err
					}
				} else {
					result = append(result, v)
				}
				if len(result) > nativeMaxArrayLength {
					return nativeRangeError("array length exceeds native limit")
				}
			}
			return nil
		}
		if e := flatten(items, depth, 0); e != nil {
			return NativeValue{}, e
		}
		return arrayValue(result), nil
	case "map", "filter", "find", "findIndex", "some", "every", "forEach", "reduce", "reduceRight", "flatMap":
		if !nativeCallable(first) {
			return NativeValue{}, nativeTypeError("Array.%s callback must be callable", name)
		}
		if name == "reduce" || name == "reduceRight" {
			i, step := 0, 1
			if name == "reduceRight" {
				i, step = n-1, -1
			}
			acc := arg(args, 1)
			if len(args) < 2 {
				if n == 0 {
					return NativeValue{}, nativeTypeError("reduce of empty array with no initial value")
				}
				acc = items[i]
				i += step
			}
			for ; i >= 0 && i < n; i += step {
				if i >= len(a.elements) {
					continue
				}
				v, e := f.call(first, []NativeValue{acc, a.elements[i], numberValue(float64(i)), receiver})
				if e != nil {
					return NativeValue{}, e
				}
				acc = v
			}
			return acc, nil
		}
		out := []NativeValue{}
		for i := 0; i < n; i++ {
			if i >= len(a.elements) {
				if name != "find" && name != "findIndex" {
					continue
				}
			}
			value := NativeValue{}
			if i < len(a.elements) {
				value = a.elements[i]
			}
			r, e := f.callWithThis(first, []NativeValue{value, numberValue(float64(i)), receiver}, arg(args, 1))
			if e != nil {
				return NativeValue{}, e
			}
			switch name {
			case "map":
				out = append(out, r)
			case "flatMap":
				if r.Kind == NativeArrayValue && r.Array != nil {
					out = append(out, r.Array.elements...)
				} else {
					out = append(out, r)
				}
			case "filter":
				if nativeTruthy(r) {
					out = append(out, value)
				}
			case "find":
				if nativeTruthy(r) {
					return value, nil
				}
			case "findIndex":
				if nativeTruthy(r) {
					return numberValue(float64(i)), nil
				}
			case "some":
				if nativeTruthy(r) {
					return boolValue(true), nil
				}
			case "every":
				if !nativeTruthy(r) {
					return boolValue(false), nil
				}
			}
		}
		switch name {
		case "map", "filter", "flatMap":
			return arrayValue(out), nil
		case "find", "forEach":
			return NativeValue{}, nil
		case "findIndex":
			return numberValue(-1), nil
		case "some":
			return boolValue(false), nil
		case "every":
			return boolValue(true), nil
		}
	}
	return NativeValue{}, nativeTypeError("unsupported Array.%s", name)
}

func (f *nativeFrame) nativeObjectBuiltin(name string, args []NativeValue) (NativeValue, error) {
	v := arg(args, 0)
	if name == "Object.is" {
		return boolValue(nativeSameValue(v, arg(args, 1))), nil
	}
	if name == "Object.hasOwn" && v.Kind == NativeObjectValue && v.Object != nil {
		key, err := f.toPropertyKey(arg(args, 1))
		if err != nil {
			return NativeValue{}, err
		}
		_, own := nativeOwnDescriptor(v.Object, key)
		return boolValue(own), nil
	}
	switch name {
	case "Object.freeze":
		if v.Kind == NativeUint8ArrayValue && v.Bytes != nil && len(v.Bytes.data) > 0 {
			return NativeValue{}, nativeTypeError("cannot freeze a non-empty typed array")
		}
		if v.Kind == NativeObjectValue && v.Object != nil {
			v.Object.frozen = true
		}
		if v.Kind == NativeArrayValue && v.Array != nil {
			v.Array.frozen = true
		}
		return v, nil
	case "Object.isFrozen":
		switch v.Kind {
		case NativeObjectValue:
			return boolValue(v.Object != nil && v.Object.frozen), nil
		case NativeArrayValue:
			return boolValue(v.Array != nil && v.Array.frozen), nil
		case NativeFunctionValue, NativeBuiltinValue, NativePromiseValue, NativeUint8ArrayValue, NativeErrorValue:
			return boolValue(false), nil
		default:
			return boolValue(true), nil
		}
	}
	keys, e := nativeEnumerableKeys([]NativeValue{v})
	if e != nil {
		return NativeValue{}, e
	}
	// Integer keys precede other own string keys in ECMAScript.
	sort.SliceStable(keys.Array.elements, func(i, j int) bool {
		a, b := keys.Array.elements[i].String, keys.Array.elements[j].String
		x, okX := nativeKeyIndex(a)
		y, okY := nativeKeyIndex(b)
		return okX && (!okY || x < y)
	})
	if name == "Object.hasOwn" {
		key := nativePropertyKey(arg(args, 1))
		if key == "length" && (v.Kind == NativeArrayValue || v.Kind == NativeString) {
			return boolValue(true), nil
		}
		for _, k := range keys.Array.elements {
			if k.String == key {
				return boolValue(true), nil
			}
		}
		return boolValue(false), nil
	}
	if name == "Object.keys" {
		return keys, nil
	}
	out := make([]NativeValue, 0, len(keys.Array.elements))
	for _, key := range keys.Array.elements {
		var item NativeValue
		switch v.Kind {
		case NativeObjectValue:
			item, e = f.loadProperty(v, key.String)
			if e != nil {
				return NativeValue{}, e
			}
		default:
			item, e = f.loadIndex(v, numberValue(nativeNumeric(key)))
			if e != nil {
				return NativeValue{}, e
			}
		}
		if name == "Object.entries" {
			item = arrayValue([]NativeValue{key, item})
		}
		out = append(out, item)
	}
	return arrayValue(out), nil
}
func nativeKeyIndex(s string) (uint64, bool) {
	n, e := strconv.ParseUint(s, 10, 32)
	return n, e == nil && n < math.MaxUint32 && strconv.FormatUint(n, 10) == s
}

func (f *nativeFrame) nativeExtraStringBuiltin(name, text string, args []NativeValue) (NativeValue, bool, error) {
	a := arg(args, 0)
	if name == "match" || name == "search" {
		re, err := constructNativeRegExp([]NativeValue{a})
		if err != nil {
			return NativeValue{}, true, err
		}
		receiver := nativeBackedObject(re)
		receiver.Object.set("lastIndex", numberValue(0))
		if a.Kind == NativeObjectValue && a.Object != nil {
			if original, ok := a.Object.data.(*nativeRegExp); ok {
				re = original
				receiver = a
			}
		}
		if name == "search" {
			previous, _ := receiver.Object.get("lastIndex")
			receiver.Object.set("lastIndex", numberValue(0))
			out := re.exec(receiver, text)
			receiver.Object.set("lastIndex", previous)
			if out.Kind == NativeNull {
				return numberValue(-1), true, nil
			}
			return out.Array.props["index"], true, nil
		}
		if !re.global {
			return re.exec(receiver, text), true, nil
		}
		matches := re.compiled.FindAllString(text, -1)
		receiver.Object.set("lastIndex", numberValue(0))
		if len(matches) == 0 {
			return NativeValue{Kind: NativeNull}, true, nil
		}
		out := make([]NativeValue, len(matches))
		for i, m := range matches {
			out[i] = stringValue(m)
		}
		return arrayValue(out), true, nil
	}
	if (name == "replace" || name == "replaceAll") && a.Kind == NativeObjectValue && a.Object != nil {
		if re, ok := a.Object.data.(*nativeRegExp); ok {
			out, err := f.replaceNativeRegExp(re, a, text, arg(args, 1), name == "replaceAll")
			return out, true, err
		}
	}
	units := utf16.Encode([]rune(text))
	switch name {
	case "trim":
		return stringValue(nativeTrim(text)), true, nil
	case "trimStart":
		s := nativeTrim(text)
		if s == "" {
			return stringValue(""), true, nil
		}
		return stringValue(text[strings.Index(text, s):]), true, nil
	case "trimEnd":
		s := nativeTrim(text)
		if s == "" {
			return stringValue(""), true, nil
		}
		i := strings.LastIndex(text, s)
		return stringValue(text[:i+len(s)]), true, nil
	case "toUpperCase":
		return stringValue(strings.ToUpper(strings.ReplaceAll(text, "ß", "SS"))), true, nil
	case "toLowerCase":
		return stringValue(strings.ToLower(text)), true, nil
	case "concat":
		var b strings.Builder
		b.WriteString(text)
		for _, v := range args {
			b.WriteString(nativeString(v))
		}
		return stringValue(b.String()), true, nil
	case "charAt", "charCodeAt", "at":
		i := nativeInteger(a)
		if name == "at" && i < 0 {
			i += len(units)
		}
		if i < 0 || i >= len(units) {
			if name == "charAt" {
				return stringValue(""), true, nil
			}
			if name == "charCodeAt" {
				return numberValue(math.NaN()), true, nil
			}
			return NativeValue{}, true, nil
		}
		if name == "charCodeAt" {
			return numberValue(float64(units[i])), true, nil
		}
		return stringValue(string(utf16.Decode(units[i : i+1]))), true, nil
	case "indexOf", "lastIndexOf":
		search := utf16.Encode([]rune(nativeString(a)))
		start := nativeSubstringIndex(nativeIntegerArg(args, 1, 0), len(units))
		if name == "lastIndexOf" {
			start = nativeSubstringIndex(nativeIntegerArg(args, 1, len(units)), len(units))
			for i := start; i >= 0; i-- {
				if i+len(search) <= len(units) && nativeUTF16Equal(units[i:i+len(search)], search) {
					return numberValue(float64(i)), true, nil
				}
			}
		} else {
			for i := start; i+len(search) <= len(units); i++ {
				if nativeUTF16Equal(units[i:i+len(search)], search) {
					return numberValue(float64(i)), true, nil
				}
			}
		}
		return numberValue(-1), true, nil
	case "repeat":
		n := nativeInteger(a)
		if n < 0 || n > nativeMaxArrayLength || (len(text) > 0 && n > nativeMaxArrayLength/len(text)) || (len(text) > 0 && n > (1<<29)/len(text)) {
			return NativeValue{}, true, nativeRangeError("Invalid string length")
		}
		if err := f.runtime.checkStringLength(n * len(text)); err != nil {
			return NativeValue{}, true, err
		}
		return stringValue(strings.Repeat(text, n)), true, nil
	case "padStart", "padEnd":
		length := nativeInteger(a)
		count := length - len(units)
		if count <= 0 {
			return stringValue(text), true, nil
		}
		if count > nativeMaxArrayLength || count > 1<<29 {
			return NativeValue{}, true, nativeRangeError("Invalid string length")
		}
		if err := f.runtime.checkStringLength(len(text) + count); err != nil {
			return NativeValue{}, true, err
		}
		fill := " "
		if arg(args, 1).Kind != NativeUndefined {
			fill = nativeString(args[1])
		}
		u := utf16.Encode([]rune(fill))
		if len(u) == 0 {
			return stringValue(text), true, nil
		}
		pad := make([]uint16, count)
		for i := range pad {
			pad[i] = u[i%len(u)]
		}
		p := string(utf16.Decode(pad))
		if name == "padStart" {
			return stringValue(p + text), true, nil
		}
		return stringValue(text + p), true, nil
	case "replace", "replaceAll":
		search := nativeString(a)
		replacement := arg(args, 1)
		// Literal search, including replacement callback and standard dollar substitutions.
		var b strings.Builder
		last := 0
		offset := 0
		for offset <= len(text) {
			relative := strings.Index(text[offset:], search)
			if relative < 0 {
				break
			}
			i := offset + relative
			end := i + len(search)
			b.WriteString(text[last:i])
			if nativeCallable(replacement) {
				v, e := f.call(replacement, []NativeValue{stringValue(search), numberValue(float64(nativeUTF16Length(text[:i]))), stringValue(text)})
				if e != nil {
					return NativeValue{}, true, e
				}
				b.WriteString(nativeString(v))
			} else {
				b.WriteString(nativeReplacement(nativeString(replacement), search, text[:i], text[end:]))
			}
			last = end
			if name == "replace" {
				break
			}
			offset = end
			if search == "" {
				if offset == len(text) {
					break
				}
				_, size := utf8.DecodeRuneInString(text[offset:])
				offset += size
			}
		}
		b.WriteString(text[last:])
		return stringValue(b.String()), true, nil
	}
	return NativeValue{}, false, nil
}
func nativeReplacement(replacement, match, prefix, suffix string) string {
	var b strings.Builder
	for i := 0; i < len(replacement); i++ {
		if replacement[i] == '$' && i+1 < len(replacement) {
			switch replacement[i+1] {
			case '$':
				b.WriteByte('$')
				i++
				continue
			case '&':
				b.WriteString(match)
				i++
				continue
			case '\x60':
				b.WriteString(prefix)
				i++
				continue
			case '\'':
				b.WriteString(suffix)
				i++
				continue
			}
		}
		b.WriteByte(replacement[i])
	}
	return b.String()
}
func nativeMathBuiltin(name string, args []NativeValue) (NativeValue, error) {
	a, b := nativeNumeric(arg(args, 0)), nativeNumeric(arg(args, 1))
	r := math.NaN()
	switch name {
	case "abs":
		r = math.Abs(a)
	case "floor":
		r = math.Floor(a)
	case "ceil":
		r = math.Ceil(a)
	case "round":
		r = math.Floor(a + 0.5)
		if r == 0 && math.Signbit(a) {
			r = math.Copysign(0, -1)
		}
	case "trunc":
		r = math.Trunc(a)
	case "sign":
		r = a
		if a > 0 {
			r = 1
		} else if a < 0 {
			r = -1
		}
	case "max", "min":
		r = math.Inf(-1)
		if name == "min" {
			r = math.Inf(1)
		}
		for _, v := range args {
			n := nativeNumeric(v)
			if math.IsNaN(n) {
				return numberValue(n), nil
			}
			if name == "max" {
				r = math.Max(r, n)
			} else {
				r = math.Min(r, n)
			}
		}
	case "pow":
		r = math.Pow(a, b)
	case "sqrt":
		r = math.Sqrt(a)
	case "cbrt":
		r = math.Cbrt(a)
	case "exp":
		r = math.Exp(a)
	case "log":
		r = math.Log(a)
	case "log2":
		r = math.Log2(a)
	case "log10":
		r = math.Log10(a)
	case "sin":
		r = math.Sin(a)
	case "cos":
		r = math.Cos(a)
	case "tan":
		r = math.Tan(a)
	case "asin":
		r = math.Asin(a)
	case "acos":
		r = math.Acos(a)
	case "atan":
		r = math.Atan(a)
	case "atan2":
		r = math.Atan2(a, b)
	case "hypot":
		r = 0
		for _, v := range args {
			r = math.Hypot(r, nativeNumeric(v))
		}
	case "random":
		r = rand.Float64()
	default:
		return NativeValue{}, nativeTypeError("unsupported Math.%s", name)
	}
	return numberValue(r), nil
}
