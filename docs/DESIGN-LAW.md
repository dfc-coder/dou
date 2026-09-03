# Dou Design Law

**Status:** Canonical  
**Authority:** Normative for all Dou design work  
**Applies to:** BDDs, SDDs, ADRs, APIs, runtime, tooling, frontend/compiler work, and architectural changes  
**Principle:** One runtime. One way.

> This guide is design law for Dou. Any design that conflicts with it must be corrected explicitly before implementation continues.

## 1. Mandatory question

Every Dou BDD and SDD MUST explicitly answer:

> **How would the creators of Go do it?**

This is a design filter, not an attribution of a specific Dou decision to the Go team.

Every answer must distinguish:

1. **Documented Go principle:** behavior or philosophy supported by official Go documentation, talks, source code, or standard-library practice.
2. **Dou design inference:** the concrete decision Dou derives from those principles and the current requirement.

Human review validates fidelity to the Thesis and this Design Law. It must not be used as a menu for choosing between alternatives when the evidence already points to one simpler solution.

## 2. Native-TypeScript invariant

The canonical and implemented Dou path is:

```text
TypeScript
   ↓
Dou
   ↓
Go / OS
```

A design must not make any of the following part of Dou's execution model:

```text
JavaScript generation for execution
JavaScript as a stable/intermediate execution representation
JavaScript AST as the runtime program model
a JavaScript engine
a JavaScript runtime
Node.js as an execution dependency
```

N6 removed the historical Goja/esbuild/tdewolff bootstrap. There is no fallback path or engine selector in the current runtime.

Rejected by default:

```text
Engine
EngineFactory
EngineRegistry
BackendSelector
GojaAdapter
NativeEngineAdapter
--engine
--backend
```

The existence of historical bootstrap code is not evidence that Dou needs interchangeable engines.

## 3. Decision rule

When several solutions are technically valid, Dou prefers, in this order:

```text
simplest solution that completely solves the current problem
        ↓
standard Go primitives
        ↓
explicit composition
        ↓
small concrete data structures
        ↓
abstraction only after a second real need exists
        ↓
one obvious path
```

A deviation is accepted only for a concrete reason such as correctness, safety, required compatibility, demonstrated performance, or a real external constraint.

"For flexibility", "for the future", "because another runtime does it", or "because we may need a second backend" are not sufficient reasons.

## 4. Mandatory design checklist

Every BDD/SDD must answer:

1. What is the smallest complete behavior required now?
2. What is the simplest implementation that satisfies it?
3. Can Go or the standard library solve the host/runtime part directly?
4. Does each new abstraction answer a current need?
5. Is there one preferred native path?
6. Are expected failures represented explicitly?
7. Is `panic` reserved for broken internal invariants?
8. Are ownership, concurrency, and lifecycle visible?
9. Are state and dependencies visible?
10. Can the main flow be followed without factories, registries, managers, providers, or adapters?
11. Does the design preserve the native-TypeScript invariant?
12. Does it preserve accepted TypeScript behavior instead of accidentally creating a new dialect?
13. Are optimizations justified by measurements or required semantics?
14. What complexity can be removed while preserving the requirement?

## 5. Law of simplicity

Dou does not introduce architecture to protect itself from hypothetical future requirements.

```text
current need
    ↓
concrete solution
    ↓
second real need
    ↓
only then evaluate abstraction
```

Rejected by default:

```text
Factory with one construction
Manager with no real lifecycle
Provider used only as indirection
Registry with one implementation
Strategy with one strategy
Adapter around a deliberately chosen dependency
Interface defined before real substitution exists
compiler stage with no current semantic need
optimizer with no measured bottleneck
```

A new package is justified by a real responsibility boundary, not by architectural symmetry.

## 6. Law of TypeScript semantics

Dou executes TypeScript natively, but native execution does not grant permission to invent stronger semantics silently.

Rules:

- accepted TypeScript syntax and observable behavior are product contracts;
- type annotations may be parsed and retained without becoming runtime guarantees;
- semantic type checking is introduced only by an explicit milestone or contract change;
- optimization must preserve accepted behavior;
- a faster implementation that changes behavior is not an optimization;
- `any`, `unknown`, coercion, errors, async behavior, objects, functions, and other language semantics are implemented only to the extent required by the accepted Dou contract, then extended deliberately.

If Dou eventually uses static type information for optimization, the optimized path must remain behaviorally equivalent to the accepted program semantics or be guarded by an explicit language-contract change.

## 7. Law of executable representation

Dou may use an internal executable representation because execution, suspension, continuation, and future optimization require concrete runtime state.

The representation must be:

- owned by Dou;
- non-JavaScript;
- private to the implementation;
- as small as current behavior requires;
- explicit enough to test and reason about.

Do not create a general compiler framework before one exists naturally.

A simple instruction sequence is preferable to a graph of compiler abstractions when it fully solves the current execution problem.

## 8. Law of dependencies

Dependencies must be visible and justified.

Before adding one, ask:

```text
Does Go/stdlib already solve this well enough?
Does the dependency remove more complexity than it introduces?
Is its public API stable enough for the responsibility we give it?
Could it accidentally become Dou's architecture?
Does it violate the native-TypeScript invariant?
```

An implementation dependency must never automatically become Dou's conceptual model.

Historical bootstrap example:

```text
esbuild          = bootstrap TypeScript lowering dependency
Goja             = bootstrap JavaScript execution dependency
tdewolff JS AST  = bootstrap JavaScript analysis dependency
Dou              = owner of the product/runtime contract
```

N6 deleted those dependencies instead of wrapping them in permanent adapters. The current runtime has no external Go module dependencies. This is not a prohibition on future dependencies; it is the current simplest complete state.

CI must reject reintroduction of the previous JavaScript-execution dependency families.

## 9. Law of ownership and concurrency

Concurrency must have visible ownership.

The canonical rule is engine-independent:

```text
Go host work may be concurrent.
Dou program execution has explicit ownership.
Host results return through the runtime boundary.
```

Worker goroutines may perform host work and carry pure Go data. They must not execute or mutate runtime-owned TypeScript program state directly.

Channels, mutexes, goroutines, wait groups, and atomics are used for concrete invariants, not as architectural decoration.

The native runtime may retain mechanisms analogous to historical `Post`, `Ref`, `Unref`, and run-state publication gates only where they solve real execution, liveness, cancellation, or stale-completion problems.

## 10. Law of async behavior

Async semantics exposed to TypeScript belong to Dou.

The runtime explicitly owns the behavior required by the accepted contract, including Promise state, continuation scheduling, and `await` resume semantics.

Do not add a general scheduler, timer manager, task framework, or reactor when a small queue plus Go primitives solve the current requirement.

The implementation may distinguish:

```text
ready runtime work
future host work
microtask/continuation work
```

only when language/runtime behavior requires that distinction.

Ordering guarantees must be tested where they are observable.

## 11. Law of errors

Dou classifies failures by ownership rather than by JavaScript-engine mechanisms.

```text
expected host/build/frontend failure → error
program/runtime failure              → Dou runtime error value / propagated error
broken internal invariant            → panic
```

Rules:

- never ignore an `error` without an explicit reason;
- do not use `panic` for normal user/control-flow failures;
- do not add a global `recover` that hides broken invariants;
- diagnostics should preserve source identity where available;
- host failures should cross the TypeScript boundary in one predictable native form.

Goja-specific exception handling is historical bootstrap behavior and is not present in the current canonical runtime.

## 12. Law of one path

A Dou feature has one native way to work.

Before adding a second path, demonstrate a real case the first path cannot satisfy.

Examples of things that do not justify a second path:

```text
migration convenience
benchmark experimentation
possible future compatibility
historical bootstrap implementation
possible future JIT
```

Experiments belong on branches or isolated tests until they prove a product need. They do not become runtime switches by default.

> **Compatibility is a feature. It is not the architecture.**

## 13. Law of traceability

A developer who knows Go should be able to follow the primary path without reconstructing a private framework.

Prefer:

- concrete names;
- early returns;
- explicit errors;
- ordinary structs and slices;
- packages with recognizable responsibilities;
- local state when possible;
- few layers of indirection;
- comments that explain why.

If explaining the flow requires first explaining a framework Dou invented, simplify the design.

## 14. Runtime/frontend package discipline

The preferred top-level implementation responsibilities are:

```text
internal/frontend   parse and represent accepted TypeScript syntax
internal/module     build/validate/link the complete program
internal/runtime    execute program state and expose host capabilities
cmd/dou             process orchestration and diagnostics
```

Do not introduce packages such as these until a concrete need separates them:

```text
engine
backend
optimizer
jit
scheduler
provider
registry
manager
compiler_pipeline
```

A future package split is allowed when one existing package acquires two genuinely independent responsibilities and the split makes the main flow simpler.

## 15. Migration discipline

The native-core migration followed this rule:

```text
KEEP   product behavior already correct
ADAPT  engine-bound implementation around correct behavior
DELETE JavaScript-specific bootstrap plumbing
NEW    only the native execution primitives required to regain parity
```

N6 completed that migration. Accepted M0-M5 user-visible tests now run on the sole native execution path, and JavaScript execution dependencies are removed.

Future migrations must follow the same principle: temporary compatibility machinery must not become permanent architecture without a demonstrated product requirement.

## 16. Rule for studying other runtimes and compilers

Dou may study Go, TypeScript-Go, V8, Goja, QuickJS, Bun, Deno, Node, Bento, Lua, Python, JVM implementations, WASM runtimes, and compiler literature.

Ask:

> What problem does this mechanism solve?

Not:

> How do we copy this architecture?

Every adopted mechanism must be justified again from Dou's current requirement.

## 17. Mandatory BDD section

Every BDD must contain at least:

```markdown
## How would the creators of Go do it?

### Applicable principles
- ...

### Application to this behavior
- ...

### Native-TypeScript impact
- ...

### Complexity we avoid
- ...

### Deviations
- None.
```

The BDD defines observable behavior and should avoid prescribing implementation mechanics unless they are themselves a product requirement.

## 18. Mandatory SDD section

Every SDD must contain at least:

```markdown
## How would the creators of Go do it?

### Technically possible solution
...

### Go-aligned solution
...

### Dou decision
...

### Native-TypeScript check
...

### What we deliberately do NOT build
...

### Evidence
- Documented principle: ...
- Dou inference: ...

### Deviations and justification
- None.
```

The SDD must show both what can be built and what should be built.

## 19. Deviation rule

Any deviation from this guide must be documented in the same document that proposes it.

It must include:

```text
rule being deviated from
concrete reason
simple alternative rejected
complexity cost accepted
criterion that would allow the deviation to be removed later
```

## 20. Design Definition of Done

A Dou design is not ready for implementation until:

```text
[ ] answers: How would the creators of Go do it?
[ ] distinguishes documented evidence from Dou inference
[ ] identifies the smallest complete behavior
[ ] identifies the simplest complete implementation
[ ] preserves the native-TypeScript invariant
[ ] preserves accepted TypeScript semantics
[ ] justifies every new abstraction
[ ] justifies every new dependency
[ ] defines ownership/lifecycle when concurrency exists
[ ] defines expected failures vs invariants
[ ] preserves one preferred native path
[ ] explicitly states what is NOT being built
[ ] documents every deviation
[ ] explains the main flow end-to-end
[ ] human review validates fidelity to Thesis and Design Law
```

## 21. Precedence

This Design Law and `THESIS.md` take precedence over accidental or historical implementation choices.

If an earlier BDD, SDD, README, test, existing code path, or external reference conflicts with the native-TypeScript invariant, classify the conflict explicitly:

```text
product behavior worth preserving
or
historical implementation detail to replace
```

Do not preserve an engine-specific mechanism merely because an old document or test once encoded it.

## 22. Final rule

Before approving a new piece of Dou architecture, ask:

> **What can we remove and still solve the current problem correctly?**

If something can be removed without losing required capability, there must be a strong reason to keep it.

**One runtime. One way.**
