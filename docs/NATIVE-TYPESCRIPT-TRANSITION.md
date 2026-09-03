# Native TypeScript Core Transition

**Status:** Active transition plan  
**Branch:** `feat/native-typescript-core`  
**Governed by:** [`THESIS.md`](THESIS.md) and [`DESIGN-LAW.md`](DESIGN-LAW.md)

## Progress

```text
N0  Canonical native-TypeScript invariant     DONE
N1  Native synchronous execution proof        DONE
N2  Native modules                            NEXT
N3  Native runtime semantics                  PENDING
N4  Native async                              PENDING
N5  Host parity / M0-M5 parity               PENDING
N6  Remove JavaScript dependencies            PENDING
```

N1 is a transition proof only. The CLI still uses the bootstrap path and this branch is intentionally **not merge-ready** until N5/N6 satisfy the merge gate.

## Goal

Replace the bootstrap JavaScript execution core while preserving the accepted M0-M5 product behavior.

Target:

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
Goja values / objects / promises
```

## Keep / adapt / delete

| Area | Decision | Reason |
| --- | --- | --- |
| `cmd/dou` orchestration | KEEP | Already independent of engine details |
| explicit `.ts` entry contract | KEEP | Product behavior |
| module path resolution | KEEP | Product behavior |
| DFS dependency graph | KEEP | Product behavior |
| cycle rejection | KEEP | Product behavior |
| dependency-first initialization | KEEP | Product behavior |
| complete validation before execution | KEEP | Product behavior |
| `types/dou.d.ts` | KEEP | Public TypeScript contract |
| `dou.args` behavior | KEEP | Product behavior |
| `dou.env.get` behavior | KEEP | Product behavior |
| `dou.sleep` behavior | KEEP | Product behavior |
| text filesystem behavior | KEEP | Product behavior |
| process authority model | KEEP | Product behavior |
| run-state close/post gate | KEEP | Engine-independent lifecycle invariant |
| Go worker goroutines | KEEP | Engine-independent host mechanism |
| `Post` / liveness concepts | ADAPT | Keep only engine-independent ownership semantics |
| frontend syntax validation | ADAPT | Move from JS AST to native TS frontend |
| import/export analysis | ADAPT | Same policy, native syntax model |
| runtime errors | ADAPT | Replace Goja exceptions with Dou-native runtime failures |
| Promise/await | ADAPT | Preserve behavior, implement natively |
| `frontend.Transform` | DELETE | Exists only for TS → JS |
| esbuild runtime dependency | DELETE | Violates canonical path |
| tdewolff JS AST dependency | DELETE | JS-specific program representation |
| generated JS wrappers | DELETE | Goja plumbing |
| `Module.Code []byte` containing JS | DELETE/REPLACE | Must contain Dou executable representation |
| `goja.Runtime` | DELETE | JavaScript engine |
| `goja.Value/Object/Promise` | DELETE/REPLACE | Native Dou runtime must own values and async state |
| Goja rejection tracking | DELETE/REPLACE | Native async semantics |

## Transition checkpoints

### N0 — Canonical invariant — DONE

Completed:

```text
THESIS.md states TS → Dou → Go
DESIGN-LAW.md prohibits JS-engine canonical execution
README reflects the native target
```

No product code was required for N0.

### N1 — Native synchronous execution proof — DONE

Implemented on the transition branch:

```text
internal/frontend/native.go
  native lexer/parser for the first accepted subset

internal/module/native.go
  lowers parsed TypeScript to Dou instructions

internal/runtime/native.go
  executes those instructions with Dou-owned values

internal/runtime/native_test.go
  proves native execution
```

Proof:

```ts
const x: number = 20
const y: number = 22
console.log(x + y)
```

Expected and verified output:

```text
42
```

The proof path is:

```text
TypeScript source
 ↓
native lexer/parser
 ↓
Dou instructions
 ↓
native runtime
 ↓
stdout
```

The N1 path imports none of:

```text
esbuild
JavaScript AST packages
Goja
```

A second proof covers native string concatenation.

The branch CI remains green with:

```text
gofmt
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
existing bootstrap smoke tests
```

The proof coexists with the bootstrap path only on this transition branch. No engine interface, selector or public flag exists.

### N2 — Native modules — NEXT

Regain M1 behavior:

```text
explicit relative .ts imports
named imports + aliases
side-effect imports
named const/function/class exports
complete graph validation
cycle rejection
missing export rejection
dependency-first initialization
initialize once
```

Reuse the current graph policy and replace JS-AST/wrapper mechanics.

N2 must extend the existing native parser rather than adding a second parser.

### N3 — Native runtime semantics

Implement only the language behavior needed by accepted M0-M5 tests, including as required:

```text
primitive values
arrays / objects
property access
functions / calls / returns
closures required by current tests
arrow functions
classes/static methods required by current tests
throw / try / catch
Error / TypeError / RangeError behavior required by current APIs
template strings and operators required by current tests
```

Do not implement full ECMAScript or full TypeScript merely because adjacent syntax exists.

### N4 — Native async

Regain M2 behavior:

```text
Promise state
then
catch
Promise.all
async function
await suspension/resume
observable continuation ordering
unhandled rejection propagation
fatal-run teardown
```

The existing M2 tests are the behavioral baseline.

### N5 — Host parity

Reconnect native runtime state to existing Go host work:

```text
dou.sleep
dou.fs.readText
dou.fs.writeText
dou.args
dou.env.get
```

Preserve:

```text
UTF-8 behavior
process authority
run-state publication gate
healthy liveness
failed-run isolation
filesystem side-effect reality
```

N5 is complete when accepted M0-M5 end-to-end behavior is green on the native path.

### N6 — Remove JavaScript execution dependencies

Delete bootstrap-only code and dependencies.

Direct dependencies that must disappear:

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

Add a CI guard that fails if the JavaScript execution dependencies re-enter the dependency graph.

## Repository shape during transition

Do not create a compiler framework.

Preferred responsibilities remain:

```text
internal/frontend
  native TypeScript lexer/parser and syntax model

internal/module
  graph + validation + lowering to executable Dou program

internal/runtime
  values + frames + instructions + async + host boundary

cmd/dou
  orchestration only
```

Temporary `Native*` names are allowed on the transition branch to keep the bootstrap and replacement mechanically separate while both compile. They must disappear or become the sole unprefixed implementation before merge.

## Merge gate

`feat/native-typescript-core` must not merge to `main` merely because the N1 proof works.

Merge requires:

```text
[ ] accepted M0-M5 user-visible tests pass on native execution
[ ] CLI uses only native execution
[ ] no alternate engine/backend selector exists
[ ] JavaScript generation path deleted
[ ] JavaScript AST path deleted
[ ] Goja runtime path deleted
[ ] Goja/esbuild/tdewolff direct dependencies deleted
[x] Pure Go build remains green during transition
[x] race tests remain green during transition
[x] README/THESIS/Design Law match target architecture
```

## Deliberately deferred

Until native M0-M5 parity exists, do not add:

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
