# Dou — M1 Software Design Document

**Status:** Reviewed and accepted  
**Milestone:** M1  
**Capability:** Program composition through native modules  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md)  
**Derived from:** [`../../THESIS.md`](../../THESIS.md)  
**Behavior contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Principle:** One runtime. One way.

## 1. Purpose

M1 implements the accepted behavior:

> Dou can execute a TypeScript program composed of more than one module.

M1 adds one architectural responsibility to the M0 runtime: build a complete static module program before execution.

It preserves the M0 core:

```text
one Goja runtime
one logical owner
one execution path
JavaScript kept in memory
no Node/npm/tsc/esbuild executable dependency
```

It does not add package management, Node resolution, CommonJS, bundling, live bindings, cycle semantics, or a second JavaScript runtime.

---

## 2. Fixed behavioral constraints

The following BDD decisions are binding on this design:

```text
module specifier        explicit relative path, for example ./foo.ts
extension               explicit .ts
imports                 static named imports, aliases, and side-effect imports
exports                 named runtime exports only
mutable exports         export let / export var rejected
graph validation        complete before execution
cycles                  rejected
initialization          dependencies before importer
initialization count    once per run
entry command           dou run <file.ts>
```

Also rejected in M1:

```text
default imports/default exports
namespace imports
re-exports
dynamic import()
top-level await
bare imports
absolute imports
URL imports
extension/index guessing
path aliases/import maps
```

---

## 3. Architecture

```text
main.ts
  │
  ▼
cmd/dou
  │
  ▼
module.Build(entry)
  │
  ├── read reachable .ts files
  ├── frontend.Transform each file to ESM JavaScript
  ├── parse JavaScript AST
  ├── reject unsupported M1 module forms
  ├── resolve explicit relative .ts imports
  ├── build an acyclic dependency graph
  ├── validate named imports against exports
  ├── derive stable dependency-first order
  └── lower module boundaries to private Dou wrappers
  │
  ▼
module.Program
  │
  ▼
runtime.Run(program)
  │
  ├── compile every wrapper before entering the owner loop
  │
  │   all compilation succeeded
  ▼
existing owner loop
  │
  ├── execute modules dependency-first
  ├── keep one export value per module
  └── execute the entry module last
  │
  ▼
Goja
```

There is one build path and one Goja execution path.

---

## 4. Repository structure

M1 introduces exactly one new architectural package:

```text
internal/module/
├── program.go
├── build.go
├── validate.go
├── build_test.go
└── unsupported_test.go
```

Responsibilities remain:

```text
internal/frontend   TypeScript → ESM JavaScript lowering only
internal/module     read, resolve, validate, order, and lower the module graph
internal/runtime    compile wrappers and execute the completed Program on Goja
cmd/dou             process orchestration and stderr
```

M1 does not introduce separate packages named `resolver`, `loader`, `linker`, `compiler`, `scheduler`, or `registry`.

---

## 5. Program model

The completed graph is represented with ordinary Go values:

```go
type Program struct {
    Modules []Module
}

type Module struct {
    Path         string
    Code         []byte
    Dependencies []int
}
```

`Program.Modules` is already in dependency-first execution order.

`Dependencies` stores indexes into that slice.

Example:

```text
Program.Modules
0  shared.ts
1  math.ts
2  main.ts

main.Dependencies = [1, 0]
```

The runtime receives no module specifiers and performs no path lookup.

There is no second runtime module cache: graph construction already guarantees one module slot per module identity.

---

## 6. Single build entry point

The only module-build entry is:

```go
func Build(entry string) (Program, error)
```

`Build` either returns a complete valid execution plan or an error.

It does not return a partially usable graph.

The CLI remains orchestration:

```text
parse args
  ↓
module.Build
  ↓
runtime.New
  ↓
runtime.Run
  ↓
exit status
```

---

## 7. Frontend boundary

`internal/frontend` continues to own esbuild and only esbuild.

M1 uses `api.Transform`, never `api.Build`:

```text
TypeScript source
      ↓
esbuild Transform
      ↓
ESM JavaScript in memory
```

Transform options preserve runtime module syntax long enough for Dou to validate it:

```text
Loader                  TypeScript
Format                  ESM
Platform                neutral
TreeShaking             false
verbatimModuleSyntax    true
```

Characterization tests protect this boundary. They verify that runtime imports and export information remain detectable while type-only imports disappear.

This matters because esbuild is a lowering dependency, not Dou's module system.

---

## 8. ECMAScript AST dependency

M1 adds one direct dependency:

```text
github.com/tdewolff/parse/v2 v2.8.13
```

Its responsibility is intentionally narrow:

```text
ESM JavaScript
     ↓
ECMAScript AST
```

Dou uses the AST to identify import/export forms and uses the package's AST walker to detect unsupported expressions such as `dynamic import()`.

`tdewolff/parse` does not own:

```text
module resolution
graph identity
cycle policy
linking semantics
execution order
runtime execution
```

Those remain Dou decisions.

The dependency is justified because it removes the need for a Dou-specific JavaScript lexer/parser or regex-based source rewriting.

---

## 9. Module identity and resolution

M1 has one resolution rule.

For an importer `/work/feature/service.ts` and specifier `../shared/value.ts`:

```text
filepath.Join(filepath.Dir(importer), filepath.FromSlash(specifier))
      ↓
filepath.Abs(candidate)
```

`filepath.Abs` already returns a cleaned absolute path, so M1 does not add a redundant `filepath.Clean` call.

M1 deliberately does not call `filepath.EvalSymlinks`.

Therefore module identity is lexical absolute-path identity, not physical inode identity.

Examples that collapse to one identity:

```text
./lib/foo.ts
./lib/../lib/foo.ts
```

A symlink alias may remain a distinct identity in M1. Solving physical filesystem identity is not required by the accepted behavior.

Rejected specifiers:

```text
foo
some-package
/foo.ts
http://...
https://...
./foo
```

Accepted native form:

```text
./foo.ts
../shared/foo.ts
```

No probing or fallback search occurs.

---

## 10. Graph construction

Graph construction is sequential DFS using ordinary Go state:

```go
map[string]visitState
[]string // current DFS stack
[]string // dependency-first result
```

States:

```text
unseen
visiting
complete
```

Rules:

```text
unseen   → visit dependencies
visiting → cycle error
complete → reuse existing module
```

A module is appended to the final order only after all of its dependencies are complete.

This naturally produces dependency-first order.

Sibling dependencies are visited in the order their static imports appear in the transformed source. The resulting order is stable and does not depend on Go map iteration.

No new goroutines are introduced for M1 graph construction.

---

## 11. Cycle policy

Any direct or indirect cycle is rejected during DFS.

Example:

```text
a.ts → b.ts → c.ts → a.ts
```

returns an error identifying the cycle path.

M1 does not attempt to classify cycles into valid and invalid subsets and does not implement partially initialized module records.

---

## 12. Import and export validation

Accepted runtime exports are stable named bindings:

```text
const
function
class
```

Accepted runtime imports are:

```ts
import { value } from "./value.ts"
import { value as local } from "./value.ts"
import "./setup.ts"
```

Rejected forms include:

```text
default import/export
namespace import
re-export
export let
export var
dynamic import()
top-level await
```

Because esbuild may normalize source syntax while preserving semantics, Dou validates the resulting AST rather than assuming the original surface form survives byte-for-byte.

For example, a mutable declaration followed by an export list is still rejected because Dou records whether the local binding came from `let` or `var`.

Named imports are linked against the target module's named export set before any runtime is created.

---

## 13. Complete validation before execution

The accepted behavior requires known-invalid programs to produce no partial side effects.

The sequence is therefore:

```text
read complete reachable graph
        ↓
transform every module
        ↓
parse and validate every module
        ↓
resolve complete graph
        ↓
reject cycles
        ↓
validate named links
        ↓
render every wrapper
        ↓
return Program
        ↓
compile every wrapper
        ↓
ONLY THEN execute first module
```

