# Dou — M4 Software Design Document

**Status:** Draft for review  
**Milestone:** M4  
**Objective:** Own the TypeScript program contract  
**Behavioral contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M4 makes the TypeScript program boundary explicit without replacing the current frontend, adding a semantic type checker to `dou run`, or creating another execution architecture.

The complete M4 program-preparation path is:

```text
TypeScript source
      ↓
esbuild TypeScript normalization
  - strips TypeScript-only syntax
  - preserves ESM boundaries
  - does not use the Goja execution target to decide Dou program validity
      ↓
existing JavaScript AST parser
      ↓
Dou program-form classification
  - top-level await
  - dynamic import
  - existing M1 module rules
      ↓
complete static graph validation
      ↓
existing Dou module-boundary lowering
      ↓
esbuild JavaScript lowering for pinned Goja
      ↓
module.Program
      ↓
existing runtime.Run
      ↓
Goja
```

The development-time TypeScript environment is separate from runtime execution:

```text
Dou-owned declarations + minimal TypeScript project config
      ↓
standard TypeScript tooling / editor
```

`dou run` never invokes that tooling.

The M4 design therefore closes two sides of the same contract:

```text
program validity        Dou owns it before execution
native API shape        Dou publishes it to TypeScript tooling
```

M4 adds no host capability.

---

## 2. Architectural boundary after M4

The architectural model remains intentionally small:

```text
                 Dou
┌──────────────────────────────────────┐
│ TypeScript source                    │
│       ↓                              │
│ Dou frontend / program rules         │
│       ↓                              │
│     Goja  ↔  Dou host runtime        │
└──────────────────────────────────────┘
```

Responsibilities remain:

```text
Dou frontend / program preparation
  TypeScript syntax normalization through concrete esbuild API
  static program-form classification
  module resolution and linking
  complete graph validation
  module-boundary lowering
  engine-compatible JavaScript lowering

Goja
  ECMAScript execution semantics
  objects, functions, closures, operators
  Promises and Promise jobs
  JavaScript exceptions and built-ins

Dou host runtime
  Run lifecycle
  single Goja owner
  Post / Ref / Unref
  dou.sleep
  dou.fs
  host concurrency and host error boundaries

TypeScript-aware tooling
  development-time type understanding only
  consumes Dou-owned declarations
  does not define `dou run` semantics
```

M4 does not introduce a new architectural component named `ProgramValidator`, `FrontendAdapter`, `ExecutionTarget`, `CompilerBackend`, or similar.

The existing `internal/frontend` and `internal/module` packages already own the required responsibilities.

---

## 3. Existing implementation before M4

The current frontend performs one target-sensitive transform:

```text
TypeScript
  ↓
esbuild Transform
  LoaderTS
  FormatESModule
  Target ES2015
  ↓
JavaScript AST analysis
```

This has one product-boundary defect: a source form such as top-level `await` may be rejected by the ES2015 lowering target before Dou can classify the form as an unsupported Dou program decision.

The current module package already provides most of the M4 structure:

```text
Build(entry)
  ↓
visit complete graph
  ↓
analyze each file
  ↓
parse ESM JavaScript AST
  ↓
validate dynamic import
  ↓
classify imports / exports
  ↓
resolve dependencies
  ↓
validate named links
  ↓
render dependency-first private wrappers
```

The current runtime already exposes exactly:

```text
console.log

dou.sleep

dou.fs.readText
dou.fs.writeText
```

The runtime does not currently publish that shape to TypeScript tooling.

M4 changes those two boundaries only.

---

## 4. Derived technical decisions

