# Spec Delta

## Purpose

Restringir la autoridad del host con una política compilada una vez y aplicada en los puntos de paso (`dou.*`, módulos, `tsc`), con concesiones explícitas y sin autoridad ambiente cuando se activa `--deny-all`.

## ADDED Requirements

### Requirement: Opt-in deny-all baseline
Sin `--deny-all` el programa SHALL mantener la autoridad actual del proceso. Con `--deny-all`, el global `dou` SHALL contener solo las capacidades concedidas por `--allow-*`; las no concedidas SHALL estar ausentes (`undefined`), no ser stubs que lancen. Los argumentos posteriores al archivo SHALL seguir siendo del programa.

#### Scenario: Capacidad ausente
- **WHEN** se ejecuta `console.log(typeof dou.fs, typeof dou.http)` con `--deny-all`
- **THEN** imprime `undefined undefined`

#### Scenario: Flags tras el archivo
- **WHEN** se ejecuta `dou run main.ts --allow-read=/tmp`
- **THEN** `dou.args` contiene `--allow-read=/tmp` y no se concede nada

### Requirement: Filesystem confinement
Con concesiones `--allow-read`/`--allow-write`, `dou.fs` SHALL operar solo bajo los directorios concedidos, resolviendo con `os.Root`: rutas con `..` o symlinks que escapen SHALL fallar con error. La escritura SHALL requerir `--allow-write`. Las lecturas SHALL respetar un tope de tamaño.

#### Scenario: Escape por symlink
- **WHEN** un symlink dentro de la raíz concedida apunta fuera y el programa lo lee
- **THEN** la lectura falla y no devuelve datos de fuera

#### Scenario: Escape por ..
- **WHEN** el programa lee `<raíz>/../secreto`
- **THEN** falla

#### Scenario: Solo lectura
- **WHEN** se concede solo `--allow-read=<dir>` y el programa escribe en `<dir>`
- **THEN** la escritura falla

### Requirement: Network egress control
Con `--allow-net`, `dou.http.request` SHALL conectar solo a hosts y puertos concedidos y SHALL validar la dirección IP resuelta de cada conexión: direcciones loopback, privadas, link-local, de metadatos cloud y otras reservadas SHALL rechazarse salvo concesión explícita. Las redirecciones SHALL reevaluarse por salto y los proxies del entorno SHALL ignorarse.

#### Scenario: Host concedido que resuelve a IP privada
- **WHEN** un host permitido resuelve a `10.0.0.5` sin concesión de ese rango
- **THEN** la conexión falla

#### Scenario: Redirección a metadatos
- **WHEN** un host permitido redirige a `http://169.254.169.254/`
- **THEN** la petición falla sin conectar

#### Scenario: IPv4 mapeada
- **WHEN** el destino es `::ffff:127.0.0.1`
- **THEN** se trata como loopback y se rechaza

### Requirement: Bind control
Con `--deny-all`, `dou.http.serve` SHALL requerir `--allow-bind` y SHALL enlazar solo a direcciones concedidas; sin concesión explícita el único bind permitido es loopback.

#### Scenario: Bind a todas las interfaces
- **WHEN** el programa llama `dou.http.serve("0.0.0.0:0", handler)` sin concesión
- **THEN** falla

### Requirement: Environment allow-list
Con `--deny-all`, `dou.env.get` SHALL devolver valores solo para los nombres concedidos con `--allow-env`; los demás SHALL devolver `undefined`.

#### Scenario: Variable no concedida
- **WHEN** se lee `dou.env.get("HOME")` con `--allow-env=PATH`
- **THEN** devuelve `undefined`

### Requirement: Module loading confinement
Con `--deny-all`, la carga de módulos SHALL limitarse al árbol del directorio del entrypoint más las concesiones de lectura, sin ascender a `node_modules` de directorios ancestros; un import fuera de la raíz SHALL fallar antes de ejecutar.

#### Scenario: Import fuera de la raíz
- **WHEN** el entrypoint importa `../fuera.ts`
- **THEN** falla antes de ejecutar código del programa

### Requirement: Frontend process hygiene
El proceso `tsc` SHALL ejecutarse siempre con un entorno mínimo, sin variables heredadas del programa que lo invoca.

#### Scenario: Secreto en el entorno
- **WHEN** `dou run` se ejecuta con `SECRET=abc` en el entorno
- **THEN** el proceso `tsc` no recibe `SECRET`
