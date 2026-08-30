# Dou — M0 Software Design Document

**Estado:** Proposed for review  
**Milestone:** M0  
**Arquitectura:** TypeScript-first → esbuild Go API → Dou owner loop → Goja  
**Principio:** One runtime. One way.

## 1. Propósito

Este documento define cómo construir M0 de Dou después de incorporar una decisión fundacional adicional:

> Cada instancia de `goja.Runtime` tiene un único owner de ejecución. Go puede realizar trabajo concurrente en otras goroutines, pero cualquier interacción posterior con Goja debe volver al owner mediante una cola interna.

La idea se inspira en el mecanismo observado en Bento con QuickJS y en el event loop oficial de `goja_nodejs`, pero Dou no copia sus arquitecturas completas ni depende de ellas.

M0 debe dejar construido el núcleo correcto para futuras APIs async sin implementar todavía timers, filesystem, HTTP o networking públicos.

---

# 2. Flujo completo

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
JavaScript []byte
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

La futura frontera concurrente queda preparada así:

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

# 3. Decisiones arquitectónicas

```text
Implementation          Go
Source                   TypeScript
Frontend M0              esbuild Transform Go API
Engine                   Goja only
Goja instances/program   one
Goja owner               one execution context
Cross-goroutine bridge   Post queue
Liveness                 refs + pending tasks
Promise job semantics    Goja
Public async APIs        none in M0
CLI framework            none
Engine abstraction       none
Frontend abstraction     none
```

---

# 4. Por qué M0 incorpora owner loop

La implementación mínima anterior podía ser:

```text
RunScript
   ↓
exit
```

Eso funciona para `console.log`, pero deja sin resolver la regla más importante para cualquier futura operación async: `goja.Runtime` no es goroutine-safe.

Si Dou construyera primero un runtime sin ownership y añadiera I/O más tarde, tendría que cambiar el corazón del runtime cuando apareciera la primera Promise nativa.

El owner loop no se añade para anticipar múltiples features hipotéticas. Se añade para satisfacer una restricción concreta del engine elegido y fijar una única vía de acceso a Goja desde el principio.

M0 sigue sin implementar una API async pública.

---

# 5. Referencia conceptual, no copia de Bento

De Bento tomamos el mecanismo:

```text
engine single-owner
background Go work
Post back to owner
liveness references
```

No tomamos:

```text
engine registry
QuickJS adapter
Node compatibility
timer API
module system
CJS
network bridge
Bento event loop implementation
```

La regla sigue siendo:

> Estudiar mecanismos, no copiar decisiones.

---

# 6. Diferencia importante entre QuickJS y Goja

Bento necesita llamar explícitamente a QuickJS para drenar microtasks mediante `ExecutePendingJobs()`.

Dou no debe inventar una API equivalente.

Goja mantiene internamente su cola de Promise jobs. Su API pública de Promises exige que `Promise`, `resolve`, `reject` y los valores derivados se utilicen respetando el owner del runtime. El proyecto oficial `goja_nodejs` vuelve al loop antes de manipular el VM.

Por lo tanto:

```text
Bento / QuickJS
callback
  ↓
QuickJS
  ↓
DrainMicrotasks explícito
```

mientras que Dou será:

```text
Dou / Goja
owner task
  ↓
Goja resolve/reject/call
  ↓
Goja Promise job semantics
```

Dou no mantiene una segunda microtask queue.

La integración debe validarse con un test real de Promise settlement.

---

