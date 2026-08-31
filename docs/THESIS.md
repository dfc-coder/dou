# Dou Thesis

**Status:** Canonical  
**Authority:** Defines what Dou is, what it is not, and how it evolves  
**Governed by:** [`DESIGN-LAW.md`](DESIGN-LAW.md)  
**Principle:** One runtime. One way.

> **TypeScript, with Go underneath.**

## 1. Thesis

Dou is a **TypeScript-first** runtime written in Go, with **Goja as its only JavaScript engine**, designed from the beginning around Go's philosophy: simplicity, explicitness, composition, visible ownership, small APIs, and one obvious native path.

The founding question is:

> What would a TypeScript runtime look like if it were designed with Go's philosophy from the beginning?

Dou is not trying to reimplement Node, Deno, Bun, or Bento. It may study their mechanisms, but every decision must be justified again from Dou's needs and the Design Law.

> **Study mechanisms, not decisions.**

## 2. Canonical documentation hierarchy

Dou has one documentation hierarchy:

```text
DESIGN-LAW.md
      │
      │ how we design
      ▼
THESIS.md
      │
      │ what we build and where it is going
      ▼
milestones/Mx/BDD.md
      │
      │ behavior and acceptance criteria
      ▼
milestones/Mx/SDD.md
      │
      │ approved technical design
      ▼
code + tests
```

Rules:

1. `DESIGN-LAW.md` governs **how** design decisions are made.
2. `THESIS.md` governs **what** product/runtime we are building and the conceptual roadmap.
3. Every milestone lives in its own directory and owns its BDD and SDD.
4. The BDD defines behavior before implementation.
5. The SDD defines the technical solution after behavior is clear.
6. Code implements those documents; it does not silently redefine the architecture.
7. If a lower-level document conflicts with a higher-level one, the conflict must be resolved explicitly before work continues.

A milestone is not ready for implementation until its BDD and SDD have been reviewed and accepted.

## 3. Dou identity

### 3.1 TypeScript is the programming model

The user programs in TypeScript.

JavaScript may be emitted internally because Goja executes ECMAScript, but that emitted form is an implementation detail. It is not Dou's conceptual programming model, a public contract, or a separate architectural layer.

Dou is better understood as one product with two explicit responsibilities around a single engine:

```text
                 Dou
┌─────────────────────────────────┐
│ TypeScript source               │
│       ↓                         │
│ Dou frontend                    │
│       ↓                         │
│     Goja  ↔  Dou host runtime   │
└─────────────────────────────────┘
```

The frontend defines and prepares the TypeScript program. Goja executes ECMAScript. The Dou host runtime owns the environment around that execution.

The existence of internal JavaScript does not make Dou a JavaScript runtime with a TypeScript layer on top, and it does not justify an independent IR subsystem before one is needed.

### 3.2 Go is both implementation and design constraint

Go is not only the language Dou is written in.

It also constrains how Dou is designed:

- composition before hierarchies;
- explicit dependencies;
- errors as values for expected failures;
- `panic` reserved for broken invariants or internal bugs;
- concurrency with understandable ownership;
- standard library before frameworks when sufficient;
- interfaces only when a real need demonstrates interchangeable behavior;
- few layers and few jumps of indirection;
- one obvious path for every native capability.

The concrete application of these principles is governed by `DESIGN-LAW.md`.

### 3.3 Goja is the only engine

Dou uses Goja directly.

There is no engine abstraction built in preparation for hypothetical replacements.

There is no:

```text
Engine
EngineFactory
EngineRegistry
BackendSelector
GojaAdapter
```

If a real need to replace the engine appears in the future, that need must justify the abstraction on its own.

Until then, the relationship is direct:

```text
Dou frontend → Goja ↔ Dou host runtime
```

Goja is the ECMAScript execution engine inside Dou. It does not define Dou's TypeScript program model or host runtime semantics.

### 3.4 One owner per runtime

A `goja.Runtime` instance is not goroutine-safe.

Dou turns that technical constraint into an explicit architectural rule:

```text
Go may be concurrent.
One Goja instance may not.
All access to Goja returns to a single owner.
```

Concurrent Go work may happen outside the owner, but any result that needs to touch JavaScript must return through the runtime boundary.

M0 establishes the minimum ownership and liveness primitives needed so this rule does not have to be rebuilt later.

## 4. TypeScript frontend

### Today

M0 uses esbuild's Go API only as a lowering frontend:

```text
TypeScript
    ↓
Dou frontend
    └─ esbuild Transform Go API
       + Dou module processing
    ↓
Goja  ↔  Dou host runtime
```

JavaScript exists in memory between frontend emission and Goja execution, but it is not modeled as an independent Dou architecture layer.

This makes Dou **TypeScript-first**, but not yet TypeScript-native in the stronger sense.

M0 does not claim semantic type checking equivalent to `tsc --noEmit`.

### Target direction

The target is to use the official TypeScript frontend written in Go once it exposes a stable, public, embeddable API suitable for Dou:

```text
TypeScript
    ↓
Dou frontend
    └─ official TypeScript frontend in Go
       parse + understand/check + emit
       + Dou program semantics
    ↓
Goja  ↔  Dou host runtime
```

The frontend implementation changes; the architectural roles do not.

