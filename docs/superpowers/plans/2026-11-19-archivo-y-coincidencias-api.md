# Ventas de Archivo + coincidencias del buscador (API) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Exponer en `GET /v2/ventas` las ventas viejas de `MSP_LOCAL_SALE*` ("Archivo") mezcladas con las de la app, con información de coincidencia por fila, y dar detalle + fotos de solo lectura de cada una.

**Architecture (revisada por R10, 2026-11-19):** El Archivo vive en un **módulo nuevo `internal/archivo/`**, de solo lectura: decodifica el texto legacy, lee `MSP_LOCAL_SALE*` (`archivofb`), arma el detalle, sirve las fotos desde `STORAGE_DIR/archivo/` y publica las rutas `GET /v2/ventas/archivo/{id}` y `/v2/ventas/archivo/{id}/imagenes/{img_id}` (el prefijo de la ruta no cambia; el handler es de archivo). Un indexador periódico **propio de archivo** sube sus documentos al índice Meilisearch de ventas (campo `origen:"archivo"`), con la misma configuración de índice que ventas (la pasa `cmd/api`). En `internal/ventas/` solo se toca el buscador y el listado: el índice gana `origen` y `articulos`, `Buscar` devuelve coincidencias (calculadas con un analizador genérico en `internal/platform/meilisearch`, no vedado) y conteos por origen, y `BuscarVentas` hidrata las filas de Archivo a través de un puerto que `cmd/api` satisface con un adaptador sobre el contrato `archivo.ResumenesReader`. Las fotos se leen con el `FilesystemProvider` de ventas envuelto por un adaptador en `cmd/api` (mismo patrón que `cobranzaStorageAdapter`).

**Tech Stack:** Go, Huma + chi, Firebird (`firebird.Pool`, `fbtestutil.WithTestTransaction`), Meilisearch (`meilisearch-go v0.36.3`), testify.

**Spec:** `docs/superpowers/specs/2026-11-19-ventas-archivo-y-coincidencias-design.md` (leerlo completo antes de empezar; `CLAUDE.md` también, sobre todo §1 sin lógica en BD, §2 depguard, §3 español/inglés, §8 evidencia). Ledger con las resoluciones R1–R10: `.superpowers/sdd/2026-11-19-archivo-y-coincidencias-api/progress.md`.

## Rutas vedadas que requieren aprobación del dueño

`scripts/guardia-aislamiento.lista` veda `internal/ventas/**` (entre otras). Este plan toca **13 archivos existentes** de ventas y **no crea ninguno** ahí. Todo lo demás (módulo `internal/archivo/`, `internal/platform/meilisearch/`, `cmd/api/` salvo `failedintent_wiring.go`, `.golangci.yml`, scripts y docs) no está vedado (comprobación en el informe `.superpowers/sdd/2026-11-19-archivo-y-coincidencias-api/replan-report.md`).

Verificado el 2026-11-19 en el worktree y en la merge-base con `main` (`cb30c0e1`): las 13 rutas existen en ambos (requisito de `@permitir`: solo modificar). Ninguna aparece ya en la lista.

**`@permitir`** (modificar; pegar tal cual, en un diff que toque solo la lista y entre primero a `main`):

```
@permitir internal/ventas/ports/outbound/search_index.go # Archivo de ventas (feat/ventas-archivo): origen, artículos, coincidencias, conteos y puerto de resúmenes de Archivo en el buscador; solo lectura, no toca montos
@permitir internal/ventas/infra/ventsearch/document.go # Archivo de ventas (feat/ventas-archivo): campos origen y articulos del índice; vendedor deja de ser buscable (decisión del dueño)
@permitir internal/ventas/infra/ventsearch/index.go # Archivo de ventas (feat/ventas-archivo): mapDoc copia origen y articulos y quita marcadores privados; sigue sin borrar documentos
@permitir internal/ventas/infra/ventsearch/search_query.go # Archivo de ventas (feat/ventas-archivo): filtro de origen, resaltado de coincidencias y conteos por origen en una petición aparte
@permitir internal/ventas/infra/ventsearch/document_test.go # Archivo de ventas (feat/ventas-archivo): pruebas de la configuración del índice y de mapDoc (solo prueba)
@permitir internal/ventas/infra/ventsearch/index_test.go # Archivo de ventas (feat/ventas-archivo): pruebas de Buscar con origen, coincidencias y conteos, y de que Reconciliar nunca borra (solo prueba)
@permitir internal/ventas/app/service.go # Archivo de ventas (feat/ventas-archivo): campo opcional del lector de resúmenes de Archivo para el listado; solo lectura
@permitir internal/ventas/app/venta_search_doc.go # Archivo de ventas (feat/ventas-archivo): artículos y origen app en el documento de búsqueda; regla de casilla del total compartida, sin cambio de montos
@permitir internal/ventas/app/buscar_ventas.go # Archivo de ventas (feat/ventas-archivo): el listado mezcla ventas de la app y de Archivo con coincidencias y conteos; solo lectura
@permitir internal/ventas/app/buscar_ventas_test.go # Archivo de ventas (feat/ventas-archivo): pruebas de la mezcla, del filtro de origen y del documento de búsqueda (solo prueba)
@permitir internal/ventas/infra/venthttp/dto.go # Archivo de ventas (feat/ventas-archivo): parámetro origen y forma nueva del listado (origen, coincidencias, conteo_origen)
@permitir internal/ventas/infra/venthttp/handlers_ventas.go # Archivo de ventas (feat/ventas-archivo): ListarVentas arma filas de app y de Archivo; sin cambio en otras rutas
@permitir internal/ventas/infra/venthttp/handlers_test.go # Archivo de ventas (feat/ventas-archivo): pruebas HTTP del listado con Archivo (solo prueba)
```

**`@permitir-nuevo`** (crear): **ninguna**. Todas las pruebas nuevas de ventas van dentro de los cinco archivos de prueba anteriores; todo archivo nuevo vive en `internal/archivo/`, `internal/platform/meilisearch/` o `cmd/api/`.

Regla para el ejecutor: si una tarea descubre que necesita otro archivo bajo una ruta vedada, **se detiene** y lo reporta; no se agrega a escondidas ni se mueve código para esquivar la guardia.

## Global Constraints

- **Dónde vive cada cosa (R10).** `internal/archivo/` no importa ningún módulo de negocio: solo stdlib, `uuid`, `decimal`, `internal/platform/...`, `internal/auth` (contratos de permisos) y su propio árbol. Lo fija una regla depguard nueva `archivo-sin-dinero` (Task 2). `internal/ventas/` no importa `internal/archivo/...`: lo que necesita del Archivo llega por su propio puerto (`outbound.ArchivoResumenReader`), satisfecho en `cmd/api` (único lugar que conoce ambos lados, como `clientesAnalyticsAdapter`).
- Ninguna migración toca `MSP_LOCAL_SALE*`. Ninguna escritura sobre esas tablas, ni en código ni en pruebas de producción (las pruebas siembran **dentro** de `WithTestTransaction`, que hace rollback). Spec §5.1.
- Una venta de Archivo **nunca** toca `MSP_VENTAS`, outbox, sync, reportes ni Microsip (anti-metas, spec §2). Cero `INSERT/UPDATE/DELETE` contra `MSP_LOCAL_SALE*` en código no-test.
- El puerto de índice de archivo **no tiene método de borrado** (garantía estructural de que el Archivo nunca borra documentos, ni los suyos ni los de la app).
- Permisos iguales a ventas de la app: `auth.PermVentasListar` para el listado, `auth.PermVentasVer` para detalle y fotos (`internal/auth/auth_contracts.go:75-78`, no vedado). Sin permiso nuevo (spec §5.4-5).
- Campos buscables finales, en este orden: `nombre_cliente`, `telefono`, `folio`, `direccion`, `articulos`. `vendedor` deja de ser buscable; el filtro `vendedor_emails` no cambia (spec §5.2).
- El API **no manda HTML**: el resaltado viaja como `segmentos: [{texto, coincide}]`. Marcadores privados de Meilisearch: `U+E000` (abre) / `U+E001` (cierra), escritos **siempre** como escapes `""`/`""` en código y pruebas (R8), definidos una sola vez en `internal/platform/meilisearch/highlight.go`.
- "aprox." solo por error de tecleo: un prefijo ("gar" → "GARCÍA") es coincidencia **exacta** (spec §5.4-3).
- Los filtros `situacion`, `sincronizacion`, `estado`, `cliente_id` excluyen Archivo; el filtro de app se expresa `origen != "archivo"` (R4: documentos viejos sin el campo siguen contando como app). Los conteos `conteo_origen` respetan todos los demás filtros y van **siempre** en una petición aparte cuyo fallo deja `conteo_origen` en `null` sin romper la búsqueda (R4, spec §5.4-2, 5.4-4).
- Sin Meilisearch: listado cae a Firebird sobre `MSP_VENTAS`; Archivo no aparece; `conteo_origen = {app: null, archivo: null}` (spec §5.4-6).
- `MONTO_CONTADO` **no se lee** (existe en prod, no en dev; spec §4).
- Charset: **MEDIDO 2026-11-19 en dev** (`RDB$RELATION_FIELDS × RDB$FIELDS × RDB$CHARACTER_SETS`, solo lectura): **todas** las columnas de texto de `MSP_LOCAL_SALE`, `_COMBO`, `_IMAGES`, `_PRODUCT`, `_VENDEDOR` son `CHARACTER SET NONE`. Por `docs/module-standards/ENCODING_HANDLING.md`: se leen **desnudas** (sin `COALESCE(col,'')`, sin literal mezclado) y se decodifican en Go; se escanea a `[]byte` y se pasa por `decodeLegacyText` (Task 1).
- Fechas: `firebird.ScanUTCTime` / `ScanNullUTCTime` al leer (`docs/module-standards/DATETIME_HANDLING.md`); UTC en Go; RFC3339 UTC en JSON.
- Identificadores en inglés o el vocabulario de dominio ya usado (`venta_archivo_no_encontrada`, fijado por el contrato); mensajes en español, minúscula, sin punto final. Archivos nuevos con la cabecera `//nolint:misspell // vocabulario de ventas en español` como el resto del repo.
- Tipos del detalle (R3): montos como string decimal `"0.00"`, `latitud/longitud` number|null, textos ausentes `""` (nunca null), `tipo_venta` string|null.
- Commits convencionales (`feat(archivo): …`, `feat(ventas): …`, `feat(meilisearch): …`); **no** `--no-verify`. El despliegue lo hace el dueño (Task 15).
- **Compuerta de la lista:** las Tasks 1–8 no tocan rutas vedadas y pueden ejecutarse ya. Las Tasks 9–12 modifican las 13 rutas de arriba: **antes de la Task 9**, la enmienda de la lista debe estar en `main` y la rama rebaseada sobre ella; se comprueba con `bash scripts/guardia-aislamiento.sh --rango main...HEAD` (debe imprimir `permitido` para cada archivo de ventas tocado y salir 0). Si la enmienda no está, el ejecutor se detiene en la Task 9 y lo reporta.

**Contrato HTTP fijo** (el plan del escritorio se escribe en paralelo contra esto; nombres JSON exactos; **no cambia con R10**):

