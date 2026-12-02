# Garantías — Tarea 12 — Reporte (Parte 1: `msp-api`)

> **PR:** [#36](https://github.com/abdimuy/msp-api/pull/36) (`feat/garantias-t12-pendientes` → `main`)
> **SHA de código y pruebas verificado:** `80d630c7b25ff5180d8c89f69de27b8f728f0797` (`80d630c`, **MEDIDO** el 2026-12-02 con `git rev-parse HEAD`)
>
> El commit inmediato posterior en `feat/garantias-t12-pendientes` únicamente agrega este reporte y `docs/superpowers/plans/garantias-task-10-report.md` sin modificar código ni pruebas.
>
> **Nota de higiene:** en las salidas literales capturadas en este reporte se omitió la advertencia de `go: writing stat cache` del entorno sandbox y se sustituyó el prefijo absoluto del workspace en trazas de `testify` por `<repo>/` para no incluir rutas personales, contraseñas ni tokens.

---

## 1. Alcance entregado en `msp-api` (Parte 1)

1. **P1 (`GET /v2/garantias/catalogos`, `obtener-catalogos`):** implementado en `internal/garantias/infra/garhttp/{routes.go,handlers_catalogos.go,dto_catalogos.go}` y `internal/garantias/app/consultas.go` (`AutorizarCatalogos`), con permiso `garantias:leer`. OpenAPI montado de garantías pasa a **19 operaciones**.
2. **P2 (barrido de seguridad con conteo fijo y lista explícita):** actualizado `internal/garantias/infra/garhttp/security_test.go` con `obtener-catalogos`, `operacionesEsperadas = 19` y la lista explícita de los 19 `operationId`.
3. **P3 (prueba de arranque sobre el router `/v2` real):** extraído `mountV2Routes(r chi.Router, d v2RouterDeps) huma.API` en `cmd/api/server.go` (eliminando el helper `montarGarantias`). En `cmd/api/garantias_wiring_test.go` se borró `TestGarantiasWiring_MontajeSinMiddlewareIdem` (lectura de texto de `server.go`) y se probaron sobre `mountV2Routes`:
   - `GET /v2/garantias` sin token → `401 Unauthorized`;
   - las 19 operaciones por `operationId` y `GET /v2/garantias/catalogos` → `200 OK`;
   - `POST /v2/garantias` repetido con la misma `Idempotency-Key` respondiendo `200 OK` mediante fakes en memoria y un `idempotency.Store` falso (`almacenIdemPrueba`), comprobando ausencia de `Idempotent-Replay` y cero lecturas/escrituras en `idemStore` (más control positivo envolviendo el mismo router real con `idempotency.Middleware`).
4. **P4 (E2E subida/descarga/reintento contra Firebird):** `internal/garantias/infra/garhttp/e2e_imagenes_test.go` (`TestE2EImagenes_SubirDescargarYReintentar`) dentro de `fbtestutil.WithTestTransaction`, verificando subida `200`, reintento idempotente con 1 sola fila en `MSP_GA_IMAGEN`, descarga binaria exacta (`Content-Type` y bytes), y presencia de la imagen en `GET /garantias/{id}` dentro del evento sembrado con `tipo = "evidencia"`, `descripcion`, `url` y sin `huella`.
5. **P5 (controles faltantes):**
   - Control positivo + filtro por IDs sembrados en `TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo` (`bandeja_repo_test.go`);
   - `ImagenRepo.Obtener` e `ImagenRepo.ListarPorEventos` en `TestLecturasPublicas_NoDejanTransaccionesAbiertas` (`read_tx_test.go`);
   - Casos HTTP faltantes en `adjunto_imagen_http_test.go` (`422` no es imagen, `409` otros bytes, `404` evento de otra garantía, `created_at` en camino feliz);
   - Autorización de descarga en `app` (`TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage`);
   - `$(GREMLINS_TMPDIR)` en `test-mutation-garantias-domain` y `test-mutation-garantias-app` del `Makefile`;
   - Comentario corregido en `candado_test.go:91`.
6. **P6 + ajustes de revisión del PR #36:**
   - Retirados `migrations-firebird/000072_orden_msp_ga_evento.{up,down}.sql` y el cambio en `internal/garantias/infra/garfb/queries.go` (restaurado a `origin/main` `6e0e44f`);
   - Eliminados comentarios duplicados en `dto_catalogos.go` y `handlers_catalogos.go`;
   - `internal/garantias/app/service.go` sin cambios nuevos respecto al commit previo del PR;
   - Redactados y entregados `docs/superpowers/plans/garantias-task-10-report.md` y este reporte.

---

## 2. Verificación literal sobre `80d630c7b25ff5180d8c89f69de27b8f728f0797` (**MEDIDO**, 2026-12-02)

### 2.1 Estática, seal, mojibake y pruebas sin `FB_DATABASE`

```sh
gofmt -l internal/garantias cmd/api
go vet ./internal/garantias/... ./cmd/api/...
go build ./...
golangci-lint run --allow-parallel-runners --timeout 20m ./internal/garantias/... ./cmd/api/...
make check-sealed MODULE=garantias
grep -rn 'Ã' internal/garantias
FB_DATABASE="" go test -race -count=1 -p 1 ./internal/garantias/... ./cmd/api/...
```

Salida literal (**MEDIDO**):

```text
=== SHA ===
80d630c7b25ff5180d8c89f69de27b8f728f0797
=== gofmt ===
=== go vet ===
=== go build ===
=== golangci-lint ===
0 issues.
=== check-sealed ===
✔ garantias is sealed
=== mojibake ===
(sin coincidencias)
=== unit tests FB_DATABASE='' ===
ok  	github.com/abdimuy/msp-api/internal/garantias	1.017s
ok  	github.com/abdimuy/msp-api/internal/garantias/app	1.075s
ok  	github.com/abdimuy/msp-api/internal/garantias/domain	1.060s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	1.020s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	1.997s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/identidad	1.011s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/storage	1.025s
ok  	github.com/abdimuy/msp-api/internal/garantias/ports/outbound	1.011s
ok  	github.com/abdimuy/msp-api/cmd/api	1.105s
```

### 2.2 Pruebas con Firebird, cobertura y pisos (`make coverage-garantias`)

```sh
set -a && source .env && set +a
go clean -testcache && go test -race -count=1 -p 1 -coverprofile=cov.out ./internal/garantias/... ./cmd/api/...
go tool cover -func=cov.out | grep -E "garantias/(app|infra)"
make coverage-garantias
```

Salida literal (**MEDIDO** contra `mueblera-firebird` / `/firebird/data/MSPTEST.FDB`):

```text
=== go clean -testcache && go test -race -count=1 -p 1 -coverprofile=cov.out ./internal/garantias/... ./cmd/api/... ===
ok  	github.com/abdimuy/msp-api/internal/garantias	1.014s	coverage: 94.4% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/app	1.082s	coverage: 97.0% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/domain	1.073s	coverage: 99.3% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	7.548s	coverage: 91.5% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	3.163s	coverage: 91.6% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/identidad	1.014s	coverage: 100.0% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/storage	1.027s	coverage: 85.5% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/ports/outbound	1.012s	coverage: 100.0% of statements
ok  	github.com/abdimuy/msp-api/cmd/api	1.217s	coverage: 24.1% of statements
```

Extracto de `go tool cover -func=cov.out | grep -E "garantias/(app|infra)"` (**MEDIDO**):

```text
github.com/abdimuy/msp-api/internal/garantias/app/abrir_garantia.go:50:			AbrirGarantia						100.0%
github.com/abdimuy/msp-api/internal/garantias/app/adjuntar_imagen.go:24:		AdjuntarImagen						83.3%
github.com/abdimuy/msp-api/internal/garantias/app/blob.go:18:				guardarBlob						100.0%
github.com/abdimuy/msp-api/internal/garantias/app/blob.go:62:				descartarBlobSiNoQuedo					100.0%
github.com/abdimuy/msp-api/internal/garantias/app/cerrar.go:32:				Cerrar							100.0%
github.com/abdimuy/msp-api/internal/garantias/app/cerrar.go:51:				puntosDeAuditoria					100.0%
github.com/abdimuy/msp-api/internal/garantias/app/consultas.go:109:			Detalle							94.4%
github.com/abdimuy/msp-api/internal/garantias/app/consultas.go:154:			ObtenerImagen						100.0%
github.com/abdimuy/msp-api/internal/garantias/app/consultas.go:226:			AutorizarCatalogos					0.0%
github.com/abdimuy/msp-api/internal/garantias/app/service.go:174:			revisarClave						100.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garfb/bandeja_repo.go:67:		buildBandejaWhere					100.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garfb/imagen_repo.go:131:		Obtener							92.3%
github.com/abdimuy/msp-api/internal/garantias/infra/garfb/imagen_repo.go:191:		ListarPorEventos					90.6%
github.com/abdimuy/msp-api/internal/garantias/infra/garhttp/handlers_catalogos.go:10:	ObtenerCatalogos					100.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garhttp/handlers_consultas.go:59:	ObtenerGarantia						100.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garhttp/handlers_imagenes.go:27:	AdjuntarImagen						80.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garhttp/handlers_imagenes.go:89:	ObtenerImagen						80.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garhttp/routes.go:27:		MountRouter						96.4%
github.com/abdimuy/msp-api/internal/garantias/infra/identidad/identidad.go:26:		New							100.0%
github.com/abdimuy/msp-api/internal/garantias/infra/storage/filesystem.go:134:		Get							90.9%
```

*(Nota: `AutorizarCatalogos` marca `0.0%` en `cov.out` por paquete individual porque su invocación ocurre desde `garhttp/catalogos_test.go`, donde `ObtenerCatalogos` registra `100.0%`.)*

Salida literal de `make coverage-garantias` (**MEDIDO**):

```text
=== make coverage-garantias ===
./scripts/go-cover-gate.sh ./internal/garantias/... scripts/cover-floors-garantias.txt
── cobertura: ./internal/garantias/...
ok  	github.com/abdimuy/msp-api/internal/garantias	0.003s	coverage: 94.4% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.032s	coverage: 97.0% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/domain	0.038s	coverage: 99.3% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	5.163s	coverage: 91.5% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	1.008s	coverage: 91.6% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/identidad	0.004s	coverage: 100.0% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/storage	0.033s	coverage: 85.5% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/ports/outbound	0.003s	coverage: 100.0% of statements
✔ internal/garantias: 94.4% (piso 70%)
✔ internal/garantias/app: 97.0% (piso 95%)
✔ internal/garantias/domain: 99.3% (piso 99%)
✔ internal/garantias/infra/garfb: 91.5% (piso 85%)
✔ internal/garantias/infra/garhttp: 91.6% (piso 90%)
✔ internal/garantias/infra/identidad: 100.0% (piso 100%)
✔ internal/garantias/infra/storage: 85.5% (piso 85%)
✔ internal/garantias/ports/outbound: 100.0% (piso 70%)
✔ cobertura: 8 paquetes sobre su piso
```

### 2.3 Mutación automática (`make test-mutation-garantias-app`)

Ejecutado sobre `80d630c` con `GREMLINS_TMPDIR="TMPDIR=/tmp"` (en este entorno Linux no existe `/Volumes/M2-1TB/.go-cache/tmp`, **MEDIDO**):

```sh
make test-mutation-garantias-app GREMLINS_TMPDIR="TMPDIR=/tmp"
```

Salida literal (resumen final):

```text
TMPDIR=/tmp ./scripts/gremlins-gate.sh ./internal/garantias/app 80 90
── mutación: ./internal/garantias/app (eficacia ≥ 80%, evaluados ≥ 90%)
Starting...
Gathering coverage... done in 406.421928ms
...
Mutation testing completed in 30 seconds 590 milliseconds
Killed: 111, Lived: 8, Not covered: 10
Timed out: 0, Not viable: 0, Skipped: 0
Test efficacy: 93.28%
Mutator coverage: 92.25%
   mutantes: 129 · evaluados: 119 (92%) · expirados: 0 · eficacia: 93.28%
✔ ./internal/garantias/app
```

---

## 3. Ejemplo real de `GET /v2/garantias/catalogos` (`obtener-catalogos`)

Capturado desde `TestCatalogos_RespuestaCompleta` sobre `80d630c` (**MEDIDO**, 2026-12-02):

Petición:
- `GET /v2/garantias/catalogos`
- `Authorization: Bearer <jwt>` (usuario con `garantias:leer`)

Respuesta `200 OK`:

```json
{
  "$schema": "https://example.com/v2/schemas/ObtenerCatalogosResponseBody.json",
  "etapas": [
    "registrado",
    "pendiente_recoleccion",
    "recolectado",
    "en_revision",
    "orden_generada",
    "enviado_proveedor",
    "dictamen_recibido",
    "reparado_proveedor",
    "espera_respuesta_cliente",
    "en_taller",
    "reparado_taller",
    "cambio_autorizado",
    "listo_entrega",
    "entregado",
    "reingresado_inventario",
    "standby",
    "segunda_mano",
    "desarmado",
    "merma"
  ],
  "ubicaciones": [
    "domicilio_cliente",
    "en_transito",
    "almacen_revision",
    "taller",
    "proveedor",
    "almacen_segunda_mano",
    "entregado",
    "baja"
  ],
  "estados": [
    "abierto",
    "en_proceso",
    "listo_entrega",
    "entregado",
    "cerrado",
    "cancelado"
  ],
  "tipos_evento": [
    "folio_abierto",
    "folio_en_proceso",
    "folio_listo_entrega",
    "articulo_agregado",
    "articulo_movido",
    "etapa_avanzada",
    "diagnostico_registrado",
    "dictamen_registrado",
    "cambio_autorizado",
    "desenlace_registrado",
    "devolucion_fallida",
    "folio_entregado",
    "folio_cerrado",
    "folio_cancelado",
    "evidencia_adjuntada",
    "correccion",
    "nota"
  ],
  "transiciones": [
    {"origen": "cliente", "etapa": "registrado", "siguientes": ["pendiente_recoleccion"]},
    {"origen": "cliente", "etapa": "pendiente_recoleccion", "siguientes": ["recolectado"]},
    {"origen": "cliente", "etapa": "recolectado", "siguientes": ["en_revision"]},
    {"origen": "cliente", "etapa": "en_revision", "siguientes": []},
    {"origen": "cliente", "etapa": "orden_generada", "siguientes": ["enviado_proveedor"]},
    {"origen": "cliente", "etapa": "enviado_proveedor", "siguientes": ["dictamen_recibido"]},
    {"origen": "cliente", "etapa": "dictamen_recibido", "siguientes": []},
    {"origen": "cliente", "etapa": "reparado_proveedor", "siguientes": ["listo_entrega"]},
    {"origen": "cliente", "etapa": "espera_respuesta_cliente", "siguientes": ["listo_entrega"]},
    {"origen": "cliente", "etapa": "en_taller", "siguientes": ["reparado_taller"]},
    {"origen": "cliente", "etapa": "reparado_taller", "siguientes": ["listo_entrega"]},
    {"origen": "cliente", "etapa": "cambio_autorizado", "siguientes": []},
    {"origen": "cliente", "etapa": "listo_entrega", "siguientes": []},
    {"origen": "cliente", "etapa": "entregado", "siguientes": []},
    {"origen": "cliente", "etapa": "reingresado_inventario", "siguientes": []},
    {"origen": "cliente", "etapa": "standby", "siguientes": []},
    {"origen": "cliente", "etapa": "segunda_mano", "siguientes": []},
    {"origen": "cliente", "etapa": "desarmado", "siguientes": []},
    {"origen": "cliente", "etapa": "merma", "siguientes": []},
    {"origen": "piso", "etapa": "registrado", "siguientes": ["en_revision"]},
    {"origen": "piso", "etapa": "pendiente_recoleccion", "siguientes": []},
    {"origen": "piso", "etapa": "recolectado", "siguientes": ["en_revision"]},
    {"origen": "piso", "etapa": "en_revision", "siguientes": ["reingresado_inventario"]},
    {"origen": "piso", "etapa": "orden_generada", "siguientes": ["enviado_proveedor"]},
    {"origen": "piso", "etapa": "enviado_proveedor", "siguientes": ["dictamen_recibido"]},
    {"origen": "piso", "etapa": "dictamen_recibido", "siguientes": []},
    {"origen": "piso", "etapa": "reparado_proveedor", "siguientes": ["listo_entrega"]},
    {"origen": "piso", "etapa": "espera_respuesta_cliente", "siguientes": ["listo_entrega"]},
    {"origen": "piso", "etapa": "en_taller", "siguientes": ["reparado_taller"]},
    {"origen": "piso", "etapa": "reparado_taller", "siguientes": ["listo_entrega"]},
    {"origen": "piso", "etapa": "cambio_autorizado", "siguientes": []},
    {"origen": "piso", "etapa": "listo_entrega", "siguientes": ["reingresado_inventario"]},
    {"origen": "piso", "etapa": "entregado", "siguientes": []},
    {"origen": "piso", "etapa": "reingresado_inventario", "siguientes": []},
    {"origen": "piso", "etapa": "standby", "siguientes": []},
    {"origen": "piso", "etapa": "segunda_mano", "siguientes": []},
    {"origen": "piso", "etapa": "desarmado", "siguientes": []},
    {"origen": "piso", "etapa": "merma", "siguientes": []}
  ]
}
```

---

## 4. Mutantes S1–S10 sobre `80d630c` (**MEDIDO**, 2026-12-02)

| # | Mutante | Resultado | Prueba que lo mata |
|---|---|---|---|
| S1 | No registrar `obtener-catalogos` en `routes.go` (y su fila en `security_test.go`) | **MUERTO** | `TestSeguridad_TablaCoincideConOpenAPI` |
| S2 | El catálogo omite la última etapa de `domain.Etapas()` | **MUERTO** | `TestCatalogos_RespuestaCompleta` |
| S3 | `obtener-catalogos` sin revisar `leer` | **MUERTO** | `TestCatalogos_SinPermisoLeer_403` |
| S4 | Segundo `r.Use(idem)` en el grupo de garantías de `server.go` | **MUERTO** | `TestGarantiasRouter_PostRepetidoSinReplay` |
| S5 | `r.With(idem)` delante de `garhttp.MountRouter` en `server.go` | **MUERTO** | `TestGarantiasRouter_PostRepetidoSinReplay` |
| S6 | `AND` del `EXISTS` del filtro etapa+ubicación cambiado a `OR` (`bandeja_repo.go`) | **MUERTO** | `TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo` |
| S7 | Filtro etapa+ubicación cambiado para no devolver nada | **MUERTO** | `TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo` |
| S8 | `ImagenRepo.Obtener` deja la transacción abierta | **MUERTO** | `TestLecturasPublicas_NoDejanTransaccionesAbiertas` |
| S9 | `Consultas.ObtenerImagen` sin `autorizarLectura` | **MUERTO** | `TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage` |
| S10 | El detalle no adjunta las imágenes de los eventos | **MUERTO** | `TestE2EImagenes_SubirDescargarYReintentar` |

### S1 — No registrar `obtener-catalogos` en `routes.go` (y su fila del barrido)

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garhttp/routes.go b/internal/garantias/infra/garhttp/routes.go
index c0c9214..2f008ca 100644
--- a/internal/garantias/infra/garhttp/routes.go
+++ b/internal/garantias/infra/garhttp/routes.go
@@ -140,21 +140,6 @@ func registerOperations(api huma.API, handlers *Handlers) {
 		},
 	}, handlers.ListarGarantias)
 
