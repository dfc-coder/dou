# Dou Thesis

**Estado:** Canonical  
**Autoridad:** Define qué es Dou, qué no es y hacia dónde evoluciona  
**Gobernado por:** [`DESIGN-LAW.md`](DESIGN-LAW.md)  
**Principio:** One runtime. One way.

> **TypeScript, with Go underneath.**

## 1. Tesis

Dou es un runtime **TypeScript-first**, escrito en Go, con **Goja como único engine JavaScript**, diseñado desde el comienzo con la filosofía de Go: simplicidad, explicitud, composición, ownership visible, APIs pequeñas y una ruta nativa obvia.

La pregunta fundacional es:

> ¿Cómo sería un runtime TypeScript si su arquitectura se diseñara con la filosofía de Go desde el principio?

Dou no busca ser una reimplementación de Node, Deno, Bun o Bento. Puede estudiar sus mecanismos, pero sus decisiones deben volver a justificarse desde las necesidades de Dou y la Design Law.

> **Study mechanisms, not decisions.**

## 2. Jerarquía documental

La documentación canónica de Dou tiene una única jerarquía:

```text
DESIGN-LAW.md
      │
      │ cómo diseñamos
      ▼
THESIS.md
      │
      │ qué construimos y hacia dónde
      ▼
milestones/Mx/BDD.md
      │
      │ comportamiento y criterios de aceptación
      ▼
milestones/Mx/SDD.md
      │
      │ diseño técnico aprobado
      ▼
código + tests
```

Reglas:

1. `DESIGN-LAW.md` gobierna **cómo** se toman decisiones de diseño.
2. `THESIS.md` gobierna **qué** producto/runtime estamos construyendo y el orden conceptual del roadmap.
3. Cada milestone vive en su propio directorio y define su BDD y SDD.
4. El BDD define el comportamiento antes de la implementación.
5. El SDD define la solución técnica después de que el comportamiento está claro.
6. El código implementa esos documentos; no redefine silenciosamente la arquitectura.
7. Si un documento inferior contradice uno superior, la contradicción debe resolverse explícitamente antes de continuar.

Un milestone no está listo para implementación hasta que su BDD y SDD hayan sido revisados y aceptados.

## 3. Identidad de Dou

### 3.1 TypeScript es el modelo de programación

El usuario programa en TypeScript.

JavaScript puede existir internamente como representación de ejecución, pero no es el modelo conceptual del producto.

```text
TypeScript source
      ↓
Dou frontend
      ↓
internal execution representation
      ↓
Dou runtime
      ↓
Goja
```

La existencia de JavaScript interno no convierte a Dou en un runtime JavaScript con una capa TypeScript encima.

### 3.2 Go es implementación y restricción de diseño

Go no es sólo el lenguaje en el que Dou está escrito.

También condiciona cómo se diseña:

- composición antes que jerarquías;
- dependencias explícitas;
- errores como valores para fallos esperables;
- `panic` reservado para invariantes rotas o bugs internos;
- concurrencia con ownership comprensible;
- biblioteca estándar antes que frameworks cuando sea suficiente;
- interfaces sólo cuando una necesidad real demuestra comportamiento intercambiable;
- pocas capas y pocos saltos de indirección;
- una ruta obvia para cada capacidad nativa.

La aplicación concreta de estos principios está gobernada por `DESIGN-LAW.md`.

### 3.3 Goja es el único engine

Dou utiliza Goja directamente.

No existe una abstracción de engine para preparar reemplazos hipotéticos.

No existe:

```text
Engine
EngineFactory
EngineRegistry
BackendSelector
GojaAdapter
```

Si algún día apareciera una necesidad real de reemplazar el engine, esa necesidad deberá justificar por sí misma la abstracción.

Hasta entonces:

```text
Dou Runtime
    ↓
Goja
```

### 3.4 Un owner por runtime

Una instancia de `goja.Runtime` no es goroutine-safe.

