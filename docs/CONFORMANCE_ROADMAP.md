# TypeScript and ECMAScript conformance track

TypeScript is the language contract; an accepted AST is not proof of correct
execution. Full conformance is a program of incremental implementation and
verification, not a percentage inferred from a small fixture set. Dou's
runtime remains native Go. Node is a reference engine during tests only.

| Track | Priority | Required acceptance |
| --- | --- | --- |
| C1: Core semantics | P0 | Explicit type-only this parameter, all assignment forms, const destructuring and binding semantics; permanent regression for each reported failure |
| C2: Functions and classes | P0 | call/apply/bind, receivers, computed members, private fields, static blocks, super and prototype behavior; differential positive and negative cases |
| C3: Values, objects, collections | P1 | Symbol/BigInt, property descriptors, reflection, sparse arrays, live iterators, Promise and Date/RegExp edge cases; no silent fallback |
| C4: Modules and TypeScript runtime syntax | P1 | Generators, runtime namespaces, cyclic ESM live bindings, package exports and TypeScript-only syntax; multi-file integration fixtures |
| C5: Systematic conformance | P1 | Pin a Test262 revision and implement its harness, execute tests by category; persist pass/fail/unsupported counts with compiler and runtime SHAs; do not count skips as passes |
| C6: Semantic checking and compatibility contract | P2 | Define checker invocation and diagnostics separately from execution; validate the official TypeScript frontend's syntax and diagnostics against a pinned corpus |

Each increment requires green native Go tests, race tests, persistent
TypeScript or ECMAScript reference comparisons where applicable, and an update
to [COMPATIBILITY.md](COMPATIBILITY.md). Report unsupported behavior explicitly.
Host APIs and Node/browser compatibility are separate workstreams.

Publishing alpha builds is independent of full conformance. No production,
full TypeScript, or Test262 conformance claim follows from a green alpha build.
The upstream synchronization workflow must not advance the production compiler
pin until the candidate passes its own frontend and runtime verification.

## M11 delivery

The first increment implements a pinned Test262 diagnostic sample and runner,
CI JSON reports, optional pass-regression comparison, and focused core
semantic fixes. See [BDD](milestones/M11/BDD.md) and [SDD](milestones/M11/SDD.md).
The diagnostic profile is not a conforming Test262 host; C2–C6 remain open
until their acceptance criteria and expanded corpus evidence are met.
