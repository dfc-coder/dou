# Dou — M1 BDD

**Status:** Proposed for review  
**Milestone:** M1  
**Capability:** Program composition through native modules  
**Governed by:** [`../../DESIGN-LAW.md`](../../DESIGN-LAW.md)  
**Derived from:** [`../../THESIS.md`](../../THESIS.md)  
**Principle:** One runtime. One way.

## 1. Objective

M1 must prove the next thesis statement:

> Dou can execute a TypeScript program composed of more than one module.

M1 is about **composition**, not package management and not Node compatibility.

The smallest useful program should become:

```text
main.ts
  │
  └── imports ./math.ts
```

For example:

```ts
// math.ts
export function add(a: number, b: number) {
  return a + b
}
```

```ts
// main.ts
import { add } from "./math.ts"

console.log(add(20, 22))
```

Running:

```bash
dou run main.ts
```

must print:

```text
42
```

M1 does not change the top-level command. Program composition must fit naturally behind the existing `dou run <file.ts>` path.

---

## 2. Behavioral contract

M1 proposes one deliberately small native module model:

```text
module unit             one local .ts file
module dependency       static import
module path             explicit relative .ts path
runtime exports         named exports
runtime imports         named imports + explicit side-effect imports
module identity         normalized resolved file path
initialization          dependency before importer
initialization count    once per dou run
cycles                   rejected
entrypoint               unchanged: dou run <file.ts>
```

The following are deliberately outside the M1 native path:

```text
bare package specifiers
node_modules
package.json
CommonJS
absolute import paths
URL imports
HTTP imports
extension guessing
index.ts guessing
path aliases
import maps
resolver plugins
bundling
re-exports
default exports
namespace imports
dynamic import()
top-level await
mutable runtime exports
package installation
semantic TypeScript type checking
```

This is a proposed contract and remains subject to human review before SDD work begins.

---

# Feature 1 — Run a program composed of local TypeScript modules

```gherkin
Feature: Local TypeScript modules
  As a TypeScript developer
  I want one TypeScript file to import another TypeScript file
  So that a Dou program can be composed from small units
```

### Scenario: import a function from another module

```gherkin
Scenario: Run two TypeScript modules
  Given a file "math.ts" containing:
    """
    export function add(a: number, b: number) {
      return a + b
    }
    """
  And a file "main.ts" containing:
    """
    import { add } from "./math.ts"
    console.log(add(20, 22))
    """
  When I execute "dou run main.ts"
  Then the process exits with status 0
  And stdout is:
    """
    42
    """
  And stderr is empty
```

---

# Feature 2 — Imports are explicit and relative

```gherkin
Feature: Explicit module paths
  As a Dou developer
  I want imports to identify their source file explicitly
  So that dependency resolution is visible in source code
```

### Scenario: accept an explicit relative TypeScript path

```gherkin
Scenario: Import with an explicit .ts path
  Given "main.ts" imports "./lib/math.ts"
  And "lib/math.ts" exists
  When Dou resolves the module graph
  Then "./lib/math.ts" resolves relative to "main.ts"
```

### Scenario: resolve relative to the importing module

```gherkin
Scenario: Nested module resolves its own dependency
  Given "main.ts" imports "./feature/service.ts"
  And "feature/service.ts" imports "../shared/value.ts"
  And all referenced files exist
  When Dou resolves the module graph
  Then "../shared/value.ts" is resolved relative to "feature/service.ts"
  And not relative to "main.ts"
```

### Scenario: reject extension guessing

```gherkin
Scenario: Reject an import without .ts
  Given "math.ts" exists
  And "main.ts" imports "./math"
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr explains that native M1 imports require an explicit ".ts" path
```

### Scenario: reject a bare specifier

```gherkin
Scenario: Reject a package-style import
  Given "main.ts" contains:
    """
    import { value } from "some-package"
    """
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr identifies "some-package" as an unsupported module specifier
```

### Scenario: reject an absolute path

```gherkin
Scenario: Reject an absolute module path
  Given "main.ts" imports an absolute filesystem path
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr explains that M1 module imports must be relative
```

---

# Feature 3 — Named runtime exports

```gherkin
Feature: Named exports
  As a module author
  I want modules to expose explicitly named runtime values
  So that module boundaries remain obvious
```

### Scenario: export a function

```gherkin
Scenario: Import an exported function
  Given "math.ts" contains:
    """
    export function double(value: number) {
      return value * 2
    }
    """
  And "main.ts" imports "double" from "./math.ts"
  When I execute "dou run main.ts"
  Then the imported function is callable
```

