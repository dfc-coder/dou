# Dou — M3 Behavior-Driven Design

**Status:** Reviewed and accepted  
**Milestone:** M3  
**Objective:** Fundamental local file I/O  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

The Thesis defines M3 conceptually as:

> Dou can perform fundamental I/O while keeping the API small, explicit, and coherent with its runtime model.

M3 proves that statement through the smallest complete I/O vertical slice: local UTF-8 text files.

```ts
async function main() {
  const input = await dou.fs.readText("./input.txt")
  await dou.fs.writeText("./output.txt", input)
}

main()
```

M3 is not a filesystem compatibility project. Its architectural purpose is to prove real asynchronous host work, host failures, path semantics, concurrent operations, runtime liveness, and failed-run isolation without introducing a second runtime model.

---

## 2. Existing foundation

M3 composes with behavior already established by earlier milestones.

```text
M0
  TypeScript execution
  single Goja owner
  Post
  Ref / Unref
  explicit error boundaries
  Pure Go build

M1
  static local TypeScript modules
  complete graph validation before execution
  dependency-first initialization

M2
  Promise-returning host capability
  host work outside Goja
  owner-only Promise settlement
  host-work liveness
  fatal-run isolation
```

M3 must not weaken any of those guarantees.

---

## 3. Derived M3 contract

These decisions are derived from the Thesis, Design Law, the current runtime, and Go's standard-library mechanisms. They are not alternatives delegated to the reviewer.

```text
Native host namespace        dou.fs
Read operation               dou.fs.readText(path)
Write operation              dou.fs.writeText(path, text)
Read return                  Promise<string>
Write return                 Promise<void>
Public data model            UTF-8 text only
Path type                    primitive JavaScript string
Write content type           primitive JavaScript string
Ill-formed JS Unicode        synchronous RangeError
Relative path base           process working directory
Absolute paths               accepted
Module-relative fs paths     not introduced
Read host work               outside Goja owner
Write host work              outside Goja owner
Promise creation             owner only
Promise settlement           owner only
Healthy-run liveness         accepted I/O keeps runtime alive
Fatal JS failure             wins over unrelated outstanding I/O
Late runtime completion      cannot reach Goja or later Run
Host-side rollback           not promised
Concurrent independent I/O   allowed
Implicit same-path ordering  not provided
Node fs compatibility        not provided
Sync filesystem API          not provided
Binary filesystem API        not provided
External JS toolchain        not required
```

---

## 4. Semantic boundary demonstrated by M3

M3 reinforces the Thesis rather than turning Dou into a Goja wrapper.

```text
Frontend / compilation
  owns static TypeScript program structure
  resolves modules
  validates the complete graph before execution
  rejects unsupported program forms

Goja
  owns ECMAScript execution semantics
  functions, objects, closures, Promises, continuations, exceptions, built-ins

Dou runtime
  owns host semantics
  Run lifecycle, Goja ownership, liveness, concurrency, native capabilities,
  filesystem behavior, and host-to-JavaScript error boundaries
```

Canonical rule:

> Compile what can be known. Let Goja execute ECMAScript. Let Dou own the host.

Dou does not reimplement ECMAScript semantics merely because Goja is underneath it, and Goja does not define Dou's program or host model.

---

## 5. Native filesystem namespace

```gherkin
Feature: Expose one small native filesystem namespace
  As a TypeScript developer
  I want one explicit filesystem surface
  So that host file I/O has one obvious Dou path
```

### Scenario: filesystem namespace exists

```gherkin
Scenario: Access the M3 filesystem API
  Given a running Dou program
  Then `dou.fs` exists
  And `dou.fs.readText` is callable
  And `dou.fs.writeText` is callable
  And `dou.sleep` remains available
```

### Scenario: one native path

```gherkin
Scenario: M3 introduces no alternate filesystem API
  Given the M3 runtime surface
  Then text reads use `dou.fs.readText`
  And text writes use `dou.fs.writeText`
  And no second native filesystem namespace exists
```

M3 does not introduce `node:fs`, `fs.promises`, callback forms, synchronous variants, or native module specifiers.

---

## 6. Read UTF-8 text

```gherkin
Feature: Read local UTF-8 text
```

### Scenario: read existing text

```gherkin
Scenario: Read a valid UTF-8 file
  Given `input.txt` contains valid UTF-8 text
  When JavaScript awaits `dou.fs.readText("./input.txt")`
  Then the returned Promise fulfills with a JavaScript string
  And the decoded text is preserved
```

### Scenario: empty file

```gherkin
Scenario: Empty file becomes an empty string
  Given a file contains zero bytes
  When JavaScript awaits `dou.fs.readText` for that file
  Then the Promise fulfills with `""`
```

