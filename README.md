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

Dou does not define JavaScript, a JavaScript engine, or generated JavaScript as part of its canonical execution model.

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

## Current state

M0-M5 established the current product behavior:

```text
M0  dou run and runtime core
M1  local TypeScript module composition
M2  asynchronous host execution
M3  UTF-8 text filesystem I/O
M4  TypeScript public program contract
M5  program arguments and environment lookup
```

That behavior was bootstrapped with:

```text
TypeScript
   ↓
esbuild
   ↓
JavaScript
   ↓
Goja
```

The clarified Dou thesis requires that bootstrap execution core to be removed.

The transition target is:

```text
TypeScript source
      ↓
Dou native frontend
      ↓
Dou executable program
      ↓
Dou native runtime
      ↓
Go / operating system
```

The product is not being restarted. The CLI, module policy, host APIs, run lifecycle, process authority and end-to-end behavior remain the migration contract.

See [`docs/NATIVE-TYPESCRIPT-TRANSITION.md`](docs/NATIVE-TYPESCRIPT-TRANSITION.md).

## Native host surface

The current public contract is:

```text
console.log(...values)

dou
├── args: string[]
├── env
│   └── get(name)
├── sleep(milliseconds)
└── fs
    ├── readText(path)
    └── writeText(path, text)
```

The canonical TypeScript declaration is [`types/dou.d.ts`](types/dou.d.ts).

Example:

```ts
async function main() {
  const input = await dou.fs.readText("./input.txt")
  await dou.fs.writeText("./output.txt", input)
  console.log(input)
}

main()
```

## Native module model

Dou keeps one explicit local module model:

```ts
import { value } from "./value.ts"
import { value as local } from "./value.ts"
import "./setup.ts"

export const value = 42
export function run() {}
export class Service {}
```

The product rules remain:

```text
explicit relative .ts imports
static complete graph
named runtime exports
acyclic dependencies
dependency-first initialization
one initialization per resolved module
complete validation before execution
```

Node resolution, CommonJS, `node_modules`, package search, default exports, dynamic import, top-level await and bundling are not part of the current native model.

## Runtime ownership

The canonical rule is no longer "one Goja owner". It is engine-independent:

> **Dou program execution has explicit ownership; host work may run concurrently in Go and returns through the runtime boundary.**

```text
Dou execution owner
       │
       ├── program execution
       ├── async continuations
       └── runtime state

Go worker goroutine
       │
       ├── filesystem / timer / network work
       └── post result
                │
                ▼
         Dou execution owner
```

Existing `Post`, `Ref`, `Unref`, run-state publication gating and worker lifecycle are retained only where they solve this native runtime problem.

## Process authority

A Dou program has the authority of the operating-system process that launches it, like a Go program.

```text
OS user / container / service account
              ↓
         Dou process
              ↓
      TypeScript program
```

Dou does not currently insert a permission layer or sandbox between the process and the program.

## Native-core transition

Feature development pauses after the M5 bootstrap capability until the native runtime regains M0-M5 parity.

Internal transition checkpoints:

```text
N0  canonical native-TypeScript invariant
N1  native synchronous execution proof
N2  native modules
N3  native values / functions / runtime errors
N4  native Promise / async / await
N5  reconnect host APIs and regain M0-M5 parity
N6  remove JavaScript execution dependencies
```

These are migration checkpoints, not public product milestones.

The transition is complete only when:

```text
M0-M5 accepted behavior is green
no generated JavaScript is required
no JavaScript AST is required for execution
no JavaScript engine is required
Goja is removed
esbuild is removed
tdewolff JavaScript parser is removed
CGO_ENABLED=0 go build ./cmd/dou succeeds
```

After that, the Initial Runtime roadmap resumes:

```text
M6   binary local I/O
M7   outbound HTTP/HTTPS
M8   inbound HTTP / long-lived runtime
M9   runtime hardening
M10  initial public runtime
```

## Go underneath

Go is both implementation language and design constraint:

- standard-library primitives where sufficient;
- direct ownership and lifecycle;
- goroutines for real concurrent host work;
- small concrete data structures;
- errors for expected failures;
- panic only for broken internal invariants;
- interfaces only after real interchangeable behavior exists;
- no CGO requirement;
- no engine, backend, provider, scheduler or registry framework without a demonstrated need.

> **Study mechanisms, not decisions.**

## Verify

Current bootstrap tests remain the behavioral baseline while the native transition is in progress:

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

The transition branch must not merge until those accepted behaviors are restored on the native path and the JavaScript execution dependencies are removed.

## North star

Eventually Dou should remain small and unsurprising:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

**One runtime. One way.**
