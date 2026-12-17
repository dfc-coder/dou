# Spec Delta

## Purpose

Define la semántica observable de clases ECMAScript con herencia simple, accessors `get`/`set` y propiedades propias frente a heredadas, incluyendo subclases de `Error`, para que programas orientados a objetos válidos en TypeScript se comporten en Dou como en la referencia ECMAScript.

## ADDED Requirements

### Requirement: Single inheritance and constructor chain
`class B extends A` SHALL crear instancias cuya cadena de construcción ejecute, en orden, los inicializadores de campos de `A`, el cuerpo del constructor de `A`, los inicializadores de campos de `B` y el cuerpo del constructor de `B`. Una clase derivada sin constructor SHALL reenviar todos sus argumentos a `super(...)`.

#### Scenario: Orden de inicialización
- **WHEN** se ejecuta `const log = (s: string) => { console.log(s); return s }; class A { x = log("A.field"); constructor() { log("A.ctor") } } class B extends A { y = log("B.field"); constructor() { super(); log("B.ctor") } } new B()`
- **THEN** la salida es `A.field`, `A.ctor`, `B.field`, `B.ctor` en ese orden

#### Scenario: Constructor implícito
- **WHEN** se ejecuta `class A { n: number; constructor(n: number) { this.n = n } } class B extends A {} console.log(new B(7).n)`
- **THEN** la salida es `7`

#### Scenario: Parameter properties en una clase derivada
- **WHEN** se ejecuta `class A {} class B extends A { constructor(public z: number) { super() } } console.log(new B(5).z)`
- **THEN** la salida es `5`

### Requirement: Derived constructor this binding
En un constructor de clase derivada, acceder a `this` antes de `super(...)`, no llamar a `super(...)` antes de terminar o llamarlo dos veces SHALL lanzar `ReferenceError`.

#### Scenario: this antes de super
- **WHEN** se ejecuta `class A {} class B extends A { constructor() { this.x = 1; super() } } try { new B() } catch (e) { console.log(e.name) }`
- **THEN** la salida es `ReferenceError`

#### Scenario: super omitido
- **WHEN** se ejecuta `class A {} class B extends A { constructor() {} } try { new B() } catch (e) { console.log(e.name) }`
- **THEN** la salida es `ReferenceError`

#### Scenario: super llamado dos veces
- **WHEN** se ejecuta `class A {} class B extends A { constructor() { super(); super() } } try { new B() } catch (e) { console.log(e.name) }`
- **THEN** la salida es `ReferenceError`

### Requirement: Prototype methods and super calls
Los métodos de instancia SHALL residir en el prototipo de la clase: ser compartidos entre instancias, no ser propiedades propias ni enumerables, y poder ser sobrescritos por subclases. `super.m(...)` SHALL invocar el método del prototipo padre con el mismo `this`. Un método extraído de su objeto y llamado sin receptor SHALL recibir `this === undefined`.

#### Scenario: Override y super.método
- **WHEN** se ejecuta `class A { hi() { return "A" } } class B extends A { hi() { return super.hi() + "B" } } console.log(new B().hi())`
- **THEN** la salida es `AB`

#### Scenario: Métodos compartidos y no propios
- **WHEN** se ejecuta `class A { m() {} f = 1 } const a = new A(); console.log(a.m === new A().m, Object.keys(a).join(), Object.hasOwn(a, "m"), "m" in a)`
- **THEN** la salida es `true f false true`

#### Scenario: Método desligado
- **WHEN** se ejecuta `class A { v = 1; get() { return this.v } } const g = new A().get; try { g() } catch (e) { console.log(e.name) }`
- **THEN** la salida es `TypeError`

### Requirement: Class identity and instanceof
`instanceof` SHALL recorrer la cadena de prototipos; `obj.constructor` SHALL ser la clase; `Clase.name` SHALL ser su nombre; `typeof Clase` SHALL ser `"function"`; invocar una clase sin `new` SHALL lanzar `TypeError` con el mensaje `Class constructor <name> cannot be invoked without 'new'`.