### Scenario: no normalization

```gherkin
Scenario: Read preserves decoded content
  Given a valid UTF-8 file contains whitespace, mixed line endings, or a final newline
  When JavaScript reads it
  Then Dou preserves that decoded text exactly
  And Dou performs no line-ending, whitespace, or Unicode normalization
```

### Scenario: invalid UTF-8

```gherkin
Scenario: Invalid file bytes are rejected
  Given a file contains bytes that are not valid UTF-8
  When JavaScript awaits `dou.fs.readText` for that file
  Then the Promise rejects with a JavaScript Error
  And the error identifies invalid UTF-8 as the cause
```

---

## 7. Write UTF-8 text

```gherkin
Feature: Write local UTF-8 text
```

### Scenario: create a file

```gherkin
Scenario: Write text to a missing file
  Given the parent directory exists
  And the target file does not exist
  When JavaScript awaits `dou.fs.writeText(path, "hello")`
  Then the Promise fulfills with `undefined`
  And the file contains exactly `hello`
```

### Scenario: replace existing content

```gherkin
Scenario: Existing file is truncated and rewritten
  Given the target file already contains text
  When JavaScript awaits `dou.fs.writeText(path, "new")`
  Then the target contains exactly `new`
```

### Scenario: empty write

```gherkin
Scenario: Empty text creates or truncates to zero bytes
  When JavaScript awaits `dou.fs.writeText(path, "")`
  Then the target exists
  And its size is zero bytes
```

### Scenario: missing parent

```gherkin
Scenario: Missing parent rejects
  Given the parent directory does not exist
  When JavaScript awaits `dou.fs.writeText` below that parent
  Then the Promise rejects with a JavaScript Error
  And Dou does not create the parent directory
```

M3 exposes one write mode only: create when absent, truncate-and-write when present. It does not promise atomic replacement.

---

## 8. JavaScript string boundary

JavaScript strings are ECMAScript UTF-16 strings, while M3's host text boundary is UTF-8.

Dou must not silently change an ill-formed ECMAScript string while crossing that boundary.

```gherkin
Feature: Cross the JavaScript-to-host text boundary explicitly
```

### Scenario: primitive strings only

```gherkin
Scenario: Reject non-string and boxed-string arguments
  When a path or write-content argument is not a primitive JavaScript string
  Then Dou throws a synchronous TypeError
  And no Promise, Ref, goroutine, filesystem operation, or completion is created
```

This includes missing arguments and `new String(...)` wrappers.

### Scenario: reject ill-formed UTF-16

```gherkin
Scenario: Isolated surrogate is not silently replaced
  Given a primitive JavaScript string contains an unpaired UTF-16 surrogate
  When it is used as an M3 path or write-content value
  Then Dou throws a synchronous RangeError
  And no host operation starts
```

A well-formed JavaScript Unicode string is encoded to UTF-8 without normalization.

### Scenario: Unicode round trip

```gherkin
Scenario: Valid Unicode round-trips
  Given the JavaScript string `"道 — café — hello"`
  When it is written with `dou.fs.writeText`
  And read with `dou.fs.readText`
  Then the returned JavaScript string equals the original
```

---

## 9. Path semantics

Filesystem paths and module specifiers are different domains.

```text
M1 import path       → relative to importing module
M3 filesystem path  → relative to process working directory
```

### Scenario: working-directory relative path

```gherkin
Scenario: Entry module location does not redefine filesystem base
  Given the process working directory is `/project`
  And the entry module is `/project/src/main.ts`
  And `/project/data.txt` exists
  When JavaScript reads `./data.txt`
  Then Dou reads `/project/data.txt`
  And not `/project/src/data.txt`
```

### Scenario: imported module uses same base

```gherkin
Scenario: Imported module does not receive module-relative filesystem semantics
  Given an imported module reads `./data.txt`
  Then the path still resolves from the process working directory
```

### Scenario: absolute path

```gherkin
Scenario: Absolute host path is accepted
  Given a valid absolute path to a readable UTF-8 file
  When JavaScript passes it to `dou.fs.readText`
  Then Dou reads that host path directly
```

M3 introduces no file URLs, URL objects, aliases, mount roots, virtual roots, or module-relative filesystem helper.

---

## 10. Host failures

M3 preserves the Dou error law:

```text
invalid JavaScript API usage → synchronous JavaScript exception
host filesystem failure      → rejected Promise
broken internal invariant    → panic
```

### Scenario: missing file

```gherkin
Scenario: Missing read target rejects
  Given the requested file does not exist
  When JavaScript awaits `dou.fs.readText`
  Then the Promise rejects with a normal JavaScript Error
  And the failure is catchable with ordinary JavaScript `try/catch`
```

### Scenario: unhandled host failure

