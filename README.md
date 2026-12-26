<h1 align="center">
  <img src="docs/dou_banner.webp" alt="Dou — TypeScript, with Go underneath. One runtime. One way." width="100%">
</h1>

Dou is a **TypeScript-native runtime written in Go**.

```text
TypeScript source
      ↓
Microsoft native TypeScript frontend
      ↓
official TypeScript AST
      ↓
Dou lowering
      ↓
Dou executable program
      ↓
Dou runtime
      ↓
Go / OS
```

Dou does **not** transpile TypeScript to JavaScript for execution and does not use a JavaScript engine.

## Language contract

TypeScript is the language contract. Dou does not define a deliberate TypeScript subset.

> Valid TypeScript that Dou cannot yet execute is an implementation gap, not an intentional language restriction.

The Microsoft native TypeScript compiler is the sole syntax/AST authority. Dou owns lowering and execution. The hand-written bootstrap lexer/parser has been removed from the production frontend and CI guards against its return.

The pinned Microsoft revision is defined in `internal/frontend/typescript_api.go`. No JavaScript emit is requested.

## Frontend status

```text
TS1  Official AST bridge                 DONE
TS2  Official AST lowering               DONE
TS3  Delete bootstrap parser             DONE
TS4  TypeScript compatibility baseline   DONE
P0   Practical TypeScript Core           DONE
M6   Binary Local I/O                    DONE
M7   Outbound HTTP/HTTPS                 DONE
M8   Inbound HTTP / long-lived runtime   DONE
P1   Practical Web Core                  DONE
B0   Runtime Benchmark Baseline          DONE
B2   Compact runtime architecture        ACTIVE
M9   Runtime hardening                   IMPLEMENTED
TS   Canonical + extended fixtures      PASSING
```

The executable compatibility baseline lives in `internal/compatibility/typescript_test.go`. It distinguishes supported behavior from explicit compatibility gaps. Those gaps remain part of the TypeScript target and form a continuous backlog while capability work proceeds.

P0 and P1 do not define TypeScript subsets. They add small reusable runtime capabilities needed for ordinary programs while the complete TypeScript compatibility target remains unchanged.

## Permissions

Dou now denies host authority by default; this is an incompatible change from the previous full-authority behavior. Pure computation, standard library use, console output, `dou.sleep`, `dou.args`, and local module imports remain available.

| Capability | Default | Grant example |
| --- | --- | --- |
| Read files | denied | `dou run --allow-read=./data main.ts` |
| Write files | denied | `dou run --allow-write=./out main.ts` |
| Outbound HTTP | denied | `dou run --allow-net=api.example.com:443 main.ts` |
| HTTP server bind | denied | `dou run --allow-bind=127.0.0.1:8080 main.ts` |
| Environment names | denied | `dou run --allow-env=HOME main.ts` |
| All host operations | denied | `dou run --allow-all main.ts` |

Bare `--allow-read`, `--allow-write`, `--allow-net`, and `--allow-env` grant that capability without a path, host, or name restriction. Bare `--allow-bind` grants loopback only. Grants are independent. Flags must precede the entry file; later arguments belong to `dou.args`. Filesystem grants must name existing directories; file grants are unsupported. `--module-root=DIR` selects module import root; it defaults to the entry file's directory.

A denied operation throws a catchable `PermissionDenied` error whose message names the flag that would allow it. Details that matter:

- A bare `--allow-read`/`--allow-write` (and `--allow-all`) uses plain file access with no confinement; directory grants (`--allow-read=./data`) are confined with `os.Root`, so `..` and symlinks that leave the directory fail.
- Network targets are checked against the grant before DNS resolution, and the real IP of every connection (including each redirect hop) is checked afterwards: loopback, private, link-local (cloud metadata), CGNAT and other reserved addresses are refused unless the grant names that IP or `localhost`. A bare `--allow-net` still refuses them; `--allow-all` does not check. Proxy variables from the environment are ignored.
- Module imports must stay inside the module root, including through symlinks and `node_modules` (which is never searched above the root); an import that escapes fails before any program code runs. The root is independent of `--allow-read`.
- The TypeScript compiler subprocess starts with an empty environment and the module root as its working directory.

