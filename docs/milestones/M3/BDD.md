# Dou — M3 Behavior-Driven Design

**Status:** Draft for review  
**Milestone:** M3  
**Objective:** Fundamental local file I/O  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

The Thesis defines M3 conceptually as:

> Dou can perform fundamental I/O while keeping the API small, explicit, and coherent with its runtime model.

M3 must prove that statement through the smallest complete I/O vertical slice.

The M3 slice is local UTF-8 text file I/O:

```ts
async function main() {
  const input = await dou.fs.readText("./input.txt")
  await dou.fs.writeText("./output.txt", input)
}

main()
```

M3 is not a filesystem compatibility project.

It is the first proof that Dou can perform useful host I/O while preserving the runtime model established by M0, M1, and M2:

```text
TypeScript
    ↓
dou.fs.readText / dou.fs.writeText
    ↓
Promise created on the Goja owner
    ↓
Ref
    ↓
Go filesystem work outside Goja
    ↓
Post
    ↓
Promise resolve / reject on the Goja owner
    ↓
Unref
```

The architectural goal is not files by themselves. Files are the smallest useful I/O domain that forces Dou to prove real asynchronous host work, real host failures, path semantics, concurrent operations, and failed-run isolation without introducing a second runtime model.

---

## 2. Existing foundation

M3 builds on behavior already established by earlier milestones.

### M0

```text
TypeScript execution
single Goja owner
Post
Ref / Unref
explicit error boundaries
Pure Go build
self-contained execution
```

### M1

```text
static local TypeScript modules
complete graph validation before execution
dependency-first initialization
one initialization per resolved module
module-relative import resolution
```

### M2

```text
public Promise-returning host capability
host work outside Goja
Promise settlement on owner
runtime liveness for accepted host work
fatal-run isolation
handled / unhandled Promise rejection behavior
```

M3 must compose with these guarantees. It must not replace or weaken them.

---

## 3. Derived M3 contract

These decisions are derived from the Thesis, the Design Law, the current Dou runtime model, and documented Go mechanisms. They are not a menu of alternatives for the reviewer.

```text
Native host namespace        dou.fs
Read operation               dou.fs.readText(path)
Write operation              dou.fs.writeText(path, text)
Read return                  Promise<string>
Write return                 Promise<void>
Public data model            UTF-8 text only
Read path type               primitive JavaScript string
Write path type              primitive JavaScript string
Write content type           primitive JavaScript string
Relative path base           process working directory
Absolute paths               accepted
Module-relative fs paths     not introduced
Read host work               outside Goja owner
Write host work              outside Goja owner
Promise creation             owner only
Promise settlement           owner only
Healthy-run liveness         accepted I/O keeps runtime alive
Fatal JS failure             wins over unrelated outstanding I/O
Failed-run completion        must not touch Goja or affect a later Run
Concurrent independent I/O   allowed
Implicit same-path ordering  not provided
Node fs compatibility        not provided
Sync filesystem API          not provided
Binary filesystem API        not provided
External JS toolchain        not required
```

The exact technical mechanism for failed-run detachment belongs to the M3 SDD. The behavioral requirement does not depend on whether the host filesystem syscall itself can be cancelled.

---

## 4. Why local text files

M3 needs a real I/O operation with observable host interaction and real host failures.

Local text files are the smallest domain that provides all required behavior:

```text
real host input
real host output
paths
host errors
asynchronous completion
multiple outstanding operations
lifecycle after fatal JavaScript failure
```

HTTP would add protocols, URLs, headers, status codes, request bodies, response bodies, cancellation, connection reuse, DNS, TLS, and networking error semantics.

Binary file I/O would require Dou to define a byte representation before a concrete need has justified one.

Directory APIs would add a second file-system concept before basic file I/O has been proven.

Therefore M3 begins with UTF-8 text files only.

---

## 5. Why `dou.fs`

M2 had one public host capability:

```ts
dou.sleep(...)
```

A nested time namespace was unnecessary for one operation.

M3 introduces two operations in one present domain:

```text
read text from a filesystem path
write text to a filesystem path
```

The namespace therefore has a current reason to exist:

```ts
dou.fs.readText(...)
dou.fs.writeText(...)
```

The operation names do not repeat `File` because the namespace already supplies that context.

M3 does not introduce:

```text
dou.readTextFile
dou.writeTextFile
dou.fileSystem.readText
dou.io.file.readText
import "dou:fs"
import "node:fs"
```

