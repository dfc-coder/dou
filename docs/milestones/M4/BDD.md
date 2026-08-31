# Dou — M4 Behavior-Driven Design

**Status:** Draft for review  
**Milestone:** M4  
**Objective:** Own the TypeScript program contract  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M0-M3 prove that Dou can execute TypeScript, compose a static local program, perform asynchronous host work, and perform local text file I/O safely.

M4 closes the remaining product boundary between that runtime and the TypeScript program the developer believes they are writing.

> **A Dou TypeScript program has one explicit contract owned by Dou, consistently understood before execution and by TypeScript-aware tooling.**

M4 does not add another host capability. It makes the capabilities and program rules already implemented by M0-M3 explicit, testable, and independent from accidental frontend or editor behavior.

The intended relationship remains:

```text
                 Dou
┌─────────────────────────────────┐
│ TypeScript source               │
│       ↓                         │
│ Dou frontend / program rules    │
│       ↓                         │
│     Goja  ↔  Dou host runtime   │
└─────────────────────────────────┘
```

Goja remains the ECMAScript execution engine. The current frontend may continue to emit JavaScript internally. Neither emitted JavaScript nor an ECMAScript target version becomes Dou's programming model.

---

## 2. Existing foundation

M4 composes with behavior already established by earlier milestones.

```text
M0
  TypeScript source execution
  in-process frontend lowering
  one Goja owner
  explicit error boundaries
  Pure Go runtime binary

M1
  explicit relative .ts modules
  complete static graph
  named runtime imports and exports
  cycle rejection
  dependency-first initialization
  complete graph validation before execution

M2
  dou.sleep(milliseconds)
  Promise-returning host capability
  Post / Ref / Unref
  host work outside Goja
  owner-only Promise settlement
  unhandled Promise rejection boundary

M3
  dou.fs.readText(path)
  dou.fs.writeText(path, text)
  UTF-8 host text boundary
  concurrent host I/O
  Run-scoped completion isolation
```

M4 must not weaken or redefine those accepted contracts.

---

## 3. Current gap demonstrated by M0-M3

The runtime is ahead of its TypeScript product contract.

Today, observable behavior can still be defined accidentally by implementation details:

```text
TypeScript source
      ↓
esbuild configuration
      ↓
possible frontend rejection
      ↓
Dou module validation
      ↓
Goja
```

Examples of the gap include:

- top-level `await` can currently fail because of the frontend target before Dou reports its own unsupported-program decision;
- the runtime installs `dou`, `dou.sleep`, and `dou.fs`, but TypeScript-aware editors do not know that global contract;
- `console.log` is provided by Dou, while editor knowledge may currently come from unrelated browser or Node type libraries;
- an editor may expose host globals such as `window`, `document`, `process`, `require`, or `fetch` even though Dou does not provide them;
- current frontend tests prove transformation details, but there is no explicit product-level contract proving that accepted TypeScript reaches the pinned Goja engine with the intended behavior.

M4 closes these gaps without building a new compiler, JavaScript engine, language server, or compatibility layer.

---

## 4. Derived M4 contract

These decisions are derived from the Thesis, Design Law, and the actual M0-M3 implementation.

```text
Programming model                    TypeScript
Program contract owner               Dou
ECMAScript execution owner           Goja
Host runtime owner                   Dou
Current lowering implementation      esbuild Go API
Lowering implementation status       internal detail
ECMAScript target setting            internal detail
New host capabilities                none
M0-M3 valid program behavior          preserved
Dou-owned unsupported forms           rejected before user code executes
Dou-owned diagnostics                 do not depend on esbuild target wording
Native runtime TypeScript contract    required
Manual declaration inside user code   not required
Node host typings by default          not provided
DOM/browser host typings by default   not provided
Runtime API / declaration drift       not allowed
Semantic type checking in `dou run`   not added
New TypeScript compiler               not added
New parser solely for future needs    not added
Dou LSP                               not added
VS Code extension                     not added
Frontend abstraction/registry         not added
Engine abstraction                    not added
Top-level await                        still unsupported
Dynamic import                         still unsupported
Package resolution                    unchanged
External dependencies                 not added
```

