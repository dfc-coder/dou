# Dou — M2 Behavior-Driven Design

**Status:** Reviewed and accepted  
**Milestone:** M2  
**Objective:** First public async capability and lifecycle expansion  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M2 must prove the next thesis statement:

> Dou can expose a real asynchronous capability to TypeScript without breaking the runtime ownership model.

M0 already established the internal correctness primitives required for asynchronous host work:

```text
single Goja owner
Post
Ref / Unref
owner-side Promise settlement
```

M1 established deterministic program composition.

M2 must make that async model observable to TypeScript through the smallest complete public capability.

The M2 vertical slice is:

```ts
async function main() {
  console.log("before")
  await dou.sleep(10)
  console.log("after")
}

main()
```

Expected output:

```text
before
after
```

The timer is not the architectural goal. It is the smallest useful host operation that proves this path end to end:

```text
TypeScript
   ↓
dou.sleep(positiveMilliseconds)
   ↓
Promise created on the Goja owner
   ↓
runtime kept alive
   ↓
host wait happens outside Goja
   ↓
completion is posted back
   ↓
Promise settles on the Goja owner
   ↓
JavaScript continuation runs
   ↓
runtime exits when idle
```

---

## 2. Derived M2 contract

These are not a menu of design alternatives. They are the behavior derived from the Thesis, the Design Law, existing Dou constraints, and documented Go design principles.

```text
Native host namespace       dou
Public async capability     dou.sleep(milliseconds)
Return value                Promise<void>
Duration unit               milliseconds
Duration representation     finite integer JavaScript number
Positive duration           starts asynchronous host work
Zero duration               immediate fulfilled Promise; no host work
Negative duration           immediate fulfilled Promise; no host work
Fractional duration         rejected
NaN / infinity              rejected
Too-large positive duration rejected
Top-level await             not added in M2
Timer callbacks             not added in M2
setTimeout/setInterval      not added in M2
Cancellation                not added as public API in M2
Timer handles/IDs           not added in M2
Native module specifiers    not added in M2
Filesystem/network/HTTP     not added in M2
Goja ownership              unchanged: one owner
Host waiting                must not access Goja
Promise settlement          owner only
Runtime liveness            positive active sleep keeps runtime alive
Fatal JS error              ends the run; unrelated pending sleeps do not delay failure
External JS toolchain       not required
```

A positive millisecond value must fit in Go's `time.Duration` when represented as milliseconds. A positive value outside that range is rejected instead of overflowing or silently changing meaning.

The public unit is milliseconds because TypeScript has only `number` at runtime and M2 does not invent a duration type or parsing grammar for one operation. Requiring integers avoids an implicit fractional rounding policy.

---

## 3. Why `dou.sleep`

M2 needs a real asynchronous host operation, not merely a deferred JavaScript callback.

A positive-duration sleep is the smallest operation that requires every lifecycle mechanism M2 exists to prove:

```text
start host work
    ↓
leave the Goja owner
    ↓
remain alive while no JavaScript is running
    ↓
receive completion later
    ↓
return to owner
    ↓
settle Promise
```

A filesystem, HTTP, or networking API would test the same runtime mechanics while also introducing I/O contracts, permissions, paths, protocols, and new error models that belong to M3.

`dou.sleep` is preferred over `setTimeout` because M2 needs one asynchronous completion primitive, not a callback-timer subsystem. `setTimeout` would immediately create additional concepts such as callback registration, timer handles, cancellation semantics, and browser/Node compatibility expectations.

The `dou` qualifier makes the host origin explicit without introducing a nested namespace or native-module system for one function. M2 does not create `dou.time`, `dou:time`, or another grouping in anticipation of APIs that do not yet exist.

---

# Feature 1 — Public asynchronous sleep

```gherkin
Feature: Sleep asynchronously
  As a TypeScript developer
  I want one native asynchronous operation
  So that I can compose asynchronous code without leaving Dou's runtime model
```

### Scenario: await a positive sleep

```gherkin
Scenario: Continue after a positive sleep resolves
  Given "main.ts" contains:
    """
    async function main() {
      console.log("before")
      await dou.sleep(10)
      console.log("after")
    }

    main()
    """
  When I execute "dou run main.ts"
  Then the process exits with status 0
  And stdout is:
    """
    before
    after
    """
  And stderr is empty
```

### Scenario: sleep returns a Promise

```gherkin
Scenario: Return a JavaScript Promise
  Given a running Dou program
  When JavaScript evaluates `dou.sleep(1)`
  Then the returned value is a Promise
  And the Promise eventually fulfills with `undefined`
```

