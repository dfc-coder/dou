# Dou — M3 Software Design Document

**Status:** Reviewed and accepted  
**Milestone:** M3  
**Objective:** Fundamental local file I/O  
**Behavioral contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M3 adds the smallest complete native file-I/O surface to Dou:

```ts
const text = await dou.fs.readText("./input.txt")
await dou.fs.writeText("./output.txt", text)
```

The complete healthy path is:

```text
TypeScript
    ↓
dou.fs.readText / dou.fs.writeText
    ↓
validate JavaScript-to-host string boundary
    ↓
Goja Promise created on the owner
    ↓
Ref
    ↓
blocking filesystem work in one Go goroutine
    ↓
run-scoped publication gate
    ↓
Post
    ↓
resolve / reject Promise on the Goja owner
    ↓
Unref
```

M3 is not a Node filesystem implementation and does not add a general I/O framework.

The important new runtime problem is not how to read or write a whole file; Go already solves that. The new problem is allowing non-cancellable host I/O to outlive a failed Run without allowing a stale completion to touch Goja or later runtime liveness.

---

## 2. Architectural boundary after M3

M3 reinforces the Thesis boundary:

```text
TypeScript source
      ↓
Dou frontend / module model
      ↓
validated internal execution representation
      ↓
Dou runtime
      ↓
Goja
```

Responsibilities are intentionally split:

```text
Frontend / compilation
  static program structure
  module resolution and validation
  supported-program-form checks
  lowering to the internal execution representation

Goja
  ECMAScript execution semantics
  objects, functions, closures, operators
  Promises and Promise jobs
  async continuations
  JavaScript exceptions and built-ins

Dou runtime
  Run lifecycle
  single-owner rule
  Post / Ref / Unref
  native host capabilities
  host concurrency
  host errors crossing into JavaScript
  filesystem semantics
```

Canonical inference for Dou:

> Compile what can be known. Let Goja execute ECMAScript. Let Dou own the host.

Dou therefore does not become a JavaScript engine around Goja, and the runtime does not become a compiler.

---

## 3. Existing runtime before M3

M2 already has one Goja owner and one event loop.

`Runtime` owns:

```text
*goja.Runtime
*eventLoop
stdout io.Writer
preserved RangeError constructor
active *runState
```

The event loop owns:

```text
pending owner tasks
wake notification
Ref / Unref count
unhandled Promise rejections
```

M2 `runState` was originally sleep-specific in practice:

```go
type runState struct {
    done    chan struct{}
    workers sync.WaitGroup
}
```

M3 makes it a true Run lifecycle concept because both timer and filesystem workers need the same failed-run publication boundary.

---

## 4. Derived technical decisions

```text
Public API                 dou.fs.readText / dou.fs.writeText
Filesystem implementation os.ReadFile / os.WriteFile
Read UTF-8 validation      unicode/utf8.Valid
JS string validation       goja.String + explicit UTF-16 well-formedness check
Concurrency                one goroutine per accepted operation
Promise creation           Goja owner only
Promise settlement         Goja owner only
Liveness                   existing Ref / Unref
Completion delivery        existing Post
Run identity               current runState pointer
Failed-run barrier         mutex-protected runState close/post gate
Fatal failure              closes run state before loop reset
Fatal failure wait         no Wait for non-cancellable file work
Healthy completion         waits for accepted workers to return
Path handling              pass path directly to os package
Relative path base         process working directory
Write creation mode        0o666, subject to process umask
Filesystem failures        standard JavaScript Error rejection
Invalid type               synchronous TypeError
Ill-formed JS Unicode      synchronous RangeError
Worker pool                none
Per-path lock              none
Filesystem interface       none
New dependency             none
```

No alternative architecture remains open in M3.

---

## 5. File-level design

Production changes remain inside the existing runtime package:

```text
internal/runtime/runtime.go   modify
internal/runtime/loop.go      unchanged behavior
internal/runtime/dou.go       new
internal/runtime/sleep.go     modify
internal/runtime/fs.go        new
```

