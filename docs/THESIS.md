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

The implementation must evolve from:

```text
TypeScript → JavaScript AST → JavaScript wrapper
```

to:

```text
TypeScript → Dou syntax/program model → executable Dou module
```

without introducing a second module architecture.

## 10. Process authority

A Dou program is an ordinary user program with the authority of the operating-system process that runs it, like a Go program.

```text
OS user / container / service account
              ↓
         Dou process
              ↓
      TypeScript program
```

Dou does not insert a sandbox, permission layer, capability grant system, or reduced-authority boundary between the process and the TypeScript program.

When Dou exposes a host API, that API may use the authority already possessed by the process.

Dou does not claim to safely execute untrusted TypeScript with reduced authority. External isolation is required for that use case.

## 11. Bootstrap implementation and correction

M0-M5 were implemented with this bootstrap path:

```text
TypeScript
   ↓
esbuild
   ↓
JavaScript
   ↓
JavaScript AST / private wrappers
   ↓
Goja
   ↓
Dou host runtime
```

That implementation proved valuable product behavior:

```text
dou run
module graph
async host work
text filesystem I/O
TypeScript public API
program arguments
environment lookup
run lifecycle
process authority
```

It also embedded a JavaScript execution core that conflicts with the clarified native-TypeScript invariant.

The correction is therefore a **core replacement**, not a product restart.

The following remain valid concepts:

```text
CLI orchestration
module resolution and graph policy
complete validation before execution
host APIs
host concurrency
run lifecycle
process authority
TypeScript declarations
end-to-end behavior tests
```

The following are bootstrap-only and must disappear from the canonical path:

```text
frontend.Transform TypeScript → JavaScript
tdewolff JavaScript AST as program analysis input
JavaScript module wrappers
module.Module.Code containing JavaScript
goја compile / execution
Goja values / objects / promises
Goja-specific exception and promise tracking
```

Historical M0-M5 documents remain historical records. Where they conflict with this Thesis, this Thesis takes precedence.

## 12. Native-core transition gate

Product capability development pauses after the M5 bootstrap capability until the native core regains M0-M5 behavioral parity.

The transition is implemented on one branch and does not become a multiple-engine product.

Internal transition stages are:

```text
N0  Correct the canonical invariant
N1  Native synchronous execution proof
N2  Native module execution
N3  Native runtime values/functions/errors
N4  Native async / Promise / await semantics
N5  Reconnect host surface and regain M0-M5 parity
N6  Remove JavaScript execution dependencies
```

These `N` stages are migration checkpoints, not public product milestones.

The transition is complete only when:

```text
all accepted M0-M5 behavior is green
no generated JavaScript is required
no JavaScript AST is required for execution
no JavaScript engine is required
Goja is absent from direct dependencies
esbuild is absent from direct dependencies
tdewolff JavaScript parser is absent from direct dependencies
CGO_ENABLED=0 go build ./cmd/dou succeeds
```

## 13. Canonical roadmap after native parity

Once the native-core transition is complete, the Initial Runtime roadmap resumes:

```text
M6   Binary data through local I/O
 ↓
M7   Outbound HTTP/HTTPS
 ↓
M8   Inbound HTTP and long-lived runtime
 ↓
M9   Runtime hardening
 ↓
M10  Initial Public Runtime
 ↓
Dou v0.1.0
```

The existing product objective remains:

> **Dou Initial Runtime: a self-contained TypeScript executable capable of running composed local programs, interacting with the host, consuming external services and maintaining an HTTP service while preserving one execution model, a small native API and the normal authority of the launching process.**

## 14. What Dou is not

Dou is not, by default:

- a Node.js clone;
- a Bun clone;
- a Deno clone;
- Bento v2;
- a JavaScript runtime;
- a JavaScript-engine wrapper;
- an engine-selection framework;
- a Node compatibility layer;
- a package manager;
- a bundler;
- a sandbox;
- a permission runtime;
- a new TypeScript dialect created accidentally through optimization;
- a JIT project before interpreter correctness and measurements justify one.

Compatibility may become a feature when a concrete requirement exists.

> **Compatibility is a feature. It is not the architecture.**

## 15. Canonical documentation hierarchy

```text
DESIGN-LAW.md
      │
      ▼
THESIS.md
      │
      ▼
milestones/Mx/BDD.md
      │
      ▼
milestones/Mx/SDD.md
      │
      ▼
code + tests
```

Rules:

1. `DESIGN-LAW.md` governs how Dou is designed.
2. `THESIS.md` governs what runtime Dou is building.
3. BDDs define accepted observable behavior.
4. SDDs derive the smallest complete implementation.
5. Code implements those documents; it does not silently redefine them.
6. Higher-level canonical documents override accidental lower-level implementation decisions.

## 16. North star

The eventual experience remains deliberately small:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

The architectural north star is literal:

```text
TypeScript
   ↓
Dou
   ↓
Go
```

**One runtime. One way.**
