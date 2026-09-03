# N6 — Native Runtime Cutover

**Status:** Complete  
**Branch:** `feat/native-typescript-core`  
**Scope:** Remove the JavaScript bootstrap after native M0-M5 parity.

## Goal

N6 made the native TypeScript path the only execution implementation shipped by Dou.

```text
TypeScript
   ↓
Dou executable program
   ↓
Dou runtime
   ↓
Go / OS
```

N6 removed, rather than abstracted, the JavaScript bootstrap path.

## Completed changes

```text
DELETE  esbuild TypeScript→JavaScript transform
DELETE  JavaScript AST analysis and wrapper generation
DELETE  Goja runtime, Promise and host adapters
DELETE  bootstrap-only tests
DELETE  Goja/esbuild/tdewolff dependencies
KEEP    native module/runtime behavior
KEEP    native async / host-work lifecycle
KEEP    Pure Go / CGO-disabled Dou build
ADD     CI guard against JavaScript execution dependencies
```

## Canonical API after cutover

```go
program, err := module.Build(filename)
if err != nil {
    return err
}
return runtime.Run(program, stdout, args...)
```

There is one runtime path.

## N6 acceptance

```text
[x] CLI uses module.Build + runtime.Run
[x] accepted M0-M5 tests passed on native execution
[x] go test ./... passed
[x] go test -race ./... passed
[x] CGO_ENABLED=0 go build ./cmd/dou passed
[x] module/async/fs/invocation smoke tests passed
[x] go.mod has no Goja/esbuild/tdewolff dependency
[x] Go source has no Goja/esbuild/tdewolff import
[x] JavaScript bootstrap source files are deleted
```

## Post-N6 TypeScript frontend correction

Real-program validation after N6 exposed a different issue: a hand-written TypeScript parser makes language coverage depend on which grammar cases Dou has manually implemented.

That is incompatible with the stronger product requirement:

> **Dou targets the complete TypeScript language version it declares.**

The correction is not to reintroduce JavaScript and not to keep extending a second permanent TypeScript grammar. Dou now uses Microsoft's **native TypeScript compiler API** as the syntax authority.

```text
TypeScript source
      ↓
Microsoft native tsc --api
      ↓
Dou frontend bridge
      ↓
Dou lowering
      ↓
Dou runtime
```

The compiler is pinned to an exact revision, runs as native code, and is never asked to emit JavaScript for execution.

The hand-written parser remains only as a temporary lowering bridge until Dou consumes the official AST/program representation directly.

## Top-level await

Post-N6 compatibility work also removed the historical Dou prohibition on top-level await.

Top-level await now belongs to native module execution:

```text
module evaluation
      ↓
await
      ↓
suspend module
      ↓
settle Promise / host work
      ↓
resume module
      ↓
initialize exports
      ↓
evaluate dependents
```

This requires no JavaScript target and no JavaScript engine.

## How would the creators of Go do it?

### Applicable principles
- Keep one obvious execution path.
- Delete obsolete compatibility machinery instead of preserving it behind abstractions.
- Reuse an authoritative implementation when duplicating it would add large maintenance cost.
- Isolate unstable external APIs behind a small package boundary.
- Keep runtime ownership explicit.

### Application
- No `Engine` interface exists.
- No runtime selector exists.
- No JavaScript fallback exists.
- Microsoft owns TypeScript grammar.
- Dou owns lowering and execution.
- The unstable compiler API is pinned and isolated under `internal/frontend`.

### Complexity avoided

```text
second permanent TypeScript grammar
Goja adapter
backend selector
compatibility mode
legacy runtime flag
permanent dual test matrix
```

N6 remains complete: **JavaScript is not part of Dou's execution architecture.**
