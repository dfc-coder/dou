# Dou — M0 BDD

**Estado:** Proposed for review  
**Milestone:** M0  
**Principio:** One runtime. One way.

## 1. Objetivo

M0 debe demostrar la primera hipótesis completa de Dou:

> Un archivo TypeScript entra directamente a Dou, se transforma dentro del mismo binario Go y se ejecuta mediante Goja, manteniendo desde el comienzo una única propiedad de ejecución del VM y una frontera correcta para futura concurrencia Go.

El comportamiento visible principal sigue siendo:

```bash
dou run main.ts
```

Para:

```ts
const name: string = "world"
console.log(`hello ${name}`)
```

Resultado:

```text
hello world
```

El flujo real de M0 será:

```text
main.ts
   │
   ▼
Dou CLI
   │
   ▼
Dou frontend
   │
   ▼
esbuild Transform (Go API)
   │
   ▼
JavaScript en memoria
   │
   ▼
Dou Runtime / owner loop
   │
   ▼
Goja
   │
   ▼
console.log
   │
   ▼
stdout
```

## 2. Decisiones cerradas para M0

```text
Implementation          Go
Source language         TypeScript
Source extension        .ts
Frontend M0             esbuild Transform Go API
JS engine               Goja
Number of engines       one
Goja ownership          one owner execution context
Cross-goroutine bridge  Post queue
Runtime liveness        refs + pending work
Intermediate JS         memory only
Host API                console.log
CLI                     dou run <file>
stdout/stderr           io.Writer
Node/npm/tsc            not required
Bundling                none
Module resolution       none
Public async APIs       none in M0
```

## 3. TypeScript en M0

M0 es TypeScript-first, pero no realiza semantic type checking completo.

```text
syntax/lowering diagnostics  SÍ
semantic type checking       NO
```

Esto es válido en M0:

```ts
const age: number = "hello"
```

porque esbuild elimina los tipos. Dou no debe afirmar que ejecutó un chequeo equivalente a `tsc --noEmit`.

---

# Feature 1 — Ejecutar TypeScript

```gherkin
Feature: Run a TypeScript program
  As a TypeScript developer
  I want Dou to execute a TypeScript source file directly
  So that I do not need to configure a separate JavaScript toolchain
```

### Scenario: hello world

```gherkin
Scenario: Execute a TypeScript program
  Given a file "main.ts" containing:
    """
    const name: string = "world"
    console.log(`hello ${name}`)
    """
  When I execute:
    """
    dou run main.ts
    """
  Then the process exits with status 0
  And stdout is:
    """
    hello world
    """
  And stderr is empty
```

---

# Feature 2 — CLI mínima

```gherkin
Feature: Run command
  As a developer
  I want one explicit command for executing TypeScript
  So that the execution model remains obvious
```

### Scenario: comando válido

```gherkin
Scenario: Run an existing TypeScript file
  Given "main.ts" exists
  When I execute "dou run main.ts"
  Then Dou attempts to execute "main.ts"
```

### Scenario: comando desconocido

```gherkin
Scenario: Reject an unknown command
  When I execute "dou foo main.ts"
  Then the process exits with a non-zero status
  And stderr explains that "foo" is not a valid command
```

### Scenario: falta entrypoint

```gherkin
Scenario: Reject run without a source file
  When I execute "dou run"
  Then the process exits with a non-zero status
  And stderr explains the expected usage
```

La ayuda mínima puede ser:

```text
usage: dou run <file>
```

---

# Feature 3 — Entrada TypeScript

```gherkin
Feature: TypeScript source input
  As a Dou user
  I want TypeScript to be the direct source format
  So that JavaScript generation remains an internal implementation detail
```

### Scenario: archivo `.ts`

```gherkin
Scenario: Read a TypeScript entry file
  Given a file "main.ts" exists
  When I execute "dou run main.ts"
  Then Dou reads "main.ts" directly
  And no precompiled JavaScript file is required
```

### Scenario: archivo inexistente

```gherkin
Scenario: Source file does not exist
  Given "missing.ts" does not exist
  When I execute "dou run missing.ts"
  Then the process exits with a non-zero status
  And stderr contains "missing.ts"
  And Goja is not invoked
```

### Scenario: M0 acepta sólo `.ts`

```gherkin
Scenario: Reject a non-TypeScript entry file
  Given a file "main.js" exists
  When I execute "dou run main.js"
  Then the process exits with a non-zero status
  And stderr explains that M0 expects a ".ts" source file
```

---

# Feature 4 — Frontend TypeScript

