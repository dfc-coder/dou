package compatibility

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/dfc-coder/dou/internal/frontend"
	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

func TestM10TypeScriptAndESMPackage(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}
	dir := t.TempDir()
	files := map[string]string{
		"main.ts":                                `import type {User} from "./missing-types"; import {type Kind, value} from "./barrel"; import { twice } from "dou-example"; const user: User={id:value};class Holder{answer:number;constructor(private input:number){this.answer=input}};console.log(twice(user.id),new Holder(42).answer)`,
		"barrel.ts":                              `export type { Kind } from "./values"; export * from "./values"`,
		"values.ts":                              `export type Kind=number;export const value:Kind=21`,
		"node_modules/dou-example/package.json":  `{"type":"module","exports":{".":{"import":"./dist/index.js"}}}`,
		"node_modules/dou-example/dist/index.js": `export const twice=(n)=>n*2`,
	}
	for name, source := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	program, err := module.Build(filepath.Join(dir, "main.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runtime.Run(program, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "42 42\n" {
		t.Fatalf("stdout = %q", out.String())
	}
}
