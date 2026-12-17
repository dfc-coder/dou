# M9 — Runtime Hardening BDD

**Status:** Implemented on `feat/m9-runtime-hardening`; verification required before integration.

## Goal

Make the existing M7/M8 HTTP runtime safe under ordinary production pressure without changing Dou's language thesis or introducing a framework.

## Inbound HTTP behavior

`dou.http.serve(address, handler, options?)` supports explicit bounded server policy:

```ts
{
  maxBodyBytes?: number
  maxHeaderBytes?: number
  readHeaderTimeoutMs?: number
  readTimeoutMs?: number
  writeTimeoutMs?: number
  idleTimeoutMs?: number
  requestTimeoutMs?: number
  shutdownTimeoutMs?: number
  maxConcurrentRequests?: number
}
```

Defaults are finite and production-oriented:

- request body: 1 MiB
- headers: 16 KiB
- read-header timeout: 5 s
- read timeout: 30 s
- write timeout: 30 s
- idle timeout: 65 s
- handler/request timeout: 30 s
- graceful shutdown timeout: 10 s
- concurrent admitted requests: 1024

Oversized bodies receive `413 Payload Too Large` before a TypeScript request object is materialized.

When the admitted-request budget is exhausted, the server returns `503 Service Unavailable` with `Retry-After: 1` instead of allowing unbounded request work to accumulate behind the single Dou execution owner.

A handler that exceeds `requestTimeoutMs` receives a client-visible `504 Gateway Timeout`. If the request has not begun executing on the Dou owner when its context expires, it is discarded before invoking TypeScript.

Handler throws, promise rejections, malformed response values, and recovered runtime-boundary panics are isolated to that request as a generic `500` response.

## Outbound HTTP behavior

`dou.http.request(url, options?)` supports:

```ts
{
  timeoutMs?: number
  maxResponseBodyBytes?: number
}
```

Defaults:

- timeout: 30 s
- maximum buffered response body: 4 MiB

Timeouts and fatal runtime shutdown cancel the underlying Go request context. Responses larger than the configured maximum reject the returned Promise rather than growing memory without a bound.

The native client uses one shared Go transport with connection pooling rather than creating a new transport per call.

## Shutdown

`server.close()` uses graceful `http.Server.Shutdown` with the configured shutdown deadline. When the deadline expires, Dou force-closes the server and resolves the close operation after resources are released.

Fatal runtime shutdown still closes listeners immediately through the host lifecycle.

## Acceptance

M9 is accepted when:

1. existing M7/M8/P1 HTTP behavior remains green;
2. oversized inbound bodies produce 413;
3. oversized outbound responses reject;
4. outbound timeout cancels promptly;
5. slow handlers produce 504;
6. invalid hardening options are rejected synchronously;
7. tests, race detector and pure-Go build pass;
8. the B0 benchmark harness remains usable so hardening regressions can be measured rather than guessed.

## Non-goals

M9 does not add a routing framework, Node compatibility, browser `fetch`, TLS certificate provisioning, streaming bodies, `AbortSignal`, multi-runtime workers, or a sandbox.
