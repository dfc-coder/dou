# TypeScript API v10 research port

This branch tests Microsoft TypeScript upstream `936387e23bdb49cda89ab1bd81b8e04b2a7eb077` with the thin fork's bridge adaptation at `b27de704ac91b34e5632eb5115c774dd9bc36cb9`.

The stable Dou frontend and Go dependency pin are untouched. This research branch accepts both protocol 8 (44-byte header) and protocol 10 (64-byte header). It translates the changed keyword range and DefaultClause child mask to the existing lowering contract. The new source-phase import is explicitly rejected rather than evaluated as an ordinary import. No upstream compiler source is modified.

The embedded workflow tests both the previously validated bridge and the new candidate against the same Dou test harness. In particular, it checks compiler diagnostics, module resolution, root confinement, direct AST decode, compatibility baseline, pure Go build without external tsc, unit tests, vet and race detector.

The new compiler requires Go 1.27. The temporary research module adjusts the Go directive only for the candidate run; it does not modify Dou's repository go.mod. The protocol 8 subprocess frontend stays pinned and is additionally exercised by ordinary CI.
