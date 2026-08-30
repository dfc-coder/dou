# Dou — M2 Software Design Document

**Status:** Proposed for review  
**Milestone:** M2  
**Objective:** First public async capability and lifecycle expansion  
**Behavioral contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

Implement the accepted M2 behavior with the smallest extension of the existing runtime:

```ts
await dou.sleep(milliseconds)
```

M2 must prove a complete public asynchronous host path while preserving the M0/M1 architecture:

```text
TypeScript
   ↓
dou.sleep(positive integer milliseconds)
   ↓
Goja Promise created on owner
   ↓
Ref
   ↓
Go timer waits outside Goja
   ↓
Post
   ↓
Promise resolves on owner
   ↓
Goja runs Promise continuation
   ↓
Unref
```

M2 does not create a new async runtime. It exposes one public operation through the owner loop that already exists.

---

## 2. Existing foundation

M2 starts from the merged M1 runtime.

The current `Runtime` directly owns:

```text
*goja.Runtime
*eventLoop
stdout io.Writer
```

The existing event loop already owns:

```text
cross-goroutine Post queue
wake channel
owner-only Ref / Unref count
single Goja execution path
```

The current `Run` path is:

```text
module.Program
   ↓
compile every module wrapper
   ↓
eventLoop.run(entry)
   ↓
execute modules dependency-first
   ↓
process posted owner tasks
   ↓
exit when refs == 0 and pending == 0
```

M2 extends this path. It does not replace it.

---

## 3. Architectural shape

The M2 runtime becomes:

```text
runtime.New(stdout)
   ├─ create Goja VM
   ├─ create existing event loop
   ├─ install Promise rejection tracker
   ├─ install console
   └─ install dou
        └─ sleep

runtime.Run(program)
   ├─ compile all module wrappers first
   ├─ create one runState
   ├─ enter existing owner loop
   │    ├─ execute modules
   │    ├─ dou.sleep may start host timers
   │    └─ posted completions resolve Promises
   ├─ on success: wait for already-completed workers to quiesce
   └─ on fatal failure:
        ├─ close run cancellation signal
        ├─ wait for M2 workers to stop
        ├─ discard failed-run pending work/liveness
        └─ return original failure
```

There is still one runtime owner and one event loop.

---

## 4. File-level change

M2 adds one implementation file:

```text
internal/runtime/sleep.go
```

Existing files change only where lifecycle integration is required:

```text
internal/runtime/runtime.go
internal/runtime/loop.go
internal/runtime/runtime_test.go
cmd/dou/main_test.go
```

No new architectural package is introduced.

There is no:

```text
internal/timer
internal/async
internal/scheduler
internal/hostapi
```

One capability does not justify a framework or package boundary.

---

## 5. Public host namespace

`Runtime.New` installs one object named `dou` on the Goja global object, using the same direct host-binding style already used for `console`.

Conceptually:

```go
dou := r.vm.NewObject()
dou.Set("sleep", r.sleep)
r.vm.Set("dou", dou)
```

The exact implementation must check every returned `error` from Goja object installation.

The namespace is not a module and does not participate in M1 resolution.

Therefore this works identically in every module:

```ts
await dou.sleep(10)
```

No import is required.

M2 does not freeze the `dou` object, add descriptors, or create namespace infrastructure not required by the BDD.

---

## 6. Run-scoped lifecycle state

M2 needs one small amount of state that exists only while `Runtime.Run` is active.

```go
type runState struct {
    done    chan struct{}
    workers sync.WaitGroup
}
```

`Runtime` gains one owner-controlled pointer:

```go
run *runState
```

Rules:

```text
Runtime.Run creates runState
Runtime.Run owns closing done
sleep reads r.run only on the Goja owner
worker goroutines receive the runState explicitly
workers only use done and workers
workers never read or write Goja state
r.run becomes nil after Run finishes
```

No mutex is required for `r.run` because it is owner-side state. `sync.WaitGroup` is used exactly for its standard purpose: the owner starts workers and later waits for them to finish during run teardown.

There is no registry of sleeps or timer IDs.

---

## 7. Duration conversion

The host binding accepts one JavaScript Number argument.

Validation is explicit and performed before creating host work.

Conceptual result:

```text
not a JS Number
    → TypeError

NaN / ±Infinity
    → RangeError

fractional Number
    → RangeError

integer <= 0
    → immediate fulfilled Promise

positive integer > max representable milliseconds
    → RangeError

representable positive integer
    → time.Duration(ms) * time.Millisecond
```

The maximum positive millisecond value is derived before multiplication:

```go
maxSleepMilliseconds = int64(math.MaxInt64) / int64(time.Millisecond)
```

The implementation must compare the JavaScript numeric value against that boundary before converting to `time.Duration`, so overflow cannot occur.

Negative values are not converted to `time.Duration`; they take the immediate path.

M2 does not use string durations, a duration object, fractional rounding, or a unit enum.

---

## 8. JavaScript argument errors

Invalid input is a JavaScript caller error, not a Go host error returned to the CLI.

The binding throws synchronously:

```text
wrong JavaScript type     → TypeError
invalid numeric range     → RangeError
```

`TypeError` uses Goja's native error construction.

`RangeError` uses the runtime's built-in ECMAScript `RangeError` constructor directly. M2 does not add an error dependency merely to construct one standard JavaScript error type.

If the built-in `RangeError` constructor cannot be used on a normal initialized Goja runtime, that is a broken internal invariant.

No invalid argument reaches `Ref`, starts a timer, or creates a worker.

---

## 9. Promise creation

Every valid `dou.sleep` call returns a Goja Promise created on the owner:

```go
promise, resolve, _ := vm.NewPromise()
```

The reject function is not needed because sleep has no asynchronous failure mode after its duration has been accepted.

The current pinned Goja API explicitly requires Promise resolving functions to be called on the event loop rather than concurrently with the VM. Dou satisfies that requirement with its existing owner and `Post` path.

No Promise resolver is invoked from a worker goroutine.

---

## 10. Non-positive duration path

For an integer duration `<= 0`, M2 performs no host wait:

```text
create Promise on owner
      ↓
fulfill with undefined on owner
      ↓
return Promise
```

There is no:

```text
Ref
worker goroutine
time.Timer
Post
```

This matches the accepted BDD and the simple boundary of Go's `time.Sleep`: non-positive duration requires no waiting work.

Calling `resolve(undefined)` may return only Goja's documented uncatchable execution errors. Such errors must never be ignored. The owner-side binding propagates them through the active Goja execution rather than converting them to an ordinary Dou validation error.

Promise callbacks still run according to Goja's Promise semantics. Dou does not manually invoke `.then` handlers.

---

## 11. Positive duration path

For a representable positive integer duration:

```text
owner
  │
  ├─ create Promise + resolver
  ├─ Ref()
  ├─ workers.Add(1)
  └─ start one goroutine
          │
          ├─ create time.NewTimer(duration)
          ├─ wait for timer.C OR runState.done
          │
          ├─ timer wins
          │     └─ Post(owner completion)
          │
          └─ run cancellation wins
                └─ return without touching Goja
```

The owner completion is conceptually:

```go
func(*goja.Runtime) error {
    defer r.Unref()
    if err := resolve(goja.Undefined()); err != nil {
        return err
    }
    return r.loop.unhandledPromiseError()
}
```

The worker's `WaitGroup.Done` runs regardless of which wait branch wins.

The worker may carry an opaque completion closure that captures the resolver, but it never invokes or inspects the resolver. The resolver executes only after the closure has been posted back to the owner.

---

## 12. Why `time.NewTimer`, not `time.Sleep`

The public behavior follows the simple semantics of `time.Sleep`, but the implementation uses `time.NewTimer` for positive waits.

Reason:

```text
healthy run
    → wait until duration

fatal run
    → stop waiting immediately
```

A goroutine blocked in `time.Sleep` cannot be asked to stop early. The accepted BDD requires a fatal JavaScript error not to wait for unrelated sleeps.

`time.NewTimer` plus a `select` on one shared run cancellation channel solves that requirement directly with the standard library:

```go
select {
case <-timer.C:
    // normal completion
case <-state.done:
    // run ended
}
```

This avoids a timer registry, timer IDs, a scheduler, or public cancellation API.

This is an implementation deviation from literally calling `time.Sleep`, not a deviation from the Go-aligned design principle. The public semantic boundary remains the same.

---

## 13. Fatal run teardown

The existing event loop already returns the first execution/task error immediately instead of waiting for `refs` to reach zero.

M2 must additionally ensure positive sleep workers from that failed run do not outlive the run and later enqueue stale Promise completions.

