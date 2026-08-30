# Dou — M0 BDD

**Status:** Implemented, pending merge review  
**Milestone:** M0  
**Principle:** One runtime. One way.

## 1. Objective

M0 must prove Dou's first complete hypothesis:

> A TypeScript file enters Dou directly, is lowered inside the same Go binary, and executes through Goja while preserving a single owner for the VM and a correct boundary for future Go concurrency.

The primary user-visible behavior is:

```bash
dou run main.ts
```

Given:

```ts
const name: string = "world"
console.log(`hello ${name}`)
```

Expected output:

```text
hello world
```

The M0 execution path is:

```text
main.ts
   │
   ▼
Dou CLI
   │
   ▼
Dou frontend
   │
   ▼
esbuild Transform (Go API)
   │
   ▼
JavaScript in memory
   │
   ▼
Dou Runtime / owner loop
   │
   ▼
Goja
   │
   ▼
console.log
   │
   ▼
stdout
```

## 2. Closed M0 decisions

```text
Implementation          Go
Source language         TypeScript
Source extension        .ts
Frontend M0             esbuild Transform Go API
JS engine               Goja
Number of engines       one
Goja ownership          one owner execution context
Cross-goroutine bridge  Post queue
Runtime liveness        refs + pending work
Intermediate JS         memory only
Host API                console.log
CLI                     dou run <file.ts>
stdout/stderr           io.Writer
Node/npm/tsc            not required
Bundling                none
Module resolution       none
Public async APIs       none in M0
```

## 3. TypeScript in M0

M0 is TypeScript-first, but it does not perform complete semantic type checking.

```text
syntax/lowering diagnostics  YES
semantic type checking       NO
```

This is therefore allowed in M0:

```ts
const age: number = "hello"
```

because esbuild erases the type annotation. Dou must not claim that it performed a check equivalent to `tsc --noEmit`.

---

## Feature 1 — Execute TypeScript

```gherkin
Feature: Run a TypeScript program
  As a TypeScript developer
  I want Dou to execute a TypeScript source file directly
  So that I do not need to configure a separate JavaScript toolchain
```

### Scenario: hello world

```gherkin
Scenario: Execute a TypeScript program
  Given a file "main.ts" containing:
    """
    const name: string = "world"
    console.log(`hello ${name}`)
    """
  When I execute:
    """
    dou run main.ts
    """
  Then the process exits with status 0
  And stdout is:
    """
    hello world
    """
  And stderr is empty
```

---

## Feature 2 — Minimal CLI

```gherkin
Feature: Run command
  As a developer
  I want one explicit command for executing TypeScript
  So that the execution model remains obvious
```

### Scenario: valid command

```gherkin
Scenario: Run an existing TypeScript file
  Given "main.ts" exists
  When I execute "dou run main.ts"
  Then Dou attempts to execute "main.ts"
```

### Scenario: unknown command

```gherkin
Scenario: Reject an unknown command
  When I execute "dou foo main.ts"
  Then the process exits with a non-zero status
  And stderr explains the expected usage
```

### Scenario: missing entrypoint

```gherkin
Scenario: Reject run without a source file
  When I execute "dou run"
  Then the process exits with a non-zero status
  And stderr explains the expected usage
```

Minimal usage:

```text
usage: dou run <file.ts>
```

---

## Feature 3 — TypeScript input

```gherkin
Feature: TypeScript source input
  As a Dou user
  I want TypeScript to be the direct source format
  So that JavaScript generation remains an internal implementation detail
```

### Scenario: `.ts` entrypoint

```gherkin
Scenario: Read a TypeScript entry file
  Given a file "main.ts" exists
  When I execute "dou run main.ts"
  Then Dou reads "main.ts" directly
  And no precompiled JavaScript file is required
```

### Scenario: missing file

```gherkin
Scenario: Source file does not exist
  Given "missing.ts" does not exist
  When I execute "dou run missing.ts"
  Then the process exits with a non-zero status
  And stderr contains "missing.ts"
  And Goja is not invoked
```

### Scenario: M0 accepts only `.ts`

```gherkin
Scenario: Reject a non-TypeScript entry file
  Given a file "main.js" exists
  When I execute "dou run main.js"
  Then the process exits with a non-zero status
  And stderr explains that a ".ts" source file is required
```

---

## Feature 4 — TypeScript lowering

```gherkin
Feature: Lower TypeScript to JavaScript
  As the Dou runtime
  I want to lower TypeScript into executable JavaScript
  So that Goja can execute the program
```