- `GET /v2/ventas` (handler `ListarVentas` de ventas, query param de texto libre **existente: `search`**). Sobre `ListarVentasInput` entra `origen` = `todas` (default) | `app` | `archivo`. Envelope nuevo: `{"items": [VentaListadoItemDTO], "next_cursor"?: string, "conteo_origen": {"app": int|null, "archivo": int|null}}`. Cada item = **todos los campos actuales de `VentaDTO`** + `origen: "app"|"archivo"` + `coincidencias: [{campo: "cliente"|"telefono"|"folio"|"direccion"|"articulos", segmentos: [{texto, coincide}], aproximada: bool, recortado: bool}]` (siempre arreglo, vacío sin `search`) + `aproximada_detalle: string|null` + `precio_total`. Items de Archivo (R1, R2): `situacion`, `sincronizacion`, `microsip_folio`, `estado` salen `null`; `tipo_venta` `null` si NULL; `cliente.nombre`, `cliente.telefono`, `direccion.calle` (=`DIRECCION`), `direccion.numero_exterior` (=`NUMERO`), `colonia`, `poblacion`, `ciudad`, `gps` (lat/long), `fecha_venta`, vendedores (por nombre), `created_by_nombre` = capturada por; el total = `PRECIO_TOTAL` va en `montos.contado` si `tipo_venta=CONTADO` y en `montos.anual` en otro caso (misma regla que `precioTotalDe`, helper compartido), las otras dos cifras `"0.00"`, y `precio_total` en **todo** item.
- `GET /v2/ventas/archivo/{id}` (`ventas_ver`) → `{id, nombre_cliente, telefono, direccion, numero_exterior, colonia, poblacion, ciudad, latitud, longitud, aval, nota, fecha_venta (RFC3339 UTC), tipo_venta ("CREDITO"|"CONTADO"|null), plan_texto, precio_total, enganche, parcialidad, frec_pago, dia_cobranza, monto_corto_plazo, plazo_corto_meses, articulos:[{articulo_id, nombre, cantidad, precio_lista, precio_corto_plazo, precio_contado, combo_id}], combos:[{combo_id, nombre, precio_lista, precio_corto_plazo, precio_contado}], vendedores:[{email, nombre}], capturada_por, imagenes:[{id, mime, fecha_subida}]}`. 404 `venta_archivo_no_encontrada`.
- `GET /v2/ventas/archivo/{id}/imagenes/{img_id}` (`ventas_ver`) → bytes, `ETag` + 304, `Cache-Control: private, max-age=31536000, immutable`. 404 `archivo_imagen_no_encontrada` si el archivo falta en disco; 404 `venta_archivo_no_encontrada` si la venta no existe.
- `plan_texto` (spec §5.1): crédito → `Crédito · $<parcialidad> <frecuencia> · <día>`; contado → `Contado`; crédito con parcialidad 0 o frecuencia vacía → `Crédito · plan sin capturar`; tipo NULL → `—`.

## Desviaciones del spec forzadas por R10

1. **Ubicación** (estructural, sin cambio de comportamiento): el spec §5.1 dice "módulo `internal/ventas`" y "`ventfb`"; el Archivo vive en `internal/archivo/` (`archivofb`, `archivohttp`, `archivosearch`). Rutas, JSON y permisos idénticos.
2. **Indexación de Archivo por un trabajador hermano** (comportamiento): spec §5.4-1 dice que los documentos de Archivo entran "en la reconciliación periódica existente". Con R10 entran en una reconciliación **periódica propia** del módulo archivo (`IndexadorArchivo`, mismo intervalo `MEILISEARCH_SYNC_INTERVAL`, solo upsert, mismo índice y misma configuración), no dentro de `ReconciliarVentas`. Consecuencias visibles: `POST /v2/ventas/_search/refresh` ya **no** reindexa el Archivo y su `documentos` cuenta solo ventas de la app; el Archivo se refresca en el siguiente tick de su trabajador o al reiniciar. Si el dueño quiere que el refresco manual también cubra el Archivo, son 2–3 rutas vedadas más (`reconciliar_ventas.go` y su prueba); no se hace sin su visto bueno.
3. (Implementación, no comportamiento) el análisis de `_formatted` → segmentos/aprox. vive en `internal/platform/meilisearch/highlight.go` en vez de `ventsearch/` (el spec §5.2 lo situaba en `search_query.go`). La salida es la misma.

## Review Focus

Entradas/fallas que el spec implica y ninguna prueba de las tareas "felices" cubriría; cada una tiene su prueba en la tarea indicada:

1. **Texto con acentos/ñ guardado por Node en bytes Win1252 vs UTF-8** (columnas `NONE`): una `Ñ` mal decodificada rompe búsqueda y resaltado → Task 1 (`TestDecodeLegacyText`) y Task 3 (siembra con acentos).
2. **Venta de Archivo sin fotos / con `IMG_PATH` raro** (nulo, sin el prefijo `/uploads/ventas-locales/`, con `..`, con subcarpeta): 404 de foto, nunca leer fuera de `STORAGE_DIR/archivo` → Task 2 (`TestImagenKey`), Task 4 y Task 5.
3. **`search` con solo marcadores, comillas, `<b>`, o cadena que contiene U+E000** en datos: los segmentos no deben partirse mal ni emitir HTML → Task 6, Task 7 y Task 9 (quitar marcadores al indexar).
4. **Página con ids indexados que ya no existen en `MSP_LOCAL_SALE`/`MSP_VENTAS`** (id huérfano en el índice): se descarta sin desordenar ni romper el cursor → Task 11.
5. **Archivo con `PRECIO_TOTAL` NULL/0, `TIPO_VENTA` NULL (74 en dev), `FREC_PAGO` vacío (466), `PARCIALIDAD` 0**: no explotar, `plan_texto` coherente → Task 4.
6. **Deriva entre los dos escritores del índice** (ventas y archivo escriben el mismo índice con dos structs): mismas claves JSON y misma configuración → Task 13 (`TestDocumentoArchivo_MismasClavesQueVentaDoc`, `TestIndiceArchivo_UsaLaConfigDeVentas`).
7. **Colisión de rutas** `/v2/ventas/archivo/{id}` vs `/v2/ventas/{id}` en el mismo router chi con dos APIs Huma → Task 8 (`TestRutas_ArchivoNoLaCapturaObtenerVenta`).

---

## File Structure

| Archivo | Vedado | Responsabilidad |
|---|---|---|
| `internal/archivo/infra/archivofb/legacy_text.go` (+`_test`) (new) | no | `decodeLegacyText([]byte) string` para columnas `NONE` |
| `internal/archivo/ports/outbound/archivo.go` (+`archivo_test.go`) (new) | no | Modelos de lectura `Venta`, `Articulo`, `Combo`, `Vendedor`, `Imagen`; puerto `Reader`; `ImagenKey` |
| `internal/archivo/ports/outbound/almacen.go` (new) | no | Puerto `ImagenStore` + `ErrObjetoNoEncontrado` |
| `internal/archivo/ports/outbound/indice.go` (new) | no | `DocumentoIndice` + puerto `Indice` (solo `Upsert`, sin borrado) |
| `internal/archivo/infra/archivofb/repo.go` (+`repo_test.go`, `repo_readonly_test.go`) (new) | no | `Repo` de solo lectura sobre `MSP_LOCAL_SALE*` |
| `internal/archivo/archivo_contracts.go`, `archivo_contracts_mapper.go` (new) | no | Contrato `Resumen` + `ResumenesReader` para otros módulos |
| `internal/archivo/app/{service,errors,plan,detalle,resumenes,indice,indexador_worker}.go` (+ pruebas, `fakes_test.go`) (new) | no | Servicio, errores, `PlanTexto`, `CapturadaPor`, detalle, foto, resúmenes, documentos de índice, trabajador |
| `internal/archivo/infra/archivosearch/indice.go` (+`_test`) (new) | no | Escritor Meilisearch de documentos de Archivo (mismas claves que `ventsearch.VentaDoc`) |
| `internal/archivo/infra/archivohttp/{routes,auth,dto,handlers,handlers_imagen}.go` (+ pruebas) (new) | no | Rutas de detalle y foto |
| `internal/platform/meilisearch/highlight.go` (+`_test`) (new); `client.go`, `real.go`, `real_test.go`, `integration_test.go` (mod) | no | Marcadores, segmentos, aprox., `SearchParams` de highlight/crop |
| `internal/ventas/ports/outbound/search_index.go` (mod) | **sí** | `Origen`, `Articulos`, hits con coincidencias, `ConteoOrigen`, puerto `ArchivoResumenReader` |
| `internal/ventas/infra/ventsearch/{document,index,search_query}.go` (mod) + `document_test.go`, `index_test.go` (mod) | **sí** | Campos, settings, `mapDoc`, `Buscar` |
| `internal/ventas/app/{service,venta_search_doc,buscar_ventas}.go` (mod) + `buscar_ventas_test.go` (mod) | **sí** | Origen, mezcla, artículos de app, helper de casilla del total |
| `internal/ventas/infra/venthttp/{dto,handlers_ventas}.go` (mod) + `handlers_test.go` (mod) | **sí** | Listado HTTP |
| `cmd/api/archivo_wiring.go` (+`archivo_wiring_test.go`, `archivo_indice_test.go`, `archivo_indice_integration_test.go`, `archivo_rutas_test.go`) (new); `main.go`, `server.go`, `ventas_wiring.go`, `fx_graph_test.go` (mod) | no | Providers, adaptadores, montaje de rutas, trabajador |
| `.golangci.yml` (mod) | no | Regla depguard `archivo-sin-dinero` |
| `scripts/ops/copiar-fotos-archivo.ps1`, `scripts/ops/verificar-fotos-archivo.ps1`, `scripts/medicion/archivo-fotos-img-path.sql`, `scripts/archivo-fotos_test.sh` (new) | no | Copia y verificación de fotos |
| `docs/ops/despliegue-produccion.md`, `docs/evidencia/ventas.md` (mod, si aplica) | no | Checklist y evidencia |

`api/openapi.yaml` **no** se toca (R7: ninguna ruta de ventas está documentada ahí).

---

### Task 1: Medición previa y `decodeLegacyText`

**Files:**
- Create: `internal/archivo/infra/archivofb/legacy_text.go`, `internal/archivo/infra/archivofb/legacy_text_test.go` (package `archivofb`)
- Reusar el código ya escrito (bloqueado por la guardia en su ruta vieja): `/private/tmp/claude-501/-Volumes-M2-1TB-Developer-msp-api/e3d3046c-26d0-4968-9472-42a92c6af97a/scratchpad/task1/legacy_text.go` y `legacy_text_test.go`; solo cambia `package ventfb` → `package archivofb` (y la cabecera `//nolint:misspell` si el linter la pide). Si el scratchpad ya no existe, reescribirlo con la regla de abajo.

**Interfaces:**
- Produces: `func decodeLegacyText(raw []byte) string` (package `archivofb`). Regla: vacío/nil → `""`; si `utf8.Valid(raw)` → `norm.NFC.String(string(raw))`; si no → Windows-1252 (`charmap.Windows1252`) y NFC.