Dou convierte esa restricción técnica en una regla arquitectónica explícita:

```text
Go puede ser concurrente.
Una instancia de Goja no.
Todo acceso a Goja vuelve a un único owner.
```

El trabajo Go concurrente puede ocurrir fuera del owner, pero los resultados que necesiten tocar JavaScript deben volver mediante la frontera del runtime.

M0 ya establece las primitivas mínimas de ownership y liveness necesarias para que esta regla no tenga que reconstruirse más adelante.

## 4. Frontend TypeScript

### Hoy

M0 utiliza la API Go de esbuild únicamente como frontend de lowering:

```text
TypeScript
    ↓
esbuild Transform Go API
    ↓
JavaScript en memoria
    ↓
Goja
```

Esto hace que Dou sea **TypeScript-first**, pero todavía no TypeScript-native en el sentido fuerte.

M0 no promete semantic type checking equivalente a `tsc --noEmit`.

### Dirección objetivo

El objetivo es utilizar el frontend oficial de TypeScript escrito en Go cuando exponga una API pública, estable y embebible adecuada para Dou:

```text
TypeScript
    ↓
official TypeScript frontend in Go
parse + understand/check + emit
    ↓
internal execution representation
    ↓
Goja
```

Dou no debe copiar, forkear ni internalizar el compilador de TypeScript sólo para adelantar esa transición.

La dependencia temporal de esbuild no debe convertirse accidentalmente en la arquitectura conceptual de Dou.

## 5. Qué Dou no es

Dou no es, por defecto:

- un clon de Node.js;
- un clon de Bun;
- un clon de Deno;
- Bento v2;
- una capa de compatibilidad CommonJS;
- un package manager;
- un bundler;
- un framework de engines intercambiables;
- un compilador TypeScript propio;
- una colección de APIs agregadas por compatibilidad antes de existir una necesidad de Dou.

Compatibilidad externa puede convertirse en una feature futura si existe una necesidad real.

No define la arquitectura nativa.

> **Compatibility is a feature. It is not the architecture.**

## 6. North star de experiencia

La experiencia final debe sentirse pequeña y predecible:

```bash
dou run main.ts
dou test
dou build main.ts
dou fmt
```

Estos comandos son dirección de producto, no una promesa de que todos existan en los primeros milestones.

Cada comando debe aparecer sólo cuando exista un comportamiento real que lo justifique.

## 7. Roadmap canónico

El roadmap fija **capacidades conceptuales**, no implementaciones anticipadas.

Cada milestone debe definir posteriormente su semántica exacta mediante BDD y SDD.

### M0 — Ejecución TypeScript y núcleo del runtime

Objetivo:

> Dou puede ejecutar un programa TypeScript de un archivo mediante un runtime Go autocontenido.

M0 establece:

- `dou run <file.ts>`;
- TypeScript lowering en memoria;
- Goja como único engine;
- `console.log` mínimo;
- errores explícitos;
- un único owner de Goja;
- `Post` como puente cross-goroutine;
- `Ref`/`Unref` para liveness interno;
- integración real con Promise settlement sobre el owner;
- build Pure Go;
- sin Node/npm/tsc/esbuild executable requeridos en runtime.

M0 deliberadamente no incorpora módulos, package resolution, APIs públicas de I/O ni tooling adicional.

### M1 — Composición de programas: módulos

Objetivo conceptual:

> Dou puede ejecutar un programa TypeScript compuesto por más de un módulo.

M1 introduce el **modelo nativo de módulos de Dou**.

La tesis fija el problema a resolver, no todavía sus detalles de resolución.

BDD y SDD de M1 deberán decidir, bajo la Design Law:

- qué formas de import/export pertenecen al modelo nativo;
- cómo se identifica y resuelve un módulo;
- cuándo un módulo se carga y ejecuta;
- cómo se reportan errores;
- qué semánticas se excluyen deliberadamente.

