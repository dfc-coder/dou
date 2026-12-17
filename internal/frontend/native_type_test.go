package frontend

import "testing"

func TestParseNativeAcceptsGenericReturnTypeAnnotation(t *testing.T) {
	source := []byte(`
export async function read(path: string): Promise<string> {
    return await dou.fs.readText(path)
}
`)

	if _, err := ParseNative("reader.ts", source); err != nil {
		t.Fatalf("ParseNative() error = %v, want generic return type accepted", err)
	}
}

func TestParseNativeAcceptsNestedGenericAndArrayTypeReferences(t *testing.T) {
	source := []byte(`
function load(value: Promise<Array<string>>): Promise<string[]> {
    return value
}
`)

	if _, err := ParseNative("types.ts", source); err != nil {
		t.Fatalf("ParseNative() error = %v, want nested generic and array types accepted", err)
	}
}
