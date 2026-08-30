# Dou — M1 Software Design Document

**Status:** Proposed for review  
**Milestone:** M1  
**Capability:** Program composition through native modules  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md)  
**Derived from:** [`../../THESIS.md`](../../THESIS.md)  
**Behavior contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Principle:** One runtime. One way.

## 1. Purpose

M1 must implement the accepted behavior:

> Dou can execute a TypeScript program composed of more than one module.

The implementation must preserve the M0 runtime core:

```text
one Goja runtime
one logical owner
one execution path
JavaScript kept in memory
no Node/npm/tsc/esbuild executable dependency
```

M1 adds one new architectural responsibility: build a complete static module program before execution.

It does not add a package manager, Node resolution, CommonJS, bundling, live bindings, cycle semantics, or a second runtime.

---

## 2. Accepted behavioral constraints

The SDD treats these BDD decisions as fixed:

```text
module specifier        explicit relative path such as ./foo.ts
extension               explicit .ts
exports                 named runtime exports only
mutable exports         export let / export var rejected
graph validation        complete before execution
cycles                   rejected
initialization          dependencies before importer
initialization count    once per run
entry command           dou run <file.ts>
```

The SDD may choose implementation details, but it may not weaken these constraints.

---

## 3. Current M0 baseline

M0 currently follows:

```text
cmd/dou
  ↓
os.ReadFile
  ↓
frontend.Transform
  ↓
JavaScript []byte
  ↓
runtime.New
  ↓
runtime.Run
  ↓
owner loop
  ↓
Goja
```

Relevant current boundaries:

```text
internal/frontend   owns esbuild
internal/runtime    owns Goja and the owner loop
cmd/dou             owns process orchestration and stderr
```

M1 should preserve those boundaries instead of placing module logic inside the CLI or event loop.

---

## 4. Proposed M1 architecture

```text
main.ts
  │
  ▼
cmd/dou
  │
  ▼
module.Build(entry)
  │
  ├── read TypeScript files
  ├── frontend.Transform each file
  ├── parse ESM JavaScript AST
  ├── validate native M1 syntax
  ├── resolve explicit relative .ts imports
  ├── build dependency DAG
  ├── reject cycles
  ├── validate named links
  ├── lower module syntax to Dou wrappers
  └── produce Program
  │
  ▼
runtime.Run(program)
  │
  ├── compile every wrapper with Goja
  ├── execute modules in dependency order
  ├── store one export object per module
  └── execute entry module last
  │
  ▼
existing owner loop
  │
  ▼
Goja
```

There is one build path and one execution path.

---

## 5. Repository structure

M1 adds one package because one new responsibility now exists:

```text
dou/
├── cmd/
│   └── dou/
│       ├── main.go
│       └── main_test.go
│
├── internal/
│   ├── frontend/
│   │   ├── transform.go
│   │   └── transform_test.go
│   │
│   ├── module/
│   │   ├── program.go
│   │   ├── build.go
│   │   └── build_test.go
│   │
│   └── runtime/
│       ├── runtime.go
│       ├── loop.go
│       ├── runtime_test.go
│       └── loop_test.go
│
└── docs/
    └── milestones/
        └── M1/
            ├── BDD.md
            └── SDD.md
```

No `resolver`, `linker`, `loader`, `compiler`, `scheduler`, or `registry` package is introduced in M1.

If `build.go` later becomes objectively difficult to read, file extraction may occur without creating new architectural layers.

---

## 6. Package responsibility

### `internal/frontend`

Owns only:

```text
TypeScript source
    ↓
esbuild Transform
    ↓
ESM JavaScript in memory
```

It does not resolve files or build the module graph.

### `internal/module`

Owns:

```text
filesystem module discovery
native module syntax validation
relative path resolution
graph construction
cycle detection
named import/export validation
module wrapper generation
execution order
```

It does not touch Goja.

### `internal/runtime`

Owns:

```text
Goja compilation
Goja execution
module export objects
single-owner execution
console.log
Post / Ref / Unref
```

It does not resolve module paths or inspect TypeScript imports.

### `cmd/dou`

Owns orchestration only.

---