### Scenario: export a constant

```gherkin
Scenario: Import an exported constant
  Given "config.ts" contains:
    """
    export const port = 8080
    """
  And "main.ts" imports "port" from "./config.ts"
  When I execute "dou run main.ts"
  Then the imported value is 8080
```

### Scenario: export a class

```gherkin
Scenario: Import an exported class
  Given "user.ts" exports a class named "User"
  And "main.ts" imports "User" from "./user.ts"
  When I execute "dou run main.ts"
  Then "main.ts" can construct the imported class
```

### Scenario: import with an alias

```gherkin
Scenario: Alias a named import
  Given "math.ts" exports a function named "add"
  And "main.ts" contains:
    """
    import { add as sum } from "./math.ts"
    console.log(sum(1, 2))
    """
  When I execute "dou run main.ts"
  Then stdout is:
    """
    3
    """
```

### Scenario: reject a missing export

```gherkin
Scenario: Import a name that the module does not export
  Given "math.ts" exports only "add"
  And "main.ts" imports "subtract" from "./math.ts"
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr identifies "subtract"
  And stderr identifies "math.ts"
  And the body of "main.ts" is not executed
```

---

# Feature 4 — Deliberately small export surface

```gherkin
Feature: Small native module surface
  As a Dou maintainer
  I want M1 to support only the minimum runtime export forms needed for useful composition
  So that module semantics remain small and predictable
```

### Scenario: reject default export

```gherkin
Scenario: Default export is outside M1
  Given a module contains `export default ...`
  When Dou resolves or transforms the M1 module graph
  Then the program fails with a clear unsupported-feature error
```

### Scenario: reject mutable runtime export

```gherkin
Scenario: Mutable exported binding is outside M1
  Given a module contains `export let counter = 0`
  When Dou resolves or transforms the M1 module graph
  Then the program fails with a clear unsupported-feature error
```

### Scenario: reject re-export

```gherkin
Scenario: Re-export is outside M1
  Given a module contains `export { value } from "./other.ts"`
  When Dou resolves or transforms the M1 module graph
  Then the program fails with a clear unsupported-feature error
```

M1's runtime module contract is intentionally centered on stable named values such as functions, classes, and constants. TypeScript-only declarations may still be erased by the frontend, but M1 does not add semantic type checking or a runtime type-export model.

---

# Feature 5 — Explicit side-effect imports

```gherkin
Feature: Side-effect module import
  As a developer
  I want to explicitly execute a module for initialization
  So that side effects are visible in the dependency graph
```

### Scenario: execute a side-effect module

```gherkin
Scenario: Import a module only for its side effect
  Given "setup.ts" contains:
    """
    console.log("setup")
    """
  And "main.ts" contains:
    """
    import "./setup.ts"
    console.log("main")
    """
  When I execute "dou run main.ts"
  Then stdout is:
    """
    setup
    main
    """
```

A side-effect import must still use the same explicit relative `.ts` path rules as every other M1 import.

---

# Feature 6 — Resolve the complete static graph before execution

```gherkin
Feature: Validate dependencies before running user code
  As a developer
  I want module graph failures reported before module bodies execute
  So that a broken dependency does not leave a partially executed program
```

### Scenario: deep missing dependency prevents all execution

```gherkin
Scenario: Missing transitive dependency fails before side effects
  Given "main.ts" imports "./a.ts"
  And "a.ts" contains:
    """
    console.log("a")
    import { value } from "./missing.ts"
    """
  And "missing.ts" does not exist
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stdout is empty
  And stderr identifies "a.ts"
  And stderr identifies "./missing.ts"
```

### Scenario: invalid dependency syntax prevents all execution

```gherkin
Scenario: Syntax error in a transitive module fails before execution
  Given the static module graph contains a TypeScript syntax error in "deep.ts"
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stdout is empty
  And stderr identifies "deep.ts"
```

The complete static runtime dependency graph must therefore be resolvable and transformable before the first user module body begins execution.

---

# Feature 7 — Dependencies initialize before importers

```gherkin
Feature: Deterministic module initialization
  As a developer
  I want imported modules initialized before the code that imports them
  So that execution order follows the dependency graph
```

### Scenario: dependency runs before importer

```gherkin
Scenario: Initialize dependency first
  Given "dep.ts" contains `console.log("dep")`
  And "main.ts" imports "./dep.ts" and then logs "main"
  When I execute "dou run main.ts"
  Then stdout is:
    """
    dep
    main
    """
```

