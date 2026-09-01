# Dou — M5 Software Design Document

**Status:** Ready for human review  
**Milestone:** M5  
**Objective:** Invocation context  
**Behavioral contract:** [`BDD.md`](BDD.md) — Reviewed and accepted  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M5 implements the accepted invocation-context contract with the smallest direct extension of the existing CLI and runtime:

```text
process invocation
      │
      ├── args after <file.ts>
      │        ↓
      │     Runtime.Run
      │        ↓
      │     dou.args
      │
      └── process environment
               ↓
          os.LookupEnv
               ↓
         dou.env.get(name)
```

M5 adds no process abstraction, configuration framework, permission layer, environment snapshot, asynchronous mechanism, or production dependency.

The public surface becomes:

```text
dou
├── args
├── env
│   └── get(name)
├── sleep(milliseconds)
└── fs
    ├── readText(path)
    └── writeText(path, text)
```

---

## 2. Existing path before M5

The CLI currently accepts exactly:

```text
dou run <file.ts>
```

and follows:

```text
os.Args[1:]
    ↓
parseArgs
    ↓
filename
    ↓
module.Build(filename)
    ↓
runtime.New(stdout)
    ↓
Runtime.Run(program)
```

`runtime.New` creates one Goja VM and installs the native `console` and `dou` objects.

`installDou` currently installs:

```text
dou.sleep
dou.fs.readText
dou.fs.writeText
```

M3 already provides the reusable JavaScript-to-host text validator:

```go
primitiveUTF8String(value, api, subject)
```

which enforces:

```text
primitive JS string
      ↓
well-formed UTF-16
      ↓
Go UTF-8 string
```

M5 preserves all of those paths.

---

## 3. Derived technical decisions

```text
CLI usage                         dou run <file.ts> [args...]
CLI parser output                 filename + program argument slice
Program args owner                current Run
Runtime entry                     Run(program, programArgs)
Program-argument validation       utf8.ValidString before user execution
JavaScript representation         ordinary mutable JavaScript Array
Host argument mutation            none
Environment implementation        os.LookupEnv
Environment authority             Dou process environment
Environment allowlist             none
Permission filtering              none
Environment snapshot              none
Environment enumeration           none
Environment mutation              none
Environment-name validation       existing primitiveUTF8String
Environment-value validation      utf8.ValidString
Environment access                synchronous
Invalid env name                  synchronous TypeError / RangeError
Invalid env value                 synchronous JavaScript Error
Invalid program argument          Go error before user execution
New Promise                       none
New goroutine                     none
Ref / Post / Unref                unchanged and unused by M5
New production package            none
New production dependency         none
```

No alternative architecture remains open in this SDD.

---

## 4. CLI parsing

`cmd/dou/main.go` changes the usage string to:

```text
usage: dou run <file.ts> [args...]
```

`parseArgs` changes conceptually from:

```go
func parseArgs(args []string) (string, error)
```

to:

```go
func parseArgs(args []string) (filename string, programArgs []string, err error)
```

Parsing remains deliberately small:

```text
fewer than two CLI fields
    → usage error

first field != "run"
    → unknown command error

entry extension != .ts
    → source-file error

otherwise
    filename    = args[1]
    programArgs = args[2:]
```

Everything after the entry file is application data.

Therefore:

```bash
dou run main.ts alpha 42 --port=8080
```

becomes:

```text
filename     = main.ts
programArgs  = ["alpha", "42", "--port=8080"]
```

The CLI does not parse flags, numbers, booleans, key/value syntax, or `--` separators.

The previous test that rejects extra CLI arguments is replaced by M5 tests proving that extra values become program arguments.

---

## 5. Run-scoped ownership of program arguments

Program arguments belong to the invocation of a program, not to construction of the Goja runtime.

Therefore M5 changes:

```go
Runtime.Run(program)
```

to:

```go
Runtime.Run(program, programArgs)
```

and does **not** change `runtime.New(stdout)` into a constructor that owns invocation configuration.