`Runtime.Run` therefore performs run-scoped teardown after `eventLoop.run` returns an error:

```text
close(runState.done)
        ↓
all M2 timer workers wake or finish
        ↓
runState.workers.Wait()
        ↓
eventLoop discards pending tasks from failed run
        ↓
eventLoop abandons failed-run liveness refs
        ↓
return original error
```

The loop reset happens only after M2 workers have quiesced, so no M2 worker can race in a later completion after cleanup.

Resetting outstanding liveness on a fatal run is not an alternative to balanced `Ref`/`Unref` during normal execution. Normal execution retains the existing invariant:

```text
Unref without Ref → panic
```

A fatal run is abandoning its outstanding work by definition.

---

## 14. Healthy run completion

Healthy behavior remains governed by the existing event loop:

```text
refs == 0
AND pending queue empty
    ↓
Run may finish
```

Each positive sleep obtains exactly one `Ref` before its worker starts and releases exactly one `Unref` inside the posted owner completion.

For multiple sleeps:

```text
sleep A → Ref
sleep B → Ref
sleep C → Ref

A completion → Unref
B completion → Unref
C completion → Unref

refs reaches zero only after all delivered completions
```

The existing integer reference count is sufficient. No collection of active timers is required for healthy liveness.

Before returning successfully, `Runtime.Run` waits for `runState.workers` to reach zero. Under healthy operation this is only a quiescence check: `refs == 0` already proves every accepted positive sleep posted and delivered its completion.

---

## 15. Independent completion order

Each positive sleep uses an independent standard-library timer and posts through the existing queue.

Dou does not sort completions by requested deadline and does not add a tie-breaker.

Therefore:

```text
different clearly separated deadlines
    → ordinary timer behavior determines completion

equal / near-equal deadlines
    → both complete
    → relative public order unspecified
```

This avoids inventing scheduling semantics the runtime does not need.

---

## 16. Promise rejection tracking

M2 makes Promise-based host APIs public, so the accepted BDD requires an uncaught failure in an async continuation to remain a fatal JavaScript run failure.

Goja provides `Runtime.SetPromiseRejectionTracker` specifically for host handling of rejected Promises without handlers.

M2 uses that API directly.

The event loop stores unhandled rejections in owner-observed rejection order:

```go
unhandled []*goja.Promise
```

Tracker behavior:

```text
PromiseRejectionReject
    → append promise if currently unhandled

PromiseRejectionHandle
    → remove that promise if present
```

A slice is used instead of a map because:

```text
order is visible
data set is expected to be small
removal is simple
first fatal rejection is deterministic
```

No locking is needed; Goja invokes the tracker on the VM owner.

---

## 17. Promise failure checkpoint

The event loop checks for an unhandled rejection after each owner task boundary:

```text
run entry task
    ↓
check unhandled Promise rejection

posted task
    ↓
check unhandled Promise rejection
```

This check happens after Goja has processed Promise jobs caused by the completed owner operation.

If a rejected Promise gained a handler during that same owner execution, the tracker removes it before the checkpoint.

If an unhandled rejection remains, the loop returns a normal Go `error` containing the rejection reason. That error triggers the same fatal run teardown as another JavaScript execution error.

Dou does not build its own Promise queue or rejection scheduler.

---

## 18. Error and invariant boundary

M2 preserves the Design Law:

```text
expected host/runtime failure → error
JavaScript caller failure     → JavaScript exception
broken internal invariant     → panic
```

Examples:

```text
module compile failure                      → error
uncaught JavaScript exception               → error
unhandled Promise rejection                 → error
Goja resolver uncatchable failure in task   → error
invalid dou.sleep argument                  → JS TypeError / RangeError
failed installation of dou                  → error
Unref without Ref                           → panic
positive sleep invoked with no active run   → panic
missing built-in RangeError constructor      → panic
```

There is no global `recover`.

---

## 19. Concurrency ownership

M2 has exactly two execution domains:

```text
Goja owner
    owns:
      goja.Runtime
      goja.Value
      Promise creation
      Promise resolve
      JavaScript execution
      Ref / Unref
      rejection tracking

sleep worker
    owns:
      time.Timer
      read-only run cancellation channel
      WaitGroup completion
      calling Runtime.Post
```

The sleep worker MUST NOT:

```text
call resolve
call reject
access goja.Runtime
convert Go values with vm.ToValue
read Promise state
execute JavaScript
call Ref or Unref
```

`Post` remains the only cross-goroutine bridge back to the owner.

---

## 20. M1 module integration

M2 does not modify `internal/module`.

The complete module graph is still:

```text
read
transform
parse
validate
resolve
cycle-check
link-check
render wrappers
compile all wrappers
execute
```

No JavaScript or `dou.sleep` call can execute before M1 graph/build validation succeeds.

`dou` is a global host object on the one runtime, so every module sees the same capability without altering module dependencies or identity.

No native module syntax is introduced.

---

## 21. Top-level await

M2 does not change module evaluation.

This remains rejected:

```ts
await dou.sleep(1)
```

at module top level.

Users write:

```ts
async function main() {
  await dou.sleep(1)
}

main()
```

Adding top-level await would require module evaluation semantics beyond the accepted M2 objective and remains outside this milestone.

---

## 22. Testing strategy

### `internal/runtime`

Tests must verify:

```text
dou is installed
sleep returns a Promise
positive sleep resolves with undefined
positive sleep keeps runtime alive
ignored positive sleep keeps runtime alive
zero sleep starts no host worker/ref
negative sleep starts no host worker/ref
non-number throws TypeError
fraction throws RangeError
NaN throws RangeError
Infinity throws RangeError
positive overflow throws RangeError
multiple sleeps all complete
each positive sleep owns one liveness reference
resolver executes only through owner Post
fatal entry error cancels outstanding sleeps quickly
failed run leaves no stale M2 completion for a later Run
unhandled Promise rejection becomes run error
handled Promise rejection is not reported as fatal
existing console/runtime tests remain green
race detector remains green
```

Tests that need lifecycle visibility should inspect runtime-private state from the `runtime` package tests rather than expose new production diagnostics.

### `cmd/dou`

End-to-end tests must verify:

```text
await dou.sleep from main.ts
sleep from imported module
A B C ordering for fulfilled sleep(0) Promise continuation
multiple Promise.all sleeps
invalid duration error type/message surface
async continuation throw exits non-zero
fatal entry throw does not wait for long sleep
M1 graph error still prevents all execution
```

### CI smoke

Add one self-contained async smoke test using the built binary with JavaScript tooling absent from `PATH`.

Existing M1 smoke remains.

---

## 23. No new dependency

M2 requires only:

```text
Go standard library:
  math
  sync
  time

existing dependency:
  goja
```

No third-party timer, scheduler, event loop, Promise, cancellation, or error package is added.

The binary remains Pure Go.

---

## 24. How would the creators of Go do it?

This section distinguishes documented Go evidence from Dou-specific inference. It does not claim that the Go creators reviewed Dou.

### Technically possible solution

A general runtime could add:

```text
Timer interface
TimerManager
scheduler
priority queue
timer registry
numeric timer IDs
clearTimeout
setTimeout
setInterval
AbortController
context propagation framework
native runtime modules
async provider registry
worker pool
custom Promise job queue
```

All are technically possible. None is required for the accepted M2 behavior.

### Go-aligned solution

Use the concrete standard primitives already matching the problem:

```text
one host function
Goja Promise
one goroutine per outstanding positive sleep
time.Timer
channel close for run cancellation
sync.WaitGroup for teardown
existing Post
existing Ref / Unref
existing owner loop
```

The main flow stays readable without learning a new framework.

### Dou decision

Dou installs `dou.sleep` directly on the runtime.

For a positive duration it creates a Goja Promise, takes one liveness reference, starts one cancellable standard-library timer worker, and posts a single completion back to the existing owner.

For a non-positive duration it fulfills the Promise immediately without host work.

The existing event loop also adopts Goja's Promise rejection tracker because public Promise-based host behavior now requires fatal unhandled async failures to be observable as run errors.

### What we deliberately do NOT build

```text
new package for timers
Timer interface
TimerManager
timer registry
timer handle
public cancellation
setTimeout/setInterval
second event loop
second scheduler
second microtask queue
worker pool
context framework
native dou module system
dou.time namespace
duration type
fraction rounding
```

### Evidence

**Documented Go principles and mechanisms:**

