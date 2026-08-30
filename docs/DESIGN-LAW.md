# Dou Design Law

**Estado:** Canonical  
**Autoridad:** Normativa para todo diseño de Dou  
**Aplica a:** BDD, SDD, ADR, APIs, runtime, tooling y cambios arquitectónicos  
**Principio:** One runtime. One way.

> Esta guía es ley de diseño para Dou. Un BDD o SDD que no la aplique explícitamente está incompleto.

## 1. Pregunta obligatoria

Todo BDD y todo SDD de Dou DEBE responder de forma explícita:

> **¿Cómo lo harían los creadores de Go?**

La pregunta no es decorativa ni una apelación a autoridad. Es un filtro para forzar una solución simple, explícita, componible y fácil de razonar.

La respuesta DEBE distinguir entre:

1. **Principio documentado por Go**: comportamiento o filosofía respaldada por documentación, blog, talks o código oficial del proyecto Go.
2. **Inferencia de diseño**: conclusión razonable aplicada a Dou a partir de esos principios.

Nunca se atribuirá a Rob Pike, Russ Cox, Ken Thompson, Robert Griesemer o al equipo de Go una decisión concreta que no hayan expresado.

## 2. Regla de decisión

Cuando existan varias soluciones técnicamente válidas, Dou prefiere en este orden:

```text
solución más simple que resuelve el problema completo
        ↓
primitivas estándar de Go
        ↓
composición explícita
        ↓
abstracción sólo cuando la necesidad ya existe
        ↓
una única ruta obvia
```

Si la solución técnicamente más flexible y la solución más coherente con la filosofía de Go difieren, se elige por defecto la segunda.

Una desviación sólo se acepta si existe una razón concreta y medible: corrección, seguridad, compatibilidad imprescindible, rendimiento demostrado o una restricción externa real.

## 3. Checklist obligatorio de diseño

Todo BDD/SDD DEBE contestar estas preguntas:

1. ¿Cuál es la solución más simple que resuelve el problema completo?
2. ¿Podemos resolverlo directamente con Go o su biblioteca estándar?
3. ¿La abstracción propuesta responde a una necesidad existente o a una posibilidad futura?
4. ¿Existe una sola forma clara de hacer la operación?
5. ¿Los errores esperables se representan como `error`?
6. ¿`panic` queda reservado para invariantes rotas o bugs internos?
7. ¿Las interfaces aparecen porque existe comportamiento intercambiable real?
8. ¿Ownership, concurrencia y lifecycle son explícitos?
9. ¿El estado y las dependencias son visibles?
10. ¿Puede seguirse el flujo completo sin factories, managers, providers, registries o adapters innecesarios?
11. ¿Estamos usando fortalezas naturales de Go en vez de copiar una arquitectura de Node, Bun, Bento u otro runtime?
12. ¿Qué complejidad probablemente eliminaría un revisor del equipo de Go?

## 4. Ley de simplicidad

Dou no introduce una abstracción para protegerse de un futuro hipotético.

```text
necesidad actual
    ↓
solución concreta
    ↓
segunda necesidad real
    ↓
recién entonces evaluar abstracción
```

Por defecto quedan rechazados:

```text
Factory sin múltiples construcciones reales
Manager sin lifecycle real que administrar
Provider como indirecta innecesaria
Registry con una sola implementación
Strategy con una sola estrategia
Adapter alrededor de una dependencia que Dou eligió deliberadamente
Interface definida por el consumidor antes de que exista sustitución real
```

Una interfaz pequeña puede ser correcta cuando surge naturalmente de composición, testabilidad o comportamiento realmente intercambiable. No se prohíben interfaces; se prohíben interfaces especulativas.

## 5. Ley de errores

Dou clasifica fallos en tres categorías:

```text
fallo esperado de Go      → error
fallo host dentro de JS   → JavaScript exception
invariante interna rota   → panic
```

Ejemplos:

```text
archivo inexistente       → error
TypeScript inválido       → error
fallo de inicialización   → error
throw new Error()         → excepción JavaScript propagada como error
fallo de console.log      → excepción JavaScript
Unref sin Ref             → panic
```

Reglas:

- Nunca ignorar un `error` sin una razón explícita.
- No usar `panic` como control de flujo normal.
- No agregar un `recover` global que convierta bugs internos en errores ordinarios.
- Una invariante rota debe fallar de forma visible.

## 6. Ley de concurrencia

La concurrencia debe tener ownership visible.

No basta con que el código sea race-free; debe poder explicarse quién posee cada recurso y dónde puede tocarse.

Para Goja en Dou:

```text
Go puede ser concurrente.
Una instancia de Goja no.
Dou serializa todo acceso a Goja mediante un único owner.
```

La concurrencia se diseña con primitivas pequeñas y responsabilidades explícitas. Channels, mutexes, goroutines y atomics se usan por una necesidad concreta, no como decoración arquitectónica.

