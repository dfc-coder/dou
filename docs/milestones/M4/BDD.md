# Dou — M4 Behavior-Driven Design

**Status:** Reviewed and accepted  
**Milestone:** M4  
**Objective:** Own the TypeScript program contract  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M0-M3 prove that Dou can execute TypeScript, compose a static local program, perform asynchronous host work, and perform local text file I/O safely.

M4 makes that runtime explicitly TypeScript-first at the program boundary.

> **Dou owns the TypeScript program contract and publishes the canonical TypeScript declaration of its native runtime surface.**

M4 adds no new host capability and no new tooling product.

---

## 2. Architectural rule

The conceptual architecture is:

```text
TypeScript
    ↓
Dou frontend / program rules
    ↓
Goja
    ↕
Dou host runtime
```

The current and intended frontend evolution is:

```text
TypeScript
    ↓
Dou frontend
  ├─ today: esbuild + internal JavaScript AST
  └─ future: official TypeScript-Go
             when a suitable stable public embeddable API exists
    ↓
Goja
    ↕
Dou host runtime
```

This is **one frontend responsibility evolving over time**, not multiple selectable frontends.

The distinction is mandatory:

> **JavaScript is not Dou's programming model, product model, public compilation target, or stable intermediate representation. It is only an internal representation required by the current frontend-to-Goja implementation.**

Therefore:

```text
TypeScript                         public programming model
Dou program rules                 product semantics
Goja                              ECMAScript execution semantics
JavaScript emitted by esbuild     internal detail
JavaScript AST                    internal detail
esbuild target                    internal detail
```

A future move to the official TypeScript-Go frontend may change or remove current JavaScript analysis mechanics without changing the Dou program contract. M4 does not add a frontend interface, selector, registry, factory, or alternate execution path in anticipation of that future.

---

## 3. M4 contract

```text
Programming model                     TypeScript
Program contract owner                Dou
ECMAScript execution owner            Goja
Host runtime owner                    Dou
JavaScript representation             internal only
Current frontend dependency           esbuild Go API
Current program-analysis AST          internal JavaScript AST
Future frontend direction             official TypeScript-Go when embeddable API is suitable
New host capabilities                 none
M0-M3 valid behavior                  preserved
Unsupported Dou forms                 rejected before execution
Classification source                 program structure, not frontend error wording
Canonical native TypeScript declaration required
IDE/editor integration                not part of M4
Project initialization                not part of M4
Semantic type checking in dou run     not added
Second frontend/execution path        not added
Frontend abstraction/registry         not added
Engine abstraction                    not added
```

---

## 4. One Dou program contract

```gherkin
Feature: Dou owns program validity
```

```gherkin
Scenario: Preserve existing valid programs
  Given a TypeScript program valid under the accepted M0-M3 contracts
  When Dou prepares and runs it after M4
  Then its observable runtime behavior remains valid
  And M4 requires no source rewrite merely to adopt the program contract
```

```gherkin
Scenario: Program validity is independent from frontend implementation details
  Given source uses a form that Dou intentionally supports or rejects
  When Dou prepares the program
  Then the decision follows the Dou program contract
  And not an ECMAScript target label
  And not incidental frontend diagnostic wording
```

---

## 5. Dou-owned unsupported forms

M4 does not broaden the M1-M3 program model.

```gherkin
Scenario: Reject top-level await as a Dou rule
  Given a reachable module contains top-level await
  When Dou prepares the complete program
  Then Dou identifies top-level await from program structure
  And rejects the complete program before any module executes
  And the diagnostic identifies top-level await as unsupported by Dou
  And the diagnostic does not describe an internal esbuild target as the product reason
```

```gherkin
Scenario: Reject dynamic import as a Dou rule
  Given a reachable module contains `import(...)`
  When Dou prepares the complete program
  Then Dou identifies dynamic import from program structure
  And rejects the complete program before execution
```

```gherkin
Scenario Outline: Preserve M1 module exclusions
  Given a reachable module uses <form>
  When Dou prepares the complete program
  Then Dou rejects the program before execution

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

## 6. Invalid TypeScript and unsupported Dou semantics remain different

```gherkin
Scenario: Malformed TypeScript remains a frontend syntax failure
  Given a source file contains syntactically invalid TypeScript
  When Dou prepares the program
  Then preparation fails before execution
  And the error preserves useful source location when available
```

```gherkin
Scenario: Valid TypeScript can still be unsupported by Dou
  Given a source file is syntactically valid TypeScript
  But uses a program form deliberately excluded by Dou
  When Dou prepares the program
  Then the failure identifies the Dou exclusion
  And does not misrepresent the source as malformed TypeScript
```

Dou does not reimplement the TypeScript parser merely to own product semantics.

---

## 7. Complete graph validation remains before execution

```gherkin
Scenario: Invalid reachable source starts no user code
  Given the entry module is valid
  And a reachable dependency violates the Dou program contract
  And another reachable module would perform a host side effect
  When Dou prepares the complete program
  Then preparation fails before runtime execution begins
  And that host side effect does not start
```

Every reachable module must satisfy the same Dou program contract before the first module executes.

---

## 8. Canonical TypeScript declaration

The runtime API and its TypeScript description are one public product surface.

M4 publishes one canonical Dou-owned declaration for the current native surface:

```text
console.log(...values)

