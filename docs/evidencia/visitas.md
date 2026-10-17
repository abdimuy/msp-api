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

**Siguiente identificador libre: `E-VIS-018`.**

---

### E-VIS-001 · El teléfono marca enviada una visita sin prueba del servidor (H1)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Leído:** 2026-10-15, `VUC:66-100` (409 → DONE en :86, 5xx →
  RETRY_THEN_DONE en :92, 4xx → DONE en :95); `PVW:116-147`;
  `DEFAULT_MAX_ATTEMPTS = 10` (`PVW:297`). Pruebas que fijan el defecto:
  `PendingVisitsWorkerV2Test` `v2_422_validation_marks_done_because_captured_server_side`,
  `v2_403_marks_done`, `v2_5xx_at_cap_marks_done`.
- **Medido:** 2026-10-17, Robolectric en la Mac del desarrollador, `msp-app-kt`
  rama `feat/visitas-p1-t02` (base `feat/diagnostico-envio` `eaa87e5c`),
  `MedicionesEnvioVisitasTest` › `E-VIS-001 un 500 sin cabecera en el intento 10 marca la visita enviada`
  (worker real, API falso que lanza HTTP 500 sin `X-Intent-Captured`,
  `maxAttempts = 10`):
  - `MEDICION E-VIS-001 500 intento 1 -> Retry GUARDADO=0`
  - `MEDICION E-VIS-001 500 intento 10 -> Success {mOutputData=Data {}} GUARDADO=1`
- **Control positivo:** el mismo 500 en el intento 1 no marca (arriba), y un
  2xx sí marca: `MEDICION E-VIS-001 control 2xx -> Success … GUARDADO=1`.
- **Lo usa:** P1 (quitar `VisitUploadClassifier` del modo v3; Tareas 9 y 11).
  El tiempo hasta ese décimo intento es E-APP-071 (~4.26 h).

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
- **Lo que sí rige (MEDIDO, misma corrida):**
  `TestE2E_EVIS003_PostVisitasSobreElBodyLimitGlobal`, con
  `middleware.BodyLimit(10 MiB)` delante del router (el de `cmd/api/server.go:203`,
  `HTTP_MAX_BODY_SIZE_MB` = 10 por omisión, `config.go:428`):
  `10485760 bytes -> HTTP 422` (control: cabe) y
  `10485761 bytes -> HTTP 500 … "cannot read request body"`. **No es 413**:
  `http.MaxBytesReader` corta y Huma convierte el error en 500
  (`HUMA:2131-2137`), aunque el comentario de `middleware.go:170-171` promete
  413. Con E-VIS-001, hoy ese 500 se reintenta y en el intento 10 **suelta** la
  visita.
- **Sin verificar:** la cadena completa de producción (la captura de failed
  intents de `/v2/visitas` va entre el `BodyLimit` y el router y lee el cuerpo
  con su propio tope, `failedintent.go:1224`); qué código ve el teléfono y si
  queda fila en la bandeja para un cuerpo > 10 MiB no se midió. Tampoco cuánto
  pesa hoy la visita más grande (Q4, E-VIS-008).
- **Qué la volvería cierta:** declarar `MaxBodyBytes` en la operación
  `crear-visita` (`RTS:194-207`).
- **Lo usa:** P1 Tarea 6 (`MaxBodyBytes` explícito, condicionado a esta
  entrada): el supuesto que la justificaba no se sostiene.

### E-VIS-004 · `cleanupBlobs` puede borrar el archivo de una fila confirmada por otro intento (H11)

- **Nivel:** MEDIDO el mecanismo (dev, en proceso, con fallas inyectadas); que
  se alcance en el servidor real sigue INFERIDO (compuerta "antes" 2026-10-17:
  PARCIAL) · **Estado:** VIGENTE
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
  `go test ./internal/visitas/app/ ./internal/visitas/infra/visitashttp/ ./internal/ventas/infra/storage/ -run EVIS004 -count=1 -v`
  → `PASS`. Interleaving: el intento A guarda su foto en la clave K; dentro de
  la ventana de A (antes de su transacción, o en el `Store` de una foto
  posterior) corre completo el intento B —misma visita, misma foto—, cuya
  lectura previa no ve nada, guarda en la **misma** K y confirma su fila; luego
  A falla y su limpieza borra K.
  - Capa HTTP, clave real de hoy
    (`TestHTTP_CrearVisita_Multipart_EVIS004_IntentoFallidoBorraElBlobConfirmado`):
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
  su ruta, EISDIR):
  - `fallaElMeta=true errA=storage_meta_write_failed: … is a directory blobSigue=false`
  - **Control:** `fallaElMeta=false errA=<nil> blobSigue=true`.
  En producción la causa del `.meta` fallido sería otra (disco lleno,
  permisos); no se midió. Con una clave por intento, el `Remove` solo afecta a
  la del intento.
- **Orden (c), sin medir aún (INFERIDO):** A está dentro de su transacción con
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
- **Sin verificar:** la ventana real en producción. Lo medido es el mecanismo,
  en proceso; no se midió con qué frecuencia el teléfono manda B mientras A
  sigue vivo en el servidor (requiere que A siga ejecutando después de que el
  teléfono lo abandone: p. ej. un `ExecContext` de firebirdsql que no responde
  al `ctx`, o un disco lento), ni cuántas filas de `MSP_VISITAS_IMAGENES`
  apuntan hoy a un archivo inexistente (Q4c, E-VIS-008). Tampoco se midió el
  efecto lateral de que B **sobrescribe** la K de A con sus bytes aunque nada
  falle.