`dou.fs` is Dou's native API. The name does not imply Node compatibility.

---

## 6. Text contract

M3 is explicit about text.

### Read

```ts
dou.fs.readText(path): Promise<string>
```

The file contents must be valid UTF-8.

If the host returns bytes that are not valid UTF-8, the Promise rejects with a JavaScript error. Dou does not silently replace invalid bytes and does not expose them through a string whose meaning is ambiguous.

Successful reads preserve the decoded text exactly. Dou does not normalize:

```text
line endings
leading or trailing whitespace
final newlines
Unicode normalization
```

### Write

```ts
dou.fs.writeText(path, text): Promise<void>
```

The JavaScript string is written as UTF-8 text.

M3 does not expose:

```text
encoding options
Buffer
Uint8Array file APIs
base64 file APIs
TextEncoder / TextDecoder requirements
binary mode
```

---

## 7. Path contract

Filesystem paths and module specifiers solve different problems and therefore have different bases.

Given:

```bash
cd /workspace/project
dou run src/main.ts
```

this:

```ts
await dou.fs.readText("./data.txt")
```

refers to:

```text
/workspace/project/data.txt
```

not:

```text
/workspace/project/src/data.txt
```

The rule is:

```text
M1 import path       → relative to importing module
M3 filesystem path  → relative to process working directory
```

Absolute host paths are accepted.

M3 does not introduce:

```text
file: URLs
URL objects
module-relative filesystem paths
path aliases
virtual roots
mount tables
sandbox roots
path extension guessing
```

An imported module observes the same working-directory filesystem base as the entry module.

---

## 8. Write semantics

`writeText` has one write mode.

```text
target missing       → create file
target existing      → replace contents by truncating and writing
parent missing       → reject
write denied         → reject
empty text           → produce an empty file
```

M3 does not create parent directories implicitly.

M3 does not expose:

```text
append
open flags
file modes
permissions configuration
atomic-write promises
temporary-file replacement
file handles
seek
flush
close
```

M3 does not promise atomic replacement. A host write failure may leave a partially modified file according to the underlying operating-system behavior.

---

## 9. Error contract

M3 preserves the Dou error law:

```text
invalid JavaScript API usage → synchronous JavaScript exception
host filesystem failure      → rejected Promise
broken internal invariant    → panic
```

### Caller errors

Examples:

```ts
dou.fs.readText(42)
dou.fs.readText(new String("./a.txt"))
dou.fs.readText()
dou.fs.writeText("./a.txt", 42)
dou.fs.writeText()
```

These are synchronous `TypeError` failures.

No invalid call may:

```text
Ref the runtime
start filesystem work
start a goroutine
Post completion
```

### Host failures

Examples include:

```text
file does not exist
permission denied
path names a directory where a file read is required
parent directory does not exist
host read failure
host write failure
invalid UTF-8 on read
```

These reject the returned Promise with a normal JavaScript `Error`.

M3 does not create a Node-compatible filesystem error model.

It does not promise:

```text
ENOENT
EACCES
errno
syscall
Node PathError shape
DOMException
custom Dou filesystem error subclasses
```

Error messages must remain useful enough to identify the failing operation and host cause, but Node-compatible wording is not part of the contract.

---

# Feature 1 — Native filesystem namespace

```gherkin
Feature: Expose one small native filesystem namespace
  As a TypeScript developer
  I want filesystem operations under one explicit Dou namespace
  So that host I/O has one obvious native path
```

### Scenario: filesystem namespace exists

```gherkin
Scenario: Access the native filesystem API
  Given a running Dou program
  Then `dou.fs` exists
  And `dou.fs.readText` is callable
  And `dou.fs.writeText` is callable
  And `dou.sleep` remains available
```

### Scenario: no alternate native filesystem path

```gherkin
Scenario: M3 introduces one native filesystem surface
  Given the M3 runtime API
  Then local text file reads use `dou.fs.readText`
  And local text file writes use `dou.fs.writeText`
  And M3 does not introduce a second Dou filesystem namespace
```

---

# Feature 2 — Read UTF-8 text

```gherkin
Feature: Read a local text file
  As a TypeScript developer
  I want to read UTF-8 text from a host file
  So that a Dou program can consume local input
```

### Scenario: read a text file

