# B0 — Runtime Benchmark Baseline SDD

**Status:** Implemented  
**Governed by:** `docs/DESIGN-LAW.md`

## 1. Why B0 exists

M6-P1 established binary I/O, outbound HTTP, inbound HTTP and practical JSON/text utilities. Before M9 adds hardening and more server behavior, Dou needs measurements that separate architectural overhead from feature work.

B0 is therefore an engineering instrument, not a product benchmark claim.

## 2. Design constraints

The harness must be:

```text
framework-free on every runtime
stdlib-only in Go
local-network only
repeatable from the repository root
explicit about versions and hardware
independent from wrk/autocannon/oha installation
non-gating for absolute performance in CI
```

## 3. Architecture

```text
bench/cmd/runtimebench
        │
        ├── builds current Dou checkout
        ├── starts local Go upstream
        ├── starts one runtime server fixture
        ├── probes correctness
        ├── warms up
        ├── drives HTTP load
        ├── records latency/throughput/resources
        ├── stops server
        └── emits table + optional JSON
```

The same Go `net/http` client implementation drives Dou, Node, Deno and Bun, avoiding a different load generator per runtime.

## 4. Server fixtures

Fixtures live under:

```text
bench/servers/dou
bench/servers/node
bench/servers/deno
bench/servers/bun
```

Each runtime implements `hello`, `json` and `async` using only its native runtime HTTP surface.

The fixtures are intentionally small. They exist to expose runtime costs, not application-framework behavior.

## 5. Load generator

Each concurrency level uses a shared Go `http.Transport` configured with enough keep-alive connections for the requested concurrency.

Workers run until a common deadline. Each worker stores its latency samples locally so measurement does not serialize every request through a global latency mutex. Samples are merged and sorted after the run.

The harness reports p50, p95, p99, p99.9 and max.

## 6. Correctness probe

Startup is measured from process creation until the first workload-correct HTTP response.

The probe validates semantics, not only whether a TCP port opened:

```text
hello → exact body
json → parsed response has expected values
async → parsed upstream-derived response has expected values
```

A wrong implementation fails before performance measurement.

## 7. Async upstream

The async workload uses an HTTP server started in-process by the Go harness on `127.0.0.1:0`.

This avoids:

```text
public internet variance
DNS variability
third-party availability
rate limiting
external TLS cost
```

The benchmark still exercises each runtime's actual outbound HTTP implementation.

## 8. Resource metrics

On Linux the harness reads `/proc/<pid>/status` for:

```text
VmRSS
VmHWM
```

This provides current and peak resident memory for the server process.

After the server process exits, Go's `ProcessState` provides user + system CPU time for the complete workload session. This value includes startup, probes, warmups and all configured concurrency levels and is therefore labeled as session CPU rather than per-request CPU.

On non-Linux systems unavailable `/proc` metrics remain zero/omitted rather than changing benchmark behavior.

## 9. Startup metric

Startup includes the runtime's real path from process start to a correct response.

For Dou this intentionally includes its current native TypeScript frontend/program build startup path. B0 should measure the product users actually invoke rather than hiding compiler startup behind a preloaded benchmark process.

## 10. Fairness and limitations

All runtimes run on the same machine and are driven by the same client process. This is useful for local architecture comparisons and regressions.

It is not sufficient by itself for publication-quality network throughput because client and server compete for the same CPU and memory bandwidth. Publication-quality claims must be repeated with a dedicated load-generator machine, multiple samples and controlled CPU/power conditions.

B0 does not attempt to normalize different runtime implementation strategies such as Deno/Bun web-standard Response objects versus Node's lower-level response writer. The contract is framework-free native-runtime HTTP, not identical internal APIs.

## 11. What results should tell us

```text
hello slow
→ inspect net/http boundary, request snapshots, host queue, VM dispatch, response conversion

hello healthy + json slow
→ inspect TextDecoder, JSON bridge, object conversion and allocations

async disproportionately slow
→ inspect outbound HTTP, Promise creation/settlement, host queue wakeups and continuation scheduling

tail latency degrades early with concurrency
→ inspect single-owner queue saturation and long handler occupancy
```

This diagnostic mapping is the primary reason B0 exists before M9.

## 12. Definition of done

B0 is done when the harness, fixtures, documentation and CI smoke exist and all normal correctness/race/build checks remain green. Absolute performance numbers are deliberately not part of the definition of done.