This is an in-process policy, not an OS sandbox. `os.Root` does not stop mounts or special files and does not protect against interpreter bugs. TypeScript compiler reads are not confined and have a TOCTOU window. DNS answers are validated at connect time. Grants do not support deny rules within an allowed directory.

## Runtime limits

`dou run` accepts resource flags before the entry file (anything after the file belongs to the program): `--max-time=200ms`, `--max-heap=64MiB`, `--max-stack=100` (frames) and `--max-output=1KiB`. Exceeding time, heap or output stops the run with exit code 2 and a message naming the limit; it cannot be caught with `try/catch` or `.catch()` and does not run `finally` blocks. `--max-stack` changes the catchable JavaScript recursion limit (default 10,000 frames); stack overflow stays a `RangeError`.

Always on, without flags: a single allocation above 512 MiB (or half of `--max-heap`) throws `RangeError`, `dou.fs` reads stop at the same cap, and the runtime refuses more than 262,144 live timers, 65,536 pending host operations, 64 HTTP servers or 1,024 concurrent outgoing requests with a catchable `RangeError`.

What this is not: CPU checks are cooperative (loop back-edges and calls), so one long Go builtin such as `sort` or a regular expression is not interrupted; the heap limit is sampled, best-effort and in-process, so memory can briefly exceed it; none of this is a security boundary against a malicious program or an interpreter bug. Use a cgroup or Job Object for hard limits.

## Current execution capabilities

The native runtime currently includes:

```text
modules
functions / closures
static class methods
arrays / objects
truthiness and relational comparisons
if / else
while
classic for
break / continue
short-circuit && / ||
conditional expressions (?:)
%, ++ and -- for practical loop code
a native Promise implementation
async / await
top-level await
async module evaluation
Uint8Array byte storage
JSON.parse / JSON.stringify
TextEncoder / TextDecoder (UTF-8)
practical String routing methods
dou.sleep
dou.fs.readText / writeText
dou.fs.readFile / writeFile
dou.http.request
dou.http.serve
long-lived HTTP server liveness + graceful close
bounded HTTP request/response bodies
HTTP server/client deadlines
bounded HTTP server admission / overload shedding
shared outbound connection pooling
dou.args
dou.env.get
```

Top-level await is supported directly by the Dou module evaluator:

```ts
import { read } from "./reader.ts"

console.log(await read("./input.txt"))
```

Binary local I/O preserves arbitrary bytes without UTF-8 conversion:

```ts
const data = await dou.fs.readFile("./input.bin")
console.log(data instanceof Uint8Array, data.length)
await dou.fs.writeFile("./output.bin", data)
```

Outbound HTTP maps directly to Go `net/http` rather than emulating browser `fetch`:

```ts
const response = await dou.http.request("https://example.com/data", {
  method: "POST",
  headers: { "Content-Type": "application/octet-stream" },
  body: new Uint8Array([0, 255, 128]),
  timeoutMs: 10_000,
  maxResponseBodyBytes: 4_194_304,
})

console.log(response.status, response.body.length)
```

A Dou program can own a long-lived HTTP server with finite production limits:

```ts
async function handle(request) {
  return {
    status: 200,
    body: request.body,
  }
}

const server = dou.http.serve("127.0.0.1:8080", handle, {
  maxBodyBytes: 1_048_576,
  maxHeaderBytes: 16_384,
  readHeaderTimeoutMs: 5_000,
  readTimeoutMs: 30_000,
  writeTimeoutMs: 30_000,
  idleTimeoutMs: 65_000,
  requestTimeoutMs: 30_000,
  shutdownTimeoutMs: 10_000,
  maxConcurrentRequests: 1024,
})
```

P1 makes that HTTP surface usable for ordinary JSON APIs:

```ts
const decoder = new TextDecoder()

async function handle(request) {
  if (request.method === "POST" && request.url === "/users") {
    const input = JSON.parse(decoder.decode(request.body))

    return {
      status: 201,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id: 1, name: input.name }),
    }
  }

  return { status: 404, body: "not found" }
}
```