```gherkin
Scenario: Unhandled filesystem rejection fails the Run
  Given a filesystem Promise rejects
  And JavaScript leaves that rejection unhandled
  When the existing Promise rejection boundary observes it
  Then the Run fails
  And the process exits non-zero through the CLI
  And no raw Go panic stack is exposed
```

### Scenario: no Node error contract

```gherkin
Scenario: Error is useful but not Node-compatible
  Given a filesystem operation fails
  Then the rejection is a JavaScript Error identifying the operation and host cause
  But M3 does not promise `code`, `errno`, `syscall`, Node PathError shape, or DOMException
```

Replacing `globalThis.Error` after runtime construction must not corrupt host error delivery.

---

## 11. Real asynchronous host work

```gherkin
Feature: Keep blocking filesystem work outside Goja
```

### Scenario: worker does pure Go work

```gherkin
Scenario: Filesystem syscall runs outside the owner
  Given JavaScript starts a read or write
  When the host operation executes
  Then the worker does not access `goja.Runtime`
  And the worker does not resolve or reject a Promise directly
```

### Scenario: completion returns through owner

```gherkin
Scenario: Host result returns through the existing runtime boundary
  Given a filesystem operation completes while its Run is active
  When the result is delivered to JavaScript
  Then the completion is posted to the existing Goja owner
  And resolve or reject happens only on that owner
  And no second JavaScript execution path exists
```

A Promise-shaped API that simply executes blocking file I/O on the Goja owner does not satisfy M3.

---

## 12. Runtime liveness

```gherkin
Feature: Accepted host work owns its healthy lifetime
```

### Scenario: ignored write completes

```gherkin
Scenario: Successful Run does not exit before an ignored write completes
  Given JavaScript calls `dou.fs.writeText` and discards the Promise
  When synchronous JavaScript finishes
  Then the healthy Run remains alive until that accepted write completes
```

### Scenario: ignored read remains outstanding

```gherkin
Scenario: Successful Run does not discard an accepted read
  Given JavaScript calls `dou.fs.readText` and discards the Promise
  When synchronous JavaScript finishes
  Then the healthy Run remains alive until that accepted read completes
```

### Scenario: idle after final completion

```gherkin
Scenario: Runtime becomes idle after all accepted work completes
  Given no owner task remains pending
  And all accepted host operations have completed
  Then Dou exits the Run successfully
```

---

## 13. Concurrent operations

### Scenario: independent reads compose

```gherkin
Scenario: Promise.all composes independent reads
  Given two readable files
  When JavaScript awaits `Promise.all` over both reads
  Then both operations may overlap
  And both results are delivered normally
```

### Scenario: independent writes compose

```gherkin
Scenario: Promise.all composes independent writes
  Given two different target paths
  When JavaScript starts both writes without awaiting one before the other
  Then both operations may overlap
```

### Scenario: no hidden same-path ordering

```gherkin
Scenario: Concurrent writes to one path have no Dou ordering guarantee
  Given JavaScript starts two writes to the same path concurrently
  Then Dou guarantees completion or failure for each accepted operation
  But Dou does not define which independent write is observed last
  And Dou introduces no pathname mutex or queue
```

### Scenario: caller defines order

```gherkin
Scenario: Sequential await is the ordering mechanism
  Given JavaScript awaits write A before starting write B to the same path
  Then successful completion leaves B as the later write
```

---

## 14. Fatal-run isolation

A host filesystem syscall is not universally cancellable. M3 guarantees runtime isolation, not rollback of an already-started host side effect.

### Scenario: fatal JavaScript error wins

```gherkin
Scenario: Unrelated outstanding I/O does not mask a fatal Run error
  Given JavaScript starts file I/O
  And then fails fatally with `Error("boom")`
  Then the Run returns the fatal JavaScript failure
  And unrelated completion does not replace that error
```

### Scenario: failed Run need not wait for syscall

```gherkin
Scenario: Non-cancellable host work does not delay fatal Run completion
  Given an accepted file operation is blocked in the operating system
  And the Run fails for an unrelated JavaScript error
  Then Dou may return the fatal error without waiting for that syscall
  And Dou does not claim the operating-system call itself was cancelled
```

### Scenario: late runtime completion is detached

```gherkin
Scenario: Result from a dead Run cannot reach Goja
  Given a Run closes while one of its filesystem workers is still executing
  When that worker later finishes
  Then it cannot Post a Promise completion for that dead Run
  And it cannot execute JavaScript
  And it cannot change a later Run's liveness
```

### Scenario: host-side rollback is not promised

