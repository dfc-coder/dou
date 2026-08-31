# Dou — M4 Software Design Document

**Status:** Reviewed and accepted  
**Milestone:** M4  
**Objective:** Own the TypeScript program contract  
**Behavioral contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M4 makes Dou the explicit owner of its TypeScript program contract without adding a second compiler path, a second esbuild pass, editor infrastructure, or new host capabilities.

Conceptually:

```text
TypeScript
    ↓
Dou frontend / program rules
    ↓
Goja
    ↕
Dou host runtime
```

Frontend evolution is explicit:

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

This is one frontend responsibility evolving over time, not multiple selectable frontends.

> **JavaScript is not Dou's programming model, product model, public target, or stable IR. It is only current internal plumbing between the TypeScript frontend and Goja.**

M4 has two product outcomes:

```text
M4
→ Dou owns the TypeScript program contract
→ Dou owns the canonical TypeScript declaration of its native API
```

---

## 2. Existing path

M3 already performs one preparation path per module:

```text
read .ts
  ↓
frontend.Transform
  ↓
internal JavaScript ESM
  ↓
tdewolff JavaScript AST
  ↓
Dou validation + module analysis
  ↓
private Dou wrapper
  ↓
module.Program
  ↓
runtime.Run
  ↓
Goja
```

M4 keeps that shape. It changes who owns program decisions.

---

## 3. Technical decisions

```text
Frontend transforms per module       one
JavaScript AST parses per module     one
External processes                   none
Current esbuild target               ES2015, internal only
Preserved syntax                     async/await, top-level await, dynamic import
Program-form classification          existing AST validation path
New parser                           none
New frontend path                    none
Second esbuild pass                  none
Stable Dou IR                        none
Runtime production changes           none
New host API                         none
Canonical declaration                types/dou.d.ts
Editor integration                   none
Project initialization               none
TypeScript semantic checking         none in dou run
```

---

## 4. One esbuild Transform

`frontend.Transform` remains the only transform.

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

The `Supported` overrides do not widen Dou's language contract. They stop the internal esbuild target from making Dou product decisions before Dou can inspect the program.

Implementation testing proved that preserving only `top-level-await` is insufficient: with the ES2015 target, esbuild otherwise lowers `await` itself to `yield`. Preserving `async-await` keeps the source structure needed by the existing AST classifier.

Therefore:

```text
top-level await        → preserved → Dou rejects
dynamic import         → preserved → Dou rejects
await in async function → preserved → Dou accepts → Goja executes
```

The pinned Goja executes the accepted native async/await path. Regression, race, and smoke tests protect that concrete compatibility. Dou does not advertise an ECMAScript edition because of this.

A separate `for-await` override is not required; the current transform retains enough await-bearing structure for the existing classifier to reject module-level `for await`.

---

## 5. One AST classifier

M4 extends the existing `validateModuleAST` visitor instead of adding a parser or classifier framework.

State is limited to:

```text
functionDepth
dynamicImport
topLevelAwait
```

Behavior:

```text
AST walk
├─ dynamic import                 → unsupported
├─ await, functionDepth = 0       → top-level await → unsupported
├─ await, functionDepth > 0       → allowed
└─ module-level for await         → top-level await → unsupported
```

Function depth is tracked for function declarations, methods, and arrow functions. Depth underflow is an internal invariant failure and panics.

No `ProgramClassifier`, frontend adapter, registry, second AST, or second validity path is introduced.

---

## 6. Complete program preparation

The implementation path remains:

```text
TypeScript source
      ↓
one esbuild Transform
      ↓
one internal JavaScript AST
      ↓
Dou validation + module analysis
      ↓
existing private module wrapper
      ↓
module.Program
      ↓
existing runtime.Run
      ↓
Goja
```

`module.Build` still validates every reachable module before `runtime.New` and `runtime.Run`. An invalid dependency therefore prevents all user-code side effects.

---

## 7. JavaScript stays internal

These are implementation details only:

```text
esbuild output JavaScript
internal JavaScript AST
private wrapper JavaScript
module.Program.Code
ES2015 target
```

They are not:

