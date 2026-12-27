# Runtime compatibility

The official TypeScript frontend is the syntax authority; Dou owns runtime
semantics. A valid TypeScript program that Dou cannot lower or execute is an
implementation gap, not an intentional language subset. Syntax acceptance is
not a guarantee that execution or semantic type checking is complete.

## Verified current inventory

The executable inventories are
[`internal/compatibility/typescript_test.go`](../internal/compatibility/typescript_test.go)
and [`typescript_extended_test.go`](../internal/compatibility/typescript_extended_test.go).
M9 (399e608) validated 9 supported fixtures and 13 gaps. The recovered
TypeScript runtime (83aa8e6) passes all 22 canonical fixtures, with zero gaps
in that inventory, plus four extended syntax fixtures.

| Area | Verified representative fixtures |
| --- | --- |
| Type-only advanced syntax; named import aliases; default and namespace imports | Supported |
| Top-level await; closures; arrays; objects; templates | Supported |
| Exceptions; if; while; classic for; short-circuit; conditional expressions | Supported |
| Export lists; dynamic import | Supported |
| Destructuring; spread; rest parameters | Supported |
| Switch; optional chaining; nullish coalescing | Supported |
| Classes, prototypes, inheritance, `super`, accessors, `extends Error` family, constructors; runtime enums | Supported with gaps below |
| Do-while; for-of; for-in; compound assignments | Supported |
| Full ECMAScript standard library; host/module ecosystem; semantic edge cases | Not established |

## Incremental conformance

The extended TypeScript fixture tests that the explicit type-only `this`
parameter does not consume an argument, including rest parameters. The
ECMAScript differential suite tests arithmetic, bitwise and shift compound
assignments, including single evaluation of a computed index. These tests
cover representative behavior, not general TypeScript or ECMAScript conformance.

## M10 — native language and standard library

M10 exercises the production AST/linker/runtime path with additional differential
fixtures in `internal/compatibility/differential_test.go` and a multi-file
TypeScript/installed-ESM integration fixture in `m10_typescript_test.go`.

| Area | Implemented representative behavior |
| --- | --- |
| Array | push/pop/shift/unshift, map/filter/reduce/reduceRight, find/findIndex, some/every/forEach, includes/indexOf/lastIndexOf, slice/splice, concat/reverse/sort, flat/flatMap/fill/at, Array.from/of and construction |
| String | trim, case conversion, charAt/charCodeAt, indexOf/lastIndexOf, repeat, concat, padding, literal and portable regex replacement, match/search |
| Object and JSON | own keys/values/entries, hasOwn, freeze/isFrozen for ordinary objects and arrays, JSON parse reviver, stringify replacer and indentation |
| Primitives and Math | Number/String/Boolean conversions, numeric parsing, numeric predicates, common Math functions and constants |
| Language | function expressions and IIFE, receiver calls, class fields and parameter properties, try/finally normal and abrupt completion, type-only imports/re-exports, additional operators, computed literal keys and rest bindings |
| Async | new Promise, thenable adoption, all/race/allSettled, finally, top-level await including IIFE, queueMicrotask, timeout/interval and cancellation |
| Runtime built-ins | Map/Set with insertion-ordered entries and SameValueZero keys, Date ISO/numeric operations, RegExp portable RE2-compatible patterns, ArrayBuffer and shared Uint8Array views |
| Modules | extensionless local files, local ES-module JavaScript, star and namespace re-exports, installed ESM package entry points and simple explicit exports |

### Remaining limitations

- Type annotations are erased; semantic type checking is not performed by
  `dou run`. Use the TypeScript checker separately.
- Generators and runtime namespaces remain gaps. Class gaps include `super.x`
  property reads/writes (only `super.m()` calls work), `super[expr]`, `super` in
  field initializers, computed class keys, static blocks, `#private`, the
  `accessor` keyword, decorators, derived-class parameter properties without a
  top-level `super(...)` statement, `extends` of plain function constructors,
  `extends null`, non-Error built-in bases (Array, Map, Promise, and others),
  `super` outside classes, and base constructors returning objects across a
  derived chain. Reflection APIs (`Object.getPrototypeOf`,
  `Object.defineProperty`, `Reflect`, `Proxy`) remain gaps. `Function.prototype`
  `call` is missing; `apply` and `bind` are not claimed. Sparse array holes and
  property descriptors remain incomplete.
