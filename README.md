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

JavaScript is not Dou's canonical execution representation, runtime dependency, or target. The existing Goja/esbuild path is bootstrap implementation being removed on `feat/native-typescript-core` while accepted behavior remains protected by tests.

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
[`docs/THESIS.md`](docs/THESIS.md) governs **what** Dou is and the Initial Runtime target.  
[`docs/NATIVE-TYPESCRIPT-TRANSITION.md`](docs/NATIVE-TYPESCRIPT-TRANSITION.md) tracks removal of the bootstrap JavaScript core.

## Current status

M0-M5 product behavior exists on the bootstrap path. Native replacement progress is:

```text
N0  native-TypeScript invariant             DONE
N1  native synchronous execution            DONE
N2  native modules                          DONE
N3  remaining runtime semantics             NEXT
N4  native async                            PENDING
N5  host parity / M0-M5 parity             PENDING
N6  remove JavaScript dependencies          PENDING
```

The native N2 path now parses TypeScript imports/exports directly, builds and validates the module graph, executes dependency-first, initializes shared modules once, and supports the function and class-static-method behavior required by existing M1 examples. That path emits no JavaScript, parses no JavaScript AST, and invokes no JavaScript engine.

The current public host surface remains deliberately small:

```text
dou
├── args
├── env
│   └── get(name)
├── sleep(milliseconds)
└── fs
    ├── readText(path)
    └── writeText(path, text)
```

The canonical TypeScript declaration is `types/dou.d.ts`.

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

Until N5/N6 are complete, the CLI still uses the bootstrap execution core. The transition branch is intentionally not merge-ready before native M0-M5 parity exists.

## Initial Runtime target

> **Dou Initial Runtime: un ejecutable TypeScript autocontenido capaz de ejecutar programas locales compuestos, interactuar con el host, consumir servicios externos y mantener un servicio HTTP, conservando un único modelo de ejecución, una API nativa pequeña y la autoridad normal del proceso que lo ejecuta.**

Feature work beyond M5 is frozen while the native core replaces the bootstrap execution path. After native M0-M5 parity, the functional roadmap resumes with binary I/O and networking capabilities.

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

## Canonical runtime model

```text
TypeScript source
      ↓
Dou native frontend
      ↓
Dou executable program
      ↓
Dou native runtime
      ↓
Go host capabilities
      ↓
OS
```

Canonical constraints:

```text
JavaScript execution representation   no
JavaScript engine                     no
Node runtime                          no
CGO requirement                       no
multiple selectable engines           no
```

During the transition branch only, the old bootstrap and native replacement coexist mechanically. There is no engine abstraction, engine factory, engine selector, or public dual-runtime mode.

## Native module model

Dou's module policy remains:

```text
explicit relative .ts imports
static complete graph
named runtime exports
acyclic dependencies
dependency-first initialization
one initialization per resolved module
complete validation before execution
```

The native implementation now owns that policy directly from TypeScript syntax:

```text
.ts files
 ↓
frontend.ParseNative
 ↓
TypeScript import/export declarations
 ↓
module.BuildNative
 ↓
NativeProgram
 ↓
RunNative
```

No generated JavaScript wrapper participates in that native path.

Dou deliberately does not add Node resolution, CommonJS, `node_modules`, package metadata, default exports, dynamic import, top-level await, or bundling as part of this module model.

## Go underneath

Go is both implementation language and design constraint:

- direct standard-library primitives where sufficient;
- explicit execution ownership;
- goroutines for real concurrent host work;
- mutexes only around concrete shared invariants;
- errors for expected failures;
- panic only for broken internal invariants;
- interfaces only after real interchangeable behavior exists;
- no CGO requirement;
- no engine, filesystem, worker, scheduler, provider, or registry framework without a demonstrated need.

## Reference implementations

Bento, Node, Deno, Bun, V8, Goja, QuickJS, and other runtimes or engines are useful reference material for mechanisms.

Dou does not inherit their product architecture by default.

> **Study mechanisms, not decisions.**

## Verify

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

CI keeps the existing M0-M5 bootstrap smoke tests green while native replacement tests are added. At N6, CI will additionally reject the JavaScript execution dependencies themselves.

## Design documents

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — canonical design law.
- [`docs/THESIS.md`](docs/THESIS.md) — canonical product/runtime thesis.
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
