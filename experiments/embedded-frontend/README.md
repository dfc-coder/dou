# Frontend TypeScript embebido (incremento Program API)

La rama de investigación prueba el compilador oficial enlazado al binario de Dou y sustituye el transporte del frontend **solo en la compilación experimental** `-tags=embedded_typescript`. El ejecutable de producción, su go.mod y main no cambian.

## Reproducción

Requiere Go 1.26, Bash, Python 3 y acceso al módulo Go fijado.

```sh
bash experiments/embedded-frontend/run.sh
```

El script resuelve el commit inmutable del fork a su pseudoversión, prepara un módulo Go temporal y compila sin CGO los tests y la CLI. Ejecuta el test del parser original, el Program API, la línea base de compatibilidad y un smoke de la CLI sin PATH ni frontend ejecutable. El valor inválido de `DOU_TYPESCRIPT_COMPILER` solo evita que los guards históricos salteen los tests; no se utiliza en la CLI.

## Dependencia

- Upstream: https://github.com/microsoft/TypeScript
- Revisión base: cf7b9361a33fa0c8e1afa3cf45fde29c9ab23ec0
- Fork candidato: 141c86e9c45882a6a34fffd606e40758301844c1
- Se conserva el path del módulo upstream. La versión del fork se fija con un reemplazo remoto y no se modifica el compilador original.

## Alcance

- Crear el Program con las opciones actuales: noLib, allowJs, módulo forzado.
- Consultar nombres de SourceFiles, diagnósticos sintácticos oficiales y AST binario directo.
- Confinar las lecturas a la raíz del módulo mediante os.Root; permitir librerías embebidas de Microsoft y rechazar escrituras; no ejecutar mappers externos.
- Reutilizar el decodificador y lowering actuales, sin generar JavaScript.
- La validación es sintáctica; los imports no resolubles siguen siendo responsabilidad del loader de Dou. El tag de investigación no será un selector de runtime en una distribución final.

## Validación experimental

[Run 50175764188](https://github.com/dfc-coder/dou/actions/runs/50175764188), commit de código `c08deff`: PASS. El baseline ejecutó 22 fixtures. La CLI Linux amd64 sin CGO imprimió `42` desde dos módulos TypeScript con PATH inválido y sin DOU_TYPESCRIPT_COMPILER. El binario sin strip ocupó 33 393 745 bytes. También pasaron go test, go vet y go test -race con los tags experimentales en internal y cmd. No se midió el arranque ni RSS; no se verificaron Windows y macOS ni la ejecución no salteada de cada caso diferencial. El workflow habitual conserva un fallo previo del smoke de top-level await por falta de --allow-read.

## Antes de adoptar en producción

- Revisar el confinamiento con mounts, cambios concurrentes y archivos especiales; os.Root no es un sandbox del proceso.
- La construcción síncrona del Program no tiene cancelación fuerte ni aislamiento ante un panic del compilador. El contexto se comprueba en los límites de llamadas.
- Comparar salida y diagnósticos contra el frontend anterior; ampliar la revisión diferencial y verificar multiplataforma. La suite experimental, race y vet ya pasaron en Linux.
- Medir tamaño del binario, memoria y latencia de inicio antes de sustituir el subprocess.
- Añadir sincronización de upstream con candidatos verificados y actualizaciones explícitas del pin.