---

# Feature 2 — Non-positive duration is immediate

```gherkin
Feature: Match the simple non-positive sleep rule
  As a TypeScript developer
  I want zero and negative sleeps to require no host timer
  So that the primitive has one simple boundary and does no unnecessary work
```

### Scenario: zero duration creates no host work

```gherkin
Scenario: Zero duration returns an already-fulfilled Promise
  When JavaScript evaluates `dou.sleep(0)`
  Then the returned value is a fulfilled Promise
  And no asynchronous host sleep operation is started
  And no runtime liveness reference is acquired for the sleep
```

### Scenario: negative duration creates no host work

```gherkin
Scenario: Negative duration returns an already-fulfilled Promise
  When JavaScript evaluates `dou.sleep(-1)`
  Then the returned value is a fulfilled Promise
  And no asynchronous host sleep operation is started
  And no runtime liveness reference is acquired for the sleep
```

### Scenario: Promise continuation remains JavaScript-async

```gherkin
Scenario: Fulfilled sleep Promise does not run then callback in the current call stack
  Given "main.ts" contains:
    """
    console.log("A")

    dou.sleep(0).then(() => {
      console.log("C")
    })

    console.log("B")
    """
  When I execute "dou run main.ts"
  Then stdout is:
    """
    A
    B
    C
    """
```

The sleep itself performs no host wait for non-positive durations. Any later `.then` or `await` continuation follows Goja's ordinary Promise semantics.

---

# Feature 3 — Runtime liveness for real host work

```gherkin
Feature: Keep the runtime alive for accepted positive-duration host work
  As a TypeScript developer
  I want active host work to keep Dou alive
  So that asynchronous completion is not lost when synchronous JavaScript finishes
```

### Scenario: positive sleep keeps the runtime alive

```gherkin
Scenario: Active positive sleep prevents early process exit
  Given "main.ts" contains:
    """
    dou.sleep(1).then(() => console.log("done"))
    """
  When I execute "dou run main.ts"
  Then the process does not exit before the sleep completion is delivered
  And stdout is "done\n"
  And the process exits with status 0 afterward
```

### Scenario: ignored positive sleep still owns its lifetime

```gherkin
Scenario: Accepted positive host work remains outstanding even if its Promise is ignored
  Given JavaScript evaluates `dou.sleep(1)` and does not retain the returned Promise
  When synchronous JavaScript finishes
  Then the runtime remains alive until that accepted host operation is completed or the run fails fatally
```

### Scenario: runtime exits after the last host operation completes

```gherkin
Scenario: Exit when asynchronous host work is finished
  Given the entry JavaScript has returned
  And all accepted positive sleep operations have completed
  And no owner tasks remain pending
  Then Dou exits successfully
```

---

# Feature 4 — Single-owner Promise settlement

```gherkin
Feature: Preserve Goja ownership
  As the Dou runtime
  I want asynchronous completion to return through the existing owner
  So that public async APIs do not create a second Goja execution path
```

### Scenario: host waiting does not access Goja

```gherkin
Scenario: Waiting occurs outside the Goja owner
  Given JavaScript starts `dou.sleep(1)`
  When the host waits for the duration to elapse
  Then the waiting work does not access `goja.Runtime`
  And it does not call the Promise resolver directly
```

### Scenario: Promise resolves on the owner

```gherkin
Scenario: Completion returns to the Goja owner
  Given a positive sleep duration has elapsed
  When the host operation completes
  Then completion is posted to the Dou runtime owner
  And the Promise is fulfilled on that owner
  And JavaScript continuation code executes according to Goja Promise semantics
```

### Scenario: continuation can safely use JavaScript state

```gherkin
Scenario: Promise continuation executes as normal JavaScript
  Given "main.ts" contains:
    """
    let value = 1

    dou.sleep(1).then(() => {
      value += 1
      console.log(value)
    })
    """
  When I execute "dou run main.ts"
  Then stdout is "2\n"
  And the process exits successfully
```

---

# Feature 5 — Multiple outstanding operations

```gherkin
Feature: Multiple sleeps
  As a TypeScript developer
  I want more than one positive sleep to be outstanding
  So that the first async API composes with Promises instead of becoming a serialized special case
```

### Scenario: wait for multiple sleeps

```gherkin
Scenario: Multiple outstanding positive sleeps all complete
  Given "main.ts" contains:
    """
    async function main() {
      await Promise.all([
        dou.sleep(1),
        dou.sleep(1),
        dou.sleep(1),
      ])

      console.log("done")
    }

    main()
    """
  When I execute "dou run main.ts"
  Then stdout is "done\n"
  And the process exits with status 0
```

