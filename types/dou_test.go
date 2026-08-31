package types

import (
	"os"
	"strings"
	"testing"
)

func TestCanonicalDeclarationMatchesM0ToM3RuntimeSurface(t *testing.T) {
	data, err := os.ReadFile("dou.d.ts")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	const want = `declare var console: {
  log(...values: unknown[]): void
}

declare var dou: {
  sleep(milliseconds: number): Promise<void>
  fs: {
    readText(path: string): Promise<string>
    writeText(path: string, text: string): Promise<void>
  }
}
`

	if got := string(data); got != want {
		t.Fatalf("dou.d.ts =\n%s\nwant =\n%s", got, want)
	}
}

func TestCanonicalDeclarationDoesNotAdvertiseFutureHostSurface(t *testing.T) {
	data, err := os.ReadFile("dou.d.ts")
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	for _, forbidden := range []string{
		"console.error",
		"fetch",
		"process",
		"require",
		"window",
		"document",
		"dou.http",
		"dou.env",
		"readFile",
		": any",
	} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("dou.d.ts advertises unsupported surface %q", forbidden)
		}
	}
}
