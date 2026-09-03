# Native TypeScript Core Transition

**Status:** Active transition plan  
**Branch:** `feat/native-typescript-core`  
**Governed by:** [`THESIS.md`](THESIS.md) and [`DESIGN-LAW.md`](DESIGN-LAW.md)

## Progress

```text
N0  Canonical native-TypeScript invariant     DONE
N1  Native synchronous execution proof        DONE
N2  Native modules                            DONE
N3  Native runtime semantics                  DONE
N4  Native async                              DONE
N5  Host parity / M0-M5 parity               DONE
N6  Remove JavaScript dependencies            NEXT
```

The CLI now uses the native path. This branch remains intentionally **not merge-ready** until N6 removes the bootstrap JavaScript implementation and dependencies.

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

The old bootstrap implementation still exists in the branch only as code awaiting deletion in N6. It is no longer the CLI execution path.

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

The native path owns module parsing, graph construction, linking and execution directly from TypeScript syntax.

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

## N3 — Native runtime semantics — DONE

The synchronous native runtime now owns the language behavior required by the current transition contract instead of delegating it to a JavaScript engine.

Implemented and verified:

```text
primitive values and arithmetic
strict equality / inequality
typeof and unary operators
arrays
ordinary objects
property access and mutation
index access and mutation
array length / join / push / Array.isArray
functions and returns
lexical closure environments
arrow functions
class static methods
template strings
new Error / TypeError / RangeError
throw / try / catch
Error name/message and instanceof behavior
boxed String / Number objects required by existing validation scenarios
```

Representative native proofs include:

```ts
function makeAdder(x: number) {
  return (y: number) => x + y
}

const add20 = makeAdder(20)
console.log(add20(22))
```

and:

```ts
try {
  throw new TypeError("boom")
} catch (err) {
  console.log(err.name, err.message, err instanceof Error)
}
```

The implementation remains deliberately bounded to behavior needed by Dou's accepted contract. N3 does not introduce a general ECMAScript engine, JIT, compiler framework, custom GC, or Node compatibility.

## N4 — Native async — DONE

Dou now owns the async language behavior used by the accepted M2 contract instead of delegating Promise jobs and continuation state to Goja.

Implemented and verified:

```text
native Promise state: pending / fulfilled / rejected
then
catch
Promise.resolve
Promise.reject
Promise.all
async function declarations
await suspension and frame resume
Promise adoption / chaining
microtask-style continuation ordering
rejected await routed through try / catch
handled continuation failures
unhandled rejection propagation to RunNative
```

Representative native ordering proof:

```ts
console.log("A")
Promise.resolve().then(() => console.log("C"))
console.log("B")
```

Output:

```text
A
B
C
```

Representative suspension/resume proof:

```ts
async function answer() {
  const value = await Promise.resolve(20)
  return value + 22
}

answer().then(value => console.log(value))
```

Output:

```text
42
```

The native runtime keeps user TypeScript execution under one execution owner. Promise reactions are queued as Dou-owned microtasks; no goroutine executes TypeScript program state.

## N5 — Host parity — DONE

The native runtime now owns the M0-M5 host boundary used by the product CLI:

```text
dou.sleep
dou.fs.readText
dou.fs.writeText
dou.args
dou.env.get
```

Preserved and verified:

```text
UTF-8 program-argument validation
process environment lookup
process working-directory filesystem authority
UTF-8 text file reads
text file writes
host-work liveness
zero-delay Promise ordering
multiple outstanding host operations
fatal-run timer cancellation
completion posting back to the execution owner
Promise rejection propagation for host failures
whole-program validation before side effects
```

The CLI now executes:

```text
dou run main.ts
  ↓
module.BuildNativeChecked
  ↓
runtime.RunNative
```

There is no fallback or engine selector. Existing M0-M5 CLI tests and all four self-contained CI smoke tests now run through the native TypeScript path and are green, together with the race detector and Pure Go build.

N5 also restored Dou-owned program-contract failures that must happen before execution, including top-level await rejection and mutable runtime export rejection.

## N6 — Remove JavaScript execution dependencies — NEXT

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
[x] accepted M0-M5 user-visible tests pass on native execution
[x] CLI uses only native execution
[x] no alternate engine/backend selector exists
[ ] JavaScript generation path deleted
[ ] JavaScript AST path deleted
[ ] Goja runtime path deleted
[ ] Goja/esbuild/tdewolff direct dependencies deleted
[x] Pure Go build remains green
[x] race tests remain green
[ ] README/THESIS/Design Law match final implementation after bootstrap deletion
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
