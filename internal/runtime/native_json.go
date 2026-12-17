package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

func decodeNativeJSON(decoder *json.Decoder, depth int) (NativeValue, error) {
	if depth > nativeJSONMaxDepth {
		return NativeValue{}, nativeRangeError("JSON.parse maximum nesting exceeded")
	}
	token, err := decoder.Token()
	if err != nil {
		return NativeValue{}, nativeSyntaxError("JSON.parse: " + err.Error())
	}
	switch v := token.(type) {
	case nil:
		return NativeValue{Kind: NativeNull}, nil
	case bool:
		return boolValue(v), nil
	case string:
		return stringValue(v), nil
	case json.Number:
		n, err := strconv.ParseFloat(string(v), 64)
		if err != nil && !math.IsInf(n, 0) {
			return NativeValue{}, nativeSyntaxError("invalid JSON number")
		}
		return numberValue(n), nil
	case json.Delim:
		switch v {
		case '[':
			items := []NativeValue{}
			for decoder.More() {
				item, err := decodeNativeJSON(decoder, depth+1)
				if err != nil {
					return NativeValue{}, err
				}
				items = append(items, item)
			}
			token, err = decoder.Token()
			if err != nil || token != json.Delim(']') {
				return NativeValue{}, nativeSyntaxError("JSON.parse: invalid array")
			}
			return arrayValue(items), nil
		case '{':
			o := nativeObjectValue(nil)
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return NativeValue{}, nativeSyntaxError("JSON.parse: invalid key")
				}
				name, ok := key.(string)
				if !ok {
					return NativeValue{}, nativeSyntaxError("JSON.parse: invalid key")
				}
				item, err := decodeNativeJSON(decoder, depth+1)
				if err != nil {
					return NativeValue{}, err
				}
				o.Object.set(name, item)
			}
			token, err = decoder.Token()
			if err != nil || token != json.Delim('}') {
				return NativeValue{}, nativeSyntaxError("JSON.parse: invalid object")
			}
			return o, nil
		}
	}
	return NativeValue{}, nativeSyntaxError("invalid JSON value")
}
func (f *nativeFrame) nativeJSONParse(args []NativeValue) (NativeValue, error) {
	decoder := json.NewDecoder(strings.NewReader(nativeString(arg(args, 0))))
	decoder.UseNumber()
	value, err := decodeNativeJSON(decoder, 0)
	if err != nil {
		return NativeValue{}, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return NativeValue{}, nativeSyntaxError("JSON.parse: unexpected trailing value")
	}
	if callback := arg(args, 1); nativeCallable(callback) {
		holder := nativeObjectValue(map[string]NativeValue{"": value})
		return f.nativeJSONRevive(holder, "", value, callback, 0)
	}
	return value, nil
}
func (f *nativeFrame) nativeJSONRevive(holder NativeValue, key string, value, callback NativeValue, depth int) (NativeValue, error) {
	if depth > nativeJSONMaxDepth {
		return NativeValue{}, nativeRangeError("JSON reviver nesting exceeded")
	}
	switch value.Kind {
	case NativeArrayValue:
		for i, item := range value.Array.elements {
			v, err := f.nativeJSONRevive(value, strconv.Itoa(i), item, callback, depth+1)
			if err != nil {
				return NativeValue{}, err
			}
			if i < len(value.Array.elements) {
				value.Array.elements[i] = v
			}
		}
	case NativeObjectValue:
		keys, err := f.nativeObjectBuiltin("Object.keys", []NativeValue{value})
		if err != nil {
			return NativeValue{}, err
		}
		for _, k := range keys.Array.elements {
			item, _ := value.Object.get(k.String)
			v, err := f.nativeJSONRevive(value, k.String, item, callback, depth+1)
			if err != nil {
				return NativeValue{}, err
			}
			if v.Kind == NativeUndefined {
				if _, err := nativeDelete([]NativeValue{value, k}); err != nil {
					return NativeValue{}, err
				}
			} else {
				value.Object.set(k.String, v)
			}
		}
	}
	return f.callWithThis(callback, []NativeValue{stringValue(key), value}, holder)
}

type nativeJSONWriter struct {
	frame        *nativeFrame
	replacer     NativeValue
	keys         []string
	propertyList bool
	seen         map[any]bool
}

