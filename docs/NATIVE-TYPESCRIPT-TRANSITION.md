# Native TypeScript Core Transition

**Status:** Active transition plan  
**Branch:** `feat/native-typescript-core`  
**Governed by:** [`THESIS.md`](THESIS.md) and [`DESIGN-LAW.md`](DESIGN-LAW.md)

## Progress

```text
N0  Canonical native-TypeScript invariant     DONE
N1  Native synchronous execution proof        DONE
N2  Native modules                            DONE
N3  Native runtime semantics                  NEXT
N4  Native async                              PENDING
N5  Host parity / M0-M5 parity               PENDING
N6  Remove JavaScript dependencies            PENDING
```

The CLI still uses the bootstrap path. This branch is intentionally **not merge-ready** until N5/N6 satisfy the merge gate.

## Goal

Replace the bootstrap JavaScript execution core while preserving accepted M0-M5 product behavior.

```text
TypeScript source
      ↓
Dou native frontend
      ↓
Dou executable program
      ↓
Dou native runtime
      ↓
Go / OS
```

The transition must not create a permanent multi-engine runtime.

## Current bootstrap core

```text
.ts
 ↓
internal/frontend.Transform
 ↓
esbuild
 ↓
JavaScript
 ↓
tdewolff JavaScript AST
 ↓
private JavaScript module wrapper
 ↓
module.Module.Code []byte
 ↓
goја.Compile / RunProgram
 ↓
Goja
```

## N0 — Canonical invariant — DONE

```text
THESIS.md states TS → Dou → Go
DESIGN-LAW.md prohibits JS-engine canonical execution
README reflects the native target
```

## N1 — Native synchronous execution — DONE

Native path:

```text
TypeScript source
 ↓
frontend.ParseNative
 ↓
Dou instructions
 ↓
runtime.RunNative
 ↓
stdout
```

Verified:

```ts
const x: number = 20
const y: number = 22
console.log(x + y)
```

Output:

```text
42
```

This path does not invoke esbuild, a JavaScript AST, or Goja.

## N2 — Native modules — DONE

The native path now owns module parsing, graph construction, linking and execution directly from TypeScript syntax.

Implemented behavior:

```text
explicit relative .ts imports
named imports
named aliases
side-effect imports
named const exports
named function exports
named class exports with static methods required by M1
complete graph validation
cycle rejection
missing named-export rejection
dependency-first initialization
shared-module initialize-once behavior
```

Native module path:

```text
.ts files
  ↓
frontend.ParseNative
  ↓
TypeScript import/export declarations
  ↓
module.BuildNative
  ├─ resolve relative .ts dependencies
  ├─ DFS complete graph
  ├─ reject cycles
  ├─ validate named links
  └─ derive dependency-first order
  ↓
NativeProgram.Modules
  ↓
runtime.RunNative
  ├─ bind imported values
  ├─ execute each module once
  └─ publish named exports
```

Verified native examples include imported constants, aliases, side-effect ordering, shared dependency initialization, exported functions and exported classes with static methods.

N2 also includes only the minimal function/class mechanics required to preserve existing M1 examples. Broader runtime behavior remains N3.

## N3 — Native runtime semantics — NEXT

Implement only behavior required by accepted M0-M5 tests:

```text
remaining primitive/operator semantics
arrays and ordinary objects
property/index access
closures required by current tests
arrow functions
template strings
throw / try / catch
Error / TypeError / RangeError
other synchronous behavior currently exercised by M0-M5
```

Do not expand into full ECMAScript or a compiler framework.

## N4 — Native async

Regain accepted M2 behavior:

```text
Promise state
then
catch
Promise.all
async function
await suspension/resume
continuation ordering
unhandled rejection propagation
fatal-run teardown
```

## N5 — Host parity

Reconnect native execution to:

```text
dou.sleep
dou.fs.readText
dou.fs.writeText
dou.args
dou.env.get
```

Preserve UTF-8 behavior, process authority, liveness and failed-run isolation.

N5 is complete when accepted M0-M5 end-to-end behavior is green on the native path.

## N6 — Remove JavaScript execution dependencies

Delete bootstrap-only code and these direct dependencies:

```text
github.com/dop251/goja
github.com/evanw/esbuild
github.com/tdewolff/parse/v2
```

Required verification:

```bash
gofmt -w .
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

Add CI protection against reintroducing JavaScript execution dependencies.

## Repository shape

Do not create a compiler framework.

```text
internal/frontend
  native TypeScript syntax model

internal/module
  graph + validation + executable Dou program

internal/runtime
  values + frames + instructions + async + host boundary

cmd/dou
  orchestration only
```

Temporary `Native*` names may exist only on the transition branch while bootstrap and replacement both compile. They must disappear or become the sole implementation before merge.

## Merge gate

```text
[ ] accepted M0-M5 user-visible tests pass on native execution
[ ] CLI uses only native execution
[ ] no alternate engine/backend selector exists
[ ] JavaScript generation path deleted
[ ] JavaScript AST path deleted
[ ] Goja runtime path deleted
[ ] Goja/esbuild/tdewolff direct dependencies deleted
[ ] Pure Go build remains green
[ ] race tests remain green
[ ] README/THESIS/Design Law match implementation
```

## Deliberately deferred

```text
M6 binary I/O
HTTP client/server
JIT
AOT
Cranelift
LLVM
Rust runtime rewrite
custom garbage collector
Node compatibility
package manager
full TypeScript semantic checker
engine abstraction
```

The transition solves one problem: **make Dou actually execute TypeScript without depending on JavaScript.**