## 7. Program data model

The module package returns a Goja-independent execution plan.

Proposed minimal model:

```go
package module

type Program struct {
    Modules []Module
}

type Module struct {
    Path         string
    Code         []byte
    Dependencies []int
}
```

Meaning:

```text
Program.Modules       dependency-first execution order
Module.Path           normalized resolved file path
Module.Code           JavaScript wrapper function in memory
Module.Dependencies   indexes of import targets in Program.Modules
```

Every dependency index must point to an earlier module.

That is a program invariant established by `Build`.

No graph interfaces or runtime callbacks are stored in `Program`.

---

## 8. Single build entry point

The module package exposes one operation:

```go
func Build(entry string) (Program, error)
```

Conceptual CLI flow becomes:

```go
filename, err := parseArgs(args)
if err != nil {
    // stderr + status 1
}

program, err := module.Build(filename)
if err != nil {
    // stderr + status 1
}

rt, err := runtime.New(stdout)
if err != nil {
    // stderr + status 1
}

if err := rt.Run(program); err != nil {
    // stderr + status 1
}
```

The CLI no longer reads and transforms the entry file itself.

That logic belongs to program construction once M1 exists.

---

## 9. Frontend output for M1

`frontend.Transform` remains the only TypeScript lowering function.

M1 changes its output contract from "plain executable script" to "ESM JavaScript suitable for module analysis".

Conceptually:

```go
api.Transform(string(source), api.TransformOptions{
    Loader:      api.LoaderTS,
    Sourcefile:  filename,
    Target:      api.ES2015,
    Platform:    api.PlatformNeutral,
    Format:      api.FormatESModule,
    TreeShaking: api.TreeShakingFalse,
    TsconfigRaw: `{"compilerOptions":{"verbatimModuleSyntax":true}}`,
    LogLevel:    api.LogLevelSilent,
})
```

Important properties:

```text
TypeScript syntax       lowered
runtime imports         preserved
runtime exports         preserved
type-only syntax        removed
module syntax           still visible for Dou
JavaScript              still in memory
```

`api.Build` remains prohibited.

M1 does not use esbuild bundling, path resolution, plugins, metafiles, or output files.

### Characterization gate

Before graph implementation, tests must prove that the chosen Transform options preserve enough information to distinguish every accepted/rejected M1 form:

```text
named import
named import alias
side-effect import
explicit relative specifier
default export
export let
export var
re-export
namespace import
dynamic import
top-level await rejection
```

If esbuild output does not preserve enough information to enforce the BDD deterministically, implementation stops and this SDD must be revised.

Dou must not guess by regex or depend on undocumented generated formatting.

---

## 10. Why a JavaScript AST is needed

After TypeScript lowering, Dou must understand only the JavaScript module boundary.

It must not implement a TypeScript parser.

Regex or hand-written string scanning is rejected because module keywords can appear in comments, strings, templates, nested expressions, and other lexical contexts.

Go's standard library does not include an ECMAScript parser.

Goja's parser is useful for executable JavaScript but does not provide the ESM import/export AST surface M1 needs.

The proposed dependency is:

```text
github.com/tdewolff/parse/v2/js
```

Pinned during implementation to the reviewed v2.8.x release used by the branch.

Why this dependency is bounded:

```text
it parses ECMAScript
it exposes ImportStmt / ExportStmt AST nodes
it does not resolve files
it does not build the graph
it does not execute code
it does not define Dou module semantics
```

Only `internal/module` imports it.

If a smaller existing dependency already in Dou can provide the same correct ESM AST before implementation begins, that alternative may replace it only if it reduces concepts rather than hiding them.

---

## 11. Module analysis

For every file:

```text
read .ts
  ↓
frontend.Transform
  ↓
parse ESM JavaScript AST
  ↓
collect imports
collect exports
collect top-level bindings
validate M1 module forms
```

The analysis result is internal to the builder.

Conceptually:

```go
type sourceModule struct {
    path    string
    ast     *js.AST
    imports []importRef
    exports map[string]exportRef
}
```

This is not a public abstraction.

---

## 12. Import forms

M1 accepts exactly two runtime import shapes:

```ts
import { add, subtract as sub } from "./math.ts"
import "./setup.ts"
```

The analyzer rejects:

```ts
import value from "./value.ts"
import * as math from "./math.ts"
import "package"
import { x } from "/absolute/x.ts"
import { x } from "./x"
```

`import type` does not create a runtime dependency after TypeScript lowering.

Runtime imports are preserved by the frontend instead of being removed merely because a binding is unused.

---

## 13. Export forms

M1 exports values by explicit name.

The accepted BDD forms include:

```ts
export const value = 42
export function add(a: number, b: number) { return a + b }
export class User {}
```

A local named export list may be supported when every exported local binding is an allowed stable runtime value:

```ts
const value = 42
export { value }
```

Aliases remain named exports:

```ts
const value = 42
export { value as answer }
```

The analyzer rejects:

```ts
export default 42
export let value = 42
export var value = 42
export { value } from "./other.ts"
export * from "./other.ts"
```

A local export that resolves to an imported binding is treated as a re-export and rejected in M1.

### Export semantics

M1 exports are values captured when module initialization completes.

M1 does not implement ECMAScript live-binding semantics.

This is why mutable exported bindings are outside the milestone.

---

## 14. Path resolution

Resolution uses the Go standard library only.

A module specifier is valid only when:

```text
starts with ./ or ../
ends with .ts
is not an absolute path
contains no URL scheme
```

Resolution:

```go
candidate := filepath.Join(filepath.Dir(importer), filepath.FromSlash(specifier))
resolved, err := filepath.Abs(filepath.Clean(candidate))
```

The exact implementation may combine `Abs` and `Clean` differently, but the resulting identity must be a normalized absolute filesystem path.

M1 does not call `filepath.EvalSymlinks`.

Therefore symlink canonicalization is not part of module identity in M1.

No project root, import map, package root, or search path exists.

---

## 15. Graph construction

The builder performs depth-first traversal from the entry module.

Each normalized module path has one state:

```text
unseen
visiting
complete
```

Pseudoalgorithm:

```text
visit(module):
    if state == visiting:
        cycle error

    if state == complete:
        return

    state = visiting

    load + analyze module

    for import in source order:
        resolve target
        visit(target)

    state = complete
    append module to execution order
```

Appending after dependencies gives dependency-first order directly.

No generic graph library is needed.

Complexity is:

```text
O(V + E)
```

where `V` is reachable modules and `E` is static runtime imports.

---

## 16. Cycle errors

When DFS reaches a `visiting` module, the builder reports the active stack slice that forms the cycle.

Conceptually:

```text
module cycle: a.ts -> b.ts -> c.ts -> a.ts
```

The builder does not attempt strongly connected component execution or partial initialization.

A cycle is a normal program error and returns `error`.

It is not a panic.

---

## 17. Link validation

After the complete reachable graph is loaded and analyzed, Dou validates every named import against the target module export set.

For:

```ts
import { subtract } from "./math.ts"
```

if `math.ts` does not export `subtract`, program construction fails before runtime creation.

Conceptually:

```text
main.ts: import "subtract" from "./math.ts": named export not found
```

No module executes before this pass succeeds for the entire graph.

---

## 18. Module lowering without CommonJS

M1 does not lower modules to CommonJS.

It lowers the accepted module AST into a private Dou wrapper.

Input:

```ts
import { add as sum } from "./math.ts"

export const answer = sum(20, 22)
```

Internal JavaScript representation:

```js
(function(__dou_imports) {
  "use strict";

  const sum = __dou_imports[0].add;

  const answer = sum(20, 22);

  return {
    answer: answer
  };
})
```

Properties:

```text
no require
no module.exports
no exports global
no Node globals
no module resolution at execution time
```

The AST serializer is used for ordinary JavaScript statements.

Dou itself generates only:

```text
import binding declarations
wrapper boundary
returned export object
```

It does not rewrite arbitrary JavaScript expressions.

---

## 19. Dependency indexes

Each wrapper accesses imports by integer position:

```js
__dou_imports[0]
__dou_imports[1]
```

The corresponding `Module.Dependencies` contains indexes into `Program.Modules`.