- For covered cases, operators, relational/equality operations, templates,
  `String()`/`Number()` and property keys use `ToPrimitive` and invoke user
  `valueOf`/`toString`. This is not general coercion conformance:
  `Symbol.toPrimitive`, `Symbol` and `BigInt` are unsupported. `Object.create`
  is unavailable, so null-prototype conversion cannot be exercised. `Array.join`,
  `console.log` and default sort comparators ignore user conversion methods.
  JavaScript recursion through calls, getters, setters, coercion methods and
  constructors is limited to 10,000 active frames and throws a catchable
  `RangeError`. Recursion contained wholly inside Go builtins (such as deeply
  nested `JSON.stringify` or array `String()` conversion) remains unbounded and
  can still exhaust the Go stack. Do not infer conformance from accepted syntax.
- Classes are `typeof "function"`; class declarations have TDZ behavior.
  Instance methods live on the prototype, not as own per-instance properties,
  and a bare extracted method receives `this === undefined`.
- Observable lexical semantics now include TDZ `ReferenceError`, immutable
  `const`, and block-scoped `let`/`const`/`class`/`function` bindings. Per-iteration
  closure bindings are implemented for classic `for`, `for-of` and `for-in`.
- RegExp uses Go's linear-time regex implementation: ECMAScript-specific
  constructs such as backreferences/lookaround are rejected, and flags,
  Unicode, matching offsets and replacement edge cases are not fully equivalent.
  Date parsing is limited to supported ISO forms; no full locale formatting.
- Collection iterators and for-of use materialized values, rather than the
  complete live-iterator protocol. Promise edge cases and complete event-loop
  semantics remain to be conformed.
- Known gaps found by differential review (identical before and after the
  call-path optimization; not yet fixed):
  - Immutability is not enforced for a class's own name inside its methods or
    a named function expression's name; `x += 1` on a function declaration is
    also accepted.
  - Floating-point exponentiation (`**`) can differ from V8 in the last digit.
  - Not supported: labeled statements, array-destructuring assignment,
    `Function.prototype.call/apply/bind`, `new.target`, `super(...spread)`,
    computed method names, `async` object-literal methods and `BigInt`.
- Package linking is static and local: no package installer, CommonJS,
  Node built-ins/native addons, conditional export patterns, cyclic live
  bindings or computed dynamic imports. No Node.js/browser runtime emulation.
- Other typed arrays, Web APIs (including fetch/URL), networking adapters,
  full filesystem APIs and dynamically compiled code are not claimed.

These are representative executable fixtures, not a coverage percentage or a
claim of full language conformance.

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

## M11 diagnostic increment

The M11 runner executes a pinned, curated Test262 sample through the existing
native TypeScript entry path, with upstream harness files and explicit host
adaptation. Results are diagnostic, not full Test262 conformance. The JSON
artifact records passes, failures, unsupported cases, harness errors and
limits separately; see [M11 SDD](milestones/M11/SDD.md). New differential
fixtures cover immutable destructured bindings, unresolved update names and
coercion before const update rejection. Complete Script/Realm variants,
negative phases and module graph fixtures remain pending.

Ordinary user-defined functions now support own properties and a mutable
constructor prototype, including prototype-based instanceof for ordinary
object instances. Full descriptor attributes, native/builtin function
reflection and Function.prototype.call/apply/bind remain incomplete.

## M11.2 value and ordinary descriptor increment

Repeated top-level `var` declarations are accepted while lexical/import conflicts remain errors. Error constructors and reference-error identity, primitive wrappers and ordinary Object construction, and ordinary-object descriptor operations (`defineProperty`, `getOwnPropertyDescriptor`, hidden own properties, accessor/data transitions and non-configurable attributes) have dedicated differential tests. Exotic objects, full prototype/realm semantics, array descriptors and primitive boxing for all reflection APIs remain incomplete. The existing Test262 manifest and regression floor are unchanged.