```gherkin
Scenario: Read existing UTF-8 text
  Given the working directory contains `input.txt` with UTF-8 contents:
    """
    hello from Dou
    """
  And `main.ts` contains:
    """
    async function main() {
      const text = await dou.fs.readText("./input.txt")
      console.log(text)
    }

    main()
    """
  When I execute `dou run main.ts`
  Then stdout contains `hello from Dou`
  And the process exits with status 0
```

### Scenario: read returns a Promise

```gherkin
Scenario: Return Promise<string>
  Given a running Dou program
  When JavaScript evaluates `dou.fs.readText("./input.txt")`
  Then the returned value is a Promise
  And a successful completion fulfills with a JavaScript string
```

### Scenario: read an empty file

```gherkin
Scenario: Empty file becomes an empty string
  Given `empty.txt` exists and contains zero bytes
  When JavaScript awaits `dou.fs.readText("./empty.txt")`
  Then the Promise fulfills with `""`
```

### Scenario: preserve text content

```gherkin
Scenario: Reading does not normalize text
  Given a UTF-8 file contains leading whitespace, mixed line endings, and a final newline
  When JavaScript awaits `dou.fs.readText` for that file
  Then the returned string preserves the decoded file content
  And Dou does not normalize line endings or whitespace
```

---

# Feature 3 — Write UTF-8 text

```gherkin
Feature: Write a local text file
  As a TypeScript developer
  I want to write UTF-8 text to a host file
  So that a Dou program can produce local output
```

### Scenario: create a new text file

```gherkin
Scenario: Write text to a missing file
  Given `output.txt` does not exist
  And `main.ts` contains:
    """
    async function main() {
      const value = await dou.fs.writeText("./output.txt", "hello")
      console.log(value === undefined)
    }

    main()
    """
  When I execute `dou run main.ts`
  Then the process exits with status 0
  And `output.txt` contains exactly `hello`
  And stdout is `true\n`
```

### Scenario: replace an existing file

```gherkin
Scenario: Existing contents are truncated and replaced
  Given `output.txt` contains `long old value`
  When JavaScript awaits `dou.fs.writeText("./output.txt", "new")`
  Then `output.txt` contains exactly `new`
```

### Scenario: write empty text

```gherkin
Scenario: Empty text truncates the file to empty
  Given `output.txt` contains text
  When JavaScript awaits `dou.fs.writeText("./output.txt", "")`
  Then `output.txt` exists
  And its size is zero bytes
```

### Scenario: do not create missing parent directories

```gherkin
Scenario: Missing parent rejects instead of inventing directory behavior
  Given `missing-parent/` does not exist
  When JavaScript awaits `dou.fs.writeText("./missing-parent/output.txt", "hello")`
  Then the Promise rejects with a JavaScript Error
  And M3 does not create `missing-parent/`
```

---

# Feature 4 — Explicit argument validation

```gherkin
Feature: Validate the public filesystem boundary
  As a TypeScript developer
  I want invalid API usage rejected before host work begins
  So that filesystem behavior is explicit and predictable
```

### Scenario: reject non-string read path

```gherkin
Scenario: readText path must be a primitive string
  When JavaScript evaluates `dou.fs.readText(42)`
  Then a JavaScript TypeError is thrown synchronously
  And no filesystem operation starts
```

### Scenario: reject String object read path

```gherkin
Scenario: readText rejects boxed strings
  When JavaScript evaluates `dou.fs.readText(new String("./input.txt"))`
  Then a JavaScript TypeError is thrown synchronously
  And no filesystem operation starts
```

### Scenario: reject missing read path

```gherkin
Scenario: readText requires a path
  When JavaScript evaluates `dou.fs.readText()`
  Then a JavaScript TypeError is thrown synchronously
  And no filesystem operation starts
```

### Scenario: reject non-string write content

```gherkin
Scenario: writeText content must be a primitive string
  When JavaScript evaluates `dou.fs.writeText("./output.txt", 42)`
  Then a JavaScript TypeError is thrown synchronously
  And no filesystem operation starts
```

### Scenario: reject boxed write content

```gherkin
Scenario: writeText rejects boxed strings as content
  When JavaScript evaluates `dou.fs.writeText("./output.txt", new String("hello"))`
  Then a JavaScript TypeError is thrown synchronously
  And no filesystem operation starts
```

### Scenario: invalid calls acquire no liveness

```gherkin
Scenario: Caller validation happens before async lifecycle acquisition
  Given an invalid `readText` or `writeText` call
  When the call fails synchronously
  Then no runtime liveness reference is acquired
  And no worker is started
  And no completion is posted
```

