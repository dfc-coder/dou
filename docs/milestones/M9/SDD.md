# M9 — Runtime Hardening SDD

**Status:** Implemented on `feat/m9-runtime-hardening`; verification required before integration.  
**Governed by:** `docs/DESIGN-LAW.md`

## 1. Design rule

M9 hardens the existing Go-hosted HTTP boundary. It does not change the TypeScript execution model.

```text
network I/O       Go net/http + OS
runtime state     Dou owner only
limits/timeouts   Go boundary
language logic    TypeScript / Dou runtime
```

The design follows the same class of production controls exposed by Node, Deno and Bun: finite body/header budgets, request deadlines, idle/keep-alive policy, graceful shutdown and overload admission.

## 2. Inbound admission

Each server owns a bounded admission channel. A request must acquire one slot before its body is buffered or a task is posted to the Dou owner.

```text
net/http request
      ↓
non-blocking admission
  ├─ full → 503
  └─ accepted
        ↓
bounded body read
        ↓
Dou host task queue
        ↓
single execution owner
```

This bounds the number of HTTP goroutines that can wait on TypeScript execution and prevents unbounded pressure on the host queue.

## 3. Bounded bodies and headers

Inbound bodies use `http.MaxBytesReader`; over-limit reads are converted to 413 before runtime materialization.

`http.Server.MaxHeaderBytes` provides the header budget. `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, and `IdleTimeout` are set directly on `http.Server`.

Outbound responses use a limited reader (`limit + 1`) so over-limit detection does not require reading an arbitrarily large body.

## 4. Request deadlines

Outbound requests derive a context from the host runtime context. A per-request timeout may further restrict that context. Fatal runtime shutdown therefore still cancels all outstanding network requests.

Inbound handlers derive a context from the Go request context and optional `requestTimeoutMs`. If the deadline expires while work is still queued, the runtime task checks the context before invoking TypeScript. If execution already started, Dou does not preempt arbitrary TypeScript; the HTTP request is released and the late result is discarded through a buffered/non-blocking result channel.

This preserves the single-owner execution invariant without pretending Dou has safe arbitrary instruction preemption.

## 5. Failure isolation

The HTTP task boundary recovers Go panics and maps them to a generic 500 for that request. TypeScript throws, Promise rejection and invalid response snapshots also map to generic 500 responses. Internal details are not returned to the client.

## 6. Connection reuse

M9 uses one shared `http.Client` and cloned `http.DefaultTransport` with a larger idle connection pool. Connection pooling remains owned by Go; Dou does not implement a second networking scheduler.

## 7. Graceful shutdown

`server.close()` uses `http.Server.Shutdown` with a configured deadline. When that deadline expires, `Server.Close` force-closes remaining connections. The Promise is resolved once the close path has completed.

Fatal runtime shutdown remains stronger: the host state closes listeners directly so failed executions do not hang on graceful draining.

## 8. Defaults

```text
maxBodyBytes             1 MiB
maxHeaderBytes           16 KiB
readHeaderTimeout        5 s
readTimeout              30 s
writeTimeout             30 s
idleTimeout              65 s
requestTimeout           30 s
shutdownTimeout          10 s
maxConcurrentRequests    1024
outbound timeout         30 s
maxResponseBodyBytes     4 MiB
```

Applications can override these per server/request while invalid negative, fractional or zero-for-size values are rejected synchronously.

## 9. Remaining hardening beyond M9

M9 deliberately does not claim:

- TLS certificate/key lifecycle or automatic HTTPS serving;
- streaming request/response bodies and backpressure exposed to TypeScript;
- public cancellation/`AbortSignal` API;
- OS SIGINT/SIGTERM integration in the CLI;
- multi-runtime worker mode across CPU cores;
- sandboxing/untrusted-code isolation;
- HTTP/2/HTTP/3-specific public controls;
- load-shedding policies beyond a fixed per-server admission budget.

Those are separate product decisions and must not be smuggled into the TypeScript language contract.
