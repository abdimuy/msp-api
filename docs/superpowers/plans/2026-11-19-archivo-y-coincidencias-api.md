# Ventas de Archivo + coincidencias del buscador (API) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Exponer en `GET /v2/ventas` las ventas viejas de `MSP_LOCAL_SALE*` ("Archivo") mezcladas con las de la app, con información de coincidencia por fila, y dar detalle + fotos de solo lectura de cada una.

**Architecture:** Las tablas `MSP_LOCAL_SALE*` se quedan donde están; un repositorio de solo lectura (`ventfb.ArchivoRepo`) las lee, la reconciliación existente las empuja al índice Meilisearch de ventas (campo `origen`), y `BuscarVentas` devuelve filas mezcladas con `coincidencias` calculadas en el servidor a partir de `_formatted` de Meilisearch (marcadores privados, nunca HTML). Las fotos se sirven desde `STORAGE_DIR/archivo/` (copia hecha por una persona con un script).

**Tech Stack:** Go, Huma + chi, Firebird (`firebird.Pool`, `fbtestutil.WithTestTransaction`), Meilisearch (`meilisearch-go v0.36.3`), testify.

**Spec:** `docs/superpowers/specs/2026-11-19-ventas-archivo-y-coincidencias-design.md` (leerlo completo antes de empezar; `CLAUDE.md` también, sobre todo §1 sin lógica en BD, §2 depguard, §3 español/inglés, §8 evidencia).

## Global Constraints

- Ninguna migración toca `MSP_LOCAL_SALE*`. Ninguna escritura sobre esas tablas, ni en código ni en pruebas de producción (las pruebas siembran **dentro** de `WithTestTransaction`, que hace rollback). Spec §5.1.
- Una venta de Archivo **nunca** toca `MSP_VENTAS`, outbox, sync, reportes ni Microsip (anti-metas, spec §2). Cero `INSERT/UPDATE/DELETE` contra `MSP_LOCAL_SALE*` en código no-test.
- Permisos iguales a ventas de la app: `auth.PermVentasListar` para el listado, `auth.PermVentasVer` para detalle y fotos. Sin permiso nuevo (spec §5.4-5).
- Campos buscables finales, en este orden: `nombre_cliente`, `telefono`, `folio`, `direccion`, `articulos`. `vendedor` deja de ser buscable; el filtro `vendedor_emails` no cambia (spec §5.2).
- El API **no manda HTML**: el resaltado viaja como `segmentos: [{texto, coincide}]`. Marcadores privados de Meilisearch: `U+E000` (abre) / `U+E001` (cierra) (decisión del constructor, spec §8).
- "aprox." solo por error de tecleo: un prefijo ("gar" → "GARCÍA") es coincidencia **exacta** (spec §5.4-3).
- Los filtros `situacion`, `sincronizacion`, `estado`, `cliente_id` excluyen Archivo; los conteos `conteo_origen` respetan todos los demás filtros (spec §5.4-2, 5.4-4).
- Sin Meilisearch: listado cae a Firebird sobre `MSP_VENTAS`; Archivo no aparece; `conteo_origen = {app: null, archivo: null}` (spec §5.4-6).
- `MONTO_CONTADO` **no se lee** (existe en prod, no en dev; spec §4).
- Charset: **MEDIDO 2026-11-19 en dev** (`RDB$RELATION_FIELDS × RDB$FIELDS × RDB$CHARACTER_SETS`, solo lectura): **todas** las columnas de texto de `MSP_LOCAL_SALE`, `_COMBO`, `_IMAGES`, `_PRODUCT`, `_VENDEDOR` son `CHARACTER SET NONE`. Por `docs/module-standards/ENCODING_HANDLING.md`: se leen **desnudas** (sin `COALESCE(col,'')`, sin literal mezclado) y se decodifican en Go; nunca `string` pelado directo. Se escanea a `[]byte`/`sql.RawBytes` y se pasa por `decodeLegacyText` (Task 1).
- Fechas: `firebird.ScanUTCTime` / `ScanNullUTCTime` al leer (`docs/module-standards/DATETIME_HANDLING.md`); UTC en Go; RFC3339 UTC en JSON.
- Identificadores en inglés (`apperror` primer argumento en snake_case inglés **o** el vocabulario de dominio ya usado en el módulo, p. ej. `venta_archivo_no_encontrada`, fijado por el contrato); mensajes en español, minúscula, sin punto final.
- Código en el paquete `internal/ventas/...`; cruces de módulo prohibidos (depguard). `ventsearch` no importa `domain/` ni `app/`.
- Commits convencionales (`feat(ventas): …`); **no** `--no-verify`. El despliegue lo hace el dueño (ver Task 14).

**Contrato HTTP fijo** (el plan del escritorio se escribe en paralelo contra esto; nombres JSON exactos):

- `GET /v2/ventas` (handler `ListarVentas`, query param de texto libre **existente: `search`**). Sobre `ListarVentasInput` entra `origen` = `todas` (default) | `app` | `archivo`. Envelope actual: `{"items": [...], "next_cursor": "..."}` (`ListResponse[VentaDTO]`, `next_cursor` omitido si vacío). Envelope nuevo: `{"items": [VentaListadoItemDTO], "next_cursor"?: string, "conteo_origen": {"app": int|null, "archivo": int|null}}`. Cada item = **todos los campos actuales de `VentaDTO`** + `origen: "app"|"archivo"` + `coincidencias: [{campo: "cliente"|"telefono"|"folio"|"direccion"|"articulos", segmentos: [{texto, coincide}], aproximada: bool, recortado: bool}]` (siempre arreglo, vacío sin `search`) + `aproximada_detalle: string|null`. Items de Archivo: `situacion`, `sincronizacion` y `microsip_folio` salen `null`; `cliente.nombre`, `cliente.telefono`, `direccion.ciudad`, `fecha_venta`, `tipo_venta` (`null` si NULL), vendedores (por nombre) se llenan; el total = `PRECIO_TOTAL` va en `montos.contado` si `tipo_venta=CONTADO` y en `montos.anual` en otro caso (misma regla que `precioTotalDe`), las otras dos cifras `"0.00"`, y además `precio_total` explícito (decisión, ver Review Focus 5).
- `GET /v2/ventas/archivo/{id}` (`ventas_ver`) → `{id, nombre_cliente, telefono, direccion, numero_exterior, colonia, poblacion, ciudad, latitud, longitud, aval, nota, fecha_venta (RFC3339 UTC), tipo_venta ("CREDITO"|"CONTADO"|null), plan_texto, precio_total, enganche, parcialidad, frec_pago, dia_cobranza, monto_corto_plazo, plazo_corto_meses, articulos:[{articulo_id, nombre, cantidad, precio_lista, precio_corto_plazo, precio_contado, combo_id}], combos:[{combo_id, nombre, precio_lista, precio_corto_plazo, precio_contado}], vendedores:[{email, nombre}], capturada_por, imagenes:[{id, mime, fecha_subida}]}`. 404 `venta_archivo_no_encontrada`.
- `GET /v2/ventas/archivo/{id}/imagenes/{img_id}` (`ventas_ver`) → bytes, `ETag` + 304, `Cache-Control: private, max-age=31536000, immutable`. 404 `archivo_imagen_no_encontrada` si el archivo falta en disco; 404 `venta_archivo_no_encontrada` si la venta no existe.
- `plan_texto` (spec §5.1): crédito → `Crédito · $<parcialidad> <frecuencia> · <día>`; contado → `Contado`; crédito con parcialidad 0 o frecuencia vacía → `Crédito · plan sin capturar`; tipo NULL → `—`.

## Review Focus

Entradas/fallas que el spec implica y ninguna prueba de las tareas "felices" cubriría; cada una tiene su prueba en la tarea indicada:

1. **Texto con acentos/ñ guardado por Node en bytes Win1252 vs UTF-8** (columnas `NONE`): una `Ñ` mal decodificada rompe búsqueda y resaltado → Task 1 (`TestDecodeLegacyText`) y Task 3 (siembra con acentos).
2. **Venta de Archivo sin fotos / con `IMG_PATH` raro** (nulo, sin el prefijo `/uploads/ventas-locales/`, con `..`, con subcarpeta): debe dar 404 de foto, nunca leer fuera de `STORAGE_DIR/archivo` → Task 3 (`TestArchivoImagenKey`) y Task 11.
3. **`search` con solo marcadores, comillas, `<b>`, o cadena que contiene U+E000** en datos: los segmentos no deben partirse mal ni emitir HTML → Task 6.
4. **Página con ids indexados que ya no existen en `MSP_LOCAL_SALE`/`MSP_VENTAS`** (id huérfano en el índice): se descarta sin desordenar ni romper el conteo → Task 8.
5. **Archivo con `PRECIO_TOTAL` NULL/0, `TIPO_VENTA` NULL (74 en dev), `FREC_PAGO` vacío (466), `PARCIALIDAD` 0**: no explotar, `plan_texto` coherente → Task 4.

