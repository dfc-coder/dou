package runtime

import (
	"math"
	"regexp"
	"strings"
	"time"
)

type nativeCollectionEntry struct {
	key, value NativeValue
	live       bool
}
type nativeCollection struct {
	isMap   bool
	entries []nativeCollectionEntry
	index   map[NativeValue]int
}
type nativeIterator struct {
	values []NativeValue
	next   int
}

func collectionKey(v NativeValue) NativeValue {
	if v.Kind == NativeNumber && math.IsNaN(v.Number) {
		return NativeValue{Kind: NativeNumber, String: "NaN"}
	}
	if v.Kind == NativeNumber && v.Number == 0 {
		return numberValue(0)
	}
	return v
}
func (c *nativeCollection) set(key, value NativeValue) {
	k := collectionKey(key)
	if i, ok := c.index[k]; ok {
		c.entries[i].value = value
		return
	}
	if key.Kind == NativeNumber && key.Number == 0 {
		key = numberValue(0)
	}
	c.index[k] = len(c.entries)
	c.entries = append(c.entries, nativeCollectionEntry{key: key, value: value, live: true})
}
func (c *nativeCollection) remove(key NativeValue) bool {
	k := collectionKey(key)
	i, ok := c.index[k]
	if !ok {
		return false
	}
	delete(c.index, k)
	c.entries[i] = nativeCollectionEntry{}
	// Bound tombstones while retaining insertion order. Iterators in this runtime
	// materialize their values; no active iterator retains an entry index.
	if len(c.entries) > 64 && len(c.entries) > 2*len(c.index) {
		entries := make([]nativeCollectionEntry, 0, len(c.index))
		for _, entry := range c.entries {
			if entry.live {
				c.index[collectionKey(entry.key)] = len(entries)
				entries = append(entries, entry)
			}
		}
		c.entries = entries
	}
	return true
}
func (c *nativeCollection) values(mode string) []NativeValue {
	values := make([]NativeValue, 0, len(c.index))
	for _, entry := range c.entries {
		if !entry.live {
			continue
		}
		switch mode {
		case "keys":
			values = append(values, entry.key)
		case "values":
			values = append(values, entry.value)
		default:
			values = append(values, arrayValue([]NativeValue{entry.key, entry.value}))
		}
	}
	return values
}
func nativeBackedObject(data any) NativeValue {
	v := nativeObjectValue(nil)
	v.Object.data = data
	return v
}
func nativeRuntimeObjectGlobal(name string) (NativeValue, bool) {
	switch name {
	case "Map", "Set", "Date", "RegExp", "ArrayBuffer":
		return nativeBuiltinValue(name, NativeValue{}), true
	}
	return NativeValue{}, false
}
func (f *nativeFrame) constructRuntimeObject(name string, args []NativeValue) (NativeValue, bool, error) {
	switch name {
	case "ArrayBuffer":
		v, err := constructNativeArrayBuffer(args)
		return v, true, err
	case "Map", "Set":
		c := &nativeCollection{isMap: name == "Map", index: make(map[NativeValue]int)}
		if first := arg(args, 0); first.Kind != NativeUndefined && first.Kind != NativeNull {
			values, err := nativeIterableValues([]NativeValue{first})
			if err != nil {
				return NativeValue{}, true, err
			}
			for _, v := range values.Array.elements {
				if c.isMap {
					if v.Kind != NativeArrayValue || v.Array == nil {
						return NativeValue{}, true, nativeTypeError("Map entry must be an array")
					}
					c.set(arg(v.Array.elements, 0), arg(v.Array.elements, 1))
				} else {
					c.set(v, v)
				}
			}
		}
		return nativeBackedObject(c), true, nil
	case "Date":
		d := constructNativeDate(args)
		return nativeBackedObject(d), true, nil
	case "RegExp":
		r, err := constructNativeRegExp(args)
		if err != nil {
			return NativeValue{}, true, err
		}
		v := nativeBackedObject(r)
		v.Object.set("lastIndex", numberValue(0))
		return v, true, nil
	}
	return NativeValue{}, false, nil
}
func nativeRuntimeObjectProperty(value NativeValue, property string) (NativeValue, bool) {
	if value.Kind == NativeBuiltinValue && value.Builtin != nil && value.Builtin.name == "ArrayBuffer" && property == "isView" {
		return nativeBuiltinValue("ArrayBuffer.isView", value), true
	}
	if value.Kind == NativeBuiltinValue && value.Builtin != nil && value.Builtin.name == "Date" {
		switch property {
		case "now", "parse", "UTC":
			return nativeBuiltinValue("Date."+property, value), true
		}
	}
	if value.Kind != NativeObjectValue || value.Object == nil {
		return NativeValue{}, false
	}
	switch data := value.Object.data.(type) {
	case *nativeArrayBuffer:
		if property == "byteLength" {
			return numberValue(float64(len(data.data))), true
		}
		if property == "slice" {
			return nativeBuiltinValue("ArrayBuffer.slice", value), true
		}
	case *nativeCollection:
		prefix := "Set."
		if data.isMap {
			prefix = "Map."
		}
		if property == "size" {
			return numberValue(float64(len(data.index))), true
		}
		switch property {
		case "has", "delete", "clear", "keys", "values", "entries", "forEach":
			return nativeBuiltinValue(prefix+property, value), true
		case "get", "set":
			if data.isMap {
				return nativeBuiltinValue(prefix+property, value), true
			}
		case "add":
			if !data.isMap {
				return nativeBuiltinValue(prefix+property, value), true
			}
		}
	case *nativeIterator:
		if property == "next" {
			return nativeBuiltinValue("Iterator.next", value), true
		}
	case *nativeDate:
		if strings.Contains(" getTime valueOf toISOString toJSON getFullYear getMonth getDate getDay getHours getMinutes getSeconds getMilliseconds getUTCFullYear getUTCMonth getUTCDate getUTCDay getUTCHours getUTCMinutes getUTCSeconds getUTCMilliseconds setTime toString ", " "+property+" ") {
			return nativeBuiltinValue("Date."+property, value), true
		}
	case *nativeRegExp:
		switch property {
		case "source":
			return stringValue(data.source), true
		case "flags":
			return stringValue(data.flags), true
		case "global":
			return boolValue(data.global), true
		case "ignoreCase":
			return boolValue(strings.Contains(data.flags, "i")), true
		case "multiline":
			return boolValue(strings.Contains(data.flags, "m")), true
		case "sticky":
			return boolValue(data.sticky), true
		case "unicode":
			return boolValue(strings.Contains(data.flags, "u")), true
		case "dotAll":
			return boolValue(strings.Contains(data.flags, "s")), true
		case "test", "exec", "toString":
			return nativeBuiltinValue("RegExp."+property, value), true
		}
	}
	return NativeValue{}, false
}
func (f *nativeFrame) callRuntimeObjectBuiltin(b *nativeBuiltin, args []NativeValue) (NativeValue, bool, error) {
	name := b.name
	switch name {
	case "Date":
		return stringValue(nativeDateString(time.Now())), true, nil
	case "RegExp":
		return f.constructRuntimeObject("RegExp", args)
	case "Date.now":
		return numberValue(float64(time.Now().UnixMilli())), true, nil
	case "Date.parse":
		return numberValue(parseNativeDate(nativeString(arg(args, 0))).milliseconds), true, nil
	case "Date.UTC":
		return numberValue(nativeDateFromParts(args, time.UTC).milliseconds), true, nil
	}
	if b.receiver.Kind != NativeObjectValue || b.receiver.Object == nil {
		return NativeValue{}, false, nil
	}
	switch data := b.receiver.Object.data.(type) {
	case *nativeCollection:
		method := name[strings.IndexByte(name, '.')+1:]
		key := arg(args, 0)
		switch method {
		case "set", "add":
			v := arg(args, 1)
			if !data.isMap {
				v = key
			}
			data.set(key, v)
			return b.receiver, true, nil
		case "get":
			if i, ok := data.index[collectionKey(key)]; ok {
				return data.entries[i].value, true, nil
			}
			return NativeValue{}, true, nil
		case "has":
			_, ok := data.index[collectionKey(key)]
			return boolValue(ok), true, nil
		case "delete":
			return boolValue(data.remove(key)), true, nil
		case "clear":
			data.entries = nil
			clear(data.index)
			return NativeValue{}, true, nil
		case "keys", "values", "entries":
			return nativeBackedObject(&nativeIterator{values: data.values(method)}), true, nil
		case "forEach":
			if !nativeCallable(key) {
				return NativeValue{}, true, nativeTypeError("collection callback must be callable")
			}
			// Snapshot entries; re-read live values in case the callback modifies a key.
			for _, entry := range data.values("keys") {
				if i, ok := data.index[collectionKey(entry)]; ok {
					if _, err := f.callWithThis(key, []NativeValue{data.entries[i].value, entry, b.receiver}, arg(args, 1)); err != nil {
						return NativeValue{}, true, err
					}
				}
			}
			return NativeValue{}, true, nil
		}
	case *nativeIterator:
		if name == "Iterator.next" {
			done := data.next >= len(data.values)
			v := NativeValue{}
			if !done {
				v = data.values[data.next]
				data.next++
			}
			return NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered([]string{"value", "done"}, []NativeValue{v, boolValue(done)})}, true, nil
		}
	case *nativeDate:
		if strings.HasPrefix(name, "Date.") {
			v, e := data.call(name[5:], args)
			return v, true, e
		}
	case *nativeRegExp:
		switch name {
		case "RegExp.toString":
			return stringValue("/" + data.source + "/" + data.flags), true, nil
		case "RegExp.exec", "RegExp.test":
			v := data.exec(b.receiver, nativeString(arg(args, 0)))
			if name == "RegExp.test" {
				v = boolValue(v.Kind != NativeNull)
			}
			return v, true, nil
		}
	}
	return NativeValue{}, false, nil
}
func nativeCollectionIterable(v NativeValue) ([]NativeValue, bool) {
	if v.Kind != NativeObjectValue || v.Object == nil {
		return nil, false
	}
	switch data := v.Object.data.(type) {
	case *nativeCollection:
		mode := "values"
		if data.isMap {
			mode = "entries"
		}
		return data.values(mode), true
	case *nativeIterator:
		values := append([]NativeValue(nil), data.values[data.next:]...)
		data.next = len(data.values)
		return values, true
	}
	return nil, false
}