---

# Feature 5 — Filesystem failures reject Promises

```gherkin
Feature: Represent host failures as asynchronous JavaScript errors
  As a TypeScript developer
  I want filesystem failures to reject the operation Promise
  So that ordinary try/catch and Promise composition handle host I/O errors
```

### Scenario: missing file rejects

```gherkin
Scenario: Read a file that does not exist
  Given `missing.txt` does not exist
  And `main.ts` contains:
    """
    async function main() {
      try {
        await dou.fs.readText("./missing.txt")
      } catch (err) {
        console.log(err instanceof Error)
      }
    }

    main()
    """
  When I execute `dou run main.ts`
  Then stdout is `true\n`
  And the process exits with status 0
```

### Scenario: uncaught read failure fails the run

```gherkin
Scenario: Unhandled filesystem rejection follows the existing async failure model
  Given `missing.txt` does not exist
  And `main.ts` contains:
    """
    dou.fs.readText("./missing.txt")
    """
  When I execute `dou run main.ts`
  Then the process exits with a non-zero status
  And stderr describes the filesystem failure
  And stderr does not contain a normal Go panic stack trace
```

### Scenario: write failure rejects

```gherkin
Scenario: Host write failure is catchable JavaScript
  Given the host rejects a write for the requested path
  When JavaScript awaits `dou.fs.writeText` for that path
  Then the Promise rejects with a JavaScript Error
  And the failure is catchable with ordinary JavaScript `try/catch`
```

### Scenario: no Node compatibility contract

```gherkin
Scenario: M3 does not promise Node filesystem error fields
  Given a filesystem operation fails
  Then the failure is a JavaScript Error
  But M3 does not require `code`, `errno`, `syscall`, or Node-specific error formatting
```

---

# Feature 6 — UTF-8 is explicit

```gherkin
Feature: Keep the first file data model unambiguous
  As a TypeScript developer
  I want text APIs to mean UTF-8 text
  So that M3 does not hide binary data behind JavaScript strings
```

### Scenario: reject invalid UTF-8

```gherkin
Scenario: Non-UTF-8 bytes are not silently converted
  Given `binary.dat` contains bytes that are not valid UTF-8
  When JavaScript awaits `dou.fs.readText("./binary.dat")`
  Then the Promise rejects with a JavaScript Error
  And the error identifies invalid UTF-8 as the reason
```

### Scenario: write Unicode text as UTF-8

```gherkin
Scenario: Unicode JavaScript text round-trips through the file API
  Given JavaScript has the string `"道 — café — hello"`
  When it writes the string with `dou.fs.writeText`
  And reads the same file with `dou.fs.readText`
  Then the resulting JavaScript string equals the original string
```

---

# Feature 7 — Working-directory path semantics

```gherkin
Feature: Resolve filesystem paths from the process working directory
  As a TypeScript developer
  I want one predictable host path base
  So that filesystem I/O does not inherit module-resolution rules accidentally
```

### Scenario: relative path uses current working directory

```gherkin
Scenario: Entry module path does not redefine filesystem base
  Given the current working directory is `/project`
  And the entry module is `/project/src/main.ts`
  And `/project/data.txt` exists
  When the entry module awaits `dou.fs.readText("./data.txt")`
  Then Dou reads `/project/data.txt`
  And it does not resolve the path as `/project/src/data.txt`
```

### Scenario: imported module uses the same filesystem base

```gherkin
Scenario: Filesystem path is not relative to the importing module
  Given the current working directory is `/project`
  And `/project/lib/reader.ts` calls `dou.fs.readText("./data.txt")`
  And `/project/data.txt` exists
  When `main.ts` imports and calls that function
  Then Dou reads `/project/data.txt`
```

### Scenario: absolute path is accepted

```gherkin
Scenario: Read an absolute host path
  Given a valid absolute path to a readable UTF-8 file
  When JavaScript passes that primitive string to `dou.fs.readText`
  Then Dou reads that host path directly
```

---

# Feature 8 — Real asynchronous host work

```gherkin
Feature: Perform filesystem work outside the Goja owner
  As the Dou runtime
  I want blocking host filesystem operations to leave the JavaScript owner
  So that M3 uses the asynchronous model proven by M2 instead of wrapping blocking I/O in a Promise
```

### Scenario: read work does not run through Goja

