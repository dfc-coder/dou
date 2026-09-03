# Dou Thesis

**Status:** Canonical  
**Authority:** Defines what Dou is, what it is not, and where it is going  
**Governed by:** [`DESIGN-LAW.md`](DESIGN-LAW.md)  
**Principle:** One runtime. One way.

> **TypeScript, with Go underneath.**

## 1. Thesis

Dou is a **TypeScript-native runtime written in Go**.

TypeScript is Dou's executable language. It is not a source format that Dou translates to JavaScript for execution.

The founding question is:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

The canonical and implemented execution model is:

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

The execution model does **not** contain:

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

Dou must not silently create a new language by treating TypeScript annotations as stronger runtime guarantees than the accepted Dou contract provides. Until a milestone explicitly introduces semantic type checking or runtime type guarantees, annotations may inform parsing and analysis but do not by themselves change observable program behavior.

Example:

```ts
const age: number = "hello"
```

If the accepted Dou contract does not promise semantic type checking, the runtime must not reject that program solely because of the annotation. Changing that behavior requires an explicit product decision, not an optimization.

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

The architecture is deliberately small:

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

There is one runtime implementation. Dou does not introduce an engine framework.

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

## 5. Frontend and executable representation

The native frontend owns TypeScript syntax required by the accepted Dou contract.

The frontend does not need to implement all TypeScript syntax before Dou can make progress. It grows from concrete accepted behavior.

The executable representation exists because the runtime needs a stable form it can execute and suspend/resume. It is a Dou implementation detail, not JavaScript.

The first representation remains small and concrete. More compiler layers are introduced only when current behavior requires them.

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

Program execution has explicit ownership; host work may run concurrently in Go and must return results through the runtime boundary.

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

The bootstrap implementation once required a single Goja owner because that engine was not goroutine-safe. That engine-specific reason is historical. The retained rule is the simpler engine-independent ownership model above.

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

These semantics are implemented by Dou and are not delegated to a JavaScript engine.

## 8. Native host surface

The current public surface is:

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

Host implementations use direct Go mechanisms:

```text
sleep              → time.Timer
environment lookup → os.LookupEnv
text read           → os.ReadFile + UTF-8 validation
text write          → os.WriteFile
```

## 9. Native module model

Dou's module contract is:

```text
explicit relative .ts imports
static complete graph
named runtime exports
acyclic dependencies
dependency-first initialization
one initialization per resolved module
complete validation before execution
```

The graph algorithm, path identity and validation policy are Dou behavior.

## 10. Native correction — complete

The bounded architectural correction is complete:

```text
N0  canonical native-TypeScript invariant     DONE
N1  native synchronous execution              DONE
N2  native modules                            DONE
N3  native runtime semantics                  DONE
N4  native async                              DONE
N5  native host parity / M0-M5 parity         DONE
N6  remove JavaScript dependencies            DONE
```

N6 removed the bootstrap TypeScript→JavaScript transform, JavaScript AST/module-wrapper path, Goja runtime bridge, and all direct Go module dependencies associated with JavaScript execution. CI prevents those dependencies from returning.

The N-series is a completed architectural correction, not a second product roadmap.

## 11. Capability roadmap

Capability work resumes from the corrected native foundation:

```text
M0-M5  native runtime foundation              DONE
M6     binary data through local I/O          NEXT
M7     outbound HTTP/HTTPS
M8     inbound HTTP and long-lived runtime
M9     runtime hardening
M10    Initial Public Runtime
 ↓
Dou v0.1.0
```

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

## 13. Dependency posture

The current runtime has no external Go module dependencies.

That is not a permanent prohibition on dependencies. A future dependency must remove more complexity than it adds, have a responsibility compatible with the native-TypeScript invariant, and must not become Dou's conceptual architecture accidentally.

CI explicitly rejects reintroduction of the previous JavaScript-execution dependency families.

## 14. North star

Dou should feel like a small, direct TypeScript runtime rather than a JavaScript environment wrapped in another product model.

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

The architectural summary is literal:

> **TypeScript, with Go underneath. One runtime. One way.**