func (f *nativeFrame) nativeJSONStringify(args []NativeValue) (NativeValue, error) {
	value := arg(args, 0)
	w := nativeJSONWriter{frame: f, replacer: arg(args, 1), seen: map[any]bool{}}
	if w.replacer.Kind == NativeArrayValue && w.replacer.Array != nil {
		w.propertyList = true
		seen := map[string]bool{}
		for _, v := range w.replacer.Array.elements {
			if v.Kind != NativeString && v.Kind != NativeNumber {
				continue
			}
			s := nativeString(v)
			if !seen[s] {
				seen[s] = true
				w.keys = append(w.keys, s)
			}
		}
	}
	holder := nativeObjectValue(map[string]NativeValue{"": value})
	result, include, err := w.encode(holder, "", value, 0)
	if err != nil {
		return NativeValue{}, err
	}
	if !include {
		return NativeValue{}, nil
	}
	space := arg(args, 2)
	indent := ""
	if space.Kind == NativeNumber {
		n := nativeInteger(space)
		if n > 10 {
			n = 10
		}
		if n > 0 {
			indent = strings.Repeat(" ", n)
		}
	} else if space.Kind == NativeString {
		units := utf16.Encode([]rune(space.String))
		if len(units) > 10 {
			units = units[:10]
		}
		indent = string(utf16.Decode(units))
	}
	if indent != "" {
		var buffer bytes.Buffer
		if err := json.Indent(&buffer, []byte(result), "", indent); err != nil {
			return NativeValue{}, nativeTypeError("JSON.stringify: %v", err)
		}
		result = buffer.String()
	}
	return stringValue(result), nil
}
func quoteNativeJSON(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}
func (w *nativeJSONWriter) encode(holder NativeValue, key string, v NativeValue, depth int) (string, bool, error) {
	if depth > nativeJSONMaxDepth {
		return "", false, nativeTypeError("JSON.stringify maximum nesting exceeded")
	}
	if v.Kind == NativeObjectValue && v.Object != nil {
		if method, ok := v.Object.get("toJSON"); ok && nativeCallable(method) {
			out, err := w.frame.callWithThis(method, []NativeValue{stringValue(key)}, v)
			if err != nil {
				return "", false, err
			}
			v = out
		} else if d, ok := v.Object.data.(*nativeDate); ok {
			out, err := d.call("toJSON", nil)
			if err != nil {
				return "", false, err
			}
			v = out
		}
	}
	if nativeCallable(w.replacer) {
		out, err := w.frame.callWithThis(w.replacer, []NativeValue{stringValue(key), v}, holder)
		if err != nil {
			return "", false, err
		}
		v = out
	}
	switch v.Kind {
	case NativeUndefined, NativeFunctionValue, NativeBuiltinValue:
		return "", false, nil
	case NativeNull:
		return "null", true, nil
	case NativeBoolean:
		return strconv.FormatBool(v.Boolean), true, nil
	case NativeNumber:
		if math.IsNaN(v.Number) || math.IsInf(v.Number, 0) {
			return "null", true, nil
		}
		if v.Number == 0 {
			return "0", true, nil
		}
		b, _ := json.Marshal(v.Number)
		return string(b), true, nil
	case NativeString:
		return quoteNativeJSON(v.String), true, nil
	case NativeErrorValue, NativePromiseValue:
		return "{}", true, nil
	case NativeArrayValue:
		if v.Array == nil {
			return "[]", true, nil
		}
		if w.seen[v.Array] {
			return "", false, nativeTypeError("JSON.stringify: circular structure")
		}
		w.seen[v.Array] = true
		defer delete(w.seen, v.Array)
		parts := make([]string, len(v.Array.elements))
		for i, item := range v.Array.elements {
			s, ok, err := w.encode(v, strconv.Itoa(i), item, depth+1)
			if err != nil {
				return "", false, err
			}
			if !ok {
				s = "null"
			}
			parts[i] = s
		}
		return "[" + strings.Join(parts, ",") + "]", true, nil
	case NativeObjectValue, NativeUint8ArrayValue:
		if v.Kind == NativeObjectValue {
			if v.Object == nil {
				return "{}", true, nil
			}
			if w.seen[v.Object] {
				return "", false, nativeTypeError("JSON.stringify: circular structure")
			}
			w.seen[v.Object] = true
			defer delete(w.seen, v.Object)
		}
		keys := w.keys
		if !w.propertyList {
			result, err := w.frame.nativeObjectBuiltin("Object.keys", []NativeValue{v})
			if err != nil {
				return "", false, err
			}
			keys = make([]string, len(result.Array.elements))
			for i, k := range result.Array.elements {
				keys[i] = k.String
			}
		}
		entries := make([]string, 0, len(keys))
		for _, k := range keys {
			item, err := w.frame.loadProperty(v, k)
			if v.Kind == NativeUint8ArrayValue {
				item, err = w.frame.loadIndex(v, numberValue(nativeNumeric(stringValue(k))))
			}
			if err != nil {
				return "", false, err
			}
			s, ok, err := w.encode(v, k, item, depth+1)
			if err != nil {
				return "", false, err
			}
			if ok {
				entries = append(entries, quoteNativeJSON(k)+":"+s)
			}
		}
		return "{" + strings.Join(entries, ",") + "}", true, nil
	default:
		return "", false, nativeTypeError("JSON.stringify: unsupported value %s", fmt.Sprint(v.Kind))
	}
}
