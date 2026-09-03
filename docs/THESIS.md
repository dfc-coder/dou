# Dou Thesis

**Status:** Canonical  
**Authority:** Defines what Dou is, what it is not, and where it is going  
**Governed by:** [`DESIGN-LAW.md`](DESIGN-LAW.md)  
**Principle:** One runtime. One way.

> **TypeScript, with Go underneath.**

## 1. Thesis

Dou is a **TypeScript-native runtime written in Go**.

TypeScript is Dou's executable language. It is not a source format that Dou canonically translates to JavaScript for execution.

The founding question is:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

The canonical execution model is:

```text
TypeScript source
      ↓
Dou native frontend
      ↓
Dou executable program
      ↓
Dou runtime
      ↓
Go / operating system
```

The canonical execution model does **not** contain:

```text
JavaScript output
JavaScript as an intermediate execution representation
JavaScript AST as the runtime program model
Goja
V8
QuickJS
Node.js
another JavaScript engine or runtime
```

Dou may study those systems and may temporarily use implementation dependencies while bootstrapping a capability, but a temporary dependency must not become Dou's architecture.

> **Study mechanisms, not decisions.**

## 2. What TypeScript-native means

For Dou, TypeScript-native means:

- `.ts` is the program format;
- Dou reads and understands TypeScript directly;
- Dou owns its TypeScript program contract;
- Dou creates its own executable representation;
- Dou executes that representation itself;
- no generated JavaScript is required for execution;
- no JavaScript engine is required for execution;
- no Node.js, npm, `tsc`, or external JavaScript toolchain is required to run a Dou program;
- the runtime ships as a self-contained Go executable.

TypeScript syntax and observable behavior remain the user contract.

Dou must not silently create a new language by treating TypeScript annotations as stronger runtime guarantees than the accepted Dou contract provides. In particular, until a milestone explicitly introduces semantic type checking or runtime type guarantees, annotations may inform parsing and analysis but do not by themselves change observable program behavior.

Example:

```ts
const age: number = "hello"
```

If the accepted Dou contract for a milestone does not promise semantic type checking, the native runtime must not reject that program merely because a JavaScript engine previously erased the annotation. Changing that behavior requires an explicit product decision, not an optimization.

## 3. Go underneath

Go is both Dou's implementation language and a design constraint.

Dou favors:

- the simplest complete solution;
- standard Go primitives before frameworks;
- explicit ownership;
- ordinary values and slices before speculative abstractions;
- goroutines for real concurrent host work;
- errors for expected failures;
- `panic` only for broken internal invariants;
- interfaces only after real interchangeable behavior exists;
- small packages with recognizable responsibilities;
- one obvious native path.

The native runtime should remain understandable to a Go developer without first learning a private framework.

## 4. Canonical architecture

The target architecture is deliberately small:

```text
cmd/dou
   │
   ▼
module.Build
   │
   ├── read reachable .ts files
   ├── parse TypeScript
   ├── validate Dou program rules
   ├── resolve explicit dependencies
   ├── build the complete graph
   └── produce executable Dou modules
   │
   ▼
runtime.Run
   │
   ├── execute Dou values / frames / instructions
   ├── own async continuations
   ├── own run lifecycle
   └── call native host capabilities
   │
   ▼
Go standard library / OS
```

The implementation may evolve, but these responsibilities must remain explicit.

Dou does not introduce an engine framework. There is one runtime implementation.

Rejected by default:

```text
Engine
EngineFactory
EngineRegistry
BackendSelector
GojaAdapter
NativeEngineAdapter
multiple selectable execution backends
```

A bootstrap implementation and its replacement may coexist temporarily on a transition branch, but coexistence is migration state, not product architecture.

## 5. Frontend and executable representation

The native frontend owns TypeScript syntax required by the accepted Dou contract.

The frontend does not need to implement all TypeScript syntax before Dou can make progress. It grows from concrete accepted behavior.

The executable representation exists because the runtime needs a stable form it can execute and suspend/resume. It is a Dou implementation detail, not JavaScript.

The first representation should remain small and concrete. More compiler layers are introduced only when current behavior requires them.

Dou does not create speculative packages for:

```text
optimizer
JIT
AOT backend
LLVM backend
Cranelift backend
codegen registry
compiler pipeline framework
```

A JIT or native code generator requires measured evidence after the native interpreter/runtime is correct.

## 6. Runtime ownership and concurrency

