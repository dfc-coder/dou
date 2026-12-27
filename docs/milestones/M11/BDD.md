# M11 — Language conformance (BDD)

## Goal

Measure observable ECMAScript compatibility reproducibly; correct discrepancies
in the native Go execution path. This increment establishes a diagnostic
baseline, not a claim of full conformance.

## How would the creators of Go do it?

Go principles: simple explicit contracts, executable tests, stable tooling,
small changes, and observable failure. Dou inference: use the official
TypeScript frontend, a pinned upstream corpus and a small external test driver;
avoid a new parser, engine, transpiler, or runtime dependency.

## Acceptance scenarios

- Given the pinned Test262 checkout and native Dou binary, when the manifest
  runs, then each selected case yields one result with its exact path, source
  hash, metadata, and status. The totals equal the selected set.
- Given a broken assertion harness, when its passing and intentionally failing
  smoke checks run, then affected cases cannot be counted as passes.
- Given an async test, when it exits without exactly one successful completion
  signal or emits an async failure, then it is not a pass.
- Given a raw, non-strict, negative-phase or unsupported host case, then it is
  recorded as unsupported with a reason rather than counted as a pass.
- Given a previous report for the same corpus/profile/manifest, when a
  diagnostic pass disappears, then the optional baseline comparison fails.
- Given a nested/rest destructured constant, when reassignment occurs, then
  Dou throws TypeError. A destructured let remains mutable.
- Given an update on an unbound name, then Dou throws ReferenceError with
  the name-not-defined diagnostic. Given a constant object with user
  coercion, then coercion occurs before the failed write.

## Remaining exit criteria for M11

Implement true Script/sloppy/strict/module host variants, negative phase and
exact error typing, realms and module fixtures; expand to the full pinned suite.
Correct object descriptors and prototype semantics, complete functions/classes,
iterator and generator protocols, Symbol and BigInt, Promise and ESM linkage.
Each correction requires a permanent focused regression and updated evidence.
Do not exclude tests solely because the language feature is unimplemented.

- Given an ordinary function with own methods and a constructor prototype,
  when called/constructed, then property reads, inherited methods and
  instanceof observe that prototype; replacing it affects future instances.
