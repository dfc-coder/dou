# Dou — M4 Software Design Document

**Status:** Reviewed and accepted  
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

The current and intended frontend evolution is:

```text
TypeScript
    ↓
Dou frontend
  ├─ today: esbuild + internal JavaScript AST
  └─ future: official TypeScript-Go
             when a suitable stable public embeddable API exists
    ↓
Goja
    ↕
Dou host runtime
```

This is one frontend responsibility evolving over time. It is not a runtime-selectable frontend architecture.

The following rule is architectural, not incidental:

> **JavaScript is not Dou's programming model, product model, public target, or stable IR. JavaScript is only the current internal representation used to connect the TypeScript frontend to Goja.**

M4 has only two product outcomes:

```text
M4
→ Dou owns the TypeScript program contract
→ Dou owns one canonical TypeScript declaration for its native runtime API
```

---

## 2. Existing implementation before M4

For each module, M3 performs:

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

The important facts are:

- `frontend.Transform` uses the esbuild Go API in-process;
- `api.ES2015` is an internal compatibility target;
- TypeScript-only syntax is erased before the internal JavaScript AST is analyzed;
- M1 already uses that AST to classify module forms and dynamic import;
- `module.Program` carries wrapper JavaScript required by the current Goja path;
- none of those JavaScript representations are public Dou contracts.

M4 changes ownership of program decisions, not the execution architecture.

---

## 3. Derived technical decisions

```text
Frontend transforms per module       one
JavaScript AST parses per module     one
External processes                   none
Current esbuild target               ES2015, internal only
Preserved syntax                     async/await, top-level await, dynamic import
Program-form classifier              existing AST validation path
New parser                           none
New frontend path                    none
Second esbuild pass                  none
Stable Dou IR                        none
Runtime production changes           none
New host API                         none
Canonical declaration                types/dou.d.ts
Declaration generation framework     none
Editor integration                   none
Project initialization               none
TypeScript semantic checking         none in dou run
```

Startup remains structurally the M3 path: one file read, one esbuild transform, one AST parse, one program-analysis path.

---

## 4. One frontend transform

M4 keeps the current concrete `frontend.Transform` as the only frontend transform.

The implemented configuration is:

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
        "async-await":     true,
        "top-level-await": true,
        "dynamic-import":  true,
    },
})
```

These `Supported` overrides prevent the internal target from making Dou product decisions.

The implementation review proved that preserving only `top-level-await` is insufficient: with an ES2015 target, esbuild otherwise lowers `await` itself to `yield` before Dou can classify the program. Preserving `async-await` keeps the relevant structure intact for the existing AST analysis.

The resulting rule is:

```text
TypeScript source
      ↓
one esbuild Transform
  - erase TypeScript-only syntax
  - lower unrelated syntax as required by the internal target
  - preserve async/await structure
  - preserve dynamic import
      ↓
Dou classification
```

The overrides do **not** make top-level await or dynamic import supported Dou features.

```text
top-level await  → preserved → Dou rejects
dynamic import   → preserved → Dou rejects
await in async function → preserved → Dou accepts → Goja executes
```

The pinned Goja version executes the accepted native async/await path. M4 regression, race, and smoke tests protect that concrete compatibility. Dou does not advertise an ECMAScript edition as a consequence.

No separate `for-await` feature override is required. The current single-transform output retains enough await-bearing structure for Dou to reject module-level `for await`, and the M4 regression test fixes that behavior.

---

## 5. One AST and one program-analysis path

M4 reuses the JavaScript AST already created by M1 after TypeScript-only syntax has been erased.

The flow remains:

```text
frontend.Transform
      ↓
js.Parse
      ↓
validateModuleAST
      ↓
existing import/export analysis
```

`validateModuleAST` extends the existing visitor with only the state required by the current contract:

```text
functionDepth
dynamicImport
topLevelAwait
```

Conceptually:

```text
AST walk
├─ dynamic import encountered → unsupported
├─ await encountered
│     ├─ functionDepth > 0 → allowed
│     └─ functionDepth = 0 → top-level await → unsupported
└─ module-level for await → top-level await → unsupported
```

Function depth is entered and exited for function declarations, methods, and arrow functions. An underflow is an internal invariant failure and panics.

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

The implementation path is:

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

The architecture remains the shorter statement:

```text
TypeScript
    ↓
Dou frontend / program rules
    ↓
Goja
```

The long diagram describes current mechanics only. The short diagram describes Dou.

---

## 7. JavaScript remains internal

The following remain internal only:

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
public JavaScript compatibility promise
```

`module.Program` remains a useful implementation value but is not stabilized or exposed as a Dou IR.

When the official TypeScript-Go frontend provides a suitable stable public embeddable API, Dou may replace the current esbuild/JavaScript-AST mechanics. That replacement must preserve the Dou TypeScript program contract and must not introduce frontend selection as a product feature.

No interface, factory, provider, registry, or `--frontend` option is introduced now to anticipate that future change.

---

## 8. Canonical TypeScript declaration

M4 adds:

```text
types/dou.d.ts
```

The declaration is intentionally small and source-controlled:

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

`var` reflects the current mutable global bindings installed by the runtime.

The declaration does not invent future APIs and does not widen the native surface to `any` for convenience.

No schema, API registry, or declaration generator is justified by the current four native members.

---

