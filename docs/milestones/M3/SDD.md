# Dou — M3 Software Design Document

**Status:** Draft for review  
**Milestone:** M3  
**Objective:** Fundamental local file I/O  
**Behavioral contract:** [`BDD.md`](BDD.md)  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M3 adds the smallest complete native file-I/O surface to Dou:

```ts
const text = await dou.fs.readText("./input.txt")
await dou.fs.writeText("./output.txt", text)
```

The implementation must preserve the runtime model already established by M0–M2:

```text
TypeScript
    ↓
dou.fs.readText / dou.fs.writeText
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

The key new technical problem is not `os.ReadFile` or `os.WriteFile`. Go already provides those operations. The key problem is making non-cancellable host I/O obey Dou's run ownership rules when a Run fails while that I/O is still executing.

---

## 2. Existing runtime before M3

The M2 runtime has one Goja owner and one event loop.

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

M2 `runState` currently owns:

```go
type runState struct {
    done    chan struct{}
    workers sync.WaitGroup
}
```

M2 uses that state for cancellable timer workers. On fatal failure the current implementation closes `done` and waits for workers to exit before returning.

That is correct for `time.Timer`, because timer workers can select on `done` and stop promptly.

It is insufficient for M3 because ordinary path-based calls such as `os.ReadFile` and `os.WriteFile` do not expose a universal cancellation mechanism. Waiting for every file worker after fatal JavaScript failure could make an unrelated host operation delay the failed Run indefinitely.

M3 therefore changes only the run-scoped publication boundary. It does not create another event loop.

---

## 3. Derived technical decisions

The accepted M3 behavior derives this implementation:

```text
Public API                 dou.fs.readText / dou.fs.writeText
Filesystem implementation os.ReadFile / os.WriteFile
Read UTF-8 validation      unicode/utf8.Valid
Concurrency                one goroutine per accepted operation
Promise creation           Goja owner only
Promise settlement         Goja owner only
Liveness                   existing Ref / Unref
Completion delivery        existing Post
Run identity               existing runState pointer
Failed-run barrier         mutex-protected runState close/post gate
Fatal failure              closes run state before loop reset
Fatal failure wait         does not wait for non-cancellable host work
Healthy completion         waits for accepted workers to finish
Path handling              pass host path directly to os package
Relative path base         process working directory
Write creation mode        0o666, subject to process umask
Filesystem errors          standard JavaScript Error rejection
Invalid API arguments      synchronous TypeError
Worker pool                none
Per-path lock              none
Filesystem interface       none
New dependency             none
```

No alternative architecture remains open in this SDD.

---

## 4. File-level design

Production changes are limited to the existing runtime package:

```text
internal/runtime/runtime.go   modify
internal/runtime/loop.go      no behavioral redesign expected
internal/runtime/dou.go       new
internal/runtime/sleep.go     modify
internal/runtime/fs.go        new
```

Tests extend:

```text
internal/runtime/m3_test.go
internal/runtime/fs_type_test.go
internal/runtime/fs_linux_test.go   test-only deterministic blocked-I/O case
cmd/dou/m3_test.go
.github/workflows/ci.yml
```

`internal/module` remains unchanged.

There is no new architectural package such as:

```text
internal/fs
internal/io
internal/async
internal/worker
internal/hostapi
```

The runtime package already owns native host capabilities and their Goja boundary. Splitting two file operations into another package would add indirection without giving Dou a second implementation or independent lifecycle.

---

## 5. Native `dou` installation

M2 currently installs `dou` from the sleep implementation file because `sleep` was the only native Dou capability.

M3 gives the namespace a second domain, so installation becomes a runtime concern rather than a sleep concern.

`installDou` moves to `internal/runtime/dou.go`.

Conceptually:

```go
func (r *Runtime) installDou() error {
    fs := r.vm.NewObject()
    if err := fs.Set("readText", r.readText); err != nil {
        return fmt.Errorf("runtime: install dou.fs.readText: %w", err)
    }
    if err := fs.Set("writeText", r.writeText); err != nil {
        return fmt.Errorf("runtime: install dou.fs.writeText: %w", err)
    }

    dou := r.vm.NewObject()
    if err := dou.Set("sleep", r.sleep); err != nil {
        return fmt.Errorf("runtime: install dou.sleep: %w", err)
    }
    if err := dou.Set("fs", fs); err != nil {
        return fmt.Errorf("runtime: install dou.fs: %w", err)
    }
    if err := r.vm.Set("dou", dou); err != nil {
        return fmt.Errorf("runtime: install dou: %w", err)
    }
    return nil
}
```

The exact ordering of `sleep` and `fs` property assignment is not a public contract.

There is still one global host namespace:

```text
dou
├── sleep
└── fs
    ├── readText
    └── writeText