### Scenario: each operation owns its own lifetime

```gherkin
Scenario: One completed sleep does not release another sleep's liveness
  Given two positive sleep operations are outstanding
  When one operation completes
  Then the runtime remains alive for the other operation
  And the runtime becomes idle only after both have completed
```

### Scenario: no invented tie-breaking order

```gherkin
Scenario: Equal or near-equal independent sleeps have no public relative-order guarantee
  Given two independent positive sleep operations have equal or sufficiently close deadlines
  When both complete
  Then Dou guarantees that both completions are delivered
  But Dou does not define which independent completion is observed first
```

---

# Feature 6 — Module integration

```gherkin
Feature: Async capability across modules
  As a TypeScript developer
  I want the same host capability available inside any Dou module
  So that M2 composes with the M1 module model
```

### Scenario: sleep from an imported module

```gherkin
Scenario: Imported module uses dou.sleep
  Given "worker.ts" contains:
    """
    export async function work() {
      await dou.sleep(1)
      return "done"
    }
    """
  And "main.ts" contains:
    """
    import { work } from "./worker.ts"

    work().then(value => console.log(value))
    """
  When I execute "dou run main.ts"
  Then stdout is "done\n"
  And the process exits with status 0
```

M2 does not introduce a second module resolution rule for runtime APIs. `dou.sleep` is a host capability, not a package or native module specifier.

---

# Feature 7 — Duration validation

```gherkin
Feature: Validate the representable duration boundary
  As a TypeScript developer
  I want ambiguous or unrepresentable durations rejected immediately
  So that the runtime never silently rounds or overflows a sleep request
```

### Scenario: non-number duration

```gherkin
Scenario: Reject a non-number duration
  When JavaScript evaluates `dou.sleep("10")`
  Then a JavaScript TypeError is thrown synchronously
  And no Promise-backed host operation is started
```

### Scenario: fractional duration

```gherkin
Scenario: Reject fractional milliseconds
  When JavaScript evaluates `dou.sleep(0.5)`
  Then a JavaScript RangeError is thrown synchronously
  And no Promise-backed host operation is started
```

### Scenario: NaN duration

```gherkin
Scenario: Reject NaN
  When JavaScript evaluates `dou.sleep(NaN)`
  Then a JavaScript RangeError is thrown synchronously
  And no Promise-backed host operation is started
```

### Scenario: infinite duration

```gherkin
Scenario: Reject infinity
  When JavaScript evaluates `dou.sleep(Infinity)`
  Then a JavaScript RangeError is thrown synchronously
  And no Promise-backed host operation is started
```

### Scenario: positive duration exceeds host representation

```gherkin
Scenario: Reject a positive duration that cannot fit in host time.Duration
  When JavaScript evaluates a positive integer millisecond duration greater than the maximum representable Go `time.Duration`
  Then a JavaScript RangeError is thrown synchronously
  And no Promise-backed host operation is started
```

Validation exists only where JavaScript can represent values that the host sleep primitive cannot represent unambiguously. Negative and zero integer durations are not errors; they are the immediate path defined above.

---

# Feature 8 — Async errors remain ordinary JavaScript failures

```gherkin
Feature: Errors after async continuation
  As a TypeScript developer
  I want failures in async continuation code to follow the existing JavaScript error boundary
  So that async code does not introduce a second failure model
```

### Scenario: continuation throws

```gherkin
Scenario: Report an uncaught failure after sleep
  Given "main.ts" contains:
    """
    dou.sleep(1).then(() => {
      throw new Error("boom")
    })
    """
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr contains "boom"
  And stderr does not contain a normal Go panic stack trace
```

### Scenario: fatal JavaScript error is not delayed by unrelated sleep

```gherkin
Scenario: Uncaught entry failure wins over pending host work
  Given "main.ts" contains:
    """
    dou.sleep(1000)
    throw new Error("boom")
    """
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status because of "boom"
  And Dou does not wait for the unrelated sleep duration before reporting the failure
```

Accepted async work keeps a healthy run alive. It does not mask or delay a fatal JavaScript failure.

---

# Feature 9 — No new async execution model

```gherkin
Feature: Reuse the existing runtime lifecycle
  As a Dou maintainer
  I want M2 to exercise the M0 async foundation
  So that public async support does not create a parallel scheduler
```

### Scenario: no second microtask queue