P1 has an executable create/read/update/delete acceptance test using the real `dou.http.request` and `dou.http.serve` paths.

## Runtime hardening

M9 makes the existing M7/M8 HTTP boundary finite under ordinary production pressure rather than adding another framework layer.

Default policy:

```text
inbound body             1 MiB
inbound headers          16 KiB
read-header timeout      5 s
read timeout             30 s
write timeout            30 s
idle timeout             65 s
handler timeout          30 s
shutdown timeout         10 s
admitted requests        1024
outbound timeout         30 s
outbound response body   4 MiB
```

Oversized inbound bodies return 413, exhausted admission returns 503, slow handlers return 504, outbound over-limit responses reject their Promise, and graceful close is deadline-bounded with forced close as the fallback.

See [`docs/milestones/M9/BDD.md`](docs/milestones/M9/BDD.md) and [`docs/milestones/M9/SDD.md`](docs/milestones/M9/SDD.md).

## Runtime benchmark baseline

B0 adds a framework-free comparison harness for:

```text
Dou   dou.http.serve
Node  node:http
Deno  Deno.serve
Bun   Bun.serve
```

The benchmark uses the same stdlib-only Go load generator for all runtimes and includes three workloads:

```text
hello   raw HTTP handler path
json    body → JSON.parse → object work → JSON.stringify
async   inbound HTTP → outbound HTTP → Promise continuation → response
```

It records throughput, p50/p95/p99/p99.9/max latency, startup time and Linux RSS/peak RSS when available. The harness is diagnostic; GitHub Actions performance numbers are not treated as publication-quality claims.

Quick Dou-only run:

```bash
go run ./bench/cmd/runtimebench \
  -runtimes dou \
  -workloads hello,json,async \
  -concurrency 1,16,64 \
  -warmup 500ms \
  -duration 2s \
  -out bench/results/dou.json
```

See [`bench/README.md`](bench/README.md) for the cross-runtime methodology and recommended baseline command.

## Native TypeScript frontend

Development currently uses Microsoft's native `tsc --api --async` JSON-RPC endpoint. The compiler process parses TypeScript; it does not execute the user's program.

Install the pinned native frontend:

```bash
GOTOOLCHAIN=auto go install github.com/microsoft/TypeScript/tsc/cmd/tsc@cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0
export DOU_TYPESCRIPT_COMPILER="$(go env GOPATH)/bin/tsc"
```

Then build and run Dou:

```bash
go build -o dou ./cmd/dou
./dou run main.ts
```

The environment variable is explicit so Dou never accidentally executes a JavaScript `tsc` shim found on `PATH`.

## Responsibility split

```text
Microsoft
  TypeScript grammar
  official AST / Program information
  diagnostics / type information

Dou
  lowering
  executable representation
  module evaluation
  values
  control flow
  async
  host APIs
  execution
```

When the upstream Go API becomes directly embeddable, `internal/frontend` can switch from IPC to in-process calls without changing the runtime architecture.

## Current compatibility baseline

The canonical executable inventory now passes all 22 representative fixtures, including default/namespace imports, destructuring, `switch`, optional chaining, nullish coalescing, spread/rest, instance-class methods, constructors, runtime enums, export lists and dynamic import. The extended contract covers do-while, for-of, for-in, compound assignment and explicit type-only `this` parameters.

This closes the original M9 inventory (9 supported, 13 explicit gaps). Lexical bindings now provide TDZ `ReferenceError`, real `const` immutability, and block-scoped `let`/`const`/`class`/`function`; classic `for (let ...)` closures capture per-iteration values. This does **not** establish full TypeScript or ECMAScript conformance: semantic edge cases, broader standard-library features and the module/host ecosystem remain implementation work.

M10 expands the native standard library and language correctness with array transforms/mutations, string operations, own-property enumeration, primitive conversions, Math, JSON options, classic function expressions, function receivers, constructor/field fixes, finally unwinding, additional operators, Promise constructors and aggregators, timers, Map/Set, Date, a portable RegExp subset, and ArrayBuffer/Uint8Array views. It also supports extensionless local imports, star re-exports, type-only imports and already-installed ESM packages with simple package.json entry points/exports.