---

## 5. One Dou program contract

```gherkin
Feature: Make Dou the owner of its TypeScript program contract
  As a Dou developer
  I want program validity to follow Dou rules
  So that frontend and engine implementation details do not accidentally define the product
```

### Scenario: existing valid M3 program remains valid

```gherkin
Scenario: M3 program behavior is preserved
  Given a TypeScript program that is valid under the accepted M0-M3 contracts
  When the program is run after M4
  Then its observable runtime behavior remains valid
  And M4 does not require source rewrites merely to adopt the program contract
```

### Scenario: one owner for program rules

```gherkin
Scenario: Dou-owned rules are reported as Dou decisions
  Given a source form that Dou intentionally does not support
  When Dou prepares the complete program
  Then the program is rejected according to a Dou rule
  And the failure does not rely on an accidental frontend target restriction
```

### Scenario: implementation target is not the language level

```gherkin
Scenario: Internal lowering target is not a public contract
  Given the current frontend uses an internal ECMAScript target
  Then Dou does not advertise that target as the TypeScript language level
  And changing the lowering mechanism must not silently redefine accepted Dou program behavior
```

---

## 6. Dou-owned unsupported program forms

M4 does not broaden the M1-M3 program model. It takes ownership of the already deliberate exclusions that affect Dou program semantics.

### Scenario: top-level await is rejected by Dou

```gherkin
Scenario: Reject top-level await as an unsupported Dou program form
  Given a module contains `await` at module top level
  When Dou prepares the program
  Then Dou rejects the program before any module executes
  And the diagnostic identifies top-level await as unsupported by Dou
  And the diagnostic does not describe the failure as an `es2015` target limitation
```

### Scenario: dynamic import remains rejected

```gherkin
Scenario: Reject dynamic import
  Given a reachable module contains `import(...)`
  When Dou prepares the program
  Then Dou rejects the program before execution
  And the diagnostic identifies dynamic import as unsupported by Dou
```

### Scenario: existing module exclusions remain explicit

```gherkin
Scenario Outline: Preserve deliberate M1 module exclusions
  Given a reachable module uses <form>
  When Dou prepares the program
  Then Dou rejects the program before execution
  And the diagnostic identifies the unsupported Dou module form

  Examples:
    | form |
    | a default import |
    | a default export |
    | a namespace import |
    | a re-export |
    | a mutable runtime export |
    | a bare module specifier |
    | an absolute module specifier |
    | a relative module specifier without an explicit `.ts` extension |
```

M4 does not add top-level await, dynamic import, CommonJS, package resolution, default exports, namespace imports, re-exports, or mutable runtime exports.

---

## 7. Invalid TypeScript syntax and Dou program semantics are different failures

M4 distinguishes a source-language parse failure from a valid source form that Dou intentionally excludes.

### Scenario: malformed TypeScript remains a frontend error

```gherkin
Scenario: Report invalid TypeScript syntax
  Given a source file contains syntactically invalid TypeScript
  When Dou prepares the program
  Then preparation fails before execution
  And the error identifies the source file and location when available
  And Dou does not need to reimplement TypeScript parsing merely to own the diagnostic boundary
```

### Scenario: valid syntax with unsupported Dou semantics is a Dou error

```gherkin
Scenario: Report an unsupported Dou form separately from malformed syntax
  Given a source file is syntactically valid TypeScript
  But it uses a program form deliberately excluded by Dou
  When Dou prepares the program
  Then the diagnostic describes the Dou exclusion
  And it does not misrepresent the form as malformed TypeScript
```

---

## 8. Complete validation still precedes execution

M4 extends the existing M1 safety boundary rather than creating a second validation phase after execution has begun.

```gherkin
Feature: Reject an invalid complete program before side effects
```

