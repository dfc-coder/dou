# Dou — M0 Software Design Document

**Status:** Implemented, pending merge review  
**Milestone:** M0  
**Architecture:** TypeScript-first → esbuild Go API → Dou owner loop → Goja  
**Principle:** One runtime. One way.

## 1. Purpose

This document defines the technical design for M0.

The foundational runtime rule is:

> Every `goja.Runtime` instance has one execution owner. Go may perform concurrent work in other goroutines, but every interaction with Goja must return to that owner through the runtime boundary.

M0 establishes the smallest correct runtime core for future asynchronous host APIs without exposing timers, filesystem, HTTP, or networking yet.

---

## 2. End-to-end flow

```text
main.ts
   │
   ▼
cmd/dou
   │
   ▼
internal/frontend.Transform
   │
   ▼
esbuild Transform Go API
   │
   ▼
JavaScript []byte in memory
   │
   ▼
internal/runtime.Runtime
   │
   ▼
owner loop
   │
   ▼
goja.Runtime
   │
   ▼
console.log
   │
   ▼
stdout
```

The future concurrency boundary is already explicit:

```text
Go worker goroutine
       │
       │ blocking/concurrent work
       ▼
     result
       │
       │ Post(task)
       ▼
Dou owner loop
       │
       ▼
goja.Runtime
```

---

## 3. Architectural decisions

```text
Implementation          Go
Source                  TypeScript
Frontend M0             esbuild Transform Go API
Engine                  Goja only
Goja instances/program  one
Goja owner              one execution context
Cross-goroutine bridge  Post queue
Liveness                refs + pending tasks
Promise job semantics   Goja
Public async APIs       none in M0
CLI framework           none
Engine abstraction      none
Frontend abstraction    none
```

---

## 4. Why the owner loop belongs in M0

The absolute minimum implementation could have been:

```text
RunScript
   ↓
exit
```

That is enough for a synchronous `console.log`, but it leaves the most important future async constraint unresolved: `goja.Runtime` is not goroutine-safe.

If Dou first built a runtime with no ownership model and added host I/O later, the first native Promise API would force a rewrite of the runtime core.

The owner loop is therefore not speculative infrastructure. It directly satisfies a concrete constraint of the chosen engine and establishes one execution path from the beginning.

M0 still exposes no public async API.

---

## 5. Reference mechanisms, not copied architecture

Bento and `goja_nodejs` are useful technical references for mechanisms such as:

```text
single-owner JS execution
background Go work
posting completion back to the owner
liveness accounting
```

Dou does not inherit:

```text
engine registry
QuickJS adapter
Node compatibility
timer APIs
module system
CommonJS
network bridge
Bento's event loop implementation
```

Canonical rule:

> **Study mechanisms, not decisions.**

---

## 6. Goja Promise semantics

QuickJS-based runtimes may need explicit pending-job draining. Dou must not invent an equivalent mechanism merely because another runtime has one.

Goja owns its Promise job semantics internally. `Promise`, resolve/reject functions, and other Goja values must still respect the single-owner rule.

Therefore Dou's model is:

```text
owner task
  ↓
Goja resolve/reject/call
  ↓
Goja Promise job semantics
```

Dou does not implement:

```text
custom Promise class
second microtask queue
DrainMicrotasks abstraction
```

Correctness is verified with a real Promise integration test.

---

## 7. Repository structure

```text
dou/
├── cmd/
│   └── dou/
│       ├── main.go
│       └── main_test.go
│
├── internal/
│   ├── frontend/
│   │   ├── transform.go
│   │   └── transform_test.go
│   │
│   └── runtime/
│       ├── runtime.go
│       ├── loop.go
│       ├── runtime_test.go
│       └── loop_test.go
│
├── docs/
│   ├── DESIGN-LAW.md
│   ├── THESIS.md
│   └── milestones/
│       └── M0/
│           ├── BDD.md
│           └── SDD.md
│
├── go.mod
├── go.sum
└── README.md
```

M0 deliberately does not create:

```text
internal/engine
internal/scheduler
internal/modules
internal/http
internal/fs
internal/net
internal/packages
internal/config
```

The owner loop belongs to `internal/runtime` because it is part of runtime ownership, not a general scheduler.

---

## 8. External dependencies

M0 requires only two direct implementation dependencies:

```text
github.com/dop251/goja
github.com/evanw/esbuild/pkg/api
```

`goja_nodejs` is not a dependency. It is only a technical reference.

---

## 9. CLI

`main()` adapts process state to a testable function:

```go
func main() {
    os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
```

