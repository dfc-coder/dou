# Dou — M2 Behavior-Driven Design

**Status:** Proposed for review  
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

M2 must now make that async model observable to TypeScript through one deliberately small public capability.

The proposed vertical slice is:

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

The important behavior is not the timer itself. The timer is the smallest useful operation that proves the public async contract end to end:

```text
TypeScript
   ↓
dou.sleep(milliseconds)
   ↓
Promise created on the Goja owner
   ↓
runtime kept alive
   ↓
waiting happens outside Goja
   ↓
completion is posted back
   ↓
Promise settles on the Goja owner
   ↓
JavaScript continuation runs
   ↓
runtime exits when idle
```

## 2. Proposed M2 decisions

These decisions are proposed by this BDD and require human review before the document is accepted.

```text
Public async capability     dou.sleep(milliseconds)
Return value                Promise<void>
Duration unit               milliseconds
Accepted duration           finite number >= 0
Fractional milliseconds     allowed
Zero duration               allowed and still asynchronous
Top-level await             not added in M2
Timer callbacks             not added in M2
setTimeout/setInterval      not added in M2
Cancellation                not added in M2
Timer handles/IDs           not added in M2
Native module specifiers    not added in M2
Filesystem/network/HTTP     not added in M2
Goja ownership              unchanged: one owner
Host waiting                must not access Goja
Promise settlement          owner only
Runtime liveness            active sleep keeps runtime alive
Fatal JS error              ends the run; unrelated pending sleep must not delay failure
External JS toolchain       not required
```

## 3. Why `sleep` is the M2 capability

M2 needs a real asynchronous host operation, not merely a deferred JavaScript callback.

A timer is the smallest operation that requires all of the lifecycle mechanics M2 exists to prove:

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

A filesystem, HTTP, or networking API would test the same runtime mechanics while also introducing I/O contracts, permissions, path semantics, protocols, and error models that belong to M3.

M2 therefore uses time only as the minimal host-side source of asynchronous completion.

---

# Feature 1 — Public asynchronous sleep

```gherkin
Feature: Sleep asynchronously
  As a TypeScript developer
  I want one native asynchronous operation
  So that I can compose asynchronous code without leaving Dou's runtime model
```

### Scenario: await a sleep

```gherkin
Scenario: Continue after a sleep resolves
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

# Feature 2 — Sleep is genuinely asynchronous

```gherkin
Feature: Asynchronous completion
  As a TypeScript developer
  I want sleep completion to occur after the current JavaScript turn
  So that the API has one predictable asynchronous meaning
```

### Scenario: zero milliseconds does not settle synchronously

```gherkin
Scenario: Zero-duration sleep still completes asynchronously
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

M2 does not define exact scheduler latency. It defines only that accepted sleep operations complete asynchronously and not in the initiating JavaScript call stack.

---

# Feature 3 — Runtime liveness

```gherkin
Feature: Keep the runtime alive for public async work
  As a TypeScript developer
  I want accepted host work to keep Dou alive
  So that asynchronous completion is not lost when synchronous JavaScript finishes
```

### Scenario: ignored Promise still keeps the runtime alive

```gherkin
Scenario: Active sleep prevents early process exit
  Given "main.ts" contains:
    """
    dou.sleep(1).then(() => console.log("done"))
    """
  When I execute "dou run main.ts"
  Then the process does not exit before the sleep completion is delivered
  And stdout is "done\n"
  And the process exits with status 0 afterward
```

### Scenario: runtime exits after the last sleep completes

```gherkin
Scenario: Exit when all asynchronous host work is finished
  Given the entry JavaScript has returned
  And all accepted sleep operations have completed
  And no owner tasks remain pending
  Then Dou exits successfully
```

### Scenario: invalid sleep does not create liveness

```gherkin
Scenario: Rejected arguments do not keep the runtime alive
  Given JavaScript calls `dou.sleep(-1)` inside a try/catch
  When the invalid argument is reported
  Then no asynchronous sleep operation remains outstanding
  And the runtime may exit normally when no other work exists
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
  Given a sleep duration has elapsed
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
  I want more than one sleep to be outstanding
  So that the first async API composes with Promises instead of becoming a serialized special case
```

### Scenario: wait for multiple sleeps

```gherkin
Scenario: Multiple outstanding sleeps all complete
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

### Scenario: one completed sleep does not release another sleep's liveness

```gherkin
Scenario: Each outstanding operation owns its own lifetime
  Given two sleep operations are outstanding
  When one operation completes
  Then the runtime remains alive for the other operation
  And the runtime becomes idle only after both have completed
```

M2 does not promise a deterministic completion order for independent sleeps whose deadlines are equal or sufficiently close.

---

# Feature 6 — Module integration

```gherkin
Feature: Async capability across modules
  As a TypeScript developer
  I want the same async capability available inside any Dou module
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
Feature: Validate sleep duration
  As a TypeScript developer
  I want invalid durations rejected immediately
  So that invalid host work never enters the runtime lifecycle
```

### Scenario: non-number duration

```gherkin
Scenario: Reject a non-number duration
  When JavaScript evaluates `dou.sleep("10")`
  Then a JavaScript TypeError is thrown synchronously
  And no Promise-backed host operation is started
```

### Scenario: negative duration

```gherkin
Scenario: Reject a negative duration
  When JavaScript evaluates `dou.sleep(-1)`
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

