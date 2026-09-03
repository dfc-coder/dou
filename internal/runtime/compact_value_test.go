package runtime

import (
	"testing"
	"unsafe"
)

func TestCompactValueIsFourBytes(t *testing.T) {
	if got := unsafe.Sizeof(Value(0)); got != 4 {
		t.Fatalf("sizeof(Value) = %d, want 4", got)
	}
}

func TestCompactValueImmediateSmallIntegers(t *testing.T) {
	for _, number := range []int32{compactSmallIntMin, -1, 0, 1, 200, compactSmallIntMax} {
		value, ok := compactSmallIntValue(number)
		if !ok {
			t.Fatalf("compactSmallIntValue(%d) rejected", number)
		}
		decoded, ok := value.smallInt()
		if !ok || decoded != number {
			t.Fatalf("smallInt() = %d, %v; want %d, true", decoded, ok, number)
		}
	}
}

func TestCompactHeapRoundTripsTypedValues(t *testing.T) {
	heap := &compactHeap{}
	object := newNativeObject(map[string]NativeValue{
		"name": {Kind: NativeString, String: "Ada"},
	})
	array := &nativeArray{elements: []NativeValue{{Kind: NativeNumber, Number: 42}}}

	values := []NativeValue{
		{Kind: NativeUndefined},
		{Kind: NativeNull},
		{Kind: NativeBoolean, Boolean: true},
		{Kind: NativeNumber, Number: 42},
		{Kind: NativeNumber, Number: 3.25},
		{Kind: NativeString, String: "dou"},
		{Kind: NativeObjectValue, Object: object},
		{Kind: NativeArrayValue, Array: array},
	}

	for _, input := range values {
		compact, err := heap.encode(input)
		if err != nil {
			t.Fatalf("encode(%v) error = %v", input.Kind, err)
		}
		decoded, ok := heap.decode(compact)
		if !ok {
			t.Fatalf("decode(%v) failed", input.Kind)
		}
		if !nativeStrictEqual(input, decoded) {
			t.Fatalf("round trip kind %d changed value", input.Kind)
		}
	}
}

func BenchmarkNativeValueDenseSlice(b *testing.B) {
	values := make([]NativeValue, 4096)
	b.ReportAllocs()
	b.SetBytes(int64(len(values)) * int64(unsafe.Sizeof(NativeValue{})))
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for i := range values {
			values[i] = NativeValue{Kind: NativeNumber, Number: float64(i)}
		}
	}
}

func BenchmarkCompactValueDenseSlice(b *testing.B) {
	values := make([]Value, 4096)
	b.ReportAllocs()
	b.SetBytes(int64(len(values)) * int64(unsafe.Sizeof(Value(0))))
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for i := range values {
			value, _ := compactSmallIntValue(int32(i))
			values[i] = value
		}
	}
}