Core classes support prototypes, inheritance, `super`, accessors, and the Error family. Classes are `typeof "function"`; class declarations have TDZ behavior; methods live on the prototype rather than each instance; and a bare extracted method receives `this === undefined`. Remaining class gaps include #private members, the `accessor` keyword, static blocks, decorators, `super[expr]`, `extends null`, parameter properties in derived classes without a top-level `super(...)` statement, derived-chain constructor-returning-object overrides, non-Error built-in bases, and reflection APIs (`Object.getPrototypeOf`, `Object.defineProperty`, `Reflect`, `Proxy`).

For covered cases, operators, relational/equality operations, templates, `String()`/`Number()` and property keys use `ToPrimitive` and call user `valueOf`/`toString`. This is not general coercion conformance: `Symbol.toPrimitive`, `Symbol` and `BigInt` are unsupported; `Object.create` is unavailable, so null-prototype conversion cannot be exercised. `Array.join`, `console.log` and default sort ignore user conversion methods. JavaScript recursion through calls, getters, setters, coercion methods and constructors is limited to 10,000 active frames and throws a catchable `RangeError`; recursion contained wholly inside Go builtins (such as deeply nested `JSON.stringify` or array `String()` conversion) remains unbounded and can still exhaust the Go stack. Class lowering gaps include `super.x` reads/writes (only `super.m()` calls work), `super[expr]`, `super` in field initializers, computed keys, static blocks, `#private`, `accessor`, decorators, plain-function and `null` bases, non-Error built-in bases, `super` outside classes, base constructors returning objects across derived chains, and reflection APIs. `Function.prototype.call/apply/bind` are not complete. The runtime remains single-engine native Go with Microsoft's official syntax frontend; see [the compatibility matrix](docs/COMPATIBILITY.md) for explicit limitations.

Semantic type-check rejection is separate from syntax compatibility. Dou currently asks the official frontend for syntactic diagnostics; annotations do not automatically become runtime assertions.

## Host surface

```text
dou
├── args: string[]
├── env
│   └── get(name: string): string | undefined
├── sleep(milliseconds: number): Promise<void>
├── fs
│   ├── readText(path: string): Promise<string>
│   ├── writeText(path: string, text: string): Promise<void>
│   ├── readFile(path: string): Promise<Uint8Array>
│   └── writeFile(path: string, data: Uint8Array): Promise<void>
└── http
    ├── request(url, options?): Promise<Response>
    └── serve(address, handler, options?): Server
```

The standard runtime surface includes the M10 built-ins documented in the compatibility matrix, plus UTF-8 `TextEncoder`/`TextDecoder`. The Dou-specific host declarations are in `types/dou.d.ts`.

## Architecture invariants

Dou has no:

```text
JavaScript execution intermediate
Goja / V8 / QuickJS
Node runtime dependency
engine selector
JavaScript fallback
hand-written TypeScript parser in production
CGO requirement
```

## Process authority

A Dou program has the authority of the OS process that executes it.

```text
OS user / container / service account
              ↓
         Dou process
              ↓
      TypeScript program
```

That includes filesystem and network authority allowed to the process. Dou does not claim to safely execute untrusted TypeScript code. Use external isolation when reduced authority is required.

## Canonical documentation

