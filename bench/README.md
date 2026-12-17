# Dou runtime benchmark baseline

B0 compares the framework-free HTTP path of Dou, Node, Deno and Bun with the same local client and the same three workloads.

The benchmark is diagnostic. It is not a marketing scoreboard and CI numbers are not publication-quality performance claims.

## Workloads

```text
hello
GET /
→ 200 "hello"

json
POST /echo
→ read body
→ JSON.parse
→ mutate count
→ JSON.stringify
→ 200 JSON

async
GET /user
→ outbound HTTP to an in-process Go upstream
→ parse upstream JSON
→ stringify response
→ 200 JSON
```

The server implementations are intentionally framework-free:

```text
Dou   dou.http.serve   (run with --allow-env=PORT,UPSTREAM_URL --allow-bind=127.0.0.1 --allow-net=127.0.0.1)
Node  node:http
Deno  Deno.serve
Bun   Bun.serve
```

## Metrics

For every runtime/workload/concurrency point the harness records:

```text
requests / successes / errors
requests per second
p50 / p95 / p99 / p99.9 / max latency
cold server startup time
idle RSS
RSS after load
peak RSS reported by Linux
server CPU time for the complete workload session
```

The JSON report also records commit SHA, OS/architecture, CPU count/model, system memory, Go version and available runtime versions.

## Run

From the repository root, configure the native TypeScript frontend as usual:

```bash
export DOU_TYPESCRIPT_COMPILER="$(go env GOPATH)/bin/tsc"
```

Quick Dou-only diagnostic:

```bash
go run ./bench/cmd/runtimebench \
  -runtimes dou \
  -workloads hello,json,async \
  -concurrency 1,16,64 \
  -warmup 500ms \
  -duration 2s \
  -out bench/results/dou.json
```

Cross-runtime baseline when Node, Deno and Bun are installed:

```bash
go run ./bench/cmd/runtimebench \
  -runtimes dou,node,deno,bun \
  -workloads hello,json,async \
  -concurrency 1,16,64,256 \
  -warmup 2s \
  -duration 10s \
  -out bench/results/b0.json
```

Missing optional runtimes are reported and skipped. Dou is built from the current checkout before the run.

## Interpretation

`hello` isolates most of the server path:

```text
socket → HTTP → native/language crossing → handler → response
```

`json` exercises the practical web path:

```text
HTTP body → bytes/text → JSON.parse → Dou values → JSON.stringify → HTTP response
```

`async` exercises the host queue and Promise continuation path:

```text
inbound HTTP → TS handler → outbound HTTP → Promise → host queue → TS continuation → response
```

If Dou loses heavily in `hello`, investigate the HTTP boundary, snapshots, queue and VM dispatch before blaming JSON. If `hello` is healthy but `json` falls behind, inspect P1 conversion/allocation costs. If `async` degrades disproportionately, inspect host liveness, task scheduling and Promise continuation overhead.

## Fairness rules

Use the same machine, power profile and client process for every runtime. Record exact runtime versions. Run multiple samples on otherwise idle hardware and compare distributions, not a single best result.

Do not publish GitHub Actions throughput as a definitive performance result. Shared CI hardware is useful only to prove that the benchmark harness and workloads remain executable.

The current load generator runs on the same host as the server. That makes B0 useful for architectural regression and local runtime comparison, but a publication-grade network benchmark should also be repeated with the load generator on separate hardware so the client cannot become the bottleneck.
