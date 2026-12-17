# Design

## Context

Estado observado leyendo el código (no se pudo ejecutar: este entorno no tiene Go ni el `tsc` fijado; la primera tarea de cada grupo confirma cada punto con una prueba temporal que falla antes de implementar):

- **Scope.** `lowerBlock` aplana los bloques en la lista de sentencias de la función; `ir.VarDecl` no distingue `var`/`let`/`const` (el bridge solo lee `NodeFlags.Let` para rechazar `export let`); el compilador (`internal/module/native.go`) emite `NativeStoreLocal{name}` y el runtime (`nativeEnv`, `native_slots.go`) tiene **un** env por frame con slots resueltos por nombre. No hay hoisting (no existe en el código), TDZ ni const.
- **Coerción.** `nativeBinary` concatena solo si un operando es de *kind* `String`; `nativeNumeric`/`nativeString` son funciones puras sin acceso al frame, por lo que no pueden llamar `valueOf`/`toString` de usuario; `nativeString(number)` usa `strconv 'g'` (que produce `1e-05` y `1.2345675e+06`) para no enteros y `'f'` para enteros (`1e21` sale como `1000000000000000000000`); `**` usa `math.Pow`.
- **Clases.** `lowerClass` genera un objeto-fábrica `{__dou_construct}`: cada `new` crea un objeto, copia ahí los métodos como closures atados a un alias de `this` (`thisBinding`) y marca `__dou_class`. No hay prototipos, `extends` es un gap explícito, `get`/`set`/`super`/`ClassExpression` ni siquiera tienen `SyntaxKind` en `typescript_kinds_runtime.go`, y `typeof Clase` da `"object"`.
- Ya existe infraestructura de evidencia: `internal/compatibility/differential_test.go` compara stdout de Dou con Node (solo en test) y los benchmarks `BenchmarkB2*` miden slots y objetos.

Restricciones: `docs/DESIGN-LAW.md` (sin JS emit/motor JS, una sola ruta, Go stdlib antes que abstracciones, cambios de comportamiento solo por conformidad) y la política de pruebas del operador (pruebas temporales; una sola prueba de flujo permanente).

## Goals / Non-Goals

**Goals:**
- Que los scenarios de los tres specs produzcan la salida de la referencia ECMAScript (Node 22, `--input-type=module`, estricto).
- Que la ruta caliente no empeore: bloques sin declaraciones léxicas y lecturas de slots cuestan lo mismo; las instancias dejan de copiar métodos.
- Entregar tres incrementos independientes (A scope → B coerción → C clases), cada uno verde y documentado.

**Non-Goals:**
- Ver "Fuera de alcance" del proposal: `#privados`, `accessor`, static blocks, decoradores, built-ins base distintos de `Error`, `Symbol`/`BigInt`, API de reflexión (`defineProperty`, descriptores, `getPrototypeOf`, `Proxy`, `Reflect`), claves computadas en clases.
- Errores tempranos de ECMAScript (redeclaración de `let`, `break` fuera de bucle): los reporta el checker de TypeScript; Dou no hace type-checking (contrato vigente).
- Cambiar el contrato `export let` rechazado ni los live bindings cíclicos.
- Honrar `toString`/`valueOf` de usuario dentro de funciones de la stdlib que convierten internamente (`Array.prototype.join`, `console.log`, comparador por defecto de `sort`); sigue siendo un límite documentado (ver Riesgos).

## Decisions

**Pregunta obligatoria (DESIGN-LAW §1): ¿cómo lo harían los creadores de Go?** Principio documentado de Go: preferir datos concretos simples y la librería estándar sobre abstracciones. Inferencia para Dou: pasos de compilación estáticos y un puntero de prototipo + un mapa de accessors, sin frameworks de scopes, de coerción ni de objetos; `strconv`/`math` para los dígitos y la aritmética de float.

### D1. Scopes resueltos en compilación, no en el runtime (increment A)