```gherkin
Scenario: Host read executes outside Goja
  Given JavaScript starts `dou.fs.readText("./input.txt")`
  When the host performs the filesystem read
  Then the worker does not access `goja.Runtime`
  And the worker does not resolve or reject the Promise directly
```

### Scenario: write work does not run through Goja

```gherkin
Scenario: Host write executes outside Goja
  Given JavaScript starts `dou.fs.writeText("./output.txt", "hello")`
  When the host performs the filesystem write
  Then the worker does not access `goja.Runtime`
  And the worker does not resolve or reject the Promise directly
```

### Scenario: completion returns through the owner

```gherkin
Scenario: Filesystem completion is delivered through the existing owner
  Given a read or write host operation completes
  When Dou delivers its result to JavaScript
  Then completion returns through the existing runtime owner
  And Promise resolve or reject happens on that owner
  And Dou does not create a second JavaScript execution path
```

### Scenario: no fake async wrapper

```gherkin
Scenario: Promise shape does not justify blocking the owner
  Given a filesystem operation may block in the host
  When M3 executes that operation
  Then the blocking host call is not executed on the Goja owner merely inside a Promise continuation
```

---

# Feature 9 — Runtime liveness for filesystem operations

```gherkin
Feature: Keep healthy runs alive for accepted file I/O
  As a TypeScript developer
  I want accepted filesystem operations to own their lifetime
  So that completion is not lost when synchronous JavaScript finishes
```

### Scenario: ignored write still completes

```gherkin
Scenario: Process does not exit before an ignored accepted write completes
  Given `main.ts` contains:
    """
    dou.fs.writeText("./output.txt", "done")
    """
  When I execute `dou run main.ts`
  Then the process remains alive until the accepted write has completed or the run fails fatally
  And on successful exit `output.txt` contains exactly `done`
```

### Scenario: ignored read still owns its host lifetime

```gherkin
Scenario: Accepted read remains outstanding even if its Promise is ignored
  Given JavaScript evaluates `dou.fs.readText("./input.txt")` and discards the Promise
  When synchronous JavaScript finishes
  Then the healthy runtime remains alive until that accepted host operation has completed
```

### Scenario: exit after final filesystem operation

```gherkin
Scenario: Runtime becomes idle after the last accepted operation completes
  Given entry JavaScript has returned
  And all accepted filesystem operations have completed
  And no owner tasks remain pending
  Then Dou exits successfully
```

---

# Feature 10 — Multiple outstanding operations

```gherkin
Feature: Compose filesystem operations with Promises
  As a TypeScript developer
  I want independent file operations to overlap
  So that M3 uses normal Promise composition instead of implicit serialization
```

### Scenario: read multiple files concurrently

```gherkin
Scenario: Promise.all composes independent reads
  Given `a.txt` contains `A`
  And `b.txt` contains `B`
  And `main.ts` contains:
    """
    async function main() {
      const [a, b] = await Promise.all([
        dou.fs.readText("./a.txt"),
        dou.fs.readText("./b.txt"),
      ])
      console.log(a + b)
    }

    main()
    """
  When I execute `dou run main.ts`
  Then stdout is `AB\n`
  And the process exits with status 0
```

### Scenario: write independent files concurrently

```gherkin
Scenario: Promise.all composes independent writes
  When JavaScript awaits:
    """
    Promise.all([
      dou.fs.writeText("./a.txt", "A"),
      dou.fs.writeText("./b.txt", "B"),
    ])
    """
  Then both operations complete successfully
  And `a.txt` contains `A`
  And `b.txt` contains `B`
```

### Scenario: same-path concurrent writes have no hidden ordering

```gherkin
Scenario: Independent writes to the same path have no relative-order guarantee
  Given JavaScript starts two `dou.fs.writeText` operations for the same path without awaiting either one first
  When both operations complete
  Then Dou guarantees completion or failure for each operation
  But Dou does not define which independent write is observed last
  And Dou does not serialize operations by pathname implicitly
```

### Scenario: explicit await defines caller order

```gherkin
Scenario: Sequential awaits provide explicit ordering
  Given JavaScript executes:
    """
    await dou.fs.writeText("./value.txt", "A")
    await dou.fs.writeText("./value.txt", "B")
    """
  When both awaits complete successfully
  Then `value.txt` contains `B`
```

---

# Feature 11 — Fatal-run isolation