```

`dou.fs` is not a module and does not participate in M1 resolution.

---

## 6. Primitive string boundary

Both file APIs accept primitive JavaScript strings only.

The runtime must not accept boxed strings accidentally through Goja export conversion.

The validation rule is:

```text
value is *goja.Object
    → TypeError

value.Export() is string
    → accept

anything else
    → TypeError
```

A small package-local helper is justified because the same primitive-string contract is used by both path arguments and by `writeText` content.

Conceptually:

```go
func (r *Runtime) primitiveString(value goja.Value, message string) string {
    if _, object := value.(*goja.Object); object {
        panic(r.vm.NewTypeError(message))
    }

    text, ok := value.Export().(string)
    if !ok {
        panic(r.vm.NewTypeError(message))
    }
    return text
}
```

This helper performs no lifecycle work and touches no host filesystem.

All arguments are validated before:

```text
NewPromise
Ref
WaitGroup.Add
goroutine start
Post
```

Therefore a caller error cannot create background work or runtime liveness.

---

## 7. Standard JavaScript Error construction

Filesystem failures are Promise rejections with a standard JavaScript `Error`.

M2 exposed an important robustness lesson: a host API must not depend on a mutable global constructor at the moment an error is delivered.

M3 therefore preserves the native `Error` constructor when `Runtime` is created, in the same spirit as the existing preserved `RangeError` constructor.

`Runtime` gains one field:

```go
errorConstructor goja.Value
```

At initialization:

```text
vm.Get("Error")
    ↓
AssertFunction
    ↓
preserve on Runtime
```

If the intrinsic constructor is not callable during runtime construction, that is a broken internal invariant and Dou panics.

A filesystem completion constructs the error only on the owner.

Conceptually:

```go
func (r *Runtime) newError(message string) goja.Value {
    constructor, ok := goja.AssertFunction(r.errorConstructor)
    if !ok {
        panic("runtime: preserved Error constructor is not callable")
    }

    value, err := constructor(goja.Undefined(), r.vm.ToValue(message))
    if err != nil {
        panic(err)
    }
    return value
}
```

M3 does not use Node-style error translation and does not define a `DouFileError` class.

A useful message identifies the operation, path, and host cause, for example conceptually:

```text
dou.fs.readText "./missing.txt": open ./missing.txt: no such file or directory
```

Exact operating-system wording is not a cross-platform contract.

---

## 8. `readText` implementation

### Owner-side start

`readText` executes initially on the Goja owner.

Order is strict:

```text
validate primitive path
    ↓
require active Run invariant
    ↓
create Promise
    ↓
Ref
    ↓
workers.Add(1)
    ↓
start one goroutine
    ↓
return Promise
```

A valid file operation without an active `Run` is an internal misuse and therefore panics. Public TypeScript code cannot normally reach that state because native calls execute during `Runtime.Run`.

### Worker-side read

The goroutine performs only Go work:

```go
data, err := os.ReadFile(path)
```

If the read succeeds:

```go
utf8.Valid(data)
```

must also succeed.

If the bytes are invalid UTF-8, the worker records a normal Go error such as:

```text
file is not valid UTF-8
```

The worker does not:

```text
access goja.Runtime
create JS values
resolve Promise
reject Promise
Unref
```

### Completion

The worker builds a completion closure containing only its Go result and submits it through the run-scoped publication gate.

If the Run is still active, the completion is posted to the existing event loop.

On owner execution:

```text
success
    → convert Go string to Goja value
    → resolve Promise

