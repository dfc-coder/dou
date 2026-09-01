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
2. `THESIS.md` governs **what** product/runtime we are building and the canonical roadmap.
3. Every milestone lives in its own directory and owns its BDD and SDD.
4. The BDD derives observable behavior from the milestone objective.
5. The SDD derives the simplest complete technical solution after behavior is clear.
6. Code implements those documents; it does not silently redefine the architecture.
7. If a lower-level document conflicts with a higher-level one, the conflict must be resolved explicitly before work continues.

A milestone is not ready for implementation until its BDD and SDD have been reviewed and accepted.

## 3. Dou identity

### 3.1 TypeScript is the programming model

The user programs in TypeScript.

JavaScript may be emitted internally because Goja executes ECMAScript, but that emitted form is an implementation detail. It is not Dou's conceptual programming model, a public contract, or a separate architectural layer.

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

### 3.2 Go is both implementation and design constraint

Go is not only the language Dou is written in. It constrains how Dou is designed:

- composition before hierarchies;
- explicit dependencies;
- errors for expected failures;
- `panic` only for broken invariants or internal bugs;
- concurrency with understandable ownership;
- standard library before frameworks when sufficient;
- interfaces only after real interchangeable behavior exists;
- few layers and few jumps of indirection;
- one obvious path for every native capability.

The concrete application of these principles is governed by `DESIGN-LAW.md`.

### 3.3 Goja is the only engine

Dou uses Goja directly.

There is no speculative engine architecture such as:

```text
Engine
EngineFactory
EngineRegistry
BackendSelector
GojaAdapter
```

Until a real need proves otherwise:

```text
Dou frontend → Goja ↔ Dou host runtime
```

### 3.4 One owner per runtime

A `goja.Runtime` instance is not goroutine-safe.

Dou turns that constraint into an architectural rule:

```text
Go may be concurrent.
One Goja instance may not.
All access to Goja returns to a single owner.
```

Concurrent Go work may happen outside the owner, but any result that touches JavaScript must return through the runtime boundary.

### 3.5 Process authority model

A Dou program is an ordinary user program with the authority of the operating-system process that runs it, like a Go program.

```text
OS user / container / service account
              ↓
         Dou process
              ↓
      TypeScript program
```

Dou does not insert a sandbox, permission layer, capability grant system, or reduced-authority boundary between the process and the TypeScript program.

When Dou exposes a host API, that API may use the authority already possessed by the Dou process. The operating system remains the authority boundary.

Therefore, subject to the native APIs that exist at a given milestone:

- a program may read an environment variable present in the Dou process environment;
- filesystem access is governed by the process's filesystem permissions;
- network access is governed by the process and operating-system/network environment;
- listener authority is governed by the process and operating system.

The absence of a Dou API can make a capability unavailable, but it is not a security boundary.

Dou does **not** claim to safely execute untrusted TypeScript code with reduced authority. Running untrusted code requires external isolation such as an appropriate OS user, container, VM, sandbox, or other execution boundary outside the Initial Runtime.

## 4. TypeScript frontend

### Today

```text
TypeScript
    ↓
Dou frontend
    └─ esbuild Transform Go API
       + Dou module processing
    ↓
Goja  ↔  Dou host runtime
```

JavaScript exists in memory because Goja executes ECMAScript, but it is not a public Dou model.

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

The frontend implementation may change; the architectural roles do not.

Dou must not copy, fork, or internalize the TypeScript compiler merely to accelerate that transition, and the temporary esbuild dependency must not become Dou's conceptual architecture.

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
- a sandbox or permission runtime;
- a runtime for safely executing untrusted code with reduced authority;
- a collection of compatibility APIs added before Dou has a concrete need for them.

External compatibility may become a future feature if a real need exists.

> **Compatibility is a feature. It is not the architecture.**

## 6. Product north star

The eventual experience should feel small and predictable:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

These commands are product direction, not a promise that all of them exist in the Initial Runtime.

Each command appears only when real behavior justifies it.

## 7. Dou Initial Runtime

The first publicly usable Dou runtime is defined as:

> **Dou Initial Runtime: un ejecutable TypeScript autocontenido capaz de ejecutar programas locales compuestos, interactuar con el host, consumir servicios externos y mantener un servicio HTTP, conservando un único modelo de ejecución, una API nativa pequeña y la autoridad normal del proceso que lo ejecuta.**

The Initial Runtime is released as `v0.1.0`.

This definition is a product boundary, not a checklist copied from another runtime.

## 8. Canonical roadmap to v0.1.0

The roadmap is canonical. It fixes the product capability and order of every milestone required for the Initial Runtime.

```text
M0   TypeScript execution and runtime core        DONE
 ↓
M1   Local program composition                     DONE
 ↓
M2   Asynchronous host execution                   DONE
 ↓
M3   Fundamental local text I/O                    DONE
 ↓
M4   TypeScript program contract                   DONE
 ↓
M5   Invocation context
 ↓
M6   Binary data through local I/O
 ↓
M7   Outbound HTTP/HTTPS
 ↓
M8   Inbound HTTP and long-lived runtime
 ↓
M9   Runtime hardening
 ↓
M10  Initial Public Runtime
 ↓
Dou v0.1.0
```

