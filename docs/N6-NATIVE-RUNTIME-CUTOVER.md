# N6 — Native Runtime Cutover

**Status:** Done  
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

## Implemented changes

```text
DELETED  esbuild TypeScript→JavaScript transform
DELETED  JavaScript AST analysis and wrapper generation
DELETED  Goja runtime, Promise and host adapters
DELETED  bootstrap-only tests
DELETED  Goja/esbuild/tdewolff dependencies
KEPT     accepted M0-M5 CLI behavior
KEPT     native module graph and program contract
KEPT     native async / host-work lifecycle
KEPT     Pure Go / CGO-disabled build
ADDED    CI guard against JavaScript execution dependencies
```

## Canonical API after cutover

The product path now reads plainly:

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
[x] all accepted M0-M5 tests pass
[x] go test ./... passes
[x] go test -race ./... passes
[x] CGO_ENABLED=0 go build ./cmd/dou passes
[x] module/async/fs/invocation smoke tests pass
[x] go.mod has no Goja/esbuild/tdewolff dependency
[x] Go source has no Goja/esbuild/tdewolff import
[x] bootstrap source files are deleted
[x] canonical transition documentation describes the final native implementation
```

The final canonical-doc synchronization (`README.md`, `THESIS.md`, `DESIGN-LAW.md`) is part of the N6 closeout commit sequence and does not alter runtime code.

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
- The old implementation was deleted once the native path passed the same behavioral tests.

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
