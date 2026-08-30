# Dou

> **TypeScript, with Go underneath.**  
> **One runtime. One way.**

Dou is a **TypeScript-first** runtime written in Go, with Goja as its single JavaScript engine.

It explores one question:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

Dou favors simplicity, explicitness, composition, small APIs, and one obvious native path.

## Canonical design law

[`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) is normative for Dou.

Every BDD, SDD, ADR, API and architectural change must be evaluated against the question:

> **¿Cómo lo harían los creadores de Go?**

The question is a design filter, not an attribution. Dou distinguishes documented Go principles from our own engineering inferences, and any deliberate deviation must be justified explicitly.

A design that does not apply the Design Law is not complete.

## Status

M0 implements the first complete vertical slice:

```text
.ts
 ↓
esbuild Transform (Go API)
 ↓
JavaScript in memory
 ↓
Dou owner loop
 ↓
Goja
 ↓
console.log
 ↓
stdout
```

The temporary esbuild frontend makes M0 **TypeScript-first**, not yet TypeScript-native in the strong sense. The target architecture is to replace the lowering implementation with the official TypeScript frontend in Go once it exposes a stable embeddable API.

JavaScript is an internal execution representation. It is not Dou's programming model.

## Run

```bash
go build ./cmd/dou

cat > main.ts <<'TS'
const name: string = "world"
console.log(`hello ${name}`)
TS

./dou run main.ts
```

Expected output:

```text
hello world
```

## M0 concurrency foundation

A `goja.Runtime` has a single logical owner. Go work may run concurrently, but workers never call Goja directly.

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

The internal runtime provides three primitives:

- `Ref`: keep the runtime alive while host work is outstanding;
- `Post`: enqueue completion work for the Goja owner;
- `Unref`: release liveness after the completion has been delivered.

Goja owns Promise job semantics. Dou does not implement a second microtask queue.

M0 does **not** expose timers, filesystem, HTTP, networking, workers, or other public async APIs yet.

## TypeScript direction

Today:

```text
TypeScript
 ↓
esbuild lowering in Go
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
Goja
```

Dou does not build its own TypeScript compiler and does not require Node.js, npm, or an external `tsc` to run M0 programs.

## Go underneath

Go is both the implementation language and a design constraint:

- one JavaScript engine: Goja;
- one owner for each VM;
- goroutines for concurrent host work;
- explicit dependencies;
- small orthogonal APIs;
- standard Go build and test tooling;
- no CGO requirement;
- no engine registry or backend selection layer.

## Not Bento v2

Bento is useful reference material for runtime mechanisms, especially host bridges and single-owner JavaScript execution.

Dou does not use Bento as a roadmap. It does not inherit Node compatibility, CommonJS, engine abstraction, AOT, or module decisions just because Bento implements them.

> Study mechanisms, not decisions.

## M0 boundaries

M0 intentionally contains no:

- Node compatibility;
- CommonJS;
- package manager;
- module resolver;
- bundling;
- public filesystem/network/HTTP APIs;
- timers;
- workers;
- engine abstraction;
- frontend registry;
- semantic TypeScript type checking.

The absence of semantic type checking in M0 is deliberate: esbuild performs syntax transformation, not a `tsc --noEmit` equivalent.

## Verify

```bash
go test ./...
go test -race ./...
go build ./cmd/dou
```

## Design documents

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — canonical design law; normative for all future design work.
- [`docs/BDD-M0.md`](docs/BDD-M0.md) — executable behavior and acceptance criteria.
- [`docs/SDD-M0.md`](docs/SDD-M0.md) — technical design and architectural decisions.

## North star

Eventually, the runtime should feel unsurprising:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

Those commands are direction, not all M0 features.

**One runtime. One way.**