#### Scenario: instanceof a lo largo de la cadena
- **WHEN** se ejecuta `class A {} class B extends A {} const b = new B(); console.log(b instanceof A, b instanceof B, new A() instanceof B, b.constructor === B, B.name, typeof B)`
- **THEN** la salida es `true true false true B function`

#### Scenario: Invocación sin new
- **WHEN** se ejecuta `class A {} try { (A as any)() } catch (e) { console.log(e.name, e.message) }`
- **THEN** la salida es `TypeError Class constructor A cannot be invoked without 'new'`

### Requirement: Static inheritance
Los métodos, accessors y campos estáticos SHALL heredarse a través de `extends` (`B.s()` resuelve en `A`), `super.m()` SHALL funcionar en métodos estáticos y asignar un estático heredado SHALL crear una propiedad propia en la subclase sin modificar la clase padre.

#### Scenario: Estáticos heredados y shadowing
- **WHEN** se ejecuta `class A { static n = 1; static s() { return "s" } } class B extends A { static t() { return super.s() + "t" } } B.n = 2; console.log(B.s(), B.t(), A.n, B.n)`
- **THEN** la salida es `s st 1 2`

### Requirement: Accessors
`get` y `set` en clases (de instancia y estáticos) y en literales de objeto SHALL invocarse con el receptor original al leer y asignar la propiedad; el valor de una asignación SHALL ser el lado derecho. Asignar a una propiedad con getter y sin setter SHALL lanzar `TypeError` con el mensaje `Cannot set property <name> of #<Class> which has only a getter`. Un accessor definido en una subclase SHALL reemplazar el par completo del padre.

#### Scenario: Getter y setter con campo de respaldo
- **WHEN** se ejecuta `class T { _c = 0; get f() { return this._c * 2 } set f(v: number) { this._c = v / 2 } } const t = new T(); console.log(t.f = 10, t.f, t._c)`
- **THEN** la salida es `10 10 5`

#### Scenario: Getter con el receptor de la subclase
- **WHEN** se ejecuta `class A { get kind() { return this.constructor.name } } class B extends A {} console.log(new B().kind)`
- **THEN** la salida es `B`

#### Scenario: Solo getter
- **WHEN** se ejecuta `class A { get v() { return 1 } } const a: any = new A(); try { a.v = 2 } catch (e) { console.log(e.name, e.message) }`
- **THEN** la salida es `TypeError Cannot set property v of #<A> which has only a getter`

#### Scenario: Subclase redefine solo el getter
- **WHEN** se ejecuta `class A { get v() { return 1 } set v(x: number) {} } class B extends A { get v() { return 2 } } const b: any = new B(); try { b.v = 3 } catch (e) { console.log(e.name) } console.log(b.v)`
- **THEN** la salida es `TypeError` y luego `2`

#### Scenario: Accessors estáticos
- **WHEN** se ejecuta `class A { static _n = 3; static get n() { return A._n } static set n(v: number) { A._n = v } } A.n = 9; console.log(A.n)`
- **THEN** la salida es `9`

#### Scenario: Accessors en literales de objeto
- **WHEN** se ejecuta `const o = { _x: 1, get x() { return this._x + 1 }, set x(v: number) { this._x = v } }; o.x = 4; console.log(o.x, Object.keys(o).join(), JSON.stringify(o))`
- **THEN** la salida es `5 _x,x {"_x":4,"x":5}`

### Requirement: Own versus inherited properties
La lectura de propiedades SHALL recorrer la cadena de prototipos; la asignación a una propiedad de datos heredada SHALL crear una propiedad propia que oculta la heredada sin modificar el prototipo. `in` SHALL considerar propiedades heredadas; `Object.keys`, `Object.entries`, `Object.hasOwn`, spread y `JSON.stringify` SHALL considerar solo las propias enumerables. Métodos y accessors de clase SHALL ser no enumerables y `Clase.prototype` SHALL exponer el prototipo.