## 9. Editor/tooling discovery is not M4

M4 owns the canonical declaration artifact, not how every editor discovers it.

M4 therefore adds none of:

```text
dou init
tsconfig generation
npm package solely for typings
TypeScript language-service integration
VS Code extension
Dou LSP
editor integration CI
```

The distinction is deliberate:

```text
canonical Dou TypeScript API definition → M4
automatic editor/project discovery      → future tooling/distribution
```

No runtime or CI process is spent simulating an IDE.

---

## 10. Diagnostics

Malformed TypeScript remains a frontend syntax failure with source location when provided by esbuild.

Dou-owned exclusions are structural AST decisions.

M4 explicitly avoids:

```go
if strings.Contains(err.Error(), "Top-level await") {
    // infer program semantics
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

Current Dou-owned errors include:

```text
module: <path>: top-level await is not supported by Dou
module: <path>: dynamic import() is not supported by Dou
```

M4 does not introduce a general diagnostic framework or clean unrelated host-error wording.

---

## 11. Complete graph validation remains before execution

The CLI still follows:

```text
parse args
  ↓
module.Build
  ↓
runtime.New
  ↓
runtime.Run
```

Every reachable module is prepared and validated before runtime execution starts. A Dou-invalid dependency therefore prevents earlier reachable filesystem code from executing.

Program-form validation does not move into `runtime.Run`.

---

## 12. Runtime behavior remains unchanged

M4 does not change production code under `internal/runtime`.

The existing contracts remain:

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

The only M4 runtime addition is a direct test that locks the current native public surface against the canonical declaration.

---

## 13. File-level implementation

Production changes:

```text
internal/frontend/transform.go   preserve the syntax Dou must classify
a internal/module/validate.go    extend existing structural validation
types/dou.d.ts                   canonical TypeScript declaration
```

`internal/module/validate.go` remains in the existing module package; no new production package is introduced.

Tests:

```text
internal/frontend/transform_test.go
internal/module/unsupported_test.go
internal/runtime/m4_test.go
cmd/dou/m4_test.go
types/dou_test.go
```

There is no production change to:

```text
internal/runtime
module.Program shape
module resolution
M2/M3 host APIs
```

---

## 14. Test design

Program-contract coverage includes:

```text
valid async function await             → accepted and executes
module-level await                     → Dou rejection
module-level for await                 → Dou rejection
module-level await in dependency       → whole graph rejected before side effects
dynamic import                         → Dou rejection
malformed TypeScript                   → frontend syntax failure
existing M1 exclusions                 → unchanged
valid M0-M3 programs                   → unchanged
```

Frontend coverage proves that the single transform preserves TLA and dynamic import for Dou classification, and preserves native async/await required to distinguish valid function-local await from invalid module-level await.

Declaration tests compare the source-controlled declaration against the exact expected M0-M3 native surface and reject convenience or future members.

Runtime tests independently lock:

```text
console      → log
dou          → fs, sleep
dou.fs       → readText, writeText
```

No TypeScript compiler or IDE process is started by M4 tests.

---

## 15. Performance and complexity

Per module:

```text
M3
read → esbuild → parse → analyze → render

M4
read → esbuild → parse → analyze(+small checks) → render
```

There is:

```text
one esbuild Transform
one AST parse
no external process
no second lowering pass
no semantic type-check phase
no IDE process
no runtime scheduling change
```

M4 therefore adds only small structural checks to the existing preparation path. The dominant frontend work remains the same single transform and parse already present in M3.

---

## 16. How would the creators of Go do it?

### Technically possible but rejected

```text
two esbuild passes
separate TypeScript source parser
parse esbuild error strings
frontend adapter/interface/factory
multiple frontend choices
stable JavaScript IR
dou init for typings
project manager
tsconfig generation
editor integration tests
declaration schema/generator
```

None is required by the present problem.

### Go-aligned design

Use the concrete tools and path already present:

```text
one esbuild Transform
one existing AST
one existing module builder
one small declaration file
```

Preserve only the syntax required for Dou to make its own current program decisions. Let the pinned Goja execute accepted ECMAScript async semantics. Keep JavaScript behind the frontend boundary.

Future replacement by TypeScript-Go is handled when the real embeddable API exists, not by paying for an abstraction today.

---

## 17. Explicitly out of M4

- second esbuild transform;
- new frontend/compiler path;
- TypeScript-Go integration now;
- frontend selection or registry;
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

## 18. Implementation result

Implemented on `feat/m4-program-contract`:

```text
[done] one Transform preserves async-await, top-level-await, and dynamic-import for Dou decisions
[done] existing AST visitor classifies top-level await and dynamic import
[done] async function await remains valid
[done] complete graph rejection prevents host side effects
[done] types/dou.d.ts defines the exact native TypeScript API
[done] runtime/declaration surfaces are directly regression-tested
[done] no new runtime production behavior
[done] no new production package
[done] no second frontend path or esbuild pass
```

---

## 19. Final technical rule

> **TypeScript is the program. Dou owns its rules. JavaScript is temporary internal plumbing. Goja executes ECMAScript. Dou owns the host.**

Current implementation:

```text
TS
→ one esbuild Transform
→ one internal JS AST
→ Dou program analysis
→ Goja
```

Product architecture:

```text
TypeScript
→ Dou
→ Goja
```
