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
│   ├── DESIGN-LAW.md
│   ├── THESIS.md
│   └── milestones/
│       └── M0/
│           ├── BDD.md
│           └── SDD.md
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
func New(stdout io.Writer) (*Runtime, error) {
    vm := goja.New()

    r := &Runtime{
        vm:     vm,
        stdout: stdout,
    }

    r.loop = newEventLoop(vm)

    if err := r.installConsole(); err != nil {
        return nil, err
    }

    return r, nil
}
```

El runtime queda listo para ejecutar después de `New()`.

Los fallos esperables de inicialización se devuelven como `error`; no se convierten en `panic`.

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
func (l *eventLoop) post(fn task)
```

`Post` es seguro desde cualquier goroutine.

Implementación conceptual:

```go
func (l *eventLoop) post(fn task) {
    l.mu.Lock()
    l.pending = append(l.pending, fn)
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
func (l *eventLoop) ref()
func (l *eventLoop) unref()
```

`refs` se modifica únicamente desde el owner.

No necesita mutex.

Un `Unref` sin `Ref` previo representa una invariante interna rota y puede hacer `panic`; no es un error operativo recuperable.

---

# 20. Protocolo de una futura operación async

El patrón obligatorio será:

```go
loop.ref()

go func() {
    result, err := blockingWork()

    loop.post(func(vm *goja.Runtime) error {
        defer loop.unref()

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
func (l *eventLoop) run(entry task) error
```

Pseudoimplementación:

```go
func (l *eventLoop) run(entry task) error {
    if err := entry(l.vm); err != nil {
        return err
    }

    for {
        for _, fn := range l.takePending() {
            if err := fn(l.vm); err != nil {
                return err
            }
        }

        if l.refs == 0 && !l.hasPending() {
            return nil
        }

        if l.hasPending() {
            continue
        }

        <-l.wake
    }
}
```

La implementación vuelve a comprobar pending antes de dormir.

El protocolo `Ref` garantiza que un producer legítimo que todavía no publicó su completion mantiene al loop vivo.

---

# 24. `Runtime.Run`

Conceptualmente:

```go
func (r *Runtime) Run(filename string, source []byte) error {
    return r.loop.run(func(vm *goja.Runtime) error {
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

Dou utiliza:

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

Para futuras host APIs, Promise y sus callbacks se manipulan únicamente en el owner.

Si el resultado llega desde otra goroutine:

```go
go func() {
    result := work()

    loop.post(func(vm *goja.Runtime) error {
        defer loop.unref()
        return deliverPromise(vm, result)
    })
}()
```

`resolve` y `reject` nunca se llaman directamente desde el worker.

---

# 27. `console.log` y errores de salida

`console.log` escribe en el `io.Writer` inyectado al runtime.

Los argumentos primitivos se convierten a string y se escriben separados por espacios.

M0 no intenta reproducir `util.inspect`, placeholders o formatting avanzado de Node/browser.

Un error del `io.Writer` no se ignora.

Como el fallo ocurre dentro de una llamada JavaScript, Dou lo convierte en una excepción JavaScript mediante Goja. Esto permite dos comportamientos coherentes:

```text
console.log falla y JS no captura
    ↓
Runtime.Run retorna error
    ↓
CLI escribe stderr y sale != 0
```

O bien:

```text
try/catch en JavaScript
    ↓
la excepción host es capturable
    ↓
el programa puede decidir cómo continuar
```

El `panic` utilizado por Goja para lanzar esa excepción pertenece a la frontera de excepción de Goja y no representa un panic normal de Dou escapando al usuario.

---

# 28. Política de errores

Dou sigue tres fronteras:

```text
fallo esperado de Go      → error
fallo host dentro de JS   → JavaScript exception
invariante interna rota   → panic
```

Ejemplos:

```text
archivo inexistente       → error
TypeScript inválido       → error
fallo al instalar host API→ error
JS uncaught exception     → error devuelto por Goja
stdout falla dentro de JS → JS exception
Unref sin Ref             → panic
```

No existe `recover` global para ocultar bugs internos.

---

# 29. CLI y stderr

La CLI posee la presentación de errores.

Frontend y runtime retornan errores; no escriben diagnósticos directamente a stderr.

La CLI usa early returns:

```text
parse args
  error → stderr + status 1
read file
  error → stderr + status 1
transform
  error → stderr + status 1
runtime.New
  error → stderr + status 1
runtime.Run
  error → stderr + status 1
success → status 0
```

La ayuda mínima es:

```text
usage: dou run <file.ts>
```

---

# 30. Testing

M0 debe probar como mínimo:

```text
frontend
  TypeScript lowering
  syntax errors
  semantic mismatch does not imply type checking