type nativeDate struct{ milliseconds float64 }

func dateMillis(n float64) *nativeDate {
	if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 8.64e15 {
		return &nativeDate{math.NaN()}
	}
	return &nativeDate{math.Trunc(n)}
}
func parseNativeDate(s string) *nativeDate {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02", "2006-01-02T15:04:05.999999999", "2006-01-02T15:04", "2006-01", "2006"} {
		zone := time.UTC
		if strings.Contains(layout, "T") && layout != time.RFC3339Nano {
			zone = time.Local
		}
		if t, err := time.ParseInLocation(layout, s, zone); err == nil {
			return dateMillis(float64(t.UnixMilli()))
		}
	}
	return dateMillis(math.NaN())
}
func nativeDateFromParts(args []NativeValue, zone *time.Location) *nativeDate {
	defaults := []int{0, 0, 1, 0, 0, 0, 0}
	for i := 0; i < len(args) && i < len(defaults); i++ {
		n := nativeNumeric(args[i])
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 1e9 {
			return dateMillis(math.NaN())
		}
		defaults[i] = int(math.Trunc(n))
	}
	if len(args) == 0 {
		return dateMillis(math.NaN())
	}
	if defaults[0] >= 0 && defaults[0] < 100 {
		defaults[0] += 1900
	}
	t := time.Date(defaults[0], time.Month(defaults[1]+1), defaults[2], defaults[3], defaults[4], defaults[5], defaults[6]*int(time.Millisecond), zone)
	return dateMillis(float64(t.UnixMilli()))
}
func constructNativeDate(args []NativeValue) *nativeDate {
	if len(args) == 0 {
		return dateMillis(float64(time.Now().UnixMilli()))
	}
	if len(args) > 1 {
		return nativeDateFromParts(args, time.Local)
	}
	v := args[0]
	if v.Kind == NativeString {
		return parseNativeDate(v.String)
	}
	if v.Kind == NativeObjectValue && v.Object != nil {
		if d, ok := v.Object.data.(*nativeDate); ok {
			return dateMillis(d.milliseconds)
		}
	}
	return dateMillis(nativeNumeric(v))
}
func nativeDateString(t time.Time) string {
	return t.Local().Format("Mon Jan 02 2006 15:04:05 GMT-0700 (MST)")
}
func (d *nativeDate) call(name string, args []NativeValue) (NativeValue, error) {
	if name == "setTime" {
		d.milliseconds = dateMillis(nativeNumeric(arg(args, 0))).milliseconds
		return numberValue(d.milliseconds), nil
	}
	switch name {
	case "getTime", "valueOf":
		return numberValue(d.milliseconds), nil
	}
	if math.IsNaN(d.milliseconds) {
		switch name {
		case "toISOString":
			return NativeValue{}, nativeRangeError("invalid time value")
		case "toJSON":
			return NativeValue{Kind: NativeNull}, nil
		case "toString":
			return stringValue("Invalid Date"), nil
		}
		return numberValue(math.NaN()), nil
	}
	t := time.UnixMilli(int64(d.milliseconds))
	switch name {
	case "toISOString", "toJSON":
		return stringValue(t.UTC().Format("2006-01-02T15:04:05.000Z")), nil
	case "toString":
		return stringValue(nativeDateString(t)), nil
	}
	if strings.HasPrefix(name, "getUTC") {
		t = t.UTC()
		name = "get" + name[6:]
	} else {
		t = t.Local()
	}
	switch name {
	case "getFullYear":
		return numberValue(float64(t.Year())), nil
	case "getMonth":
		return numberValue(float64(t.Month() - 1)), nil
	case "getDate":
		return numberValue(float64(t.Day())), nil
	case "getDay":
		return numberValue(float64(t.Weekday())), nil
	case "getHours":
		return numberValue(float64(t.Hour())), nil
	case "getMinutes":
		return numberValue(float64(t.Minute())), nil
	case "getSeconds":
		return numberValue(float64(t.Second())), nil
	case "getMilliseconds":
		return numberValue(float64(t.Nanosecond() / int(time.Millisecond))), nil
	}
	return NativeValue{}, nativeTypeError("unsupported Date.%s", name)
}

