package runtime

import (
	"math"
	"strconv"
	"strings"

	"github.com/dfc-coder/dou/internal/module"
)

type nativePrimitiveHint uint8

const (
	nativeHintDefault nativePrimitiveHint = iota
	nativeHintNumber
	nativeHintString
)

func nativePrimitive(v NativeValue) bool {
	return v.Kind != NativeObjectValue && v.Kind != NativeArrayValue
}
func (f *nativeFrame) toPrimitive(value NativeValue, hint nativePrimitiveHint) (NativeValue, error) {
	if family := nativeErrorFamily(value); family != "" && hint != nativeHintNumber {
		return stringValue(nativeErrorString(value, family)), nil
	}
	if nativePrimitive(value) {
		return value, nil
	}
	if hint == nativeHintDefault {
		if value.Kind == NativeObjectValue && value.Object != nil {
			if _, ok := value.Object.data.(*nativeDate); ok {
				hint = nativeHintString
			} else {
				hint = nativeHintNumber
			}
		} else {
			hint = nativeHintNumber
		}
	}
	methods := []string{"valueOf", "toString"}
	if hint == nativeHintString {
		methods[0], methods[1] = methods[1], methods[0]
	}
	for _, name := range methods {
		method, err := f.loadProperty(value, name)
		if err != nil {
			return NativeValue{}, err
		}
		if nativeCallable(method) {
			result, err := f.callWithThis(method, nil, value)
			if err != nil {
				return NativeValue{}, err
			}
			if nativePrimitive(result) {
				return result, nil
			}
		}
		if method.Kind == NativeUndefined {
			if value.Kind == NativeObjectValue && value.Object != nil && !value.Object.hasProperty(name) {
				if boxed, ok := value.Object.get("__boxedValue"); ok {
					if name == "valueOf" {
						return boxed, nil
					}
					return stringValue(nativeString(boxed)), nil
				}
			}
			if name == "valueOf" {
				continue
			}
			return stringValue(nativeString(value)), nil
		}
	}
	return NativeValue{}, nativeTypeError("Cannot convert object to primitive value")
}
func (f *nativeFrame) toNumber(v NativeValue) (float64, error) {
	if v.Kind == NativeNumber {
		return v.Number, nil
	}
	p, e := f.toPrimitive(v, nativeHintNumber)
	if e != nil {
		return 0, e
	}
	return nativeNumeric(p), nil
}
func (f *nativeFrame) toString(v NativeValue) (string, error) {
	if v.Kind == NativeString {
		return v.String, nil
	}
	p, e := f.toPrimitive(v, nativeHintString)
	if e != nil {
		return "", e
	}
	return nativeString(p), nil
}
func (f *nativeFrame) toPropertyKey(v NativeValue) (string, error) {
	p, e := f.toPrimitive(v, nativeHintString)
	if e != nil {
		return "", e
	}
	return nativeString(p), nil
}
func (f *nativeFrame) binary(op module.NativeOp, left, right NativeValue) (NativeValue, error) {
	if left.Kind == NativeNumber && right.Kind == NativeNumber {
		return nativeBinary(op, left, right)
	}
	if op == module.NativeAdd {
		l, e := f.toPrimitive(left, nativeHintDefault)
		if e != nil {
			return NativeValue{}, e
		}
		r, e := f.toPrimitive(right, nativeHintDefault)
		if e != nil {
			return NativeValue{}, e
		}
		if l.Kind == NativeString || r.Kind == NativeString {
			ls, e := f.toString(l)
			if e != nil {
				return NativeValue{}, e
			}
			rs, e := f.toString(r)
			if e != nil {
				return NativeValue{}, e
			}
			if len(ls) > 1<<29-len(rs) {
				return NativeValue{}, nativeRangeError("Invalid string length")
			}
			if err := f.runtime.checkStringLength(len(ls) + len(rs)); err != nil {
				return NativeValue{}, err
			}
			return stringValue(ls + rs), nil
		}
		a, e := f.toNumber(l)
		if e != nil {
			return NativeValue{}, e
		}
		b, e := f.toNumber(r)
		if e != nil {
			return NativeValue{}, e
		}
		return numberValue(a + b), nil
	}
	a, e := f.toNumber(left)
	if e != nil {
		return NativeValue{}, e
	}
	b, e := f.toNumber(right)
	if e != nil {
		return NativeValue{}, e
	}
	return nativeBinary(op, numberValue(a), numberValue(b))
}
func (f *nativeFrame) extendedBinary(op string, a, b NativeValue) (NativeValue, error) {
	switch op {
	case "==", "!=":
		eq, e := f.looseEqual(a, b)
		if e != nil {
			return NativeValue{}, e
		}
		if op == "!=" {
			eq = !eq
		}
		return boolValue(eq), nil
	case "**", "&", "|", "^", "<<", ">>", ">>>":
		na, e := f.toNumber(a)
		if e != nil {
			return NativeValue{}, e
		}
		nb, e := f.toNumber(b)
		if e != nil {
			return NativeValue{}, e
		}
		return nativeExtendedBinary(op, numberValue(na), numberValue(nb))
	}
	return nativeExtendedBinary(op, a, b)
}
func (f *nativeFrame) looseEqual(a, b NativeValue) (bool, error) {
	if a.Kind == b.Kind {
		return nativeStrictEqual(a, b), nil
	}
	if a.Kind == NativeNull && b.Kind == NativeUndefined || a.Kind == NativeUndefined && b.Kind == NativeNull {
		return true, nil
	}
	if a.Kind == NativeNull || a.Kind == NativeUndefined || b.Kind == NativeNull || b.Kind == NativeUndefined {
		return false, nil
	}
	if a.Kind == NativeBoolean {
		return f.looseEqual(numberValue(nativeNumeric(a)), b)
	}
	if b.Kind == NativeBoolean {
		return f.looseEqual(a, numberValue(nativeNumeric(b)))
	}
	if a.Kind == NativeNumber && b.Kind == NativeString || a.Kind == NativeString && b.Kind == NativeNumber {
		return nativeNumeric(a) == nativeNumeric(b), nil
	}
	if !nativePrimitive(a) && nativePrimitive(b) {
		p, e := f.toPrimitive(a, nativeHintDefault)
		if e != nil {
			return false, e
		}
		return f.looseEqual(p, b)
	}
	if nativePrimitive(a) && !nativePrimitive(b) {
		p, e := f.toPrimitive(b, nativeHintDefault)
		if e != nil {
			return false, e
		}
		return f.looseEqual(a, p)
	}
	return false, nil
}
func (f *nativeFrame) relational(op module.NativeOp, left, right NativeValue) (bool, error) {
	if left.Kind == NativeNumber && right.Kind == NativeNumber {
		return nativeRelational(op, left, right)
	}
	l, e := f.toPrimitive(left, nativeHintNumber)
	if e != nil {
		return false, e
	}
	r, e := f.toPrimitive(right, nativeHintNumber)
	if e != nil {
		return false, e
	}
	return nativeRelational(op, l, r)
}