Example:

```text
Program.Modules
0  shared.ts
1  math.ts
2  main.ts

main.Dependencies = [1, 0]
```

At execution time the runtime provides:

```text
__dou_imports[0] → exports of math.ts
__dou_imports[1] → exports of shared.ts
```

Runtime does not receive source specifiers and performs no path lookup.

Resolution is finished before execution.

---

## 20. Full compile before first side effect

The BDD requires the complete known-invalid graph to fail before any module executes.

The module package validates and renders every wrapper before calling the runtime.

The runtime then performs one additional pre-execution pass:

```go
compiled := make([]*goja.Program, len(program.Modules))

for i, m := range program.Modules {
    p, err := goja.Compile(m.Path, string(m.Code), false)
    if err != nil {
        return err
    }
    compiled[i] = p
}
```

Only after every generated wrapper compiles successfully does execution begin.

This prevents a generated-code compile failure in a later module from appearing after earlier module side effects.

`goja.MustCompile` is not used because compilation failure is represented as `error`.

---

## 21. Runtime execution

`Runtime.Run` becomes program-oriented:

```go
func (r *Runtime) Run(program module.Program) error
```

It still uses the existing owner loop:

```go
return r.loop.run(func(vm *goja.Runtime) error {
    // compile all wrappers
    // execute all wrappers dependency-first
    return nil
})
```

No second execution mechanism is introduced.

Conceptual execution:

```text
compile every module
       ↓
exports := one slot per module
       ↓
for module in dependency-first order
       ↓
build __dou_imports from earlier export slots
       ↓
RunProgram(wrapper)
       ↓
assert wrapper function
       ↓
call wrapper on owner
       ↓
store returned export object
```

Every Goja value stays on the owner.

---

## 22. Initialize once

A normalized path is visited once during graph construction and occupies one slot in `Program.Modules`.

The runtime executes each slot exactly once.

Shared dependency:

```text
    a.ts
     │
     ▼
shared.ts
     ▲
     │
    b.ts
```

Execution contains one `shared.ts` module slot and one export object.

There is no runtime module cache map because the program order already encodes unique module identity.

This removes a second source of truth.

---

## 23. Side-effect imports

For:

```ts
import "./setup.ts"
```

`setup.ts` becomes a dependency edge but introduces no local binding in the wrapper.

Because dependencies execute before importers, its initialization side effects happen before the importing module.

No special side-effect execution path is needed.

---

## 24. Errors

M1 preserves the Design Law error boundary:

```text
expected Go/program failure  → error
host failure inside JS       → JavaScript exception
broken internal invariant    → panic
```

Expected M1 errors include:

```text
missing module file
invalid module specifier
unsupported import form
unsupported export form
mutable export
module parse failure
module cycle
missing named export
wrapper compile failure
wrapper execution failure
```

They return `error` and reach stderr only through the CLI.

Examples of internal invariants that may panic only if Dou itself is wrong:

```text
Module.Dependencies points forward instead of backward
a runtime module executes twice despite a valid Program
an internal export slot expected by a validated Program is missing
```

Prefer checking invariants during construction where possible so runtime panics remain exceptional.

---

## 25. M0 concurrency and lifecycle

M1 adds no concurrency.

Module graph construction occurs before runtime execution.

Module execution occurs sequentially on the existing Goja owner.

```text
module.Build       ordinary Go work, no Goja
runtime.Run        existing owner
Post/Ref/Unref     unchanged
```

M1 does not use goroutines to parse, transform, or execute modules.

Parallelizing independent modules is explicitly rejected for this milestone.

Correctness and deterministic behavior come first.

---

## 26. Dependency decision

### Existing dependencies

```text
github.com/evanw/esbuild/pkg/api
github.com/dop251/goja
```

### Proposed new dependency

```text
github.com/tdewolff/parse/v2
```

Purpose: parse the ESM JavaScript produced by esbuild into a real AST.

It is justified because:

```text
stdlib has no ECMAScript parser
Goja does not expose the ESM AST needed here
regex/string scanning is not correct
writing our own JavaScript lexer/parser is substantially more code and risk
```