### Scenario: zero is valid

```gherkin
Scenario: Accept zero milliseconds
  When JavaScript evaluates `dou.sleep(0)`
  Then a Promise is returned
  And the Promise completes asynchronously
```

### Scenario: fractional milliseconds are valid

```gherkin
Scenario: Accept a fractional non-negative duration
  When JavaScript evaluates `dou.sleep(0.5)`
  Then a Promise is returned
  And the operation completes asynchronously
```

M2 does not promise sub-millisecond scheduling precision. A fractional value is accepted as a duration request, not as a precision guarantee.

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

M2 therefore distinguishes normal liveness from fatal execution failure: accepted async work keeps a healthy run alive, but it does not mask or delay an uncaught JavaScript failure.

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

Users can compose M2 using normal async functions and Promises without changing M1's module evaluation model.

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
one public host namespace already owned by Dou
  dou.sleep(milliseconds)

one Promise-returning host capability
  Promise<void>

public runtime liveness
  accepted sleep keeps the run alive

owner-safe completion
  host wait outside Goja
  completion posted back
  Promise settled on owner

multiple outstanding sleep operations

explicit invalid-argument behavior

fatal-error behavior with pending host work
```

# 14. What M2 does NOT build

```text
setTimeout
setInterval
clearTimeout
clearInterval
callback-based timer API
timer IDs
timer handles
cancellation
AbortController integration
native module specifiers
"dou:time" modules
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
```

The absence of these features is deliberate.

---

# 15. How would the creators of Go do it?

### Applicable principles

**Documented Go principles/mechanisms:**

- Go's standard `time` package exposes `time.Sleep` as a small blocking primitive rather than requiring a timer framework for the basic operation.
- Goroutines allow blocking host work to occur independently without making the caller manage OS threads directly.
- Go favors explicit, small primitives that compose over broad framework surfaces.
- Expected failures are handled explicitly rather than through panic-driven normal control flow.

**Existing Dou constraints:**

- one `goja.Runtime` has one logical owner;
- host work outside that owner must not touch Goja;
- `Post` is the return path to the owner;
- `Ref`/`Unref` already separate future work from currently queued work;
- Goja owns Promise job semantics.

### Application to this behavior

The smallest complete M2 capability is one operation that genuinely leaves the owner and later returns:

```text
dou.sleep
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

The public TypeScript surface remains one method. The implementation must reuse the M0 lifecycle rather than inventing a general async framework.

Using a Promise is a Dou design inference, not a claim about how the Go team would design a TypeScript API. Promise is the native TypeScript/JavaScript composition mechanism already provided by Goja, while Go supplies the host-side waiting mechanism underneath.

Using milliseconds is also a Dou product decision. TypeScript has a single numeric type and M2 does not introduce a new duration type merely to wrap one timer operation.

### Complexity we avoid

M2 deliberately avoids:

```text
Timer abstraction
scheduler abstraction
timer registry
timer handles
callback timer API
cancellation protocol
native runtime module system
new JavaScript worker
second event loop
I/O APIs
```

A Go team reviewer would likely ask why any of those concepts are necessary to prove one asynchronous operation. In M2 they are not.

### Deviations

None.

---

# 16. Design review questions

The following decisions must be explicitly accepted before the M2 SDD is created:

```text
[ ] public API is `dou.sleep(milliseconds)`
[ ] `dou.sleep` returns `Promise<void>`
[ ] milliseconds are represented by a finite non-negative number
[ ] fractional milliseconds are accepted without a precision guarantee
[ ] `dou.sleep(0)` is still asynchronous
[ ] an active accepted sleep keeps the runtime alive even if its Promise is not awaited
[ ] multiple sleep operations may be outstanding at once
[ ] independent equal/near-equal sleeps have no guaranteed relative completion order
[ ] invalid type throws synchronous TypeError and starts no host work
[ ] negative/NaN/infinite duration throws synchronous RangeError and starts no host work
[ ] Promise settlement happens only on the existing Goja owner
[ ] fatal uncaught JavaScript error ends the run without waiting for unrelated pending sleeps
[ ] M2 does not add top-level await
[ ] M2 does not add setTimeout/setInterval or callback timers
[ ] M2 does not add cancellation or timer handles
[ ] M2 does not add filesystem/network/HTTP I/O
[ ] M2 does not add a native-module resolution rule
[ ] M2 does not add a second scheduler, event loop, or microtask queue
```

---

# 17. Design Definition of Done

The M2 BDD is ready to be accepted when:

```text
[ ] the public async capability is explicitly defined
[ ] liveness behavior is explicitly defined
[ ] ownership behavior is explicitly defined
[ ] multiple outstanding operations are defined
[ ] invalid argument behavior is defined
[ ] fatal-error behavior with outstanding host work is defined
[ ] interaction with M1 modules is defined
[ ] top-level await boundary is explicit
[ ] self-contained execution remains required
[ ] unsupported async features are explicit
[ ] the simplest complete solution is identified
[ ] no speculative abstraction is required by the behavior
[ ] documented Go principles are separated from Dou design inference
[ ] the BDD answers "How would the creators of Go do it?"
[ ] human review accepts the design decisions above
```

No SDD or implementation should begin until this BDD is reviewed and accepted.