```text
TypeScript parser / eraser              existing esbuild Go API
Source normalization format             ESM
Source normalization target             ES2022, internal only
Reason for normalization target         preserve top-level await for Dou classification
Program-form AST                         existing tdewolff JavaScript AST
Top-level-await ownership                internal/module
Dynamic-import ownership                 internal/module
Existing M1 exclusions                  internal/module, unchanged in meaning
Final engine lowering                    existing esbuild Go API
Final engine target                      ES2015, internal only
Final lowering input                     rendered private module wrapper JavaScript
Goja engine                              unchanged, direct concrete ownership
New frontend interface                   none
New frontend adapter                     none
New parser                               none
Second execution path                    none
Semantic type checking in `dou run`      none
Canonical native declaration             one Dou-owned `.d.ts`
Declaration precision                    exact current native surface, no `any` widening
Default TypeScript libs                  ES5 + ES2015.Promise
Default foreign ambient types            none
Project-wide declaration discovery       standard TypeScript project files
M4 project setup command                 `dou init`
Runtime use of tsconfig                   none
Node/npm/tsc runtime dependency           none
Tooling acceptance oracle in CI          one pinned TypeScript compiler, test-only
New Go production dependency              none
```

No alternative architecture remains open in this SDD.

---

## 5. Why preparation is split into normalization and engine lowering

The current single transform answers two different questions at once:

```text
1. Is this valid TypeScript / what JavaScript structure does it represent?
2. What JavaScript syntax must be emitted for the pinned engine?
```

M4 separates those concrete operations because the second question must not decide Dou program validity.

The new sequence is:

```text
TypeScript source
      ↓
normalize TypeScript to analyzable ESM JavaScript
      ↓
Dou classifies the program
      ↓
Dou removes its module boundaries
      ↓
lower accepted JavaScript for Goja
```

This is not two program contracts.

It is one preparation path with two mechanical transformations around one Dou-owned classification step.

The first transform exists so Dou can inspect a TypeScript program after TypeScript-only syntax has been removed, using the JavaScript AST parser already introduced by M1.

The second transform preserves the M0-M3 engine-compatibility strategy after Dou has made its program decision.

M4 therefore does **not** add:

```text
source parser A deciding validity
source parser B deciding validity again
runtime path A
runtime path B
frontend selection
engine selection
```

There remains one path from source to Goja.

---

## 6. TypeScript normalization

`internal/frontend/transform.go` is split into two concrete functions.

Conceptually:

```go
func NormalizeTypeScript(filename string, source []byte) ([]byte, error)
func LowerJavaScript(filename string, source []byte) ([]byte, error)
```

The names may be adjusted for Go clarity during implementation, but the responsibilities must remain exactly separated.

### `NormalizeTypeScript`

Uses esbuild `api.Transform` with:

```text
Loader        LoaderTS
Sourcefile    original TypeScript path
Platform      PlatformNeutral
Format        FormatESModule
Target        ES2022
TreeShaking   false
TsconfigRaw   verbatimModuleSyntax=true
LogLevel      silent
```

Why ES2022 here:

- top-level await is valid ECMAScript module syntax at this level, so esbuild does not reject it because of the current Goja lowering target;
- static `import` / `export` boundaries remain visible to M1 analysis;
- TypeScript-only syntax is erased or transformed before the existing JavaScript parser sees the file;
- this value is an internal normalization constraint, not a Dou language edition.

Changing this internal value later cannot change the accepted Dou program contract without an explicit BDD change.

A malformed TypeScript source still fails here with the source filename and esbuild-provided line/column information.

M4 does not parse the resulting error text to infer Dou semantics.

### `LowerJavaScript`

Runs only after Dou has accepted and rendered the module wrapper.

Uses esbuild with:

```text
Loader        LoaderJS
Sourcefile    original TypeScript path for diagnostics
Platform      PlatformNeutral
Target        ES2015
TreeShaking   false
LogLevel      silent
```

The input is no longer an ESM module. M1 module boundaries have already been replaced by the private Dou wrapper.

ES2015 remains the current engine-lowering target because it is the already-proven M0-M3 path. M4 does not modernize it merely because a newer target is technically possible.

The M4 compatibility corpus determines whether an accepted source construct survives this path correctly on the pinned Goja version.

---

## 7. Program-form classification

`internal/module/validate.go` remains the single location for AST-level program-form checks that are not ordinary import/export analysis.

The existing dynamic-import visitor is extended rather than replaced by a validation framework.

Conceptually it records:

```text
dynamic import present
module-level await present
```

### Dynamic import

The existing AST classification remains structurally derived:

```text
CallExpr
  callee = import token
      ↓
Dou unsupported dynamic import
```

