# Spec Delta

## Purpose

Acotar el coste de las llamadas a función y de la aritmética numérica básica sin alterar ninguna semántica observable de ECMAScript.

## ADDED Requirements

### Requirement: Bounded per-call allocation
Una llamada a una función síncrona que no usa `arguments`, `this` dinámico ni closures capturadas SHALL NOT crear mapas ni el objeto `arguments`, y SHALL asignar como máximo el entorno del frame y su arreglo de slots. La pila de operandos de frames síncronos SHALL reutilizarse entre llamadas sin retener valores del frame anterior.

#### Scenario: Llamada simple
- **WHEN** se ejecuta `function add(a: number, b: number) { return a + b }` en un bucle de 1000 llamadas
- **THEN** una medición de asignaciones muestra a lo sumo 2 asignaciones por llamada atribuibles al frame y ningún mapa

#### Scenario: Recursión
- **WHEN** se ejecuta `fib(25)`
- **THEN** el resultado es 75025 y la profundidad y el tamaño de pila siguen dentro de los límites de `execution-limits`

### Requirement: arguments semantics preserved
`arguments` y los parámetros rest SHALL comportarse igual que antes: `arguments` refleja todos los argumentos recibidos, también los que exceden los parámetros declarados; una función flecha SHALL ver el `arguments` de la función que la contiene; la función que no los usa SHALL no verse afectada.

#### Scenario: arguments directo
- **WHEN** se ejecuta `function f(a: number) { return arguments.length } console.log(f(1, 2, 3))`
- **THEN** la salida es `3`

#### Scenario: arguments en flecha
- **WHEN** se ejecuta `function f() { const g = () => arguments[0]; return g() } console.log(f(7))`
- **THEN** la salida es `7`

#### Scenario: rest
- **WHEN** se ejecuta `function f(a: number, ...r: number[]) { return r.length } console.log(f(1, 2, 3, 4))`
- **THEN** la salida es `3`

#### Scenario: parámetros duplicados y faltantes
- **WHEN** se llama una función con menos argumentos que parámetros
- **THEN** los parámetros faltantes valen `undefined`

### Requirement: Numeric fast paths preserve results
Los atajos para `%`, `+ - * /`, comparaciones relacionales e igualdad estricta entre números SHALL devolver exactamente el resultado de ECMAScript, incluido el signo del cero, `NaN`, `±Infinity`, operandos no enteros, divisor cero y enteros mayores que 2^53.

#### Scenario: Resto con signo y cero negativo
- **WHEN** se ejecuta `console.log(5 % 3, -5 % 3, 5 % -3, -4 % 2, Object.is(-4 % 2, -0), 5.5 % 2, 5 % 0, 2**60 % 7)`
- **THEN** la salida coincide con Node

#### Scenario: Incremento sobre variables
- **WHEN** se ejecuta un bucle con `i++`, `c += 2` y comparaciones `<`, `===`
- **THEN** el resultado coincide con Node y una `const` sigue lanzando `TypeError` al reasignarse

### Requirement: const resolved at the owning binding
La comprobación de reasignación de `const` SHALL consultar el binding que realmente ocupa el nombre; una variable o parámetro que sombrea una `const` externa SHALL poder modificarse.

#### Scenario: Parámetro que sombrea una const
- **WHEN** se ejecuta `const x = 1; function f(x: number) { x++; return x } console.log(f(5))`
- **THEN** la salida es `6`

#### Scenario: const sigue protegida
- **WHEN** se ejecuta `const x = 1; try { x++ } catch (e) { console.log(e instanceof TypeError) }`
- **THEN** la salida es `true`
