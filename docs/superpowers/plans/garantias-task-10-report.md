# Garantías — Tarea 10 — Reporte

> Reporte veraz sobre el estado real entregado en `main` al fusionar el PR #33 (`6e0e44f8595e53fcff71410291e37c447b8f828f`), redactado como parte de P6 de la Tarea 12.
>
> **Nota de higiene:** en las salidas literales capturadas en este reporte se omitió la línea de advertencia de caché de módulos en sandbox de solo lectura y se sustituyó el prefijo absoluto del workspace local en trazas de `testify`/`runtime` por `<repo>/` y `<go-toolchain>/` para no incluir rutas personales, contraseñas ni tokens.

## 1. Identificación de la entrega evaluada

- **SHA evaluado en `main` (merge PR #33):** `6e0e44f8595e53fcff71410291e37c447b8f828f` (`6e0e44f`, **MEDIDO** el 2026-12-02 mediante `git rev-parse HEAD` en worktree limpio).
- **Fecha del merge en `main`:** `2026-11-06 14:17:36 -0600` (`Merge pull request #33 from abdimuy/feat/garantias-integracion`, **LEÍDO** en `git log -n 1 --format="%H %ai %s" 6e0e44f`).
- **Base de integración de Tarea 9 + 10:** `7833cf6` (integrado por Kevin sobre la última entrega de Tarea 10 `1de2832`).
- **Entorno de medición:** Linux, contenedor Firebird `mueblera-firebird` (`jacobalberty/firebird:v4.0`, `localhost:3050`, base `/firebird/data/MSPTEST.FDB`), más contenedor desechable `msp-garantias-000071-desechable` (`jacobalberty/firebird:v4.0`) para el ciclo de migración.

---

## 2. Verificación literal sobre `6e0e44f`

### 2.1 Verificación estática y pruebas sin `FB_DATABASE` (2026-12-02, worktree limpio en `6e0e44f`, **MEDIDO**)

```sh
gofmt -l internal/garantias cmd/api
go vet ./internal/garantias/... ./cmd/api/...
go build ./...
golangci-lint run --allow-parallel-runners --timeout 20m ./internal/garantias/... ./cmd/api/...
make check-sealed MODULE=garantias
grep -rn 'Ã' internal/garantias
git grep -n "VALUES (71, '000071_add_firma_y_auditoria_a_msp_ga'" migrations-firebird/
git grep -n "ID = 71" migrations-firebird/000071_*
FB_DATABASE="" go test -race -count=1 -p 1 ./internal/garantias/... ./cmd/api/...
```

Salida literal:

```text
=== SHA ===
6e0e44f8595e53fcff71410291e37c447b8f828f
=== gofmt ===
=== go vet ===
=== go build ===
=== golangci-lint ===
0 issues.
=== check-sealed ===
✔ garantias is sealed
=== mojibake ===
(sin coincidencias)
=== git grep 000071 ===
migrations-firebird/000071_add_firma_y_auditoria_a_msp_ga.up.sql:31:VALUES (71, '000071_add_firma_y_auditoria_a_msp_ga', CURRENT_TIMESTAMP);
migrations-firebird/000071_add_firma_y_auditoria_a_msp_ga.down.sql:22:DELETE FROM MSP_MIGRATIONS WHERE ID = 71;
=== unit tests FB_DATABASE='' ===
ok  	github.com/abdimuy/msp-api/internal/garantias	1.019s
ok  	github.com/abdimuy/msp-api/internal/garantias/app	1.077s
ok  	github.com/abdimuy/msp-api/internal/garantias/domain	1.059s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	1.018s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	1.980s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/identidad	1.012s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/storage	1.028s
ok  	github.com/abdimuy/msp-api/internal/garantias/ports/outbound	1.009s
ok  	github.com/abdimuy/msp-api/cmd/api	1.072s
```

### 2.2 Verificación contra Firebird y cobertura sobre `6e0e44f` (2026-12-02, **MEDIDO**)

```sh
set -a && source .env && set +a
go clean -testcache && go test -race -count=1 -p 1 -coverprofile=cov.out ./internal/garantias/... ./cmd/api/...
```

Salida literal por paquete (**MEDIDO**):

```text
ok  	github.com/abdimuy/msp-api/internal/garantias	1.023s	coverage: 94.4% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/app	1.077s	coverage: 96.7% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/domain	1.073s	coverage: 99.3% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	7.048s	coverage: 91.7% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	2.840s	coverage: 91.2% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/identidad	1.012s	coverage: 100.0% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/storage	1.027s	coverage: 85.5% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/ports/outbound	1.012s	coverage: 100.0% of statements
ok  	github.com/abdimuy/msp-api/cmd/api	1.173s	coverage: 13.4% of statements
```

Extracto de `go tool cover -func=cov.out | grep -E "garantias/(app|infra)"` sobre funciones nuevas de Tarea 10 (**MEDIDO**):

```text
github.com/abdimuy/msp-api/internal/garantias/app/adjuntar_imagen.go:24:		AdjuntarImagen						83.3%
github.com/abdimuy/msp-api/internal/garantias/app/adjuntar_imagen.go:76:		registrarImagenAdjunta					91.3%
github.com/abdimuy/msp-api/internal/garantias/app/adjuntar_imagen.go:153:		validarEventoAdjunto					85.7%
github.com/abdimuy/msp-api/internal/garantias/app/adjuntar_imagen.go:172:		resolverImagenDuplicada					66.7%
github.com/abdimuy/msp-api/internal/garantias/app/adjuntar_imagen.go:190:		imagenCoincideReintento					100.0%
github.com/abdimuy/msp-api/internal/garantias/app/blob.go:18:				guardarBlob						100.0%
github.com/abdimuy/msp-api/internal/garantias/app/blob.go:62:				descartarBlobSiNoQuedo					100.0%
github.com/abdimuy/msp-api/internal/garantias/app/consultas.go:109:			Detalle							94.4%
github.com/abdimuy/msp-api/internal/garantias/app/consultas.go:154:			ObtenerImagen						96.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garfb/imagen_repo.go:36:		Registrar						100.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garfb/imagen_repo.go:131:		Obtener							92.3%
github.com/abdimuy/msp-api/internal/garantias/infra/garfb/imagen_repo.go:191:		ListarPorEventos					90.6%
github.com/abdimuy/msp-api/internal/garantias/infra/garhttp/handlers_imagenes.go:27:	AdjuntarImagen						80.0%
github.com/abdimuy/msp-api/internal/garantias/infra/garhttp/handlers_imagenes.go:89:	ObtenerImagen						80.0%
github.com/abdimuy/msp-api/internal/garantias/infra/storage/filesystem.go:56:		NewFilesystemProvider					76.9%
github.com/abdimuy/msp-api/internal/garantias/infra/storage/filesystem.go:106:		Store							72.7%
github.com/abdimuy/msp-api/internal/garantias/infra/storage/filesystem.go:134:		Get							90.9%
github.com/abdimuy/msp-api/internal/garantias/infra/storage/filesystem.go:182:		Delete							87.5%
```

Ejecución de `make coverage-garantias` y `make test-mutation-garantias-app` sobre `6e0e44f` (**MEDIDO**, ambos fallaron sobre este SHA):

1. `make coverage-garantias` falló en `internal/garantias/infra/garhttp` por un fallo intermitente en `TestE2EHTTP_PisoEntregaCierraYReintenta` al comparar el orden del historial en `6e0e44f` (la causa es el desempate por `RDB$DB_KEY` cuando varios eventos comparten `DEVICE_CREATED_AT` y `CREATED_AT` en la misma transacción; en la corrida previa con `-race -count=1 -p 1`, `garhttp` había pasado con 91.2%):

```text
./scripts/go-cover-gate.sh ./internal/garantias/... scripts/cover-floors-garantias.txt
── cobertura: ./internal/garantias/...
ok  	github.com/abdimuy/msp-api/internal/garantias	0.014s	coverage: 94.4% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.045s	coverage: 96.7% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/domain	0.040s	coverage: 99.3% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	6.283s	coverage: 91.7% of statements
2026/12/02 09:02:13 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestE2EHTTP_PisoEntregaCierraYReintenta (0.17s)
    e2e_comandos_test.go:466: 
        	Error Trace:	<repo>/internal/garantias/infra/garhttp/e2e_comandos_test.go:466
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garhttp/e2e_comandos_test.go:385
        	Error:      	Not equal: 
        	            	expected: "folio_cerrado"
        	            	actual  : "folio_listo_entrega"
        	            	
        	            	Diff:
        	            	--- Expected
        	            	+++ Actual
        	            	@@ -1,2 +1,2 @@
        	            	-(domain.TipoEvento) (len=13) "folio_cerrado"
        	            	+(domain.TipoEvento) (len=19) "folio_listo_entrega"
        	            	 
        	Test:       	TestE2EHTTP_PisoEntregaCierraYReintenta
FAIL
coverage: 91.2% of statements
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.918s
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/identidad	0.003s	coverage: 100.0% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/storage	0.031s	coverage: 85.5% of statements
ok  	github.com/abdimuy/msp-api/internal/garantias/ports/outbound	0.003s	coverage: 100.0% of statements
FAIL
make: *** [Makefile:426: coverage-garantias] Error 1
```

2. `make test-mutation-garantias-app GREMLINS_TMPDIR="TMPDIR=/tmp"` sobre `6e0e44f` (**MEDIDO**) quedó por debajo del piso de mutantes evaluados (`86% < 90%`, porque faltaban pruebas de `service.go` y `cerrar.go` que llegaron después en Tarea 12):

```text
Killed: 103, Lived: 9, Not covered: 17
Timed out: 0, Not viable: 0, Skipped: 0
Test efficacy: 91.96%
Mutator coverage: 86.82%
   mutantes: 129 · evaluados: 112 (86%) · expirados: 0 · eficacia: 91.96%
✘ ./internal/garantias/app: solo se evaluó el 86% de los mutantes (112 de 129),
  bajo el piso de 90%. Los 0 expirados NO cuentan en la eficacia,
  así que el porcentaje de arriba se calcula sobre una muestra chica y variable.
  Subí GREMLINS_TIMEOUT_COEFFICIENT (hoy 60) o achicá el paquete.
make: *** [Makefile:519: test-mutation-garantias-app] Error 1
```

---

## 3. Migración `000071`: ciclo `up → down → up` en base desechable

**Origen de la base desechable (declarado):** el archivo `msp-test-db.fbk.gz` no se encontraba en el equipo en la fecha de esta medición (`2026-12-02`). Para no tocar jamás la base de desarrollo compartida, se levantó el contenedor desechable `msp-garantias-000071-desechable` (`jacobalberty/firebird:v4.0`) con una base vacía (`PRUEBA_T10.FDB`), se aplicaron con `isql -bail` las migraciones prerrequisito `000001_create_auth_tables.up.sql`, `000050_create_msp_ga_garantias.up.sql`, `000057_add_reemplaza_a_msp_ga_articulo.up.sql` y `000070_add_ubicacion_a_msp_ga_evento.up.sql`, y sobre esa base se corrió el ciclo `up → down → up` de `000071_add_firma_y_auditoria_a_msp_ga` (destruyendo el contenedor al terminar).

Salida literal (**MEDIDO**, 2026-12-02):

```text
=== Levantando contenedor desechable msp-garantias-000071-desechable (jacobalberty/firebird:v4.0) ===
=== Aplicando prerequisitos 000001, 000050, 000057, 000070 ===
▶ 000001_create_auth_tables.up.sql
▶ 000050_create_msp_ga_garantias.up.sql
▶ 000057_add_reemplaza_a_msp_ga_articulo.up.sql
▶ 000070_add_ubicacion_a_msp_ga_evento.up.sql
=== CICLO UP (1) ===
--- ESTADO (despues del primer UP) ---

          ID NAME                                                                                                                                                                                                     
============ ======================================================================================================================================================================================================== 
           1 000001_create_auth_tables                                                                                                                                                                                
          50 000050_create_msp_ga_garantias                                                                                                                                                                           
          57 000057_add_reemplaza_a_msp_ga_articulo                                                                                                                                                                   
          70 000070_add_ubicacion_a_msp_ga_evento                                                                                                                                                                     
          71 000071_add_firma_y_auditoria_a_msp_ga                                                                                                                                                                    


TABLA                                                           COLUMNA                                                         
=============================================================== =============================================================== 
MSP_GA_EVENTO                                                   AUDITORIA_GPS                                                   
MSP_GA_EVENTO                                                   DISTANCIA_ENTREGA_M                                             
MSP_GA_EVENTO                                                   HUELLA                                                          
MSP_GA_EVENTO                                                   TIPO                                                            
MSP_GA_IMAGEN                                                   HUELLA                                                          
MSP_GA_IMAGEN                                                   TIPO                                                            

=== CICLO DOWN ===
--- ESTADO (despues del DOWN) ---

          ID NAME                                                                                                                                                                                                     
============ ======================================================================================================================================================================================================== 
           1 000001_create_auth_tables                                                                                                                                                                                
          50 000050_create_msp_ga_garantias                                                                                                                                                                           
          57 000057_add_reemplaza_a_msp_ga_articulo                                                                                                                                                                   
          70 000070_add_ubicacion_a_msp_ga_evento                                                                                                                                                                     


TABLA                                                           COLUMNA                                                         
=============================================================== =============================================================== 
MSP_GA_EVENTO                                                   TIPO                                                            

=== CICLO UP (2) ===
--- ESTADO (despues del segundo UP) ---

          ID NAME                                                                                                                                                                                                     
============ ======================================================================================================================================================================================================== 
           1 000001_create_auth_tables                                                                                                                                                                                
          50 000050_create_msp_ga_garantias                                                                                                                                                                           
          57 000057_add_reemplaza_a_msp_ga_articulo                                                                                                                                                                   
          70 000070_add_ubicacion_a_msp_ga_evento                                                                                                                                                                     
          71 000071_add_firma_y_auditoria_a_msp_ga                                                                                                                                                                    


TABLA                                                           COLUMNA                                                         
=============================================================== =============================================================== 
MSP_GA_EVENTO                                                   AUDITORIA_GPS                                                   
MSP_GA_EVENTO                                                   DISTANCIA_ENTREGA_M                                             
MSP_GA_EVENTO                                                   HUELLA                                                          
MSP_GA_EVENTO                                                   TIPO                                                            
MSP_GA_IMAGEN                                                   HUELLA                                                          
MSP_GA_IMAGEN                                                   TIPO                                                            
```

Comprobación de credenciales y comando usado en el contenedor desechable (sin contraseñas literales):

```sh
docker exec -i "$CONTAINER" /usr/local/firebird/bin/isql -bail -u "$FB_USER" -p "$FB_PASSWORD" -ch UTF8 "$DB" < migrations-firebird/000071_add_firma_y_auditoria_a_msp_ga.up.sql
```

---

## 4. Consultas del detalle, contadas

Medido sobre `6e0e44f` contra Firebird (`TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes` en `internal/garantias/infra/garfb/detalle_query_count_test.go`, **MEDIDO** el 2026-12-02):

```sh
set -a && source .env && set +a
go test -v -count=1 -run "^TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes$" ./internal/garantias/infra/garfb
```

```text
=== RUN   TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes
2026/12/02 09:02:19 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- PASS: TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes (0.11s)
PASS
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.110s
```

Desglose (**LEÍDO** en `internal/garantias/infra/garfb/detalle_query_count_test.go:190-203` y **MEDIDO** por el contador `countingQuerier` al pasar la prueba):

1. Consulta 1 (`garantia_repo.go`): lectura de la fila de `MSP_GA_GARANTIA`.
2. Consulta 2 (`garantia_repo.go`): lectura de artículos en `MSP_GA_ARTICULO` por `GARANTIA_ID`.
3. Consulta 3 (`garantia_repo.go`): lectura de la línea de tiempo en `MSP_GA_EVENTO` por `GARANTIA_ID`.
4. Consulta 4 (`imagen_repo.go`): lectura única de `MSP_GA_IMAGEN` mediante `ListarPorEventos` (`WHERE EVENTO_ID IN (...)`).

Total fijo: **4 consultas**, independiente del número de eventos e imágenes.

---

## 5. Ejemplos reales de petición y respuesta (rutas de Tarea 10 en `6e0e44f`)

Capturados directamente contra los handlers Huma de `6e0e44f` el 2026-12-02 (**MEDIDO** mediante `TestAdjuntarImagenHTTP_CaminoFeliz`, `TestObtenerImagen_DevuelveBytesYContentType` y `TestObtenerGarantia_DetalleIncluyeImagenesYAuditoria`):

### 5.1 `POST /v2/garantias/{id}/eventos/{eid}/imagenes` (`adjuntar-imagen`)

Petición:
- Método y ruta: `POST /v2/garantias/89732a1e-a6a9-4612-894c-9d3baf2703b5/eventos/38a4219c-d96d-4a81-88b9-382e5c9d8a15/imagenes`
- Encabezados: `Authorization: Bearer <jwt>`, `Idempotency-Key: 80aad5a9-12b0-4952-a031-5d811879a566`, `Content-Type: multipart/form-data; boundary=...`
- Partes: `descripcion="foto del daño"`, `archivo=@evidencia.png` (`image/png`)

Respuesta `200 OK`:

```json
{
  "$schema": "https://example.com/v2/schemas/ImagenDTO.json",
  "id": "80aad5a9-12b0-4952-a031-5d811879a566",
  "tipo": "evidencia",
  "descripcion": "foto del daño",
  "subida_por": "Ruben",
  "created_at": "2026-11-04T08:30:00Z",
  "url": "/garantias/89732a1e-a6a9-4612-894c-9d3baf2703b5/eventos/38a4219c-d96d-4a81-88b9-382e5c9d8a15/imagenes/80aad5a9-12b0-4952-a031-5d811879a566"
}
```

### 5.2 `GET /v2/garantias/{id}/eventos/{eid}/imagenes/{iid}` (`obtener-imagen`)

Petición:
- Método y ruta: `GET /v2/garantias/{id}/eventos/{eid}/imagenes/{iid}`
- Encabezado: `Authorization: Bearer <jwt>`

Respuesta `200 OK` (**MEDIDO** en `TestObtenerImagen_DevuelveBytesYContentType`):
- `HTTP 200 OK`
- `Content-Type: image/png`
- Cuerpo binario: 11 bytes exactos del PNG almacenado (`\x89PNG\r\n\x1a\n...`).

### 5.3 `GET /v2/garantias/{id}` (`obtener-garantia` con imágenes y auditoría GPS)

Petición:
- `GET /v2/garantias/11111111-1111-1111-1111-111111111111` con `Authorization: Bearer <jwt>`

Respuesta `200 OK` (**MEDIDO** en `TestObtenerGarantia_DetalleIncluyeImagenesYAuditoria`):

```json
{
  "$schema": "https://example.com/v2/schemas/ObtenerGarantiaResponseBody.json",
  "garantia": {
    "id": "11111111-1111-1111-1111-111111111111",
    "folio": "GA-000123",
    "origen": "cliente",
    "cliente_id": 25,
    "venta_id": 80,
    "estado_cuenta": "liquidada",
    "estado": "en_proceso",
    "description": "Garantía de sala",
    "vigencia_hasta": "2027-01-31",
    "calle": "Reforma",
    "numero_exterior": "123",
    "colonia": "Centro",
    "localidad": "Centro",
    "ciudad": "Ciudad de México",
    "codigo_postal": "06000",
    "gps_lat": 19.4326,
    "gps_lon": -99.1332,
    "abierto_por": "ruben",
    "created_at": "2026-10-13T15:00:00Z",
    "updated_at": "2026-10-13T15:30:00Z",
    "articulos": [
      {
        "id": "22222222-2222-2222-2222-222222222222",
        "garantia_id": "11111111-1111-1111-1111-111111111111",
        "rol": "original",
        "articulo_id": 150,
        "clave": "SALA-001",
        "description": "Respaldo dañado",
        "ruta": "taller",
        "etapa": "en_taller",
        "ubicacion": "taller",
        "created_at": "2026-10-13T15:00:00Z",
        "updated_at": "2026-10-13T15:30:00Z"
      }
    ]
  },
  "eventos": [
    {
      "id": "55555555-5555-5555-5555-555555555555",
      "garantia_id": "11111111-1111-1111-1111-111111111111",
      "tipo": "folio_cerrado",
      "description": "Cierre con desviación justificada",
      "usuario": "ruben",
      "created_at": "2026-10-31T18:00:00Z",
      "device_created_at": "2026-10-31T18:00:00Z",
      "clave_idempotencia": "77777777-7777-7777-7777-777777777777",
      "distancia_entrega_m": 128.75,
      "auditoria_gps": "con_desvio",
      "imagenes": [
        {
          "id": "66666666-6666-6666-6666-666666666666",
          "tipo": "evidencia",
          "descripcion": "Foto de entrega",
          "subida_por": "ruben",
          "created_at": "2026-10-31T18:00:00Z",
          "url": "/garantias/11111111-1111-1111-1111-111111111111/eventos/55555555-5555-5555-5555-555555555555/imagenes/66666666-6666-6666-6666-666666666666"
        }
      ]
    }
  ]
}
```

### 5.4 `GET /v2/garantias/catalogos` (`obtener-catalogos`)

**No existía en `6e0e44f`.** Se implementó posteriormente en la Tarea 12 (ver `docs/superpowers/plans/garantias-task-12-report.md`).

---

## 6. Barrido de seguridad en `6e0e44f` (18 operaciones)

En `6e0e44f`, `internal/garantias/infra/garhttp/security_test.go` cubría **18** operaciones (faltaba `obtener-catalogos`, que debía ser la operación 19) y pasaba porque comparaba dinámicamente la tabla contra las rutas montadas en ese OpenAPI (**LEÍDO** en `internal/garantias/infra/garhttp/security_test.go:73-147` y `325-336`, **MEDIDO** por `TestSeguridad_*` en verde).

| # | `operationId` | Método | Ruta | Permiso |
|---|---|---|---|---|
| 1 | `listar-garantias` | GET | `/garantias` | `garantias:leer` |
| 2 | `obtener-garantia` | GET | `/garantias/{id}` | `garantias:leer` |
| 3 | `obtener-imagen` | GET | `/garantias/{id}/eventos/{eid}/imagenes/{iid}` | `garantias:leer` |
| 4 | `adjuntar-imagen` | POST | `/garantias/{id}/eventos/{eid}/imagenes` | `garantias:actualizar` |
| 5 | `abrir-garantia` | POST | `/garantias` | `garantias:crear` |
| 6 | `iniciar-proceso` | POST | `/garantias/{id}/iniciar-proceso` | `garantias:actualizar` |
| 7 | `marcar-listo-entrega` | POST | `/garantias/{id}/listo-entrega` | `garantias:actualizar` |
| 8 | `entregar-garantia` | POST | `/garantias/{id}/entregar` | `garantias:cerrar` |
| 9 | `cerrar-garantia` | POST | `/garantias/{id}/cerrar` | `garantias:cerrar` |
| 10 | `cancelar-garantia` | POST | `/garantias/{id}/cancelar` | `garantias:cerrar` |
| 11 | `agregar-articulo` | POST | `/garantias/{id}/articulos` | `garantias:crear` |
| 12 | `avanzar-articulo` | POST | `/garantias/{id}/articulos/{aid}/avanzar` | `garantias:actualizar` |
| 13 | `registrar-diagnostico` | POST | `/garantias/{id}/articulos/{aid}/diagnostico` | `garantias:actualizar` |
| 14 | `registrar-dictamen` | POST | `/garantias/{id}/articulos/{aid}/dictamen` | `garantias:actualizar` |
| 15 | `mover-articulo` | POST | `/garantias/{id}/articulos/{aid}/mover` | `garantias:actualizar` |
| 16 | `autorizar-cambio-fisico` | POST | `/garantias/{id}/articulos/{aid}/cambio-fisico` | `garantias:autorizar` |
| 17 | `marcar-no-devuelto` | POST | `/garantias/{id}/articulos/{aid}/no-devuelto` | `garantias:autorizar` |
| 18 | `registrar-desenlace` | POST | `/garantias/{id}/articulos/{aid}/desenlace` | `garantias:autorizar` |

Faltante en `6e0e44f`: `obtener-catalogos` (`GET /garantias/catalogos`, `garantias:leer`).

---

## 7. Mutantes R1–R16 sobre `6e0e44f` (**MEDIDO**, 2026-12-02)

| # | Mutante | Resultado en `6e0e44f` | Prueba que lo mata (o nota si sobrevive) |
|---|---|---|---|
| R1 | `Registrar` no escribe `TIPO` | **MUERTO** | `TestImagenRepo_RegistrarYListarPorEvento_UTF8` |
| R2 | Lectura convierte `TIPO` nulo en `firma` | **MUERTO** | `TestImagenRepo_Obtener_TipoNullEsEvidencia` |
| R3 | `insertarEvento` no escribe `HUELLA` | **MUERTO** | `TestEventoRepo_RoundTripHuellaDistanciaYAuditoriaGPS` |
| R4 | `ListarPorEventos` ignora la lista y devuelve todas | **MUERTO** | `TestImagenRepo_ListarPorEventos_FiltraOrdenaYDeduplicaIDs` |
| R5 | `descartarBlobSiNoQuedo` borra aunque la fila tenga esa ruta | **MUERTO** | `TestDescartarBlobSiNoQuedo_MismaRutaConservaBlob` |
| R6 | `guardarBlob` no detecta tipo real (acepta bytes inválidos) | **MUERTO** | `TestGuardarBlob_FormatoInvalido` |
| R7 | Down `000071` no borra fila de `MSP_MIGRATIONS` | **MUERTO** | Ciclo `000071` en contenedor desechable (`PK_MSP_MIGRATIONS`) |
| R8 | `Guardar` no inserta imágenes pendientes | **MUERTO** (con salvedad en reversión) | `TestE2EHTTP_PisoEntregaCierraYReintenta` falla en `:445` (`blobsFirma == 0`); al revertir, la prueba aislada falló en `:466` por empate de `RDB$DB_KEY` en `6e0e44f` |
| R9 | `AdjuntarImagen` calcula huella sin los bytes | **MUERTO** | `TestAdjuntarImagen_ReintentoMismoContenido` |
| R10 | `AdjuntarImagen` no revisa que el evento sea de la garantía | **MUERTO** | `TestAdjuntarImagen_EventoAjeno_BorraBlob` |
| R11 | `AdjuntarImagen` pide `leer` en vez de `actualizar` | **MUERTO** | `TestAdjuntarImagen_SinPermiso_NoEscribe` |
| R12 | Descarga no revisa que el evento sea de la garantía | **MUERTO** | `TestConsultas_ObtenerImagen_EventoNoPerteneceAGarantia` |
| R13 | Detalle lee imágenes evento por evento | **MUERTO** | `TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes` |
| R14 | Quitar una fila de la tabla del barrido de seguridad | **MUERTO** | `TestSeguridad_TablaCoincideConOpenAPI` |
| R15 | Montar garantías con `r.Use(idem)` (segundo `r.Use`) | **SOBREVIVE** | Toda la suite de `cmd/api` pasa en verde en `6e0e44f`; cerrado en Tarea 12 (P3, mutantes S4/S5) |
| R16 | Falta un permiso de garantías en `permission_codes.go` | **MUERTO** | `TestGarantiasWiring_PermisosCoincidenConCatalogoAuth` |

### R1 — `Registrar` no escribe `TIPO`

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/imagen_repo.go b/internal/garantias/infra/garfb/imagen_repo.go
index 8d8d401..7a27992 100644
--- a/internal/garantias/infra/garfb/imagen_repo.go
+++ b/internal/garantias/infra/garfb/imagen_repo.go
@@ -55,7 +55,7 @@ func insertarImagen(
 		insertarImagenSQL,
 		img.ID().String(),
 		img.EventoID().String(),
-		string(img.Tipo()),
+		nil,
 		img.Ruta(),
 		nullableString(img.Description()),
 		img.SubidaPor(),
```

Salida roja (`go test -count=1 -run "^TestImagenRepo_RegistrarYListarPorEvento_UTF8$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 09:14:46 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestImagenRepo_RegistrarYListarPorEvento_UTF8 (0.09s)
    imagen_repo_test.go:83: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/imagen_repo_test.go:83
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garfb/imagen_repo_test.go:27
        	Error:      	Not equal: 
        	            	expected: "firma"
        	            	actual  : "evidencia"
        	            	
        	            	Diff:
        	            	--- Expected
        	            	+++ Actual
        	            	@@ -1,2 +1,2 @@
        	            	-(domain.TipoImagen) (len=5) "firma"
        	            	+(domain.TipoImagen) (len=9) "evidencia"
        	            	 
        	Test:       	TestImagenRepo_RegistrarYListarPorEvento_UTF8
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.097s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.095s
```

### R2 — La lectura convierte `TIPO` nulo en `firma`

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/mappers.go b/internal/garantias/infra/garfb/mappers.go
index 35922a2..498f247 100644
--- a/internal/garantias/infra/garfb/mappers.go
+++ b/internal/garantias/infra/garfb/mappers.go
@@ -630,7 +630,7 @@ func hydrateImagen(r *imagenRow) (*domain.Imagen, error) {
 		return nil, hydrationError("imagen", r.id, err)
 	}
 
-	tipo := domain.TipoImagenEvidencia
+	tipo := domain.TipoImagenFirma
 	if r.tipo.Valid {
 		tipo, err = domain.ParseTipoImagen(r.tipo.String)
 		if err != nil {
```

Salida roja (`go test -count=1 -run "^TestImagenRepo_Obtener_TipoNullEsEvidencia$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 09:14:47 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestImagenRepo_Obtener_TipoNullEsEvidencia (0.09s)
    imagen_repo_test.go:483: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/imagen_repo_test.go:483
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garfb/imagen_repo_test.go:426
        	Error:      	Not equal: 
        	            	expected: "evidencia"
        	            	actual  : "firma"
        	            	
        	            	Diff:
        	            	--- Expected
        	            	+++ Actual
        	            	@@ -1,2 +1,2 @@
        	            	-(domain.TipoImagen) (len=9) "evidencia"
        	            	+(domain.TipoImagen) (len=5) "firma"
        	            	 
        	Test:       	TestImagenRepo_Obtener_TipoNullEsEvidencia
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.098s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.095s
```

### R3 — `insertarEvento` no escribe `HUELLA`

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/garantia_repo.go b/internal/garantias/infra/garfb/garantia_repo.go
index 93ab2dc..75c2f5f 100644
--- a/internal/garantias/infra/garfb/garantia_repo.go
+++ b/internal/garantias/infra/garfb/garantia_repo.go
@@ -395,7 +395,7 @@ func insertarEvento(
 		firebird.ToWallClock(e.CreatedAt()),
 		firebird.ToWallClock(e.DeviceCreatedAt()),
 		e.ClaveIdempotencia(),
-		nullableString(e.Huella()),
+		nil,
 		e.DistanciaEntregaM(),
 		enumPtrArg(e.AuditoriaGPS()),
 	)
```

Salida roja (`go test -count=1 -run "^TestEventoRepo_RoundTripHuellaDistanciaYAuditoriaGPS$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 09:14:48 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestEventoRepo_RoundTripHuellaDistanciaYAuditoriaGPS (0.09s)
    query_count_test.go:515: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/query_count_test.go:515
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garfb/query_count_test.go:447
        	Error:      	Not equal: 
        	            	expected: "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
        	            	actual  : ""
        	            	
        	            	Diff:
        	            	--- Expected
        	            	+++ Actual
        	            	@@ -1 +1 @@
        	            	-9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
        	            	+
        	Test:       	TestEventoRepo_RoundTripHuellaDistanciaYAuditoriaGPS
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.089s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.085s
```

### R4 — `ListarPorEventos` ignora la lista y devuelve todas las imágenes

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/queries.go b/internal/garantias/infra/garfb/queries.go
index 1ce12a8..1f59d30 100644
--- a/internal/garantias/infra/garfb/queries.go
+++ b/internal/garantias/infra/garfb/queries.go
@@ -347,5 +347,5 @@ SELECT
 	HUELLA,
 	CREATED_AT
 FROM MSP_GA_IMAGEN
-WHERE EVENTO_ID IN (%s)
+WHERE 1 = 1 OR EVENTO_ID IN (%s)
 ORDER BY EVENTO_ID, CREATED_AT, ID`
```

Salida roja (`go test -count=1 -run "^TestImagenRepo_ListarPorEventos_FiltraOrdenaYDeduplicaIDs$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 09:14:49 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestImagenRepo_ListarPorEventos_FiltraOrdenaYDeduplicaIDs (0.14s)
    imagen_repo_test.go:661: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/imagen_repo_test.go:661
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garfb/imagen_repo_test.go:572
        	Error:      	"[0xc00017a090 0xc00017a120 0xc00017a1b0 0xc00017a240 0xc00017a2d0]" should have 3 item(s), but has 5
        	Test:       	TestImagenRepo_ListarPorEventos_FiltraOrdenaYDeduplicaIDs
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.144s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.127s
```

### R5 — `descartarBlobSiNoQuedo` borra aunque la fila tenga esa ruta

Parche `diff`:

```diff
diff --git a/internal/garantias/app/blob.go b/internal/garantias/app/blob.go
index 760da70..165a293 100644
--- a/internal/garantias/app/blob.go
+++ b/internal/garantias/app/blob.go
@@ -66,9 +66,7 @@ func (s *Service) descartarBlobSiNoQuedo(
 ) {
 	img, err := s.imagenes.Obtener(ctx, imagenID)
 
-	if err == nil && img != nil && img.Ruta() == ruta {
-		return
-	}
+	_ = img
 
 	if err != nil && !errors.Is(err, domain.ErrImagenNoEncontrada) {
 		slog.WarnContext(
```

Salida roja (`go test -count=1 -run "^TestDescartarBlobSiNoQuedo_MismaRutaConservaBlob$" ./internal/garantias/app`):

```text
--- FAIL: TestDescartarBlobSiNoQuedo_MismaRutaConservaBlob (0.00s)
    blob_test.go:539: Delete fue llamado 1 veces; se esperaba 0
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
```

### R6 — `guardarBlob` no valida el formato real de los bytes

Parche `diff`:

```diff
diff --git a/internal/garantias/app/blob.go b/internal/garantias/app/blob.go
index 760da70..bb8c415 100644
--- a/internal/garantias/app/blob.go
+++ b/internal/garantias/app/blob.go
@@ -5,7 +5,6 @@ import (
 	"context"
 	"errors"
 	"log/slog"
-	"net/http"
 	"strings"
 
 	"github.com/google/uuid"
@@ -31,15 +30,8 @@ func (s *Service) guardarBlob(
 
 	var extension string
 
-	contentType := http.DetectContentType(contenido)
-	switch contentType {
-	case "image/jpeg":
-		extension = ".jpg"
-	case "image/png":
-		extension = ".png"
-	default:
-		return "", domain.ErrImagenFormatoInvalido
-	}
+	contentType := "image/jpeg"
+	extension = ".jpg"
 
 	ruta := strings.TrimSuffix(prefijo, "/") +
 		"/" + uuid.NewString() + extension
```

Salida roja (`go test -count=1 -run "^TestGuardarBlob_FormatoInvalido$" ./internal/garantias/app`):

```text
--- FAIL: TestGuardarBlob_FormatoInvalido (0.00s)
    blob_test.go:170: guardarBlob() error = <nil>; se esperaba warranty_image_format_invalid: la imagen debe ser jpeg o png
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.003s
```

### R7 — El `down` de `000071` no borra la fila de `MSP_MIGRATIONS`

Parche `diff`:

```diff
diff --git a/migrations-firebird/000071_add_firma_y_auditoria_a_msp_ga.down.sql b/migrations-firebird/000071_add_firma_y_auditoria_a_msp_ga.down.sql
index 0f1c348..9a4a6c0 100644
--- a/migrations-firebird/000071_add_firma_y_auditoria_a_msp_ga.down.sql
+++ b/migrations-firebird/000071_add_firma_y_auditoria_a_msp_ga.down.sql
@@ -19,5 +19,3 @@ COMMIT;
 ALTER TABLE MSP_GA_IMAGEN DROP TIPO;
 COMMIT;
 
-DELETE FROM MSP_MIGRATIONS WHERE ID = 71;
-COMMIT;
```

Salida roja al ejecutar `down` mutado y volver a correr `up` en `msp-garantias-000071-desechable`:

```text
Statement failed, SQLSTATE = 23000
violation of PRIMARY or UNIQUE KEY constraint "PK_MSP_MIGRATIONS" on table "MSP_MIGRATIONS"
-Problematic key value is ("ID" = 71)
exit_code=1
```

Salida verde tras restaurar `000071_add_firma_y_auditoria_a_msp_ga.down.sql` y repetir `down → up`:

```text
exit_code=0
```

### R8 — `Guardar` no inserta las imágenes pendientes

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garfb/garantia_repo.go b/internal/garantias/infra/garfb/garantia_repo.go
index 93ab2dc..e55b98d 100644
--- a/internal/garantias/infra/garfb/garantia_repo.go
+++ b/internal/garantias/infra/garfb/garantia_repo.go
@@ -155,11 +155,7 @@ func (r *GarantiaRepo) Guardar(ctx context.Context, g *domain.Garantia) error {
 		}
 	}
 
-	for _, img := range g.ImagenesPendientesForRepo() {
-		if err := insertarImagen(ctx, tx, img); err != nil {
-			return err
-		}
-	}
+
 
 	return nil
 }
```

Salida roja (`go test -count=1 -run "^TestE2EHTTP_PisoEntregaCierraYReintenta$" ./internal/garantias/infra/garhttp`):

```text
2026/12/02 09:14:50 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestE2EHTTP_PisoEntregaCierraYReintenta (0.17s)
    e2e_comandos_test.go:445: 
        	Error Trace:	<repo>/internal/garantias/infra/garhttp/e2e_comandos_test.go:445
        	            				<repo>/internal/platform/fbtestutil/fbtesttx.go:34
        	            				<repo>/internal/garantias/infra/garhttp/e2e_comandos_test.go:385
        	Error:      	"[]" should have 1 item(s), but has 0
        	Test:       	TestE2EHTTP_PisoEntregaCierraYReintenta
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.174s
FAIL
```

(Falla porque `Guardar` no inserta la fila de `MSP_GA_IMAGEN` y `descartarBlobSiNoQuedo` borra el blob de firma.)

**Reversión (observación veraz sobre `6e0e44f`):** en la corrida completa previa (`go test -race -count=1 -p 1 ./internal/garantias/... ./cmd/api/...`) el paquete `garhttp` completo pasó (`ok ... 2.840s`). Al re-correr `TestE2EHTTP_PisoEntregaCierraYReintenta` de forma aislada después de revertir R8, la prueba falló en la aserción posterior de orden de eventos (`e2e_comandos_test.go:466`, fuera de la firma):

```text
--- FAIL: TestE2EHTTP_PisoEntregaCierraYReintenta (0.19s)
    e2e_comandos_test.go:466: 
        	Error:      	Not equal: 
        	            	expected: "folio_cerrado"
        	            	actual  : "folio_listo_entrega"
```

Esto reproduce en `6e0e44f` el fallo intermitente del orden por `RDB$DB_KEY` cuando eventos dentro de la misma prueba comparten `DEVICE_CREATED_AT` y `CREATED_AT`.

### R9 — `AdjuntarImagen` calcula la huella sin los bytes

Parche `diff`:

```diff
diff --git a/internal/garantias/app/adjuntar_imagen.go b/internal/garantias/app/adjuntar_imagen.go
index 481d684..90d151a 100644
--- a/internal/garantias/app/adjuntar_imagen.go
+++ b/internal/garantias/app/adjuntar_imagen.go
@@ -45,7 +45,9 @@ func (s *Service) AdjuntarImagen(
 		return nil, domain.ErrEventoClaveIdempotenciaInvalida
 	}
 
-	huella := huellaDe(cmd)
+	cmdSinBytes := cmd
+	cmdSinBytes.Contenido = nil
+	huella := huellaDe(cmdSinBytes)
 
 	ruta, err := s.guardarBlob(
 		ctx,
```

Salida roja (`go test -count=1 -run "^TestAdjuntarImagen_Reintento" ./internal/garantias/app`):

```text
--- FAIL: TestAdjuntarImagen_ReintentoMismoContenido (0.00s)
    adjuntar_imagen_test.go:468: 
        	Error Trace:	<repo>/internal/garantias/app/adjuntar_imagen_test.go:468
        	Error:      	Received unexpected error:
        	            	warranty_idempotency_key_mismatch: la clave de idempotencia ya se usó con otro contenido
        	Test:       	TestAdjuntarImagen_ReintentoMismoContenido
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
```

### R10 — `AdjuntarImagen` no revisa que el evento sea de la garantía

Parche `diff`:

```diff
diff --git a/internal/garantias/app/adjuntar_imagen.go b/internal/garantias/app/adjuntar_imagen.go
index 481d684..1aac3e5 100644
--- a/internal/garantias/app/adjuntar_imagen.go
+++ b/internal/garantias/app/adjuntar_imagen.go
@@ -84,14 +84,6 @@ func (s *Service) registrarImagenAdjunta(
 	var resultado *domain.Imagen
 
 	err := s.tx.RunInTx(ctx, func(txCtx context.Context) error {
-		if err := s.validarEventoAdjunto(
-			txCtx,
-			cmd.GarantiaID,
-			cmd.EventoID,
-		); err != nil {
-			return err
-		}
-
 		existente, err := s.imagenes.Obtener(txCtx, imagenID)
 		switch {
 		case err == nil:
```

Salida roja (`go test -count=1 -run "^TestAdjuntarImagen_EventoAjeno_BorraBlob$" ./internal/garantias/app`):

```text
--- FAIL: TestAdjuntarImagen_EventoAjeno_BorraBlob (0.00s)
    adjuntar_imagen_test.go:349: 
        	Error Trace:	<repo>/internal/garantias/app/adjuntar_imagen_test.go:349
        	Error:      	Expected error with "warranty_image_event_not_in_folio: el evento no pertenece a la garantía" in chain but got nil.
        	Test:       	TestAdjuntarImagen_EventoAjeno_BorraBlob
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/app	0.003s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
```

### R11 — `AdjuntarImagen` pide `leer` en vez de `actualizar`

Parche `diff`:

```diff
diff --git a/internal/garantias/app/adjuntar_imagen.go b/internal/garantias/app/adjuntar_imagen.go
index 481d684..400cb70 100644
--- a/internal/garantias/app/adjuntar_imagen.go
+++ b/internal/garantias/app/adjuntar_imagen.go
@@ -30,7 +30,7 @@ func (s *Service) AdjuntarImagen(
 		return nil, err
 	}
 
-	if err := s.exigirPermiso(ctx, domain.PermisoActualizar); err != nil {
+	if err := s.exigirPermiso(ctx, domain.PermisoLeer); err != nil {
 		return nil, err
 	}
```

Salida roja (`go test -count=1 -run "^TestAdjuntarImagen_SinPermiso_NoEscribe$" ./internal/garantias/app`):

```text
--- FAIL: TestAdjuntarImagen_SinPermiso_NoEscribe (0.00s)
    adjuntar_imagen_test.go:317: 
        	Error Trace:	<repo>/internal/garantias/app/adjuntar_imagen_test.go:317
        	Error:      	Not equal: 
        	            	expected: []domain.Permiso{"garantias:actualizar"}
        	            	actual  : []domain.Permiso{"garantias:leer"}
        	            	
        	            	Diff:
        	            	--- Expected
        	            	+++ Actual
        	            	@@ -1,3 +1,3 @@
        	            	 ([]domain.Permiso) (len=1) {
        	            	- (domain.Permiso) (len=20) "garantias:actualizar"
        	            	+ (domain.Permiso) (len=14) "garantias:leer"
        	            	 }
        	Test:       	TestAdjuntarImagen_SinPermiso_NoEscribe
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
```

### R12 — La descarga no revisa que el evento sea de la garantía

Parche `diff`:

```diff
diff --git a/internal/garantias/app/consultas.go b/internal/garantias/app/consultas.go
index d8e751d..71a0baf 100644
--- a/internal/garantias/app/consultas.go
+++ b/internal/garantias/app/consultas.go
@@ -171,7 +171,7 @@ func (c *Consultas) ObtenerImagen(
 
 	eventoValido := false
 	for _, evento := range eventos {
-		if evento.ID() == eventoID && evento.GarantiaID() == garantiaID {
+		if evento.ID() == eventoID {
 			eventoValido = true
 			break
 		}
```

Salida roja (`go test -count=1 -run "^TestConsultas_ObtenerImagen_EventoNoPerteneceAGarantia$" ./internal/garantias/app`):

```text
--- FAIL: TestConsultas_ObtenerImagen_EventoNoPerteneceAGarantia (0.00s)
panic: runtime error: invalid memory address or nil pointer dereference [recovered, repanicked]
[signal SIGSEGV: segmentation violation code=0x1 addr=0x10 pc=0x60ddc9]
...
github.com/abdimuy/msp-api/internal/garantias/domain.(*Imagen).EventoID(...)
	<repo>/internal/garantias/domain/imagen.go:163
github.com/abdimuy/msp-api/internal/garantias/app.(*Consultas).ObtenerImagen(...)
	<repo>/internal/garantias/app/consultas.go:192 +0x1e9
github.com/abdimuy/msp-api/internal/garantias/app_test.TestConsultas_ObtenerImagen_EventoNoPerteneceAGarantia(...)
	<repo>/internal/garantias/app/consultas_imagen_test.go:255 +0x715
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/app	0.005s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/app	0.002s
```

### R13 — El detalle lee las imágenes evento por evento

Parche `diff`:

```diff
diff --git a/internal/garantias/app/consultas.go b/internal/garantias/app/consultas.go
index d8e751d..8b79c84 100644
--- a/internal/garantias/app/consultas.go
+++ b/internal/garantias/app/consultas.go
@@ -128,11 +128,12 @@ func (c *Consultas) Detalle(
 	}
 
 	imagenes := make([]*domain.Imagen, 0)
-	if len(eventoIDs) > 0 {
-		imagenes, err = c.imagenes.ListarPorEventos(ctx, eventoIDs)
+	for _, eid := range eventoIDs {
+		lote, err := c.imagenes.ListarPorEvento(ctx, eid)
 		if err != nil {
 			return Detalle{}, err
 		}
+		imagenes = append(imagenes, lote...)
 	}
```

Salida roja (`go test -count=1 -run "^TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes$" ./internal/garantias/infra/garfb`):

```text
2026/12/02 09:14:55 INFO firebird: connected host=localhost database=/firebird/data/MSPTEST.FDB charset=UTF8 pool_size=10
--- FAIL: TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes (0.11s)
    detalle_query_count_test.go:192: 
        	Error Trace:	<repo>/internal/garantias/infra/garfb/detalle_query_count_test.go:192
        	Error:      	Not equal: 
        	            	expected: 4
        	            	actual  : 5
        	Test:       	TestConsultas_DetalleUsaCuatroConsultasConVariasImagenes
        	Messages:   	el detalle debe mantenerse en cuatro consultas fijas
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.113s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garfb	0.117s
```

### R14 — Quitar una fila de la tabla del barrido de seguridad

Parche `diff`:

```diff
diff --git a/internal/garantias/infra/garhttp/security_test.go b/internal/garantias/infra/garhttp/security_test.go
index 577227f..604543b 100644
--- a/internal/garantias/infra/garhttp/security_test.go
+++ b/internal/garantias/infra/garhttp/security_test.go
@@ -108,16 +108,6 @@ func tablaSeguridad(t *testing.T) []seguridadOperacion {
 			},
 			permiso: domain.PermisoLeer,
 		},
-		{
-			ejemplo: ejemploOperacion{
-				OperationID: "obtener-imagen",
-				Method:      http.MethodGet,
-				Path: "/garantias/" + idGarantiaEjemplo +
-					"/eventos/33333333-3333-3333-3333-333333333333" +
-					"/imagenes/55555555-5555-5555-5555-555555555555",
-			},
-			permiso: domain.PermisoLeer,
-		},
```

Salida roja (`go test -count=1 -run "^TestSeguridad_TablaCoincideConOpenAPI$" ./internal/garantias/infra/garhttp`):

```text
--- FAIL: TestSeguridad_TablaCoincideConOpenAPI (0.01s)
    security_test.go:335: 
        	Error Trace:	<repo>/internal/garantias/infra/garhttp/security_test.go:335
        	Error:      	"map[abrir-garantia:{POST /garantias} ... registrar-dictamen:{POST /garantias/{id}/articulos/{aid}/dictamen}]" should have 17 item(s), but has 18
        	Test:       	TestSeguridad_TablaCoincideConOpenAPI
FAIL
FAIL	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.014s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/internal/garantias/infra/garhttp	0.009s
```

### R15 — Montar garantías dentro del grupo con `idem` (SOBREVIVIENTE en `6e0e44f`)

Parche `diff`:

```diff
diff --git a/cmd/api/server.go b/cmd/api/server.go
index f3bfe90..3dd8c1c 100644
--- a/cmd/api/server.go
+++ b/cmd/api/server.go
@@ -380,6 +380,7 @@ func provideRootHandler(
 		// propia idempotencia de dominio mediante ClaveIdempotencia.
 		r.Group(func(r chi.Router) {
 			r.Use(skipAuthForPublicDocs(authn.Handler))
+			r.Use(idem)
 			garhttp.MountRouter(r, garantiasHTTP)
 		})
```

Salida observada (`go test -count=1 -run "^TestGarantias" ./cmd/api` — **SOBREVIVE**):

```text
ok  	github.com/abdimuy/msp-api/cmd/api	0.011s
exit_code=0
```

Por qué sobrevivió en `6e0e44f`: `TestGarantiasWiring_NoUsaIdempotencyMiddleware` únicamente inspeccionaba texto en `server.go` leyendo sólo la primera línea `r.Use(` (`cmd/api/garantias_wiring_test.go:140-157`, **LEÍDO**). Este hueco se cerró en la **Tarea 12 (P3)**: véanse los mutantes **S4** y **S5** en `docs/superpowers/plans/garantias-task-12-report.md`, donde ambos mueren contra `TestGarantiasRouter_PostRepetidoSinReplay` sobre el router `/v2` real.

### R16 — Un permiso de garantías falta en `permission_codes.go`

Parche `diff`:

```diff
diff --git a/internal/auth/domain/permission_codes.go b/internal/auth/domain/permission_codes.go
index e415eff..34b590c 100644
--- a/internal/auth/domain/permission_codes.go
+++ b/internal/auth/domain/permission_codes.go
@@ -238,8 +238,7 @@ func AllPermissions() []PermissionMeta {
 		{PermGarantiasCrear, "abrir folios y agregar artículos", categoriaGarantias},
 		{PermGarantiasActualizar, "avanzar artículos, registrar diagnóstico, dictamen y evidencia", categoriaGarantias},
 		{PermGarantiasAutorizar, "autorizar cambio físico y desenlaces del standby", categoriaGarantias},
-		{PermGarantiasCerrar, "entregar, cerrar y cancelar garantías", categoriaGarantias},
-
+	
 		{PermDesempenoVer, "ver el desempeño de cobradores (tablero, jornada, actividad y cuentas)", categoriaDesempeno},
 	}
```

Salida roja (`go test -count=1 -run "^TestGarantiasWiring_PermisosCoincidenConCatalogoAuth$" ./cmd/api`):

```text
--- FAIL: TestGarantiasWiring_PermisosCoincidenConCatalogoAuth (0.00s)
    garantias_wiring_test.go:105: 
        	Error Trace:	<repo>/cmd/api/garantias_wiring_test.go:105
        	Error:      	"map[garantias:actualizar:... garantias:autorizar:... garantias:crear:... garantias:leer:...]" should have 5 item(s), but has 4
        	Test:       	TestGarantiasWiring_PermisosCoincidenConCatalogoAuth
FAIL
FAIL	github.com/abdimuy/msp-api/cmd/api	0.008s
FAIL
```

Salida verde tras revertir:

```text
ok  	github.com/abdimuy/msp-api/cmd/api	0.008s
```

---

## 8. Entregas fuera de plazo y piezas no entregadas en Tarea 10

El plazo del brief de la Tarea 10 vencía el **martes 3 de noviembre a la 1:00pm** (**LEÍDO** en `docs/superpowers/plans/garantias-task-10-brief.md:5`).

### 8.1 Commits entregados fuera de plazo (**LEÍDO** en `git log`)

| Fecha | SHA | Mensaje |
|---|---|---|
| `2026-11-04 08:45:59 -0600` | `435b0ed` | `feat(garantias): implemento subida idempotente de evidencias` |
| `2026-11-04 08:57:01 -0600` | `ee7121c` | `test(garantias): agrego barrido de seguridad por operacion` |
| `2026-11-04 09:07:59 -0600` | `725248c` | `fix(garantias): valido reintentos de evidencia por tipo y evento` |
| `2026-11-04 09:17:23 -0600` | `e049416` | `refactor(garantias): ajusto subida de evidencias a calidad` |
| `2026-11-05 08:29:25 -0600` | `65d441f` | `test(garantias): verifico montaje sin middleware idempotency` |
| `2026-11-05 09:05:19 -0600` | `1de2832` | `fix(auth): reexporto permisos de garantias` |

### 8.2 No entregado en Tarea 10 (al cierre de `6e0e44f`)

1. **`GET /v2/garantias/catalogos` (`obtener-catalogos`, D5):** no se implementó en `1de2832`/`6e0e44f`; por ello OpenAPI quedó con 18 operaciones en lugar de 19.
2. **Prueba de arranque sobre el router real (D6) y R15:** `TestGarantiasWiring_NoUsaIdempotencyMiddleware` leía texto de `cmd/api/server.go` y no montaba ni ejecutaba peticiones reales sobre el router; un segundo `r.Use(idem)` sobrevivía.
3. **E2E HTTP de subida/descarga de imágenes contra Firebird real (Parte 2 del brief de Tarea 10):** faltaba la prueba integral contra `garfb` con `WithTestTransaction`.
4. **Control positivo de `FiltroEtapaYUbicacionMismoArticulo` y pruebas unitarias faltantes en `app` (`Consultas.ObtenerImagen` sin usuario / sin permiso) y `garhttp` (`422` no es imagen, `409` otros bytes, `404` evento ajeno):** faltaban en `6e0e44f` (también causaron que `make test-mutation-garantias-app` evaluara 86% < 90% en `6e0e44f`).
5. **`docs/superpowers/plans/garantias-task-10-report.md`:** no se entregó dentro del PR #33; se redacta y entrega en la Tarea 12 (P6).
6. **Nota sobre `internal/auth/auth_contracts.go`:** se modificó fuera de la lista de archivos del brief de la Tarea 10 (`1de2832`) para reexportar los cinco códigos `PermGarantias*`.

---

## 9. Resumen de niveles de evidencia

- **MEDIDO:** todas las corridas sobre `6e0e44f` y sobre `msp-garantias-000071-desechable` ejecutadas el 2026-12-02 (verificación estática, pruebas con y sin `FB_DATABASE`, cobertura por paquete y por función, `make coverage-garantias`, `make test-mutation-garantias-app`, ciclo `000071`, conteo de 4 consultas, ejemplos HTTP y tabla completa R1–R16).
- **LEÍDO:** historial de commits en `git log`, tabla de operaciones en `security_test.go`, lógica de `TestGarantiasWiring_NoUsaIdempotencyMiddleware`, desglose de consultas en `detalle_query_count_test.go` y plazos en `garantias-task-10-brief.md`.
- **INFERIDO:** ninguno sin respaldo medido o leído; la única limitación declarada de entorno es el uso de una base desechable inicializada con `000001`, `000050`, `000057` y `000070` por ausencia de `msp-test-db.fbk.gz` en disco (para volverlo idéntico al artefacto empaquetado bastaría restaurar `msp-test-db.fbk.gz` cuando esté disponible y repetir el mismo ciclo sobre `000071`).
