# Dou

> TypeScript, with Go underneath.

Dou is a TypeScript-native runtime written in Go.

It explores one question:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

Dou deliberately favors simplicity, explicitness, composition and one obvious way to do things.

## Thesis

TypeScript is Dou's native source language.

Dou is not a JavaScript runtime with TypeScript added as an optional preprocessing step. A Dou program enters the runtime as TypeScript, is understood by a Go-native TypeScript frontend, and is only then lowered to JavaScript for execution by Goja.

```text
TypeScript source
      │
      ▼
Dou TypeScript frontend
  parse + validate + understand
      │
      ▼
JavaScript execution form
      │
      ▼
Goja
      │
      ▼
Dou runtime
  modules · concurrency · I/O · stdlib · lifecycle
      │
      ▼
Go
```

The JavaScript produced between the frontend and Goja is an internal execution representation. It is not Dou's programming model.

Goja provides JavaScript language semantics. Dou defines the TypeScript platform around it.

## What native TypeScript means

For Dou, "native TypeScript" means:

- `.ts` is the primary program format, not an optional mode.
- TypeScript syntax is parsed and validated inside the Dou toolchain.
- The TypeScript frontend is implemented in Go and ships with Dou.
- Running a TypeScript program requires no Node.js, npm, `tsc`, or external JavaScript toolchain.
- Dou owns the path from TypeScript source to execution.
- Lowering to JavaScript is an implementation detail required by Goja, not a user-facing compilation workflow.

Native TypeScript does **not** mean that Goja executes TypeScript syntax directly, nor that Dou must preserve runtime types that TypeScript itself erases.

Type information may later be used where it creates clear runtime value, but that is not required for Dou to be TypeScript-native.

## Go underneath

Go is not only Dou's implementation language. Its design philosophy constrains the runtime.

- one runtime
- one native module model
- one dependency model
- one concurrency model
- explicit dependencies
- small orthogonal APIs
- a small standard library
- simple distribution
- boring tooling

The runtime, platform APIs, scheduling, I/O, tooling and distribution belong to Go.

## One obvious way

Dou should not inherit every historical JavaScript convention merely because it exists.

Native Dou code should have one preferred way to import code, declare dependencies, perform concurrency, run tests and build programs.

Compatibility may be added where it provides substantial value, but compatibility must not define Dou's architecture.

## Non-goals

Dou is not:

- Node rewritten in Go
- Bun rewritten in Go
- a Node compatibility project
- a new JavaScript engine
- a collection of interchangeable JavaScript backends
- an attempt to support every historical JavaScript module or package convention

Goja is Dou's JavaScript engine. There is no engine selection layer in the native architecture.

## Design test

Every new capability must answer:

1. Does this make Dou meaningfully more capable?
2. Does it introduce a second way to do something Dou already supports?
3. Does this responsibility belong to TypeScript, Goja, or Dou?
4. Can the complete execution path still be explained simply?

If the added complexity is larger than the capability it enables, it does not belong in Dou.

## First proof

The first proof of the thesis is intentionally small:

```bash
dou run main.ts
```

```ts
const name: string = "world"
console.log(`hello ${name}`)
```

Expected output:

```text
hello world
```

For this to count as a proof of Dou's thesis, the path must be:

```text
main.ts
  ↓
Go-native TypeScript frontend
  ↓
JavaScript
  ↓
Goja
  ↓
Dou runtime
  ↓
stdout
```

The first proof intentionally excludes Node compatibility, npm, HTTP, filesystem APIs, timers, workers, AOT, bundling, package management and alternate JavaScript engines.

## North star

A Dou program should feel unsurprising:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

Dependencies should be visible.

APIs should compose.

Distribution should be boring.

The architecture should be understandable.

**One runtime. One way.**