The roadmap fixes **what problem is solved and in what order**. A BDD and SDD derive **how Dou solves that problem** under the Design Law.

A BDD or SDD may reduce a mechanism when evidence shows a simpler complete solution. It may not silently change the milestone objective, reorder milestones, or introduce an adjacent product capability because implementation work makes it convenient.

### M0 — TypeScript execution and runtime core

**Status:** Complete.

> Dou can execute a single-file TypeScript program through a self-contained Go runtime.

M0 establishes `dou run`, in-memory TypeScript lowering, Goja as the only engine, the single-owner rule, `Post`, `Ref`/`Unref`, Promise settlement on the owner, explicit error boundaries, and a self-contained Go runtime.

### M1 — Local program composition

**Status:** Complete.

> Dou can execute a TypeScript program composed of multiple local modules.

M1 establishes Dou's native local module model, complete graph validation, deterministic local resolution, dependency-first initialization, and one execution per resolved module.

It does not establish package management or compatibility resolution.

### M2 — Asynchronous host execution

**Status:** Complete.

> Dou can perform real asynchronous host work without violating the single-Goja-owner model.

M2 proves host work outside Goja, owner-only Promise interaction, liveness for accepted work, failed-run isolation, and one execution model.

### M3 — Fundamental local text I/O

**Status:** Complete.

> Dou can asynchronously read and write local UTF-8 text files.

M3 introduces the first fundamental host-I/O capability and deliberately stops at UTF-8 text.

### M4 — TypeScript program contract

**Status:** Complete.

> Dou owns the TypeScript program contract presented to its users.

M4 makes TypeScript explicitly the public programming model, makes emitted JavaScript an internal implementation detail, and publishes the canonical TypeScript declaration of the native runtime surface.

### M5 — Invocation context

**Status:** Next.

> A Dou program can receive explicit configuration from the process that launches it.

M5 establishes the smallest process-to-program boundary required for program arguments and environment configuration.

It does not introduce Node `process` compatibility, dotenv, a CLI parsing framework, a configuration framework, subprocesses, or mutable process-global architecture.

### M6 — Binary data through local I/O

> A Dou program can read and write arbitrary local file contents without interpreting those contents as text.

M6 extends the concrete filesystem capability created by M3 and, because arbitrary file contents require bytes, derives Dou's binary host boundary from a real requirement.

Its BDD/SDD must define the ECMAScript representation, Go representation, ownership, copying, mutation, async integration, and failure semantics without introducing a speculative binary framework.

M6 does not expand the filesystem merely because adjacent operations exist.

### M7 — Outbound HTTP/HTTPS

> A Dou program can perform a complete asynchronous HTTP exchange with an external service.

M7 satisfies the Initial Runtime requirement to consume external services.

It must compose with the existing async model and the binary/text boundaries already established. Go's standard `net/http` is the first implementation mechanism to evaluate.

M7 does not require Fetch compatibility, browser API compatibility, Node HTTP compatibility, WebSocket, raw TCP/UDP, or a networking framework.

### M8 — Inbound HTTP and long-lived runtime

> A Dou program can remain alive, receive HTTP requests, execute TypeScript handlers through the single Goja owner, and return HTTP responses.

M8 satisfies the Initial Runtime requirement to maintain an HTTP service.

It must prove that concurrent Go request handling, asynchronous TypeScript handlers, persistent liveness, clean service termination, and exactly one Goja owner remain one coherent execution model.

M8 does not introduce an application framework, router framework, middleware framework, worker runtime, WebSocket, or raw TCP server API.

### M9 — Runtime hardening

> Dou presents a predictable, TypeScript-facing runtime boundary suitable for programs written by people other than its authors.

M9 introduces no new major host domain. It closes the cross-cutting behavior required before publication:

- TypeScript-facing diagnostics and useful source locations;
- consistent host failure behavior;
- fatal-run and liveness correctness;
- clean long-lived shutdown behavior;
- race and resource-leak validation;
- documented process-authority behavior;
- explicit unsupported behavior;
- no avoidable leakage of generated-JavaScript or internal runtime mechanics into the user debugging model.

M9 must audit that every host capability remains consistent with the process-authority model defined by this Thesis.

### M10 — Initial Public Runtime

> A user without Go, Node, or another JavaScript toolchain can obtain, identify, execute, and understand the completed Dou runtime as one self-contained executable.

M10 productizes the runtime rather than adding another major programming domain.

It establishes at least:

- `v0.1.0`;
- versioned release artifacts;
- explicitly supported platform(s);
- self-contained runtime executable;
- canonical TypeScript declarations in the release;
- runtime version identification and command help;
- installation and Initial Runtime documentation;
- release CI and end-to-end tests against the release artifact;
- a final process-authority consistency audit.