It is not allowed to perform module resolution or become a runtime dependency model.

The dependency is implementation support, not architecture.

---

## 27. Alternatives rejected

### A. esbuild Build + bundling

Technically possible:

```text
entry.ts
  ↓
esbuild Build(bundle=true)
  ↓
one JavaScript bundle
  ↓
Goja
```

Rejected because:

```text
bundling is explicitly outside M1
esbuild would own resolution semantics
module identity/init-once would be hidden inside the bundler
Dou could not validate its native rules independently
M1 would stop proving Dou's module model
```

### B. Internal CommonJS lowering

Technically possible:

```text
ESM TypeScript
  ↓
esbuild format=cjs
  ↓
require / exports / module
  ↓
custom require runtime
```

Rejected because it introduces CommonJS concepts into Dou's execution architecture and risks exposing or inheriting semantics M1 explicitly does not support.

### C. Regex or hand-written source scanning

Rejected because correctness would require gradually rebuilding a JavaScript lexer/parser.

### D. A resolver interface

Example rejected design:

```go
type Resolver interface {
    Resolve(importer, specifier string) (string, error)
}
```

M1 has exactly one resolution rule.

There is no interchangeable behavior to abstract.

### E. Parallel graph build or parallel execution

Rejected because M1 has no measured performance problem that justifies additional concurrency and ownership complexity.

---

## 28. Testing strategy

Tests remain behavior-first.

### `internal/frontend`

Characterization tests for:

```text
ESM imports preserved
side-effect imports preserved
named exports preserved
type-only imports removed
TypeScript syntax lowered
default export remains detectable
mutable exports remain detectable
re-export remains detectable
```

### `internal/module`

Unit/integration tests for:

```text
explicit ./foo.ts resolution
../ resolution relative to importer
bare specifier rejection
absolute import rejection
missing module
named imports
import aliases
side-effect imports
named const/function/class exports
default export rejection
export let rejection
export var rejection
re-export rejection
namespace import rejection
missing named export
shared module identity
source-order dependency traversal
direct cycle
indirect cycle
no partial build result on error
wrapper generation
```

### `internal/runtime`

Tests for:

```text
all wrappers compile before execution
modules execute dependency-first
shared dependency executes once
imports receive target export objects
wrapper error propagates
single owner remains intact
console.log behavior remains intact
Promise owner tests remain intact
```

### `cmd/dou`

End-to-end tests for all accepted BDD scenarios.

### CI

Existing checks remain mandatory:

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

The self-contained smoke test must be expanded to a two-file TypeScript program while `PATH=/nonexistent`.

---

## 29. BDD-to-design traceability

```text
BDD explicit ./foo.ts
  → filepath-based single resolver in module.Build

BDD named exports only
  → AST export validation + returned export object

BDD reject export let/var
  → top-level binding/export validation

BDD validate complete graph first
  → Build finishes before runtime.New + runtime precompiles all wrappers

BDD reject cycles
  → DFS visiting/complete state

BDD dependency before importer
  → DFS postorder Program.Modules

BDD initialize once
  → normalized path identity + one Program slot

BDD missing named export before execution
  → full link-validation pass

BDD preserve M0 owner
  → runtime.Run stays inside existing loop.run

BDD no external JS tools
  → Go APIs only; no subprocesses
```

---

## 30. How would the creators of Go do it?

### Technically possible solution

A conventional JavaScript runtime implementation could introduce:

```text
resolver interface
loader interface
module registry
linker object
module cache
CommonJS compatibility
ESM live bindings
cycle state machine
parallel graph loading
bundler integration
plugin hooks
```

That is technically capable and extensible.

It is not the M1 problem.

### Go-aligned solution

The Go-aligned shape is a concrete dependency graph built from source using one resolution rule:

```text
source declares dependencies explicitly
        ↓
resolve each dependency one way
        ↓
build complete acyclic graph
        ↓
validate it
        ↓
derive dependency-first order
        ↓
execute each unit once
```

The implementation uses ordinary Go data structures:

```text
map[path]state
slice for DFS stack
slice for execution order
filepath for resolution
error for invalid programs
```

