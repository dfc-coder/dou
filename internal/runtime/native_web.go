package runtime

import (
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const nativeJSONMaxDepth = 128

func nativeWebGlobal(name string) (NativeValue, bool) {
	switch name {
	case "JSON":
		return nativeObjectValue(map[string]NativeValue{
			"parse":     nativeBuiltinValue("JSON.parse", NativeValue{}),
			"stringify": nativeBuiltinValue("JSON.stringify", NativeValue{}),
		}), true
	case "TextEncoder", "TextDecoder", "SyntaxError":
		return nativeBuiltinValue(name, NativeValue{}), true
	default:
		return NativeValue{}, false
	}
}

func constructNativeWeb(callee NativeValue, args []NativeValue) (NativeValue, bool, error) {
	if callee.Kind != NativeBuiltinValue || callee.Builtin == nil {
		return NativeValue{}, false, nil
	}

	switch callee.Builtin.name {
	case "TextEncoder":
		return nativeObjectValue(map[string]NativeValue{
			"encoding": {Kind: NativeString, String: "utf-8"},
			"encode":   nativeBuiltinValue("TextEncoder.encode", NativeValue{}),
		}), true, nil
	case "TextDecoder":
		fatal, ignoreBOM, err := nativeTextDecoderOptions(args)
		if err != nil {
			return NativeValue{}, true, err
		}
		receiver := nativeObjectValue(map[string]NativeValue{
			"fatal":     {Kind: NativeBoolean, Boolean: fatal},
			"ignoreBOM": {Kind: NativeBoolean, Boolean: ignoreBOM},
		})
		return nativeObjectValue(map[string]NativeValue{
			"encoding":  {Kind: NativeString, String: "utf-8"},
			"fatal":     {Kind: NativeBoolean, Boolean: fatal},
			"ignoreBOM": {Kind: NativeBoolean, Boolean: ignoreBOM},
			"decode":    nativeBuiltinValue("TextDecoder.decode", receiver),
		}), true, nil
	case "SyntaxError":
		message := ""
		if len(args) > 0 && args[0].Kind != NativeUndefined {
			message = nativeString(args[0])
		}
		return nativeErrorValue("SyntaxError", message), true, nil
	default:
		return NativeValue{}, false, nil
	}
}

func nativeTextDecoderOptions(args []NativeValue) (bool, bool, error) {
	label := "utf-8"
	if len(args) > 0 && args[0].Kind != NativeUndefined {
		if args[0].Kind != NativeString {
			return false, false, nativeTypeError("TextDecoder: label must be a string")
		}
		label = strings.ToLower(strings.TrimSpace(args[0].String))
	}
	switch label {
	case "utf-8", "utf8", "unicode-1-1-utf-8":
	default:
		return false, false, nativeRangeError("TextDecoder: only UTF-8 is supported")
	}

	fatal := false
	ignoreBOM := false
	if len(args) > 1 && args[1].Kind != NativeUndefined {
		options := args[1]
		if options.Kind != NativeObjectValue || options.Object == nil {
			return false, false, nativeTypeError("TextDecoder: options must be an object")
		}
		if value, ok := options.Object.get("fatal"); ok && value.Kind != NativeUndefined {
			fatal = nativeTruthy(value)
		}
		if value, ok := options.Object.get("ignoreBOM"); ok && value.Kind != NativeUndefined {
			ignoreBOM = nativeTruthy(value)
		}
	}
	return fatal, ignoreBOM, nil
}

func (f *nativeFrame) callNativeWebBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	if builtin == nil {
		return NativeValue{}, false, nil
	}

	switch builtin.name {
	case "JSON.parse":
		value, err := f.nativeJSONParse(args)
		return value, true, err
	case "JSON.stringify":
		value, err := f.nativeJSONStringify(args)
		return value, true, err
	case "TextEncoder.encode":
		value, err := nativeTextEncode(args)
		return value, true, err
	case "TextDecoder.decode":
		value, err := nativeTextDecode(builtin.receiver, args)
		return value, true, err
	case "String.slice", "String.substring", "String.includes", "String.startsWith", "String.endsWith", "String.split":
		value, err := nativeStringBuiltin(builtin, args)
		return value, true, err
	default:
		return NativeValue{}, false, nil
	}
}

