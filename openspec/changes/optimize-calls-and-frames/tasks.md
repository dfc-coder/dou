# Tasks

Dos incrementos y una revisión. Cada uno: prueba temporal en rojo → verde, medición contra la línea base de este documento (`fib(30)` y bucle de 5 M), `go test ./...`, `-race`, `gofmt`; se eliminan las pruebas temporales y a lo sumo queda una fila en `internal/compatibility/differential_test.go`. Sin commit hasta la revisión.

## 1. Llamadas (`call-path-performance`)

- [x] 1.1 Layout cacheado por función con `this`, `arguments` perezoso y `paramSlots`; enlace de parámetros por índice; pila de operandos reutilizable; medir `fib(30)` antes/después (tiempo, asignaciones, GC) y verificar los escenarios de `arguments`, rest y recursión contra Node.

## 2. Aritmética y variables (`call-path-performance`)

- [x] 2.1 Camino rápido por slot en `x++`/asignación, `const` por binding propietario, atajos numéricos para `%`, binarios, relacionales e igualdad estricta; medir el bucle de 5 M antes/después y verificar escenarios numéricos y de `const` contra Node.

## 3. Revisión final

- [x] 3.1 Suite completa (`go test ./...`, `-race`, `gofmt -l .`, `go vet`, build sin CGO, baseline de compatibilidad), benchmarks B2 sin regresión y una revisión independiente (`reviewer` fresco) del diff contra specs y `design.md`; sin commit ni push hasta la aprobación.