No framework is required.

### Dou decision

Dou will build a static acyclic program in `internal/module`, then hand a completed execution plan to the existing runtime.

The runtime will not resolve paths.

The CLI will not understand imports.

Goja will not be asked to become a module resolver.

Each layer gets one concrete responsibility.

### What we deliberately do NOT build

```text
Resolver interface
Loader interface
ModuleManager
ModuleRegistry
runtime path lookup
CommonJS layer
bundler
live-binding engine
cycle state machine
parallel module execution
package search paths
configuration file
plugin system
```

### Evidence

**Documented Go principles/rules:**

- Go import declarations explicitly declare dependency relations in source.
- Go forbids direct and indirect import cycles.
- Imported packages initialize before the importing package.
- A package imported by multiple packages initializes once.
- Go's tooling intentionally relies on conventions and source information instead of a general configurable build system.

Primary references:

- Go Language Specification — Import declarations and Program initialization: https://go.dev/ref/spec
- About the go command — explicit dependencies and simplifying conventions: https://go.dev/doc/articles/go_command

**Implementation evidence:**

- esbuild Transform is explicitly an isolated single-file transformation API and supports ESM output without using Build/bundling: https://esbuild.github.io/api/#transform
- `goja.Compile` produces a runtime-independent compiled program that can later run through `Runtime.RunProgram`.
- `tdewolff/parse/v2/js` exposes an ECMAScript AST including import/export statements.

**Inference for Dou:**

A complete acyclic graph plus dependency-first order gives M1 the useful composition property without importing ESM's most complex runtime semantics.

### Deviations and justification

One deliberate difference from Go packages is that a Dou M1 module is one `.ts` file instead of a directory/package containing multiple source files.

Reason:

```text
M1 is proving TypeScript file composition
one file is already TypeScript's natural module unit
adding package-directory semantics would introduce a second concept without solving an M1 requirement
```

No other deviation is proposed.

---

## 31. SDD review gates

Before this SDD can be accepted, review must explicitly confirm:

```text
[ ] internal/module is the correct single new package
[ ] module.Build(entry) is the correct single build entry point
[ ] Transform → ESM AST → Dou wrapper is preferred over bundling/CommonJS
[ ] tdewolff/parse is justified as the one new dependency
[ ] normalized path identity uses Abs + Clean without EvalSymlinks
[ ] Program.Modules dependency-first order is accepted
[ ] integer dependency indexes are accepted
[ ] export values are snapshots, not live bindings
[ ] all wrappers compile before any wrapper executes
[ ] runtime.Run(program) remains the one Goja execution path
[ ] no new concurrency is introduced
[ ] Design Law section is accepted
[ ] M1 SDD explicitly accepted
```

No M1 production code should be implemented until these review gates are complete.

---

## 32. Technical Definition of Done

After SDD acceptance, M1 implementation is complete when:

```text
[ ] module.Build creates the full reachable graph before runtime creation
[ ] only explicit relative .ts imports resolve
[ ] imports resolve relative to the importing file
[ ] no extension/index/package guessing exists
[ ] named imports and aliases work
[ ] side-effect imports work
[ ] named exports work
[ ] default exports fail
[ ] export let/var fail
[ ] namespace imports fail
[ ] re-exports fail
[ ] dynamic import fails
[ ] top-level await fails
[ ] cycles fail with a readable path
[ ] missing named exports fail before execution
[ ] all module wrappers are generated in memory
[ ] no CommonJS runtime concepts are introduced
[ ] no esbuild Build/bundling is used
[ ] every wrapper compiles before first module execution
[ ] dependencies execute before importers
[ ] shared dependencies execute once
[ ] Runtime still has one Goja owner
[ ] no worker goroutine touches Goja
[ ] no new M1 concurrency exists
[ ] no generated JavaScript files are written
[ ] no external JS executable is required
[ ] M0 tests continue to pass
[ ] M1 BDD scenarios are executable tests
[ ] go test ./... passes
[ ] go test -race ./... passes
[ ] CGO_ENABLED=0 go build ./cmd/dou passes
[ ] Design Law remains satisfied
```

M1 must stop there.