---

## File Structure

| Archivo | Responsabilidad |
|---|---|
| `internal/ventas/infra/ventfb/legacy_text.go` (new) | `decodeLegacyText([]byte) string` para columnas `NONE` |
| `internal/ventas/ports/outbound/archivo.go` (new) | Modelos de lectura `ArchivoVenta*` + puerto `ArchivoReader` |
| `internal/ventas/infra/ventfb/archivo_repo.go` (new) | `ArchivoRepo` (solo lectura) |
| `internal/ventas/app/archivo.go` (new) | Errores, `PlanTexto`, `CapturadaPor`, `ObtenerArchivo`, `ObtenerImagenArchivo` |
| `internal/ventas/app/archivo_search_doc.go` (new) | `ArchivoToSearchDoc` |
| `internal/ventas/ports/outbound/search_index.go` (mod) | `Origen`, `Articulos`, hits con coincidencias, `ConteoOrigen` |
| `internal/ventas/infra/ventsearch/{document,index,search_query}.go` (mod) | campos nuevos, settings, Buscar |
| `internal/ventas/infra/ventsearch/coincidencias.go` (new) | marcadores → segmentos, aproximada, recorte |
| `internal/platform/meilisearch/{client,real}.go` (mod) | parámetros de highlight/crop/score details |
| `internal/ventas/app/{buscar_ventas,reconciliar_ventas,service}.go` (mod) | origen, mezcla, reconcilia Archivo |
| `internal/ventas/infra/venthttp/{dto,handlers_ventas,routes}.go` (mod) + `handlers_archivo.go`, `handlers_archivo_imagenes.go` (new) | HTTP |
| `cmd/api/ventas_wiring.go` (mod) | wiring `ArchivoRepo` |
| `api/openapi.yaml` (mod) | doc manual de la ruta de foto (como la de ventas) |
| `scripts/ops/copiar-fotos-archivo.ps1`, `scripts/ops/verificar-fotos-archivo.ps1`, `scripts/medicion/archivo-fotos-img-path.sql` (new) | copia y verificación de fotos |

---

### Task 1: Medición previa y `decodeLegacyText`

**Files:**
- Create: `internal/ventas/infra/ventfb/legacy_text.go`, `internal/ventas/infra/ventfb/legacy_text_test.go`

**Interfaces:**
- Produces: `func decodeLegacyText(raw []byte) string` (package `ventfb`). Regla: vacío/nil → `""`; si `utf8.Valid(raw)` → `norm.NFC.String(string(raw))`; si no → decodificar como Windows-1252 (`charmap.Windows1252`) y NFC. (Heurística explícita: texto Win1252 con acentos casi nunca es UTF-8 válido; texto UTF-8 válido se respeta.)

- [ ] **Step 1: Medir (solo lectura, dev, contenedor `mueblera-firebird`, `isql -ch UTF8`, nunca escribir).** Registrar en el mensaje del commit, con fecha y "dev": (a) cuántas filas de `MSP_LOCAL_SALE` tienen `NOMBRE_CLIENTE` con bytes ≥ 0x80 y de ésas cuántas son UTF-8 válido (usar `isql` con `-ch NONE` y volcar a archivo; validar con `iconv -f UTF-8 -t UTF-8` / un `go run` de una línea fuera del repo); (b) formato de `MSP_LOCAL_SALE_IMAGES.ID` (¿36 chars UUID? contar los que parsean); (c) un ejemplo de `FECHA_VENTA` y `FECHA_SUBIDA` comparado con la hora local del sistema viejo, para fijar si el wall-clock es CDMX (supuesto de `ScanUTCTime`; si no se puede decidir, queda **SUPUESTO/no medido** y se dice en el commit). Control positivo: la consulta (a) debe devolver ≥ 1 fila con `Ñ` (p. ej. `NOMBRE_CLIENTE CONTAINING 'Ñ'` con conexión `-ch NONE`); si devuelve 0 filas la búsqueda no prueba nada.
- [ ] **Step 2: Write the failing test** `TestDecodeLegacyText`, tabla: `nil→""`; `[]byte("JOSÉ NUÑEZ")` (UTF-8) → `"JOSÉ NUÑEZ"`; `[]byte{0x4A,0x4F,0x53,0xC9}` (Win1252 "JOSÉ") → `"JOSÉ"`; `[]byte{0x4E,0x55,0xD1,0x45,0x5A}` → `"NUÑEZ"`; NFD `"José"` → NFC `"José"`; bytes `0x80` (€ en Win1252) → `"€"`.
- [ ] **Step 3: Run** `go test ./internal/ventas/infra/ventfb -run TestDecodeLegacyText -v`. Expected: FAIL (`undefined: decodeLegacyText`).
- [ ] **Step 4: Implement** `decodeLegacyText` en `legacy_text.go` (usa `golang.org/x/text/encoding/charmap` y `unicode/norm`, ya en `go.mod`).
- [ ] **Step 5: Run** el mismo comando. Expected: PASS.
- [ ] **Step 6: Commit** `feat(ventas): decodificador de texto legacy para MSP_LOCAL_SALE (columnas NONE)` con los resultados de Step 1 en el cuerpo.

### Task 2: Puerto `ArchivoReader` y modelos de lectura

**Files:**
- Create: `internal/ventas/ports/outbound/archivo.go`