### Scenario: nested dependencies run from leaves toward the entrypoint

```gherkin
Scenario: Initialize a dependency chain
  Given "main.ts" imports "./a.ts"
  And "a.ts" imports "./b.ts"
  And each module logs its own name when initialized
  When I execute "dou run main.ts"
  Then stdout is:
    """
    b
    a
    main
    """
```

---

# Feature 8 — A module initializes once

```gherkin
Feature: Single initialization per module
  As a developer
  I want one source module initialized once per program execution
  So that shared dependencies do not repeat their side effects
```

### Scenario: diamond dependency executes shared module once

```gherkin
Scenario: Shared dependency is initialized once
  Given "main.ts" imports "./left.ts" and "./right.ts"
  And both "left.ts" and "right.ts" import "./shared.ts"
  And "shared.ts" logs "shared" when initialized
  When I execute "dou run main.ts"
  Then "shared" appears exactly once in stdout
```

### Scenario: normalized paths identify one module

```gherkin
Scenario: Equivalent normalized paths refer to one module
  Given one importer references "./shared.ts"
  And another importer references "./dir/../shared.ts"
  When both imports resolve to the same normalized source file
  Then that source module is initialized exactly once
```

M1 does not define symlink identity semantics. Filesystem symlink behavior is outside this milestone unless the SDD proves it must be specified for correctness.

---

# Feature 9 — Import cycles are rejected

```gherkin
Feature: Acyclic dependency graph
  As a developer
  I want module cycles rejected explicitly
  So that initialization order remains simple and deterministic
```

### Scenario: direct cycle

```gherkin
Scenario: Reject a direct import cycle
  Given "a.ts" imports "./b.ts"
  And "b.ts" imports "./a.ts"
  When I execute "dou run a.ts"
  Then the process exits with a non-zero status
  And stderr explains that an import cycle is not allowed
  And stderr identifies the cycle path
  And no module body is executed
```

### Scenario: indirect cycle

```gherkin
Scenario: Reject an indirect import cycle
  Given "a.ts" imports "./b.ts"
  And "b.ts" imports "./c.ts"
  And "c.ts" imports "./a.ts"
  When I execute "dou run a.ts"
  Then the process exits with a non-zero status
  And stderr identifies "a.ts", "b.ts", and "c.ts" as part of the cycle
  And no module body is executed
```

M1 deliberately does not adopt JavaScript ESM cycle semantics.

---

# Feature 10 — Module errors carry source context

```gherkin
Feature: Module diagnostics
  As a developer
  I want dependency failures to identify the relevant source files
  So that module graph errors are actionable
```

### Scenario: missing module identifies importer and specifier

```gherkin
Scenario: Report a missing local module
  Given "feature/service.ts" imports "../missing.ts"
  And the referenced file does not exist
  When I execute a program that reaches "feature/service.ts"
  Then stderr identifies "feature/service.ts"
  And stderr identifies "../missing.ts"
```

### Scenario: dependency runtime exception keeps dependency filename

```gherkin
Scenario: Report runtime exception from dependency
  Given "dep.ts" contains `throw new Error("boom")`
  And "main.ts" imports "./dep.ts"
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr contains "boom"
  And stderr identifies "dep.ts"
```

### Scenario: importer body does not run after dependency initialization failure

```gherkin
Scenario: Stop initialization after dependency failure
  Given "dep.ts" throws during initialization
  And "main.ts" imports "./dep.ts" and then logs "main"
  When I execute "dou run main.ts"
  Then stdout does not contain "main"
```

---

# Feature 11 — Static modules only

```gherkin
Feature: Static dependency graph
  As a Dou maintainer
  I want M1 dependencies knowable before execution
  So that the complete graph can be validated deterministically
```

### Scenario: reject dynamic import

```gherkin
Scenario: Dynamic import is outside M1
  Given "main.ts" contains `await import("./feature.ts")`
  When Dou processes the module graph
  Then the program fails with a clear unsupported-feature error
```

### Scenario: reject top-level await

```gherkin
Scenario: Top-level await is outside M1
  Given a module uses top-level await
  When Dou processes the M1 program
  Then the program fails with a clear unsupported-feature error
```

M1 does not introduce a second async model while its purpose is module composition.

---

# Feature 12 — JavaScript remains an internal representation

```gherkin
Feature: In-memory module execution
  As a Dou user
  I want module handling to remain inside Dou
  So that generated JavaScript does not become part of my workflow
```