### Scenario: erase type annotations

```gherkin
Scenario: Lower a TypeScript type annotation
  Given the TypeScript source "const age: number = 40"
  When the Dou frontend transforms the source
  Then the transformation succeeds
  And the resulting JavaScript does not contain ": number"
  And the resulting JavaScript remains executable
```

### Scenario: basic TypeScript constructs

```gherkin
Scenario: Lower basic TypeScript constructs
  Given the TypeScript source:
    """
    interface User {
      name: string
    }

    const user: User = { name: "Ada" }
    console.log(user.name)
    """
  When the Dou frontend transforms the source
  Then the transformation succeeds
  And the resulting JavaScript can be executed by Goja
```

### Scenario: invalid syntax

```gherkin
Scenario: Reject invalid TypeScript syntax
  Given the TypeScript source "const ="
  When the Dou frontend transforms the source
  Then the transformation fails
  And the diagnostic identifies the source file
```

### Scenario: M0 does not claim semantic type checking

```gherkin
Scenario: M0 does not promise semantic type checking
  Given the TypeScript source:
    """
    const age: number = "hello"
    console.log(age)
    """
  When Dou runs the program
  Then Dou may execute the program successfully
  And M0 does not claim that semantic TypeScript type checking occurred
```

---

## Feature 5 — JavaScript remains internal

```gherkin
Feature: Internal JavaScript representation
  As a Dou user
  I do not want generated JavaScript to become part of my workflow
  So that TypeScript remains the programming model
```

### Scenario: no generated `main.js`

```gherkin
Scenario: Execute without writing generated JavaScript to disk
  Given only "main.ts" exists
  When I execute "dou run main.ts"
  Then the program executes
  And Dou does not create "main.js"
```

---

## Feature 6 — Goja is the only engine

```gherkin
Feature: Execute JavaScript using Goja
  As the Dou runtime
  I want one JavaScript engine
  So that execution remains simple and predictable
```

```gherkin
Scenario: Execute frontend output
  Given valid JavaScript produced by the Dou frontend
  When the Dou runtime executes it
  Then Goja evaluates that JavaScript
  And no alternative JavaScript engine is involved
```

---

## Feature 7 — Goja has one owner

Goja documents that one `goja.Runtime` instance may only be used by one goroutine at a time. Dou turns that restriction into an explicit architecture rule.

```gherkin
Feature: Single-owner Goja execution
  As the Dou runtime
  I want every interaction with one Goja runtime serialized through one owner
  So that Go concurrency never violates Goja's execution contract
```

### Scenario: entry execution belongs to the owner

```gherkin
Scenario: The entry program runs on the runtime owner
  Given a Dou runtime has been created
  When the entry JavaScript is executed
  Then the same runtime owner performs the Goja execution
```

### Scenario: background work does not touch Goja

```gherkin
Scenario: Background work cannot call Goja directly
  Given background Go work is running in another goroutine
  When that work needs to affect JavaScript
  Then it posts a completion task to the Dou runtime
  And the background goroutine does not access goja.Runtime or Goja values directly
```

This is an architecture rule even though M0 exposes no public async API yet.

---

## Feature 8 — Return queue to the runtime

```gherkin
Feature: Post work back to the runtime owner
  As the Dou runtime
  I want background Go work to enqueue callbacks safely
  So that Goja remains single-owner while Go can be concurrent
```

### Scenario: `Post` from another goroutine

```gherkin
Scenario: Execute posted work on the owner
  Given the runtime owner is waiting for work
  And another goroutine posts task A
  When the owner receives the task
  Then task A executes on the owner
  And only the owner may interact with Goja during task A
```

### Scenario: preserve same-producer order

```gherkin
Scenario: Preserve posted task order
  Given another goroutine posts task A
  And then posts task B
  When the runtime processes pending work
  Then task A executes before task B
```

`Post` is an internal primitive. M0 does not expose it to TypeScript.

---

## Feature 9 — Async host-work lifecycle

```gherkin
Feature: Keep the runtime alive for outstanding host work
  As the Dou runtime
  I want explicit liveness accounting
  So that the process does not exit before concurrent host work can report its result
```

### Scenario: a reference keeps the runtime alive

```gherkin
Scenario: Outstanding work keeps the runtime alive
  Given the entry JavaScript has finished
  And the runtime has one outstanding reference
  When there is no pending task yet
  Then the runtime remains alive waiting for completion
```

### Scenario: exit when idle