**Interfaces:**
- Produces (todo en `package outbound`, sin tags JSON, sin imports de `domain`):
  - `type ArchivoVenta struct { ID uuid.UUID; NombreCliente, Telefono, Direccion, NumeroExterior, Colonia, Poblacion, Ciudad, Aval, Nota, FrecPago, DiaCobranza, CapturadoPorEmail string; Latitud, Longitud *float64; FechaVenta time.Time; TipoVenta *string; PrecioTotal, Enganche, Parcialidad, MontoCortoPlazo decimal.Decimal; PlazoCortoMeses int; Articulos []ArchivoArticulo; Combos []ArchivoCombo; Vendedores []ArchivoVendedor; Imagenes []ArchivoImagen }`
  - `func ArchivoImagenKey(imgPath string) (string, bool)` (función pura, en este archivo): `"archivo/<archivo>"` solo si `imgPath` empieza con `/uploads/ventas-locales/` y el resto es un nombre sin `/`, `\`, `..`, NUL; si no, `("", false)`.
  - `ArchivoArticulo{ArticuloID int; Nombre string; Cantidad, PrecioLista, PrecioCortoPlazo, PrecioContado decimal.Decimal; ComboID string}`; `ArchivoCombo{ComboID, Nombre string; PrecioLista, PrecioCortoPlazo, PrecioContado decimal.Decimal}`; `ArchivoVendedor{Email, Nombre string}`; `ArchivoImagen{ID string; Mime string; FechaSubida time.Time; Path string}` (`Path` = `IMG_PATH` crudo, **no** sale en JSON).
  - `type ArchivoReader interface { Obtener(ctx context.Context, id uuid.UUID) (ArchivoVenta, bool, error); Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ArchivoVenta, error); ListarParaIndice(ctx context.Context, despuesDeID string, limite int) ([]ArchivoVenta, error); Imagen(ctx context.Context, ventaID uuid.UUID, imgID string) (ArchivoImagen, bool, error) }`
  - `Resumenes` y `ListarParaIndice` rellenan `Articulos` y `Vendedores` pero **no** `Imagenes`/`Combos`; `ListarParaIndice` es keyset por `LOCAL_SALE_ID` ascendente (devuelve ≤ `limite`; cursor = último `ID.String()` en **mayúsculas**, que es como se guarda).

- [ ] **Step 1: Write the failing test** `TestArchivoImagenKey` en `internal/ventas/ports/outbound/archivo_test.go` (casos en Task 3 más abajo; se ejecuta aquí). Run `go test ./internal/ventas/ports/outbound -run ArchivoImagenKey -v`. Expected: FAIL (`undefined`).
- [ ] **Step 2:** crear `archivo.go` con los tipos, la interfaz y `ArchivoImagenKey`. Run el mismo test + `go build ./internal/ventas/...`. Expected: PASS / sin errores.
- [ ] **Step 3: Commit** `feat(ventas): puerto ArchivoReader (modelo de lectura de ventas de Archivo)`.

### Task 3: `ventfb.ArchivoRepo` (solo lectura)

**Files:**
- Create: `internal/ventas/infra/ventfb/archivo_repo.go`, `internal/ventas/infra/ventfb/archivo_repo_test.go`, `internal/ventas/infra/ventfb/archivo_repo_readonly_test.go`
- Consume: `decodeLegacyText` (Task 1), `outbound.ArchivoReader` (Task 2), `firebird.GetQuerier`, `firebird.ScanUTCTime`.

**Interfaces:**
- Produces: `func NewArchivoRepo(pool *firebird.Pool) *ArchivoRepo`; `ArchivoRepo` satisface `outbound.ArchivoReader` (`var _ outbound.ArchivoReader = (*ArchivoRepo)(nil)`); usa `outbound.ArchivoImagenKey` (Task 2).

Detalles que fija el plan: ids se guardan en mayúsculas `CHAR(36)` → comparar con `strings.ToUpper(id.String())` y parsear con `uuid.Parse(strings.TrimSpace(raw))`. Columnas de texto leídas **desnudas** como `[]byte` y pasadas por `decodeLegacyText`; **prohibido** `COALESCE(col,'')`. `NULL` en numéricas → cero. Hijos cargados por lotes con `IN (...)` de ≤ 500 ids (nunca una consulta por venta). Imágenes ordenadas `FECHA_SUBIDA, ID`. `Capturado por` se resuelve en app (Task 4), el repo entrega `USER_EMAIL` y `Vendedores`.

- [ ] **Step 1: Write the failing tests** (`ventfb_test`, con `fbtestutil.WithTestTransaction`; skip sin `FB_DATABASE` igual que los demás; la base de pruebas tiene `MSP_LOCAL_SALE` **vacía**, así que cada prueba **siembra con `INSERT` dentro de la transacción** — se revierte):
  - `TestArchivoRepo_Obtener_MapeaTodo`: siembra una venta con `NOMBRE_CLIENTE='JOSÉ LUIS GARCÍA RAMOS'`, 2 productos (uno con `COMBO_ID`), 1 combo, 2 vendedores, 2 imágenes; asserts: nombre con acentos intactos, `Articulos` len 2, `Combos` len 1, `Vendedores` len 2, `Imagenes` ordenadas, `FechaVenta.Location()==time.UTC`, `ok==true`.
  - `TestArchivoRepo_Obtener_NoExiste` → `(_, false, nil)`.
  - `TestArchivoRepo_Obtener_TipoVentaNullYParcialidadCero`: `TIPO_VENTA` NULL → `TipoVenta==nil`; `PARCIALIDAD=0` ok.
  - `TestArchivoRepo_Resumenes_UnaConsultaPorLote`: 3 ventas, 1 id inexistente → mapa de 3, sin error; ids vacíos → mapa vacío sin tocar BD.
  - `TestArchivoRepo_ListarParaIndice_KeysetSinSaltosNiRepetidos`: siembra 5, `limite=2` encadenando cursor → 5 ids distintos en orden, última página vacía.
  - `TestArchivoRepo_Imagen`: encuentra por `(ventaID, imgID)`; imagen de otra venta → `false`.
  - `TestArchivoImagenKey` (en `internal/ventas/ports/outbound/archivo_test.go`, escribirlo en Task 2 Step 1): `/uploads/ventas-locales/venta-a-b.jpg`→`archivo/venta-a-b.jpg`; `""`, `/etc/passwd`, `/uploads/ventas-locales/../x.jpg`, `/uploads/ventas-locales/a/b.jpg`, `/uploads/ventas-locales/a\b.jpg`, `/uploads/ventas-locales/` → `false`.
  - `TestArchivoRepo_SoloLeeLocalSale` (`archivo_repo_readonly_test.go`, no necesita BD): lee el fuente `archivo_repo.go` y falla si contiene `INSERT `, `UPDATE `, `DELETE `, `MSP_VENTAS`, `MSP_OUTBOX`, `MONTO_CONTADO` (guardia de anti-metas; control positivo: la misma función aplicada a una cadena de prueba que contiene `DELETE ` devuelve hallazgo).
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/ventfb -run 'Archivo' -v`. Expected: FAIL (`undefined: NewArchivoRepo`).
- [ ] **Step 3: Implement** `ArchivoRepo` y `ArchivoImagenKey` en `archivo_repo.go` (un helper de escaneo por tabla; cabecera con `SELECT` explícito de las columnas listadas arriba, **sin** `MONTO_CONTADO`).
- [ ] **Step 4: Run** el comando del Step 2 con `FB_DATABASE` apuntando a dev (`make test-firebird-all` carga el `.env`; ver CLAUDE.md §7). Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): ArchivoRepo de solo lectura sobre MSP_LOCAL_SALE*`.

### Task 4: Reglas de `plan_texto`, `capturada_por` y servicio de detalle

**Files:**
- Create: `internal/ventas/app/archivo.go`, `internal/ventas/app/archivo_test.go`
- Modify: `internal/ventas/app/service.go` (campo `archivo outbound.ArchivoReader`, `WithArchivoReader`, y a `outbound.StorageProvider` ya existente se reutiliza)

**Interfaces:**
- Consume: `outbound.ArchivoReader`, `outbound.ArchivoVenta`, `outbound.ArchivoImagenKey` (Task 2), `outbound.StorageProvider` existente.
- Produces:
  - `var ErrVentaArchivoNoEncontrada = apperror.NewNotFound("venta_archivo_no_encontrada", "la venta de archivo no existe")`
  - `var ErrArchivoImagenNoEncontrada = apperror.NewNotFound("archivo_imagen_no_encontrada", "la foto no está disponible")`
  - `func PlanTexto(tipo *string, parcialidad decimal.Decimal, frecuencia, dia string) string`
  - `func CapturadaPor(a outbound.ArchivoVenta) string` (primer `Vendedores[].Nombre` no vacío; si no hay, `CapturadoPorEmail`)
  - `func (s *Service) ObtenerArchivo(ctx context.Context, id uuid.UUID) (outbound.ArchivoVenta, error)` → `ErrVentaArchivoNoEncontrada` si `ok==false`
  - `func (s *Service) ObtenerImagenArchivo(ctx context.Context, ventaID uuid.UUID, imgID string) (outbound.ArchivoImagen, outbound.StorageObject, error)`: venta inexistente → `ErrVentaArchivoNoEncontrada`; imagen inexistente o `ArchivoImagenKey` falso o `storage_object_not_found` → `ErrArchivoImagenNoEncontrada`; otros errores de storage se propagan.
  - `func (s *Service) WithArchivoReader(r outbound.ArchivoReader) *Service`

- [ ] **Step 1: Write the failing tests** (`app_test`, fakes en `fakes_test.go` o archivo nuevo `fakes_archivo_test.go`):
  - `TestPlanTexto` (tabla): `(CREDITO, 150, SEMANAL, LUNES)`→`Crédito · $150 SEMANAL · LUNES`; `(CREDITO, 0, SEMANAL, LUNES)`→`Crédito · plan sin capturar`; `(CREDITO, 150, "", LUNES)`→`Crédito · plan sin capturar`; `(CONTADO, 150, "", "")`→`Contado` (3 CONTADO con parcialidad>0 siguen siendo `Contado`); `(nil, 0, "", "")`→`—`; `(CREDITO, 150.5, MENSUAL, "")` → `Crédito · $150.50 MENSUAL` (sin ` · ` colgante cuando el día falta). Formato de monto: entero sin decimales, con decimales a 2 (`decimal.StringFixed` condicional) — **decisión fijada aquí**.
  - `TestCapturadaPor`: con vendedor → su nombre; sin vendedores → email; vendedor con nombre vacío → email.
  - `TestObtenerArchivo_NoExiste_DevuelveErrorConCodigo` (`apperror` con `Code == "venta_archivo_no_encontrada"`, `Kind` NotFound).
  - `TestObtenerImagenArchivo_ArchivoFaltanteEnDisco_404Propio`: fake storage devuelve `apperror.NewNotFound("storage_object_not_found", …)` → `errors.As` da código `archivo_imagen_no_encontrada`.
  - `TestObtenerImagenArchivo_PathRaro_NoTocaStorage`: `Path="/etc/passwd"` → `archivo_imagen_no_encontrada` y el fake storage **no** fue llamado.
- [ ] **Step 2: Run** `go test ./internal/ventas/app -run 'PlanTexto|CapturadaPor|Archivo' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** lo listado en `archivo.go` y `service.go`.
- [ ] **Step 4: Run** el comando. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): detalle de Archivo, plan_texto y errores propios`.

### Task 5: Documento de búsqueda — `origen`, `articulos`, settings

**Files:**
- Modify: `internal/ventas/ports/outbound/search_index.go` (en `VentaSearchDoc`: `Origen string`, `Articulos string`), `internal/ventas/infra/ventsearch/document.go` (`VentaDoc.Origen string json:"origen"`, `VentaDoc.Articulos string json:"articulos"`; `searchableAttributes = nombre_cliente, telefono, folio, direccion, articulos`; `"origen"` en `filterableAttributes`), `internal/ventas/infra/ventsearch/index.go` (`mapDoc` copia los dos campos; `Origen` vacío ⇒ `"app"`), `internal/ventas/app/venta_search_doc.go` (`Origen:"app"`, `Articulos`: nombres de `v.Productos()` unidos por `" · "`, y nombres de `v.Combos()` — el executor verifica el accesor del combo), nuevo `internal/ventas/app/archivo_search_doc.go`.
- Test: `document_test.go`, `venta_search_doc_test.go`, `archivo_search_doc_test.go` (new).

**Interfaces:**
- Produces: `func ArchivoToSearchDoc(a outbound.ArchivoVenta) outbound.VentaSearchDoc` con: `ID`, `Origen:"archivo"`, `NombreCliente`, `Telefono`, `Direccion` = `Direccion NumeroExterior Colonia Poblacion Ciudad` (partes no vacías, unidas por espacio; reutilizar `nonEmptyDireccionParts`), `Folio:""`, `Vendedor:""` (campo ya no buscable), `TipoVenta` (`""` si nil), `Situacion/Sincronizacion/Estado:""`, `ZonaClienteID:0` (**el repo no lee `ZONA_CLIENTE_ID` en Task 3**: decisión — se lee en Task 3 si la columna existe en dev; agregar `ZonaClienteID int` a `ArchivoVenta` y a la prueba de Task 3), `VendedorEmails` = `CapturadoPorEmail` + emails de `Vendedores` (sin vacíos ni duplicados, minúsculas), `FechaVenta`, `PrecioTotal`, `CreatedAt: a.FechaVenta`, `Articulos` = nombres de artículos y combos.

- [ ] **Step 1: Write the failing tests:** `TestArchivoToSearchDoc_CamposDeFiltroYBusqueda` (assert exacto de cada campo anterior, `Situacion==""`, `Origen=="archivo"`, `VendedorEmails` deduplicado); `TestVentaToSearchDoc_IncluyeArticulosYOrigenApp`; `TestDefaultIndexConfig_VendedorYaNoEsBuscable` (assert `searchableAttributes == []string{"nombre_cliente","telefono","folio","direccion","articulos"}` y `origen ∈ filterable`); `TestMapDoc_OrigenVacioSeVuelveApp`.
- [ ] **Step 2: Run** `go test ./internal/ventas/app ./internal/ventas/infra/ventsearch -run 'ArchivoToSearchDoc|Articulos|VendedorYaNoEs|OrigenVacio' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** los cambios de arriba.
- [ ] **Step 4: Run** el comando y luego `go test ./internal/ventas/...` completo en modo `-short` para atrapar tests existentes que asertaban `vendedor` buscable (actualizarlos a la decisión del dueño; **solo** los que fijaban `vendedor` como buscable). Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): índice con origen y artículos; vendedor deja de ser buscable`.

### Task 6: Parser de coincidencias (marcadores → segmentos, aproximada, recorte)

**Files:**
- Create: `internal/ventas/infra/ventsearch/coincidencias.go`, `internal/ventas/infra/ventsearch/coincidencias_test.go`
- Modify: `internal/ventas/ports/outbound/search_index.go` (tipos `Segmento{Texto string; Coincide bool}`, `Coincidencia{Campo string; Segmentos []Segmento; Aproximada, Recortado bool}`)

**Interfaces:**
- Produces (todo en `ventsearch`, puro, sin red):
  - `const marcaAbre, marcaCierra = "", ""`
  - `func parseSegmentos(formatted string) (segs []outbound.Segmento, recortado bool)` — parte por los marcadores; `…` al inicio o fin ⇒ `recortado=true` (el `…` queda dentro de un segmento `coincide:false`); marcadores desbalanceados se ignoran sin entrar en pánico; el texto restante (incluido `<b>`, `&amp;`, comillas) se devuelve **literal**.
  - `func clasificarAproximada(query string, segs []outbound.Segmento) (aproximada bool, detalle string)` — normaliza (NFD, quita marcas combinantes, `strings.ToLower`); palabras buscadas = `strings.Fields` de la consulta normalizada; palabras marcadas = campos de los segmentos `coincide:true`; una palabra marcada es **exacta** si es igual a una palabra buscada o empieza con ella; si no, es aproximada y su pareja es la palabra buscada de menor distancia de Levenshtein; `detalle = Escribiste “<buscada tal como se tecleó>” · se encontró “<marcada tal como está en el texto>”` (comillas tipográficas “ ”), solo la **primera** palabra aproximada.
  - `func campoPublico(attr string) string` — `nombre_cliente→cliente`, `telefono→telefono`, `folio→folio`, `direccion→direccion`, `articulos→articulos`.
  - `func coincidenciasDe(formatted map[string]string, query string) (cs []outbound.Coincidencia, detalle *string)` — solo campos que tienen al menos un segmento `coincide:true`, en el orden de prioridad de `searchableAttributes`; consulta vacía ⇒ `[]` (no nil).

- [ ] **Step 1: Write the failing tests:**
  - `TestParseSegmentos`: `"JOSÉ LUIS GARCÍA RAMOS"` → 3 segmentos `[{JOSÉ LUIS ,false},{GARCÍA,true},{ RAMOS,false}]`; marcador al inicio y al final (sin segmentos vacíos de texto); `"…Comedor 6 sillas…"` → `recortado=true`; marcador sin cierre → no panic y texto conservado; texto `"a <b>x</b> & \"y\""` sin marcadores → un segmento `coincide:false` idéntico (sin escapar, sin HTML); texto que ya trae `` literal de datos (limitación documentada: se elimina U+E000/U+E001 de los textos **antes** de indexar — assert en Task 5 `mapDoc`: `TestMapDoc_QuitaMarcadoresPrivadosDeLosTextos`).
  - `TestClasificarAproximada` (**tabla prefijo-vs-typo, spec §5.4-3**):

    | consulta | marcada | aproximada | detalle |
    |---|---|---|---|
    | `gar` | `GARCÍA` | false | — |
    | `garcia` | `GARCÍA` | false | — |
    | `GARCIA` | `García` | false | — |
    | `garcia` | `Gracia` | true | `Escribiste “garcia” · se encontró “Gracia”` |
    | `comedor` | `Comedor` | false | — |
    | `comdor` | `Comedor` | true | `Escribiste “comdor” · se encontró “Comedor”` |
    | `jose luis` | `JOSÉ` + `LUIS` | false | — |
    | `jose lis` | `JOSÉ` + `LUIS` | true | `Escribiste “lis” · se encontró “LUIS”` |
    | `238123` | `2381234567` | false | — |
    | `  garcia  ` | `Gracia` | true | (espacios no alteran) |
  - `TestCoincidenciasDe_SinConsultaDaArregloVacio` (`len==0 && != nil`), `TestCoincidenciasDe_OrdenPorPrioridadDeCampo`.
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/ventsearch -run 'ParseSegmentos|ClasificarAproximada|CoincidenciasDe' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** las cuatro funciones y los tipos del puerto.
- [ ] **Step 4: Run** el comando. Expected: PASS. Mutación mental/real: cambiar `HasPrefix` por `==` debe poner roja la fila `gar`/`GARCÍA`.
- [ ] **Step 5: Commit** `feat(ventas): conversión de texto marcado a segmentos y clasificación aprox.`

### Task 7: Cliente Meilisearch — highlight, crop, score details

**Files:**
- Modify: `internal/platform/meilisearch/client.go` (`SearchParams`: `AttributesToHighlight, AttributesToCrop []string`, `HighlightPreTag, HighlightPostTag, CropMarker string`, `CropLength int64`, `ShowRankingScoreDetails bool`), `internal/platform/meilisearch/real.go` (pasarlos a `meili.SearchRequest`)
- Test: `internal/platform/meilisearch/real_test.go`, `integration_test.go`

**Interfaces:**
- Consume: `meili.SearchRequest` (`AttributesToHighlight`, `HighlightPreTag`, `HighlightPostTag`, `AttributesToCrop`, `CropLength`, `CropMarker`, `ShowRankingScoreDetails` — verificados en `v0.36.3`).
- Produces: `SearchParams` ampliado (todos con cero-valor = comportamiento actual, para no tocar a `clientes`). `ShowRankingScoreDetails` se **pasa** pero la clasificación "aprox." NO depende de él (se decide por texto, §5.4-3); queda disponible para depuración — decisión YAGNI: no se lee `_rankingScoreDetails` en esta fase.

- [ ] **Step 1: Write the failing test** `TestSearchParams_PasaHighlightYCropAlSDK` (usa un `httptest.Server` que captura el JSON del `POST /indexes/x/search` y assert: `highlightPreTag==""`, `highlightPostTag==""`, `attributesToHighlight` y `attributesToCrop` presentes, `cropLength==8`); y `TestSearchParams_CeroValorNoAgregaCamposNuevos` (el JSON de una búsqueda sin los campos nuevos no contiene `attributesToHighlight`). Integration (con Meili vivo, patrón de `integration_test.go`): `TestIntegration_Search_DevuelveFormattedConMarcadores` indexa un doc `{id, nombre_cliente:"JOSÉ LUIS GARCÍA"}`, busca `garcia`, assert que `hit["_formatted"]["nombre_cliente"]` contiene `GARCÍA` (**control positivo** de que el marcador privado sobrevive el viaje).
- [ ] **Step 2: Run** `go test ./internal/platform/meilisearch -run 'SearchParams|Formatted' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** en `client.go` y `real.go`.
- [ ] **Step 4: Run** el comando (+ `go test ./internal/clientes/... -short` para el no-regresión). Expected: PASS.
- [ ] **Step 5: Commit** `feat(meilisearch): parámetros de highlight/crop en SearchParams`.