- [ ] **Step 1: Medir (solo lectura, dev, contenedor `mueblera-firebird`, `isql`, nunca escribir).** Registrar en el mensaje del commit, con fecha y "dev": (a) cuántas filas de `MSP_LOCAL_SALE` tienen `NOMBRE_CLIENTE` con bytes ≥ 0x80 y de ésas cuántas son UTF-8 válido (conexión `-ch NONE`, volcar a archivo, validar con `iconv -f UTF-8 -t UTF-8` o un `go run` fuera del repo); (b) formato de `MSP_LOCAL_SALE_IMAGES.ID` (¿UUID de 36? contar los que parsean); (c) un ejemplo de `FECHA_VENTA` y `FECHA_SUBIDA` comparado con la hora local del sistema viejo, para fijar si el wall-clock es CDMX (si no se puede decidir: **SUPUESTO/no medido**, dicho en el commit); (d) **inventario de columnas** de las 5 tablas (`RDB$RELATION_FIELDS`, solo lectura): nombre exacto de latitud/longitud, aval, monto/plazo de corto plazo, `FECHA_SUBIDA`, mime, y si existe `ZONA_CLIENTE_ID` en `MSP_LOCAL_SALE` (R6/R7, M5). Control positivo de (a): `NOMBRE_CLIENTE CONTAINING 'Ñ'` con `-ch NONE` debe devolver ≥ 1 fila; si devuelve 0, la búsqueda no prueba nada y se dice.
- [ ] **Step 2: Write the failing test** `TestDecodeLegacyText`, tabla: `nil→""`; `[]byte("JOSÉ NUÑEZ")` (UTF-8) → `"JOSÉ NUÑEZ"`; `[]byte{0x4A,0x4F,0x53,0xC9}` (Win1252 "JOSÉ") → `"JOSÉ"`; `[]byte{0x4E,0x55,0xD1,0x45,0x5A}` → `"NUÑEZ"`; NFD `"José"` → NFC `"José"`; `[]byte{0x80}` → `"€"`.
- [ ] **Step 3: Run** `go test ./internal/archivo/infra/archivofb -run TestDecodeLegacyText -v`. Expected: FAIL (`undefined: decodeLegacyText`).
- [ ] **Step 4: Implement** `legacy_text.go` (copia del scratchpad con el paquete nuevo).
- [ ] **Step 5: Run** el mismo comando. Expected: PASS.
- [ ] **Step 6: Commit** `feat(archivo): decodificador de texto legacy para MSP_LOCAL_SALE (columnas NONE)` con los resultados de Step 1 en el cuerpo.

### Task 2: Puertos del módulo archivo y regla depguard

**Files:**
- Create: `internal/archivo/ports/outbound/archivo.go`, `internal/archivo/ports/outbound/archivo_test.go`, `internal/archivo/ports/outbound/almacen.go`, `internal/archivo/ports/outbound/indice.go`
- Modify: `.golangci.yml` (regla `archivo-sin-dinero` junto a las reglas `*-sealed`)

**Interfaces:**
- Produces (`package outbound`, sin tags JSON):
  - `type Venta struct { ID uuid.UUID; NombreCliente, Telefono, Direccion, NumeroExterior, Colonia, Poblacion, Ciudad, Aval, Nota, FrecPago, DiaCobranza, CapturadoPorEmail string; ZonaClienteID int; Latitud, Longitud *float64; FechaVenta time.Time; TipoVenta *string; PrecioTotal, Enganche, Parcialidad, MontoCortoPlazo decimal.Decimal; PlazoCortoMeses int; Articulos []Articulo; Combos []Combo; Vendedores []Vendedor; Imagenes []Imagen }` (`ZonaClienteID` 0 si la columna no existe — lo fijó Task 1 Step 1(d); R6).
  - `Articulo{ArticuloID int; Nombre string; Cantidad, PrecioLista, PrecioCortoPlazo, PrecioContado decimal.Decimal; ComboID string}`; `Combo{ComboID, Nombre string; PrecioLista, PrecioCortoPlazo, PrecioContado decimal.Decimal}`; `Vendedor{Email, Nombre string}`; `Imagen{ID, Mime string; FechaSubida time.Time; Path string}` (`Path` = `IMG_PATH` crudo, **no** sale en JSON).
  - `type Reader interface { Obtener(ctx context.Context, id uuid.UUID) (Venta, bool, error); Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Venta, error); ListarParaIndice(ctx context.Context, despuesDeID string, limite int) ([]Venta, error); Imagen(ctx context.Context, ventaID uuid.UUID, imgID string) (Imagen, bool, error) }`. `Resumenes` y `ListarParaIndice` rellenan `Articulos`, `Combos` (solo nombres, para el índice) y `Vendedores`, **no** `Imagenes`; `ListarParaIndice` es keyset por `LOCAL_SALE_ID` ascendente (≤ `limite`; cursor = último `ID` en **mayúsculas**, como se guarda).
  - `func ImagenKey(imgPath string) (string, bool)` (pura; R6): `"archivo/<archivo>"` solo si `imgPath` empieza con `/uploads/ventas-locales/` y el resto es un nombre no vacío sin `/`, `\`, `..`, NUL; si no, `("", false)`.
  - `almacen.go`: `type Objeto struct{ Body io.ReadCloser; SizeBytes int64 }`; `type ImagenStore interface{ Get(ctx context.Context, key string) (Objeto, error) }`; `var ErrObjetoNoEncontrado = errors.New("archivo: objeto no encontrado")` (el adaptador de `cmd/api` traduce el no-encontrado del proveedor a este sentinel).
  - `indice.go`: `type DocumentoIndice struct { ID uuid.UUID; NombreCliente, Telefono, Direccion, Articulos, TipoVenta string; ZonaClienteID int; VendedorEmails []string; FechaVenta time.Time; PrecioTotal decimal.Decimal }`; `type Indice interface{ Upsert(ctx context.Context, docs []DocumentoIndice) error }` — **sin** método de borrado, a propósito (comentario que lo diga y cite la anti-meta del spec §2).
- `.golangci.yml`: regla `archivo-sin-dinero` (`list-mode: lax`, `files: ["**/internal/archivo/**/*.go"]`, `deny: github.com/abdimuy/msp-api/internal`, `allow: $gostd, uuid, decimal, internal/platform, internal/auth, internal/archivo`), con comentario: no es "sealed" de ADR 0009 porque necesita los permisos de `auth`; su razón es la anti-meta (el Archivo no puede alcanzar ventas, cobranza, microsip ni outbox). No se agrega a `make check-sealed` (misma situación que `visitas`, `Makefile:26-30`).

- [ ] **Step 1: Write the failing test** `TestImagenKey` (tabla): `/uploads/ventas-locales/venta-a-b.jpg`→`archivo/venta-a-b.jpg`,true; `""`, `/etc/passwd`, `/uploads/ventas-locales/../x.jpg`, `/uploads/ventas-locales/a/b.jpg`, `/uploads/ventas-locales/a\b.jpg`, `/uploads/ventas-locales/`, `/uploads/ventas-locales/a\x00b.jpg` → `("",false)`. Run `go test ./internal/archivo/ports/outbound -run TestImagenKey -v`. Expected: FAIL (`undefined`).
- [ ] **Step 2:** crear los tres archivos de puertos. Run el mismo test + `go build ./internal/archivo/...`. Expected: PASS / sin errores.
- [ ] **Step 3: Regla depguard con control positivo.** Agregar la regla; luego, **temporalmente**, añadir a `archivo.go` un `import _ "github.com/abdimuy/msp-api/internal/ventas"` y correr `golangci-lint run ./internal/archivo/...`: Expected: hallazgo `depguard` de `archivo-sin-dinero` (control positivo de que la regla muerde). Quitar el import y volver a correr: Expected: 0 hallazgos.
- [ ] **Step 4: Commit** `feat(archivo): puertos de lectura, almacén e índice; depguard aísla el módulo`.

### Task 3: `archivofb.Repo` (solo lectura)

**Files:**
- Create: `internal/archivo/infra/archivofb/repo.go`, `internal/archivo/infra/archivofb/repo_test.go`, `internal/archivo/infra/archivofb/repo_readonly_test.go`
- Consume: `decodeLegacyText` (Task 1), `outbound.Reader` (Task 2), `firebird.GetQuerier`, `firebird.ScanUTCTime`.

**Interfaces:**
- Produces: `func NewRepo(pool *firebird.Pool) *Repo`; `var _ outbound.Reader = (*Repo)(nil)`.

Detalles que fija el plan: ids en mayúsculas `CHAR(36)` → comparar con `strings.ToUpper(id.String())` y parsear con `uuid.Parse(strings.TrimSpace(raw))`. Columnas de texto leídas **desnudas** como `[]byte` y pasadas por `decodeLegacyText`; **prohibido** `COALESCE(col,'')`. `NULL` en numéricas → cero. Hijos cargados por lotes con `IN (...)` de ≤ 500 ids (nunca una consulta por venta). Imágenes ordenadas `FECHA_SUBIDA, ID`. Columnas exactas = las del inventario de Task 1 Step 1(d) (R7/M5), sin `MONTO_CONTADO`; `ZONA_CLIENTE_ID` solo si existe en dev (si no, `ZonaClienteID=0` y se dice en el commit).

- [ ] **Step 1: Write the failing tests** (`archivofb_test`, con `fbtestutil.WithTestTransaction`; skip sin `FB_DATABASE` igual que los demás; la base de pruebas tiene `MSP_LOCAL_SALE` **vacía** — `scripts/db-test-skip-tables.txt` —, y dev tiene ~2,231 filas, así que cada prueba **siembra con `INSERT` dentro de la transacción** y asevera solo sobre lo sembrado):
  - `TestRepo_Obtener_MapeaTodo`: siembra `NOMBRE_CLIENTE='JOSÉ LUIS GARCÍA RAMOS'` (bytes UTF-8) y otra con bytes Win1252 de `NUÑEZ`, 2 productos (uno con `COMBO_ID`), 1 combo, 2 vendedores, 2 imágenes; asserts: acentos intactos en ambas, `Articulos` len 2, `Combos` len 1, `Vendedores` len 2, `Imagenes` ordenadas, `FechaVenta.Location()==time.UTC`, `ok==true`.
  - `TestRepo_Obtener_NoExiste` → `(_, false, nil)`.
  - `TestRepo_Obtener_TipoVentaNullYParcialidadCero`: `TIPO_VENTA` NULL → `TipoVenta==nil`; `PARCIALIDAD=0` ok; `PRECIO_TOTAL` NULL → cero.
  - `TestRepo_Resumenes_UnaConsultaPorLote`: 3 ventas + 1 id inexistente → mapa de 3, sin error; ids vacíos → mapa vacío sin tocar BD.
  - `TestRepo_ListarParaIndice_KeysetSinSaltosNiRepetidos` (**R5**): siembra 5 ventas con ids de prefijo propio alto (`FFFFFFF0-0000-4000-8000-00000000000{1..5}`), arranca el cursor en `FFFFFFF0-0000-4000-8000-000000000000`, `limite=2` encadenando cursor → exactamente los 5 sembrados, en orden, sin repetidos, y la siguiente página tras el 5º no trae ninguno de los sembrados.
  - `TestRepo_Imagen`: encuentra por `(ventaID, imgID)`; imagen de otra venta → `false`.
  - `TestRepo_SoloLeeLocalSale` (`repo_readonly_test.go`, sin BD; R6): lee el fuente `repo.go` y falla si contiene `INSERT `, `UPDATE `, `DELETE `, `MERGE `, `MSP_VENTAS`, `MSP_OUTBOX`, `MONTO_CONTADO`, `COALESCE(` (guardia de anti-metas y de charset). Control positivo: la misma función de búsqueda aplicada a una cadena que contiene `DELETE ` devuelve hallazgo.
- [ ] **Step 2: Run** `go test ./internal/archivo/infra/archivofb -v`. Expected: FAIL (`undefined: NewRepo`).
- [ ] **Step 3: Implement** `Repo` (un helper de escaneo por tabla; `SELECT` con lista explícita de columnas).
- [ ] **Step 4: Run** el comando del Step 2 con `FB_DATABASE` de dev (cargar `.env` como `make test-firebird-all`; `make fb-snapshot` antes de la primera corrida). Expected: PASS.
- [ ] **Step 5: Commit** `feat(archivo): repositorio de solo lectura sobre MSP_LOCAL_SALE*`.

### Task 4: App de archivo — `plan_texto`, `capturada_por`, detalle, foto, resúmenes y contrato

**Files:**
- Create: `internal/archivo/app/service.go`, `errors.go`, `plan.go`, `detalle.go`, `resumenes.go`, `fakes_test.go`, `plan_test.go`, `detalle_test.go`, `resumenes_test.go`; `internal/archivo/archivo_contracts.go`, `internal/archivo/archivo_contracts_mapper.go`

**Interfaces:**
- Consume: `outbound.Reader`, `outbound.Venta`, `outbound.ImagenKey`, `outbound.ImagenStore`, `outbound.ErrObjetoNoEncontrado` (Task 2).
- Produces:
  - `func NewService(reader outbound.Reader, store outbound.ImagenStore) *Service` (+ `WithIndice` en Task 7).
  - `var ErrVentaArchivoNoEncontrada = apperror.NewNotFound("venta_archivo_no_encontrada", "la venta de archivo no existe")`
  - `var ErrArchivoImagenNoEncontrada = apperror.NewNotFound("archivo_imagen_no_encontrada", "la foto no está disponible")`
  - `func PlanTexto(tipo *string, parcialidad decimal.Decimal, frecuencia, dia string) string`
  - `func CapturadaPor(v outbound.Venta) string` (primer `Vendedores[].Nombre` no vacío; si no, `CapturadoPorEmail`)
  - `func (s *Service) ObtenerVenta(ctx, id uuid.UUID) (outbound.Venta, error)` → `ErrVentaArchivoNoEncontrada` si `ok==false`.
  - `func (s *Service) ObtenerImagen(ctx, ventaID uuid.UUID, imgID string) (outbound.Imagen, outbound.Objeto, error)`: venta inexistente → `ErrVentaArchivoNoEncontrada`; imagen inexistente, `ImagenKey` falso o `errors.Is(err, outbound.ErrObjetoNoEncontrado)` → `ErrArchivoImagenNoEncontrada`; otros errores se propagan.
  - Contrato (`package archivo`): `type Resumen struct { ID uuid.UUID; NombreCliente, Telefono, Calle, NumeroExterior, Colonia, Poblacion, Ciudad, CapturadaPor, CapturadoPorEmail string; ZonaClienteID int; Latitud, Longitud *float64; FechaVenta time.Time; TipoVenta *string; PrecioTotal decimal.Decimal; Vendedores []VendedorResumen }`, `type VendedorResumen struct{ Email, Nombre string }`, `type ResumenesReader interface{ Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Resumen, error) }`. `archivo_contracts_mapper.go`: `func ResumenDe(v outbound.Venta, capturadaPor string) Resumen` (`Calle` = `Direccion`).
  - `func (s *Service) Resumenes(ctx, ids) (map[uuid.UUID]archivo.Resumen, error)`; `var _ archivo.ResumenesReader = (*Service)(nil)`.

- [ ] **Step 1: Write the failing tests** (`app_test`, fakes en `fakes_test.go`):
  - `TestPlanTexto` (tabla): `(CREDITO, 150, SEMANAL, LUNES)`→`Crédito · $150 SEMANAL · LUNES`; `(CREDITO, 0, SEMANAL, LUNES)`→`Crédito · plan sin capturar`; `(CREDITO, 150, "", LUNES)`→`Crédito · plan sin capturar`; `(CONTADO, 150, "", "")`→`Contado`; `(nil, 0, "", "")`→`—`; `(CREDITO, 150.5, MENSUAL, "")` → `Crédito · $150.50 MENSUAL` (sin ` · ` colgante). Formato: entero sin decimales, con decimales a 2 — **decisión fijada aquí**.
  - `TestCapturadaPor`: con vendedor → su nombre; sin vendedores → email; vendedor con nombre vacío → email.
  - `TestObtenerVenta_NoExiste_DevuelveErrorConCodigo` (`Code == "venta_archivo_no_encontrada"`, Kind NotFound).
  - `TestObtenerImagen_ArchivoFaltanteEnDisco_404Propio`: fake store devuelve `fmt.Errorf("x: %w", outbound.ErrObjetoNoEncontrado)` → código `archivo_imagen_no_encontrada`.
  - `TestObtenerImagen_PathRaro_NoTocaStorage`: `Path="/etc/passwd"` → `archivo_imagen_no_encontrada` y el fake store **no** fue llamado.
  - `TestObtenerImagen_OtroErrorDeStorageSePropaga` (no se disfraza de 404).
  - `TestResumenes_MapeaContratoYCapturadaPor` (`Calle` = `Direccion`, `CapturadaPor` según la regla; ids vacíos → mapa vacío sin llamar al reader).
- [ ] **Step 2: Run** `go test ./internal/archivo/... -run 'PlanTexto|CapturadaPor|ObtenerVenta|ObtenerImagen|Resumenes' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** el comando. Expected: PASS.
- [ ] **Step 5: Commit** `feat(archivo): detalle, foto, plan_texto y resúmenes de ventas de Archivo`.

