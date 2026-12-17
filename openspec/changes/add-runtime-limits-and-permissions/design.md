# Design

## Contexto y requisitos

- **Usuario**: quien ejecuta TypeScript propio o de terceros con `dou run` y quiere mínimo privilegio y límites predecibles. **Tarea**: restringir autoridad y recursos sin perder rendimiento.
- **Carga asumida**: hasta ~10^5 timers vivos, ~10^4 conexiones HTTP concurrentes, bucles de 10^8 iteraciones. Un solo hilo de VM; host I/O en goroutines que publican tareas en la cola.
- **Garantía afirmable**: en proceso, "mínimo privilegio para código semi-confiable"; **no** es un límite frente a un bug del intérprete o de `tsc` (ver Non-Goals). Se redacta así en README.

## Modelo de amenazas (T0 en proceso)

| Frontera | Activo | Abuso | Control |
|---|---|---|---|
| `dou.fs` | archivos | `..`, symlinks, `/dev/zero` | `os.Root` por concesión, tope de tamaño |
| `dou.http.request` | red interna, metadatos | SSRF, DNS rebinding, redirecciones, proxy del entorno | allow-list host:puerto + `Dialer.Control` sobre la IP real, `Proxy=nil`, revisión por salto |
| `dou.http.serve` | puertos | bind a todas las interfaces | allow-list de bind, loopback por defecto, tope de conexiones |
| `dou.env` | secretos | enumerar variables | allow-list por nombre |
| carga de módulos | archivos | `import "../../x"`, `node_modules` ancestro | raíz confinada con `os.Root` |
| `tsc` | entorno | heredar secretos | entorno limpio (siempre) |
| VM | CPU, pila, heap, salida | bucles, recursión, asignaciones | combustible, profundidad, guardas, tope |

## Decisiones y estructuras de datos

**D1 — Profundidad.** Contador entero en el runtime (dueño único: sin atómico), incrementado en `resume()` (único paso de toda llamada JS: funciones, getters, `valueOf`, constructores, continuaciones async). Al exceder: `RangeError` capturable, normal. Límite calibrado midiendo bytes de pila de Go por frame JS para quedar muy por debajo de `debug.SetMaxStack`, que se fija como último recurso (sigue siendo fatal). Las recursiones solo-Go (JSON, `toString` de arrays anidados) quedan documentadas como gap.

**D2 — Timers: heap mínimo tipado.** `[]*timer` con clave `(deadline monotónico, seq)` y `index` en cada nodo para `clearTimeout` O(log n) sin recorrer; `seq` da orden FIFO estable para vencimientos iguales. Un único `time.Timer` rearmado al mínimo; el event loop espera en un único `select` {cola de tareas, timer, ctx}. Sustituye goroutine+canal por timer. `dou.sleep` usa el mismo heap. Intervalos reprogramados a `inicio del callback + periodo` (como Node, mínimo 1 ms, sin ráfagas de recuperación); el vencimiento se evalúa contra un instante fijado al iniciar cada lote para que un intervalo lento no monopolice el bucle. Las tareas de host se ejecutan en lotes acotados (64) entre pasadas de timers, para que un flujo continuo de I/O no deje sin turno a los timers. Heap hecho a mano con genéricos, no `container/heap` (evita boxing por `any`). Complejidad: insertar/cancelar O(log n), disparo O(log n), memoria O(n) sin goroutines.

**D3 — Microtasks: anillo.** Buffer circular de potencia de 2 con `head`/`len`, FIFO, crece por duplicación y conserva capacidad entre vueltas: cero asignaciones en régimen estable frente a `r.microtasks = nil` por vuelta. Se mantiene el orden de ejecución.

**D4 — Cola host→VM: se conserva `chan nativeHostTask`.** Es el MPSC idiomático de Go, aplica contrapresión y el consumidor único ya es la VM. Cambiarlo no tiene ganancia medida.

**D5 — Combustible con sondeo amortizado.** Un `int32` decrementado en back-edges (`Jump`/`JumpIfFalse`/`JumpIfTrue` con destino ≤ ip) y en la entrada de `resume`. Al llegar a 0: ruta lenta que revisa `ctx`, deadline (`time.Since`, monótono), heap y recarga el combustible (~2^14). Sin goroutine vigilante ni atómicos en el camino caliente. Con la VM inactiva esperando I/O, el deadline lo cubre el `select` del event loop (D2). Terminación: error distinto de `nativeException`, que `routeException` no enruta y `finally` no ejecuta; sale con código de salida propio.

**D6 — Heap.** (a) Guarda de asignación única en ~15 sitios (array, `String.repeat/pad`, concat, `Uint8Array`, `readFile`, JSON, cuerpos HTTP): `RangeError` si excede `maxAlloc`. (b) Sondeo en ruta lenta con `runtime/metrics` (`/memory/classes/heap/objects:bytes`); si excede `--max-heap`, un `runtime.GC()` y relectura de `/gc/heap/live:bytes` antes de terminar (evita falsos positivos por basura). (c) `debug.SetMemoryLimit` como respaldo suave. (d) Las asignaciones grandes cobran combustible proporcional a su tamaño (`charge`): sin esto, un bucle de arrays de 100 KB superaba el sondeo por gigabytes (medido: 1,6 GB de RSS con `--max-heap=64MiB`; con cobro y sondeo por lectura, 87 MB). Solo se limita la frecuencia de los GC forzados (20 ms), no la lectura de métricas. El tope duro lo da el entorno (cgroup/Job), fuera de alcance. Sin contabilidad por objeto.