### Task 8: `Buscar` — origen, facetas, conteos, hits con coincidencias

**Files:**
- Modify: `internal/ventas/ports/outbound/search_index.go` (`VentasSearchQuery.Origen string` ("" = todas); `VentasSearchResultado` → `Hits []VentaSearchHit` **reemplaza** `IDs`, más `ConteoOrigen *ConteoOrigen`; `type VentaSearchHit struct{ID uuid.UUID; Origen string; Coincidencias []Coincidencia; AproximadaDetalle *string}`; `type ConteoOrigen struct{App, Archivo int}`), `internal/ventas/infra/ventsearch/search_query.go`
- Test: `search_query_test.go`, `live_integration_test.go`

**Interfaces:**
- Consume: `coincidenciasDe`, `campoPublico` (Task 6); `platformmeili.SearchParams` ampliado (Task 7); `outbound.VentasSearchQuery`.
- Produces: `Buscar` devuelve `Hits` en orden Meili. Reglas de `buildFilter` (cada una con prueba):
  - `Origen = "app"|"archivo"` añade `origen = "…"`.
  - Si `Situacion`, `Sincronizacion`, `Estado` o `ClienteID` están puestos y `Origen != "archivo"` se añade `origen = "app"` **explícito** (Archivo excluido por contrato, no por accidente de atributo vacío). Con `Origen=="archivo"` + alguno de esos filtros el resultado es vacío (el clause existente `situacion = "x"` ya lo garantiza).
  - La guardia `situacion != "cancelada"` sigue como está (Archivo tiene `situacion=""` ⇒ pasa).
  - **Conteos**: con `Origen==""` una sola petición con `Facets:["origen"]`; con `Origen!=""` una **segunda** petición `Limit:0, Facets:["origen"]` con el **mismo filtro menos la cláusula `origen`** (Meili calcula la distribución sobre el conjunto ya filtrado, por eso hace falta la segunda). `ConteoOrigen` sale de `FacetDistribution["origen"]`. Si la segunda petición falla, el error de búsqueda **no** falla: `ConteoOrigen=nil` (log `slog.WarnContext`).
  - Peticiones con `Q != ""` piden highlight (`AttributesToHighlight = [nombre_cliente, telefono, folio, direccion, articulos]`, marcadores `marcaAbre/marcaCierra`, `AttributesToCrop=[direccion, articulos]`, `CropLength=8`, `CropMarker="…"`, `ShowRankingScoreDetails=false`); con `Q==""` no piden nada y cada hit trae `Coincidencias=[]`.

