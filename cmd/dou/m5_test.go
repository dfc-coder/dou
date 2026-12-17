package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestRunExposesProgramArgumentsAndEnvironment(t *testing.T) {
	t.Setenv("DOU_M5_E2E", "from-env")

	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `
console.log(dou.args.join("|"))
console.log(dou.env.get("DOU_M5_E2E"))
`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", "--allow-env=DOU_M5_E2E", filename, "alpha", "42", "--verbose"}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "alpha|42|--verbose\nfrom-env\n" {
		t.Fatalf("stdout = %q", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunEnvironmentUsesProcessAuthority(t *testing.T) {
	t.Setenv("AWS_SECRET_KEY", "secret")

	dir := t.TempDir()
	filename := filepath.Join(dir, "main.ts")
	writeFile(t, filename, `console.log(dou.env.get("AWS_SECRET_KEY"))`)

	var stdout, stderr bytes.Buffer
	status := run([]string{"run", "--allow-env=AWS_SECRET_KEY", filename}, &stdout, &stderr)

	if status != 0 {
		t.Fatalf("status = %d, stderr = %q", status, stderr.String())
	}
	if got := stdout.String(); got != "secret\n" {
		t.Fatalf("stdout = %q", got)
	}
}