**D7 — Cuotas.** Enteros en el hilo de la VM (sin atómicos): operaciones pendientes, timers (`len(heap)`), servidores, peticiones salientes simultáneas. Valores por defecto: 262 144 timers (medido: ~800 B por timer, ~210 MB al tope), 65 536 operaciones pendientes, 64 servidores, 1 024 peticiones salientes. Fallo rápido con `RangeError` (no se encola) y `unref` correcto en rechazo. Salida: contador de bytes en `console.log`/stdout con truncado y terminación al excederse.

**D8 — Política única y central (default-deny).** `runtime.Permissions` es una estructura inmutable creada una vez en `cmd/dou` y compartida por referencia con el runtime; no existe ninguna API del programa para modificarla. Cada operación del host pasa por un único punto (`Permissions.CheckRead/Write/Net/Bind/Env`) *antes* del adaptador: `Operación → Check → ALLOW/DENY → adaptador`; los adaptadores no validan por su cuenta. El valor cero de `Permissions` deniega todo (también a quien use el paquete como biblioteca); `runtime.AllowAll()` existe para pruebas y para `--allow-all`. Estructuras: `env` como `map[string]struct{}`; concesiones de fs como slice ordenado por longitud descendente, cada una con su `*os.Root` abierto una vez; red como lista de `{host, puerto|*}` más `[]netip.Prefix` reservados (`netip.Addr` es un valor, sin asignaciones); con pocas concesiones el slice supera a un trie por localidad de caché. La denegación lanza un `Error` con `name = "PermissionDenied"` capturable (a diferencia de los presupuestos de D5): es una decisión del programa, no un agotamiento. El namespace `dou` mantiene siempre su forma; así los programas fallan con un mensaje que nombra el flag y no con `undefined is not a function`.

**D9 — Egreso de red.** `Transport.Proxy=nil`; el host se comprueba contra la política antes de resolver; `DialContext` usa `net.Dialer.Control`, que valida la dirección real de cada conexión contra los rangos reservados (IANA special-purpose, IPv4 mapeado, NAT64) salvo concesión explícita de esa IP o de `localhost`; `CheckRedirect` reaplica la política en cada salto; no se define `DialTLSContext` (evitaría `Control`).

**D10 — Módulos.** La raíz de módulos (`--module-root`, por defecto el directorio del entrypoint; debe contener al entrypoint) se abre con `os.OpenRoot` y el cargador (`internal/module`) lee fuentes con `Root.Open`/`ReadFile` relativos a ella, también en la resolución de paquetes (`node_modules` solo dentro de la raíz, sin ascender). Es independiente de `--allow-read`. La API `module.Build(entry)` pasa a confinar por defecto a `Dir(entry)`; `module.BuildWithRoot(entry, root)` añade la raíz explícita. El compilador TypeScript recibe la ruta del archivo y lee por su cuenta: la ventana entre la lectura confinada de Dou y la del compilador (TOCTOU) y las lecturas internas del compilador (resolución de tipos, `tsconfig`) quedan fuera del confinamiento de Dou y se documentan como límite.

**D11 — CLI.** `dou run [flags] archivo.ts [args...]`: los flags solo antes del archivo; lo posterior sigue siendo del programa. Permisos: `--allow-read|write|net|bind|env[=lista]`, `--allow-all`, `--module-root=dir`. Los límites (`--max-*`) son independientes de los permisos. Esto cambia el comportamiento de `dou run` respecto del estado actual (autoridad completa): proyecto en fase alfa, se documenta como cambio incompatible en README y los scripts de `bench/` pasan a usar los flags correspondientes. No se añade ninguna capacidad nueva (p. ej. procesos externos) solo para ponerle permisos.

## Trade-offs

- Timers en la VM, no en goroutines: se gana memoria y orden determinista; se pierde que un callback largo retrase timers posteriores (ya es semántica JS).
- Combustible solo en back-edges y llamadas: no cubre builtins Go largos (sort, `repeat`, regex); mitigado con guardas de tamaño; carga proporcional de combustible en builtins queda como evolución.
- `os.Root` impide `..`/symlinks pero no mounts/bind mounts ni deniega subrutas dentro de una concesión.
- Heap en proceso es mejor esfuerzo; garantía dura requiere cgroup/Job externo.

## Non-Goals

Landlock/seccomp en un hijo, namespaces/cgroups, prompts, deny-within-allow, compartimentos por dependencia, VM multihilo, pool de workers, `errgroup`, cambiar la cola host→VM, coarsening de `Date.now`.

## Evolución

Pasar a un hijo reejecutado con Landlock+seccomp y agente intermediario (`--sandbox`) cuando alguien deba ejecutar código adversarial en multi-tenant, o cuando aparezca un bug de contención; informe de investigación en `/tmp/dou-research-sandbox.md` (no versionado).

## Riesgos

- Calibrar la profundidad máxima por plataforma (tamaño de frame de Go varía por arquitectura): medir en CI.
- `host.ref()`/`unref()` desbalanceado cuelga la ejecución: toda ruta de rechazo de cuota debe liberar.
- El cambio de timers toca el camino async; se cubre con la matriz diferencial de orden y `-race`.