dou.sleep(milliseconds)

dou.fs.readText(path)
dou.fs.writeText(path, text)
```

```gherkin
Scenario: Current runtime surface has a canonical TypeScript declaration
  Given a public native capability implemented by M0-M3
  Then the canonical Dou TypeScript declaration includes that capability
  And describes its actual public signature
```

```gherkin
Scenario: Canonical declarations match the actual runtime
  Given a native member is declared by Dou
  Then that member exists in the runtime
  And native signatures are not widened to `any` merely for convenience
```

The declaration must represent at least:

```text
dou.sleep(milliseconds: number): Promise<void>
dou.fs.readText(path: string): Promise<string>
dou.fs.writeText(path: string, text: string): Promise<void>
console.log(...values): void
```

M4 does not require automatic editor discovery of that declaration. Distribution, project configuration, IDE integration, and editor-specific discovery are separate tooling concerns.

---

## 9. JavaScript remains an implementation detail

```gherkin
Feature: Prevent the current JavaScript implementation from becoming the product model
```

```gherkin
Scenario: Internal representation is not a public contract
  Given the current frontend emits JavaScript internally
  And Dou currently analyzes a JavaScript AST
  Then Dou does not expose that JavaScript representation as its programming model
  And does not define a stable Dou IR around it
  And does not advertise an ECMAScript target as the Dou language level
```

```gherkin
Scenario: Frontend implementation can change behind the Dou contract
  Given a future approved frontend can prepare the same accepted TypeScript program
  When the current esbuild and JavaScript-AST mechanics are replaced or removed
  Then the Dou program contract remains the authority
  And the product does not expose multiple frontend choices
```

---

## 10. Runtime remains self-contained

```gherkin
Scenario: M4 adds no external JavaScript runtime dependency
  Given the Dou binary was built successfully
  And Node, npm, tsc, and an esbuild executable are absent from PATH
  When a valid M4 program is executed with `dou run`
  Then the program still executes using the in-process Dou frontend and runtime
```

---

## 11. How would the creators of Go do it?

### Applicable principles

- **Documented Go principle:** keep language and toolchain rules explicit.
- **Documented Go principle:** reject statically knowable program errors before execution.
- **Documented Go principle:** prefer direct concrete dependencies over speculative abstraction.
- **Documented Go principle:** preserve compatibility deliberately instead of letting implementation changes redefine valid source accidentally.

### Dou inference

M4 uses the existing concrete frontend and AST rather than introducing another compiler path.

M4 classifies the few program forms it already needs to own using program structure, not by parsing dependency error strings.

M4 publishes a small canonical TypeScript declaration because public runtime behavior without a TypeScript contract is incomplete for a TypeScript-first runtime.

The current esbuild implementation may later be replaced by the official TypeScript-Go frontend when a suitable stable public embeddable API exists. That future replacement does not justify a frontend interface, registry, selector, or parallel path today.

JavaScript remains current implementation plumbing, not Dou's business.

---

## 12. Explicitly out of M4

- new host APIs;
- top-level await support;
- dynamic import support;
- CommonJS;
- external packages or dependency acquisition;
- JSX/TSX;
- binary APIs;
- environment, networking, subprocesses, permissions, or workers;
- full semantic TypeScript checking inside `dou run`;
- `dou check`, `dou test`, or `dou build`;
- `dou init`;
- generated `tsconfig.json`;
- automatic IDE/editor discovery;
- VS Code or other editor integration tests;
- Dou LSP or editor extension;
- Node or DOM compatibility typings;
- TypeScript-Go integration in M4;
- a second esbuild transform pass;
- a second frontend or execution path;
- frontend interface, adapter, provider, factory, registry, or selector;
- engine abstraction;
- stable Dou JavaScript IR;
- public ECMAScript target selection.

---

## 13. Definition of Done

```text
[ ] all accepted M0-M3 programs still behave correctly
[ ] one in-process frontend path remains
[ ] top-level await reaches Dou classification instead of being product-defined by the esbuild target
[ ] dynamic import remains structurally classified and rejected by Dou
[ ] existing M1 exclusions remain explicit Dou rules
[ ] complete graph validation still happens before execution
[ ] Dou-owned unsupported-form classification does not depend on frontend error text
[ ] one canonical Dou TypeScript declaration exists
[ ] the declaration contains the exact current native public surface
[ ] the declaration does not widen native APIs to any for convenience
[ ] runtime/declaration drift is covered by direct contract tests
[ ] JavaScript and the JavaScript AST remain explicitly documented as internal implementation details only
[ ] future TypeScript-Go adoption is documented as replacement of the concrete frontend, not as a second frontend choice
[ ] no stable Dou IR is introduced
[ ] no second esbuild transform is introduced
[ ] no IDE/editor integration or project-initialization feature is introduced
[ ] dou run remains self-contained
[ ] no new host capability is added
[ ] all M0-M3 tests remain green
[ ] M4 behavior tests are green
```

---

## 14. Final M4 rule

> **Dou owns the TypeScript program. JavaScript is only an internal implementation step. Goja executes ECMAScript. Dou owns the host.**

Compactly:

```text
M4
→ program contract
→ canonical TypeScript declaration
```