- [ ] **Step 1: Write the failing tests** (con el fake de cliente de `export_test.go`; añadir captura de `SearchParams` y respuestas canned):
  - `TestBuildFilter_Origen` tabla: `{Origen:"archivo"}`→contiene `origen = "archivo"`; `{Situacion:"revisada"}`→contiene `origen = "app"`; `{Situacion:"revisada", Origen:"archivo"}`→**no** contiene `origen = "app"` y sí `situacion = "revisada"`; `{ClienteID:5}`→`origen = "app"`; sin filtros→sin `origen`.
  - `TestBuscar_ConteosConOrigenTodas_UnaSolaPeticion` (1 llamada a `Search`, `ConteoOrigen{App:3,Archivo:7}` de facets canned).
  - `TestBuscar_ConteosConOrigenArchivo_SegundaPeticionSinClausulaOrigen` (2 llamadas; la 2ª: `Limit==0`, filtro sin `origen`, `Facets==["origen"]`, y **conserva** `tipo_venta = "CREDITO"` si venía — conteos respetan los demás filtros).
  - `TestBuscar_SegundaPeticionFalla_NoRompeLaBusqueda` (→ `ConteoOrigen==nil`, hits devueltos).
  - `TestBuscar_HitsLlevanOrigenYCoincidencias` (hit canned con `_formatted` → `Coincidencias[0].Campo=="cliente"`, `Segmentos` esperados, `Aproximada` false; query `garcia` vs `Gracia` → `AproximadaDetalle != nil`).
  - `TestBuscar_SinQ_CoincidenciasVaciasNoNil`.
  - `TestBuscar_PeticionConQ_PideHighlightConMarcadoresPrivados` (assert sobre `SearchParams` capturados).
  - Integration (Meili vivo, patrón de `live_integration_test.go`): `TestLive_Buscar_ArchivoYAppMezclados_ConteosPorFiltro` indexa 2 docs `origen:app` (`situacion:"revisada"`) y 3 `origen:archivo`; assert: `origen=todas` ⇒ 5 hits, conteo `{2,3}`; `Situacion:"revisada"` ⇒ solo los 2 de app y `ConteoOrigen{2,0}` (**control positivo**: sin el filtro devuelve los 3 de Archivo); `Origen:"archivo"` ⇒ 3 hits y conteo `{2,3}`.
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/ventsearch -run 'BuildFilter_Origen|Buscar_' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** en `search_query.go`; actualizar los consumidores de `IDs` (`app/buscar_ventas.go` provisional: `ids := idsDe(res.Hits)`, ver Task 10; `app/fakes_test.go`, `ventsearch/index_test.go`, `live_integration_test.go`).
- [ ] **Step 4: Run** el comando del Step 2 y `go test ./internal/ventas/... -short`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): Buscar devuelve origen, coincidencias y conteos por origen`.

### Task 9: Reconciliación incluye Archivo (y nunca borra)

**Files:**
- Modify: `internal/ventas/app/reconciliar_ventas.go`
- Test: `internal/ventas/app/reconciliar_ventas_test.go`, `internal/ventas/infra/ventsearch/index_test.go`, `internal/ventas/app/reconciliar_ventas_firebird_integration_test.go`

**Interfaces:**
- Consume: `outbound.ArchivoReader.ListarParaIndice` (Task 2), `ArchivoToSearchDoc` (Task 5).
- Produces: `ReconciliarVentas` además del loop de ventas de la app recorre Archivo por keyset (`reconcileArchivoPageSize = 500`) y empuja cada lote con `searchIndex.Reconciliar`; el total devuelto suma ambos. Si `s.archivo == nil`, se omite (compatibilidad con pruebas existentes). Un error al leer Archivo **no** aborta lo ya empujado de ventas de app: se devuelve el error con el total parcial (mismo contrato que hoy).

- [ ] **Step 1: Write the failing tests:**
  - `TestReconciliarVentas_IncluyeDocsDeArchivo` (fake reader con 3 filas en 2 páginas → el fake index recibe 3 docs con `Origen=="archivo"` además de los de app; total = suma).
  - `TestReconciliarVentas_SinArchivoReader_ComoAntes` (nil → sin cambios; los tests viejos siguen verdes).
  - `TestReconciliarVentas_ErrorLeyendoArchivo_DevuelveTotalParcial`.
  - `TestReconciliar_NuncaBorraDocsDeArchivo` en `ventsearch` (**pedido por spec §5.2**): fake `platformmeili.Client` que registra llamadas; tras `Reconciliar` con docs solo de app, `DeleteDocs` jamás se llama y **no** se llama `EnsureIndex` con configuración que vacíe documentos; assert `deleteCalls == 0`. Control positivo: `Eliminar(ctx,id)` sí produce una llamada a `DeleteDocs` (demuestra que el contador detecta borrados).
  - Integración (Firebird + Meili si hay): `TestReconciliarVentas_ArchivoSobreviveYSeReindexa` siembra una venta de Archivo en tx → reconcilia → el índice la contiene; reconcilia otra vez → sigue ahí.
- [ ] **Step 2: Run** `go test ./internal/ventas/app ./internal/ventas/infra/ventsearch -run 'Reconciliar' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.** Nota para el executor: cambiar `searchableAttributes`/`filterableAttributes` (Task 5) hace que Meilisearch reindexe al re-aplicar settings en el primer tick; es esperado, no un bug (se dice en el checklist de despliegue, Task 14).
- [ ] **Step 4: Run** el comando. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): la reconciliación periódica indexa las ventas de Archivo`.

### Task 10: `BuscarVentas` mezcla origen app + archivo

**Files:**
- Modify: `internal/ventas/app/buscar_ventas.go`, `internal/ventas/app/service.go` (si hace falta)
- Test: `internal/ventas/app/buscar_ventas_test.go`

**Interfaces:**
- Consume: `outbound.VentasSearchResultado{Hits, Total, ConteoOrigen}` (Task 8), `ArchivoReader.Resumenes` (Task 2), `VentaRepo.FindByIDs`.
- Produces:
  - `const ( OrigenTodas = "todas"; OrigenApp = "app"; OrigenArchivo = "archivo" )` y `var ErrVentaOrigenInvalido = apperror.NewValidation("venta_origen_invalido", "origen no válido")`.
  - `BuscarVentasInput.Origen string` (vacío = todas; otro valor fuera del enum → `ErrVentaOrigenInvalido`).
  - `type ResultadoVenta struct { Origen string; Venta *domain.Venta; Archivo *outbound.ArchivoVenta; Coincidencias []outbound.Coincidencia; AproximadaDetalle *string }` y `type BuscarVentasResultado struct { Items []ResultadoVenta; NextCursor string; ConteoOrigen *outbound.ConteoOrigen }`.
  - **Cambio de firma:** `func (s *Service) BuscarVentas(ctx context.Context, in BuscarVentasInput) (BuscarVentasResultado, error)` (antes devolvía `Page[*domain.Venta]`). Consumidores enumerados por `grep -rn "BuscarVentas(" internal cmd`: `venthttp/handlers_ventas.go:219` y `app/buscar_ventas_test.go` (≈25 llamadas, a adaptar a `.Items[i].Venta`). `ListarVentas` (Firebird) no cambia de firma.
  - Ruta Firebird (sin índice): origen `app`/`todas` → items `Origen:"app"`, `Coincidencias:[]`; origen `archivo` → página vacía sin error; `ConteoOrigen==nil`.
  - Ruta Meili: hidrata app con `FindByIDs` y archivo con `Resumenes`, reordena por el orden de `Hits`, **descarta** ids sin fila (huérfanos del índice) y no desordena el resto.

- [ ] **Step 1: Write the failing tests:**
  - `TestBuscarVentas_OrigenInvalido` (`"x"` → `venta_origen_invalido`).
  - `TestBuscarVentas_Mezcla_PreservaOrdenDeRelevancia` (hits `[A-app, B-archivo, C-app]` → items en ese orden con `Origen` correcto).
  - `TestBuscarVentas_IdHuerfanoDelIndiceSeDescarta` (hit sin fila en Firebird ni en Archivo → ausente, vecinos en orden).
  - `TestBuscarVentas_PasaOrigenYFiltrosAlIndice` (el `VentasSearchQuery` capturado trae `Origen=="archivo"` y `Situacion` intacta).
  - `TestBuscarVentas_Fallback_OrigenArchivoDevuelveVacioSinConteo`.
  - `TestBuscarVentas_ConteoOrigenSePropaga` (y `nil` cuando el índice lo devuelve nil).
  - `TestBuscarVentas_NextCursor_ComoAntes` (los tests existentes de cursor siguen verdes).
- [ ] **Step 2: Run** `go test ./internal/ventas/app -run 'BuscarVentas' -v`. Expected: FAIL (no compila).
- [ ] **Step 3: Implement** y adaptar el resto de `buscar_ventas_test.go`.
- [ ] **Step 4: Run** el comando. Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas): BuscarVentas devuelve ventas de app y Archivo con coincidencias`.

