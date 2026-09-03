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

The canonical execution model is:

```text
TypeScript source
      ↓
Microsoft native TypeScript frontend
      ↓
Dou frontend bridge / lowering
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

## 2. TypeScript compatibility invariant

TypeScript is the language contract. Dou does not define a deliberate TypeScript subset.

The rule is:

> **Every construct that is valid in the TypeScript language version declared by Dou belongs to Dou's compatibility target. An unsupported valid TypeScript construct is an implementation gap, not an intentional language restriction.**

That includes type syntax such as generics, unions, intersections, mapped types, conditional types, template-literal types, indexed access types and future syntax in the declared TypeScript version. It also includes runtime syntax such as top-level await when TypeScript permits it.

Compatibility has three distinct layers:

```text
syntax compatibility
      ↓
type-system / semantic information
      ↓
runtime semantics
```

The official TypeScript frontend owns TypeScript grammar and diagnostics. Dou owns lowering and execution.

Tests measure how much of the target Dou currently implements. Tests do not decide which TypeScript features belong to the language.

Dou pins the Microsoft native TypeScript frontend to a known revision and upgrades it deliberately through compatibility tests. During the current transition the pinned revision is recorded in `internal/frontend/typescript_api.go`.

## 3. What TypeScript-native means

For Dou, TypeScript-native means:

- `.ts` is the program format;
- Microsoft's native TypeScript frontend parses TypeScript directly;
- Dou consumes TypeScript program information without JavaScript emit;
- Dou creates its own executable representation;
- Dou executes that representation itself;
- no generated JavaScript is required for execution;
- no JavaScript engine is required for execution;
- Node.js is not part of the execution path;
- the TypeScript frontend is native code, not a JavaScript compatibility layer.

The frontend process and the runtime have different responsibilities:

```text
Microsoft native TypeScript frontend
  grammar / program / diagnostics / type information

Dou
  lowering / modules / values / async / host APIs / execution
```

The current development integration uses Microsoft's native compiler API over JSON-RPC. This is an implementation boundary, not a second runtime. The frontend never executes the user's program and Dou never requests JavaScript emit.

The Initial Public Runtime still targets simple distribution. If the upstream Go API becomes directly embeddable, Dou may replace IPC with in-process calls without changing the runtime architecture. Packaging the pinned native frontend with Dou is also compatible with this thesis.

## 4. Type checking is separate from parsing

TypeScript syntax and observable behavior remain the user contract.

Dou must not silently create a new language by treating TypeScript annotations as stronger runtime guarantees than the accepted runtime contract provides. The official frontend may expose semantic type information, but using that information to reject execution or change runtime behavior is a separate product decision.

Example:

```ts
const age: number = "hello"
```

The current runtime does not promise semantic type-check rejection. Dou currently asks the official frontend for syntactic diagnostics and uses type syntax as language structure, while runtime semantics remain Dou-owned.

## 5. Go underneath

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

## 6. Canonical architecture

```text
cmd/dou
   │
   ▼
module.Build
   │
   ├── ask Microsoft native TypeScript for program syntax validity
   ├── read reachable TypeScript program structure
   ├── resolve dependencies
   ├── lower executable constructs
   └── produce executable Dou modules
   │
   ▼
runtime.Run
   │
   ├── execute Dou values / frames / instructions
   ├── evaluate synchronous and async modules
   ├── own Promise / await continuations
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
JavaScript fallback
multiple selectable execution backends
```

## 7. Frontend transition

The hand-written Dou parser proved the architectural invariant `TypeScript → Dou → Go`; it is not the long-term owner of the TypeScript grammar.

The migration direction is:

```text
CURRENT TRANSITION
TypeScript
  ↓
Microsoft native TypeScript API  ← syntax authority
  ↓
Dou transitional lowering parser
  ↓
Dou executable representation

TARGET
TypeScript
  ↓
Microsoft native TypeScript API
  ↓
Microsoft AST / program information
  ↓
Dou lowering
  ↓
Dou executable representation
```

No new product restriction should be added merely because the transitional lowering parser lacks a TypeScript construct. Such cases are tracked as lowering gaps and removed as the official AST bridge replaces the bootstrap parser.

The executable representation exists because the runtime needs a stable form it can execute and suspend/resume. It is a Dou implementation detail, not JavaScript.

## 8. Runtime ownership and concurrency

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

## 9. Async and top-level await

Dou owns the async behavior exposed by TypeScript.

That includes:

- `Promise` state;
- `then` / `catch` continuation scheduling;
- `Promise.all` behavior currently implemented;
- `async` functions;
- `await` suspension and resume;
- **top-level await**;
- asynchronous module evaluation;
- dependent modules waiting for async dependency initialization;
- continuation ordering;
- unhandled rejection behavior;
- propagation of runtime failures.

Top-level await is not rejected because of historical JavaScript-target constraints. A module may suspend during evaluation; its dependents are not evaluated until that module completes.

## 10. Native host surface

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

## 11. Module semantics

Dou's module evaluator owns dependency ordering and module execution. The current implementation builds a complete acyclic graph and evaluates dependencies first. Modules can now suspend through top-level await.

Current limitations such as default imports, dynamic imports, package resolution or live mutable export bindings are **implementation gaps**, not declarations that those TypeScript features are outside Dou forever.

The compatibility target is TypeScript, not the bootstrap module subset.

## 12. Native correction and frontend integration

The JavaScript-removal correction remains complete:

```text
N0  canonical native-TypeScript invariant     DONE
N1  native synchronous execution              DONE
N2  native modules                            DONE
N3  native runtime semantics                  DONE
N4  native async                              DONE
N5  native host parity / M0-M5 parity         DONE
N6  remove JavaScript dependencies            DONE
```

N6 removed the TypeScript→JavaScript transform, JavaScript AST/module-wrapper path, Goja runtime bridge and direct JavaScript-execution dependencies.

The post-N6 frontend work integrates Microsoft's native TypeScript compiler API and removes historical language restrictions such as the top-level-await prohibition. This work strengthens the original thesis; it does not reintroduce JavaScript.

## 13. Capability roadmap

Capability milestones continue from the corrected native foundation, but TypeScript compatibility gaps found by real programs take precedence over declaring a reduced language subset.

```text
M0-M5  native runtime foundation              DONE
TS     official frontend / compatibility      ACTIVE
M6     binary data through local I/O
M7     outbound HTTP/HTTPS
M8     inbound HTTP and long-lived runtime
M9     runtime hardening
M10    Initial Public Runtime
 ↓
Dou v0.1.0
```

## 14. Dependency posture

Dou may depend on a native TypeScript frontend because implementing the TypeScript grammar and checker twice adds more complexity than the dependency removes.

The dependency rule is:

> Delegate TypeScript language understanding to TypeScript; keep execution in Dou.

The Microsoft native frontend is pinned. Its unstable API is isolated behind `internal/frontend`, so protocol changes do not leak into `module`, `runtime` or host APIs.

Dou still rejects JavaScript execution dependencies. An official native TypeScript compiler is not a JavaScript engine and is not used to emit executable JavaScript.

## 15. North star

Dou should feel like a small, direct TypeScript runtime rather than a JavaScript environment wrapped in another product model.

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

The essential user model remains:

```text
write TypeScript
      ↓
Dou runs TypeScript
```