Tests extend:

```text
internal/runtime/m3_test.go
internal/runtime/fs_type_test.go
internal/runtime/fs_linux_test.go
cmd/dou/m3_test.go
.github/workflows/ci.yml
```

`internal/module` remains unchanged.

There is no:

```text
internal/fs
internal/io
internal/async
internal/worker
internal/hostapi
FileSystem interface
IOManager
WorkerPool
OperationRegistry
```

Two whole-file operations do not justify another architectural layer.

---

## 6. Native `dou` installation

`installDou` is now a runtime namespace concern rather than a sleep concern.

`internal/runtime/dou.go` installs:

```text
dou
├── sleep
└── fs
    ├── readText
    └── writeText
```

Conceptually:

```go
func (r *Runtime) installDou() error {
    fs := r.vm.NewObject()
    fs.Set("readText", r.readText)
    fs.Set("writeText", r.writeText)

    dou := r.vm.NewObject()
    dou.Set("sleep", r.sleep)
    dou.Set("fs", fs)
    return r.vm.Set("dou", dou)
}
```

Every installation failure is an ordinary Go `error` returned by `New`.

`dou.fs` is not a module and does not participate in M1 resolution.

---

## 7. JavaScript-to-host string boundary

### Why the boundary is explicit

ECMAScript strings are sequences of UTF-16 code units and may contain unpaired surrogates. Go strings represent bytes and Goja's ordinary exported Go string conversion may replace invalid UTF-16 sequences.

M3 must not silently modify a path or file payload while crossing the host boundary.

Therefore both path and write-content values are validated before conversion.

### Primitive type rule

The accepted value must implement `goja.String` directly.

```text
primitive ECMAScript string → continue
boxed String object         → TypeError
number / boolean / null     → TypeError
undefined / missing         → TypeError
other value                 → TypeError
```

This avoids accidental coercion and naturally rejects `new String(...)`.

### UTF-16 well-formedness

The runtime walks `goja.String.CharAt` code units:

```text
ordinary code unit      → valid
high surrogate + low    → valid pair
high without low        → RangeError
isolated low surrogate  → RangeError
```

Only after this check does `String()` produce the host Go string.

The helper is package-local and exists because read paths, write paths, and write contents share the same real boundary.

Conceptually:

```go
func (r *Runtime) primitiveUTF8String(value goja.Value, api, subject string) string {
    text, ok := value.(goja.String)
    if !ok {
        panic(r.vm.NewTypeError(...))
    }
    if !wellFormedUTF16(text) {
        r.throwRangeError(...)
    }
    return text.String()
}
```

All validation happens before:

```text
NewPromise
Ref
WaitGroup.Add
goroutine start
filesystem call
Post
```

A caller error therefore creates no asynchronous lifetime or side effect.

---

## 8. Preserved JavaScript error constructors

M2 already proved that host APIs must not depend on mutable global bindings when reporting errors.

M3 preserves the native `Error` constructor in `Runtime.New`, alongside the already-preserved `RangeError` constructor.

```text
Runtime.New
  vm.Get("Error")
  AssertFunction
  preserve on Runtime

  vm.Get("RangeError")
  AssertFunction
  preserve on Runtime
```

A missing intrinsic callable is a broken internal invariant and panics.

Filesystem failures use the preserved `Error` constructor only on the Goja owner.

Conceptually:

```go
func (r *Runtime) newError(message string) goja.Value {
    constructor := preserved Error
    value, err := constructor(undefined, vm.ToValue(message))
    if err != nil {
        panic(err)
    }
    return value
}
```

`globalThis.Error = ...` after runtime creation therefore cannot corrupt later filesystem error delivery.

M3 does not define Node error codes or a custom error hierarchy.

---

## 9. `readText`

Owner-side order is strict:

```text
validate primitive, well-formed path
    ↓
require active Run invariant
    ↓
NewPromise
    ↓
Ref
    ↓
workers.Add(1)
    ↓
start one goroutine
    ↓
return Promise
```

The worker executes:

```go
data, err := os.ReadFile(path)
if err == nil && !utf8.Valid(data) {
    err = errors.New("file is not valid UTF-8")
}
```

The worker performs no Goja operation.

When the Run is still active, it publishes one completion through `runState.post`.

Owner completion:

```text
success → resolve Go string as JavaScript string
failure → reject preserved standard Error
always  → Unref
```

If the Run has already closed, publication is refused and no owner completion or Unref occurs because failed-run reset already discarded that Run's liveness count.

---

## 10. `writeText`

Both arguments are validated before lifecycle acquisition:

```text
path → primitive, well-formed string
text → primitive, well-formed string
```

The worker uses exactly:

```go
os.WriteFile(path, []byte(text), 0o666)
```

This supplies the M3 contract directly:

```text
missing target   → create
existing target  → truncate and write
missing parent   → error
permission error → error
empty content    → zero-byte file
```

M3 does not add `Stat`, automatic directory creation, temporary-file replacement, explicit file handles, or a transaction layer.

Owner completion is identical in shape to read:

```text
success → resolve(undefined)
failure → reject(Error)
always  → Unref
```

---

## 11. Path handling

The accepted path is passed directly to `os.ReadFile` or `os.WriteFile`.

```text
./data.txt
    ↓
operating-system process working directory
```

Absolute paths remain absolute naturally.

Dou does not call `filepath.Abs` merely to restate operating-system behavior.

The distinction remains:

```text
import "./x.ts"          module-relative through M1

dou.fs.readText("./x")  process-CWD-relative through host filesystem
```

Nothing in `internal/module` changes.

---

## 12. Run-scoped publication gate

### The race

A filesystem syscall may finish after its JavaScript Run has already failed.

A plain check followed by `Post` is unsafe:

```text
worker checks Run active
        ↓
Run closes
        ↓
worker Posts stale completion
```

M3 therefore makes publication and close mutually exclusive operations.

### State

`runState` now lives with `Runtime.Run` in `runtime.go` because it is no longer a sleep-local concept.

```go
type runState struct {
    mu      sync.Mutex
    closed  bool
    done    chan struct{}
    workers sync.WaitGroup
}
```

`done` remains for the M2 timer worker because that operation is promptly cancellable.

### Publication

```go
func (s *runState) post(r *Runtime, fn task) bool {
    s.mu.Lock()
    defer s.mu.Unlock()

    if s.closed {
        return false
    }
    r.loop.post(fn)
    return true
}
```

### Close

```go
func (s *runState) close() {
    s.mu.Lock()
    defer s.mu.Unlock()

    if s.closed {
        panic("runtime: run state closed twice")
    }
    s.closed = true
    close(s.done)
}
```

Invariant:

```text
post wins lock
  → task is queued before close
  → failed-run reset may clear it

close wins lock
  → worker sees closed
  → task can never be queued
```

The mutex protects only this concrete close-vs-publication invariant. It is not a scheduler and is never held during filesystem I/O.

---

## 13. Fatal Run teardown

M2 could wait for timer workers because `done` stops their timer wait promptly.

M3 cannot promise the same for arbitrary path-based operating-system calls.

Fatal teardown therefore becomes:

```text
fatal error
    ↓
state.close()
    ↓
no future completion publication for this Run
    ↓
eventLoop.resetAfterFailure()
    refs := 0
    pending := nil
    unhandled := nil
    ↓
r.run = nil
    ↓
return original fatal error
```

There is no `workers.Wait()` on the fatal path.

A file goroutine may continue until its host call returns. When it does, `state.post` returns false and the result is discarded without touching Goja.

Canonical distinction:

```text
cancel operating-system syscall  → not promised
cancel ownership by dead Run     → guaranteed
```

### Host-side side effects

Runtime isolation is not filesystem rollback.

If an accepted `os.WriteFile` has already entered the operating system before the Run fails, that write may still alter the host file after the Run returns.

M3 guarantees only:

```text
late write completion cannot settle a dead Promise
late completion cannot execute JavaScript
late completion cannot Unref a later Run
late completion cannot alter later runtime state
```

