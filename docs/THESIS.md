# Dou Thesis

**Status:** Canonical  
**Authority:** Defines what Dou is, what it is not, and where it is going  
**Governed by:** [`DESIGN-LAW.md`](DESIGN-LAW.md)  
**Principle:** One runtime. One way.

> **TypeScript, with Go underneath.**

## 1. Thesis

Dou is a **TypeScript-native runtime written in Go**.

TypeScript is Dou's executable language. It is not a source format translated to JavaScript for execution.

The canonical execution model is:

```text
TypeScript source
      ↓
Microsoft native TypeScript frontend
      ↓
official SourceFile / Program AST
      ↓
Dou lowering
      ↓
Dou executable representation
      ↓
Dou runtime
      ↓
Go / operating system
```

The execution model does **not** contain JavaScript output, JavaScript as an intermediate execution representation, a JavaScript AST runtime model, Goja, V8, QuickJS, Node.js or another JavaScript engine/runtime.

> **Study mechanisms, not decisions.**

## 2. TypeScript compatibility invariant

TypeScript is the language contract. Dou does not define a deliberate TypeScript subset.

> **Every construct that is valid in the TypeScript language version declared by Dou belongs to Dou's compatibility target. An unsupported valid TypeScript construct is an implementation gap, not an intentional language restriction.**

That includes type syntax such as generics, unions, intersections, mapped types, conditional types, template-literal types and indexed access types. It also includes runtime syntax such as top-level await where TypeScript permits it.

Compatibility has three distinct layers:

```text
syntax compatibility
      ↓
type-system / semantic information
      ↓
runtime semantics
```

Microsoft TypeScript owns grammar, official AST/program information and diagnostics. Dou owns lowering and execution.

Tests measure how much of the compatibility target Dou currently implements. Tests do not decide which TypeScript features belong to the language.

Dou pins the Microsoft native TypeScript frontend to a known revision and upgrades it deliberately through compatibility tests.

## 3. Frontend ownership

The hand-written bootstrap parser was useful only to prove the architectural invariant:

```text
TypeScript → Dou → Go
```

It is no longer part of the frontend architecture.

The stable frontend is:

```text
TypeScript
  ↓
Microsoft native TypeScript API
  ↓
Microsoft official AST / Program information
  ↓
Dou lowering
  ↓
Dou executable representation
```

Dou does not lex or parse TypeScript source a second time.

The completed frontend track is:

```text
TS1  Official AST bridge                 DONE
TS2  Official AST lowering               DONE
TS3  Delete bootstrap parser             DONE
TS4  TypeScript compatibility baseline   DONE
```

The executable TS4 baseline is maintained continuously as TypeScript compatibility work proceeds. Known gaps are backlog items, not language-policy exclusions.

## 4. What TypeScript-native means

For Dou, TypeScript-native means:

- `.ts` is the program format;
- Microsoft's native TypeScript frontend parses TypeScript directly;
- Dou consumes official TypeScript program information without JavaScript emit;
- Dou creates its own executable representation;
- Dou executes that representation itself;
- no generated JavaScript is required for execution;
- no JavaScript engine is required for execution;
- Node.js is not part of the execution path;
- the TypeScript frontend is native code, not a JavaScript compatibility layer.

The current development integration uses Microsoft's native compiler API over JSON-RPC. This is an implementation boundary, not a second runtime. The frontend never executes the user's program and Dou never requests JavaScript emit.

When the upstream Go API becomes directly embeddable, `internal/frontend` may switch from IPC to in-process calls without changing the runtime architecture.

## 5. Type checking is separate from parsing

TypeScript syntax and observable runtime behavior remain the user contract.

Dou must not silently create a new language by treating TypeScript annotations as stronger runtime guarantees than the accepted runtime contract provides.

For example:

```ts
const age: number = "hello"
```

The current runtime does not promise semantic type-check rejection. Dou currently requires syntactically valid TypeScript and uses the official AST for lowering; semantic type-check policy is a separate product decision.

