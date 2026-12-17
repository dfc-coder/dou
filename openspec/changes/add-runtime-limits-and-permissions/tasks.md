# Tasks

Cuatro incrementos independientes y una revisión final. Cada incremento: prueba temporal en rojo → verde, medición (benchmarks B2 + los del incremento), `go test ./...`, `-race`, `gofmt`; la prueba temporal se elimina y queda a lo sumo una fila en el test de flujo/diferencial. Sin commit hasta la revisión final.

## 1. Profundidad de llamadas (`execution-limits`)

- [x] 1.1 Contador de profundidad en `resume()` (límite 10 000, `RangeError` capturable, `SetMaxStack` 512 MiB como respaldo), medido por tipo de frame; el frame local de `resumeLoop` bajó de 11 576 B a 880 B con un despachador delgado (cada operación en su método, `*NativeInstruction` sin copia, enrutamiento de excepciones en un único punto): una recursión descontrolada pasó de caer con error fatal de Go (1,06 GB de RSS) a lanzar `RangeError` con 113 MB de pico; README/COMPATIBILITY ajustados (queda como gap la recursión contenida en builtins de Go).

## 2. Event loop (`event-loop-scheduling`)

- [x] 2.1 Heap tipado de timers con índice (`setTimeout`/`setInterval`/`dou.sleep`), único `time.Timer` y único `select` del event loop, anillo de microtasks; benchmark antes/después (asignaciones, goroutines con 100k timers); escenarios del spec y la fila diferencial de orden contra Node en verde; gap "timer ordering" retirado de COMPATIBILITY.

## 3. Presupuestos y cuotas (`execution-limits`)

- [x] 3.1 Combustible con sondeo amortizado, deadline, guardas de asignación, heap con GC previo, tope de salida y cuotas; terminación no capturable con código 2; medir sobrecosto del combustible en B2 (objetivo < 3 %); flags `--max-*`.

## 4. Permisos de host (`host-permissions`)

- [x] 4.1 `runtime.Permissions` (valor cero = deniega todo, `AllowAll()`), punto único de comprobación, flags `--allow-*`/`--allow-all`/`--module-root` antes del archivo, `dou.fs` con `os.Root` por concesión, `dou.env` con lista, `dou.http.request` con política + validación de IP + sin proxy + redirecciones reevaluadas, `dou.http.serve` con `--allow-bind`, carga de módulos confinada con `os.Root` (`module.BuildWithRoot`), entorno limpio y cwd de la raíz para el compilador; pruebas existentes y scripts de `bench/` actualizados con las concesiones necesarias; escenarios del spec en verde (pruebas temporales, luego borradas); README con la garantía honesta, el cambio incompatible y los límites.

## 5. Revisión final

- [ ] 5.1 Suite completa como CI (`go test ./...`, `go test -race ./...`, `gofmt -l .`, `CGO_ENABLED=0 go build ./cmd/dou`, guardas de `.github/workflows`) y una revisión independiente (`reviewer` fresco) del diff contra specs y `design.md`; sin commit ni push hasta aprobación.
