# M8 — Inbound HTTP and Long-Lived Runtime BDD

**Status:** Implemented; verified by milestone tests and CI before merge  
**Milestone:** M8 — Inbound HTTP and Long-Lived Runtime  
**Depends on:** M7

## Goal

A Dou TypeScript program must be able to bind a TCP address, serve HTTP requests through a TypeScript handler, remain alive while the server is active, and close the server explicitly.

The public API is:

```ts
const server = dou.http.serve(address, handler)
```

## User-visible behavior

### Start a server

```ts
const server = dou.http.serve("127.0.0.1:8080", request => {
  return { status: 200, body: "hello" }
})
```

Binding happens before `serve` returns. Bind failures throw `Error`.

`server.address` contains the actual bound address. This includes the OS-selected port when the program binds to port `0`.

### Request object

Handlers receive:

```ts
{
  method: string
  url: string
  host: string
  headers: { [name: string]: string[] }
  body: Uint8Array
}
```

The request body is binary-first.

### Response object

A handler returns, synchronously or asynchronously:

```ts
{
  status?: number
  headers?: { [name: string]: string | string[] }
  body?: string | Uint8Array
}
```

Defaults are status `200`, no extra headers and an empty body.

### Async handler

```ts
async function handle(request) {
  await dou.sleep(1)
  return { status: 201, body: request.body }
}
```

The HTTP request remains pending until the Dou Promise settles.

### Long-lived runtime

An active server owns runtime liveness. A program does not exit merely because top-level TypeScript evaluation has completed.

### Close

```ts
await server.close()
```

stops accepting new requests, waits for active handlers using Go's graceful server shutdown, and releases the server's runtime liveness reference.

Calling `close()` after the server has already stopped resolves successfully.

### Handler failures

A thrown or rejected handler request produces HTTP 500 with a generic body. Program error details are not sent to the client.

## Smallest complete M8 surface

```text
dou.http.serve(address, handler): Server
Server.address: string
Server.close(): Promise<void>
```

## Non-goals

M8 does not add:

```text
routing framework
middleware framework
WebSocket
TLS certificate configuration API
HTTP/2-specific server API
streaming request/response bodies
server timeout configuration
signal handling API
cluster/workers
browser/Node/Deno/Bun server compatibility
```

## How would the creators of Go do it?

Go's HTTP server is a concrete long-lived resource with explicit listening and shutdown lifecycle. Dou follows that model.

```text
net.Listener + http.Server
          ↓
Go request goroutine
          ↓
pure Go request snapshot
          ↓
Dou host task queue
          ↓
TypeScript handler on execution owner
          ↓
pure Go response snapshot
          ↓
Go response writer
```

No TypeScript handler executes on a Go HTTP goroutine. Runtime state remains owned by the Dou execution owner.

## Acceptance criteria

M8 is complete when:

- `serve` binds and returns the actual address;
- the runtime remains alive while a server is open;
- binary request and response bodies round-trip;
- synchronous and async handlers work;
- concurrent Go HTTP handlers serialize runtime execution through the existing host task queue;
- `close()` gracefully releases server liveness;
- handler failures return generic HTTP 500 responses;
- fatal runtime shutdown closes live listeners;
- `go test ./...` passes;
- `go test -race ./...` passes;
- `CGO_ENABLED=0 go build ./cmd/dou` passes;
- CI runs an HTTP client/server smoke test without external network dependency.