### Task 5: HTTP de archivo — detalle y foto

**Files:**
- Create: `internal/archivo/infra/archivohttp/routes.go`, `auth.go`, `dto.go`, `handlers.go`, `handlers_imagen.go`, `handlers_test.go`, `handlers_imagen_test.go`

**Interfaces:**
- Consume: `Service.ObtenerVenta`, `Service.ObtenerImagen`, `PlanTexto`, `CapturadaPor` (Task 4); `auth.CurrentUserFromContext`, `auth.PermVentasVer`.
- Produces:
  - `func MountRouter(r chi.Router, svc *archivoapp.Service) huma.API`: API Huma propia con `DocsPath`, `OpenAPIPath`, `SchemasPath` **vacíos** (ventas ya es dueño de `/v2/docs` y `/v2/openapi.*` en el mismo router; mismo patrón que `internal/microsip/infra/*/routes.go:26-37`), esquema bearer, operación `obtener-venta-archivo` `GET /ventas/archivo/{id}` (path `id` `format:"uuid"`), y la ruta chi cruda `GET /ventas/archivo/{id}/imagenes/{img_id}`.
  - `auth.go`: `currentUserOrError`, `requirePerm`, `mapAppError`, `writePlainError`, `writeAppError` — copia mínima de los de `venthttp/auth.go:18-60` y `handlers_imagenes_get.go:99-118` (no se importan: son de otro módulo).
  - `type ArchivoDetalleDTO` con **exactamente** los nombres JSON del contrato (tipos según R3: montos string `"0.00"`, `latitud/longitud *float64`, `tipo_venta *string`, textos `""`).
  - Foto: `img_id` cadena opaca, `^[A-Za-z0-9-]{1,64}$` (formato medido en Task 1); `Content-Type` = `Imagen.Mime` (los archivos copiados no tienen sidecar `.meta`); `Content-Length` = `Objeto.SizeBytes`; `ETag` = `"<img_id>"`; `Cache-Control: private, max-age=31536000, immutable`.

- [ ] **Step 1: Write the failing tests** (router de prueba con el usuario plantado como en `venthttp/handlers_test.go:188-237`; fakes de `Reader`/`ImagenStore`):
  - `TestObtenerVentaArchivo_OK_ContratoCompleto` (JSON con todas las claves del contrato, `plan_texto`, `capturada_por`, `fecha_venta` RFC3339 UTC, montos como string, `imagenes[0]` = `{id, mime, fecha_subida}` **sin** `path`), `…_TipoVentaNull_ProduceNull`, `…_NoExiste_404ConCodigo`, `…_SinPermisoVer_403`, `…_NoAutenticado_401`, `…_IdNoUuid_422`.
  - `TestObtenerImagenArchivo_OK` (200, bytes, `Content-Type: image/jpeg`, `ETag`, `Cache-Control`), `…_304ConIfNoneMatch`, `…_ArchivoFaltanteEnDisco_404ArchivoImagenNoEncontrada`, `…_VentaNoExiste_404VentaArchivoNoEncontrada`, `…_ImagenDeOtraVenta_404`, `…_SinPermiso_403`, `…_NoAutenticado_401`, `…_ImgIdConTraversal_NoTocaStorage` (`img_id=..%2F..%2Fx` → 400/404 y store no llamado).
- [ ] **Step 2: Run** `go test ./internal/archivo/infra/archivohttp -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** el comando. Expected: PASS.
- [ ] **Step 5: Commit** `feat(archivo): rutas de detalle y fotos de ventas de Archivo (solo lectura)`.

### Task 6: Plataforma Meilisearch — highlight/crop y analizador de coincidencias

**Files:**
- Create: `internal/platform/meilisearch/highlight.go`, `internal/platform/meilisearch/highlight_test.go`
- Modify: `internal/platform/meilisearch/client.go` (`SearchParams`: `AttributesToHighlight, AttributesToCrop []string`, `HighlightPreTag, HighlightPostTag, CropMarker string`, `CropLength int64`), `internal/platform/meilisearch/real.go` (pasarlos a `meili.SearchRequest`)
- Test: `real_test.go`, `integration_test.go`

**Interfaces:**
- Consume: `meili.SearchRequest` (`AttributesToHighlight`, `HighlightPreTag`, `HighlightPostTag`, `AttributesToCrop`, `CropLength`, `CropMarker` — verificados en `v0.36.3`). `ShowRankingScoreDetails` **no** se agrega (R6: aprox. se decide por texto, spec §5.4-3).
- Produces (genérico, nombres en inglés, sin vocabulario de ventas):
  - `const HighlightPreTag = ""`, `HighlightPostTag = ""`, `DefaultCropMarker = "…"`.
  - `type Segment struct{ Text string; Match bool }`.
  - `func ParseHighlighted(formatted, cropMarker string) (segs []Segment, cropped bool)` — parte por los marcadores; `cropMarker` al inicio o fin ⇒ `cropped=true` (el marcador queda dentro de un segmento `Match:false`); sin segmentos de texto vacío; marcadores desbalanceados se ignoran sin pánico; el resto (incluido `<b>`, `&amp;`, comillas) se devuelve **literal**.
  - `func StripHighlightTags(s string) string` — quita U+E000/U+E001 (se aplica a todo texto **antes** de indexar; Tasks 7 y 9).
  - `type ApproxMatch struct{ Typed, Found string }`; `func ClassifyApprox(query string, segs []Segment) (approx bool, first ApproxMatch)` — normaliza (NFD, quita marcas combinantes, minúsculas); palabras buscadas = `strings.Fields` de la consulta normalizada; palabras marcadas = segmentos `Match:true`; una marcada es **exacta** si es igual a una buscada o empieza con ella; si no, aproximada y su pareja es la buscada de menor distancia de Levenshtein; `first` = la primera aproximada, con `Typed` tal como se tecleó y `Found` tal como está en el texto.

- [ ] **Step 1: Write the failing tests:**
  - `TestParseHighlighted`: `"JOSÉ LUIS GARCÍA RAMOS"` → `[{JOSÉ LUIS ,false},{GARCÍA,true},{ RAMOS,false}]`; marcador al inicio y al final (sin segmentos vacíos); `"…Comedor 6 sillas…"` → `cropped=true`; marcador sin cierre → no panic y texto conservado; `"a <b>x</b> & \"y\""` sin marcadores → un segmento `Match:false` idéntico.
  - `TestStripHighlightTags` (`"abc"` → `"abc"`; sin marcadores → idéntico).
  - `TestClassifyApprox` (**tabla prefijo-vs-typo, spec §5.4-3**):

    | consulta | marcada | approx | first |
    |---|---|---|---|
    | `gar` | `GARCÍA` | false | — |
    | `garcia` | `GARCÍA` | false | — |
    | `GARCIA` | `García` | false | — |
    | `garcia` | `Gracia` | true | `{garcia, Gracia}` |
    | `comedor` | `Comedor` | false | — |
    | `comdor` | `Comedor` | true | `{comdor, Comedor}` |
    | `jose luis` | `JOSÉ` + `LUIS` | false | — |
    | `jose lis` | `JOSÉ` + `LUIS` | true | `{lis, LUIS}` |
    | `238123` | `2381234567` | false | — |
    | `  garcia  ` | `Gracia` | true | `{garcia, Gracia}` |
  - `TestSearchParams_PasaHighlightYCropAlSDK` (`httptest.Server` captura el JSON del `POST /indexes/x/search`: `highlightPreTag==""`, `highlightPostTag==""`, `attributesToHighlight`/`attributesToCrop` presentes, `cropLength==8`) y `TestSearchParams_CeroValorNoAgregaCamposNuevos` (sin los campos nuevos el JSON no trae `attributesToHighlight`: no cambia nada para `clientes`).
  - Integration (Meili vivo, patrón de `integration_test.go`): `TestIntegration_Search_DevuelveFormattedConMarcadores` indexa `{id, nombre_cliente:"JOSÉ LUIS GARCÍA"}`, busca `garcia`, assert `hit["_formatted"]["nombre_cliente"]` contiene `"GARCÍA"` (**control positivo** de que el marcador privado sobrevive el viaje).
- [ ] **Step 2: Run** `go test ./internal/platform/meilisearch -run 'ParseHighlighted|StripHighlight|ClassifyApprox|SearchParams|Formatted' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** el comando + `go test ./internal/clientes/... -short` (no-regresión). Expected: PASS. Mutación: cambiar `HasPrefix` por `==` debe poner roja la fila `gar`/`GARCÍA`.
- [ ] **Step 5: Commit** `feat(meilisearch): highlight/crop y analizador genérico de coincidencias`.

