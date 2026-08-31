# Dou — M4 Software Design Document

**Status:** Draft for review  
**Milestone:** M4  
**Objective:** Own the TypeScript program contract  
**Behavioral contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M4 makes Dou the explicit owner of the TypeScript program contract without adding another compiler path, another esbuild pass, editor infrastructure, or new host capabilities.

The conceptual architecture remains:

```text
TypeScript
    ↓
Dou frontend / program rules
    ↓
Goja
    ↕
Dou host runtime
```

The current implementation is:

```text
TypeScript
    ↓
Dou frontend
  [one esbuild Transform + internal JavaScript AST]
    ↓
Goja
```

The following rule is architectural, not incidental:

> **JavaScript is not Dou's programming model, product model, public target, or stable IR. JavaScript is only the current internal representation used to connect the TypeScript frontend to Goja.**

M4 therefore has only two product outcomes:

```text
M4
→ Dou owns the TypeScript program contract
→ Dou owns one canonical TypeScript declaration for its native runtime API
```

---

## 2. Existing implementation before M4

For each module, M3 currently performs:

```text
read .ts
  ↓
frontend.Transform
  ↓
JavaScript ESM
  ↓
tdewolff JavaScript parse
  ↓
validateModuleAST
  ↓
module import/export analysis
  ↓
private Dou wrapper rendering
  ↓
module.Program
  ↓
runtime.Run
  ↓
Goja
```

The important current facts are:

- `frontend.Transform` uses the esbuild Go API in-process;
- the target is currently `api.ES2015`;
- TypeScript-only syntax is erased before the JavaScript AST is analyzed;
- M1 already uses the JavaScript AST to classify module forms and dynamic import;
- `module.Program` carries wrapper JavaScript for execution by Goja;
- none of those JavaScript representations are public Dou contracts.

M4 changes the ownership of program decisions, not the overall execution architecture.

---

## 3. Derived technical decisions

```text
Frontend transforms per module       one
JavaScript AST parses per module     one
External processes                   none
Current esbuild target               ES2015, internal only
Feature preservation override        only forms Dou must classify itself
Program-form classifier              existing AST validation path
New parser                           none
New frontend path                    none
Second esbuild pass                  none
Stable Dou IR                        none
Runtime changes                      none expected
New host API                         none
Canonical declaration                types/dou.d.ts
Declaration generation framework     none
Editor integration                   none
Project initialization               none
TypeScript semantic checking         none in dou run
```

This design deliberately keeps startup work close to M3: one file read, one esbuild transform, one AST parse, one program-analysis path.

---

## 4. One frontend transform

M4 does **not** split the frontend into a normalization pass and a later Goja-lowering pass.

The current `frontend.Transform` remains the one concrete transform.

Conceptually:

```go
api.Transform(source, api.TransformOptions{
    Loader:      api.LoaderTS,
    Sourcefile:  filename,
    Target:      api.ES2015,
    Platform:    api.PlatformNeutral,
    Format:      api.FormatESModule,
    TreeShaking: api.TreeShakingFalse,
    TsconfigRaw: `{"compilerOptions":{"verbatimModuleSyntax":true}}`,
    Supported: map[string]bool{
        "top-level-await": true,
        "dynamic-import":  true,
    },
})
```

The `Supported` overrides have one purpose:

```text
prevent esbuild target compatibility
from making a Dou product decision
```

They do **not** mean that Dou supports top-level await or dynamic import.

Instead:

```text
source contains TLA / dynamic import
        ↓
esbuild preserves the form long enough for Dou to inspect it
        ↓
Dou AST validation classifies it
        ↓
Dou rejects it before execution
```

Valid M0-M3 source still receives the same normal ES2015 lowering required by the current pinned Goja path.

`ES2015` therefore remains an implementation compatibility setting, not a Dou language level.

---

## 5. One AST and one program-analysis path

M4 reuses the JavaScript AST that M1 already creates after TypeScript-only syntax has been erased.

No second parser and no source-level compiler framework are introduced.

The existing flow remains:

```text
frontend.Transform
      ↓
js.Parse
      ↓
validateModuleAST
      ↓
existing import/export analysis
```

`validateModuleAST` is extended from the current dynamic-import check to the M4 unsupported-form checks that must survive esbuild lowering.

The visitor tracks only the state required to distinguish module-level `await` from `await` inside a function.

Conceptually:

```text
AST walk
├─ dynamic import encountered → unsupported
└─ await encountered
      ├─ inside function → allowed by M4
      └─ module level    → unsupported
```