func nativeWebProperty(value NativeValue, property string) (NativeValue, bool, error) {
	if value.Kind != NativeString {
		return NativeValue{}, false, nil
	}

	switch property {
	case "length":
		return NativeValue{Kind: NativeNumber, Number: float64(nativeUTF16Length(value.String))}, true, nil
	case "slice", "substring", "includes", "startsWith", "endsWith", "split":
		return nativeBuiltinValue("String."+property, value), true, nil
	default:
		return NativeValue{}, false, nil
	}
}

func nativeTextEncode(args []NativeValue) (NativeValue, error) {
	text := ""
	if len(args) > 0 && args[0].Kind != NativeUndefined {
		text = nativeString(args[0])
	}
	data := append([]byte(nil), []byte(text)...)
	return nativeBytesValue(data), nil
}

func nativeTextDecode(receiver NativeValue, args []NativeValue) (NativeValue, error) {
	fatal := false
	ignoreBOM := false
	if receiver.Kind == NativeObjectValue && receiver.Object != nil {
		if value, ok := receiver.Object.get("fatal"); ok && value.Kind == NativeBoolean {
			fatal = value.Boolean
		}
		if value, ok := receiver.Object.get("ignoreBOM"); ok && value.Kind == NativeBoolean {
			ignoreBOM = value.Boolean
		}
	}

	var data []byte
	if len(args) > 0 && args[0].Kind != NativeUndefined {
		if args[0].Kind != NativeUint8ArrayValue {
			return NativeValue{}, nativeTypeError("TextDecoder.decode: input must be a Uint8Array")
		}
		var err error
		data, err = nativeBytesSnapshot(args[0], "TextDecoder.decode")
		if err != nil {
			return NativeValue{}, err
		}
	}

	if fatal && !utf8.Valid(data) {
		return NativeValue{}, nativeTypeError("TextDecoder.decode: input is not valid UTF-8")
	}
	if !utf8.Valid(data) {
		data = []byte(strings.ToValidUTF8(string(data), "\uFFFD"))
	}
	if !ignoreBOM && len(data) >= 3 && data[0] == 0xef && data[1] == 0xbb && data[2] == 0xbf {
		data = data[3:]
	}
	return NativeValue{Kind: NativeString, String: string(data)}, nil
}

func nativeStringBuiltin(builtin *nativeBuiltin, args []NativeValue) (NativeValue, error) {
	if builtin.receiver.Kind != NativeString {
		return NativeValue{}, nativeTypeError("%s receiver is not a string", builtin.name)
	}
	text := builtin.receiver.String

	switch builtin.name {
	case "String.slice":
		units := utf16.Encode([]rune(text))
		start := nativeStringIndexArg(args, 0, 0)
		end := nativeStringIndexArg(args, 1, len(units))
		start = nativeSliceIndex(start, len(units))
		end = nativeSliceIndex(end, len(units))
		if end < start {
			end = start
		}
		return NativeValue{Kind: NativeString, String: string(utf16.Decode(units[start:end]))}, nil
	case "String.substring":
		units := utf16.Encode([]rune(text))
		start := nativeSubstringIndex(nativeStringIndexArg(args, 0, 0), len(units))
		end := nativeSubstringIndex(nativeStringIndexArg(args, 1, len(units)), len(units))
		if start > end {
			start, end = end, start
		}
		return NativeValue{Kind: NativeString, String: string(utf16.Decode(units[start:end]))}, nil
	case "String.includes":
		search := nativeStringArgument(args, 0, "undefined")
		position := nativeSubstringIndex(nativeStringIndexArg(args, 1, 0), nativeUTF16Length(text))
		return NativeValue{Kind: NativeBoolean, Boolean: nativeStringIncludesAtOrAfter(text, search, position)}, nil
	case "String.startsWith":
		search := nativeStringArgument(args, 0, "undefined")
		position := nativeSubstringIndex(nativeStringIndexArg(args, 1, 0), nativeUTF16Length(text))
		return NativeValue{Kind: NativeBoolean, Boolean: nativeStringStartsAt(text, search, position)}, nil
	case "String.endsWith":
		search := nativeStringArgument(args, 0, "undefined")
		end := nativeSubstringIndex(nativeStringIndexArg(args, 1, nativeUTF16Length(text)), nativeUTF16Length(text))
		return NativeValue{Kind: NativeBoolean, Boolean: nativeStringEndsAt(text, search, end)}, nil
	case "String.split":
		if v := arg(args, 0); v.Kind == NativeObjectValue && v.Object != nil {
			if _, ok := v.Object.data.(*nativeRegExp); ok {
				return NativeValue{}, nativeTypeError("RegExp separators are not yet supported by String.split")
			}
		}
		return nativeStringSplit(text, args)
	default:
		return NativeValue{}, nativeTypeError("unsupported string builtin %s", builtin.name)
	}
}

