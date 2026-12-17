# M7 — Outbound HTTP/HTTPS BDD

**Status:** Implemented; verified by milestone tests and CI before merge  
**Milestone:** M7 — Outbound HTTP/HTTPS  
**Depends on:** M6

## Goal

A Dou TypeScript program must be able to make ordinary outbound HTTP and HTTPS requests without introducing browser `fetch`, Node.js, a JavaScript runtime, or an HTTP framework.

The public API is:

```ts
const response = await dou.http.request(url, options)
```

The response body is binary-first and uses the M6 `Uint8Array` value.

## User-visible behavior

### Default GET

```ts
const response = await dou.http.request("https://example.com/data")
```

uses `GET` when no method is supplied.

### Method, headers and body

```ts
const response = await dou.http.request("https://example.com/items", {
  method: "POST",
  headers: { "Content-Type": "application/octet-stream" },
  body: new Uint8Array([0, 255, 128]),
})
```

Request bodies may be primitive strings or `Uint8Array` values. Header values may be a string or `string[]`.

### Response

The promise resolves to:

```ts
{
  status: number
  headers: { [name: string]: string[] }
  body: Uint8Array
}
```

Response bytes are preserved exactly.

### Ownership

Mutable `Uint8Array` request bodies are snapshotted at invocation time. Host goroutines never read mutable runtime-owned byte storage.

### Errors

- invalid argument types throw `TypeError` synchronously;
- request construction, DNS, connection, TLS, protocol and body-read failures reject the returned promise with `Error`;
- HTTP status codes such as 404 or 500 are valid responses and do not reject by themselves.

## Smallest complete M7 surface

```text
dou.http.request(url, options?): Promise<Response>
```

No `fetch` compatibility layer is introduced.

## Non-goals

M7 does not add:

```text
browser fetch/Request/Response semantics
cookies or cookie jar
streaming request/response bodies
WebSocket
HTTP/2-specific public APIs
proxy configuration API
custom transports
abort signals
retry policy
```

These are separate capability or hardening decisions.

## How would the creators of Go do it?

Go exposes HTTP through small concrete standard-library types and explicit values. Dou follows that mechanism rather than copying a browser API.

```text
Dou request snapshot
        ↓
net/http request
        ↓
Go worker goroutine
        ↓
pure Go response bytes/headers/status
        ↓
Dou execution owner
```

The concrete Dou inference is one request function, one response shape, standard `net/http`, and existing runtime promises/liveness.

## Acceptance criteria

M7 is complete when:

- GET works;
- custom methods, headers and string/binary bodies work;
- response status, headers and arbitrary bytes are preserved;
- mutable request bytes are snapshotted before host work starts;
- network errors reject a promise rather than panic;
- host work participates in existing runtime liveness;
- `go test ./...` passes;
- `go test -race ./...` passes;
- `CGO_ENABLED=0 go build ./cmd/dou` passes.
