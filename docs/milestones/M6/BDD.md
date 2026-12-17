# M6 — Binary Local I/O BDD

**Status:** Implemented; verified by milestone tests and CI before merge  
**Milestone:** M6 — Binary Local I/O  
**Depends on:** N0-N6, TS1-TS4, P0

## Goal

A Dou TypeScript program must be able to read and write arbitrary local file bytes without forcing UTF-8 conversion.

M6 adds a binary path alongside the existing text path:

```ts
const data: Uint8Array = await dou.fs.readFile(path)
await dou.fs.writeFile(path, data)
```

`readText` and `writeText` keep their existing UTF-8 contract.

## User-visible behavior

### Read arbitrary bytes

Given a file containing bytes that are not valid UTF-8, when a program calls:

```ts
const data = await dou.fs.readFile("payload.bin")
```

then:

- the promise resolves to a `Uint8Array`;
- byte order and values are preserved exactly;
- `data.length` and `data.byteLength` report the number of bytes;
- indexed reads return numbers in the range 0..255.

### Write arbitrary bytes

Given:

```ts
const data = new Uint8Array([0, 1, 127, 255])
await dou.fs.writeFile("payload.bin", data)
```

then the file contains exactly those four bytes.

### Mutation and write ownership

`Uint8Array` is mutable from TypeScript:

```ts
const data = new Uint8Array([1, 2, 3])
data[0] = 9
```

A `writeFile` call snapshots the bytes at invocation time. Mutating the runtime value after the call does not race with the Go worker and does not change the already-started write:

```ts
const pending = dou.fs.writeFile("payload.bin", data)
data[0] = 7
await pending
```

### Errors

- `readFile` and `writeFile` path arguments must be primitive strings.
- `writeFile` data must be a `Uint8Array`.
- argument contract violations throw `TypeError` synchronously.
- OS read/write failures reject the returned promise with `Error`.
- binary reads do not reject invalid UTF-8; `readText` continues to do so.

## Smallest complete M6 surface

```text
dou.fs.readFile(path: string): Promise<Uint8Array>
dou.fs.writeFile(path: string, data: Uint8Array): Promise<void>
```

M6 also implements the minimum runtime `Uint8Array` behavior required to create, inspect, mutate and round-trip byte buffers:

```text
new Uint8Array(length)
new Uint8Array(number[])
new Uint8Array(Uint8Array)
length
byteLength
numeric indexed read/write
instanceof Uint8Array
```

This does not redefine TypeScript or ECMAScript. Missing standard `Uint8Array` behavior remains a compatibility implementation gap.

## Non-goals

M6 does not add:

```text
Node Buffer
ArrayBuffer/DataView completion
other TypedArray families
streaming file I/O
file handles
stat/chmod/mkdir/remove/rename
filesystem permission policy
browser APIs
Node/Deno/Bun compatibility layers
```

Those are separate language-compatibility or host-capability work.

## How would the creators of Go do it?

Documented Go practice favors small concrete APIs and direct standard-library primitives. The host side maps directly to `os.ReadFile`, `os.WriteFile` and `[]byte`, with explicit error returns and no filesystem framework.

The Dou design inference is therefore:

```text
TypeScript Uint8Array
        ↕
Dou byte value
        ↕
Go []byte
        ↕
os.ReadFile / os.WriteFile
```

No generic byte provider, filesystem manager, engine abstraction or compatibility layer is introduced.

## Acceptance criteria

M6 is complete when:

- arbitrary binary data round-trips exactly;
- `Uint8Array` creation/indexing needed by the binary API works;
- write workers never read mutable runtime-owned byte storage;
- host I/O remains async and participates in existing runtime liveness/cancellation;
- text I/O behavior is unchanged;
- `go test ./...` passes;
- `go test -race ./...` passes;
- `CGO_ENABLED=0 go build ./cmd/dou` passes;
- CI executes a binary file round-trip smoke test.
