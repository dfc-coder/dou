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

M1 is about **composition**, not package management, Node compatibility, or full ECMAScript module compatibility.

The smallest useful program is:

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

M1 does not add a new top-level command. Program composition must remain behind the existing `dou run <file.ts>` path.

---

## 2. Accepted structural decisions

The following decisions are closed for M1:

```text
relative module specifier     explicit, for example ./foo.ts
file extension                explicit .ts required
runtime exports               named exports only
mutable exports               export let / export var rejected
module graph validation       complete graph before execution
cycles                        rejected
```

These decisions are no longer open design questions for M1.

They define the native path that the remaining behavior must preserve.

---

## 3. Native M1 module contract

```text
module unit             one local .ts file
module dependency       static import
module path             explicit relative .ts path
runtime exports         named exports
runtime imports         named imports + explicit side-effect imports
module identity         normalized resolved file path
initialization          dependency before importer
initialization count    once per dou run
cycles                  rejected
entrypoint               unchanged: dou run <file.ts>
validation              entire graph before any module executes
```

The following are deliberately outside M1:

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
default exports
namespace imports
re-exports
export let
export var
dynamic import()
top-level await
package installation
semantic TypeScript type checking
```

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

# Feature 2 — Module paths are explicit and relative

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

# Feature 3 — Named runtime exports only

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

### Scenario: alias a named import

```gherkin
Scenario: Import a named export with an alias
  Given "math.ts" exports a function named "add"
  And "main.ts" contains:
    """
    import { add as sum } from "./math.ts"
    console.log(sum(20, 22))
    """
  When I execute "dou run main.ts"
  Then stdout is "42\n"
```

### Scenario: reject default export

```gherkin
Scenario: Reject a default export
  Given "value.ts" contains:
    """
    export default 42
    """
  When I execute "dou run value.ts"
  Then the process exits with a non-zero status
  And stderr explains that M1 supports named runtime exports only
```

### Scenario: reject mutable export let

```gherkin
Scenario: Reject export let
  Given "counter.ts" contains:
    """
    export let count = 0
    """
  When I execute "dou run counter.ts"
  Then the process exits with a non-zero status
  And stderr explains that mutable runtime exports are not supported in M1
```

### Scenario: reject mutable export var

```gherkin
Scenario: Reject export var
  Given "counter.ts" contains:
    """
    export var count = 0
    """
  When I execute "dou run counter.ts"
  Then the process exits with a non-zero status
  And stderr explains that mutable runtime exports are not supported in M1
```

---

# Feature 4 — Side-effect imports remain explicit

```gherkin
Feature: Side-effect imports
  As a module author
  I want to explicitly load a module for its initialization effects
  So that initialization dependencies are visible
```

### Scenario: execute a side-effect module

```gherkin
Scenario: Import a module for side effects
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

---

# Feature 5 — Build and validate the complete graph before execution

```gherkin
Feature: Complete graph validation
  As a Dou developer
  I want the complete static module graph validated before execution
  So that the program never starts with a known invalid dependency graph
```

### Scenario: missing transitive dependency prevents all execution

```gherkin
Scenario: Fail before executing any module when a transitive dependency is missing
  Given "main.ts" imports "./a.ts"
  And "a.ts" contains:
    """
    console.log("a")
    import { value } from "./missing.ts"
    """
  And "missing.ts" does not exist
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr identifies "./missing.ts"
  And stdout is empty
```

### Scenario: syntax failure in a transitive module prevents all execution

```gherkin
Scenario: Fail before executing any module when a transitive module has invalid TypeScript
  Given "main.ts" imports "./a.ts"
  And "a.ts" imports "./broken.ts"
  And "broken.ts" contains invalid TypeScript syntax
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr identifies "broken.ts"
  And stdout is empty
```

### Scenario: unsupported module syntax prevents all execution

```gherkin
Scenario: Reject an unsupported export form before execution
  Given "main.ts" imports "./config.ts"
  And "config.ts" contains an unsupported default export
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stdout is empty
```

The M1 behavioral order is therefore:

```text
read graph
   ↓
resolve graph
   ↓
validate graph
   ↓
transform graph
   ↓
execute graph
```

No module may execute before graph validation and transformation succeed for the complete reachable graph.

---

# Feature 6 — Reject import cycles

```gherkin
Feature: Acyclic module graph
  As a Dou developer
  I want module import cycles rejected
  So that module initialization always has one deterministic dependency order
```

### Scenario: reject a direct cycle

```gherkin
Scenario: Reject two modules that import each other
  Given "a.ts" imports "./b.ts"
  And "b.ts" imports "./a.ts"
  When I execute "dou run a.ts"
  Then the process exits with a non-zero status
  And stderr reports a module cycle
  And stderr identifies the cycle path
  And stdout is empty
```

### Scenario: reject an indirect cycle

```gherkin
Scenario: Reject a transitive cycle
  Given "main.ts" imports "./a.ts"
  And "a.ts" imports "./b.ts"
  And "b.ts" imports "./c.ts"
  And "c.ts" imports "./a.ts"
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr reports the cycle:
    """
    a.ts -> b.ts -> c.ts -> a.ts
    """
  And stdout is empty
```

M1 does not attempt to classify some cycles as valid and others as invalid.

The native rule is simpler:

> A Dou M1 module graph must be acyclic.

---

# Feature 7 — Dependencies initialize before importers

```gherkin
Feature: Deterministic module initialization
  As a Dou developer
  I want dependencies initialized before the module that imports them
  So that execution order follows the dependency graph
```

### Scenario: dependency executes before importer