-	huma.Register(api, huma.Operation{
-		OperationID:   "obtener-catalogos",
-		Method:        http.MethodGet,
-		Path:          "/garantias/catalogos",
-		Summary:       "Obtener catálogos de garantías",
-		Description:   "Devuelve etapas, ubicaciones, estados, tipos de evento y transiciones.",
-		Tags:          []string{"garantias"},
-		Security:      security,
-		DefaultStatus: http.StatusOK,
-		Errors: []int{
-			http.StatusUnauthorized,
-			http.StatusForbidden,
-		},
-	}, handlers.ObtenerCatalogos)
-
 	huma.Register(api, huma.Operation{
 		OperationID:   "obtener-garantia",
 		Method:        http.MethodGet,
diff --git a/internal/garantias/infra/garhttp/security_test.go b/internal/garantias/infra/garhttp/security_test.go
index a2e42a1..fb69fec 100644
--- a/internal/garantias/infra/garhttp/security_test.go
+++ b/internal/garantias/infra/garhttp/security_test.go
@@ -99,14 +99,6 @@ func tablaSeguridad(t *testing.T) []seguridadOperacion {
 			},
 			permiso: domain.PermisoLeer,
 		},
-		{
-			ejemplo: ejemploOperacion{
-				OperationID: "obtener-catalogos",
-				Method:      http.MethodGet,
-				Path:        "/garantias/catalogos",
-			},
-			permiso: domain.PermisoLeer,
-		},
 		{
 			ejemplo: ejemploOperacion{
 				OperationID: "obtener-garantia",
```

Salida roja (`go test -count=1 -run "^TestSeguridad_TablaCoincideConOpenAPI$" ./internal/garantias/infra/garhttp`):

```text
--- FAIL: TestSeguridad_TablaCoincideConOpenAPI (0.01s)
    security_test.go:369: 
        	Error Trace:	<repo>/internal/garantias/infra/garhttp/security_test.go:369
        	Error:      	"map[abrir-garantia:{POST /garantias} adjuntar-imagen:{POST /garantias/{id}/eventos/{eid}/imagenes} agregar-articulo:{POST /garantias/{id}/articulos} autorizar-cambio-fisico:{POST /garantias/{id}/articulos/{aid}/cambio-fisico} avanzar-articulo:{POST /garantias/{id}/articulos/{aid}/avanzar} cancelar-garantia:{POST /garantias/{id}/cancelar} cerrar-garantia:{POST /garantias/{id}/cerrar} entregar-garantia:{POST /garantias/{id}/entregar} iniciar-proceso:{POST /garantias/{id}/iniciar-proceso} listar-garantias:{GET /garantias} marcar-listo-entrega:{POST /garantias/{id}/listo-entrega} marcar-no-devuelto:{POST /garantias/{id}/articulos/{aid}/no-devuelto} mover-articulo:{POST /garantias/{id}/articulos/{aid}/mover} obtener-garantia:{GET /garantias/{id}} obtener-imagen:{GET /garantias/{id}/eventos/{eid}/imagenes/{iid}} registrar-desenlace:{POST /garantias/{id}/articulos/{aid}/desenlace} registrar-diagnostico:{POST /garantias/{id}/articulos/{aid}/diagnostico} registrar-dictamen:{POST /garantias/{id}/articulos/{aid}/dictamen}]" should have 19 item(s), but has 18
        	Test:       	TestSeguridad_TablaCoincideConOpenAPI
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.008s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.009s
```

### S2 — El catálogo omite la última etapa de `domain.Etapas()`

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garhttp/handlers_catalogos.go b/internal/garantias/infra/garhttp/handlers_catalogos.go
index 2e138fd..a960895 100644
--- a/internal/garantias/infra/garhttp/handlers_catalogos.go
+++ b/internal/garantias/infra/garhttp/handlers_catalogos.go
@@ -17,7 +17,8 @@ func (h *Handlers) ObtenerCatalogos(
 
 	out := &ObtenerCatalogosResponse{}
 
-	for _, etapa := range domain.Etapas() {
+	etapas := domain.Etapas()
+	for _, etapa := range etapas[:len(etapas)-1] {
 		out.Body.Etapas = append(out.Body.Etapas, etapa.String())
 	}
```

Salida roja (`go test -count=1 -run "^TestCatalogos_RespuestaCompleta$" ./internal/garantias/infra/garhttp`):

```text
--- FAIL: TestCatalogos_RespuestaCompleta (0.00s)
    catalogos_test.go:59: 
        	Error Trace:	<repo>/internal/garantias/infra/garhttp/catalogos_test.go:59
        	Error:      	Not equal: 
        	            	expected: []string{"registrado", "pendiente_recoleccion", "recolectado", "en_revision", "orden_generada", "enviado_proveedor", "dictamen_recibido", "reparado_proveedor", "espera_respuesta_cliente", "en_taller", "reparado_taller", "cambio_autorizado", "listo_entrega", "entregado", "reingresado_inventario", "standby", "segunda_mano", "desarmado", "merma"}
        	            	actual  : []string{"registrado", "pendiente_recoleccion", "recolectado", "en_revision", "orden_generada", "enviado_proveedor", "dictamen_recibido", "reparado_proveedor", "espera_respuesta_cliente", "en_taller", "reparado_taller", "cambio_autorizado", "listo_entrega", "entregado", "reingresado_inventario", "standby", "segunda_mano", "desarmado"}
        	            	
        	            	Diff:
        	            	--- Expected
        	            	+++ Actual
        	            	@@ -1,2 +1,2 @@
        	            	-([]string) (len=19) {
        	            	+([]string) (len=18) {
        	            	  (string) (len=10) "registrado",
        	            	@@ -18,4 +18,3 @@
        	            	  (string) (len=12) "segunda_mano",
        	            	- (string) (len=9) "desarmado",
        	            	- (string) (len=5) "merma"
        	            	+ (string) (len=9) "desarmado"
        	            	 }
        	Test:       	TestCatalogos_RespuestaCompleta
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.005s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.005s
```

### S3 — `obtener-catalogos` sin revisar `leer`

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garhttp/handlers_catalogos.go b/internal/garantias/infra/garhttp/handlers_catalogos.go
index 2e138fd..bb6039c 100644
--- a/internal/garantias/infra/garhttp/handlers_catalogos.go
+++ b/internal/garantias/infra/garhttp/handlers_catalogos.go
@@ -11,10 +11,6 @@ func (h *Handlers) ObtenerCatalogos(
 	ctx context.Context,
 	_ *ObtenerCatalogosRequest,
 ) (*ObtenerCatalogosResponse, error) {
-	if err := h.consultas.AutorizarCatalogos(ctx); err != nil {
-		return nil, mapAppError(ctx, err)
-	}
-
 	out := &ObtenerCatalogosResponse{}
```

Salida roja (`go test -count=1 -run "^TestCatalogos_SinPermisoLeer_403$" ./internal/garantias/infra/garhttp`):

```text
--- FAIL: TestCatalogos_SinPermisoLeer_403 (0.00s)
    catalogos_test.go:128: 
        	Error Trace:	<repo>/internal/garantias/infra/garhttp/catalogos_test.go:128
        	Error:      	Not equal: 
        	            	expected: 403
        	            	actual  : 200
        	Test:       	TestCatalogos_SinPermisoLeer_403
        	Messages:   	{"$schema":"https://example.com/v2/schemas/ObtenerCatalogosResponseBody.json","etapas":[...]}
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.005s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.004s
```

### S4 — Segundo `r.Use(idem)` en el grupo de garantías de `server.go`

Parche `diff`:

```diff
diff --git a/cmd/api/server.go b/cmd/api/server.go
index 5fd47fc..6933684 100644
--- a/cmd/api/server.go
+++ b/cmd/api/server.go
@@ -457,6 +457,7 @@ func mountV2Routes(r chi.Router, d v2RouterDeps) huma.API {
 		// propia idempotencia de dominio mediante ClaveIdempotencia.
 		r.Group(func(r chi.Router) {
 			r.Use(skipAuthForPublicDocs(authn.Handler))
+			r.Use(idem)
 			garantiasAPI = garhttp.MountRouter(r, d.garantiasHTTP)
 		})
```

Salida roja (`go test -count=1 -run "^TestGarantiasRouter_PostRepetidoSinReplay$" ./cmd/api`):

```text
--- FAIL: TestGarantiasRouter_PostRepetidoSinReplay (0.01s)
    garantias_wiring_test.go:442: 
        	Error Trace:	<repo>/cmd/api/garantias_wiring_test.go:442
        	Error:      	Should be empty, but was true
        	Test:       	TestGarantiasRouter_PostRepetidoSinReplay
FAIL
FAIL	github.com/abdimuy/msp-api/cmd/api	0.022s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/cmd/api	0.022s
```

### S5 — `r.With(idem)` delante de `garhttp.MountRouter`

Parche `diff`:

```diff
diff --git a/cmd/api/server.go b/cmd/api/server.go
index 5fd47fc..0dffa4d 100644
--- a/cmd/api/server.go
+++ b/cmd/api/server.go
@@ -457,7 +457,7 @@ func mountV2Routes(r chi.Router, d v2RouterDeps) huma.API {
 		// propia idempotencia de dominio mediante ClaveIdempotencia.
 		r.Group(func(r chi.Router) {
 			r.Use(skipAuthForPublicDocs(authn.Handler))
-			garantiasAPI = garhttp.MountRouter(r, d.garantiasHTTP)
+			garantiasAPI = garhttp.MountRouter(r.With(idem), d.garantiasHTTP)
 		})
```

Salida roja (`go test -count=1 -run "^TestGarantiasRouter_PostRepetidoSinReplay$" ./cmd/api`):

```text
--- FAIL: TestGarantiasRouter_PostRepetidoSinReplay (0.02s)
    garantias_wiring_test.go:442: 
        	Error Trace:	<repo>/cmd/api/garantias_wiring_test.go:442
        	Error:      	Should be empty, but was true
        	Test:       	TestGarantiasRouter_PostRepetidoSinReplay
FAIL
FAIL	github.com/abdimuy/msp-api/cmd/api	0.033s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/cmd/api	0.021s
```

### S6 — `AND` del `EXISTS` del filtro etapa+ubicación cambiado a `OR`

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/bandeja_repo.go b/internal/garantias/infra/garfb/bandeja_repo.go
index 1f8ebd0..44ed4dc 100644
--- a/internal/garantias/infra/garfb/bandeja_repo.go
+++ b/internal/garantias/infra/garfb/bandeja_repo.go
@@ -102,7 +102,7 @@ func buildBandejaWhere(f outbound.ListarGarantiasFiltros) (string, []any) {
 	SELECT 1
 	FROM MSP_GA_ARTICULO a
 	WHERE `+strings.Join(articleClauses, `
-	  AND `)+`
+	  OR `)+`
 )`,
 		)
 	}
```

Salida roja (`go test -count=1 -run "^TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 08:52:57 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo (0.12s)
    bandeja_repo_test.go:1427: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/bandeja_repo_test.go:1427
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garfb/bandeja_repo_test.go:1250
        	Error:      	Should be false
        	Test:       	TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo
        	Messages:   	el folio con artículos cruzados no debe aparecer
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.123s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.105s
```

### S7 — El filtro etapa+ubicación cambiado para no devolver nada

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/bandeja_repo.go b/internal/garantias/infra/garfb/bandeja_repo.go
index 1f8ebd0..6f819d0 100644
--- a/internal/garantias/infra/garfb/bandeja_repo.go
+++ b/internal/garantias/infra/garfb/bandeja_repo.go
@@ -84,7 +84,7 @@ func buildBandejaWhere(f outbound.ListarGarantiasFiltros) (string, []any) {
 	}
 
 	if f.Etapa != nil || f.Ubicacion != nil {
-		articleClauses := []string{"a.GARANTIA_ID = g.ID"}
+		articleClauses := []string{"a.GARANTIA_ID = g.ID", "1 = 0"}
 
 		if f.Etapa != nil {
 			articleClauses = append(articleClauses, "a.ETAPA = ?")
```

Salida roja (`go test -count=1 -run "^TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 08:52:59 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo (0.11s)
    bandeja_repo_test.go:1429: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/bandeja_repo_test.go:1429
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garfb/bandeja_repo_test.go:1250
        	Error:      	Should be true
        	Test:       	TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo
        	Messages:   	el folio cuyo artículo cumple ambos filtros debe aparecer
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.113s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.103s
```

### S8 — `ImagenRepo.Obtener` deja la transacción abierta

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/imagen_repo.go b/internal/garantias/infra/garfb/imagen_repo.go
index 8d8d401..a1df83b 100644
--- a/internal/garantias/infra/garfb/imagen_repo.go
+++ b/internal/garantias/infra/garfb/imagen_repo.go
@@ -134,25 +134,22 @@ func (r *ImagenRepo) Obtener(
 ) (*domain.Imagen, error) {
 	var imagen *domain.Imagen
 
-	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
-		q := firebird.GetQuerier(ctx, r.pool.DB)
-
-		fila, err := scanImagen(q.QueryRowContext(
-			ctx,
-			obtenerImagenPorIDSQL,
-			id.String(),
-		))
-		if err != nil {
-			if errors.Is(err, sql.ErrNoRows) {
-				return domain.ErrImagenNoEncontrada
-			}
-
-			return err
+	tx, err := r.pool.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
+	if err != nil {
+		return nil, firebird.MapError(err)
+	}
+	fila, err := scanImagen(tx.QueryRowContext(
+		ctx,
+		obtenerImagenPorIDSQL,
+		id.String(),
+	))
+	if err != nil {
+		if errors.Is(err, sql.ErrNoRows) {
+			return nil, domain.ErrImagenNoEncontrada
 		}
-
-		imagen, err = hydrateImagen(fila)
-		return err
-	})
+		return nil, err
+	}
+	imagen, err = hydrateImagen(fila)
 	if err != nil {
 		return nil, err
 	}
```

Salida roja (`go test -count=1 -run "^TestLecturasPublicas_NoDejanTransaccionesAbiertas$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 08:53:00 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestLecturasPublicas_NoDejanTransaccionesAbiertas (0.58s)
    read_tx_test.go:137: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/read_tx_test.go:137
        	Error:      	Not equal: 
        	            	expected: 2
        	            	actual  : 8
        	Test:       	TestLecturasPublicas_NoDejanTransaccionesAbiertas
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.579s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.769s
```

### S9 — `Consultas.ObtenerImagen` sin `autorizarLectura`

Parche `diff`:

```diff
diff --git a/internal/garantias/app/consultas.go b/internal/garantias/app/consultas.go
index 652fe28..ad44331 100644
--- a/internal/garantias/app/consultas.go
+++ b/internal/garantias/app/consultas.go
@@ -157,9 +157,6 @@ func (c *Consultas) ObtenerImagen(
 	eventoID uuid.UUID,
 	imagenID uuid.UUID,
 ) (ImagenDescarga, error) {
-	if err := c.autorizarLectura(ctx); err != nil {
-		return ImagenDescarga{}, err
-	}
 
 	_, eventos, err := c.garantias.ObtenerDetalle(ctx, garantiaID)
 	if err != nil {
```

Salida roja (`go test -count=1 -run "^TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage$" ./internal/garantias/app`):

```text
--- FAIL: TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage (0.00s)
    --- FAIL: TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage/sin_usuario (0.00s)
        consultas_imagen_test.go:480: 
            	Error Trace:	<repo>/internal/garantias/app/consultas_imagen_test.go:480
            	Error:      	Target error should be in err chain:
            	            	expected: "warranty_user_unauthenticated: usuario no autenticado"
            	            	in chain: "warranty_image_not_found: imagen no encontrada"
            	Test:       	TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage/sin_usuario
    --- FAIL: TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage/sin_permiso_leer (0.00s)
        consultas_imagen_test.go:480: 
            	Error Trace:	<repo>/internal/garantias/app/consultas_imagen_test.go:480
            	Error:      	Target error should be in err chain:
            	            	expected: "warranty_permission_denied: sin permiso para esta acción"
            	            	in chain: "warranty_image_not_found: imagen no encontrada"
            	Test:       	TestConsultas_ObtenerImagen_PermisosNoAccedenAlStorage/sin_permiso_leer
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
```

### S10 — El detalle no adjunta las imágenes de los eventos

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garhttp/handlers_consultas.go b/internal/garantias/infra/garhttp/handlers_consultas.go
index 76dbc93..9b7acee 100644
--- a/internal/garantias/infra/garhttp/handlers_consultas.go
+++ b/internal/garantias/infra/garhttp/handlers_consultas.go
@@ -81,7 +81,7 @@ func (h *Handlers) ObtenerGarantia(
 	for _, evento := range detalle.Eventos {
 		eventos = append(
 			eventos,
-			eventoDTO(evento, detalle.ImagenesPorEvento[evento.ID()]),
+			eventoDTO(evento, nil),
 		)
 	}
```

Salida roja (`go test -count=1 -run "^TestE2EImagenes_SubirDescargarYReintentar$" ./internal/garantias/infra/garhttp`):

```text
2026/12/02 08:53:03 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestE2EImagenes_SubirDescargarYReintentar (0.12s)
    e2e_imagenes_test.go:180: 
        	Error Trace:	<repo>/internal/garantias/infra/garhttp/e2e_imagenes_test.go:180
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garhttp/e2e_imagenes_test.go:28
        	Error:      	"[]" should have 1 item(s), but has 0
        	Test:       	TestE2EImagenes_SubirDescargarYReintentar
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.123s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.136s
```

---

## 5. Desviaciones y aclaraciones respecto al brief

1. **Estados, tipos de evento y orígenes del catálogo escritos a mano en `handlers_catalogos.go`:**
   - **Dónde:** `internal/garantias/infra/garhttp/handlers_catalogos.go:31-69` (**LEÍDO**).
   - **Por qué:** el brief de la Tarea 12 prohíbe tocar `internal/garantias/domain/**` (`docs/superpowers/plans/garantias-task-12-brief.md:337`), y en `domain` únicamente están exportadas `Etapas()`, `Ubicaciones()` y `SiguientesPorAvanzar`, sin funciones equivalentes para `EstadoFolio`, `TipoEvento` ni `OrigenFolio`. Los tres slices en `handlers_catalogos.go` enumeran manualmente los valores con las constantes de `domain`, y `catalogos_test.go` verifica sus conteos (`6` estados, `17` tipos de evento, `2` orígenes) y su validez con `domain.Parse*`.
2. **Extracción de `mountV2Routes` en `cmd/api/server.go` (autorizada por P3):**
   - **Por qué:** para que `cmd/api/garantias_wiring_test.go` monte exactamente el mismo grupo `/v2` de producción sin duplicar la configuración del router. `TestGarantiasRouter_OpenAPI19Operaciones` inspecciona las 19 operaciones sobre el `huma.API` retornado por `mountV2Routes` para garantías (porque en el router `/v2` completo `desempenohttp.MountRouter` registra después su propio `/v2/openapi.json` en `chi`) y además ejecuta una petición HTTP real a `GET /v2/garantias/catalogos`.
3. **Retiro de la migración `000072` y del cambio en `queries.go`:**
   - Atendiendo la revisión del PR #36, se eliminaron `migrations-firebird/000072_orden_msp_ga_evento.{up,down}.sql` y se restauró `internal/garantias/infra/garfb/queries.go` a `origin/main` (`6e0e44f`), dejando la solución de orden determinista desde Go al revisor.
4. **`internal/garantias/app/service.go` sin cambios nuevos:**
   - Respetando la revisión del PR #36, no se tocó `app/service.go` para no ampliar el conflicto con el PR #37.
5. **`GREMLINS_TMPDIR` en Linux:**
   - El `Makefile` mantiene `$(GREMLINS_TMPDIR)` (`TMPDIR=/Volumes/M2-1TB/.go-cache/tmp`) en ambos targets de mutación de garantías, consistente con los demás módulos; en este entorno Linux se corrió `make test-mutation-garantias-app GREMLINS_TMPDIR="TMPDIR=/tmp"`.

---

## 6. No entregado en este PR

- **Parte 2 (`sistema-cobro-web`):** módulo `garantiasOficina`, pruebas de capa API/componentes, pisos de cobertura desktop, mutantes **F1–F11** y pruebas manuales con capturas. Según las indicaciones de revisión del PR #36, se atiende jueves y viernes en `sistema-cobro-web` ([#1](https://github.com/abdimuy/sistema-cobro-web/pull/1)).

---

## 7. Resumen de niveles de evidencia

- **MEDIDO:** verificación estática, pruebas con y sin `FB_DATABASE`, `make coverage-garantias` (8/8 paquetes sobre su piso), `make test-mutation-garantias-app` (93.28% eficacia, 92% evaluados), ejemplo real de `GET /v2/garantias/catalogos` y todos los mutantes S1–S10 ejecutados sobre `80d630c` el 2026-12-02.
- **LEÍDO:** enum manual de `estados`, `tipos_evento` y `origenes` en `handlers_catalogos.go:31-69`, restricciones de alcance en `garantias-task-12-brief.md:337` y relación entre commits en `git log`.
- **INFERIDO:** ninguna afirmación crítica sin respaldo medido o leído.