```gherkin
Scenario: Runtime exits when idle
  Given the entry JavaScript has finished
  And there are no outstanding references
  And there are no pending tasks
  Then the runtime finishes successfully
```

### Scenario: completion is queued before final unref

```gherkin
Scenario: Completion is queued before the last reference is released
  Given one background operation owns the last runtime reference
  When the operation completes
  Then its completion task is posted before the reference is released
  So that the runtime cannot exit between completion and delivery
```

This ordering avoids the race where releasing liveness first could make the loop idle before the completion arrives.

---

## Feature 10 — Promises respect the owner

Goja provides Promises, but `Promise`, `resolve`, `reject`, and related Goja values are not goroutine-safe. Dou must never settle a Promise directly from a worker goroutine.

```gherkin
Feature: Promise settlement through the runtime owner
  As the Dou runtime
  I want Promise settlement to happen on the Goja owner
  So that asynchronous host APIs can safely integrate with JavaScript
```

### Scenario: settle a Promise after Go work

```gherkin
Scenario: Resolve a Promise on the owner
  Given a Promise was created on the Goja owner
  And background work computes a result in another goroutine
  When the background work completes
  Then it posts a task to the runtime owner
  And the owner calls the Promise resolve function
  And the background goroutine never calls resolve directly
```

### Scenario: Promise continuation runs

```gherkin
Scenario: Promise continuations run after owner-side settlement
  Given JavaScript registered a Promise continuation
  And the Promise is settled by a task running on the owner
  When Goja processes the settlement
  Then the JavaScript continuation executes according to Goja Promise semantics
```

Dou does not implement a second microtask queue. Goja remains responsible for Promise job semantics.

---

## Feature 11 — `console.log`

```gherkin
Feature: Console output
  As a TypeScript developer
  I want console.log
  So that my program can write basic output
```

### Scenario: log a string

```gherkin
Scenario: Log a string
  Given a TypeScript program containing `console.log("hello")`
  When Dou executes the program
  Then stdout is "hello\n"
```

### Scenario: log multiple primitive values

```gherkin
Scenario: Log multiple primitive values
  Given a TypeScript program containing `console.log("answer", 42, true)`
  When Dou executes the program
  Then stdout is "answer 42 true\n"
```

M0 does not reproduce Node `util.inspect`, browser DevTools formatting, or placeholder semantics.

### Scenario: stdout write failure becomes a JavaScript exception

```gherkin
Scenario: JavaScript can catch a console write failure
  Given the runtime stdout writer returns an error
  And JavaScript calls `console.log("hello")` inside a try/catch
  When Dou executes the program
  Then the write failure is exposed as a JavaScript exception
  And the JavaScript catch block can handle it
```

---

## Feature 12 — stdout and stderr boundaries

```gherkin
Feature: Runtime output boundaries
  As a runtime implementer
  I want program output and diagnostics to have explicit destinations
  So that execution remains testable
```

### Scenario: injectable stdout

```gherkin
Scenario: Capture stdout
  Given the runtime has a custom stdout writer
  And a program calls `console.log("hello")`
  When the runtime executes the program
  Then the custom writer receives "hello\n"
```

### Scenario: internal layers do not own stderr

```gherkin
Scenario: CLI owns stderr
  Given frontend or runtime execution fails
  When the error propagates
  Then frontend and runtime return an error
  And the CLI decides how to write that error to stderr
```

---

## Feature 13 — Errors

### Scenario: frontend failure

```gherkin
Scenario: Stop before Goja when lowering fails
  Given "main.ts" contains invalid TypeScript syntax
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr identifies "main.ts"
  And Goja does not execute the program
```

### Scenario: uncaught JavaScript exception

```gherkin
Scenario: Report an uncaught exception
  Given "main.ts" contains `throw new Error("boom")`
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr contains "boom"
  And stderr identifies "main.ts"
```

### Scenario: user errors are not normal Go panics

```gherkin
Scenario: User runtime error is not a normal Go panic
  Given "main.ts" throws an uncaught JavaScript error
  When Dou reports the failure
  Then stderr contains the JavaScript failure
  And stderr does not contain a normal Go panic stack trace
```

---

## Feature 14 — No external JavaScript toolchain at runtime

```gherkin
Feature: Self-contained TypeScript execution
  As a Dou user
  I want M0 execution contained in the Dou binary
  So that Node tooling is not a prerequisite
```

