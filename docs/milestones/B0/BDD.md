# B0 — Runtime Benchmark Baseline BDD

**Status:** Implemented; performance results are environment-specific  
**Depends on:** P1 Practical Web Core

## Goal

Before M9 hardening, Dou needs a repeatable benchmark baseline that can reveal whether the current HTTP/runtime architecture contains structural bottlenecks.

B0 must compare framework-free runtime APIs rather than web frameworks:

```text
Dou   dou.http.serve
Node  node:http
Deno  Deno.serve
Bun   Bun.serve
```

## Required workloads

### A. Hello

```text
GET /
→ 200 "hello"
```

This primarily measures HTTP transport, runtime crossing, handler execution and response conversion.

### B. JSON

```text
POST /echo
JSON request
→ decode/read body
→ JSON.parse
→ small object mutation
→ JSON.stringify
→ JSON response
```

This exercises P1 and exposes conversion/allocation costs hidden by a hello-world benchmark.

### C. Async outbound I/O

```text
GET /user
→ runtime-native outbound HTTP
→ local Go upstream
→ JSON parse/stringify
→ response
```

This exercises host work, Promise/continuation scheduling and the inbound/outbound HTTP boundary without depending on the public internet.

## Required metrics

For each runtime/workload/concurrency point B0 records:

```text
requests
successful requests
errors
requests/second
p50 latency
p95 latency
p99 latency
p99.9 latency
maximum latency
startup time
idle RSS
RSS after load
peak RSS when Linux exposes it
```

The complete server session also records process CPU time when available.

## Concurrency curve

The harness accepts an explicit concurrency matrix. The recommended local baseline is:

```text
1
16
64
256
```

This is more useful than publishing one peak throughput number because it shows where queueing and tail latency begin to deteriorate.

## Reproducibility

The JSON report records:

```text
Dou commit
OS / architecture
CPU count and model when Linux exposes it
system memory when Linux exposes it
Go version
Node / Deno / Bun versions when installed
benchmark duration / warmup / concurrency
```

Missing optional runtimes are skipped explicitly rather than silently replaced.

## Correctness before measurement

Every server must pass a functional probe for its workload before warmup begins. A server that returns the wrong status/body is not benchmarked.

## CI behavior

CI may run a very short Dou-only B0 smoke to prove that:

```text
benchmark harness builds
hello workload runs
JSON workload runs
async workload runs
JSON report is produced
```

CI performance numbers are not a release gate and are not suitable for public runtime-performance claims.

## Acceptance criteria

B0 is complete when:

- one stdlib-only Go harness drives all runtimes;
- Dou/Node/Deno/Bun have framework-free fixtures for all three workloads;
- the same HTTP load generator is used for every runtime;
- functional probes run before measurement;
- latency percentiles and throughput are emitted;
- Linux memory metrics are captured when available;
- machine/runtime metadata is stored in JSON;
- the benchmark does not depend on the public internet;
- `go test ./...` and `go test -race ./...` remain green;
- CI runs a non-performance-gating Dou benchmark smoke.