# 7. Estructura del repositorio M0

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
│   ├── BDD-M0.md
│   └── SDD-M0.md
│
├── go.mod
├── go.sum
└── README.md
```

No se crean todavía:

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

El owner loop pertenece al runtime y permanece dentro de `internal/runtime`.

---

# 8. Dependencias externas

M0 necesita sólo:

```text
github.com/dop251/goja
github.com/evanw/esbuild/pkg/api
```

No se añade `goja_nodejs` como dependencia.

Su event loop se utiliza como referencia técnica, no como plataforma de Dou.

---

# 9. CLI

`main()` adapta el proceso a una función testeable:

```go
func main() {
    os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
```

La función principal de orquestación será aproximadamente:

```go
func run(args []string, stdout, stderr io.Writer) int
```

Responsabilidad:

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

La CLI no conoce Goja directamente.

---

# 10. Frontend

Contrato:

```go
func Transform(filename string, source []byte) ([]byte, error)
```

Implementación M0:

```go
api.Transform(string(source), api.TransformOptions{
    Loader:     api.LoaderTS,
    Sourcefile: filename,
    // target explícito validado contra Goja
})
```

Sólo se usa `api.Transform`.

No se usa `api.Build`.

`internal/frontend` es el único package que importa esbuild.

---

# 11. Runtime

Estructura conceptual:

```go
type Runtime struct {
    vm     *goja.Runtime
    loop   *eventLoop
    stdout io.Writer
}
```

No existe:

```text
Engine
EngineFactory
EngineManager
GojaAdapter
RuntimeProvider
```

`Runtime` depende directamente de Goja.

---

# 12. Creación del Runtime

Conceptualmente:

```go
func New(stdout io.Writer) *Runtime {
    vm := goja.New()

    r := &Runtime{
        vm:     vm,
        stdout: stdout,
    }

    r.loop = newEventLoop(vm)
    r.installConsole()

    return r
}
```

El runtime queda listo para ejecutar después de `New()`.

No existen fases `Start`, `Boot`, `Prepare` o `Configure` en M0.

---

# 13. Owner de Goja

El owner no representa un OS thread.

Representa la única secuencia de ejecución autorizada a tocar una instancia concreta de `goja.Runtime`.

Durante `Runtime.Run`, la goroutine que ejecuta el loop es el owner lógico.

Toda operación que use alguno de estos elementos debe ocurrir allí:

```text
goja.Runtime
goja.Value
goja.Object
goja.Promise
Promise resolve/reject
JS function calls
vm.Set / vm.Get
```

Una goroutine de trabajo sólo puede manipular valores Go independientes del VM.

---

# 14. Diseño del owner loop

El loop es una implementación interna pequeña.

Conceptualmente:

```go
type eventLoop struct {
    vm *goja.Runtime

    mu      sync.Mutex
    pending []task
    wake    chan struct{}

    refs int // owner-only
}

type task func(*goja.Runtime) error
```

`mu` protege únicamente la cola `pending`.

No protege Goja.

Goja no se vuelve concurrent-safe mediante un mutex; simplemente sólo el owner lo utiliza.

---

# 15. `Post`

Contrato conceptual:

```go
func (l *eventLoop) Post(task func(*goja.Runtime) error)
```

`Post` es seguro desde cualquier goroutine.

Implementación conceptual:

```go
func (l *eventLoop) Post(task task) {
    l.mu.Lock()
    l.pending = append(l.pending, task)
    l.mu.Unlock()

    select {
    case l.wake <- struct{}{}:
    default:
    }
}
```

La función sólo encola.

Nunca ejecuta el callback en la goroutine que hizo `Post`.

---

# 16. Orden de tareas

Las tareas se ejecutan serialmente.

Para posts hechos secuencialmente desde una misma goroutine:

```text
Post(A)
Post(B)
Post(C)
```

el owner observa:

```text
A
B
C
```

No se promete un orden global determinista entre goroutines diferentes que compiten simultáneamente por publicar trabajo.

---

# 17. Wake channel

El loop utiliza:

```go
wake chan struct{}
```

con capacidad 1.

Objetivo:

- despertar al owner cuando llega trabajo;
- no bloquear al producer;
- coalescer múltiples señales cuando ya existe una pendiente.

La cola contiene el trabajo real.

El channel sólo es una señal.

---

# 18. Pending queue

El owner obtiene un snapshot de tareas:

```go
func (l *eventLoop) takePending() []task
```

La operación:

1. toma `mu`;
2. intercambia la slice;
3. libera `mu`;
4. ejecuta callbacks sin mantener el lock.

Nunca se mantiene el mutex mientras se entra a Goja.

---

# 19. Liveness: `Ref` y `Unref`

El runtime necesita distinguir:

```text
no hay callback ahora
```

de:

```text
no existe más trabajo futuro
```

Para eso M0 introduce accounting interno:

```go
func (l *eventLoop) Ref()
func (l *eventLoop) Unref()
```

`refs` se modifica únicamente desde el owner.

No necesita mutex.

---

# 20. Protocolo de una futura operación async

El patrón obligatorio será:

```go
loop.Ref()

go func() {
    result, err := blockingWork()

    loop.Post(func(vm *goja.Runtime) error {
        defer loop.Unref()

        // resolver/rechazar Promise o llamar JS aquí
        return deliver(vm, result, err)
    })
}()
```

Propiedades:

```text
blocking work       → worker goroutine
Goja access         → owner only
completion delivery → Post
lifetime            → Ref/Unref
```

---

# 21. Regla crítica: completion antes de `Unref`

Esto está prohibido:

```text
worker
  Unref
  Post(completion)
```

porque existe una ventana:

```text
refs == 0
pending == 0
→ loop exits
→ completion arrives too late
```

La forma correcta es:

```text
worker
  Post(
    deliver completion
    Unref
  )
```

Así la liberación de la referencia ocurre dentro del owner después de que la completion ya forma parte del trabajo del loop.

---

# 22. `Post` no implica `Ref`

`Post` por sí solo no mantiene vivo al runtime para trabajo futuro todavía no encolado.

Esto es deliberado.

Una operación que sale del owner y continuará en background debe tomar una referencia antes de salir.

Eso evita mezclar dos conceptos:

```text
Post → hay trabajo listo para ejecutar
Ref  → habrá trabajo que todavía no está listo
```

---

# 23. Ejecución del loop

Contrato conceptual:

```go
func (l *eventLoop) Run(entry func(*goja.Runtime) error) error
```

Pseudoimplementación:

```go
func (l *eventLoop) Run(entry task) error {
    if err := entry(l.vm); err != nil {
        return err
    }

    for {
        for _, task := range l.takePending() {
            if err := task(l.vm); err != nil {
                return err
            }
        }

        if l.refs == 0 && !l.hasPending() {
            return nil
        }

        <-l.wake
    }
}
```

La implementación real debe volver a comprobar pending después de cada wake y proteger correctamente la ventana entre `hasPending` y sleep.

El protocolo `Ref` garantiza que un producer legítimo que todavía no publicó su completion mantiene al loop vivo.

---

# 24. `Runtime.Run`

Conceptualmente:

```go
func (r *Runtime) Run(filename string, source []byte) error {
    return r.loop.Run(func(vm *goja.Runtime) error {
        _, err := vm.RunScript(filename, string(source))
        return err
    })
}
```

Esto garantiza que incluso la ejecución inicial entra por el mismo owner que procesará trabajo posterior.

No hay dos rutas:

```text
initial JS path
async JS path
```

Ambas pertenecen al mismo owner.

---

# 25. `RunScript`

Dou utilizará:

```go
vm.RunScript(filename, source)
```

para conservar identidad del source en errores.

El JavaScript sigue siendo generado en memoria.

No se crea `main.js`.

---

# 26. Promises

Goja provee Promises y su job queue.

Dou no implementa:

```text
Promise class propia
microtask queue propia
DrainMicrotasks propio
```

Para futuras host APIs:

```go
promise, resolve, reject := vm.NewPromise()
```

se crea en el owner.

Si el resultado llega desde otra goroutine:

```go
go func() {
    result := work()

    loop.Post(func(vm *goja.Runtime) error {
        defer loop.Unref()
        return resolve(result)
    })
}()
```

`resolve` y `reject` nunca se llaman directamente desde el worker.

---

# 27. Test obligatorio de Promises

M0 debe verificar el supuesto anterior contra Goja real.

El test interno hará aproximadamente:

```text
owner
  create Promise
  register .then continuation
  Ref
  launch worker

worker
  compute result
  Post completion

owner
  resolve Promise
  Unref
  Goja executes Promise continuation

loop
  becomes idle
  exits
```

El test debe comprobar que la continuación JavaScript realmente ocurrió.

Si este test falla, no se agregará una microtask queue propia automáticamente. Primero se revisará la semántica/API de Goja.

---

# 28. `console.log`

`console.log` se instala directamente sobre el mismo VM.

```go
console := vm.NewObject()
console.Set("log", ...)
vm.Set("console", console)
```

La función escribe en:

```go
Runtime.stdout
```

mediante `io.Writer`.

No replica el formatting completo de Node o browser DevTools.

---

# 29. stdout/stderr

```text
console.log
  ↓
runtime stdout io.Writer
```

Errores:

```text
frontend/runtime
  ↓
return error
  ↓
cmd/dou
  ↓
stderr io.Writer
```

El runtime no imprime excepciones por su cuenta.

---

# 30. Modelo de errores

M0 distingue conceptualmente:

```text
CLI error
read error
frontend error
runtime JavaScript error
owner task error
```

Todos se propagan mediante `error`.

Los errores esperables del programa no son panics.

---

# 31. Error de una tarea posteada

Como `task` devuelve `error`, una completion puede comunicar un fallo no representable como Promise rejection o una condición interna que requiera detener la ejecución.

```go
type task func(*goja.Runtime) error
```

M0 no define todavía una jerarquía compleja de async errors.

La primera política es fail-fast: un error retornado por una tarea del owner hace que `Runtime.Run` retorne error.

Esta decisión puede refinarse cuando exista la primera API async pública.

---

# 32. Exit status

```text
success → 0
failure → 1
```

No se diseña todavía una taxonomía de códigos.

---

# 33. Qué NO significa concurrencia en Dou

El owner loop no significa:

```text
multiple JS threads
parallel execution inside one goja.Runtime
mutex around Goja
worker pool executing JS
shared goja.Values across goroutines
```

Significa:

```text
Go work can be concurrent
JavaScript execution is serialized
```

---

# 34. Qué todavía NO implementa M0

```text
setTimeout
setInterval
timer heap
HTTP
filesystem API pública
network sockets
workers
public Promise-returning host APIs
cancellation model
context propagation
shutdown protocol complejo
interrupts
multiple runtimes
```

El loop M0 sólo contiene las primitivas mínimas:

```text
owner
Post
pending queue
wake
Ref
Unref
idle exit
```

---

# 35. No usar `goja_nodejs/eventloop` directamente

Razones:

1. también instala conceptos Node-like que Dou no necesita;
2. Dou necesita controlar su lifecycle y futura plataforma;
3. la tesis exige una arquitectura propia mínima;
4. el mecanismo que necesitamos es pequeño.

Sí se utiliza como referencia para validar el patrón oficial recomendado alrededor de Goja.

---

# 36. Estado mutable

Frontend:

```text
stateless
```

Runtime:

```text
vm
loop
stdout
```

Loop:

```text
pending
wake
refs
```

No existe estado global mutable de Dou.

---

# 37. Locks

`sync.Mutex` sólo protege estructuras tocadas desde múltiples goroutines:

```text
pending queue
```

No se utiliza para serializar llamadas arbitrarias a Goja desde diferentes goroutines.

Esa sería una arquitectura equivocada.

---

# 38. Testing — frontend

```text
Transform_removesTypeAnnotations
Transform_acceptsBasicTypeScript
Transform_rejectsInvalidSyntax
```

No se compara el JavaScript completo generado por esbuild.

---

# 39. Testing — runtime básico

```text
Run_executesJavaScript
Run_consoleLogWritesToStdout
Run_consoleLogFormatsPrimitiveArguments
Run_propagatesUncaughtException
```

---

# 40. Testing — owner loop

```text
Loop_runsEntryOnOwner
Loop_postExecutesQueuedTask
Loop_preservesSequentialPostOrder
Loop_refKeepsRuntimeAlive
Loop_exitsWhenIdle
Loop_completionRunsBeforeFinalUnref
Loop_propagatesTaskError
```

No se intentará inspeccionar un goroutine ID interno de Go.

La propiedad de ownership se prueba por diseño y comportamiento: sólo callbacks ejecutados por `Run` reciben acceso al VM.

---

# 41. Testing — Promise settlement

Test crítico:

```text
Runtime_resolvesPromiseThroughPostedCompletion
```

Debe usar Goja real.

Debe comprobar:

```text
Promise created on owner
worker runs concurrently
worker does not touch VM
worker Post completion
resolve called on owner
.then continuation runs
loop exits only after completion
```

No mocks.

---

# 42. Testing — race detector

Además de:

```bash
go test ./...
```

la implementación del loop debe validarse con:

```bash
go test -race ./...
```

El race detector no demuestra semántica correcta de Goja, pero sí ayuda a detectar errores en `pending`, señales y coordinación Go.

---

# 43. Test vertical

El caso principal sigue siendo:

```text
main.ts
 ↓
CLI
 ↓
frontend real
 ↓
owner loop real
 ↓
Goja real
 ↓
console.log real
 ↓
stdout buffer
```

El loop no debe requerir que el programa use async para funcionar.

Con `refs == 0` y `pending == 0`, termina inmediatamente después de ejecutar el entrypoint.

---

# 44. Dependency flow

Permitido:

```text
cmd/dou
 ├── internal/frontend
 └── internal/runtime

internal/frontend
 └── esbuild

internal/runtime
 └── goja
```

No permitido:

```text
frontend → runtime
runtime → frontend
runtime → cmd
frontend → cmd
```

---

# 45. ADR-M0-001 — Goja único engine

**Decisión:** Dou depende directamente de Goja.

**Consecuencia:** no engine interface, registry ni adapter.

---

# 46. ADR-M0-002 — esbuild sólo para lowering

**Decisión:** usar `api.Transform` para `.ts → JS`.

**Consecuencia:** no bundling, no package resolution, no Build API.

---

# 47. ADR-M0-003 — owner único

**Decisión:** toda interacción con una instancia de Goja ocurre dentro del owner loop de Dou.

**Razón:** Goja no es goroutine-safe.

**Consecuencia:** los workers nunca reciben `*goja.Runtime` ni valores Goja.

---

# 48. ADR-M0-004 — `Post` como único reingreso cross-goroutine

**Decisión:** una goroutine externa que necesita afectar JavaScript publica una tarea.

**Consecuencia:** no existen llamadas directas worker → Goja.

---

# 49. ADR-M0-005 — refs para lifecycle

**Decisión:** trabajo host todavía pendiente toma una referencia antes de salir del owner y la libera en una tarea posteada al completar.

**Consecuencia:** el runtime no termina antes de recibir una completion legítima.

---

# 50. ADR-M0-006 — Promise jobs pertenecen a Goja

**Decisión:** Dou no crea ni drena una microtask queue propia.

**Consecuencia:** Promise settlement ocurre en el owner usando las APIs de Goja y se valida mediante tests reales.

---

# 51. ADR-M0-007 — loop propio mínimo

**Decisión:** no depender de `goja_nodejs/eventloop`.

**Consecuencia:** M0 implementa sólo owner, Post, refs, pending y wake.

---

# 52. Orden de implementación

```text
Commit 1  bootstrap Go + test hello world RED
Commit 2  CLI/read .ts
Commit 3  frontend esbuild Transform
Commit 4  Runtime + Goja + console.log
Commit 5  owner loop mínimo
Commit 6  Post + pending + wake
Commit 7  Ref/Unref + idle lifecycle
Commit 8  Promise settlement integration test
Commit 9  failure paths
Commit 10 race tests / cleanup / docs
```

No se agrega una feature nueva durante el refactor final.

---

# 53. Criterios de revisión de PR

Cada cambio debe responder:

```text
¿Qué escenario BDD implementa?
¿Quién es el owner de Goja aquí?
¿Alguna goroutine externa toca Goja o un goja.Value?
¿La completion vuelve mediante Post?
¿El trabajo pendiente tomó Ref antes de salir?
¿Unref ocurre después de encolar/entregar completion?
¿Se está agregando una segunda cola de microtasks?
¿Se está copiando una abstracción de Bento sin necesidad?
¿Se está implementando una API async pública antes de su milestone?
```

---

# 54. Definition of Done técnica

```text
[ ] go build ./cmd/dou pasa
[ ] go test ./... pasa
[ ] go test -race ./... pasa
[ ] dou run main.ts funciona
[ ] sólo .ts es entrypoint M0
[ ] esbuild sólo aparece en internal/frontend
[ ] sólo se usa esbuild Transform para lowering
[ ] JS permanece en memoria
[ ] runtime depende directamente de Goja
[ ] existe un goja.Runtime por ejecución
[ ] existe un único owner lógico del VM
[ ] ejecución inicial entra por el owner loop
[ ] Post es seguro desde otras goroutines
[ ] Post sólo encola; no ejecuta Goja en el producer
[ ] pending se protege con mutex
[ ] mutex no se mantiene mientras se ejecuta Goja
[ ] Ref/Unref sólo mutan lifecycle en el owner
[ ] Post no incrementa refs implícitamente
[ ] completion ocurre antes del Unref final
[ ] loop termina con refs == 0 y pending == 0
[ ] Promise resolve/reject desde host ocurre en owner
[ ] existe test real de Promise continuation
[ ] Dou no implementa microtask queue propia
[ ] console.log usa io.Writer
[ ] CLI controla stderr
[ ] errores normales usan error
[ ] no existe engine abstraction
[ ] no existe frontend registry
[ ] no se depende de goja_nodejs
[ ] no existen timers públicos
[ ] no existe I/O público
[ ] no existe module system
[ ] no existe Node compatibility
[ ] .ts → Goja puede trazarse en menos de cinco minutos
```

---

# 55. Arquitectura resultante de M0

```text
                        TypeScript
                            │
                            ▼
                        frontend
                            │
                            ▼
                      JavaScript
                            │
                            ▼
                    ┌───────────────┐
                    │  Dou Runtime  │
                    │               │
                    │ owner loop    │◄──────── Post ─────── Go goroutines
                    │ refs          │                       future host work
                    │ pending       │
                    └───────┬───────┘
                            │
                            ▼
                      goja.Runtime
                            │
                            ▼
                       JavaScript
```

Esta es la base sobre la que después pueden aparecer timers, filesystem, HTTP o cualquier host API async sin cambiar la regla central.

> Go hace el trabajo concurrente. Dou controla el lifecycle. Goja ejecuta JavaScript en un único owner.