The orchestration function is:

```go
func run(args []string, stdout, stderr io.Writer) int
```

Its responsibility is linear:

```text
args
 ↓
validate
 ↓
read .ts
 ↓
frontend.Transform
 ↓
runtime.New
 ↓
runtime.Run
 ↓
exit status
```

The CLI does not know Goja directly.

Minimal usage:

```text
usage: dou run <file.ts>
```

Expected failures use early returns and are printed by the CLI to stderr.

---

## 10. Frontend

Contract:

```go
func Transform(filename string, source []byte) ([]byte, error)
```

M0 uses only esbuild's transform API:

```go
api.Transform(string(source), api.TransformOptions{
    Loader:     api.LoaderTS,
    Sourcefile: filename,
    Target:     api.ES2015,
    Platform:   api.PlatformNeutral,
    LogLevel:   api.LogLevelSilent,
})
```

Rules:

- `api.Transform` only;
- never `api.Build`;
- no bundling;
- no generated JavaScript file on disk;
- `internal/frontend` is the only package that imports esbuild.

`Target` is an implementation compatibility decision and should continue to be justified by Goja compatibility rather than Node/browser compatibility.

---

## 11. Runtime

Core structure:

```go
type Runtime struct {
    vm     *goja.Runtime
    loop   *eventLoop
    stdout io.Writer
}
```

There is no:

```text
Engine
EngineFactory
EngineManager
GojaAdapter
RuntimeProvider
```

`Runtime` depends directly on Goja.

---

## 12. Runtime creation

The constructor returns expected initialization failures as `error`:

```go
func New(stdout io.Writer) (*Runtime, error) {
    vm := goja.New()

    r := &Runtime{
        vm:     vm,
        stdout: stdout,
    }

    r.loop = newEventLoop(vm)

    if err := r.installConsole(); err != nil {
        return nil, err
    }

    return r, nil
}
```

No `Start`, `Boot`, `Prepare`, `Configure`, builder, or factory phase exists in M0.

---

## 13. Goja ownership

The owner is not an OS thread abstraction.

It is the single execution sequence authorized to touch one `goja.Runtime` instance.

During `Runtime.Run`, the goroutine executing the loop is the logical owner.

These values and operations belong to the owner:

```text
goja.Runtime
goja.Value
goja.Object
goja.Promise
Promise resolve/reject
JavaScript function calls
vm.Set / vm.Get
```

Worker goroutines may manipulate only Go data independent of the VM.

---

## 14. Event loop structure

The loop is deliberately small:

```go
type eventLoop struct {
    vm *goja.Runtime

    mu      sync.Mutex
    pending []task
    wake    chan struct{}

    refs int
}

type task func(*goja.Runtime) error
```

`mu` protects only `pending`.

It does **not** protect Goja. Dou does not make Goja "thread-safe" by putting a mutex around VM calls. Only the owner uses the VM.

`refs` is owner-only and therefore does not require a mutex or atomic operation.

---

## 15. `Post`

`Post` is the only cross-goroutine bridge into the runtime owner.

Conceptually:

```go
func (l *eventLoop) post(fn task) {
    l.mu.Lock()
    l.pending = append(l.pending, fn)
    l.mu.Unlock()

    select {
    case l.wake <- struct{}{}:
    default:
    }
}
```

Properties:

- safe to call from another goroutine;
- only enqueues work;
- never executes the callback on the producer goroutine;
- preserves sequential order from the same producer;
- does not promise deterministic global order between simultaneous producers.

---

## 16. Wake channel

The loop uses:

```go
wake chan struct{}
```

with capacity `1`.

The channel is only a wake signal. The actual work is stored in `pending`.

A buffered signal avoids blocking producers and safely coalesces repeated wakeups.

A stale wake can cause at most one extra loop iteration; it cannot lose queued work.

---

## 17. Pending queue

The owner snapshots pending tasks under the mutex and executes them after releasing it.

Conceptually:

```go
func (l *eventLoop) takePending() []task
```

Rules:

1. lock;
2. take/swap the slice;
3. unlock;
4. execute callbacks serially.

The mutex is never held while entering Goja.

---

## 18. Liveness: `Ref` and `Unref`

The runtime must distinguish:

```text
there is no callback ready now
```

from:

```text
there will never be future work
```

`Ref`/`Unref` provide that distinction.

```go
func (l *eventLoop) ref()
func (l *eventLoop) unref()
```

Semantic separation:

```text
Post  → work is ready for the owner
Ref   → future work exists but is not ready yet
Unref → that future-work lifecycle has completed
```

