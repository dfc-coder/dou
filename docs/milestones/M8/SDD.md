# M8 — Inbound HTTP and Long-Lived Runtime SDD

**Status:** Implemented; verified by milestone tests and CI before merge  
**Governed by:** `docs/DESIGN-LAW.md`

## 1. Required behavior

M8 adds one concrete server capability to the existing `dou.http` host surface:

```text
dou.http.serve
```

The server must integrate with the existing single-owner runtime, Promise machinery, host task queue, byte value and liveness references.

## 2. How would the creators of Go do it?

Documented Go practice favors `net.Listener`, `http.Server`, explicit shutdown and goroutines at I/O boundaries.

The Dou design inference is to expose one small server handle rather than a routing framework or server abstraction hierarchy.

## 3. Public contract

```ts
type DouHttpServerRequest = {
  method: string
  url: string
  host: string
  headers: { [name: string]: string[] }
  body: Uint8Array
}

type DouHttpServerResponse = {
  status?: number
  headers?: { [name: string]: string | string[] }
  body?: string | Uint8Array
}

type DouHttpServer = {
  readonly address: string
  close(): Promise<void>
}
```

`serve` accepts a handler returning either a response value or `Promise<Response>`.

## 4. Ownership model

The Go HTTP server never executes TypeScript directly.

```text
HTTP goroutine
  read request into pure Go data
        ↓
  post host task
        ↓
Dou execution owner
  construct request NativeValue
  call TypeScript handler
  observe returned Promise if needed
  snapshot response into pure Go data
        ↓
HTTP goroutine
  write response
```

This preserves the existing rule that runtime-owned program state is executed and mutated only by the Dou owner.

## 5. Server lifecycle

Binding is synchronous because successful `serve` must return the actual listener address.

A live server owns one host liveness ref. Its `http.Server.Serve` goroutine and runtime-shutdown watcher are tracked workers.

Normal close path:

```text
server.close()
  ↓
http.Server.Shutdown
  ↓
Serve returns http.ErrServerClosed
  ↓
runtime task removes handle + unrefs server
  ↓
close Promise resolves
```

Fatal runtime path:

```text
runtime failure
  ↓
host state closes
  ↓
server watcher calls http.Server.Close
  ↓
Serve goroutine exits
  ↓
run-state waits for workers
```

## 6. Handler completion

The handler result is normalized through the existing Promise implementation. A synchronous response is treated as an already-fulfilled value. An async handler remains pending until its Promise settles.

A handler throw or rejection is observed and converted to a generic HTTP 500 response so internal program details are not exposed to clients.

## 7. Request and response bodies

Incoming request bodies are read into Go-owned `[]byte` before crossing into the runtime. The runtime converts them to `Uint8Array`.

Outgoing `Uint8Array` bodies are snapshotted on the Dou owner before the HTTP goroutine receives them. Go HTTP workers never read mutable runtime byte storage.

## 8. Header model

Headers preserve multiple values as string arrays. Response status is validated before it reaches `http.ResponseWriter`, preventing invalid TypeScript values from triggering Go `net/http` panics.

## 9. Concurrency

`net/http` may have many request goroutines concurrently. They all post work to the existing Dou host queue. TypeScript execution therefore remains serialized under the runtime's current single-owner model while network I/O remains concurrent in Go.

No scheduler framework is added.

## 10. Security

Binding authority is exactly the authority of the OS process. Dou does not add a sandbox. Handler failures return a generic body rather than leaking runtime errors.

M8 does not yet add TLS certificate management, request-size limits, server timeouts or signal policy; those belong to runtime hardening.

## 11. Definition of done

M8 is done when behavior matches `BDD.md`, async handlers execute on the runtime owner, server liveness is explicit, graceful close works, fatal shutdown terminates listeners, race tests pass, the pure-Go build remains green, and CI proves a local client/server round trip without external infrastructure.