### Scenario: do not create JavaScript module files

```gherkin
Scenario: Execute a multi-module program without generated files
  Given "main.ts" imports several local TypeScript modules
  When I execute "dou run main.ts"
  Then the program executes without requiring precompiled JavaScript files
  And Dou does not write generated JavaScript modules to disk
  And Dou does not write a generated JavaScript bundle to disk
```

M1 may build an internal dependency graph and internal executable representations. That does not make bundling part of the user model.

---

# Feature 13 — No external package system

```gherkin
Feature: Local composition without package management
  As a Dou user
  I want local modules to work without Node package infrastructure
  So that M1 remains a runtime composition milestone
```

### Scenario: no package.json required

```gherkin
Scenario: Run modules without package metadata
  Given a directory contains only local `.ts` files
  And no `package.json` exists
  When I execute "dou run main.ts"
  Then local M1 imports can execute successfully
```

### Scenario: no node_modules lookup

```gherkin
Scenario: Do not search node_modules
  Given "main.ts" imports the bare specifier "example"
  And a matching package exists under "node_modules"
  When I execute "dou run main.ts"
  Then Dou still rejects the bare specifier
  And Dou does not load the package from "node_modules"
```

### Scenario: no network module lookup

```gherkin
Scenario: Do not fetch a module
  Given "main.ts" refers to an HTTP or HTTPS module URL
  When I execute "dou run main.ts"
  Then Dou rejects the module specifier
  And no network lookup is required to resolve the program
```

---

# Feature 14 — M0 single-file behavior remains unchanged

```gherkin
Feature: Preserve the M0 path
  As an existing Dou user
  I want a single-file program to continue to work
  So that modules extend composition without creating a second execution path
```

### Scenario: run a file with no imports

```gherkin
Scenario: Execute an M0-style program under M1
  Given "main.ts" contains no imports or exports
  When I execute "dou run main.ts"
  Then the program behaves the same as it did in M0
```

The entrypoint path remains:

```text
dou run <file.ts>
```

M1 must not introduce a separate `dou module`, `dou package`, or `dou run-module` command.

---

# Feature 15 — Module execution still respects the single Goja owner

```gherkin
Feature: Module execution uses the existing runtime ownership model
  As the Dou runtime
  I want every module body to execute through the same Goja owner
  So that composition does not create a second VM ownership model
```

### Scenario: all modules execute on the runtime owner

```gherkin
Scenario: Execute the module graph through one owner
  Given a program contains multiple TypeScript modules
  When Dou initializes and executes those modules
  Then all interactions with the program's Goja runtime occur through the same logical owner
  And module loading does not create worker goroutines that access Goja directly
```

M1 is allowed to perform pure Go filesystem and graph work outside Goja only if the SDD can preserve the existing ownership law clearly. The observable contract is that module composition must not weaken M0's single-owner rule.

---

## 18. What M1 DOES build

```text
native local TypeScript module composition
static dependency graph
explicit relative .ts import paths
named runtime imports
named stable runtime exports
explicit side-effect imports
nested local dependencies
normalized module identity
dependency-before-importer initialization
initialize-once semantics
cycle detection and rejection
module-aware diagnostics
pre-execution graph validation
same dou run entrypoint
same single Goja owner
```

---

## 19. What M1 does NOT build

```text
Node resolution
CommonJS
node_modules
package.json semantics
package manager
remote modules
URL modules
import maps
path aliases
absolute imports
extension guessing
index file guessing
default exports
namespace imports
re-exports
mutable exported bindings
dynamic import()
top-level await
bundling as a user-visible feature
multiple engines
multiple Goja owners
semantic TypeScript type checking
public async host APIs
filesystem API exposed to TypeScript
HTTP/network APIs
```

These exclusions are part of the milestone boundary, not a claim that Dou can never support any of them.

---

## 20. How would the creators of Go do it?

### Documented Go principles

The following are documented Go behaviors or design motivations relevant to M1:

- Go programs are constructed from packages, and import declarations explicitly state dependency relationships. See the [Go specification — Import declarations](https://go.dev/ref/spec#Import_declarations).
- Go's tooling was designed so dependencies can be determined from source rather than from a separate build script. See [About the go command](https://go.dev/doc/articles/go_command).
- Imported packages are initialized before importing packages and are initialized only once. See the [Go specification — Program initialization and execution](https://go.dev/ref/spec#Program_initialization_and_execution).
- Direct or indirect import cycles are illegal in Go. See the [Go specification — Import declarations](https://go.dev/ref/spec#Import_declarations).
- Go projects organize code through packages with explicit import paths rather than hidden source discovery. See [How to Write Go Code](https://go.dev/doc/code) and [Organizing a Go module](https://go.dev/doc/modules/layout).
- Expected failures should remain explicit error values rather than hidden control flow. See Rob Pike's [Errors are values](https://go.dev/blog/errors-are-values).

### Design inference for Dou

Dou is not Go and TypeScript files are not Go packages. The following are therefore design inferences, not claims about what the Go team would literally implement:

1. **Dependencies should be visible in source.** M1 uses static imports only.
2. **Resolution should have one obvious path.** A native M1 module is a relative explicit `.ts` file path.
3. **The complete dependency graph should be known before user code runs.** Dou resolves and transforms the static graph before initialization.
4. **Initialization should follow dependencies.** Dependencies initialize before importers.
5. **A dependency should initialize once.** One normalized source identity corresponds to one module instance per `dou run`.
6. **Cycles should fail rather than require sophisticated partial-initialization semantics.** M1 rejects import cycles.
7. **Exports should be explicit.** M1 begins with named stable runtime exports rather than default exports, wildcard re-exports, or mutable live-binding semantics.
8. **Package management is a separate problem.** Local composition does not require `package.json`, `node_modules`, a registry, or a resolver abstraction.
9. **Composition must reuse the runtime already built.** Modules execute through the same Goja runtime and owner rather than introducing an alternative execution path.

### Complexity we deliberately avoid

M1 does not add:

```text
ModuleResolver interface
ResolverFactory
plugin resolver chain
Node compatibility layer
package registry
package manifest
bundler pipeline
ESM live-binding engine
cycle-aware partial initialization
second runtime owner
second execution command
```

The milestone introduces only enough mechanism to turn a single-file runtime into a composable local-program runtime.

### Deviations

The main deliberate difference from Go is the unit of composition. Go composes packages, commonly backed by directories containing multiple files. M1 composes TypeScript **files** because Dou's existing source model is file-oriented and changing that unit would introduce a second problem unrelated to the milestone objective.

This is an inference for Dou, not an attempt to reproduce Go packages literally.

---

## 21. Questions that MUST be settled during BDD review

Before this BDD can move from `Proposed for review` to `Accepted`, human review must explicitly accept or change these behavioral decisions:

```text
[ ] modules are local .ts files
[ ] native imports must be explicit relative paths ending in .ts
[ ] only static imports belong to M1
[ ] named imports are supported
[ ] import aliases are supported
[ ] explicit side-effect imports are supported
[ ] default exports are excluded
[ ] namespace imports are excluded
[ ] re-exports are excluded
[ ] runtime exported bindings are stable, not mutable live bindings
[ ] complete static graph is validated before any module body executes
[ ] dependencies initialize before importers
[ ] each normalized module initializes once per dou run
[ ] import cycles are rejected
[ ] bare specifiers/node_modules/package.json are excluded
[ ] dynamic import and top-level await are excluded
[ ] single Goja owner remains unchanged
```

No SDD should be written until these behaviors are accepted or revised.

---

## 22. Definition of Done for M1 behavior

M1 behavior is complete when:

```text
[ ] dou run main.ts can execute a program with local module dependencies
[ ] explicit relative .ts imports resolve relative to the importing file
[ ] missing extensions are not guessed
[ ] bare and absolute specifiers are rejected
[ ] named function/const/class exports can be imported
[ ] named imports may be aliased
[ ] importing a missing export fails clearly
[ ] explicit side-effect imports execute
[ ] complete static graph failures occur before user module execution
[ ] nested dependencies work
[ ] dependencies initialize before importers
[ ] one module initializes once per dou run
[ ] equivalent normalized paths share module identity
[ ] direct and indirect cycles are rejected with useful diagnostics
[ ] dependency syntax errors preserve the dependency filename
[ ] dependency runtime exceptions preserve the dependency filename
[ ] dynamic import is outside M1
[ ] top-level await is outside M1
[ ] no generated JavaScript modules or bundle are required on disk
[ ] no package.json is required
[ ] node_modules is not searched
[ ] no network lookup is required for module resolution
[ ] M0 single-file behavior remains valid
[ ] all Goja access still follows one owner
[ ] no Node/CommonJS/package manager/resolver framework is introduced
[ ] the M1 design remains consistent with DESIGN-LAW.md and THESIS.md
```

M1 proves composition and nothing more.