### Scenario: unsupported source in a dependency prevents all execution

```gherkin
Scenario: Invalid reachable module starts no user code
  Given the entry module is valid
  And a reachable dependency contains a Dou-unsupported program form
  And another reachable module would perform `dou.fs.writeText`
  When Dou prepares the complete program
  Then preparation fails before runtime execution begins
  And the filesystem side effect does not start
```

### Scenario: all reachable modules satisfy the contract first

```gherkin
Scenario: Program contract applies to the complete graph
  Given a multi-module Dou program
  When Dou prepares the program
  Then every reachable module is validated under the same Dou program contract
  Before the first module executes
```

---

## 9. Native TypeScript runtime contract

The runtime API and the TypeScript API are one product surface.

The current public runtime surface is:

```text
console.log(...values)

dou.sleep(milliseconds)

dou.fs.readText(path)
dou.fs.writeText(path, text)
```

M4 makes that surface known to TypeScript-aware tooling.

```gherkin
Feature: Type-check and complete native Dou globals
```

### Scenario: `dou` is known to TypeScript tooling

```gherkin
Scenario: Editor recognizes the native Dou global
  Given a Dou project opened by a standard TypeScript-aware editor
  And the project uses the M4 Dou TypeScript environment
  When a developer writes `dou.`
  Then `dou` is a known global
  And the tooling can expose `sleep` and `fs`
  And the application source does not need to declare `dou` itself
```

### Scenario: `dou.sleep` has the runtime signature

```gherkin
Scenario: Tooling knows sleep
  Given the M4 Dou TypeScript environment
  Then `dou.sleep` accepts a number
  And its return type is `Promise<void>`
```

### Scenario: filesystem text APIs have the runtime signatures

```gherkin
Scenario: Tooling knows the M3 filesystem surface
  Given the M4 Dou TypeScript environment
  Then `dou.fs.readText` accepts a string path
  And returns `Promise<string>`
  And `dou.fs.writeText` accepts a string path and string text
  And returns `Promise<void>`
```

### Scenario: `console.log` is owned by Dou tooling

```gherkin
Scenario: Tooling knows the console surface actually provided by Dou
  Given the M4 Dou TypeScript environment
  Then `console.log` is known without depending on browser or Node host typings
  And it accepts ordinary JavaScript values
  And its return type is `void`
```

---

## 10. The default TypeScript environment must not lie about the host

A productive TypeScript runtime must make editor-visible host capabilities match runtime-visible host capabilities.

M4 does not need to redefine ECMAScript standard-library types. It must prevent unrelated host environments from becoming Dou's implicit API.

```gherkin
Feature: Keep host typings aligned with the Dou runtime
```

### Scenario Outline: unsupported host global is not provided by Dou

```gherkin
Scenario Outline: Do not advertise a foreign host API by default
  Given a project uses only the default M4 Dou TypeScript environment
  When source refers to `<global>`
  Then Dou's own TypeScript environment does not declare that host global

  Examples:
    | global |
    | `window` |
    | `document` |
    | `process` |
    | `require` |
    | `module` |
    | `fetch` |
```

This does not prevent a user or future compatibility feature from adding separate declarations deliberately. It means those environments are not part of native Dou by accident.

### Scenario: ECMAScript language built-ins remain available

```gherkin
Scenario: Standard language built-ins required by current Dou programs remain typed
  Given the M4 Dou TypeScript environment
  Then ordinary ECMAScript language types required by M0-M3 programs remain available
  Including Promise, Error, TypeError, RangeError, Array, JSON, Math, String, Number, and Boolean
```

The SDD must choose the smallest standard TypeScript library configuration consistent with the pinned Goja behavior that Dou actually tests. M4 does not create a custom replacement for TypeScript's standard library declarations.

---

## 11. No manual declaration inside application source

M4 must solve the product contract, not merely document a workaround.

### Scenario: application source remains ordinary TypeScript