#### Scenario: Shadowing de una propiedad heredada
- **WHEN** se ejecuta `class A {} (A.prototype as any).shared = 1; const a: any = new A(); const before = a.shared; a.shared = 2; console.log(before, a.shared, (A.prototype as any).shared, Object.hasOwn(a, "shared"))`
- **THEN** la salida es `1 2 1 true`

#### Scenario: Miembros de clase no enumerables
- **WHEN** se ejecuta `class A { m() {} get g() { return 1 } } console.log(Object.keys(A.prototype).length, JSON.stringify(new A()))`
- **THEN** la salida es `0 {}`

### Requirement: Error subclasses
`class E extends Error` (y `TypeError`, `RangeError`, `SyntaxError`) SHALL producir instancias que sean `instanceof E` y `instanceof Error`, con `message` asignado por `super(message)`, `name` igual a `"Error"` salvo que se asigne, propiedades propias adicionales y conversión a string `<name>: <message>`.

#### Scenario: Error personalizado
- **WHEN** se ejecuta `class AppError extends Error { code: number; constructor(m: string, code: number) { super(m); this.name = "AppError"; this.code = code } } const e = new AppError("boom", 7); console.log(e instanceof AppError, e instanceof Error, e.message, e.name, e.code, String(e))`
- **THEN** la salida es `true true boom AppError 7 AppError: boom`

#### Scenario: Nombre por defecto
- **WHEN** se ejecuta `class E2 extends Error {} console.log(String(new E2("x")), new E2("x").name)`
- **THEN** la salida es `Error: x Error`

#### Scenario: Se captura y distingue por tipo
- **WHEN** se ejecuta `class NotFound extends Error {} try { throw new NotFound("k") } catch (e) { console.log(e instanceof NotFound, (e as Error).message) }`
- **THEN** la salida es `true k`

### Requirement: Class expressions and dynamic base
Las expresiones de clase (anónimas o con nombre) SHALL ser valores de primera clase y la cláusula `extends` SHALL aceptar cualquier expresión que evalúe a un constructor (mixins). Un valor que no sea constructor ni `null` SHALL lanzar `TypeError` con el mensaje `Class extends value <v> is not a constructor or null`. Una base built-in distinta de la familia `Error` SHALL producir un error de runtime no capturable que nombre la base no soportada, en lugar de una instancia incorrecta.

#### Scenario: Mixin
- **WHEN** se ejecuta `class A {} const M = (B: any) => class extends B { m() { return 1 } }; const o = new (M(A))(); console.log(o.m(), o instanceof A)`
- **THEN** la salida es `1 true`

#### Scenario: Binding interno de una clase con nombre
- **WHEN** se ejecuta `const K = class Inner { who() { return Inner.name } }; console.log(new K().who(), typeof Inner)`
- **THEN** la salida es `Inner undefined`

#### Scenario: Base inválida
- **WHEN** se ejecuta `try { class B extends (undefined as any) {} } catch (e) { console.log(e.name, e.message) }`
- **THEN** la salida es `TypeError Class extends value undefined is not a constructor or null`

#### Scenario: Built-in no soportado
- **WHEN** se ejecuta `class L extends Array {} new L()`
- **THEN** la ejecución termina con un error que menciona `Array` y que un `try/catch` del programa no captura

### Requirement: Type-only class members are erased
Miembros que solo existen para el sistema de tipos (firmas de sobrecarga, métodos `abstract`, campos `declare`, cláusulas `implements`, modificadores de acceso y `readonly`) SHALL no tener efecto en runtime ni impedir la ejecución.

#### Scenario: Clase abstracta
- **WHEN** se ejecuta `interface I { f(): number } abstract class S { abstract f(): number; g() { return this.f() } } class T extends S implements I { f() { return 4 } } console.log(new T().g())`
- **THEN** la salida es `4`

#### Scenario: Sobrecargas
- **WHEN** se ejecuta `class O { m(a: string): string; m(a: number): number; m(a: any): any { return a } } console.log(new O().m(3))`
- **THEN** la salida es `3`