Conceptually:

```text
Runtime
  owns VM / loop / native host surface

Run
  owns this program execution
  + this invocation's arguments
```

This keeps lifecycle ownership explicit.

M5 does not add:

```text
RuntimeOptions
RunOptions
InvocationContext
ProcessConfig
```

A `[]string` is sufficient for the one new Run-owned value.

---

## 6. Program-argument validation

Go strings can contain arbitrary bytes even when the operating system supplied those bytes as process arguments.

M5's public invocation model is text, so every program argument is validated with:

```go
utf8.ValidString(arg)
```

before any user TypeScript executes.

The check occurs at the beginning of `Runtime.Run`, before the owner executes modules.

Conceptually:

```text
programArgs
    ↓
validate every string as UTF-8
    ├── invalid → return Go error
    └── valid
          ↓
       compile / execute Run
```

The error identifies the argument position but does not print the invalid byte sequence.

Example shape:

```text
runtime: program argument 0 is not valid UTF-8
```

No replacement character is inserted and no binary interpretation is attempted.

M6 owns arbitrary binary data; M5 does not.

---

## 7. Installing `dou.args`

`dou.args` is an ordinary JavaScript Array containing ordinary JavaScript strings.

`installDou` installs an empty array as the initial native surface:

```text
dou.args = []
```

Before the first user module executes, `Runtime.Run` replaces that array with the current Run's argument array on the Goja owner.

Conceptually:

```text
[]string
   ↓
owner
   ↓
Goja string values
   ↓
new JavaScript Array
   ↓
dou.args
```

The runtime retains the concrete native `dou` object created by `installDou` so Run-scoped values can be installed directly without a registry or namespace lookup abstraction.

This adds one concrete field to `Runtime`:

```go
dou *goja.Object
```

That field is not a new architectural layer. It is direct ownership of the native object the runtime already creates.

### Mutation semantics

The JavaScript array is a separate container from the Go argument slice.

Therefore:

```ts
dou.args[0] = "changed"
dou.args.push("extra")
```

changes only JavaScript state.

M5 does not freeze the array and does not introduce a read-only proxy.

The accepted BDD deliberately permits local JavaScript mutation, and preventing it would add mechanism without protecting host state.

---

## 8. Installing `dou.env`

`installDou` creates one concrete `env` object:

```text
dou.env
└── get
```

Conceptually:

```go
env := r.vm.NewObject()
env.Set("get", r.envGet)

dou.Set("env", env)
```

No environment data is copied into the object.

There is no:

```text
env map
environment snapshot
environment allowlist
permission table
keys array
set function
delete function
```

The object contains one native function only.

---

## 9. `dou.env.get(name)`

The complete synchronous path is:

```text
TypeScript
    ↓
dou.env.get(name)
    ↓
primitiveUTF8String(name)
    ↓
os.LookupEnv(name)
    ├── absent
    │     ↓
    │  undefined
    │
    └── present
          ↓
     utf8.ValidString(value)
          ├── invalid → throw JavaScript Error
          └── valid   → JavaScript string
```

The implementation calls `os.LookupEnv` directly for every lookup.

There is no permission check before `os.LookupEnv`.

If the named variable is present in the Dou process environment, the program can read it. This includes secrets such as `AWS_SECRET_KEY` if they were provided to or inherited by the Dou process.

M5 does not snapshot the process environment at startup.

This is the simplest complete implementation because:

- the accepted API is named lookup;
- the Thesis defines the process as the authority boundary;
- Go already provides named lookup;
- Dou exposes no environment mutation API;
- no permission layer, cache, or snapshot is needed for correctness.

The unset/empty distinction comes directly from the boolean returned by `os.LookupEnv`:

```text
(_, false)  → undefined
("", true) → ""
(value,true)→ value
```

---

## 10. Reuse of the M3 string boundary

M5 does not create another JavaScript string validator.

Environment names use the existing:

```go
primitiveUTF8String(value, "dou.env.get", "name")
```

Therefore the already-established behavior remains:

```text
missing / number / object / boxed String
    → synchronous TypeError

primitive string with unpaired surrogate
    → synchronous RangeError

valid primitive string
    → host lookup
```

Environment values travel in the other direction, host to JavaScript.

They are validated with `utf8.ValidString` before conversion to a JavaScript string.

An invalid host value causes a normal JavaScript `Error` to be thrown synchronously.

The diagnostic identifies the lookup and variable name but does not include the environment value, so malformed configuration is not echoed accidentally.

Example shape:

```text
dou.env.get "API_KEY": value is not valid UTF-8
```

---

## 11. Error model

M5 adds no new error category.

```text
invalid CLI structure
    → Go error printed by CLI

invalid program-argument host text
    → Go error from Runtime.Run before user execution

invalid JS argument to dou.env.get
    → synchronous TypeError / RangeError

invalid host environment value
    → synchronous JavaScript Error

unexpected native installation failure
    → Go error

broken internal invariant
    → panic
```

No M5 error becomes a Promise rejection because M5 performs no asynchronous operation.

---

## 12. Runtime lifecycle

M5 does not alter the async lifecycle.

No M5 path calls:

```text
Ref
Post
Unref
```

No M5 path starts a goroutine.

The existing lifecycle remains:

```text
Run
  ↓
owner loop
  ↓
TypeScript execution
  ↓
existing M2/M3 host work if requested
  ↓
Run completion
```

Invocation context is installed/read synchronously around that model.

There is no second scheduler, event source, worker type, or completion path.

---

## 13. Complete execution path after M5

The CLI path becomes:

```text
os.Args[1:]
    ↓
parseArgs
    ↓
filename + programArgs
    ↓
module.Build(filename)
    ↓
runtime.New(stdout)
    ↓
Runtime.Run(program, programArgs)
    ↓
validate programArgs UTF-8
    ↓
compile complete internal program
    ↓
owner starts
    ↓
install current dou.args
    ↓
execute modules dependency-first
    ↓
user code may read:
  dou.args
  dou.env.get(name)
  dou.sleep(...)
  dou.fs.*
```

Complete module-graph validation still occurs in `module.Build` before `runtime.New` and `Runtime.Run`, so invalid program structure still starts no user code or host capability.

---

## 14. Canonical TypeScript declaration

`types/dou.d.ts` changes from:

```ts
declare var dou: {
  sleep(milliseconds: number): Promise<void>
  fs: {
    readText(path: string): Promise<string>
    writeText(path: string, text: string): Promise<void>
  }
}
```

to:

```ts
declare var dou: {
  args: string[]
  env: {
    get(name: string): string | undefined
  }
  sleep(milliseconds: number): Promise<void>
  fs: {
    readText(path: string): Promise<string>
    writeText(path: string, text: string): Promise<void>
  }
}
```

No declaration generator, schema, Node type, DOM type, environment index signature, or permission type is added.

The declaration remains a small hand-written product contract because the native surface is still small.

---

## 15. File-level design

Production changes:

```text
cmd/dou/main.go
  - accept arguments after entry file
  - return filename + programArgs from parseArgs
  - call Runtime.Run(program, programArgs)

internal/runtime/runtime.go
  - retain concrete native dou object
  - change Run to receive programArgs
  - validate program argument UTF-8
  - install current Run arguments on owner before modules execute

internal/runtime/dou.go
  - install initial dou.args
  - install dou.env.get
  - retain the concrete dou object on Runtime

internal/runtime/invocation.go
  - program-argument validation
  - owner-side dou.args installation
  - direct dou.env.get → os.LookupEnv implementation

types/dou.d.ts
  - add args and env.get declarations
```

Tests:

```text
cmd/dou/main_test.go
  - existing CLI behavior remains
  - extra values become program arguments instead of an error

cmd/dou/m5_test.go
  - end-to-end argument and environment behavior

internal/runtime/m5_test.go
  - args surface, order, mutation isolation
  - environment present/unset/empty behavior
  - process secret is readable by name
  - type and Unicode errors
  - invalid program argument UTF-8
  - synchronous behavior
  - absence of env enumeration/mutation
  - absence of permission filtering
  - module-shared invocation context

internal/runtime/m5_linux_test.go
  - invalid UTF-8 environment value when the host permits it

types/dou_test.go
  - canonical declaration matches M5 surface
```

A new source file inside `internal/runtime` is code organization, not a new package or abstraction.

---

## 16. Required tests

### CLI

```text
dou run main.ts
    → dou.args = []

dou run main.ts alpha 42 --verbose
    → dou.args = ["alpha", "42", "--verbose"]

unknown command
    → existing failure preserved

non-.ts entry
    → existing failure preserved
```

### Arguments

```text
order preserved
all values remain strings
JS array mutation does not mutate Go argument storage
invalid UTF-8 argument fails before user code
imported modules see the same argument values
```

### Environment

```text
present variable       → string
process secret by name → string, with no additional permission grant
unset variable         → undefined
set empty variable     → ""
valid Unicode value    → preserved
non-string name        → synchronous TypeError
boxed String name      → synchronous TypeError
unpaired surrogate     → synchronous RangeError
invalid UTF-8 value    → synchronous JavaScript Error
get is present
set/delete/all/keys are absent
no environment allowlist exists
```

### Lifecycle

```text
no Promise required for env lookup
no Promise required for args
ordinary Run exits when no async work exists
M2/M3 async behavior remains unchanged
```

### Contract

```text
types/dou.d.ts contains exact M5 API
existing M0-M4 tests remain green
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

---

## 17. Process authority design

The Thesis defines the authority model:

> **A Dou program is a normal user program with the authority of the process that executes it.**

M5 implements that model directly.

### Environment authority

```text
Dou process environment
          ↓
   os.LookupEnv(name)
          ↓
    TypeScript program
```

There is no intermediate permission decision.

If the Dou process contains:

```text
AWS_SECRET_KEY=secret
```

then:

```ts
dou.env.get("AWS_SECRET_KEY")
```

returns:

```text
"secret"
```

This is intended behavior, not an authority leak relative to the Dou model.

### Named lookup is not a sandbox

The absence of `env.keys()` or enumeration keeps M5 small. It does not protect environment values from a program that knows their names.

M5 does not add:

```text
permission manager
environment allowlist
capability grant
--allow-env
reduced-authority Run
sandbox
```

### Untrusted code

M5 does not make untrusted TypeScript safe to execute.

If code must not access the launching user's secrets, Dou must be executed under an external authority boundary that does not possess those secrets, such as a restricted OS account, container, VM, or other appropriate isolation mechanism.

### Diagnostic handling

Environment values are not included in invalid-UTF-8 diagnostics. This is ordinary diagnostic hygiene, not a permission boundary.

---

## 18. Performance and resource cost

M5 adds no background work.

At Run start:

```text
O(number of program arguments)
UTF-8 validation
+
one JavaScript array allocation
+
one JavaScript string value per argument
```

Each environment lookup performs:

```text
validate name
+
os.LookupEnv
+
validate returned value when present
+
convert one string to Goja
```

There is:

```text
no environment snapshot
no environment map copy
no allowlist
no permission check
no cache
no goroutine
no channel
no mutex
no Promise
no Ref/Post/Unref
```

---

## 19. How would the creators of Go do it?

### Technically possible solution

M5 could introduce:

```text
Process object
InvocationContext struct exposed throughout runtime
Environment interface
EnvironmentProvider
startup environment snapshot
permission manager
environment allowlist
CLI parsing framework
configuration schema
async Process API
```

All of those can be made to work.

None is required by the accepted behavior or the Thesis authority model.

### Go-aligned solution

Use the concrete process primitives already provided by Go:

```text
CLI []string
os.LookupEnv
unicode/utf8
```

Pass the one Run-owned value directly to `Runtime.Run`.

Expose the one environment operation directly from the existing native `dou` namespace.

Let that operation use the environment authority already possessed by the process.

Reuse the existing string boundary instead of inventing another conversion layer.

### Dou decision

```text
CLI args after entry
      ↓
