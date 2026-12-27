# Embedded frontend and Microsoft synchronization

## How would the creators of Go do it?
Keep an explicit, small API boundary and pin an immutable compiler revision. Preserve the native Go runtime, upstream grammar, read-only os.Root confinement, and existing AST decoder. Validate the actual binary, not a simulated compiler. No replacement parser or JS engine.

## Acceptance
- The latest observed upstream 89f33179f4362995cc4a9d523e49493f52127b31 is merged into a candidate fork commit. Only the Dou bridge is ported to the typed path and contextual Program APIs.
- Candidate 2405ffbd5635b2ab41693d539fd7a72b33bd2af6 is pinned for Linux, Windows and macOS validation; build, tests, vet, and an actual TypeScript module run with no executable frontend. Linux additionally runs the race detector and compares all 41 Test262 diagnostics to the committed floor.
- Do not advance the stable subprocess pin or integration branch until candidate validation passes. Keep upstream mirror fast-forward-only; never overwrite candidate ancestry.
- A green candidate is evidence for promoting the embedded frontend. Full language conformity is a separate acceptance condition; the 41-case adapted baseline is not full Test262.