```gherkin
Scenario: Initialize a dependency first
  Given "dependency.ts" contains:
    """
    console.log("dependency")
    export const value = 42
    """
  And "main.ts" contains:
    """
    import { value } from "./dependency.ts"
    console.log("main", value)
    """
  When I execute "dou run main.ts"
  Then stdout is:
    """
    dependency
    main 42
    """
```

### Scenario: shared dependency initializes once

```gherkin
Scenario: Initialize one shared module once
  Given "shared.ts" prints "shared" when initialized
  And "a.ts" imports "./shared.ts"
  And "b.ts" imports "./shared.ts"
  And "main.ts" imports both "./a.ts" and "./b.ts"
  When I execute "dou run main.ts"
  Then "shared" appears exactly once in stdout
```

Module identity is based on the normalized resolved file path, so multiple imports that resolve to the same file refer to the same module instance within one run.

---

# Feature 8 — Import/export mismatches fail before execution

```gherkin
Feature: Module link validation
  As a Dou developer
  I want imports validated against exports before execution
  So that missing names fail deterministically
```

### Scenario: import a missing named export

```gherkin
Scenario: Reject a missing named export
  Given "math.ts" exports only "add"
  And "main.ts" imports "subtract" from "./math.ts"
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr identifies "subtract"
  And stderr identifies "math.ts"
  And stdout is empty
```

---

# Feature 9 — M0 runtime guarantees remain intact

```gherkin
Feature: Preserve M0 runtime invariants
  As a Dou maintainer
  I want modules to compose above the existing runtime core
  So that M1 does not replace M0 ownership or execution rules
```

### Scenario: one Goja owner remains the execution boundary

```gherkin
Scenario: Execute all modules through the existing runtime owner
  Given a valid multi-module program
  When Dou executes the module graph
  Then all Goja interaction remains serialized through the existing runtime owner
  And M1 does not introduce a second JavaScript engine
  And M1 does not introduce parallel JavaScript module execution
```

### Scenario: no generated JavaScript files

```gherkin
Scenario: Keep transformed JavaScript in memory
  Given a valid multi-module TypeScript program
  When I execute "dou run main.ts"
  Then the program executes successfully
  And Dou does not write generated JavaScript files beside the TypeScript modules
```

---

# Feature 10 — No external JavaScript toolchain becomes required

```gherkin
Feature: Self-contained module execution
  As a Dou user
  I want module composition inside the Dou binary
  So that Node tooling does not become a runtime prerequisite
```

### Scenario: run modules without Node tooling

```gherkin
Scenario: Execute a multi-module program without external JavaScript tools
  Given the Dou binary has been built
  And Node.js is not available on PATH
  And npm is not available on PATH
  And tsc is not available on PATH
  And an esbuild executable is not available on PATH
  When I execute a valid multi-module program
  Then the program executes successfully
```

---

## 4. What M1 builds

```text
static local TypeScript module graph
explicit relative .ts resolution
named runtime exports
named imports and aliases
side-effect imports
full graph validation before execution
cycle detection and rejection
link validation for named imports
module identity by normalized resolved path
dependency-first initialization
initialize-once behavior
in-memory transformation and execution
```

## 5. What M1 deliberately does not build

```text
Node resolution
CommonJS
node_modules
package.json
package manager
bare imports
absolute imports
URL imports
extension inference
index.ts inference
path aliases
import maps
resolver plugins
bundling
default exports
namespace imports
re-exports
mutable exports
live-binding machinery
cycle initialization semantics
dynamic import()
top-level await
public async APIs
parallel JavaScript modules
second Goja runtime
semantic TypeScript type checker
```

---

## 6. How would the creators of Go do it?

### Applicable principles

- Keep dependencies explicit in source.
- Prefer one clear dependency model over multiple resolution paths.
- Make initialization order deterministic.
- Reject dependency cycles rather than adding machinery to support partially initialized dependency graphs.
- Add only the mechanism required by the current capability.
- Preserve simple package/runtime ownership boundaries.

### Application to M1 behavior

M1 uses explicit relative `.ts` paths and a static dependency graph that is completely known before execution.

The graph must be acyclic. Dependencies initialize before importers and each resolved module initializes once.

Exports are deliberately limited to stable named runtime bindings in M1. Mutable exported bindings are excluded so M1 does not need live-binding machinery.

The complete graph is validated before any module executes, preventing known graph failures from producing partial program side effects.

### Complexity we avoid

M1 avoids:

```text
Node-compatible resolution
package lookup
extension guessing
resolver abstractions
partial module initialization
cycle semantics
live bindings for mutable exports
default export machinery
bundling
parallel module execution
```

### Evidence

- **Documented Go principle:** Go source imports identify dependencies directly; imported packages are initialized before the importing package.
- **Documented Go rule:** import cycles are not allowed.
- **Design inference for Dou:** an acyclic static module graph gives Dou deterministic initialization without implementing full ESM cycle semantics.
- **Design inference for Dou:** explicit `.ts` paths keep resolution visible and prevent package-resolution rules from entering M1.
- **Design inference for Dou:** named immutable runtime exports are sufficient to prove useful composition before introducing live-binding semantics.
- **Design inference for Dou:** validating the complete graph before execution keeps failures deterministic and avoids partial side effects from known-invalid programs.

### Deviations

None.

---

## 7. BDD Definition of Done

M1 behavior is accepted when this document has been reviewed and the following are agreed:

```text
[x] explicit relative ./foo.ts imports
[x] named runtime exports only
[x] export let / export var rejected
[x] complete graph validation before execution
[x] import cycles rejected
[ ] all remaining BDD scenarios reviewed
[ ] M1 BDD explicitly accepted
```

Only after the BDD is explicitly accepted may `docs/milestones/M1/SDD.md` be created.