// Go's linear-time regex engine implements a portable subset. Unsupported
// ECMAScript constructs (lookaround, backreferences, etc.) fail explicitly.
type nativeRegExp struct {
	source, flags  string
	compiled       *regexp.Regexp
	global, sticky bool
}

func constructNativeRegExp(args []NativeValue) (*nativeRegExp, error) {
	source, flags := "", ""
	if v := arg(args, 0); v.Kind != NativeUndefined {
		source = nativeString(v)
		if v.Kind == NativeObjectValue && v.Object != nil {
			if r, ok := v.Object.data.(*nativeRegExp); ok {
				source, flags = r.source, r.flags
			}
		}
	}
	if v := arg(args, 1); v.Kind != NativeUndefined {
		flags = nativeString(v)
	}
	seen := map[rune]bool{}
	for _, flag := range flags {
		if !strings.ContainsRune("gimsuy", flag) || seen[flag] {
			return nil, nativeSyntaxError("unsupported or duplicate RegExp flag")
		}
		seen[flag] = true
	}
	ordered := ""
	for _, flag := range "gimsuy" {
		if seen[flag] {
			ordered += string(flag)
		}
	}
	options := ""
	for _, flag := range "ims" {
		if seen[flag] {
			options += string(flag)
		}
	}
	// Reject RE2-specific extension syntax which is not ECMAScript syntax.
	if strings.Contains(source, "(?P<") || strings.Contains(source, "(?i") || strings.Contains(source, "(?m") || strings.Contains(source, "(?s") || strings.Contains(source, "\\A") || strings.Contains(source, "\\z") {
		return nil, nativeSyntaxError("unsupported ECMAScript RegExp pattern")
	}
	pattern := source
	if options != "" {
		pattern = "(?" + options + ")" + source
	}
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		return nil, nativeSyntaxError("unsupported or invalid RegExp: " + err.Error())
	}
	if source == "" {
		source = "(?:)"
	}
	return &nativeRegExp{source: source, flags: ordered, compiled: compiled, global: seen['g'], sticky: seen['y']}, nil
}
func byteOffsetForUTF16(s string, n int) int {
	if n < 0 {
		return 0
	}
	units := 0
	for i, r := range s {
		if units >= n {
			return i
		}
		units++
		if r > 0xFFFF {
			units++
		}
	}
	if units >= n {
		return len(s)
	}
	return -1
}
func (r *nativeRegExp) exec(receiver NativeValue, text string) NativeValue {
	start := 0
	if r.global || r.sticky {
		idx, _ := receiver.Object.get("lastIndex")
		start = byteOffsetForUTF16(text, nativeInteger(idx))
	}
	noMatch := func() NativeValue {
		if r.global || r.sticky {
			receiver.Object.set("lastIndex", numberValue(0))
		}
		return NativeValue{Kind: NativeNull}
	}
	if start < 0 {
		return noMatch()
	}
	// Search against the entire string to preserve anchor semantics.
	var match []int
	for _, candidate := range r.compiled.FindAllStringSubmatchIndex(text, -1) {
		if candidate[0] >= start {
			match = candidate
			break
		}
	}
	if match == nil || r.sticky && match[0] != start {
		return noMatch()
	}
	if r.global || r.sticky {
		receiver.Object.set("lastIndex", numberValue(float64(nativeUTF16Length(text[:match[1]]))))
	}
	values := make([]NativeValue, len(match)/2)
	for i := range values {
		if match[2*i] >= 0 {
			values[i] = stringValue(text[match[2*i]:match[2*i+1]])
		}
	}
	out := arrayValue(values)
	out.Array.props = map[string]NativeValue{"index": numberValue(float64(nativeUTF16Length(text[:match[0]]))), "input": stringValue(text), "groups": {}}
	return out
}

