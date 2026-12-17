# Proposal

## Why

Dou ejecuta hoy construcciones de TypeScript válidas con semántica ECMAScript incorrecta, sin avisar: los bloques se aplanan en el frame de la función (sin scope de bloque, sin TDZ, `const` reasignable), las conversiones de tipos ignoran `valueOf`/`toString` y formatean mal los números, y las clases son objetos-fábrica sin prototipos ni herencia. `docs/COMPATIBILITY.md` ya lo declara como límite ("full lexical block/TDZ semantics, class inheritance/…/accessors … complete coercion"), pero es el riesgo principal de la ley de compatibilidad completa (`docs/DESIGN-LAW.md` §3, §7): un programa que "corre" con resultado distinto es peor que un gap explícito. Son los tres ítems P0 del backlog de compatibilidad (no confundir con el track histórico "P0 Practical TypeScript Core", ya DONE).

## What Changes

- **Scope léxico**: `let`/`const`/`class` con scope de bloque (bloques, `for`/`for-of`/`for-in`, `switch`, `catch`), TDZ con `ReferenceError`, `const` inmutable (`TypeError`), binding fresco por iteración en `for (let …)`, hoisting de `var` y de declaraciones de función.
- **Coerción**: operaciones abstractas ECMAScript (`ToPrimitive`, `ToNumber`, `ToString`, `ToPropertyKey`, `IsLooselyEqual`, comparación relacional, `+`, `**`) con `valueOf`/`toString` de usuario, y conversión número→string conforme a `Number::toString` (`1e21`, `0.000001`, `1234567.5`).
- **Clases**: `extends`, `super(...)`/`super.m()`, herencia de métodos y estáticos, `get`/`set` (clase y literal de objeto), semántica de propiedades propias vs heredadas, `extends Error`, expresiones de clase, `typeof Clase === "function"` y error al invocar sin `new`.
- **Correcciones de comportamiento visibles** (no son regresiones; corrigen divergencias): usar un método desligado (`const m = obj.m; m()`) ya no conserva `this`; los métodos de clase dejan de ser propiedades propias enumerables de cada instancia; leer una variable antes de su `let` lanza en lugar de devolver `undefined`/valor stale.
- Se actualizan `docs/COMPATIBILITY.md` y `README.md` (límites restantes) con evidencia diferencial contra Node, sin añadir Node como dependencia de runtime.

## Capabilities

### New Capabilities
- `lexical-scoping`: scope de bloque, TDZ, `const`, bindings por iteración y hoisting de `var`/funciones.
- `type-coercion`: conversiones implícitas y explícitas entre primitivos y objetos, igualdad laxa, comparación relacional, aritmética y representación textual de números.
- `class-inheritance-and-accessors`: herencia de clases, accessors `get`/`set`, propiedades propias/heredadas y subclases de `Error`.

### Modified Capabilities
<!-- Ninguna: el proyecto aún no tiene specs en openspec/specs/. -->

## Impact

- `internal/frontend`: tabla de `SyntaxKind` (GetAccessor, SetAccessor, SuperKeyword, ClassExpression, …), `ir.go` (`VarDecl.Kind`, `BlockStmt`, `ClassExpr`, `SuperCall`/`SuperMember`), `typescript_complete.go` / `typescript_lower.go`.
- `internal/module/native.go`: análisis de scopes en el compilador, instrucciones de scope/TDZ/clase.
- `internal/runtime`: `native.go` (envs, `construct`, `loadProperty`/`storeProperty`), `native_operators.go`, `practical_core.go`, `native_stdlib.go`, `native_object.go` (prototipo + accessors), nuevo `native_coerce.go`.
- Docs: `docs/COMPATIBILITY.md`, `README.md`. Sin dependencias nuevas; se preserva el invariante native-TypeScript (sin JS emit ni motor JS).
- Fuera de alcance (siguen siendo gaps de implementación, no restricciones): campos/métodos `#privados`, keyword `accessor`, static blocks, decoradores, `extends` de built-ins distintos de la familia `Error`, `Symbol`/`BigInt`, `Object.defineProperty`/descriptores/`getPrototypeOf`/`Proxy`/`Reflect`, miembros con claves computadas.
