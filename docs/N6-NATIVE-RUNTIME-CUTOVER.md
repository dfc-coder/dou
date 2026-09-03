# N6 — Native Runtime Cutover

**Status:** Complete, frontend validation continuing  
**Branch:** `feat/native-typescript-core`  
**Scope:** Remove the JavaScript bootstrap after native M0-M5 parity.

## Goal

N6 makes the native TypeScript path the only implementation shipped by Dou.

```text
TypeScript
   ↓
Dou frontend
   ↓
Dou executable program
   ↓
Dou runtime
   ↓
Go / OS
```

N6 removes, rather than abstracts, the bootstrap path.

## Completed changes

```text
DELETE  esbuild TypeScript→JavaScript transform
DELETE  JavaScript AST analysis and wrapper generation
DELETE  Goja runtime, Promise and host adapters
DELETE  bootstrap-only tests
DELETE  Goja/esbuild/tdewolff dependencies
KEEP    accepted M0-M5 CLI behavior
KEEP    native module graph and program contract
KEEP    native async / host-work lifecycle
KEEP    Pure Go / CGO-disabled build
ADD     CI guard against JavaScript execution dependencies
```

## Canonical API after cutover

The product path reads plainly:

```go
program, err := module.Build(filename)
if err != nil {
    return err
}
return runtime.Run(program, stdout, args...)
```

`Native*` implementation names may remain internally where renaming adds risk without changing architecture. They no longer identify an alternate engine; there is only one runtime path.

## Acceptance

```text
[x] CLI uses module.Build + runtime.Run
[x] accepted M0-M5 tests pass
[x] go test ./... passes
[x] go test -race ./... passes
[x] CGO_ENABLED=0 go build ./cmd/dou passes
[x] module/async/fs/invocation smoke tests pass
[x] go.mod has no Goja/esbuild/tdewolff dependency
[x] Go source has no Goja/esbuild/tdewolff import
[x] bootstrap source files are deleted
[x] README/THESIS/Design Law describe the final native implementation
```

## Post-cutover frontend validation

N6 proves that JavaScript is gone from Dou's execution architecture. It does not imply that the native frontend already accepts every TypeScript grammar form.

Real-program validation after the cutover found a missing TypeScript type-syntax case involving `<...>` generic type arguments. That is a frontend language-coverage defect, not a JavaScript fallback requirement. It must be fixed in the native frontend with a regression test before PR #7 is merged.

This distinction is deliberate:

```text
architecture cutover     COMPLETE
JavaScript dependency    REMOVED
native frontend coverage GROWS FROM REAL ACCEPTED TYPESCRIPT
```

## How would the creators of Go do it?

### Applicable principles
- Keep one obvious implementation path.
- Delete obsolete compatibility machinery instead of preserving it behind abstractions.
- Prefer concrete code and standard-library primitives.
- Keep migration complexity out of the final product.

### Application to N6
- No `Engine` interface is introduced.
- No runtime selector is introduced.
- No JavaScript fallback is retained.
- The old implementation was deleted once the native path passed the accepted behavioral tests.
- New TypeScript syntax discovered by real programs is added to the native frontend directly, not routed through a legacy engine.

### Native-TypeScript impact
N6 is the point where the repository implementation matches the native-TypeScript invariant rather than merely having a native path beside historical bootstrap code.

### Complexity we avoid
```text
Engine interface
Goja adapter
backend selector
compatibility mode
legacy runtime flag
permanent dual test matrix
```

### Deviations
- None.
