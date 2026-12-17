# Design

## Contexto y medidas (perfil de hoy, `fib(30)` y bucle `i % 3 === 0` ×5 M)

| Coste | fib(30) | bucle |
|---|---|---|
| `mallocgc` + GC en segundo plano | 25 % + 20 % | — |
| `nativeEnv.set` (por nombre, mapa por llamada) | 18 % | — |
| `growslice` desde `push` | 12 % | — |
| `math.Mod` | — | 23 % |
| `mapaccess` (UpdateLocal/Assign por nombre) | 4 % | ~14 % |
| `push`/`pop` (copias de 96 B) | — | 21 % |

Requisito: reducir el coste por llamada y por operación numérica sin cambiar la semántica observable. Carga: miles de millones de operaciones de bytecode; las llamadas profundas (10 000 frames) ya están acotadas.

## Decisiones

**D1 — Layout cacheado por función.** `newNativeSlotLayout` se ejecuta hoy en cada `MakeFunction`. Se cachea por `*module.NativeFunction` en el runtime (la VM es de dueño único: un `map` sin lock). El layout añade `this` (si la función no es flecha), `arguments`/`__dou_arguments` (solo si se usan) y una tabla `paramSlots []int` (slot de cada parámetro; los duplicados resuelven al mismo slot y gana el último, como hoy).

**D2 — `arguments` perezoso.** Se calcula una vez por función con un recorrido del código propio y de las funciones/clases anidadas alcanzables (una flecha usa el `arguments` de la función que la contiene, así que el análisis es conservador: cualquier instrucción con `Text == "arguments"` o `"__dou_arguments"`). Si no se usa, no se construye el array por llamada. Los slots nacen en `Undefined` (valor cero de `NativeValue`), por lo que se elimina el bucle de inicialización.

**D3 — Pila de operandos reutilizable.** Pool LIFO de slices en el runtime solo para frames síncronos que terminan (los frames async suspendidos conservan la suya). Al devolverla se limpia hasta su capacidad para no retener referencias; las pilas con capacidad mayor de 64 elementos se descartan y el pool guarda como máximo 64. Se descartó una pila contigua compartida con `Base` por frame: un `await` suspende el frame y obligaría a copiarlo; el pool evita esa complicación con el mismo efecto sobre `growslice`.

**D4 — Camino rápido por slot.** `NativeUpdateLocal` entra en la asignación de `Count = slot+1` del layout. `opUpdateLocal`, `opAssignLocal` usan el slot cuando `f.env == f.rootEnv && Count > 0`, comprobando TDZ y `const` solo en `f.env` (la propia variable), sin recorrer cadenas de entornos. La ruta por nombre se conserva para el resto.

**D5 — `const` por binding propietario.** `isNativeConstBinding` se detiene en el primer entorno que contiene el nombre (slot o dinámico) y consulta solo su `constants`. Corrige el falso `TypeError` de parámetros que sombrean una `const` externa; verificado contra Node.

**D6 — Atajos numéricos.** `%`: si ambos operandos son enteros exactos (|x| < 2^53) y el divisor ≠ 0 se usa `int64`, devolviendo `-0` cuando el dividendo es negativo o `-0` y el resto es 0; en cualquier otro caso `math.Mod`. `+ - * /`, relacionales y `===`: si ambos operandos son `NativeNumber` se resuelven inline sin pasar por `toPrimitive`.

## Trade-offs

- Entorno y slots se asignan juntos para funciones de hasta 8 slots (`nativeEnv2/4/8`): una asignación menos por llamada; medido sin regresión de retención (300 k closures: 236–438 MB frente a 588–1198 MB). `popCall` pasa los argumentos como vista de la pila cuando el destino es una función de script, que los copia a sus slots; revisado que ningún destino los retiene.
- El valor de 16 B no entra: es el cambio más invasivo (≈800 referencias) y el perfil de llamadas apunta a otro sitio.
- El análisis de `arguments` es conservador: puede materializarlo en funciones que no lo usan pero contienen una flecha que sí.

## Riesgos

- Slots nuevos (`this`, `arguments`) cambian qué nombres resuelven por el camino rápido: se cubre con el test de flujo existente, la matriz diferencial y revisión independiente.
- El pool de pilas no debe retener valores ni compartir pila entre frames vivos: reentrada por callbacks de builtins, excepciones y async.
