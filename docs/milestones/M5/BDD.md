# Dou — M5 Behavior-Driven Design

**Status:** Reviewed and accepted  
**Milestone:** M5  
**Objective:** Invocation context  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md) and [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

The canonical roadmap defines M5 as:

> **A Dou program can receive explicit configuration from the process that launches it.**

M0-M4 already allow Dou to execute composed TypeScript programs and interact asynchronously with the host, but a program still cannot receive ordinary invocation configuration without hard-coding it or placing it in a file.

M5 closes that gap with the smallest complete process-to-program configuration boundary:

```text
process invocation
      │
      ├── program arguments
      └── environment lookup
              ↓
             Dou
              ↓
         TypeScript program
```

M5 does not introduce another execution model, asynchronous mechanism, configuration framework, permission model, or Node compatibility surface.

---

## 2. Derived M5 contract

The M5 behavior is derived from the Thesis, Design Law, the existing runtime, and the direct process primitives available in Go.

```text
CLI form                         dou run <file.ts> [args...]
Program arguments                dou.args
Program-argument type            string[]
Arguments exposed                only values after <file.ts>
No program arguments             empty array
Environment namespace            dou.env
Environment lookup               dou.env.get(name)
Environment return               string | undefined
Unset variable                   undefined
Set-to-empty variable            ""
Environment enumeration          not provided
Environment mutation             not provided
Argument parsing                 not provided
Dotenv loading                   not provided
Node process compatibility       not provided
Permission filtering             not provided
Access model                     synchronous
New goroutine                    none
Promise                          none
Ref / Post / Unref               none
Public text model                valid UTF-8 host text ↔ ECMAScript string
Existing M0-M4 behavior          preserved
Canonical TypeScript declaration updated
```

M5 chooses one native path for each required capability:

```text
arguments     → dou.args
environment   → dou.env.get(name)
```

No alternative API is introduced.

---

## 3. Program arguments

```gherkin
Feature: Receive explicit program arguments
  As a TypeScript program
  I want the arguments supplied after my entry file
  So that invocation-specific values do not need to be hard-coded
```

### Scenario: no program arguments

```gherkin
Scenario: Run without additional arguments
  Given the process invokes `dou run main.ts`
  When `main.ts` reads `dou.args`
  Then `dou.args` is an empty JavaScript array
```

### Scenario: receive program arguments in order

```gherkin
Scenario: Run with multiple arguments
  Given the process invokes `dou run main.ts alpha 42 --verbose`
  When `main.ts` reads `dou.args`
  Then `dou.args` contains exactly `["alpha", "42", "--verbose"]`
  And the values preserve invocation order
```

### Scenario: runtime command structure is not exposed as program arguments

```gherkin
Scenario: Exclude Dou's own command arguments
  Given the process invokes `dou run main.ts alpha`
  When the program reads `dou.args`
  Then the array does not contain the Dou executable path
  And the array does not contain `run`
  And the array does not contain `main.ts`
  And the first program argument is `alpha`
```

The TypeScript program receives its arguments, not Dou's CLI implementation details.

### Scenario: arguments are strings, not parsed values

```gherkin
Scenario: Dou performs no application argument parsing
  Given the process invokes `dou run main.ts 42 true --port=8080`
  When the program reads `dou.args`
  Then every argument is exposed as a JavaScript string
  And Dou does not convert `42` to a number
  And Dou does not convert `true` to a boolean
  And Dou does not interpret `--port=8080`
```

Application-specific argument syntax remains application code.

### Scenario: program-side mutation does not mutate host invocation state

```gherkin
Scenario: JavaScript changes its argument array
  Given `dou.args` was created from the program invocation
  When JavaScript changes an element or the length of that array
  Then only the JavaScript array is changed
  And the host process argument storage is not modified by that JavaScript mutation
```

M5 does not introduce a mutable host argument API.

---

## 4. Environment lookup

```gherkin
Feature: Read named process environment configuration
  As a TypeScript program
  I want to read a named environment variable visible to the Dou process
  So that process configuration can be supplied without a file or compatibility API
```

### Scenario: read a present environment value

```gherkin
Scenario: Read a configured variable
  Given the Dou process environment contains `API_URL=https://example.test`
  When JavaScript evaluates `dou.env.get("API_URL")`
  Then the call returns `"https://example.test"`
```

### Scenario: read a process secret by name

```gherkin
Scenario: Read a secret variable already visible to the process
  Given the Dou process environment contains `AWS_SECRET_KEY=secret`
  When JavaScript evaluates `dou.env.get("AWS_SECRET_KEY")`
  Then the call returns `"secret"`
  And Dou does not require an additional permission grant
```

This is deliberate. A Dou program runs with the authority of the process that executes it. Named lookup is an API shape, not a security boundary.

### Scenario: distinguish unset from empty

```gherkin
Scenario: Variable is absent
  Given `DOU_MISSING` is not present in the process environment
  When JavaScript evaluates `dou.env.get("DOU_MISSING")`
  Then the call returns `undefined`
```

```gherkin
Scenario: Variable is explicitly empty
  Given the process environment contains `DOU_EMPTY=`
  When JavaScript evaluates `dou.env.get("DOU_EMPTY")`
  Then the call returns the empty string `""`
  And not `undefined`
```

M5 must preserve the distinction between an absent variable and a present empty value.

### Scenario: lookup is explicit

```gherkin
Scenario: Environment is not automatically copied into a global object
  Given the process contains environment variables
  When a Dou program starts
  Then those variables are not injected as top-level globals
  And the program reads a value by naming it through `dou.env.get`
```

This limits the API surface. It does not reduce the authority of the program.

### Scenario: environment enumeration is absent

```gherkin
Scenario: M5 exposes no environment enumeration API
  Given the M5 runtime surface
  Then Dou provides no native operation that returns the complete process environment
```

Environment enumeration is absent because M5 does not need it, not because named lookup is a permission mechanism.

### Scenario: environment mutation is absent

```gherkin
Scenario: M5 does not mutate process environment
  Given the M5 runtime surface
  Then there is no native `set`, `delete`, or equivalent environment mutation operation
```

M5 acquires configuration input. It does not create process-global configuration state management.

---

## 5. JavaScript-to-host text boundary

M5 configuration is text.

M3 already established that Dou does not silently replace malformed JavaScript Unicode while crossing a host text boundary. M5 preserves that rule rather than inventing another string contract.

### Scenario: environment name must be a primitive JavaScript string

```gherkin
Scenario: Reject invalid environment-name argument types
  When `dou.env.get` receives a missing value, non-string value, or boxed String object
  Then Dou throws a synchronous JavaScript TypeError
  And no host lookup occurs
```

### Scenario: reject ill-formed JavaScript Unicode in environment name

```gherkin
Scenario: Environment name contains an unpaired UTF-16 surrogate
  Given a primitive JavaScript string contains an unpaired surrogate
  When it is passed to `dou.env.get`
  Then Dou throws a synchronous RangeError
  And no host lookup occurs
```

### Scenario: valid Unicode environment value is preserved

```gherkin
Scenario: Read a valid Unicode environment value
  Given a named environment variable contains valid UTF-8 representing `道 — café`
  When JavaScript reads that variable
  Then Dou returns the equivalent JavaScript string without normalization
```

### Scenario: invalid host text is not silently repaired

```gherkin
Scenario: Access an environment value that is not valid UTF-8 on a host that permits such values
  Given the named process environment value contains bytes that are not valid UTF-8
  When JavaScript explicitly reads that value through `dou.env.get`
  Then Dou throws a synchronous JavaScript Error identifying invalid host text
  And Dou does not silently replace invalid bytes
```

### Scenario: invalid program argument text prevents execution

```gherkin
Scenario: A program argument cannot be represented as valid UTF-8 host text
  Given the host platform permits an invocation argument containing invalid UTF-8 bytes
  When Dou prepares the invocation context
  Then the Run fails before user TypeScript executes
  And Dou does not silently replace the invalid bytes
```

M5 does not define arbitrary process bytes. M6 is the canonical milestone for arbitrary binary data.

---

## 6. Synchronous access

Arguments and environment lookup do not require blocking I/O or concurrent host work.

```gherkin
Feature: Keep invocation context synchronous
```

### Scenario: argument access creates no asynchronous work

```gherkin
Scenario: Read dou.args
  When JavaScript reads `dou.args`
  Then no Promise is created
  And no goroutine is started for that access
  And runtime liveness is unchanged
```

### Scenario: environment lookup creates no asynchronous work

```gherkin
Scenario: Read a named environment variable
  When JavaScript calls `dou.env.get("NAME")`
  Then the result or synchronous exception is produced during that call
  And no Promise is created
  And no Ref, Post, or Unref operation is required
```

M5 must not route synchronous process metadata through the asynchronous host-work lifecycle merely for uniformity.

---

## 7. Composition with local modules

Invocation context belongs to the Run, not to an individual source module.

### Scenario: imported module sees the same program arguments

```gherkin
Scenario: Access arguments from a dependency
  Given an imported TypeScript module reads `dou.args`
  When the entry program is invoked with program arguments
  Then the imported module observes the same argument values as the entry module
```

### Scenario: imported module can read environment configuration

```gherkin
Scenario: Access environment from a dependency
  Given an imported TypeScript module calls `dou.env.get("API_URL")`
  Then it reads from the same process environment available to the entry module
```

M5 does not create module-local invocation contexts.

---

## 8. Existing runtime behavior remains unchanged

### Scenario: existing native capabilities remain available

```gherkin
Scenario: M5 extends rather than replaces the Dou namespace
  Given a running M5 program
  Then `dou.sleep` remains available
  And `dou.fs.readText` remains available
  And `dou.fs.writeText` remains available
  And `dou.args` is available
  And `dou.env.get` is available
```

### Scenario: existing programs need no source rewrite

```gherkin
Scenario: Run a valid M0-M4 program without program arguments or environment access
  Given source valid under the accepted M0-M4 contracts
  When it runs under M5
  Then its existing observable behavior remains valid
```

### Scenario: program validation still precedes execution

```gherkin
Scenario: Invalid module graph starts no user code
  Given a reachable module violates the Dou program contract
  When Dou is invoked with program arguments and environment configuration
  Then complete program validation fails before user TypeScript executes
```

M5 does not weaken the compile-before-execution boundary established by M1 and M4.

---

## 9. Canonical TypeScript declaration

M4 established that the runtime API and its TypeScript declaration are one public surface.

M5 therefore requires the canonical declaration to add exactly the new capability:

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

The exact declaration must match the implemented runtime surface.

M5 does not add Node `ProcessEnv`, DOM types, a configuration schema system, or generic index signatures that imply environment enumeration.

---

## 10. Process authority boundary

M5 follows the Thesis process-authority rule:

> **A Dou program is a normal user program with the authority of the process that executes it.**

M5 does not introduce a sandbox, permission filter, environment allowlist, capability grant, or reduced-authority boundary.

### What host capability does M5 expose?

```text
program arguments supplied to this Dou invocation
named environment values already visible to the Dou process
```

### Which authority does environment lookup use?

The authority of the Dou process itself.

If a variable is present in the process environment and TypeScript names it, Dou may return it.

```text
process has AWS_SECRET_KEY
        ↓
dou.env.get("AWS_SECRET_KEY")
        ↓
program receives the value
```

No additional Dou permission is required.

### Does named lookup reduce authority?

No.

`dou.env.get(name)` is the smallest API needed by M5. It is not a security boundary.

The absence of environment enumeration is likewise a scope decision, not a claim that the program is isolated from secrets.

### Does Dou widen OS authority?

No. Dou does not elevate the process or access environment data unavailable to it.

It exposes a native path for TypeScript to use authority the process already owns.

### Untrusted code

M5 does not make untrusted TypeScript safe to execute.

If a program should not be able to read process secrets, the launcher must run Dou in an externally restricted environment that does not contain those secrets or uses an appropriate OS/container/VM boundary.

---

## 11. Error model

M5 preserves the Dou error law:

```text
invalid JavaScript API usage     → synchronous JavaScript exception
invalid host text on access      → synchronous JavaScript Error
invalid invocation text          → Run/CLI error before user execution
broken internal invariant        → panic
```

M5 adds no Promise rejection path because it adds no asynchronous operation.

---

## 12. How would the creators of Go do it?

### Applicable documented evidence

- **Documented Go mechanism:** the standard `os` package exposes process arguments directly through `os.Args`.
- **Documented Go mechanism:** `os.LookupEnv` performs explicit lookup and distinguishes an unset variable from a variable set to the empty string.
- **Documented Go model:** a normal Go program executes with the authority of its operating-system process; `os.LookupEnv` does not add a second permission layer.
- **Dou Design Law:** prefer the simplest complete solution, standard Go primitives, explicit composition, and one obvious native path.

### Application to this behavior

The requirement is not “implement process APIs” or “build a sandbox.”

The requirement is only to let a TypeScript program receive ordinary invocation configuration.

The smallest complete Dou surface is therefore:

```text
dou.args
dou.env.get(name)
```

Arguments remain strings because Dou is not an application CLI parser.

Environment access is named lookup because M5 needs configuration retrieval, not environment enumeration or mutation.

Both operations are synchronous because the underlying process metadata requires no asynchronous host work.

### Dou inference

The Go standard-library mechanisms are implementation evidence, not APIs to copy mechanically.

From those mechanisms, the process-authority rule, and the Design Law, Dou infers that M5 should expose small direct primitives rather than a process, configuration, or permission framework.

Dou removes the runtime-specific CLI prefix from the argument list because `dou`, `run`, and the entry file describe how Dou launches the program, not the arguments of the TypeScript program itself.

Dou places both capabilities under its existing `dou` native namespace rather than introducing a Node-style `process` global.

### Complexity we avoid

M5 deliberately avoids:

```text
Process object
ProcessManager
InvocationContext interface
Environment provider
configuration registry
permission manager
environment allowlist
CLI parser
argument schema
mutable environment API
environment snapshot framework
dotenv loader
async wrapper around synchronous metadata
```

### Deviations

None.

---

## 13. Explicitly out of M5

- Node `process` compatibility;
- `process.argv`;
- environment enumeration;
- environment mutation;
- dotenv files;
- configuration files or configuration search rules;
- CLI flag parsing;
- option schemas;
- shell expansion;
- current-working-directory APIs;
- changing current working directory;
- process IDs or parent process information;
- user/home-directory APIs;
- signals;
- process event handlers;
- subprocess execution;
- explicit process exit API;
- stdin/stdout/stderr expansion;
- filesystem expansion;
- binary data;
- networking;
- HTTP;
- permissions, sandboxing, environment allowlists, or reduced-authority execution;
- async wrappers for arguments or environment access;
- new production dependency;
- new execution path.

Those capabilities belong to later roadmap decisions or remain outside the Initial Runtime scope.

---

## 14. Definition of Done

```text
[ ] `dou run <file.ts> [args...]` accepts zero or more program arguments
[ ] dou.args contains only program arguments after the entry file
[ ] dou.args preserves argument order
[ ] dou.args is empty when no program arguments are supplied
[ ] arguments remain strings and are not parsed by Dou
[ ] JavaScript mutation of dou.args does not mutate host argument storage
[ ] dou.env.get(name) reads an explicitly named environment value
[ ] dou.env.get can read any named variable present in the Dou process environment
[ ] no additional permission grant or environment allowlist is required
[ ] unset and set-to-empty environment values remain distinguishable
[ ] no environment enumeration API exists
[ ] no environment mutation API exists
[ ] environment names require primitive well-formed JavaScript strings
[ ] invalid environment-name argument types fail synchronously
[ ] ill-formed JavaScript Unicode is not silently repaired
[ ] invalid host environment text is not silently repaired
[ ] invalid host argument text cannot silently reach TypeScript
[ ] argument and environment access create no Promise, goroutine, Ref, Post, or Unref work
[ ] imported modules observe the same Run invocation context
[ ] existing M0-M4 behavior remains valid
[ ] complete program validation still precedes user execution
[ ] canonical `types/dou.d.ts` matches the M5 runtime surface
[ ] no Node process compatibility is introduced
[ ] no permission/sandbox framework is introduced
[ ] no dotenv/configuration/CLI parsing framework is introduced
[ ] no new production dependency is introduced
[ ] M5 process-authority behavior is documented and tested
[ ] all M0-M4 tests remain green
[ ] M5 behavior tests are green
```

---

## 15. Final M5 rule

> **Dou exposes the invocation values a program was given and lets it look up environment values already visible to its process. It does not become a process or permission framework.**

Compactly:

```text
M5
→ program arguments
→ named process-environment lookup
→ process authority
→ synchronous
→ explicit API
```
