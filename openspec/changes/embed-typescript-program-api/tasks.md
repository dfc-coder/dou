# Tasks

- [x] Exponer Program directo en una rama candidata del fork.
- [x] Integrar el Program en el build experimental de Dou.
- [x] Preparar prueba de import local, diagnóstico en dependencia, escape y symlink interno.
- [x] Verificar la ejecución de CI, el baseline (22 fixtures) y la CLI sin CGO. Run 50175764188, commit c08deff.
- [x] Ejecutar go test, go test -race y go vet con el tag experimental en los paquetes internal y cmd.
- [ ] Confirmar ejecución no salteada de todos los casos diferenciales, ampliar la revisión de confinamiento y probar plataformas soportadas.
- [ ] Ejecutar openspec validate. La CI habitual mantiene un fallo previo en el smoke de top-level await por falta de --allow-read.
- [x] Registrar tamaño de la CLI Linux amd64 sin CGO (33 393 745 bytes, sin strip).
- [ ] Medir arranque, RSS y tamaño comparativo de los artefactos antes de decidir adopción.
- [ ] Revisar de manera independiente antes de promover el frontend a producción.
