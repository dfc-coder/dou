# Dou

> **TypeScript, with Go underneath.**  
> **One runtime. One way.**

Dou is a **TypeScript-first** runtime written in Go, with Goja as its single JavaScript engine.

It explores one question:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

Dou favors simplicity, explicitness, composition, visible ownership, small APIs, and one obvious native path.

## Canonical documentation

```text
docs/DESIGN-LAW.md
      ↓
docs/THESIS.md
      ↓
docs/milestones/Mx/BDD.md
      ↓
docs/milestones/Mx/SDD.md
      ↓
code + tests
```

[`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) governs **how** Dou is designed.  
[`docs/THESIS.md`](docs/THESIS.md) governs **what** Dou is and where it is going.

Every BDD and SDD must explicitly answer:

> **How would the creators of Go do it?**

## Current status

M0-M3 are implemented.

```text
M0  TypeScript execution and runtime core
M1  static local TypeScript modules
M2  first public async host capability
M3  fundamental local UTF-8 text file I/O
```

The current native host surface is deliberately small:

```text
dou
├── sleep(milliseconds)
└── fs
    ├── readText(path)
    └── writeText(path, text)
```

### M3 example

```ts
async function main() {
  const input = await dou.fs.readText("./input.txt")
  await dou.fs.writeText("./output.txt", input)
  console.log(input)
}

main()
```

Build and run:

```bash
go build ./cmd/dou
./dou run main.ts
```

`dou.fs.readText(path)` returns `Promise<string>`. The file must contain valid UTF-8.

`dou.fs.writeText(path, text)` returns `Promise<void>`. It creates a missing file or truncates and rewrites an existing one. Parent directories are not created automatically.

Relative filesystem paths use the process working directory. They are intentionally independent from M1 module-relative import resolution.

## Runtime model

Dou owns the TypeScript program model and the host environment. Goja owns ECMAScript execution semantics.

```text
                 Dou
┌─────────────────────────────────┐
│ TypeScript source               │
│       ↓                         │
│ Dou frontend / module model     │
│       ↓                         │
│     Goja  ↔  Dou host runtime   │
└─────────────────────────────────┘
```

This is not a four-stage execution pipeline. The frontend prepares the program for the engine; the host runtime owns the environment around Goja.

JavaScript emitted by the frontend may exist in memory because Goja executes ECMAScript, but that emitted form is an implementation detail rather than a separate architectural layer or public contract.

The responsibility split is intentional:

```text
Frontend / compilation
  program structure
  module graph
  static validation
  lowering

Dou host runtime
  Run lifecycle
  single Goja owner
  Post / Ref / Unref
  host concurrency
  native APIs
  filesystem and timer semantics

Goja
  ECMAScript execution
  objects / functions / closures
  Promises and Promise jobs
  async continuations
  JavaScript exceptions and built-ins
```

A useful summary is:

> **Compile what can be known. Let Goja execute ECMAScript. Let Dou own the host.**

Goja is the execution engine underneath Dou; it is not Dou's program model or host runtime.

## Runtime ownership

A `goja.Runtime` has one logical owner.

```text
Go worker goroutine
       │
       │ pure Go work
       ▼
     result
       │
       │ Post
       ▼
Dou owner loop
       │
       ▼
    Goja VM
```

Host work uses three lifecycle primitives:

- `Ref`: keep a healthy Run alive while accepted host work is outstanding;
- `Post`: return a completion to the single Goja owner;
- `Unref`: release liveness after owner-side completion.

M3 adds a Run-scoped close/post gate so a host operation that finishes after a failed Run cannot publish a stale completion into Goja or a later Run.

Dou does **not** pretend that every operating-system filesystem call can be cancelled. A write that already entered the host filesystem may still finish after a fatal Run; its runtime completion is discarded. M3 does not promise transactions or host-side rollback.

## M2 async capability

```ts
async function main() {
  console.log("before")
  await dou.sleep(10)
  console.log("after")
}

main()
```

`dou.sleep(milliseconds)` accepts primitive finite integer milliseconds.

```text
positive      → asynchronous timer host work
zero/negative → already-fulfilled Promise<void>
fraction      → RangeError
NaN/infinity  → RangeError
non-number    → TypeError
```

Goja owns Promise continuation semantics; Dou does not implement a second microtask queue.

## Native module model

M1 supports explicit static local TypeScript modules:

```ts
import { value } from "./value.ts"
import { value as local } from "./value.ts"
import "./setup.ts"

export const value = 42
export function run() {}
export class Service {}
```

The module path remains:

```text
explicit relative .ts imports
static complete graph
named runtime exports
acyclic dependencies
dependency-first initialization
one initialization per resolved module
complete validation before execution
```

M1 deliberately does not add Node resolution, CommonJS, `node_modules`, package metadata, default exports, dynamic import, top-level await, or bundling.

Complete graph validation happens before any module executes. M3 preserves that boundary, so an invalid program cannot start filesystem side effects from a reachable module.

## Text boundary

M3 exposes UTF-8 text, not generic bytes.

```text
host file bytes
  valid UTF-8   → JavaScript string
  invalid UTF-8 → rejected Promise(Error)
```

ECMAScript strings may contain ill-formed UTF-16. Dou validates paths and write contents before converting them to host UTF-8 so an unpaired surrogate cannot be silently replaced while crossing the boundary.

Invalid public arguments fail synchronously before Promise creation, `Ref`, goroutine start, or host I/O.

## TypeScript direction

Today:

```text
TypeScript
 ↓
Dou frontend
 └─ esbuild Transform Go API
    + Dou module processing
 ↓
Goja  ↔  Dou host runtime
```

Target direction:

```text
TypeScript
 ↓
Dou frontend
 └─ official TypeScript frontend in Go
    parse + understand/check + emit
    + Dou program semantics
 ↓
Goja  ↔  Dou host runtime
```

The temporary esbuild frontend must not become Dou's conceptual architecture.

Any JavaScript emitted internally is an implementation detail required by the current engine, not Dou's programming model and not a standalone architecture layer.

## Go underneath

Go is both implementation language and design constraint:

- direct standard-library primitives where sufficient;
- one Goja owner;
- explicit host-work lifecycle;
- goroutines for real concurrent host work;
- mutexes only around concrete shared invariants;
- errors for expected failures;
- panic only for broken internal invariants;
- interfaces only after real interchangeable behavior exists;
- no CGO requirement;
- no engine, filesystem, worker, scheduler, provider, or registry framework without a demonstrated need.

M3 uses `os.ReadFile`, `os.WriteFile`, goroutines, and the existing runtime lifecycle directly. It adds no filesystem dependency and does not change `go.mod`.

## Not Bento v2

Bento, Node, Deno, Bun, and other runtimes are useful reference material for mechanisms.

Dou does not inherit their product architecture by default.

> **Study mechanisms, not decisions.**

Compatibility may become a feature if a real need exists. It does not define Dou's native architecture.

## Current boundaries

Dou still intentionally contains no:

- Node compatibility or CommonJS;
- package manager or package resolution;
- bundling;
- binary filesystem API;
- filesystem streams, handles, append, directory, stat, watcher, or permissions APIs;
- HTTP/network API;
- `setTimeout` / `setInterval` callback timers;
- timer handles or public timer cancellation;
- top-level await;
- workers;
- engine abstraction;
- frontend registry;
- semantic TypeScript type checker.

The absence of semantic type checking remains deliberate: the current esbuild frontend performs TypeScript lowering, not a `tsc --noEmit` equivalent.

## Verify

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

CI additionally runs self-contained M1 module, M2 async, and M3 file-I/O smoke tests with external JavaScript tooling unavailable on `PATH`.

## Design documents

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — canonical design law.
- [`docs/THESIS.md`](docs/THESIS.md) — canonical product/runtime thesis.
- [`docs/milestones/M0/BDD.md`](docs/milestones/M0/BDD.md) / [`SDD.md`](docs/milestones/M0/SDD.md)
- [`docs/milestones/M1/BDD.md`](docs/milestones/M1/BDD.md) / [`SDD.md`](docs/milestones/M1/SDD.md)
- [`docs/milestones/M2/BDD.md`](docs/milestones/M2/BDD.md) / [`SDD.md`](docs/milestones/M2/SDD.md)
- [`docs/milestones/M3/BDD.md`](docs/milestones/M3/BDD.md) / [`SDD.md`](docs/milestones/M3/SDD.md)

## North star

Eventually, Dou should feel small and unsurprising:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

Those commands are product direction, not all current features.

**One runtime. One way.**