## 6. Go underneath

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

## 7. Canonical architecture

```text
cmd/dou
   │
   ▼
module.Build
   │
   ├── Microsoft TypeScript syntactic diagnostics
   ├── official SourceFile AST loading
   ├── dependency resolution
   ├── Dou runtime lowering
   └── executable Dou modules
   │
   ▼
runtime.Run
   │
   ├── values / frames / instructions
   ├── synchronous and async module evaluation
   ├── Promise / await continuations
   ├── run lifecycle
   └── native host capabilities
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

## 8. Executable representation

Dou's semantic/executable representation exists because the runtime needs a stable form it can execute, suspend and resume.

It is not a second TypeScript syntax tree and is not JavaScript.

Type-only constructs may disappear during lowering when they have no runtime meaning. Runtime constructs are lowered to Dou-owned instructions and values.

## 9. Runtime ownership and concurrency

Program execution has explicit ownership. Host work may run concurrently in Go and returns results through the runtime boundary.

```text
Dou execution owner
       │
       ├── execute program state
       ├── settle native async values
       └── run continuations

Go worker goroutine
       │
       ├── filesystem / timer / network work
       └── post result
                │
                ▼
         Dou execution owner
```

Workers may carry pure Go data, but they do not mutate runtime-owned TypeScript state directly. Where mutable runtime data must cross into concurrent host work, Dou creates an explicit ownership-safe snapshot.

M8 preserves this rule for inbound HTTP. `net/http` request goroutines read requests into pure Go snapshots and post handler execution to the Dou owner. TypeScript handlers never execute directly on Go HTTP goroutines.

## 10. Async and top-level await

Dou owns the async behavior exposed by TypeScript, including:

- native Promise state;
- continuation scheduling;
- `Promise.resolve`, `reject`, `all`, `then`, `catch` behavior currently implemented;
- async functions;
- `await` suspension and resume;
- top-level await;
- asynchronous module evaluation;
- dependent modules waiting for async dependency initialization;
- unhandled rejection behavior;
- propagation of runtime failures.

Top-level await is not restricted by historical JavaScript-target constraints.

Long-lived host resources participate in the same liveness model. An active HTTP server keeps the Dou run alive until it is closed or the runtime terminates.

## 11. Native host surface

The current public surface is:

```text
console.log(...values)

dou
├── args: string[]
├── env
│   └── get(name: string): string | undefined
├── sleep(milliseconds: number): Promise<void>
├── fs
│   ├── readText(path: string): Promise<string>
│   ├── writeText(path: string, text: string): Promise<void>
│   ├── readFile(path: string): Promise<Uint8Array>
│   └── writeFile(path: string, data: Uint8Array): Promise<void>
└── http
    ├── request(url, options?): Promise<Response>
    └── serve(address, handler): Server
