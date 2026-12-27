## ADDED Requirements

### Requirement: Program oficial embebido

El build experimental SHALL crear un Program oficial de Microsoft y obtener diagnósticos sintácticos y AST utilizando llamadas Go directas, manteniendo el lowering actual.

#### Scenario: Ejecución con import local
- **WHEN** se ejecuta un programa TypeScript válido que importa un archivo local dentro de su raíz
- **THEN** el frontend descubre los archivos del Program y la CLI ejecuta el bytecode Dou sin lanzar un compilador externo

#### Scenario: Error sintáctico en dependencia
- **WHEN** un archivo importado contiene sintaxis inválida
- **THEN** la validación informa el diagnóstico sintáctico oficial con código y ubicación

### Requirement: Confinamiento del filesystem del compilador

El frontend embebido SHALL limitar las lecturas OS a la raíz de módulos y denegar escrituras, con acceso adicional únicamente a recursos embebidos del compilador.

#### Scenario: Ruta o symlink externo
- **WHEN** un import o entry apunta fuera de la raíz, incluso por un symlink
- **THEN** el compilador no puede leer ese archivo OS ni obtener su AST
