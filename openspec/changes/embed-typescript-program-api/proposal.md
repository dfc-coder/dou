# Proposal

## Why

Eliminar el proceso externo de TypeScript puede reducir el arranque y las copias del protocolo, y permitir una distribución de Dou en un único binario. El parser directo ya está validado; falta la API de programas que el frontend actual utiliza.

## What Changes

- Exponer un Program oficial en el fork mediante una capa pública mínima.
- Obtener diagnósticos sintácticos y AST sin subprocess ni JSON-RPC.
- Usar un filesystem de solo lectura confinado a la raíz del módulo.
- Probar el camino de ejecución mediante un tag de compilación temporal.
- Mantener las versiones de producción y main sin cambios hasta la revisión.

Fuera de alcance: JIT, nueva VM, type checking obligatorio, reemplazo definitivo del frontend, límites duros in-process y sincronización automatizada activa.

## Capabilities

### New Capabilities

- `embedded-typescript-program-api`: API Program embebida con confinamiento de lecturas y persistencia del contrato AST.

### Modified Capabilities

Ninguna en producción durante este experimento.

## Impact

El fork requiere Go 1.26. El experimento usa un módulo temporal; no se modifican las dependencias del binario de producción.
