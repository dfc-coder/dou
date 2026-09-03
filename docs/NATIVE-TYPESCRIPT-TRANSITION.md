# Native TypeScript Core Transition

**Status:** Complete  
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
N6  Remove JavaScript dependencies            DONE
```

## Result

The product execution path is now:

```text
TypeScript source
      ↓
Dou native frontend
      ↓
module.Build
      ├─ parse TypeScript
      ├─ validate the complete graph
      ├─ enforce Dou program-contract rules
      └─ produce Dou executable instructions
      ↓
runtime.Run
      ├─ Dou values / frames / closures
      ├─ native Promise state + microtasks
      ├─ async / await suspension and resume
      ├─ host-work liveness and cancellation
      ├─ dou.sleep
      ├─ dou.fs.readText / writeText
      ├─ dou.args
      └─ dou.env.get
      ↓
Go / OS
```

There is no generated JavaScript, JavaScript AST, JavaScript module wrapper, JavaScript engine, runtime selector, or fallback path in the implementation.

## N0 — Canonical invariant — DONE

The canonical architecture was corrected to make the original invariant explicit:

```text
TypeScript → Dou → Go
```

JavaScript is not an execution representation or dependency of Dou.

## N1 — Native synchronous execution — DONE

Dou introduced a native TypeScript parser, executable instruction representation, and synchronous runtime. The first proof executed arithmetic and `console.log` without generating JavaScript.

## N2 — Native modules — DONE

The native path owns:

```text
explicit relative .ts imports
named imports and aliases
side-effect imports
named const/function/class exports
complete graph validation
cycle rejection
missing named-export rejection
dependency-first initialization
shared-module initialize-once behavior
```

## N3 — Native runtime semantics — DONE

The runtime owns the synchronous behavior needed by the accepted M0-M5 contract:

```text
primitive values and arithmetic
strict equality / inequality
typeof and unary operators
arrays and ordinary objects
property/index access and mutation
functions and lexical closures
arrow functions
class static methods
template strings
Error / TypeError / RangeError
throw / try / catch
required String / Number wrappers
```

## N4 — Native async — DONE

Dou owns the async behavior required by M2:

```text
Promise pending / fulfilled / rejected
then / catch
Promise.resolve / reject / all
async functions
await suspension and frame resume
Promise chaining/adoption
microtask continuation ordering
rejected-await catch behavior
unhandled rejection propagation
```

Program state remains under one execution owner. Go workers do not execute TypeScript state.

## N5 — Host parity — DONE

The native runtime owns the M0-M5 host boundary:

```text
dou.sleep
dou.fs.readText
dou.fs.writeText
dou.args
dou.env.get
```

Preserved and verified:

```text
UTF-8 argument validation
process environment lookup
process working-directory filesystem authority
UTF-8 text reads
text writes
host-work liveness
zero-delay Promise ordering
multiple outstanding host operations
fatal-run timer cancellation
completion posting back to the execution owner
host failure rejection propagation
whole-program validation before side effects
```

## N6 — Remove JavaScript dependencies — DONE

N6 removed the bootstrap rather than preserving it behind an abstraction.

Deleted from production:

```text
esbuild TypeScript → JavaScript transform
JavaScript AST parsing/validation
JavaScript module wrapper generation
Goja runtime / Promise / host bridges
bootstrap-only runtime tests
```

Removed direct and transitive JavaScript execution dependencies from the module definition. `go.sum` is no longer required because the current runtime has no external Go module dependencies.

Canonical product entrypoints now read:

```go
program, err := module.Build(filename)
if err != nil {
    return err
}
return runtime.Run(program, stdout, args...)
```

A CI guard rejects future imports or `go.mod` entries for:

```text
github.com/dop251/goja
github.com/evanw/esbuild
github.com/tdewolff/parse
```

No `Engine`, adapter, selector, compatibility mode, or dual-runtime architecture was introduced.

## Verification

Final N6 CI passed on the completed implementation and documentation:

```text
[x] Native TypeScript dependency guard
[x] go test ./...
[x] go test -race ./...
[x] CGO_ENABLED=0 go build ./cmd/dou
[x] module smoke test
[x] async smoke test
[x] filesystem smoke test
[x] invocation-context smoke test
```

Merge gate:

```text
[x] accepted M0-M5 user-visible tests pass on native execution
[x] CLI uses only native execution
[x] no alternate engine/backend selector exists
[x] JavaScript generation path deleted
[x] JavaScript AST path deleted
[x] Goja runtime path deleted
[x] Goja/esbuild/tdewolff direct dependencies deleted
[x] dependency reintroduction CI guard exists
[x] Pure Go build remains green
[x] race tests remain green
[x] README/THESIS/Design Law match implementation
```

## Repository shape

The implementation remains deliberately small:

```text
internal/frontend   TypeScript syntax model and parser
internal/module     graph + validation + executable program
internal/runtime    values + frames + instructions + async + host boundary
cmd/dou             process orchestration and diagnostics
```

Internal `Native*` identifiers that remain are implementation names, not alternate-engine names. There is only one execution implementation. Renaming them is not required to establish architectural correctness and should only be done when it improves clarity without creating migration risk.

## Capability roadmap resumes

The architectural correction is complete. Product capability development resumes at M6:

```text
M6   Binary data through local I/O
M7   Outbound HTTP/HTTPS
M8   Inbound HTTP and long-lived runtime
M9   Runtime hardening
M10  Initial Public Runtime
 ↓
Dou v0.1.0
```

The N-series was a bounded correction, not a second permanent roadmap.

## Deliberately deferred

```text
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

The transition is complete: **Dou executes TypeScript without depending on JavaScript.**