### Task 7: Indexador de Archivo (escritor, documentos y trabajador)

**Files:**
- Create: `internal/archivo/app/indice.go`, `internal/archivo/app/indexador_worker.go`, `internal/archivo/app/indice_test.go`, `internal/archivo/app/indexador_worker_test.go`, `internal/archivo/infra/archivosearch/indice.go`, `internal/archivo/infra/archivosearch/indice_test.go`
- Modify: `internal/archivo/app/service.go` (`WithIndice(outbound.Indice) *Service`)

**Interfaces:**
- Consume: `outbound.Reader.ListarParaIndice`, `outbound.Indice`, `outbound.DocumentoIndice` (Task 2); `platformmeili.Client`, `platformmeili.IndexConfig`, `platformmeili.StripHighlightTags` (Task 6).
- Produces:
  - `func DocumentoDe(v outbound.Venta) outbound.DocumentoIndice`: `Direccion` = `Direccion NumeroExterior Colonia Poblacion Ciudad` (partes no vacías unidas por espacio); `Articulos` = nombres de artículos y combos unidos por `" · "`; `TipoVenta` `""` si nil; `VendedorEmails` = `CapturadoPorEmail` + emails de `Vendedores` (sin vacíos ni duplicados, minúsculas, nunca nil); `ZonaClienteID`, `FechaVenta`, `PrecioTotal` tal cual.
  - `func (s *Service) IndexarArchivo(ctx) (int, error)`: keyset `indexarPageSize = 500` sobre `ListarParaIndice`, `Upsert` por página; devuelve el total; sin índice (`s.indice == nil`) → `(0, nil)`; un error devuelve el total parcial.
  - `IndexadorArchivo` (Start/Stop idempotentes, `lifecycle.Hooks`), con el mismo diseño que `internal/ventas/app/ventas_reconcile_worker.go` (warm-up inmediato, ticker, `context.WithoutCancel`, error = warning y sigue): `NewIndexadorArchivo(svc *Service, cfg IndexadorConfig{Interval}, logger)`.
  - `archivosearch`: `func NewIndice(client platformmeili.Client, cfg platformmeili.IndexConfig) *Indice`; `Upsert` aplica `EnsureIndex(cfg)` **una vez por proceso** (mismo patrón `ensureIndexOnce` de `ventsearch/index.go`; reintenta si falló) y luego `UpsertDocs(cfg.UID, []Documento)`; `type Documento` con tags JSON **idénticos** a `ventsearch.VentaDoc` (`id, nombre_cliente, telefono, direccion, folio, vendedor, articulos, origen, tipo_venta, situacion, sincronizacion, zona_cliente_id, vendedor_emails, cliente_id, estado, fecha_venta_ts,omitempty, precio_total, created_at_ts,omitempty, precio_total_str, fecha_venta, created_at`); mapeo: `origen:"archivo"`, `folio/vendedor/situacion/sincronizacion/estado:""`, `cliente_id:0`, `created_at` = fecha de venta, `precio_total_str` = `StringFixed(2)`, textos pasados por `StripHighlightTags`. La igualdad de claves con `VentaDoc` la fija la Task 13 (aquí no se puede importar `ventsearch`: depguard).
- [ ] **Step 1: Write the failing tests:**
  - `TestDocumentoDe_CamposDeFiltroYBusqueda` (assert exacto de cada campo; `VendedorEmails` deduplicado y en minúsculas; `TipoVenta` nil → `""`).
  - `TestIndexarArchivo_PaginaYSubeTodo` (fake reader con 3 filas en 2 páginas → el fake índice recibe 3 docs; total 3); `TestIndexarArchivo_SinIndice_NoOp`; `TestIndexarArchivo_ErrorLeyendo_DevuelveTotalParcial`.
  - `TestIndexadorArchivo_WarmUpYStopIdempotente` (patrón de las pruebas del trabajador de ventas).
  - `archivosearch`: `TestIndice_EnsureUnaVezYLuegoUpsert` (orden `ensure`→`upsert`, segundo `Upsert` sin `ensure`), `TestIndice_ReintentaEnsureTrasFallo`, `TestIndice_DocumentoWire` (JSON exacto de un documento: `origen=="archivo"`, `situacion==""`, `vendedor_emails` arreglo nunca null), `TestIndice_QuitaMarcadoresPrivados` (R6), `TestIndice_NuncaBorra` (el fake cliente cuenta `DeleteDocs`: tras varios `Upsert`, 0; control positivo: el contador sube si se llama `DeleteDocs` directamente sobre el fake).
- [ ] **Step 2: Run** `go test ./internal/archivo/... -run 'DocumentoDe|IndexarArchivo|IndexadorArchivo|Indice_' -v`. Expected: FAIL (R8: todas rojas antes de implementar).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** el comando. Expected: PASS.
- [ ] **Step 5: Commit** `feat(archivo): indexador periódico de ventas de Archivo en el índice de ventas`.

### Task 8: Wiring de archivo en `cmd/api` (detalle y fotos)

**Files:**
- Create: `cmd/api/archivo_wiring.go`, `cmd/api/archivo_wiring_test.go`, `cmd/api/archivo_rutas_test.go`
- Modify: `cmd/api/main.go` (fx.Provide), `cmd/api/server.go` (`provideRootHandler` recibe `archivoSvc *archivoapp.Service` y monta `archivohttp.MountRouter` en un `r.Group` con `skipAuthForPublicDocs(authn.Handler)`, sin idempotencia ni captura — es solo GET; mismo bloque que microsip, `server.go:271-278`), `cmd/api/fx_graph_test.go` si la prueba de grafo lo exige. **No** tocar `cmd/api/failedintent_wiring.go` (vedado). La captura de intentos fallidos no aplica: solo POST/PATCH/PUT (`internal/platform/failedintent/failedintent.go:461-462`).

**Interfaces:**
- Produces: `provideArchivoReader(p *firebird.Pool) archivooutbound.Reader` (`archivofb.NewRepo`); `archivoStorageAdapter{inner ventasoutbound.StorageProvider}` que satisface `archivooutbound.ImagenStore` (mismo patrón que `cobranzaStorageAdapter`, `cobranza_wiring.go:183-210`): traduce `apperror` con `Code=="storage_object_not_found"` (`ventas/infra/storage/filesystem.go:143`) a `archivooutbound.ErrObjetoNoEncontrado`, y descarta `ContentType`; `provideArchivoService(reader, store) *archivoapp.Service`.

- [ ] **Step 1: Write the failing tests:**
  - `TestArchivoStorageAdapter_NoEncontradoSeTraduce` (con `storage.NewFilesystemProvider(t.TempDir())`: clave inexistente → `errors.Is(err, archivooutbound.ErrObjetoNoEncontrado)`; control positivo: un archivo escrito a mano en `<tmp>/archivo/x.jpg` **sin** sidecar `.meta` se lee con sus bytes y su tamaño).
  - `TestArchivoStorageAdapter_OtroErrorNoSeDisfraza`.
  - `TestRutas_ArchivoNoLaCapturaObtenerVenta` (monta `venthttp.MountRouter` y `archivohttp.MountRouter` en el mismo router `/v2` como `server.go`, con usuario plantado: `GET /v2/ventas/archivo/<uuid>` responde el handler de archivo (404 `venta_archivo_no_encontrada` con reader vacío), **no** 404/422 de ventas; control positivo: `GET /v2/ventas/<uuid>` sigue llegando a ventas; `GET /v2/ventas/archivo/<uuid>/imagenes/x` llega a archivo). Si armar un `ventasapp.Service` real en `cmd/api` exige demasiados fakes, vale registrar en el mismo router una operación Huma `GET /ventas/{id}` (`format:"uuid"`) que marque si fue llamada: lo que se prueba es el enrutamiento chi, no ventas.
  - `TestRutas_DocsSiguenSiendoDeVentas` (`GET /v2/openapi.yaml` 200 y no hay pánico de ruta duplicada al montar ambos).
