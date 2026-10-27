# Evidencia — visitas, compromisos y avisos

Registro de hechos y su prueba sobre las visitas de cobranza: el envío desde el
teléfono (`PendingVisitsWorker`), el contrato `POST/GET /v2/visitas`, la tabla
`MSP_VISITAS` y sus fotos, y lo que construyen encima los planes de visitas
P1 (envío blindado), P2 (compromisos) y P3 (tareas y avisos). Hechos solo del
teléfono van en [`app-android.md`](app-android.md) y se citan desde aquí.

El diseño y las reglas viven en
[`../registro-de-evidencia.md`](../registro-de-evidencia.md). El spec que
origina estas entradas es
[`../superpowers/specs/2026-10-15-visitas-compromisos-avisos-design.md`](../superpowers/specs/2026-10-15-visitas-compromisos-avisos-design.md)
(§3.2 huecos, §9.2 entradas, §10 consultas).

## Los cuatro niveles

| Nivel | Qué significa | Qué tiene que enseñar |
|---|---|---|
| **MEDIDO** | Se ejecutó y hay salida | La salida, el comando o la consulta, la fecha, **dónde** (dev / producción / prueba) y un **control positivo** |
| **LEÍDO** | Está escrito en el código | `archivo:línea`. No se ejecutó |
| **INFERIDO** | Se deduce de lo leído | De qué se deduce, y **qué lo volvería MEDIDO** |
| **SUPUESTO** | Nadie lo revisó | Nada. Es una creencia, y se marca como tal |

Las visitas no mueven dinero (spec §7.2), pero P1 decide cuándo el teléfono
**suelta** una visita, y una visita soltada sin prueba se pierde en silencio.
Por eso aquí rige la regla de dinero de `CLAUDE.md` §8: **nada por debajo de
MEDIDO justifica un cambio**, y **una ausencia no es un hallazgo** hasta enseñar
el control positivo que demuestre que la búsqueda habría encontrado el caso.

## Cómo se cita desde el código

El identificador (`E-VIS-003`) se cita desde el comentario que explica por qué
el código o la prueba es así, desde el nombre de la prueba o desde el mensaje
del commit:

```go
// E-VIS-003: POST /visitas no tiene el tope de 1 MiB de Huma (RawBody).
func TestE2E_EVIS003_PostVisitasNoTieneElTopeDeHumaDeUnMiB(t *testing.T) {
```

Los números son correlativos y **nunca se reutilizan ni se renumeran**. Lo
refutado **no se borra**: cambia de estado a REFUTADA y se queda.

Alias de rutas (`PVW`, `VUC`, `RTS`, `HUMA`, …): los de spec §0.3.

**Siguiente identificador libre: `E-VIS-075`** (`E-VIS-071`…`E-VIS-074` son de `feat/visitas-p1-envio`). (`E-VIS-070` es de la Tarea 12 de P2, 2026-10-19: verificado libre con `git grep` en todas las `refs/heads` de msp-api y msp-app-kt. `E-VIS-069` es de la Tarea 11 de P2, 2026-10-19: verificado libre con `git grep` en todas las `refs/heads` de msp-api y msp-app-kt. `E-VIS-068` es el hallazgo de autorización por zona de T10, 2026-10-19, verificado libre igual. `E-VIS-067` es del PLAN medido por el revisor de T10, 2026-10-19, verificado libre en todas las `refs/heads` de msp-api y msp-app-kt. `E-VIS-066` es de la Tarea 10 de P2, 2026-10-18: verificado libre con `git grep` en todas las `refs/heads` de msp-api y msp-app-kt; solo aparecía como "siguiente libre" en esta línea. `E-VIS-060`…`E-VIS-065` son del adversario
de la marca de bajada, Tarea 9 de P2, commit `3606e0f`, 2026-10-18: verificados libres con
`git grep` en todas las `refs/heads` de msp-api y msp-app-kt; solo aparecían en la propia
rama del adversario. `E-VIS-056`…`E-VIS-059` son de la
Tarea 9 de P2, 2026-10-18: verificado libre con `git grep` en todas las
`refs/heads` de msp-api y msp-app-kt y en los worktrees; control positivo, el
mismo grep encuentra `E-VIS-055`. Al integrar `feat/visitas-p1-e030`
en la rama de la Tarea 9 de P2, 2026-10-18, el siguiente libre pasó al mayor de
las dos ramas. `E-VIS-052`…`E-VIS-055` son de la tercera ronda del adversario
sobre E-VIS-051; `E-VIS-030`…`E-VIS-033`, `E-VIS-042` y `E-VIS-051` son de la
Tarea 19 de P1 y del arreglo de E-VIS-030. `E-VIS-046`…`E-VIS-050` son de la
Tarea 8 de P2 y `E-VIS-043`…`E-VIS-045` de la Tarea 7 de P2, 2026-10-18.
`E-VIS-034`…`E-VIS-038` son del dominio de compromisos de P2; `E-VIS-039` sigue
reservado a ese dominio sin usarse. `E-VIS-040` y `E-VIS-041` son de
`feat/visitas-p2-t01`. `E-VIS-029` es de la revisión de la Tarea 14.
`E-VIS-018` lo reserva el plan P1 para el caos y `E-VIS-019` el plan P2 para
`MON$TIMESTAMP`; `E-VIS-020` y `E-VIS-024` son de la rama de la Tarea 6b,
`E-VIS-022` de la Tarea 5, `E-VIS-023` sin asignar por el coordinador,
`E-VIS-027` de la Tarea 16, `E-VIS-028` de la Tarea 13.)

---

### E-VIS-001 · El teléfono marca enviada una visita sin prueba del servidor (H1)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Leído:** 2026-10-15 (spec §3.2) y re-leído 2026-10-17 en `msp-app-kt`
  `feat/diagnostico-envio` (`eaa87e5c`): `VUC:66-100` (409 → DONE en :86,
  5xx → RETRY_THEN_DONE en :92, 4xx → DONE en :95); el camino v2 del worker
  está en `PVW:113-195` (antes citado como `:116-147`, se movió);
  `DEFAULT_MAX_ATTEMPTS = 10` en `PVW:362` (antes `:297`). Pruebas que fijan
  el defecto: `PendingVisitsWorkerV2Test`
  `v2_422_validation_marks_done_because_captured_server_side`,
  `v2_403_marks_done`, `v2_5xx_at_cap_marks_done`.
- **Qué marca y en qué intento** (LEÍDO en `VUC:66-100` y `PVW:113-195`; la
  fila del 500 está MEDIDA abajo):

  | Respuesta | Marca `GUARDADO_EN_MICROSIP = 1` | Cuándo |
  |---|---|---|
  | 2xx | sí | intento 1 |
  | 409 | sí | intento 1 |
  | 4xx salvo 401/408/425/429 | sí | intento 1 |
  | 5xx | sí | intento 10 (`DEFAULT_MAX_ATTEMPTS`); antes, `retry` |
  | 401, 408, 425, 429 | nunca | `retry` y, en el tope, `failure` (la visita sigue pendiente) |
  | `IOException` / otra excepción | nunca | `retry` |

  El worker no mira `X-Intent-Captured` ni hace GET de existencia en ninguna
  fila.
- **Medido:** 2026-10-17, Robolectric en la Mac del desarrollador, `msp-app-kt`
  rama `feat/visitas-p1-t02` (base `feat/diagnostico-envio` `eaa87e5c`),
  `MedicionesEnvioVisitasTest` › `E-VIS-001 un 500 sin cabecera en el intento 10 marca la visita enviada`
  (worker real, API falso que lanza HTTP 500 sin `X-Intent-Captured`,
  `maxAttempts = 10`):
  - `MEDICION E-VIS-001 500 intento 1 -> Retry GUARDADO=0`
  - `MEDICION E-VIS-001 500 intento 10 -> Success {mOutputData=Data {}} GUARDADO=1`
- **Control positivo:** el mismo 500 en el intento 1 no marca (arriba), y un
  2xx sí marca: `MEDICION E-VIS-001 control 2xx -> Success … GUARDADO=1`.
- **Dos caminos en que el servidor rechaza y no deja fila** (MEDIDO
  2026-10-17, en proceso, sin base, `cmd/api/visitas_cadena_test.go`, cadena
  `BodyLimit → MinAppVersion → captura afuera → authn → captura adentro →
  router de visitas` con la config real de captura de visitas, ver E-VIS-003):
  - **(a) `MinAppVersion`.** Va en la cadena raíz, antes de la captura
    (`internal/platform/middleware/appversion.go:50`; montado en
    `cmd/api/server.go:210`, la captura de visitas en `:364`; el verificador citó `:211`). Con
    `MIN_APP_VERSION=9.0.0` y `X-App-Version: 2.20.0`:
    `HTTP 409 X-Intent-Captured="" {… "code":"app_version_no_soportada"}` y
    **0 llamadas** a `Store.Save`
    (`TestEVIS001_MinAppVersionRechazaConConflictoSinFilaEnLaBandeja`).
    Controles en la misma prueba: con `MIN_APP_VERSION` vacío la visita da
    201; y la misma cadena **sí** captura un 422 (`visita_tipo_invalido`,
    1 fila, `X-Intent-Captured` con el id de la fila). Rojo comprobado: con
    `MinAppVersion` movido detrás de la captura, la prueba falla ("el 409 de
    versión no pasa por la captura"). El teléfono de hoy marca ese 409 en el
    intento 1 (tabla de arriba): la visita se pierde sin fila.
  - **(b) `Store.Save` falla.** `saveIntent` registra el error y devuelve
    `false` (`internal/platform/failedintent/failedintent.go:1092-1106`); la
    respuesta sale igual. Con un `Store` que falla:
    `HTTP 422 X-Intent-Captured=""`, `Save` llamado, **0 filas**
    (`TestEVIS001_StoreQueFallaDejaElRechazoSinFila`). Control: con `Store`
    sano el mismo cuerpo da 422 con 1 fila y `X-Intent-Captured` lleno. El
    teléfono marca ese 4xx en el intento 1.
- **Corrige un comentario:** `VUC:76` dice "POST /v2/visitas cannot currently
  return HTTP 409 at all". Es falso: `MinAppVersion` lo devuelve (camino (a)).
- **Sin verificar:** el valor de `MIN_APP_VERSION` en producción es
  **SUPUESTO** (vacío desactiva el filtro, `appversion.go:40-44`). Lo lee
  `visitas-p1-prod.bat` (`findstr /i MIN_APP_VERSION C:\msp-api\run.bat`).
- **Lo usa:** P1 (quitar `VisitUploadClassifier` del modo v3; Tareas 9 y 11).
  El tiempo hasta el décimo intento es E-APP-071 (≥ 4.26 h).

### E-VIS-002 · Reenvío del mismo id con datos distintos devuelve 201 con la fila vieja y descarta lo nuevo (H6)

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-10-15, `REG:44-54`.
- **Qué lo vuelve MEDIDO:** prueba e2e en dev: dos `POST` con el mismo id y
  `nota` distinta; el segundo da 201 y la fila conserva la primera nota.
  Control positivo: un id nuevo sí guarda su nota.
- **Lo usa:** P2 (contrato de visitas 3, §5.2.3).

### E-VIS-003 · `POST /visitas` responde 413 desde 1 MiB (H7)

- **Nivel:** MEDIDO · **Estado:** REFUTADA
- **Afirmación original (spec §3.2 H7):** Huma pone `MaxBodyBytes = 1 MiB` por
  omisión (`HUMA:1378-1382`) y responde 413 al alcanzarlo (`HUMA:2127-2128`),
  así que una visita con fotos ≥ 1 MiB recibe 413.
- **Por qué es falsa (LEÍDO 2026-10-17):** Huma solo llama a
  `ensureMaxBodyBytes` cuando el input tiene un campo `Body`
  (`HUMA:1318-1325`; es la única llamada, `HUMA:1324`). `CrearVisitaInput`
  declara `RawBody []byte` y no `Body` (`internal/visitas/infra/visitashttp/dto.go:119-123`),
  así que `op.MaxBodyBytes` queda en 0 y `readBody` no aplica tope
  (`HUMA:2124-2130`). El propio `dto.go:106-108` lo dice: el cuerpo queda
  "bounded by the global BodyLimit".
- **Medido:** 2026-10-17, dev, router en proceso (`httptest`, sin base), rama
  `feat/visitas-p1-t02` sobre `f42d9ac`,
  `go test ./internal/visitas/infra/visitashttp/ -run TestE2E_EVIS003 -v -count=1`
  tras `go clean -testcache` → `PASS` (2 pruebas):
  - `TestE2E_EVIS003_PostVisitasNoTieneElTopeDeHumaDeUnMiB`:
    `/visitas: cuerpo de 1048575 bytes -> HTTP 422`,
    `1048576 -> HTTP 422`, `2097152 -> HTTP 422`; los tres 422 son
    `"fecha no es una fecha-hora RFC3339 válida"`: el cuerpo se leyó entero y
    llegó al decodificador.
  - **Control positivo** (misma prueba): una operación Huma con `Body`
    tipado y el mismo cuerpo da `/control: 1048575 bytes -> HTTP 204` y
    `1048576 bytes -> HTTP 413 … "request body is too large limit=1048576 bytes"`.
    La medición sí ve el 413 de Huma cuando existe.
- **Lo que sí rige, sin la captura (MEDIDO, misma corrida):**
  `TestE2E_EVIS003_PostVisitasSobreElBodyLimitGlobal`, con
  `middleware.BodyLimit(10 MiB)` delante del router solo (el de
  `cmd/api/server.go:203`, `HTTP_MAX_BODY_SIZE_MB` = 10 por omisión,
  `config.go:428`): `10485760 bytes -> HTTP 422` (control: cabe) y
  `10485761 bytes -> HTTP 500 … "cannot read request body"`. **No es 413**:
  `http.MaxBytesReader` corta y Huma convierte el error en 500
  (`HUMA:2131-2137`), aunque el comentario de `middleware.go:170-171` promete
  413.
- **Lo que sí rige en la cadena de `server.go`, por formato (MEDIDO
  2026-10-17, en proceso, sin base):** `cmd/api/visitas_cadena_test.go`
  arma `BodyLimit(10 MiB) → MinAppVersion → captura afuera → authn (usuario
  plantado) → captura adentro → visitashttp.MountRouter` con lo real de
  `cmd/api`: `provideFailedIntentCapturas(...).Visitas` (con
  `FAILEDINTENT_MAX_MULTIPART_BYTES` = 50 MiB por omisión, `config.go:191`),
  `captureAroundAuth`, `authhttp.NewAuthnMiddleware`, `MinAppVersion` y
  `BodyLimit`; `Store`, `Blob` y repos de visitas son falsos en memoria.
  **No monta `provideRootHandler`** (pide 25 dependencias de todos los
  módulos): replica su orden de montaje para visitas (`server.go:196-211`
  y `:364-378`); si ese orden cambia, la réplica no se entera.
  `go test ./cmd/api/ -run TestEVIS00 -v -count=1` → 4 pruebas PASS.
  - **JSON** (`TestEVIS003_CadenaJSONSeRompeEnLos256KiBDeLaCaptura`): la
    captura lee el cuerpo con tope de 256 KiB (`DefaultBodyCapBytes`,
    `failedintent.go:79`) y **le pasa al handler el cuerpo ya truncado**
    (`failedintent.go:664-676`, `:1220-1235`). `204800 B -> HTTP 201`, sin
    fila (control); `262208 B -> HTTP 422 visita_body_json_invalido`, con
    `X-Intent-Captured` y **1 fila con `BodyTruncated=true`** cuyo cuerpo
    guardado son 256 KiB exactos (`normaliseBody` lo envuelve como cadena,
    `failedintent.go:1382-1397`). Con la tabla de E-VIS-001, el teléfono
    marca ese 422 en el intento 1, y la fila no basta para reenviar la
    visita (le falta el final del cuerpo). Coincide con lo que midió el
    verificador independiente en su copia (`verif_cadena_test.go`).
  - **Multipart** (`TestEVIS003_CadenaMultipartSeRompeEnLos10MiBDelBodyLimit`):
    la captura no trunca (va a blob). `10482452 B -> HTTP 201`, sin fila
    (control); `10487572 B -> HTTP 500 "cannot read request body"
    ("http: request body too large")`, con `X-Intent-Captured` y **1 fila**.
    El teléfono reintenta el 500 y lo suelta en el intento 10.
- **Sin verificar:** cuánto pesa hoy la visita más grande en producción (Q4,
  E-VIS-008), y si algún teléfono manda JSON de más de 256 KiB (una visita
  JSON sin fotos con `NOTA` ≤ 10,000 caracteres no llega ahí: INFERIDO).
- **Qué la volvería cierta:** declarar `MaxBodyBytes` en la operación
  `crear-visita` (`RTS:194-207`).
- **Lo usa:** P1 Tarea 6 (`MaxBodyBytes` explícito, condicionado a esta
  entrada): el supuesto que la justificaba no se sostiene. La reemplaza la
  Tarea 6b (E-VIS-020). Las dos pruebas `TestEVIS003_Cadena*` siguen midiendo
  la cadena de antes (`opcionesCadena{sinTope: true}`).

### E-VIS-004 · `cleanupBlobs` puede borrar el archivo de una fila confirmada por otro intento (H11)

- **Nivel:** MEDIDO (dev: en proceso con fallas inyectadas y contra el API dev
  real con Firebird dev, medición d) · **Estado:** VIGENTE (cerrado en código
  por la P1 Tarea 4; lo que sigue sin medir está abajo). Compuerta "antes"
  2026-10-17: PARCIAL con el mecanismo solo, SOSTIENE tras la medición (d).
- **Leído:** 2026-10-15, clave determinista `RCI:72-77`; limpieza
  `RCI:126-128`, `:245-250`. Releído 2026-10-17 sobre `ba4d6cb`: la clave la
  arma la capa HTTP sin nada por intento
  (`internal/visitas/infra/visitashttp/multipart_helpers.go:341-346`,
  `"visitas/<visita_id>/<imagen_id><ext>"`); la lectura previa no toma candado
  (`RCI:106`, `:139-167`); la limpieza borra **todas** las claves que el
  intento escribió (`RCI:121`, `:127`, `:245-250`).
- **La colisión sola NO lo produce (LEÍDO 2026-10-17):** la transacción es
  READ COMMITTED **WAIT** (`internal/platform/firebird/transaction.go:67` →
  `sql.LevelReadCommitted` → `isc_tpb_wait` en
  `nakagami/firebirdsql@v0.9.19/transaction.go:44-51`), así que el segundo
  intento espera al primero; el PK duplicado vuelve `ErrVisitaYaExiste`
  (`visitasfb/repo.go:91-96`) y se recarga la fila (`RCI:292-295`), y
  `ErrImagenYaExiste` se absorbe (`RCI:320-323`). Para borrar el archivo del
  otro, el intento tiene que fallar por **otra** causa después de escribir su
  blob. `TestRegistrarVisitaConImagenes_CarreraConcurrenteSeAbsorbe` solo
  cubre la colisión.
- **Medido:** 2026-10-17, Mac del desarrollador, sin base (fakes en proceso),
  rama `feat/visitas-p1-t04` sobre `ba4d6cb`, tras `go clean -testcache`:
  `go test ./internal/visitas/app/ ./internal/visitas/infra/visitashttp/ ./cmd/api/ -run EVIS004 -count=1 -v`
  → `PASS`. Interleaving: el intento A guarda su foto en la clave K; dentro de
  la ventana de A (antes de su transacción, o en el `Store` de una foto
  posterior) corre completo el intento B —misma visita, misma foto—, cuya
  lectura previa no ve nada, guarda en la **misma** K y confirma su fila; luego
  A falla y su limpieza borra K.
  - Capa HTTP, con la clave determinista de entonces
    (`TestHTTP_CrearVisita_Multipart_EVIS004_IntentoFallidoBorraElBlobConfirmado`,
    renombrada en el arreglo a `…IntentoFallidoNoBorraElBlobConfirmado`):
    - `A vence esperando conexión del pool`: `A=500 B=201 claveConfirmada=visitas/<v>/<i>.jpg blobsEnDisco=[] deletes=1 blobDeBSigue=false`
    - `A falla al guardar una foto posterior` (`io.ErrShortWrite` en el 2.º
      `Store`): `A=500 B=201 … blobsEnDisco=[] deletes=1 blobDeBSigue=false`
  - Servicio
    (`TestRegistrarVisitaConImagenes_EVIS004_CleanupDeOtroIntentoBorraElBlobConfirmado`),
    misma clave: `ctx` vencido esperando conexión del pool, error de Firebird
    antes del insert y `Store` fallido en la 2.ª foto → las tres con
    `borradas=[K] blobDeBSigue=false`.
  - **Rótulos corregidos (2026-10-17, verificador):** la primera versión decía
    "A se corta esperando el candado" y "lock conflict". En el orden simulado B
    ya confirmó antes de que A abra su transacción, y la transacción es WAIT:
    A no tiene candado que esperar. Lo que sí tiene esa forma es el contexto
    vencido esperando conexión del pool o un error de Firebird antes del
    INSERT. Los datos medidos no cambian; cambian los nombres.
  En todos los casos con falla, la única fila de imagen es la de B y apunta a
  K, y K ya no está.
- **Control positivo (misma corrida):** sin falla inyectada, el mismo
  interleaving deja `A=201 B=201 blobsEnDisco=[K] deletes=0 blobDeBSigue=true`
  (HTTP) y `borradas=[] blobDeBSigue=true` (servicio): la prueba sí ve el
  archivo cuando está. Y con una clave distinta para A (`…-0123456789abcdef.jpg`)
  y la misma falla, el servicio borra solo la de A (`borradas=[claveA]`) y el
  archivo de B sigue (`blobDeBSigue=true`): el servicio ya borra solo lo que
  el intento escribió; el defecto es que la clave sea compartida.
- **Control del arreglo (experimento, no versionado):** con un sufijo
  aleatorio puesto a mano en `newStorageKeyVisita` las dos filas con falla de
  la prueba HTTP salen `blobDeBSigue=true` (la prueba FALLA, como debe al
  afirmar hoy el defecto); revertido con `git checkout`, `git diff` limpio.
- **Variante en el propio `Store` (MEDIDO 2026-10-17, misma corrida):**
  `FilesystemProvider.Store` reemplaza el archivo de la clave con `rename` y,
  si después falla el `.meta`, hace `os.Remove(target)`
  (`internal/ventas/infra/storage/filesystem.go:119-126`, el proveedor que usa
  visitas por `cmd/api/visitas_wiring.go:42-44`). Si la clave ya era la de una
  fila confirmada, ese `Remove` borra el archivo de esa fila sin pasar por
  `cleanupBlobs`.
  `TestFilesystemProvider_EVIS004_SidecarFallidoBorraElBlobQueYaEstabaEnLaClave`
  (proveedor real sobre `t.TempDir()`, falla del `.meta` por un directorio en
  su ruta, EISDIR). Esa prueba vivía en `internal/ventas/infra/storage`, que
  la guardia de aislamiento veda: se movió a
  `cmd/api/visitas_wiring_test.go` como
  `TestVisitasStorageAdapter_EVIS004_SidecarFallidoBorraElBlobQueYaEstabaEnLaClave`
  (el adaptador de producción sobre el mismo proveedor) con la misma salida:
  - `fallaElMeta=true errA=storage_meta_write_failed: … is a directory blobSigue=false`
  - **Control:** `fallaElMeta=false errA=<nil> blobSigue=true`.
  En producción la causa del `.meta` fallido sería otra (disco lleno,
  permisos); no se midió. Con una clave por intento, el `Remove` solo afecta a
  la del intento.
- **Orden (c) MEDIDO contra el API dev real (medición d, 2026-10-17):** la
  corrió el coordinador con `h11-medir.sh` (scratchpad de la sesión), respaldo
  previo `antes-visitas-p1-a-h11`, ids de prueba con prefijo
  `e7c40004-0000-4000-8000-`, retenedor isql con el PK de la foto sin
  confirmar.
  - **Defecto** (A cortado por `curl --max-time 5`): `12:56:15 A retenido`,
    `K EXISTE bytes=14` (bytes de A) y `MON$STATEMENTS` con el
    `INSERT INTO MSP_VISITAS_IMAGENES` de A en espera; `12:56:18 B esperando a
    A`, `K EXISTE bytes=24` (B sobrescribió) y el `INSERT INTO MSP_VISITAS` de
    B en espera; luego `A curl_exit=28`, `B http=201`, **`12:56:20 K NO
    EXISTE`**, y en la base la fila de la foto con
    `STORAGE_KEY=visitas/…d001/…d0a1.jpg SIZE_BYTES 24`: la fila confirmada
    apunta a un archivo que no existe. A dejó además una fila
    `MSP_FAILED_INTENTS` (`HTTP_STATUS 500`).
  - **Control** (A no se corta): `A http=201`, `B http=201`, `K EXISTE bytes=24
    md5=4a12…` (el de B).
  - **Medido de paso:** en el control la fila confirmada es la de A y dice
    `SIZE_BYTES 14`, pero el archivo en K es el de B (24 B). Una fila
    confirmada puede apuntar a bytes de otro intento **aunque nada falle**. La
    clave por intento también cierra eso.
  - **Texto original de este punto (era INFERIDO, se conserva):** A está dentro de su transacción con
  el INSERT de la visita hecho y sin confirmar; la lectura previa de B (READ
  COMMITTED) no lo ve; B guarda K encima del archivo de A y espera el candado
  de A; A se cancela, revierte y su limpieza borra K; B confirma una fila que
  apunta a nada. LEÍDO para diseñar su medición en dev (medición d): el driver
  no ve la cancelación (`internal/platform/firebird/driverwrap.go:370`, `:383`,
  `:403`), así que la sentencia de A sigue esperando hasta que el candado se
  suelte, y luego `database/sql` rechaza el `Commit` con el `ctx` cancelado.
  INFERIDO (Go 1.25, `net/http/server.go:701-734`): el `ctx` de una petición
  también se cancela al cerrar el cliente y al vencer `HTTP_READ_TIMEOUT`
  (10 s en dev), porque la lectura de fondo falla por el plazo de lectura. Lo
  volvería MEDIDO la medición (d) del coordinador.
- **Hallazgo de la revisión de la Tarea 5 (MEDIDO por ese revisor,
  2026-10-17, copia contra Firebird dev):** POST con 2 fotos, se borra a mano
  el archivo de una, se repite el POST: el servidor contestaba 201 por replay
  puro (`existing != nil && len(pendientes) == 0`) sin reponer nada y el GET
  listaba 1 id. El teléfono v3 suelta con cualquier 2xx de ese id (spec
  §4.2-2): la foto se perdía. Es lo que H11 deja en disco.
- **El arreglo (P1 Tarea 4, 2026-10-17):**
  1. **Clave por petición:** `newStorageKeyVisita` arma
     `visitas/<visita_id>/<imagen_id>-<nonce><ext>` con 16 hex de
     `crypto/rand`, uno por petición (`multipart_helpers.go`). Guardas:
     `TestHTTP_CrearVisita_Multipart_EVIS004_IntentoFallidoNoBorraElBlobConfirmado`
     (las filas con falla pasan a `wantBlobDeB: true`) y
     `…_EVIS004_ClaveDeBlobLlevaNoncePorIntento`. Rojo al revertir el sufijo:
     las dos, más las cuatro que afirmaban la clave (reescritas con regex).
  2. **Reparación en el reenvío:** `planImagenes` lee `ListImagenes` y mira
     `Exists` de cada foto ya adjunta; sin archivo, la foto cuenta como
     pendiente, se guarda con la clave nueva y la fila se actualiza en la
     misma transacción con `ReemplazarStorageImagen` (UPDATE condicionado a la
     clave vieja; 0 filas = `ErrImagenStorageCambiado`, se absorbe). Un error
     de `Exists` aborta antes de escribir. `UPDATED_AT/UPDATED_BY` vienen de
     `Imagen.ReponerArchivo` (Go). Guardas:
     `TestE2E_VisitasMultipart_E_VIS_004_ReenvioReponeArchivoFaltante` (roja
     antes del arreglo: la fila seguía en la clave vieja y no había archivo),
     `TestE2E_VisitasImagenes_EVIS004_ReemplazarStorageEsCondicionalALaClaveVieja`
     y las pruebas de servicio `…_EVIS004_*`.
  3. **Huérfanos:** después del commit, con `context.WithoutCancel`, se borran
     la clave propia de una foto que ganó otro intento y la clave vieja de una
     reparación, **solo si la fila ya no la nombra** (se relee la fila antes de
     borrar). Guarda:
     `TestRegistrarVisitaConImagenes_EVIS004_DosIntentosConcurrentesDejanUnSoloArchivo`.
- **Sin verificar:** la frecuencia en producción (cuánto tiempo queda A
  retenido y de dónde sale B); cuántas filas de `MSP_VISITAS_IMAGENES` apuntan
  hoy a un archivo inexistente (Q4c, E-VIS-008); la cancelación por
  `HTTP_READ_TIMEOUT` (INFERIDO arriba); qué hace Firebird con dos
  reparaciones concurrentes de la misma foto (con READ CONSISTENCY el UPDATE
  perdedor debería reevaluar y dar 0 filas; si en cambio diera un conflicto de
  actualización, la petición sería 5xx y el teléfono reintentaría: no medido);
  y si el teléfono reenvía bytes idénticos (la reparación toma tamaño y MIME
  del archivo nuevo).
- **Qué la refutaría:** que con la clave determinista la prueba HTTP deje
  `blobDeBSigue=true` en las filas con falla, o que la medición (d) repetida
  deje K en disco con A cortado.
- **Lo usa:** P1 Tarea 4 (cerrada en código). Las filas con falla de la prueba
  HTTP son la prueba roja al revertir el nonce.

### E-VIS-005 · Cuántas visitas rechazadas hay en la bandeja, por código, y cuántas no están en `MSP_VISITAS` (Q1)

- **Nivel:** LEÍDO (consulta lista) · **Estado:** PENDIENTE de control positivo en dev y de producción
- **Consulta:** Q1a/Q1b/Q1c de `scripts/medicion/visitas-p1-prod.sql`
  (copiadas de spec §10).
- **Corrida en dev (sin control positivo, no es hallazgo):** 2026-10-17
  17:16 UTC, contenedor `mueblera-firebird`, `scripts/medicion/visitas-p1-dev.sql`,
  sin ningún `SQLSTATE`: Q1a sin filas; Q1b `FILAS 0`, `LLAVES 0`; Q1c
  `PERDIDAS_EN_BANDEJA 0`. Un cero sin control no prueba nada.
- **Control A no se pudo correr (2026-10-17):** el API dev no arranca
  (`fb-event-listener`, timeout en `MaxSeqID`); se diagnostica aparte. Sigue
  pendiente.
- **Control positivo pendiente (escribe en dev):** provocar
  un 422 de visita contra el API dev con `Idempotency-Key`
  `11111111-1111-4111-8111-111111111111` y ver que aparece en Q1a, sube Q1b y
  Q1c en 1; luego borrar la fila con
  `scripts/medicion/visitas-p1-dev-control-a-limpieza.sql` (previo
  `visitas-p1-dev-control-a-ver.sql` para descartar conexiones zombi).
- **Control estructural de apoyo (MEDIDO por el verificador, dev,
  2026-10-17 17:35 UTC):** el mismo predicado de Q1b sobre
  `PATH STARTING WITH '/v2/cobranza/pagos'` da 6 filas con 3 llaves: la
  consulta sí cuenta filas y llaves cuando existen. **No reemplaza** al
  control A, que es el único que prueba el camino de visitas de punta a
  punta.
- **Q1c es una COTA INFERIOR.** Solo ve los rechazos que dejaron fila. Los
  dos caminos sin fila de E-VIS-001 (409 de `MinAppVersion` y `Store.Save`
  que falla) no aparecen aquí aunque el teléfono haya soltado la visita.
- **Producción:** pendiente (dueño), `scripts/medicion/visitas-p1-prod.bat`.
- **Lo usa:** P1 (cuántas visitas soltó H1 sin que nadie las tenga).

### E-VIS-006 · Duplicados lógicos desde 2026-08-13 (Q2)

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** REPORTADO 15,022 filas duplicadas en dev; `infra.md:641-644`
  (dentro de E-INF-014): tres pares en dev, zona 2990693.
- **Qué lo vuelve MEDIDO:** Q2 de spec §10 en producción, con los tres pares
  de E-INF-014 como control positivo en dev.
- **Lo usa:** P2.

### E-VIS-007 · Versión de UUID de `MSP_VISITAS.ID` por mes (Q3)

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** el teléfono genera UUID v3 determinista (`IDV:66-67`); el servidor
  `uuid.New` (v4).
- **Qué lo vuelve MEDIDO:** Q3 de spec §10 en producción; control positivo: un
  id v3 y uno v4 insertados en dev salen con `3` y `4`.
- **Lo usa:** P2.

### E-VIS-008 · Fotos con fila y sin archivo; tamaño máximo por visita (Q4)

- **Nivel:** LEÍDO (consulta lista) · **Estado:** PENDIENTE de producción
- **Consultas:** Q4a/Q4b en `scripts/medicion/visitas-p1-prod.sql`; Q4c en
  `scripts/medicion/visitas-p1-prod-claves.sql`, comparada contra el disco
  por `visitas-p1-prod.bat` con una clave inventada
  (`visitas/00000000-0000-0000-0000-000000000000/x.jpg`) como control positivo
  (tiene que salir `SIN ARCHIVO`).
- **Corrida en dev:** 2026-10-17 17:16 UTC, sin `SQLSTATE`: `FOTOS 0`,
  `MAX_FOTO <null>`, `MAX_POR_VISITA <null>`; Q4c sin claves. Dev no tiene
  fotos de visitas: no hay nada que medir ahí. La comparación con disco del
  `.bat` es PowerShell y **no se corrió** (no hay Windows en dev).
- **Lo usa:** P1 (Tarea 6 junto con E-VIS-003; Tarea 4).

### E-VIS-009 · Visitas `GUARDADO_EN_MICROSIP = 1` en teléfonos que el servidor no tiene (Q5, Q5b)

- **Nivel:** SUPUESTO · **Estado:** PENDIENTE (depurador remoto, con autorización del dueño)
- **Qué lo vuelve MEDIDO:** Q5 en el teléfono (`SELECT ID FROM Visit WHERE
  GUARDADO_EN_MICROSIP = 1`) y Q5b en producción en tandas de ≤ 120 ids, con un
  id que sí existe como control positivo (plan P1 Tarea 2, paso 9).
- **Lo usa:** P1 (reconciliación inversa, Tarea 13).

### E-VIS-010 · Promesas y citas que solo existen en el teléfono, por teléfono (Q5, H4)

- **Nivel:** LEÍDO · **Estado:** PENDIENTE de medición en aparato
- **Leído:** 2026-10-15, columnas en `VDAO:27-31`; `CrearVisitaBody` sin ellas
  (`V2API:126-140`); `MSP_VISITAS` sin ellas
  (`000047_create_msp_visitas.up.sql:70-84`).
- **Qué lo vuelve MEDIDO:** Q5 (`PROMESA_FECHA IS NOT NULL OR CITA_FECHA IS NOT
  NULL`) por depurador remoto.
- **Lo usa:** P2.

### E-VIS-011 · Nadie más que este API escribe en `MSP_VISITAS` (Q6)

- **Nivel:** MEDIDO en dev (controles B y C con control positivo; sensibilidad de Q6c) · **Estado:** PENDIENTE de producción
- **Afirmación, acotada:** "en producción no se detectó otro escritor de
  `MSP_VISITAS`, con una sensibilidad de ~91 % por fila (Q6c) y una ventana
  de muestreo de ~5 min (Q6f)". **No** "nadie más escribe": eso no lo puede
  probar ninguna de estas consultas (ver falsos negativos abajo).
- **Por qué Q6a no basta:** Q6a busca ids que no sean versión 3 ni 4. Las
  filas que escribió Node también son UUID v4 (medido en dev por el
  verificador; consulta suelta de este autor, 2026-10-17: `MSP_VISITAS` dev
  tiene 226,759 filas, versión `4` = 226,753 y `3` = 6). Un Node escribiendo
  hoy pasaría Q6a en limpio. Q6a se queda como control barato, no como
  prueba.
- **Huella del API por cada POST (LEÍDO 2026-10-17):** no hay. El grupo de
  visitas monta solo captura y authn, sin el middleware de idempotencia
  (`cmd/api/server.go:364-378`), así que `MSP_IDEMPOTENCY_KEYS` no registra
  visitas; el módulo no tiene outbox (`grep` de `outbox|Enqueue|idempotency`
  en `internal/visitas` sin código que escriba). La única escritura es el
  `INSERT INTO MSP_VISITAS` (`visitasfb/repo.go:56-63`, y
  `MSP_VISITAS_IMAGENES` con fotos). El discriminador tiene que salir de la
  fila misma o del motor.
- **Discriminador 1, la forma de la fila (Q6c):** el API Go no puede escribir
  `COBRADOR`/`TIPO_VISITA`/`NOTA` con espacios al inicio o al final, ni `NOTA`
  vacía (la escribe `NULL`), ni `CLIENTE_ID <= 0`
  (`domain/safe_string.go:64-90`, `domain/visita.go:98-130`,
  `visitasfb/repo.go:255-260`; igual en `f7765c7`, el binario de agosto, y
  desde que nació el módulo el 2026-07-29). Se compara con `CHAR_LENGTH`
  porque Firebird ignora los espacios finales en `<>`.
  - **Sensibilidad MEDIDA en dev, solo lectura**, 2026-10-17 17:49 UTC,
    filas con `FECHA` anterior al cutover (2024-09-12 … 2026-02-19, era de
    Node): **206,501 de 226,746 (91.1 %)** tienen una forma que Go no
    produce; solo 2026: 27,120 de 29,929 (90.6 %). Lo que más pesa es
    `NOTA = ''` (172,030) y `NOTA` con espacios (34,380); `COBRADOR` con
    espacios 4,970; `TIPO_VISITA` con espacios 0. Que esas filas sean de Node
    es INFERIDO (son anteriores al primer despliegue de Go). Desde el cutover,
    en dev: 13 filas, **0** con forma imposible para Go.
  - Node nunca escribió `NOTA` nula: 0 de 226,746 filas de la era Node en
    dev (medido por el verificador de la compuerta, 2026-10-17). Go escribe
    `NULL` cuando no hay nota; es la diferencia que más pesa.
  - Lectura: un Node que escriba unas pocas visitas tiene ~90 % de
    probabilidad por fila de salir aquí.
- **Discriminador 2, el motor (Q6b, Q6e, Q6f):** Q6b agrupa conexiones por
  `MON$REMOTE_PROCESS`, `MON$REMOTE_ADDRESS` y `MON$REMOTE_PID`; Q6e lista,
  por proceso, las sentencias de otras conexiones cuyo texto contiene
  `MSP_VISITAS`. `visitas-p1-prod.bat` corre las dos **en cada una de las 30
  muestras** (`visitas-p1-prod-muestreo.sql`, una cada ~10 s).
  - **Hay que correrlo como SYSDBA o con `MONITOR_ANY_ATTACHMENT`.** Sin eso
    MON$ solo ve las conexiones propias y todo sale limpio por ceguera. Cada
    muestra imprime `CURRENT_USER`.
  - **Control positivo dentro de producción:** cada muestra cuenta
    `CONEXIONES_DEL_API` (conexiones con `MON$REMOTE_PROCESS CONTAINING
    'msp-api'`). El driver manda como proceso la ruta del ejecutable
    (`firebirdsql@v0.9.19/wireprotocol.go:965-985`) y el API vive en
    `C:\msp-api\`. **Una muestra sin el API (`CONEXIONES_DEL_API = 0`) es
    inválida**: o no se ven conexiones ajenas, o el API no estaba
    conectado. En dev, 2026-10-17 17:59 UTC, la muestra dio 0, como debe
    con el API dev apagado; que el marcador cuente 1 con el API arriba no se
    midió (requiere levantar el API dev).
  - **Control positivo MEDIDO en dev, solo lectura**, 2026-10-17 17:50 UTC:
    sin carga, Q6f sin filas; con otra conexión TCP corriendo un `SELECT` de
    solo lectura sobre `MSP_VISITAS`, Q6f devolvió
    `MON$REMOTE_PROCESS /usr/local/firebird/bin/isql`,
    `MON$REMOTE_ADDRESS 127.0.0.1/44276`, `MON$STATE 1`, `N 1`; al terminar,
    sin filas de nuevo. El muestreo sí ve a otro proceso tocando la tabla.
  - Solo ve lo que ocurre durante las ~5 min de muestreo, más las
    sentencias preparadas que un pool mantenga abiertas.
- **Falsos negativos conocidos** (enumerados por el verificador; ninguno
  medido):
  1. El 8.9 % de las filas de Node tiene forma limpia: Q6c no las ve.
  2. La mezcla de teléfonos (versiones, notas vacías o no) que mandaría un
     Node hoy no se midió; el 91 % es de la era Node, no de la flota actual.
  3. Q6c filtra por `FECHA` de negocio (la del teléfono), no por el momento
     de escritura: una fila escrita hoy con una fecha anterior al cutover no
     entra.
  4. Un escritor que normalice como Go (recorte, `NOTA` nula) es invisible
     a Q6c.
  5. La fecha de Q6d (2026-09-22) es REPORTADA, no verificada.
  6. Q6f solo ve ~5 min.
  7. Una conexión que escribe y cierra entre muestras no deja sentencia
     ociosa que ver.
  8. `MON$REMOTE_PROCESS` puede llegar nulo (en dev las conexiones internas
     del motor lo dan nulo); en ese caso hay que mirar `MON$REMOTE_ADDRESS`
     y `MON$REMOTE_PID`, por eso Q6b los trae.
- **Discriminador auxiliar (Q6d):** `TIPO_VISITA` fuera del catálogo cerrado
  desde el 2026-09-25. El catálogo cerrado entró con `677618a` y está en
  `92acc4a`, desplegado el 2026-09-22 según la bitácora del dueño (fecha
  **REPORTADA**, no verificada en el servidor). Va agrupado por valor para
  descartar falsos positivos por acentos o charset.
- **Corrida en dev de `visitas-p1-dev.sql` (solo lectura, sin `SQLSTATE`),**
  2026-10-17 17:50 UTC: Q6a `N 0`; Q6b `<null>`/`<null>` `N 3` (conexiones
  internas del motor); Q6c `NO_GO 0`; Q6d y Q6e sin filas.
- **Control positivo de Q6c, MEDIDO en dev:** 2026-10-17, lo corrió el
  coordinador de la Tarea 2 con autorización del dueño, después del respaldo
  `antes-visitas-p1-controles-abc` (2.7 GB, terminado sin error).
  `scripts/medicion/visitas-p1-dev-control-c.sql` (versión 1: fila "como
  Node" con `NOTA = ''` y `COBRADOR` con espacio final, insert directo sin el
  API, en una transacción que se revierte): **`NO_GO 1` dentro de la
  transacción** (la línea base era 0) y **`CONTROL 0` tras el `ROLLBACK`**.
  Q6c sí ve una fila escrita fuera del API.
- **Controles B y C versión 2, MEDIDOS en dev:** 2026-10-17, los corrió el
  coordinador de la Tarea 2 con autorización del dueño, sobre el mismo
  respaldo `antes-visitas-p1-controles-abc` (sin escrituras entre medio):
  - **B v2 (Q6a, id versión 1):** dentro de la transacción
    `CONTROL_DENTRO_OK 1` y **`N 1`** (`DESDE`/`HASTA` 2026-10-17 12:00:00,
    la fila de control); tras el `ROLLBACK`, `CONTROL 0` y `N 0`. Sin
    `EL_CONTROL_NO_ENTRO`. Q6a sí ve un id que no es v3 ni v4.
  - **C v2 (Q6c, fila "como Node"):** dentro `CONTROL_DENTRO_OK 1` y
    **`NO_GO 1`**; después `CONTROL 0`. Repite el resultado de C v1 con la
    fila completa.
- **Control positivo de Q6a, versión 1: INVÁLIDO (se queda como registro).** La misma
  corrida de `visitas-p1-dev-control-b.sql` (versión 1) falló en el INSERT con
  `SQLSTATE 23000 validation error for column "MSP_VISITAS"."LAT", value
  null`: `N` quedó en 0 dentro de la transacción y no probó nada; `CONTROL` 0,
  no se escribió nada. Causa (LEÍDO 2026-10-17 en `RDB$RELATION_FIELDS` de
  dev, solo lectura): en dev `MSP_VISITAS` es la tabla heredada, con
  `COBRADOR_ID`, `FORMA_COBRO_ID`, `LAT`, `LNG` y `ZONA_CLIENTE_ID` **NOT
  NULL**, no la de `000047_create_msp_visitas.up.sql:70-84` (que solo crea la
  tabla si no existe). El esquema real de producción no se leyó.
  - **Versión 2** de `control-b` y `control-c`: la fila de control copia
    todas las columnas de la visita más reciente escrita por el API desde el
    cutover y solo cambia `ID` y `FECHA` (y, en `c`, `COBRADOR` y `NOTA`).
    Traen un chequeo visible: `CONTROL_DENTRO_OK` truena con
    `conversion error from string "EL_CONTROL_NO_ENTRO"` si el INSERT no
    entró. Verificado en solo lectura, 2026-10-17 18:15 UTC: la fila fuente
    no tiene nulos en las columnas NOT NULL, y el chequeo truena con 0 filas
    y da 1 con una fila existente.
- **Producción:** pendiente (dueño). Un `NO_GO` > 0 desde el cutover, o un
  proceso que no sea el API en Q6e/Q6f, es señal de alerta.
- **Lo usa:** P1 (confía en que solo este API escribe) y P2.

### E-VIS-012 · Desfase de reloj Go↔Firebird en el servidor de producción

- **Nivel:** SUPUESTO · **Estado:** PENDIENTE
- **Qué lo vuelve MEDIDO:** comparar en el servidor de producción la hora de Go
  y `CURRENT_TIMESTAMP` de Firebird (solo lectura).
- **Lo usa:** P2 (marca segura por tiempo, spec §5.4.4).

### E-VIS-013 · La marca segura por tiempo entrega el commit tardío; sin ella no

- **Nivel:** MEDIDO (base desechable, FB 5.0.3) · **Fecha:** 2026-10-18 ·
  **Estado:** VIGENTE
- **Leído:** spec §5.4.4.
- **Nota (2026-10-18, Tarea 9):** la marca ya no es `MIN(MON$TIMESTAMP)`
  (REFUTADA, E-VIS-059) sino el retraso fijo `ahora − N` con autocomprobación
  de la escritura; su prueba de dos conexiones contra la escritura está en
  E-VIS-056.
- **Medido (Tarea 10, commit `c7b225a`) contra los CANALES REALES**
  (`SyncPorZona`, `DigestZona`, `IDsZona`, `ByIDsZona`), con la escritura de
  producción (`Repo.RunInTx` + `Insert`), dos conexiones y `N = 4 s`.
  Contenedor desechable `msp-vis-p2-t10-desechable` (`firebirdsql/firebird:5.0.3`,
  puerto 3077, base `T10-DESECHABLE.FDB` restaurada de `msp-test-db.fbk.gz` +
  migraciones 47, 50, 52-65, 66 de `feat/desempeno-pulido-2`, 67 y 68; borrado
  al terminar). Control positivo antes de cada corrida: la prueba exige
  `MSP_VISITAS.UPDATED_AT` en `RDB$RELATION_FIELDS` y se salta sin
  `VISITAS_FB_DESECHABLE=1`, con el puerto 3050 o con `MUEBLERA.FDB`.
  `internal/visitas/infra/visitasfb/sync_commit_tardio_e2e_test.go`:
  - `TestE2E_EVIS013_CommitTardioSeEntrega`: T1 estampa, inserta y queda
    inactiva N/4; T2 inserta y confirma; con la marca el sync **no** entrega T2
    todavía (control); T1 confirma con `t1 < t2` sin reintento (`intentos = 1`)
    y el sync entrega las dos; digest, ids y by-ids = {T1, T2}.
  - `TestE2E_EVIS013_InactivaMasDeNSeReintentaYSeEntrega`: T1 inactiva más de
    N; el sync entrega T2 y su cursor pasa `t1`; al confirmar, la
    autocomprobación revierte y reintenta (`intentos = 2`) y el sync la entrega.
  - `TestE2E_EVIS013_ControlPositivo_SinMarcaSePierde`: la misma secuencia con
    la marca apagada en el lector (`Upper = ahora`) **pierde** T1 en el sync
    (la prueba pasa cuando se pierde); el inventario sí la ve.
  - Matriz (arnés `t9g3` adaptado): 40 escritores con retención inactiva de
    {0, 0.1, 0.3, 0.6, 1.2}·N y un lector paginando `SyncPorZona` con
    `limit = 7` sin parar. Con marca: `confirmadas=40 perdidas=0
    reintentadas=16 inventario_igual=true`. Sin marca (control positivo):
    `confirmadas=40 perdidas=9 reintentadas=16 inventario_igual=true`.
- **Rojo al revertir:** ver E-VIS-066 (M1, M4).
- **Sin verificar:** el COMMIT lento (op_commit retenido en el cable) contra
  los canales reales: lo cubre `TestIntegracion_EVIS056_CommitLento…` con el
  lector en miniatura de T9, no repetido aquí. El COMMIT ambiguo y un salto
  del reloj hacia atrás mayor que N siguen siendo los huecos declarados de
  E-VIS-056 (los cubre el inventario).
- **Lo usa:** P2 Tareas 10, 11, 16, 18.

### E-VIS-014 · `DATE` ida y vuelta sin corrimiento

- **Nivel:** INFERIDO · **Estado:** VIGENTE
- **Leído:** spec §5.1.1.
- **Qué lo vuelve MEDIDO:** prueba en dev con dos `TZ`.
- **Lo usa:** P2 (decisión `DATE` vs `CHAR(10)`).

### E-VIS-015 · `PLAN` del predicado de bajada y su costo por zona

- **Nivel:** SUPUESTO · **Estado:** PENDIENTE
- **Qué lo vuelve MEDIDO:** `SET PLANONLY` en dev y producción (spec §5.4.2).
- **Nota (2026-10-19):** el PLAN en dev (solo PLANONLY, 13 filas) está en
  E-VIS-067; producción y el costo real siguen pendientes.
- **Lo usa:** P2.

### E-VIS-016 · El orden de `ID` es igual en `CHARACTER SET NONE` (prod) y `ASCII` (dev)

- **Nivel:** INFERIDO · **Estado:** VIGENTE (premisa corregida)
- **Leído:** la migración crea `CHAR(36) CHARACTER SET ASCII`
  (`000047_create_msp_visitas.up.sql:71`); producción `NONE` según spec §9.2
  y `000063_create_msp_visitas_imagenes.up.sql:33-40`.
- **Corrección (MEDIDO 2026-10-17, ver E-VIS-021):** en dev `MSP_VISITAS.ID`
  **también es `NONE`**, no `ASCII`: dev tiene la tabla heredada. Comparar
  el orden en dev no prueba la diferencia NONE/ASCII; haría falta una base
  recién sembrada por la migración.
- **Qué lo vuelve MEDIDO:** consulta de orden en ambos.
- **Lo usa:** P2 (cursor par).

### E-VIS-017 · Hueco de commit tardío en el sync de pagos (hallazgo lateral, DA-17)

- **Nivel:** INFERIDO · **Estado:** VIGENTE
- **Leído:** spec §5.4.4.
- **Qué lo vuelve MEDIDO:** prueba de dos transacciones contra el sync de pagos
  en dev. Solo se registra; no se arregla aquí.
- **Cruce:** se registra también como E-COB-031 en cobranza.md cuando se mida; no se arregla en este trabajo
- **Lo usa:** nadie en visitas; aviso para cobranza.


### E-VIS-021 · El `MSP_VISITAS` real de dev no es el de la migración 000047: es la tabla heredada de Node

- **Nivel:** MEDIDO (dev) · **Estado:** VIGENTE · producción PENDIENTE
- **Por qué importa:** `000047_create_msp_visitas.up.sql:60-84` solo crea la
  tabla **si no existe**. Donde ya existía (la creó Node) quedó la heredada,
  y la migración no la toca. P2 hace `ALTER TABLE` sobre `MSP_VISITAS`: tiene
  que partir del esquema real de cada base, no del texto de la migración.
- **Medido:** 2026-10-17 18:17 UTC, dev (`mueblera-firebird`), Q-ESQ1…5 al
  final de `scripts/medicion/visitas-p1-dev.sql` (solo lectura, sin
  `SQLSTATE`). Diferencias contra 000047 / 000065:

  | Columna u objeto | 000047 | Dev real |
  |---|---|---|
  | `ID` | `CHAR(36) CHARACTER SET ASCII` | `CHAR(36)` charset **NONE** |
  | `COBRADOR` | `VARCHAR(150) UTF8 NOT NULL` | `VARCHAR(150)` **NONE** `NOT NULL` **`DEFAULT ''`** |
  | `COBRADOR_ID` | `INTEGER` nulable | **`NOT NULL`** |
  | `FORMA_COBRO_ID` | `INTEGER` nulable | **`NOT NULL`** |
  | `LAT`, `LNG` | `DOUBLE PRECISION` nulables | **`NOT NULL`** |
  | `NOTA` | `VARCHAR(10000) UTF8` | `VARCHAR(10000)` **NONE** |
  | `TIPO_VISITA` | `VARCHAR(100) UTF8 NOT NULL` | `VARCHAR(100)` **NONE** `NOT NULL` |
  | `ZONA_CLIENTE_ID` | `INTEGER` nulable | **`NOT NULL`** |
  | `FECHA`, `CLIENTE_ID`, `IMPTE_DOCTO_CC_ID` | igual | igual |
  | Índices | PK (+ `IDX_MSP_VISITAS_ZONA_FECHA` de 000065) | PK, `IDX_MSP_VISITAS_ZONA_FECHA` **y `IDX_MSP_VISITAS (FECHA, ZONA_CLIENTE_ID, ID, CLIENTE_ID)`** heredado |
  | Triggers | ninguno | solo `CHECK_1130`, de sistema: el de la FK `FK_MSP_VISITAS_IMG_VISITA` (borrado en cascada desde `MSP_VISITAS_IMAGENES`) |
  | Charset de la base | — | `NONE` |

  `MSP_VISITAS_IMAGENES` en dev **sí coincide** con
  `000063_create_msp_visitas_imagenes.up.sql:64-76`: columnas, charsets
  ASCII/UTF8, NOT NULL, PK y FK `ON DELETE CASCADE` a `PK_MSP_VISITAS`.
- **Control positivo:** la misma lectura sí ve diferencias cuando las hay
  (las de arriba) e igualdades cuando no (`MSP_VISITAS_IMAGENES`); y el
  `NOT NULL` de `LAT` es el que tumbó el control B v1 (E-VIS-011,
  `SQLSTATE 23000`), que es la otra cara de la misma medición.
- **Consecuencias para P2 (INFERIDO):** una columna nueva `NOT NULL` sin
  default fallaría sobre filas existentes; las columnas de texto nuevas
  serían `NONE` si no se declara el charset, porque la base es `NONE`
  (`ENCODING_HANDLING.md` pide UTF8 explícito en `MSP_*`); y las
  comparaciones de `ID` con tablas `ASCII` cruzan charsets (000063 ya lo
  probó para la FK).
- **Producción:** pendiente; Q-ESQ1…5 van al final de
  `scripts/medicion/visitas-p1-prod.sql`. La comparación dev contra
  producción es la que decide P2.
- **Lo usa:** P2 (migraciones sobre `MSP_VISITAS`), E-VIS-016.


### E-VIS-025 · ¿Las filas 401 sin usuario de pagos y ventas sirvieron para recuperar algo? (antes de quitar esa captura, Tarea 6b)

- **Nivel:** LEÍDO (consulta lista; cruce con control en dev) · **Estado:** PENDIENTE de producción
- **Pregunta:** antes de dejar de capturar los 401, cuántas filas 401 sin
  usuario de `/v2/cobranza/pagos` y `/v2/ventas` hay, por `STATUS` y mes, y
  en cuál de tres grupos cae cada una: (a) el pago o la venta llegó después
  por otro camino; (b) la oficina la trabajó desde la bandeja; (c) nunca
  llegó.
- **Leído 2026-10-17, lo que decide cómo leer la salida:**
  - **Un 401 sin usuario no se puede reprocesar desde la bandeja.** Los tres
    caminos de replay rechazan `intent_has_no_usuario`
    (`internal/platform/failedintent/http/handlers.go:469-475`, `:542-548`;
    `replay_with_multipart_handler.go:173-178`; el porqué en
    `failedintent.go:721-730`). Por eso `retried_ok` debe dar 0 en esas filas,
    y una (b) solo puede ser que una persona la cerró a mano (`RESOLVED_BY`
    no nulo; `UpdateStatus`, `failedintent.go:305-320`).
  - **El cierre automático no deja autor.** Un 2xx posterior con la misma
    llave cierra el intento como `resolved_manual` con `RESOLVED_BY` nulo
    (`failedintent/firebird/store.go:708-741`, llamado desde
    `cerrarPorExito`, `failedintent.go:1142-1160`); para ventas, además, el
    janitor con `ResolutionChecker` (`cmd/api/failedintent_wiring.go:350-352`).
    Pagos no tiene `ResolutionChecker`.
  - **La huella del UUID:** pagos guarda el UUID del teléfono como
    `MSP_PAGOS_RECIBIDOS.ID` (`Idempotency-Key` = `datos.id`,
    `cobranzahttp/handlers_pago_recibido.go:70`;
    `ventfb/pagos_recibidos_repo.go:93-110`); ventas como `MSP_VENTAS.ID`
    (`ventas/infra/failedintents/resolution_checker.go:36-40`).
  - **El janitor borra.** Los intentos cerrados se borran 7 días después de
    `RECEIVED_AT` y todos a los 90 días (`failedintent/janitor.go:14-31`,
    `:408-416`, `PurgeOlderThan` por `RECEIVED_AT`). La medición ve solo lo
    que sobrevive: una muestra reciente. **Un (b) histórico pudo existir y ya
    no estar.**
  - Estados reales: `new`, `retried_ok`, `retried_fail`, `ignored`,
    `resolved_manual` (`failedintent.go:101-110`). Columnas de la resolución:
    `RESOLVED_AT`, `RESOLVED_BY`, `NOTES` (no hay `RESOLUTION_NOTE`). La
    consulta no imprime `NOTES` (pueden traer datos personales); solo cuenta
    cuántas la tienen.
- **Consulta:** `scripts/medicion/visitas-p1-prod-401.sql`, llamada desde
  `visitas-p1-prod.bat` con su propio `.out`. Por ruta: Q401-*-1 (por
  `STATUS` y mes, con llave, cerradas por persona, con nota, con blob),
  Q401-*-2 (grupos `a_llego_por_otro_camino`, `b_bandeja_y_existe`,
  `b_bandeja_sin_fila_con_ese_id`, `c_nunca_llego`, `z_sin_llave`), Q401-*-3
  (FIRST 20 de (b) y (c), solo ids, fecha y estado) y Q401-*-ctl.
- **Corrida en dev, solo lectura,** 2026-10-17 18:36 UTC, sin `SQLSTATE`,
  `ATORADAS 0`: **dev no tiene ninguna fila 401** (ni 403) en
  `MSP_FAILED_INTENTS`: Q401-*-1/2/3 vacías. No hay fila real para el control
  positivo de ningún grupo de 401; no se escribió nada para fabricarla.
- **Control del cruce (Q401-*-ctl, misma clasificación sobre todas las filas
  de la ruta):** pagos en dev, 422: `a_llego_por_otro_camino 1`,
  `c_nunca_llego 2`, `z_sin_llave 1`. El cruce con `MSP_PAGOS_RECIBIDOS.ID`
  distingue. Ventas en dev: solo `c_nunca_llego 1` (422): con una fila no se
  prueba que el cruce de ventas distinga; el `ResolutionChecker` de ventas lo
  midió antes con 4 de 12 (`resolution_checker.go:36-40`, LEÍDO).
- **Corrida en dev de la medición de la Tarea 6b** (`visitas-p1-t06b-prod.sql`,
  E-VIS-024, copiada a esta rama): 0 filas 401/403 sin usuario; 0 truncadas
  (`BODY_TRUNCATED`: `N` 6, ninguna `S`); por código: 409 → 1, 422 → 5. **El
  original de la Tarea 6b tenía un error:** compara `BODY_TRUNCATED = 1` y la
  columna es `CHAR(1)` `'S'`/`'N'`
  (`000031_create_msp_failed_intents.up.sql:55,71`); en dev esa sentencia
  abortó con `SQLSTATE 22018 conversion error from string "N"`. La copia de
  esta rama usa `= 'S'`; el original de la rama 6b sigue con el error.
- **Producción:** pendiente (dueño). Lo que importa es `b_*`: si hay filas
  ahí, esas capturas sirvieron para que la oficina actuara.
- **Lo usa:** Tarea 6b (quitar la captura de los 401).


### E-VIS-026 · ¿Hay en producción pagos, ventas o visitas con `X-Intent-Captured` y un cuerpo que no se puede reconstruir?

- **Nivel:** LEÍDO (consulta y clasificador listos; clasificador con controles en dev) · **Estado:** PENDIENTE de producción · **URGENTE**
- **Por qué (MEDIDO en proceso por otros, no por este autor):** la bandeja
  emite `X-Intent-Captured` sobre filas con el cuerpo incompleto: multipart
  cortado por el límite raíz (blob corto con `BODY_TRUNCATED = 'N'`), handler
  que rechaza sin leer (blob de 0 B), `Blob.Save` que falla, `Content-Length`
  mentido o `ReadTimeout`. Con esa cabecera el teléfono suelta: pagos
  `markDone`, ventas `PERMANENT`. Si pasó en producción, hay pagos que solo
  existen en una fila que no se puede reconstruir.
- **Leído 2026-10-17, lo que decide cómo se mide:**
  - `BODY_BLOB_PATH` guarda la **ruta absoluta** del archivo
    (`failedintent/blobfs/store.go:94`, `<FAILEDINTENT_BLOB_DIR o
    STORAGE_DIR\failed-intents>\<intento>.bin`, `config.go:194-201`).
  - **La tabla no guarda `Content-Length` ni cabeceras** (columnas en
    `000031_create_msp_failed_intents.up.sql`): no hay tamaño esperado contra
    qué comparar. El clasificador usa el tamaño real y, en multipart, si el
    archivo termina con el cierre `--<boundary>--` (el boundary sale de
    `BODY_CONTENT_TYPE`).
  - Si `Blob.Save` falla, la fila queda sin blob y con `BODY_TRUNCATED = 'S'`
    (`failedintent.go:1057-1058`).
  - El resumen de la fila (`RESUMEN`, JSON `titulo/monto/referencia/cliente_id`,
    `firebird/resumen_codec.go:28-34`) se extrae al capturar, del cuerpo o del
    `datos` del multipart (`resumen.go:201-251`): con blob de 0 B no hay
    resumen.
  - Huella de "llegó por otro camino": pagos `MSP_PAGOS_RECIBIDOS.ID` y, si el
    pago existe, su `DOCTO_CC_ID` en `DOCTOS_CC` (lo escribe
    `cobranza/infra/microsip/pago_writer.go:118-122`; enlace en
    `ventfb/pagos_recibidos_repo.go:119`); ventas `MSP_VENTAS.ID` (solo la ruta
    exacta `/v2/ventas`); visitas `MSP_VISITAS.ID`.
  - Para un pago que no aparece con su UUID se buscan **capturas del mismo
    importe** (pudo recapturarse con otro UUID o en Microsip directo): en
    `MSP_PAGOS_RECIBIDOS` por cargo o por cliente, y en `IMPORTES_DOCTOS_CC`
    (`TIPO_IMPTE = 'R'`, no cancelado) por cargo o por cliente del
    `DOCTOS_CC`, de 7 días antes a 30 después. Es indicio, no prueba.
  - El janitor borra intentos cerrados a los 7 días y todos a los 90
    (`janitor.go:14-31`, `:408-416`): lo anterior ya no se ve. La línea va fija
    en la salida.
- **Cómo se corre (producción):** `visitas-p1-prod.bat` ejecuta
  `visitas-p1-prod-blobs.sql` (lista las filas a `…-blobs-filas.out`), luego
  `visitas-p1-prod-blobs.ps1` (Windows PowerShell 5.1: clasifica con
  `Get-Item` y lectura del archivo, lee `datos` del blob o los fragmentos del
  cuerpo en línea, y escribe los conteos), y por último las consultas de
  apoyo que genera el `.ps1` (nombre del cliente, folio del cargo, capturas del
  mismo importe), solo con enteros y decimales validados.
  - `visitas-p1-prod-blobs.out`: **conteos sin datos personales** por base ×
    clase × en negocio × en Microsip × estado. Es lo único que va a
    evidencia.
  - `visitas-p1-prod-pagos-perdidos.out`: **lista con datos personales** de
    pagos y ventas con cuerpo incompleto (`SIN_CIERRE`, `CERO_BYTES`,
    `SIN_ARCHIVO`, `SIN_BLOB_TRUNCADA`, `JSON_TRUNCADO`) que no llegaron con
    su UUID: fecha de captura, intento, llave, estado, clase, bytes, fecha del
    teléfono, cliente, cargo, cobrador e importe ("no legible" si no se
    puede), más las consultas de apoyo. Por instrucción del dueño, para
    recuperar pagos con la nota física. **No se versiona ni se pega aquí.**
- **Versión dev (MEDIDA 2026-10-17, solo lectura):**
  `visitas-p1-prod-blobs.sql` corre limpio en dev (sin `SQLSTATE`; un primer
  intento falló porque `BLOB` es palabra reservada como alias, corregido a
  `BLOB_RUTA`). No hay PowerShell en la Mac: `visitas-p1-dev-blobs.py` es la
  misma lógica en Python, línea por línea.
  - **Filas reales de dev:** 4. `pagos | SIN_ARCHIVO | N` 2, `pagos |
    SIN_ARCHIVO | S (en Microsip S)` 1, `ventas | COMPLETO | N` 1. Los
    `SIN_ARCHIVO` de dev son residuo del entorno (los blobs se escribieron en
    otro checkout y ya no están), no el defecto; sirven de control real de esa
    clase y del cruce `EN_NEGOCIO`/`EN_MICROSIP` (uno sí llegó, dos no).
  - **Controles del clasificador** (filas sintéticas en el scratchpad,
    apuntando a archivos de prueba; nada en la base): un multipart completo
    → `COMPLETO`; el mismo cortado a la mitad → `SIN_CIERRE` y aun así lee
    `datos` (cliente, cargo, cobrador con coma, importe 150.00); archivo de 0 B
    → `CERO_BYTES`; ruta inexistente → `SIN_ARCHIVO`; sin blob, JSON en línea
    truncado con comillas escapadas → `JSON_TRUNCADO` con los cinco campos
    leídos; sin blob multipart con `BODY_TRUNCATED = 'S'` → `SIN_BLOB_TRUNCADA`.
    Las seis clases salen; `ERRORES_AL_LEER 0`.
  - **Control de las consultas de apoyo** en dev: con el cargo, cliente e
    importe de un pago real aplicado (150.00), las cuatro búsquedas del mismo
    importe dan 1 y el folio del cargo sale; con el importe cambiado a 151.37
    dan 0.
- **Sin verificar:** el `.ps1` **nunca corrió en Windows PowerShell**; su
  lógica es la del `.py` probado, pero un error de sintaxis o de 5.1 aparece
  en `visitas-p1-prod-blobs-ps.log` y deja sin conteos. Si `datos` no es la
  primera parte del multipart y el corte cae antes, el importe sale "no
  legible". Las capturas "del mismo importe" pueden ser otro pago legítimo
  del mismo cliente.
- **Lo usa:** Tarea 6b y la decisión de recuperar pagos; P1 (qué hace el
  teléfono con `X-Intent-Captured`).

---

### E-VIS-022 · `imagen_ids` de `GET /v2/visitas/{id}` exige fila Y archivo en disco al momento del GET

- **Nivel:** MEDIDO (dev, prueba) · **Estado:** VIGENTE
- **Qué:** `ObtenerVisitaConImagenIDs` (`internal/visitas/app/obtener_visita.go`)
  lista una foto sólo si su fila está en `MSP_VISITAS_IMAGENES` **y** su
  archivo está en disco (`StorageProvider.Exists`). Una fila sin archivo no se
  lista y deja un `warn` `visitas.imagen_sin_archivo` con `visita_id` e
  `imagen_id`, sin datos personales. Un fallo de disco distinto de "no existe",
  una clave insegura (`domain.IsSafeStorageKey`, validada antes del disco) o
  un error al leer las filas dan 5xx, nunca una lista corta. `IsSafeStorageKey`
  aplica las mismas reglas que `NewImagenStorage`: rechaza la clave vacía (o
  sólo espacios), la de más de 500 caracteres y los patrones estructurales
  (`TestIsSafeStorageKey_E_VIS_022`).
- **Medido:** 2026-10-17, Firebird dev (`mueblera-firebird`) con
  `fbtestutil.WithTestTransaction` y el `FilesystemProvider` real sobre
  `t.TempDir()`:
  `TestE2E_ObtenerVisita_FullChain_E_VIS_022_FotoSinArchivoNoSeLista`
  (`internal/visitas/infra/visitashttp/obtener_visita_e2e_test.go`). Hace un POST
  multipart con 2 fotos, borra a mano el archivo de una, comprueba que la tabla
  sigue con 2 filas y hace el GET: `imagen_ids` = sólo la foto que tiene archivo.
- **Control positivo:** en la misma prueba, **antes** de borrar, el GET lista las
  dos. Rojo al revertir, comprobado 2026-10-17:
  - listar aunque `Exists` diga falso pone rojas la prueba E2E, la HTTP y la de
    servicio;
  - tratar un error de disco como "falta" pone rojas `…ErrorDeDisco…`
    (servicio y HTTP);
  - quitar la validación de la clave pone roja `…ClaveInsegura…`;
  - quitar el `warn` pone roja `…FilaSinArchivoNoSeListaYSeRegistra`;
  - en el adaptador, convertir "no existe" en error pone roja
    `…ExistsSinArchivoEsFalseSinError`, y convertir todo error en falso pone
    rojas `…SinPermiso…`, `…MetaMalformado…` y `…ClaveInsegura…`
    (`cmd/api/visitas_wiring_test.go`).
- **Cómo se verifica el disco (LEÍDO):** `internal/ventas/**` está vedado por la
  guardia (`scripts/guardia-aislamiento.lista`) y el `FilesystemProvider` de
  ventas no tiene `Exists`. Por eso `Exists` se construye sobre `Get`, en
  `visitasstorage.ExistsViaGet` (`internal/visitas/infra/visitasstorage`). Esa
  función es la única implementación y la llaman los dos adaptadores: el de
  producción (`cmd/api/visitas_wiring.go`) y el de la prueba E2E, así que no
  pueden divergir. La función cierra el cuerpo de
  inmediato, `storage_object_not_found` → falso, cualquier otro error → error.
  Tiene dos costos: **dos aperturas por foto** (blob y `.meta`) en lugar de un
  stat, y un **`.meta` malformado o ilegible da 5xx** aunque el archivo esté.
  Es más estricto, nunca un falso positivo. Los dos están MEDIDOS en las pruebas
  del adaptador de producción contra el `FilesystemProvider` real
  (`cmd/api/visitas_wiring_test.go`), y la traducción de errores también en
  `TestExistsViaGet_E_VIS_022`.
- **Límite:** prueba fila y archivo **en el momento del GET**, no después.
  Mientras la clave del blob sea determinista, el archivo puede borrarse
  después del GET (E-VIS-004/H11, y la variante de
  `internal/ventas/infra/storage/filesystem.go:121-126`). Eso lo cierra la
  Tarea 4. Ningún teléfono debe soltar visitas con este campo hasta que la
  Tarea 4 esté en el mismo binario de servidor y E-VIS-008 esté medido en
  producción.
- **Consecuencia abierta: reenviar no repara, y la foto se PIERDE.** MEDIDO por
  el revisor independiente el 2026-10-17, en una copia de la rama, contra
  Firebird dev. Hizo un POST con 2 fotos, borró a mano el archivo de una y
  repitió el mismo POST: contestó **201 con el mismo id** (replay), el archivo
  siguió sin existir y el GET devolvió 1 id. La causa (LEÍDO) es `planImagenes`
  (`internal/visitas/app/registrar_visita_con_imagenes.go:139`): compara por
  `imagen_id`, ve la foto ya adjunta y no reescribe el blob. Con spec §4.2-2,
  el teléfono v3 suelta la visita con un 2xx que trae el mismo id, así que **la
  foto se pierde**. Este GET sólo evita que se suelte por existencia; el replay
  del POST la suelta igual. *(Corrige la versión anterior de esta viñeta, que
  decía, como INFERIDO, que la visita "queda atascada del lado seguro". Era
  falso.)* El arreglo va con la Tarea 4, en `registrar_visita_con_imagenes.go`.
- **Telemetría:** no hay contador de métricas en el API (`git grep` de
  `Int64Counter|otel/metric|Meter(`: 0 resultados; control positivo: la
  búsqueda sí encuentra `go.opentelemetry.io/otel` en `go.mod` y en
  `internal/platform/firebird/firebird.go`). Sólo queda el `warn`.
- **Lo usa:** Tarea 9 (existencia completa en el teléfono), E-VIS-004, E-VIS-008.

---

### E-VIS-020 · Por encima del tope, `POST /v2/visitas` responde 413 con la visita entera en la bandeja (Tarea 6b)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Decisión del dueño (2026-10-17):** una visita por encima del tope recibe
  **413 con resguardo** (fila en `MSP_FAILED_INTENTS` + `X-Intent-Captured`),
  para que el teléfono la suelte con prueba. Reemplaza a la Tarea 6.
- **Lo que había antes (MEDIDO, cadena sin tope):** el 500 de multipart sobre
  10 MiB deja una fila **más corta que lo enviado que no dice estar
  truncada**, con cabecera: `enviado=10487572 B blob=10485760 B
  BodyTruncated=false` y `X-Intent-Captured` lleno
  (`TestEVIS003_CadenaMultipartSeRompeEnLos10MiBDelBodyLimit`). Mecanismo
  (LEÍDO): la captura copia al blob solo lo que el handler lee (`teeReadCloser`,
  `failedintent.go:748-811`) y al cerrar la tubería con `Close` el blob se
  guarda como completo (`:1023-1035`, `buildMultipartIntent` solo marca
  truncado si `Blob.Save` falla, `:1041-1090`); `confirmationFor` emite la
  cabecera con solo haber guardado, sin mirar `BodyTruncated` (`:732-740`).
  **Consecuencia:** un tope de ruta que corte la lectura (p. ej. el
  `MaxBodyBytes` de Huma de la Tarea 6) produciría un 413 con fila corta y
  cabecera — el teléfono la soltaría y la oficina no podría reconstruirla.
- **Diseño (sin tocar vedados):**
  1. `limiteDeCuerpoRaiz` (`cmd/api/visitas_tope.go`): todas las rutas
     conservan `HTTP_MAX_BODY_SIZE_MB`; solo `POST /v2/visitas` con
     `Authorization: Bearer <token>` sube al techo exacto (antes techo + 1;
     el requisito del token es la decisión B, ver E-VIS-024). El techo es **20 MiB** (`techoVisitasMultipart`, decisión del
     dueño 2026-10-17, para acotar lo que una petición escribe a disco), o el
     tope de blob de la bandeja si es menor. Antes de esa decisión era el tope
     de blob, 50 MiB.
  2. `visitashttp.RejectUncapturableBody`, **antes** de la captura: con
     `Content-Length` mayor que lo que la bandeja guarda entero (JSON:
     `BodyCapBytes` de la captura de visitas = 256 KiB; multipart: el techo de
     20 MiB) responde 413 `visita_body_too_large_to_capture`, **sin fila y sin
     cabecera**: el teléfono la conserva.
  3. `visitashttp.WithMaxBodyBytes(HTTP_MAX_BODY_SIZE_MB)`, **dentro** de la
     captura: por encima, **lee el cuerpo hasta el final** y responde 413
     `visita_body_too_large`. Leerlo es lo que hace que el blob sea la
     petición entera.
  Los topes salen de la config de captura de visitas
  (`topesDeVisitas`), así que no pueden divergir de ella.
- **Medido:** 2026-10-17 18:20 UTC, Mac del desarrollador, en proceso sin base
  (`cmd/api/visitas_cadena_test.go`, cadena con el orden de `server.go`, Blob
  real `blobfs` en directorio temporal), tras `go clean -testcache`:
  `go test ./cmd/api/ -run TestEVIS0 -count=1 -v` → PASS (4 pruebas nuevas
  E-VIS-020 con 12 subcasos, más las 4 de E-VIS-001/003).
  - Multipart `10485761 B` (tope + 1) y `20971520 B` (exactamente el techo): **413**
    `visita_body_too_large`, 1 fila, `X-Intent-Captured` = id de la fila,
    `HTTP_STATUS=413`, `ERROR_CODE=visita_body_too_large`,
    `BodyTruncated=false`, **blob byte por byte igual a lo enviado**; al
    abrirlo salen el JSON de la visita (`JSONEq`), la foto y su `id_0`
    enteros. Igual sin `Content-Length`.
  - Multipart exactamente `12582912 B` con techo de bandeja 12 MiB: 413 con
    resguardo entero. Un byte más: 413 `visita_body_too_large_to_capture`, 0
    llamadas a `Store.Save`, sin cabecera. Igual con el techo por omisión
    (`20 MiB + 1`, 2026-10-17 tras la decisión del dueño;
    `TestEVIS020_TechoDeVisitasEsVeinteMiB` fija 20 MiB y que una bandeja más
    chica manda; rojo comprobado quitando el `min`: fallan esa prueba y el
    subcaso 20 MiB + 1).
  - JSON `262145 B` (256 KiB + 1): 413 `visita_body_too_large_to_capture`, sin
    fila, sin cabecera (antes: 422 con fila truncada y cabecera).
  - `TestEVIS020_LimiteRaizSoloSeAbreParaCrearVisita`: el límite raíz solo se
    abre para `POST /v2/visitas`; `POST /v2/ventas`, `PUT /v2/visitas` y
    `POST /v2/visitas/by-ids` conservan el global.
- **Control positivo:** exactamente 10 MiB multipart → 201 sin fila (con y sin
  `Content-Length`); exactamente 256 KiB JSON → 201 sin fila; la cadena sin
  tope (`sinTope`) reproduce los 500/422 de E-VIS-003.
- **Rojo al revertir (comprobado 2026-10-17):** (a) quitar el drenado →
  falla "el blob mide lo enviado" en tope+1, 20 MiB y techo exacto; (b) quitar
  `RejectUncapturableBody` → fallan JSON 256 KiB+1 y los dos multipart sobre
  el techo; (c) dejar el límite raíz global para visitas → fallan 5 subcasos
  más la prueba del límite raíz; (d) `WithMaxBodyBytes(0)` → fallan tope+1,
  20 MiB, sin `Content-Length` y techo exacto.
- **Replay con `ContentLength` 0 (hallado por la revisión independiente de
  `8d53d97`, NO APTO):** el replay en proceso de la bandeja arma la petición
  con `http.NewRequestWithContext` y un `io.Reader` cualquiera
  (`failedintent/http/handlers.go:584`), así que sale con `ContentLength=0` y
  cuerpo; `limitBody` lo tomaba como largo conocido y se saltaba el tope.
  MEDIDO 2026-10-17 por el autor, en proceso:
  `replay ContentLength=0 cuerpo=20971520 B -> HTTP 201` antes del arreglo;
  después `-> HTTP 413` con resguardo entero
  (`TestEVIS020_ReplayConContentLengthCeroNoSeSaltaElTope`; controles: el tope
  exacto y un JSON chico por replay dan 201). Arreglo: `ContentLength <= 0`
  con cuerpo se trata como desconocido.
- **El teléfono** (LEÍDO 2026-10-17, `msp-app-kt` `feat/diagnostico-envio`
  `eaa87e5c`, `core/upload/.../UploadDecision.kt` `classifyUpload`, igual en
  `feat/visitas-envio-blindado` `511d0e67`): 413 **con** `X-Intent-Captured` →
  `RELEASE` (fila "4xx o 5xx con cabecera"), que `salidaTrasError` (Tarea 9)
  convierte en `RESGUARDADA`; 413 **sin** cabecera → `RETRY`. El 413 no está
  en `ALWAYS_RETRY` (401/408/409/425/429). El clasificador de hoy
  (`VisitUploadClassifier`, E-VIS-001) marca cualquier 413 en el intento 1,
  con o sin cabecera. El teléfono manda `Content-Length` siempre: JSON por
  `toRequestBody`, fotos por `File.asRequestBody` (largo conocido,
  `ComprobantesDeLaVisita.kt:91-94`), y `MultipartBody` lo suma (LEÍDO; no
  medido en cable).
- **Residuo que este cambio NO cierra (MEDIDO, fijado por
  `TestEVIS020_ResiduoSinContentLength…`):** sin `Content-Length` el rechazo
  previo no ve el tamaño. JSON > 256 KiB: 422 con fila truncada **y
  cabecera**; multipart sobre el techo: 413 con fila `BodyTruncated=true`,
  sin blob **y con cabecera**. Cerrarlo pide que la captura (vedada) no emita
  `X-Intent-Captured` cuando `BodyTruncated` — decisión del dueño, PR aparte.
- **Sin verificar:** el cableado de `server.go` mismo (ninguna prueba arma
  `provideRootHandler`; la cadena replica su orden, LEÍDO
  `server.go:191-218`, `:366-388`). La exposición antes de autenticar (hasta
  20 MiB por petición a `POST /v2/visitas`, contra 10 MiB antes) está medida
  en E-VIS-024;
  el peso real de las visitas en producción (E-VIS-008).
- **Lo usa:** P1 Tarea 11 (el 413 con cabecera es `RESGUARDADA`; sin cabecera,
  `REINTENTA`).

### E-VIS-024 · La bandeja guarda en disco peticiones sin autenticación, y confirma filas con el cuerpo cortado

- **Nivel:** MEDIDO · **Estado:** VIGENTE. Lo de abajo hasta "Prototipo" es
  el estado ANTES del arreglo. Las partes (a) y (b) están **aplicadas**
  (2026-10-17, ver "Arreglo (a)+(b) aplicado"); la (c), quitar el 401, espera
  la medición de producción de los 401 de pagos.
- **Regla del dueño (2026-10-17):** ninguna petición sin autenticación válida
  se guarda en disco, ni blob ni fila, de ningún tamaño y en ninguna ruta.
- **Medido 1 · un 401 deja fila y, en multipart, el cuerpo entero en disco:**
  2026-10-17 18:28 UTC, Mac del desarrollador, en proceso sin base,
  `go test ./cmd/api/ -run TestEVIS024 -count=1 -v` tras `go clean -testcache`
  → PASS. Cadena por módulo con lo real de `cmd/api`: `limiteDeCuerpoRaiz`,
  `provideFailedIntentCapturas`, `captureAroundAuth`, `authn` (sin
  `Authorization` → 401), `skipAuthForPublicDocs` en ventas, el rechazo previo
  de visitas, y `blobfs` en un directorio temporal recorrido para contar
  archivos y bytes. El `Store` es falso (memoria). Ventas no lleva el
  middleware de idempotencia: va después de `InsideAuth` y un 401 no llega a él
  (`server.go:261-266`).

  | Ruta | Formato | Cuerpo | HTTP | Filas | Archivos | Bytes en disco | Cabecera |
  |---|---|---|---|---|---|---|---|
  | `/v2/visitas` | multipart | 15,729,041 B | 401 | 1 (sin usuario) | 1 | 15,729,041 | no |
  | `/v2/cobranza/pagos` | multipart | 5,243,281 B | 401 | 1 | 1 | 5,243,281 | no |
  | `/v2/ventas` | multipart | 5,243,281 B | 401 | 1 | 1 | 5,243,281 | no |
  | `/v2/cobranza/pagos` | JSON | 5,242,932 B | 401 | 1, truncada, 262,153 B en la fila | 0 | 0 | no |
  | `/v2/ventas` | JSON | 5,242,932 B | 401 | 1, truncada, 262,153 B en la fila | 0 | 0 | no |
  | `/v2/visitas` | JSON | 204,852 B | 401 | 1, 204,852 B en la fila | 0 | 0 | no |

  Mecanismo (LEÍDO): la instancia de afuera, `captureAroundAuth`
  (`cmd/api/failedintent_wiring.go:287-295`) con
  `StatusesOutsideAuth = {401, 403}` (`failedintent.go:574`), lee el cuerpo
  después del 401 y lo escribe al blob (`handleMultipartDeferred`,
  `failedintent.go:836-866`, `saveUnreadBody` `:947-965`) o a la fila
  (`handleJSONDeferred`, `:895-914`). Tope por petición: el límite raíz
  (10 MiB; 20 MiB + 1 en `POST /v2/visitas` desde E-VIS-020).
- **Control positivo** (misma corrida, `TestEVIS024_ControlesDeLaMedicion`):
  autenticado y aceptado (201) en las tres rutas → 0 filas, 0 archivos (el
  blob del éxito se borra); autenticado y rechazado (422) → 1 fila con usuario,
  `X-Intent-Captured`, 1 archivo de 5,243,281 B. El instrumento ve lo que guarda.
- **Medido 2 · fila confirmada con el cuerpo cortado:**
  - Antes de E-VIS-020, el 500 de multipart sobre 10 MiB: `enviado=10487572 B
    blob=10485760 B BodyTruncated=false`, con cabecera (ver E-VIS-020).
  - Hoy, con el techo de 20 MiB, sin `Content-Length`:
    `enviado=22020096 B blob=20971521 B BodyTruncated=false`, 413 con
    cabecera (`TestEVIS020_ResiduoSinContentLength…` › "sobre el techo por
    omision (20 MiB)").
  - **Conexión real, cliente que se corta o se cuelga** (MEDIDO por el
    verificador independiente el 2026-10-17, no reproducido por el autor):
    `Content-Length` 11,534,336, se mandan 11,010,048 B y luego medio cierre,
    o el cliente se cuelga hasta el `ReadTimeout` del servidor → 413 con
    `X-Intent-Captured` **que el cliente recibe** y blob de 11,010,048 B con
    `BodyTruncated=false`. Basta una red lenta. Mismo mecanismo para el 500 de
    ≤ 10 MiB anterior a E-VIS-020.
  - JSON sin `Content-Length` sobre 256 KiB: 422, `BodyTruncated=true`, con
    cabecera; multipart sobre un techo igual al tope de blob: 413,
    `BodyTruncated=true`, sin blob, con cabecera (misma prueba).
  Mecanismo (LEÍDO): el tee copia solo lo que el handler lee; ante un error de
  lectura que no es EOF no cierra la tubería con error, y al final la cierra
  limpia con `Close` (`failedintent.go:1005-1035`, `:781`), así que el blob
  queda "completo" aunque falte el final; `confirmationFor` emite la cabecera
  con solo haber guardado (`:732-740`).
- **Medido 3 · 403 `user_inactive` (instancia de afuera), máximos y caminos con
  cabecera** (2026-10-17, en proceso, portado de la verificación independiente
  `TestVerifQ2`/`TestVerif403Inactivo` a `cmd/api/captura_caminos_test.go`;
  coincide con lo que midió el verificador):
  - **403 de cobrador dado de baja** (`authn` real con Firebase y repo falsos,
    usuario `Activo=false`), en visitas, pagos y ventas: multipart 5,243,281 B
    → 403, 1 fila sin usuario, 1 archivo de 5,243,281 B, **sin cabecera**;
    JSON 204,810 B → 1 fila con 204,810 B en línea, sin archivo, sin cabecera.
    La instancia de afuera nunca confirma (`confirmationFor`,
    `failedintent.go:736-738`): el invariante "cuerpo completo o sin cabecera"
    ya se cumple ahí.
  - **Caminos con cabecera y fila incompleta, hoy:**

    | Camino | Enviado | HTTP | En disco | `BodyTruncated` | Cabecera |
    |---|---|---|---|---|---|
    | pagos 11 MiB, cortado por el límite raíz | 11,534,737 B | 422 | 10,485,760 B | false | sí |
    | ventas 11 MiB, cortado por el límite raíz | 11,534,737 B | 422 | 10,485,760 B | false | sí |
    | pagos 1 MiB, 403 de permisos sin leer el cuerpo | 1,048,977 B | 403 | 0 B (archivo vacío) | false | sí |
    | ventas 1 MiB, 403 sin leer | 1,048,977 B | 403 | 0 B | false | sí |
    | visitas 1 MiB, 403 sin leer | 1,048,977 B | 403 | 0 B | false | sí |
    | pagos 1 MiB, `Blob.Save` falla | 1,048,977 B | 422 | sin archivo | true | sí |

  - **Máximo en disco de un 401, por ruta** (`TestEVIS024_MaximoEnDisco…`):
    visitas 20,971,520 B (con `Content-Length` exacto; el rechazo previo
    corta lo que declara más), pagos y ventas 10,485,760 B; un byte más sin
    `Content-Length` → la lectura falla y no queda archivo (fila sí). JSON:
    hasta 256 KiB en la fila.
  - **Cable real** (`TestRevisorCable` del verificador, corrido por el autor
    sobre una copia de la rama): `Content-Length` 11,534,336, se mandan
    11,010,048 B y medio cierre, o el cliente se cuelga con `ReadTimeout` 3 s →
    `HTTP/1.1 413` con `X-Intent-Captured` recibido por el cliente.
- **403 de baja con el cuerpo cortado** (decisión C del dueño: se captura,
  pero "fila completa o sin cabecera";
  `TestEVIS024_CobradorDadoDeBajaConCuerpoCortado`, 2026-10-17, en proceso):
  sin `Content-Length` y más allá del límite raíz → hoy 403, fila
  `BodyTruncated=true` **sin archivo** (blobfs borra lo parcial al fallar la
  lectura), sin cabecera; con el cuerpo completo (5,242,880 B) → fila completa,
  archivo entero, sin cabecera. Con el prototipo: cortado → fila `true` con lo
  que llegó conservado (10,485,760 B en pagos/ventas, 20,971,521 B en
  visitas), sin cabecera; completo → igual que hoy.
- **Prototipo del PR, en una COPIA (no en la rama), con "blob parcial
  conservado"** (2026-10-17): `StatusesOutsideAuth = {403}`; `confirmationFor`
  no confirma si `BodyTruncated`; `handleMultipart` lee lo que el handler dejó
  sin leer cuando la fila se va a guardar, y si el cuerpo no llega a EOF
  conserva lo que llegó y marca truncado; `saveUnreadBody` igual en la
  instancia de afuera. Resultado medido:
  - 401 en las tres rutas, JSON y multipart, 1/10/15/20 MiB: **0 filas, 0
    archivos, 0 B**.
  - 403 de baja: igual que hoy (fila + cuerpo entero, sin cabecera).
  - 403 de permisos sin leer: **blob de 1,048,977 B = lo enviado**, con
    cabecera (la fila quedó completa).
  - Cortado por el límite raíz: 10,485,760 B conservados, `true`, **sin
    cabecera**. `Blob.Save` falla: `true`, sin cabecera.
  - Cable real, medio cierre y `ReadTimeout`: 413 **sin** cabecera, blob de
    11,010,048 B conservado, `true`. Control (cuerpo entero): con cabecera.
  - Integraciones con base (abajo): solo se ponen rojas las pruebas que fijan
    el estado de hoy.
- **Integraciones con base** (2026-10-17, dev `mueblera-firebird`, todas
  `WithTestTransaction`; se excluyó `TestSave_Dedup_Concurrente…`, que
  confirma, y de `cobranzahttp` solo se corrió
  `capture_replay_lifecycle_e2e_test.go`, porque
  `handlers_sync_by_ids_integration_test.go` confirma en `MSP_PAGOS_VENTAS`):
  `cmd/api`, `internal/platform/failedintent/...`, las 5 pruebas de
  `capture_replay_lifecycle_e2e_test.go` y
  `TestE2E_CapturaDeVentaMultipart_DejaModuloYResumenEnLaFila`.
  - **Rama (hoy):** todo verde salvo `TestList_FiltraPorModuloEnSQL`
    (`failedintent/firebird`), que falla igual con el prototipo: espera 2
    filas de ventas y lee 4 porque en dev hay filas sueltas de otros worktrees
    (`.wt-visitas-api`). Ajeno a este cambio: el código de failedintent de la
    rama es el de la base.
  - **Copia con prototipo:** se ponen rojas exactamente
    `status_filter_test.go` › `TestCaptureMiddleware_CaptureStatuses_CapturesOnlyTheListedStatus/401_is_captured`;
    `cmd/api` › `TestCapture_PagoWithExpiredSession_LeavesEvidence` (con base),
    `TestEVIS003_CadenaMultipartSeRompeEnLos10MiBDelBodyLimit` (la fila sin
    tope ahora sale `true`), `TestEVIS024_UnCuatrocientosUnoHoyDejaFilaYArchivo`,
    `TestEVIS024_MaximoEnDisco…`, `TestEVIS024_CaminosQueHoyConfirman…` y
    `TestEVIS020_Residuo…` (3 subcasos). Todas fijan el estado de hoy y se
    invierten a propósito. Siguen verdes las e2e de pagos y ventas con base y
    el resto de `failedintent`.
- **Arreglo (a)+(b) aplicado** (2026-10-17, compuerta "antes" SOSTIENE en
  las preguntas 2-4; la 5 la resolvió el coordinador: lo parcial se conserva
  solo para el 403 de la instancia de afuera):
  - (a) `confirmationFor` no emite `X-Intent-Captured` si `BodyTruncated`.
  - (b) `handleMultipart` lee lo que el handler dejó sin leer cuando la fila
    se va a guardar; si el cuerpo no llega a EOF conserva lo que llegó y marca
    truncado (`teeReadCloser.sawEOF/failed`, `multipartSaveResult.incomplete`).
    En la instancia de afuera, `saveUnreadBody` conserva lo parcial solo en el
    403 (`stopAtReadError`); el 401 sigue sin dejar nada en disco.
  - Pruebas nuevas en `failedintent` (`capture_confirm_test.go`,
    `multipart_test.go`): rojas antes del arreglo (6 pruebas, 12 casos). Rojo
    al revertir cada pieza, comprobado: sin (a) → JSON truncado, `Blob.Save`
    que falla, lectura fallida y 2 casos del invariante; sin el drenado →
    handler que no lee (ventas y pagos) y 2 casos del invariante; sin la marca
    de incompleto → lectura fallida y "403 sin leer, cuerpo corto"; sin lo
    parcial en el 403 → instancia de afuera 403; con lo parcial también en el
    401 → instancia de afuera 401.
  - `cmd/api`, invertidas a propósito y rojas con el `failedintent.go` de la
    base: `TestEVIS003_CadenaMultipart…`, `TestEVIS024_SinContentLength…` (3),
    `TestEVIS024_LaCabeceraSoloSaleConLaFilaCompleta` (6),
    `TestEVIS024_CobradorDadoDeBajaConCuerpoCortado` (3 cortados) y la nueva
    `TestEVIS024_CableRealCuerpoIncompletoNoSeConfirma`: medio cierre y
    `ReadTimeout` 2 s → `HTTP/1.1 413` **sin** cabecera, blob de 11,010,048 B
    conservado, `truncada=true`; control con el cuerpo entero → con cabecera.
    `TestEVIS024_MaximoEnDisco…` "más sin largo" sigue en 0 B.
  - Corridas: `go test -race -short ./...` sin `FB_DATABASE` → 116 paquetes
    ok; integraciones con base (mismo conjunto que arriba) → verde salvo
    `TestList_FiltraPorModuloEnSQL`, el residuo de dev ya descrito;
    `golangci-lint run ./...` → 0 issues.
- **Ajustes tras la revisión de `c13ce47` (APTO CON CAMBIOS) y decisión B del
  dueño** (2026-10-17):
  - **Mutante que sobrevivía:** quitar `t.failed.Store(true)` no ponía roja
    ninguna prueba. El flag no es redundante: tras un error de lectura el
    flujo no es confiable y la captura no debe seguir drenándolo y presentar
    el resultado como entero. Prueba nueva
    `TestMultipart_EVIS024_TrasUnErrorDeLecturaNoSigueLeyendo` (un lector que
    falla una vez y luego daría el resto): con el flag, fila truncada con solo
    lo que llegó antes del error y sin cabecera; sin él, roja (comprobado).
  - **Borde sin `Content-Length`:** el límite raíz de `POST /v2/visitas` era
    techo + 1, así que 20,971,521 B sin `Content-Length` se aceptaban con
    custodia. Ahora es el techo exacto: 20,971,520 B se resguardan enteros y
    20,971,521 B quedan truncados y sin cabecera (subcasos nuevos en
    `TestEVIS020_LoQueLaBandejaNoGuardaEnteroDa413SinFila`; rojo con `+ 1`).
  - **Decisión B, el 401 de visitas:** hasta que entre (c), el límite de
    20 MiB de `POST /v2/visitas` solo aplica con una cabecera `Authorization`
    con la forma que `authn` lee antes de preguntar a Firebase
    (`authhttp.extractBearer`): empieza con `Bearer ` (mayúsculas exactas, un
    espacio) y lo que sigue no está en blanco (`traeBearer`). Sin cabecera,
    `Bearer` vacío o en blanco, `Basic …`, `bearer …`, `BEARER …` → el límite
    global de 10 MiB, como antes de E-VIS-020. Medido
    (`TestEVIS024_MaximoEnDisco…`, `TestEVIS024_ElLimiteDeVisitasSoloSubeConBearer`):
    401 anónimo de 15 MiB → 0 B en disco, fila sin archivo, sin cabecera
    (`TestEVIS024_VisitaAnonimaDeQuinceMiBNoQuedaEnDisco`; control: autenticado,
    413 con la fila completa); el máximo anónimo vuelve a 10,485,760 B.
    **Límite conocido hasta (c): un token basura (`Bearer x`) todavía puede
    subir 20 MiB**, y su 401 guarda hasta 20,971,520 B en disco (medido). El
    replay en proceso de la bandeja va sin `Authorization`, así que tiene el
    límite global; un replay de más de 10 MiB no entra (tampoco podía
    aplicarse: lo aceptado es 10 MiB).
  - Rojo al revertir, comprobado: siempre 20 MiB → fallan la tabla de
    cabeceras, la visita anónima de 15 MiB y el caso de `captura_preauth`;
    nunca 20 MiB → fallan los casos con `Bearer`; sin distinguir mayúsculas →
    fallan `bearer`/`BEARER`; aceptar `Bearer` vacío → fallan `Bearer ` y
    `Bearer    `.
- **Producción:** sin medir. `scripts/medicion/visitas-p1-t06b-prod.sql`
  (solo lectura) cuenta filas 401/403 sin usuario con y sin blob, y filas
  truncadas, por ruta. No se corrió en ningún lado.
- **Lo usa:** el PR acotado en `internal/platform/failedintent/**`
  (autorizado por el dueño el 2026-10-17, pendiente de la compuerta "antes").

---

### E-VIS-027 · Simulación determinista del envío (P1 Tarea 16): I1–I3 e I3-foto se sostienen con el servidor de hoy, y un commit ambiguo deja una fila sin su archivo

- **Nivel:** MEDIDO (simulación en proceso con el router y el servicio
  reales sobre fakes; subconjunto contra Firebird dev revertido) · **Estado:**
  VIGENTE
- **Qué se corre:** `internal/visitas/sim/` (solo `_test.go`). El servidor es
  `visitashttp.MountRouter` + `app.Service` reales: la clave con nonce, la
  reparación del reenvío (E-VIS-004) e `imagen_ids` con fila Y archivo
  (E-VIS-022) son código de producción. Modelado: la base (con transacciones,
  aislamiento READ COMMITTED, candados con espera, rollback y commit fallido
  o ambiguo), la bandeja (`Save` que puede fallar; `X-Intent-Captured` solo con
  fila entera, E-VIS-024 de la rama 6b, aún sin integrar), el 413 con y sin
  resguardo (E-VIS-020, sin integrar) y el teléfono (worker v3 de la Tarea 11
  con la opción A; la tabla de decisión replica `DecisionDeEnvio.kt` y
  `ExistenciaCompleta.kt` caso por caso, 52 casos en
  `internal/visitas/sim/testdata/casos-decision-envio.json` para la Tarea 17).
  Invariantes: I1–I3 del spec §2.3 e **I3-foto** del dueño ("nunca
  CONFIRMADA con una foto local que el servidor no tiene en disco";
  renombrado: el I4 del spec es otra cosa), verificados después de cada
  acción por `Verificar`, que lee solo el historial JSONL y además exige
  historial no vacío, `Paso` estrictamente creciente y un final por captura.
  **No se modelan:** el I4 del spec (sync, digest y by-ids idénticos),
  I5–I10, ni "con sus campos de compromiso" del I3 del spec (P2). **El I2 de
  la simulación no se puede alcanzar en Go:** `estadoDe` devuelve un bool (la
  base falsa es un mapa por PK) y no se modela "una captura con dos UUID";
  la comprobación de "filas > 1" solo protege los historiales de Kotlin.
- **Medido:** 2026-10-17, Mac del desarrollador, tras `go clean -testcache`:
  `FB_* go test ./internal/visitas/sim/ -race -p 1 -count=1 -rapid.checks=2000`
  → PASS (rapid 2,000 corridas con todas las fallas; 400 guiones
  deterministas; 33 semillas congeladas; 20 guiones y 22 semillas contra
  Firebird dev dentro de `WithTestTransaction`). Residuo en dev:
  `SELECT COUNT(*) FROM MSP_VISITAS WHERE COBRADOR LIKE '%SIM_VISITAS_T16%'`
  → 0.
- **Control positivo:** (a) quince historiales malos hechos a mano ponen rojo a
  `Verificar` con el invariante esperado (los cuatro de formato —vacío,
  captura sin ningún final, pasos desordenados y repetidos— pasaban con la
  primera versión de `Verificar`; comprobado rojo contra ella); (b) la simulación se pone roja con
  el clasificador de hoy (E-VIS-001, I3), sin la opción A (I3-foto) y con la
  cabecera sobre una fila cortada (I3); (c) cobertura exigida: cada falla del
  catálogo, la retenida resuelta por candado (orden (c) de H11), la foto
  repuesta en una fila existente y la confirmación con fotos.
- **Rojo al revertir (mutaciones dirigidas al código real, 2026-10-17, cada
  una revertida con `git checkout` y `git diff` vacío):**
  | Mutación | Qué la caza |
  |---|---|
  | quitar el nonce de `newStorageKeyVisita` | I3-foto: A retenida antes de su transacción, B confirma, A se cancela y su limpieza borra el archivo de B (`mut-sin-nonce-h11`, `falla-retenida-antes-de-tx-se-cancela-h11`, guion 47, rapid) |
  | quitar la reparación del reenvío (`planImagenes`) | vivacidad: la visita queda pendiente para siempre con la red reparada (6 semillas, guion 2, rapid; también la versión Firebird) |
  | listar `imagen_ids` sin mirar el disco | I3-foto: confirma una visita sin su archivo (5 semillas, guion 3, rapid; también la versión Firebird con `falla-get-sin-post-tras-archivo-borrado`) |
  | quitar la opción A del teléfono | I3-foto y los 8 casos E-VIS-022 de la tabla |
  | quitar la relectura de `borrarClavesSinReferencia` | **la simulación no la caza** (equivalente en la simulación mientras haya nonce, porque `RunInTx` no reintenta el closure: la clave candidata nunca es la que nombra una fila confirmada); la caza la prueba de app `TestRegistrarVisitaConImagenes_EVIS004_CleanupDeOtroIntentoBorraElBlobConfirmado` (MEDIDO por el revisor independiente) |
- **Hallazgo (MEDIDO en la simulación, INFERIDO para Firebird real):** si el
  COMMIT confirma y el cliente recibe error, `RegistrarVisitaConImagenes`
  trata el error como fallo y `cleanupBlobs` borra el archivo de una fila ya
  confirmada. El GET no lista la foto y el teléfono no la confirma (MEDIDO).
  Que no se pierda depende de la rama:
  - **Sin resguardo:** el teléfono reintenta y el reenvío repara el archivo
    (MEDIDO, control positivo de la misma prueba).
  - **Con resguardo:** queda RESGUARDADA con la visita entera en la bandeja y
    la fila de `MSP_VISITAS` sin su archivo. La recuperación depende de que la
    oficina reaplique y de que ese replay pase por la reparación (INFERIDO,
    no modelado). **Riesgo:** la oficina ve la visita "ya aplicada" en
    `MSP_VISITAS`, descarta el intento y la foto se pierde. Tampoco está
    verificado que el teléfono conserve la foto local tras RESGUARDADA
    (Tarea 11).
  - **Pendiente:** se pidió al autor de la Tarea 4 que `cleanupBlobs` relea
    la fila antes de borrar; si entra, esta rama con resguardo se cierra y
    esta entrada se actualiza (la prueba de abajo debe cambiar de esperado).
  Fijado por
  `TestSim_EVIS027_CommitAmbiguoDejaFilaSinArchivoYSeResguarda`. Lo volvería
  MEDIDO en Firebird cortar la conexión a la base justo después del COMMIT
  (Toxiproxy, Tarea 18).
- **Alineado con el worker real de la Tarea 11 (msp-app-kt `06f2d937`,
  LEÍDO en `PendingVisitsWorker.enviarV3/tras2xx/trasError`, 2026-10-17):**
  las pendientes se leen una vez; viajan solo las que tienen archivo local;
  tras un 2xx con eco `imagen_ids` debe traer las que VIAJARON y solo esas se
  estampan (una sin archivo se queda pendiente y no bloquea); tras un error o
  un 2xx sin eco la existencia exige TODAS las pendientes. I3-foto cuenta solo
  las fotos que tuvieron archivo local: una sin archivo no la puede entregar
  ningún reenvío. Una marca de 0 filas reintenta en el worker; en el modelo
  no ocurre. Semillas: `foto-sin-archivo-no-bloquea` y
  `foto-sin-archivo-tras-error-exige-todas`; mutaciones de modelo cazadas:
  exigir todas las pendientes tras el 2xx (vivacidad) y solo las que viajaron
  tras el error (la semilla de "exige todas").
- **Carrera de la foto tardía (MEDIDO en la simulación, 2026-10-17):** una
  foto con archivo insertada después de que el worker leyó las pendientes y
  antes de la marca. Con el worker de `06f2d937` la visita se confirma sin
  esa foto y la foto no se manda nunca: viola I3-foto
  (`testdata/semillas-pendientes/foto-tardia-antes-de-la-marca.json`,
  `TestSim_FotoTardia_SemillaPendiente`, que exige el rojo hoy). Con la
  relectura de pendientes antes de confirmar (arreglo pendiente de entrar)
  queda verde; cuando entre, `releerAntesDeConfirmar` pasa a true y la
  semilla a `testdata/semillas`. Que la carrera ocurra en el teléfono real
  (que se pueda insertar una foto en una visita mientras el worker la envía)
  es INFERIDO.
- **Nota 2026-10-17 (rama `feat/visitas-p1-t16b`): la foto que pierde su
  archivo local después de capturada.** Es la acción `perder_foto_local`. Se
  distingue de la foto capturada sin archivo porque pudo haber viajado ya en
  un intento que no confirmó. El historial la registra como
  `falla foto_sin_archivo_local foto=<id>` y la marca dice qué estampó
  (`marca_confirmada estampadas=a,b`). Si la pérdida ocurre antes de la marca
  y la foto no se estampa, I3-foto deja de exigirla, igual que a la capturada
  sin archivo. La que se estampa (y por lo tanto se borra del teléfono) se
  sigue exigiendo siempre, y una pérdida después de confirmar no cambia lo
  que la marca exigió.
  - **Lo que fija, MEDIDO en la simulación:** con el verificador de `9aac4ad`,
    el guion "viaja, el servidor pierde el archivo tras el commit, el teléfono
    pierde el archivo local, el reenvío confirma sin fotos" sale I3-foto. Con
    el de esta nota sale verde
    (`TestSim_EVIS027_FotoQuePierdeSuArchivoTrasViajarNoSeCuentaComoPerdidaPorElEnvio`).
  - **Ojo: la foto SÍ se pierde.** No está en el servidor ni en el teléfono.
    El verificador solo deja de atribuírsela al envío. La fila local se queda
    con `SUBIDA_EN` nulo.
  - **Controles positivos:** la foto que viaja en el envío que confirma y no
    queda en el servidor sigue saliendo I3-foto
    (`TestSim_EVIS027_ControlPositivo_FotoQueViajaEnElEnvioQueConfirmaYNoQuedaSeCaza`),
    y lo mismo la estampada sin servidor y la pérdida tras confirmar (tres
    historiales a mano).
  - **Rojo al revertir:** sin la exención se ponen rojos el guion fijo y su
    historial bueno. Sin exigir `estampadas=`, el historial "estampada y
    borrada sin estar en el servidor" deja de salir I3-foto.
  - **INFERIDO:** que un teléfono de la flota pierda el archivo de una foto
    pendiente entre dos intentos. Lo volvería MEDIDO contar en Room las filas
    de `visita_imagenes` con `SUBIDA_EN` nulo cuyo `URI` no existe.
  - **Tarea 17:** el historial Kotlin debe emitir esa falla y `estampadas=`.
    Si no lo hace, el verificador sigue exigiendo toda foto que tuvo archivo.
  - **Nota 2026-10-17 (Tarea 17, E-APP-076):** el historial Kotlin emite la
    falla desde el inyector y `estampadas=` en cada marca, y
    `TestVerificarHistorialesEnDisco` verifica todo historial de simulación
    con `VerificarEstricto`, que rechaza (`formato`) una `marca_confirmada`
    sin `estampadas=`. Rojo comprobado quitando la exigencia.
- **Nota 2026-10-17, segunda (rama `feat/visitas-p1-t16b`): las dos defensas
  contra la foto tardía.** Esta nota no borra la de la carrera de arriba; la
  actualiza.
  - **Relectura (LEÍDO en msp-app-kt `52625e4d`, `apareceFotoNueva`):** antes
    de confirmar, en las dos ramas (2xx y existencia COMPLETA), el worker
    relee las pendientes y reintenta si aparece una que no estaba en la
    lectura inicial. En el modelo, `releerAntesDeConfirmar` vale true por
    omisión. La semilla `foto-tardia-antes-de-la-marca` pasó a
    `testdata/semillas` y exige `falla relectura_foto_nueva`.
  - **Marca condicional (modelada, NO LEÍDA: la Tarea 11 aún no la tiene):**
    el UPDATE de confirmación lleva `WHERE NOT EXISTS` (foto pendiente de la
    visita fuera de las conocidas al empezar). Con 0 filas, el worker
    reintenta. Cierra la ventana entre la relectura y el UPDATE (acción
    `foto_tardia_tras_relectura`), que la relectura sola no cubre.
  - **Controles, MEDIDOS en la simulación:**
    - Sin las dos defensas, la semilla congelada rompe I3-foto, como pasaba
      en `06f2d937`.
    - Sin relectura, la cierra la marca condicional.
    - Sin la condición, la foto tardía tras la relectura rompe I3-foto
      (`TestSim_EVIS027_FotoTardiaTrasRelecturaLaCierraLaMarcaCondicional`).
  - **Hallazgo (MEDIDO en la simulación, INFERIDO para el teléfono): el orden
    importa.** Rapid encontró este contraejemplo, congelado como
    `foto-tardia-tras-relectura-servidor-pierde-archivo`:
    - una foto tardía hace que el UPDATE condicional dé 0 filas y la visita
      sigue pendiente;
    - después el servidor pierde el archivo de la foto que sí viajó;
    - si el teléfono ya había estampado y borrado esa foto ANTES del UPDATE
      (como hoy `markUploaded` antes de `confirmarTrasSubida`), ya no la
      puede reenviar, y el siguiente envío confirma sin ella: I3-foto
      (`TestSim_ControlPositivo_EstamparAntesDeLaMarcaCondicionalEsCazado`).

    El modelo estampa solo si el UPDATE confirmó, y así queda verde.
    **Pedido para la Tarea 11:** estampar y borrar las fotos solo después de
    que la marca condicional cambie la fila, o en la misma transacción.
  - **Rojo al revertir, comprobado:**
    - quitar la condición pone rojos el caso fijo, el control y la semilla
      congelada;
    - apagar la relectura en `aplicar` deja la semilla sin
      `relectura_foto_nueva`;
    - estampar antes del UPDATE pone roja la semilla nueva.
  - **Rapid:** la máquina de estados tiene `FotoTardia` y
    `FotoTardiaTrasRelectura`. Los guiones deterministas las intercalan con
    su propio RNG y la cobertura exige `relectura_foto_nueva` y
    `marca_condicional_sin_filas`.
- **Nota 2026-10-17, tercera: la marca condicional ya es LEÍDA, y queda fuera
  de P1 una carrera de origen.**
  - **Marca condicional (LEÍDO en msp-app-kt `fd582172`):**
    `VisitDao.confirmarTrasSubidaSiNoHayFotosNuevas`
    (`VisitDao.kt:295-305`, `UPDATE ... WHERE ID = :id AND NOT EXISTS (foto
    pendiente con ID NOT IN (:conocidas))`, devuelve las filas cambiadas) y
    `PendingVisitsWorker.confirmarConFotos` (`PendingVisitsWorker.kt:321-348`):
    estampa y borra las fotos solo si `marcadas > 0` (`:337`); con 0 filas y
    sin estar ya confirmada anota y reintenta (`Result.retry()`). Cumple el
    pedido para la Tarea 11 de la nota anterior. Que corra así en un teléfono
    es INFERIDO.
  - **Fuera de P1 (LEÍDO):** queda la carrera de origen en
    `RegistroDeVisitaAdapter.guardar`: las fotos se insertan **después** de
    que la transacción de la `Visit` hace commit. Cuando otro camino ya
    confirmó la visita, el worker reporta
    `visita_confirmada_por_otro_camino_con_foto_nueva` (msp-app-kt `385ff57c`,
    `PendingVisitsWorker.kt:701`). Arreglarla requiere al dueño y su propia
    compuerta; no se toca aquí.
  - **Consulta de solo lectura pendiente en producción, para el dueño:**
    `SELECT COUNT(*) FROM MSP_VISITAS WHERE ID <> LOWER(ID);`. En dev da 0 de
    226,759 filas (MEDIDO en dev). Producción: sin medir.
- **Sin verificar:** el middleware real de captura y el tope de 413 (son las
  ramas 6b sin integrar; aquí van modelados); el worker Kotlin real (Tarea
  17); en la versión Firebird no hay retenidas, candados ni commits que
  fallen (dentro de la transacción de prueba `RunInTx` es reentrante); el
  tiempo virtual con `testing/synctest` del spec §8.1 no se usó (la
  simulación no depende del reloj); reloj adelantado/atrasado y fallas de
  Android del catálogo §8.1 no se modelan.
- **Nota 2026-10-18: arreglo T4b integrado (aprobado por el dueño el
  2026-10-18; texto del autor de T4b, rama `feat/visitas-p1-t04b`).**
  - **Medido en el servicio (2026-10-17, dev, en proceso, `6bf352a` en
    `feat/visitas-p1-t04`):** `go test ./internal/visitas/app/ -run EVIS027 -v`,
    con un falso cuyo COMMIT queda y devuelve error: `modo=ambiguo
    err=firebird: commit: conexión cortada antes de la respuesta fila=true
    archivo=false borradas=[visitas/…/…-aaaaaaaaaaaaaaaa.jpg]`. La única fila
    nombra esa clave y la clave ya no existe. Controles: `confirmado` →
    `fila=true archivo=true borradas=[]`; `revertido` → `fila=false
    archivo=false`.
  - **Arreglo (`eaceb92` + `7bdd3f1`):** solo un error posterior a un closure
    exitoso se trata como commit incierto (`*commitInciertoError`,
    `Service.runInTx`). Se relee fuera de la transacción y se borra solo si la
    visita nueva no existe o si la fila de la foto nombra otra clave; un error
    o una lectura vacía conserva el archivo. Un error de `fn` limpia como
    antes. El criterio es el mismo del barrido posterior al commit (E-VIS-004).
    Guardas: las pruebas `…EVIS027_*` y `FalloAlHacerCommitLimpiaLosBlobs` con
    reversión real; rojo comprobado con M1 a M5 por el autor.
  - **Residuo que el autor dejó escrito:**
    - **Commit en vuelo:** un COMMIT todavía en vuelo durante la relectura no
      se ve con READ COMMITTED. Una visita nueva se lee como ausente y sus
      archivos se borran.
    - **Reparación en vuelo:** la relectura todavía ve la fila de la foto con
      la clave vieja; el archivo nuevo de este intento sale como huérfano y se
      borra; el COMMIT aterriza después y la fila apunta a la clave recién
      borrada.
  - **Ese residuo lo MIDIÓ la compuerta antes de E-VIS-030 (2026-10-19, FB4 y
    FB 5.0.3 desechables):** un commit que llega 2 s tarde deja la relectura
    ausente y T4b borra el archivo de una fila que aparece después. Por eso
    T4b sola no basta y entra con la regla de **E-VIS-030**: con error de
    commit no se borra nada.
  - **Simulación:** con T4b el commit ambiguo conserva el archivo y el
    teléfono confirma por el GET. La prueba
    `TestSim_EVIS027_CommitAmbiguoDejaFilaSinArchivoYSeResguarda` cambió de
    esperado y de nombre, como pedía el hallazgo de arriba:
    `TestSim_EVIS027_CommitAmbiguoConservaElArchivoYConfirma`; la semilla
    `falla-commit-ambiguo-con-fotos` exige ahora `marca_confirmada` en lugar
    de `marca_resguardada`. La rama "con resguardo" del hallazgo queda
    cerrada para el commit ambiguo que la simulación modela (instantáneo).
- **Lo usa:** P1 Tareas 17 (casos compartidos y formato de historial), 18 y
  21.

### E-VIS-028 · La reconciliación inversa no rejuvenece `CONFIRMADA_EN`: la visita confirmada se poda a los 30 días (P1 Tarea 13)

- **Nivel:** MEDIDO · **Estado:** VIGENTE (arreglado en msp-app-kt `30ef3c57`)
- **Defecto, MEDIDO por el revisor independiente el 2026-10-17** (Robolectric +
  Room en memoria): con 101 corridas diarias de la reconciliación inversa, una
  visita confirmada el 2026-09-20 seguía viva el 2026-12-31. La inversa
  reconfirmaba las visitas de su ventana con `VisitDao.confirmar` y reescribía
  `CONFIRMADA_EN` con la fecha de hoy, así que la poda de 30 días nunca la
  alcanzaba.
- **Control positivo:** sin la inversa, la poda sí borra la visita (la prueba
  `control positivo la poda respeta la ventana de 30 dias`); el defecto no es
  que la poda esté rota.
- **Arreglo (msp-app-kt `30ef3c57`):** `VisitDao.confirmar` usa
  `CONFIRMADA_EN = COALESCE(CONFIRMADA_EN, :ahora)` (`VisitDao.kt:278`): una
  ya confirmada conserva su fecha.
- **Pruebas que lo guardan:** `InversaNoRejuveneceLaConfirmadaTest` (D+31 se
  poda, D+29 no) y `VisitDaoEntregaTest` "E-VIS-028 confirmar no reescribe
  CONFIRMADA_EN de una ya confirmada". Las dos se ponen rojas al revertir el
  arreglo.
- **Sin verificar:** en un teléfono.
- **Lo usa:** P1 Tarea 13.

---

### E-VIS-029 · Sin límite, `visitas_estado` serían ~5,500 escrituras diarias a Firestore en la flota; con el límite, a lo más 24 por teléfono más los cambios (P1 Tarea 14)

- **Nivel:** INFERIDO · **Estado:** VIGENTE (límite en msp-app-kt `556d7751`, rama `feat/visitas-p1-t14`)
- **Leído (2026-10-17, msp-app-kt `feat/visitas-p1-t14`):** `VisitsReconcileWorker`
  corre cada 15 min (`VISITS_RECONCILE_PERIOD_MINUTES = 15L`,
  `WorkManagerUtils.kt:314`) y, desde la Tarea 14, manda `visitas_estado` por
  `RemoteLogger.logEvent`, que hace un `add` en `app_events` por evento.
- **Cuenta (INFERIDO):** 96 corridas al día por teléfono × 57 teléfonos
  (flota de la 2.17.2, "37 de 57", memoria del despliegue del 2026-08-16) =
  **5,472 escrituras al día** sin límite. Contra el plan gratuito de Firestore
  (20,000 escrituras al día) son ~27 %, de un solo evento.
- **Comparación (LEÍDO, grep 2026-10-17):** el resto de los emisores de
  `RemoteLogger` en `app/src/main` escribe ante eventos (inicio de sesión de
  sync, acciones de venta, errores, sync terminado, gemelos colapsados,
  instantánea del reporte al abrirlo); ninguno escribe por reloj. Control
  positivo: el mismo grep encuentra `TelemetriaDeVisitas.emitir` como el único
  emisor periódico.
- **Límite puesto:** `LimitadorDeEstadoDeVisitas` manda `visitas_estado` solo si
  cambia el contenido (sin contar `visitas.pendiente_mas_vieja_min`) o, sin
  cambio, como latido cada hora: techo de **24 al día por teléfono** más los
  cambios reales (≤ 1,368 latidos al día en 57 teléfonos). La alerta §12-5
  ("teléfono sin reporte > 24 h") sigue sirviendo. La memoria vive en
  `SharedPreferences` `visitas_telemetria`, fuera del respaldo.
- **Pruebas que lo guardan:** `LimitadorDeEstadoDeVisitasTest` "un dia sin
  cambios manda a lo mas un latido por hora" (96 corridas → 24 envíos) y
  `EstadoDeEnvioDeVisitasTest` "sin cambios no se vuelve a mandar en la
  siguiente corrida"; las dos se ponen rojas al quitar el límite o el latido.
- **Qué lo volvería MEDIDO:** el conteo diario de `app_events` con
  `eventName = visitas_estado` en la consola de Firestore (uso por colección)
  durante la primera semana del canario, comparado con el número de teléfonos
  activos.
- **Lo usa:** P1 Tarea 14; spec §12-5.

### E-VIS-043 · Una transacción de lectura-escritura abierta entre sentencias se ve con `MON$STATE = 0`, no 1

- **Nivel:** MEDIDO (bases desechables restauradas del artefacto, FB 4.0.2) ·
  **Estado:** VIGENTE
- **Medido:** 2026-10-18, contenedor desechable `msp-vis-p2-t07-desechable`
  (artefacto `msp-test-db.fbk.gz` + migraciones 47–68), prueba
  `visitasfb.TestE2E_Estampa_DentroDeLaTransaccion_EVIS043`. Con el repo dentro
  de su transacción (después de la lectura trivial), una consulta sin filtro de
  estado desde otra conexión devolvió:
  `1038` y `1040` con `estado=0 ro=0 att=106` (una de ellas es la del repo,
  ociosa entre sentencias; esa corrida no las distinguió),
  `1043 estado=1 ro=0 att=109` (la propia consulta, ejecutando) y `1041
  estado=0 att=109`. Ninguna transacción con `estado=1` salvo la propia. Con `MON$STATE = 1` la prueba **no** veía la
  transacción del repo (mapa vacío); con `MON$STATE IN (0, 1)` sí (p. ej.
  `1077` iniciada 4 ms antes del `now`).
- **Medido por el revisor independiente de la Tarea 7:** 2026-10-18,
  contenedor desechable propio (puerto 3058), lectura de `MON$TRANSACTIONS`
  desde otra conexión: la transacción 1120, ociosa entre sentencias, dio
  `MON$STATE = 0`, y la misma transacción ejecutando una sentencia dio `1`; la
  transacción de la propia lectura dio `1` en las dos lecturas. Tras un
  `BeginTx` sin ninguna sentencia, `MAX(MON$TRANSACTION_ID)` ya era 1120: el
  driver abre la transacción en el servidor al empezar
  (`firebirdsql@v0.9.19/transaction.go:96-108`). Por eso quitar la lectura
  trivial de `enTxConEstampa` no se pone rojo (mutación R4 de la Tarea 7): la
  lectura queda como defensa, no como lo que hace correcta la estampa.
- **Control positivo:** la propia consulta aparece con `MON$STATE = 1`: el
  filtro distingue "ejecutando" de "abierta"; y al leer el reloj antes de
  abrir la transacción (mutación R3) la prueba se pone roja.
- **Consecuencia:** un filtro `MON$STATE = 1` no ve las transacciones abiertas
  ociosas, que son justo las que pueden confirmar tarde. El spec §5.4.4-1
  copia ese filtro de la marca de pagos.
- **Referencia cruzada:** **E-COB-033** (`docs/evidencia/cobranza.md` de la rama
  `docs/cobranza-watermark-mon-state`): la misma causa en el watermark de pagos
  (`internal/cobranza/infra/ventfb/watermark.go:71`), MEDIDA en FB 4.0.2 y
  5.0.3 por otra compuerta. No se arregla aquí (capa 2).
- **Nota para la Tarea 9:** la marca segura de visitas **no** usa
  `MON$STATE = 1`. Debe contar como abiertas las transacciones de
  lectura-escritura en estado 0 y 1 (distintas de la propia), con
  `MON$TIMESTAMP` crudo y `.UTC()` (E-VIS-019).
- **Lo usa:** P2 Tarea 7 (prueba de la estampa), P2 Tarea 9 (marca segura).
- **Adenda 2026-10-20 · punto ciego de la prueba, MEDIDO en dev
  (`mueblera-firebird`, solo pruebas que revierten).** Avisado por el
  coordinador de P3 (E-VIS-095, `bcdff52`, rama `feat/visitas-p3-t4fix`).
  `TestE2E_Estampa_DentroDeLaTransaccion_EVIS043` decía garantizar que el
  reloj se lee "después de la lectura trivial", pero solo comprobaba que la
  transacción existiera, y el driver la abre en el BEGIN (ver arriba).
  Mutante: en `enTxConEstampa` (`repo.go`), `ahora := r.clock.Now()` movido
  ANTES de `iniciarTxSQL`. Resultado con la prueba como estaba: **VERDE 3 de
  3** (el hueco existía; lo mismo que la mutación R4 de la Tarea 7). Arreglo de
  la prueba: el reloj espía cuenta además, por transacción nueva, las lecturas
  de registro en `MON$RECORD_STATS` (`MON$RECORD_SEQ_READS +
  MON$RECORD_IDX_READS`) y exige que alguna sea > 0. Con el mutante: **ROJA 3
  de 3**, `lecturas = map[14042070:0 14042071:0]` → `"0" is not positive`.
  Con el código real: **VERDE 3 de 3**, `lecturas = map[14042099:1
  14042100:0]` (la del repo lleva la lectura de `RDB$DATABASE`; la otra
  transacción nueva, con 0, es ajena a la estampa). `enTxConEstampa` es el
  único punto de estampa (`Insert`, el relleno y `reestampar`), así que la
  prueba guarda los tres por la misma función; solo `Insert` se ejerce.
  **Sin verificar:** qué es la segunda transacción nueva con 0 lecturas (no se
  midió; INFERIDO que es la transacción automática de la conexión nueva del
  driver).

### E-VIS-044 · En el artefacto de pruebas, `COBRADOR_ID`, `FORMA_COBRO_ID`, `LAT`, `LNG` y `ZONA_CLIENTE_ID` de `MSP_VISITAS` son NOT NULL

- **Nivel:** MEDIDO (artefacto) · **Estado:** VIGENTE · dev y producción PENDIENTE
- **Leído:** `000047_create_msp_visitas.up.sql` declara esas cinco columnas
  nulables, pero solo crea la tabla si no existe (E-VIS-021): donde ya existía,
  manda la definición heredada.
- **Medido:** 2026-10-18, base desechable del artefacto `msp-test-db.fbk.gz`:
  `RDB$RELATION_FIELDS.RDB$NULL_FLAG = 1` en las cinco (y en `ID`, `COBRADOR`,
  `FECHA`, `TIPO_VISITA`, `CLIENTE_ID`); un `INSERT` con `LAT` nulo falla con
  `validation error for column "MSP_VISITAS"."LAT", value "*** null ***"`.
  `TestE2E_Lectura_ColumnasNulasDeFilasLegadas` registra
  `columnas que admiten NULL en esta base: []` y se salta.
- **Control positivo:** la misma consulta de catálogo da `<null>` (nulable) en
  `NOTA`, `IMPTE_DOCTO_CC_ID` y las siete columnas de la 000067.
- **Consecuencia:** la premisa del plan (Tarea 7, paso 3: "la tabla los permite
  nulos") sale del texto de la migración, no de la tabla. El repo los escanea
  como nulables de todos modos (defensa: no cuesta nada y una fila rara no
  tumba una página); la lectura de una fila con esos campos en NULL quedó sin
  ejercer.
- **Qué lo volvería MEDIDO en dev y producción:** la misma consulta de
  `RDB$RELATION_FIELDS` (solo lectura) en las dos bases.
- **Lo usa:** P2 Tarea 7 (escaneo de filas legadas), Tarea 10 (canal de bajada).

### E-VIS-045 · Un campo base INTEGER de la visita que no cabe en int32 responde 500, no 422

- **Nivel:** MEDIDO (base desechable) · **Estado:** VIGENTE · arreglo HECHO en P2 Tarea 8 (E-VIS-046)
- **Leído:** `NewVisita` (`internal/visitas/domain/visita.go`) no acota
  `CobradorID`, `FormaCobroID`, `ZonaClienteID`, `ClienteID` (solo `> 0`) ni
  `ImpteDoctoCCID`; las columnas de `MSP_VISITAS` son `INTEGER` (int32). El
  valor llega al `INSERT` y el servidor lo rechaza con `-303 numeric value is
  out of range` (la misma falla medida para `PROMESA_VENTA_ID` antes de
  `b897ae3`, que ya responde 422 `visita_promesa_venta_invalida`).
- **Medido:** 2026-10-18, revisor independiente de la Tarea 7, en su base
  desechable: `cobrador_id`, `forma_cobro_id`, `zona_cliente_id`,
  `cliente_id` e `impte_docto_cc_id` con `2147483648` → **HTTP 500
  `firebird_error`**, uno por uno.
- **Control positivo:** la misma petición con valores que caben → **201**.
- **Por qué importa:** un 5xx el teléfono lo reintenta (y en el tope lo marca
  enviado, E-VIS-001); un dato que nunca va a caber debe ser 422 con su
  código, resguardado en la bandeja.
- **Arreglo:** en P2 Tarea 8 (contrato HTTP), no en la Tarea 7. Cuando se
  acote `COBRADOR_ID`, `TestE2E_Estampa_DentroDeLaTransaccion_EVIS043` (que
  usa `COBRADOR_ID = MaxInt32+1` para hacer fallar el `INSERT` después de leer
  el reloj) tiene que buscar otra falla forzada; nunca un `COMMIT`.
- **Lo usa:** P2 Tarea 8.

### E-VIS-046 · Con el arreglo, cada campo base INTEGER fuera de int32 responde 422 con su código y queda en la bandeja

- **Nivel:** MEDIDO (base desechable) · **Estado:** VIGENTE
- **Medido:** 2026-10-18, contenedor desechable `msp-vis-p2-t08-desechable`
  (puerto 3059; artefacto `msp-test-db.fbk.gz` + migraciones 47, 50 y 52–68, la
  66 de `feat/desempeno-pulido-2`; la 51 ya venía aplicada en el artefacto),
  prueba `visitashttp.TestE2E_CampoBaseFueraDeInt32Es422_EVIS046`: `cliente_id`,
  `cobrador_id`, `forma_cobro_id`, `zona_cliente_id` e `impte_docto_cc_id` con
  `2147483648`, uno por uno → **422** con
  `visita_cliente_id_out_of_range`, `visita_cobrador_id_out_of_range`,
  `visita_forma_cobro_id_out_of_range`, `visita_zona_cliente_id_out_of_range`
  y `visita_impte_docto_cc_id_out_of_range`, `X-Intent-Captured` presente,
  cero filas en `MSP_VISITAS` y una fila nueva en la bandeja por cada uno.
- **Control positivo:** la misma petición con `2147483647` en `cobrador_id` e
  `impte_docto_cc_id` → 201, sin captura. **Rojo al revertir:** con la regla
  apagada en `NewVisita` la misma prueba da `expected: 422, actual: 500`
  (reproduce E-VIS-045) y 10 subcasos de
  `domain.TestNewVisita_CampoBaseFueraDeInt32_EVIS046` fallan.
- **Dónde:** `internal/visitas/domain/visita.go` (`validarCamposInt32`), códigos
  en `errors.go`. Los códigos los propone esta tarea: el spec §5.2.2 no los
  define. Mensajes: «el id del cliente no es válido», «el id del cobrador no es
  válido», «la forma de cobro no es válida», «la zona del cliente no es
  válida», «el pago vinculado a la visita no es válido».
- **Consecuencia para E-VIS-043:** la falla forzada de
  `TestE2E_Estampa_DentroDeLaTransaccion_EVIS043` ya no puede salir de
  `NewVisita`; la visita se arma con `RehydrateVisita` (que no valida) y el
  servidor sigue rechazando el mismo `INSERT` después del reloj. Sin `COMMIT`.
  Medido verde ese día, con `visita_not_found` al releer (revertida).
- **Lo usa:** P2 Tarea 8.

### E-VIS-047 · El reenvío con un compromiso distinto es 422, queda en la bandeja con `X-Intent-Captured` y no cambia la fila

- **Nivel:** MEDIDO (base desechable) · **Estado:** VIGENTE
- **Medido:** 2026-10-18, misma base que E-VIS-046, prueba
  `visitashttp.TestE2E_Reenvio_CompromisoDistintoSeCapturaEnLaBandeja` (la que
  la Tarea 7 dejó a esta), con la captura montada como en producción: primer
  envío con promesa `2026-10-20` → 201; reenvío igual → 201; reenvío con
  `2026-10-21` → **422** `visita_compromiso_distinto` («esta visita ya tiene
  otro compromiso registrado»), `X-Intent-Captured` presente, una fila en la
  bandeja, y `PROMESA_FECHA` sigue en `2026-10-20`.
- **Control positivo:** los dos 201 no dejan fila en la bandeja (cero
  capturas antes del distinto). **Rojo al revertir:** con `case d.Distinto`
  apagado en `app/reenvio.go` la prueba falla.
- **Lo usa:** P2 Tarea 8; P2 Tarea 15 (el teléfono resguarda el 422).

### E-VIS-048 · `GET /v2/visitas/by-ids` sin `detalle` responde byte a byte lo de antes del contrato 3

- **Nivel:** MEDIDO (pruebas con fakes) · **Estado:** VIGENTE
- **Medido:** 2026-10-18. El golden
  `internal/visitas/infra/visitashttp/testdata/by-ids-sin-detalle.golden.json`
  se grabó con el código de **antes** del cambio (HEAD `1812811` más solo la
  prueba), y `TestHTTP_ByIDs_SinDetalleIgualAHoy_EVIS048` compara cuerpo y
  `Content-Type: application/json` contra él con el código nuevo: igual.
  `detalle=0` también responde el arreglo de ids
  (`TestHTTP_ByIDs_DetalleCeroEsElArregloDeIDs`).
- **Control positivo:** devolver otra forma sin detalle (un objeto
  `{"ids": …}`) pone roja la prueba.
- **Cómo:** una sola operación de Huma con `Body any` y `detalle` como query
  `bool`, no la ruta chi aparte que sugería el plan: así los errores
  (`ids_required`, `ids_invalid`, `ids_too_many`) y la autorización son los
  mismos con y sin detalle, y la OpenAPI publica el parámetro y un `oneOf` de
  las dos respuestas (`TestOpenAPI_ContratoV3`, rojo si se quita
  `describeByIDsResponse`).
- **No medido:** contra un teléfono viejo real; solo contra el golden.
- **Lo usa:** P2 Tarea 8; P2 Tarea 15.

### E-VIS-049 · `ColumnaDe` del documento 1 está fusionada en su rama de integración con la forma del plan, sin compromiso

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-10-18,
  `git show feat/desempeno-pulido-2:internal/desempeno/domain/columna.go:37`
  (lo mismo en `feat/desempeno-p2-t04` y `feat/desempeno-p2-t12`):
  `func ColumnaDe(r ResultadoCuenta, hoy Fecha) Columna`, con `Columna`
  `por_visitar`/`no_paga`/`pagados`. Ningún `.go` de `internal/desempeno` en esa rama
  importa `internal/visitas` (`git grep '"github.com/abdimuy/msp-api/internal/visitas'
  feat/desempeno-pulido-2 -- internal/desempeno/` → sin coincidencias; control
  positivo: el mismo grep sobre `cmd/api/` encuentra 2 en `server.go` y 3 en
  `visitas_wiring.go`). No está en `main`
  (`git merge-base --is-ancestor feat/desempeno-p2-t04 main` → no).
- **Consecuencia:** la forma coincide con el plan del documento 1 (Tarea 4);
  todavía no consume `visitas.AgendaReader` ni `ColumnaSugerida`. La Tarea 13
  de visitas P2 es la que agrega `*CompromisoCuenta` a `ColumnaDe`, coordinada
  con el dueño del documento 1. La Tarea 8 no toca `internal/desempeno`. Los
  literales de `visitas.ColumnaSugerida` (`por_visitar`, `no_paga`) son los de
  `desempeno.Columna`.
- **Qué lo volvería MEDIDO:** la prueba de la Tarea 13 Step 1 (8 tratos × 4
  fechas × cada `ColumnaSugerida`), cuando el documento 1 esté fusionado.
- **Lo usa:** P2 Tareas 8 y 13.

### E-VIS-050 · `by-ids?detalle=1` con 100 ids pasa de 201 lecturas a 2, con la misma salida byte a byte

- **Nivel:** MEDIDO (base desechable) · **Estado:** VIGENTE
- **Antes** (implementación de `d859f26`, una visita y sus fotos por id),
  medido el 2026-10-18 en `msp-vis-p2-t08-desechable` (puerto 3059, misma
  receta que E-VIS-046, reconstruido para esta medición), con 100 visitas
  sembradas en `WithTestTransaction` (1 de cada 3 con promesa, 1 de cada 4 con
  cita, 1 de cada 5 con una foto), 3 llamadas de calentamiento y 30 medidas,
  `TestE2E_ByIDs_ConDetalleMedicion_EVIS050` (`MEDIR_BYIDS=1`):
  **201 lecturas del repositorio por petición** (1 `FindExistingIDs` + 100
  `FindByID` + 100 `ListImagenes`), **p50 287 ms, p90 565 ms, máx 754 ms**.
  El revisor midió en su base p50 386 ms y máximo 583 ms.
- **Después** (`FindByIDs` y `ListImagenesDeVisitas`, cada uno un
  `SELECT … WHERE … IN (…)` por tanda de hasta 100, en una transacción de
  lectura), misma prueba y misma base: **2 lecturas** (1 + 1), **p50 19 ms,
  p90 21 ms, máx 22 ms**. Las lecturas se cuentan con un decorador del
  repositorio real: cada método ejecuta una sentencia por tanda (LEÍDO,
  `internal/visitas/infra/visitasfb/lote.go`). La latencia es del desechable
  local, no de producción.
- **Misma salida:** el golden
  `internal/visitas/infra/visitashttp/testdata/by-ids-con-detalle.golden.json`
  se grabó con la implementación de antes (caso con promesa completa, promesa
  solo con fecha, cita con y sin hora, sin bloques, dos fotos desordenadas, una
  foto sin archivo, ids repetidos y desconocidos), y
  `TestHTTP_ByIDs_ConDetalleIgualALaDeUnaConsultaPorID_EVIS050` da los mismos
  bytes con la de lotes. Contra Firebird,
  `TestE2E_ByIDs_ConDetalleIgualAGetPorID_EVIS050` compara cada uno de los 100
  objetos con `GET /v2/visitas/{id}` (que sigue leyendo una visita a la vez) y
  exige 1 + 1 lecturas. Las fotos pasan por `imagenIDsConArchivo`, la misma
  función que usa `GET /visitas/{id}` (E-VIS-022).
- **Hallazgo al medir:** un id repetido en dos tandas distintas volvía dos
  veces (252 de 250 en
  `TestE2E_FindByIDsYListImagenesDeVisitas_EnTandas_EVIS050`); se quitan los
  repetidos antes de partir en tandas. El HTTP ya acota a 100 ids, así que no
  se alcanzaba por la ruta, pero el repositorio queda correcto por sí mismo.
- **Rojo al revertir** (cada uno comprobado y restaurado): sin quitar
  repetidos, rojo; una tanda que pierde su último id, rojo; sin ordenar por
  id, el golden rojo; las fotos sin el filtro de archivo, el golden rojo; de
  vuelta a una lectura por id, rojo la E2E de conteo.
- **Lo usa:** P2 Tarea 8; P2 Tarea 15 (reconciliador del teléfono).

---

### E-VIS-034 · Los bloques promesa y cita validan las reglas de §5.2.2; la fecha y la hora civiles solo aceptan la forma canónica (P2 Tarea 3)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-18, en dev (pruebas unitarias del dominio, sin base),
  rama `feat/visitas-p2-dominio`, commit `014a519`.
- **Qué se sostiene:** `NuevaPromesa` y `NuevaCita`
  (`internal/visitas/domain/compromiso.go`) aplican las seis reglas de spec
  §5.2.2, en orden incompleta → fecha → monto → venta, con los códigos y
  mensajes exactos (`visita_promesa_*`, `visita_cita_*`,
  `visita_compromiso_distinto`, todos 422). Una fecha pasada o lejana se
  acepta. `ParseFechaCivil` y `ParseHoraCivil` (`calendario.go`) solo aceptan
  `YYYY-MM-DD` y `HH:MM`. `FechaCivilDe` usa la zona inyectada: 05:30Z del 17
  es el día 16 en CDMX (Review Focus 2).
- **Pruebas que lo guardan:** `TestNuevaPromesa_Reglas_EVIS034`,
  `TestNuevaCita_Reglas_EVIS034`, `TestFechaCivil_ParseEstricto_EVIS034`,
  `TestFechaCivilDe_UsaLaZonaDelNegocio_EVIS034`,
  `TestErroresDeCompromiso_CodigosYMensajes`, y las propiedades `rapid` de ida
  y vuelta y de `DiasHasta`.
- **Control positivo (rojo al revertir, medido):** 9 mutantes, todos ROJO:
  hora no canónica aceptada, `FechaCivilDe` en UTC, monto 0 aceptado, venta 0
  aceptada, promesa sin fecha, código de cita cambiado, igualdad que ignora la
  hora, igualdad que ignora el monto, `DiasHasta` invertido.
- **Mutante equivalente, medido:** quitar el chequeo de forma canónica de
  `ParseFechaCivil` no cambia nada. `time.Parse("2006-01-02")` aceptó 656,926
  variantes casi canónicas (sustituir, borrar o insertar un carácter) y todas
  eran canónicas. El chequeo se queda como defensa.
- **Lo usa:** P2 Tareas 4, 5, 7 y 8.

---

### E-VIS-035 · `CompararReenvio` implementa la tabla 5.2.3: la ausencia nunca borra (I10) y un bloque distinto da 422 sin rellenar (P2 Tarea 4)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-18, en dev (pruebas unitarias), commits `71e6a35` y
  `50baff9`.
- **Qué se sostiene:** `CompararReenvio` (`internal/visitas/domain/reenvio.go`)
  decide cada bloque por separado:
  - bloque nulo en el servidor y presente en la petición → rellenar;
  - igual → nada;
  - presente en el servidor y ausente en la petición → nada (I10, Review
    Focus 3);
  - distinto → `Distinto` (422 `visita_compromiso_distinto`, DA-1).
  - Precisión de este dominio: si algún bloque es distinto, no se rellena
    ninguno, porque el 422 deja la petición entera en la bandeja.
  - Los campos base distintos solo se reportan (fase A, DA-12), con nota en
    NFC, lat/lng con tolerancia 1e-7, impte nulo ≡ 0 y fecha al segundo UTC.
    El nombre del cobrador no es base.
- `NewVisita` valida los bloques después de las reglas de antes, no estampa
  `UpdatedAt` (lo estampa el repositorio dentro de la transacción, §5.4.4-2) y
  deja `CreatedBy` nulo si llega `uuid.Nil`.
- **Pruebas que lo guardan:** `TestReenvio_Tabla523_EVIS035` (incluye "cita
  igual: nada" y "promesa y cita iguales: nada", que pidió el revisor),
  `TestReenvio_BloqueAusenteNoBorra`,
  `TestReenvio_Propiedad_MismoContenidoNoHaceNada`, `TestReenvio_CadaCampoBase`,
  `TestNewVisita_ConCompromiso_EVIS035`.
- **Control positivo (rojo al revertir, medido):** 13 mutantes, todos ROJO:
  - la ausencia borra;
  - promesa distinta no detectada; cita distinta no detectada;
  - relleno que ignora el bloque nulo del servidor (promesa y cita; al
    revisor solo le sobrevivió el de la cita);
  - sin NFC; sin tolerancia; impte nulo distinto de 0; fecha con subsegundos;
  - `NewVisita` sin validar bloques; "distinto anula relleno" quitado.
- **Lo usa:** P2 Tarea 7 (`TestReenvio_BloqueAusenteNoBorra` del servicio) y
  Tarea 19.

---

### E-VIS-036 · `DerivarCompromisos` es pura, sin reloj ni estado guardado, y coincide con los casos compartidos de `testdata/compromisos/` (I5, I9; P2 Tarea 5)

- **Nivel:** MEDIDO · **Estado:** VIGENTE (lado Go; el lado Kotlin es P2 Tarea 17)
- **Medido:** 2026-10-18, en dev, commits `76d16fd`, `50baff9` y `9ade965`.
- **Qué se sostiene:**
  - `DerivarCompromisos` (`internal/visitas/domain/derivar_compromisos.go`)
    sigue los siete puntos del plan y da lo esperado en los casos de
    `testdata/compromisos/` (55 al medirse; 52 desde E-VIS-038), incluidos los obligatorios
    `021-empate-mismo-segundo.json` (gana el menor id en orden de bytes) y
    `022-visita-2330-local.json` ("hoy" y el día del pago sin hora en la zona
    del negocio).
  - El cargador exige `hoy == FechaCivilDe(ahora, zona)` en cada caso, claves
    exactas y literales del catálogo; `VERSION` es el SHA-256 de los `.json`
    ordenados.
  - `AlcanceDe` coincide literal por literal con desempeño
    (`cmd/api/alcance_visitas_paridad_test.go`).
- **I9 / sin reloj:** prueba de forma sobre el AST de cada archivo no-prueba
  del paquete (`time.Now`, `Since`, `Until` y `Local`, con alias). Control
  positivo: el mismo buscador encuentra `time.Now` en
  `internal/platform/idempotency/idempotency.go` y en un archivo sintético.
- **Propiedades `rapid`:** solo aparecen ventas de `cuentas` con visita
  aplicable; resultado idempotente e independiente del orden; no muta la
  entrada; sin pagos no hay `cumplida`.
- **Control positivo (rojo al revertir, medido):** todos ROJO, entre ellos:
  - `After` cambiado por `!Before` (caso 031); desempate por id mayor (021);
  - pago sin hora en UTC (022); inicio de la cita en UTC (049);
  - rechazado que cierra; gracia de 15 días;
  - promesa que aplica a otra venta; `>=` cambiado por `>`;
  - quitar el punto 5; cita vieja que revive (056);
  - cita que no fuerza alcance cliente; columna de cita futura;
  - "hoy" calculado en UTC; un literal de alcance cambiado (paridad);
  - visitas de venta filtradas por cliente, que sobrevivía y ya muere con el
    caso 045;
  - visita de venta sin venta pasada al cliente, que muere solo con el caso
    046 de los compartidos.
- **Pendiente fuera de esta rama:** `.gitattributes` no tiene
  `testdata/compromisos/** -text`. El archivo está vedado por la guardia de
  aislamiento (`scripts/guardia-aislamiento.lista:18-19`) y necesita un
  `@permitir` aprobado por el dueño; msp-app-kt necesita la misma línea (T17).
- **Lo usa:** P2 Tareas 11, 12, 17 y 21.

---

### E-VIS-037 · El monto de la promesa acompaña a la cita solo en la venta de la promesa; promesa y cita a la vez gana la cita, decidido por el dueño (P2, revisión)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-18, en dev, commits `1e3eba6` y `ab263a6`.
- **Defecto encontrado por el revisor independiente:** una visita con promesa
  y cita pegaba el monto de la promesa a la cita en todas las ventas del
  cliente. Ahora va solo si `Promesa.VentaID` es nulo o es V (`promesaEsDe`).
  Lo cubren los casos 043 (promesa a la otra venta: monto solo en la 101) y
  044 (promesa sin venta: monto en las dos); 043 estuvo ROJO antes del arreglo.
- **Decisión del dueño, 2026-10-17:** con promesa y cita a la vez, la cuenta
  queda en "Por visitar" y gana la cita. Es el caso 050 del documento 1
  (`testdata/estado-cuenta/050-promesa-y-cita-a-la-vez-por-visitar.json`, en
  la rama `feat/desempeno-p2-t09b`). Su espejo es
  `testdata/compromisos/047-promesa-y-cita-a-la-vez-por-visitar-caso-050.json`,
  con la misma visita y el mismo hoy: da cita `vigente_futura` y
  `por_visitar`, **equivalente al 050**. Registrado en spec §5.3.1/§5.3.2.
- **Control positivo (rojo al revertir, medido):** pegar el monto siempre →
  ROJO; no aceptar la promesa sin venta → ROJO; tratar promesa+cita como
  promesa → ROJO (047).
- **Lo usa:** P2 Tareas 11, 17 y 21; interfaz con el documento 1 (§5.6).

---

### E-VIS-038 · Una visita posterior sin compromiso, anterior al inicio de la cita, NO la reemplaza: la cita sigue vigente (P2, revisión; decidido por el dueño 2026-10-18)

- **Nivel:** MEDIDO · **Estado:** VIGENTE — **DECIDIDA por el dueño el
  2026-10-18** (opción 2). Antes estuvo PENDIENTE DUEÑO, con las dos opciones
  implementadas (commits `0a11a97` y `9ade965` de `feat/visitas-p2-dominio`).
- **Medido:** 2026-10-18, en dev (pruebas unitarias), commits `983f8a7`
  (la regla decidida y los casos) y `8184d3b` (se quita la opción descartada)
  de `feat/visitas-p2-t08`.
- **La regla:** cuando la visita más reciente a V no trae compromiso y antes
  hubo una cita, la responde una sola función, `desenlaceCitaAnterior`
  (`internal/visitas/domain/derivar_compromisos.go`):
  - una visita aplicable con instante ≥ inicio de la cita la **cumple**
    (`cita_cumplida`);
  - una visita intermedia **con** compromiso para V la **reemplaza** (caso 054,
    `cita-reemplazada-por-promesa-intermedia`; lectura de este dominio que el
    revisor aceptó);
  - una visita **sin** compromiso anterior al inicio **no** la reemplaza: la
    cita **sigue**, con su estado por pago (medido desde la visita de la cita,
    caso 055) o por día.
  - Solo cuenta la cita más reciente: una cita vieja no revive (casos 050 y 056).
- **Opción descartada:** "manda la visita más reciente; un 'no estaba' antes de
  la hora reemplaza la cita". Se quitó del código: `ReglaCitaAnterior`,
  `DerivarCompromisosConRegla` y la rama de dos opciones ya no existen. Los
  casos compartidos describen una sola regla y no llevan `regla_cita_anterior`.
  Los casos que solo valían para la opción descartada (018, 034, 042 y 051) se
  eliminaron porque su versión de la regla decidida ya existía (048, 049, 050 y
  052); sus números no se reutilizan. Kotlin (Tarea 17) implementa una sola regla.
- **Pruebas que lo guardan:** `TestCasosCompromisos_CadaCasoContraLaDerivacion_EVIS036`
  sobre los 52 casos, y `TestCasosCompromisos_CoberturaMinima`, que exige los
  canónicos 048, 052 y 055.
- **Control positivo (rojo al revertir, medido 2026-10-18):**
  - Con la regla descartada (un "no estaba" previo reemplaza la cita), la suite
    de casos se pone ROJA: fallan 048, 049, 050, 052, 053 y 055.
  - También ROJO: la intermedia con compromiso no reemplaza; el pago se mide
    desde la visita más reciente; la cita que sigue ignora el pago; `>` en vez
    de `>=`.
  - La cita vieja que revive sobrevivió al quitar los casos de la opción 1 y
    ahora muere con el caso nuevo 056
    (`cita-vieja-cumplida-no-revive-tras-reemplazo`).
- **Pendiente fuera de esta rama:** el mismo cambio en `Compromisos.kt` (Tarea 17).
- **Lo usa:** P2 Tareas 11, 17 y 21.
### E-VIS-030 · Con error de COMMIT no se borra ningún archivo: el COMMIT puede quedar, o llegar 2 s tarde, y no se distingue (agente adversario T19 + compuerta antes)

- **Nivel:** MEDIDO (compuerta antes, Firebird 4 y 5.0.3 desechables;
  simulación; prueba de integración propia en Firebird 5.0.3 desechable) ·
  **Estado:** VIGENTE (arreglado en `feat/visitas-p1-e030`)
- **Origen (agente adversario, Tarea 19, `7e7a395`, 2026-10-18, MEDIDO en la
  simulación):** A sube la visita con su foto; el COMMIT queda pero la llamada
  de commit no regresa. El teléfono reintenta: B hace replay, el GET lista la
  foto y el teléfono confirma y **borra su archivo local**. Después el commit
  de A regresa con error y su `cleanupBlobs` borra la clave que la fila
  confirmada nombra. by-ids no mira fotos y el barrido E-APP-079 exige
  `SUBIDA_EN IS NULL`: **pérdida permanente** (I3-foto). Corrige a E-VIS-027:
  su rama "sin resguardo, el reenvío repara" no vale con un reintento
  concurrente.
- **Compuerta antes del adversario (verificador independiente, 2026-10-18):**
  PARCIAL. El defecto existe; la variante por **cancelación** del contexto
  quedó **REFUTADA** (MEDIDO: cancelar durante el commit da `nil` a los
  806 ms; cancelar antes da `ErrTxDone` sin confirmar,
  `database/sql/sql.go:2287-2320`). Su semilla
  `cancelacion-tras-commit-con-replay-concurrente` **no se integró** (nota en
  `internal/visitas/sim/adversario_test.go`).
- **Compuerta antes del arreglo (verificador independiente, 2026-10-19,
  MEDIDO en `verif-commit-fb4-desechable` y `verif-commit-fb5-desechable`, con
  el código real de `94e3b7d` y `7bdd3f1`, proxy TCP sobre el paquete
  `op_commit` (`0000001e`), `wire_crypt=false`):**
  1. `tx.Commit()` devuelve `firebird: commit: EOF` con la fila ya
     confirmada (control: otra conexión ve `visita=1 imagen=1`; control
     negativo descartando antes de reenviar: `0 0`). Con `94e3b7d`:
     `archivo=false` sobre una fila confirmada.
  2. "Commit perdido" y "commit hecho" dan el mismo texto, tipo y
     `Is(io.EOF)=true`, `Is(ErrBadConn)=false`: **no se distinguen**. Sí se
     distingue error de `fn` contra error de commit
     (`internal/platform/firebird/transaction.go:127-131`; `fnOK` en
     `internal/visitas/app/service.go`, `*commitInciertoError`).
  3. **La relectura de T4b tiene ventana:** con el `op_commit` reenviado 2 s
     después y la conexión muerta sacada del pool por un Ping, `7bdd3f1`
     relee "ausente", borra, y "tras 2s: visita=1 imagen=1 archivo=false"
     (FB4 y FB5). La misma ventana en la reparación (la relectura ve la clave
     vieja y toma la nueva por huérfana) era LEÍDO; aquí queda MEDIDO en
     proceso (abajo).
  4. No hay conserje de blobs de visitas (`failedintentblobfs.SweepOrphans`
     solo recorre `FailedIntentBlobDir`).
  5. Hallazgo aparte: ver "Conexión muerta" abajo.
  Salidas: `scratchpad/verif-commit/salida.txt` y `salida-drain.txt` de la
  sesión del coordinador (fuera de git).
- **Arreglo (opción (b) del coordinador, sobre T4b ya aprobada):** cuando el
  error viene del COMMIT (`*commitInciertoError`) **no se borra ningún
  archivo**, ni en el camino normal ni en la reparación, y no se relee.
  `conservarTrasCommitIncierto`
  (`internal/visitas/app/registrar_visita_con_imagenes.go`) emite un WARN
  `visitas.blob_conservado_commit_incierto` por clave con `evidencia`,
  `visita_id`, `imagen_id`, `storage_key`, `conservados_total` (contador
  acumulado del proceso) y `error`; el mismo contador se lee con
  `Service.BlobsConservadosPorCommitIncierto`. **No hay telemetría de
  servidor:** no hay `MeterProvider` configurado (búsqueda de
  `MeterProvider|otel.Meter|prometheus|expvar` en el repo, 2026-10-18: solo
  el comentario de `internal/platform/firebird/firebird.go:91`, que cuenta con
  el meter noop cuando no hay `MeterProvider`; control positivo: la misma
  búsqueda sí encuentra ese comentario). El log estructurado es la única
  medida de huérfanos. Con error de `fn` la transacción se revirtió con
  certeza y `cleanupBlobs` borra como antes. El barrido posterior a un COMMIT
  exitoso (E-VIS-004) no cambia.
- **Pruebas que lo guardan:**
  - app: `TestRegistrarVisitaConImagenes_EVIS030_CommitTardioNoBorraElArchivo`
    (visita nueva y reparación en vuelo, con un falso cuyo COMMIT aterriza
    después de la relectura),
    `…EVIS030_CommitInciertoAvisaCadaClaveConservada` (3 WARN, contador
    1-2-3), `…EVIS030_FalloAlHacerCommitConservaLosBlobs` (antes
    `FalloAlHacerCommitLimpiaLosBlobs`), y cambian de esperado la fila
    "revertido" de `…EVIS027_CommitAmbiguoNoBorraElArchivoDeLaFilaConfirmada`
    y `…EVIS004_ReparacionConTxFallidaSoloBorraLoSuyo`. Se conserva
    `…EVIS027_FalloDeFnConFirebirdCaidoNoDejaHuerfanos` (error de `fn`
    borra).
  - simulación: semilla nueva `testdata/semillas/commit-tardio-con-fotos`
    (falla forzada `commit_ambiguo:tardio`: el COMMIT devuelve error y las
    filas aterrizan al terminar la petición) y
    `TestSim_EVIS030_CommitTardioConservaElArchivo`; la semilla del
    adversario pasó a `testdata/semillas/adversario-commit-ambiguo-con-replay-concurrente`
    y `TestSim_Adversario_CommitAmbiguoConReplayNoLoRecuperaNadie` se
    invirtió en `TestSim_EVIS030_CommitAmbiguoConReplayConservaLaFoto`.
  - integración (Firebird real):
    `internal/visitas/infra/visitasfb/commit_tardio_integration_test.go`,
    `TestIntegracion_EVIS030_CommitTardioDosSegundosConservaElArchivo`: proxy
    TCP que corta al cliente en el `op_commit` y lo reenvía 2 s después.
    Controles en la misma prueba: el proxy retuvo un `op_commit`, el error
    vuelve (`firebird: commit: EOF`), la fila **no** se ve justo después y
    **sí** aparece después. `TestIntegracion_EVIS030_ControlSinRetencionConfirmaConArchivo`
    es el control con el proxy transparente. **Confirma filas:** exige
    `VISITAS_FB_DESECHABLE=1` además de `FB_DATABASE`, y se salta antes de
    abrir el pool si `FB_PORT` está vacío o es 3050, o si `FB_DATABASE`
    contiene `MUEBLERA.FDB` sin distinguir mayúsculas
    (`motivoParaNoConfirmarFilas`, compuerta después, 2026-10-18). La guarda
    la prueba `TestMotivoParaNoConfirmarFilas_EVIS030_SeNiegaALaBaseDeDev` sin
    conectarse a nada; cada condición quitada pone rojos sus casos, y sin la
    llamada la prueba intenta conectarse (MEDIDO con `FB_HOST=192.0.2.1`,
    inalcanzable: `dial tcp 192.0.2.1:3050: operation timed out`). El
    desechable se restaura como `E030-DESECHABLE.FDB`. Borra en `t.Cleanup`
    (imágenes antes que visita, sin descartar el error).
- **Medido (2026-10-18, Mac del desarrollador, contenedor
  `msp-vis-p1-e030-desechable`, Firebird 5.0.3, puerto 3063, restaurado de
  `msp-test-db.fbk.gz` + migraciones 47, 50, 52-65 de la rama; borrado al
  terminar):** `go test -race -run TestIntegracion_EVIS030
  ./internal/visitas/infra/visitasfb/` → 2 PASS. Control positivo de la
  conexión: con el contenedor detenido la prueba falla con `dial tcp
  127.0.0.1:3063: connection refused`. Residuo tras cada corrida:
  `COUNT(*)` de `MSP_VISITAS` y `MSP_VISITAS_IMAGENES` → 0 y 0.
- **Rojo al revertir (2026-10-18, cada uno restaurado y `git diff` limpio):**
  | Revertido | Rojas |
  |---|---|
  | solo la regla nueva (T4b queda) | integración `CommitTardioDosSegundos…` ("la fila confirmada tarde conserva su archivo"), app `CommitTardio…` (las dos variantes), `CommitInciertoAvisa…`, `FalloAlHacerCommitConserva…`, `ReparacionConTxFallida…`, fila "revertido"; sim `TestSim_EVIS030_CommitTardio…` (`fotosEnDisco=0 estado=resguardada`) y la semilla `commit-tardio-con-fotos` |
  | T4b y la regla (código de `fc965d4`) | lo anterior más la semilla del adversario (I3-foto, paso 12), `TestSim_EVIS030_CommitAmbiguoConReplay…`, `TestSim_EVIS027_CommitAmbiguoConserva…` y `falla-commit-ambiguo-con-fotos` |
- **Prueba estabilizada (2026-10-18, `6789905`):** con el paquete completo
  `TestIntegracion_EVIS030_CommitTardioDosSegundosConservaElArchivo` fallaba
  2 de 10 (MEDIDO por el revisor de la compuerta después de T9 de P2; ya
  fallaba en `b212c91`): compartía el pool de `fbtestutil` y la relectura de
  control podía llegar después del COMMIT retenido de 2 s. Ahora el escenario
  abre su pool directo y el intermediario retiene el COMMIT hasta que la
  prueba lo suelta, después de la relectura (barrera). Medido en un
  desechable nuevo (FB 5.0.3, puerto 3069, `E030B-DESECHABLE.FDB`, artefacto
  + migraciones 47, 50, 52-65 de esta rama; borrado al terminar): `go test
  -race -count=1 ./internal/visitas/infra/visitasfb/` completo 10 veces → las
  de E-VIS-030 y T19r2 en verde 10 de 10 (la única roja de cada corrida,
  `TestE2E_VisitasImagenes_TablaExisteYNoTocoLasVisitasLegacy`, exige más de
  200,000 filas que el artefacto no tiene). Rojo al quitar la barrera: el
  control "justo después del error la fila todavía no se ve" sale `{1, 1}`.
- **Lo que deja:** cuando el COMMIT de verdad no llegó, los archivos quedan
  sin fila, uno por foto y por intento (clave con nonce), **sin tope y sin
  conserje**. Solo los delatan los WARN `visitas.blob_conservado_commit_incierto`
  (y los de T4b que siguen en el barrido post-commit,
  `visitas.huerfano_no_verificado`). Un conserje futuro toma las claves de
  esos WARN y borra las que `MSP_VISITAS_IMAGENES` no nombre tras un retraso
  seguro. También caen aquí, como huérfanos, los rollbacks reales con error
  de commit (p. ej. Firebird caído justo en el COMMIT).
- **Conexión muerta (hallazgo, NO se arregla aquí: plataforma y dinero):**
  después del EOF la conexión vuelve al pool y envenena al siguiente que la
  tome (MEDIDO por la compuerta: la relectura de T4b falla con
  `firebird: begin read tx: EOF`). Por LECTURA:
  `firebirdsql@v0.9.19/transaction.go:120-128` (`Commit` devuelve el error
  crudo de `opResponse`) y `wireprotocol.go:249-258` (`recvPackets` devuelve
  `io.EOF` tal cual; solo `sendPackets`, `:220-229`, lo traduce a
  `driver.ErrBadConn`); `database/sql` solo descarta la conexión con
  `ErrBadConn` o `IsValid()==false`, y
  `internal/platform/firebird/driverwrap.go:293` (`IsValid`) y `:301-311`
  (`ResetSession`) solo miran `broken`, que marca la restauración del
  statement timeout, no un EOF. Afecta a todo módulo que use el pool,
  pagos y ventas incluidos. Al dueño.
- **Sin verificar:** que el retraso de 2 s (o cualquier COMMIT perdido)
  ocurra en la red de producción; con `wire_crypt=true` (producción) el proxy
  no puede leer el opcode, así que la medición es con `false`. Cuántos
  huérfanos deja en producción: se mide contando los WARN.
- **Lo usa:** P1 Tarea 22 (runbook, condición 3); T18 (caos).

### E-VIS-031 · Una visita legada con foto sin enviar se retenía para siempre (agente adversario T19)

- **Nivel:** MEDIDO (simulación Kotlin) · **Estado:** VIGENTE (arreglado en
  msp-app-kt `0b351bf4`, rama `feat/visitas-p1-t19fix`, sin integrar)
- **Defecto (adversario, msp-app-kt `25a43fb0`, `AdversarioEnvioVisitasTest`;
  compuerta antes: SOSTIENE, LEÍDO):** una legada (`GUARDADO_EN_MICROSIP=1`,
  sin marcas) con foto sin `SUBIDA_EN` y con archivo: `VisitDao.confirmar`
  (`:276-284`) la retiene por la foto, el barrido exige
  `CONFIRMADA_EN IS NOT NULL` (`VisitImageDao.kt:69-74`), el worker solo lee
  `GUARDADO_EN_MICROSIP=0` y la poda no se la lleva. Nadie la reencola.
- **Arreglo (decisión del coordinador, opción (a)):**
  `VisitImageDao.pendientesDeEntregadas` (antes `…DeConfirmadas`, solo
  lectura) filtra `GUARDADO_EN_MICROSIP = 1 AND RESGUARDADA_EN IS NULL`:
  entran confirmadas y legadas. Un id no canónico no se decide.
- **Pruebas:** la ESPERADA-ROJA del adversario, invertida, y
  `RoomDeliveredVisitsStoreTest` E-VIS-031; rojo al revertir: 2 rojas
  (autor). `prePushCheck --rerun-tasks`: 6,302 testcase, 0 fallas.
- **Sin verificar:** si hay en la flota legadas con foto pendiente
  (consulta para el depurador remoto: `SELECT COUNT(*) FROM visita_imagenes i
  JOIN Visit v ON v.ID=i.VISITA_ID WHERE i.SUBIDA_EN IS NULL AND
  v.GUARDADO_EN_MICROSIP=1 AND v.CONFIRMADA_EN IS NULL`). Una legada con foto
  **sin archivo** sigue retenida (no se pierde nada). El revisor
  (2026-10-18) pidió cambios aún abiertos: que el barrido y la inversa no
  corran con `!useV2`, y que la poda nunca borre una visita con foto
  pendiente con archivo.

### E-VIS-032 · Con el reloj atrasado y luego corregido, el barrido abandonaba la foto (agente adversario T19)

- **Nivel:** MEDIDO (simulación Kotlin) · **Estado:** VIGENTE (arreglado en
  msp-app-kt `0b351bf4`, sin integrar)
- **Defecto (adversario; compuerta antes: SOSTIENE, LEÍDO):** la ventana del
  barrido compara `CREADA_EN` (`AppClock.System`, `Instant.now()`,
  `RegistroDeVisitaAdapter.kt:254`) contra `AppClock.System.now()`
  (`VisitsReconcileModule.kt:79`, `ReglaDePoda.kt:47`): el mismo reloj de
  pared. Un atraso corregido hace que la foto parezca de más de 7 días y se
  abandone aunque la inversa corra ese día (residuo R1 de E-APP-079).
  Control del verificador: con `FOTOS_SIN_ENVIAR_DIAS=30` la prueba se pone
  roja.
- **Arreglo (decisión del coordinador, (a): nunca abandonar, solo
  telemetría):** el barrido devuelve toda foto que pueda viajar, tenga la
  edad que tenga. Telemetría de enteros: `fotos_sin_enviar`,
  `fotos_sin_enviar_viejas` (más de 7 días o fecha ilegible; alerta si > 0;
  sustituye a `fotos_abandonadas`) y `foto_sin_enviar_mas_vieja_min`.
- **Pruebas:** rojo al revertir, 5 rojas (4 de
  `ReconcileDeliveredVisitsBarridoTest` y la del adversario); nuevas: reloj
  adelantado/atrasado, 1,500 viejas sin tope, id no canónico.
- **Sin verificar:** tableros de Firestore fuera de git que lean
  `fotos_abandonadas`. Una foto que nunca se estampa reabre su visita en cada
  corrida (POST idempotente). Residuo R2 (la poda de `syncSales` sin inversa)
  sigue en pie.

### E-VIS-033 · Un 200 que refleja el cuerpo de la petición confirma sin GET una visita sin fotos (agente adversario T19, "033a")

- **Nivel:** MEDIDO (simulación) en el mecanismo · plausibilidad SUPUESTO ·
  **Estado:** VIGENTE, documentado **sin cambio** (decisión del coordinador)
- **Qué pasa:** sin fotos basta el eco del id (`DecisionDeEnvio.salidaTras2xx`)
  y el id viaja en la propia petición: un intermediario que conteste 200 con
  el cuerpo recibido hace confirmar una visita que el servidor nunca vio (I3
  en la marca). La reconciliación inversa la devuelve a pendiente y el
  reenvío la entrega: el daño es transitorio.
- **Pruebas:** semilla ESPERADA-ROJA
  `internal/visitas/sim/testdata/semillas-adversario-rojas/proxy-refleja-la-peticion-sin-fotos.json`
  (la corre `TestSim_Adversario_EsperadasRojas`) y
  `TestSim_Adversario_ProxyReflejaLaInversaLaDevuelve` (verde: la inversa la
  recupera).
- **Plausibilidad (compuerta antes):** la URL v2 es HTTPS
  (`build.gradle.kts:168`); `loclx.io` admite texto plano por el kill-switch.
  Nadie ha visto un intermediario así en la flota.
- **Arreglo posible, no hecho:** exigir en el 2xx un campo que solo emita el
  servidor (`created_at` o una cabecera).
- **Ojo:** el número lo comparte hoy en msp-app-kt la prueba del kill-switch
  (`AdversarioEnvioVisitasTest` "E-VIS-033 volver de v2_actual a v3…"); ese
  escenario es **E-VIS-042** y la prueba debe renombrarse allá.

### E-VIS-042 · El kill-switch de `v2_actual` a `v3` recupera lo que `v2_actual` soltó sin prueba (agente adversario T19, "033b")

- **Nivel:** MEDIDO (simulación Kotlin) · **Estado:** VIGENTE — el código
  **resiste** (verde)
- **Qué se prueba:** ida y vuelta del kill-switch `config/visitas_envio`:
  con `v2_actual` el teléfono suelta visitas sin prueba del servidor; al
  volver a `v3`, la reconciliación las recupera y I1/I3 se sostienen.
- **Prueba:** msp-app-kt `feat/visitas-p1-t19` (`25a43fb0`) y
  `feat/visitas-p1-t19fix`, `AdversarioEnvioVisitasTest`, hoy nombrada
  "E-VIS-033 volver de v2_actual a v3 recupera lo que v2_actual solto sin
  prueba". El número se reservó para este escenario al separar 033a y 033b
  (el bloque 030-033 del adversario era de cuatro). **Pendiente:** renombrarla
  a E-VIS-042 en msp-app-kt.
- **Sin verificar:** que las reglas de Firestore de producción dejen leer
  `config/visitas_envio` (runbook, condición 6): sin eso el kill-switch no
  existe en la flota.

### E-VIS-051 · Un id de imagen que ya es foto de OTRA visita respondía éxito sin la foto (agente adversario T19, segunda ronda)

- **Nivel:** MEDIDO (Firebird 5.0.3 desechable) · **Estado:** VIGENTE
  (arreglado en `feat/visitas-p1-e030`)
- **Defecto (adversario, `feat/visitas-p1-t19r2` @ `b0b2cfe`,
  `TestIntegracion_T19R2_DefectoEVIS051_ImagenIDDeOtraVisitaResponde2xxSinAdjuntarla`,
  invertida):** `MSP_VISITAS_IMAGENES` tiene la PK en `ID` sola (migración
  000063). Si una petición de V2 trae un `id_<n>` que ya es foto de V1,
  `InsertImagen` choca con la PK y devuelve `domain.ErrImagenYaExiste`;
  `attachAllImagenes` lo absorbía como "otro intento ganó", el barrido no
  encontraba la fila en V2 (`FindImagenDeVisita` filtra por `VISITA_ID`) y la
  conservaba con un WARN. La petición respondía éxito y V2 quedaba **sin la
  foto**; el teléfono la suelta con cualquier 2xx (spec §4.2-2).
- **Medido:** 2026-10-18, contenedor `msp-vis-p1-e030-desechable` (FB 5.0.3,
  puerto 3063, `E030-DESECHABLE.FDB` del artefacto + migraciones 47, 50,
  52-65), dentro de `WithTestTransaction`: `E-VIS-051 V2: err=<nil> fotos=0`.
  Control positivo de la misma prueba: la foto sí quedó en V1. Por la cadena
  HTTP real (`cmd/api`, captura + authn + router): `HTTP 201`, sin
  `X-Intent-Captured`.
- **SUPUESTO:** que un cliente reutilice el UUID de una imagen en otra visita
  (el teléfono lo genera por foto en `VisitImageEntity.ID`).
- **Arreglo (decisión del coordinador):** ante `ErrImagenYaExiste`,
  `exigirImagenDeEstaVisita` (`internal/visitas/app/registrar_visita_con_imagenes.go`)
  relee la fila en ESA visita dentro de la transacción (READ COMMITTED). Si
  está, se absorbe como antes: el reintento idempotente de la misma visita
  sigue siendo 2xx. Si no está, la petición falla con
  `domain.ErrImagenIDDeOtraVisita` (**422**, código
  `visita_imagen_id_de_otra_visita`, "el id de la foto ya pertenece a otra
  visita"). La captura de visitas guarda todo ≥ 400
  (`cmd/api/failedintent_wiring.go`, `CaptureStatuses` vacío), así que la
  petición queda entera en la bandeja con `X-Intent-Captured`.
  - **Corrección (re-revisión, 2026-10-18):** la primera versión respondía
    **409**, y este texto decía que "el teléfono la custodia". Era falso: el
    teléfono v3 **reintenta todo 409 para siempre** sin mirar la custodia.
    LEÍDO en msp-app-kt `feat/visitas-envio-blindado` @ `37db01f4`:
    `core/upload/.../UploadDecision.kt:36` (`ALWAYS_RETRY` incluye 409), que
    se evalúa en `:72` antes de `captureConfirmed` en `:75`;
    `DecisionDeEnvio.kt:59-73` (`salidaTrasError`) lo vuelve `REINTENTA`. Por
    eso el status pasó a 422, como `visita_compromiso_distinto`.
  - **Con 422 + `X-Intent-Captured` el teléfono v3 la resguarda y no la
    reintenta (LEÍDO, misma rama y commit):** `PendingVisitsWorker.kt:192`
    lee la cabecera; `trasError` (`:262-272`) consulta el GET, que da 404
    porque V2 se revirtió, así que la existencia no es COMPLETA; 422 no está
    en `ALWAYS_RETRY` (`UploadDecision.kt:36`) y con custodia sale `RELEASE`
    (`:75`), que `DecisionDeEnvio.kt:70` convierte en `RESGUARDADA`;
    `PendingVisitsWorker.kt:291-296` marca `RESGUARDADA_EN` y devuelve
    `success`, y `:177-180` no vuelve a mandar una resguardada. Las fotos
    locales no se tocan (`:87-89`). Que corra así en un teléfono es
    INFERIDO. **Blobs:** es un error de `fn`, la transacción se revirtió
  con certeza y `cleanupBlobs` borra solo las claves de este intento; un
  error de COMMIT sigue cayendo en la regla de E-VIS-030 (no se borra nada).
  La foto de V1 y su archivo no se tocan.
- **Pruebas:**
  `TestIntegracion_EVIS051_ImagenIDDeOtraVisitaNoRespondeExito` (la del
  adversario, invertida), app
  `TestRegistrarVisitaConImagenes_EVIS051_ImagenIDDeOtraVisitaNoRespondeExito`
  y su control `…EVIS051_MismoIDEnLaMismaVisitaSigueSiendoExito`,
  `…EVIS051_RelecturaFallidaTrasElChoqueNoRespondeExito` (la relectura falla:
  la petición falla con ese error, no 2xx; mata al mutante "el error de la
  relectura se absorbe", comprobado), y
  `cmd/api` `TestEVIS051_ImagenIDDeOtraVisitaResponde422ConLaVisitaEnLaBandeja`
  (422, código, una fila entera con status 422, `X-Intent-Captured` = id de
  la fila; volver a `NewConflict` la pone roja con `HTTP 409`). El
  falso de app pasó a modelar la PK global de la tabla.
- **Rojo al revertir (2026-10-18):** con el servicio de antes del arreglo se
  ponen rojas las tres (app: `got nil`; integración: `err=<nil> fotos=0`;
  cadena: `HTTP 201`); el control de la misma visita sigue verde. Restaurado,
  `git diff` limpio.
- **Sin verificar:** el worker legado de v2 trata cualquier 4xx como hecho
  (E-VIS-001, `VUC:95`): con ese worker el 409 también suelta la visita; la
  custodia depende de v3 y de `X-Intent-Captured`. La recuperación desde la
  bandeja exige que la oficina cambie el id de la foto antes de reinyectar.
- **Escritorio (LEÍDO, sin verificar en la pantalla):** en
  sistema-cobro-web `main` @ `fb8dad4`,
  `src/modules/failedIntents/domain/entities/Causa.ts:57` pone 422 en
  `STATUS_DE_CUERPO`, y `visita_imagen_id_de_otra_visita` no está en ninguna
  lista de códigos (`:34-51`): la fila se clasifica como `cuerpo_ilegible`.
  Reinyectarla tal cual vuelve a dar el mismo 422 mientras la oficina no
  cambie el id de la foto, y nada en la pantalla se lo dice. SIN VERIFICAR:
  cómo se ve esa fila en el escritorio y si la oficina puede cambiar el id.

### E-VIS-052 · En un interbloqueo por orden cruzado, Firebird reporta violación de PK contra una fila SIN confirmar (adversario T19, tercera ronda)

- **Nivel:** MEDIDO (Firebird 5.0.3 desechable) · **Fecha:** 2026-10-18 ·
  **Estado:** VIGENTE
- **Afirmación:** con V1 `{P, Q}` y V2 `{Q, P}` en dos transacciones READ
  COMMITTED vivas, cada INSERT espera al de la otra; Firebird resuelve el
  interbloqueo a los ~10 s (`DeadlockTimeout`) haciendo fallar el INSERT de la
  víctima con **violación de PK** (`firebird_unique_violation` tras
  `firebird.MapError`), no con "deadlock", contra una fila que la otra
  transacción **no ha confirmado**. Control positivo de la misma prueba: la
  transacción sobreviviente sigue y su INSERT vuelve sin error.
- **REFUTA** el comentario original de `exigirImagenDeEstaVisita`
  (`internal/visitas/app/registrar_visita_con_imagenes.go`): "READ
  COMMITTED: the colliding row is committed, or the INSERT would have waited
  for it". El comentario se corrigió para decir lo medido y citar E-VIS-052.
- **Inocuo por la custodia:** la víctima relee, no encuentra la fila en su
  visita y responde `ErrImagenIDDeOtraVisita` (422, la petición queda en la
  bandeja); la ganadora confirma sus dos fotos y la perdedora se revierte
  entera, sin blobs propios en disco. Nadie responde 2xx sin su foto; sin el
  arreglo de E-VIS-051 las dos responden 2xx (MEDIDO al revertir, commit
  `f53a7df`).
- **Pruebas** (`internal/visitas/infra/visitasfb/adversario_r3_integration_test.go`,
  rama `feat/visitas-p1-t19r3` @ `f53a7df`):
  `TestIntegracion_T19R3_EVIS051_OrdenCruzadoLaVictimaRecibe422SinFilaConfirmada`
  y `TestIntegracion_T19R3_EVIS051_InterbloqueoSeReportaComoViolacionDePK`
  (SQL crudo, dos transacciones).

### E-VIS-053 · Una foto ajena tumba toda la visita e impide reparar la foto legítima (adversario T19, tercera ronda)

- **Nivel:** MEDIDO (prueba de app con el falso que modela la PK global) ·
  **Fecha:** 2026-10-18 · **Estado:** ABIERTO
- **Afirmación:** si el reintento de V2 trae su foto legítima Q y una P que ya
  es de V1, la petición entera falla con `ErrImagenIDDeOtraVisita`: Q no
  llega. Si además el archivo de Q se había perdido (E-VIS-004), la
  reparación de Q se revierte con P y la fila de Q sigue nombrando una clave
  **sin archivo** mientras P no cambie de id. Control positivo de la misma
  prueba: la misma reparación sin P sí repara.
- **Prueba invertida (verde mientras exista el defecto):**
  `TestRegistrarVisitaConImagenes_T19R3_DefectoEVIS051_FotoAjenaImpideRepararLaLegitima`
  (`internal/visitas/app/adversario_r3_test.go`).
- **Cierre:** el arreglo en el servidor (opción B) quedó para después de P1,
  por decisión del coordinador principal. En P1 se cierra al quitar al
  productor (E-VIS-055).

- **Adenda 2026-10-19 (de a3a0763):** con el arreglo de E-VIS-055 (la foto ya
  no cambia de visita) este defecto es **inalcanzable desde un teléfono v3**.
  Sigue **ABIERTO** para v2 y para la reinyección desde el escritorio; la
  opción B (arreglo en el servidor) queda después de P1.

### E-VIS-054 · Reinyección con id nuevo más reenvío del teléfono duplica la foto (adversario T19, tercera ronda)

- **Nivel:** INFERIDO (depende del escritorio) · **Fecha:** 2026-10-18 ·
  **Estado:** ABIERTO
- **Afirmación:** si la oficina reinyecta la petición de E-VIS-051 con un id
  de foto nuevo y el teléfono vuelve a mandar V2 con el id original (recibe
  otra vez 422 y deja otra fila en la bandeja), una segunda reinyección con
  otro id deja **dos filas de la misma foto** en V2. Nada se pierde; la foto
  se duplica. La secuencia en el servicio está medida por la prueba; que el
  escritorio permita reinyectar cambiando el id, no (lo volvería MEDIDO
  hacerlo en la pantalla del escritorio contra dev).
- **Prueba invertida (verde mientras exista el defecto):**
  `TestRegistrarVisitaConImagenes_T19R3_DefectoEVIS051_ReinyeccionConIDNuevoMasReintentoDuplica`
  (`internal/visitas/app/adversario_r3_test.go`).
- **Cierre:** el mismo que E-VIS-053, por E-VIS-055.

- **Adenda 2026-10-19 (de a3a0763):** igual que E-VIS-053: inalcanzable desde
  un teléfono v3 con el arreglo de E-VIS-055; sigue **ABIERTO** para v2 y la
  reinyección desde el escritorio; opción B del servidor después de P1.

### E-VIS-055 · El teléfono puede mover el id de una foto a otra visita: productor real de E-VIS-051

- **Nivel:** LEÍDO · **Fecha:** 2026-10-18 · **Estado:** EN CURSO
- **Leído** en msp-app-kt `feat/visitas-envio-blindado` @ `37db01f4`:
  `VisitImageDao.kt:43` usa `insertAll` con `REPLACE`. Si en el reintento
  posterior a un fallo parcial cambia el ancla (`RegistrarVisita.kt` ~250;
  `IdsDeLaVisita.paraCuentas` toma la cuenta mínima), la fila de la foto se
  reemplaza con el mismo id bajo otra visita: el id de la foto pasa a otra
  visita. Es el productor real de E-VIS-051 (y por él, de E-VIS-053 y
  E-VIS-054).
- **INFERIDO:** que la pantalla permita cambiar las cuentas entre el fallo
  parcial y el reintento. Lo mide una compuerta ANTES en curso.
- **Arreglo en P1:** una foto nunca cambia de visita.
- **Prueba:** pendiente con el arreglo en msp-app-kt.

- **Adenda 2026-10-19 (de a3a0763) · Estado: CERRADA · Nivel: MEDIDO**
  (Robolectric, 2026-10-19). Arreglo en msp-app-kt
  `feat/visitas-p1-e055` @ `458bdd50`: congela el desenlace, la etiqueta y las
  cuentas en `SavedStateHandle` antes de escribir, y las descongela sólo si el
  guardado sabe que no escribió nada. Pruebas
  `RegistrarVisitaSeleccionCongeladaTest` (9) + `VisitaSeVeYSeTocaTest`; rojo
  al revertir 8/8. **Sin verificar:** teléfono real, Room real.
  E-VIS-053 y E-VIS-054 quedan inalcanzables desde un teléfono v3 con este
  arreglo; siguen ABIERTAS para v2 y la reinyección desde el escritorio.

### E-VIS-071 · Tras el commit de Room, el adaptador podía contestar FALLO_EL_GUARDADO y la foto mudaba de visita

- **Nivel:** MEDIDO (Robolectric; adversario r4 sobre `6ba0e77a`) ·
  **Fecha:** 2026-10-19 (de aca5c79) · **Estado:** CERRADA
- **Afirmación:** después de confirmar la transacción de Room, si encolar
  fallaba y además la telemetría lanzaba, el adaptador contestaba
  `FALLO_EL_GUARDADO`; el ViewModel descongelaba la selección y la foto
  cambiaba de visita (el productor de E-VIS-051 reabierto).
- **Arreglo** (msp-app-kt): el adaptador contesta siempre `REGISTRADA` tras el
  commit (`22b4684c`); el ViewModel descongela sólo con una lista de
  permitidos, `CLIENTE_NO_ESTA_EN_EL_TELEFONO` y `SIN_COBRADOR` (`2af527f5`).
  Rojo al revertir 1/1 y 2/2.

### E-VIS-072 · Con la selección congelada, quitar una foto ya escrita borraba el archivo y dejaba la fila pendiente para siempre

- **Nivel:** MEDIDO (`4f150ab4`) · **Fecha:** 2026-10-19 (de aca5c79) ·
  **Estado:** CERRADA en ViewModel y pantalla
- **Afirmación:** con la selección congelada, quitar una foto que un guardado
  ya había escrito borraba el archivo y dejaba la fila pendiente eterna. Ahora
  las fotos que un guardado se pudo llevar quedan fijas, también tras la
  muerte del proceso. Rojo al revertir 3/3.
- **ABIERTO:** a nivel adaptador/Room sigue siendo posible; es inalcanzable
  desde el ViewModel.

### E-VIS-073 · El texto "Ya se guardó en estas cuentas" era falso tras un guardado parcial o una muerte sin escribir

- **Nivel:** MEDIDO (`af7b1fe2`) · **Fecha:** 2026-10-19 (de aca5c79) ·
  **Estado:** CERRADA
- **Afirmación:** tras un parcial o una muerte del proceso sin escribir, la
  pantalla decía "Ya se guardó en estas cuentas". Ahora dice "Estas cuentas ya
  no se pueden cambiar". Goldens regenerados. Rojo al revertir 1/1.
- **Decididos en la misma ronda:** H-r4-5 (el dueño: dejar tal cual) con el
  contador de telemetría `visitas.guardado.cuenta_ausente_al_reintentar`, sólo
  conteo (`1e566de1`); H-r4-2, la etiqueta pasa a `sostiene` (`7cee3942`).

### E-VIS-074 · Si la telemetría lanzaba al guardar una visita, la excepción escapaba de viewModelScope (adversario r5, H-r5-1)

- **Nivel:** MEDIDO (Robolectric) · **Fecha:** 2026-10-19 (adversario r5,
  `29a2cdb6`) · **Estado:** CERRADA para visitas; **ABIERTO** en el abono
- **Problema:** si `DurableTelemetry.error` lanzaba en el camino de guardar una
  visita, la excepción escapaba de `viewModelScope`: la pantalla se quedaba en
  "guardando", la app podía tronar y el reintento podía duplicar la visita. En
  `RegistroDeVisitaAdapter`, la llamada va dentro de la transacción: revertía
  la escritura y la visita se perdía.
- **Arreglo** (msp-app-kt `feat/visitas-p1-e055` @ `57c0d33d`): las 16
  llamadas de telemetría del camino de visita pasan por un `try` total, el
  mismo de `reportarTrasElCommit`.
- **Medido:** TDD rojo 15/22 (`:feature:visitas`) y 3/10 (`:app`); verde; rojo
  al revertir, igual. Regresión `:feature:visitas` 402/0 y `:app` 2108/0.
  Revisor independiente: APTO; 3 mutantes propios rojos; el `try` envuelve sólo
  `telemetry.error`.
- **Sin verificar:** que la cancelación siga propagándose cuando la telemetría
  lanza (INFERIDO); `screenView`/`tap` y el dictado (`core/speech`) siguen sin
  guarda, fuera del guardado, tarea aparte.
- **ABIERTO, carril de dinero:** el abono tiene unas 18 llamadas de telemetría
  sin guarda (`RegistroDeAbonoAdapter` 181, 247, 301, 330, 351;
  `ComprobantesDeAbonoAdapter` 294, 310; `RegistrarAbono:53`;
  `RegistrarAbonoViewModel`, 10 llamadas). **INFERIDO:** el pago puede quedar
  escrito y aun así la app contesta `FALLO_EL_GUARDADO`. Lo volvería MEDIDO una
  prueba que haga lanzar la telemetría en cada punto y cuente el pago escrito.
  Pendiente de decisión del dueño.


### E-VIS-056 · La bajada entrega solo `UPDATED_AT ≤ ahora − N` y la escritura se autocomprueba: el commit tardío llega (P2 Tarea 9)

- **Nivel:** MEDIDO (base desechable, FB 5.0.3) · **Fecha:** 2026-10-18 (hora
  de México; 2026-10-19 UTC) · **Estado:** VIGENTE
- **Diseño** (decidido por el coordinador tras tres compuertas ANTES; reemplaza
  la marca por `MON$` del plan, que queda REFUTADA en E-VIS-059):
  - **Bajada:** solo filas con `UPDATED_AT ≤ ahora − N`; el cursor par
    `(UPDATED_AT, ID)` nunca pasa de `ahora − N`. `N = 30 s`,
    `VISITAS_BAJADA_RETRASO`. "ahora" es el reloj de Go del repo, la misma
    fuente que la estampa; nada de `MON$`. `MarcaSeguraEn`, `CursorTrasPagina`
    (`internal/visitas/infra/visitasfb/marca_segura.go`).
  - **Escritura** (`Repo.RunInTx`, `escritura_segura.go`): la estampa `t1` se
    lee de Go dentro de la transacción, justo antes de escribir
    (`enTxConEstampa`); al FINAL de la transacción exterior —después de
    adjuntar las fotos— si `ahora − t1 ≥ N/2` (reloj de pared) se revierte y
    se reintenta con estampa nueva; tope de 3 intentos y luego
    `visita_escritura_reintentos_agotados` (503); cada sentencia con statement
    timeout `N/4` (E-VIS-057). **Después** del COMMIT, si `ahora − t1 ≥ N/2`,
    se reestampa `UPDATED_AT` en una transacción nueva (`UPDATE … WHERE ID = ?
    AND UPDATED_AT < ?`, parámetro desde Go, CLAUDE.md §1).
  - El repo es el `TxRunner` del servicio (`cmd/api/visitas_wiring.go`), así
    que el camino con fotos pasa por las mismas reglas. Un intento revertido
    corre el closure desde cero sobre copias del agregado (`Visita.Copia`),
    sin duplicar fotos.
  - **Fotos (E-VIS-030):** agotar los intentos es un rollback propio y cierto:
    se borran solo las claves de esta petición. Con un error de COMMIT no se
    borra nada (sin cambio).
- **Lo que NO cubre, dicho en voz alta:** el COMMIT ambiguo (error de COMMIT
  que aterriza; no corre la reestampa) y un salto del reloj de pared hacia
  atrás mayor que N. Los cubre el inventario de T10/T18 (digest/ids/by-ids y
  la conciliación directa diaria del teléfono), no la marca. Tampoco una
  reestampa cuyo propio COMMIT tarde más de N (no se reestampa la reestampa):
  mismo inventario.
- **Medido por la 3ª compuerta ANTES (verificador independiente, arnés
  `t9g3`, FB 4.0.2 y 5.0.3 desechables, 2026-10-19 UTC; registro no
  versionado):** con autocomprobación y reestampa (corrida
  `D_reparacion_postcommit`, 1,200 casos por versión) **0 pérdidas** fuera del
  commit ambiguo (`ambiguo2`: 200/200 perdidas, el hueco declarado). Sin
  reestampa (`A_principal_N2`) se pierden `lento06_borde` y `lento2` (commit
  lento después de la autocomprobación). Control positivo: sin
  autocomprobación (`B`) 605 pérdidas y con margen 0 (`C`) 499. Saltos de
  reloj de −2N pierden filas (`F`/`G`), el otro hueco declarado.
- **Medido por el autor (esta rama, contenedor desechable
  `msp-vis-p2-t09-desechable`, Firebird 5.0.3, puerto 3069, base
  `T09-DESECHABLE.FDB` restaurada de `msp-test-db.fbk.gz` + migraciones 47,
  50, 52-65, 67, 68; borrado al terminar):** con `N = 4 s`.
  **Corrección (compuerta después de T9):** la primera versión decía "3 PASS"
  por haber corrido solo `-run TestIntegracion_EVIS056`. Con el paquete
  completo, `CommitLento…` y `BloqueoSeCorta…` fallaban 2 de 8 veces (las
  midió el revisor): compartían el pool de `fbtestutil` con las demás pruebas
  en paralelo y dependían de tiempos fijos. Desde `b317958` cada escenario abre
  su propio pool y se ordena con barreras: el COMMIT retenido se suelta
  cuando el lector ya pasó la estampa y el bloqueo, cuando el guardia
  registró el corte. Medido 2026-10-18 en una desechable nueva con las mismas
  condiciones: `go test -race -count=1 ./internal/visitas/infra/visitasfb/`
  completo 10 veces → las 3 de E-VIS-056 en verde **10 de 10** (108 PASS por
  corrida). En esas 10 corridas también salió roja siempre
  `TestE2E_VisitasImagenes_TablaExisteYNoTocoLasVisitasLegacy`, que exige más
  de 200,000 filas en `MSP_VISITAS` cuando el artefacto anonimizado no tiene
  ninguna. **Corrección (re-revisión de la compuerta después de T9):** la
  primera redacción decía que esa era "la única roja", y es falso. El revisor
  midió `TestIntegracion_EVIS030_CommitTardioDosSegundosConservaElArchivo`
  roja 2 de 10 con el paquete completo, y ya fallaba así en `b212c91`, antes
  de T9. Es una prueba de P1 que dependía de tiempos y del pool compartido:
  se arregla en `feat/visitas-p1-e030` con pool propio y barreras, y se
  vuelve a integrar aquí. Ninguna de las dos es de este cambio. Rojo al revertir con barreras: sin autocomprobación
  → `TransaccionInactiva…`, sin reestampa → `CommitLento…`, sin statement
  timeout → `BloqueoSeCorta…` (termina a los 15 s, la cota de la barrera).
  Las pruebas:
  - `TransaccionInactivaYCommitTardioSeEntrega` (dos conexiones, reestampa
    APAGADA para aislar la regla 2): T1 estampa, inserta y queda inactiva; T2
    inserta y confirma; el lector entrega T2 con el cursor ya pasado de `t1`;
    al soltar T1 la autocomprobación revierte (`motivo=estampa_vieja`),
    reintenta (`intentos = 2`) con estampa posterior a `t2` y el lector la
    entrega.
  - `CommitLentoTrasLaAutocomprobacionSeReestampa`: un intermediario TCP
    retiene el `op_commit` de T1 1.5 N; T2 confirma y el lector pasa `t1`; el
    COMMIT llega bien y tarde, se reestampa (`visitas.escritura.reestampada`)
    y el lector la entrega.
  - `BloqueoSeCortaEnNCuartosYSeReintenta`: E-VIS-057.
  - Control positivo antes de cada corrida: la prueba lee
    `RDB$RELATION_FIELDS` y exige `MSP_VISITAS.UPDATED_AT` en la base; se
    salta sin `VISITAS_FB_DESECHABLE=1`, con el puerto 3050 o con
    `MUEBLERA.FDB` (`motivoParaNoConfirmarFilas`). Residuo tras las corridas:
    `COUNT(*)` de `MSP_VISITAS` con `ZONA_CLIENTE_ID >= 900000` → 0.
- **Rojo al revertir (2026-10-18, cada mutación restaurada; `git status` sin
  restos):**
  | Revertido | Rojas |
  |---|---|
  | cota: `Upper = ahora` | `MarcaSeguraEsAhoraMenosN`, `LeerMarcaSeguraUsaElRelojDeLaEstampa`, la propiedad `NingunaConfirmadaSePierde`; integración `TransaccionInactiva…` |
  | cursor sin cota en `CursorTrasPagina` | `CursorTrasPagina`, la propiedad `CursorNuncaPasaLaMarca` |
  | autocomprobación antes | `AutocomprobacionAntesDelCommit…`, `…UsaLaEstampaMasVieja`, `TopeDeTresIntentos…`; integración `TransaccionInactiva…` |
  | autocomprobación después (sin reestampa) | `AutocomprobacionDespuesDelCommitReestampa`, `ReestampaFallida…`; integración `CommitLento…` |
  | `enTxConEstampa` no anota la estampa | integración `TransaccionInactiva…` y `CommitLento…` |
  | umbral `N` en vez de `N/2` | `RetrasoConfigurable`, `AutocomprobacionAntes…`, `…Despues…`, `…EstampaMasVieja` |
  | tope 4 | `TopeDeTresIntentosResponde503` |
  | 503 → 500 | `TopeDeTresIntentosResponde503`; `cmd/api` `TestEVIS056_ReintentosAgotadosResponde503CapturadoConSuCodigo` |
  | sin statement timeout | `BloqueoAcotadoANCuartosYReintentado`; integración `BloqueoSeCorta…` |
  | sin `Copia` (visita nueva / existente) | `app` `ReintentoDeLaTransaccionNoDuplicaFotos…` / `ReintentoSobreVisitaExistente…` |
  | agotados tratado como commit incierto | `app` `ReintentosAgotadosBorraSoloLasClavesDeEstaPeticion` |
  | `TxManager` en vez del repo / sin `WithRetrasoBajada` en el cableado | `cmd/api` `ElRepoEsElDuenoDeLaTransaccion` / `RetrasoDeLaConfiguracion` |
- **Propiedades (rapid):** `PropiedadCursorNuncaPasaLaMarca` y
  `PropiedadNingunaConfirmadaSePierde` (modelo: escritores con las reglas 2 y
  3, COMMIT que aterriza y regresa tarde, lector paginado con las funciones
  de producción). Control positivo del modelo:
  `ControlPositivoSinReglasSePierde` (sin reglas, y sin la regla 3, el
  commit tardío se pierde).
- **El 503 y el teléfono:** decisión (a) del coordinador (2026-10-18): al
  agotar los intentos se responde 503 **capturado**, como hoy, sin tocar el
  cableado de la captura. La fila de la bandeja lleva el código
  `visita_escritura_reintentos_agotados` (mensaje "no se pudo guardar la
  visita a tiempo, intente de nuevo"). El teléfono v3 la resguarda (E-VIS-058).
  **Con la 2.20.0 de producción la protección depende de que la oficina la
  reinyecte desde la bandeja:** ese APK reintenta un 5xx hasta 10 veces y
  luego la da por hecha y la borra (E-VIS-058). Vigilancia en el runbook del
  canario P1.
- **`server_now`:** en `internal/visitas` no hay `CURRENT_TIMESTAMP` ni
  `ScanUTCTime(CURRENT_TIMESTAMP)` fuera de pruebas (`grep -rn
  'CURRENT_TIMESTAMP' internal/visitas --include='*.go' | grep -v _test` → 0
  líneas; control positivo: el mismo grep sin el filtro de pruebas encuentra
  `migracion_000067_test.go`). Nada que corregir en esta tarea.
- **Suposición explícita (SUPUESTO):** todos los escritores de `MSP_VISITAS`
  siguen estas reglas: estampan `UPDATED_AT` dentro de su transacción con el
  reloj de Go, se autocomprueban y reestampan. Un escritor que no lo haga
  —el backend Node, un script, una corrección a mano— puede confirmar una fila
  por debajo del cursor y la bajada no la vería; solo el inventario de T10/T18.
  Que nadie más que este API escriba es **E-VIS-011**, en FALTA EVIDENCIA:
  pendiente de medir en producción (Q6 y el muestreo como SYSDBA).
- **Reloj de pared contra monotónico (compuerta después de T9):**
  `TestEVIS056_UmbralUsaRelojDeParedNoMonotonico`, la prueba del revisor,
  fabrica con `unsafe` un instante cuyo reloj de pared va 20 s adelante y el
  monotónico 0; la estampa cuenta como vieja. Roja al cambiar
  `transcurridoPared` por `a.Sub(b)`. No hay forma limpia de inyectarlo: un
  reloj falso no lleva lectura monotónica.
- **Cancelación con la estampa vieja (compuerta después de T9, `2d5ec49`):**
  con el contexto cancelado, `RunInTx` devolvía la señal interna
  `errEstampaVieja` y `service.go` la envolvía como commit incierto (500 y
  blobs conservados) aunque el rollback era propio y cierto. Ahora sale como
  `visita_escritura_reintentos_agotados` (503) con la causa de la
  cancelación, y el servicio borra las claves de la petición como en
  cualquier rollback cierto.
  `TestEVIS056_CancelacionConEstampaViejaEsRollbackCiertoNoIncierto`, roja
  antes del arreglo.
- **Sin verificar:** si el reloj de pared y el monotónico difieren en
  producción (la prueba de arriba fija la regla, no lo que pasa allá), el
  desfase de reloj Go↔Firebird de producción (E-VIS-012; aquí "ahora" es de Go
  en los dos lados, así que no entra), y el costo en producción del
  `SET STATEMENT TIMEOUT` extra por conexión.
- **Lo usa:** P2 Tareas 10 (canal de bajada), 11 (agenda), 18 (inventario).

### E-VIS-057 · El statement timeout de Firebird corta una espera por bloqueo; el driver no tiene lock timeout

- **Nivel:** MEDIDO (base desechable, FB 5.0.3) · **Fecha:** 2026-10-18 ·
  **Estado:** VIGENTE
- **Leído:** `nakagami/firebirdsql@v0.9.19` arma la TPB solo con
  `isc_tpb_wait` o `isc_tpb_nowait` (`transaction.go:36-90`); la constante
  `isc_tpb_lock_timeout` existe (`consts.go:178`) pero ningún camino la usa.
  Por eso el "lock_timeout de N/4" se aplica como statement timeout del
  servidor (`firebird.WithStatementTimeout`, segundos enteros redondeados
  hacia arriba: `N/4 = 7.5 s → 8 s` con `N = 30 s`).
- **Medido:** `TestIntegracion_EVIS056_BloqueoSeCortaEnNCuartosYSeReintenta`
  con `N = 4 s` (límite 1 s): otra conexión tiene insertada sin confirmar la
  misma visita y la revierte a los 1.5 s; el `Insert` esperó la llave, el
  servidor lo cortó al segundo (`visitas.escritura.reintento intento=1
  motivo=bloqueo_tiempo_agotado`), se reintentó y entró; terminó en 1.507 s.
- **Control positivo:** sin el statement timeout la misma prueba no registra
  ningún `bloqueo_tiempo_agotado` (espera el bloqueo entero): roja.
- **Lo usa:** E-VIS-056.

### E-VIS-058 · Qué hace el teléfono con el 503 de reintentos agotados: la 2.20.0 la suelta, la v3 la resguarda

- **Nivel:** LEÍDO · **Fecha:** 2026-10-18 · **Estado:** VIGENTE
- **APK de producción 2.20.0** (msp-app-kt `44fe4593`, "chore(release):
  2.20.0 (67)"; flavor `prod` con `VISITAS_USE_V2 = true`,
  `app/build.gradle.kts`): `VisitUploadClassifier.kt:92` clasifica todo
  500..599 como `RETRY_THEN_DONE` y no mira `X-Intent-Captured`;
  `PendingVisitsWorker.kt:133-146` reintenta y, con `runAttemptCount + 1 >=
  10` (`:297`), llama `markDone` (`GUARDADO_EN_MICROSIP = 1`, `:289-291`) y
  devuelve éxito. Después `SalesViewModel.kt:163` →
  `VisitsLocalDataSource.kt:194-200` → `VisitDao.kt:294-305` borra las
  visitas con `GUARDADO_EN_MICROSIP = 1`; una sin promesa ni cita
  (`MAX('', '') = ''`) cae en la siguiente sincronización de ventas, salvo
  comprobante pendiente de menos de 7 días. **Con un 503 sostenido la 2.20.0
  la da por hecha y la borra.** Por eso, con ese APK, la protección es la
  fila de la bandeja y que la oficina la reinyecte (E-VIS-056).
- **Teléfono v3** (`feat/visitas-envio-blindado` @ `37db01f4`):
  `UploadDecision.kt:36` deja el 503 fuera de `ALWAYS_RETRY`;
  `UploadDecision.kt:75` suelta (`RELEASE`) un 4xx/5xx con custodia;
  `DecisionDeEnvio.kt:59-73` lo traduce a `RESGUARDADA` (sin custodia,
  `REINTENTA`); `PendingVisitsWorker.kt:192-193` lee la cabecera y
  `:291-302` marca `RESGUARDADA_EN` (`VisitDao.resguardar`) y termina.
  `PendingVisitsWorker.kt:155-158`: sin tope en v3. La poda de una resguardada
  espera su ventana (`VisitDao.kt:443-448`). **La v3 la deja en custodia y no
  la reintenta para siempre.**
- **La captura del 503 cumple el cuerpo completo** (rama `feat/visitas-p2-t08`
  @ `729b36b`): la instancia de visitas no filtra estados
  (`cmd/api/failedintent_wiring.go:246-256`; `failedintent.go:405-407`,
  `:586-605`); la cabecera sale solo de `confirmationFor`
  (`failedintent.go:740-752`), que la niega si `Store.Save` falló o si
  `BodyTruncated` (JSON pasado del tope, blob fallido o multipart sin EOF,
  `:801-809`, `:1110-1127`); una respuesta que crece más allá del búfer se
  suelta sin cabecera (`:1350-1366`). No hay camino del 503 que confirme con
  cuerpo incompleto (E-VIS-020, E-VIS-024).
- **Qué lo volvería MEDIDO:** el 503 de la cadena real con su fila completa
  está MEDIDO sin base (`cmd/api`
  `TestEVIS056_ReintentosAgotadosResponde503CapturadoConSuCodigo`, con y sin
  fotos: `BodyTruncated = false`, `X-Intent-Captured` = id de la fila). Lo que
  sigue LEÍDO es el lado de los teléfonos: un 503 servido a la 2.20.0 y a la
  v3 en un emulador.
- **Lo usa:** E-VIS-056, runbook del canario P1.

### E-VIS-059 · La marca segura por `MIN(MON$TIMESTAMP)` con `MON$STATE = 1` del plan P2 (Tarea 9): REFUTADA

- **Nivel:** MEDIDO · **Fecha:** 2026-10-18 · **Estado:** REFUTADA
- **La afirmación:** el SQL de la Tarea 9 del plan P2 (y del spec
  §5.4.4-1), `SELECT MIN(MON$TIMESTAMP) FROM MON$TRANSACTIONS WHERE
  MON$STATE = 1 AND MON$TRANSACTION_ID <> CURRENT_TRANSACTION AND
  MON$READ_ONLY = 0`, da el inicio de la transacción de lectura-escritura más
  vieja que puede confirmar tarde.
- **Por qué es falsa:** una transacción abierta e inactiva entre sentencias
  se ve con `MON$STATE = 0`, no 1 (E-VIS-043, MEDIDO en FB 4.0.2 por la Tarea
  7 y su revisor; la misma causa en el watermark de pagos, E-COB-033, MEDIDA
  en FB 4.0.2 y 5.0.3). Ese filtro no ve justo las transacciones que confirman
  tarde. Las tres compuertas ANTES de la Tarea 9 (2026-10-18) lo
  confirmaron y eligieron el retraso fijo con autocomprobación (E-VIS-056).
- **Qué la volvería cierta:** que Firebird reporte `MON$STATE = 1` para una
  transacción abierta sin sentencia en curso. No pasa en 4.0.2 ni en 5.0.3.
- **Consecuencia:** el plan y el spec quedan anotados; la Tarea 9 no usa
  `MON$` (E-VIS-056).

---

### E-VIS-060 · Filas del binario P1 con `UPDATED_AT` nulo entre el relleno y el binario P2 quedan invisibles; el relleno se repite después del paso 5

- **Nivel:** MEDIDO · **Fecha:** 2026-10-18 · **Estado:** VIGENTE
- **Dónde:** FB 5.0.3 desechable. Commit `3606e0f`,
  `TestIntegracion_EVIS060_FilaSinEstampaDelBinarioP1EsInvisibleParaLosTresCanales`.
- **Hallazgo:** si el binario P1 sigue vivo entre el paso 4 (migración y
  relleno) y el paso 5 (binario P2), inserta filas con `UPDATED_AT` NULL
  (main `repo.go:57-63`, LEÍDO). `predicadoZona` exige `UPDATED_AT IS NOT NULL`,
  así que esas filas quedan fuera de sync, digest, ids, by-ids y agenda. Si
  después se repite el relleno, quedan con `UPDATED_AT = FECHA`, por debajo del
  cursor de los teléfonos, y solo el inventario las ve.
- **Regla:** repetir el relleno **después del paso 5 y ANTES del paso 7**. Si el
  relleno corre después de que algún teléfono tenga cursor, hay que subir el
  epoch `visitas`. Entra al runbook de integración de P2 como paso obligatorio
  (`docs/superpowers/plans/2026-10-18-visitas-p2-runbook-integracion.md` §3).
- **Nota:** el encabezado de `scripts/visitas-relleno-updated-at.sh` en esta
  rama **no** dice todavía esta regla (solo dice que repetirlo no cambia nada);
  queda por agregar.

### E-VIS-061 · Un lector en snapshot que lee la marca después del BEGIN pierde el commit tardío: contrato para la Tarea 10

- **Nivel:** MEDIDO · **Fecha:** 2026-10-18 · **Estado:** VIGENTE
- **Dónde:** FB 5.0.3 desechable. Commit `3606e0f`,
  `TestIntegracion_EVIS061_LectorEnSnapshotQueLeeLaMarcaDespuesPierdeElCommit`.
- **Hallazgo:** si el lector abre un snapshot (`RunInSnapshotTx`), T1 confirma
  después del BEGIN y el lector lee la marca más de N/2 después, hay pérdida:
  el snapshot no ve a T1 y la marca ya pasó su `UPDATED_AT`. Con READ COMMITTED
  la fila se entrega.
- **CONTRATO para la Tarea 10:** la marca se lee **antes** del BEGIN, o la
  página se lee en READ COMMITTED. Anotado en el plan P2, Tarea 10.

### E-VIS-062 · Dos procesos con relojes o N distintos pierden en la bajada; el inventario lo recupera

- **Nivel:** MEDIDO en modelo (no con dos procesos reales) · **Fecha:** 2026-10-18 ·
  **Estado:** VIGENTE
- **Dónde:** commit `3606e0f`,
  `TestEVIS062_DosProcesosConRelojDesfasadoONDistintoPierdenLaVisita`.
- **Hallazgo:** con relojes desfasados o N distintos entre procesos, la visita
  se pierde en la bajada por sync; el inventario la recupera.
- **Suposición (SUPUESTO, no medida):** un solo proceso del API (servicio
  Windows) o el mismo N y el mismo reloj. Si se agrega un segundo proceso, esto
  vuelve a abrirse.

### E-VIS-063 · No hay hora repetida en America/Mexico_City hasta 2036: canario de tzdata

- **Nivel:** MEDIDO · **Fecha:** 2026-10-18 · **Estado:** VIGENTE
- **Dónde:** commit `3606e0f`,
  `TestEVIS063_LaZonaDelNegocioNoRepiteHorasEnLosProximosDiezAnios`.
- **Hallazgo:** no hay hora repetida en la zona del negocio en los próximos diez
  años (hasta 2036).
- **Control positivo:** el 2021-10-31 la zona sí repetía una hora.
- **Uso:** canario si cambia la tzdata de Go; si el cambio reintroduce el cambio
  de horario, la prueba se pone roja.

### E-VIS-064 · Si la reestampa no corrió y el teléfono reenvía, la fila no se repara

- **Nivel:** MEDIDO · **Fecha:** 2026-10-18 · **Estado:** VIGENTE
- **Dónde:** FB 5.0.3 desechable. Commit `3606e0f`,
  `TestIntegracion_EVIS064_ReenvioIdempotenteNoReestampa`.
- **Hallazgo:** un reenvío idempotente no reestampa `UPDATED_AT`; si la
  reestampa original no corrió, la fila no se repara por esa vía. Lo cubre el
  inventario.

### E-VIS-065 · 120 filas empatadas cruzan dos fronteras de página y cada fila llega una vez; el CAS y el relleno no se pisan

- **Nivel:** MEDIDO · **Fecha:** 2026-10-18 · **Estado:** VIGENTE · **Sin hallazgo**
- **Dónde:** FB 5.0.3 desechable. Commit `3606e0f`,
  `TestIntegracion_EVIS065_EmpateEnLaFronteraDePaginaYRellenoCASDeFilaLegada`.
- **Resultado:** 120 filas con el mismo `UPDATED_AT` cruzan dos fronteras de
  página y cada una llega exactamente una vez. El CAS más el relleno no se
  pisan sobre una fila legada.

### E-VIS-066 · La bajada de visitas por zona: un solo WHERE en los cuatro canales, cursor par con empate de 2,000 y el id como lo guarda la base (P2 Tarea 10)

- **Nivel:** MEDIDO (base desechable, FB 5.0.3) · **Fecha:** 2026-10-18 ·
  **Estado:** VIGENTE
- **Dónde:** commit `c7b225a`; misma desechable que E-VIS-013.
- **Diseño:** `whereBajada(alias)` = `predicadoZona` + `UPDATED_AT <= ?` (marca
  segura) es el único WHERE de sync, digest, ids y by-ids
  (`internal/visitas/infra/visitasfb/sync_repo.go`); cada canal lee la marca
  **antes** del BEGIN y la página en READ COMMITTED (contrato E-VIS-061).
  Ningún JOIN. `desde` por omisión = 00:00 de `hoy − V` en
  `America/Mexico_City` (`domain.DesdeBajadaPorOmision`, antes
  `desdePorOmision` de visitasfb), aplicado en el caso de uso a los cuatro
  canales. `sync_epoch` de `MSP_CFG_SYNC_EPOCH` con `RECURSO = 'visitas'`,
  **global + zona** (semántica de 000055 y de `ventfb.SyncEpochRepo`, copiada;
  el plan decía "zona si existe y > 0, si no la global" — se siguió el código
  y la migración, que es lo que el operador conoce). Error de epoch → 0 y
  `visitas.sync_epoch.read_failed`.
- **El id viaja como lo guarda la base:** el cursor, `ids` y `by-ids` comparan
  el texto de `MSP_VISITAS.ID`; el DTO lleva ese texto (`IDCrudo`), no
  `uuid.String()` (que pasaría a minúsculas). Una fila con id en mayúsculas
  se entrega, pagina y rescata igual
  (`TestE2E_SyncVisitas_IDConMayusculasViajaComoEstaEnLaBase`). Que existan
  ids en mayúsculas en producción: **SUPUESTO**, sin medir. Que todos los ids
  sean UUID de 36 caracteres: **SUPUESTO**; un id que `uuid.Parse` rechace
  hace fallar la página de esa zona (como `FindByIDs` hoy).
- **Medido** (`internal/visitas/infra/visitashttp/sync_zona_e2e_test.go`, por
  HTTP, en transacción que se revierte, reloj fijo):
  - `TestE2E_ParidadCanales_Visitas`: 30 sembradas (10 en ventana, 5 con
    `FECHA < desde`, 5 con `UPDATED_AT` nulo, 5 de otra zona, 5 con
    compromiso) + 3 sobre la marca: sync = ids = by-ids (pidiendo las 33) =
    las 15 esperadas; `hash` del digest = el recalculado desde los items del
    sync; mismo resultado con `desde` explícito.
  - `TestE2E_PropiedadParidadCanales_Visitas` (rapid; 100 casos por corrida,
    1,000 una vez): zonas, `FECHA` en el borde de `desde` o antes,
    `UPDATED_AT` nulo, empatado, exactamente en la marca o encima, ids en
    mayúsculas, páginas de 1 a 6: los cuatro canales = el modelo del
    predicado.
  - `TestE2E_SyncVisitas_EmpateDe2000` (Review Focus 4): 2,000 filas con el
    mismo `UPDATED_AT` más una antes y una después, con `limit` 333 (termina
    dentro del grupo), 500 y 2000: 2,002 ids distintos, ninguno repetido ni
    saltado, en orden de id dentro del empate; la página final vacía devuelve
    el cursor recibido y `after_id = null`.
  - `TestE2E_SyncVisitas_EpochEsElDeVisitas`: control positivo `pagos` = 1 y
    `visitas` = 0 en la base; `sync_epoch` = el de visitas; subir la global
    +2 y agregar la de zona 3 da +5. Solo se tocan filas `visitas`, revertidas.
  - ~~`TestE2E_SyncVisitas_ByIDsAceptaQuinientosIDs`~~ (tope 500, primera
    versión). **Corrección (compuerta después de T10, 2026-10-19):** el tope
    bajó a **100**, el mismo de P1 (`maxIDsPorRequest`): los ids van en la
    query, 37 bytes cada uno; 100 ≈ 3.7 KB, 500 ≈ 18.5 KB, por encima del
    límite típico de 8 KB de un proxy. `TestE2E_SyncVisitas_ByIDsAceptaCienIDs`:
    100 → 200, 101 → 422. Rojo al revertir a 500: esa prueba y
    `TestBajada_ByIDs`.
- **PLAN en la desechable (tabla vacía, sin estadísticas; E-VIS-015 sigue
  pendiente en dev y producción):** sync → `PLAN (V ORDER
  IDX_MSP_VISITAS_ZONA_UPD)`; digest e ids → `PLAN (V ORDER PK_MSP_VISITAS
  INDEX (IDX_MSP_VISITAS_ZONA_FECHA))`; by-ids → `PLAN (V INDEX
  (IDX_MSP_VISITAS_ZONA_FECHA, PK_MSP_VISITAS))`.
- **Rojo al revertir (2026-10-18; cada mutación aplicada y restaurada por
  guion, huella md5 del árbol idéntica antes y después):**
  | Mutación | Rojas |
  |---|---|
  | M1 `whereBajada` sin la marca | `WhereBajada_Fragmento`, `LoUsanLosTresCanales`, `EVIS013_CommitTardio…`, `…InactivaMasDeN…`, las dos matrices, `ParidadCanales`, `PropiedadParidad…` |
  | M2 `v.ID > ?` → `>=` | `EmpateDe2000`, `ParidadCanales`, `IDConMayusculas…`, `PropiedadParidad…` |
  | M3 digest sin la marca | `LoUsanLosTresCanales`, `ParidadCanales`, `PropiedadParidad…` |
  | M4 sync con marca = solo reloj | `EVIS013_CommitTardio…`, `…InactivaMasDeN…`, `Matriz_Ninguna…`, `ParidadCanales`, `PropiedadParidad…` |
  | M5 página vacía sin el cursor recibido | `EmpateDe2000` |
  | M6 by-ids solo zona + IN | `LoUsanLosTresCanales`, `ParidadCanales`, `PropiedadParidad…` |
  | M7 epoch de `pagos` | `EpochEsElDeVisitas…`, `Bajada_EpochEsElDeVisitas…`, `VisitasWiring_Bajada…` |
  | M8 "hoy" en UTC | `DesdePorOmision…Cuatro…`, `VisitasWiring_Bajada…`, `ParidadCanales`, `EmpateDe2000` |
  | M9 id reformateado con `uuid.String()` | `IDConMayusculas…`, `PropiedadParidad…` |
  | M10 `updated_at` sin fracción | `Digest…SHA256…`, `FormatearUpdatedAt…`, `PropiedadParidad…` |
  | M11 sin la fila extra de `has_more` | `ParidadCanales`, `EmpateDe2000` |
  | M12 `after_id` sin cursor aceptado | `AfterIDSinCursorSeRechaza`, `SyncVisitas_Validaciones` |
- **Suite completa (2026-10-19 UTC, `go clean -testcache`; `go test -race -p 1
  -count=1 -timeout 1800s -v ./internal/visitas/... ./cmd/api/`, 3 veces):**
  1,022 PASS, 2 SKIP y 1 FAIL en cada una. La roja es siempre
  `TestE2E_VisitasImagenes_TablaExisteYNoTocoLasVisitasLegacy` (exige más de
  200,000 filas en `MSP_VISITAS`; el artefacto anonimizado no tiene
  ninguna), roja igual antes de este cambio en la misma desechable. Residuo:
  `COUNT(*)` de `MSP_VISITAS` con `ZONA_CLIENTE_ID >= 900000` → 0.
- **Contrato E-VIS-061 protegido (compuerta después de T10, 2026-10-19):** el
  revisor movió el sync a `RunInSnapshotTx` con la marca leída después del
  BEGIN y todo siguió verde. Ahora lo guarda
  `TestIntegracion_EVIS061_LosCuatroCanalesLeenLaMarcaAntesDelSnapshot`
  (`sync_contrato_evis061_e2e_test.go`): un reloj de prueba confirma, en otra
  conexión, una visita con `UPDATED_AT` una hora bajo la marca en el instante
  en que el canal lee "ahora"; cada canal debe entregarla. Mutantes (cada
  canal envuelto en una transacción con la marca leída dentro; huella md5 de
  `sync_repo.go` idéntica antes y después): en `RunInSnapshotTx` mueren los
  cuatro (sync, digest, ids, by-ids, cada uno con su mensaje); en
  `RunInReadTx` los cuatro siguen verdes, como debe ser: READ COMMITTED con
  la marca dentro está permitido por el contrato.
- **Ninguna ruta borra `MSP_VISITAS`:** `TestNingunaRutaBorraVisitas_EVIS039`
  sigue verde; `grep -rn 'DELETE FROM MSP_VISITAS' internal --include='*.go' |
  grep -v _test.go` → 0 líneas (control positivo: sin el filtro lo encuentra en
  `migracion_000067_test.go`).
- **Hueco del spec (plan, Tarea 10) — PENDIENTE DE DECISIÓN DEL DUEÑO:** la
  primera versión entregaba la `nota` (decisión del plan). **Corrección
  (2026-10-19, decisión provisional y conservadora del coordinador mientras
  pregunta al dueño):** la `nota` libre **no** viaja en la bajada — ni sync ni
  by-ids, y la agenda (Tarea 11) tampoco debe llevarla —, porque puede traer
  datos personales y la agenda no la necesita. El repositorio la lee como
  `NULL` en la bajada (`selectVisitaZonaCols`) y `VisitaZonaDTO` ya no embebe
  `VisitaDTO`: lista sus campos sin `nota`. Viajan compromiso, fecha, tipo,
  cuenta (`impte_docto_cc_id`), lat/lng y cobrador. La paridad y el hash del
  digest no cambian (el hash es solo `id|updated_at`; sync y by-ids siguen
  dando la misma fila). `TestE2E_SyncVisitas_LaNotaNoViaja` (control
  positivo: la fila sembrada sí tiene nota); rojo al revertir la proyección
  (la entidad trae la nota) y al volver a poner `nota` en el DTO (la clave
  aparece en sync y by-ids). Si el dueño decide que sí viaje, se revierte este
  cambio y **hay que subir el epoch `visitas`** (cambia la proyección).
- **Adenda 2026-10-19: DECISIÓN DEL DUEÑO, DEFINITIVA (opción A).** La nota
  libre de la visita **no** viaja en la bajada por zona (sync, ids, by-ids ni
  digest); deja de ser provisional (commit `ea49a8f`, "nota fuera"). Si algún
  día se revierte hay que subir el epoch `visitas`. Lo guarda
  `TestE2E_BajadaVisitas_NotaNuncaViaja_DecisionDuenio20261019`
  (`internal/visitas/infra/visitashttp/sync_zona_e2e_test.go`), más estricta
  que `TestE2E_SyncVisitas_LaNotaNoViaja`: el DTO por reflexión sin campo de
  nota; las claves de cada item son un conjunto permitido (una nota con otro
  nombre también falla); el texto sembrado no aparece en el cuerpo
  serializado de los cuatro canales. MEDIDO en dev (transacción revertida,
  2026-10-19), con control positivo (la fila sí tiene nota): verde en la
  rama; rojo al meter la nota (repo lee `NOTA` + DTO `observacion`: falla por
  clave y por texto; solo DTO con clave `nota`: falla) y verde al restaurar.
  Guarda estructural en el origen (revisor, M3 con `LENGTH(nota)` en otra
  columna pasaba): `TestBajadaNuncaLeeNota_EVIS066` falla si cualquier consulta
  de la bajada referencia `NOTA` o `*` salvo `CAST(NULL ...) AS NOTA`; rojo
  medido con `v.NOTA` y con `LENGTH(v.NOTA)`, restaurado. Ampliada a todos los
  `.go` no-test de `visitasfb` (salvo `repo.go`, la visita individual): rojo
  medido con un `zz_mut.go` temporal con `v.NOTA` (borrado). **Límite NO
  cubierto:** una cadena partida (`"v.NO"+"TA"`) no se detecta; tampoco otro
  paquete que arme la respuesta (el DTO lo guarda la prueba E2E).
- **Los canales en el paquete `visitasfb`, en dev (2026-10-20, rama
  `feat/visitas-p3-cov`):** `TestE2E_BajadaVisitas_CuatroCanalesEnDev_EVIS066`
  (sync paginado con empate, página vacía con el cursor recibido y `after_id`
  nulo, página exacta sin has_more, digest/ids/by-ids iguales, by-ids en dos
  lotes, la nota no viaja, errores de entrada) y
  `TestE2E_SyncEpochRepo_SumaGlobalYZonaYCachea_EVIS066` (global + zona sin
  otro recurso, caché dentro del TTL, relectura con TTL 0, último valor ante
  falla). Todo en `WithTestTransaction`. Existen porque la cobertura se mide
  por paquete y las pruebas de `visitashttp` que ya pasaban por estos canales
  no contaban para `visitasfb` (68.9% en dev contra un piso de 80). Rojo
  medido: has_more con `>=`, epoch sin el global, sin el valor viejo ante
  falla, by-ids sin la marca.
- **Lo usa:** P2 Tareas 11 (la agenda debe armar su WHERE con `whereBajada`
  y agregarse a `canalesDeBajada` de `sync_forma_test.go`), 16 y 18.

### E-VIS-067 · PLAN de los canales de la bajada en dev (solo PLANONLY): usan los índices de zona; el costo real no se puede medir aún

- **Nivel:** MEDIDO (dev, solo `SET PLANONLY`; medido por el revisor de la
  compuerta después de T10, no por el autor) · **Fecha:** 2026-10-19 ·
  **Estado:** VIGENTE
- **Resultado (consultas de `internal/visitas/infra/visitasfb/sync_repo.go`):**
  - sync: `PLAN (V ORDER IDX_MSP_VISITAS_ZONA_UPD INDEX (IDX_MSP_VISITAS))`;
  - digest e ids: `PLAN (V ORDER PK_MSP_VISITAS INDEX (IDX_MSP_VISITAS_ZONA_FECHA))`;
  - by-ids: por la llave primaria (`PK_MSP_VISITAS`).
- **Diferencia con la desechable (E-VIS-066):** ahí el sync daba
  `PLAN (V ORDER IDX_MSP_VISITAS_ZONA_UPD)` sin el `INDEX (IDX_MSP_VISITAS)`;
  dev tiene la tabla heredada de Node con su índice propio (E-VIS-021).
- **Lo que NO dice:** el costo. Dev tiene 13 filas en `MSP_VISITAS`; con eso no
  hay lecturas ni tiempos que signifiquen algo. El PLAN y el costo en
  producción siguen pendientes (**E-VIS-015**, que sigue en SUPUESTO para
  producción).
- **Qué lo completaría:** `SET PLANONLY` y `SET STATS` con las mismas consultas
  en producción (guion `.bat` de solo lectura, lo corre el dueño).
- **Lo usa:** P2 Tareas 10, 11, 18.

### E-VIS-068 · Ni la bajada de pagos ni la de visitas validan que la zona pedida sea la del usuario (hallazgo para el dueño)

- **Nivel:** LEÍDO (2026-10-19, rama `feat/visitas-p2-t10`) · **Estado:**
  VIGENTE · **Sin arreglo:** pagos tampoco lo hace, así que no se inventó una
  regla en visitas (instrucción del coordinador).
- **Leído:**
  - `internal/cobranza/infra/cobranzahttp/handlers_pagos.go:69`
    (`SyncPagosPorZona`), `handlers_ventas.go:17` (`SyncVentasPorZona`) y
    `handlers_sync_reconcile.go:65` (digest): solo `authorize(ctx,
    auth.PermCobranzaVerPagos)` y luego `in.ZonaID` tal cual.
    `authorize` (`auth.go:48`) es `requirePerm`: permisos, no alcance.
  - `internal/auth/auth_contracts.go:26`: `CurrentUser` tiene `ID`,
    `FirebaseUID`, `Email`, `Nombre`, `AlmacenID` y `Permisos`. **No hay zona**:
    el servidor no sabe a qué zona pertenece un cobrador, así que no podría
    validarla sin un dato nuevo.
  - `cmd/api/server.go`: ningún middleware revisa `zona_id`.
  - Visitas (`handlers_sync.go`, `autorizarBajada`) hace lo mismo que pagos:
    `PermCobranzaVerPagos` y la zona del path.
- **Control positivo de la búsqueda:** la misma lectura sí encuentra los
  chequeos que existen (`requirePerm(cu, perms...)` en
  `cobranzahttp/auth.go:53` y en `visitashttp/auth.go`); de alcance por zona
  o por almacén no aparece ninguno.
- **Consecuencia:** cualquier usuario con `cobranza:ver_pagos` puede bajar los
  pagos, ventas y —desde T10— las visitas (con sus compromisos) de cualquier
  zona, cambiando el número en la ruta.
- **Qué lo resolvería:** decisión del dueño sobre de dónde sale la zona del
  usuario (catálogo cobrador→zona de Microsip o una asignación propia) y
  aplicarla a los tres módulos a la vez. Hasta entonces la nota libre ya no
  viaja en la bajada de visitas (E-VIS-066), lo que reduce lo expuesto.
- **Lo usa:** dueño; P2 Tareas 10, 11, 16, 18.

### E-VIS-069 · La agenda del servidor deriva sobre la bajada, solo lee dinero y concilia con el teléfono (P2 Tarea 11)

- **Nivel:** MEDIDO (base desechable, FB 5.0.3) · **Fecha:** 2026-10-19 ·
  **Estado:** VIGENTE
- **Dónde:** rama `feat/visitas-p2-t11` (desde `f12d459` de T10), commits
  `b1227d2`, `930e335`, `451dc7c`. Contenedor desechable
  `msp-vis-p2-t11-desechable` (Firebird 5.0.3, puerto 3091, base
  `T11-DESECHABLE.FDB` restaurada de `msp-test-db.fbk.gz` + migraciones 47,
  50, 52-65, 67, 68; borrado al terminar). Control positivo antes de cada
  corrida: `MSP_VISITAS.UPDATED_AT` existe y `MON$DATABASE_NAME` es la
  desechable. **Nada en dev ni en producción.**
- **Diseño:**
  - `GET /v2/visitas/agenda?zona_id=&hoy=` → `{zona_id, hoy, items: [{venta_id,
    visita_id, tipo, estado, dia, hora, monto_centavos, columna}]}`;
    `POST /v2/visitas/agenda/conciliacion` `{zona_id, hoy, items: [{venta_id,
    visita_id, estado}]}` → `{diferencias: [{venta_id, telefono|null,
    servidor|null}]}`. Las dos solo leen y aceptan `desempeno:ver` **o**
    `cobranza:ver_pagos` (decisión del coordinador, 2026-10-19;
    `requireAnyPerm`; pruebas `TestHTTP_Agenda_PermisoDesempenoVer_EVIS069`,
    `…PermisoCobranzaVerPagos…`, `…SinNingunoDeLosDosEs403…`, rojas al quitar
    cada permiso y al dejar pasar a todos); la zona **no** se
    valida contra el usuario (E-VIS-068, pendiente del dueño). Errores con
    código propio (422): `visitas_agenda_zona_invalida`,
    `visitas_agenda_hoy_invalido`, `visitas_conciliacion_hoy_requerido`,
    `…_estado_invalido`, `…_visita_id_requerido`, `…_venta_repetida`,
    `…_demasiados_items` (máx. 5,000).
  - `app.AgendaDeZona` implementa `visitas.AgendaReader` y usa
    `domain.DerivarCompromisos` **tal cual**. `desde` = `hoy − V` a las 00:00
    del negocio, con la V y la zona de `WithBajada` (sin `WithBajada` o sin
    `WithAgenda` → `visitas_agenda_no_configurada`, nunca lista vacía). El
    `visita_id` es el texto de la base (`IDCrudo`, E-VIS-066). La nota no
    viaja (la agenda lee con `selectVisitaZonaCols`).
  - Repositorio **solo lectura** (`visitasfb/agenda_repo.go`):
    `VisitasDeAgenda` = `whereBajada` con la marca leída antes del BEGIN y la
    página en READ COMMITTED (E-VIS-061); agregada a `canalesDeBajada`.
    `CuentasDeAgenda(zona, clientes, ventas)` = `MSP_SALDOS_VENTAS` no
    canceladas, con o sin saldo, de los clientes y ventas que nombran las
    visitas (venta de la visita y de la promesa), zona filtrada en Go para que
    el `=` de zona siga escrito solo en `predicado.go`. **Desvío del plan:** el
    plan decía `CuentasDeZona(ctx, zona)`; leer todas las ventas de la zona no
    cambia el resultado (sin visita aplicable no hay compromiso) y cuesta
    más. `PagosDeVentas(ventas, desde)` = aplicados (`MSP_PAGOS_VENTAS` +
    `LEFT JOIN`, conceptos 87327 y 27969, no cancelados, instante de
    `MSP_PAGOS_RECIBIDOS` si la app lo capturó, si no día civil de
    `DOCTOS_CC.FECHA`, DA-7) y capturas en `'P'` con `Rechazado = INTENTOS > 0`
    (DA-8). Tandas de ≤ 500 ids por `IN`. Desde con un día de margen.
- **Medido:**
  - `TestAgenda_CasosCompartidos_EVIS069`: los 52 casos de
    `testdata/compromisos` dan su `esperado` por el camino completo del
    servicio (visitas → cuentas → pagos → derivación → contrato con columna);
    control positivo: el juego cubre los seis estados.
  - `TestE2E_Agenda_DerivaConPagosRealesDeMicrosip_EVIS069` (HTTP + Firebird,
    cascada real de Microsip): promesa con abono de oficina posterior →
    `cumplida`; sin pago y con captura rechazada (`INTENTOS = 3`) →
    `incumplida`/`por_visitar`; con captura pendiente no rechazada →
    `cumplida`; cita futura → `vigente_futura`/`por_visitar`, hora `10:00`.
    Conciliación igual → 0 diferencias; el teléfono sin el abono → 1
    diferencia exacta. El log lleva zona y conteos; ni nombres ni ids de visita.
  - `TestE2E_AgendaRepo_*_EVIS069`: agenda = canal `ids` de la bajada (fuera
    `FECHA < desde`, `UPDATED_AT` nulo, otra zona, sobre la marca); cuentas sin
    otra zona ni canceladas, más de dos tandas sin repetidos; pagos sin el
    concepto 155, sin los anteriores a `desde`, sin ventas no pedidas, con la
    hora de la captura enlazada. Controles positivos: los triggers llenaron
    `MSP_SALDOS_VENTAS` (5) y `MSP_PAGOS_VENTAS` (6).
  - `TestIntegracion_EVIS061_LosCuatroCanales…` ahora también exige que la
    agenda entregue el commit que aterrizó al leer la marca.
- **PLAN en la desechable (sin estadísticas; dev y producción PENDIENTES,
  E-VIS-015/E-VIS-067):** visitas → `PLAN (V ORDER PK_MSP_VISITAS INDEX
  (IDX_MSP_VISITAS_ZONA_FECHA))`; cuentas → `IDX_MSP_SALDOS_CLIENTE` y
  `PK_MSP_SALDOS_VENTAS`; aplicados → `P INDEX (IDX_MSP_PAGOS_CARGO)` + PKs,
  subconsultas por `IDX_MSP_PAGOS_REC_IMPTE_ID` /
  `IDX_MSP_PAGOS_REC_DOCTO_IMPTE_ID`; pendientes → `IDX_MSP_PAGOS_REC_ESTADO,
  IDX_MSP_PAGOS_RECIBIDOS, IDX_MSP_PAGOS_REC_CARGO`. Ningún `NATURAL`.
- **Rojo al revertir (2026-10-19; 21 mutantes por guion, huella md5 de los
  cuatro archivos idéntica antes y después):** R1 agenda sin `whereBajada`;
  R2 marca dentro de un snapshot; R3 cuentas sin zona; R4 con canceladas; R5
  pagos sin concepto; R6 rechazado siempre falso; R7 sin la hora de la
  captura; R8 sin pendientes; R9 pagos sin `desde`; R10 `INNER JOIN`; A1 id
  con `uuid.String()`; A2 sin la venta de la promesa; A3 "hoy" en UTC; A4
  conciliación con el hoy del servidor; A5 diferencia solo por estado; A6 nil
  sin visitas; A7 error de cuentas tragado; A8 sin validar zona; A9 estado sin
  validar; H1 `hora` con `omitempty`; W1 sin `WithAgenda` en la composición.
  Los 21 mueren. **Corrección (compuerta después de T11, 2026-10-19):** el
  revisor encontró dos mutantes vivos — `INTENTOS > 1` (solo se sembraban 2 y
  3 intentos) y `AND s.SALDO > 0` en las cuentas. Ahora los matan
  `TestE2E_AgendaRepo_PagosDeVentas_EVIS069` (captura con `INTENTOS = 1` →
  rechazada, `382760d`) y `TestE2E_Agenda_DerivaConPagosRealesDeMicrosip_EVIS069`
  (venta saldada con promesa cumplida, control positivo saldo = 0, `4a797d8`),
  medido en una desechable nueva igual a la de arriba.
- **Suite completa:** 2026-10-19, en `451dc7c`, `go clean -testcache`;
  `golangci-lint run ./...` → 0 issues; `go test -race -short ./...` sin
  base → verde; `go test -race -p 1 -count=1 -timeout 1800s ./internal/visitas/...
  ./cmd/api/` contra la desechable, 3 veces → **1,051 PASS, 2 SKIP, 1 FAIL**
  en cada una. La roja es siempre
  `TestE2E_VisitasImagenes_TablaExisteYNoTocoLasVisitasLegacy` (exige más de
  200,000 filas en `MSP_VISITAS`; el artefacto no tiene ninguna), la misma
  roja previa de E-VIS-066. Residuo: `MSP_VISITAS` con `ZONA_CLIENTE_ID >=
  900000` → 0.
- **Escrituras de dinero:** el código no de prueba no escribe ninguna tabla de
  dinero (`TestSinEscriturasDeDinero_EVIS056` y grep del diff: 0). Las
  pruebas siembran, dentro de `WithTestTransaction` (se revierte), con
  `microsipseed` (DOCTOS_PV/DOCTOS_CC/IMPORTES_DOCTOS_CC), `INSERT INTO
  MSP_PAGOS_RECIBIDOS` (como desempeño) y un `UPDATE MSP_SALDOS_VENTAS SET
  CARGO_CANCELADO = 'S'` para la venta cancelada. Ninguna ruta borra
  `MSP_VISITAS` (`TestNingunaRutaBorraVisitas_EVIS039`).
- **Lo que NO está verificado, dicho en voz alta:**
  - DA-8 sigue sin medir (~~E-COB-031~~ **E-COB-032**; corrección de la
    compuerta después de T11: el 031 es el cruce de E-VIS-017): el servidor usa `INTENTOS > 0`, el
    teléfono `DOCTO_CC_ID = -1`; si difieren, la conciliación lo contará como
    diferencia.
  - Que el instante de un pago aplicado sea el mismo en el teléfono: el
    teléfono recibe `COALESCE(p.FECHA, dc.FECHA)` del sync de pagos y el
    servidor usa la `FECHA` de la captura o el día de `DOCTOS_CC`. Lo fija la
    Tarea 17 al mapear `Payment`; hasta entonces es SUPUESTO que derivan igual.
  - PLAN y costo en dev y producción (la desechable no tiene filas ni
    estadísticas). Guion de solo lectura: `scripts/medicion/visitas-agenda-plan.sql`, para el
    `.bat` del dueño.
  - Ventas de contado: la agenda no las excluye (desempeño sí). Sin visita
    aplicable no producen nada; con visita, aparecen. Sin medir si existen.
- **Lo usa:** P2 Tareas 13 (documento 1), 18 (conciliación diaria), 21
  (escritorio).

### E-VIS-070 · Simulación de la escritura con compromiso y de la bajada por zona: nada confirmado queda bajo un cursor entregado fuera de los huecos declarados, y el inventario los encuentra (P2 Tarea 12)

- **Nivel:** MEDIDO (simulación determinista, sin base; mutación con y sin
  base desechable) · **Fecha:** 2026-10-19 · **Estado:** VIGENTE
- **Dónde:** rama `feat/visitas-p2-t12` (desde `e41ad12` de T11),
  `internal/visitas/sim/bajada_*_test.go` y
  `internal/visitas/sim/testdata/semillas/bajada/*.json`.
- **Qué modela (código real vs modelo, dicho en voz alta):**
  - **Real:** `app.Service` (`RegistrarVisita` con la tabla 5.2.3 —rellena,
    igual, ausente, distinto con relectura—, `SyncVisitasZona`,
    `DigestVisitasZona`, `IDsVisitasZona`, `ByIDsVisitasZona`,
    `ConciliarAgenda`), `domain.CompararReenvio`, `domain.DerivarCompromisos`,
    `app.HashInventario`, y la marca y el cursor de producción
    (`visitasfb.MarcaSeguraEn`, `visitasfb.CursorTrasPagina`, `N =
    RetrasoBajadaPorOmision`, `IntentosEscrituraMax`).
  - **Modelado:** las reglas de escritura de E-VIS-056 (estampa dentro del
    intento, autocomprobación N/2 en reloj de pared, tope de 3 →
    `ErrVisitaEscrituraReintentosAgotados`/503 capturado, bloqueo cortado a
    N/4, reestampa tras un COMMIT que regresa viejo). El bucle real
    (`Repo.RunInTx`) solo se maneja desde su paquete; lo guardan
    `escritura_segura_test.go` y la integración de E-VIS-056. El teléfono
    (`visita_zona`, cursor par, epoch, `Visit`) también es modelo: Room real es
    la Tarea 19.
  - Un salto de reloj espera a que no haya escrituras en vuelo: el salto
    DURANTE una transacción no está en el modelo (lo fija
    `TestEVIS056_UmbralUsaRelojDeParedNoMonotonico`).
- **Acciones (fallas):** commit ambiguo (aterriza y el cliente recibe error),
  commit lento (aterriza y/o regresa tarde), transacción inactiva antes de la
  autocomprobación, bloqueo (candado ajeno y otra escritura del mismo id en
  vuelo), salto de reloj (±N/2, ±2N, −3N), reenvío del APK viejo sin bloques,
  reenvío con bloque distinto, relleno del APK nuevo (§5.2.5), reinyección de
  la bandeja, bajada paginada (con proceso muerto entre página y cursor),
  inventario, subida de epoch, cambio de zona, fila del binario P1 sin estampa
  y relleno de T6 después del paso 7 (E-VIS-060), reestampa que falla.
- **Verificador, después de CADA acción:** I-bajada (ninguna visita confirmada
  y asentada en o bajo el cursor par guardado falta en `visita_zona` con esa
  versión, salvo las declaradas), I-inventario (al correr el inventario, toda
  declarada bajo la marca SÍ está), I4 (sync drenado = ids = by-ids y digest
  igual, por zona), I6 (par, no retrocede salvo reinicio, la fila del cursor
  está aplicada), I8 (bajada, inventario y cambio de zona no tocan `Visit`
  con `GUARDADO = 0`), I10 (ninguna versión pierde un bloque), 5.2.3 (bloque
  distinto → 422 y la fila no cambia). Al final, todo aterrizado: inventario y
  sync hasta agotar, el teléfono tiene exactamente lo de los canales y la
  conciliación del servidor sobre lo bajado da 0 diferencias (I5).
- **Huecos declarados (versión marcada al escribirse, por causa):** commit
  ambiguo; estampa escrita con el reloj ≥ N por debajo del máximo que ya leyó
  un lector (salto atrás); y **uno que E-VIS-056 no listaba**: la reestampa
  que falla tras una autocomprobación limpia y un COMMIT lento. Las tres las
  rescata el inventario en la simulación (`rescatada_declarada=…` en la
  cobertura).
- **Corrección (compuerta después de T12, 2026-10-19): la reestampa fallida
  se reintenta** (`19a6721`, decisión técnica del coordinador, opción
  mínima). Antes se registraba y no se reintentaba. Ahora
  `reestamparSiTardo` la reintenta en segundo plano cada N/4, hasta
  `ReintentosReestampaMax = 5` veces; cada fallo va a
  `visitas.escritura.reestampa_fallida` con `reintento` y el contador del
  proceso `fallos_total`; tras el quinto, `visitas.escritura.reestampa_abandonada`.
  **Si el proceso se reinicia antes de que un reintento entre, o si los cinco
  fallan, la fila la rescata el inventario de T18** (digest/ids/by-ids y la
  conciliación diaria del teléfono): el hueco declarado es ahora la
  reestampa ABANDONADA (`reestampa_abandonada` en la simulación). Pruebas:
  `TestEVIS070_ReestampaFallidaSeReintentaEnSegundoPlanoCadaNCuartos`,
  `…QueSiempreFallaSeAbandonaTrasCincoReintentos`,
  `…QueEntraALaPrimeraNoEspera`. Rojo al revertir (cada uno restaurado):
  sin segundo plano, espera N/2 en vez de N/4, tope 4, sin contador, sin el
  log de abandono → rojas.
- **Corrección (compuerta después de T12): la reestampa de la simulación era
  optimista** (`3d1fdb9`). (b) Era instantánea, sin autocomprobación ni
  reintentos; (c) reescribía la fila entera, cuando la real es `UPDATE …
  SET UPDATED_AT = ? WHERE ID = ? AND UPDATED_AT < ?`. Ahora se agenda al
  regresar el COMMIT y corre cuando el mundo llega a ese instante, con su
  propia autocomprobación N/2, tope de 3 intentos, candado cortado a N/4,
  reintentos de fondo cada N/4 hasta 5 y abandono; solo mueve `UPDATED_AT`
  sobre la fila de ESE momento. **I10 compara ahora la secuencia VISIBLE**
  (instante en que aterriza cada versión), no el orden de escritura. Al
  hacerla fiel, rapid encontró que el candado de la PK del modelo contaba
  solo desde el último intento; los intentos revertidos también tenían la
  fila insertada, así que cuenta desde el primero (semilla
  `rapid-candado-desde-el-primer-intento`). Semillas nuevas:
  `reestampa-solo-mueve-updated-at`, `…-se-reintenta-en-segundo-plano`,
  `reestampa-lenta-la-revierte-su-autocomprobacion`. Rojo al revertir:
  reestampa que reescribe la fila (I10 en `reestampa-solo-mueve-updated-at`),
  sin autocomprobación de la reestampa, sin reintentos de fondo, candado
  desde el último intento (I10), reestampa corrida al escribir en vez de al
  regresar (I10) → rojas. Con la reestampa fiel, el control de la regla 2
  necesitó guiones de 120 pasos (antes 60): la pérdida tarda más en
  asentarse. Nota honesta: con la reestampa agendada, el orden de escritura
  y el visible coinciden en las semillas; revertir solo I10 al orden de
  escritura no pone nada rojo por sí solo.
- **Hallazgos:**
  1. **La regla 2 (autocomprobación) es redundante con la regla 3 mientras la
     reestampa no falle:** sin la regla 2 y con la reestampa siempre bien, 200
     guiones no pierden nada. La regla 2 es la que protege cuando la reestampa
     falla. Por eso el control positivo de la regla 2 necesita la falla de la
     reestampa.
  2. **rapid encontró** (2026-10-19, `-rapid.checks=20000 -rapid.steps=200`,
     a los 8,041 casos) que tras un salto atrás de −60 s un relleno 5.2.3 deja
     la fila del cursor con `UPDATED_AT` POR DEBAJO del cursor una vez que el
     inventario la rescata. No es pérdida (hueco declarado). Congelada como
     `rapid-salto-atras-el-inventario-baja-la-estampa-de-la-fila-del-cursor`.
     **Relajación de I6, explicada:** la primera versión del verificador
     exigía que la fila del cursor (`AFTER_ID`) estuviera en `visita_zona` con
     `UPDATED_AT ≥ CURSOR`. Esa segunda mitad no es una propiedad del sistema:
     el cursor lo fija la página que lo entregó, y después el inventario puede
     reemplazar esa fila por una versión posterior en el tiempo pero con
     estampa MENOR (escrita con el reloj atrasado). I6 exige ahora lo que sí
     garantiza la transacción de Room: el cursor es par, no retrocede salvo
     reinicio (epoch o zona), y la fila `AFTER_ID` está aplicada en
     `visita_zona`. La versión estricta queda refutada por esa semilla; la
     relajada sigue cazando el cambio de zona que conserva el cursor y el
     `AFTER_ID` que no se persiste.
     **Condición para T16 (obligatoria):** el cursor **nunca se reconstruye
     desde `visita_zona`** (p. ej. `MAX(UPDATED_AT)` o la fila con estampa
     mayor). Se persiste SOLO desde la respuesta del sync, en la misma
     transacción que aplica la página. Reconstruirlo desde la tabla daría un
     cursor que no es el que el servidor entregó: tras esta secuencia daría
     uno más bajo (se re-bajaría todo, aceptable) y, con una fila rescatada
     por el inventario con estampa sobre la marca, uno MÁS ALTO que la marca,
     que salta filas para siempre. Lo que el inventario rescata no mueve el
     cursor.
  3. **Para T18 (decisión de diseño):** un inventario que podara lo que el
     servidor no devuelve en ese instante borraría por un momento filas
     reestampadas que están sobre la marca. El modelo no poda.
- **Controles positivos (cada uno ≤ 200 guiones deterministas y cada semilla
  del catálogo con su defecto):** sin autocomprobación (+reestampa fallida),
  sin reestampa, sin marca, cursor solo por tiempo (I4), sin AFTER_ID (I6),
  bajada que escribe `Visit` (I8), repositorio que pisa la fila (I10/5.2.3),
  relleno T6 sin subir epoch, teléfono que ignora el epoch, inventario sin
  rescate (I-inventario), cambio de zona que conserva el cursor (I6), agenda
  que lee otra zona (I5). `TestSim_EVIS070_ControlPositivo`,
  `TestSim_EVIS070_SemillasRojasConSuDefecto`.
- **Rojo al revertir el verificador** (cada pieza apagada y restaurada por
  guion; huella md5 del paquete idéntica): sin I-bajada, sin exigir
  inventario, sin I6 par, sin I6 fila aplicada, sin I8, sin I10, sin I4, sin
  5.2.3, sin I5 → rojos; declarar saltos menores que N → rojo
  (`SaltoMenorQueNNoSeDeclara` y controles); juzgar filas no asentadas → rojo
  (`Cobertura`, falsos positivos). **Código de producción** mutado bajo la
  simulación: 5.2.3 distinto como igual, nunca rellenar promesa, marca =
  ahora, hash del digest sin `updated_at`, `Promesa.Igual` siempre verdadero
  → los cinco rojos. `CursorTrasPagina` sin su cota sigue verde en la
  simulación (las consultas ya filtran `≤ Upper`; la cota es defensa y la
  mata `TestEVIS056_CursorTrasPagina`).
- **Semillas congeladas** (`testdata/semillas/bajada`, 17): una por falla del
  catálogo y la de rapid; cada una exige en el historial la falla que dice
  ejercer.
- **Mutación (gremlins, `scripts/gremlins-gate.sh`, sin base):**
  - `internal/visitas/domain`: primera corrida 249 mutantes, 224 evaluados
    (89 %), eficacia 97.77 %: **la compuerta fallaba por evaluados (89 % <
    90 %)**, y el piso de cobertura de `domain` (99 %) también (98.5 %:
    `Visita.Copia` de T9 en 0 % y la rama final de `ColumnaSugeridaDe`). Ya
    fallaba en `e41ad12`; esta tarea no toca código de `domain`. Pruebas nuevas:
    `TestVisitaCopia_ColeccionDeImagenesIndependiente_EVIS070` (roja con la
    copia compartiendo el arreglo), el estado desconocido en
    `TestColumnaSugeridaDe`, `TestReenvio_UnLadoNuloNoDecideNada_EVIS070` y
    `TestReenvio_ToleranciaExactaEsIgual_EVIS070` (matan `reenvio.go:46`,
    `:76`, `:77`). Segunda corrida: 226 evaluados (90 %), eficacia 99.12 %,
    **pasa**; cobertura de `domain` 100 %. Quedan 2 vivos equivalentes
    (`calendario.go:39`: con `time.Parse` exitoso el `Format` siempre es igual;
    `derivar_compromisos.go:305`: `<` → `<=` entre ids únicos) y 22 NO
    CUBIERTOS según gremlins en líneas que `go test -cover` sí cubre (sin
    explicar; no se investigó).
  - `internal/visitas/app`: 164 mutantes, 157 evaluados (95 %), eficacia
    94.90 % (pasa). Vivos: 8; muertos con pruebas nuevas 2 (`reenvio.go:73`
    `TestRegistrarVisita_RellenoDeCitaQueAfecta0FilasRelee_EVIS070`;
    `sync.go:257` `TestBajada_ByIDsAceptaExactamenteElTope_EVIS070`, que sin
    base solo mataba la e2e); equivalentes 6 (`agenda.go:163` y `sync.go:124`,
    comparadores de orden sobre llaves únicas; `agenda.go:316`, `(enTel ||
    enSrv) && tel == srv` solo difiere con los dos lados vacíos, imposible;
    `reenvio.go:84`, `<=` relee de más y da lo mismo;
    `registrar_visita_con_imagenes.go:402`, solo cambia un log;
    `visitas_existentes_detalle.go:32`, `WithImagenes` pone los dos a la vez).
    Cada muerto comprobado: mutante aplicado → su prueba roja → restaurado.
  - `infra/visitasfb` y `infra/visitashttp`: gremlins no mide (sin base, 274
    no cubiertos y 26 expirados en `visitasfb`; con `--diff` saltó todos).
    En su lugar, 19 mutaciones dirigidas a mano sobre los expirados de
    `escritura_segura.go` y `marca_segura.go` (las reglas de E-VIS-056):
    **19 de 19 muertas** sin base. Lo que necesita base se mide abajo.
  - DB (desechable abajo), mutaciones dirigidas a lo de T10/T11 que T10 y T11
    no listaban: epoch con `&&` en vez de `||`, epoch asignado en vez de
    sumado, tanda de la agenda que pierde el último id, dedupe invertido →
    **4 de 4 muertas**.
- **Prueba frágil estabilizada (compuerta después de T12, `bb49682`):**
  `TestE2E_EVIS013_ControlPositivo_SinMarcaSePierde` medía la inactividad de
  T1 con el reloj de pared; con carga pasaban más de N/2 entre la estampa y
  el COMMIT y la autocomprobación reintentaba (`intentos = 2`). Ahora
  escritor y lector comparten un reloj que solo avanza cuando la prueba lo
  pide (10 ms entre t1 y t2). Medido en la desechable: la versión anterior
  con 2.5 s de carga simulada antes de soltar T1 → roja (`expected: 1,
  actual: 2`); la nueva con la misma carga → verde; la nueva 10 veces
  seguidas → verde.
- **Re-revisión de T12 (2026-10-19), tres cambios más:**
  - **Guardia determinista de I10** (`3a59b4c`):
    `TestSim_EVIS070_I10ComparaLaVersionVisible` arma a mano una reestampa
    con el contenido viejo escrita primero y aterrizando después, y un relleno
    escrito después y aterrizando antes: por versión visible es I10 (roja);
    por orden de escritura (control en la misma prueba) no se ve. Antes, I10
    revertido junto con "reestampa al escribir" solo lo cazaba el guion
    aleatorio 341; quedó congelado como `aleatorio-341` (roja con esa doble
    reversión, medido). Rojo al revertir solo I10 al orden de escritura: la
    prueba nueva.
  - **Empate del modelo de T9** (`c9a0751`): `TestEVIS056_PropiedadNingunaConfirmadaSePierde`
    fallaba ~1 de 20,000 (desde `191b315`). Caso mínimo de rapid: 10
    escritores en cero, el 8 con COMMIT que aterriza a los 3N, reestampa y
    regreso en cero → original y reestampa visibles en el mismo instante y
    `filaEn` (`marca_segura_test.go`) se quedaba con la original (estampa
    0, bajo el cursor). **Defecto del modelo, no de producción:** la
    reestampa real es otra transacción que empieza cuando el COMMIT ya
    regresó y confirma después, así que la versión visible es la
    reestampada. El modelo desempata ahora como producción (gana la escrita
    después). Congelado como
    `TestEVIS070_ModeloEmpateLaReestampaGanaComoEnProduccion` (roja antes del
    arreglo: "0008" no visto); 100,000 casos de rapid verdes después.
  - **`TestE2E_EVIS013_CommitTardioSeEntrega`** (`4d9c92f`): el mismo reloj de
    barrera de `bb49682` para escritor y lector; T1 queda inactiva N/4 de ese
    reloj y la marca deja pasar a T2 solo cuando la prueba avanza N + 1 s.
    La versión anterior con 2.5 s de carga simulada → roja (`expected: 1,
    actual: 2`); la nueva con la misma carga → verde.
  - `-race -count=200` de las pruebas cambiadas (I10, semilla 341, empate del
    modelo, la propiedad de T9, las dos de E-VIS-013 con base): **todas
    verdes**. Suite en `4d9c92f` con `go clean -testcache`: lint 0, `-race
    -short` verde, integración 3 veces → **1,094 PASS, 2 SKIP, 1 FAIL** (la
    roja previa de las 200,000 filas); residuo 0.
- **Exploración con rapid:** `-rapid.checks=20000 -rapid.steps=200` dos veces
  (2026-10-19): la primera encontró la semilla de rapid de arriba; la segunda,
  con el verificador corregido, **20,000 casos verdes** (1,614 s).
- **Suite (2026-10-19, `623d908`, `go clean -testcache`):** `golangci-lint
  run ./...` → 0 issues; `go test -race -short ./...` sin base → verde;
  `go test -race -p 1 -count=1 -timeout 1800s ./internal/visitas/...
  ./cmd/api/` contra una desechable propia (contenedor
  `msp-vis-p2-t12-desechable`, Firebird 5.0.3, puerto 3093, base
  `T12-DESECHABLE.FDB` restaurada de `msp-test-db.fbk.gz` + migraciones 47,
  50, 52-65, 67, 68; `VISITAS_FB_DESECHABLE=1`; control positivo antes de cada
  corrida: `MSP_VISITAS.UPDATED_AT` existe y `MON$DATABASE_NAME` es la
  desechable), 3 veces → **1,087 PASS, 2 SKIP, 1 FAIL** en cada una; la roja es
  la previa de siempre (`TestE2E_VisitasImagenes_TablaExisteYNoTocoLasVisitasLegacy`,
  exige > 200,000 filas). Residuo `ZONA_CLIENTE_ID >= 900000` → 0.
  **Trampa medida:** la primera tanda dio 6 rojas porque la imagen
  `firebirdsql/firebird:5.0.3` trae `WireCrypt = Required` y las pruebas con
  intermediario TCP (`CommitLento…`, `EVIS030_…`, `T19R2_…`) apagan el cifrado
  ("Incompatible wire encryption levels"); con `WireCrypt = Enabled` en el
  `firebird.conf` de la desechable (como dice
  `docs/base-de-datos-de-pruebas.md`) verdes las 3 corridas.
- **Suite tras la compuerta después de T12 (2026-10-19, `6890fe8`, misma
  desechable recreada con `WireCrypt = Enabled`, `go clean -testcache`):**
  lint 0 issues; `-race -short ./...` verde; integración 3 veces → **1,091
  PASS, 2 SKIP, 1 FAIL** (la roja previa de las 200,000 filas). Una corrida
  intermedia en `bb49682` dio 13 rojas: todas por UN reporte de `-race` —
  `TestEVIS056_ReestampaFallidaSeAvisaYLaEscrituraNoFalla` leía el log
  mientras el reintento de fondo nuevo escribía en él. Reproducido 2 de 200
  con `-count=200 -race`; con la espera de los reintentos antes de leer
  (`6890fe8`), 0 de 200. Residuo `ZONA_CLIENTE_ID >= 900000` → 0.
- **Cobertura** (`scripts/go-cover-gate.sh` con la desechable): `domain`
  100 %, `app` 97.0 %, `visitashttp` 84.3 %, `visitasfb` 82.3 %, el resto
  100 %; todos sobre su piso. La compuerta sale 1 por la roja previa de
  `visitasfb` (la prueba de las 200,000 filas), no por un piso.
- **Lo que NO está verificado:** Room real y el worker del teléfono (T19);
  dos procesos del API (E-VIS-062, sigue SUPUESTO uno solo); el salto de reloj
  a mitad de una transacción dentro de la simulación; la reestampa cuyo
  propio COMMIT tarda más de N (fuera del modelo; E-VIS-056 la deja al
  inventario).
- **Lo usa:** P2 Tareas 16, 18, 19, 22, 23 y 24.

---

### E-VIS-039 · Las migraciones 000067 y 000068 no ponen lógica en la base, y el relleno de `UPDATED_AT` va en tandas sin huecos (P2 Tarea 6)

- **Nivel:** MEDIDO (copia desechable; dev en la adenda del 2026-10-18) · **Estado:** VIGENTE
- **Leído:** spec §5.1, §5.1.2, §5.4.5 y §11; plan P2 Tarea 6. El plan las
  llamaba 000066/000067; 000066 lo tomó `feat/desempeno-pulido-2`
  (`git ls-tree` en todas las ramas, 2026-10-18), así que van en 000067
  (siete columnas nullable más `IDX_MSP_VISITAS_ZONA_UPD`) y 000068 (filas
  `visitas`/`tareas` de `MSP_CFG_SYNC_EPOCH`, zona 0, epoch 0, `UPDATED_AT`
  literal). `PROMESA_FECHA` y `CITA_FECHA` son `DATE` por E-VIS-014.
- **Medido por el autor (2026-10-18, contenedor nuevo
  `firebirdsql/firebird:5.0.4`, aparte de `mueblera-firebird`):** base
  restaurada del artefacto de pruebas local (`msp-test-db.fbk.gz` del 31-jul).
  El artefacto trae las migraciones 000001–000046 más la 000051 (corrección del
  revisor; el autor solo leyó `MAX(ID) = 51` y lo tomó por «hasta 000051»).
  Antes se aplicaron 000052–000065, **sin** 000047–000050 (000066 no está en
  esta rama). Faltar la 000050 (garantías) es la causa probable de la falla
  parcial de la 000057 en esta corrida; con 000047–000066 aplicadas el revisor
  no tuvo errores. Sin las previas la 000068 falla (`MSP_CFG_SYNC_EPOCH` nace
  en 000055) y, como isql corre sin `-bail`, aun así queda registrada en
  `MSP_MIGRATIONS`.
  - up → down → up sin errores; el catálogo tras el down es idéntico al de
    antes del up (`diff` vacío).
  - Tras el up, en `RDB$RELATION_FIELDS`/`RDB$FIELDS`: las siete columnas con
    `NULL_FLAG` 0 y `DEFAULT_SOURCE` nulo; tipos 8, 12, 16, 12, 14 (ASCII),
    35, 14 (ASCII). En `RDB$INDICES`: `IDX_MSP_VISITAS_ZONA_UPD` (ZONA_CLIENTE_ID,
    UPDATED_AT, ID), activo. Triggers de usuario 0, CHECK 0. Filas de `pagos` y
    `ventas` sin cambio.
  - Relleno, con 5 filas sintéticas: llena las 2 que están en rango; deja
    intactas la del día siguiente, la de julio y la que ya traía
    `UPDATED_AT`. La segunda corrida afecta 0 filas; `ATORADAS 0` en cada
    tanda. PLAN del UPDATE: `INDEX (IDX_MSP_VISITAS)`; PLAN del cursor
    (literal): `ORDER IDX_MSP_VISITAS_ZONA_UPD`.
- **Medido por el revisor independiente (2026-10-18, informado por el
  coordinador):** con 000047–000066 aplicadas antes, up/down/up limpio, y la
  fila de control `pagos` de la zona 7 sobrevivió up/down/up; 186 tandas con
  `ATORADAS 0`; `--conteo` bajo `READ ONLY`, con su control (25006);
  6 mutaciones de las migraciones más 1 de un `.go` que borra `MSP_VISITAS`,
  todas rojas; 4 mutaciones del script del relleno, todas rojas.
- **Control positivo:** las consultas al catálogo ven lo que buscan. La tabla
  heredada trae `DEFAULT ''` en `COBRADOR` (sale CON_DEFAULT) y el trigger de
  sistema `CHECK_1123` (`RDB$SYSTEM_FLAG` 4, cuenta en TRIGGERS_TODOS); una
  tabla de control con DEFAULT, CHECK y trigger de usuario los muestra todos
  (CON_DEFAULT, 1 de usuario, CHECKS 1), y después se borró.
- **Pruebas que lo guardan:**
  - `TestMigracion000067_EVIS039_*` y `TestMigracion000068_EVIS039_*` (forma
    de up y down, sin DEFAULT, trigger, CHECK, procedimiento ni columna de
    estado);
  - `TestNingunaRutaBorraVisitas_EVIS039` (spec §5.4.7);
  - `TestRellenoScript_EVIS039_*`: solo `UPDATE MSP_VISITAS SET UPDATED_AT = FECHA`,
    `--conteo` solo con SELECT bajo READ ONLY, tandas sin huecos ni solapes,
    argumentos fuera de regla rechazados.
  - **Modelo de amenaza del guion** `scripts/visitas-p2-aplicar-dev.sh`
    (decisión del coordinador, 2026-10-18): el **error accidental**, no un
    atacante local. Cubre un `.env`, un entorno o un contexto de docker que
    quedaron apuntando a otro lado; no cubre a quien puede escribir en el
    repositorio, en el `PATH` o en el propio guion, porque ese puede cambiar
    el guion mismo. Defensas en `HEAD`: contenedor y base fijos y `readonly`;
    el `.env` no se ejecuta (se valida y se leen con grep `FB_USER` y
    `FB_PASSWORD`), tiene que ser `$RAIZ/.env` regular y no enlace (`realpath`
    del archivo), cada renglón es comentario, vacío o `CLAVE=valor` sin `$`,
    `` ` `` ni `\`, y solo se aceptan las claves de la lista blanca
    `CLAVES_ENV` del guion (las de `.env.example` más `PG_*` y las llaves de
    LLM que trae el `.env` de dev: sin eso el guion rechazaría el `.env` real);
    `make` y `docker` van por ruta absoluta con `env -i`, `PATH` mínimo,
    `HOME` y `DOCKER_CONFIG` en un directorio temporal vacío y
    `DOCKER_CONTEXT=default`, sin `DOCKER_HOST`, `MAKEFILES`, `MAKEFLAGS` ni
    `GNUMAKEFLAGS`; antes del snapshot se verifica que `docker context show`
    dé `default`, que ese contexto apunte a un socket `unix://` y que
    `docker inspect mueblera-firebird` dé `/mueblera-firebird true`.
  - MEDIDO (2026-10-18, solo lectura, Mac del dueño): el contexto activo es
    `desktop-linux`, pero `default` (`unix:///var/run/docker.sock`, enlace a
    `~/.docker/run/docker.sock`) llega al mismo daemon: `docker inspect` de
    `mueblera-firebird` da el mismo id con los dos contextos y también con
    `env -i … DOCKER_CONTEXT=default DOCKER_CONFIG=<vacío>`. Forzar `default`
    no rompe el guion en esta máquina.
  - `TestAplicarDev_EVIS039_*` (estado en `HEAD`): cada corrida arma un
    repositorio temporal con una copia del guion, del generador, de la
    consulta de catálogo y un `.env` propio, y pone `docker` y `make` falsos
    al frente del `PATH`; no toca nada real. Lo que cubren, y nada más:
    - orden identidad → snapshot → migraciones → conteo → relleno →
      catálogo; sin la palabra `detenido` (ni `--ya-detuve-api`) no hay
      ninguna llamada;
    - alto antes del snapshot si el contexto no es `default`, si su endpoint
      no es `unix://`, si el contenedor es otro o está detenido, o si ya existe
      un snapshot con el mismo nombre (este, sin ninguna llamada);
    - alto si falla el snapshot o falta su archivo; ante un SQLSTATE o un
      código distinto de 0 en las migraciones, con la restauración `cd <raíz>
      && env -u MAKEFILES -u MAKEFLAGS -u GNUMAKEFLAGS make fb-restore
      NAME=antes-000067 …`; ante una tanda (o un día, con 24 h) de más de
      10,000 filas; ante un SQLSTATE en el conteo o el relleno; ante una
      tanda atorada o sin tandas;
    - con `--horas` < 24, el conteo que se manda agrupa por
      `EXTRACT(HOUR FROM FECHA) / horas`;
    - sin llamada ninguna y con ALTO: `FB_DATABASE` o `FB_CONTAINER`
      distintos en el entorno; `FB_DATABASE` con `:` aun con
      `MSP_GUION_PRUEBA=1`; un `.env` con otro `FB_DATABASE`, con
      `FB_CONTAINER`, `PATH`, `HOME`, una clave desconocida, un renglón
      `override …` o `$(shell …)` (y el archivo que ese `$(shell)` crearía no
      aparece: el `.env` no se ejecuta); sin `.env`; y los desvíos que el
      revisor midió con falsos: (1) `.env` con `prueba=1` o
      `MSP_GUION_PRUEBA=1`, (3) `.env` enlazado a un archivo de fuera y
      (4) `.env` con `DOCKER_HOST` o `DOCKER_CONTEXT` (el Makefile hace
      `include .env` y `export`, `Makefile:48-50`);
    - desvío (2), `MAKEFILES`/`MAKEFLAGS`/`GNUMAKEFLAGS` en el entorno: el
      `make` falso no recibe ninguno (ni `FB_DATABASE` ni `FB_SNAPSHOTS_DIR`)
      y todas las llamadas van a lo fijo;
    - desvío (5), `HOME` con un `.docker/config.json` de `currentContext`
      ajeno, más `DOCKER_HOST`, `DOCKER_CONTEXT` y `DOCKER_CONFIG` en el
      entorno: `docker` y `make` falsos reciben `DOCKER_CONTEXT=default`, sin
      `DOCKER_HOST`, y `HOME` igual a `DOCKER_CONFIG`, un directorio que no es
      el ajeno y que docker ve vacío;
    - las credenciales de isql salen del `.env` leído con grep (sin comillas);
    - controles positivos: sin desvío corre completo contra lo fijo; con
      `MSP_GUION_PRUEBA=1` acepta un contenedor propio.
    No cubren: `make` y `docker` reales (si `make` real o el `include .env`
    se comportaran distinto de lo que asume el patrón de renglones, o si
    alguna clave de la lista blanca afectara a docker por una vía que no
    conocemos), a un atacante local (fuera del modelo), ni la base de dev.
  - **Corrección (2026-10-18, REFUTADO):** la versión de esta entrada de
    `2f32c70` decía que, sin la bandera, «un valor distinto en el entorno o en
    el `.env` detiene antes de cualquier llamada». Era falso: el revisor
    midió con falsos que un `.env` con `prueba=1` encendía el modo de prueba,
    que `MAKEFILES` con override le ganaba a la línea de comandos de make y
    que un `.env` enlazado afuera pasaba la revisión; y sobre `840638e`, que
    `DOCKER_HOST`/`DOCKER_CONTEXT` en el `.env` y el `HOME` del entorno
    llevaban docker a otro daemon. Lo que vale hoy es la lista de arriba.
  - Rojo al revertir, sobre el guion de `HEAD` (16 mutaciones, todas
    rojas): quitar la lista blanca (desvío 4); volver a `HOME` del usuario sin
    variables de docker (desvío 5), y por separado quitar `DOCKER_CONTEXT`,
    usar el `HOME` del usuario, quitar `DOCKER_CONFIG` o quitar `env -i` de
    docker; quitar cada chequeo de identidad (contexto, socket, contenedor) y
    mover la identidad después del snapshot; volver a ejecutar el `.env` con
    una bandera mutable (desvío 1); quitar `unset` y `env -i` de make
    (desvío 2); quitar el rechazo de enlace y la comparación con `realpath`
    (desvío 3); aceptar el snapshot viejo; quitar el `cd` de la restauración;
    quitar el rechazo de `:`. Siguen verdes por defensa doble, no por hueco de
    la prueba: quitar solo el `unset` (lo tapa `env -i`) y quitar solo la
    exigencia de que exista el `.env` (lo tapa la comparación con
    `realpath`), medidos en `840638e`.
  - Conteo por tanda MEDIDO (2026-10-18, Firebird 5.0.4 desechable con base
    vacía y una tabla de 6 filas sintéticas; contenedor borrado después): con
    8 h, 07:59:59 cae en la tanda 0 y 08:00:00 en la 1; con 12 h y por día los
    totales coinciden con las filas sembradas y la fila con `UPDATED_AT` no
    cuenta.
  - Rojo al revertir: 10 mutaciones de las migraciones, un `.go` con
    `DELETE FROM MSP_VISITAS` y 9 mutaciones del script, todas rojas.
- **Condición de uso del relleno:** `UPDATED_AT = FECHA` solo es seguro antes
  de que algún teléfono tenga cursor de visitas (paso 7 de §11). Se corre en
  el paso 4 y otra vez después del 5 y antes del 7. Rompe §5.4.4-2 a
  propósito: es un relleno de dato que pide §5.1.2.
- **Sin medir:** dev (FB 4.0.2) y producción (FB 5.0.3, nombres de índice
  distintos); el volumen real por día; el PLAN con `FECHA >= ?` como
  parámetro, que depende de E-VIS-015; que `ATORADAS` llegue a contar una
  sentencia atorada (sin control positivo).
- **Adenda 2026-10-18 · MEDIDO en dev (`mueblera-firebird`, Firebird
  4.0.2.2816, `/firebird/data/MUEBLERA.FDB`), con autorización del dueño:**
  aplicadas 000067 y 000068 con `scripts/visitas-p2-aplicar-dev.sh
  --ya-detuve-api` desde `feat/visitas-p2-aplicar-dev` (`b4d861a`: t06 más el
  merge de `main` `2fdc4b2`, Makefile con `isql -bail` y `fb-restore` que exige
  `NAME`). Corrida 19:49:09–19:52:53 CST, `msp-api-dev` detenido durante ella.
  - Antes, en solo lectura: `MON$ATTACHMENTS` solo con `Cache Writer`,
    `Garbage Collector` y cinco conexiones `SYSDBA` de `msp-api-dev`
    (172.19.0.3, `/app/tmp/api`); ningún `go test` contra dev (uno ajeno
    apuntaba a 192.0.2.1 y terminó solo). Pendientes según `MSP_MIGRATIONS`:
    solo 67 y 68.
  - Guion, salida 0: snapshot único `antes-visitas-p2-000067-000068.fbk`
    (2.4 GB, en `<checkout principal>/data/firebird-snapshots`, no existía
    antes); `fb-migrate-up` aplicó 67 y 68, sin `SQLSTATE` en toda la salida;
    conteo por día en la ventana 2026-07-18 a 2026-10-18: 1, 6, 1, 2, 1, 2
    (13 filas, máximo 6 por tanda); 93 tandas de 24 h, todas `ATORADAS 0`;
    catálogo con las siete columnas nullable `sin_default`, tipos 8, 12, 16,
    12, 14 (CSET 2), 35, 14 (CSET 2), `IDX_MSP_VISITAS_ZONA_UPD` activo
    (ZONA_CLIENTE_ID, UPDATED_AT, ID), `TRIGGERS_DE_USUARIO 0`, `CHECKS 0`.
  - Después, en solo lectura (19:53:41): 7 columnas nuevas en
    `RDB$RELATION_FIELDS`; el índice existe; `MSP_MIGRATIONS` tiene 67 y 68;
    de 226,759 filas, 0 con valor en las seis columnas nuevas que no son
    `UPDATED_AT`; dentro de la ventana 13 filas, 13 con `UPDATED_AT = FECHA`,
    0 nulas, 0 distintas; fuera de ella 226,746 filas, todas con `UPDATED_AT`
    nulo. `MSP_CFG_SYNC_EPOCH`: `visitas` y `tareas` con zona 0, epoch 0,
    `2026-10-18 00:00:00`; `pagos` 0/3/2026-08-15, `ventas` 0/3/2026-08-15,
    21550/1/2026-08-20 y 21563/2/2026-08-21 12:00, idénticas a la lectura de
    antes.
  - Controles: `SELECT COLUMNA_QUE_NO_EXISTE FROM MSP_VISITAS` da
    `SQLSTATE 42S22`, código -206; el conteo de la ventana (13) coincide con la
    suma del conteo previo al relleno.
  - `msp-api-dev` levantado al final: `/readyz` 200
    (`{"status":"ok","probes":{"firebird":"ok"}}`), `/healthz` 200.
  - Sin medir: que el binario de `msp-api-dev` (sin el código de P2) siga
    insertando visitas con `UPDATED_AT` nulo; hay que volver a correr el
    relleno antes del paso 7, como dice la condición de uso.
- **Lo usa:** P2 Tareas 7, 9, 10 y 11; paso 4 de §11.

---

### E-VIS-090 · La migración 000069 crea `MSP_TAREAS_VISITA` sin lógica en la base y sin columna de estado (P3 Tarea 2)

- **Nivel:** MEDIDO la forma del archivo (2026-10-19, prueba sin base) y el up aplicado en dev (2026-10-20, adenda abajo); el down en Firebird **no** se midió · **Estado:** VIGENTE
- **Leído:** spec §6.1 y §6.3; plan P3 Tarea 2. El plan la llamaba 000068;
  P2 tomó 000067 y 000068, así que va en 000069 (decisión del coordinador).
  `FECHA` es `DATE` por E-VIS-014, igual que `PROMESA_FECHA`/`CITA_FECHA`.
- **Medido (2026-10-19, Mac del autor, sin base):** la prueba de forma acepta
  el up y el down; cuatro mutaciones del up la ponen roja: `FECHA TIMESTAMP`,
  columna `ESTADO`, `DEFAULT CURRENT_TIMESTAMP` en `CREATED_AT` y quitar
  `IDX_MSP_TAREAS_VENTA`.
- **Sin verificar:** down → up en Firebird y que la FK a la misma tabla no
  estorbe al `DROP TABLE` del down (el up ya se aplicó en dev, ver adenda).
- **Pruebas que lo guardan:** `TestMigracion000069_EVIS090_*` y
  `TestMigracionesDeVisitas_EVIS039_EVIS090_SinLogicaEnLaBase`.
- **Adenda — aplicada en dev 2026-10-20 (MEDIDO, dev, autorizada por el dueño
  sólo para la 000069; producción no se tocó):** reloj del Mac 2026-10-19
  23:46:15 CST = 2026-10-20 05:46 UTC (el `APPLIED_AT` de la base es UTC).
  - Respaldo previo: `make fb-snapshot NAME=antes-visitas-p3-000069` (Makefile
    de main `2fdc4b2`, con `-bail`) →
    `data/firebird-snapshots/antes-visitas-p3-000069.fbk`, 2.4G
    (2,622,756,864 bytes escritos por gbak).
  - Antes (sólo lectura): `MAX(ID)` de `MSP_MIGRATIONS` = 68; IDs ≥ 60:
    60…68 sin huecos; `MSP_TAREAS_VISITA` no existía (0 en `RDB$RELATIONS`);
    `RDB$RELATIONS` 645, `RDB$TRIGGERS` 1917, `RDB$INDICES` 1953; en
    `MON$ATTACHMENTS` 5 conexiones ociosas de `/app/tmp/api` (msp-api-dev).
    No se detuvo msp-api-dev: crear una tabla nueva no bloquea objetos
    existentes, y el DDL entró sin error.
  - Aplicada SÓLO la 000069 con isql directo (no `make fb-migrate-up`):
    `docker exec -i mueblera-firebird /usr/local/firebird/bin/isql -bail -u SYSDBA -p masterkey -ch UTF8 /firebird/data/MUEBLERA.FDB < migrations-firebird/000069_create_msp_tareas_visita.up.sql`
    → exit 0. `curl localhost:3001/readyz` → 200 después.
  - Después (sólo lectura), cada ausencia con su control positivo:
    - `COUNT(*)` de `MSP_TAREAS_VISITA` = 0.
    - 14 columnas en el orden del archivo: `ID`, `REEMPLAZA_A`, `CREATED_BY`,
      `UPDATED_BY`, `CANCELADA_BY` tipo 14 (CHAR) largo 36 charset 2 (ASCII);
      `HORA` CHAR(5) ASCII; `NOTA` tipo 37 (VARCHAR) 500 caracteres charset 4
      (UTF8); `VENTA_ID`, `CLIENTE_ID`, `ZONA_CLIENTE_ID` tipo 8 (INTEGER);
      `FECHA` tipo 12 (DATE); `CREATED_AT`, `UPDATED_AT`, `CANCELADA_AT`
      tipo 35 (TIMESTAMP). NOT NULL en `ID`, `VENTA_ID`, `CLIENTE_ID`,
      `ZONA_CLIENTE_ID`, `FECHA`, `CREATED_AT`, `CREATED_BY`, `UPDATED_AT`,
      `UPDATED_BY`; el resto anulable.
    - DEFAULT (`RDB$DEFAULT_SOURCE/VALUE` en `RDB$RELATION_FIELDS` y en
      `RDB$FIELDS`): 0 en la tabla; control, la misma condición en toda la
      base da 1913 (p. ej. `ATRIBUTOS.VALOR_MINIMO`).
    - Triggers sobre la tabla: 0; control, la misma consulta halla 11 en
      `DOCTOS_CC`.
    - CHECK en `RDB$RELATION_CONSTRAINTS`: 0 en la tabla; control, 287 en la
      base (p. ej. `ATRIBUTOS`). Restricciones de la tabla: la PK, la FK
      `FK_MSP_TAREAS_VISITA_REEMPLAZA` y 9 NOT NULL.
    - `MSP_MIGRATIONS`: fila 69 `000069_create_msp_tareas_visita`,
      `APPLIED_AT` 2026-10-20 05:46:16.
    - Conteos: `RDB$RELATIONS` 645→646 (+1), `RDB$TRIGGERS` 1917→1917 (+0),
      `RDB$INDICES` 1953→1957 (+4: PK, FK, `IDX_MSP_TAREAS_ZONA_UPD`,
      `IDX_MSP_TAREAS_VENTA`).
  - Sigue sin verificar: el down en Firebird (no estaba autorizado).

### E-VIS-091 · El estado de la tarea de oficina se deriva con una sola regla y 20 casos compartidos (P3 Tarea 3)

- **Nivel:** MEDIDO (2026-10-19, pruebas en la Mac del autor, sin base) · **Estado:** VIGENTE
- **Leído:** spec §6.3, §5.3.1 (alcance, DA-6), DA-7, DA-11; plan P3 Tarea 3.
  Decisión del dueño (coordinador, 2026-10-19): una visita anterior a la
  asignación no la atiende (instante **>** `CreatedAt`).
- **La regla** (`internal/visitas/domain/derivar_tareas.go`): cancelada →
  atendida (pago no rechazado a la venta o visita aplicable con instante >
  `CreatedAt`; pago sin hora si su fecha civil ≥ la de `CreatedAt`; se informa
  el primero con su cobrador en `Por`, pago sin hora ordenado al inicio de
  su día, empate → menor id)
  → no_atendida (hoy − fecha > 14) → pendiente. El alcance es la misma función
  de P2 (`indexarVisitasCompromiso(...).aplicables`), no una copia.
- **Medido:** casos `057`–`074` de `testdata/compromisos/` (los 031–045 del
  plan ya estaban ocupados por P2). Nueve reversiones, cada una roja en el caso
  que la guarda: quitar «cancelada gana» (062, 068); visita `>=` en vez de `>`
  (072); pago sin hora `>` en vez de `>=` (065); no_atendida `>= 14` (064);
  informar la última (067); empate por mayor id (071); contar rechazados (066);
  ignorar el alcance (061); ignorar el cliente de la cuenta (060). Las dos
  últimas también ponen roja la propiedad contra el oráculo.
- **Corrección tras la revisión (2026-10-19):** `AtendidaPor.Por` (cobrador_id)
  sale de `CobradorID *int`, campo opcional nuevo de `VisitaCompromiso` y
  `PagoCompromiso` que `DerivarCompromisos` no usa (casos 001–056 sin cambio).
  Regla decidida para el orden: un pago sin hora se ordena al **inicio** de su
  día civil (la convención «sin hora» de la cita, §5.3.2; DA-7 lo cuenta para
  todo el día), así que gana a una visita del mismo día (caso 076). El día de
  la asignación es el civil en la zona del negocio (caso 075, asignación a las
  23:30 locales). Reversiones medidas, rojas 3 de 3 corridas cada una: día de
  la asignación en UTC (075), pago sin hora al final del día (076), `Por` de la
  visita vacío (060, 067, 070, 071).
- **Formato nuevo de los casos (para Kotlin, plan P3 Tarea 11):** dos claves
  opcionales que van juntas, `tareas: [{id, venta_id, fecha, hora,
  created_at, cancelada_at}]` y `esperado_tareas: [{id, estado, atendida_por:
  {tipo, id, por, instante, fecha} | null}]`. En un caso con tareas, cada
  visita lleva `cobrador_id` y cada pago `id` y `cobrador_id` (el valor puede
  ser null); en los demás, `cobrador_id` no va y el `id` del pago es
  opcional. `atendida_por` va solo y siempre con
  `atendida`; `instante` es null para un pago sin hora. El `VERSION` cambió:
  la copia de msp-app-kt queda desfasada hasta la Tarea 11.
- **Sin verificar:** la paridad con Kotlin (no existe `Tareas.kt` todavía).
- **Pruebas que lo guardan:** `TestCasosCompromisos_CadaTareaContraLaDerivacion_EVIS091`,
  `TestCasosCompromisos_CoberturaMinimaDeTareas_EVIS091`,
  `TestCasosCompromisos_ParserEstrictoDeTareas_EVIS091`,
  `TestDerivarEstadoTarea_Propiedad_*_EVIS091`, `tarea_test.go`.

### E-VIS-092 · El repositorio de tareas guarda, lee y cancela una sola vez, con los instantes del reloj leído dentro de la transacción (P3 Tarea 4)

- **Nivel:** MEDIDO (2026-10-20, Mac del autor; base desechable FB 5.0.4
  `msp-vis-p3-t4-desechable:3094` restaurada del artefacto anonimizado de
  `scripts/make-test-db.sh` del 2026-08-17 + migraciones 57–69; y en dev,
  con la 000069 ya aplicada, solo las pruebas que se revierten) · **Estado:** VIGENTE
- **Leído:** plan P3 Tarea 4; spec §6.1, §6.2, §5.4.4; E-VIS-014.
- **Medido:** `Insertar` estampa `CREATED_AT` y `UPDATED_AT` con el reloj del
  repositorio leído dentro de la transacción (no los instantes de la
  entidad); la fecha civil `DATE` vuelve igual en 2026-12-31 y 2027-01-01;
  `HORA`, `NOTA` con acentos y `REEMPLAZA_A` vuelven iguales. Mismo id →
  `outbound.ErrTareaYaExiste`; `REEMPLAZA_A` inexistente →
  `ErrTareaReemplazaInexistente` (la FK); id inexistente →
  `ErrTareaNoEncontrada`. `Cancelar` dos veces: `true` y luego `false`, sin
  mover `CANCELADA_AT/BY` ni `UPDATED_AT`. `VentaParaTarea` lee cliente y zona
  de `MSP_SALDOS_VENTAS` por `DOCTO_CC_ID` (solo `SELECT`). `ListarPorZona` es
  el predicado sin marca, con canceladas.
- **Rojo al revertir (medido en la desechable):** quitar
  `AND CANCELADA_AT IS NULL` → `CancelarDosVeces` rojo; ligar `CREATED_AT`
  desde la entidad → `InsertarYBuscar` rojo.
- **Sin verificar:** una venta con `ZONA_CLIENTE_ID` nulo en
  `MSP_SALDOS_VENTAS` (devuelve zona 0 y el dominio la rechaza: LEÍDO, no
  medido); una venta con `CARGO_CANCELADO = 'S'` sí se devuelve (el plan no
  dice si debe poder asignarse).
- **Pruebas que lo guardan:** `TestE2E_TareasRepo_*_EVIS092`
  (`tareas_repo_e2e_test.go`).

### E-VIS-093 · La bajada de tareas entrega el mismo conjunto por los cuatro canales, y la nota de la tarea viaja completa (P3 Tarea 4)

- **Nivel:** MEDIDO (2026-10-20, base desechable anonimizada, ver E-VIS-092) · **Estado:** VIGENTE
- **Leído:** plan P3 Tarea 4; spec §5.4.2, §5.4.6 (I4), §6.2;
  COBRANZA-SYNC.md §2 y §4.
- **Forma:** un solo `WHERE`, `whereBajadaTareas` (`predicado.go`):
  `t.ZONA_CLIENTE_ID = ? AND t.FECHA >= ? AND t.UPDATED_AT <= ?`. `FECHA` es
  `DATE` civil, así que `desde` se liga como el día civil del negocio
  (`YYYY-MM-DD`), nunca por `ToWallClock`. La ventana es la misma V de
  visitas (hueco del spec §6.2, elegida por simetría). Las canceladas viajan
  (la cancelación es un cambio con `UPDATED_AT` nuevo; no hay lápidas). Sin
  `JOIN`.
- **Medido:** 7 tareas de la zona con la MISMA estampa (empates que cruzan
  páginas de 2), 2 de ellas canceladas, + 2 con `FECHA < desde`, 2 de otra
  zona y 2 sobre la marca: sync, ids y by-ids (pidiendo las 13) dan
  exactamente las 7, y el digest las mismas con el mismo `UPDATED_AT`.
- **Decisión del dueño (2026-10-20, opción a):** la nota de la TAREA viaja a
  los teléfonos de la zona, hasta 500 caracteres. Medido: una nota de 500
  codepoints con multibyte de 2, 3 y 4 bytes llega completa e igual por el
  sync y por by-ids, y su id por ids; la de 501 la rechaza el dominio
  (`TestNuevaTarea_Rechazos`, caso "nota 501"). La guarda E-VIS-066 (la nota
  de la VISITA nunca viaja) sigue intacta; su alcance se limitó a visitas:
  `tareas_repo.go` queda fuera del escaneo de `NOTA` y, a cambio, no puede
  nombrar `MSP_VISITAS` (fuera de comentarios).
- **Rojo al revertir (medido):** quitar la marca de `whereBajadaTareas` →
  paridad roja; by-ids sin el `WHERE` de la bajada → paridad roja; cursor sin
  desempate por `ID` → paridad roja; `NOTA` como `CAST(NULL …)` → la de 500
  roja; `desde` por `ToWallClock` → `TestPredicadoTareasZona_Fragmento` rojo.
- **Sin verificar:** el hash del digest (lo calcula la capa app, Tarea 5) y el
  `sync_epoch` de `tareas` (Tarea 5).
- **Pruebas que lo guardan:** `TestE2E_ParidadCanales_Tareas_EVIS093`,
  `TestE2E_NotaDeTarea500ViajaCompleta_EVIS093`,
  `TestPredicadoTareasZona_Fragmento_EVIS093`,
  `TestPredicadoTareas_LoUsanLosCuatroCanales_EVIS093`,
  `TestBajadaNuncaLeeNota_EVIS066`, `TestPredicado_SinInnerJoin`.
- **En dev, sin confirmar (2026-10-20, rama `feat/visitas-p3-cov`):**
  `TestE2E_BajadaTareas_CuatroCanalesEnDev_EVIS093` repite la paridad dentro
  de `WithTestTransaction` (los canales leen con la transacción del ctx): 7
  esperadas con empate, 2 canceladas que viajan, 6 fuera; by-ids con 150
  desconocidas cruza dos lotes; has_more exacto. Rojo medido con by-ids en un
  solo lote y con `len(out) >= limit` en `IDsTareasZona`. No reemplaza a la
  de la desechable: el commit tardío solo lo mide aquella.

### E-VIS-094 · El commit tardío de una tarea se entrega por el sync, y sin la marca se pierde (P3 Tarea 4)

- **Nivel:** MEDIDO (2026-10-20, base desechable anonimizada, ver E-VIS-092;
  10 corridas seguidas verdes) · **Estado:** VIGENTE
- **Leído:** spec §5.4.4; E-VIS-013, E-VIS-056, E-VIS-061. La compuerta antes
  de P3 encontró que E-VIS-013 solo se había medido contra la base
  prohibida: de paso, `TestE2E_EVIS013_CommitTardioSeEntrega` y su control
  positivo también pasaron en esta desechable anonimizada (2026-10-20).
- **Medido:** con dos conexiones y un reloj de barrera compartido, T1 estampa
  e inserta una tarea y queda inactiva; T2 inserta y confirma. Con la marca,
  el sync no entrega T2 hasta t2 + N, T1 confirma con t1 < t2 y el sync
  entrega las dos; digest, ids y by-ids coinciden. **Control positivo** (la
  misma secuencia con `upper = ahora`): el sync entrega T2 al instante, su
  cursor pasa t1 y T1 no se entrega nunca; el inventario sí la ve. Con el
  reloj real y T1 inactiva más de N, la autocomprobación de la escritura
  (E-VIS-056) revierte y reintenta la TAREA con estampa nueva y el sync la
  entrega: las escrituras de `MSP_TAREAS_VISITA` van por la misma
  transacción guardada que las visitas (`registroEstampas` anota también las
  tareas; la reestampa tras un COMMIT tardío es `reestamparTareasSQL`).
- **Rojo al revertir (medido):** quitar la marca → `CommitTardioSeEntrega`
  rojo; no anotar las tareas en el registro →
  `InactivaMasDeNSeReintentaYSeEntrega` rojo.
- **Sin verificar:** la reestampa de una tarea tras un COMMIT lento (regla 3)
  hace un solo intento, sin los reintentos en segundo plano de visitas
  (E-VIS-070); si falla, queda al inventario. No se midió con un COMMIT
  retenido en el cable.
- **Pruebas que lo guardan:** `TestE2E_SyncTareas_CommitTardioSeEntrega_EVIS094`,
  `TestE2E_SyncTareas_ControlPositivo_SinMarcaSePierde_EVIS094`,
  `TestE2E_SyncTareas_InactivaMasDeNSeReintentaYSeEntrega_EVIS094`.

### E-VIS-095 · La estampa de una tarea se lee tras la lectura trivial, se reestampa tras un COMMIT tardío y nunca retrocede (revisión de la Tarea 4)

- **Nivel:** MEDIDO (2026-10-20, Mac del autor; base desechable FB 5.0.4
  `msp-vis-p3-t4fix-desechable:3095` del artefacto anonimizado + migraciones
  57–69; las dos pruebas que se revierten también en dev) · **Estado:** VIGENTE
- **Origen:** la revisión de la Tarea 4 dejó vivos tres mutantes de la
  escritura de tareas: (1) la reestampa sin `UPDATED_AT <` en su condición;
  (2) el reloj leído ANTES de la lectura trivial; (3) sin reestampa tras un
  COMMIT tardío.
- **Hallazgo medido:** el driver abre la transacción en el servidor ya en el
  BEGIN (al leer el reloj, con el mutante 2, la transacción ya aparece en
  `MON$TRANSACTIONS`). Mirar solo si existe —como hace
  `TestE2E_Estampa_DentroDeLaTransaccion_EVIS043` para visitas— NO distingue
  el orden. Lo que sí: `MON$RECORD_STATS` de la transacción nueva tiene 1
  lectura de registro (la de `RDB$DATABASE`) cuando el reloj se lee después,
  y 0 con el mutante. La prueba de visitas tiene el mismo punto ciego (LEÍDO,
  no se midió con su mutante; queda fuera del alcance de esta tarea).
- **Medido, rojo con el mutante y verde sin él:**
  (1) `TestE2E_TareasReestampa_NuncaRetrocede_EVIS095` — una tarea estampada en
  t0 + 2N conserva su estampa ante una reestampa en t0 + N; control: la de t0
  sí pasa a t0 + N. (2) `TestE2E_TareasEstampa_DentroDeLaTransaccion_EVIS095`
  — lecturas de la transacción al leer el reloj = 1 (mutante: 0). (3)
  `TestE2E_TareasReestampa_TrasCommitTardio_EVIS095` — con un reloj guionado
  (estampa y autocomprobación ven t0, la comprobación tras el COMMIT ve t0 +
  N) `UPDATED_AT` termina en t0 + N y `CREATED_AT` en t0; control con la
  regla 3 apagada: t0. Cinco corridas seguidas verdes en la desechable.
- **Sin verificar:** el reloj guionado depende del número de lecturas del
  reloj (2 antes del COMMIT); si cambia el orden de la escritura guardada,
  la prueba lo dice en rojo, no en silencio.
- **Pruebas que lo guardan:** `TestE2E_TareasEstampa_DentroDeLaTransaccion_EVIS095`,
  `TestE2E_TareasReestampa_TrasCommitTardio_EVIS095`,
  `TestE2E_TareasReestampa_NuncaRetrocede_EVIS095`
  (`tareas_estampa_e2e_test.go`).

### E-VIS-096 · La guarda de la nota de visita sigue al identificador, no solo al texto (revisión de la Tarea 4; límite de E-VIS-066)

- **Nivel:** MEDIDO (2026-10-20, prueba sin base) · **Estado:** VIGENTE
- **Límite encontrado (MEDIDO):** un archivo nuevo de `visitasfb` con
  ``"SELECT " + selectVisitaCols + " FROM MSP_VISITAS v WHERE " + whereBajada("v")``
  no escribe "NOTA" y `TestBajadaNuncaLeeNota_EVIS066` sigue verde con él (el
  escaneo es de texto). Es un límite de P2, no de la Tarea 4.
- **Cierre, sin cambiar el alcance de E-VIS-066:** prueba nueva
  `TestBajadaNuncaLeeNota_PorIdentificador_EVIS096`. Toma las constantes y
  variables de `repo.go` cuyo valor menciona NOTA (`selectVisitaCols`,
  `insertVisitaSQL`, …) y su cierre transitivo en cualquier archivo; ninguna
  declaración de paquete (función, constante, variable o función literal)
  fuera de `repo.go` y `lote.go` puede usarlas, y ninguna, en ningún archivo,
  puede combinarlas con `whereBajada` o `predicadoZona`. `lote.go` queda
  permitido porque `FindByIDs` devuelve las visitas que el teléfono mismo
  subió, por id: no es la bajada por zona.
- **Rojo con el mutante:** el archivo de la revisión, puesto de verdad en el
  paquete, la pone roja (`zz_mutante4.go:mutante4SQL → selectVisitaCols`);
  el control positivo sintético además detecta un alias
  (`const aliasCols = selectVisitaCols`) y una función literal.
- **Sigue sin cubrir (dicho en voz alta):** una cadena partida ("NO"+"TA")
  y SQL armado en otro paquete.
- **Pruebas que lo guardan:** `TestBajadaNuncaLeeNota_PorIdentificador_EVIS096`,
  `TestBajadaNuncaLeeNota_EVIS066`.

### E-VIS-100 · Asignar, cancelar y listar tareas: idempotente por id, reemplazo en una transacción, aviso FCM tras el commit, permiso propio (P3 Tarea 5)

- **Nivel:** MEDIDO con fakes (2026-10-19, Mac del autor, sin base) · **Estado:** VIGENTE
- **Leído:** spec §6.2–§6.5, DA-9, DA-13; plan P3 Tareas 5 y 6. Decisión del
  dueño 2026-10-20 (por el coordinador): la nota de la tarea **viaja** a los
  teléfonos de la zona, hasta 500 caracteres; va completa en el DTO del
  escritorio y en las cuatro vías de la bajada.
- **La regla** (`internal/visitas/app/tareas.go`): mismo id y mismo contenido →
  la tarea guardada, sin escribir ni avisar; otro contenido → 422
  `tarea_contenido_distinto`; carrera con el mismo id (`ErrTareaYaExiste`) se
  contesta como repetición. Con `reemplaza_a`, cancelar la vieja e insertar la
  nueva van en **una** transacción. `AvisarSync` va **después** del commit y
  solo si algo cambió; su error no cambia la respuesta. GET `/visitas/tareas`
  deriva con `domain.DerivarEstadoTarea` sobre el cargador de la agenda (mismas
  visitas desde hoy − V y mismos pagos) y filtra el estado después de derivar.
  Permiso `visitas:asignar_tareas` (categoría cobranza) para POST; la lista
  acepta también `cobranza:ver_pagos`. Concederlo a roles es del dueño.
- **Contrato de `atendida_por`:** `{tipo, id, cobrador_id, cobrador_nombre,
  instante, fecha}`. `cobrador_id` = `AtendidaPor.Por`; `cobrador_nombre` =
  `COBRADORES.NOMBRE` de ese id, si no el texto `MSP_VISITAS.COBRADOR` de la
  visita, si no null. `instante` null = pago sin hora (DA-7).
- **Medido (rojo al revertir, una corrida cada una, `go clean -testcache`):**
  aviso dentro de la transacción → `TestCrearTarea_AvisoDespuesDelCommit_EVIS100`;
  sin chequeo de repetición → `TestCrearTarea_DobleClicMismaRespuesta_EVIS100` y
  `TestHTTP_CrearTarea_DobleClicMismaRespuesta_EVIS100`; cancelar la reemplazada
  en otra transacción → `TestCrearTarea_ReemplazoEnLaMismaTransaccion_EVIS100`;
  POST con `cobranza:ver_pagos` → `TestHTTP_Tareas_SinPermisoEs403_EVIS100`;
  quitar la nota de la página de sync y aceptar 501 → 
  `TestHTTP_Tareas_Nota500ViajaCompleta_EVIS100`; devolver el error de FCM →
  `TestCrearTarea_FCMFallaNoAfectaLaRespuesta`; sacar el permiso del catálogo →
  `TestAllPermissions_NonEmpty`; no usar el nombre del catálogo →
  `TestListarTareas_EstadoDerivadoConQuienAtendio_EVIS100` y
  `TestHTTP_ListarTareas_AtendidaPorContrato_EVIS100`.
- **Sin verificar (al escribirse; ver la adenda):** el cableado real. Los métodos de `TareasRepo` y
  `TareasBajadaRepo` sobre `*visitasfb.Repo` son de la Tarea 4 (otra rama);
  hasta fusionarla `opcionTareasVisitas` no cablea nada y las rutas contestan
  500 `visitas_tareas_no_configuradas` (`TestWiring_TareasCableadas` se pone
  roja al fusionar, para cambiarlo por la llamada directa). Ninguna prueba
  E2E contra Firebird de las rutas de tareas. Que el escritorio pinte el
  contrato (Tarea 8/9).
- **Adenda — cableado real y E2E (MEDIDO, 2026-10-20, dev con la 000069,
  solo transacción revertida; integración de T4+T5 en
  `feat/visitas-p3-servidor`):** `opcionTareasVisitas` llama `WithTareas`
  directo sobre el `*visitasfb.Repo`, con la aserción estática de
  `TareasRepo` y `TareasBajadaRepo`. `TestWiring_TareasCableadas` estaba roja
  al fusionar la Tarea 4 (fijaba el estado provisional) y ahora arma el
  servicio con `provideVisitasService` y comprueba que un POST con id nulo
  llega al dominio (`ErrTareaIDRequerido`) y no a
  `visitas_tareas_no_configuradas`; quitar `opcionTareasVisitas` de las
  opciones → roja. `TestE2E_TareasHTTP_CrearRepetirCancelarListarYBajar_EVIS100`
  por HTTP contra dev: crear → 201 con cliente y zona de la venta; mismo id →
  201 con el mismo cuerpo y sin otro aviso; otra nota → 422; lista →
  `pendiente`; cancelar → 200 con `cancelada_at` y un aviso; otra vez → 200
  igual y sin aviso; filtro `cancelada`/`pendiente`; la página de sync,
  pasada la marca, trae la tarea cancelada con su nota; inexistente → 404.
  Después, `COUNT(*)` de `MSP_TAREAS_VISITA` = 0 y la zona sembrada no
  existe (control: la misma consulta ve 43 zonas reales). Sigue sin
  verificar contra Firebird: el reemplazo (`reemplaza_a`) y la carrera de dos
  POST con el mismo id (solo con fakes).
- **Pruebas que lo guardan:** `internal/visitas/app/tareas_test.go`,
  `internal/visitas/infra/visitashttp/handlers_tareas_test.go`,
  `internal/visitas/infra/visitashttp/tareas_e2e_test.go`,
  `cmd/api/visitas_tareas_wiring_test.go`, `permission_codes_test.go`.

### E-VIS-101 · El cargador de pagos de la agenda dice el id del pago y su cobrador, y el catálogo da el nombre (P3 Tarea 5)

- **Nivel:** MEDIDO (2026-10-19, dev local `mueblera-firebird`, transacción que se revierte) · **Estado:** VIGENTE
- **Leído:** `agenda_repo.go` no llenaba `PagoCompromiso.ID`: `atendida_por.id`
  de un pago salía vacío. Se **agregaron columnas** sin tocar FROM ni WHERE
  (condición del coordinador): aplicado → `p.IMPTE_DOCTO_CC_ID` (el id del
  sync de pagos), `pr.COBRADOR_ID`, `dc.COBRADOR_ID`; pendiente → `pr.ID`,
  `pr.COBRADOR_ID`. Cobrador = el de la captura, si no el del documento de
  Microsip. Nombres: `SELECT COBRADOR_ID, NOMBRE FROM COBRADORES WHERE
  COBRADOR_ID IN (...)` (ISO8859_1 en plano; `visitasfb` registrado en
  `fbcharset`). Solo SELECT.
- **Medido:** `TestE2E_AgendaRepo_PagosTraenIDYCobrador_EVIS101` (control
  positivo: el documento sembrado trae cobrador) y
  `TestE2E_NombresDeCobradores_EVIS101` (nombre con acentos y eñe intacto; id
  inexistente ausente). Vaciar el id del pago → rojo. Las pruebas P2 del
  cargador (`TestE2E_AgendaRepo_*_EVIS069`, `TestSinEscriturasDeDinero_EVIS056`)
  siguen verdes.
- **Sin verificar:** un pago de oficina sin captura y sin `COBRADOR_ID` en el
  documento sale con `cobrador_id` y `cobrador_nombre` null (no medido en
  producción cuántos son).

### E-VIS-102 · Simulación de tareas: un id una fila, cuatro canales iguales, estado recalculado y toda tarea llega en ≤ N + 15 min aunque se pierdan todos los push (P3 Tarea 7)

- **Nivel:** MEDIDO (2026-10-20, Mac del autor, sin base: `app.Service` real sobre un repositorio modelado) · **Estado:** VIGENTE
- **Leído:** plan P3 Tarea 7; spec §2.3 (I2, I4, I9), §6.2–§6.4, §8.1.
- **El mundo** (`internal/visitas/sim/tareas_mundo_test.go`): asignar por
  `CrearTarea` con doble envío seguido, doble envío **concurrente** (la segunda
  petición corre entera dentro del INSERT de la primera y confirma antes: la
  primera choca con la llave) y mismo id con otro contenido; cancelar (una y dos
  veces); reemplazar con y sin INSERT fallido; pagos con y sin hora; el push
  FCM tras el COMMIT, que se puede perder; un teléfono con cursor par que baja al
  recibir el push y en el periódico de 15 min; la bajada por `SyncTareasZona`,
  digest, ids y by-ids reales con la marca `upper = ahora − N`.
- **Invariantes, después de cada acción:** I2 (una fila por id; el doble envío
  responde lo mismo; otro contenido → 422); I4 (sync drenado, ids, by-ids y
  digest —count y hash— dan el mismo conjunto `(id, updated_at)`); I9 (el estado
  mostrado = recalcular desde cero en un `app.Service` nuevo, y el teléfono
  deriva lo mismo con `DerivarEstadoTarea` sobre lo que bajó); I-llegada (toda
  versión escrita en `u` está en el teléfono si `ahora ≥ u + N + 15 min`);
  I-reemplazo (INSERT fallido → la vieja intacta y la nueva inexistente).
- **Medido:** rapid `-rapid.checks=2000` verde dos veces: normal y con **todos**
  los push perdidos (`TestSim_Tareas_TodosLosPushPerdidos_EVIS102`). Cobertura
  en 400 guiones deterministas (200 normales + 200 sin push): doble envío
  concurrente 2,014 con choque de llave 2,014; reemplazo con INSERT fallido 936;
  push perdido 10,003; versiones llegadas por el periódico 9,327; los cuatro
  estados alcanzados.
- **Controles positivos (un defecto del modelo por invariante, ≤ 200 guiones):**
  tabla sin llave → I2; cursor sin desempate por id → I4; ids sin marca → I4;
  estado guardado la primera vez → I9; sin periódico (con y sin push) →
  I-llegada; transacción sin rollback → I-reemplazo. Catálogo de 6 guiones
  fijos, verdes sin defecto y rojos con el suyo (`TestSim_Tareas_Catalogo_EVIS102`).
- **Rojo al revertir en el código real** (`app/tareas.go`, una corrida cada uno,
  restaurado con `git diff` limpio): sin tratar `ErrTareaYaExiste` → I2;
  cancelar la reemplazada fuera de la transacción → I-reemplazo; cursor de la
  página tomado de la primera fila → I4; marca ignorada (`upper = ahora`) → I4;
  derivación sin `CanceladaAt` → I9.
- **Lo que el modelo NO es:** el repositorio y su transacción están modelados
  (Firebird: E-VIS-103); el COMMIT es instantáneo (el tardío lo cubre
  E-VIS-094); el periódico es exacto cada 15 min (WorkManager no lo garantiza:
  es del teléfono, Tareas 11 y 14); la latencia de FCM (0.5–10 s) es SUPUESTO;
  la sim no genera visitas: la atención por visita la cubren los casos 057–076
  y el golden de la lista (E-VIS-104).
- **Corridas de la Tarea 7 Step 2 que no constaban** (2026-10-20, rama
  `feat/visitas-p3-t5dup`, con E-VIS-107): `make test-mutation-visitas-domain`
  verde — 319 mutantes, 293 evaluados (91 %), eficacia 98.63 %, 4 vivos
  (`calendario.go:39`, `derivar_compromisos.go:314`, `derivar_tareas.go:123`,
  `tarea.go:115`), 1 expirado. `make coverage-visitas` **rojo** (exit 2), por
  pisos de paquetes que este arreglo no toca: `visitasfb` 68.9 % < 80,
  `visitasfcm` 61.5 % < 70, `ports/outbound` 50 % < 100, y `sim` sin
  sentencias con piso 70 (solo tiene `_test.go`: falta declararlo NOSTMT). Los
  demás en verde (`app` 91.8, `domain` 99.8, `visitashttp` 84.8). Queda para
  el dueño de la Tarea 7. El mutante M10 de la revisión vivía en esta
  simulación (solo reusaba el mismo contenido en el modo concurrente): ahora
  lo mata el modo 4 (E-VIS-107).
- **Pruebas que lo guardan:** `TestSim_Tareas_EVIS102`,
  `TestSim_Tareas_TodosLosPushPerdidos_EVIS102`,
  `TestSim_Tareas_Cobertura_EVIS102`, `TestSim_Tareas_ControlPositivo_EVIS102`,
  `TestSim_Tareas_Catalogo_EVIS102`.

### E-VIS-103 · Contra Firebird: dos POST con el mismo id dejan una fila y responden igual; el reemplazo cancela e inserta en la misma transacción (P3 Tarea 7)

- **Nivel:** MEDIDO (2026-10-20, Mac del autor; base desechable FB 5.0.4
  `msp-vis-p3-t7-desechable:3096`, `prueba-t7.fdb`, restaurada del artefacto
  anonimizado de `scripts/make-test-db.sh` —el mismo de E-VIS-092— + migraciones
  57–65 y 67–69; `VISITAS_FB_DESECHABLE=1`; contenedor borrado al terminar) ·
  **Estado:** VIGENTE
- **Leído:** adenda de E-VIS-100 ("sigue sin verificar contra Firebird: el
  reemplazo y la carrera de dos POST con el mismo id").
- **Montaje:** HTTP real, `app.Service` real, `*visitasfb.Repo` real
  (`Insertar`, `Buscar`, `Cancelar`, `RunInTx`), confirmando. Única costura:
  `VentaParaTarea` (solo lectura, medida en E-VIS-092) devuelve una venta fija
  para no confirmar filas de dinero.
- **Medido — carrera:** una barrera dentro de la transacción deja las dos
  peticiones adentro antes de que cualquiera inserte. 10 rondas: 20 × 201, las
  dos respuestas de cada ronda con el mismo cuerpo, `COUNT(*) = 1` por id y
  **control positivo**: el segundo INSERT chocó con la llave primaria en las 10
  rondas (contador en `Insertar`). El segundo INSERT espera el COMMIT del
  primero y recibe la violación de llave (`ErrTareaYaExiste`), no un conflicto
  de bloqueo. 5 corridas seguidas verdes.
- **Medido — reemplazo:** la vieja cancelada y la nueva tienen el mismo
  `RDB$RECORD_VERSION` (las escribió la misma transacción); **control
  positivo**: dos POST separados dan versiones distintas. Con el INSERT de la
  nueva rechazado por Firebird (llave duplicada) después del UPDATE que cancela
  la vieja: dentro de la transacción la vieja se ve cancelada (control
  positivo); después, `CANCELADA_AT` nula, `UPDATED_AT` y versión iguales a las
  de antes y la nueva no existe. Residuo al final: `COUNT(*)` de
  `MSP_TAREAS_VISITA` = 0.
- **Rojo al revertir (medido en la desechable):** sin tratar `ErrTareaYaExiste`
  en `CrearTarea` → la ronda 0 responde 500; cancelar la reemplazada fuera de la
  transacción → las dos subpruebas del reemplazo rojas.
- **Observación (no se cambió, es de la Tarea 5):** el reemplazo fallido
  responde 500 y el cuerpo lleva el texto interno en inglés
  (`errors[0].message = "visitas: la tarea ya existe"`), porque
  `ErrTareaYaExiste` es un `errors.New` y no un `apperror`.
- **Sin verificar:** producción; la carrera con la latencia real de la red de
  la oficina (la barrera la fuerza, no la mide).
- **Re-medido por un agente independiente (2026-10-20, 07:10–07:20 UTC):**
  base desechable `msp-vis-p3-e103-desechable` (jacobalberty/firebird:v4.0,
  `127.0.0.1:3097`, `/firebird/data/CATVERIF2.FDB`), restaurada de un
  artefacto generado ese día por `scripts/make-test-db.sh` contra dev (solo
  `gbak -b`/lectura) y con `db-test-pii-scan.py` en 0 más revisión manual;
  migraciones 1–69 presentes (`fb-migrate-up` sin pendientes). Commit
  probado: `37ab8f3`. Comando:
  `FB_HOST=localhost FB_PORT=3097 FB_DATABASE=/firebird/data/CATVERIF2.FDB VISITAS_FB_DESECHABLE=1 go test -race -count=5 -timeout 1800s -run EVIS103 -v ./internal/visitas/infra/visitashttp/`
  → `ok` 5.0 s: 5/5 la carrera, 5/5 el reemplazo (10/10 subpruebas), 5/5 la
  guarda; 0 SKIP. Tras restaurar los mutantes, `-count=3` otra vez verde.
  Residuo `COUNT(*)` de `MSP_TAREAS_VISITA` = 0. **Control positivo
  (mutantes, restaurados, `git diff` limpio):** (1) en `CrearTarea`, devolver
  el error ante `ErrTareaYaExiste` → la carrera ROJA en la ronda 0 (petición 1
  responde 500 `"visitas: la tarea ya existe"`); (2) cancelar la reemplazada
  antes y fuera de `RunInTx` → las dos subpruebas del reemplazo ROJAS
  (versión distinta; la vieja queda cancelada, `UPDATED_AT` y versión
  movidos). Sostiene lo medido por el autor.
  - **Hallazgo de paso (no se cambió, fuera de alcance):** el generador, tal
    como está versionado, ya no produce el artefacto contra la dev de hoy:
    (a) el paso 2 falla con `FK_MSP_PAGOS_IMG_PAGO` (`MSP_PAGOS_IMAGENES`
    trae datos y su padre `MSP_PAGOS_RECIBIDOS` está omitido); (b) agregando
    solo eso, el escaneo sale con 1: `MSP_FLOTA_ASIGNACION_ACTUAL.NOMBRE/EMAIL`
    (migración 000062) lleva nombres y correos reales. Para esta medición se
    usó una copia local de la lista de omisión con `MSP_PAGOS_IMAGENES` y
    `MSP_FLOTA_%` añadidos; con eso el escaneo dio 0. El artefacto no salió de
    la máquina y los intermedios con datos reales se borraron.
- **Pruebas que lo guardan:** `TestE2E_TareasCarrera_DosPostMismoIDUnaFila_EVIS103`,
  `TestE2E_TareasReemplazo_MismaTransaccion_EVIS103`,
  `TestMotivoNoConfirmarTareas_EVIS103`
  (`internal/visitas/infra/visitashttp/tareas_carrera_e2e_test.go`).

### E-VIS-104 · Goldens del contrato de tareas, compartidos con el escritorio y el teléfono (P3 Tarea 8)

- **Nivel:** MEDIDO (2026-10-20, con fakes, sin base) · **Estado:** VIGENTE
- **Leído:** plan P3 Tarea 8; contrato de E-VIS-100 (`dto_tareas.go`).
- **Archivos** (`internal/visitas/infra/visitashttp/testdata/`):
  `tareas-crear`, `tareas-cancelar` (`TareaDTO`), `tareas-listar`
  (`TareaConEstadoDTO` con los cuatro estados; `atendida_por` por pago con hora
  y nombre del catálogo, por pago **sin hora** —`instante: null`— y sin
  cobrador —`cobrador_id` y `cobrador_nombre` null—, por pago de un cobrador
  fuera del catálogo —`cobrador_nombre: null`—, y por visita con el nombre del
  texto de la visita; una que reemplaza a otra), `tareas-sync-pagina` (con
  nota, `has_more`, cursor par), `tareas-sync-pagina-vacia` (conserva el
  cursor, `after_id: null`), `tareas-digest`, `tareas-ids`, `tareas-by-ids`.
  Forma: la respuesta real sin `$schema`, llaves ordenadas, sangría de dos.
- **Medido:** `TestHTTP_GoldenTareas_EVIS104` arma cada respuesta con handlers y
  `app.Service` reales sobre fakes deterministas y la compara byte a byte;
  3 corridas iguales. `TestHTTP_GoldenTareas_CubreLosCasosDelContrato_EVIS104`
  es el control positivo de los archivos (si se regraban con menos casos,
  roja). **Rojo al revertir:** renombrar `cobrador_nombre` → `listar` roja;
  dejar la nota fuera de `TareaDTO` → roja.
- **Para los otros lados:** los instantes son RFC3339Nano y recortan ceros
  (`"2026-10-19T15:10:00.5Z"`, `"…30.123456789Z"`): el parser del escritorio y
  del teléfono debe aceptar fracción variable.
- **Sin verificar:** la copia a `sistema-cobro-web` (Tarea 9) y a `msp-app-kt`
  (Tarea 11) — otros repos, no se tocaron.

### E-VIS-105 · Hallazgo: el push llega antes de que la marca segura suelte la tarea (P3 Tarea 7)

- **Nivel:** MEDIDO en la simulación (2026-10-20) · LEÍDO en el código ·
  la latencia real de FCM es SUPUESTO · **Estado:** VIGENTE
- **Leído:** `CrearTarea` avisa tras el COMMIT (`app/tareas.go:163`);
  `SyncTareasZona` lee la marca `upper = ahora − N` antes de la lectura
  (`app/tareas.go:533`); `N = 30 s` (`visitasfb/marca_segura.go:47`).
- **Medido (sim, `app.Service` real):** un pull a +1 s, +10 s y +N−1 ms del
  COMMIT **no** trae la tarea (ni por sync ni por ids); a +N sí. Con latencia
  de push menor que N, entonces, el pull del push nunca trae la tarea que lo
  disparó; en 200 guiones (latencia 0.5–10 s) los pulls de push trajeron 137
  versiones —todas de escrituras de más de N atrás— y el periódico 4,605.
- **Implicación (INFERIDO; lo vuelve MEDIDO la medición E-INF-025 del
  canario):** si el teléfono baja **una sola vez** al recibir el push, la tarea
  espera al periódico (≤ 15 min) y el "aviso inmediato" no es inmediato. Lo
  tiene que resolver el teléfono (Tarea 14: volver a bajar pasada N, p. ej. un
  segundo trabajo con retraso inicial ≥ N) o el servidor (mandar el push N
  después del COMMIT). Decisión del coordinador/dueño; no se cambió código.
- **Prueba que lo guarda:** `TestSim_Tareas_PushAntesDeLaMarcaNoTraeLaTarea_EVIS105`.

### E-VIS-106 · Cuatro mutantes de la Tarea 5 que sobrevivían quedan muertos (revisión, 2026-10-20)

- **Nivel:** MEDIDO (2026-10-20, Mac del autor; M7 contra dev local con transacción que se revierte) · **Estado:** VIGENTE
- **Leído:** revisión independiente de E-VIS-100/101 (APTO CON CAMBIOS), cuatro
  mutantes vivos. Ningún cambio de código de producción: solo pruebas.
- **Medido (cada mutante, `go clean -testcache`, rojo):**
  M4 — la bajada de tareas acepta `visitas:asignar_tareas` →
  `TestHTTP_BajadaTareas_ExigeVerPagos_EVIS106` (las cuatro vías, 403 solo con
  asignar; 200 con `cobranza:ver_pagos` como control positivo).
  M6 — `cobrador_nombre` "" en vez de null →
  `TestHTTP_ListarTareas_SinCobradorEsNull_EVIS106` (pago sin cobrador; nombre
  en blanco en el catálogo).
  M7 — cobrador del documento antes que el de la captura →
  `TestE2E_AgendaRepo_PagosTraenIDYCobrador_EVIS101`, ahora con documento y
  captura de cobradores distintos (control positivo: difieren).
  M8 — recurso de epoch "visitas" → `TestSyncTareas_MarcaCursorYEpoch_EVIS100`,
  que compara contra el literal "tareas" (la fila de la migración 000067), no
  contra la constante.
- **Sin verificar:** otros mutantes fuera de estos cuatro.

### E-VIS-107 · El choque con la llave de una tarea nunca es 500: misma regla que el reenvío, y 409 si la fila no se puede comparar (2026-10-20)

- **Nivel:** MEDIDO (2026-10-20, Mac del autor; fakes y Firebird dev con transacción que se revierte) · **Estado:** VIGENTE
- **Defecto (MEDIDO, rojo antes del arreglo):** `POST /v2/visitas/tareas` cuyo
  INSERT choca con `PK_MSP_TAREAS_VISITA` y cuya tarea guardada no se puede
  leer respondía **500** con `{"detail":"ocurrió un error interno","errors":[{"message":"visitas: la tarea ya existe"}]}`:
  `app/tareas.go` devolvía el sentinel interno `outbound.ErrTareaYaExiste` tal
  cual y `mapAppError` vuelve 500 todo lo que no es `apperror`, con su texto.
- **Regla (plan P3 Tarea 5, manda sobre el pedido del coordinador):** mismo id
  y mismo contenido → 201 con la tarea guardada, sin escribir ni avisar; mismo
  id y otro contenido → **422** `tarea_contenido_distinto` ("esta tarea ya
  existe con otros datos"), no 409. La carrera (el INSERT choca porque la otra
  petición confirmó primero) cae en la misma regla. Hueco que el plan no fija:
  choque sin fila legible → **409** `tarea_already_exists` ("la tarea ya
  existe", `domain.ErrTareaYaExisteSinComparar`); el escritorio reintenta con
  el mismo id y cae en la regla de reenvío.
- **Medido contra Firebird dev** (`TestE2E_TareasHTTP_ChoqueDePKMismaRegla_EVIS107`,
  todo en `WithTestTransaction`): con el `Buscar` del servicio cegado y el
  INSERT real de `*visitasfb.Repo`, mismo contenido → 201 con el mismo cuerpo;
  otro contenido → 422; sin fila legible → 409 sin el texto interno; un solo
  aviso y una sola fila. Control positivo: los tres INSERT chocaron de verdad
  con la PK (contador = 3).
- **Rojo al revertir** (`go clean -testcache`, restaurado con `git diff`
  limpio): sin el arreglo (`return nil, err`) → rojos
  `TestCrearTarea_ChoqueSinFilaLegibleEs409_EVIS107`,
  `TestHTTP_CrearTarea_ChoqueSinFilaLegibleEs409_EVIS107` (500 en vez de 409)
  y la E2E. Mutante **M10** de la revisión de T7 (en la carrera, `return
  previa, nil` sin comparar) → rojos
  `TestCrearTarea_CarreraMismoIDOtroContenido_EVIS107`,
  `TestSim_Tareas_CarreraOtroContenidoEs422_EVIS107` (modo 4 nuevo de la
  simulación: doble envío concurrente con otro contenido), las cuatro
  propiedades de E-VIS-102 y la E2E. Control: con la simulación original de T7
  M10 seguía verde.
- **Sin verificar:** la carrera real de dos transacciones con contenido
  distinto contra Firebird (confirma filas: solo en base desechable, ninguna
  levantada); cómo se llega en Firebird a un choque de PK con la fila
  invisible para una lectura nueva (con `WAIT` no se encontró camino; INFERIDO);
  `mapAppError` sigue poniendo el texto de cualquier error no `apperror` en el
  500 de las demás rutas de visitas (fuera de alcance).
- **Medido contra Firebird desechable (2026-10-20, rama `feat/visitas-p3-cov`
  sobre `17ec249`):** `TestE2E_TareasCarrera_MismoIDOtroContenido_EVIS107`
  (prueba del revisor, versionada con 100 rondas) cierra el primer punto de
  "Sin verificar": dos transacciones reales con el mismo id y otra nota, una
  barrera que mete a las dos antes del INSERT. Base
  `msp-vis-p3-e103-desechable` (`127.0.0.1:3097`, `CATVERIF2.FDB`, restaurada
  del artefacto anonimizado de `make-test-db.sh` usado en E-VIS-103). Comando:
  `FB_HOST=localhost FB_PORT=3097 FB_DATABASE=/firebird/data/CATVERIF2.FDB VISITAS_FB_DESECHABLE=1 go test -race -count=3 -run 'EVIS107|EVIS103' ./internal/visitas/infra/visitashttp/`
  → `ok`, 3 × 100 rondas: cada una 201 + 422 `tarea_contenido_distinto`, una
  sola fila, la nota de la que respondió 201, 100/100 choques de la llave;
  0 SKIP; residuo `COUNT(*)` de `MSP_TAREAS_VISITA` = 0. **Control
  positivo:** mutante M10 (en la rama de la carrera, `return previa, nil` sin
  comparar) → ROJA en la ronda 0 (201 + 201); restaurado, `git diff` limpio.
  En dev la prueba se salta sola (misma guarda que E-VIS-103).
- **Pruebas que lo guardan:** las cinco `*_EVIS107` citadas,
  `TestE2E_TareasCarrera_MismoIDOtroContenido_EVIS107` y
  `TestErroresDeTarea_CodigosYMensajes`.

---

### E-VIS-116 · La conciliación directa de la agenda deja fila en la bandeja de dinero si responde >= 400; sale del prefijo capturado (T18, decisión del dueño 2026-10-27)

- **Nivel:** MEDIDO (Go, cadena real de visitas, 2026-10-27) · **Estado:** VIGENTE · **ID PROVISIONAL** (el coordinador lo registra o reasigna).
- **Defecto** (hallazgo de la compuerta ANTES de T18, `antes-t18-conciliacion.md`): la captura de intentos fallidos de visitas es por prefijo (`/v2/visitas`, POST, estado >= 400; `cmd/api/failedintent_wiring.go:255-256`, `internal/platform/failedintent/failedintent.go:1279`, `strings.HasPrefix`). `POST /v2/visitas/agenda/conciliacion` cae bajo ese prefijo: cada 4xx/5xx (agenda no configurada, más de 5000 ventas, un estado inválido, un 401/403 de fuera de la cadena) dejaría una fila en `MSP_FAILED_INTENTS`, que es la bandeja de dinero (`reglas-agentes.md` §1), por teléfono y por día. Decisión del dueño (2026-10-27): la conciliación de visitas no escribe en la bandeja de dinero.
- **Arreglo** (rama `feat/visitas-p2-t18c-api`): la ruta pasa a `POST /v2/agenda-compromisos/conciliacion` (`visitashttp.RutaConciliacionAgenda`), fuera del prefijo. No toca ningún archivo vedado: ni `failedintent/**` ni `cmd/api/failedintent_wiring.go`. El nombre importa: la primera versión, `/v2/visitas-agenda/conciliacion`, **seguía capturada** (el prefijo `/v2/visitas` es de texto, no de segmento); lo midió esta misma prueba antes de corregirlo (500 con `X-Intent-Captured` y 1 fila).
- **Prueba:** `TestEVIS116_ConciliacionDeAgendaNoDejaFilaEnLaBandeja` (`cmd/api/visitas_conciliacion_bandeja_test.go`): monta la cadena real (`armarCadenaVisitasCon`: `provideFailedIntentCapturas`, `captureAroundAuth`, authn, `MountRouter`), POST de la conciliación que responde 500 (agenda no configurada): 0 filas y sin `X-Intent-Captured`. **Control positivo** en la misma prueba: un `POST /v2/visitas` que responde 422 deja 1 fila.
- **Rojo al revertir:** con la ruta en `/visitas/agenda/conciliacion` (la de antes) o en `/visitas-agenda/conciliacion`, la prueba falla (`filas=1`, cabecera presente); con `/agenda-compromisos/conciliacion` pasa.
- **Consumidores de la ruta** (grep en el repo, 2026-10-27): `visitashttp` (registro, `agenda_test.go`, `agenda_e2e_test.go`) y el cliente del teléfono (T18, `VisitasAgendaApi`). El escritorio no la llama. Control positivo del grep: encuentra la ruta vieja en `docs/evidencia/visitas.md` (E-VIS-069) y en el plan.
- **Sin verificar:** que `server.go` monte el grupo exactamente como la réplica de la prueba (la cadena es una réplica del orden de `provideRootHandler`, no el constructor); la conducta en producción; 401/403 de la conciliación quedan fuera de la captura por la misma razón (no medido aparte).
- **Nota sobre E-VIS-069:** su texto nombra la ruta anterior; se deja como estaba cuando se escribió.

---

### E-VIS-110 · Ninguna ruta de visitas devuelve texto interno: un 5xx responde el mensaje genérico y el detalle va al log (P3, 2026-10-20)

- **Nivel:** MEDIDO (2026-10-20, Mac del autor; fakes, sin base) · **Estado:** VIGENTE
- **Defecto (MEDIDO, rojo antes del arreglo):** `mapAppError`
  (`internal/visitas/infra/visitashttp/auth.go`) ponía `err.Error()` en
  `errors[].message` de todo 500 que no fuera `apperror` —el error crudo de Go
  o de Firebird, en inglés y con nombres de tabla; E-VIS-107 cita un caso—, y
  para un `apperror` 5xx devolvía su `Message`, que en el módulo llega a nombrar
  tablas (`"id inválido en MSP_VISITAS_IMAGENES"`, `visitasfb/lote.go`,
  `visitasfb/imagenes_lectura.go`). La ruta binaria de la foto (chi crudo) tenía
  el mismo hueco para el `apperror` 5xx y no dejaba nada en el log.
- **Arreglo:** `errorPublico` decide para las rutas Huma y las de chi: `apperror`
  4xx → su código y su mensaje; error que no es `apperror` → 500, `code=internal_error`;
  `apperror` 5xx → su estado y su código. En los dos últimos el mensaje es
  `"ocurrió un error interno"` (el mismo de los demás módulos) y el error
  completo, con su causa, va a `slog.ErrorContext` (`visitas.http.error_interno`).
- **Rutas:** enumeradas con `chi.Walk` sobre lo que monta `MountRouter` (con SSE),
  no a mano: 18 llegan al servicio y las 18 están en la tabla; las que no
  tienen camino interno, en lista explícita: `GET /visitas/capacidades`
  (responde de la configuración), el stream SSE (errores fijos antes de
  suscribirse) y las de documentación de Huma. La prueba falla si aparece una
  ruta nueva sin caso.
- **Medido:** 4 formas de error interno (crudo, `apperror` 500 con tabla en el
  mensaje y causa encadenada, `apperror` 500 envuelto con `errors.Join`,
  `apperror` 503) × 18 rutas = 72 casos: ≥ 500, sin `MSP_VISITAS_SECRETO`,
  `deadlock`, `concurrent update`, `SQL error` ni el mensaje interno; con el
  genérico en el cuerpo y el secreto en el log. **Rojo al revertir:** sin el
  arreglo, 72/72 casos fallan. **Control positivo:** el fake sí hace fallar la
  ruta (500) y el secreto contiene el fragmento que se busca.
- **Efecto lateral (LEÍDO, `platform/failedintent/failedintent.go:1538`):** un
  500 crudo de visitas ahora guarda `ERROR_CODE = 'internal_error'` en
  `MSP_FAILED_INTENTS` en vez de vacío, y un `apperror` 5xx guarda en
  `ERROR_MESSAGE` el genérico en vez de su mensaje (el código no cambia). El
  cuerpo no se guarda, así que el texto crudo nunca estuvo ahí.
- **Sin verificar:** los mensajes de validación propios de Huma (422 por esquema,
  p. ej. `expected integer`) siguen en inglés: no son texto interno y no pasan
  por `mapAppError`. El formato del log en producción no se midió.
- **Pruebas que lo guardan:** `TestHTTP_ErrorInterno_NoSeFiltraEnNingunaRuta_EVIS110`,
  `TestHTTP_ErrorInterno_ControlPositivo_EVIS110`.

## Compuerta antes P1 (2026-10-17)

Verificador: agente independiente (no el autor de estas entradas), que
recibió las nueve preguntas del plan P1 (Tarea 2, paso 10) sin las
conclusiones, el 2026-10-17. Resultado final, después de dos rondas de
corrección:

| Pregunta | Entrada | Resultado | Qué lo volvería SOSTIENE |
|---|---|---|---|
| Q1 · ¿El worker marca sin prueba? ¿En qué códigos e intento? | E-VIS-001 | SOSTIENE | — |
| Q2 · Retraso acumulado hasta el intento 10 | E-APP-071 | SOSTIENE | — |
| Q3 · Tope de cuerpo de `POST /v2/visitas` y su respuesta | E-VIS-003 | SOSTIENE | — |
| Q4 · ¿La limpieza de blobs puede borrar el archivo de otra fila? | E-VIS-004 | PARCIAL | Mecanismo MEDIDO; alcance real INFERIDO. Medir en dev con dos HTTP reales (espera el permiso (d) del dueño). Además, el arreglo con nonce deja huérfanos (`huerfanos=1`, medido) y el conserje que los barrería no existe: hay que resolverlo en la Tarea 4. |
| Q5 · Visitas rechazadas en la bandeja que no están en `MSP_VISITAS` | E-VIS-005 | FALTA EVIDENCIA | Correr Q1 en producción y el control A en dev (no se pudo el 2026-10-17: el API dev no arranca). |
| Q6 · ¿El reencolado tiene tope y orden? | E-APP-072 | SOSTIENE | — |
| Q7 · ¿La base de Room entra en Auto Backup? | E-APP-073 | SOSTIENE | — (2026-10-18: MEDIDO en emulador con control positivo, msp-app-kt `3848a53f`, según el revisor independiente de T15. Decisión del dueño: opción A, la base fuera de la nube y de la transferencia. El riesgo inverso va en el runbook, regla "pendientes en cero".) |
| Q8 · ¿OkHttp reintenta el POST por su cuenta? | E-APP-075 | SOSTIENE | — |
| Q9 · ¿Escribe alguien más en `MSP_VISITAS`? | E-VIS-011 | FALTA EVIDENCIA | Controles B y C MEDIDOS en dev (2026-10-17). Solo falta producción: Q6 y el muestreo como SYSDBA, con todas las muestras válidas (`CONEXIONES_DEL_API` > 0). |

Mientras Q4, Q5 o Q9 no lleguen a SOSTIENE, la compuerta sigue
**DETENIDA** para lo que dependa de esas entradas (`CLAUDE.md` §8).

---

## Runbook canario P1

Redactado el 2026-10-17 (plan P1, Tarea 22). **Es un plan, no un registro:**
ningún paso de aquí se ha corrido en producción. Lo ejecuta o autoriza el
dueño; producción es solo lectura para cualquier agente. Pasos del spec §11
(1–3) con los comandos concretos; los generales de despliegue del API son los de
[`../ops/despliegue-produccion.md`](../ops/despliegue-produccion.md) (§2–§7 y
§10 reversión) y no se repiten. P1 **no lleva migración**: binario y APK son los
únicos cambios.

Rótulos: **MEDIDO** / **LEÍDO** / **INFERIDO** / **SUPUESTO** como arriba;
**SIN MEDIR** = condición que el runbook exige y nadie ha comprobado;
**POR PREPARAR** = script o comando que todavía no existe en el repo.

### Condiciones bloqueantes (todas antes del paso 1, salvo donde se dice)

Mientras una de estas no esté cumplida, **no se avanza**. No son hechos: son
requisitos.

1. **Orden de entrada a `main`.** La Tarea 1 (guardia de aislamiento),
   aplastada en un solo commit, entra **primero y sola** a `main` en los dos
   repos (msp-api y msp-app-kt). Nada de P1 entra antes. El dueño decide
   cuándo.
2. **Excepciones de la guardia.** Las cuatro líneas `@permitir
   internal/platform/failedintent/...` de `scripts/guardia-aislamiento.lista:29-32`
   (LEÍDO, 2026-10-17) se quitan **después** de que entre a `main` el PR
   failedintent del dueño (E-VIS-024). Si siguen ahí, la guardia deja pasar
   cambios a `failedintent` que ya no tienen aprobación.
3. **Ningún teléfono en modo v3** —ni el canario— mientras el binario del
   servidor no tenga **T4 completo**: nonce por intento en la clave de la foto
   y reparación del archivo en el reenvío (`29302c3`, `890b9a5`, integrados en
   `feat/visitas-p1-envio`) **más la rama `feat/visitas-p1-t04b`** (relee la
   fila antes de borrar tras un error de commit: `6bf352a`, `eaceb92`,
   `7bdd3f1`) **más la regla de E-VIS-030** (con error de COMMIT no se borra
   ningún archivo; rama `feat/visitas-p1-e030`). La T4b la **aprobó el dueño
   el 2026-10-18** (E-VIS-027) y entra junto con E-VIS-030: T4b sola deja la
   ventana del COMMIT tardío (MEDIDO, E-VIS-030). Sin las dos en el binario, el
   canario v3 no arranca.
4. **E-VIS-008 MEDIDO en producción** (fotos con fila y sin archivo; tamaño
   máximo por visita). Hoy está PENDIENTE: en dev no hay fotos de visitas y la
   comparación con disco del `.bat` no se ha corrido nunca (no hay Windows en
   dev). Se mide con `scripts/medicion/visitas-p1-prod.bat "<STORAGE_DIR>"`
   (existe). **Todo el `.bat` es de solo lectura**, no solo Q4c (LEÍDO,
   2026-10-17): cada `.sql` que corre abre `SET TRANSACTION READ ONLY` y solo
   hace `SELECT` (incluido `visitas-p1-prod-pagos-perdidos-gen.sql`, que no
   está en el repo porque lo genera `visitas-p1-prod-blobs.ps1:31,190` al
   correr); fuera de la base solo lee el disco y `run.bat`, y lo único que
   escribe son sus salidas junto a él (los `.out`, el `.log` de PowerShell y
   ese `.sql` generado). Q4c tiene como control positivo es la clave inventada
   `visitas/00000000-0000-0000-0000-000000000000/x.jpg` → tiene que salir
   `SIN ARCHIVO`; si no sale, la corrida no vale.
5. **`FIREBASE_DEV_MODE=true` solo en dev.** Quedó en el `.env` de dev con
   autorización del dueño. En producción **no**. El binario se niega a
   arrancar con `FIREBASE_DEV_MODE=true` fuera de `APP_ENV=development`
   (`internal/platform/config/config.go:27-28`, `:789`, LEÍDO; no se ejecutó en
   producción). Comprobación de solo lectura en el servidor, antes del paso 1:
   `findstr /I "FIREBASE_DEV_MODE APP_ENV" C:\msp-api\run.bat` → no debe
   aparecer `FIREBASE_DEV_MODE=true`. Control positivo: la misma orden con
   `"STORAGE_DIR"` tiene que devolver una línea (si no, se está leyendo otro
   archivo). SIN MEDIR.
6. **Las reglas de Firestore de producción dejan leer `config/visitas_envio`.**
   Si no, el teléfono nunca ve el cambio a `v2_actual` y **la reversa por
   kill-switch no existe**: con error de lectura el modo se queda en el
   vigente (`FirestoreModoEnvioVisitas.alFallar`, msp-app-kt rama
   `feat/visitas-envio-blindado`, LEÍDO) y por omisión es `V3`. Ningún repo
   versiona las reglas de producción (búsqueda de `*.rules` en
   `/Volumes/M2-1TB/Developer`, 2026-10-17: solo aparece el proyecto `tempo`).
   Una nota de memoria dice que las reglas de `msp-db-1c2ce` son de fecha fija
   (caducan el 2030-07-22): SUPUESTO, no revisado hoy. Se mide en el teléfono
   del dueño **antes del canario**, ver paso 2.0.
7. **Reversa del servidor probada en dev el mismo día** del paso 1: el binario
   anterior (el `.exe` que hoy corre en producción, con el hash que da
   `GET /version`) arranca contra dev y responde `POST /v2/visitas` y
   `GET /v2/visitas/{id}`. SIN MEDIR (se hace ese día).
8. **Lo del teléfono que el canario necesita y aún no está integrado** en
   `feat/visitas-envio-blindado` (2026-10-17, `git log main..`, HEAD
   `d34c09af`: integra las Tareas 1, 2, 8, 9 y 10): faltan worker v3 (T11), reencolado y poda (T12), reconciliación inversa (T13) y
   telemetría (T14). Sin T13 y T14 no existen las señales de las que dependen
   los criterios y las alertas de abajo.

### Paso 1 — servidor P1 (compatible, sin migración)

1. Snapshot de la base de **dev** antes de probar la reversa:
   `make fb-snapshot NAME=antes-visitas-p1` (`Makefile:208`; solo dev, usa el
   contenedor). En producción P1 no migra, así que no hay `gbak` que tomar; si
   el dueño lo quiere de todos modos, el comando es **POR PREPARAR** (tamaño sin
   medir, fuera de horario).
2. Compilar desde un árbol limpio en la rama que vaya a producción (con T4b,
   condición 3):
   `git rev-parse --short HEAD` (anotar) y `make build-windows` (`Makefile:73-74`:
   `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ... -o bin/api.exe
   ./cmd/api`). Anotar `wc -c bin/api.exe`.
3. Subir, verificar bytes y versión, respaldar `api.log`, intercambiar con
   respaldo `msp-api.bak-<HASH_SALIENTE>.exe` y arrancar con `run.bat` en la
   consola: `despliegue-produccion.md` §3–§6. El arranque no se hace por SSH.
4. Verificar: `despliegue-produccion.md` §7 (`listening`, 401 desde fuera,
   `/version` con el hash del paso 2, PID dueño del 3011).
5. Línea base de 5xx en `/v2/visitas` (para "sin aumento"): sobre el log
   respaldado **antes** del cambio (`run.bat` trunca `api.log` en cada arranque,
   `despliegue-produccion.md` §4), y luego sobre el nuevo cada 24 h:
   ```
   powershell -NoProfile -Command "(Select-String -Path C:\msp-api\api.log.antes-<motivo> -Pattern 'http request' | Select-String -Pattern '/v2/visitas' | Select-String -Pattern 'status[=\":]+5\d\d').Count"
   ```
   Control positivo: el mismo comando con `2\d\d` en lugar de `5\d\d` tiene que
   dar > 0; si da 0, el patrón no corresponde al formato del log de producción.
   Los campos `path` y `status` salen de `internal/platform/middleware/middleware.go:126-130`
   (LEÍDO); el formato de producción (text o json) no se ha leído: comando
   **sin probar** contra el log real. La ventana de la línea base y la del
   canario deben cubrir el mismo número de horas.
6. Bandeja legible: en el escritorio, las filas nuevas de `MSP_FAILED_INTENTS`
   de visitas muestran el resumen (extractor H10, Tarea 3). Consulta de
   conteo por ruta: **POR PREPARAR** (no hay un `.sql` de solo lectura para
   esto; `visitas-p1-t06b-prod.sql` mide otra cosa).

**Avanza si:** 48 h sin aumento de 5xx en `/v2/visitas` contra la línea base, y
la bandeja legible.
**Reversa:** binario anterior (`despliegue-produccion.md` §10), el mismo que se
probó en dev el mismo día (condición 7).

### Paso 2 — app P1 canario (solo el teléfono del dueño, DA-5)

**2.0 Antes de instalar: el kill-switch funciona en ese teléfono (condición 6).**
En el teléfono del dueño, con un APK que traiga la Tarea 10, y
`adb logcat -s ModoEnvioVisitas`:
- Con el documento `config/visitas_envio` creado por el dueño con
  `modo: "v3"`: no debe salir `config/visitas_envio ilegible`.
- El dueño cambia `modo` a `"v2_actual"`: tiene que salir
  `modo de envío de visitas: V3 -> V2_ACTUAL`. Este es el control positivo:
  sin esa línea, la lectura no está probada aunque no haya error.
- Lo regresa a `"v3"`: tiene que salir `V2_ACTUAL -> V3`.
- Si sale `ilegible` (permiso denegado), se corrigen las reglas antes de
  seguir. Las reglas no se tocan desde aquí.
**Escritura en producción (excepción explícita a "producción es solo
lectura", como el despliegue del binario y del APK):** el dueño crea en el
Firestore de producción el documento nuevo `config/visitas_envio`
(`modo: "v3"`) y lo cambia a `"v2_actual"` y de vuelta a `"v3"` para esta
prueba. Solo ese documento; nunca `config/api_settings`. La hace el dueño, no un
agente.
SIN MEDIR. Sin medir: si `Log.w` sobrevive en el APK de release (si R8 lo
quita, esta prueba se hace con el APK `devlocal` apuntando al Firestore de
producción, decisión del dueño).

**2.1 Instalar** el APK canario solo en el teléfono del dueño
(`release_apk.py` **no**: eso publica a la flota; instalación directa con
`adb install -r`). Nunca tocar `config/api_settings`
(`COBRANZA-SYNC.md` §9 "Reglas de seguridad" 1).

**T12 y T13 van juntas, en el mismo APK; nunca T12 sin T13.** T12 (reencolado
ordenado sin tope y poda segura) deja de podar la visita legada con
`GUARDADO_EN_MICROSIP = 1` y `CONFIRMADA_EN` nulo hasta que la reconciliación
inversa (T13) la confirme (plan
`docs/superpowers/plans/2026-10-16-visitas-p1-envio-blindado.md:44`, LEÍDO):
sin T13, la tabla `Visit` crece sin poda confirmada. Fuente de la regla:
revisor independiente de T12 (2026-10-17), recomendación 2 ("no desplegar T12
sin T13"). Verificación antes de compilar el APK canario, en el árbol de
msp-app-kt del que sale (el `versionName` no sirve: en
`feat/visitas-envio-blindado` sigue en `2.20.0` y el flavor `prod` no lleva el
commit en el nombre, `app/build.gradle.kts:83,159-176`, LEÍDO 2026-10-18):
```
git rev-parse --short HEAD   # anotar aquí junto a la fecha de instalación
git merge-base --is-ancestor 48d1144b HEAD && echo T12_OK   # T12, E-APP-072
git merge-base --is-ancestor 952a83aa HEAD && echo T13_OK   # T13, E-VIS-009, E-VIS-028
```
Tienen que salir las dos líneas; si falta una, no se compila. Control
positivo: el mismo comando con `d34c09af` (ya integrado) tiene que imprimir.
Los dos hashes están en `feat/visitas-envio-blindado` (LEÍDO 2026-10-18,
`git branch --contains`). El APK ya instalado no se distingue por versión,
solo por el commit anotado. SIN MEDIR.

**Pendientes en cero antes de soltar un teléfono (canario y flota, desde el
APK con T15).** No retirar, reemplazar ni reiniciar de fábrica un teléfono
hasta que la pantalla de pendientes (T14) muestre cero visitas y cero fotos
pendientes. Por qué: con la decisión A de T15 (E-APP-073, dueño 2026-10-18) la
base de Room no viaja en la transferencia entre teléfonos ni en el respaldo,
así que lo pendiente del teléfono viejo se pierde (riesgo inverso de T15).
Cómo verificarlo:
1. Con red, abrir la pantalla de pendientes, tocar "enviar ahora" si aparece y
   esperar. Tiene que decir **"no hay visitas pendientes"**. "cargando visitas"
   o "no se pudieron leer las visitas" **no** cuentan como cero. Esa pantalla
   lista también las "en revisión de oficina": con una de esas tampoco se
   suelta el teléfono.
2. Las fotos: la pantalla **no** las muestra cuando la visita ya se entregó
   (lista solo `GUARDADO_EN_MICROSIP = 0` y resguardadas sin confirmar,
   `VisitDao.paraPantallaDeEnvio`; msp-app-kt `feat/visitas-envio-blindado`,
   LEÍDO 2026-10-18). Hasta que la pantalla cuente las fotos, se mide con el
   depurador remoto (autorización del dueño, solo `SELECT`, `COBRANZA-SYNC.md`
   §9): `SELECT COUNT(*) FROM visita_imagenes WHERE SUBIDA_EN IS NULL` tiene
   que dar 0. Control positivo: `SELECT COUNT(*) FROM visita_imagenes` en la
   misma sesión da > 0 si el teléfono tiene fotos de visitas; si da 0, la
   consulta no prueba nada y se repite con un teléfono que sí tenga.
3. Anotar aquí la fecha, el teléfono y los dos resultados antes de soltarlo.

Si no llega a cero: el teléfono **no se suelta** (ni se borra la app ni se
limpian sus datos). Se deja con red y cargando unas horas y se repite. Si sigue
igual, se anota el motivo y los intentos que muestra la pantalla y se lleva al
dueño. La oficina resuelve cada visita con el servidor (bandeja de
`MSP_FAILED_INTENTS` o reaplicando) y no se suelta el teléfono hasta que el
servidor tenga todo y la pantalla diga cero. SIN MEDIR: no se ha hecho nunca un
cambio de teléfono con este procedimiento.

**2.2 A diario, mientras dure el canario:** reconciliación inversa (Tarea 13)
sobre ese teléfono y registro del resultado aquí (fecha, devueltas a
pendiente, confirmadas, tandas fallidas). Requiere T13; el comando de lectura
del resultado depende de la telemetría de T14: **POR PREPARAR**.

**2.3 Pendientes del canario** (se miden en el teléfono del dueño con el
depurador remoto, autorización del dueño, solo `SELECT`, `COBRANZA-SYNC.md`
§9):
- **E-VIS-009** (SUPUESTO): `SELECT ID FROM Visit WHERE GUARDADO_EN_MICROSIP =
  1` en el teléfono y luego Q5b en producción en tandas de ≤ 120 ids con un id
  existente como control positivo. El `.sql` de Q5b
  (`visitas-p1-prod-q5b.sql`, plan Tarea 2 paso 9) es **POR PREPARAR**: no
  existe en `scripts/medicion/`.
- **E-VIS-010** (LEÍDO): `PROMESA_FECHA IS NOT NULL OR CITA_FECHA IS NOT NULL`
  en el teléfono. Lo usa P2, pero se mide en la misma sesión.
Las dos siguen **sin medir**.

**Avanza si** (spec §11 paso 2), durante varios días:
- cero visitas pendientes > 30 min con el teléfono con red;
- reconciliación inversa sin faltantes, todos los días;
- cero diferencias teléfono↔servidor en el periodo.

**Alertas el mismo día al dueño** (spec §12, las que aplican a P1; fuente:
telemetría de T14, aún sin integrar):
1. cualquier `visitas.reconcilia.devuelta_a_pendiente` > 0;
3. visita pendiente más vieja > 2 h con el teléfono reportando red (DA-18);
5. teléfono sin reporte > 24 h.
Una alerta detiene el avance hasta explicarla con evidencia.

**Vigilar además, desde que el binario lleve P2 Tarea 9 (E-VIS-056):**
cualquier fila de visitas en la bandeja con el 503 de agotamiento. No debería
haber ninguna: aparece solo si una escritura de `MSP_VISITAS` se revirtió tres
veces por estampa vieja o por bloqueo. **Con la 2.20.0 esa visita depende de
que la oficina la reinyecte desde la bandeja:** el APK viejo la da por hecha
tras 10 reintentos y luego la borra (E-VIS-058); la v3 la resguarda. Consulta
de solo lectura (patrón `.bat` de `scripts/medicion/`, la corre el dueño):
```sql
SELECT ID, RECEIVED_AT, IDEMPOTENCY_KEY, STATUS
FROM MSP_FAILED_INTENTS
WHERE PATH STARTING WITH '/v2/visitas'
  AND ERROR_CODE = 'visita_escritura_reintentos_agotados'
ORDER BY RECEIVED_AT DESC;
```
Control positivo: la misma consulta con `ERROR_CODE =
'visita_compromiso_distinto'` (o cualquier código que ya tenga filas) tiene
que devolver filas. Una fila con `STATUS = 'new'` es una alerta el mismo día.
SIN MEDIR: la consulta no se ha corrido en ninguna base.

**Reversa:** `config/visitas_envio` → `modo: "v2_actual"` (el envío de hoy
sigue en el APK durante P1; solo vale si 2.0 se midió), o el APK anterior.

### Paso 3 — app P1 a la flota

- Publicar con `release_apk.py --prod` (simulacro primero; el payload trae solo
  `LATEST_VERSION` y `APK_URL`, nunca `baseURL`). **Escritura en producción
  (excepción explícita a "producción es solo lectura"):** `--apply` escribe
  `LATEST_VERSION` y `APK_URL` en el Firestore de producción. La corre el dueño. Versión mínima con
  `:core:appgate` cuando el dueño decida forzar.
- **Avanza si:** adopción ≥ 95 % y las mismas métricas del paso 2 durante
  7 días. La adopción se lee de `app_logs`/`app_events` (versión por correo,
  UTC), no de `collect`. Comando: POR PREPARAR.
- **Reversa:** igual que el paso 2.
- **Pendientes en cero** (regla del paso 2.1) rige para cada teléfono de la
  flota que se retire, se reemplace o se reinicie de fábrica.
- **Tarea 20** (retiro de `VisitUploadClassifier` y del modo `v2_actual`):
  solo después de **7 días estables en v3** en la flota. Antes de eso, el modo
  `v2_actual` es la reversa y no se borra.

### Lo que este runbook no verifica

- Ningún comando de producción de aquí se ha corrido. Las únicas escrituras
  en producción que prevé el runbook son las del dueño: el binario (paso 1),
  `config/visitas_envio` (paso 2.0 y reversa) y `release_apk.py --prod`
  (paso 3). Los que existen en el
  repo: `scripts/medicion/visitas-p1-prod.bat` y sus `.sql`. Los marcados POR
  PREPARAR no existen.
- E-VIS-008, E-VIS-009 y E-VIS-010 siguen sin medir; E-VIS-005 y E-VIS-011
  siguen en FALTA EVIDENCIA en la compuerta antes de P1.
- La regla "pendientes en cero" (paso 2.1) no se ha ejercido en un cambio de
  teléfono real, y la pantalla de pendientes no cuenta las fotos de visitas ya
  entregadas: hoy esa mitad se mide con el depurador remoto.
- La lectura de `config/visitas_envio` con las reglas de producción, el formato
  del log de producción y la reversa del binario en dev: sin medir.

### E-VIS-113 · Reenviar el mismo UUID de una visita con otra ubicación devuelve la original sin tocarla

- **Nivel:** MEDIDO · **Fecha:** 2026-10-27 · **Dónde:** dev (Firebird real, `WithTestTransaction`, rollback)
- **Medido:** `POST /v2/visitas` con `lat=0,lng=0` y luego el mismo UUID con `19.432608,-99.133209`: ambos responden **201**; el segundo devuelve `lat:0,lng:0`; la fila queda en 0,0 y hay 1 fila. No actualiza, no da 409 ni 422. Control positivo: el primer POST sí escribe (201 y fila creada), y `TestE2E_Visitas_EVIS113_ReenvioMismoUUIDNoCambiaLaUbicacion` pasa a rojo si el reenvío cambiara la fila.
- **Consecuencia:** el reenvío idempotente NO puede llevar una ubicación tardía; se usa E-VIS-114.

### E-VIS-114 · Ubicación tardía de una visita: `PATCH /v2/visitas/{id}/ubicacion`

- **Nivel:** MEDIDO (dev) · **Fecha:** 2026-10-27 · **Estado:** ABIERTA hasta desplegar
- **Problema:** el teléfono sube la visita en 0,0 cuando no tiene ubicación al capturarla; si la obtiene después, el servidor se quedaba en 0,0 y el mapa de desempeño no la usaba.
- **Arreglo** (`feat/visitas-ubicacion-tardia`): `UPDATE MSP_VISITAS SET LAT=?,LNG=? WHERE ID=? AND LAT=0 AND LNG=0`. Solo cambia una visita que sigue en 0,0; nunca mueve una ubicación puesta, nunca inserta (id desconocido: 404) y rechaza 0,0, NaN/Inf y fuera de rango (422). Idempotente. La tabla no tiene columnas de auditoría: no hay marca de tiempo que ligar. No toca tablas de dinero.
- **Medido:** mutantes rojos al revertir: sin la guarda `LAT=0 AND LNG=0` (1 E2E), sin validación (3), sin la regla 0,0 (3), sin la ruta (2). Un mutante (quitar el chequeo de campo ausente en el handler) sobrevive porque Huma ya exige los campos: equivalente.
- **Sin verificar:** despliegue; contra Firebird de producción.

### E-VIS-115 · LÍMITE CONOCIDO: el PATCH de ubicación tardía no verifica que la visita sea del cobrador autenticado

- **Nivel:** LEÍDO · **Fecha:** 2026-10-27 · **Estado:** ABIERTA (límite conocido, sin migración por ahora)
- **Límite:** `PATCH /visitas/{id}/ubicacion` (E-VIS-114) no comprueba que la visita pertenezca al cobrador autenticado. `MSP_VISITAS` no guarda `CREATED_BY`, `CurrentUser` no trae `cobrador_id` y los GET de visitas tampoco filtran por dueño. Otro cobrador con el permiso de escritura y el UUID podría fijar la ubicación de una visita ajena.
- **Alcance del daño:** una sola vez y solo si la fila sigue en 0,0 (`WHERE ... AND LAT=0 AND LNG=0`); nunca sobrescribe una ubicación puesta. No toca tablas de dinero.
- **Resolución:** junto con E-VIS-068 (autorización por zona/usuario, pendiente del dueño). No hay migración ahora (decisión del coordinador, 2026-10-27).
- **Qué lo volvería MEDIDO:** una prueba E2E con dos cobradores que muestre el PATCH ajeno aceptado; no se ejecutó.