// Native::toString layout for shortest decimal representations.
func nativeNumberString(value float64) string {
	if math.IsNaN(value) {
		return "NaN"
	}
	if math.IsInf(value, 1) {
		return "Infinity"
	}
	if math.IsInf(value, -1) {
		return "-Infinity"
	}
	if value == 0 {
		return "0"
	}
	neg := value < 0
	if neg {
		value = -value
	}
	raw := strconv.FormatFloat(value, 'e', -1, 64)
	parts := strings.SplitN(raw, "e", 2)
	digits := strings.ReplaceAll(parts[0], ".", "")
	exponent, _ := strconv.Atoi(parts[1])
	n := exponent + 1
	sign := ""
	if neg {
		sign = "-"
	}
	if n > 0 && n <= 21 {
		if n >= len(digits) {
			return sign + digits + strings.Repeat("0", n-len(digits))
		}
		return sign + digits[:n] + "." + digits[n:]
	}
	if n <= 0 && n > -6 {
		return sign + "0." + strings.Repeat("0", -n) + digits
	}
	expSign := "+"
	exp := n - 1
	if exp < 0 {
		expSign = ""
	}
	if len(digits) > 1 {
		digits = digits[:1] + "." + digits[1:]
	}
	return sign + digits + "e" + expSign + strconv.Itoa(exp)
}
func nativeStringNumeric(s string) float64 {
	s = nativeTrim(s)
	if s == "" {
		return 0
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			n, e := strconv.ParseUint(s[2:], base, 64)
			if e != nil || s[2:] == "" {
				return math.NaN()
			}
			return float64(n)
		}
	}
	if strings.ContainsAny(s, "_xXpP") {
		return math.NaN()
	}
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	before := i - start
	after := 0
	if i < len(s) && s[i] == '.' {
		i++
		j := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		after = i - j
	}
	if before+after == 0 {
		return math.NaN()
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		j := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == j {
			return math.NaN()
		}
	}
	if i != len(s) {
		return math.NaN()
	}
	n, e := strconv.ParseFloat(s, 64)
	if e == nil || math.IsInf(n, 0) {
		return n
	}
	return math.NaN()
}
func nativeExponentiate(a, b float64) float64 {
	if (a == -1 || a == 1) && (math.IsInf(b, 0) || math.IsNaN(b)) {
		return math.NaN()
	}
	if b == 0 {
		return 1
	}
	return math.Pow(a, b)
}