- Go's official design material emphasizes simplicity, readability, orthogonality, and avoiding unnecessary concepts.
- `time.Sleep` defines the simple public semantic boundary: positive waits; zero or negative returns immediately.
- `time.Timer` and channels are standard-library mechanisms for waiting while retaining a cancellation path.
- goroutines and channels are direct Go concurrency primitives.
- `sync.WaitGroup` exists to wait for a collection of goroutines/tasks to complete.

Primary Go references:

- https://go.dev/doc/faq
- https://go.dev/talks/2015/gophercon-goevolution.slide
- https://go.dev/talks/2012/splash.article
- https://pkg.go.dev/time#Sleep
- https://pkg.go.dev/time#Timer
- https://pkg.go.dev/sync#WaitGroup

**Documented Goja mechanisms:**

- `Runtime.NewPromise` creates a Promise plus resolving functions and explicitly warns that resolving functions are not goroutine-safe; its documented example returns resolution through an event loop.
- `Runtime.SetPromiseRejectionTracker` is the provided host hook for rejected Promises without handlers.

Pinned source evidence:

- `github.com/dop251/goja` commit `8f1c0696a37b`, `builtin_promise.go`

**Dou inference:**

- Promise is the public TypeScript composition mechanism because it already exists in Goja and avoids adding a callback-timer model.
- `dou` is the smallest explicit host namespace.
- integer milliseconds are the smallest unambiguous bridge from JavaScript Number to host duration for this one API.
- a run-scoped closed channel is simpler than introducing a cancellation framework for one internal lifetime signal.
- one timer goroutine per outstanding sleep is preferable to a scheduler/registry until measured scale demonstrates a real problem.

### Deviations and justification

The implementation uses `time.NewTimer` rather than literally blocking in `time.Sleep`.

```text
rule being preserved:
  simple sleep semantics

concrete reason:
  fatal JavaScript failure must terminate without waiting for unrelated sleep duration

simple alternative rejected:
  goroutine calling time.Sleep cannot stop early

complexity cost accepted:
  one Timer and one select per positive sleep

removal criterion:
  none while fatal-run cancellation remains a requirement
```

This is the minimum additional mechanism required by the accepted BDD.

---

## 25. Derived design gates

These are resolved by the Design Law and the accepted BDD, not offered as architecture choices.

```text
[x] no new architectural package
[x] `dou` installed directly by runtime
[x] `dou.sleep` implemented directly in internal/runtime
[x] Goja NewPromise is the Promise mechanism
[x] resolver called only on owner
[x] existing Post is the only worker-to-owner bridge
[x] existing Ref/Unref remains the healthy liveness mechanism
[x] one goroutine per positive outstanding sleep
[x] standard time.Timer provides cancellable wait
[x] one run-scoped done channel provides fatal-run cancellation
[x] one WaitGroup provides worker teardown
[x] no timer registry or IDs
[x] no public cancellation
[x] non-positive sleep starts no host work
[x] duration conversion cannot overflow
[x] Promise rejection tracker handles fatal unhandled async failure
[x] rejection order is deterministic without map iteration
[x] M1 module package remains unchanged
[x] top-level await remains unchanged
[x] no new third-party dependency
[x] no second event loop/scheduler/microtask queue
[x] SDD answers "How would the creators of Go do it?"
[ ] human review confirms that this SDD faithfully implements the accepted BDD and Design Law
```

No implementation begins until the final review gate is accepted.

---

## 26. Implementation Definition of Done

M2 implementation will be complete when:

```text
[ ] accepted M2 BDD scenarios pass
[ ] dou.sleep positive path passes
[ ] zero/negative immediate path passes
[ ] duration validation tests pass
[ ] multiple outstanding sleeps pass
[ ] liveness tests pass
[ ] owner-only Promise resolution is verified
[ ] fatal run cancels sleep workers without waiting for duration
[ ] failed Run leaves no stale M2 completion
[ ] unhandled async continuation failure returns non-zero
[ ] handled rejection does not fail the run
[ ] M1 module behavior remains green
[ ] M0 console/runtime behavior remains green
[ ] no timer/scheduler abstraction was introduced
[ ] no new dependency was introduced
[ ] gofmt check passes
[ ] go test ./... passes
[ ] go test -race ./... passes
[ ] CGO_ENABLED=0 go build ./cmd/dou passes
[ ] existing module smoke passes
[ ] async PATH=/nonexistent smoke passes
```

Implementation may not weaken the accepted BDD or this SDD.