```gherkin
Scenario: User source does not carry runtime declarations
  Given a Dou project uses the M4 TypeScript environment
  When a developer writes a normal `.ts` module
  Then the module does not need a local `declare const dou` statement
  And it does not need a copied ad hoc Dou interface
  And it does not need a triple-slash declaration reference in each source file
```

The SDD decides the smallest project/distribution mechanism by which a standard TypeScript language service discovers Dou's declarations.

---

## 12. Runtime declarations and runtime behavior cannot drift

```gherkin
Feature: Keep the TypeScript and runtime surfaces consistent
```

### Scenario: every declared native capability exists at runtime

```gherkin
Scenario: Declaration does not invent a runtime API
  Given a public native member is included in the M4 Dou TypeScript contract
  When a program accesses that member at runtime
  Then the corresponding native runtime member exists
```

### Scenario: every current public runtime capability is typed

```gherkin
Scenario: Runtime API is not invisible to TypeScript
  Given a public native capability implemented by M0-M3
  Then the M4 TypeScript contract includes that capability
```

### Scenario: incompatible signatures fail validation

```gherkin
Scenario: Tooling rejects an obviously incompatible native call
  Given a project uses the M4 Dou TypeScript environment
  When source calls a native Dou function with a statically incompatible argument type
  Then standard TypeScript tooling can report the type incompatibility
```

M4 does not remove runtime argument validation. JavaScript may bypass static types, and host APIs must continue to defend their runtime boundary.

---

## 13. `dou run` remains execution, not a semantic type checker

M4 gives TypeScript tooling an accurate environment, but it does not silently redefine `dou run` as `tsc --noEmit`.

### Scenario: runtime execution does not claim full semantic type checking

```gherkin
Scenario: M4 does not add a hidden type-check phase to `dou run`
  Given TypeScript source is syntactically valid
  And it satisfies Dou's program-form rules
  But it contains a semantic TypeScript type error unrelated to runtime preparation
  When the user runs `dou run`
  Then M4 does not claim that Dou performs full TypeScript semantic checking
```

A future `dou check` or stronger TypeScript-Go integration requires its own product justification and milestone.

---

## 14. Frontend-to-Goja compatibility contract

M4 does not expose an ECMAScript edition as Dou's language level. Instead, accepted Dou programs must be proven to survive the current frontend-to-engine path.

```gherkin
Feature: Keep accepted TypeScript executable on the pinned engine
```

### Scenario Outline: representative accepted syntax reaches Goja correctly

```gherkin
Scenario Outline: Accepted source has correct observable behavior
  Given a Dou program uses `<construct>`
  And that construct is part of the accepted M4 compatibility corpus
  When Dou prepares and runs the program
  Then the frontend output compiles on the pinned Goja engine
  And the program produces the expected observable result

  Examples:
    | construct |
    | TypeScript type annotations and interfaces erased before execution |
    | async function and await inside that async function |
    | optional chaining |
    | nullish coalescing |
    | classes |
    | destructuring |
    | object and array spread |
    | template literals |
```

This corpus is not a claim that Dou implements ECMAScript syntax itself. It is a regression contract for the current TypeScript-to-Goja boundary.

### Scenario: frontend implementation may evolve behind the contract

```gherkin
Scenario: Lowering implementation can change without redefining Dou source
  Given an accepted Dou program covered by the compatibility contract
  When the frontend implementation or internal target changes in a future approved change
  Then the program remains accepted and behaviorally compatible unless Dou explicitly changes its program contract
```

---

## 15. Diagnostics owned by the correct boundary

M4 owns diagnostics for M4 program-contract decisions. It does not turn all runtime error wording into M4 scope.

### Scenario: Dou-owned rejection is concise and source-oriented

```gherkin
Scenario: Unsupported program form names the actual Dou restriction
  Given source uses a deliberately unsupported Dou program form
  When preparation fails
  Then the error identifies the source file
  And identifies the unsupported form
  And does not expose an irrelevant internal frontend target as the reason
```