- [`docs/DESIGN-LAW.md`](docs/DESIGN-LAW.md) — how Dou is designed.
- [`docs/THESIS.md`](docs/THESIS.md) — what Dou is and the TypeScript compatibility invariant.
- [`docs/TYPESCRIPT-FRONTEND.md`](docs/TYPESCRIPT-FRONTEND.md) — completed TS1-TS4 frontend stabilization track.
- [`docs/PRACTICAL-TYPESCRIPT-CORE.md`](docs/PRACTICAL-TYPESCRIPT-CORE.md) — P0 control-flow increment and its boundaries.
- [`docs/PRACTICAL-WEB-CORE.md`](docs/PRACTICAL-WEB-CORE.md) — P1 JSON, UTF-8, routing and CRUD acceptance.
- [`docs/milestones/M6/BDD.md`](docs/milestones/M6/BDD.md) — M6 binary local I/O behavior.
- [`docs/milestones/M6/SDD.md`](docs/milestones/M6/SDD.md) — M6 ownership and implementation design.
- [`docs/milestones/M7/BDD.md`](docs/milestones/M7/BDD.md) — M7 outbound HTTP behavior.
- [`docs/milestones/M7/SDD.md`](docs/milestones/M7/SDD.md) — M7 HTTP client ownership and lifecycle design.
- [`docs/milestones/M8/BDD.md`](docs/milestones/M8/BDD.md) — M8 inbound HTTP behavior.
- [`docs/milestones/M8/SDD.md`](docs/milestones/M8/SDD.md) — M8 server ownership and long-lived runtime design.
- [`docs/milestones/M9/BDD.md`](docs/milestones/M9/BDD.md) — M9 bounded production behavior.
- [`docs/milestones/M9/SDD.md`](docs/milestones/M9/SDD.md) — M9 limits, deadlines, admission and shutdown design.
- [`docs/milestones/B0/BDD.md`](docs/milestones/B0/BDD.md) — B0 benchmark behavior and acceptance criteria.
- [`docs/milestones/B0/SDD.md`](docs/milestones/B0/SDD.md) — B0 methodology and diagnostic design.

## Verify

With `DOU_TYPESCRIPT_COMPILER` configured:

```bash
go test ./...
go test ./internal/runtime -run 'TestNativeHTTP' -v
go test ./internal/compatibility -run TestTypeScriptCompatibilityBaseline -v
go test -race ./...
CGO_ENABLED=0 go build -o dou ./cmd/dou
```

CI installs the exact pinned Microsoft native TypeScript compiler, rejects JavaScript execution dependencies, guards against a hand-written frontend parser, runs the compatibility baseline and executes module, async, top-level-await, filesystem and HTTP regression tests. P1's full CRUD acceptance and M9 hardening tests run inside `go test ./...`; B0 adds a short Dou-only benchmark harness smoke without performance thresholds.

## Roadmap

```text
N0-N6  native runtime correction              DONE
TS1-TS4 official frontend stabilization       DONE
P0     Practical TypeScript Core              DONE
M6     binary data through local I/O          DONE
M7     outbound HTTP/HTTPS                    DONE
M8     inbound HTTP and long-lived runtime    DONE
P1     Practical Web Core                     DONE
B0     Runtime Benchmark Baseline             DONE
B2     compact runtime architecture           ACTIVE
M9     runtime hardening                      IMPLEMENTED
M10    Initial Public Runtime                 IMPLEMENTED (partial conformance)
A0     Versioned alpha distribution           IN PROGRESS
```

## North star

```text
write TypeScript
      ↓
Dou runs TypeScript
```

**One runtime. One way.**

## Alpha distribution

The package-alpha workflow builds a platform-specific archive containing the
Dou binary, the pinned native frontend (`dou-tsc`), license materials and build
provenance. Keep both binaries in the same directory; no Node.js installation
or compiler environment variable is required for the packaged runtime.
Explicit `DOU_TYPESCRIPT_COMPILER` overrides the colocated frontend.

Download a versioned archive and its SHA-256 checksum from
[GitHub Releases](https://github.com/dfc-coder/dou/releases) once a prerelease
has been published. The release workflow packages Windows, Linux and macOS,
smoke-tests each archive, reruns the runtime tests with the packaged compiler,
and publishes only after all jobs pass. See [release instructions](docs/RELEASE.md).

Build locally on a supported host with Go and Python 3.12 or newer:

```sh
python3 tools/package_alpha.py
```

Extract the archive and run `./dou run main.ts` (or `dou.exe run main.ts` on
Windows). The two binaries are deliberately separate; this is not an embedded
single-executable frontend. Release artifacts are candidates until their CI and
platform smoke tests pass. See [compatibility](docs/COMPATIBILITY.md), [conformance roadmap](docs/CONFORMANCE_ROADMAP.md) and
[benchmark methodology](bench/README.md). Dou source code is licensed under
[MIT](LICENSE); bundled third-party software retains its own licenses.