```gherkin
Scenario: Goja remains responsible for Promise jobs
  Given JavaScript awaits or chains a Promise returned by `dou.sleep`
  When the Promise is fulfilled on the runtime owner
  Then Promise continuation semantics are provided by Goja
  And Dou does not expose or require a separate microtask drain API
```

### Scenario: one owner remains the only Goja path

```gherkin
Scenario: Public async work preserves the single owner
  Given one or more sleep operations complete
  When their JavaScript continuations execute
  Then all Goja access is serialized through the same runtime owner used by entry execution and module execution
```

---

# Feature 10 — Existing M1 module behavior remains unchanged

```gherkin
Feature: Preserve M1 program composition
  As a Dou user
  I want M2 to add async behavior without weakening module guarantees
  So that milestones compose instead of replacing one another
```

### Scenario: module graph still validates before execution

```gherkin
Scenario: Invalid module graph fails before any sleep or JavaScript side effect begins
  Given the program contains a known M1 graph error
  And another valid module would call `dou.sleep(1)` if executed
  When I execute `dou run main.ts`
  Then the process exits with a non-zero status for the graph error
  And no module JavaScript executes
  And no sleep operation starts
```

### Scenario: cycles remain rejected

```gherkin
Scenario: M2 does not change cycle behavior
  Given the TypeScript module graph contains an import cycle
  When I execute `dou run main.ts`
  Then Dou rejects the graph before execution
  And the presence of `dou.sleep` does not change that result
```

---

# Feature 11 — Top-level await remains outside M2

```gherkin
Feature: Preserve the current module boundary
  As a Dou maintainer
  I want M2 to add one async host capability without also redesigning module evaluation
  So that the milestone remains a single vertical slice
```

### Scenario: top-level await remains unsupported

```gherkin
Scenario: Reject top-level await
  Given "main.ts" contains:
    """
    await dou.sleep(1)
    """
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr explains that top-level await is not supported
```

Users compose M2 through normal async functions and Promises without changing M1's module evaluation model.

---

# Feature 12 — Self-contained execution

```gherkin
Feature: Self-contained async execution
  As a Dou user
  I want asynchronous execution to remain contained in the Dou binary
  So that adding async behavior does not introduce a JavaScript runtime dependency
```

### Scenario: run async TypeScript without external JavaScript tools

```gherkin
Scenario: Sleep works with JavaScript tooling absent from PATH
  Given the Dou binary has been built
  And Node.js is not available on PATH
  And npm is not available on PATH
  And tsc is not available on PATH
  And an esbuild executable is not available on PATH
  When I execute a valid program that awaits `dou.sleep(1)`
  Then the program executes successfully
```

---

# 13. What M2 DOES build

```text
one native host namespace
  dou

one Promise-returning host capability
  dou.sleep(milliseconds) -> Promise<void>

one duration rule
  integer milliseconds
  positive = real host wait
  zero/negative = immediate fulfilled Promise

public runtime liveness
  accepted positive sleep keeps the healthy run alive

owner-safe completion
  host wait outside Goja
  completion posted back
  Promise settled on owner

multiple outstanding positive sleep operations

explicit representability validation

fatal-error behavior with pending host work
```

---

# 14. What M2 does NOT build

```text
setTimeout
setInterval
clearTimeout
clearInterval
callback-based timer API
timer IDs
timer handles
public cancellation
AbortController integration
native module specifiers
"dou:time" modules
dou.time namespace
top-level await
filesystem
HTTP
networking
workers
background JavaScript execution
second Goja owner
second event loop
second Promise/microtask queue
scheduler abstraction
Timer interface
TimerManager
async provider registry
Node compatibility
Web timer compatibility
fractional-duration rounding policy
```

The absence of these features is deliberate.

---

# 15. How would the creators of Go do it?

This section applies documented Go design principles. It does not claim that Rob Pike, Robert Griesemer, or Ken Thompson reviewed Dou or prescribed a TypeScript API.

### Applicable principles

**Documented Go principles and mechanisms:**

- The Go project FAQ says the design intentionally reduces clutter and complexity and aims to keep concepts orthogonal.
- Robert Griesemer's official "The Evolution of Go" talk states that simplicity, safety, and readability are paramount, that orthogonality is a goal, and that a minimal design prefers one way to write a piece of code.
- Rob Pike's official "Go at Google" article describes Go as language design in service of software engineering, emphasizes clear semantics and dependencies, and warns against fixing layers of abstraction before a system has grown enough to require them.
- Go's standard `time.Sleep(d time.Duration)` is a small operation with a simple boundary: it waits for positive durations and returns immediately for zero or negative durations.
- Go concurrency is intended to compose with otherwise ordinary code rather than require a separate programming model for every concurrent operation.