No frontend diagnostic string is inspected.

### Top-level await

The validator walks the normalized JavaScript AST and distinguishes module-level await from await owned by a function body.

Conceptually:

```text
enter function-like body  → functionDepth++
exit function-like body   → functionDepth--

await with functionDepth == 0
    → top-level await

await with functionDepth > 0
    → ordinary async-function semantics; allowed
```

The implementation must also classify other module-level await forms represented by the parser, including top-level `for await ... of`, rather than detecting only one textual spelling.

The exact tdewolff node types are an implementation detail verified by focused tests.

There is no source regex and no scan for the word `await`.

That would incorrectly classify comments, strings, identifiers, and nested async code.

---

## 8. Program-contract diagnostics

M4 changes only diagnostics that directly express the Dou program contract.

Milestone names are removed from product errors.

For example, current messages such as:

```text
default imports are not supported in M1
M1 imports must be relative
```

become stable product statements conceptually shaped as:

```text
dou: <path>: default imports are not supported
dou: <path>: top-level await is not supported
dou: <path>: dynamic import is not supported
dou: <path>: module specifier "x" must be relative
dou: <path>: module specifier "./x" must include an explicit .ts extension
```

The implementation may keep existing module-cycle and link-error wording where those errors are not leaking an implementation milestone or frontend target.

M4 does not introduce:

```text
Diagnostic struct hierarchy
error codes
error registry
formatter interface
source-map subsystem
```

A small package-local helper is justified if several existing unsupported-form errors need the same `dou: <path>:` shape.

Syntax errors detected by esbuild remain frontend syntax failures. Dou preserves useful file and location information but does not relabel malformed TypeScript as a Dou-specific unsupported form.

---

## 9. Complete graph validation remains one phase

The `Build` ordering remains:

```text
read / normalize / parse / classify each reachable module
      ↓
resolve and visit all dependencies
      ↓
validate named links
      ↓
render wrappers
      ↓
engine-lower wrappers
      ↓
return module.Program
```

No runtime begins until `module.Build` returns successfully.

Therefore:

```text
unsupported form in any reachable module
      ↓
Build returns error
      ↓
runtime.New / runtime.Run are never reached
      ↓
no dou.fs side effect starts
```

This preserves the M1 safety property that became materially important once M3 introduced filesystem side effects.

The final JavaScript-lowering pass also occurs before runtime creation.

A final lowering failure therefore still produces zero user-code execution.

---

## 10. Module rendering after M4

`renderModule` keeps the M1 private wrapper model:

```text
(function(__dou_imports) {
  "use strict";

  const imported = __dou_imports[slot]["name"];

  // module body

  return {
    "exported": local
  };
})
```

The only M4 change is that the rendered wrapper is passed through `frontend.LowerJavaScript` before becoming `Module.Code`.

Conceptually:

```go
wrapper := renderAST(...)
code, err := frontend.LowerJavaScript(node.path, wrapper)
if err != nil {
    return Module{}, err
}
return Module{Code: code, ...}, nil
```

The runtime still receives exactly one private wrapper per module.

`module.Program` does not become a public or stable IR.

---

## 11. Canonical TypeScript native declaration

M4 adds one canonical ambient declaration file owned by Dou.

Repository location:

```text
cmd/dou/types/dou.d.ts
```

It is intentionally small and contains no generated schema or separate API model.

Canonical shape:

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

The declarations use `var`, not `const`, because the current Goja global properties are not documented as immutable Dou bindings.

The filesystem object is not marked `readonly` for the same reason.

M4 must not use:

```ts
declare var dou: any
```

and must not add convenience members not present at runtime.

The declaration intentionally does not provide:

```text
console.error
console.warn
fetch
process
require
module
window
document
dou.http
dou.env
dou.fs.readFile
dou.fs.writeFile
```

Future milestones add declarations only when the corresponding runtime contract is accepted and implemented.

---

## 12. Default TypeScript project environment

M4 supplies a minimal standard TypeScript project configuration for a native Dou project.

Canonical template location:

```text
cmd/dou/types/tsconfig.json
```

Conceptually:

