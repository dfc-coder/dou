# Dou

> **TypeScript, with Go underneath.**  
> **One runtime. One way.**

Dou is a **TypeScript-native runtime written in Go**.

It explores one question:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

The architecture is literal:

```text
TypeScript
   ↓
Dou
   ↓
Go
```

Dou does not transpile TypeScript to JavaScript for execution and does not depend on a JavaScript engine.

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

M0-M5 behavior now runs on the native TypeScript runtime.

The bounded native-core correction is complete:

```text
N0  canonical native-TypeScript invariant     DONE
N1  native synchronous execution              DONE
N2  native modules                            DONE
N3  native runtime semantics                  DONE
N4  native async                              DONE
N5  host parity / M0-M5 parity               DONE
N6  remove JavaScript dependencies            DONE
```

The implementation now has one execution path:

```text
.ts source
   ↓
Dou TypeScript frontend
   ↓
Dou executable instructions
   ↓
Dou runtime
   ↓
Go / OS
```

There is no generated JavaScript, JavaScript AST execution model, Goja/V8/QuickJS dependency, engine selector, or JavaScript fallback.

The current public host surface remains deliberately small:

```text
dou
├── args
├── env.get(name)
├── sleep(milliseconds)
└── fs
    ├── readText(path)
    └── writeText(path, text)
```

The canonical TypeScript declaration is `types/dou.d.ts`.

### Current public example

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

## Initial Runtime target

> **Dou Initial Runtime: un ejecutable TypeScript autocontenido capaz de ejecutar programas locales compuestos, interactuar con el host, consumir servicios externos y mantener un servicio HTTP, conservando un único modelo de ejecución, una API nativa pequeña y la autoridad normal del proceso que lo ejecuta.**

With the native-core correction complete, the capability roadmap resumes with binary local I/O, outbound HTTP/HTTPS, inbound HTTP/long-lived runtime, hardening, and the Initial Public Runtime.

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

```text
                 Dou
┌─────────────────────────────────┐
│ TypeScript source               │
│       ↓                         │
│ native frontend / module model  │
│       ↓                         │
│ Dou executable instructions     │
│       ↓                         │
│ Dou runtime                     │
│       ↕                         │
│ Go host runtime                 │
└─────────────────────────────────┘
```

The CLI follows the same direct architecture:

```go
program, err := module.Build(filename)
if err != nil {
    return err
}
return runtime.Run(program, stdout, args...)
```

Dou owns both language execution and the host boundary.

## Native TypeScript

TypeScript is the executable language of Dou, not source for JavaScript generation.

Type annotations remain available to Dou, but the current runtime does not silently redefine TypeScript behavior or turn annotations into stronger runtime guarantees. Semantic type checking or optimization based on type information requires a later explicit design decision.

## Native module model

Dou supports explicit static local TypeScript modules:

```ts
import { value } from "./value.ts"
import { value as local } from "./value.ts"
import "./setup.ts"

export const value = 42
export function run() {}
export class Service {}
```

The module contract is:

```text
explicit relative .ts imports
static complete graph
named runtime exports
acyclic dependencies
dependency-first initialization
one initialization per resolved module
complete validation before execution
```

Dou does not add Node resolution, CommonJS, `node_modules`, package metadata, default exports, dynamic import, top-level await, or bundling unless a later accepted milestone explicitly requires them.

## Async and host execution

TypeScript program state has one execution owner. Real host work may run concurrently through Go primitives and returns its completion to that owner.

```text
Dou execution owner
       │
       ├── values / frames
       ├── Promise state
       ├── microtasks
       └── async continuations

Go worker goroutine
       │
       ├── filesystem / timer work
       └── post result
                │
                ▼
         Dou execution owner
```

No goroutine executes TypeScript program state directly.

## Text boundary

The current public filesystem surface exposes UTF-8 text, not generic bytes.

```text
host file bytes
  valid UTF-8   → TypeScript string
  invalid UTF-8 → rejected asynchronous operation
```

Binary data is the next capability milestone.

## Go underneath

Go is both implementation language and design constraint:

- direct standard-library primitives where sufficient;
- explicit runtime ownership;
- explicit host-work lifecycle;
- goroutines for real concurrent host work;
- mutexes only around concrete shared invariants;
- errors for expected failures;
- panic only for broken internal invariants;
- interfaces only after real interchangeable behavior exists;
- no CGO requirement;
- no engine, filesystem, worker, scheduler, provider, or registry framework without a demonstrated need.

The runtime currently has no external Go module dependencies.

## Current boundaries

Dou intentionally does not add capability merely because a neighboring runtime has it. The current architecture does not introduce:

- binary filesystem APIs before M6;
- HTTP/network APIs before their milestones;
- Node compatibility or CommonJS;
- package manager or package resolution;
- bundling;
- filesystem streams, handles, directory, watcher, or permissions frameworks;
- top-level await;
- workers;
- engine abstraction;
- frontend registry;
- JIT/AOT/LLVM/Cranelift;
- custom garbage collector;
- full TypeScript semantic checker.

## Verify

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

CI also rejects Goja/esbuild/tdewolff JavaScript-execution dependencies and runs self-contained module, async, filesystem, and invocation-context smoke tests against the compiled `dou` binary.

## Design documents

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — canonical design law.
- [`docs/THESIS.md`](docs/THESIS.md) — canonical product/runtime thesis and roadmap.
- [`docs/NATIVE-TYPESCRIPT-TRANSITION.md`](docs/NATIVE-TYPESCRIPT-TRANSITION.md) — completed native-core transition record.
- [`docs/N6-NATIVE-RUNTIME-CUTOVER.md`](docs/N6-NATIVE-RUNTIME-CUTOVER.md) — N6 cutover record.

## Roadmap

```text
M0-M5  current native runtime foundation       DONE
M6     binary data through local I/O           NEXT
M7     outbound HTTP/HTTPS
M8     inbound HTTP and long-lived runtime
M9     runtime hardening
M10    Initial Public Runtime
 ↓
Dou v0.1.0
```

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