Primary references:

- https://go.dev/doc/faq
- https://go.dev/talks/2015/gophercon-goevolution.slide
- https://go.dev/talks/2012/splash.article
- https://pkg.go.dev/time#Sleep

**Existing Dou constraints:**

- one `goja.Runtime` has one logical owner;
- host work outside that owner must not touch Goja;
- `Post` is the return path to the owner;
- `Ref`/`Unref` already separate outstanding future work from currently queued work;
- Goja owns Promise job semantics.

### Application to this behavior

The smallest complete M2 capability is one operation that genuinely leaves the owner for positive durations and later returns:

```text
dou.sleep(positive ms)
   ↓
Promise
   ↓
Ref before host work leaves owner
   ↓
wait outside Goja
   ↓
Post completion
   ↓
resolve Promise on owner
   ↓
Unref after delivery
```

For zero or negative integer durations:

```text
dou.sleep(non-positive ms)
   ↓
fulfilled Promise<void>
   ↓
no timer
no Ref
no Post
```

This directly avoids work that cannot contribute to the requested behavior.

Using a Promise is a Dou design inference, not a Go rule. Promise is already the native JavaScript/TypeScript async composition mechanism supplied by Goja. Introducing callback timers in parallel would create a second public composition model for no M2 requirement.

Using the `dou` qualifier is also a Dou inference. It gives the host capability an explicit owner while avoiding an unqualified global `sleep`. Creating `dou.time` or a native `dou:time` module for one function would introduce grouping and resolution concepts before a second need exists.

Using integer milliseconds is a Dou inference. TypeScript has no runtime duration type comparable to Go's `time.Duration`; M2 therefore chooses one explicit unit and rejects fractions instead of inventing rounding behavior or a duration abstraction.

### Complexity we avoid

M2 deliberately avoids:

```text
Timer abstraction
scheduler abstraction
timer registry
timer handles
callback timer API
public cancellation protocol
native runtime module system
nested time namespace
new JavaScript worker
second event loop
I/O APIs
duration object/string grammar
fractional rounding rules
```

These concepts are technically possible. None is necessary to prove the first public asynchronous host capability.

### Deviations

None.

---

# 16. Derived design decisions

The Design Law resolves the M2 behavior as follows. These are conclusions of the design process, not decisions delegated to the human reviewer.

```text
[x] `dou` is the explicit native host namespace for M2
[x] public API is `dou.sleep(milliseconds)`
[x] `dou.sleep` returns `Promise<void>`
[x] duration is represented as finite integer milliseconds
[x] positive representable duration starts host work
[x] zero and negative integer durations return an immediate fulfilled Promise and start no host work
[x] fractional/NaN/infinite/unrepresentable positive durations are rejected synchronously
[x] an active positive sleep keeps a healthy runtime alive even if its Promise is ignored
[x] multiple positive sleep operations may be outstanding at once
[x] independent equal/near-equal sleeps have no guaranteed relative completion order
[x] Promise settlement after host work happens only on the existing Goja owner
[x] fatal uncaught JavaScript error ends the run without waiting for unrelated pending sleeps
[x] M2 does not add top-level await
[x] M2 does not add setTimeout/setInterval or callback timers
[x] M2 does not add public cancellation or timer handles
[x] M2 does not add filesystem/network/HTTP I/O
[x] M2 does not add a native-module resolution rule
[x] M2 does not add a nested `dou.time` namespace for one function
[x] M2 does not add a second scheduler, event loop, or microtask queue
```

---

# 17. Design Definition of Done

The behavioral design itself is complete when the objective checks below are satisfied. Human review verifies fidelity to the Thesis and Design Law; it does not choose among architecture alternatives already resolved by those rules.

```text
[x] the public async capability is explicitly defined
[x] liveness behavior is explicitly defined
[x] ownership behavior is explicitly defined
[x] multiple outstanding operations are defined
[x] duration boundary behavior is defined
[x] fatal-error behavior with outstanding host work is defined
[x] interaction with M1 modules is defined
[x] top-level await boundary is explicit
[x] self-contained execution remains required
[x] unsupported async features are explicit
[x] the simplest complete solution is identified
[x] no speculative abstraction is required by the behavior
[x] documented Go principles are separated from Dou design inference
[x] the BDD answers "How would the creators of Go do it?"
[x] human review confirms that the BDD follows the Thesis and Design Law
```

The M2 BDD is reviewed and accepted. The SDD may now define the smallest implementation that satisfies this behavior.