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

**Siguiente identificador libre: `E-VIS-023`.** (`E-VIS-018` lo reserva el
plan P1 para el caos, `E-VIS-019` el plan P2 para `MON$TIMESTAMP`,
`E-VIS-020` lo usa la rama de la Tarea 6b y `E-VIS-022` la de la Tarea 5;
verificado con `grep` en todas las ramas y worktrees el 2026-10-17.)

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
  entrada): el supuesto que la justificaba no se sostiene.

### E-VIS-004 · `cleanupBlobs` puede borrar el archivo de una fila confirmada por otro intento (H11)

- **Nivel:** INFERIDO · **Estado:** VIGENTE
- **Leído:** 2026-10-15, clave determinista `RCI:72-77`; limpieza
  `RCI:126-128`, `:245-250`.
- **Qué lo vuelve MEDIDO:** prueba de concurrencia con falla inyectada en la
  segunda transacción y verificación del archivo (P1 Tarea 4).
- **Lo usa:** P1 Tarea 4.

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
| Q7 · ¿La base de Room entra en Auto Backup? | E-APP-073 | FALTA EVIDENCIA | Medir en emulador (`bmgr backupnow` + reinstalación) antes de la Tarea 15. |
| Q8 · ¿OkHttp reintenta el POST por su cuenta? | E-APP-075 | SOSTIENE | — |
| Q9 · ¿Escribe alguien más en `MSP_VISITAS`? | E-VIS-011 | FALTA EVIDENCIA | Controles B y C MEDIDOS en dev (2026-10-17). Solo falta producción: Q6 y el muestreo como SYSDBA, con todas las muestras válidas (`CONEXIONES_DEL_API` > 0). |

Mientras Q4, Q5, Q7 o Q9 no lleguen a SOSTIENE, la compuerta sigue
**DETENIDA** para lo que dependa de esas entradas (`CLAUDE.md` §8).