```gherkin
Feature: Keep failed runs isolated from outstanding filesystem work
  As the Dou runtime
  I want fatal JavaScript failure to detach unrelated host I/O safely
  So that an old operation cannot delay or contaminate a later Run
```

### Scenario: fatal JavaScript error wins over unrelated read

```gherkin
Scenario: Entry failure is not masked by an outstanding read
  Given JavaScript starts a filesystem read whose result is not required
  And then throws `new Error("boom")`
  When the fatal JavaScript failure reaches the runtime boundary
  Then the Run fails because of `boom`
  And unrelated filesystem completion does not replace that error
```

### Scenario: fatal JavaScript error is not required to wait for host syscall completion

```gherkin
Scenario: Failed Run does not promise cancellation of the operating-system read
  Given an accepted filesystem operation is still executing in the host
  And the Run fails fatally for an unrelated JavaScript error
  Then Dou may return the fatal Run error without waiting for the host syscall to finish
  And M3 does not claim that the operating-system syscall itself was cancelled
```

### Scenario: completion from a failed Run cannot reach Goja

```gherkin
Scenario: Late host result is detached from the failed Run
  Given a Run failed while one of its filesystem operations was still executing
  When that host operation later finishes
  Then its result must not resolve or reject a Promise on Goja
  And it must not execute JavaScript
```

### Scenario: failed-run completion cannot contaminate a later Run

```gherkin
Scenario: Reusing Runtime has no stale filesystem completion
  Given the same Runtime instance executes a Run that fails while file I/O is outstanding
  And a later Run starts on that Runtime
  When the old host operation eventually completes
  Then no completion from the failed Run is observable by the later Run
  And no stale result changes later Run liveness
```

The SDD must prove how this ownership boundary is enforced without pretending that all host filesystem calls are cancellable.

---

# Feature 12 — Module integration

```gherkin
Feature: Use the same filesystem capability from any Dou module
  As a TypeScript developer
  I want imported modules to use native file I/O
  So that M3 composes with the M1 module model
```

### Scenario: imported module reads text

```gherkin
Scenario: File capability is available inside an imported module
  Given `reader.ts` contains:
    """
    export async function read() {
      return await dou.fs.readText("./data.txt")
    }
    """
  And `main.ts` contains:
    """
    import { read } from "./reader.ts"

    async function main() {
      console.log(await read())
    }

    main()
    """
  And `data.txt` contains `done`
  When I execute `dou run main.ts`
  Then stdout is `done\n`
  And the process exits with status 0
```

### Scenario: imported module writes text

```gherkin
Scenario: File write works through a named imported function
  Given an imported module calls `dou.fs.writeText("./output.txt", "done")`
  When the entry module awaits that imported function
  Then `output.txt` contains `done`
```

M3 does not introduce a new module specifier for host APIs.

`dou.fs` is a runtime capability, not a package.

---

# Feature 13 — M1 validation still happens before I/O

```gherkin
Feature: Preserve complete graph validation before side effects
  As a Dou user
  I want invalid programs rejected before host I/O starts
  So that M3 does not weaken M1's deterministic program boundary
```

### Scenario: graph error prevents file write

```gherkin
Scenario: Invalid import graph fails before filesystem side effects
  Given a reachable module would call `dou.fs.writeText("./output.txt", "side effect")` if executed
  And the program contains a known M1 module graph error
  And `output.txt` does not exist
  When I execute `dou run main.ts`
  Then the process exits with a non-zero status for the module graph error
  And no module JavaScript executes
  And no filesystem operation starts
  And `output.txt` is not created
```

### Scenario: cycle rejection remains unchanged

```gherkin
Scenario: M3 does not change module-cycle behavior
  Given the TypeScript module graph contains an import cycle
  And one module contains a filesystem call
  When I execute `dou run main.ts`
  Then Dou rejects the graph before execution
  And no filesystem operation begins
```

---

# Feature 14 — M2 remains intact

```gherkin
Feature: Compose file I/O with the existing async runtime
  As a Dou maintainer
  I want M3 to reuse M2's lifecycle
  So that file I/O does not create a second asynchronous architecture
```

### Scenario: sleep and file I/O compose through normal Promises

```gherkin
Scenario: M2 and M3 operations can be outstanding together
  Given JavaScript awaits:
    """
    Promise.all([
      dou.sleep(1),
      dou.fs.readText("./input.txt"),
    ])
    """
  When both operations complete successfully
  Then the Promise fulfills normally
  And both operations use the same Goja owner for JavaScript completion
```