failure
    → create standard JavaScript Error
    → reject Promise

always
    → Unref
```

`Unref` is owner-only.

---

## 9. `writeText` implementation

### Owner-side start

`writeText` validates both primitive strings before any async lifecycle acquisition:

```text
path
text
```

Only after both are valid does it create a Promise, `Ref`, add a worker, and start the goroutine.

### Worker-side write

The worker uses:

```go
os.WriteFile(path, []byte(text), 0o666)
```

`0o666` is the normal writable-file creation permission before the process umask is applied.

For an existing file, `os.WriteFile` truncates before writing.

M3 does not add a preliminary `Stat`, parent-directory creation, temporary-file strategy, or explicit `Open`/`Close` sequence merely to restate behavior already provided by `os.WriteFile`.

### Completion

The completion follows the same owner boundary as `readText`:

```text
success → resolve(undefined)
failure → reject(Error)
always  → Unref
```

The shared lifecycle mechanism is `runState` + `Post` + `Ref/Unref`, not a new generic `AsyncOperation` abstraction.

---

## 10. Why filesystem paths are passed directly to Go

M3 does not normalize relative paths against a module.

The worker passes the accepted path directly to `os.ReadFile` or `os.WriteFile`.

Therefore the operating system naturally applies process working-directory semantics:

```text
./data.txt
    ↓
current process working directory
```

Absolute paths naturally remain absolute.

Dou does not call `filepath.Abs` merely to re-implement this rule. Doing so would add work and could unnecessarily change observable error paths.

Module specifiers remain an independent M1 concept:

```text
import "./x.ts"        → module-relative

dou.fs.readText("./x") → CWD-relative
```

---

## 11. Run-scoped publication gate

### Problem

A file syscall may still be running after the JavaScript Run fails.

This sequence is unsafe:

```text
old worker completes
    ↓
Post old Promise completion
    ↓
new Run begins
    ↓
old task reaches owner
```

Checking `done` and then calling `Post` without synchronization is insufficient because Run teardown could occur between the check and the post.

M3 therefore makes **closing a Run and publishing a completion mutually exclusive operations**.

### `runState`

`runState` becomes:

```go
type runState struct {
    mu      sync.Mutex
    closed  bool
    done    chan struct{}
    workers sync.WaitGroup
}
```

`done` remains because `dou.sleep` can cancel its timer wait promptly.

`closed` plus `mu` define whether future owner work may still be published for the Run.

### Post gate

Conceptually:

```go
func (s *runState) post(r *Runtime, fn task) bool {
    s.mu.Lock()
    defer s.mu.Unlock()

    if s.closed {
        return false
    }

    r.Post(fn)
    return true
}
```

### Close gate

Conceptually:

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

The invariant is:

```text
post acquired state.mu first
    → completion is published before close
    → fatal reset will either process or clear it

close acquired state.mu first
    → worker observes closed
    → worker cannot Post
```

There is no interval in which a worker can observe an active state and then publish after that state has been closed.

This mutex protects only the run publication boundary. It is not a scheduler and is not held while filesystem I/O executes.

---

## 12. Fatal Run teardown

M3 changes fatal teardown because waiting for every filesystem worker is not safe when the host operation cannot be cancelled.

### Current M2 shape

Conceptually:

```text
fatal error
    ↓
close(done)
    ↓
workers.Wait()
    ↓
reset loop
```

That works for timer workers because `done` interrupts them.

### M3 shape

Fatal teardown becomes:

```text
fatal error
    ↓
state.close()
    ↓
no future worker may Post
    ↓
resetAfterFailure()
    ↓
refs := 0
pending := nil
unhandled := nil
    ↓
r.run = nil
    ↓
