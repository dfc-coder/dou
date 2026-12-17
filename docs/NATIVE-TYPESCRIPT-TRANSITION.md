# Native TypeScript Core Transition

**Status:** JavaScript-runtime removal complete; official TypeScript frontend integration active  
**Branch:** `feat/native-typescript-core`  
**Governed by:** [`THESIS.md`](THESIS.md) and [`DESIGN-LAW.md`](DESIGN-LAW.md)

## Completed native-runtime correction

```text
N0  Canonical native-TypeScript invariant     DONE
N1  Native synchronous execution proof        DONE
N2  Native modules                            DONE
N3  Native runtime semantics                  DONE
N4  Native async                              DONE
N5  Host parity / M0-M5 parity               DONE
N6  Remove JavaScript dependencies            DONE
```

N0-N6 removed JavaScript from the execution architecture. Post-N6 compatibility work now delegates TypeScript language parsing to Microsoft's native compiler instead of growing a permanent Dou-specific grammar.

## Current product path

```text
TypeScript source
      ↓
Microsoft native TypeScript API
      ├─ parse the complete program
      └─ return syntactic diagnostics
      ↓
Dou frontend bridge
      ↓
Dou lowering
      ↓
module.Build
      ↓
runtime.Run
      ├─ Dou values / frames / closures
      ├─ native Promise state + microtasks
      ├─ async / await suspension and resume
      ├─ top-level await / async module evaluation
      ├─ host-work liveness and cancellation
      ├─ dou.sleep
      ├─ dou.fs.readText / writeText
      ├─ dou.args
      └─ dou.env.get
      ↓
Go / OS
```

There is no generated JavaScript, JavaScript AST execution model, JavaScript module wrapper, JavaScript engine, runtime selector, or fallback path.

## Why the official TypeScript frontend was added

Real-program validation exposed a structural flaw in treating the bootstrap parser as the language boundary: valid TypeScript such as `Promise<string>` could be rejected simply because Dou had not hand-written that grammar case yet.

The corrected rule is:

> **Valid TypeScript belongs to Dou's compatibility target. Unsupported valid syntax is an implementation gap, not a product restriction.**

The Microsoft compiler is therefore the syntax authority. Dou does not ask it to emit JavaScript.

The current API revision is pinned in `internal/frontend/typescript_api.go`. The integration uses the native compiler's `--api --async` JSON-RPC endpoint and is isolated entirely under `internal/frontend`.

## Transitional lowering parser

The hand-written parser remains temporarily in the lowering path because Dou's executable instructions are still produced from its bootstrap AST.

```text
official TypeScript API   = canonical syntax authority
bootstrap Dou parser      = temporary lowering bridge
Dou runtime               = sole execution implementation
```

The deletion target is explicit:

```text
Microsoft AST/program information
          ↓
Dou lowering
```

The bootstrap parser is not a selectable frontend and is not a permanent TypeScript dialect.

## Top-level await correction

The historical M4 rule rejecting top-level await was removed. That restriction was tied to the previous bootstrap assumptions and is not appropriate for a native TypeScript runtime.

Dou now evaluates modules asynchronously when required:

```text
dependency module
      ↓
encounters top-level await
      ↓
module evaluation suspends
      ↓
Promise / host work completes
      ↓
module resumes and exports initialize
      ↓
dependent module evaluates
```

The runtime does not implement TLA by wrapping source in JavaScript or by delegating execution to the TypeScript compiler.

## N0-N6 historical result

N6 deleted:

```text
esbuild TypeScript → JavaScript transform
JavaScript AST parsing/validation
JavaScript module wrapper generation
Goja runtime / Promise / host bridges
bootstrap-only JavaScript runtime tests
```

The CI dependency guard still rejects:

```text
github.com/dop251/goja
github.com/evanw/esbuild
github.com/tdewolff/parse
```

No `Engine`, adapter, selector, compatibility mode, or dual-runtime architecture was introduced.

## Verification target

The post-N6 frontend/TLA integration must pass:

```text
[ ] install exact pinned Microsoft native TypeScript compiler
[ ] official frontend API accepts complete test programs
[ ] go test ./...
[ ] go test -race ./...
[ ] CGO_ENABLED=0 go build ./cmd/dou
[ ] module smoke test
[ ] async smoke test
[ ] top-level-await + Promise<string> + filesystem smoke test
[ ] filesystem smoke test
[ ] invocation-context smoke test
```

The PR remains Draft until this gate is green.

## Compatibility target

The TypeScript compatibility target is larger than the currently implemented lowering/runtime surface.

Known bootstrap-era gaps such as default imports, dynamic imports, some module-resolution modes, mutable live bindings, and unimplemented runtime syntax are no longer described as permanent exclusions. They are compatibility work.

The product rule is now:

```text
TypeScript declares language behavior
             ↓
Dou compatibility tests expose gaps
             ↓
Dou implements the missing lowering/runtime behavior
```

not:

```text
Dou tests choose which TypeScript features exist
```

## Capability roadmap

The JavaScript-removal N-series remains complete. TypeScript compatibility work is active and takes precedence when a real valid TypeScript program exposes a frontend/lowering/runtime gap.

```text
N0-N6  JavaScript-free native runtime         DONE
TS     official frontend / compatibility      ACTIVE
M6     binary data through local I/O
M7     outbound HTTP/HTTPS
M8     inbound HTTP and long-lived runtime
M9     runtime hardening
M10    Initial Public Runtime
```

The invariant remains: **Dou executes TypeScript without executing JavaScript.**
