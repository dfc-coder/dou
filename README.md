# Dou

> **TypeScript, with Go underneath.**  
> **One runtime. One way.**

Dou is a **TypeScript-first** runtime written in Go, with Goja as its single JavaScript engine.

It explores one question:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

Dou favors simplicity, explicitness, composition, small APIs, and one obvious native path.

## Canonical documentation

Dou has one documentation hierarchy:

```text
docs/DESIGN-LAW.md
      │
      │ how we design
      ▼
docs/THESIS.md
      │
      │ what we build and the roadmap
      ▼
docs/milestones/Mx/BDD.md
      │
      │ behavior and acceptance criteria
      ▼
docs/milestones/Mx/SDD.md
      │
      │ approved technical design
      ▼
code + tests
```

[`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) is normative for **how** Dou is designed.

[`docs/THESIS.md`](docs/THESIS.md) is canonical for **what** Dou is, what it is not, and the M0 → Mn roadmap.

Every BDD and SDD must explicitly answer:

> **How would the creators of Go do it?**

A milestone is not ready for implementation until its BDD and SDD have been reviewed and accepted.

## Status

M2 adds Dou's first public asynchronous host capability on top of the M0 runtime core and M1 module model:

```ts
async function main() {
  console.log("before")
  await dou.sleep(10)
  console.log("after")
}

main()
```

The runtime path remains deliberately small:

```text
TypeScript
   ↓
dou.sleep(positive integer milliseconds)
   ↓
Goja Promise on the owner
   ↓
Ref
   ↓
Go time.Timer outside Goja
   ↓
Post
   ↓
resolve Promise on owner
   ↓
Unref
```

M2 does not add a second scheduler, event loop, Promise queue, callback-timer API, timer registry, or public cancellation system.

M1 provides static local TypeScript module composition:

```text
main.ts
  │
  ├── import "./setup.ts"
  └── import { add } from "./math.ts"
             │
             ▼
      complete module graph
             │
             ▼
       validate + order
             │
             ▼
      compile all wrappers
             │
             ▼
       Dou owner loop
             │
             ▼
           Goja
```

The native module path remains:

```text
explicit relative .ts imports
static graph
named runtime exports
acyclic dependencies
dependency-first initialization
one initialization per resolved module
complete validation before execution
```

JavaScript remains an internal execution representation. It is not Dou's programming model.

## Run an asynchronous TypeScript program

```bash
go build ./cmd/dou

cat > main.ts <<'TS'
async function main() {
  console.log("before")
  await dou.sleep(10)
  console.log("after")
}

main()
TS

./dou run main.ts
```

Expected output:

```text
before
after
```

`dou.sleep(milliseconds)` accepts finite integer millisecond values. Positive durations perform real asynchronous host work. Zero and negative integer durations return an already-fulfilled `Promise<void>` without starting a timer or acquiring runtime liveness.

Fractional values, `NaN`, infinity, non-number values, and positive durations that cannot fit in Go's `time.Duration` are rejected synchronously.

## Run a multi-module program

```bash
go build ./cmd/dou

cat > math.ts <<'TS'
export function add(a: number, b: number) {
  return a + b
}
TS

cat > main.ts <<'TS'
import { add } from "./math.ts"
console.log(add(20, 22))
TS

./dou run main.ts
```

Expected output:

```text
42
```

## Native module model

M1 supports:

```ts
import { value } from "./value.ts"
import { value as local } from "./value.ts"
import "./setup.ts"

export const value = 42
export function run() {}
export class Service {}
```

M1 deliberately rejects:

```text
imports without an explicit .ts extension
bare package imports
absolute imports
Node/node_modules/package.json resolution
CommonJS
default imports and exports
namespace imports
re-exports
export let / export var
dynamic import()
top-level await
module cycles
bundling
```

The complete reachable graph is resolved, transformed, validated, and linked before any module executes. All generated wrappers are then compiled before the runtime owner executes the first module.

## Runtime ownership

A `goja.Runtime` has one logical owner. Go work may be concurrent, but workers never call Goja directly.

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

The runtime uses three lifecycle primitives established in M0:

- `Ref`: keep the runtime alive while host work is outstanding;
- `Post`: enqueue completion work for the Goja owner;
- `Unref`: release liveness after the completion has been delivered.

M2 exercises those primitives through a public API rather than introducing a parallel async architecture. Goja still owns Promise job semantics; Dou does not implement a second microtask queue.

## TypeScript direction

Today:

```text
TypeScript
 ↓
esbuild Transform in Go
 ↓
ECMAScript AST for Dou module boundaries
 ↓
private in-memory Dou wrappers
 ↓
Goja
```

Target:

```text
TypeScript
 ↓
official TypeScript frontend in Go
parse + check + emit
 ↓
Dou runtime
 ↓
Goja
```

The temporary esbuild frontend makes Dou **TypeScript-first**, not yet TypeScript-native in the strong sense. Dou does not build its own TypeScript compiler and does not require Node.js, npm, `tsc`, or an external esbuild executable at runtime.

## Go underneath

Go is both the implementation language and a design constraint:

- one JavaScript engine: Goja;
- one owner for each VM;
- explicit source dependencies;
- acyclic dependency order;
- ordinary Go data structures for module graph construction;
- direct standard-library timer primitives for M2;
- explicit errors for expected failures;
- small orthogonal APIs;
- standard Go build and test tooling;
- no CGO requirement;
- no engine, resolver, loader, timer, scheduler, or module registry framework.

## Not Bento v2

Bento and other runtimes are useful reference material for mechanisms.

Dou does not inherit Node compatibility, CommonJS, engine abstraction, package resolution, web timers, or module semantics merely because another runtime implements them.

> Study mechanisms, not decisions.

## Current boundaries

Dou still intentionally contains no:

- Node compatibility;
- CommonJS;
- package manager;
- package resolution;
- bundling;
- public filesystem/network/HTTP APIs;
- `setTimeout` / `setInterval` callback timers;
- timer handles or public timer cancellation;
- top-level await;
- workers;
- engine abstraction;
- frontend registry;
- semantic TypeScript type checker.

The absence of semantic type checking remains deliberate: esbuild performs TypeScript syntax lowering, not a `tsc --noEmit` equivalent.

## Verify

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

## Design documents

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — canonical law for how Dou is designed.
- [`docs/THESIS.md`](docs/THESIS.md) — canonical product/runtime thesis and roadmap.
- [`docs/milestones/M0/BDD.md`](docs/milestones/M0/BDD.md) — accepted M0 behavior.
- [`docs/milestones/M0/SDD.md`](docs/milestones/M0/SDD.md) — M0 technical design.
- [`docs/milestones/M1/BDD.md`](docs/milestones/M1/BDD.md) — accepted M1 module behavior.
- [`docs/milestones/M1/SDD.md`](docs/milestones/M1/SDD.md) — accepted M1 technical design.
- [`docs/milestones/M2/BDD.md`](docs/milestones/M2/BDD.md) — accepted M2 async behavior.
- [`docs/milestones/M2/SDD.md`](docs/milestones/M2/SDD.md) — M2 technical design.

## North star

Eventually, the runtime should feel unsurprising:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

Those commands are direction, not all current features.

**One runtime. One way.**