Runtime.Run(program, []string)
      ↓
dou.args

TypeScript name
      ↓
dou.env.get
      ↓
os.LookupEnv
      ↓
string | undefined
```

M5 remains synchronous, concrete, and process-authority preserving.

### What we are deliberately NOT building

```text
process global
process.argv compatibility
InvocationContext abstraction
environment snapshot
environment enumeration
environment mutation
environment permission filtering
dotenv
CLI parser
configuration framework
async invocation API
new package
new dependency
```

### Evidence

- **Documented Go mechanism:** `os.Args` exposes command-line arguments as `[]string`.
- **Documented Go mechanism:** `os.LookupEnv` performs named environment lookup and distinguishes absence from an explicitly empty value.
- **Documented Go model:** ordinary Go code uses the authority of its operating-system process; `os.LookupEnv` has no runtime permission layer.
- **Existing Dou mechanism:** M3 already owns the strict JavaScript/host Unicode boundary through `primitiveUTF8String` and UTF-8 validation.
- **Dou inference:** direct Run arguments plus direct named lookup are sufficient to implement M5 without a process, configuration, or permission abstraction.

### Deviations and justification

- None.

---

## 20. Explicitly out of M5 implementation

M5 implementation must not add:

- a `process` global;
- `process.argv`;
- environment enumeration;
- environment mutation;
- environment snapshot/caching;
- environment allowlists or permission filtering;
- dotenv loading;
- CLI flag parsing;
- config-file discovery;
- cwd/chdir APIs;
- process metadata APIs;
- signals;
- subprocesses;
- explicit exit API;
- stdin/stdout/stderr expansion;
- filesystem expansion;
- binary data;
- networking or HTTP;
- permission/sandbox framework;
- Promise wrappers;
- goroutines for invocation access;
- `Ref`, `Post`, or `Unref` usage for invocation access;
- new production dependency;
- new production package;
- generic process/configuration interfaces.

---

## 21. Implementation Definition of Done

```text
[ ] CLI accepts dou run <file.ts> [args...]
[ ] parseArgs separates entry filename from program arguments
[ ] Runtime.Run owns the program-argument input for that Run
[ ] invalid UTF-8 program arguments fail before user TypeScript executes
[ ] dou.args is installed on the Goja owner before modules execute
[ ] dou.args is an ordinary mutable JavaScript array
[ ] JavaScript mutation cannot mutate Go host argument storage
[ ] dou.env contains only get
[ ] dou.env.get uses os.LookupEnv directly
[ ] dou.env.get can read any named variable present in the Dou process environment
[ ] no additional permission grant or environment allowlist exists
[ ] unset and empty environment values remain distinct
[ ] environment names reuse primitiveUTF8String
[ ] environment values are checked with utf8.ValidString
[ ] invalid host environment text throws a synchronous JavaScript Error
[ ] malformed environment values are not echoed in diagnostics
[ ] no invocation operation creates Promise/goroutine/liveness work
[ ] imported modules observe the same Run context
[ ] types/dou.d.ts exactly matches the runtime surface
[ ] no process/config/env/permission abstraction is introduced
[ ] no new production dependency is introduced
[ ] all M0-M4 tests remain green
[ ] M5 tests are green
[ ] go test ./... passes
[ ] go test -race ./... passes
[ ] CGO_ENABLED=0 go build ./cmd/dou passes
```

---

## 22. Final technical rule

> **Invocation configuration is ordinary Run input under the authority of the process, not a process or permission framework. Arguments are installed once for the Run; environment values are looked up directly when requested.**

Compactly:

```text
args
→ []string
→ validate UTF-8
→ owner
→ JavaScript Array

env
→ explicit name
→ existing string boundary
→ os.LookupEnv
→ process authority
→ string | undefined
```

**One runtime. One way.**