return original fatal error
```

It does **not** wait for `state.workers` on the fatal path.

A filesystem goroutine may continue until the operating system call returns. When it does, `state.post(...)` returns false and the result is discarded without touching Goja.

This is deliberate:

```text
cancel operating-system syscall  → not promised
cancel ownership by dead Run     → guaranteed
```

A host syscall that never returns can leave its Go goroutine blocked. M3 does not pretend otherwise and does not add a platform-specific cancellation framework. The runtime itself, however, does not remain alive solely waiting for that failed Run's operation.

---

## 13. Healthy Run teardown

The successful path remains stricter.

A healthy Run cannot become idle while an accepted file operation is still unpublished because that operation acquired `Ref` before its goroutine began.

Therefore:

```text
accepted worker active
    → refs > 0
    → event loop cannot return successfully
```

When a worker posts completion, the owner resolves or rejects and `Unref`s.

After the event loop returns successfully:

```text
refs == 0
pending empty
```

`Runtime.Run` then waits for `state.workers` before closing the state.

The WaitGroup is useful here only to ensure all goroutines that already published their final completion have actually returned before successful Run teardown finishes.

Conceptually:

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

No worker can call `Add` after successful event-loop exit because all JavaScript owner execution has ended and no accepted host operation can exist without a Ref.

---

## 14. M2 sleep changes required by the new gate

M3 does not create a filesystem-only lifecycle rule. The publication barrier is a Run rule, so `dou.sleep` must use it too.

The positive sleep worker changes from direct:

```go
r.Post(completion)
```

to:

```go
state.post(r, completion)
```

Its existing timer select remains:

```text
timer.C
or
state.done
```

This closes the race between a timer firing and fatal Run teardown.

The behavior of `dou.sleep` remains unchanged:

```text
positive → async timer + Ref
zero/negative → fulfilled Promise without host lifetime
```

M3 must not alter the public M2 contract.

---

## 15. Liveness accounting

For every accepted positive file operation:

```text
owner validates call
    ↓
Ref exactly once
    ↓
worker starts
    ↓
if Run survives:
    Post exactly one completion
        ↓
    owner completion Unref exactly once

if Run dies first:
    state.close prevents publication
        ↓
    resetAfterFailure clears dead-run refs
        ↓
    no Unref from late worker
```

A late worker from a closed Run must **not** call `Unref` because that Run's reference count has already been discarded by failure reset. Doing so would either corrupt a later Run or trigger the existing unbalanced-Unref invariant.

This distinction is central to M3 correctness.

---

## 16. Concurrent operations

Each accepted operation starts one goroutine.

No global worker pool exists.

No path-based coordination exists.

For:

```ts
await Promise.all([
  dou.fs.readText("./a.txt"),
  dou.fs.readText("./b.txt"),
])
```

both workers may execute concurrently.

For:

```ts
const a = dou.fs.writeText("./same.txt", "A")
const b = dou.fs.writeText("./same.txt", "B")
await Promise.all([a, b])
```

Dou does not define which write is observed last and does not insert a mutex keyed by pathname.

If ordering matters, TypeScript expresses it directly:

```ts
await dou.fs.writeText("./same.txt", "A")
await dou.fs.writeText("./same.txt", "B")
```

This keeps concurrency policy with the caller instead of hiding it in the runtime.

---

## 17. M1 module interaction

Nothing in M3 changes module building.

The CLI still follows:

```text
dou run main.ts
    ↓
module.Build
    ↓
resolve entire reachable graph
    ↓
validate graph
    ↓
lower wrappers
    ↓
runtime.Run
    ↓
