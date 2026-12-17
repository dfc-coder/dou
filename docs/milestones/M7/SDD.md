# M7 — Outbound HTTP/HTTPS SDD

**Status:** Implemented; verified by milestone tests and CI before merge  
**Governed by:** `docs/DESIGN-LAW.md`

## 1. Required behavior

M7 adds one native outbound HTTP capability:

```text
dou.http.request
```

It must reuse the existing Promise, host-worker, byte-value and run-liveness mechanisms.

## 2. How would the creators of Go do it?

Documented Go practice favors `net/http`, goroutines for blocking host work, explicit data ownership and ordinary errors.

Dou therefore does not introduce an HTTP engine, provider, request manager or browser compatibility layer. It maps a small Dou request snapshot directly to `net/http`.

## 3. Public contract

```ts
type DouHttpRequestOptions = {
  method?: string
  headers?: { [name: string]: string | string[] }
  body?: string | Uint8Array
}

type DouHttpResponse = {
  status: number
  headers: { [name: string]: string[] }
  body: Uint8Array
}
```

## 4. Execution path

```text
TypeScript call
    ↓
validate + snapshot runtime values
    ↓
host.ref()
    ↓
Go worker goroutine
    ↓
net/http
    ↓
status + copied headers + []byte
    ↓
host task queue
    ↓
Dou execution owner
    ↓
resolve/reject native Promise
```

No runtime-owned `NativeValue` is read or mutated by the network worker.

## 5. Body ownership

Strings are converted to a Go byte slice before worker execution. `Uint8Array` uses the existing M6 snapshot helper.

Response bytes returned by `io.ReadAll` are transferred to the runtime task and become the storage of the resulting Dou `Uint8Array`.

## 6. Headers

Headers are snapshotted into `http.Header` before worker execution. Multiple values are preserved. Response headers are exposed as `string[]` so repeated headers are not silently collapsed.

## 7. Errors

```text
bad runtime argument type → TypeError
network/protocol/TLS/read failure → rejected Promise<Error>
HTTP 4xx/5xx → ordinary resolved response
broken runtime invariant → panic
```

## 8. Concurrency and lifecycle

Every live outbound request owns one host ref and one tracked worker. Completion posts back to the existing runtime queue. The runtime remains alive until the request settles.

Fatal runtime shutdown closes the shared host state; workers that can still finish are joined by the existing run-state lifecycle.

## 9. Security

M7 gives the TypeScript program the same outbound network authority as the OS process. It is not a sandbox boundary. Container, user, firewall and network policy remain the authority boundary.

## 10. Deferred work

M7 intentionally defers streaming bodies, cancellation/abort, timeouts, retry policy, proxy configuration and transport tuning to later capability/hardening work.

## 11. Definition of done

M7 is done when behavior matches `BDD.md`, the canonical declarations expose only the implemented surface, tests cover binary request/response behavior and ownership, race tests pass, and the pure-Go build remains green.