```

The canonical declaration remains `types/dou.d.ts`.

Host implementations use direct Go mechanisms such as `time.Timer`, `os.LookupEnv`, `os.ReadFile`, `os.WriteFile`, `net/http` and `net.Listener`.

M6 keeps text and binary paths separate. Text APIs retain their UTF-8 contract; binary APIs preserve arbitrary bytes. `readFile` transfers the `[]byte` returned by `os.ReadFile` into runtime-owned `Uint8Array` storage. `writeFile` takes an invocation-time byte snapshot before starting concurrent host work so a Go worker never races with mutation of runtime-owned TypeScript state.

The TypeScript-visible byte container is standard `Uint8Array`, not a Dou-specific byte language type. The M6 implementation covers the behavior required for binary local I/O; broader TypedArray/ArrayBuffer semantics remain compatibility work under the full TypeScript target.

M7 adds outbound HTTP/HTTPS through `dou.http.request`. It uses Go `net/http` directly, snapshots mutable request data before concurrent work, resolves ordinary HTTP status codes as responses, and reports network/protocol failures by rejecting the native Promise. It is intentionally not a browser `fetch` compatibility layer.

M8 adds inbound HTTP through `dou.http.serve`. Binding authority is the OS process authority. A server exposes its actual bound address and explicit asynchronous `close`. HTTP request goroutines communicate with the single Dou execution owner through pure Go snapshots and the existing host task queue. Handler throws/rejections return a generic HTTP 500 response rather than exposing runtime details.

## 12. Module semantics

Dou's module evaluator owns dependency ordering and module execution.

The current implementation builds a complete acyclic graph, initializes dependencies first, initializes a resolved module once and supports async suspension through top-level await.

Current gaps such as default imports, namespace imports, export lists, dynamic imports, package resolution or live mutable export bindings remain compatibility work. They are not declarations that those TypeScript features are outside Dou forever.

## 13. Compatibility baseline

TS4 establishes a broad executable baseline against the pinned TypeScript revision.

Supported fixtures must continue to build and execute. Known gaps must continue to be reported explicitly as compatibility/lowering gaps until implemented.

The baseline covers both supported behavior and representative gaps across:

```text
type-only syntax
modules
async / TLA
closures
arrays / objects
errors
imports
control flow
optional/nullish syntax
spread/rest
classes
enums
exports
dynamic import
```

This baseline is not the end of compatibility work; it is the permanent mechanism that makes compatibility measurable.

## 14. Native correction and capability milestones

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

N6 removed the TypeScript→JavaScript transform, JavaScript AST/module-wrapper path, Goja runtime bridge and JavaScript-execution dependencies.

TS1-TS4 then made Microsoft TypeScript the sole frontend authority and removed the bootstrap parser.

P0 added the small reusable control-flow core required for ordinary programs, including truthiness, relational comparisons, conditional jumps, `if`/`else`, `while`, classic `for`, `break`/`continue`, short-circuit logical operators and conditional expressions. P0 is an implementation increment toward complete TypeScript compatibility, not a language subset definition.

M6 adds binary local I/O with standard `Uint8Array` values and direct Go `[]byte` ownership semantics.

M7 adds native outbound HTTP/HTTPS using `net/http` and the existing Promise/liveness boundary.

M8 adds native inbound HTTP, explicit server lifecycle and long-lived runtime ownership without introducing a router, middleware framework or second scheduler.

## 15. Capability roadmap

The corrected foundation and initial I/O/network capability set are complete through M8:

```text
N0-N6   native runtime correction             DONE
TS1-TS4 official frontend stabilization       DONE
P0      Practical TypeScript Core             DONE
M6      binary data through local I/O         DONE
M7      outbound HTTP/HTTPS                   DONE
M8      inbound HTTP and long-lived runtime   DONE
M9      runtime hardening                     NEXT
M10     Initial Public Runtime
 ↓
Dou v0.1.0
```

TypeScript compatibility gaps remain an ongoing backlog and may be fixed whenever real programs or the baseline expose them; they do not require reopening the frontend architecture.

## 16. Dependency posture

Dou may depend on a native TypeScript frontend because implementing the TypeScript grammar and checker twice adds more complexity than the dependency removes.

> Delegate TypeScript language understanding to TypeScript; keep execution in Dou.

The Microsoft native frontend is pinned and isolated behind `internal/frontend`, so protocol changes do not leak into `module`, `runtime` or host APIs.

Dou still rejects JavaScript execution dependencies. An official native TypeScript compiler is not a JavaScript engine and is not used to emit executable JavaScript.

M7 and M8 add no third-party HTTP/runtime dependency. They rely on Go's standard `net/http`, `net` and `context` packages.

## 17. North star

Dou should feel like a small, direct TypeScript runtime rather than a JavaScript environment wrapped in another product model.

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

Those commands remain product direction; not all are Initial Runtime requirements.

The essential user model remains:

```text
write TypeScript
      ↓
Dou runs TypeScript
```

**One runtime. One way.**
