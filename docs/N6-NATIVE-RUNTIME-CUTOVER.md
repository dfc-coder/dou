# N6 — Native Runtime Cutover

**Status:** In progress  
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

## Required changes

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

The product path should read plainly:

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
[ ] CLI uses module.Build + runtime.Run
[ ] all accepted M0-M5 tests pass
[ ] go test ./... passes
[ ] go test -race ./... passes
[ ] CGO_ENABLED=0 go build ./cmd/dou passes
[ ] module/async/fs/invocation smoke tests pass
[ ] go.mod has no Goja/esbuild/tdewolff dependency
[ ] Go source has no Goja/esbuild/tdewolff import
[ ] bootstrap source files are deleted
[ ] README/THESIS/Design Law describe the final native implementation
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
- The old implementation is deleted once the native path passes the same behavioral tests.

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
