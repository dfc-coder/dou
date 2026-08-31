# Dou — M2 Software Design Document

**Status:** Reviewed and accepted  
**Milestone:** M2  
**Objective:** First public async capability and lifecycle expansion  
**Behavioral contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M2 exposes the first real asynchronous host capability to TypeScript without creating a second async runtime:

```ts
await dou.sleep(milliseconds)
```

The complete path is:

```text
TypeScript
   ↓
dou.sleep(positive integer milliseconds)
   ↓
Goja Promise created on the owner
   ↓
Ref
   ↓
Go time.Timer waits outside Goja
   ↓
Post
   ↓
Promise resolves on the owner
   ↓
Goja runs Promise continuation
   ↓
Unref
```

M2 extends the M0 owner/liveness model and composes with M1 modules. It does not replace either.

---

## 2. Existing foundation

Before M2, `Runtime` already owns:

```text
*goja.Runtime
*eventLoop
stdout io.Writer
```

The event loop already provides:

```text
Post       cross-goroutine queue to the owner
Ref        owner-side liveness acquisition
Unref      owner-side liveness release
wake       notification for posted work
one owner  all Goja access is serialized
```

M1 already guarantees that the complete module graph is built, validated, linked, and compiled before module execution begins.

M2 reuses all of this directly.

---

## 3. File-level design

Production changes are limited to:

```text
internal/runtime/runtime.go
internal/runtime/loop.go
internal/runtime/sleep.go
```

Tests and CI extend:

```text
internal/runtime/*_test.go
cmd/dou/*_test.go
.github/workflows/ci.yml
```

No new architectural package exists.

There is no:

```text
internal/timer
internal/async
internal/scheduler
internal/hostapi
TimerManager
Timer interface
provider registry
```

One host operation does not justify a framework.

---

## 4. Native host namespace

`Runtime.New` installs one global host object directly:

```text
dou
 └─ sleep
```

Conceptually:

```go
dou := vm.NewObject()
dou.Set("sleep", r.sleep)
vm.Set("dou", dou)
```

Installation errors are ordinary Go errors.

`dou` is not a package and does not participate in M1 module resolution. Every module executed by the same runtime sees the same host object.

M2 deliberately does not introduce:

```text
global sleep()
dou.time
dou:time
native runtime modules
```

---

## 5. Run-scoped lifecycle

M2 adds only the state required to stop outstanding sleep workers when a run fails:

```go
type runState struct {
    done    chan struct{}
    workers sync.WaitGroup
}
```

`Runtime` owns one active pointer:

```go
run *runState
```

Rules:

```text
Runtime.Run creates runState
Runtime.Run owns closing done
sleep reads r.run only on the Goja owner
workers receive the runState explicitly
workers only use done and workers
r.run is nil outside an active Run
```

No timer registry, timer ID, or per-sleep object is retained by the runtime.

---

## 6. Duration contract

The public parameter is a primitive JavaScript Number representing milliseconds.

```text
primitive finite integer > 0
    → asynchronous host sleep

primitive finite integer <= 0
    → already-fulfilled Promise<void>
    → no timer
    → no Ref
    → no worker

fractional Number
NaN
±Infinity
positive value beyond host representation
    → synchronous RangeError

non-Number
Number object wrapper
missing argument
    → synchronous TypeError
```

A positive value is accepted only when multiplication by `time.Millisecond` cannot overflow Go's `time.Duration`.

The boundary is checked before conversion:

```go
maxSleepMilliseconds = math.MaxInt64 / int64(time.Millisecond)
```

M2 does not introduce duration strings, unit enums, duration objects, or fractional rounding rules.

---

## 7. JavaScript caller errors

Invalid `dou.sleep` arguments are JavaScript caller failures.

They are thrown synchronously as standard ECMAScript errors:

```text
wrong JS type       → TypeError
invalid numeric form→ RangeError
```

No invalid call may:

```text
create host work
Ref the runtime
start a goroutine
start a timer
Post completion
```

This preserves the runtime error law:

```text
expected Go failure       → error
host/API failure in JS    → JavaScript exception
broken internal invariant → panic
```

---

## 8. Promise creation

Every valid call creates its Promise on the Goja owner:

```go
promise, resolve, _ := vm.NewPromise()
```

The pinned Goja API explicitly states that Promise resolving functions are not goroutine-safe and must return through an event loop.

Dou therefore never calls `resolve` from the sleep worker.

Goja remains responsible for Promise jobs and continuation semantics. Dou does not implement a microtask queue.

---

## 9. Non-positive path

For an integer duration `<= 0`:

```text
owner
  ↓
create Promise
  ↓
resolve(undefined)
  ↓
return Promise
```

There is no:

```text
Ref
worker
time.Timer
Post
```

Although the Promise is already fulfilled, `.then()` and `await` continuation behavior remains ordinary Goja Promise behavior.

For example:

```ts
console.log("A")
dou.sleep(0).then(() => console.log("C"))
console.log("B")
```

produces:

```text
A
B
C
```

---

## 10. Positive path

For a representable positive integer duration:

```text
owner
  ├─ create Promise + resolver
  ├─ Ref
  ├─ workers.Add(1)
  └─ start one goroutine
          │
          ├─ time.NewTimer(duration)
          ├─ select timer.C OR runState.done
          │
          ├─ timer wins
          │     └─ Post completion
          │
          └─ run cancellation wins
                └─ return without Goja access
```

The posted completion executes on the owner:

```text
resolve(undefined)
      ↓
Unref
```

The worker may carry an opaque Go closure containing the resolver, but it never invokes or inspects that resolver.

---

## 11. Why `time.NewTimer` instead of `time.Sleep`

The public semantic boundary follows Go's `time.Sleep`:

```text
positive duration → wait
non-positive      → no wait
```

The implementation uses `time.NewTimer` because M2 also requires a failed run to stop waiting immediately.

```go
select {
case <-timer.C:
    // normal completion
case <-state.done:
    // failed run ended
}
```

A goroutine blocked in `time.Sleep` cannot be cancelled early.

`time.Timer` plus one run-scoped closed channel is the smallest standard-library mechanism that satisfies both requirements.

---

## 12. Healthy liveness

The existing event-loop rule remains authoritative:

```text
refs == 0
AND pending queue empty
    ↓
Run may finish
```

Each positive sleep owns exactly one liveness reference:

```text
sleep A → Ref
sleep B → Ref
sleep C → Ref

A completion → Unref
B completion → Unref
C completion → Unref
```

An ignored Promise does not cancel accepted host work. The positive sleep itself owns its lifetime.

Multiple sleeps may therefore be outstanding concurrently without any timer registry.

---

## 13. Fatal run teardown

The first fatal execution/task error wins.

If a run fails while positive sleeps are outstanding:

```text
close(runState.done)
        ↓
sleep workers stop or finish
        ↓
workers.Wait()
        ↓
discard failed-run pending owner tasks
        ↓
abandon failed-run refs
        ↓
clear failed-run rejection state/wake signal
        ↓
return original error
```

Cleanup happens only after M2 workers have quiesced, preventing a worker from posting stale sleep completion into a later `Run` on the same Runtime.

Normal successful execution still requires balanced `Ref`/`Unref`; `Unref` without `Ref` remains an invariant panic.

---

## 14. Independent completion order

Each positive sleep uses its own standard-library timer and the existing `Post` queue.

Dou does not sort timer completions and does not invent a tie-breaker.

```text
all accepted sleeps complete
relative order for equal/near-equal deadlines is unspecified
```

This avoids unnecessary scheduler semantics.

---

## 15. Unhandled Promise rejection

M2 makes Promise-based host behavior public, so asynchronous continuation failures must not disappear silently.

Dou uses Goja's native:

```go
Runtime.SetPromiseRejectionTracker
```

The owner loop keeps unhandled Promises in owner-observed order.

```text
PromiseRejectionReject
    → add if not already tracked

PromiseRejectionHandle
    → remove if tracked
```