```gherkin
Scenario: Run without external JavaScript tools
  Given the Dou binary has been built
  And Node.js is not available on PATH
  And npm is not available on PATH
  And tsc is not available on PATH
  And an esbuild executable is not available on PATH
  When I execute "dou run main.ts"
  Then the TypeScript program executes successfully
```

---

## Feature 15 — Pure Go build

```gherkin
Scenario: Build the runtime
  Given a clean repository checkout
  And Go is installed
  When I execute "CGO_ENABLED=0 go build ./cmd/dou"
  Then the build succeeds
```

```gherkin
Scenario: Test the repository
  Given a clean repository checkout
  When I execute "go test ./..."
  Then all tests pass
```

---

## 16. What M0 DOES build

```text
CLI
  dou run <file.ts>

Frontend
  .ts → JavaScript in memory with esbuild Transform

Runtime
  one goja.Runtime
  one execution owner
  a thread-safe Post queue
  minimal Ref/Unref liveness accounting
  serial execution of Goja tasks

Host surface
  console.log

Process boundaries
  injectable stdout/stderr
  exit status
  diagnostics

Validation
  frontend tests
  runtime tests
  owner/Post/liveness tests
  real Promise settlement test
  CLI/end-to-end tests
  race detector
  Pure Go build
```

The owner loop belongs to M0 even though no public filesystem, HTTP, timer, or network API exists yet. Its purpose is to establish Goja ownership and the only safe re-entry point from concurrent Go work.

## 17. What M0 does NOT build

```text
module system
module resolver
bundler
Node compatibility
CommonJS
npm/package manager
filesystem API
HTTP API
networking API
timers
workers
public async API
engine abstraction
frontend abstraction
frontend registry
semantic TypeScript type checker
```

These omissions are deliberate.

---

## 18. How would the creators of Go do it?

### Applicable principles

- Solve the concrete problem first with a small, explicit path.
- Prefer composition over frameworks and preventive layers.
- Represent expected failures as `error`.
- Reserve `panic` for broken internal invariants.
- Make ownership and lifecycle understandable when concurrency exists.
- Keep dependencies visible and justified.
- Provide one native way to execute the program.

### Application to this behavior

M0 uses one lowering frontend, one runtime, one Goja instance, and one owner. The CLI only orchestrates. Future concurrent work has one return path to the VM through `Post`, while `Ref`/`Unref` represent liveness only.

Input, transformation, initialization, and runtime failures propagate explicitly. A host failure that occurs inside JavaScript crosses the JavaScript exception boundary; an impossible internal state such as `Unref` without a matching `Ref` remains a Dou bug.

### Complexity we avoid

M0 deliberately avoids interchangeable engines, factories, registries, a separate scheduler package, bundling, modules, Node compatibility, and a second microtask queue.

No frontend abstraction is added for a future TypeScript-Go replacement. When a stable embeddable API exists and replacement becomes a real task, the design will be reevaluated with concrete evidence.

### Deviations

None.

---

## 19. Definition of Done

M0 is complete when:

```text
[ ] `dou run main.ts` executes TypeScript
[ ] the frontend uses esbuild Transform Go API
[ ] esbuild Build is not used
[ ] generated JavaScript remains in memory
[ ] M0 does not claim semantic type checking
[ ] Goja is the only engine
[ ] exactly one logical owner exists per goja.Runtime
[ ] no worker goroutine touches Goja directly
[ ] Post is safe from other goroutines
[ ] posted tasks execute serially
[ ] Ref keeps the runtime alive while future work exists
[ ] the runtime exits with refs=0 and pending=0
[ ] completion is queued before the final Unref
[ ] Promise settlement from host work occurs on the owner
[ ] a real Promise executes its JavaScript continuation
[ ] Dou does not implement a second microtask queue
[ ] console.log writes through io.Writer
[ ] stdout write failures are not ignored
[ ] JavaScript can catch host write failures
[ ] the CLI owns stderr
[ ] user errors do not become normal Go panics
[ ] expected failures propagate as error
[ ] panic is reserved for broken internal invariants
[ ] `go test ./...` passes
[ ] `go test -race ./...` passes
[ ] `CGO_ENABLED=0 go build ./cmd/dou` passes
[ ] the binary runs without Node/npm/tsc/esbuild executable on PATH
[ ] no engine abstraction exists
[ ] no frontend registry exists
[ ] no bundling exists
[ ] no module system exists
[ ] no public async API exists
[ ] the design complies with `docs/DESIGN-LAW.md`
```

M0 intentionally proves no more than this.