```gherkin
Feature: Lower TypeScript to JavaScript
  As the Dou runtime
  I want to transform TypeScript into executable JavaScript
  So that Goja can execute the program
```

### Scenario: eliminar anotaciones

```gherkin
Scenario: Lower a TypeScript type annotation
  Given the TypeScript source "const age: number = 40"
  When the Dou frontend transforms the source
  Then the transformation succeeds
  And the resulting JavaScript does not contain ": number"
  And the resulting JavaScript remains executable
```

### Scenario: TypeScript básico

```gherkin
Scenario: Lower basic TypeScript constructs
  Given the TypeScript source:
    """
    interface User {
      name: string
    }

    const user: User = { name: "Ada" }
    console.log(user.name)
    """
  When the Dou frontend transforms the source
  Then the transformation succeeds
  And the resulting JavaScript can be executed by Goja
```

### Scenario: sintaxis inválida

```gherkin
Scenario: Reject invalid TypeScript syntax
  Given the TypeScript source "const ="
  When the Dou frontend transforms the source
  Then the transformation fails
  And the diagnostic identifies the source file
```

### Scenario: M0 no promete type checking

```gherkin
Scenario: M0 does not promise semantic type checking
  Given the TypeScript source:
    """
    const age: number = "hello"
    console.log(age)
    """
  When Dou runs the program
  Then Dou is allowed to execute the program successfully
  And M0 does not claim that semantic TypeScript type checking occurred
```

---

# Feature 5 — JavaScript permanece interno

```gherkin
Feature: Internal JavaScript representation
  As a Dou user
  I do not want generated JavaScript to become part of my workflow
  So that TypeScript remains the programming model
```

### Scenario: no crear `main.js`

```gherkin
Scenario: Execute without writing generated JavaScript to disk
  Given only "main.ts" exists
  When I execute "dou run main.ts"
  Then the program executes
  And Dou does not create "main.js"
```

---

# Feature 6 — Goja es el único engine

```gherkin
Feature: Execute JavaScript using Goja
  As the Dou runtime
  I want one JavaScript engine
  So that execution remains simple and predictable
```

### Scenario: ejecución directa

```gherkin
Scenario: Execute frontend output
  Given valid JavaScript produced by the Dou frontend
  When the Dou runtime executes it
  Then Goja evaluates that JavaScript
  And no alternative JavaScript engine is involved
```

---

# Feature 7 — Goja tiene un único owner

Goja documenta que una instancia de `goja.Runtime` sólo puede utilizarse por una goroutine a la vez. Dou convierte esa restricción en una regla arquitectónica explícita.

```gherkin
Feature: Single-owner Goja execution
  As the Dou runtime
  I want every interaction with one Goja runtime serialized through one owner
  So that Go concurrency never violates Goja's execution contract
```

### Scenario: ejecución inicial en el owner

```gherkin
Scenario: The entry program runs on the runtime owner
  Given a Dou runtime has been created
  When the entry JavaScript is executed
  Then the same runtime owner performs the Goja execution
```

### Scenario: trabajo concurrente no toca Goja

```gherkin
Scenario: Background work cannot call Goja directly
  Given background Go work is running in another goroutine
  When that work needs to affect JavaScript
  Then it posts a completion task to the Dou runtime
  And the background goroutine does not access goja.Runtime or Goja values directly
```

Esta es una regla de arquitectura aunque M0 todavía no exponga una API async pública.

---

# Feature 8 — Cola de retorno al runtime

```gherkin
Feature: Post work back to the runtime owner
  As the Dou runtime
  I want background Go work to enqueue callbacks safely
  So that Goja remains single-owner while Go can be concurrent
```

### Scenario: `Post` desde otra goroutine

```gherkin
Scenario: Execute posted work on the owner
  Given the runtime owner is waiting for work
  And another goroutine posts task A
  When the owner receives the task
  Then task A executes on the owner
  And only the owner may interact with Goja during task A
```

### Scenario: preservar orden

```gherkin
Scenario: Preserve posted task order
  Given another goroutine posts task A
  And then posts task B
  When the runtime processes pending work
  Then task A executes before task B
```

`Post` es una primitive interna. M0 no expone todavía esta API a TypeScript.

---

# Feature 9 — Lifecycle de trabajo asíncrono

```gherkin
Feature: Keep the runtime alive for outstanding host work
  As the Dou runtime
  I want explicit liveness accounting
  So that the process does not exit before a concurrent host operation can report its result
```

### Scenario: una referencia mantiene vivo al runtime