only now can dou.fs execute
```

Therefore an invalid module graph must fail before any filesystem side effect can occur.

An imported module sees the same runtime-global `dou.fs` object and the same process working directory as the entry module.

There is no module-scoped filesystem context.

---

## 18. Error boundaries

M3 preserves the canonical law:

```text
expected Go failure       → error
host failure inside JS    → JavaScript exception / Promise rejection
broken internal invariant → panic
```

Concrete M3 classification:

```text
invalid readText path type            → synchronous TypeError
missing readText path                 → synchronous TypeError
boxed String read path                → synchronous TypeError
invalid writeText path type           → synchronous TypeError
invalid writeText content type        → synchronous TypeError
boxed String write content            → synchronous TypeError
os.ReadFile failure                   → rejected Promise(Error)
invalid UTF-8 from read               → rejected Promise(Error)
os.WriteFile failure                  → rejected Promise(Error)
uncaught / unhandled rejection        → Run error through existing loop
valid fs call without active Run      → panic
runState close twice                  → panic
Unref without Ref                     → panic
preserved Error constructor invalid   → panic
```

No global `recover` is added.

---

## 19. Why no `FileSystem` interface

A technically possible implementation could introduce:

```go
type FileSystem interface {
    ReadFile(string) ([]byte, error)
    WriteFile(string, []byte, fs.FileMode) error
}
```

M3 rejects it.

There is exactly one required backend: the host filesystem through Go's standard library.

The interface would exist primarily to enable hypothetical substitution or to make blocking-I/O tests easier. Test convenience alone does not justify making production architecture more abstract.

Tests instead exercise real temporary files and, where deterministic blocking is required, use a test-only operating-system primitive on supported CI platforms.

A second real filesystem implementation may justify an interface later. M3 does not anticipate it.

---

## 20. Deterministic fatal-I/O test without production abstraction

The difficult lifecycle case must be tested deterministically:

```text
file worker is definitely blocked
JavaScript Run fails
Run returns without waiting
worker is later released
late completion is discarded
next Run remains clean
```

On Linux CI, a test-only FIFO provides that behavior without adding a production seam.

`internal/runtime/fs_linux_test.go` may:

```text
create FIFO in temp directory
start readText(FIFO)
allow host read to block
throw JavaScript Error("boom")
assert Run returns promptly
open/write FIFO from test to release old host read
start another Run on same Runtime
assert no stale completion/output/liveness
```

The file uses the `_linux_test.go` suffix, so platform-specific test code is not compiled into other platforms and adds no runtime dependency.

Portable tests still cover ordinary reads, writes, errors, concurrency, and argument validation.

This is preferred over adding an injectable filesystem interface solely to force a test delay.

---

## 21. Test plan

### Runtime tests

M3 must add focused runtime tests for at least:

```text
TestDouFSNamespaceExists
TestReadTextReturnsUTF8String
TestReadTextEmptyFile
TestReadTextPreservesContent
TestWriteTextCreatesFileAndReturnsUndefined
TestWriteTextTruncatesExistingFile
TestWriteTextEmptyContent
TestReadTextMissingFileRejectsError
TestReadTextRejectsInvalidUTF8
TestWriteTextMissingParentRejectsError
TestReadTextIgnoredPromiseKeepsRuntimeAlive
TestWriteTextIgnoredPromiseKeepsRuntimeAlive
TestReadTextPromiseAll
TestWriteTextPromiseAll
TestSequentialWritesPreserveCallerOrder
TestFilesystemErrorDoesNotDependOnMutableGlobalError
TestFailedRunRejectsLateFilesystemPost
TestLaterRunIsNotContaminatedByOldFilesystemCompletion
```

Exact test names may change, but these behaviors may not disappear.

### Type-boundary tests

At minimum:

```text
readText(number)                 → TypeError
readText(new String(...))        → TypeError
readText()                       → TypeError
writeText(number, text)          → TypeError
writeText(new String(...), text) → TypeError
writeText(path, number)          → TypeError
writeText(path, new String(...)) → TypeError
writeText()                      → TypeError
```

Tests must verify invalid calls leave `refs == 0` and do not require an active Run.

### CLI black-box tests

`cmd/dou/m3_test.go` must prove the public executable path:

```text
read a real text file from TypeScript
write a real text file from TypeScript
read/write from an imported M1 module
CWD-relative path behavior
missing file causes non-zero process status when unhandled
invalid API argument produces JS error, not raw Go panic
M1 graph failure happens before filesystem side effect
Promise.all composes independent file operations
```

### Regression tests

All existing M0, M1, and M2 tests remain part of:

```bash
go test ./...
go test -race ./...
```

M3 is not accepted if it weakens a previous milestone to make file I/O pass.

---

## 22. CI design

CI keeps the existing gates:

```text
Go format
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
M1 self-contained module smoke
M2 self-contained async smoke
```

M3 adds one self-contained file-I/O smoke test.

Conceptually CI creates:

```text
input.txt
main.ts
```

where `main.ts` performs:

```ts
async function main() {
  const text = await dou.fs.readText("./input.txt")
  await dou.fs.writeText("./output.txt", text)
  console.log(text)
}

