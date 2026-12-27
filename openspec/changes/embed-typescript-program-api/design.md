# Design

## Context

El frontend actual invoca el proceso tsc, pide createProgram, diagnósticos sintácticos y AST codificado. El experimento utiliza compiler.NewProgram, un host explícito y las mismas opciones del frontend, sin cambiar lowering, bytecode ni VM.

## How would the creators of Go do it?

Principios de Go: preferir composición explícita, APIs concretas, errores devueltos y mecanismos de la biblioteca estándar (os.Root). Inferencia para Dou: una API pequeña que expone Program, SourceFileNames, SyntacticDiagnostics, SourceFile y Close; no introducir una interfaz de motor, fábrica ni selección de runtime. El diseño no atribuye esta implementación particular a los creadores de Go.

## Decisions

- El Program posee el handle raíz y lo libera con Close; los errores son valores, no panics intencionales.
- La adaptación vfs.FS solo permite lecturas de os.Root y recursos embebidos del compilador; escrituras devuelven permiso denegado. Realpath no usa EvalSymlinks sobre rutas OS libres.
- Las opciones de compilación coinciden con las actuales. Microsoft es la autoridad de gramática, módulos y diagnósticos. El decodificador AST de Dou comprueba el protocolo.
- Los diagnósticos incluyen código y posición UTF-16 obtenida del compilador, sin volver a leer archivos desde Dou.
- La ruta anterior queda únicamente como comparación y build por defecto mientras esta investigación esté aislada. El tag temporal no es un selector de runtime ni una propuesta de doble frontend en producción.
- La prueba de la CLI incorpora exactamente el pin del fork. No ejecutar código externo, no emitir JavaScript y no cambiar la semántica de ejecución.

## Risks / Trade-offs

- Go 1.26 es condición de adopción.
- La construcción síncrona del programa, memoria y panics no tienen el aislamiento del subprocess; comprobar contextos en límites no es un timeout duro.
- os.Root no es un sandbox y no garantiza confinamiento de mounts ni bloqueo de archivos especiales ante cambios concurrentes.
- Confirmar equivalencia entre resolución, diagnósticos, plataforma y casos con symlinks. La validación actual solo exige diagnósticos sintácticos, no type checking.
- No asumir una mejora de rendimiento hasta medir inicio, RSS y tamaño del binario.

La revisión final debe responder el checklist de docs/DESIGN-LAW.md antes de sustituir el frontend.