The old bootstrap implementation required a single Goja owner because `goja.Runtime` is not goroutine-safe. That engine-specific reason is not canonical.

The useful, engine-independent rule is:

> **Program execution has explicit ownership; host work may run concurrently in Go and must return results through the runtime boundary.**

Conceptually:

```text
Dou execution owner
       │
       ├── execute program state
       ├── settle native async values
       └── run continuations

Go worker goroutine
       │
       ├── filesystem / timer / network work
       └── post pure-Go result
                │
                ▼
         Dou execution owner
```

The existing `Post`, `Ref`, `Unref`, run-state publication gate, worker lifecycle and cancellation mechanisms are retained only where they solve this engine-independent problem.

## 7. Async semantics

Dou owns the async behavior exposed by its TypeScript contract.

That includes, as required by accepted behavior:

- `Promise` state;
- `then` / `catch` continuation scheduling;
- `Promise.all` behavior used by Dou programs;
- `async` functions;
- `await` suspension and resume;
- continuation ordering;
- unhandled rejection behavior;
- propagation of runtime failures.

These semantics may no longer be delegated to a JavaScript engine in the canonical runtime.

The implementation must remain no larger than the accepted Dou contract requires.

## 8. Native host surface

The M0-M5 bootstrap work established a useful public surface that remains part of the migration contract:

```text
console.log(...values)

dou
├── args: string[]
├── env
│   └── get(name: string): string | undefined
├── sleep(milliseconds: number): Promise<void>
└── fs
    ├── readText(path: string): Promise<string>
    └── writeText(path: string, text: string): Promise<void>
```

The canonical declaration remains `types/dou.d.ts`.

Host implementations should continue to use direct Go mechanisms where they already solve the problem:

```text
sleep              → time.Timer
environment lookup → os.LookupEnv
text read           → os.ReadFile + UTF-8 validation
text write          → os.WriteFile
```

Only the JavaScript-engine boundary around those operations is replaced.

## 9. Native module model

Dou keeps its existing product decisions unless explicitly changed:

```text
explicit relative .ts imports
static complete graph
named runtime exports
acyclic dependencies
dependency-first initialization
one initialization per resolved module
complete validation before execution
```

The graph algorithm, path identity and validation policy are Dou behavior, not JavaScript-engine behavior.

## 10. Native transition state

The bootstrap correction is bounded and explicit:

```text
N0  canonical native-TypeScript invariant     DONE
N1  native synchronous execution              DONE
N2  native modules                            DONE
N3  native runtime semantics                  DONE
N4  native async                              NEXT
N5  native host parity / M0-M5 parity         PENDING
N6  remove JavaScript dependencies            PENDING
```

N3 establishes Dou-owned synchronous runtime semantics for the accepted transition contract: primitive/operator behavior, arrays and ordinary objects, property/index access and mutation, functions, lexical closures, arrow functions, template strings, class static methods, and synchronous `Error` / `TypeError` / `RangeError` throw/catch behavior.

N4 is the next architectural checkpoint because async continuations are the remaining language-runtime capability still delegated to Goja in accepted M0-M5 behavior.

## 11. Capability roadmap

The capability roadmap resumes only after native M0-M5 parity and JavaScript-dependency removal.

```text
M0-M5  accepted bootstrap product behavior    DONE
N0-N3  native synchronous correction          DONE
N4     native async                            NEXT
N5     host parity
N6     remove JavaScript dependencies
M6     binary data through local I/O
M7     outbound HTTP/HTTPS
M8     inbound HTTP and long-lived runtime
M9     runtime hardening
M10    Initial Public Runtime
 ↓
Dou v0.1.0
```

The N-series is not a second product roadmap. It is a bounded architectural correction required before the capability roadmap continues.

## 12. Deliberately not architecture

The following are not introduced without a demonstrated requirement:

```text
JavaScript engine
engine abstraction
backend registry
runtime selector
Node compatibility
package manager
worker framework
scheduler framework
provider framework
JIT
AOT
LLVM
Cranelift
custom garbage collector
Rust runtime rewrite
full TypeScript semantic checker
```

Mechanisms from other runtimes and engines may be studied, but they do not define Dou's architecture.

## 13. North star

Dou should eventually feel like a small, direct TypeScript runtime rather than a JavaScript environment wrapped in another product model.

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

The architectural summary is literal:

> **TypeScript, with Go underneath. One runtime. One way.**