M3 does not add transactions, temporary-file rollback, or cancellation semantics to hide this operating-system reality.

---

## 14. Healthy Run teardown

Every accepted positive host operation acquires `Ref` before its worker starts.

Therefore a healthy event loop cannot report idle while a file operation is still outstanding.

```text
active accepted worker
    → refs > 0
    → event loop remains alive
```

After owner completion executes and `Unref`s, the event loop may become idle.

On successful Run completion:

```text
event loop success
    ↓
workers.Wait()
    ↓
state.close()
    ↓
r.run = nil
    ↓
return nil
```

The WaitGroup is not a scheduler. It only ensures healthy-run worker quiescence before successful teardown returns.

No worker can `Add` after event-loop success because accepted host work can only start from owner-side JavaScript execution and must acquire a Ref first.

---

## 15. M2 sleep integration

The failed-run publication rule belongs to `Run`, not to filesystem specifically.

Positive `dou.sleep` therefore changes its timer completion from direct:

```go
r.Post(completion)
```

to:

```go
state.post(r, completion)
```

Its existing wait remains:

```text
timer.C
or
state.done
```

Public M2 semantics do not change:

```text
positive integer → async timer + Ref
zero/negative    → already-fulfilled Promise; no host lifetime
```

All M2 regression tests remain mandatory.

---

## 16. Liveness accounting

For a healthy file operation:

```text
validate
  ↓
Ref exactly once
  ↓
worker
  ↓
state.post exactly once
  ↓
owner completion
  ↓
Unref exactly once
```

For a Run that dies first:

```text
Ref was acquired
  ↓
state.close
  ↓
loop failure reset discards that dead Run's refs
  ↓
late worker cannot Post
  ↓
late worker does not Unref
```

Calling `Unref` from a rejected late publication would corrupt another Run or trigger the existing unbalanced-Unref invariant. M3 deliberately does neither.

---

## 17. Concurrent operations

Each accepted operation starts one goroutine.

No worker pool exists.

No path lock exists.

```ts
await Promise.all([
  dou.fs.readText("./a.txt"),
  dou.fs.readText("./b.txt"),
])
```

may execute the host reads concurrently.

Two writes to the same path started independently have no relative-order guarantee.

Explicit caller ordering remains:

```ts
await dou.fs.writeText("./same.txt", "A")
await dou.fs.writeText("./same.txt", "B")
```

Concurrency policy stays visible in TypeScript rather than being hidden inside the runtime.

---

## 18. Error boundaries

M3 preserves the canonical law:

```text
expected Go failure       → error
host failure inside JS    → JavaScript exception / Promise rejection
broken internal invariant → panic
```

Concrete classification:

```text
wrong/missing/boxed path or text       → synchronous TypeError
ill-formed ECMAScript path or text      → synchronous RangeError
os.ReadFile failure                     → rejected Promise(Error)
invalid UTF-8 file bytes                → rejected Promise(Error)
os.WriteFile failure                    → rejected Promise(Error)
unhandled filesystem Promise rejection  → Run error via existing loop
valid fs call without active Run        → panic
runState close twice                    → panic
Unref without Ref                       → panic
preserved intrinsic constructor broken  → panic
```

No global `recover` is added.

---

## 19. Why no `FileSystem` interface

A technically possible design could add:

```go
type FileSystem interface {
    ReadFile(string) ([]byte, error)
    WriteFile(string, []byte, fs.FileMode) error
}
```

M3 rejects it.

There is one current backend: the host filesystem through Go's standard library.

An interface would exist primarily for hypothetical substitution or to make a blocking test easier. Test convenience alone does not justify extra production architecture.

If a second real filesystem implementation appears later, that need can justify an interface then.

---

## 20. Deterministic Linux-only FIFO lifecycle test

The most difficult failed-run case needs deterministic real blocking I/O:

```text
file worker is blocked in host I/O
Run fails
Run returns without waiting
worker is released later
late completion is refused
another Run remains clean
```