After the entry owner task and after every posted owner task, the event loop checks whether an unhandled rejection remains.

If one remains:

```text
first unhandled rejection
      ↓
ordinary Go error containing rejection reason
      ↓
normal fatal run teardown
```

A rejection that has a handler is not reported as fatal.

No separate Promise scheduler is introduced.

---

## 16. Concurrency ownership

M2 has exactly two execution domains.

### Goja owner

Owns:

```text
goja.Runtime
goja.Value
Promise creation
Promise settlement
JavaScript execution
Ref / Unref
Promise rejection tracking
```

### Sleep worker

Owns:

```text
time.Timer
read-only run cancellation channel
WaitGroup completion
calling Runtime.Post
```

The worker must never:

```text
call resolve/reject
access goja.Runtime
access goja.Value
convert values through the VM
execute JavaScript
call Ref
call Unref
```

`Post` is still the only worker-to-owner bridge.

---

## 17. M1 integration

`internal/module` is unchanged.

The M1 order remains:

```text
read reachable graph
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

No `dou.sleep` call can execute before graph/build validation succeeds.

`dou` is a host global, so imported modules use the same capability without adding a second resolution model.

---

## 18. Top-level await

M2 does not alter module evaluation.

This remains unsupported:

```ts
await dou.sleep(1)
```

Users compose async behavior through functions and Promises:

```ts
async function main() {
  await dou.sleep(1)
}

main()
```

Top-level await remains outside M2.

---

## 19. Error and invariant boundary

```text
module compile failure                    → error
uncaught JavaScript exception             → error
unhandled Promise rejection               → error
Goja uncatchable resolver failure         → error
invalid dou.sleep argument                → JS TypeError / RangeError
failed installation of dou                → error
Unref without Ref                         → panic
Run invoked while another Run is active   → panic
positive sleep without an active Run      → panic
broken built-in RangeError assumption     → panic
```

There is no global `recover`.

---

## 20. Dependencies

M2 adds no third-party dependency.

It uses only:

```text
standard library:
  fmt
  math
  sync
  time

existing dependency:
  goja
```

The binary remains Pure Go and self-contained.

---

## 21. Testing strategy

Runtime tests cover:

```text
dou.sleep returns Promise<void>
positive sleep completes
positive sleep owns liveness
ignored Promise still completes
zero/negative path creates no host lifetime
fulfilled sleep(0) keeps ordinary Promise ordering
non-number TypeError
Number object TypeError
missing duration TypeError
fraction RangeError
NaN RangeError
Infinity RangeError
positive overflow RangeError
multiple outstanding sleeps
fatal run cancels long sleep promptly
failed Run leaves no stale completion
unhandled async continuation failure becomes Run error
handled async failure does not fail Run
M0 runtime/console behavior remains green
```

CLI acceptance tests cover:

```text
await dou.sleep in main.ts
sleep from imported module
sleep(0) A/B/C ordering
Promise.all with multiple sleeps
invalid duration error surface
unhandled async continuation exits non-zero
entry failure does not wait for unrelated sleep
M1 graph failure prevents sleep execution
```

CI verifies:

```text
gofmt
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
existing PATH=/nonexistent M1 module smoke
new PATH=/nonexistent M2 async smoke
```

---

## 22. How would the creators of Go do it?

This is a design filter, not a claim that the Go creators reviewed Dou.

### Technically possible solution

A general runtime could add:

```text
Timer interface
TimerManager
scheduler
priority queue
timer registry
timer IDs
setTimeout
setInterval
clearTimeout
AbortController
context framework
worker pool
custom Promise queue
native runtime modules
```

None is required by the M2 behavior.

### Go-aligned solution

Use concrete primitives that already match the problem:

```text
one host function
Goja Promise
one goroutine per positive sleep
time.Timer
one cancellation channel per Run
sync.WaitGroup
existing Post
existing Ref / Unref
existing owner loop
```

### Documented Go principles and mechanisms

- Go's design material emphasizes simplicity, readability, orthogonality, and minimal concepts.
- `time.Sleep` exposes a simple positive-vs-non-positive semantic boundary.
- `time.Timer`, goroutines, channels, and `sync.WaitGroup` are direct standard-library concurrency mechanisms.
- Go favors explicit ownership and straightforward composition over framework machinery without a demonstrated need.

Primary references:

- https://go.dev/doc/faq
- https://go.dev/talks/2015/gophercon-goevolution.slide
- https://go.dev/talks/2012/splash.article
- https://pkg.go.dev/time#Sleep
- https://pkg.go.dev/time#Timer
- https://pkg.go.dev/sync#WaitGroup

### Documented Goja mechanisms

- `Runtime.NewPromise` creates a Promise plus resolving functions and explicitly states those functions are not goroutine-safe.
- Goja's documented example resolves host work by returning through an event loop.
- `Runtime.SetPromiseRejectionTracker` is the provided host hook for rejected Promises without handlers.

Pinned Goja source:

```text
github.com/dop251/goja
commit 8f1c0696a37b
```

### Dou inference

- Promise is the public TypeScript composition mechanism because it already exists in Goja.
- `dou` is the smallest explicit host namespace.
- integer milliseconds are the smallest unambiguous Number-to-duration contract for this one API.
- one cancellable timer goroutine per outstanding sleep is simpler than a scheduler until measurement proves otherwise.
- one run-scoped closed channel is simpler than a cancellation framework for one internal lifecycle signal.

### Deviation and justification

Dou uses `time.NewTimer` instead of literally calling `time.Sleep`.

```text
reason:
  fatal JavaScript failure must not wait for unrelated sleeps

