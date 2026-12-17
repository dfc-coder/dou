# Spec Delta

## Purpose

Acotar CPU, pila, heap, salida y operaciones pendientes de un programa Dou con límites deterministas impuestos por el propio intérprete, sin que el programa pueda capturarlos ni eludirlos con `try/catch`.

## ADDED Requirements

### Requirement: Catchable call depth limit
Una recursión que excede el límite de profundidad SHALL lanzar un `RangeError` con mensaje `Maximum call stack size exceeded`, capturable por `try/catch`, y el proceso SHALL seguir ejecutable. El límite SHALL cubrir llamadas simples, métodos, getters, setters, `valueOf`/`toString` invocados por coerción, constructores y continuaciones `async`. El proceso SHALL NOT terminar con un desbordamiento fatal de la pila de Go.

#### Scenario: Recursión simple
- **WHEN** se ejecuta `function f(){ return f() } try { f() } catch (e) { console.log(e instanceof RangeError, e.message) }`
- **THEN** imprime `true Maximum call stack size exceeded` y el proceso termina con código 0

#### Scenario: Recursión por getter y por new
- **WHEN** un getter se referencia a sí mismo o un constructor se instancia a sí mismo sin tope, dentro de `try/catch`
- **THEN** se captura un `RangeError` y la ejecución continúa

#### Scenario: Recursión legítima profunda
- **WHEN** una función recursa con profundidad menor que el límite documentado
- **THEN** completa con el resultado correcto

### Requirement: Execution budget termination
Cuando se excede el tiempo (`--max-time`), el heap (`--max-heap`), la salida (`--max-output`) o la pila configurable (`--max-stack`), la ejecución SHALL terminar con un mensaje en stderr que nombre el límite, con el código de salida 2, y SHALL NOT ser capturable por `try/catch`, `catch` de Promises ni ejecutar bloques `finally` del programa.

#### Scenario: Bucle infinito con deadline
- **WHEN** se ejecuta `while (true) {}` con `--max-time=200ms`
- **THEN** el proceso termina con código 2 en un tiempo cercano al límite y stderr indica `max-time`

#### Scenario: No capturable
- **WHEN** el bucle está dentro de `try { while (true) {} } catch {} finally { console.log("x") }` con `--max-time`
- **THEN** el proceso termina con código 2 y no imprime `x`

#### Scenario: Deadline con la VM inactiva
- **WHEN** el programa espera `await dou.sleep(60000)` con `--max-time=200ms`
- **THEN** el proceso termina con código 2 sin esperar el sleep

#### Scenario: Salida excesiva
- **WHEN** el programa imprime más bytes que `--max-output`
- **THEN** termina con código 2 y no escribe más allá del límite

### Requirement: Allocation guards
Una única asignación solicitada por el programa (array, string repetida o concatenada, `Uint8Array`, lectura de archivo, cuerpo HTTP) que exceda el tope por asignación SHALL lanzar `RangeError` capturable antes de reservar memoria.

#### Scenario: String gigante
- **WHEN** se ejecuta `"x".repeat(2**31)` dentro de `try/catch`
- **THEN** se captura un `RangeError` y el proceso no consume el tamaño pedido

### Requirement: Heap budget
Con `--max-heap`, el runtime SHALL terminar la ejecución cuando el heap vivo exceda el límite, comprobando tras una recolección antes de decidir para no terminar por basura recolectable.

#### Scenario: Crecimiento sostenido
- **WHEN** un programa acumula arrays en un bucle con `--max-heap=64MiB`
- **THEN** termina con código 2 indicando `max-heap`

#### Scenario: Basura recolectable
- **WHEN** un programa crea y descarta grandes objetos sin retenerlos
- **THEN** no termina por heap

### Requirement: Pending operation quotas
El número de operaciones de host pendientes, timers vivos, servidores y peticiones salientes simultáneas SHALL estar acotado; al excederse, la operación SHALL rechazar con `RangeError` capturable sin encolarse y sin dejar referencias pendientes que impidan terminar el programa.

#### Scenario: Cuota de timers
- **WHEN** el programa crea más timers que el límite
- **THEN** la creación excedente lanza `RangeError` y los timers ya creados siguen funcionando

#### Scenario: Rechazo no cuelga
- **WHEN** se rechazan operaciones por cuota y luego terminan las demás
- **THEN** el proceso termina sin colgarse