- IR: `VarDecl` gana `Kind` (`var|let|const`) leído de `NodeFlags` (`Let=1<<0`, `Const=1<<1` en el AST fijado; se verifica contra la revisión fijada); nuevo `BlockStmt{Body}` que sustituye el aplanado en `lowerBlock`; `for`/`for-of`/`for-in`/`catch`/`switch` marcan su scope.
- `nativeCompiler` mantiene una pila de scopes con los nombres declarados (`let/const/class/function` de ese bloque; `var` sube al scope de función/módulo). Un bloque sin declaraciones léxicas no emite nada. Con declaraciones emite `NativeEnterScope{slots}` / `NativeLeaveScope`.
- Cada binding se resuelve en compilación a `(saltos, slot)`; el runtime deja de buscar por nombre en el camino de bindings léxicos (`nativeEnv.get` queda solo para globales/imports). Los slots arrancan con un sentinela interno `nativeUninitialized` (valor de `NativeValueKind` no expuesto a TypeScript) y `LoadLocal`/`StoreLocal`/`typeof` lo comprueban → `ReferenceError`. `const` se marca en compilación: la asignación evalúa el RHS y emite un `Throw TypeError` constante.
- Preludio de hoisting al entrar a función/módulo/bloque: `var` → `undefined`; declaraciones de función → closure ya creado.
- `for (let …)`: scope de cabecera; copia por iteración (nuevo env con los valores actuales antes del `update`) **solo si** cabecera o cuerpo contienen una función/clase/flecha (análisis estático); si no, un único scope. Así el caso típico `for (let i…) { i++ }` no asigna por iteración.
- Control de flujo: el compilador conoce la profundidad de scopes: `break`/`continue` emiten `LeaveScope × (profundidad actual − profundidad del bucle)` (mismo patrón que `cleanups` de `finally`); `nativeHandler` guarda el `env` de `try` y lo restaura al enrutar la excepción; `return` no necesita nada (muere el frame). `await` reanuda el mismo `nativeFrame`, que ya conserva `env`.
- *Alternativa descartada*: renombrar bindings de bloque a slots únicos de función. Es barato pero no da bindings frescos por iteración para closures y aun así necesita TDZ.

### D2. Coerción: operaciones abstractas en un archivo, con entrada consciente del frame (increment B)

- Nuevo `internal/runtime/native_coerce.go` con `ToPrimitive(hint)`, `ToNumber`, `ToString`, `ToPropertyKey`, `IsLooselyEqual`, `IsLessThan`, `Add`, `Exponentiate`, siguiendo ECMA-262 al pie de la letra.
- `nativeString`/`nativeNumeric` puros siguen existiendo para valores no-objeto y para la stdlib. Los operadores, plantillas, `String()`/`Number()` y `ToPropertyKey` pasan por métodos de `nativeFrame` (`f.toPrimitive`, …), que llaman `valueOf`/`toString` con el `f.call` existente. Esto evita agregar un parámetro de frame a cientos de call sites de `nativeString`.
- Número→string: `strconv.FormatFloat(x, 'e', -1, 64)` entrega los dígitos más cortos (Go stdlib, diseño §4) y una función pequeña aplica la maquetación de `Number::toString` (`k`, `n`, umbrales `21` y `-6`). Esto corrige también `console.log` y claves de propiedad porque ya usan `nativeString`.
- String→número: validación de gramática `StringNumericLiteral` escrita a mano (separadores `_`, `inf`/`nan`, hex con signo y `0x` vacío se rechazan antes de `strconv.ParseFloat`, que los aceptaría o interpretaría distinto).
- `Date`: `ToPrimitive` default → string (el runtime ya tiene `nativeDate`).
- *Alternativa descartada*: un hook global/estado en el paquete para que `nativeString` llame a usuario. Oculta propiedad de la ejecución y rompe la regla de ownership (DESIGN-LAW §11).

### D3. Clases con prototipos reales y accessors como entradas de objeto (increment C)

- `nativeObject` gana `proto *nativeObject`, un conjunto opcional de nombres no enumerables y un mapa opcional de accessors (`getter`, `setter`). Lectura: propia (shape) → accessor propio → `proto`. Escritura: si en la cadena hay accessor → llamar setter o `TypeError` (solo getter); si hay dato heredado o ausente → propiedad propia (shadowing). `in`/`hasOwn`/`keys` distinguen propias de heredadas. Ruta caliente: el recorrido de `proto` solo ocurre ante un fallo de propiedad propia.
- Una clase sigue siendo `NativeObjectValue` pero con `data = *nativeClass` (nombre, constructor, padre, `prototype`, plantillas de campos); eso permite `typeof` → `"function"`, `TypeError` sin `new` y `instanceof` por cadena de prototipos. Se eliminan `__dou_construct`/`__dou_class` y el alias `thisBinding`.
- IR: `ClassDecl` pasa a `ClassExpr{Name, Extends, Ctor, Members[]}` (método/getter/setter/campo, estático o no) más `SuperCall`/`SuperMember`; una declaración es un binding `let`-like (TDZ de D1) de una `ClassExpr`. Las expresiones de clase salen casi gratis y habilitan mixins.
- Construcción: `new C` asigna el objeto una sola vez con `proto = newTarget.prototype` y lo pasa como `this` por la cadena; la raíz de la cadena decide el tipo (objeto ordinario o valor `Error`). Cada constructor derivado lleva un flag `thisInitialized` (acceso previo o doble `super()` → `ReferenceError`). Los campos de la base corren antes de su cuerpo; los de la derivada, justo después de que `super()` retorna. Los parameter properties se asignan en el mismo punto. Un constructor implícito reenvía `...args`.
- Métodos: funciones normales (no `lexicalThis`) con `this` por receptor (ya existe `callWithThis`) y un `home` (el prototipo o la clase) para resolver `super.m`. Declaraciones sin cuerpo (sobrecargas, `abstract`) se descartan en el lowering.
- `Error`: `nativeError` recibe un `*nativeObject` opcional para propiedades propias y el `proto` de la subclase; `name`/`message` se resuelven antes por la ruta actual. Otras bases built-in (`Array`, `Map`, `Promise`, …) producen un error no capturable (`fmt.Errorf`, como los demás fallos internos de runtime) para no fingir conformidad.
- Bridge: añadir `SyntaxKind` de `GetAccessor`, `SetAccessor`, `SuperKeyword`, `ClassExpression`, `ExtendsKeyword` y la lectura de `HeritageClause` (hoy cualquier cláusula sin el bit `0x01000000` es un gap; se separa `extends` de `implements`), con valores exactos de la revisión fijada (mismo método que el commit "exact pinned logical assignment SyntaxKind values").
- *Alternativa descartada*: encadenar fábricas (la derivada llama al `__dou_construct` del padre y copia métodos). No expresa accessors ni estáticos heredados, mantiene métodos por instancia (peor memoria, B2) y sigue siendo no conforme con `Object.keys`/`hasOwn`.
- No se expone ninguna API de reflexión; el prototipo solo es observable vía `Clase.prototype`, `obj.constructor` e `instanceof`.

