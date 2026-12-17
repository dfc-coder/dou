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

Every answer must distinguish documented Go principles from the concrete Dou design inference.

## 2. Native-TypeScript invariant

The canonical Dou path is:

```text
TypeScript
   ↓
Microsoft native TypeScript frontend
   ↓
Dou lowering
   ↓
Dou runtime
   ↓
Go / OS
```

A design must not make any of the following part of Dou's execution model:

```text
JavaScript generation for execution
JavaScript as an execution intermediate
JavaScript AST as the runtime program model
a JavaScript engine
a JavaScript runtime
Node.js as an execution dependency
```

The Microsoft native TypeScript frontend is a compiler/frontend dependency, not an execution backend. It must never be used by Dou to generate JavaScript for execution.

There is no JavaScript fallback, engine selector or dual runtime.

## 3. Full TypeScript compatibility law

TypeScript is the language contract. Dou does not intentionally define a smaller TypeScript dialect.

> **If the declared TypeScript version accepts a construct, that construct belongs to Dou's compatibility target.**

An unsupported valid TypeScript construct is a parser/lowering/runtime implementation gap. It must not be reframed as a product restriction merely because the current implementation lacks it.

This applies separately to:

```text
syntax
semantic/type information
runtime behavior
module behavior
```

The official TypeScript frontend owns grammar. Dou must not maintain a second permanent TypeScript grammar.

Tests measure implemented compatibility. They do not define the boundaries of the TypeScript language.

## 4. Decision rule

When several solutions are technically valid, Dou prefers, in this order:

```text
simplest solution that completely solves the current problem
        ↓
standard Go primitives
        ↓
reuse the authoritative language implementation
        ↓
explicit composition
        ↓
small concrete data structures
        ↓
abstraction only after a second real need exists
        ↓
one obvious path
```

A deviation is accepted only for correctness, safety, required compatibility, demonstrated performance, or a real external constraint.

## 5. Mandatory design checklist

Every BDD/SDD must answer:

1. What is the smallest complete behavior required now?
2. What is the simplest implementation that satisfies it?
3. Can Go or the standard library solve the host/runtime part directly?
4. Is TypeScript-language behavior delegated to the authoritative TypeScript frontend rather than reimplemented unnecessarily?
5. Does each new abstraction answer a current need?
6. Is there one preferred native path?
7. Are expected failures represented explicitly?
8. Is `panic` reserved for broken internal invariants?
9. Are ownership, concurrency, and lifecycle visible?
10. Are state and dependencies visible?
11. Does the design preserve the native-TypeScript invariant?
12. Does it preserve valid TypeScript instead of creating a Dou dialect?
13. Are optimizations justified by measurements or required semantics?
14. What complexity can be removed while preserving the requirement?

## 6. Law of simplicity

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
Engine interface with one engine
compiler pipeline framework with one path
optimizer with no measured bottleneck
```

A real external boundary such as the Microsoft TypeScript compiler API may be isolated in its owning package without inventing a generic frontend registry.

## 7. Law of TypeScript semantics

Native execution does not grant permission to silently change TypeScript semantics.

Rules:

- valid syntax in the declared TypeScript version belongs to Dou's target;
- type annotations can be retained without automatically becoming runtime assertions;
- semantic type-check rejection requires an explicit product decision;
- runtime constructs must preserve TypeScript-observable behavior;
- top-level await is a TypeScript runtime construct and is evaluated natively by Dou;
- a faster implementation that changes behavior is not an optimization.

If static type information is later used for optimization, the optimized path must remain behaviorally equivalent to the accepted program semantics.

## 8. Law of frontend ownership

Microsoft owns TypeScript grammar, AST/program structure, diagnostics and type-system behavior.

Dou owns the boundary from TypeScript program information to Dou execution.

During the current transition:

```text
Microsoft native API  → syntax authority
Dou bootstrap parser  → temporary lowering bridge
```

Target:

```text
Microsoft native API / Go API
          ↓
official AST/program information
          ↓
Dou lowering
```

The bootstrap parser must not become a permanent second TypeScript implementation. New syntax gaps should drive the official AST bridge, not an endless list of hand-written grammar patches.

## 9. Law of executable representation

Dou may use an internal executable representation because execution, suspension, continuation and future optimization require concrete runtime state.

The representation must be:

- owned by Dou;
- non-JavaScript;
- private to the implementation;
- explicit enough to test and reason about;
- independent of how the TypeScript frontend is transported.

Replacing TypeScript IPC with a future direct Go API must not require a runtime rewrite.

## 10. Law of dependencies

Dependencies must be visible and justified.

A dependency is acceptable when it removes substantially more complexity than it adds and preserves Dou's architectural invariant.

The Microsoft native TypeScript compiler qualifies because maintaining the complete TypeScript grammar and checker independently would duplicate the language implementation.

Because the API is not yet stable, Dou MUST:

```text
pin an exact upstream revision
isolate protocol code under internal/frontend
run compatibility tests before upgrading
avoid leaking API handles into module/runtime packages
never request JavaScript emit for execution
```

API instability is managed by the boundary; it is not a reason to reimplement TypeScript.

CI must continue rejecting JavaScript-execution dependency families.

## 11. Law of ownership and concurrency

Concurrency must have visible ownership.

```text
Go host work may be concurrent.
Dou program execution has explicit ownership.
Host results return through the runtime boundary.
```

Worker goroutines may perform host work and carry pure Go data. They must not execute or mutate runtime-owned TypeScript program state directly.

## 12. Law of async behavior

Async semantics exposed by TypeScript belong to Dou's runtime.

That includes:

```text
Promise state
microtasks / continuations
async functions
await
top-level await
async module evaluation
host-work liveness and cancellation
```

A module suspended by top-level await must complete before a dependent module is evaluated.

Do not add a general scheduler framework when a small queue plus Go primitives solves the required semantics.

## 13. Law of errors

Dou classifies failures by ownership:

```text
TypeScript frontend / build / host failure → error
program/runtime failure                   → Dou runtime error / propagated error
broken internal invariant                 → panic
```

Diagnostics should preserve source identity. Internal compiler protocol errors must be presented as frontend errors, not Go panics.

## 14. Law of one path

A Dou feature has one native way to work.

The frontend has one authoritative TypeScript source: Microsoft TypeScript. The runtime has one Dou execution implementation.

Do not introduce:

```text
--engine
--backend
--frontend
JavaScript fallback
legacy parser mode
compatibility runtime
```

The temporary lowering parser is migration code, not a selectable product path.

## 15. Package discipline

The preferred responsibilities are:

```text
internal/frontend   Microsoft TypeScript API boundary and frontend translation
internal/module     build/link/lower the executable program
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

## 16. Migration discipline

A migration is complete only when the old path is no longer a supported alternative.

The JavaScript bootstrap migration deleted Goja/esbuild/tdewolff instead of preserving a second backend. The frontend migration follows the same rule: the hand-written TypeScript grammar is removed as the official AST bridge reaches parity.

Temporary coexistence must have:

- one canonical product path;
- an explicit deletion target;
- regression tests at the replacement boundary;
- no engine/frontend selector.

## 17. Definition of done

A Dou change is not done merely because tests pass.

It is done when:

- requested behavior works;
- valid TypeScript behavior is preserved;
- the simplest complete architecture was used;
- errors and ownership are explicit;
- tests cover observable behavior;
- documentation matches implementation;
- temporary compatibility machinery has a clear deletion path;
- `go test ./...` passes;
- `go test -race ./...` passes;
- `CGO_ENABLED=0 go build ./cmd/dou` passes.