```json
{
  "compilerOptions": {
    "target": "ESNext",
    "module": "ESNext",
    "noEmit": true,
    "allowImportingTsExtensions": true,
    "lib": ["ES5", "ES2015.Promise"],
    "types": []
  },
  "include": ["**/*.ts", "dou.d.ts"]
}
```

### Why `target` and `module` are ESNext in the editor configuration

These values prevent standard TypeScript tooling from creating unrelated downlevel syntax restrictions while M4 is trying to describe the Dou environment.

They do **not** configure `dou run`.

`dou run` never reads this `tsconfig.json` in M4.

The internal esbuild normalization and engine-lowering targets remain separate implementation details.

### Why the standard library is narrow

The default project does not use the DOM library and does not automatically load installed `@types/*` packages.

The minimum standard declarations required by the accepted M0-M3 contract are supplied by:

```text
ES5
ES2015.Promise
```

This covers the current required language built-ins such as:

```text
Array
JSON
Math
String
Number
Boolean
Error
TypeError
RangeError
Promise
```

without advertising browser host APIs or a broader ECMAScript library surface that M4 has not explicitly tested.

`types: []` prevents an unrelated local `@types/node` installation from silently turning Node globals into the default Dou environment.

Users may deliberately extend their tooling environment later; such additions are not native Dou.

---

## 13. Project-wide discovery: `dou init`

A standard TypeScript editor cannot discover declarations hidden inside a Go binary without either project files, an editor extension, or package-manager integration.

M4 chooses the smallest standard mechanism: materialize the canonical Dou tooling files into a project.

The CLI gains:

```text
dou init
```

This is a tooling setup command, not a runtime host capability and not a dependency/package-management system.

It creates in the current working directory:

```text
dou.d.ts
 tsconfig.json
```

from the canonical assets embedded in the Dou binary.

The binary embeds the two files directly with `go:embed` from `cmd/dou/types/`.

No new Go package is required solely to hold the assets.

### Creation rules

`dou init` takes no arguments.

Before writing, it checks both destination paths.

```text
neither exists
    → create both

one or both already exist
    → return an error
    → overwrite nothing
```

M4 deliberately does not merge or rewrite an existing `tsconfig.json`.

JSON-with-comments merging, compiler-option reconciliation, and editor-project migration would add complexity unrelated to the current contract.

For an existing TypeScript project, the documentation gives the same minimal compiler options and tells the developer to add the canonical Dou declaration file at project scope deliberately.

### Runtime independence

`dou run <file.ts>` does not require `dou init`.

The generated files exist only for standard TypeScript-aware development tooling.

Deleting them may remove editor knowledge but does not alter runtime semantics.

This preserves one Dou runtime program contract rather than making `tsconfig.json` a second runtime configuration language.

---

## 14. CLI design

The current CLI is intentionally hand-written and small. M4 does not add Cobra or another command framework merely because a second command exists.

The parser remains direct.

Conceptually:

```text
dou run <file.ts>
  → existing execution path

dou init
  → initialize tooling files

anything else
  → usage error
```

The usage string expands accordingly.

A small command enum or direct switch is acceptable; a command registry is not.

`dou init` uses ordinary `os.Stat` / `os.WriteFile` operations.

No project manager abstraction is introduced.

---

## 15. Runtime / declaration drift tests

M4 does not add a production API registry to make runtime declarations generatable.

Four public members do not justify that architecture.

Instead, tests hold the boundary from both sides.

### Runtime surface test

A Go runtime test asserts the current native object shape explicitly:

```text
console
  log

dou
  sleep
  fs

dou.fs
  readText
  writeText
```

The test also checks representative absent members such as:

```text
console.error
dou.http
dou.env
dou.fs.readFile
dou.fs.writeFile
```

This means adding a public runtime member requires an intentional contract-test update.

### Declaration contract test

A tooling fixture uses the canonical `dou.d.ts` and asserts:

```text
valid calls type-check
wrong argument types fail
nonexistent native members fail
foreign host globals fail by default
```

Negative cases use standard TypeScript `@ts-expect-error` assertions so the tooling test fails if a supposedly absent member becomes declared accidentally.