## 7. Ley de dependencias

Las dependencias deben ser visibles y justificadas.

Antes de agregar una dependencia se pregunta:

```text
¿Go/stdlib ya resuelve esto suficientemente bien?
¿La dependencia elimina más complejidad de la que introduce?
¿Pasa a definir accidentalmente la arquitectura de Dou?
```

Una dependencia de implementación no debe convertirse automáticamente en el modelo conceptual de Dou.

Ejemplo de M0:

```text
esbuild = implementación temporal del lowering
Goja    = engine deliberadamente elegido
Dou     = dueño del runtime y su modelo
```

## 8. Ley de una sola ruta

Una feature nativa de Dou debe tener una forma preferida y obvia de uso.

Antes de agregar una segunda ruta se debe demostrar que la primera no puede satisfacer un caso real importante.

Compatibilidad externa puede existir, pero no debe definir la arquitectura nativa.

> Compatibility is a feature. It is not the architecture.

## 9. Ley de trazabilidad

Una persona que conozca Go debe poder seguir el recorrido principal de una feature sin reconstruir un framework mental privado.

El diseño debe favorecer:

- nombres concretos;
- early returns;
- errores explícitos;
- paquetes con una responsabilidad reconocible;
- estado local cuando sea posible;
- pocos saltos de indirección;
- comentarios que expliquen por qué, no lo que el código ya dice.

Si explicar el flujo exige primero explicar el framework que inventamos, el diseño necesita simplificarse.

## 10. Regla especial para estudiar otros runtimes

Dou puede estudiar Bento, Node, Deno, Bun, Goja, QuickJS u otros proyectos para comprender mecanismos.

La pregunta correcta es:

> ¿Qué problema resuelve este mecanismo?

No:

> ¿Cómo copiamos esta arquitectura?

Regla canónica:

> **Study mechanisms, not decisions.**

Cada mecanismo adoptado debe volver a justificarse desde las necesidades de Dou y esta Design Law.

## 11. Sección obligatoria en todo BDD

Todo BDD DEBE contener una sección con este formato mínimo:

```markdown
## ¿Cómo lo harían los creadores de Go?

### Principios aplicables
- ...

### Aplicación a este comportamiento
- ...

### Complejidad que evitamos
- ...

### Desviaciones
- Ninguna.
```

El BDD debe verificar no sólo que la feature funciona, sino también las propiedades observables que preservan el modelo simple: una única ruta, errores claros, ausencia de dependencias externas innecesarias y límites explícitos cuando correspondan.

## 12. Sección obligatoria en todo SDD

Todo SDD DEBE contener una sección con este formato mínimo:

```markdown
## ¿Cómo lo harían los creadores de Go?

### Solución técnicamente posible
...

### Solución alineada con Go
...

### Decisión de Dou
...

### Qué estamos deliberadamente NO construyendo
...

### Evidencia
- Principio documentado: ...
- Inferencia para Dou: ...

### Desviaciones y justificación
- Ninguna.
```

El SDD debe mostrar explícitamente la diferencia entre lo que **podemos** construir y lo que **debemos** construir.

## 13. Regla de desviación

Una desviación de esta guía debe estar escrita en el mismo documento que propone el cambio.

Debe incluir:

```text
regla que se desvía
razón concreta
alternativa simple descartada
costo de complejidad aceptado
criterio que permitiría eliminar la desviación en el futuro
```

"Por flexibilidad", "por si acaso", "para el futuro" o "porque otros runtimes lo hacen" no son justificaciones suficientes.

## 14. Definition of Done de diseño

Un diseño de Dou no está listo para implementación hasta cumplir:

```text
[ ] responde ¿Cómo lo harían los creadores de Go?
[ ] distingue evidencia documentada de inferencia
[ ] identifica la solución más simple completa
[ ] justifica cada nueva abstracción
[ ] justifica cada nueva dependencia
[ ] define ownership y lifecycle si existe concurrencia
[ ] define errores esperables vs invariantes
[ ] mantiene una única ruta nativa preferida
[ ] declara explícitamente qué NO construye
[ ] documenta cualquier desviación
[ ] el flujo principal puede explicarse de principio a fin
```

## 15. Precedencia

Esta Design Law tiene precedencia sobre decisiones accidentales de implementaciones anteriores.

Si un BDD, SDD, README, código existente o referencia externa contradice esta guía, la contradicción debe resolverse explícitamente antes de extender ese diseño.

La guía no reemplaza evidencia técnica. La organiza.

## 16. Regla final

Antes de aprobar una nueva pieza de arquitectura de Dou, hacemos una última pregunta:

> **¿Qué podemos eliminar y seguir resolviendo correctamente el problema?**

Si algo puede eliminarse sin perder capacidad requerida, debe existir una razón fuerte para conservarlo.

**One runtime. One way.**