The implementation must cover both ordinary top-level `await` and other module-level await-bearing forms such as `for await` if represented separately by the parser.

The exact AST node types are an implementation detail of the pinned parser. M4 tests define the behavior.

There is no:

```text
ProgramClassifier interface
FrontendAdapter
SourceAnalyzer registry
second AST
second program-validity path
```

---

## 6. Program preparation remains one operation

The resulting implementation path is:

```text
TypeScript source
      ↓
one esbuild Transform
      ↓
one internal JavaScript AST
      ↓
Dou validation + module analysis
      ↓
existing private module wrapper lowering
      ↓
module.Program
      ↓
existing runtime.Run
      ↓
Goja
```

Or, at the architectural level:

```text
TypeScript
    ↓
Dou frontend / program rules
    ↓
Goja
```

The longer diagram describes implementation mechanics only. The shorter diagram describes Dou.

---

## 7. JavaScript must remain internal

M4 explicitly prevents the current implementation from becoming architecture by inertia.

The following are internal only:

```text
esbuild output JavaScript
internal JavaScript AST
private wrapper JavaScript
module.Program.Code
ES2015 target
```

They must not become:

```text
Dou JavaScript language level
Dou public emitted format
Dou stable IR
ExecutionBackend contract
FrontendOutput contract
JavaScript compatibility promise beyond tested behavior
```

`module.Program` may continue to exist because it is a useful current implementation value. M4 does not rename, generalize, expose, or stabilize it as an intermediate representation.

When an official stable TypeScript-Go embedding API eventually justifies a frontend change, Dou may change or remove these internal JavaScript mechanics without changing the public TypeScript program contract.

No interface is added now merely to anticipate that future change.

---

## 8. Canonical TypeScript declaration

M4 adds one source-controlled declaration file:

```text
types/dou.d.ts
```

Its role is narrow:

> describe the native TypeScript surface Dou actually provides today.

The initial declaration is conceptually:

```ts
declare var console: {
  log(...values: unknown[]): void
}

declare var dou: {
  sleep(milliseconds: number): Promise<void>
  fs: {
    readText(path: string): Promise<string>
    writeText(path: string, text: string): Promise<void>
  }
}
```

`var` is intentional because the current globals installed in Goja are ordinary mutable global bindings; M4 does not claim stronger immutability than the runtime provides.

The declaration does not include:

```text
console.error
fetch
process
require
window
document
dou.http
dou.env
dou.fs.readFile
```

unless a future accepted milestone implements those members.

The declaration is not generated from a schema. Four current native members do not justify an API registry or declaration generator.

---

## 9. Editor/tooling discovery is not M4

M4 owns the declaration artifact, not every mechanism by which an editor may discover it.

Therefore M4 does not add:

```text
dou init
tsconfig generation
npm package solely for typings
TypeScript language-service integration
VS Code extension
Dou LSP
editor fixtures
editor integration CI
```

This is a deliberate boundary.

The original problem has two separate parts:

```text
A. Dou has no canonical TypeScript definition of `dou`
   → M4 solves this.

B. A specific editor/project does not automatically discover that definition
   → future tooling/distribution concern.
```

M4 does not spend runtime or CI complexity solving B.

---

## 10. Diagnostics

Malformed TypeScript remains an esbuild syntax failure with the existing useful file/line/column formatting when available.

Dou-owned exclusions are structural decisions from the AST.

Therefore M4 must not do:

```go
if strings.Contains(err.Error(), "Top-level await") {
    // infer Dou semantics
}
```

Instead:

```text
program structure
    ↓
Dou classification
    ↓
Dou diagnostic
```

Top-level await should produce a concise Dou-owned error such as:

```text
module: <path>: top-level await is not supported by Dou
```

Dynamic import and existing M1 exclusions remain similarly explicit.

M4 does not create a general diagnostic framework or clean up unrelated filesystem/runtime error wording.

---

## 11. Complete graph validation remains unchanged

`module.Build` still completes program preparation before `runtime.New` and `runtime.Run` are reached by the CLI.

The CLI remains conceptually:

```text
parse args
  ↓
module.Build
  ↓
runtime.New
  ↓
runtime.Run
```

Therefore a reachable unsupported form still prevents any user module from executing or starting M3 filesystem side effects.

M4 must not move program-form validation into runtime execution.

---

## 12. Runtime remains unchanged

M4 does not alter:

```text
one Goja owner
Post / Ref / Unref
Promise job ownership
unhandled rejection behavior
dou.sleep
dou.fs.readText
dou.fs.writeText
UTF-8 boundary
Run-scoped completion isolation
```

