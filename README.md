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
[`docs/THESIS.md`](docs/THESIS.md) governs **what** Dou is, the Initial Runtime target, and the canonical roadmap.

Every BDD and SDD must explicitly answer:

> **How would the creators of Go do it?**

## Current status

M0-M4 are implemented.

```text
M0  TypeScript execution and runtime core
M1  local TypeScript program composition
M2  asynchronous host execution
M3  fundamental local UTF-8 text file I/O
M4  TypeScript program contract
```

The current native host surface remains deliberately small:

```text
dou
├── sleep(milliseconds)
└── fs
    ├── readText(path)
    └── writeText(path, text)
```

M4 also publishes the canonical TypeScript declaration of that native surface in `types/dou.d.ts`.

### Current example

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

## Initial Runtime target

The canonical product target is:

> **Dou Initial Runtime: un ejecutable TypeScript autocontenido capaz de ejecutar programas locales compuestos, interactuar con el host, consumir servicios externos y mantener un servicio HTTP, conservando un único modelo de ejecución, una API nativa pequeña y la autoridad normal del proceso que lo ejecuta.**

The roadmap to `v0.1.0` is fixed in [`docs/THESIS.md`](docs/THESIS.md):

```text
M0   TypeScript execution and runtime core        DONE
 ↓
M1   Local program composition                     DONE
 ↓
M2   Asynchronous host execution                   DONE
 ↓
M3   Fundamental local text I/O                    DONE
 ↓
M4   TypeScript program contract                   DONE
 ↓
M5   Invocation context
 ↓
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

The roadmap fixes the capability and order of each milestone. BDDs and SDDs derive the smallest complete behavior and implementation under the Design Law; they do not silently redefine the roadmap.

## Process authority

A Dou program is a normal user program with the authority of the operating-system process that executes it, like a Go program.

```text
OS user / container / service account
              ↓
         Dou process
              ↓
      TypeScript program
```

Dou does not insert a sandbox, permission layer, capability grant system, or reduced-authority boundary between the process and the TypeScript program.

If a native Dou API exposes an operation and the Dou process has OS authority to perform it, the TypeScript program may use that authority through the API.

Dou does not claim to safely execute untrusted TypeScript code. External isolation is required when code should run with less authority than the launching process.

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

JavaScript emitted by the frontend may exist in memory because Goja executes ECMAScript, but that emitted form is an implementation detail rather than a separate architecture layer or public contract.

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

Goja
  ECMAScript execution
  objects / functions / closures
  Promises and Promise jobs
  async continuations
  JavaScript exceptions and built-ins
```

A useful summary is:

> **Compile what can be known. Let Goja execute ECMAScript. Let Dou own the host.**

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

Dou does not pretend that every operating-system filesystem call can be cancelled. A write that already entered the host filesystem may still finish after a fatal Run; its runtime completion is discarded.

## Async capability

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

## Text boundary

M3 exposes UTF-8 text, not generic bytes.

```text
host file bytes
  valid UTF-8   → JavaScript string
  invalid UTF-8 → rejected Promise(Error)
```

ECMAScript strings may contain ill-formed UTF-16. Dou validates paths and write contents before converting them to host UTF-8 so an unpaired surrogate cannot be silently replaced while crossing the boundary.

M6 is the canonical milestone that will extend this concrete I/O capability to arbitrary binary data. Until M6 is accepted and implemented, Dou has no public binary-data contract.

## TypeScript contract and direction

M4 makes TypeScript the explicit public program contract and keeps generated JavaScript internal.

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

The temporary esbuild frontend must not become Dou's conceptual architecture. A future frontend replacement must preserve the Dou program contract rather than introduce parallel execution paths.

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

## Not Bento v2

Bento, Node, Deno, Bun, and other runtimes are useful reference material for mechanisms.

Dou does not inherit their product architecture by default.

> **Study mechanisms, not decisions.**

Compatibility may become a feature if a real need exists. It does not define Dou's native architecture.

## Current boundaries

At M4, Dou still intentionally contains no:

- invocation arguments/environment API;
- binary filesystem API or public binary-data contract;
- HTTP/network API;
- Node compatibility or CommonJS;
- package manager or package resolution;
- bundling;
- filesystem streams, handles, directory, watcher, or permissions APIs;
- `setTimeout` / `setInterval` callback timers;
- top-level await;
- workers;
- engine abstraction;
- frontend registry;
- semantic TypeScript type checker.

These are current boundaries, not an open-ended roadmap. Capabilities required for the Initial Runtime are added only in the milestone assigned to them by the Thesis.

## Verify

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

CI runs self-contained runtime smoke tests with external JavaScript tooling unavailable on `PATH`.

## Design documents

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — canonical design law.
- [`docs/THESIS.md`](docs/THESIS.md) — canonical product/runtime thesis and roadmap.
- [`docs/milestones/M0/BDD.md`](docs/milestones/M0/BDD.md) / [`SDD.md`](docs/milestones/M0/SDD.md)
- [`docs/milestones/M1/BDD.md`](docs/milestones/M1/BDD.md) / [`SDD.md`](docs/milestones/M1/SDD.md)
- [`docs/milestones/M2/BDD.md`](docs/milestones/M2/BDD.md) / [`SDD.md`](docs/milestones/M2/SDD.md)
- [`docs/milestones/M3/BDD.md`](docs/milestones/M3/BDD.md) / [`SDD.md`](docs/milestones/M3/SDD.md)
- [`docs/milestones/M4/BDD.md`](docs/milestones/M4/BDD.md) / [`SDD.md`](docs/milestones/M4/SDD.md)

## North star

Eventually, Dou should feel small and unsurprising:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

Those commands remain product direction, not all Initial Runtime requirements.

**One runtime. One way.**