No production metadata registry is created merely to remove a few duplicated names from tests.

---

## 16. Standard TypeScript tooling acceptance test

The BDD requires a standard TypeScript-aware editor to understand the Dou environment.

M4 uses the TypeScript compiler as the deterministic CI oracle for the same project/declaration resolution rules consumed by TypeScript language services.

The test-only harness lives under:

```text
testdata/m4/tooling/
```

and contains:

```text
package.json
package-lock.json
valid.ts
contract.ts
```

The package pins exactly one TypeScript compiler version for reproducibility.

The tooling job performs conceptually:

```text
build dou
      ↓
create temporary empty project
      ↓
dou init
      ↓
copy tooling fixtures into project
      ↓
run pinned tsc --noEmit against generated tsconfig
```

`contract.ts` contains expected errors for:

```text
dou.sleep("1")
dou.fs.readText(1)
dou.fs.writeText("x", 1)
dou.http
dou.env
dou.fs.readFile
console.error
window
document
process
require
module
fetch
```

and valid uses for every current native API.

This Node/TypeScript installation is test-only.

It is never imported by Go code, never invoked by `dou run`, and never required in the runtime smoke test.

The existing self-contained smoke continues to run with Node/npm/tsc and an external esbuild executable unavailable from `PATH`.

---

## 17. `dou run` remains erase-and-execute, not full type checking

M4 does not call the TypeScript compiler from the run path.

A source such as:

```ts
const value: number = "text"
console.log(value)
```

is syntactically valid TypeScript and does not violate a Dou program-form rule.

M4 continues to erase the annotation and execute the JavaScript behavior.

A focused regression test proves that `dou run` has not silently become a semantic type-check command.

Development-time tooling may report the type error. Runtime execution and editor checking remain deliberately separate responsibilities in M4.

A future `dou check` requires its own milestone.

---

## 18. Frontend-to-Goja compatibility corpus

M4 adds end-to-end behavior tests rather than declaring an ECMAScript edition.

The required corpus from the BDD covers at least:

```text
TypeScript type annotations and interfaces
async function + await inside that function
optional chaining
nullish coalescing
classes
destructuring
object spread
array spread
template literals
```

Each test follows the actual product path:

```text
.ts source
  ↓
module.Build
  ↓
normalization
  ↓
Dou classification / graph handling
  ↓
wrapper rendering
  ↓
engine lowering
  ↓
runtime.Run
  ↓
pinned Goja
```

Success is measured by observable program output or value behavior, not by snapshots of esbuild-emitted JavaScript.

The corpus is therefore stable across internal formatting or lowering changes.

If a future Goja or esbuild upgrade changes behavior, these tests identify the product-contract regression before that dependency upgrade is accepted.

---

## 19. File-level design

Production changes remain narrow:

```text
internal/frontend/transform.go        modify
internal/module/build.go              modify
internal/module/validate.go           modify
cmd/dou/main.go                       modify
cmd/dou/init.go                       new
cmd/dou/types/dou.d.ts                new
cmd/dou/types/tsconfig.json           new
```

Runtime host behavior should remain unchanged.

Tests add or extend:

```text
internal/frontend/m4_test.go          new or extend existing frontend tests
internal/module/m4_test.go            new
internal/runtime/m4_surface_test.go   new
cmd/dou/m4_test.go                    new
testdata/m4/tooling/*                 new
.github/workflows/ci.yml              modify
```

Documentation updates during implementation include README M4 usage and the canonical `dou init` tooling setup.

There is no new production directory such as:

```text
internal/compiler
internal/validator
internal/language
internal/diagnostics
internal/tooling
internal/editor
internal/engine
internal/frontend/adapter
```

M4 uses the packages that already own the work.

---

## 20. Error and invariant rules

Existing Dou error law remains:

```text
expected Go failure       → error
host failure inside JS    → JavaScript exception
broken internal invariant → panic
```

M4 program preparation adds no panic-based user validation.

Expected cases return errors:

```text
malformed TypeScript
unsupported Dou program form
module resolution failure
module link failure
engine lowering failure
dou init destination already exists
dou init filesystem write failure
```