### Task 11: HTTP — listado (`origen`, item, `conteo_origen`)

**Files:**
- Modify: `internal/ventas/infra/venthttp/dto.go`, `handlers_ventas.go`, `dto_mapper.go`
- Create: `internal/ventas/infra/venthttp/dto_archivo_listado.go` (mapper de Archivo → item)
- Test: `handlers_ventas_archivo_listado_test.go` (new), `build_buscar_ventas_input_test.go`

**Interfaces:**
- Consume: `BuscarVentasResultado` (Task 10), `PlanTexto` no (solo detalle).
- Produces: `ListarVentasInput.Origen string` con `query:"origen" enum:"todas,app,archivo" default:"todas"`; tipos `CoincidenciaDTO{Campo string json:"campo"; Segmentos []SegmentoDTO json:"segmentos"; Aproximada bool json:"aproximada"; Recortado bool json:"recortado"}`, `SegmentoDTO{Texto string json:"texto"; Coincide bool json:"coincide"}`, `ConteoOrigenDTO{App *int json:"app"; Archivo *int json:"archivo"}` (sin `omitempty`: `null` explícito), `VentaListadoItemDTO` (embebe `VentaDTO` y **sombrea** `Situacion *string json:"situacion"`, `Sincronizacion *string json:"sincronizacion"`, `MicrosipFolio *string json:"microsip_folio"` sin `omitempty`; añade `Origen`, `Coincidencias`, `AproximadaDetalle *string json:"aproximada_detalle"`, `PrecioTotal *string json:"precio_total,omitempty"`), `ListarVentasOutput.Body` pasa a `ListarVentasResponse{Items []VentaListadoItemDTO json:"items"; NextCursor string json:"next_cursor,omitempty"; ConteoOrigen ConteoOrigenDTO json:"conteo_origen"}`. Funciones: `toVentaListadoItem(r app.ResultadoVenta, nombres, zonas, fases) VentaListadoItemDTO`, `archivoToListadoItem(a outbound.ArchivoVenta, coincidencias, detalle) VentaListadoItemDTO` (campos de Archivo sin dato: strings `""`, listas `[]`, `Version 0`, `created_by`/`updated_by` UUID nil `00000000-…`, `fecha_venta` RFC3339 UTC; `tipo_venta` `""`→ el DTO sombrea `TipoVenta *string` también, `null` si NULL).
  - **Riesgo medido-antes-de-fiarse:** el sombreado de campos de un struct embebido bajo Huma/encoding-json se comprueba con las pruebas de abajo; si Huma emite el esquema OpenAPI con el campo duplicado o `situacion` sin `nullable`, la alternativa es un struct plano explícito `VentaListadoItemDTO` (copiando campos de `VentaDTO`) — decidir en este paso con el resultado de la prueba de esquema.
- Enganche a `ListarVentas`: ítems de las ventas de app siguen usando `NombresDeZonas`, `NombresDeUsuarios`, `Fases` (un solo lote por página, **solo con las ventas de app**; no llamar `Fases`/`useVentaEventos`-equivalente para Archivo).

- [ ] **Step 1: Write the failing tests:**
  - `TestListarVentas_ItemApp_TraeOrigenAppYCoincidenciasArregloVacio` (JSON: `origen:"app"`, `coincidencias:[]`, `aproximada_detalle:null`, `situacion` string).
  - `TestListarVentas_ItemArchivo_CamposNullYLlenos` (JSON: `origen:"archivo"`, `situacion:null`, `sincronizacion:null`, `microsip_folio:null`, `cliente.nombre`, `cliente.telefono`, `direccion.ciudad`, `fecha_venta`, `tipo_venta`, `montos.anual=="1234.00"` para crédito y `montos.contado=="1234.00"` para contado, `precio_total`, `vendedores[0].nombre`).
  - `TestListarVentas_ConteoOrigen_NullSinMeili` (`{"app":null,"archivo":null}`) y `…_ConConteos` (`{"app":3,"archivo":7}`).
  - `TestListarVentas_CoincidenciaSerializaSegmentos` (JSON exacto del ejemplo del spec §5.2).
  - `TestListarVentas_OrigenInvalido_422` (Huma rechaza `origen=x` por el `enum`).
  - `TestBuildBuscarVentasInput_Origen` (copia `todas`/`app`/`archivo`; vacío → `""`).
  - `TestOpenAPI_ListarVentas_EsquemaDelItem` (lee `api.OpenAPI()`: `situacion` aparece una sola vez y acepta null en el item de listado; `origen` tiene `enum [app, archivo]`).
  - `TestListarVentas_PermisoListarSigueExigido` (403 sin `PermVentasListar`; sin cambios).
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/venthttp -run 'ListarVentas|BuildBuscar|OpenAPI_Listar' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.** Actualizar la descripción de la operación `listar-ventas` y el texto del campo `search` ("nombre, teléfono, folio, dirección, artículos"; vendedor ya no).
- [ ] **Step 4: Run** el comando y `go test ./internal/ventas/infra/venthttp -short`. Expected: PASS (los tests existentes de `ListResponse[VentaDTO]` se adaptan al envelope nuevo; el cliente Android no usa el listado — spec §5.4-7).
- [ ] **Step 5: Commit** `feat(ventas): listado con origen, coincidencias y conteo_origen`.