### Scenario: frontend syntax error retains useful location

```gherkin
Scenario: Invalid syntax reports source location
  Given the frontend detects malformed TypeScript syntax
  When program preparation fails
  Then the error includes the source filename
  And includes line and column information when the frontend provides them
```

M4 does **not** standardize filesystem host error wording, redesign unhandled Promise rejection formatting, or create a general diagnostic framework. Those are hardening concerns unless a concrete M4 requirement depends on them.

---

## 16. Existing runtime semantics remain unchanged

### Scenario: async lifecycle remains M2 behavior

```gherkin
Scenario: M4 does not add a second async model
  Given a valid program uses `dou.sleep`
  When the Promise settles
  Then Promise semantics remain Goja-owned
  And host work still uses the existing Dou owner and liveness model
```

### Scenario: filesystem lifecycle remains M3 behavior

```gherkin
Scenario: M4 does not redesign filesystem execution
  Given a valid program uses `dou.fs.readText` or `dou.fs.writeText`
  When host I/O runs
  Then the M3 concurrency, liveness, UTF-8, and failed-run isolation contracts remain unchanged
```

---

## 17. Self-contained runtime remains a requirement

### Scenario: running a Dou program still needs no external JavaScript executable

```gherkin
Scenario: M4 does not make runtime execution depend on Node or an external TypeScript CLI
  Given the Dou binary was built successfully
  And Node, npm, tsc, and an esbuild executable are absent from PATH
  When a valid M4 program is executed with `dou run`
  Then the program can still execute using the in-process Dou frontend and runtime
```

The editor/tooling contract may use standard TypeScript-aware tooling for development-time type understanding. That tooling is not a runtime dependency of the built Dou binary.

---

## 18. How would the creators of Go do it?

### Applicable principles

- **Documented Go principle:** Go keeps the language specification, compiler behavior, package APIs, and standard tooling explicit rather than making hidden runtime environments part of the language.
- **Documented Go principle:** the Go toolchain reports statically knowable program failures before a program executes.
- **Documented Go principle:** exported APIs are explicit contracts; tooling derives useful information from those contracts rather than from hidden runtime mutation.
- **Documented Go principle:** Go favors a small toolchain and direct mechanisms over additional framework layers.
- **Documented Go principle:** compatibility is preserved deliberately; implementation changes should not silently redefine valid source behavior.

### Application to this behavior

**Dou inference:** M4 should make one current program contract explicit instead of introducing another compiler architecture.

**Dou inference:** rules that Dou already owns, such as the native module model and unsupported top-level await, should be validated before execution and reported as Dou rules.

**Dou inference:** a TypeScript-first runtime must publish the TypeScript shape of the native runtime it exposes. A runtime-only global that standard TypeScript tooling cannot understand is an incomplete public API.

**Dou inference:** the default TypeScript host environment should describe Dou, not silently inherit browser or Node host globals that the runtime does not implement.

**Dou inference:** esbuild remains a concrete lowering dependency and Goja remains the concrete engine. M4 does not introduce interfaces, registries, adapters, or an intermediate representation merely to make those roles look abstract.

### Complexity we avoid

M4 deliberately avoids:

```text
Dou TypeScript parser/compiler
Dou semantic type checker
Dou language server
VS Code extension
custom replacement for TypeScript standard lib declarations
JavaScript engine abstraction
frontend provider/registry
stable Dou IR
ECMAScript target selector
Node type compatibility
DOM/Web API type compatibility
new host API namespaces
```

### Deviations

None.

---

## 19. Behavior preserved from M0-M3

M4 must preserve at least:

```text
dou run <file.ts>
explicit relative .ts imports
static complete module graph
named imports and exports supported by M1
dependency-first initialization
cycle rejection
complete validation before execution
one Goja owner
Post / Ref / Unref
Promise rejection tracking
dou.sleep semantics
dou.fs.readText semantics
dou.fs.writeText semantics
UTF-8 text boundary
failed-run completion isolation
Pure Go runtime build
no external JavaScript runtime/toolchain dependency during `dou run`
```

