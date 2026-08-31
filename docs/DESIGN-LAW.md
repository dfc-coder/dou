# Dou Design Law

**Status:** Canonical  
**Authority:** Normative for all Dou design work  
**Applies to:** BDDs, SDDs, ADRs, APIs, runtime, tooling, and architectural changes  
**Principle:** One runtime. One way.

> This guide is design law for Dou. Any BDD or SDD that does not apply it explicitly is incomplete.

## 1. Mandatory question

Every Dou BDD and SDD MUST explicitly answer:

> **How would the creators of Go do it?**

This is not a decorative question or an appeal to authority. It is a design filter that forces us toward solutions that are simple, explicit, composable, and easy to reason about.

The answer MUST distinguish between:

1. **Documented Go principle:** behavior or philosophy supported by official Go documentation, blog posts, talks, or source code.
2. **Design inference:** a reasonable conclusion for Dou derived from those principles.

We must never attribute a concrete decision to Rob Pike, Russ Cox, Ken Thompson, Robert Griesemer, or the Go team unless they actually expressed it.

### 1.1 Design authority and human review

The Design Law must resolve design decisions whenever the available evidence and current requirement are sufficient.

```text
current requirement
      ↓
documented evidence
      ↓
Design Law
      ↓
one derived Dou decision
      ↓
human review of fidelity
```

Rules:

- A BDD or SDD MUST NOT delegate an architectural choice to the human reviewer when one option is clearly preferred by the Thesis and this Design Law.
- The document must make that decision, explain the documented evidence, and label the Dou-specific inference explicitly.
- Human review validates that the milestone objective is correct and that the derived design faithfully applies the Thesis and Design Law.
- Human review may reject a design because the evidence was misread, a requirement is wrong, or the result violates the law; it is not a menu for choosing architecture by preference.
- Multiple unresolved alternatives are allowed only when the available evidence genuinely cannot distinguish them or when a real external product requirement is missing. The document must explain why the decision cannot yet be derived, and the design is not ready for acceptance while that uncertainty remains.
- Review gates must therefore distinguish **derived design decisions** from **acceptance of the document as a whole**.

## 2. Decision rule

When several solutions are technically valid, Dou prefers, in this order:

```text
simplest solution that completely solves the problem
        ↓
standard Go primitives
        ↓
explicit composition
        ↓
abstraction only after the need exists
        ↓
one obvious path
```

If the most flexible technical solution and the solution most aligned with Go philosophy differ, Dou chooses the latter by default.

A deviation is accepted only for a concrete, measurable reason: correctness, safety, required compatibility, demonstrated performance, or a real external constraint.

## 3. Mandatory design checklist

Every BDD/SDD MUST answer:

1. What is the simplest solution that completely solves the problem?
2. Can we solve it directly with Go or its standard library?
3. Does the proposed abstraction answer a current need or a hypothetical future need?
4. Is there one clear way to perform the operation?
5. Are expected failures represented as `error`?
6. Is `panic` reserved for broken invariants or internal bugs?
7. Do interfaces exist because there is real interchangeable behavior?
8. Are ownership, concurrency, and lifecycle explicit?
9. Are state and dependencies visible?
10. Can the main flow be followed without unnecessary factories, managers, providers, registries, or adapters?
11. Are we using Go's natural strengths instead of copying the architecture of Node, Bun, Bento, or another runtime?
12. What complexity would a Go team reviewer likely ask us to remove?

## 4. Law of simplicity