main()
```

Then CI runs the already-built binary with external JavaScript tooling unavailable:

```bash
PATH=/nonexistent ./dou run main.ts
```

CI verifies:

```text
expected stdout
output.txt equals input.txt
```

This proves M3 does not require Node, npm, `tsc`, or an external esbuild executable at runtime.

---

## 23. No new dependency

M3 uses only packages already available from Go or Dou's existing dependencies:

```text
os
fmt
sync
unicode/utf8
Goja
```

No filesystem library, async library, worker library, libuv binding, Node compatibility package, or CGO dependency is added.

`go.mod` should not change for M3.

---

## 24. How would the creators of Go do it?

This is an application of Dou's Design Law, not a claim that Robert Griesemer, Rob Pike, Ken Thompson, or the Go team reviewed this design.

### Documented Go principles and mechanisms

Relevant documented mechanisms and principles are:

- direct standard-library file functions already solve whole-file path-based I/O;
- goroutines are the language's direct concurrency primitive;
- synchronization should protect a concrete shared invariant rather than create a framework;
- expected failures are ordinary `error` values;
- APIs should remain small and composable;
- names should use surrounding context instead of repeating it unnecessarily;
- abstractions should pay for themselves through a real current need.

References:

- https://go.dev/doc/effective_go
- https://go.dev/doc/faq
- https://go.dev/talks/2015/simplicity-is-complicated.slide
- https://pkg.go.dev/os#ReadFile
- https://pkg.go.dev/os#WriteFile
- https://pkg.go.dev/unicode/utf8#Valid

### Technically possible solution

A general runtime could create:

```text
I/O scheduler
worker pool
FileSystem interface
OS filesystem adapter
operation IDs
operation registry
cancellation manager
per-path locks
stream abstraction
encoding abstraction
Node error mapper
native module loader
```

It could also make `fs.promises`-style APIs whose Promise merely runs synchronous I/O on the JavaScript owner.

All of those approaches are technically possible.

### Go-aligned solution

The current requirement needs only:

```text
os.ReadFile
os.WriteFile
one goroutine per accepted operation
one mutex around run close-vs-post publication
existing Post
existing Ref / Unref
```

That is the complete mechanism.

The mutex exists because M3 demonstrates a real race that must be closed:

```text
worker completion publication
vs
fatal Run close
```

It is not introduced as a generic synchronization layer.

The WaitGroup already exists and gets a clearer role:

```text
healthy Run → quiesce workers before normal teardown
failed Run  → do not wait for non-cancellable host I/O
```

### Dou decision

Dou therefore uses the standard library directly and expands `runState` only enough to own the new failed-run boundary.

It does not copy Bento's Node compatibility surface and does not copy an async façade that blocks Goja.

It does not invent a future filesystem architecture.

### Complexity we avoid

A Go-oriented review would likely ask us to remove any of the following if introduced for M3:

```text
FileSystemManager
IOManager
WorkerPool
OperationRegistry
FilesystemProvider
filesystem backend interface with one backend
Node fs compatibility wrappers
sync/callback/promise triplication
per-path scheduling
custom error hierarchy
```

M3 contains none of them.

### Deviations

One implementation detail goes beyond simply calling `os.ReadFile` / `os.WriteFile`: the run-scoped close/post mutex.

This is not a philosophy deviation. It is required correctness because host I/O can outlive a failed Run while Goja must remain single-owner and old work must not enter a later Run.

No deviation from the Design Law is required.

---

## 25. Traceability matrix

```text
BDD behavior                              SDD mechanism
────────────────────────────────────────  ─────────────────────────────────────
dou.fs namespace                          installDou in dou.go
readText                                  os.ReadFile in fs.go
writeText                                 os.WriteFile in fs.go
UTF-8-only read                           utf8.Valid
primitive string arguments                primitiveString helper
CWD-relative filesystem paths             pass path directly to os package
absolute paths                            pass path directly to os package
Promise-returning API                      Goja NewPromise on owner
host work outside Goja                     one goroutine per operation
accepted-operation liveness               Ref before goroutine
owner-only settlement                     Post completion
host failure rejection                    preserved native Error constructor
multiple independent operations           independent goroutines
no same-path ordering                      no pathname lock/queue
fatal error wins                           Run closes state first
no stale completion                       mutex-protected state.post/state.close
no wait for non-cancellable failed I/O    no workers.Wait on fatal path
healthy worker quiescence                 workers.Wait on successful path
M2 timer safety after lifecycle change    sleep uses state.post
M1 before side effects                    module.Build unchanged
self-contained runtime                     stdlib + existing Go dependencies
```

---

## 26. Implementation order

After this SDD is reviewed and accepted, implementation should proceed in this order:

```text
1. move installDou responsibility to dou.go without behavior change
2. strengthen runState with close/post publication gate
3. update Runtime.Run fatal/success teardown
4. update M2 sleep to publish through the run gate
5. run all existing M0–M2 tests
6. add fs.go primitive argument validation
7. implement readText
8. implement writeText
9. add M3 runtime tests
10. add deterministic Linux fatal-I/O lifecycle test
11. add CLI black-box tests
12. add M3 self-contained CI smoke
13. run gofmt
14. run go test ./...
15. run go test -race ./...
16. run CGO_ENABLED=0 go build ./cmd/dou
17. review final diff against BDD + SDD + Design Law
```

The lifecycle change is implemented and regression-tested before file APIs depend on it.

---

## 27. Definition of Done

M3 implementation is complete only when all are true:

```text
[ ] dou.fs exists with only the M3 filesystem surface
[ ] dou.fs.readText reads valid UTF-8 text asynchronously
[ ] dou.fs.writeText creates/truncates and writes UTF-8 text asynchronously
[ ] both APIs validate primitive strings synchronously
[ ] boxed strings are rejected
[ ] invalid calls start no worker and acquire no Ref
[ ] relative file paths use process CWD
[ ] module paths remain independent
[ ] read failures reject with standard JavaScript Error
[ ] invalid UTF-8 rejects with standard JavaScript Error
[ ] write failures reject with standard JavaScript Error
[ ] mutable globalThis.Error cannot corrupt host error delivery
[ ] filesystem workers never access Goja
[ ] Promise settlement happens only on owner
[ ] accepted healthy operations keep Run alive
[ ] independent operations may overlap
[ ] no per-path serialization is introduced
[ ] fatal Run closes publication before reset
[ ] fatal Run does not wait for non-cancellable file work
[ ] late file completion cannot Post after Run close
[ ] late file completion cannot Unref a later Run
[ ] reusing Runtime after failed I/O is clean
[ ] dou.sleep still satisfies all M2 behavior
[ ] M1 graph failure still prevents side effects
[ ] no new production package is introduced
[ ] no FileSystem interface is introduced
[ ] no worker pool or I/O manager is introduced
[ ] no Node filesystem compatibility is introduced
[ ] go.mod is unchanged
[ ] gofmt passes
[ ] go test ./... passes
[ ] go test -race ./... passes
[ ] CGO_ENABLED=0 build passes
[ ] M1 smoke passes
[ ] M2 smoke passes
[ ] M3 self-contained file-I/O smoke passes
[ ] final implementation is reviewed against "How would the creators of Go do it?"
```

No production implementation begins until this SDD is reviewed and accepted.
