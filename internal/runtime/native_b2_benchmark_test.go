package runtime

import (
	"net/http"
	"testing"
)

func BenchmarkB2LexicalSlotLoad(b *testing.B) {
	env := newNativeEnv(nil)
	layout := &nativeSlotLayout{names: []string{"value"}, index: map[string]int{"value": 0}}
	env.applySlotLayout(layout)
	env.setSlot(0, NativeValue{Kind: NativeNumber, Number: 42})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = env.getSlot(0)
	}
}

func BenchmarkB2NameMapLoadBaseline(b *testing.B) {
	values := map[string]NativeValue{"value": {Kind: NativeNumber, Number: 42}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = values["value"]
	}
}

func BenchmarkB2ShapePropertyLoad(b *testing.B) {
	object := newNativeObjectOrdered(
		[]string{"id", "name", "active"},
		[]NativeValue{
			{Kind: NativeNumber, Number: 1},
			{Kind: NativeString, String: "Ada"},
			{Kind: NativeBoolean, Boolean: true},
		},
	)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = object.get("name")
	}
}

func BenchmarkB2ShapeDirectSlotLoad(b *testing.B) {
	object := newNativeObjectOrdered(
		[]string{"id", "name", "active"},
		[]NativeValue{
			{Kind: NativeNumber, Number: 1},
			{Kind: NativeString, String: "Ada"},
			{Kind: NativeBoolean, Boolean: true},
		},
	)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = object.getSlot(1)
	}
}

func BenchmarkB2SmallObjectConstruction(b *testing.B) {
	names := []string{"id", "name", "active"}
	values := []NativeValue{
		{Kind: NativeNumber, Number: 1},
		{Kind: NativeString, String: "Ada"},
		{Kind: NativeBoolean, Boolean: true},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		object := newNativeObjectOrdered(names, values)
		if len(object.out) != 0 {
			b.Fatal("small object spilled out of inline storage")
		}
	}
}

func BenchmarkB2HiddenClassTransition(b *testing.B) {
	shape := nativeShapeFor([]string{"id", "name"})
	// Warm the transition cache: the benchmark measures steady-state hidden
	// class reuse, which is the path exercised by repeated request objects.
	_ = shape.transition("active")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = shape.transition("active")
	}
}

func BenchmarkB2CompactObjectStableWrite(b *testing.B) {
	object := newNativeObjectOrdered(
		[]string{"name"},
		[]NativeValue{{Kind: NativeString, String: "Ada"}},
	)
	value := NativeValue{Kind: NativeString, String: "Grace"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		object.set("name", value)
	}
}

func BenchmarkB2CompactSmallInt(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = compactSmallIntValue(200)
	}
}

func BenchmarkB2HTTPBoundaryAllocsPerRequest(b *testing.B) {
	request := nativeHTTPIncomingRequest{
		method: http.MethodPost,
		url:    "/echo",
		host:   "127.0.0.1:3000",
		headers: http.Header{
			"Content-Type": []string{"application/json"},
		},
		body: []byte(`{"name":"Ada"}`),
	}
	response := NativeValue{Kind: NativeObjectValue, Object: newNativeObjectOrdered(
		[]string{"status", "headers", "body"},
		[]NativeValue{
			{Kind: NativeNumber, Number: 200},
			nativeObjectValue(map[string]NativeValue{
				"Content-Type": {Kind: NativeString, String: "application/json"},
			}),
			{Kind: NativeString, String: `{"ok":true}`},
		},
	)}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		value := nativeHTTPServerRequestValue(request)
		if value.Object == nil {
			b.Fatal("request object missing")
		}
		if _, err := nativeHTTPServerResponseSnapshot(response); err != nil {
			b.Fatal(err)
		}
	}
}