- [ ] **Step 2: Run** `go test ./cmd/api -run 'ArchivoStorage|Rutas_' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** providers, adaptador y montaje.
- [ ] **Step 4: Run** el comando + `go build ./cmd/api` + `go test ./cmd/api -short`. Expected: PASS / build limpio.
- [ ] **Step 5: Commit** `feat(archivo): wiring de detalle y fotos de Archivo en cmd/api`.

> **Compuerta de la lista.** Antes de la Task 9: enmienda en `main`, rama rebaseada, `bash scripts/guardia-aislamiento.sh --rango main...HEAD` en verde (ver Global Constraints). Sin eso, detenerse.

### Task 9: Índice de ventas — `origen`, `articulos`, settings *(vedado: 5 rutas)*

**Files:**
- Modify: `internal/ventas/ports/outbound/search_index.go` (en `VentaSearchDoc`: `Origen string`, `Articulos string`), `internal/ventas/infra/ventsearch/document.go` (`VentaDoc.Origen string json:"origen"`, `VentaDoc.Articulos string json:"articulos"`; `searchableAttributes = nombre_cliente, telefono, folio, direccion, articulos`; `"origen"` en `filterableAttributes`), `internal/ventas/infra/ventsearch/index.go` (`mapDoc` copia los dos campos; `Origen` vacío ⇒ `"app"`; textos buscables pasados por `platformmeili.StripHighlightTags`), `internal/ventas/app/venta_search_doc.go` (`Origen:"app"`; `Articulos` = `Producto.Articulo()` de `v.Productos()` + `Combo.Nombre()` de `v.Combos()` unidos por `" · "` — accesores verificados: `domain/producto.go:150`, `domain/combo.go:123`; helper exportado `func TotalVaEnContado(tipoVenta string) bool` usado por `precioTotalDe` y, en Task 12, por el mapeo del item de Archivo — R8)
- Test: `internal/ventas/infra/ventsearch/document_test.go`, `internal/ventas/infra/ventsearch/index_test.go`, `internal/ventas/app/buscar_ventas_test.go` (las pruebas de `VentaToSearchDoc` nuevas van aquí, mismo paquete `app_test`, para no tocar `venta_search_doc_test.go`)

- [ ] **Step 1: Write the failing tests:**
  - `document_test.go`: reescribir `TestDefaultIndexConfig_SearchableAttributes` a `assert.Equal(t, []string{"nombre_cliente","telefono","folio","direccion","articulos"}, cfg.SearchableAttributes)` (orden incluido; **solo** esta prueba fijaba `vendedor` buscable); `TestDefaultIndexConfig_OrigenEsFiltrable`; `TestMapDoc_OrigenVacioSeVuelveApp`; `TestMapDoc_CopiaArticulosYOrigen`; `TestMapDoc_QuitaMarcadoresPrivadosDeLosTextos` (R6).
  - `index_test.go`: `TestReconciliar_NuncaBorraDocsDeArchivo` (**spec §5.2**): con el `recorder` existente, `Reconciliar` con docs solo de app → `len(deleteCalls)==0`. Control positivo: `Eliminar(ctx,id)` sobre el mismo recorder sí registra una llamada. Es prueba de **fijación** (el código actual ya no borra): pasa desde el inicio y así se dice; su rojo se demuestra en Task 16 Step 4(e).
  - `buscar_ventas_test.go`: `TestVentaToSearchDoc_IncluyeArticulosYOrigenApp`; `TestTotalVaEnContado` (`CONTADO`→true, `CREDITO`/`""`→false).
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/ventsearch ./internal/ventas/app -run 'DefaultIndexConfig|MapDoc|NuncaBorra|IncluyeArticulos|TotalVaEnContado' -v`. Expected: FAIL (salvo la fijación, dicha arriba).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** el comando y `go test ./internal/ventas/... -short`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): índice con origen y artículos; vendedor deja de ser buscable`.

### Task 10: `Buscar` — origen, coincidencias, conteos *(vedado: 3 rutas)*

**Files:**
- Modify: `internal/ventas/ports/outbound/search_index.go` (`VentasSearchQuery.Origen string` ("" = todas); en `VentasSearchResultado` se **conserva** `IDs` (orden Meili, ambos orígenes — así `live_integration_test.go` y las pruebas viejas de `index_test.go` no cambian) y se agregan `Hits []VentaSearchHit` (paralelo a `IDs`: `Hits[i].ID == IDs[i]`) y `ConteoOrigen *ConteoOrigen`; tipos `VentaSearchHit{ID uuid.UUID; Origen string; Coincidencias []Coincidencia; AproximadaDetalle *string}`, `Coincidencia{Campo string; Segmentos []Segmento; Aproximada, Recortado bool}`, `Segmento{Texto string; Coincide bool}`, `ConteoOrigen{App, Archivo int}`), `internal/ventas/infra/ventsearch/search_query.go`
- Test: `internal/ventas/infra/ventsearch/index_test.go` (extender el `recorder` para registrar **todas** las llamadas a `Search` y responder por llamada)

**Interfaces:**
- Consume: `platformmeili.ParseHighlighted`, `ClassifyApprox`, `HighlightPreTag/PostTag`, `DefaultCropMarker`, `SearchParams` ampliado (Task 6).
- Produces — reglas de `buildFilter` y `Buscar` (cada una con prueba):
  - `Origen=="archivo"` añade `origen = "archivo"`; `Origen=="app"` añade `origen != "archivo"` (R4).
  - Si `Situacion`, `Sincronizacion`, `Estado` o `ClienteID` están puestos y `Origen != "archivo"`, se añade `origen != "archivo"` (Archivo excluido por contrato). Con `Origen=="archivo"` + alguno de esos filtros el resultado es vacío (lo garantiza la cláusula del filtro mismo).
  - La guardia `situacion != "cancelada"` no cambia.
  - **Conteos (R4):** **siempre** una petición aparte `Limit:0, Facets:["origen"]` con el **mismo filtro menos la cláusula de `origen`**; la búsqueda principal **nunca** pide facetas. `ConteoOrigen{App: dist["app"], Archivo: dist["archivo"]}`. Si esa petición falla, `ConteoOrigen=nil` + `slog.WarnContext`, y la búsqueda sigue.
  - Con `Q != ""` la principal pide `AttributesToHighlight=[nombre_cliente, telefono, folio, direccion, articulos]`, marcadores de plataforma, `AttributesToCrop=[direccion, articulos]`, `CropLength=8`, `CropMarker=DefaultCropMarker`; cada hit trae `Coincidencias` (solo campos con algún segmento `Coincide`, en el orden de `searchableAttributes`; `campoPublico`: `nombre_cliente→cliente`, los demás igual) y `AproximadaDetalle` = `Escribiste “<Typed>” · se encontró “<Found>”` de la primera aproximada. Con `Q==""` no pide highlight y `Coincidencias=[]` (no nil). `Origen` del hit = campo `origen` del documento, `""` ⇒ `"app"`.

- [ ] **Step 1: Write the failing tests** (`index_test.go`):
  - `TestBuildFilter_Origen` (vía `BuildFilterForTest`): `{Origen:"archivo"}`→contiene `origen = "archivo"`; `{Origen:"app"}`→`origen != "archivo"`; `{Situacion:"revisada"}`→`origen != "archivo"`; `{Situacion:"revisada", Origen:"archivo"}`→**no** contiene `origen != "archivo"` y sí `situacion = "revisada"`; `{ClienteID:5}`→`origen != "archivo"`; sin filtros→sin `origen`.
  - `TestBuscar_ConteosSiempreEnPeticionAparte` (2 llamadas; la de conteos: `Limit==0`, `Facets==["origen"]`, filtro sin cláusula de `origen` y **con** `tipo_venta = "CREDITO"` si venía; la principal sin `Facets`).
  - `TestBuscar_PeticionDeConteosFalla_NoRompeLaBusqueda` (→ `ConteoOrigen==nil`, hits devueltos).
  - `TestBuscar_HitsLlevanOrigenYCoincidencias` (hit canned con `_formatted` → `Coincidencias[0].Campo=="cliente"`, segmentos esperados, `Aproximada` false; query `garcia` vs `Gracia` → `*AproximadaDetalle == "Escribiste “garcia” · se encontró “Gracia”"`); `TestBuscar_HitsParalelosAIDs`.
  - `TestBuscar_SinQ_CoincidenciasVaciasNoNil`; `TestBuscar_PeticionConQ_PideHighlightConMarcadoresPrivados`; `TestBuscar_DocSinOrigenEsApp`.
  - La prueba viva de mezcla y conteos se escribe en `cmd/api` (Task 13), donde se pueden indexar documentos de los dos escritores; aquí no se toca `live_integration_test.go`.
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/ventsearch -run 'BuildFilter_Origen|Buscar_' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** en `search_query.go`.
- [ ] **Step 4: Run** el comando y `go test ./internal/ventas/... -short`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): Buscar devuelve origen, coincidencias y conteos por origen`.

### Task 11: `BuscarVentas` mezcla origen app + archivo *(vedado: 4 rutas)*

**Files:**
- Modify: `internal/ventas/ports/outbound/search_index.go` (puerto `ArchivoResumenReader` y su modelo, ver abajo — vive aquí para no crear archivos nuevos en ventas), `internal/ventas/app/service.go` (campo `archivo outbound.ArchivoResumenReader` y `WithArchivoResumenes`), `internal/ventas/app/buscar_ventas.go`
- Test: `internal/ventas/app/buscar_ventas_test.go` (el fake del lector de resúmenes se define en este archivo; `fakes_test.go` no cambia porque `VentasSearchResultado` conserva su forma compatible)

**Interfaces:**
- Produces:
  - `type ArchivoResumen struct { ID uuid.UUID; NombreCliente, Telefono, Calle, NumeroExterior, Colonia, Poblacion, Ciudad, CapturadaPor string; ZonaClienteID int; Latitud, Longitud *float64; FechaVenta time.Time; TipoVenta *string; PrecioTotal decimal.Decimal; Vendedores []ArchivoVendedor }`, `type ArchivoVendedor struct{ Email, Nombre string }`, `type ArchivoResumenReader interface{ Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ArchivoResumen, error) }` (sin imports de `internal/archivo`: lo traduce `cmd/api`, Task 13).
  - `const ( OrigenTodas = "todas"; OrigenApp = "app"; OrigenArchivo = "archivo" )`, `var ErrVentaOrigenInvalido = apperror.NewValidation("venta_origen_invalido", "origen no válido")`.
  - `BuscarVentasInput.Origen string` (vacío = todas; fuera del enum → `ErrVentaOrigenInvalido`).
  - `type ResultadoVenta struct { Origen string; Venta *domain.Venta; Archivo *outbound.ArchivoResumen; Coincidencias []outbound.Coincidencia; AproximadaDetalle *string }`, `type BuscarVentasResultado struct { Items []ResultadoVenta; NextCursor string; ConteoOrigen *outbound.ConteoOrigen }`.
  - **Cambio de firma:** `func (s *Service) BuscarVentas(ctx, in BuscarVentasInput) (BuscarVentasResultado, error)`. Consumidores (enumerados con `grep -rln "BuscarVentas(" internal cmd`, 2026-11-19): `internal/ventas/infra/venthttp/handlers_ventas.go` y `internal/ventas/app/buscar_ventas_test.go` (19 llamadas). `ListarVentas` (Firebird) no cambia de firma.
  - Ruta Firebird (sin índice): origen `app`/`todas` → items `Origen:"app"`, `Coincidencias:[]`; origen `archivo` → página vacía sin error; `ConteoOrigen==nil`.
  - Ruta Meili: hidrata app con `FindByIDs` y archivo con `s.archivo.Resumenes` (si `s.archivo==nil`, los hits de archivo se tratan como huérfanos), reordena por el orden de `Hits`, **descarta** ids sin fila y no desordena el resto; `NextCursor` se sigue calculando con `len(res.IDs)`, no con los items que quedaron (`buscar_ventas.go:244`, P13).

- [ ] **Step 1: Write the failing tests:**
  - `TestBuscarVentas_OrigenInvalido` (`"x"` → `venta_origen_invalido`).
  - `TestBuscarVentas_Mezcla_PreservaOrdenDeRelevancia` (hits `[A-app, B-archivo, C-app]` → items en ese orden con `Origen` y `Archivo`/`Venta` correctos).
  - `TestBuscarVentas_IdHuerfanoDelIndiceSeDescarta` (hit sin fila en ninguno → ausente, vecinos en orden, **y** `NextCursor` igual al que daría sin descartar).
  - `TestBuscarVentas_SinLectorDeArchivo_HitsDeArchivoSeDescartan`.
  - `TestBuscarVentas_PasaOrigenYFiltrosAlIndice` (query capturada con `Origen=="archivo"` y `Situacion` intacta).
  - `TestBuscarVentas_Fallback_OrigenArchivoDevuelveVacioSinConteo`.
  - `TestBuscarVentas_ConteoOrigenSePropaga` (y `nil` cuando el índice lo devuelve nil).
  - Las 19 llamadas existentes se adaptan a `.Items[i].Venta`; las de cursor siguen verdes.
