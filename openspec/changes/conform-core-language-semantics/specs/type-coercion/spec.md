# Spec Delta

## Purpose

Define las conversiones implícitas y explícitas de ECMAScript (a primitivo, número, string, clave de propiedad, igualdad laxa y comparación relacional) para que el comportamiento observable de Dou coincida con la referencia ECMAScript y no dependa de heurísticas propias.

## ADDED Requirements

### Requirement: Object to primitive conversion
Los operadores `+`, `-`, `*`, `/`, `%`, `**`, unarios `+`/`-`/`~`, bit a bit, relacionales y `==`, y las plantillas, `String()` y `Number()` SHALL convertir objetos con `ToPrimitive`: hint `number` prueba `valueOf` y luego `toString`; hint `string` los prueba en orden inverso; hint `default` se trata como `number`, salvo `Date`, que se trata como `string`. Si ninguno devuelve un primitivo SHALL lanzarse `TypeError` con el mensaje `Cannot convert object to primitive value`.

#### Scenario: valueOf en aritmética
- **WHEN** se ejecuta `console.log(({ valueOf() { return 42 } }) + 1, +{ valueOf() { return "7" } })`
- **THEN** la salida es `43 7`

#### Scenario: Hint string en plantillas
- **WHEN** se ejecuta `const o = { valueOf() { return 1 }, toString() { return "s" } }; console.log(`${o}`, o + "", String(o))`
- **THEN** la salida es `s 1 s`

#### Scenario: Date usa hint string por defecto
- **WHEN** se ejecuta `console.log(typeof (new Date(0) + 1))`
- **THEN** la salida es `string`

#### Scenario: Ninguna conversión devuelve primitivo
- **WHEN** se ejecuta `try { ({ valueOf() { return {} }, toString() { return {} } }) + 1 } catch (e) { console.log(e.name, e.message) }`
- **THEN** la salida es `TypeError Cannot convert object to primitive value`

#### Scenario: Orden de evaluación izquierda a derecha
- **WHEN** se ejecuta `let log = ""; const a = { valueOf() { log += "a"; return 1 } }; const b = { valueOf() { log += "b"; return 2 } }; a + b; console.log(log)`
- **THEN** la salida es `ab`

#### Scenario: Una excepción del usuario se propaga intacta
- **WHEN** se ejecuta `try { +{ valueOf() { throw new RangeError("x") } } } catch (e) { console.log(e.name) }`
- **THEN** la salida es `RangeError`

### Requirement: Addition semantics
El operador `+` SHALL convertir ambos operandos con `ToPrimitive` (hint `default`); si alguno resulta string SHALL concatenar sus conversiones a string, y en otro caso SHALL sumar sus conversiones a número.

#### Scenario: Mezcla de tipos
- **WHEN** se ejecuta `console.log(JSON.stringify([[] + [], [1, 2] + 3, {} + 1, null + 1, undefined + 1, true + true, "5" + 2, 5 + "2"]))`
- **THEN** la salida es `["","1,23","[object Object]1",1,null,2,"52","52"]`

### Requirement: ToNumber on strings and primitives
La conversión a número SHALL seguir la gramática `StringNumericLiteral`: ignora espacios en blanco de ECMAScript; `""` es `0`; admite decimal, exponente, `Infinity` con signo opcional y prefijos `0x`/`0o`/`0b` sin signo; cualquier otra forma (separadores `_`, `inf`, `nan`, `0x` sin dígitos, hexadecimal con signo, texto residual) SHALL dar `NaN`. `null` SHALL dar `0`, `undefined` SHALL dar `NaN`, `true`/`false` SHALL dar `1`/`0`.

#### Scenario: Cadenas numéricas válidas
- **WHEN** se ejecuta `console.log("  12  " * 1, "0x1F" * 1, "1e3" * 1, "0b11" * 1, ".5" * 1, "5." * 1, "" * 1, "-Infinity" * 1)`
- **THEN** la salida es `12 31 1000 3 0.5 5 0 -Infinity`

#### Scenario: Cadenas no numéricas
- **WHEN** se ejecuta `console.log("12px" * 1, "1_0" * 1, "inf" * 1, "nan" * 1, "0x" * 1, "-0x10" * 1)`
- **THEN** la salida es `NaN NaN NaN NaN NaN NaN`

#### Scenario: Primitivos y arrays
- **WHEN** se ejecuta `console.log(null * 1, undefined * 1, true * 3, [5] * 2, [] * 2, [1, 2] * 2)`
- **THEN** la salida es `0 NaN 3 10 0 NaN`