M1 no debe asumir automáticamente Node resolution, CommonJS, `node_modules`, `package.json`, aliases, extension guessing, bundling o una abstracción de resolver.

### M2 — Primera capacidad async pública y expansión del lifecycle

Objetivo conceptual:

> Dou puede exponer una capacidad asíncrona real a TypeScript sin romper el modelo de ownership del runtime.

La planificación original situaba aquí gran parte de las bases de lifecycle/async.

Durante M0 se descubrió que el single-owner de Goja era una restricción fundacional, por lo que el owner loop, `Post` y el accounting mínimo `Ref`/`Unref` fueron adelantados a M0.

Por eso M2 **no** reconstruirá un event loop desde cero.

M2 utilizará la base ya existente para introducir la primera capacidad async pública y sólo ampliará el lifecycle cuando esa capacidad lo requiera.

La API concreta se decide en su BDD/SDD; la tesis no la inventa anticipadamente.

### M3 — I/O fundamental

Objetivo conceptual:

> Dou puede realizar I/O fundamental manteniendo una API pequeña, explícita y coherente con su runtime.

M3 amplía las capacidades útiles del runtime a partir del modelo async ya probado.

El conjunto exacto de I/O, sus nombres y sus contratos no quedan congelados en esta tesis. Deben emerger de necesidades concretas y pasar por BDD/SDD y la Design Law.

### M4+ — No congelado por anticipación

La tesis deliberadamente no define una lista extensa de milestones hipotéticos.

Después de M3, cada nuevo milestone debe responder a una necesidad real del producto y justificar por qué debe existir.

No se crea roadmap especulativo sólo para parecer completo.

## 8. Cambio deliberado ocurrido en M0

El roadmap original separaba de forma más estricta:

```text
M0  TypeScript → Goja
M1  módulos
M2  lifecycle / async
M3  I/O
```

La investigación de Goja mostró que ownership y retorno al owner son condiciones de corrección para cualquier futura integración async.

Por eso M0 incorporó únicamente la infraestructura mínima necesaria:

```text
single owner
Post
Ref / Unref
Promise owner-side settlement test
```

Esto **no cambia M1**.

M1 sigue siendo composición mediante módulos.

El cambio sólo significa que M2 parte de una base correcta en lugar de reemplazar el corazón del runtime.

## 9. Disciplina de milestones

Cada milestone debe vivir en:

```text
docs/milestones/Mx/
├── BDD.md
└── SDD.md
```

El proceso obligatorio es:

```text
THESIS
  ↓
definir objetivo del milestone
  ↓
BDD
  ↓
validación humana
  ↓
SDD
  ↓
validación humana
  ↓
implementación
  ↓
tests / CI
  ↓
revisión
  ↓
merge
```

Crear una rama o escribir código no sustituye la validación del diseño.

La pregunta obligatoria en BDD y SDD es:

> **¿Cómo lo harían los creadores de Go?**

La respuesta debe distinguir principios documentados de Go de las inferencias de diseño que Dou hace a partir de ellos.

## 10. Criterio de evolución

Dou crece añadiendo la menor cantidad de mecanismo necesaria para adquirir una capacidad nueva completa.

Antes de aceptar arquitectura nueva preguntamos:

> **¿Qué podemos eliminar y seguir resolviendo correctamente el problema?**

Si una feature requiere muchas capas para explicar una capacidad pequeña, el diseño debe volver a revisarse.

La meta no es minimizar líneas a cualquier costo.

La meta es minimizar **conceptos independientes que una persona necesita mantener en la cabeza para entender Dou**.

## 11. Regla final

Dou debe poder evolucionar sin perder su identidad:

```text
TypeScript as the programming model
Go as implementation and design discipline
Goja as the single engine
one owner
small explicit primitives
composition before compatibility
one runtime
one way
```

**TypeScript, with Go underneath.**  
**One runtime. One way.**