simpler alternative rejected:
  time.Sleep cannot be stopped early

complexity accepted:
  one Timer + one select per positive sleep

removal criterion:
  none while fatal-run cancellation remains required
```

No other deviation is required.

---

## 23. Accepted design gates

```text
[x] no new architectural package
[x] `dou` installed directly by Runtime
[x] `dou.sleep` implemented directly in internal/runtime
[x] Goja NewPromise is the Promise mechanism
[x] resolver executes only on the owner
[x] Post is the only worker-to-owner bridge
[x] Ref/Unref remains the healthy liveness mechanism
[x] one goroutine per positive outstanding sleep
[x] time.Timer provides cancellable waiting
[x] one run-scoped done channel provides failed-run cancellation
[x] one WaitGroup provides worker teardown
[x] no timer registry or IDs
[x] no public cancellation
[x] non-positive sleep creates no host work
[x] duration conversion cannot overflow
[x] primitive Number boundary is explicit
[x] Promise rejection tracker handles unhandled async failure
[x] rejection ordering does not depend on map iteration
[x] M1 module package remains unchanged
[x] top-level await remains unchanged
[x] no new third-party dependency
[x] no second event loop, scheduler, or microtask queue
[x] SDD answers "How would the creators of Go do it?"
[x] human review accepted through the explicit implementation request
```

---

## 24. Implementation Definition of Done

```text
[x] accepted M2 BDD scenarios pass
[x] dou.sleep positive path passes
[x] zero/negative immediate path passes
[x] duration validation tests pass
[x] multiple outstanding sleeps pass
[x] liveness tests pass
[x] owner-only Promise resolution is preserved
[x] fatal Run cancels sleep workers without waiting for duration
[x] failed Run leaves no stale M2 completion
[x] unhandled async continuation failure returns non-zero
[x] handled rejection does not fail the Run
[x] M1 module behavior remains green
[x] M0 console/runtime behavior remains green
[x] no timer/scheduler abstraction was introduced
[x] no new dependency was introduced
[x] gofmt check passes
[x] go test ./... passes
[x] go test -race ./... passes
[x] CGO_ENABLED=0 go build ./cmd/dou passes
[x] existing module smoke passes
[x] async PATH=/nonexistent smoke passes
```

M2 is implementation-complete on `feat/m2-async-lifecycle` and is ready for final branch review before PR/merge.
