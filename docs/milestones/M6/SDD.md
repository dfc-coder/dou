# M6 — Binary Local I/O SDD

**Status:** Implemented; verified by milestone tests and CI before merge  
**Milestone:** M6 — Binary Local I/O

## Design summary

M6 introduces one standard TypeScript-visible byte container, `Uint8Array`, and two host operations:

```ts
dou.fs.readFile(path: string): Promise<Uint8Array>
dou.fs.writeFile(path: string, data: Uint8Array): Promise<void>
```

The canonical execution path remains unchanged:

```text
TypeScript
   ↓
Microsoft TypeScript AST
   ↓
Dou lowering
   ↓
Dou executable representation
   ↓
Dou runtime
   ↓
Go / OS
```

No JavaScript emit, JavaScript engine or alternate runtime path is introduced.

## Byte representation

The runtime adds a concrete byte-backed value:

```go
type nativeBytes struct {
    data []byte
}
```

`NativeValue` references that storage as `NativeUint8ArrayValue`.

The TypeScript-visible value is standard `Uint8Array`, not a Dou-specific `Bytes` language type. M6 implements only the `Uint8Array` behavior needed for binary local I/O and ordinary byte manipulation; broader TypedArray conformance remains compatibility work.

## Ownership

Ownership is explicit at the Go/runtime boundary.

### Read path

```text
os.ReadFile
   ↓
worker owns []byte
   ↓
host result task
   ↓
runtime takes ownership
   ↓
Uint8Array
```

`os.ReadFile` allocates the byte slice. The worker carries only pure Go data. It does not create or mutate runtime-owned TypeScript state. The posted runtime task creates the `NativeValue` and transfers the slice into `Uint8Array` ownership.

There is no extra read-side copy after `os.ReadFile`.

### Write path

```text
runtime Uint8Array
   ↓
copy at invocation boundary
   ↓
worker-owned []byte snapshot
   ↓
os.WriteFile
```

`writeFile` copies the byte slice before starting the worker. This is intentional: a TypeScript program may mutate the `Uint8Array` immediately after calling `writeFile`. The worker must never read runtime-owned mutable storage concurrently.

This creates one required write-side copy and gives the operation invocation-time snapshot semantics.

## Async lifecycle

M6 reuses the existing host async mechanism:

```text
host.ref()
worker goroutine
host task queue
Promise resolve/reject
host.unref()
```

No scheduler abstraction is added. Fatal runtime completion closes the existing host run state and waits for owned workers according to the current runtime lifecycle.

## Uint8Array runtime behavior

M6 supports:

```text
constructor with no argument
constructor from non-negative integer length
constructor from number[]
constructor from Uint8Array, copying data
length
byteLength
numeric index reads
numeric index writes
instanceof Uint8Array
string conversion compatible with comma-separated byte values
```

Indexed assignments normalize numeric values to unsigned 8-bit values. Out-of-range indexed writes are ignored. Out-of-range reads return `undefined`.

M6 does not claim full TypedArray/ArrayBuffer conformance.

## Host implementation

The filesystem implementation stays in `internal/runtime`, using only Go standard-library operations:

```text
readText   → os.ReadFile + UTF-8 validation
writeText  → os.WriteFile([]byte(text))
readFile   → os.ReadFile
writeFile  → os.WriteFile(snapshot)
```

Text and binary operations intentionally remain separate so arbitrary bytes never pass through string conversion.

## Error model

Argument errors are runtime `TypeError` values before host work starts.

OS failures reject the returned Promise with runtime `Error` values containing the operation and path context.

```text
bad argument            → TypeError
filesystem failure      → rejected Promise<Error>
broken runtime invariant → panic
```

This follows the existing ownership/error law.

## Process authority

M6 does not add a sandbox or filesystem permission model. Binary I/O has the authority of the Dou OS process, exactly like the existing text filesystem APIs.

External process/container/service-account isolation remains the authority boundary.

## Package changes

```text
internal/runtime/native_bytes.go
    native Uint8Array byte storage and indexed behavior

internal/runtime/native.go
    value integration and Uint8Array constructor/global behavior

internal/runtime/native_host.go
    readFile/writeFile host operations

types/dou.d.ts
    public TypeScript declarations

internal/runtime/native_host_test.go
    binary behavior and ownership tests

.github/workflows/ci.yml
    binary round-trip smoke test
```

No new package, manager, registry or provider is required.

## Design-law checklist

1. **Smallest complete behavior:** binary read/write plus a usable `Uint8Array` container.
2. **Simplest implementation:** direct `[]byte`, `os.ReadFile`, `os.WriteFile`.
3. **Standard Go primitives:** yes.
4. **TypeScript delegated to Microsoft:** syntax remains entirely Microsoft-owned; Dou implements runtime behavior only.
5. **New abstractions justified:** only `nativeBytes`, a concrete runtime value with real ownership semantics.
6. **One preferred native path:** yes.
7. **Failures explicit:** synchronous argument errors and asynchronous OS rejection.
8. **Panic policy:** unchanged; only internal invariants panic.
9. **Ownership/concurrency visible:** read transfer and write snapshot are explicit.
10. **State/dependencies visible:** byte storage is a concrete `[]byte`; no hidden external runtime.
11. **Native-TypeScript invariant preserved:** yes.
12. **No Dou TypeScript dialect:** public value is standard `Uint8Array`.
13. **Optimization:** read avoids unnecessary copies; write copy is required for safe ownership.
14. **Removed complexity:** no Buffer clone, no filesystem framework, no stream abstraction.

## How would the creators of Go do it?

The Go-side implementation follows the same bias as `os.ReadFile`/`os.WriteFile`: byte slices, explicit ownership, concrete functions and direct errors. The Dou inference is to expose the standard TypeScript/ECMAScript byte container at the language boundary while keeping the host implementation a small `[]byte` bridge.

## Verification

Required checks:

```bash
go test ./...
go test ./internal/runtime -run 'TestNative(Binary|WriteFile|ReadFile|Uint8Array)' -v
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

CI additionally performs a real binary file round trip and compares input/output bytes with `cmp`.