Dou must not copy, fork, or internalize the TypeScript compiler merely to accelerate that transition.

The temporary dependency on esbuild must not accidentally become Dou's conceptual architecture.

## 5. What Dou is not

Dou is not, by default:

- a Node.js clone;
- a Bun clone;
- a Deno clone;
- Bento v2;
- a CommonJS compatibility layer;
- a package manager;
- a bundler;
- a framework for interchangeable engines;
- its own TypeScript compiler;
- a collection of compatibility APIs added before Dou has a concrete need for them.

External compatibility may become a future feature if a real need exists.

It does not define the native architecture.

> **Compatibility is a feature. It is not the architecture.**

## 6. Product north star

The eventual experience should feel small and predictable:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

These commands are product direction, not a promise that all of them exist in early milestones.

Each command should appear only when real behavior justifies it.

## 7. Canonical roadmap

The roadmap fixes **conceptual capabilities**, not premature implementations.

Each milestone later defines its exact semantics through its BDD and SDD.

### M0 — TypeScript execution and runtime core

Conceptual objective:

> Dou can execute a single-file TypeScript program through a self-contained Go runtime.

M0 establishes:

- `dou run <file.ts>`;
- in-memory TypeScript lowering;
- Goja as the only engine;
- minimal `console.log`;
- explicit error boundaries;
- a single Goja owner;
- `Post` as the cross-goroutine bridge;
- `Ref`/`Unref` for internal liveness;
- real Promise settlement on the owner;
- Pure Go build;
- no runtime dependency on Node/npm/tsc/an esbuild executable.

M0 deliberately does not include modules, package resolution, public I/O APIs, or additional tooling.

### M1 — Program composition: modules

Conceptual objective:

> Dou can execute a TypeScript program composed of more than one module.

M1 introduces Dou's **native module model**.

The thesis fixes the problem to solve, not the resolution details.

M1's BDD and SDD must decide, under the Design Law:

- which import/export forms belong to the native model;
- how a module is identified and resolved;
- when a module is loaded and executed;
- how errors are reported;
- which semantics are deliberately excluded.

M1 must not automatically assume Node resolution, CommonJS, `node_modules`, `package.json`, aliases, extension guessing, bundling, or a resolver abstraction.

### M2 — First public async capability and lifecycle expansion

Conceptual objective:

> Dou can expose a real asynchronous capability to TypeScript without breaking the runtime ownership model.

The original plan placed more of the lifecycle/async foundation here.

During M0 we learned that Goja's single-owner rule is foundational, so the owner loop, `Post`, and minimum `Ref`/`Unref` accounting were moved into M0.

Therefore M2 does **not** rebuild an event loop from scratch.

M2 uses the existing base to introduce the first public async capability and expands lifecycle only when that capability requires it.

The exact API is decided in the M2 BDD/SDD; the thesis does not invent it in advance.

### M3 — Fundamental I/O

Conceptual objective:

> Dou can perform fundamental I/O while keeping the API small, explicit, and coherent with its runtime model.

M3 expands useful runtime capabilities on top of the async model already proven.

The exact I/O set, names, and contracts are not frozen in this thesis. They must emerge from concrete needs and pass through BDD/SDD and the Design Law.

### M4+ — Not frozen in advance

The thesis deliberately does not define a long list of speculative milestones.

After M3, every new milestone must answer a real product need and justify why it should exist.

We do not create speculative roadmap detail merely to look complete.

## 8. Deliberate roadmap change made during M0

The original roadmap separated the stages more strictly:

```text
M0  TypeScript → Goja
M1  modules
M2  lifecycle / async
M3  I/O
```

Research into Goja showed that ownership and returning work to the owner are correctness conditions for any future async integration.

M0 therefore absorbed only the minimum required infrastructure:

```text
single owner
Post
Ref / Unref
Promise owner-side settlement test
```

This **does not change M1**.

M1 remains program composition through modules.

The change only means M2 starts from a correct base instead of replacing the runtime core.

## 9. Milestone discipline

Every milestone lives at:

```text
docs/milestones/Mx/
├── BDD.md
└── SDD.md
```

The mandatory process is:

```text
THESIS
  ↓
define milestone objective
  ↓
BDD
  ↓
human validation
  ↓
SDD
  ↓
human validation
  ↓
implementation
  ↓
tests / CI
  ↓
review
  ↓
merge
```

Creating a branch or writing code does not replace design validation.

The mandatory question in every BDD and SDD is:

> **How would the creators of Go do it?**

The answer must distinguish documented Go principles from Dou's design inferences.

## 10. Evolution criterion

Dou grows by adding the least mechanism required to acquire one complete new capability.

Before accepting new architecture, ask:

> **What can we remove and still solve the problem correctly?**

If a small capability requires many layers to explain, the design must be reviewed again.

The goal is not to minimize lines of code at any cost.

The goal is to minimize the number of **independent concepts a developer must keep in mind to understand Dou**.

## 11. Final rule

Dou must evolve without losing its identity:

```text
TypeScript as the programming model
Dou frontend owns program structure
Goja owns ECMAScript execution
Dou host runtime owns the host environment
Go as implementation and design discipline
one Goja owner
small explicit primitives
composition before compatibility
one runtime
one way
```

**TypeScript, with Go underneath.**  
**One runtime. One way.**
