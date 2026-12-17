# Spec Delta

## Purpose

Seguro por defecto: un programa de cálculo puro corre sin permisos; toda autoridad del host (archivos, red, servidores, entorno) requiere una concesión explícita. Una única política inmutable, creada al arrancar, decide cada operación del host antes de que llegue al adaptador.

## ADDED Requirements

### Requirement: Default-deny baseline
Sin ningún flag `--allow-*`, el programa SHALL poder ejecutar cálculo puro, la biblioteca estándar sin acceso privilegiado, `console`/stdout/stderr (sujetos a `--max-output`), `dou.sleep`, `dou.args` y la importación de módulos locales dentro de la raíz de módulos. Las operaciones de `dou.fs`, `dou.http.request`, `dou.http.serve` y `dou.env` SHALL fallar con un error capturable de nombre `PermissionDenied` cuyo mensaje nombre la capacidad y el flag que la concede. No existe capacidad de ejecutar procesos externos y este change no la añade.

#### Scenario: Cálculo puro sin flags
- **WHEN** se ejecuta `console.log([1,2,3].map(x => x * 2))` sin flags
- **THEN** imprime el resultado y sale con código 0

#### Scenario: Lectura denegada por defecto
- **WHEN** se ejecuta `await dou.fs.readText("data.txt")` sin flags
- **THEN** la llamada lanza `PermissionDenied` con un mensaje que menciona `--allow-read`, y no se abre el archivo

#### Scenario: Flags tras el archivo
- **WHEN** se ejecuta `dou run main.ts --allow-read=/tmp`
- **THEN** `dou.args` contiene `--allow-read=/tmp` y no se concede nada

### Requirement: Explicit grants
Las concesiones SHALL darse solo con flags antes del archivo: `--allow-read[=ruta,...]`, `--allow-write[=ruta,...]`, `--allow-net[=host[:puerto],...]`, `--allow-bind[=host[:puerto],...]`, `--allow-env[=NOMBRE,...]` y `--allow-all`. La forma sin valor concede la capacidad sin restricción de ruta/host/nombre, salvo `--allow-bind` sin valor, que concede solo loopback. Una concesión no SHALL implicar otra (leer no permite escribir ni conectar). La política SHALL ser inmutable durante la ejecución y compartida por todos los módulos, closures, timers y handlers HTTP; ningún código del programa SHALL poder ampliarla.

#### Scenario: Concesión acotada
- **WHEN** se ejecuta con `--allow-read=./data` y el programa lee `./data/a.txt` y `./otro/b.txt`
- **THEN** la primera lectura funciona y la segunda lanza `PermissionDenied`

#### Scenario: Leer no es escribir
- **WHEN** solo se concede `--allow-read=./data` y el programa escribe en `./data/x`
- **THEN** lanza `PermissionDenied` mencionando `--allow-write`

#### Scenario: Flag desconocido o malformado
- **WHEN** se ejecuta con `--allow-foo` o `--allow-net=` vacío
- **THEN** sale con código 1 y un mensaje de uso, sin ejecutar el programa

### Requirement: Filesystem confinement
`dou.fs` SHALL operar solo bajo los directorios concedidos, abriendo cada concesión con `os.OpenRoot` y accediendo con los métodos de `os.Root`; las rutas con `..` o enlaces simbólicos que escapen de la concesión SHALL fallar con error aunque la ruta léxica parezca interna. Las rutas relativas se resuelven contra el directorio de trabajo. Las lecturas SHALL respetar el tope de tamaño existente.

#### Scenario: Escape por symlink
- **WHEN** un symlink dentro de la raíz concedida apunta fuera y el programa lo lee
- **THEN** la lectura falla y no devuelve datos de fuera

#### Scenario: Escape por ..
- **WHEN** el programa lee `<raíz>/../secreto`
- **THEN** falla

#### Scenario: Escritura bajo la concesión
- **WHEN** se concede `--allow-write=./out` y el programa escribe `./out/r.txt`
- **THEN** el archivo se crea; escribir `./r.txt` lanza `PermissionDenied`

