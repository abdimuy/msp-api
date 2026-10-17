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

**Siguiente identificador libre: `E-VIS-025`.** (E-VIS-023 sin asignar por el
coordinador; E-VIS-024 asignado a la Tarea 6b. E-VIS-018 reservado para el caos
de P1, Tarea 18; E-VIS-019 reservado por P2 para `MON$TIMESTAMP`; E-VIS-020 es de la
Tarea 6b; E-VIS-021 de la Tarea 2 (esquema) y E-VIS-022 de la Tarea 5, asignados por el
coordinador el 2026-10-17.)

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
- **Control positivo pendiente (escribe en dev; no autorizado aún):** provocar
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

- **Nivel:** LEÍDO (consultas listas; discriminador con sensibilidad MEDIDA en dev) · **Estado:** PENDIENTE de control positivo en dev y de producción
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
- **Controles positivos pendientes (escriben y revierten en dev; no
  autorizados aún):** `scripts/medicion/visitas-p1-dev-control-b.sql` (id
  versión `1` para Q6a) y `scripts/medicion/visitas-p1-dev-control-c.sql`
  (fila "como Node": insert directo con `NOTA = ''` y `COBRADOR` con espacio
  final; Q6c debe subir en 1 dentro de la transacción y no quedar nada tras
  el `ROLLBACK`).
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
| Q5 · Visitas rechazadas en la bandeja que no están en `MSP_VISITAS` | E-VIS-005 | FALTA EVIDENCIA | Correr Q1 en producción y el control A en dev (escribe; espera al dueño). |
| Q6 · ¿El reencolado tiene tope y orden? | E-APP-072 | SOSTIENE | — |
| Q7 · ¿La base de Room entra en Auto Backup? | E-APP-073 | FALTA EVIDENCIA | Medir en emulador (`bmgr backupnow` + reinstalación) antes de la Tarea 15. |
| Q8 · ¿OkHttp reintenta el POST por su cuenta? | E-APP-075 | SOSTIENE | — |
| Q9 · ¿Escribe alguien más en `MSP_VISITAS`? | E-VIS-011 | FALTA EVIDENCIA | Correr Q6 y el muestreo en producción como SYSDBA, con todas las muestras válidas (`CONEXIONES_DEL_API` > 0), y los controles B y C en dev (escriben; esperan al dueño). |

Mientras Q4, Q5, Q7 o Q9 no lleguen a SOSTIENE, la compuerta sigue
**DETENIDA** para lo que dependa de esas entradas (`CLAUDE.md` §8).