Broken internal invariants remain panic candidates only where an impossible internal state is proven, as in previous milestones.

No global recover is added.

---

## 21. Concurrency

M4 adds no concurrency.

Program normalization, AST classification, graph traversal, module rendering, and final lowering remain sequential.

TypeScript project-file initialization is synchronous CLI filesystem work.

M2/M3 host concurrency remains unchanged.

There is no parallel frontend worker pool, parser pool, or tooling daemon.

A performance need would have to be measured before changing this design.

---

## 22. Alternatives considered and rejected

### Parse esbuild error strings

Technically possible:

```text
ES2015 transform fails
  ↓
inspect message text for "Top-level await"
  ↓
convert to Dou diagnostic
```

Rejected because frontend wording would become part of the Dou product contract.

The classification must come from program structure.

### Add a TypeScript parser

Technically possible.

Rejected because M4 already has:

```text
esbuild for TypeScript syntax
existing JavaScript AST parser for program structure
```

A second parser would duplicate current capabilities solely for one boundary problem.

### Use TypeScript-Go now

Technically possible only by consuming unstable/internal/forked surfaces.

Rejected by the Thesis. M4 does not fork or copy TypeScript-Go internals merely to anticipate the future frontend.

### Raise the existing execution target to ES2022

Technically possible.

Rejected because it combines two independent decisions:

```text
make top-level await visible for classification
change what syntax pinned Goja receives
```

M4 needs the first and has no measured reason for the second.

### Add a frontend interface / adapter / registry

Technically possible.

Rejected because there is still exactly one frontend implementation.

Replaceability alone is not a reason for abstraction.

### Generate declarations from a production API registry

Technically possible.

Rejected because the current native surface is four public members and one small object hierarchy. A registry would add a second representation and production architecture solely to avoid a tiny test-maintained contract.

### Declare `dou: any`

Technically solves the editor's unknown-global error.

Rejected because it discards the TypeScript-first contract and cannot detect API drift or invalid native calls.

### Depend on `@types/node` or DOM typings

Technically supplies many globals including `console`.

Rejected because it advertises host capabilities Dou does not provide.

### Build a Dou LSP or VS Code extension

Technically provides automatic editor integration.

Rejected because standard TypeScript project files already solve the M4 requirement without another long-lived service or editor-specific product.

### Make `tsconfig.json` a runtime configuration file

Technically possible.

Rejected because M4 does not need TypeScript compiler options to define execution. Doing so would create a second program contract and tie runtime semantics to development tooling.

---

## 23. How would the creators of Go do it?

### Documented Go principles applied

- Prefer a direct concrete implementation until another implementation creates a real abstraction need.
- Reject statically knowable invalid program structure before execution.
- Keep language/tool behavior explicit instead of inferring it from incidental implementation failures.
- Use small standard tooling contracts and ordinary files rather than requiring an IDE-specific subsystem.
- Preserve compatibility through behavior tests rather than by exposing internal compiler machinery as product API.
- Keep dependencies and ownership visible.

### Dou design inference

The Go-aligned M4 design is therefore:

```text
one concrete esbuild dependency
one existing AST representation
one Dou classification pass
one existing module graph
one concrete Goja engine
one canonical .d.ts
one minimal TypeScript project setup
one runtime execution path
```

It is **not**:

```text
Frontend interface
Compiler backend registry
Engine registry
Diagnostic framework
Language service
Type-definition generator
Node compatibility layer
second program model
```

The technically possible design is broader. The Go-aligned design solves only the present contract.

### Specific fidelity rule

> **Do not abstract esbuild because it may be replaced later. Make the current boundary correct, then replace it directly when a real stable frontend exists.**

This follows the Design Law more closely than introducing adapter layers in anticipation of TypeScript-Go.

### Deviations

None.

---

## 24. Implementation order

Implementation should proceed in this order so each change proves one boundary before the next depends on it:

```text
1. split frontend normalization from final engine lowering
2. move final lowering after module-wrapper rendering
3. classify top-level await structurally
4. normalize existing program-form diagnostics and remove milestone leakage
5. add compatibility corpus and M0-M3 regressions
6. add canonical dou.d.ts and minimal tsconfig template
7. add direct dou init command
8. add runtime/declaration surface tests
9. add pinned TypeScript tooling CI fixture
10. preserve self-contained runtime smoke with no external JS toolchain
```

No host-runtime implementation changes should be necessary for M4.

If implementation discovers that M2 or M3 runtime behavior must change, that is a design-review stop rather than permission to expand M4 implicitly.

---

## 25. Verification matrix

| Requirement | Technical verification |
|---|---|
| Existing M0-M3 programs | full existing Go + CLI suite |
| TLA is Dou-owned | module test with top-level await; no esbuild target wording |
| Nested async await remains valid | compatibility test |
| `for await` at module level | unsupported-form test |
| Dynamic import is Dou-owned | existing + M4 module test |
| M1 exclusions preserved | existing unsupported matrix with product wording |
| No frontend wording dependency | classifier unit test over normalized AST; no message matching code |
| Complete graph before execution | invalid dependency + filesystem side-effect fixture |
| One execution path | code review + end-to-end build path tests |
| `dou` known project-wide | generated project + pinned TypeScript compiler |
| `console.log` known | tooling fixture |
| Foreign globals absent | `@ts-expect-error` tooling fixture |
| Nonexistent Dou APIs absent | `@ts-expect-error` tooling fixture |
| Native signatures precise | wrong-argument tooling fixture |
| Runtime surface exact | Goja runtime surface test |
| `dou run` not semantic checker | CLI test with a type-only semantic error |
| Frontend→Goja compatibility | end-to-end construct corpus |
| Runtime self-contained | existing PATH-isolated smoke |
| `dou init` is non-destructive | CLI tests for existing destination files |
| No new runtime host capability | runtime surface test |
| No new Go dependency | `go.mod` / `go.sum` review |
```

---

## 26. Definition of Done

M4 implementation is complete only when:

```text
[ ] BDD remains satisfied without scope expansion
[ ] TypeScript normalization no longer uses the Goja lowering target to decide TLA validity
[ ] top-level await is structurally classified before final engine lowering
[ ] dynamic import and M1 program exclusions remain structurally Dou-owned
[ ] program-form classification contains no frontend error-message matching
[ ] existing milestone labels are removed from public program-contract diagnostics
[ ] complete graph validation still precedes runtime creation
[ ] accepted module wrappers are lowered for the pinned Goja only after Dou validation
[ ] all accepted compatibility-corpus constructs run correctly on pinned Goja
[ ] canonical `dou.d.ts` exactly describes current native runtime members
[ ] default Dou TypeScript project config excludes DOM and automatic Node ambient types
[ ] standard TypeScript tooling recognizes `dou` and `console.log` project-wide
[ ] wrong native argument types are rejected by TypeScript tooling
[ ] nonexistent Dou members and foreign host globals are not advertised by default
[ ] `dou run` still performs no full semantic TypeScript checking
[ ] `dou init` materializes only the canonical tooling environment and never changes runtime semantics
[ ] `dou init` does not overwrite existing project files
[ ] runtime/declaration drift tests exist
[ ] TypeScript compiler usage is isolated to development-time acceptance testing
[ ] runtime smoke still succeeds without Node/npm/tsc/external esbuild available
[ ] M0-M3 tests remain green
[ ] race detector remains green
[ ] Pure Go build remains green
[ ] no frontend/engine/provider/factory/registry abstraction is added
[ ] no new host capability is added
```

---

## 27. Final M4 technical rule

The implementation should make this pipeline literally true:

```text
TypeScript
    ↓
normalize syntax without deciding Dou validity from engine target
    ↓
Dou classifies and validates the complete program
    ↓
Dou lowers its module boundaries
    ↓
lower accepted JavaScript for pinned Goja
    ↓
Goja executes
```

And this tooling contract literally true:

```text
Dou runtime surface
      ↕
Dou-owned TypeScript declarations
      ↓
standard TypeScript tooling
```

The compact rule remains:

> **Dou owns the program. Goja executes ECMAScript. Dou owns the host.**