```text
Dou language level
public emitted format
stable Dou IR
ExecutionBackend contract
FrontendOutput contract
```

When the official TypeScript-Go frontend exposes a suitable stable public embeddable API, Dou may replace the current esbuild/JavaScript-AST mechanics while preserving the same TypeScript program contract.

M4 does not create a `Frontend` interface, factory, registry, selector, or `--frontend` option in anticipation of that future.

---

## 8. Canonical TypeScript declaration

M4 adds `types/dou.d.ts`:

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

The file describes only the runtime surface that exists today.

It does not declare future APIs and does not widen native signatures to `any` for convenience.

No declaration generator or API registry is justified by the current surface.

Automatic IDE discovery is explicitly outside M4. M4 owns the declaration; future tooling/distribution work may decide how editors discover it.

---

## 9. Diagnostics

Malformed TypeScript remains a frontend syntax error with source location when esbuild provides it.

Dou-owned exclusions come from program structure:

```text
program AST
    ↓
Dou classification
    ↓
Dou diagnostic
```

M4 never infers product semantics by matching esbuild error strings.

Current Dou-owned diagnostics include:

```text
module: <path>: top-level await is not supported by Dou
module: <path>: dynamic import() is not supported by Dou
```

---

## 10. Runtime boundary

No M4 production change is required under `internal/runtime`.

Preserved behavior includes:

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

A runtime test only locks the current native public member surface against declaration drift.

---

## 11. Files

Production:

```text
internal/frontend/transform.go   preserve syntax needed for Dou classification
internal/module/validate.go      extend existing structural validation
types/dou.d.ts                   canonical TypeScript declaration
```

Tests:

```text
internal/frontend/transform_test.go
internal/module/unsupported_test.go
internal/runtime/m4_test.go
cmd/dou/m4_test.go
types/dou_test.go
```

No new production package is introduced.

---

## 12. Required tests

```text
valid async function await         → executes
module-level await                 → Dou rejection
module-level for await             → Dou rejection
TLA in reachable dependency        → whole graph rejected before side effects
dynamic import                     → Dou rejection
malformed TypeScript               → frontend syntax failure
existing M1 exclusions             → unchanged
M0-M3 runtime behavior             → unchanged
canonical declaration              → exact current native surface
native runtime members             → exact current surface
```

No TypeScript compiler, language server, or IDE process is started by M4 tests.

---

## 13. Performance

Per module:

```text
M3
read → esbuild → parse → analyze → render

M4
read → esbuild → parse → analyze(+small checks) → render
```

There is one transform, one AST parse, no external process, no second lowering pass, no type-check phase, no IDE process, and no runtime scheduling change.

---

## 14. How would the creators of Go do it?

Technically possible but rejected:

```text
two esbuild passes
separate TypeScript parser
parsing esbuild error strings
frontend interface/adapter/factory
multiple frontend choices
stable JavaScript IR
dou init for typings
tsconfig generation
editor integration tests
declaration schema/generator
```

Dou uses the concrete tools already present:

```text
one esbuild Transform
one existing AST
one existing module builder
one small declaration file
```

Preserve only what Dou must classify. Let Goja execute accepted ECMAScript semantics. Keep JavaScript behind the frontend boundary. Defer TypeScript-Go integration until the real public embeddable API exists.

---

## 15. Explicitly out of M4

- second esbuild transform;
- second frontend/compiler path;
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
- external package resolution;
- top-level await support;
- dynamic import support;
- runtime redesign.

---

## 16. Implementation result

```text
[done] one Transform preserves async-await, top-level-await, and dynamic-import
[done] existing AST visitor classifies top-level await and dynamic import
[done] async function await remains valid and executes on pinned Goja
[done] invalid reachable modules prevent host side effects
[done] types/dou.d.ts defines the exact native TypeScript API
[done] runtime/declaration surfaces are directly regression-tested
[done] no runtime production behavior added
[done] no production package added
[done] no second frontend path or esbuild pass added
```

---

## 17. Final technical rule

> **TypeScript is the program. Dou owns its rules. JavaScript is temporary internal plumbing. Goja executes ECMAScript. Dou owns the host.**

Implementation:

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