```gherkin
Scenario: Outstanding work keeps the runtime alive
  Given the entry JavaScript has finished
  And the runtime has one outstanding reference
  When there is no pending task yet
  Then the runtime remains alive waiting for completion
```

### Scenario: terminar cuando no queda trabajo

```gherkin
Scenario: Runtime exits when idle
  Given the entry JavaScript has finished
  And there are no outstanding references
  And there are no pending tasks
  Then the runtime finishes successfully
```

### Scenario: encolar antes de liberar la última referencia

```gherkin
Scenario: Completion is queued before the last reference is released
  Given one background operation owns the last runtime reference
  When the operation completes
  Then its completion task is posted before the reference is released
  So that the runtime cannot exit between completion and delivery
```

Este orden evita el race que aparece en runtimes con I/O concurrente: liberar primero puede dejar al loop en estado idle antes de que llegue el callback.

---

# Feature 10 — Promises respetan el owner

Goja incluye Promises, pero sus `Promise`, `resolve`, `reject` y valores asociados tampoco son goroutine-safe. Dou no resolverá Promises desde goroutines de trabajo.

```gherkin
Feature: Promise settlement through the runtime owner
  As the Dou runtime
  I want Promise settlement to happen on the Goja owner
  So that asynchronous host APIs can safely integrate with JavaScript
```

### Scenario: resolver una Promise desde trabajo Go

```gherkin
Scenario: Resolve a Promise on the owner
  Given a Promise was created on the Goja owner
  And background work computes a result in another goroutine
  When the background work completes
  Then it posts a task to the runtime owner
  And the owner calls the Promise resolve function
  And the background goroutine never calls resolve directly
```

### Scenario: ejecutar continuaciones de Promise

```gherkin
Scenario: Promise continuations run after owner-side settlement
  Given JavaScript registered a Promise continuation
  And the Promise is settled by a task running on the owner
  When Goja processes the settlement
  Then the JavaScript continuation executes according to Goja Promise semantics
```

Dou no implementa una segunda microtask queue en M0. Goja conserva la responsabilidad de sus Promise jobs.

---

# Feature 11 — `console.log`

```gherkin
Feature: Console output
  As a TypeScript developer
  I want console.log
  So that my program can write basic output
```

### Scenario: string

```gherkin
Scenario: Log a string
  Given a TypeScript program containing `console.log("hello")`
  When Dou executes the program
  Then stdout is "hello\n"
```

### Scenario: múltiples primitivos

```gherkin
Scenario: Log multiple primitive values
  Given a TypeScript program containing `console.log("answer", 42, true)`
  When Dou executes the program
  Then stdout is "answer 42 true\n"
```

M0 no replica `util.inspect`, DevTools formatting ni placeholders complejos.

---

# Feature 12 — stdout y stderr

```gherkin
Feature: Runtime output boundaries
  As a runtime implementer
  I want program output and diagnostics to have explicit destinations
  So that execution remains testable
```

### Scenario: stdout inyectable

```gherkin
Scenario: Capture stdout
  Given the runtime has a custom stdout writer
  And a program calls `console.log("hello")`
  When the runtime executes the program
  Then the custom writer receives "hello\n"
```

### Scenario: errores no imprimen desde capas internas

```gherkin
Scenario: CLI owns stderr
  Given frontend or runtime execution fails
  When the error propagates
  Then frontend and runtime return an error
  And the CLI decides how to write that error to stderr
```

---

# Feature 13 — Errores

### Scenario: error de frontend

```gherkin
Scenario: Stop before Goja when lowering fails
  Given "main.ts" contains invalid TypeScript syntax
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr identifies "main.ts"
  And Goja does not execute the program
```

### Scenario: excepción no capturada

```gherkin
Scenario: Report an uncaught exception
  Given "main.ts" contains `throw new Error("boom")`
  When I execute "dou run main.ts"
  Then the process exits with a non-zero status
  And stderr contains "boom"
  And stderr identifies "main.ts"
```

### Scenario: no convertir excepción de usuario en panic Go

```gherkin
Scenario: User runtime error is not a normal Go panic
  Given "main.ts" throws an uncaught JavaScript error
  When Dou reports the failure
  Then stderr contains the JavaScript failure
  And stderr does not contain a normal Go panic stack trace
```

---

# Feature 14 — Sin toolchain JavaScript externo

```gherkin
Feature: Self-contained TypeScript execution
  As a Dou user
  I want M0 execution contained in the Dou binary
  So that Node tooling is not a prerequisite
```

