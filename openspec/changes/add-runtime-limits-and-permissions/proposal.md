# Proposal

## Why

Un programa Dou tiene hoy la autoridad completa del proceso y ningún límite de recursos: una recursión sin tope termina el proceso con un error fatal de Go que `try/catch` no puede capturar; un bucle infinito, una asignación enorme o miles de timers no tienen presupuesto; `dou.fs` lee rutas crudas; `dou.http.request` alcanza cualquier IP (SSRF, metadatos cloud) y sigue el proxy del entorno; `tsc` hereda todo el entorno, incluidos secretos. Además, cada timer y cada `sleep` lanzan una goroutine con su canal y la cola de microtasks pierde su capacidad en cada vuelta del event loop, lo que impide acotar recursos de forma barata y deja sin resolver el orden de timers con igual vencimiento (gap declarado en `docs/COMPATIBILITY.md`).

El objetivo es un runtime que aproveche el hardware sin sacrificar seguridad: estructuras de datos adecuadas para el patrón de acceso real, una autoridad cerrada en los puntos de paso del host y presupuestos deterministas impuestos por el propio intérprete. Este change cubre solo la capa en proceso; no introduce un límite de seguridad frente a un bug del intérprete (ver Non-Goals en `design.md`).

## What Changes

- **Profundidad de llamadas** (siempre activa): `RangeError: Maximum call stack size exceeded` capturable en lugar de caída fatal; es también una corrección de conformidad.
- **Event loop**: heap mínimo de timers con un único `time.Timer` y un único punto de espera (sin goroutine por timer ni por `sleep`), orden estable FIFO para vencimientos iguales, cola de microtasks tipo anillo que conserva capacidad.
- **Presupuestos de ejecución**: combustible por back-edge y llamada con sondeo amortizado (deadline, cancelación, heap), guardas de asignación, tope de salida y cuotas de operaciones pendientes/timers/servidores/peticiones; la terminación por presupuesto es no capturable.
- **Permisos de host (default-deny)**: un programa sin flags solo calcula; `fs`, red, servidores y entorno requieren `--allow-read|write|net|bind|env` (o `--allow-all`); una política inmutable y central decide cada operación; `fs` y carga de módulos confinados con `os.Root` (`--module-root`, por defecto el directorio del entrypoint); red con validación de la IP real y sin proxy del entorno; el compilador TypeScript con entorno limpio. Cambio incompatible respecto del estado actual (autoridad completa).
- **Flags de límites**: `--max-time`, `--max-heap`, `--max-stack`, `--max-output`.
- Sin flags, el comportamiento observable actual se conserva salvo el `RangeError` de profundidad, el orden estable de timers y el entorno limpio de `tsc`.

## Capabilities

### New Capabilities
- `execution-limits`: profundidad de llamadas, combustible/deadline, heap, salida y cuotas, con terminación no capturable.
- `event-loop-scheduling`: timers y microtasks con orden determinista y recursos acotados.
- `host-permissions`: política de autoridad del host, confinamiento de fs/módulos, egreso de red, bind y entorno.

### Modified Capabilities
<!-- Ninguna: openspec/specs/ aún no contiene specs archivadas. -->

## Impact

- `internal/runtime`: `native.go` (`resume`, jumps), `native_host.go`, `native_timer.go`, `native_async.go`, `native_http.go`, nuevos `native_budget.go`, `native_policy.go`, `native_timerheap.go`, `native_ring.go`.
- `internal/module`: carga de módulos y resolución de paquetes confinadas a una raíz cuando hay política.
- `internal/frontend/typescript_api.go`: entorno de `tsc`.
- `cmd/dou`: flags antes del archivo; los argumentos posteriores siguen siendo del programa.
- `types/dou.d.ts`, `README.md`, `docs/COMPATIBILITY.md`. Sin dependencias nuevas, sin CGO, sin cambio del invariante native-TypeScript.
- Fuera de alcance: sandbox del kernel (Landlock/seccomp en hijo reejecutado), namespaces/cgroups, prompts, denegar subrutas dentro de una ruta permitida, compartimentos por dependencia, VM multihilo.