### Task 12: HTTP — detalle y foto de Archivo, wiring

**Files:**
- Create: `internal/ventas/infra/venthttp/handlers_archivo.go`, `internal/ventas/infra/venthttp/handlers_archivo_imagenes.go`, `handlers_archivo_test.go`, `handlers_archivo_imagenes_test.go`
- Modify: `internal/ventas/infra/venthttp/routes.go` (registrar operación Huma `obtener-venta-archivo` `GET /ventas/archivo/{id}`; `mountObtenerImagenArchivo(r, handlers)` junto a `mountObtenerImagen`), `cmd/api/ventas_wiring.go` (proveer `ventfb.NewArchivoRepo(p)` → `ventasoutbound.ArchivoReader`, `WithArchivoReader`), `api/openapi.yaml` (documentar la ruta de foto, igual que la de ventas)

**Interfaces:**
- Consume: `Service.ObtenerArchivo`, `Service.ObtenerImagenArchivo`, `PlanTexto`, `CapturadaPor` (Task 4); `obtenerImagenCacheControl`, `writePlainError`, `writeAppError` existentes.
- Produces: `type ArchivoDetalleDTO` con **exactamente** los nombres JSON del contrato (ver Global Constraints); `func (h *Handlers) ObtenerVentaArchivo(ctx, *ObtenerVentaArchivoInput) (*ObtenerVentaArchivoOutput, error)` (path `id` `format:"uuid"`); `func (h *Handlers) obtenerImagenArchivoHandler(w, r)`. Ruta chi `/ventas/archivo/{id}/imagenes/{img_id}`; **ojo con el orden de rutas:** `/ventas/archivo/{id}` no debe ser capturada por `/ventas/{id}` (Huma registra `{id}` con `format:uuid`; verificar con la prueba de enrutamiento). `img_id` se trata como cadena opaca (largo ≤ 64, validada contra `^[A-Za-z0-9-]+$`) — su formato real lo fijó la medición de Task 1. `Content-Type` = `IMG_MIME` de la fila (el archivo copiado no tiene sidecar `.meta`, así que `StorageObject.ContentType` sería `application/octet-stream`); `ETag` = `"<img_id>"`.

- [ ] **Step 1: Write the failing tests:**
  - `TestObtenerVentaArchivo_OK_ContratoCompleto` (JSON con todas las claves del contrato, `plan_texto`, `capturada_por`, `fecha_venta` RFC3339 UTC, `imagenes[0]` = `{id, mime, fecha_subida}` **sin** `path`), `…_TipoVentaNull_ProduceNull`, `…_NoExiste_404ConCodigo` (`venta_archivo_no_encontrada`), `…_SinPermisoVer_403`, `…_NoAutenticado_401`, `…_IdNoUuid_422`.
  - `TestObtenerVentaArchivo_NoSeConfundeConObtenerVenta` (`GET /ventas/archivo/<uuid>` no llama a `ObtenerVenta`).
  - `TestObtenerImagenArchivo_OK` (200, bytes, `Content-Type: image/jpeg`, `ETag`, `Cache-Control: private, max-age=31536000, immutable`), `…_304ConIfNoneMatch`, `…_ArchivoFaltanteEnDisco_404ArchivoImagenNoEncontrada`, `…_VentaNoExiste_404VentaArchivoNoEncontrada`, `…_ImagenDeOtraVenta_404`, `…_SinPermiso_403`, `…_NoAutenticado_401`, `…_ImgIdConTraversal_NoTocaStorage` (`img_id=..%2F..%2Fx` → 400/404 y storage no llamado).
- [ ] **Step 2: Run** `go test ./internal/ventas/infra/venthttp -run 'VentaArchivo|ImagenArchivo' -v`. Expected: FAIL.
- [ ] **Step 3: Implement** handlers, rutas, wiring y `openapi.yaml`.
- [ ] **Step 4: Run** el comando y `go build ./cmd/api` . Expected: PASS / build limpio. Además `go test ./cmd/api -short` por si hay prueba de wiring.
- [ ] **Step 5: Commit** `feat(ventas): detalle y fotos de ventas de Archivo (solo lectura)`.

### Task 13: Script de copia de fotos y verificación (para una persona en el servidor)

**Files:**
- Create: `scripts/ops/copiar-fotos-archivo.ps1`, `scripts/ops/verificar-fotos-archivo.ps1`, `scripts/medicion/archivo-fotos-img-path.sql`

**Interfaces:**
- Produces:
  - `copiar-fotos-archivo.ps1 -Origen <carpeta uploads\ventas-locales de Node> -Destino <STORAGE_DIR\archivo> [-SoloSimular]`: llama a `robocopy $Origen $Destino /E /COPY:DAT /R:2 /W:2 /NP /LOG+:<archivo>`; **prohibido** `/MIR`, `/PURGE`, `/MOVE`, `/MOV`; con `-SoloSimular` agrega `/L`; no sobrescribe más nuevos (`/XO`); códigos de salida de robocopy ≥ 8 → falla, < 8 → éxito; imprime totales (copiados / saltados / fallidos) y `Get-ChildItem` del destino (archivos, bytes). No toca el origen en ningún caso.
  - `archivo-fotos-img-path.sql` (solo `SELECT`, para el `.bat` de consultas de solo lectura de producción — ver `docs/ops/despliegue-produccion.md` y la trampa `CAST` en la memoria de isql): `SELECT IMG_PATH FROM MSP_LOCAL_SALE_IMAGES;` volcado a archivo, más `SELECT COUNT(*) FROM MSP_LOCAL_SALE_IMAGES;`, `SELECT MAX(FECHA_VENTA), COUNT(*) FROM MSP_LOCAL_SALE;` (riesgo §6.6) y `SELECT COUNT(*) FROM MSP_LOCAL_SALE;` (riesgo §6.2). Sin `CAST` ni `COALESCE`.
  - `verificar-fotos-archivo.ps1 -ListaImgPath <archivo del SELECT> -Destino <STORAGE_DIR\archivo>`: cuenta `IMG_PATH` **con** y **sin** archivo (`Test-Path` sobre `Destino\<nombre>` tras quitar `/uploads/ventas-locales/`), imprime ambos totales + porcentaje + hasta 20 ejemplos faltantes, sale con código 0 siempre (informa, no decide), solo lectura.

- [ ] **Step 1: Write the failing test** `scripts/archivo-fotos_test.sh` (patrón de `scripts/makefile-migrate_test.sh`): (a) `grep -E '/MIR|/PURGE|/MOVE|/MOV'` sobre `copiar-fotos-archivo.ps1` debe fallar (control positivo: el mismo grep sobre una cadena con `/MIR` acierta); (b) el `.sql` no contiene `INSERT|UPDATE|DELETE|DROP|ALTER|CREATE`; (c) si hay `pwsh`, `pwsh -NoProfile -Command "[ScriptBlock]::Create((Get-Content scripts/ops/verificar-fotos-archivo.ps1 -Raw)) | Out-Null"` (sintaxis) y una corrida de `verificar-fotos-archivo.ps1` contra un directorio temporal de 3 archivos con una lista de 4 rutas ⇒ imprime `con archivo: 3` y `sin archivo: 1`; si no hay `pwsh` la sección (c) se marca SKIP y se dice en voz alta que **no se ejecutó**.
- [ ] **Step 2: Run** `bash scripts/archivo-fotos_test.sh`. Expected: FAIL (archivos inexistentes).
- [ ] **Step 3: Implement** los tres archivos.
- [ ] **Step 4: Run** el mismo comando. Expected: PASS (o SKIP explícito en (c)). El `.ps1` de copia **no se ejecuta contra ningún servidor** en este plan.
- [ ] **Step 5: Commit** `feat(ops): scripts de copia y verificación de fotos de Archivo`.