```gherkin
Scenario: Already-started write may still finish after Run failure
  Given `dou.fs.writeText` has already entered the host filesystem
  And the Run then fails fatally
  When the operating-system write later completes
  Then the filesystem side effect may remain observable
  But its runtime completion is discarded
  And M3 does not promise transactions or rollback
```

The phrase "no stale completion" refers to runtime completion and liveness. It does not mean Dou can undo an operating-system side effect that already began.

---

## 15. M1 integration and compile-before-side-effect boundary

### Scenario: imported module uses same capability

```gherkin
Scenario: Imported module can call dou.fs
  Given a named imported TypeScript function calls `dou.fs.readText` or `writeText`
  When the entry module calls that function
  Then the same runtime-global `dou.fs` capability is used
```

### Scenario: invalid graph starts no I/O

```gherkin
Scenario: Complete graph validation still precedes host side effects
  Given a reachable module contains a filesystem call
  And the complete M1 graph is invalid
  When Dou attempts to run the program
  Then graph validation fails before runtime execution begins
  And no filesystem operation from that program starts
```

M3 does not create a filesystem module specifier or alter M1 resolution.

---

## 16. Self-contained execution

### Scenario: no external JavaScript toolchain

```gherkin
Scenario: Built Dou binary performs M3 I/O by itself
  Given the Dou binary was built successfully
  And Node, npm, tsc, and external esbuild executables are unavailable on PATH
  When a TypeScript program reads and writes a text file through dou.fs
  Then the program succeeds
```

The Pure Go build requirement remains unchanged.

---

## 17. Explicitly outside M3

```text
binary file API
Uint8Array / Buffer file API
streams
file handles
open / close
seek
append
mkdir / readdir / stat / remove / rename / copy
permissions API
watchers
stdin API
HTTP / TCP / UDP / DNS
Node filesystem compatibility
sync filesystem variants
callback filesystem variants
worker pool
I/O manager
filesystem backend interface
per-path scheduling
cancellation API
transaction / rollback semantics
native runtime modules
sandbox / permission system
```

---

## 18. How would the creators of Go do it?

This section applies Dou's Design Law. It does not claim that Robert Griesemer, Rob Pike, Ken Thompson, or the Go team reviewed Dou.

### Applicable documented principles and mechanisms

- Go's standard library already provides direct whole-file path operations.
- Goroutines are the direct language primitive for concurrent work.
- Mutexes should protect concrete shared invariants rather than form a framework.
- Expected failures are ordinary `error` values.
- Small APIs and contextual names reduce conceptual load.
- Interfaces and generalized infrastructure should exist because of a present interchangeable need, not hypothetical future flexibility.

References:

- https://go.dev/doc/effective_go
- https://go.dev/doc/faq
- https://go.dev/talks/2015/simplicity-is-complicated.slide
- https://pkg.go.dev/os#ReadFile
- https://pkg.go.dev/os#WriteFile
- https://pkg.go.dev/unicode/utf8#Valid

### Application to this behavior

The smallest complete behavior is two text operations under one current filesystem domain, backed directly by Go standard-library file operations and the async lifecycle Dou already owns.

M3 adds no compatibility surface and no generic filesystem architecture.

### Complexity we avoid

```text
FileSystemManager
IOManager
WorkerPool
OperationRegistry
filesystem provider / adapter
Node error mapping
sync/callback/promise triplication
per-path serialization
stream abstraction
encoding abstraction
transaction abstraction
```

### Deviations

None.

The failed-run publication barrier is not speculative infrastructure; M3 demonstrates the concrete race it must prevent.

---

## 19. Acceptance checklist

M3 behavior is accepted only if all are true:

```text
[x] dou.fs contains readText and writeText
[x] readText returns Promise<string>
[x] writeText returns Promise<void>
[x] valid UTF-8 text round-trips
[x] invalid file UTF-8 rejects
[x] primitive-string boundary is explicit
[x] boxed strings and missing/non-string arguments TypeError synchronously
[x] ill-formed ECMAScript Unicode RangeError synchronously
[x] invalid calls start no host lifetime
[x] relative paths use process CWD
[x] absolute paths are supported
[x] M1 path semantics remain separate
[x] filesystem host failures reject with JavaScript Error
[x] mutable global Error cannot corrupt host error delivery
[x] host work occurs outside Goja
[x] Promise settlement occurs only on owner
[x] accepted healthy work keeps Run alive
[x] independent operations may overlap
[x] no same-path ordering is invented
[x] fatal Run does not wait for non-cancellable filesystem work
[x] late dead-Run completion cannot Post or Unref a later Run
[x] already-started host side effects are not falsely promised rollback
[x] M1 graph validation remains before all M3 side effects
[x] no Node filesystem compatibility is introduced
[x] no new production dependency is required
[x] self-contained execution remains true
[x] existing M0-M2 behavior remains intact
```