- [ ] **Step 2: Run** `go test ./internal/ventas/app -run 'BuscarVentas' -v`. Expected: FAIL (no compila).
- [ ] **Step 3: Implement** y adaptar el resto de `buscar_ventas_test.go`.
- [ ] **Step 4: Run** el comando y `go test ./internal/ventas/... -short`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): BuscarVentas devuelve ventas de app y Archivo con coincidencias`.

### Task 12: HTTP — listado (`origen`, item, `conteo_origen`) *(vedado: 3 rutas)*

**Files:**
- Modify: `internal/ventas/infra/venthttp/dto.go` (input, DTOs nuevos), `internal/ventas/infra/venthttp/handlers_ventas.go` (`ListarVentas` + mapeos `toVentaListadoItem` y `archivoToListadoItem`, en este archivo para no crear uno nuevo; `dto_mapper.go` no cambia)
- Test: `internal/ventas/infra/venthttp/handlers_test.go` (fakes de índice y de lector de resúmenes definidos aquí)

**Interfaces:**
- Consume: `BuscarVentasResultado` (Task 11), `app.TotalVaEnContado` (Task 9).
- Produces: `ListarVentasInput.Origen string` con `query:"origen" enum:"todas,app,archivo" default:"todas"`; `CoincidenciaDTO{Campo string json:"campo"; Segmentos []SegmentoDTO json:"segmentos"; Aproximada bool json:"aproximada"; Recortado bool json:"recortado"}`, `SegmentoDTO{Texto string json:"texto"; Coincide bool json:"coincide"}`, `ConteoOrigenDTO{App *int json:"app"; Archivo *int json:"archivo"}` (sin `omitempty`), `VentaListadoItemDTO` (embebe `VentaDTO` y **sombrea** `Situacion`, `Sincronizacion`, `MicrosipFolio`, `Estado`, `TipoVenta` como `*string` sin `omitempty`; añade `Origen string json:"origen" enum:"app,archivo"`, `Coincidencias []CoincidenciaDTO`, `AproximadaDetalle *string json:"aproximada_detalle"`, `PrecioTotal string json:"precio_total"`), `ListarVentasOutput.Body` pasa a `ListarVentasResponse{Items []VentaListadoItemDTO json:"items"; NextCursor string json:"next_cursor,omitempty"; ConteoOrigen ConteoOrigenDTO json:"conteo_origen"}`. `ListResponse[T]` se **conserva** (lo usan las pruebas e2e para decodificar; el JSON nuevo es compatible).
  - Item de Archivo (R1, R2): `cliente.nombre/telefono`; `direccion.calle`=`Calle`, `numero_exterior`, `colonia`, `poblacion`, `ciudad`, `gps` desde lat/long; `fecha_venta` RFC3339 UTC; vendedores por nombre; `created_by_nombre = CapturadaPor`; `created_by`/`updated_by` UUID nil; `version 0`; listas vacías `[]`; montos: total en `contado` si `TotalVaEnContado(tipo)`, si no en `anual`, las otras `"0.00"`; `precio_total` = `PrecioTotal.StringFixed(2)`; `situacion/sincronizacion/microsip_folio/estado` null; `tipo_venta` null si NULL.
  - **Riesgo medido-antes-de-fiarse:** el sombreado de campos embebidos bajo Huma/encoding-json se comprueba con la prueba de esquema; si Huma duplica el campo o no lo marca `nullable`, plan B: struct plano `VentaListadoItemDTO` (copiando los campos de `VentaDTO`) — se decide en este paso con el resultado.
- Enganche a `ListarVentas`: `NombresDeZonas`, `NombresDeUsuarios`, `Fases` se llaman una vez por página y **solo con las ventas de app** (nada de fases para Archivo).

- [ ] **Step 1: Write the failing tests** (`handlers_test.go`):
  - `TestListarVentas_ItemApp_TraeOrigenAppYCoincidenciasArregloVacio` (`origen:"app"`, `coincidencias:[]`, `aproximada_detalle:null`, `situacion` string, `precio_total` presente).
  - `TestListarVentas_ItemArchivo_CamposNullYLlenos` (`origen:"archivo"`, `situacion/sincronizacion/microsip_folio/estado:null`, `cliente.nombre`, `cliente.telefono`, `direccion.calle/numero_exterior/colonia/poblacion/ciudad`, `gps`, `fecha_venta`, `tipo_venta`, `montos.anual=="1234.00"` en crédito y `montos.contado=="1234.00"` en contado, `precio_total=="1234.00"`, `vendedores[0].nombre`, `created_by_nombre`).
  - `TestListarVentas_ConteoOrigen_NullSinMeili` (`{"app":null,"archivo":null}`) y `…_ConConteos` (`{"app":3,"archivo":7}`).
  - `TestListarVentas_CoincidenciaSerializaSegmentos` (JSON exacto del ejemplo del spec §5.2).
  - `TestListarVentas_OrigenInvalido_422` (Huma rechaza `origen=x`).
  - `TestListarVentas_OrigenLlegaAlIndice` (`origen=archivo` en la URL → la query que recibe el fake índice trae `Origen=="archivo"`; cubre `buildBuscarVentasInput` sin tocar `build_buscar_ventas_input_test.go`).
  - `TestOpenAPI_ListarVentas_EsquemaDelItem` (`situacion` una sola vez y nullable en el item; `origen` con `enum [app, archivo]`).
  - `TestListarVentas_PermisoListarSigueExigido` (403 sin `PermVentasListar`).
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/venthttp -run 'ListarVentas|OpenAPI_Listar' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.** Actualizar la descripción de `listar-ventas` y el `doc` de `search` ("nombre, teléfono, folio, dirección, artículos"; vendedor ya no).
- [ ] **Step 4: Run** el comando y `go test ./internal/ventas/infra/venthttp -short`. Expected: PASS (el cliente Android no usa el listado — spec §5.4-7).
- [ ] **Step 5: Commit** `feat(ventas): listado con origen, coincidencias y conteo_origen`.

### Task 13: Wiring final — resúmenes, indexador y pruebas de composición

**Files:**
- Modify: `cmd/api/archivo_wiring.go`, `cmd/api/ventas_wiring.go` (`provideVentasService` recibe `ventasoutbound.ArchivoResumenReader` y llama `WithArchivoResumenes`), `cmd/api/main.go` (providers + `fx.Invoke` del trabajador), `cmd/api/fx_graph_test.go` si aplica
- Create: `cmd/api/archivo_indice_test.go`, `cmd/api/archivo_indice_integration_test.go`; extender `cmd/api/archivo_wiring_test.go`

**Interfaces:**
- Produces: `ventasArchivoAdapter{inner archivo.ResumenesReader}` que satisface `ventasoutbound.ArchivoResumenReader` (traducción campo a campo; mismo patrón que `ventasInventarioAdapter`, `inventario_wiring.go:80-120`); `provideArchivoIndice(client platformmeili.Client, cfg *config.Config) archivooutbound.Indice` → `archivosearch.NewIndice(client, ventsearch.DefaultIndexConfig(cfg.Meilisearch.VentasIndexName))`, y **nil literal** si Meilisearch no está configurado (mismo criterio que `provideVentasSearchIndex`, `ventas_wiring.go:241-257`); `provideArchivoIndexador` + `registerArchivoIndexadorLifecycle` (`lifecycle.Append(lc, "archivo-indexador", w)`, intervalo `cfg.Meilisearch.SyncInterval`).

- [ ] **Step 1: Write the failing tests:**
  - `TestVentasArchivoAdapter_TraduceCadaCampo` (todos los campos, incluidos punteros nil y vendedores vacíos).
  - `TestDocumentoArchivo_MismasClavesQueVentaDoc` (`archivo_indice_test.go`; Review Focus 6): por reflexión, el conjunto de tags `json` (con opciones como `omitempty`) de `archivosearch.Documento` es **igual** al de `ventsearch.VentaDoc`. Control positivo: la misma función de comparación aplicada a un struct con una clave de más reporta la diferencia.
  - `TestIndiceArchivo_UsaLaConfigDeVentas` (el `IndexConfig` que llega al `EnsureIndex` del fake es `ventsearch.DefaultIndexConfig(cfg.Meilisearch.VentasIndexName)` completo, incluido `origen` filtrable).
  - `TestProvideArchivoIndice_SinMeili_EsNil`.
  - Integración viva (`archivo_indice_integration_test.go`, skip sin Meili, patrón de `ventsearch/live_integration_test.go`; índice con UID único por corrida y borrado al final con error verificado): indexa 2 docs de app (`situacion:"revisada"`) con `ventsearch` y 3 de archivo con `archivosearch`; assert: sin origen ⇒ 5 ids, conteo `{2,3}`; `Situacion:"revisada"` ⇒ solo los 2 de app y `ConteoOrigen{2,0}` (**control positivo**: sin ese filtro aparecen los 3 de Archivo); `Origen:"archivo"` ⇒ 3 ids y conteo `{2,3}`; búsqueda `garcia` sobre un doc de archivo `JOSÉ LUIS GARCÍA` ⇒ `Coincidencias[0].Campo=="cliente"`; tras `ventsearch.Reconciliar` con solo docs de app, los 3 de archivo **siguen** en el índice.
- [ ] **Step 2: Run** `go test ./cmd/api -run 'VentasArchivoAdapter|DocumentoArchivo|IndiceArchivo|ProvideArchivoIndice|Integration_Archivo' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** el comando, `go build ./cmd/api` y `go test ./cmd/api -short`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(archivo): el listado de ventas recibe Archivo e indexador en marcha`.

### Task 14: Script de copia de fotos y verificación (para una persona en el servidor)

**Files:**
- Create: `scripts/ops/copiar-fotos-archivo.ps1`, `scripts/ops/verificar-fotos-archivo.ps1`, `scripts/medicion/archivo-fotos-img-path.sql`, `scripts/archivo-fotos_test.sh`

**Interfaces:**
- Produces:
  - `copiar-fotos-archivo.ps1 -Origen <carpeta uploads\ventas-locales de Node> -Destino <STORAGE_DIR\archivo> [-SoloSimular]`: `robocopy $Origen $Destino /E /COPY:DAT /XO /R:2 /W:2 /NP /LOG+:<archivo>`; **prohibido** `/MIR`, `/PURGE`, `/MOVE`, `/MOV`; con `-SoloSimular` agrega `/L`; código de salida de robocopy ≥ 8 → falla, < 8 → éxito; imprime totales y `Get-ChildItem` del destino. No toca el origen.
  - `archivo-fotos-img-path.sql` (solo `SELECT`, para el `.bat` de consultas de solo lectura de producción — `docs/ops/despliegue-produccion.md` y la trampa `CAST` de isql): `SELECT IMG_PATH FROM MSP_LOCAL_SALE_IMAGES;`, `SELECT COUNT(*) FROM MSP_LOCAL_SALE_IMAGES;`, `SELECT MAX(FECHA_VENTA), COUNT(*) FROM MSP_LOCAL_SALE;`. Sin `CAST` ni `COALESCE`.
  - `verificar-fotos-archivo.ps1 -ListaImgPath <archivo> -Destino <STORAGE_DIR\archivo>`: cuenta `IMG_PATH` con y sin archivo (misma regla que `archivooutbound.ImagenKey` — comentario que lo cite, R5), imprime totales + porcentaje + hasta 20 faltantes, sale 0 siempre, solo lectura.

- [ ] **Step 1: Write the failing test** `scripts/archivo-fotos_test.sh` (patrón de `scripts/makefile-migrate_test.sh`): (a) `grep -E '/MIR|/PURGE|/MOVE|/MOV'` sobre el `.ps1` de copia no debe acertar (control positivo: el mismo grep sobre una cadena con `/MIR` acierta); (b) el `.sql` no contiene `INSERT|UPDATE|DELETE|DROP|ALTER|CREATE|CAST|COALESCE`; (c) si hay `pwsh`: chequeo de sintaxis y corrida de `verificar-fotos-archivo.ps1` contra un directorio temporal de 3 archivos con una lista de 4 rutas ⇒ `con archivo: 3`, `sin archivo: 1`; sin `pwsh`, (c) queda SKIP y se dice que **no se ejecutó**.
- [ ] **Step 2: Run** `bash scripts/archivo-fotos_test.sh`. Expected: FAIL.
- [ ] **Step 3: Implement** los tres archivos.
- [ ] **Step 4: Run** el mismo comando. Expected: PASS (o SKIP explícito en (c)). El `.ps1` de copia **no se ejecuta contra ningún servidor** en este plan.
- [ ] **Step 5: Commit** `feat(ops): scripts de copia y verificación de fotos de Archivo`.

### Task 15: Evidencia y checklist de despliegue (sin desplegar)

**Files:**
- Modify (solo si aplica): `docs/evidencia/ventas.md`
- Modify: `docs/ops/despliegue-produccion.md` (sección corta "Ventas de Archivo: antes de publicar", solo checklist con enlaces a los scripts de Task 14)

- [ ] **Step 1: Evidencia.** Este cambio **no** mueve dinero (`MSP_LOCAL_SALE*` es consulta; spec §2). Barrido que lo sostiene, con salida pegada en el commit: `grep -rn "MSP_LOCAL_SALE" internal cmd --include='*.go'` debe listar solo `internal/archivo/infra/archivofb/*` (y pruebas); `grep -rn "internal/archivo" internal --include='*.go' | grep -v "^internal/archivo/"` debe salir vacío (control positivo: el mismo grep sin el `grep -v` lista los archivos del módulo); la regla depguard `archivo-sin-dinero` (Task 2) y `TestRepo_SoloLeeLocalSale` (Task 3) fijan el resto. Resultado esperado: **no se registra E-VEN-nnn**. Si aparece una afirmación que sí toque dinero, **detener**, registrarla en `docs/evidencia/ventas.md` con id correlativo y nivel, citarla desde código/prueba/commit (CLAUDE.md §8) y pasar las dos compuertas con agente independiente.
- [ ] **Step 2: Checklist de despliegue** (texto): (1) la enmienda de `scripts/guardia-aislamiento.lista` ya está en `main`; (2) el dueño localiza la carpeta `uploads\ventas-locales` de Node; (3) corre el `.sql` de solo lectura y anota `COUNT(*)` de `MSP_LOCAL_SALE` e `_IMAGES`, `MAX(FECHA_VENTA)` y la presencia de `MONTO_CONTADO` (riesgos §6.1–6.6); (4) `copiar-fotos-archivo.ps1 -SoloSimular` y luego sin él; (5) `verificar-fotos-archivo.ps1` y decide si el faltante es aceptable **antes** de publicar; (6) espacio en disco del destino; (7) `docs/ops/despliegue-produccion.md` §1–§11 sin cambios; **ventana tras el arranque (R4):** hasta que el primer tick aplique los settings nuevos (`origen` filtrable) el listado con filtros de situación puede responder error unos segundos/minutos y `conteo_origen` sale `null`; el primer tick reindexa por el cambio de settings (tarda más; esperado); (8) `POST /v2/ventas/_search/refresh` ya no refresca el Archivo (Desviación 2): el indexador de Archivo corre solo, cada `MEILISEARCH_SYNC_INTERVAL`; (9) el escritorio se publica **después** del API. Despliegue y publicación: **solo el dueño**.
- [ ] **Step 3: Commit** `docs(ops): checklist de despliegue de ventas de Archivo`.

### Task 16: Verificación completa

**Files:** ninguno (solo comandos). Desde la raíz del worktree, árbol limpio de archivos ajenos.

- [ ] **Step 1:** `golangci-lint run ./...` — Expected: 0 hallazgos nuevos (`depguard` en `archivo-sin-dinero` y `no-cross-module-internals`, `tagliatelle` en los DTO, `misspell`).
- [ ] **Step 2:** `go clean -testcache && go test -short ./...` — Expected: PASS.
- [ ] **Step 3: Integración, serial y con timeout largo** (BD dev; `make fb-snapshot` antes): `go test -p 1 -timeout 1800s ./internal/archivo/... ./internal/ventas/... ./internal/platform/meilisearch/... ./cmd/api/...` con `FB_DATABASE` (y Meilisearch de dev para las vivas). Expected: PASS; lo que dependa de Meili vivo y no corra se anota como "no ejecutado".
- [ ] **Step 4: Revertir-y-ver-rojo** (compuerta "después", ítem 1): (a) `HasPrefix`→`==` en `ClassifyApprox` rompe la fila `gar`; (b) quitar la cláusula `origen != "archivo"` de `buildFilter` rompe `TestBuildFilter_Origen` y la viva de conteos; (c) `COALESCE(NOMBRE_CLIENTE,'')` en `archivofb/repo.go` rompe `TestRepo_SoloLeeLocalSale` y `TestRepo_Obtener_MapeaTodo`; (d) que `IndexarArchivo` omita la última página rompe `TestIndexarArchivo_PaginaYSubeTodo`; (e) agregar un `DeleteDocs` en `ventsearch.Reconciliar` rompe `TestReconciliar_NuncaBorraDocsDeArchivo` y la viva de Task 13; (f) quitar `articulos` de `archivosearch.Documento` rompe `TestDocumentoArchivo_MismasClavesQueVentaDoc`.
- [ ] **Step 5: Enumerar consumidores** (compuerta "después", ítem 2; por `grep`): `grep -rn "BuscarVentas(\|VentasSearchResultado\|VentaSearchDoc\|ListarVentasOutput\|searchableAttributes\|ArchivoResumenReader\|ResumenesReader" internal cmd` y confirmar que cada resultado fue adaptado (esperados: `ventas/app/buscar_ventas*.go`, `venthttp/handlers_ventas.go`, `ventsearch/*`, `ventoutbox/search_handler_test.go` sin cambios porque solo devuelve el valor cero, `cmd/api/archivo_wiring.go`, `cmd/api/ventas_wiring.go`).
- [ ] **Step 6: Guardia:** `bash scripts/guardia-aislamiento.sh --rango main...HEAD` — Expected: exit 0, con `permitido` para exactamente las 13 rutas de ventas y ningún `vedado`. Si aparece otra ruta vedada, el plan se rompió: detenerse y reportar.
- [ ] **Step 7:** `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/api`. Expected: exit 0.
- [ ] **Step 8: Compuerta independiente (R9).** Un agente distinto (opus) re-deriva, con grep enumerado y las pruebas, que nada del Archivo llega a `MSP_VENTAS`, `MSP_OUTBOX_EVENTS`, sync de cobranza ni Microsip, y que `archivofb` no tiene escrituras. Recibe la pregunta, no esta conclusión.
- [ ] **Step 9: Informe de lo no verificado** (en el PR/commit final, en voz alta): producción **no medida** (conteos, `MAX(FECHA_VENTA)`, `MONTO_CONTADO`, existencia/tamaño de fotos); zona horaria de `FECHA_*` si Task 1 no la fijó; formato real de `IMG_ID` en prod; que el `.ps1` de copia no se ejecutó; si no hubo Meilisearch vivo, qué pruebas vivas no corrieron.
- [ ] **Step 10:** sin commit propio; si algo se corrigió, `fix(…): …` diciendo qué verificación lo atrapó.

---

## Self-Review

- **Cobertura del spec:** §5.1 lectura/rutas/plan/fotos → Tasks 1–5, 8, 14; §5.2 índice, settings, vendedor fuera, Reconciliar no borra, highlights, aprox., conteos → 6, 7, 9, 10, 13; filtros que excluyen Archivo y conteos que respetan filtros → 10 (+ 11, 12, 13); §5.4-1 carga repetible → 7, 13 (con la Desviación 2); §5.4-2 campos de filtro → 7, 9; §5.4-3 tabla prefijo/typo → 6; §5.4-5 permisos → 5, 12; §5.4-6 sin Meili → 11, 12, 13; §6 riesgos → 14, 15; §7 pruebas → distribuidas; §5.3 escritorio fuera de este plan.
- **Rulings:** R1/R2 → Task 12; R3 → Task 5; R4 → Tasks 10, 15; R5 → Task 3; R6 → Tasks 2, 3, 6, 7, 9; R7 → Tasks 1, 3, 9 (sin `openapi.yaml`); R8 → Tasks 6, 7, 9, 12 (escapes, rojo primero, helper `TotalVaEnContado`); R9 → Task 16 Step 8 + depguard `archivo-sin-dinero`; R10 → todo el plan.
- **Consistencia de tipos:** `archivooutbound.Venta/Imagen/Reader/ImagenKey` (Task 2) en 3, 4, 5, 7, 8; `archivo.Resumen` (Task 4) → `ventasoutbound.ArchivoResumen` (Task 11) por el adaptador de Task 13; `platformmeili.Segment/ApproxMatch` (Task 6) → `outbound.Segmento/Coincidencia` (Task 10) → DTOs (Task 12); `VentaSearchHit/ConteoOrigen` (Task 10) en 11.
- **Rutas vedadas:** 13 `@permitir`, 0 `@permitir-nuevo`; Tasks 1–8 y 13–16 no tocan ninguna (la 13 solo `cmd/api`).
- **Proporción:** código solo como firmas, tablas de prueba y nombres.

## Ambigüedades del spec y decisiones tomadas

1. Envelope/campo de búsqueda: el parámetro real es `search` (no `q`). Se conserva.
2. Item de Archivo con campos `null` choca con `VentaDTO` (strings): DTO de listado que sombrea los campos (Task 12, prueba de esquema y plan B de struct plano).
3. "total = PRECIO_TOTAL": va a `contado` si CONTADO, a `anual` si no, más `precio_total` explícito en todo item (R1).
4. `showRankingScoreDetails`: no se agrega (R6; §5.4-3 decide aprox. por texto).
5. Charset `NONE` (medido): lectura desnuda + `decodeLegacyText`.
6. `img_id` cadena opaca validada (formato no medido en prod).
7. Crop de 8 palabras; marcadores `U+E000/U+E001`; páginas de indexación de Archivo de 500 por keyset.
8. Con Meili caído y `origen=archivo`: página vacía, sin 503.
9. (R10) `VentasSearchResultado.IDs` se conserva junto a `Hits` para no tocar `live_integration_test.go` ni las pruebas viejas de `index_test.go`; la invariante `Hits[i].ID == IDs[i]` tiene prueba.
