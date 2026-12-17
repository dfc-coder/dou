# Tasks

Tres incrementos independientes (A → B → C) y una revisión final. Cada incremento termina verde (`go test ./...`, `-race` en runtime, `gofmt`), con la prueba diferencial temporal eliminada, una fila representativa en `internal/compatibility/differential_test.go`, `docs/COMPATIBILITY.md`/`README.md` actualizados y los benchmarks `B2` comparados con la línea base (sin regresión fuera del ruido; medianas de `-count 5`). Entorno: Go, `tsc` fijado en `DOU_TYPESCRIPT_COMPILER`, Node como referencia solo en tests.

## 1. Incremento A — Scope léxico, TDZ y const (`lexical-scoping`)

- [x] 1.1 Preparación hecha: línea base (`go test ./...`, B2), valores de `NodeFlags`/`SyntaxKind` verificados contra el `tsc` fijado, prueba diferencial temporal `zz_tmp_scope_test.go` en rojo (14 escenarios) e IR/lowering (`VarDecl.Kind`, `BlockStmt`) sin cambio de comportamiento.
- [x] 1.2 Implementar D1 de `design.md` (scopes en compilación, TDZ, hoisting, `const`, bindings por iteración solo con closures, restauración de scope en `break`/`continue`/excepciones) y verificar que todos los escenarios de `specs/lexical-scoping/spec.md` pasan en la prueba temporal; luego borrarla, añadir la fila, actualizar docs y comparar B2 más un microbench temporal de `for (let i…)`.

## 2. Incremento B — Coerción de tipos (`type-coercion`)

- [x] 2.1 Create `zz_tmp_coerce_test.go` with the scenarios de `specs/type-coercion/spec.md` (rojo), implementar D2 y verificar todos en verde; pendiente de conversión frame-aware de objetos y operadores.

## 3. Incremento C — Clases, herencia y accessors (`class-inheritance-and-accessors`)

- [x] 3.1 Crear `zz_tmp_class_test.go` con los escenarios de `specs/class-inheritance-and-accessors/spec.md` (rojo); añadir bridge (`GetAccessor`, `SetAccessor`, `Super`, `ClassExpression`, `extends` vs `implements`), IR (`ClassExpr`, `SuperCall`, `SuperMember`) y runtime base de D3 sin herencia (prototipos, no enumerables, accessors, `typeof` función, `TypeError` sin `new`, `instanceof` por cadena); verificar que pasan los escenarios sin herencia y que los fixtures de clases existentes siguen verdes.
- [x] 3.2 Herencia (`extends`, `super(...)`, `super.m`, `thisInitialized`, estáticos), accessors heredados, `extends Error`, expresiones de clase/mixins, base inválida y base built-in no soportada (error no capturable); verificar todos los escenarios en verde, `grep -rn "__dou_class\|__dou_construct" internal` vacío; luego borrar la prueba, añadir la fila, actualizar docs (gaps restantes explícitos) y comparar B2.

## 4. Revisión final

- [x] 4.1 Suite completa como CI (`go test ./...`, `go test -race ./internal/runtime`, `gofmt -l .`, `CGO_ENABLED=0 go build ./cmd/dou`, guardas de `.github/workflows`) y una revisión independiente (`reviewer` fresco) del diff contra specs y `design.md`; corregir hallazgos CRITICAL/WARNING (máx. 2 ciclos).