`internal/runtime` should require no production behavior change for M4.

If implementation appears to require a new runtime execution model, M4 design must be reconsidered instead of expanding silently.

---

## 13. File-level design

Expected production changes are small:

```text
internal/frontend/transform.go   modify Supported overrides only
internal/module/validate.go      extend unsupported-form AST validation
types/dou.d.ts                   new canonical declaration
```

Tests extend existing locations, for example:

```text
internal/frontend/transform_test.go
internal/module/unsupported_test.go
cmd/dou/m4_test.go or equivalent direct contract test
```

No production package is added solely for M4.

No change is expected in:

```text
internal/runtime
module.Program shape
module resolution
M2/M3 host APIs
```

---

## 14. Test design

### Program-contract tests

Required cases include:

```text
valid async function await             → executes
module-level await                     → Dou rejection
module-level await in dependency       → whole graph rejected
for-await at module level              → Dou rejection if parser exposes it separately
dynamic import                         → Dou rejection
malformed TypeScript                   → frontend syntax failure
existing M1 exclusions                 → unchanged
valid M0-M3 programs                   → unchanged
```

The top-level-await test must prove the error is Dou-owned and does not contain the internal `es2015` target explanation.

### Frontend regression tests

The frontend test proves that the single transform allows TLA/dynamic-import syntax to survive long enough for Dou validation while ordinary accepted syntax remains lowered for pinned Goja as before.

### Declaration contract tests

M4 does not start TypeScript or an IDE in CI merely to validate editor behavior.

Direct tests should instead verify that the canonical declaration contains the current exact native surface and does not add convenience members or `any` signatures.

Existing runtime tests continue to prove that the corresponding members actually exist.

At the current small API size, explicit tests are simpler than building a declaration-generation framework.

---

## 15. Performance and complexity

M4 is designed to add negligible frontend overhead relative to M3.

Per module:

```text
M3
read → esbuild → parse → analyze → render

M4
read → esbuild → parse → analyze(+small checks) → render
```

There is:

```text
no second esbuild transform
no second parse
no external process
no type-check phase
no IDE process
no new runtime scheduling
```

The extra runtime preparation cost is limited to a few additional conditions during the AST walk already required by M1.

This is preferable both for startup performance and for traceability: one source path, one transform, one AST, one program decision.

---

## 16. How would the creators of Go do it?

### Technically possible but rejected

```text
two esbuild passes
a separate TypeScript source parser
parse esbuild error strings
frontend adapter/interface/factory
stable JavaScript IR
dou init for typings
project manager
tsconfig generation
editor integration tests
declaration schema/generator
```

All can be made to work. None is required by M4.

### Go-aligned design

Use the concrete tools already present:

```text
one esbuild Transform
one existing AST
one existing module builder
one small declaration file
```

Extend the existing validation path only where Dou must own a present program rule.

Keep JavaScript behind the frontend boundary and avoid giving temporary implementation mechanics architectural status.

Do not create an abstraction because a dependency may be replaced someday.

Do not build tooling before the product requires it.

---

## 17. Explicitly out of M4

- second esbuild transform;
- new frontend/compiler path;
- TypeScript-Go integration;
- semantic type checking in `dou run`;
- stable JavaScript IR;
- public ECMAScript target;
- `dou init`;
- `tsconfig.json` generation;
- automatic declaration discovery;
- IDE/editor integration tests;
- LSP or editor extension;
- declaration generator or API registry;
- new host APIs;
- package resolution or external dependencies;
- top-level await support;
- dynamic import support;
- runtime redesign.

---

## 18. Implementation order

```text
1. Add esbuild Supported overrides to the existing single Transform.
2. Extend existing AST validation for top-level await while preserving dynamic-import validation.
3. Add/adjust unsupported-form and complete-graph regression tests.
4. Add types/dou.d.ts with the exact M0-M3 native surface.
5. Add direct declaration/runtime contract tests without IDE integration.
6. Run all M0-M4 tests, race tests, and Pure Go build checks.
```

No production step should be added if it cannot be traced to one of these requirements.

---

## 19. Final technical rule

> **TypeScript is the program. Dou owns its rules. JavaScript is temporary internal plumbing. Goja executes ECMAScript. Dou owns the host.**

The implementation path stays deliberately small:

```text
TS
→ one esbuild Transform
→ one internal JS AST
→ Dou program analysis
→ Goja
```

The product description stays smaller still:

```text
TypeScript
→ Dou
→ Goja
```
