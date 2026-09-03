# Dou

> **TypeScript, with Go underneath.**  
> **One runtime. One way.**

Dou is a **TypeScript-native runtime written in Go**.

It explores one question:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

The architectural north star is literal:

```text
TypeScript
   ↓
Dou
   ↓
Go
```

JavaScript generation and JavaScript engines are not part of the canonical execution architecture. The current Goja/esbuild path is bootstrap implementation debt being removed on `feat/native-typescript-core`.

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

M0-M5 product behavior exists on the bootstrap runtime.

The native TypeScript replacement is active on `feat/native-typescript-core`:

```text
N0  canonical native-TypeScript invariant     DONE
N1  native synchronous execution              DONE
N2  native modules                            DONE
N3  native runtime semantics                  DONE
N4  native async                              NEXT
N5  host parity / M0-M5 parity               PENDING
N6  remove JavaScript dependencies            PENDING
```

The branch already executes TypeScript directly through Dou-owned syntax, instructions, values, functions, lexical closures, modules, arrays/objects and synchronous error semantics. It does not use generated JavaScript or Goja on that native path.

The branch is intentionally not merge-ready until native M0-M5 parity is complete and the bootstrap JavaScript dependencies are deleted.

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

The native-core transition does not expand this product target. It corrects the execution foundation before the capability roadmap continues.

After native M0-M5 parity and JavaScript-dependency removal, the capability roadmap resumes with binary local I/O, outbound HTTP/HTTPS, inbound HTTP/long-lived runtime, hardening, and the Initial Public Runtime.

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

Canonical target:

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

Dou owns the language execution path and host boundary.

The transition branch currently keeps the old Goja/esbuild path only so accepted behavior remains executable while the replacement reaches parity. There is no engine abstraction, runtime selector, or supported dual-engine architecture.

## Native TypeScript direction

TypeScript is the executable language of Dou, not merely source for JavaScript generation.

```text
TypeScript source
      ↓
Dou native syntax model
      ↓
Dou executable representation
      ↓
Dou runtime
      ↓
Go / OS
```

Dou does not require generated JavaScript, a JavaScript parser, or a JavaScript engine in its canonical runtime architecture.

Type annotations remain available to Dou, but the native transition does not silently redefine TypeScript behavior or turn annotations into a new language contract. Semantic tightening or optimization based on types requires a later explicit design decision.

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

The module contract remains:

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

## Text boundary

The current public filesystem surface exposes UTF-8 text, not generic bytes.

```text
host file bytes
  valid UTF-8   → TypeScript string
  invalid UTF-8 → rejected asynchronous operation
```

Binary data remains a later capability milestone.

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

## Not Bento v2

Bento, Node, Deno, Bun, V8, Goja and other runtimes or engines are useful reference material for mechanisms.

Dou does not inherit their product architecture by default.

> **Study mechanisms, not decisions.**

Compatibility may become a feature if a real need exists. It does not define Dou's native architecture.

## Current boundaries

Dou intentionally does not add capability merely because a neighboring runtime has it. The native transition specifically does not introduce:

- binary filesystem APIs before the binary-I/O milestone;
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

CI also runs self-contained M0-M5 bootstrap smoke tests while the native replacement is under construction. Native transition tests independently prove the JavaScript-free execution path.

## Design documents

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — canonical design law.
- [`docs/THESIS.md`](docs/THESIS.md) — canonical product/runtime thesis and roadmap.
- [`docs/NATIVE-TYPESCRIPT-TRANSITION.md`](docs/NATIVE-TYPESCRIPT-TRANSITION.md) — active bootstrap-removal plan.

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