The release must validate three complete program classes:

```text
local composed program
HTTP client program
long-lived HTTP service
```

## 9. Why this order is fixed

The order follows dependency of capabilities, not precedent from other runtimes.

```text
M5 configuration
 ↓
M6 arbitrary data
 ↓
M7 communication outward
 ↓
M8 communication inward + persistence
 ↓
M9 public-runtime correctness
 ↓
M10 distribution
```

- M5 precedes later host capabilities because configurable programs must not hard-code host and network settings.
- M6 uses a concrete filesystem need to establish bytes before HTTP becomes a second binary-data consumer.
- M7 establishes the simpler TypeScript-initiated network direction before external events enter the runtime.
- M8 is the final major execution-model expansion required by the Initial Runtime definition.
- M9 hardens the completed runtime model instead of mixing public-product cleanup into each new host domain.
- M10 publishes and validates the completed Initial Runtime; it does not hide unfinished runtime design behind packaging.

## 10. Process authority rule

Dou follows the ordinary Go-style process authority model.

> **A Dou program is a normal user program with the authority of the process that executes it.**

The operating system is Dou's authority boundary. Dou does not introduce an internal permission model for the Initial Runtime.

Every BDD from M5 onward must answer:

```text
What host capability does this milestone expose?
Which operating-system/process authority does that capability use?
Does Dou preserve that authority model without inventing a second policy layer?
What behavior is explicit in the API?
What behavior remains deliberately outside the milestone?
```

Examples:

```text
process environment
  → if a value is visible to the Dou process and the API can name it,
    the TypeScript program may read it

filesystem
  → if the Dou process can access a path and the Dou filesystem API supports the operation,
    the TypeScript program may perform it

network
  → if the Dou process can reach or bind an endpoint and the Dou network API supports the operation,
    the TypeScript program may use that authority
```

This rule does not require Dou to expose every process capability. The roadmap still controls which APIs exist.

It does mean that Dou must not pretend that API omission, named lookup, or lack of enumeration is a sandbox or security boundary.

A future sandbox, permission system, reduced-authority mode, or untrusted-code execution model requires its own concrete product requirement and an explicit Thesis amendment.

## 11. Deliberate roadmap change made during M0

The original roadmap separated the stages more strictly:

```text
M0  TypeScript → Goja
M1  modules
M2  lifecycle / async
M3  I/O
```

Research into Goja showed that ownership and returning work to the owner are correctness conditions for future async integration.

M0 therefore absorbed only the minimum required infrastructure:

```text
single owner
Post
Ref / Unref
Promise owner-side settlement test
```

This historical change remains documented because it demonstrates the correct way to amend a roadmap when technical evidence proves a foundational ordering issue.

## 12. Milestone discipline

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
canonical milestone objective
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

Every BDD and SDD must answer:

> **How would the creators of Go do it?**

The answer must distinguish documented Go principles from Dou-specific design inference.

## 13. Roadmap change rule

The canonical roadmap is not silently mutable.

A milestone may not be skipped, reordered, split, merged, replaced, or broadened merely because an adjacent capability appears useful during implementation.

A roadmap change requires:

```text
concrete evidence
      ↓
identified conflict with current roadmap
      ↓
Design Law analysis
      ↓
explicit THESIS.md amendment
      ↓
human review
      ↓
only then milestone work changes
```

“Other runtimes have it”, “it may be useful later”, and “we are already touching this code” are not sufficient reasons.

## 14. Scope boundary for v0.1.0

The following are explicitly not required for the Initial Runtime:

- package manager, npm compatibility, `node_modules`, CommonJS;
- bundling;
- `dou test`, `dou build`, `dou fmt`;
- LSP, IDE integration, REPL;
- JSX/TSX;
- full semantic TypeScript checking;
- TypeScript-Go migration;
- dynamic import and top-level await;
- WebSocket;
- raw TCP/UDP APIs;
- workers;
- subprocess APIs;
- filesystem watchers;
- a general-purpose streams framework;
- Node or Web compatibility layers;
- plugin or native-addon systems;
- database APIs;
- a Dou-specific crypto framework;
- a permission/sandbox framework.

Their absence does not make `v0.1.0` incomplete.

## 15. Evolution criterion

Dou grows by adding the least mechanism required to acquire one complete capability already defined by the roadmap.

Before accepting new architecture, ask:

> **What can we remove and still solve the problem correctly?**

The goal is not to minimize lines of code at any cost. The goal is to minimize the number of independent concepts a developer must keep in mind to understand Dou.

## 16. Final rule

Dou must evolve without losing its identity:

```text
TypeScript as the programming model
Dou frontend owns program structure
Goja owns ECMAScript execution
Dou host runtime owns the host environment
Go as implementation and design discipline
OS process is the authority boundary
one Goja owner
small explicit primitives
composition before compatibility
one runtime
one way
```

**TypeScript, with Go underneath.**  
**One runtime. One way.**