- **Qué la refutaría:** que la prueba HTTP, con la clave que arma hoy
  `newStorageKeyVisita`, deje `blobDeBSigue=true` en las filas con falla.
- **Lo usa:** P1 Tarea 4 (nonce por petición en la clave). Las filas con falla
  de la prueba HTTP afirman hoy el defecto (`wantBlobDeB: false`); el arreglo
  las cambia a `true` y desde entonces son la prueba roja al revertir.

### E-VIS-005 · Cuántas visitas rechazadas hay en la bandeja, por código, y cuántas no están en `MSP_VISITAS` (Q1)

- **Nivel:** LEÍDO (consulta lista) · **Estado:** PENDIENTE de control positivo en dev y de producción
- **Consulta:** Q1a/Q1b/Q1c de `scripts/medicion/visitas-p1-prod.sql`
  (copiadas de spec §10).
- **Corrida en dev (sin control positivo, no es hallazgo):** 2026-10-17
  17:16 UTC, contenedor `mueblera-firebird`, `scripts/medicion/visitas-p1-dev.sql`,
  sin ningún `SQLSTATE`: Q1a sin filas; Q1b `FILAS 0`, `LLAVES 0`; Q1c
  `PERDIDAS_EN_BANDEJA 0`. Un cero sin control no prueba nada.
- **Control positivo pendiente (escribe en dev; no autorizado aún):** provocar
  un 422 de visita contra el API dev con `Idempotency-Key`
  `11111111-1111-4111-8111-111111111111` y ver que aparece en Q1a, sube Q1b y
  Q1c en 1; luego borrar la fila con
  `scripts/medicion/visitas-p1-dev-control-a-limpieza.sql` (previo
  `visitas-p1-dev-control-a-ver.sql` para descartar conexiones zombi).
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

- **Nivel:** LEÍDO (consulta lista) · **Estado:** PENDIENTE de control positivo en dev y de producción
- **Consulta:** Q6a/Q6b en `scripts/medicion/visitas-p1-prod.sql`.
- **Corrida en dev (sin control positivo, no es hallazgo):** 2026-10-17
  17:16 UTC, sin `SQLSTATE`: Q6a `N 0`, `DESDE <null>`, `HASTA <null>`; Q6b
  `MON$REMOTE_PROCESS <null>`, `N 3` (conexiones internas del motor). Contexto
  (consulta suelta, misma hora): `MSP_VISITAS` en dev tiene 226,759 filas de
  todas las fechas, versión `4` = 226,753 y `3` = 6.
- **Control positivo pendiente (escribe y revierte en dev; no autorizado
  aún):** `scripts/medicion/visitas-p1-dev-control-b.sql` inserta un id con
  versión `1` dentro de una transacción, corre Q6a (debe subir en 1), hace
  `ROLLBACK` y verifica que no quedó nada.
- **Producción:** pendiente (dueño). Un proceso de Node en Q6b es señal de
  alerta.
- **Lo usa:** P1 (confía en que solo este API escribe) y P2.

### E-VIS-012 · Desfase de reloj Go↔Firebird en el servidor de producción

- **Nivel:** SUPUESTO · **Estado:** PENDIENTE
- **Qué lo vuelve MEDIDO:** comparar en el servidor de producción la hora de Go
  y `CURRENT_TIMESTAMP` de Firebird (solo lectura).
- **Lo usa:** P2 (marca segura por tiempo, spec §5.4.4).

### E-VIS-013 · La marca segura por tiempo entrega el commit tardío; sin ella no

- **Nivel:** INFERIDO · **Estado:** VIGENTE
- **Leído:** spec §5.4.4.
- **Qué lo vuelve MEDIDO:** prueba de dos transacciones en dev.
- **Lo usa:** P2.

### E-VIS-014 · `DATE` ida y vuelta sin corrimiento

- **Nivel:** INFERIDO · **Estado:** VIGENTE
- **Leído:** spec §5.1.1.
- **Qué lo vuelve MEDIDO:** prueba en dev con dos `TZ`.
- **Lo usa:** P2 (decisión `DATE` vs `CHAR(10)`).

### E-VIS-015 · `PLAN` del predicado de bajada y su costo por zona

- **Nivel:** SUPUESTO · **Estado:** PENDIENTE
- **Qué lo vuelve MEDIDO:** `SET PLANONLY` en dev y producción (spec §5.4.2).
- **Lo usa:** P2.

### E-VIS-016 · El orden de `ID` es igual en `CHARACTER SET NONE` (prod) y `ASCII` (dev)

- **Nivel:** INFERIDO · **Estado:** VIGENTE
- **Leído:** dev `CHAR(36) CHARACTER SET ASCII` (`000047_create_msp_visitas.up.sql:71`);
  producción `NONE` según spec §9.2.
- **Qué lo vuelve MEDIDO:** consulta de orden en ambos.
- **Lo usa:** P2 (cursor par).

### E-VIS-017 · Hueco de commit tardío en el sync de pagos (hallazgo lateral, DA-17)

- **Nivel:** INFERIDO · **Estado:** VIGENTE
- **Leído:** spec §5.4.4.
- **Qué lo vuelve MEDIDO:** prueba de dos transacciones contra el sync de pagos
  en dev. Solo se registra; no se arregla aquí.
- **Cruce:** se registra también como E-COB-031 en cobranza.md cuando se mida; no se arregla en este trabajo
- **Lo usa:** nadie en visitas; aviso para cobranza.