### Requirement: Network egress control
`dou.http.request` SHALL conectar solo a hosts y puertos concedidos con `--allow-net`, SHALL ignorar los proxies del entorno y SHALL validar la dirección IP real de cada conexión: direcciones loopback, privadas, link-local, de metadatos cloud y otras reservadas (incluidas las IPv4 mapeadas en IPv6) SHALL rechazarse salvo que la concesión nombre explícitamente esa IP o `localhost`. Las redirecciones SHALL reevaluarse por salto contra la política.

#### Scenario: Host concedido que resuelve a IP privada
- **WHEN** un host concedido resuelve a `10.0.0.5` sin concesión de esa IP
- **THEN** la conexión falla

#### Scenario: Redirección a metadatos
- **WHEN** un host concedido redirige a `http://169.254.169.254/`
- **THEN** la petición falla sin conectar

#### Scenario: IPv4 mapeada
- **WHEN** el destino es `::ffff:127.0.0.1`
- **THEN** se trata como loopback y se rechaza salvo concesión explícita

#### Scenario: Host no concedido
- **WHEN** el programa solicita `http://otro.example/` con `--allow-net=api.example.com`
- **THEN** lanza `PermissionDenied` sin resolver el nombre

### Requirement: Bind control
`dou.http.serve` SHALL requerir `--allow-bind` y SHALL enlazar solo a direcciones y puertos concedidos; `--allow-bind` sin valor concede únicamente loopback. Enlazar a `0.0.0.0`/`::` o a una interfaz externa requiere concesión explícita de esa dirección.

#### Scenario: Sin concesión
- **WHEN** el programa llama `dou.http.serve("127.0.0.1:0", handler)` sin flags
- **THEN** lanza `PermissionDenied`

#### Scenario: Bind a todas las interfaces
- **WHEN** se ejecuta con `--allow-bind` y el programa enlaza `0.0.0.0:0`
- **THEN** lanza `PermissionDenied`

### Requirement: Environment allow-list
`dou.env.get` SHALL devolver valores solo para los nombres concedidos con `--allow-env`; sin concesión, o para un nombre no concedido, SHALL lanzar `PermissionDenied`. El programa SHALL NOT poder enumerar el entorno.

#### Scenario: Variable no concedida
- **WHEN** se lee `dou.env.get("HOME")` con `--allow-env=PATH`
- **THEN** lanza `PermissionDenied`

### Requirement: Module root confinement
La carga de módulos SHALL limitarse a una raíz de módulos: por defecto el directorio del entrypoint, o la indicada con `--module-root=<dir>` (que SHALL contener al entrypoint). Los imports relativos y la resolución de paquetes (`node_modules`, sin ascender por encima de la raíz) SHALL leerse con `os.Root` sobre esa raíz; los escapes por rutas relativas, absolutas o enlaces simbólicos SHALL fallar antes de ejecutar código del programa. Esta raíz es independiente de `--allow-read`: no concede lectura al programa y las lecturas del programa no amplían la raíz.

#### Scenario: Import fuera de la raíz
- **WHEN** el entrypoint importa `../fuera.ts` sin `--module-root`
- **THEN** el build falla y no se ejecuta ninguna línea del programa

#### Scenario: Raíz ampliada
- **WHEN** `dou run ./src/main.ts --module-root=.` y `main.ts` importa `../lib/util.ts`
- **THEN** el import funciona

#### Scenario: Symlink de módulo hacia fuera
- **WHEN** un archivo dentro de la raíz es un symlink a un `.ts` fuera de ella y se importa
- **THEN** falla

#### Scenario: Raíz que no contiene el entrypoint
- **WHEN** `--module-root` apunta a un directorio que no contiene el entrypoint
- **THEN** sale con código 1 antes de compilar

### Requirement: Frontend process hygiene
El proceso del compilador TypeScript SHALL ejecutarse con un entorno mínimo (sin variables heredadas del proceso de Dou, salvo las imprescindibles para ejecutarse), y su directorio de trabajo SHALL ser el de la raíz de módulos. Dou no confina las lecturas internas del compilador: esa frontera requiere aislamiento del sistema operativo y queda fuera de este change.

#### Scenario: Secreto en el entorno
- **WHEN** `dou run` se ejecuta con `SECRET=abc` en el entorno
- **THEN** el proceso del compilador no recibe `SECRET`