---

## 20. Explicitly out of M4

M4 does **not** add:

- top-level await support;
- dynamic imports;
- CommonJS;
- default imports or exports;
- namespace imports;
- re-exports;
- mutable runtime exports;
- package resolution;
- external dependency acquisition;
- npm or `node_modules`;
- URL imports;
- JSX or TSX;
- binary data APIs;
- additional filesystem operations;
- environment variables or program arguments;
- networking or HTTP;
- subprocesses;
- permissions;
- workers;
- a test runner;
- a formatter;
- a linter;
- `dou build`;
- `dou check`;
- full TypeScript semantic type checking inside `dou run`;
- a Dou LSP;
- a VS Code extension;
- source maps beyond any concrete requirement necessary to preserve existing diagnostics;
- a new compiler frontend abstraction;
- an engine abstraction;
- a new intermediate representation;
- general runtime diagnostic cleanup unrelated to the program contract;
- cross-platform CI expansion unless required separately as hardening.

---

## 21. Acceptance matrix

| Area | M4 acceptance |
|---|---|
| Existing M0-M3 valid programs | preserve behavior |
| Top-level await | rejected as an explicit Dou rule |
| Dynamic import | rejected as an explicit Dou rule |
| Existing M1 exclusions | remain explicit Dou rules |
| Malformed TypeScript | rejected before execution with useful source location |
| Complete graph | all reachable modules satisfy contract before execution |
| `dou` in TypeScript tooling | known |
| `dou.sleep` type | `(milliseconds: number) => Promise<void>` |
| `dou.fs.readText` type | `(path: string) => Promise<string>` |
| `dou.fs.writeText` type | `(path: string, text: string) => Promise<void>` |
| `console.log` | known from Dou environment, not browser/Node dependency |
| Foreign host globals | not declared by native Dou environment |
| Runtime/declaration drift | rejected by contract tests |
| Runtime argument validation | preserved |
| `dou run` semantic type checker | not introduced |
| Frontend target/version | internal detail |
| Accepted frontend→Goja constructs | behaviorally tested |
| Node/npm/tsc at runtime | not required |
| New host capabilities | none |

---

## 22. M4 Definition of Done

M4 is complete only when all of the following are true:

```text
[ ] the accepted M0-M3 program surface still works
[ ] top-level await is rejected as a Dou program rule, not an esbuild target accident
[ ] dynamic import and existing M1 exclusions remain Dou-owned failures
[ ] the complete reachable graph is validated before any user code executes
[ ] Dou owns canonical TypeScript declarations for every current native global
[ ] a standard TypeScript-aware editor can understand the Dou environment through the M4 project/distribution mechanism
[ ] user source does not need ad hoc `declare const dou` declarations
[ ] the native Dou type environment does not implicitly advertise Node or browser host APIs
[ ] runtime public surface and TypeScript declarations are checked against drift
[ ] representative accepted TypeScript constructs execute correctly through the current frontend on pinned Goja
[ ] frontend lowering target remains an internal implementation detail
[ ] `dou run` remains self-contained and does not gain hidden Node/npm/tsc runtime dependencies
[ ] no new host capability is added
[ ] no speculative parser/compiler/LSP/engine/frontend abstraction is introduced
[ ] all M0-M3 tests remain green
[ ] M4 behavior tests are green
[ ] BDD and SDD explicitly answer "How would the creators of Go do it?"
```

---

## 23. Final M4 rule

M4 is successful when this statement becomes true:

> **Dou decides what TypeScript program it accepts, TypeScript tooling can accurately describe the native Dou environment, and Goja remains responsible only for executing the ECMAScript that reaches it.**

Or, more compactly:

```text
Dou owns the program.
Goja executes ECMAScript.
Dou owns the host.
```
