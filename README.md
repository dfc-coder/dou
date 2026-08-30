# Dou

> TypeScript, with Go underneath.

Dou is a native TypeScript runtime written entirely in Go, built on Goja as its single JavaScript engine.

The project follows a deliberately small set of rules:

- one runtime
- one module model
- one concurrency model
- one obvious way to do things
- explicit dependencies
- a small standard library
- boring tooling

## Thesis

Build the simplest TypeScript runtime to understand, distribute and extend, using Go underneath every platform concern.

Goja executes JavaScript. Dou defines the platform.

Every feature must answer two questions:

1. Does it make Dou more capable without introducing a second way to do the same thing?
2. Does this responsibility belong to TypeScript, the JavaScript engine, or the runtime?

## First milestone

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

The first milestone intentionally excludes modules, Node compatibility, npm, HTTP, filesystem APIs, timers, an event loop, workers, AOT, bundling and alternate JavaScript engines.