```gherkin
Scenario: Run without external JavaScript tools
  Given the Dou binary has been built
  And Node.js is not available on PATH
  And npm is not available on PATH
  And tsc is not available on PATH
  And an esbuild executable is not available on PATH
  When I execute "dou run main.ts"
  Then the TypeScript program executes successfully
```

---

# Feature 15 — Build Pure Go

```gherkin
Scenario: Build the runtime
  Given a clean repository checkout
  And Go is installed
  When I execute "go build ./cmd/dou"
  Then the build succeeds
```

```gherkin
Scenario: Test the repository
  Given a clean repository checkout
  When I execute "go test ./..."
  Then all tests pass
```

---

# 16. Lo que M0 SÍ construye

```text
CLI
  dou run <file.ts>

Frontend
  .ts → JS en memoria con esbuild Transform

Runtime
  un goja.Runtime
  un owner de ejecución
  una cola Post
  accounting Ref/Unref
  console.log
  propagación explícita de errores

Validation
  tests unitarios
  Promise integration test
  race detector
  Pure Go build
```

# 17. Lo que M0 NO construye

```text
module system
module resolver
bundler
Node compatibility
CommonJS
npm/package manager
filesystem API
HTTP API
networking API
timers
workers
public async API
engine abstraction
frontend abstraction
frontend registry
semantic TypeScript type checker
```

La ausencia de estas piezas es deliberada.

---

# 18. ¿Cómo lo harían los creadores de Go?

### Principios aplicables

- resolver primero el problema concreto con una ruta pequeña y explícita;
- composición directa antes que frameworks o capas preventivas;
- errores esperables como `error`;
- `panic` sólo para invariantes internas rotas;
- ownership y lifecycle comprensibles cuando existe concurrencia;
- dependencias visibles y justificadas;
- una única forma nativa de ejecutar el programa.

### Aplicación a este comportamiento

M0 usa un único frontend de lowering, un único runtime, un único Goja y un único owner. La CLI sólo orquesta. El trabajo concurrente futuro tiene una única vuelta al VM mediante `Post`, y `Ref`/`Unref` representan exclusivamente liveness.

Los fallos de entrada, transformación, inicialización y ejecución se propagan como errores. Un fallo de host ocurrido dentro de JavaScript se expresa en la frontera JavaScript; una invariante interna imposible, como `Unref` sin `Ref`, sigue siendo un bug de Dou.

### Complejidad que evitamos

M0 evita deliberadamente engines intercambiables, factories, registries, schedulers separados, bundling, módulos, compatibilidad Node y una segunda microtask queue.

No se agrega una abstracción para el futuro frontend TypeScript-Go: cuando exista una API pública embebible y una necesidad real de sustituir esbuild, la arquitectura se revisará con evidencia concreta.

### Desviaciones

Ninguna.

---

# 19. Definition of Done

M0 está terminado cuando:

```text
[ ] `dou run main.ts` ejecuta TypeScript
[ ] el frontend usa esbuild Transform Go API
[ ] no se usa esbuild Build
[ ] el JavaScript generado permanece en memoria
[ ] no se realiza una promesa falsa de semantic type checking
[ ] Goja es el único engine
[ ] existe exactamente un owner lógico por goja.Runtime
[ ] ningún worker toca Goja directamente
[ ] Post es seguro desde otras goroutines
[ ] las tareas posted se ejecutan serialmente
[ ] Ref mantiene vivo el runtime mientras existe trabajo futuro
[ ] el runtime termina con refs=0 y pending=0
[ ] completion se encola antes del último Unref
[ ] Promise settlement desde host work ocurre en el owner
[ ] una Promise real ejecuta su continuación JavaScript
[ ] Dou no implementa una segunda microtask queue
[ ] console.log escribe mediante io.Writer
[ ] un fallo de stdout no se ignora
[ ] la CLI posee stderr
[ ] errores de usuario no se convierten en panic Go normal
[ ] fallos esperables se propagan como error
[ ] panic queda reservado para invariantes internas rotas
[ ] `go test ./...` pasa
[ ] `go test -race ./...` pasa
[ ] `CGO_ENABLED=0 go build ./cmd/dou` pasa
[ ] el binario corre sin Node/npm/tsc/esbuild executable en PATH
[ ] no existe engine abstraction
[ ] no existe frontend registry
[ ] no existe bundling
[ ] no existe module system
[ ] no existe API async pública
[ ] el diseño cumple `docs/DESIGN-LAW.md`
```

M0 no intenta demostrar más que eso.