Dou does not introduce an abstraction to protect itself from a hypothetical future.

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
Factory with no real alternative constructions
Manager with no real lifecycle to manage
Provider used only as unnecessary indirection
Registry with one implementation
Strategy with one strategy
Adapter around a dependency Dou deliberately chose
Interface defined before real substitution exists
```

A small interface can be correct when it naturally emerges from composition, testability, or genuinely interchangeable behavior. Interfaces are not forbidden; speculative interfaces are.

## 5. Law of errors

Dou classifies failures into three categories:

```text
expected Go failure      → error
host failure inside JS   → JavaScript exception
broken internal invariant→ panic
```

Examples:

```text
missing file             → error
invalid TypeScript       → error
initialization failure   → error
throw new Error()        → JavaScript exception propagated as error
console.log write failure→ JavaScript exception
Unref without Ref        → panic
```

Rules:

- Never ignore an `error` without an explicit reason.
- Do not use `panic` for normal control flow.
- Do not add a global `recover` that converts internal bugs into ordinary errors.
- A broken invariant should fail visibly.

## 6. Law of concurrency

Concurrency must have visible ownership.

It is not enough for code to be race-free; it must be possible to explain who owns each resource and where it may be touched.

For Goja in Dou:

```text
Go may be concurrent.
One Goja instance may not.
Dou serializes all Goja access through a single owner.
```

Concurrency is designed with small primitives and explicit responsibilities. Channels, mutexes, goroutines, and atomics are used for concrete needs, not as architectural decoration.

## 7. Law of dependencies

Dependencies must be visible and justified.

Before adding one, ask:

```text
Does Go/stdlib already solve this well enough?
Does the dependency remove more complexity than it introduces?
Could it accidentally become Dou's architecture?
```

An implementation dependency must not automatically become Dou's conceptual model.

M0 example:

```text
esbuild = temporary lowering implementation
Goja    = deliberately chosen engine
Dou     = owner of the runtime and its model
```

## 8. Law of one path

A native Dou feature should have one preferred and obvious way to use it.

Before adding a second path, we must demonstrate that the first cannot satisfy an important real case.

External compatibility may exist, but it must not define the native architecture.

> Compatibility is a feature. It is not the architecture.

## 9. Law of traceability

A developer who knows Go should be able to follow the primary path of a feature without first reconstructing a private framework.

Design should favor:

- concrete names;
- early returns;
- explicit errors;
- packages with recognizable responsibilities;
- local state when possible;
- few layers of indirection;
- comments that explain why, not what the code already says.

If explaining the flow requires explaining the framework we invented first, the design needs simplification.

## 10. Rule for studying other runtimes

Dou may study Bento, Node, Deno, Bun, Goja, QuickJS, and other projects to understand mechanisms.

The correct question is:

> What problem does this mechanism solve?

Not:

> How do we copy this architecture?

Canonical rule:

> **Study mechanisms, not decisions.**

Every adopted mechanism must be justified again from Dou's needs and this Design Law.

## 11. Mandatory BDD section

Every BDD MUST contain at least:

```markdown
## How would the creators of Go do it?

### Applicable principles
- ...

### Application to this behavior
- ...

### Complexity we avoid
- ...

### Deviations
- None.
```

A BDD must verify not only that a feature works, but also observable properties that preserve the simple model: one path, clear errors, no unnecessary external dependencies, and explicit boundaries where relevant.

## 12. Mandatory SDD section

Every SDD MUST contain at least:

```markdown
## How would the creators of Go do it?

### Technically possible solution
...

### Go-aligned solution
...

### Dou decision
...

### What we are deliberately NOT building
...

### Evidence
- Documented principle: ...
- Dou inference: ...

### Deviations and justification
- None.
```

The SDD must explicitly show the difference between what we **can** build and what we **should** build.

## 13. Deviation rule

Any deviation from this guide must be documented in the same document that proposes it.

It must include:

```text
rule being deviated from
concrete reason
simple alternative rejected
complexity cost accepted
criterion that would allow the deviation to be removed later
```

"For flexibility," "just in case," "for the future," or "because other runtimes do it" are not sufficient justifications.

## 14. Design Definition of Done

A Dou design is not ready for implementation until:

```text
[ ] answers: How would the creators of Go do it?
[ ] distinguishes documented evidence from inference
[ ] identifies the simplest complete solution
[ ] justifies every new abstraction
[ ] justifies every new dependency
[ ] defines ownership and lifecycle when concurrency exists
[ ] defines expected failures vs invariants
[ ] preserves one preferred native path
[ ] explicitly states what is NOT being built
[ ] documents every deviation
[ ] explains the main flow end-to-end
[ ] derives architecture decisions instead of delegating resolvable choices to human preference
[ ] human review validates fidelity to the Thesis and Design Law
```

## 15. Precedence

This Design Law takes precedence over accidental decisions in earlier implementations.

If a BDD, SDD, README, existing code, or external reference conflicts with this guide, the conflict must be resolved explicitly before extending that design.

The law does not replace technical evidence. It organizes it.

## 16. Final rule

Before approving a new piece of Dou architecture, ask one final question:

> **What can we remove and still solve the problem correctly?**

If something can be removed without losing required capability, there must be a strong reason to keep it.

**One runtime. One way.**