### Requirement: Number to string conversion
La conversión de número a string (`String()`, plantillas, concatenación, claves de propiedad, `console.log`) SHALL seguir `Number::toString`: dígitos decimales más cortos que identifican el valor; notación decimal si el exponente decimal `n` cumple `-6 < n <= 21`, notación exponencial (`1e+21`, `1e-7`) en otro caso; `NaN`, `Infinity` y `-Infinity` literales.

#### Scenario: Frontera decimal-exponencial
- **WHEN** se ejecuta `console.log(String(0.000001), String(1e-7), String(1e20), String(1e21), String(-1.5e-9))`
- **THEN** la salida es `0.000001 1e-7 100000000000000000000 1e+21 -1.5e-9`

#### Scenario: Decimales con parte entera larga
- **WHEN** se ejecuta `console.log(String(1234567.5), String(0.1 + 0.2), String(2 ** 53), String(123456789012345680000))`
- **THEN** la salida es `1234567.5 0.30000000000000004 9007199254740992 123456789012345680000`

### Requirement: Exponentiation special cases
El operador `**` SHALL cumplir `Number::exponentiate` de ECMAScript, que difiere de la potencia de punto flotante habitual en los casos especiales con base `±1` y exponente infinito o `NaN`.

#### Scenario: Casos especiales
- **WHEN** se ejecuta `console.log(1 ** Infinity, (-1) ** Infinity, NaN ** 0, 2 ** -1)`
- **THEN** la salida es `NaN NaN 1 0.5`

### Requirement: Loose equality
`==` y `!=` SHALL implementar `IsLooselyEqual`: `null == undefined` es verdadero y ninguno de los dos es igual a otro valor; número/string/boolean se comparan tras `ToNumber`; objeto contra primitivo usa `ToPrimitive`; dos objetos se comparan por identidad; `NaN` nunca es igual a nada.

#### Scenario: Tabla de igualdad
- **WHEN** se ejecuta `console.log(null == undefined, null == 0, "" == 0, "0" == false, [1] == 1, [1, 2] == "1,2", ({ valueOf() { return 5 } }) == 5, NaN == NaN, ({}) == ({}), null == false)`
- **THEN** la salida es `true false true true true true true false false false`

### Requirement: Relational comparison
`<`, `<=`, `>`, `>=` SHALL aplicar `ToPrimitive` con hint `number` a ambos operandos; si ambos son strings SHALL comparar por unidades de código UTF-16, y en otro caso SHALL convertir a número, devolviendo `false` si alguno es `NaN`.

#### Scenario: Strings contra números
- **WHEN** se ejecuta `console.log("10" < "9", "10" < 9, "a" < "b", "B" < "a")`
- **THEN** la salida es `true false true true`

#### Scenario: Valores no numéricos
- **WHEN** se ejecuta `console.log(null >= 0, undefined < 1, [2] > 1, ({ valueOf() { return 3 } }) > 2)`
- **THEN** la salida es `true false true true`

### Requirement: Unary and bitwise conversion
`+`, `-` y `~` unarios y los operadores bit a bit y de desplazamiento SHALL convertir con `ToNumber` y, cuando corresponda, `ToInt32`/`ToUint32`.

#### Scenario: Operadores sobre strings y null
- **WHEN** se ejecuta `console.log(+"3", -"3", ~~"7.9", "5" | 0, null | 0, "3" - - "3")`
- **THEN** la salida es `3 -3 7 5 0 6`

### Requirement: Explicit conversion functions
`Number()`, `String()` y `Boolean()` SHALL aplicar las mismas conversiones que los operadores.

#### Scenario: Number y String
- **WHEN** se ejecuta `console.log(Number(" 12 "), Number(""), Number(null), Number(undefined), Number([]), Number([7]), Number({}), String(null), String([1, [2, 3]]), String({}))`
- **THEN** la salida es `12 0 0 NaN 0 7 NaN null 1,2,3 [object Object]`

#### Scenario: Boolean
- **WHEN** se ejecuta `console.log(Boolean("0"), Boolean([]), Boolean(NaN), Boolean(""))`
- **THEN** la salida es `true true false false`

### Requirement: Property key conversion
Las claves de propiedad computadas SHALL convertirse con `ToPropertyKey`: números a su representación `Number::toString`, objetos con `ToPrimitive` (hint `string`).

#### Scenario: Claves numéricas y objeto
- **WHEN** se ejecuta `const o: any = {}; o[1] = "a"; o[{ toString() { return "k" } }] = "b"; o[1e21] = "c"; console.log(o["1"], o.k, o["1e+21"], Object.keys(o).join())`
- **THEN** la salida es `a b c 1,k,1e+21`