### D4. Verificación (política de pruebas del operador)

Por grupo: (1) prueba diferencial temporal contra Node con los scenarios del spec, mostrada en rojo antes y en verde después; (2) `go test ./...` y los benchmarks `BenchmarkB2*` comparados antes/después; (3) la prueba temporal se elimina. Se conserva **un** caso representativo por capability en `differential_test.go` (3 filas en la tabla existente, no una suite nueva) porque `COMPATIBILITY.md` apoya su claim en esa tabla; es una decisión revocable por el operador. No se mantienen pruebas por borde/rama.

## Risks / Trade-offs

- **Cambios observables en programas que "funcionaban"** (TDZ, `const` real, métodos desligados, claves de `Object.keys`, hoisting) → son correcciones de conformidad; se enumeran en `COMPATIBILITY.md` y en el resumen del PR; no se añade modo de compatibilidad (una sola ruta).
- **Costo de scopes en bucles calientes** → no se emite nada para bloques sin declaraciones; copia por iteración solo con closures; guard: `BenchmarkB2LexicalSlotLoad` y un microbench de bucle `for (let …)` no deben regresar más allá del ruido (se reportan números, no se adivinan).
- **Instrucciones nuevas y tamaño de `NativeInstruction`** (B2 compacto) → resolver `(saltos, slot)` sin crecer la instrucción si es posible (reusar `Index`/`Count`); si no cabe, se decide en la tarea 2.2 con medición.
- **Conversiones de la stdlib sin ToPrimitive de usuario** (`join`, `console.log`) → límite documentado; la corrección de `Number::toString` sí aplica en todas partes. Cerrar el límite requeriría pasar el frame a la stdlib (cambio mayor, no justificado hoy).
- **Recursión por `valueOf`/getters/`super`** → hoy no hay límite de profundidad de llamadas y la recursión infinita ya termina el proceso Go; este cambio no lo empeora de forma nueva (mismo tipo de fallo, más puntos de entrada). Queda fuera de alcance; se anota como límite conocido en `COMPATIBILITY.md`.
- **Alcance grande (tres áreas)** → incrementos independientes con orden A→B→C; cada uno termina con docs + evidencia y puede integrarse sin los siguientes. `extends Error` queda al final del grupo C y puede aplazarse sin invalidar el resto.
- **Valores `SyntaxKind`/`NodeFlags` del AST fijado** → se verifican con una prueba temporal contra el `tsc` fijado antes de usarse; no se asumen por analogía con TypeScript JS.
- **Referencia Node** → solo en tests; versión 22 como en CI; modo módulo para igualar el modo estricto de TypeScript ESM.
- **No ejecutado aún**: ningún comportamiento de este documento se verificó contra el runtime en este entorno (sin Go/`tsc`); el apply debe empezar por la línea base (tarea 1.1).

## Migration Plan

Sin migración de datos. Orden de integración: A → B → C, una rama por grupo o commits atómicos por grupo (`git-workflow-and-versioning`). Rollback: revertir el commit/rama del grupo; los grupos no comparten estado persistente. La actualización de `COMPATIBILITY.md` se hace en el mismo commit que cada grupo para que el claim nunca supere la evidencia.