On Linux CI, `internal/runtime/fs_linux_test.go` uses a test-only FIFO.

The FIFO is an operating-system named pipe used only to control when `os.ReadFile` can finish. It is not part of Dou's runtime architecture.

The `_linux_test.go` suffix ensures platform-specific test code is excluded elsewhere.

Portable tests still cover ordinary reads, writes, UTF-8, arguments, host errors, Promise composition, paths, modules, and CLI behavior.

No production abstraction is added solely to manufacture a slow filesystem in tests.

---

## 21. Test plan and implemented coverage

Runtime coverage includes:

```text
dou.fs namespace and M2 sleep coexistence
read valid UTF-8 string
read empty file
preserve content exactly
write create + Promise<void>
write truncate
write empty
missing read rejects Error
invalid file UTF-8 rejects
missing write parent rejects
Promise.all reads
Promise.all writes
sequential write ordering
mutable global Error does not corrupt rejection
absolute path read
Unicode round trip
ignored accepted write completes before healthy Run returns
```

Type-boundary coverage includes:

```text
read non-string / boxed / missing path      → TypeError
write non-string / boxed path               → TypeError
write non-string / boxed / missing content  → TypeError
unpaired UTF-16 surrogate in path/text      → RangeError
invalid calls outside an active Run         → no Ref, no run required
mutable global RangeError                   → preserved native RangeError still used
```

Linux lifecycle coverage includes:

```text
ignored blocked read keeps healthy Run alive
fatal Run does not wait for blocked read
old read released while later Run is active
old completion cannot produce output or later liveness
```

CLI coverage includes:

```text
real read + write from TypeScript
imported module filesystem use
process-CWD relative behavior
unhandled filesystem failure → non-zero process status
invalid API argument → JS error, no raw panic
M1 graph failure → no filesystem side effect
Promise.all integration
```

Existing M0-M2 tests remain part of every full test run.

---

## 22. CI

CI keeps:

```text
Go format
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
M1 self-contained module smoke
M2 self-contained async smoke
```

M3 adds a self-contained file-I/O smoke:

```text
input.txt
main.ts
  read ./input.txt
  write ./output.txt
  print text
```

The built binary runs from the smoke directory with:

```bash
PATH=/nonexistent "$GITHUB_WORKSPACE/dou" run main.ts
```

CI verifies stdout and byte equality of input/output.

This proves runtime execution does not require Node, npm, `tsc`, or an external esbuild executable.

---

## 23. Dependencies

M3 uses only Go standard-library packages plus existing Goja:

```text
fmt
os
sync
unicode/utf8
Goja
```

Linux-only test code additionally uses the Go standard-library `syscall` package for FIFO creation.

`go.mod` does not change.

---

## 24. How would the creators of Go do it?

This is an application of Dou's Design Law, not a claim that the Go creators reviewed Dou.

### Documented Go principles and mechanisms

- direct standard-library functions solve whole-file I/O;
- goroutines are a direct concurrency primitive;
- synchronization should protect a concrete shared invariant;
- expected failures are ordinary errors;
- APIs should remain small and composable;
- names should use surrounding context rather than repeat it;
- abstractions should pay for themselves through a current need.

References:

- https://go.dev/doc/effective_go
- https://go.dev/doc/faq
- https://go.dev/talks/2015/simplicity-is-complicated.slide
- https://pkg.go.dev/os#ReadFile
- https://pkg.go.dev/os#WriteFile
- https://pkg.go.dev/unicode/utf8#Valid

### Technically possible solution

A general runtime could add:

```text
I/O scheduler
worker pool
FileSystem interface
OS filesystem adapter
operation registry
cancellation manager
per-path locks
stream abstraction
encoding abstraction
Node error mapper
native module loader
transaction wrapper
```

It could also return Promises while still running synchronous file I/O on the Goja owner.

### Go-aligned solution

The current requirement needs only:

```text
os.ReadFile
os.WriteFile
one goroutine per accepted operation
one mutex around Run close-vs-post publication
existing Post
existing Ref / Unref
```

