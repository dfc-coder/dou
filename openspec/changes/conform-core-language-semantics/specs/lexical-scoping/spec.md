# Spec Delta

## Purpose

Define la semántica observable de bindings léxicos de ECMAScript (scope de bloque, zona muerta temporal, `const`, bindings por iteración y hoisting) para que un programa TypeScript válido produzca en Dou el mismo resultado que en la referencia ECMAScript en modo módulo (estricto).

## ADDED Requirements

### Requirement: Block-scoped bindings
`let`, `const` y `class` SHALL ser visibles solo dentro del bloque, `for`/`for-of`/`for-in`, cláusula `catch` o `switch` que los declara, y SHALL ocultar (shadowing) bindings externos del mismo nombre sin modificarlos. `var` SHALL tener scope de función o módulo.

#### Scenario: Shadowing en un bloque
- **WHEN** se ejecuta `let x = 1; { let x = 2; console.log(x) } console.log(x)`
- **THEN** la salida es `2` y luego `1`

#### Scenario: var atraviesa el bloque
- **WHEN** se ejecuta `{ var v = 1 } console.log(v)`
- **THEN** la salida es `1`

#### Scenario: Parámetro de catch
- **WHEN** se ejecuta `let e = "outer"; try { throw "inner" } catch (e) { console.log(e) } console.log(e)`
- **THEN** la salida es `inner` y luego `outer`

#### Scenario: switch comparte un único scope
- **WHEN** se ejecuta `switch (1) { case 1: let a = "x"; console.log(a); break }` y `a` no existe fuera del `switch`
- **THEN** imprime `x` y referenciar `a` después del `switch` lanza `ReferenceError`

### Requirement: Temporal dead zone
Leer, asignar o aplicar `typeof` a un binding `let`, `const` o `class` antes de su inicialización SHALL lanzar `ReferenceError` con el mensaje `Cannot access '<name>' before initialization`. `typeof` sobre un identificador no declarado SHALL devolver `"undefined"` sin lanzar.

#### Scenario: Lectura antes de let
- **WHEN** se ejecuta `try { console.log(x) } catch (e) { console.log(e.name, e.message) } let x = 1`
- **THEN** la salida es `ReferenceError Cannot access 'x' before initialization`

#### Scenario: Closure invocada antes de la inicialización
- **WHEN** se ejecuta `function f() { return y } try { f() } catch (e) { console.log(e.name) } let y = 2; console.log(f())`
- **THEN** la salida es `ReferenceError` y luego `2`

#### Scenario: typeof en la TDZ
- **WHEN** se ejecuta `try { typeof z } catch (e) { console.log(e.name) } let z = 0; console.log(typeof undeclared)`
- **THEN** la salida es `ReferenceError` y luego `undefined`

#### Scenario: Clase usada antes de su declaración
- **WHEN** se ejecuta `try { new C() } catch (e) { console.log(e.name) } class C {}`
- **THEN** la salida es `ReferenceError`

### Requirement: const immutability
Toda asignación a un binding `const` (`=`, operadores compuestos, `&&=`, `||=`, `??=`, `++`, `--`) SHALL lanzar `TypeError` con el mensaje `Assignment to constant variable.` después de evaluar el lado derecho. El contenido de objetos referenciados por un `const` SHALL seguir siendo mutable.

#### Scenario: Reasignación
- **WHEN** se ejecuta `const c = 1; try { c = 2 } catch (e) { console.log(e.name, e.message) }`
- **THEN** la salida es `TypeError Assignment to constant variable.`

#### Scenario: El lado derecho se evalúa primero
- **WHEN** se ejecuta `const k = 1; let hits = 0; try { k = ++hits } catch {} console.log(hits, k)`
- **THEN** la salida es `1 1`

#### Scenario: Mutación interna permitida
- **WHEN** se ejecuta `const o = { n: 1 }; o.n = 2; console.log(o.n)`
- **THEN** la salida es `2`

### Requirement: Per-iteration loop bindings
Un binding `let`/`const` declarado en la cabecera de `for`, `for-of` o `for-in` SHALL ser un binding nuevo en cada iteración, de modo que los closures creados en distintas iteraciones capturen valores distintos. Un binding `var` SHALL ser único para todo el bucle.

#### Scenario: for con let
- **WHEN** se ejecuta `const fs = []; for (let i = 0; i < 3; i++) fs.push(() => i); console.log(fs.map(f => f()).join())`
- **THEN** la salida es `0,1,2`

#### Scenario: for con var
- **WHEN** se ejecuta `const fs = []; for (var i = 0; i < 3; i++) fs.push(() => i); console.log(fs.map(f => f()).join())`
- **THEN** la salida es `3,3,3`

#### Scenario: for-of con const
- **WHEN** se ejecuta `const fs = []; for (const x of [1, 2]) fs.push(() => x); console.log(fs.map(f => f()).join())`
- **THEN** la salida es `1,2`

### Requirement: Declaration hoisting
Las declaraciones `var` SHALL existir con valor `undefined` desde el inicio de su función o módulo. Las declaraciones de función SHALL inicializarse al inicio de su scope; dentro de un bloque (código de módulo, estricto) SHALL ser visibles solo en ese bloque.

#### Scenario: var elevado
- **WHEN** se ejecuta `console.log(v); var v = 1; console.log(v)`
- **THEN** la salida es `undefined` y luego `1`

#### Scenario: Función llamada antes de su declaración
- **WHEN** se ejecuta `console.log(g()); function g() { return 42 }`
- **THEN** la salida es `42`

#### Scenario: Función declarada en bloque
- **WHEN** se ejecuta `{ console.log(h()); function h() { return 1 } } try { h() } catch (e) { console.log(e.name) }`
- **THEN** la salida es `1` y luego `ReferenceError`

### Requirement: Cross-scope control flow preserves bindings
`break`, `continue`, `return` y excepciones que abandonan un bloque SHALL restaurar el scope externo correcto; el código posterior SHALL ver los bindings del scope en el que continúa.

#### Scenario: break desde un bloque anidado
- **WHEN** se ejecuta `let n = 0; for (let i = 0; i < 5; i++) { let n = i; if (n === 2) break } console.log(n)`
- **THEN** la salida es `0`

#### Scenario: Excepción dentro de un bloque con binding propio
- **WHEN** se ejecuta `let x = "outer"; try { { let x = "inner"; throw 1 } } catch { console.log(x) }`
- **THEN** la salida es `outer`
