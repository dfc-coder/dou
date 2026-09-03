# Dou

> **TypeScript, with Go underneath.**  
> **One runtime. One way.**

Dou is a **TypeScript-native runtime written in Go**.

```text
TypeScript source
      ↓
Microsoft native TypeScript frontend
      ↓
Dou lowering
      ↓
Dou executable program
      ↓
Dou runtime
      ↓
Go / OS
```

Dou does **not** transpile TypeScript to JavaScript for execution and does not use a JavaScript engine.

## Language contract

TypeScript is the language contract. Dou does not define a deliberate TypeScript subset.

> Valid TypeScript that Dou cannot yet execute is an implementation gap, not an intentional language restriction.

The Microsoft native TypeScript compiler is the syntax authority. Dou owns lowering and execution. During the current frontend transition, the official compiler API validates the complete program while the remaining bootstrap lowering parser is replaced incrementally by the official AST/program bridge.

The pinned Microsoft revision is defined in `internal/frontend/typescript_api.go`.

No JavaScript emit is requested.

## Current execution capabilities

The native runtime currently includes:

```text
modules
functions / closures
classes used by the accepted runtime contract
arrays / objects
a native Promise implementation
async / await
top-level await
async module evaluation
dou.sleep
dou.fs.readText / writeText
dou.args
dou.env.get
```

Top-level await is supported directly by the Dou module evaluator:

```ts
import { read } from "./reader.ts"

console.log(await read("./input.txt"))
```

A dependency that suspends during module evaluation completes before its importer is evaluated.

## Native TypeScript frontend

Development currently uses Microsoft's native `tsc --api --async` JSON-RPC endpoint. The compiler process parses TypeScript; it does not execute the user's program.

Install the pinned native frontend:

```bash
GOTOOLCHAIN=auto go install github.com/microsoft/TypeScript/tsc/cmd/tsc@cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0
export DOU_TYPESCRIPT_COMPILER="$(go env GOPATH)/bin/tsc"
```

Then build and run Dou:

```bash
go build -o dou ./cmd/dou
./dou run main.ts
```

The environment variable is explicit so Dou never accidentally executes a JavaScript `tsc` shim found on `PATH`.

## Why an external native frontend today?

Microsoft's Go implementation owns the TypeScript grammar and checker, but its direct Go packages remain internal/unstable. The native compiler already exposes the same functionality through an API process.

This gives Dou the correct responsibility split today:

```text
Microsoft
  TypeScript grammar / diagnostics / program information

Dou
  lowering / module evaluation / values / async / host APIs / execution
```

When the upstream Go API becomes directly embeddable, `internal/frontend` can switch from IPC to in-process calls without changing the runtime architecture.

## Current compatibility status

The compatibility target is complete support for the TypeScript version Dou declares. The target and current implementation are intentionally distinguished.

The official frontend can already parse the full language. Dou's executable lowering still has known bootstrap-era gaps such as some import forms and runtime constructs. Those are tracked as lowering gaps and are not permanent language-policy restrictions.

Semantic type-check rejection is also separate from syntax compatibility. Dou currently asks the official frontend for syntactic diagnostics; annotations do not automatically become runtime assertions.

## Host surface

```text
dou
├── args: string[]
├── env
│   └── get(name: string): string | undefined
├── sleep(milliseconds: number): Promise<void>
└── fs
    ├── readText(path: string): Promise<string>
    └── writeText(path: string, text: string): Promise<void>
```

The canonical declaration is `types/dou.d.ts`.

## Architecture invariants

Dou has no:

```text
JavaScript execution intermediate
Goja / V8 / QuickJS
Node runtime dependency
engine selector
JavaScript fallback
CGO requirement
```

The Microsoft native TypeScript frontend is not an execution backend. It only understands the language and returns compiler information to Dou.

## Process authority

A Dou program has the authority of the OS process that executes it.

```text
OS user / container / service account
              ↓
         Dou process
              ↓
      TypeScript program
```

Dou does not claim to safely execute untrusted TypeScript code. Use external isolation when reduced authority is required.

## Canonical documentation

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — how Dou is designed.
- [`docs/THESIS.md`](docs/THESIS.md) — what Dou is and the TypeScript compatibility invariant.
- [`docs/NATIVE-TYPESCRIPT-TRANSITION.md`](docs/NATIVE-TYPESCRIPT-TRANSITION.md) — JavaScript-runtime removal record.
- [`docs/N6-NATIVE-RUNTIME-CUTOVER.md`](docs/N6-NATIVE-RUNTIME-CUTOVER.md) — N6 cutover record.

## Verify

With `DOU_TYPESCRIPT_COMPILER` configured:

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build -o dou ./cmd/dou
```

CI installs the exact pinned Microsoft native TypeScript compiler, rejects JavaScript execution dependencies, and runs module, async, top-level-await, filesystem and invocation-context smoke tests.

## Roadmap

```text
N0-N6  native runtime correction              DONE
TS     official frontend / compatibility      ACTIVE
M6     binary data through local I/O
M7     outbound HTTP/HTTPS
M8     inbound HTTP and long-lived runtime
M9     runtime hardening
M10    Initial Public Runtime
```

## North star

```text
write TypeScript
      ↓
Dou runs TypeScript
```

**One runtime. One way.**