runtime
  JavaScript execution
  console.log primitives
  stdout failure as catchable JS exception
  uncaught exception propagation
  real Promise settlement through Post

event loop
  entry on owner
  Post from goroutine
  same-producer order
  Ref keeps runtime alive
  idle exit
  completion before final Unref
  task error propagation

CLI
  hello world
  no generated main.js
  bad command / args
  missing file
  non-.ts entry
  frontend error
  runtime exception
```

Además:

```bash
go test ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/dou
```

El smoke test CI ejecuta el binario con `PATH=/nonexistent` para probar que Node, npm, tsc o un executable de esbuild no son requisitos de ejecución.

---

# 31. ¿Cómo lo harían los creadores de Go?

### Solución técnicamente posible

Podríamos construir M0 con un `Engine` abstracto, un scheduler separado, factories, interfaces para frontend/runtime, un event loop genérico, una capa de errores propia y adaptadores para cada host API.

También podríamos ocultar errores de I/O o convertir todos los panics en errores mediante un `recover` global.

### Solución alineada con Go

Usar directamente las primitivas que resuelven el problema actual:

```text
esbuild Transform para lowering
Goja directo para ejecución
Runtime concreto
owner loop pequeño
sync.Mutex sólo para pending
chan struct{} para wake
io.Writer para stdout
error para fallos esperables
panic sólo para invariantes internas
```

La concurrencia no se resuelve volviendo Goja “thread-safe”; se resuelve estableciendo ownership.

### Decisión de Dou

M0 mantiene una sola ruta:

```text
.ts
 ↓
frontend.Transform
 ↓
Runtime
 ↓
owner loop
 ↓
Goja
```

Las tres primitivas de lifecycle tienen responsabilidades separadas:

```text
Post  → trabajo listo para el owner
Ref   → trabajo futuro todavía pendiente
Unref → ese trabajo futuro terminó su lifecycle
```

No se agrega una abstracción de frontend para el eventual reemplazo de esbuild por TypeScript-Go. Esa abstracción sólo se evaluará cuando exista una segunda implementación real que deba convivir o reemplazar la actual.

### Qué estamos deliberadamente NO construyendo

```text
Engine abstraction
Frontend interface/registry
scheduler package
Node compatibility
CommonJS
module resolver
bundler
public async APIs
timers
filesystem
networking
HTTP
second microtask queue
global panic recovery
```

### Evidencia

- **Principio documentado:** Go trata los errores como valores y favorece manejo explícito de fallos esperables.
- **Principio documentado:** goroutines, channels, mutexes e interfaces son primitivas pequeñas; no requieren un framework para ser útiles.
- **Restricción documentada por Goja:** una instancia de `goja.Runtime` debe usarse por una goroutine a la vez, y sus Promises/resolvers deben respetar la misma propiedad.
- **Inferencia para Dou:** un owner explícito y una cola pequeña son suficientes para respetar Goja sin introducir una abstracción general de scheduler.
- **Inferencia para Dou:** `runtime.New` debe retornar `error` para fallos esperables de inicialización; `panic` queda reservado para una invariante rota como `Unref` desbalanceado.

### Desviaciones y justificación

Ninguna.

---

# 32. Definition of Done técnico

```text
[ ] package frontend importa esbuild; ningún otro package lo hace
[ ] sólo se usa api.Transform
[ ] JavaScript permanece en memoria
[ ] Runtime depende directamente de Goja
[ ] Runtime.New devuelve (*Runtime, error)
[ ] existe un único goja.Runtime por Runtime
[ ] existe un único owner lógico
[ ] worker goroutines no manipulan Goja
[ ] Post sólo encola y despierta
[ ] mutex protege pending, no Goja
[ ] callbacks se ejecutan sin mantener el mutex
[ ] refs es owner-only
[ ] unbalanced Unref es panic de invariante
[ ] loop termina sólo con refs=0 y pending=0
[ ] Promise settlement ocurre en el owner
[ ] no existe segunda microtask queue
[ ] console.log usa io.Writer
[ ] errores de stdout no se ignoran
[ ] errores host dentro de JS son excepciones JS
[ ] CLI posee stderr
[ ] CLI usa usage: dou run <file.ts>
[ ] no existe Node/npm/tsc/esbuild executable requerido en runtime
[ ] go test ./... pasa
[ ] go test -race ./... pasa
[ ] CGO_ENABLED=0 go build ./cmd/dou pasa
[ ] no existen abstractions preventivas de engine/frontend/scheduler
[ ] el diseño cumple docs/DESIGN-LAW.md
```

M0 queda preparado para que M1 agregue composición de programas sin convertir el núcleo actual en una plataforma genérica antes de necesitarla.