func (f *nativeFrame) replaceNativeRegExp(re *nativeRegExp, receiver NativeValue, text string, replacement NativeValue, all bool) (NativeValue, error) {
	if all && !re.global {
		return NativeValue{}, nativeTypeError("replaceAll requires a global RegExp")
	}
	n := 1
	if re.global {
		n = -1
		receiver.Object.set("lastIndex", numberValue(0))
	}
	matches := re.compiled.FindAllStringSubmatchIndex(text, n)
	var b strings.Builder
	last := 0
	for _, match := range matches {
		if re.sticky && match[0] != last {
			break
		}
		b.WriteString(text[last:match[0]])
		groups := make([]NativeValue, len(match)/2)
		for i := range groups {
			if match[2*i] >= 0 {
				groups[i] = stringValue(text[match[2*i]:match[2*i+1]])
			}
		}
		if nativeCallable(replacement) {
			args := append(groups, numberValue(float64(nativeUTF16Length(text[:match[0]]))), stringValue(text))
			v, err := f.call(replacement, args)
			if err != nil {
				return NativeValue{}, err
			}
			b.WriteString(nativeString(v))
		} else {
			// Expand numeric captures before the ordinary JS dollar substitutions.
			raw := nativeString(replacement)
			var out strings.Builder
			for i := 0; i < len(raw); i++ {
				if raw[i] == '$' && i+1 < len(raw) {
					j := i + 1
					if raw[j] >= '1' && raw[j] <= '9' {
						k := int(raw[j] - '0')
						if j+1 < len(raw) && raw[j+1] >= '0' && raw[j+1] <= '9' && k*10+int(raw[j+1]-'0') < len(groups) {
							k = k*10 + int(raw[j+1]-'0')
							j++
						}
						if k < len(groups) {
							if groups[k].Kind != NativeUndefined {
								out.WriteString(groups[k].String)
							}
							i = j
							continue
						}
					}
					switch raw[j] {
					case '$':
						out.WriteByte('$')
						i = j
						continue
					case '&':
						out.WriteString(groups[0].String)
						i = j
						continue
					case '`':
						out.WriteString(text[:match[0]])
						i = j
						continue
					case 39:
						out.WriteString(text[match[1]:])
						i = j
						continue
					}
				}
				out.WriteByte(raw[i])
			}
			b.WriteString(out.String())
		}
		last = match[1]
	}
	b.WriteString(text[last:])
	return stringValue(b.String()), nil
}