### Task 14: Evidencia y checklist de despliegue (sin desplegar)

**Files:**
- Modify (solo si aplica): `docs/evidencia/ventas.md`
- Modify: `docs/ops/despliegue-produccion.md` (nueva sección corta "Ventas de Archivo: antes de publicar", **solo** checklist con enlaces a los scripts de Task 13; no cambia el procedimiento existente)

**Interfaces:** ninguna (documentación).

- [ ] **Step 1: Decidir y escribir la evidencia.** Este cambio **no** mueve dinero (`MSP_LOCAL_SALE*` es consulta; spec §2 anti-metas). Hacer el barrido que lo sostiene: `grep -rn "MSP_LOCAL_SALE" internal cmd --include='*.go'` debe listar solo `ventfb/archivo_repo*.go`, `outbound/archivo.go` y pruebas; `Task 3` ya fija por prueba (`TestArchivoRepo_SoloLeeLocalSale`) que el repo no escribe ni toca `MSP_VENTAS`/outbox. Resultado esperado: **no se registra E-VEN-nnn** (no hay afirmación de dinero). Si en la ejecución aparece una afirmación que sí toque dinero (p. ej. un reporte que sumara Archivo), **detener** y registrarla en `docs/evidencia/ventas.md` con el siguiente id correlativo, nivel MEDIDO/LEÍDO/INFERIDO/SUPUESTO y citarlo desde el comentario del código, el nombre de la prueba y el commit (CLAUDE.md §8), y pasar por las dos compuertas con agente independiente.
- [ ] **Step 2: Checklist de despliegue** (texto, sin comandos nuevos de despliegue): antes de publicar, el dueño (1) localiza la carpeta `uploads\ventas-locales` de Node en el servidor, (2) corre el `.sql` de solo lectura con el `.bat` de consultas y anota `COUNT(*)` de `MSP_LOCAL_SALE`, `MSP_LOCAL_SALE_IMAGES`, `MAX(FECHA_VENTA)`, y la presencia de `MONTO_CONTADO` (riesgos §6.1–6.6 del spec), (3) ejecuta `copiar-fotos-archivo.ps1 -SoloSimular` y luego sin él, (4) corre `verificar-fotos-archivo.ps1` y decide si el faltante es aceptable **antes** de publicar, (5) mide espacio en disco del destino, (6) sigue `docs/ops/despliegue-produccion.md` §1–§11 sin cambios; el primer tick de la reconciliación reindexa por el cambio de settings (tarda más; esperado), (7) el escritorio se publica **después** del API. Despliegue y publicación: **solo el dueño**.
- [ ] **Step 3: Commit** `docs(ops): checklist de despliegue de ventas de Archivo`.

### Task 15: Verificación completa

**Files:** ninguno (solo comandos). Todos desde la raíz del repo, en la rama de trabajo, árbol limpio de archivos ajenos (`cfr2045.html`, `winback`, etc. no se tocan).

- [ ] **Step 1:** `golangci-lint run ./...` — Expected: 0 hallazgos nuevos (ojo: `depguard` entre `ventsearch` y `domain/app`, `tagliatelle` en los DTO, `misspell` con la cabecera `//nolint:misspell` de los archivos nuevos).
- [ ] **Step 2:** `go clean -testcache && go test -short ./...` — Expected: PASS.
- [ ] **Step 3: Integración, solo paquetes tocados, serial y con timeout largo** (BD de dev; `fbtestutil.WithTestTransaction` revierte; `make fb-snapshot` antes de la primera corrida, según memoria del repo): `go test -p 1 -timeout 1800s ./internal/ventas/... ./internal/platform/meilisearch/...` con `FB_DATABASE` (y `MEILISEARCH_URL` de dev si se quiere cubrir `live_integration_test.go`). Expected: PASS; los paquetes que dependen de Meili vivo se anotan como "no ejecutados" si no hay Meili.
- [ ] **Step 4: Revertir-y-ver-rojo** (compuerta "después", ítem 1): para cada guardia clave revertir momentáneamente el arreglo y comprobar que su prueba se pone roja, luego restaurar: (a) `HasPrefix`→`==` en `clasificarAproximada` rompe `TestClasificarAproximada` fila `gar`; (b) quitar el clause `origen = "app"` de `buildFilter` rompe `TestBuildFilter_Origen` y el live `…ConteosPorFiltro`; (c) introducir `COALESCE(NOMBRE_CLIENTE,'')` en el repo y confirmar que `TestArchivoRepo_Obtener_MapeaTodo` (con acentos) falla con `-303`; (d) hacer que `ReconciliarVentas` omita Archivo y ver rojo `…IncluyeDocsDeArchivo`.
- [ ] **Step 5: Enumerar consumidores** (compuerta "después", ítem 2; por `grep`, no de memoria): `grep -rn "BuscarVentas(\|VentasSearchResultado\|\.IDs\b\|VentaSearchDoc\|ListResponse\[VentaDTO\]\|searchableAttributes" internal cmd` y confirmar que cada resultado fue adaptado (esperados: `app/buscar_ventas*.go`, `venthttp/handlers_ventas.go`, fakes de `app`, `ventsearch/*`, `ventoutbox/search_handler_test.go`).
- [ ] **Step 6:** `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./cmd/api` (equivale a `make build-windows` sin dejar binario). Expected: exit 0.
- [ ] **Step 7: Informe de lo no verificado** (compuerta "después", ítem 3), en el cuerpo del PR/commit final, dicho en voz alta: producción **no medida** (conteos, `MAX(FECHA_VENTA)`, `MONTO_CONTADO`, existencia/tamaño de fotos); zona horaria de `FECHA_*` si Task 1 no la pudo fijar; formato real de `IMG_ID` en prod; que el script `.ps1` de copia no se ejecutó; y si no hubo Meilisearch vivo, que `live_integration_test.go` y el live de conteos no corrieron.
- [ ] **Step 8:** No hay commit propio; si algo se corrigió, `fix(ventas): …` con el mensaje de qué verificación lo atrapó.

---

## Self-Review

- **Cobertura del spec:** §5.1 lectura/rutas/plan/fotos → Tasks 2–4, 12, 13; §5.2 índice, settings, vendedor fuera, Reconciliar no borra, highlights, aprox., conteos por faceta → 5–9; filtros situación/sincronización excluyen Archivo y conteos respetan filtros → 8 (+ 10, 11); §5.4-1 carga repetible → 9; §5.4-2 campos de filtro → 5; §5.4-3 tabla prefijo/typo → 6; §5.4-5 permisos → 11, 12; §5.4-6 sin Meili → 10, 11; §6 riesgos → 13, 14; §7 pruebas → distribuidas; §5.3 (escritorio) fuera de este plan (plan paralelo). Sin hueco conocido.
- **Consistencia de tipos:** `ArchivoVenta/ArchivoImagen/ArchivoReader` (Task 2) usados igual en 3, 4, 5, 9, 10, 12; `Coincidencia/Segmento` (Task 6, en `outbound`) usados en 8, 10, 11; `VentaSearchHit/ConteoOrigen` (Task 8) en 10; `ArchivoImagenKey` se mueve a `outbound` en Task 4 (el Step 1 de Task 3 la prueba allí; el executor la crea directamente en `outbound/archivo.go` desde Task 2 para no mover después — `ArchivoImagenKey` vive en `outbound` desde Task 2).
- **Proporción:** código solo como firmas, tablas de prueba y nombres; sin cuerpos.

## Ambigüedades del spec y decisiones tomadas

1. Envelope/campo de búsqueda: el spec dice "buscador"; el parámetro real es `search` (no `q`). Se conserva.
2. Item de Archivo con `situacion: null` choca con `VentaDTO.Situacion string`: se resuelve con un DTO de listado que sombrea los campos (Task 11, con prueba de esquema y plan B de struct plano).
3. "total = PRECIO_TOTAL" no tiene casilla en `montos`: va a `contado` si CONTADO, a `anual` si no, más `precio_total` explícito.
4. `showRankingScoreDetails`: el spec lo pide, pero §5.4-3 decide "aprox." por texto; se pasa el parámetro y no se lee (YAGNI).
5. Charset `NONE` en todas las columnas legacy (medido): lectura desnuda + `decodeLegacyText` (UTF-8 válido se respeta, si no Win1252).
6. `img_id` se trata como cadena opaca validada (formato no medido en prod).
7. Crop de 8 palabras; marcadores `U+E000/U+E001`; páginas de reconciliación de Archivo de 500 por keyset.
8. Con Meili caído y `origen=archivo`: página vacía, sin 503.
