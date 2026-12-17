# Proposal

## Why

El perfil de `fib(30)` muestra que más de la mitad del tiempo se va en preparar cada llamada, no en ejecutar bytecode: `mallocgc` 25 %, GC en segundo plano 20 %, `nativeEnv.set` 18 % (parámetros, `this`, `arguments` y `__dou_arguments` por nombre, con un mapa creado por llamada) y `growslice` 12 % (la pila de operandos de cada frame arranca vacía). Cada llamada además construye un objeto `arguments` aunque nadie lo lea, y cada creación de closure recorre todo el código de la función para recalcular su layout de slots. En un bucle numérico, `%` usa `math.Mod` (23 %) y `x++`/`x = …` resuelven por nombre recorriendo mapas (≈14 %) aunque la variable ya es un slot.

Este change ataca solo esos costes medidos. No cambia la semántica del lenguaje, ni el tamaño de `NativeValue` (96 B), ni introduce otra VM.

## What Changes

- **Layout por función, calculado una vez**: parámetros, `this` y, solo si el código lo usa, `arguments`/`__dou_arguments` pasan a ser slots del frame; los parámetros se enlazan por índice, sin mapas ni hashing.
- **`arguments` perezoso**: el objeto solo se materializa si la función (o una función anidada) referencia `arguments` o `__dou_arguments` (este último lo usa el lowering de parámetros rest).
- **Pila de operandos reutilizable** para frames síncronos (pool en el runtime), sin retener referencias.
- **Slots en el camino rápido** de `x++`/`--`, asignaciones y comprobación de `const`/TDZ cuando la variable es un slot del frame.
- **Aritmética numérica**: atajo entero para `%` y atajos number–number en operadores binarios, relacionales e igualdad estricta, con la misma semántica.
- **Corrección asociada**: la comprobación de `const` se resuelve en el binding que realmente ocupa el nombre (hoy un parámetro que sombrea una `const` externa lanza `TypeError` al hacer `x++`).

## Capabilities

### New Capabilities
- `call-path-performance`: coste acotado de llamadas y operaciones numéricas básicas, con semántica idéntica.

### Modified Capabilities
<!-- Ninguna. -->

## Impact

- `internal/runtime`: `native.go` (`callWithThis`), `native_async.go` (`startAsyncFunction`), `native_slots.go` (layout), `native_ops.go`, `practical_core.go`, `native_operators.go`/`native_coerce.go` (atajos), nuevo `native_pool.go` si hace falta.
- Sin cambios en `internal/module` ni en el frontend, sin dependencias, sin CGO.
- Fuera de alcance: valor de 16 B (se decide con un perfil nuevo tras este change), celdas de captura, arena de slots compartida, VM por registros. (Implementados dentro del change tras medir: entorno con slots en línea y argumentos como vista de la pila en `popCall`.)
