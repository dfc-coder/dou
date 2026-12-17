# Runtime compatibility

The official TypeScript frontend is the syntax authority; Dou owns runtime
semantics. A valid TypeScript program that Dou cannot lower or execute is an
implementation gap, not an intentional language subset. Syntax acceptance is
not a guarantee that execution or semantic type checking is complete.

## Verified M9 baseline

The canonical inventory is the executable
[`internal/compatibility/typescript_test.go`](../internal/compatibility/typescript_test.go).
M9 (399e608) validates 9 supported fixtures and 13 explicitly identified gaps.
These are representative fixtures, not a percentage of TypeScript compliance.

| Area | M9 baseline |
| --- | --- |
| Type-only advanced syntax; named import aliases | Supported fixtures |
| Top-level await; closures; arrays; objects; templates | Supported fixtures |
| Exceptions; if; while; classic for; short-circuit; conditional expressions | Supported fixtures |
| Default and namespace imports; export lists; dynamic import | Explicit gaps |
| Destructuring; spread; rest parameters | Explicit gaps |
| Switch; optional chaining; nullish coalescing | Explicit gaps |
| Instance class methods; constructors; runtime enums | Explicit gaps |
| Full ECMAScript standard library; host/module ecosystem | Not established |

The incremental ECMAScript differential suite uses a separate Node.js reference
process only during testing. No reference engine is part of Dou's runtime.
Fixtures use the same ECMAScript-compatible source in both engines and compare
observable stdout; the ordinary Go test suite still checks Dou-specific APIs
and TypeScript-only syntax.

```sh
go test ./internal/compatibility -v
```

Configure the pinned compiler using the README instructions. Node.js 22 is
selected in CI for reproducible differential checks.

## Test262 applicability assessment

The following [Test262](https://github.com/tc39/test262) cases were inspected
to identify semantics relevant to the current implementation. The local
differential fixtures are independently written; they are not Test262 results.

| Upstream case | Assessment |
| --- | --- |
| `language/statements/while/S12.6.2_A1.js` | Relevant: falsy loop conditions. Local differential fixture covers the same semantic area. Direct suite use needs the Test262 error harness. |
| `language/expressions/logical-and/S11.11.1_A2.1_T1.js` | Partially applicable: primitive short-circuit and operand values. Boxed Boolean/Object construction introduces unrelated gaps. |
| `language/expressions/conditional/S11.12_A2.1_T1.js` | Partially applicable: selection based on truthiness. Boxed primitive cases require additional runtime support. |
| `built-ins/Promise/resolve/arg-non-thenable.js` | Relevant to Promise resolution; direct execution needs `assert.sameValue` and `$DONE` harness. |
| `language/expressions/logical-and/S11.11.1_A1.js` | Deferred: depends on dynamic `eval`, not the static native execution path. |

Start with deterministic positive cases compatible with the current module and
host contract. Keep unsupported harness features and built-ins explicit. Do not
count skipped cases as passing or claim Test262 conformance until the original
suite has been run.