The string boundary adds only the validation required to prevent silent corruption when converting ECMAScript UTF-16 to host UTF-8.

### Dou decision

Dou uses the standard library directly, keeps host work outside Goja, extends `runState` only for the concrete failed-run race, and keeps ECMAScript execution semantics in Goja.

It does not copy Node/Bento filesystem product decisions and does not create a filesystem framework.

### Complexity we avoid

```text
FileSystemManager
IOManager
WorkerPool
OperationRegistry
FilesystemProvider
backend interface with one backend
Node compatibility wrappers
sync/callback/promise triplication
per-path scheduling
custom error hierarchy
host rollback abstraction
```

### Deviations

None.

The close/post mutex exists because M3 demonstrates a correctness race. The explicit UTF-16 validation exists because the public contract says UTF-8 text and silent replacement would violate that contract.

---

## 25. Traceability

```text
BDD behavior                             implementation
──────────────────────────────────────  ─────────────────────────────────────
dou.fs namespace                        internal/runtime/dou.go
readText                                os.ReadFile in fs.go
writeText                               os.WriteFile in fs.go
UTF-8 file validation                   utf8.Valid
primitive string arguments              goja.String boundary
ill-formed JS Unicode rejection         wellFormedUTF16 + preserved RangeError
CWD-relative paths                      path passed directly to os package
absolute paths                          path passed directly to os package
Promise-returning API                   Goja NewPromise on owner
host work outside Goja                  one goroutine per operation
accepted-operation liveness             Ref before goroutine
owner-only settlement                   runState.post → event loop task
host failure rejection                  preserved native Error constructor
multiple operations                     independent goroutines
no same-path ordering                    no pathname lock / queue
fatal error wins                         state.close before failure reset
no stale runtime completion              mutex-protected state.post/state.close
no fatal wait for file syscall           no workers.Wait on fatal path
healthy worker quiescence                workers.Wait on successful path
M2 lifecycle consistency                 sleep uses state.post
M1 before side effects                   module.Build unchanged
self-contained runtime                   stdlib + existing dependencies
```

---

## 26. Definition of Done

```text
[x] dou.fs exists with only the M3 filesystem surface
[x] dou.fs.readText reads valid UTF-8 text asynchronously
[x] dou.fs.writeText creates/truncates and writes UTF-8 text asynchronously
[x] both APIs validate primitive strings synchronously
[x] boxed strings are rejected
[x] ill-formed ECMAScript Unicode is rejected before host conversion
[x] invalid calls start no worker and acquire no Ref
[x] relative file paths use process CWD
[x] absolute paths are covered
[x] module paths remain independent
[x] read failures reject with standard JavaScript Error
[x] invalid file UTF-8 rejects with standard JavaScript Error
[x] write failures reject with standard JavaScript Error
[x] mutable globalThis.Error cannot corrupt host error delivery
[x] mutable globalThis.RangeError cannot corrupt Unicode-boundary errors
[x] filesystem workers never access Goja
[x] Promise settlement happens only on owner
[x] accepted healthy operations keep Run alive
[x] independent operations may overlap
[x] no per-path serialization is introduced
[x] fatal Run closes publication before reset
[x] fatal Run does not wait for non-cancellable file work
[x] late file completion cannot Post after Run close
[x] late file completion cannot Unref a later Run
[x] host-side rollback is not falsely promised
[x] reusing Runtime after failed I/O is clean
[x] dou.sleep still satisfies M2 behavior
[x] M1 graph failure still prevents side effects
[x] no new production package is introduced
[x] no FileSystem interface is introduced
[x] no worker pool or I/O manager is introduced
[x] no Node filesystem compatibility is introduced
[x] go.mod is unchanged
[x] gofmt passes
[x] go test ./... passes
[x] go test -race ./... passes
[x] CGO_ENABLED=0 build passes
[x] M1 smoke passes
[x] M2 smoke passes
[x] M3 self-contained file-I/O smoke passes
[x] final implementation is reviewed against "How would the creators of Go do it?"
```