A missing transitive dependency, syntax error, unsupported module form, bad named import, cycle, or wrapper compilation failure therefore prevents all module execution.

---

## 14. Private wrapper representation

M1 does not lower modules to CommonJS and does not bundle the graph.

Input:

```ts
import { add as sum } from "./math.ts"

export const answer = sum(20, 22)
```

becomes conceptually:

```js
(function(__dou_imports) {
  "use strict";

  const sum = __dou_imports[0]["add"];

  const answer = sum(20, 22);

  return {
    "answer": answer
  };
})
```

Properties:

```text
no require
no module.exports
no exports global
no Node globals
no runtime path resolution
```

The parser serializes ordinary JavaScript statements. Dou generates only the wrapper boundary, imported local bindings, and the returned export object.

Exports are snapshots for M1, not ECMAScript live bindings. This is consistent with the accepted rejection of mutable exports.

---

## 15. Runtime execution

The runtime has one execution method:

```go
func (r *Runtime) Run(program module.Program) error
```

Compilation happens before the owner loop:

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

`goja.Compile` is runtime-independent, so it does not need to expand the Goja owner boundary.

Only after all compilation succeeds does Dou enter the existing owner loop.

Inside the owner:

```text
one export slot per Program module
        ↓
for modules in dependency-first order
        ↓
construct __dou_imports from previous export slots
        ↓
RunProgram(wrapper)
        ↓
call wrapper
        ↓
store returned export value
```

All `goja.Runtime`, `goja.Value`, JavaScript calls, and module execution remain owner-only.

M1 introduces no parallel JavaScript execution and no second event loop.

---

## 16. Initialize once

A normalized absolute path is visited once during graph construction and occupies one `Program.Modules` slot.

The runtime executes each slot exactly once.

For:

```text
    a.ts
     │
     ▼
shared.ts
     ▲
     │
    b.ts
```

`shared.ts` has one module slot, one execution, and one export value.

No runtime cache map is needed because the completed Program already encodes uniqueness.

---

## 17. Errors and invariants

M1 preserves the Design Law error boundary:

```text
expected host/build failure → error
JavaScript failure          → JavaScript exception returned as error
broken internal invariant   → panic
```

Expected errors include:

```text
missing file
invalid TypeScript syntax
unsupported module specifier
unsupported import/export form
dynamic import()
top-level await
missing named export
cycle
wrapper compile error
```

Broken internal invariants include a `Program` containing a dependency index that does not point to an earlier module, or a generated wrapper that is not callable after successful compilation.

No global `recover` is added.

---

## 18. Testing strategy

### `internal/frontend`

Characterization tests verify:

```text
TypeScript syntax is lowered
ESM runtime imports remain detectable
side-effect imports remain detectable
runtime export information remains detectable
type-only imports disappear
syntax errors retain source identity
```

### `internal/module`

Tests verify:

```text
explicit ./foo.ts
nested ../ resolution relative to importer
bare and absolute import rejection
missing .ts rejection
default import rejection
named imports and aliases
side-effect imports
named const/function/class exports
default export rejection
export let/export var rejection
namespace import rejection
re-export rejection
dynamic import rejection
top-level await rejection
missing named export
shared module identity
stable source-order sibling traversal
direct and indirect cycles
wrapper generation
```

### `internal/runtime`

Tests verify:

```text
all wrappers compile before execution
modules execute dependency-first
imports receive dependency export values
uncaught exceptions propagate
console.log behavior remains intact
Promise owner tests remain intact
single owner remains intact
```

### `cmd/dou`

End-to-end tests cover valid multi-module execution, named import aliases, class exports, initialization order, initialize-once behavior, and complete-graph failure without stdout, including transitive TypeScript syntax failures.

### CI

Mandatory checks are:

```bash
test -z "$(gofmt -l .)"
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

The self-contained smoke test executes a two-file TypeScript program while `PATH=/nonexistent`.

---

## 19. How would the creators of Go do it?

### Technically possible solution

A general JavaScript runtime could introduce:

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

That would be flexible, but M1 does not require it.

### Go-aligned solution

The Go-aligned shape is a concrete dependency graph built from explicit source dependencies with one rule:

```text
source declares dependency
        ↓
resolve it one way
        ↓
build complete acyclic graph
        ↓
validate it
        ↓
derive dependency-first order
        ↓
compile all units
        ↓
execute each unit once
```

The implementation relies on ordinary Go values and primitives:

```text
filepath.Abs
map[path]state
DFS stack
ordered slices
error
```

No framework is required.

### Dou decision

Dou builds a static acyclic `module.Program`, then hands that complete execution plan to the existing runtime.

The runtime does not resolve paths.

The CLI does not understand imports.

Goja is not used as a module resolver.

Compilation remains outside the owner because it does not require a `goja.Runtime`; actual JavaScript values and execution remain inside the one existing owner.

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
parallel module loading
parallel JavaScript execution
package search paths
configuration file
plugin system
symlink canonicalization
```

### Evidence

**Documented Go principles/rules:**

- Go import declarations explicitly declare dependency relations in source.
- Go forbids direct and indirect import cycles.
- Imported packages initialize before the importing package.
- A package imported by multiple packages initializes once.
- Go tooling favors conventions and source-derived dependency information over a general configurable build framework.

Primary references:

- Go Language Specification — Import declarations and program initialization: https://go.dev/ref/spec
- About the go command — explicit dependencies and simplifying conventions: https://go.dev/doc/articles/go_command

**Implementation evidence:**

- esbuild `Transform` is an isolated single-file lowering API and can preserve ESM output without using Build/bundling.
- `goja.Compile` creates runtime-independent compiled programs that can later execute through `Runtime.RunProgram`.
- `tdewolff/parse/v2/js` provides ECMAScript import/export AST nodes and an AST walker.

**Inference for Dou:**

A complete acyclic graph plus dependency-first order gives M1 useful composition without importing full ESM runtime semantics.

### Deviations and justification

One deliberate difference from Go packages is that a Dou M1 module is one `.ts` file rather than a directory/package composed of multiple source files.

Reason:

```text
M1 proves TypeScript file composition
one file is already TypeScript's natural module unit
package-directory semantics would add a second concept without solving an M1 requirement
```

No other deviation is accepted for M1.

---

## 20. Accepted design gates

```text
[x] internal/module is the single new architectural package
[x] module.Build(entry) is the single build entry point
[x] Transform → ESM AST → Dou wrapper
[x] tdewolff/parse is the single new M1 parsing dependency
[x] module identity uses filepath.Abs without EvalSymlinks
[x] Program.Modules is dependency-first
[x] sibling order follows source import order
[x] dependencies are represented by integer indexes
[x] export values are snapshots, not live bindings
[x] all wrappers compile before any wrapper executes
[x] compilation happens before entering the Goja owner loop
[x] runtime.Run(program) remains the single Goja execution path
[x] M1 introduces no new concurrency
[x] the Design Law section is accepted
[x] M1 SDD explicitly accepted
```

---

## 21. Implementation Definition of Done

M1 implementation is complete:

```text
[x] accepted BDD scenarios pass
[x] frontend characterization tests pass
[x] module graph tests pass
[x] unsupported M1 forms fail explicitly
[x] all known graph/build errors happen before execution
[x] shared dependencies execute once
[x] stable dependency order is verified
[x] one Goja owner remains intact
[x] no generated JavaScript files are written
[x] no Node/npm/tsc/esbuild executable is needed
[x] gofmt check passes
[x] go test ./... passes
[x] go test -race ./... passes
[x] CGO_ENABLED=0 go build ./cmd/dou passes
[x] two-file PATH=/nonexistent smoke test passes
```

The implementation satisfies the accepted BDD and SDD without adding an alternate runtime or module path.