### Scenario: no second event loop

```gherkin
Scenario: Filesystem I/O reuses existing owner/liveness semantics
  Given one or more filesystem operations are outstanding
  Then Dou does not create a second event loop
  And Dou does not create a second Promise job queue
  And Goja remains responsible for Promise continuation semantics
```

---

# Feature 15 — Top-level await remains unchanged

```gherkin
Feature: Preserve the current module evaluation boundary
  As a Dou maintainer
  I want M3 to add file I/O without redesigning module evaluation
  So that one milestone solves one problem
```

### Scenario: top-level await remains unsupported

```gherkin
Scenario: M3 does not introduce top-level await
  Given `main.ts` contains:
    """
    const text = await dou.fs.readText("./input.txt")
    console.log(text)
    """
  When I execute `dou run main.ts`
  Then the process exits with a non-zero status
  And stderr explains that top-level await is not supported
```

Users compose M3 through ordinary async functions and Promises.

---

# Feature 16 — Self-contained execution

```gherkin
Feature: Keep filesystem execution inside the Dou binary
  As a Dou user
  I want local file I/O without an external JavaScript runtime
  So that M3 preserves the self-contained runtime model
```

### Scenario: read and write without external JavaScript tooling

```gherkin
Scenario: File I/O works with JavaScript tooling absent from PATH
  Given the Dou binary has been built
  And Node.js is not available on PATH
  And npm is not available on PATH
  And tsc is not available on PATH
  And an esbuild executable is not available on PATH
  And `input.txt` contains valid UTF-8 text
  When I execute a program that reads `input.txt` and writes `output.txt`
  Then the program succeeds
  And `output.txt` contains the expected text
```

---

## 10. What M3 DOES build

```text
one current I/O domain
  dou.fs

one text read primitive
  dou.fs.readText(path) -> Promise<string>

one text write primitive
  dou.fs.writeText(path, text) -> Promise<void>

one text encoding
  UTF-8

one filesystem path base
  process working directory for relative paths

one async execution model
  existing Goja owner + Post + Ref / Unref

real host work
  filesystem operation outside Goja

host failure model
  Promise rejection with JavaScript Error

failed-run isolation
  old host completion cannot touch Goja or a later Run
```

---

## 11. What M3 deliberately DOES NOT build

```text
binary file I/O
Buffer compatibility
Uint8Array filesystem API
multiple encodings
encoding option objects
streams
file handles
open / close
seek
append
stat
lstat
mkdir
readdir
remove
rename
copy
realpath API
readlink
symlink
chmod
watch
stdin API
stdout expansion
HTTP
HTTPS
TCP
UDP
DNS
TLS
Node fs compatibility
fs.promises compatibility
callback filesystem APIs
synchronous filesystem APIs
filesystem error-code compatibility
timer changes
public cancellation
worker pool
I/O manager
filesystem provider
filesystem registry
filesystem interface for hypothetical backends
native runtime modules
sandbox / permissions framework
module-relative file I/O
package resolution changes
top-level await
TypeScript editor declaration discovery
```

The deferred TypeScript declaration/tooling problem is not silently solved inside M3. It remains a separate product/tooling concern.

---

## 12. How would the creators of Go do it?

This section is a design filter. It is not a claim that Robert Griesemer, Rob Pike, Ken Thompson, or the Go team reviewed Dou or would choose these exact API names.

### Documented Go principles and mechanisms

Relevant documented ideas include:

- Go deliberately favors a small number of orthogonal concepts over feature accumulation.
- Go's standard library provides direct path-based file operations such as `os.ReadFile` and `os.WriteFile`.
- Goroutines are the language's direct mechanism for concurrent work; they do not require an application-level worker framework before one is needed.
- Expected failures are represented explicitly as `error` values in Go.
- Package and API naming favors short names whose surrounding context removes unnecessary repetition.
- Go concurrency design emphasizes understandable ownership and explicit synchronization rather than hidden execution machinery.

Primary references:

- https://go.dev/doc/faq
- https://go.dev/doc/effective_go
- https://go.dev/talks/2015/simplicity-is-complicated.slide
- https://pkg.go.dev/os#ReadFile
- https://pkg.go.dev/os#WriteFile
- https://pkg.go.dev/unicode/utf8#Valid

### Dou inference

From those principles and the current M3 requirement, Dou derives:

```text
two current filesystem operations
        ↓
one small current namespace: dou.fs
        ↓
text-specific names: readText / writeText
        ↓
Go stdlib filesystem calls
        ↓
one goroutine per outstanding operation unless measurement later proves a problem
        ↓
existing Post / Ref / Unref
        ↓
Promise settlement only on the Goja owner
```

The API says `readText`, not generic `readFile`, because M3 returns text and should not pretend that arbitrary binary files are strings.

The API says `writeText`, not generic `writeFile`, for the same reason.

The namespace exists now because M3 has two operations in one current domain. It is not created in anticipation of a hypothetical large filesystem API.

Relative filesystem paths use the working directory because that is the direct host-process model. Dou does not make file I/O inherit M1 module-relative resolution merely because both concepts happen to contain paths.

M3 uses the existing async owner model instead of creating a scheduler, I/O runtime, or compatibility event loop.

### Complexity we avoid

A technically possible runtime could add:

```text
FileSystem interface
OSFileSystem implementation
FileSystemManager
IOTask
IOWorkerPool
operation registry
cancellation registry
file handles
stream abstraction
encoding registry
Node error translation
Node fs module
sync + callback + promise variants
virtual filesystem
permission framework
```

None is required to solve M3 completely.

M3 therefore rejects them.

### Important lifecycle inference

Go's ordinary path-based file calls do not expose a universal `context.Context` cancellation contract.

Dou must not claim to cancel an operating-system filesystem operation merely because its JavaScript Run failed.

The M3 requirement is instead:

```text
host syscall cancellation      not promised
runtime ownership cancellation required
```

A failed Run may detach from an outstanding filesystem operation, but that late host result must never regain access to Goja or contaminate another Run.

The SDD must derive the smallest correct mechanism for that boundary.

### Deviations

None from the Design Law are required by the M3 behavioral contract.

M3 deliberately uses direct Go/stdlib mechanisms rather than importing a Node/Bento-style filesystem architecture.

---

## 13. BDD review gates

M3 BDD is ready for acceptance only if review confirms all of the following:

```text
[ ] the milestone remains fundamental I/O, not filesystem compatibility
[ ] readText and writeText are sufficient to form a complete first I/O slice
[ ] UTF-8 text is an explicit public boundary
[ ] dou.fs has a current reason to exist
[ ] there is one native path for text read and write
[ ] relative filesystem paths use the process working directory
[ ] filesystem paths do not reuse module-resolution semantics
[ ] caller mistakes fail synchronously before host work
[ ] host filesystem failures reject Promises
[ ] blocking filesystem work does not execute on the Goja owner
[ ] Promise settlement remains owner-only
[ ] accepted healthy I/O owns runtime liveness
[ ] independent operations may overlap
[ ] Dou does not invent same-path serialization
[ ] fatal Run failure is not replaced by unrelated I/O completion
[ ] late completion from a failed Run cannot touch Goja
[ ] late completion from a failed Run cannot affect a later Run
[ ] M1 graph validation still precedes filesystem side effects
[ ] M2 owner / Post / Ref / Unref model remains authoritative
[ ] top-level await remains unchanged
[ ] execution remains self-contained
[ ] no new compatibility layer is implied
[ ] no speculative filesystem abstraction is introduced
[ ] BDD explicitly answers "How would the creators of Go do it?"
```

---

## 14. Required SDD questions after BDD acceptance

The M3 SDD must derive one concrete implementation and answer at least:

```text
1. How is dou.fs installed without creating a registry or native-module system?
2. How are primitive string arguments validated before lifecycle acquisition?
3. How is UTF-8 validity checked for readText?
4. Which Go stdlib calls implement readText and writeText?
5. How does each accepted operation acquire and release runtime liveness?
6. How does host work avoid all Goja access?
7. How does completion return to the owner?
8. How are Go filesystem errors converted into JavaScript Promise rejection?
9. How does a fatal Run detach from a filesystem operation that cannot be reliably cancelled?
10. How is the race between failed-run teardown and worker completion closed?
11. How is stale Post/completion prevented from affecting a later Run?
12. Does M3 require changing the current M2 runState/worker teardown model, and if so, what is the minimum change?
13. How are concurrent operations kept independent without a worker pool or per-path locks?
14. How are M0/M1/M2 regressions tested?
15. How does CI prove that M3 remains self-contained and Pure Go?
```

No M3 production code should be written until this BDD is reviewed and accepted and the subsequent SDD is reviewed and accepted.