`Ref` and `Unref` are owner-only by design.

An `Unref` with no matching `Ref` is a broken internal invariant and therefore a `panic`, not an expected runtime error.

---

## 19. Async host-work protocol

The required pattern for future host work is:

```go
loop.ref()

go func() {
    result, err := blockingWork()

    loop.post(func(vm *goja.Runtime) error {
        defer loop.unref()
        return deliver(vm, result, err)
    })
}()
```

Responsibilities:

```text
blocking work       → worker goroutine
Goja access         → owner only
completion delivery → Post
lifetime            → Ref/Unref
```

A worker must never capture and manipulate Goja values directly.

---

## 20. Completion before final `Unref`

This is invalid:

```text
worker
  Unref
  Post(completion)
```

because it creates a window where:

```text
refs == 0
pending == 0
→ loop exits
→ completion arrives too late
```

The valid order is:

```text
worker
  Post(
    deliver completion
    Unref
  )
```

The reference is released on the owner only after the completion has entered the runtime work queue.

---

## 21. `Post` does not imply `Ref`

`Post` represents work that is already ready.

It does not keep the runtime alive for future work that has not yet been queued.

A host operation that leaves the owner and continues asynchronously must acquire `Ref` before launching the worker.

Keeping these responsibilities separate makes the lifecycle easier to reason about.

---

## 22. Loop execution

Conceptually:

```go
func (l *eventLoop) run(entry task) error {
    if err := entry(l.vm); err != nil {
        return err
    }

    for {
        for _, fn := range l.takePending() {
            if err := fn(l.vm); err != nil {
                return err
            }
        }

        if l.refs == 0 && !l.hasPending() {
            return nil
        }

        if l.hasPending() {
            continue
        }

        <-l.wake
    }
}
```

The loop rechecks pending work before sleeping.

A legitimate producer of future work must already be protected by `Ref`, so an idle runtime may exit safely when `refs == 0` and no tasks are pending.

The first task error is returned immediately. M0 has no reason to aggregate task errors.

---

## 23. `Runtime.Run`

The entry program executes through the same owner path used for future completions:

```go
func (r *Runtime) Run(filename string, source []byte) error {
    return r.loop.run(func(vm *goja.Runtime) error {
        _, err := vm.RunScript(filename, string(source))
        return err
    })
}
```

There are not separate synchronous and asynchronous VM ownership paths.

Both belong to one owner.

---

## 24. Source identity

Dou executes with:

```go
vm.RunScript(filename, source)
```

so runtime diagnostics retain the original source filename.

Generated JavaScript remains in memory and is never written as `main.js`.

---

## 25. Promises

Goja owns Promises and their internal job processing.

For future host APIs:

```text
owner creates Promise
      ↓
owner Ref
      ↓
worker computes pure Go result
      ↓
worker Post
      ↓
owner resolves/rejects Promise
      ↓
owner Unref
```

`resolve` and `reject` are never called directly from worker goroutines.

A real integration test proves that a Promise continuation executes after owner-side settlement.

---

## 26. `console.log`

`console.log` writes to the `io.Writer` injected into the runtime.

M0 converts primitive arguments to strings and joins them with spaces.

It deliberately does not reproduce Node `util.inspect`, browser DevTools formatting, or complex placeholders.

A writer failure must not be ignored.

Because the failure occurs inside JavaScript execution, it crosses the host boundary as a JavaScript exception using Goja's exception mechanism.

This allows:

```text
uncaught console write failure
    ↓
Runtime.Run returns an error
    ↓
CLI writes stderr and exits non-zero
```

and also:

```text
JavaScript try/catch
    ↓
host write failure is caught
    ↓
program decides how to continue
```

The `panic(vm.NewGoError(...))` pattern used to throw through Goja is part of Goja's JavaScript exception boundary; it is not a normal Dou panic escaping to the process.

---

## 27. Error policy

Dou uses three failure boundaries:

```text
expected Go failure       → error
host failure inside JS    → JavaScript exception
broken internal invariant → panic
```

Examples:

```text
missing source file       → error
invalid TypeScript        → error
host installation failure→ error
uncaught JS exception     → error returned by Goja
stdout failure inside JS  → JavaScript exception
Unref without Ref         → panic
```

There is no global `recover` to hide internal bugs.

---

## 28. stderr ownership

Frontend and runtime return errors. They do not print diagnostics directly to stderr.

The CLI owns error presentation:

```text
parse args
  error → stderr + status 1
read file
  error → stderr + status 1
transform
  error → stderr + status 1
runtime.New
  error → stderr + status 1
runtime.Run
  error → stderr + status 1
success → status 0
```

For `os.ReadFile`, the CLI prints the returned error directly instead of redundantly prefixing a filename already present in `*os.PathError`.

---

## 29. Testing

M0 tests at least:

```text
frontend
  TypeScript lowering
  syntax errors
  semantic mismatch does not imply type checking

runtime
  JavaScript execution
  console.log primitives
  stdout failure as catchable JavaScript exception
  uncaught exception propagation
  real Promise settlement through Post

event loop
  entry uses the same Goja VM
  Post from another goroutine
  same-producer ordering
  Ref keeps runtime alive
  idle exit
  completion before final Unref
  task error propagation

CLI
  hello world
  no generated main.js
  unknown command / bad args
  missing file
  non-.ts entry
  frontend error
  runtime exception
```

Repository verification:

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

The CI smoke test executes the built binary with `PATH=/nonexistent` to prove that Node, npm, tsc, or an esbuild executable are not runtime requirements.

---

## 30. How would the creators of Go do it?

### Technically possible solution

M0 could use an abstract `Engine`, a separate scheduler, factories, frontend/runtime interfaces, a generic event-loop framework, a custom error hierarchy, and host adapters for every capability.

It could also ignore I/O failures or catch every panic globally and repackage it as a runtime error.

All of those approaches are technically possible.

### Go-aligned solution

Use the concrete primitives required by the current problem:

```text
esbuild Transform for lowering
Goja directly for execution
one concrete Runtime
small owner loop
sync.Mutex only for pending work
chan struct{} for wakeup
io.Writer for output
error for expected failures
panic only for broken invariants
```

Concurrency is not solved by making Goja "thread-safe." It is solved through explicit ownership.

### Dou decision

M0 keeps one path:

```text
.ts
 ↓
frontend.Transform
 ↓
Runtime
 ↓
owner loop
 ↓
Goja
```

The lifecycle primitives remain orthogonal:

```text
Post  → ready work
Ref   → future work not ready yet
Unref → future work lifecycle completed
```

No frontend interface is created for a future TypeScript-Go migration. That decision is revisited only when a second real implementation exists or the replacement becomes concrete.

### What we are deliberately NOT building

```text
Engine abstraction
Frontend abstraction/registry
scheduler package
Node compatibility
CommonJS
module resolver
bundler
public async APIs
timers
filesystem
networking
HTTP
second microtask queue
global panic recovery
```

### Evidence

- **Documented Go principle:** expected failures are handled explicitly as values.
- **Documented Go principle:** goroutines, channels, mutexes, and interfaces are small primitives; they do not require a framework to be useful.
- **Documented Goja constraint:** one `goja.Runtime` must not be used concurrently by multiple goroutines.
- **Dou inference:** one explicit owner plus a small posting queue is sufficient; a general scheduler abstraction is unnecessary.
- **Dou inference:** `Runtime.New` should return expected initialization failures as `error`; `panic` is correct for impossible internal states such as unbalanced `Unref`.

### Deviations and justification

None.

---

## 31. Technical Definition of Done

```text
[ ] internal/frontend is the only package importing esbuild
[ ] only api.Transform is used
[ ] generated JavaScript remains in memory
[ ] Runtime depends directly on Goja
[ ] Runtime.New returns (*Runtime, error)
[ ] exactly one goja.Runtime exists per Runtime
[ ] exactly one logical owner exists
[ ] worker goroutines never manipulate Goja
[ ] Post only queues and wakes
[ ] mutex protects pending, not Goja
[ ] callbacks execute without holding the mutex
[ ] refs is owner-only
[ ] unbalanced Unref is an invariant panic
[ ] loop exits only with refs=0 and pending=0
[ ] Promise settlement occurs on the owner
[ ] no second microtask queue exists
[ ] console.log uses io.Writer
[ ] stdout errors are not ignored
[ ] host errors inside JS become JavaScript exceptions
[ ] CLI owns stderr
[ ] usage is `dou run <file.ts>`
[ ] Node/npm/tsc/esbuild executable are not runtime requirements
[ ] `go test ./...` passes
[ ] `go test -race ./...` passes
[ ] `CGO_ENABLED=0 go build ./cmd/dou` passes
[ ] no preventive engine/frontend/scheduler abstraction exists
[ ] design complies with `docs/DESIGN-LAW.md`
```

M0 is intentionally small, but its ownership and error boundaries are complete enough for later milestones to build on without replacing the runtime core.