func nativeUTF16Length(value string) int {
	return len(utf16.Encode([]rune(value)))
}

func nativeStringIndexArg(args []NativeValue, index, fallback int) int {
	if index >= len(args) || args[index].Kind == NativeUndefined {
		return fallback
	}
	value := args[index]
	if value.Kind != NativeNumber || math.IsNaN(value.Number) {
		return 0
	}
	if math.IsInf(value.Number, 1) {
		return math.MaxInt
	}
	if math.IsInf(value.Number, -1) {
		return math.MinInt
	}
	return int(math.Trunc(value.Number))
}

func nativeSliceIndex(index, length int) int {
	if index < 0 {
		index = length + index
		if index < 0 {
			return 0
		}
	}
	if index > length {
		return length
	}
	return index
}

func nativeSubstringIndex(index, length int) int {
	if index < 0 {
		return 0
	}
	if index > length {
		return length
	}
	return index
}

func nativeStringArgument(args []NativeValue, index int, fallback string) string {
	if index >= len(args) {
		return fallback
	}
	return nativeString(args[index])
}

func nativeStringIncludesAtOrAfter(text, search string, position int) bool {
	textUnits := utf16.Encode([]rune(text))
	searchUnits := utf16.Encode([]rune(search))
	if position > len(textUnits) {
		position = len(textUnits)
	}
	for i := position; i+len(searchUnits) <= len(textUnits); i++ {
		if nativeUTF16Equal(textUnits[i:i+len(searchUnits)], searchUnits) {
			return true
		}
	}
	return false
}

func nativeStringStartsAt(text, search string, position int) bool {
	textUnits := utf16.Encode([]rune(text))
	searchUnits := utf16.Encode([]rune(search))
	if position < 0 || position+len(searchUnits) > len(textUnits) {
		return false
	}
	return nativeUTF16Equal(textUnits[position:position+len(searchUnits)], searchUnits)
}

func nativeStringEndsAt(text, search string, end int) bool {
	textUnits := utf16.Encode([]rune(text))
	searchUnits := utf16.Encode([]rune(search))
	start := end - len(searchUnits)
	if start < 0 || end > len(textUnits) {
		return false
	}
	return nativeUTF16Equal(textUnits[start:end], searchUnits)
}

func nativeUTF16Equal(left, right []uint16) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func nativeStringSplit(text string, args []NativeValue) (NativeValue, error) {
	limit := uint64(math.MaxUint32)
	if len(args) > 1 && args[1].Kind != NativeUndefined {
		if args[1].Kind != NativeNumber || math.IsNaN(args[1].Number) || args[1].Number <= 0 {
			limit = 0
		} else if args[1].Number < float64(math.MaxUint32) {
			limit = uint64(args[1].Number)
		}
	}
	if limit == 0 {
		return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{}}, nil
	}

	if len(args) == 0 || args[0].Kind == NativeUndefined {
		return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: []NativeValue{{Kind: NativeString, String: text}}}}, nil
	}
	separator := nativeString(args[0])
	var parts []string
	if separator == "" {
		units := utf16.Encode([]rune(text))
		parts = make([]string, 0, len(units))
		for _, unit := range units {
			parts = append(parts, string(utf16.Decode([]uint16{unit})))
		}
	} else {
		parts = strings.Split(text, separator)
	}
	if uint64(len(parts)) > limit {
		parts = parts[:int(limit)]
	}
	elements := make([]NativeValue, len(parts))
	for i, part := range parts {
		elements[i] = NativeValue{Kind: NativeString, String: part}
	}
	return NativeValue{Kind: NativeArrayValue, Array: &nativeArray{elements: elements}}, nil
}

func nativeSyntaxError(message string) error {
	return nativeException{value: nativeErrorValue("SyntaxError", message)}
}
