# Evidencia — cliente Android (`msp-app-kt`)

Registro de hechos y su prueba para la app del cobrador. **Las afirmaciones del
cliente Android viven aquí y no en el otro repo**, para no partir el registro:
casi todas cruzan la frontera (el sync, el `?desde=`, los ids) y separarlas
obliga a leer dos libros mayores para entender un solo defecto.
`msp-app-kt/docs/evidencia.md` es un puntero a este archivo.

El diseño y las reglas viven en
[`../registro-de-evidencia.md`](../registro-de-evidencia.md).

## Los cuatro niveles

| Nivel | Qué significa | Qué tiene que enseñar |
|---|---|---|
| **MEDIDO** | Se ejecutó y hay salida | La salida, el comando o la consulta, la fecha, **dónde** (dev / producción / prueba) y un **control positivo** |
| **LEÍDO** | Está escrito en el código | `archivo:línea`. No se ejecutó |
| **INFERIDO** | Se deduce de lo leído | De qué se deduce, y **qué lo volvería MEDIDO** |
| **SUPUESTO** | Nadie lo revisó | Nada. Es una creencia, y se marca como tal |

**Regla dura:** ningún cambio que toque dinero puede apoyarse en una afirmación
por debajo de **MEDIDO**. Si está en INFERIDO, primero se mide; si no se puede
medir, no se cambia. Una ausencia no es un hallazgo hasta enseñar el control
positivo que demuestre que la búsqueda habría encontrado el caso.

## Cómo se cita desde el código

El identificador (`E-APP-007`) es el puente. Se cita desde el comentario que
explica la trampa, desde el nombre de la prueba que la guarda y desde el mensaje
del commit que la cierra:

```kotlin
@Test fun `no borra por ausencia si la lista del servidor vino vacia`() // E-APP-002
```

```
fix(cobranza): acotar la enumeración local a la ventana del cobrador

Cierra E-APP-001.
```

Los números son correlativos y **nunca se reutilizan ni se renumeran**. Lo
refutado **no se borra**: cambia de estado a REFUTADA y se queda.

> **Nota sobre los `archivo:línea`.** Las citas de abajo se reverificaron
> abriendo cada archivo el 2026-09-23 sobre la rama `feat/notas-visibles` del
> checkout principal. Varias corrigen por unas líneas lo que decía
> `msp-app-kt/docs/inicializar-semana.md`; donde eso pasa, se anota.

**Siguiente identificador libre: `E-APP-058`.**

> **Tercera tanda (2026-09-24).** `E-APP-029 … E-APP-047`. Es la primera tanda
> con **mediciones en un aparato**: el teléfono de `javier.gil.perez@msp.com`
> (samsung SM-A155M, Android 16, app **2.18.1**), leído el **2026-09-24
> 16:41:56 UTC** por el depurador remoto, **sólo `SELECT`**, con canario contra
> el truncamiento en cada consulta que podía cortarse (ver **E-INF-008** en
> `infra.md`: el depurador **no anuncia** que cortó). La salida cruda **no está
> en el árbol**; las cifras vienen del informe de esa lectura, igual que
> E-APP-020 y E-APP-025. Lo LEÍDO de esta tanda se verificó abriendo cada
> archivo el 2026-09-24 sobre la rama `feat/notas-visibles` del checkout
> principal de `msp-app-kt` (`d88dfb8c`), y lo MEDIDO por `git` se corrió aquí.
>
> La misma tanda **corrige cuatro fichas sembradas el 2026-09-23**
> —E-APP-010, E-APP-020, E-APP-022 y E-APP-024— y **enlaza** E-APP-022 con
> E-COB-014, que se contradecían sin que ninguna lo dijera. Ninguna se borró.

> **Segunda tanda (2026-09-23, tarde).** `E-APP-010 … E-APP-019` salieron de la
> primera corrida de la compuerta previa de `CLAUDE.md` §8, que **detuvo** un
> cambio en el reconciliador; el registro de esa corrida está al final del
> archivo. `E-APP-020 … E-APP-028` salieron del **defecto de campo del mismo
> día** —el cobrador que no podía condonar y veía −$3,000—, con dos hipótesis
> **REFUTADAS** (E-APP-026, E-APP-027) y una corrección de fechas de despliegue
> (E-APP-028). Las citas se verificaron abriendo cada archivo en la rama
> `feat/notas-visibles` del checkout principal de `msp-app-kt`. **Nada se midió
> en un aparato**: lo MEDIDO de esta tanda es `grep`, `git` y el censo de
> producción de E-APP-025.

---

### E-APP-001 · El reconciliador borra por ausencia y enumera lo local por zona sin ventana

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:**
  - `core/database/.../dao/payment/PaymentDao.kt:718-721` —
    `SELECT ID FROM Payment WHERE ZONA_CLIENTE_ID = :zonaId ORDER BY CAST(ID AS INTEGER) ASC`.
    **Sin filtro de fecha: enumera todo el histórico de la zona.**
  - `app/.../core/sync/cobranza/CobranzaReconciler.kt:300-302` — el mismo
    `getActiveIDsByZona` alimenta `localPagoIds`.
  - `CobranzaReconciler.kt:304` — `val pagoPhantoms = localPagoIds - serverPagoIds`
  - `CobranzaReconciler.kt:308-310` — `paymentDao.deleteByIDs(...)` sobre esos
    fantasmas.
- **Por qué es dinero:** el conjunto del servidor **sí** aplica la ventana
  (`?desde=`) y además filtra por la **venta**, no por el pago. Una venta saldada
  sale del conjunto del servidor **con todas sus filas de pago**, y la resta las
  clasifica como fantasmas.
- **Corrección mínima conocida:** acotar `getActiveIDsByZona` a la misma ventana
  que se manda como `?desde=` (ver `msp-app-kt/docs/inicializar-semana.md`).
- **Contradice:** el cuidado explícito de
  `core/database/.../dao/sale/SaleDao.kt:392-394`, que dice que
  `deleteSaldadasFueraDeVentana` **no toca `Payment`** porque *"el histórico de
  pagos se conserva por normativa SAT y para los reportes"*. El reconciliador lo
  deshace por otra puerta.
- **SUPUESTO, sin medir:** cuántas filas se pierden por cobrador por semana.
  Requiere leer un Room de campo.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** cambia el filtro del servidor o se acota la enumeración local

### E-APP-002 · Con `has_more=true` y página vacía el cliente corta el ciclo y **sigue adelante a borrar**

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `app/.../core/sync/cobranza/CobranzaReconciler.kt:436-448`
  (cuerpo de `fetchAllServerIds`). La línea **445** es
  `if (!page.has_more || page.ids.isEmpty()) break`, y la función **retorna el
  `result` parcial** en la línea 448.
- **Contradice — el comentario que miente**, líneas 441-444, literal:

  > `// Defensa: si el server dice has_more=true pero manda una página`
  > `// vacía (bug del server), `last()` lanzaría NoSuchElementException`
  > `// y el outer try/catch lo convertiría en Error silencioso. Cortar`
  > `// el loop es safer — el siguiente reconcile reintentará desde 0.`

  El comentario vende el `break` como defensa. Lo que hace es entregar un
  conjunto del servidor **truncado** al llamador de la línea 294, que en la
  línea 304 resta y en la 310 **borra**. No aborta la pasada, no marca el
  resultado como parcial y no espera al siguiente reconcile: borra ahora, con
  datos incompletos.
- **Por qué es dinero:** cuanto más temprano venga la página vacía, más pagos
  quedan fuera de `serverPagoIds` y más filas se clasifican como fantasmas.
- **Qué lo volvería MEDIDO:** un test con un `MockWebServer` que conteste
  `has_more=true` con `ids=[]` y compruebe que no se borra nada.
- **Guardada por:** — (sin prueba todavía). **Es la prueba que más falta.**
- **Precisión del 2026-09-23 (tarde), sin cambiar el estado:** el **disparador**
  —una página vacía con `has_more=true`— **no es alcanzable por HTTP hoy**. Ver
  **E-COB-013** en `cobranza.md`: el `limit` tiene `minimum:1` y el servidor mapea
  `<= 0` al default de 5000. La trampa del cliente es real y sigue VIGENTE, pero
  es **latente**: la espera a que el servidor cambie. El riesgo **alcanzable hoy**
  por esta misma ruta es otro y no necesita ningún bug del servidor: la lista
  **legítimamente vacía** (`ids=[]`, `has_more=false`), que el cliente también
  convierte en "todo lo local es fantasma" — E-APP-014, y es justo lo que
  `CobranzaReconcilerTest.kt:293-314` afirma como correcto.
- **Caduca si:** `fetchAllServerIds` deja de cortar en seco o el llamador
  aprende a distinguir un conjunto parcial

### E-APP-003 · Para pagos no existe poda local por ventana; para ventas sí

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, sobre el checkout principal de `msp-app-kt`
- **Cómo:** `grep -n "DELETE FROM" PaymentDao.kt` devuelve **siete** sentencias:
  `:584` (por `DOCTO_CC_ACR_ID` + `GUARDADO_EN_MICROSIP=1`), `:598` (por id),
  `:606` (por lista de ids), `:674` y `:696` (los dos `deleteLegacyTwins*`),
  `:879` (`DELETE FROM payment`, borrado total) y `:890` (sólo sincronizados).
  **Ninguna acota por fecha.**
- **Control positivo:** el mismo grep sobre `SaleDao.kt` **sí** encuentra la poda
  por ventana: `:398-409`, `deleteSaldadasFueraDeVentana(fechaIso)`, con
  `Payment.FECHA_HORA_PAGO >= :fechaIso` en el `NOT EXISTS`.
- **Consecuencia:** el único mecanismo que reduce el histórico de `Payment` es el
  borrado por ausencia de E-APP-001 — un camino que nadie diseñó como poda.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** se agrega una poda por ventana a `PaymentDao`

### E-APP-004 · Dos cerrojos protegen el dinero sin subir

- **Nivel:** LEÍDO · **Estado:** VIGENTE · **NO TOCAR**
- **Leído:** 2026-09-23
- **Cerrojo 1 — bloqueo por pagos pendientes:**
  `app/.../features/auth/viewModels/AuthViewModel.kt:122-127`. Si
  `paymentStore.getPendingPayments()` no viene vacío, `updateStartOfWeekDate()`
  corta con `ResultState.Error("Hay N pagos pendientes")` y **retorna antes** de
  tocar Firestore. *(`inicializar-semana.md` lo citaba como `:120-125`; el rango
  exacto hoy es `:122-127`.)*
  El cerrojo hermano de visitas está en `:128-133`.
- **Cerrojo 2 — el filtro de ids no numéricos:**
  `CobranzaReconciler.kt:115` (`localIds = paymentDao.getActiveIDsByZona(zona).mapNotNull { it.toIntOrNull() }`)
  y `:300-302` (el mismo filtro en `reconcilePagosViaIds`), documentado en el
  comentario de `:297-299`. Un pago capturado offline tiene id UUID y por eso
  **nunca se cuenta como fantasma**. *(`inicializar-semana.md` los citaba como
  `:119-121` y `:296-298`; los rangos exactos hoy son `:115` y `:300-302`.)*
- **Por qué NO se tocan:** relajar el cerrojo 2 a aceptar UUID **borra dinero**
  capturado y no subido. El cerrojo 1 es lo único que impide abrir la semana
  encima de pagos que todavía viven sólo en el teléfono.
- **Guardada por:** el cerrojo de visitas sí tiene prueba
  (`RetiroDelDialogoDeVisitaTest.kt`); los dos de arriba, no.
- **Caduca si:** cambia el formato de los ids locales

### E-APP-005 · El botón de semana reescribe `FREC_PAGO` a `SEMANAL` por un mapeador de 37 argumentos posicionales

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **La cadena:**
  1. `AuthViewModel.kt:144-152` — lee **todas** las ventas
     (`salesStore.getAll()`), las copia con `ESTADO_COBRANZA = PENDIENTE` y
     llama `salesStore.saveAll(...)`. La copia pasa por
     `.toSale().toEntity()`.
  2. `app/.../data/models/sale/SaleMappers.kt:7-45` — `Sale.toEntity()` son
     **37 argumentos posicionales sin nombre** (líneas 8 a 44).
  3. **Línea 44**, el último: `FREC_PAGO?.name ?: FrecuenciaPago.SEMANAL.name`.
     Cualquier frecuencia nula resuelve a `SEMANAL` **al pasar por el mapeador**,
     no al capturarla.
  *(`inicializar-semana.md` citaba `SaleMappers.kt:7-42`; el rango exacto es
  `:7-45`.)*
- **Por qué importa:** `FREC_PAGO` pesa en el ponderado de la Meta de la semana.
  El botón, que dice abrir la semana, reescribe en silencio la frecuencia de
  cobro de toda la cartera.
- **Corrección conocida:** sustituir `replaceAll` por un `UPDATE` dirigido — la
  forma ya existe, hermana de `SaleDao.kt:316-326`. Con eso el mapeador de 37
  argumentos deja de correr.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** cambia la firma de `SaleEntity` o el botón deja de usar
  `toEntity()`

### E-APP-006 · El botón de semana no toma `CobranzaWriteMutex`

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, sobre el checkout principal de `msp-app-kt`
- **Cómo:** `grep -n "Mutex\|withLock" AuthViewModel.kt` → **cero aciertos**. El
  `getAll()` + `saveAll()` de `AuthViewModel.kt:144-152` escribe la tabla `sales`
  entera sin tomar ningún cerrojo.
- **Control positivo:** `grep -rn "CobranzaWriteMutex" --include='*.kt' .` **sí**
  encuentra a los dos escritores de cobranza que lo toman:
  `CobranzaReconciler.kt:79` y `CobranzaSyncManager.kt:69`, los dos vía
  `CobranzaWriteMutexProvider.get()`.
- **Consecuencia:** un `mergeVentas` que aterrice en medio del `deleteAll()` +
  `insertAll()` se pierde.
- **Nota al margen, LEÍDO:** `mergeVentas` **sí** preserva `ESTADO_COBRANZA`
  (`CobranzaSyncManager.kt:708-713`), pero `CobranzaReconciler.kt:387` **no** —
  hay un segundo camino que resetea estados sin que nadie lo pida. *(Pendiente
  de reverificar línea por línea; se hereda de `inicializar-semana.md`.)*
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** el botón se mueve a un caso de uso que sí tome el mutex

### E-APP-007 · Cero pruebas del botón de semana

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, sobre el checkout principal de `msp-app-kt`
- **Cómo:** `grep -rn "updateStartOfWeekDate\|onInitWeek\|HomeFooterSection" --include='*.kt' .`
  restringido a `src/test/` y `src/androidTest/` → **cero aciertos**.
- **Control positivo:** el mismo grep con `resolveStartWeekDate` **sí** encuentra
  `app/src/test/java/com/example/msp_app/features/home/screens/HomeStartWeekDateFallbackTest.kt`.
- **Consecuencia:** las afirmaciones E-APP-005 y E-APP-006 no tienen nada que las
  fije. Cualquier cambio al botón entra sin red.
- **Guardada por:** — por definición, nada
- **Caduca si:** aparece la primera prueba

### E-APP-008 · Room va en v33, y las dos ramas que se creían sin fusionar ya están en `main`

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, sobre el checkout principal de `msp-app-kt`
- **Cómo:**
  - `core/database/.../AppDatabase.kt:82` → `version = 33`.
  - `git branch --merged main` lista **`feat/campos-venta`** y
    **`feat/editar-venta-local`** entre las ramas ya contenidas en `main`. Para
    la primera hay además commit de integración explícito:
    `25308fd3 feat(cobranza): integra feat/campos-venta`. Para la segunda **no
    se buscó** el commit; la evidencia es sólo el `--merged`.
- **Control positivo:** el mismo `git branch --merged main` **deja fuera**
  `feat/meses-del-historial`, `feat/notas-visibles`, `feature/sale-kits`,
  `feature/nueva-venta-tests` y `features/payment-anomaly-detection`, así que el
  listado sí discrimina.
- **Contradice:** la nota de memoria *"Fila de contactos + editar venta antes de
  subir (20-sep) — ninguna pusheada; ambas suben Room a v30"*. Room ya no está en
  v30 y las ramas ya no están fuera.
- **Por qué importa:** planear una migración de Room "desde v30" hoy produce una
  migración que no aplica.
- **Guardada por:** — (no aplica; es estado del repositorio, no del código)
- **Caduca si:** sube la versión de Room o se fusionan más ramas

### E-APP-009 · El API ya sirve `fecha_inicio_semana` desde `FECHA_CARGA_INICIAL`, y la app Android no lo consume

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, sobre los dos checkouts principales
- **Lado servidor (LEÍDO):**
  - `msp-api/internal/rutas/infra/rutasfirestore/calendario_client.go:54` — lee
    `data["FECHA_CARGA_INICIAL"]` de Firestore.
  - `msp-api/internal/rutas/infra/rutashttp/dto.go:44` y `:59` — lo expone como
    `json:"fecha_inicio_semana"`, documentado como *"Inicio de ventana del
    usuario (FECHA_CARGA_INICIAL, RFC3339 UTC)"*.
- **Lado app (MEDIDO):** `grep -rn "v2/rutas" --include='*.kt' .` sobre
  `msp-app-kt`, excluyendo `/build/`, → **cero aciertos**.
- **Control positivo:** el mismo grep con `v2/cobranza` encuentra los canales que
  la app sí usa: `V2CobranzaApi.kt:22`, `:31`, `:40`, los dos streams SSE de
  `CobranzaSseSubscriber.kt:181` y `:193`, y las pruebas E2E.
- **Consecuencia:** el consumidor de `fecha_inicio_semana` es **el escritorio**.
  Cuando el cobrador presiona el botón de semana, el número semanal que ve la
  oficina se mueve sin que nadie en la oficina lo sepa ni pueda auditarlo.
- **Sin verificar:** si el escritorio efectivamente lo consume — no se revisó ese
  repositorio. **SUPUESTO.**
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** la app empieza a llamar `/v2/rutas/*`

### E-APP-010 · Los ~~dos~~ **TRES** borrados sin trocear del reconciliador, contra el tope de 999 de SQLite

> **CORREGIDA el 2026-09-24 — eran tres, no dos, y el que faltaba es el peor.**
> **Qué se creyó y por qué parecía razonable:** la ficha se escribió recorriendo
> los dos borrados **de fantasmas** (`:310` pagos, `:374` saldos), que son los
> que la compuerta estaba auditando y los únicos que el título del cambio
> propuesto nombraba. Los dos citados **son correctos**. Lo que no se miró fue
> el tercer `deleteByIDs` del mismo archivo, que no borra fantasmas sino
> **gemelos UUID** y por eso no cayó en la búsqueda: está dentro de
> `collapseUuidTwins`, una función que la ficha leyó como *reparadora*, no como
> borradora. El título decía "los dos" y se volvió indistinguible de una cuenta
> verificada. La cuenta verificada es **tres**.

- **Nivel:** LEÍDO · **Estado:** VIGENTE (corregida 2026-09-24)
- **Leído:** 2026-09-23 (tarde) y reverificado el 2026-09-24, rama
  `feat/notas-visibles` del checkout principal de `msp-app-kt` (`d88dfb8c`)
- **Dónde — los tres:**
  - `app/.../core/sync/cobranza/CobranzaReconciler.kt:310` —
    `paymentDao.deleteByIDs(pagoPhantoms.map { it.toString() })`. **Sin
    `.chunked(...)`.**
  - `CobranzaReconciler.kt:374` — `saleDao.deleteByDoctoCcIds(saldoPhantoms.toList())`.
    **Sin `.chunked(...)`.** Las dos consultas son `IN (:ids)` directas:
    `PaymentDao.kt:606` y `SaleDao.kt:441`.
  - **EL QUE FALTABA — `CobranzaReconciler.kt:194`**, dentro de
    `collapseUuidTwins` (`:191-195`): `paymentDao.deleteByIDs(collapsed)`, donde
    `collapsed` es el resultado completo de `paymentDao.findCollapsibleUuidTwins()`
    (`:192`) — **una consulta sin `LIMIT`, sin ventana y sin cota**. Misma
    sentencia `IN (:ids)` de `PaymentDao.kt:606`. **Sin `.chunked(...)`.**
- **Por qué el tercero es el peor — y esto es nuevo (LEÍDO, 2026-09-24):**
  `collapseUuidTwins` tiene **dos sitios de invocación**, y el segundo está
  **dentro de una transacción**:
  - `CobranzaReconciler.kt:103` — `collapseUuidTwins(FASE_INICIO)`, fuera de toda
    transacción. Si revienta ahí, se lo come el `try/catch` de `:157-160` como
    los otros dos.
  - `CobranzaReconciler.kt:347` — `collapseUuidTwins(FASE_POST_BY_IDS)`, **dentro
    del `db.withTransaction { ... }` que abre en `:335`**, y la línea
    inmediatamente anterior, **`:346`, es
    `paymentDao.saveAll(alive.map { it.toEntity() })`**: el insert de los pagos
    que el canal `by-ids` acaba de **recuperar** del servidor.
    Un *"too many SQL variables"* en `:347` **revierte el `saveAll` de `:346`**.
    O sea: el desbordamiento no sólo falla el colapso — **deshace la
    recuperación de los pagos faltantes**, que es exactamente lo que el canal
    `by-ids` existe para hacer. Los borrados de `:310` y `:374` corren fuera de
    esa transacción y no tienen esa segunda consecuencia.
  - Que el colapso vaya en la misma transacción que el insert **es deliberado y
    correcto** — el KDoc de `:63` lo dice (*"colapsa su gemelo UUID en el mismo
    `withTransaction`"*) y es el invariante duro de `docs/COBRANZA-SYNC.md`. Lo
    que está mal no es la transacción: es el `IN (...)` sin trocear dentro de
    ella.
  - **El conjunto no tiene cota.** `pagoPhantoms` es `localPagoIds - serverPagoIds`
    (`:304`) y `saldoPhantoms` es `localSaldoIds - serverSaldoIds` (`:368`).
    `fetchAllServerIds` (`:433-449`) acumula **todas** las páginas en un solo
    `mutableSetOf`, y `PAGE_LIMIT = 5000` (`:452`) acota la página, no el
    acumulado. Del lado local no acota nada (E-APP-001).
  - `app/build.gradle.kts:79` — `minSdk = 24`.
  - `SqliteInParams.kt:3-20` — el KDoc dice que `SQLITE_MAX_VARIABLE_NUMBER` es
    **999** en el SQLite del framework para **todo** Android por debajo de API 31;
    `:21` es la constante compartida `SQLITE_MAX_IN_PARAMS = 900`.
- **Efecto — INFERIDO, no medido en ningún aparato:** en un teléfono < API 31 con
  más de ~900 fantasmas en una corrida, el `IN (...)` lanza *"too many SQL
  variables"*; la excepción la atrapa el `try/catch` de `CobranzaReconciler.kt:157-160`
  y `reconcileNow` devuelve `ReconcileOutcome.Error`. Como el reconciliador es sin
  estado entre corridas (`:428-431`, *"reconcile is stateless across runs by
  design"*), el siguiente tick repite la misma corrida y vuelve a fallar: el canal
  `by-ids` queda **muerto en ese teléfono, en silencio**.
- **Por qué es dinero:** `CobranzaReconcileWorker.kt:21-23` describe `reconcileNow()`
  como *"la única ruta que detecta pagos faltantes y los pide por el canal
  `by-ids`, que no tiene watermark: es la defensa robusta contra un servidor con
  el sync congelado"*.
- **No es observable en pruebas:** `SqliteInParams.kt:16-19` — *"Ninguna prueba
  puede detectar que falta el troceo: Robolectric corre sobre el SQLite de
  escritorio, cuyo tope es de decenas de miles."*
- **Contradice — MEDIDO (`git show 1d8ae40b`, 2026-09-23):** el commit `1d8ae40b`
  (2026-09-23 13:11, *"fix(cobranza): trocea los IN (...) de mergePagos, que
  tenían una fila de margen"*) editó **este mismo archivo** —16 líneas— y dejó las
  dos llamadas de arriba sin trocear. El arreglo cubrió `mergePagos` y
  `collapseLegacyTwins`; el borrado de fantasmas no.
- **Guardada por:** — y por `SqliteInParams.kt:16-19` ninguna prueba de Robolectric
  puede fijarlo. La red tendría que ser una prueba instrumentada o una revisión.
  **Esa frase del código es falsa como está redactada: ver E-APP-040.**
- **Precisión del 2026-09-24 — el defecto es LATENTE, no vigente:** el tope de
  999 vive por debajo de API 31 y **hoy no hay ningún teléfono en servicio por
  debajo de API 31** (E-APP-036, MEDIDO). Lo que **sí** alcanza el tamaño
  peligroso es el conjunto: 5,522 pagos en una sola zona, seis veces el tope
  (E-APP-034, MEDIDO). O sea: la bala existe y la cámara está cargada; lo que
  falta hoy es el aparato que la dispare, y `minSdk = 24` permite que entre uno.
- **Y el arreglo obvio es incorrecto:** `.chunked()` a secas sobre un `DELETE`
  cambia una sentencia por *N* y rompe la atomicidad. Ver **E-APP-041**.
- **Caduca si:** se trocean las **tres** llamadas o `minSdk` sube a 31

### E-APP-011 · La mitad destructiva del reconciliador no tiene apagador; la reparadora sí

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **El borrado corre siempre:** `CobranzaReconciler.kt:308-311` (pagos) y
  `:372-375` (saldos). La única condición es que el conjunto no esté vacío.
- **La reposición está condicionada:** `:317` y `:379`, los dos
  `if (ByIdsChunker.byIdsAvailable.get())`. Con el latch apagado, el `else`
  (`:350-356`) sólo escribe un log y deja los faltantes al cursor-sync.
- **El latch:** `ByIdsChunker.kt:33` (`val byIdsAvailable = AtomicBoolean(true)`),
  se fija a `false` en el **primer 404** (`:61-62`) y, según su propio KDoc
  (`:16-19`), **no se resetea hasta reiniciar el proceso** — *"proceso-level:
  intencional"*.
- **Orden y transacción:** el borrado ocurre **antes** de la reposición y **fuera**
  de su transacción. El `db.withTransaction { ... }` de `:335-348` envuelve sólo el
  insert y los dos colapsos de gemelos.
- **Consecuencia — INFERIDO:** un solo 404 del canal `by-ids` —un servidor viejo,
  una ruta renombrada, un despliegue a medias— deja al reconciliador **borrando
  sin reponer** durante toda la sesión, y nada en la app lo señala.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** el latch deja de ser de proceso, o el borrado pasa a
  condicionarse igual que la reposición

### E-APP-012 · Bucle pagos→ventas: borrar pagos borra ventas en el tick siguiente

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **Dónde:** `CobranzaSyncManager.kt:685-693` — en `mergeVentas`, si
  `saldo <= 0.0 && desdeIso != null`, la venta se conserva **sólo si**
  `paymentDao.countPagosDesde(dto.docto_cc_id, desdeIso) > 0`; si no,
  `saleDao.deleteByDoctoCcId` + `productDao.deleteByFolio` y `continue`.
  `PaymentDao.kt:752-760` — `countPagosDesde` es
  `SELECT COUNT(*) FROM Payment WHERE DOCTO_CC_ACR_ID = :doctoCcAcrId AND FECHA_HORA_PAGO >= :fechaIso`:
  **cuenta filas de `Payment`**.
- **Por qué es dinero:** lo que el reconciliador borra como fantasma (E-APP-001)
  son filas de `Payment`. Borrada la última fila en ventana de una venta saldada,
  el siguiente `mergeVentas` ya no la conserva y **la venta también desaparece**
  de la pantalla del cobrador. Es el incidente **2/2b** del catálogo de
  `docs/COBRANZA-SYNC.md` §10 —*"el pago que salda desaparece"* / *"la venta
  saldada desaparece"*, explicados en §5— reentrando por otra puerta: no por el
  filtro del servidor, sino por el borrado local.
- **Qué lo volvería MEDIDO:** una prueba de dos ticks —borrar el pago en el
  primero, correr `mergeVentas` en el segundo— que compruebe que la venta
  sobrevive.
- **Guardada por:** — (sin prueba todavía). Las pruebas que guardan 2 y 2b son del
  **servidor** (`TestE2E_SyncPagos_LaVentanaEsDeLaVenta_NoDelPago`,
  `TestE2E_ParidadCanales_Ventas`) y no ven este camino.
- **Caduca si:** `mergeVentas` deja de decidir por `countPagosDesde`

### E-APP-013 · Borrar un pago borra también su evidencia fotográfica

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **Dónde:** `core/database/.../dao/payment/PaymentImageDao.kt:82-86` —
  `huerfanasAnterioresA(limite)` es
  `SELECT * FROM pago_imagenes WHERE CREADA_EN < :limite AND PAGO_ID NOT IN (SELECT ID FROM Payment)`.
  Único llamador de producción: `app/.../data/pagos/ComprobantesDeAbonoAdapter.kt:280`,
  dentro de `barrerHuerfanos()` (`:273`), que además **borra el archivo del disco**
  (`:282-283`) antes de borrar la fila.
- **El cerrojo de antigüedad sólo lo retrasa:** el KDoc de `PaymentImageDao.kt:70-81`
  dice por qué existe la condición `CREADA_EN < :limite` — el **re-llaveado del
  sync** deja comprobantes un instante sin padre cuando `mergePagos` borra el pago
  capturado para reinsertarlo bajo su llave numérica. No contempla el borrado por
  ausencia: un pago borrado como fantasma no vuelve, y pasada la vejez el barrido
  se lleva su foto y el archivo.
- **Por qué es dinero:** el comprobante es la prueba de que el cobrador cobró.
- **Guardada por:** `core/database/.../PaymentImageDaoTest.kt:114` y `:141` fijan la
  consulta, **no** el escenario de fantasma.
- **Caduca si:** el barrido deja de cruzar contra `Payment`, o el borrado de
  fantasmas aprende a conservar comprobantes

### E-APP-014 · No existe ninguna protección contra borrado masivo, y el borrado masivo está afirmado por pruebas

- **Nivel:** MEDIDO (los dos greps) · **Estado:** VIGENTE
- **Medido:** 2026-09-23 (tarde), checkout principal de `msp-app-kt`
- **Cómo:** `grep -rn "require(\|requireNotNull\|check(\|error(" app/src/main/java/com/example/msp_app/core/sync/cobranza/`
  → **dos aciertos, ninguno es una guarda**: los dos son el `error(...)` de la
  interfaz de telemetría (`CobranzaSyncTelemetry.kt:137` en un comentario y `:319`
  en el override no-op). **Cero `require` / `check` en todo el paquete del sync de
  cobranza.**
- **Control positivo:** el mismo vocabulario sobre el paquete hermano
  `app/src/main/java/com/example/msp_app/core/sync/pendingwork/` **sí** encuentra
  guardas: `V2VisitCustodyRegistry.kt:37` y `:40`, con un KDoc (`:30-35`) que
  explica que *"no son ceremonia"*. El grep discrimina.
- **Y el borrado masivo está afirmado por pruebas (LEÍDO):**
  `app/src/test/.../CobranzaReconcilerTest.kt:293-314` (`phantomPagosAreDeleted`) y
  `:321-342` (`phantomSaldosAreDeleted`) siembran tres filas, hacen que `/ids`
  conteste `IdsResponse(emptyList(), false)` y **afirman que desaparecen**. Una
  guarda contra el borrado masivo pondría esas dos pruebas en rojo: hay que
  cambiarlas con el ojo puesto en qué escenario quieren fijar.
- **El conteo del servidor no se usa como cordura (LEÍDO):** `count_activos` vive
  en `DigestResponse` (`V2CobranzaApi.kt:90`) y su **única** comparación es contra
  el conteo **local**, en el pre-check de digest (`CobranzaReconciler.kt:417`).
  **Nunca** se compara contra `serverPagoIds.size` / `serverSaldoIds.size` después
  de `fetchAllServerIds`. `IdsResponse` sólo lleva `ids` y `has_more`
  (`V2CobranzaApi.kt:130-133`): no hay `count` ni `total` con que detectar una
  enumeración truncada.
- **Guardada por:** — nada; las dos pruebas existentes fijan lo contrario
- **Caduca si:** aparece una cota, un umbral o una comparación contra el conteo del
  servidor antes de borrar

### E-APP-015 · La protección del dinero sin subir es un accidente de tipo, no una guarda

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **Dónde:** `PaymentDao.kt:606-607` — `deleteByIDs` es
  `DELETE FROM Payment WHERE ID IN (:ids)`. **No lleva `GUARDADO_EN_MICROSIP = 1`.**
- **Cuatro de los siete `DELETE FROM Payment` del mismo DAO sí lo llevan:** `:584`
  (`deleteByDoctoCcAcrId`), `:675` (dentro de `deleteLegacyTwinsByDoctoCcIds`,
  sentencia desde `:674`), `:697` (dentro de `deleteLegacyTwins`, sentencia desde
  `:696`) y `:890` (`deleteUploaded`). La enumeración de los siete está MEDIDA en
  E-APP-003. El KDoc de `:665-671` los llama *"tres cerrojos"* y el de `:574-583`
  dice literal que *"perder dinero en silencio nunca es una opción; fallar
  ruidosamente sí"*.
- **Lo único que hoy protege** el pago capturado y no subido es que las capturas
  locales acuñan **UUID** y el filtro `mapNotNull { it.toIntOrNull() }` los
  descarta antes de la resta: `CobranzaReconciler.kt:115` (digest) y `:300-302`
  (`reconcilePagosViaIds`). Es el cerrojo 2 de E-APP-004 — un filtro de **tipo**,
  no una guarda del borrado.
- **Consecuencia — INFERIDO:** cualquier cambio que haga numérico un id local, o
  que relaje ese `mapNotNull`, convierte `deleteByIDs` en un borrador de dinero sin
  subir. No hay una segunda línea.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** `deleteByIDs` gana el predicado, o cambia el formato de los ids
  locales

### E-APP-016 · El borrado de fantasmas ES el podador de la tabla `Payment`

- **Nivel:** MEDIDO (grep) · **Estado:** VIGENTE
- **Medido:** 2026-09-23 (tarde), checkout principal de `msp-app-kt`
- **Cómo:** `grep -rn "FueraDeVentana" --include='*.kt' .` (sin `/build/`) → todos
  los aciertos son del lado de **ventas**: `SaleDao.kt:409`
  (`deleteSaldadasFueraDeVentana`) y su mención en `:420`,
  `CobranzaSyncManager.kt:405-406` y su llamador `:268`, `AppNavigation.kt:349`, y
  la prueba `CobranzaSyncManagerTest.kt:404`
  (`pruneSaldadasFueraDeVentanaBorraSoloVentasSinTocarPayments`). **Ninguna
  contraparte para `Payment`.**
- **Control positivo:** el mismo grep **sí** encuentra la poda de ventas — el
  vocabulario discrimina. Y E-APP-003 ya midió que **ninguno** de los siete
  `DELETE FROM Payment` acota por fecha.
- **Consecuencia de diseño — INFERIDO, y es la que manda:** acotar la enumeración
  local a la ventana —la corrección mínima de E-APP-001— **exige añadir una poda
  explícita de `Payment` en el mismo cambio**. Sin ella la tabla crece sin límite,
  el digest local nunca vuelve a coincidir con el del servidor
  (`CobranzaReconciler.kt:417` compara conteo, XOR y suma sobre **todo** lo local)
  y `/ids` corre en **cada tick, para siempre**.
- **Guardada por:** `CobranzaSyncManagerTest.kt:404` guarda que la poda de ventas
  **no** toca `Payment` — es decir, guarda justo la ausencia que aquí duele
- **Caduca si:** aparece una poda por ventana en `PaymentDao`

### E-APP-017 · Dos historiales vivos del mismo cargo, con conjuntos de filas distintos

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **El legado no filtra:** `PaymentDao.kt:102-122` — `getPaymentsBySaleId` es
  `... FROM Payment WHERE DOCTO_CC_ACR_ID = :saleId`, **sin `FORMA_COBRO_ID`**.
  Lo consume `PaymentsViewModel.kt:197-210` y `:249-264`, que sólo mapea
  `toDomain()`, y de ahí salen
  `features/sales/components/paymentshistorysection/PaymentsHistorySection.kt:32`,
  `PaymentTicketScreen.kt:107` y `SaleMapScreen.kt:37`. **Ninguno filtra después.**
  Así que el historial legado **incluye condonaciones**.
- **El módulo nuevo sí filtra:** `RoomPagosAdapter.kt:35` lee el mismo DAO y
  `aHistorial` (`:80`) se queda sólo con
  `it.FORMA_COBRO_ID in VentanaCobro.FORMAS_COBRO_COBRANZA` —
  `setOf(157, 158, 52569)` (`VentanaCobro.kt:65`)—, y el KDoc `:47-58` dice que la
  condonación (`137026`) queda fuera a propósito: *"no es dinero que entró, es
  deuda perdonada"*.
- **Los dos están vivos** en la app de hoy.
- **BAJADA DE NIVEL — lo que no se confirmó:** la compuerta lo reportó como *"dos
  historiales con **totales** distintos"*. `grep -n "sumOf\|total" PaymentsHistorySection.kt`
  → **cero aciertos**: la pantalla legada **lista, no suma**. El subtotal que sí
  existe es el del módulo nuevo, por mes (`RitmoYRiel.kt:339`,
  `RoomPagosAdapter.kt:87-96`). Queda registrado lo verificado —**conjuntos de
  filas distintos**— y **no** "totales distintos".
- **Guardada por:** — (sin prueba de paridad entre los dos historiales)
- **Caduca si:** uno de los dos historiales se retira, o el legado gana el filtro

### E-APP-018 · Tres definiciones de "qué cuenta como cobranza", y sólo una es deliberada

- **Nivel:** MEDIDO (grep) · **Estado:** VIGENTE
- **Medido:** 2026-09-23 (tarde), checkout principal de `msp-app-kt`
- **Cómo:** `grep -n "157" core/database/.../dao/payment/PaymentDao.kt` → **siete
  aciertos**: el KDoc de cabecera (`:18`) y **seis listas literales**
  `IN (157, 158, 52569)` repartidas en **cuatro consultas**: `getPaymentsByDate`
  (`:146-148`), `observePaymentsByDate` (`:278-280`),
  `getAdjustedPaymentPercentage` (`:406-408` y `:416-418`) y
  `observeAdjustedPaymentPercentage` (`:513-515` y `:523-525`).
  *(El informe de la compuerta decía "cinco sitios"; la cuenta exacta es **seis
  listas en cuatro consultas**.)*
- **Segunda definición:** `VentanaCobro.FORMAS_COBRO_COBRANZA` — `setOf(157, 158, 52569)`
  en `core/common/.../cobranza/domain/VentanaCobro.kt:65`, cuyo KDoc (`:47-63`)
  reconoce que los valores están **copiados de `Constants` (`:app`)**.
- **La tercera es deliberada y no es una copia:** `getCollectedAmounts`
  (`PaymentDao.kt:169-176`) recibe el conjunto **por parámetro**, y su KDoc
  (`:164-168`) dice por qué: *"duplicarlo aquí crearía una segunda definición de
  'qué cuenta como cobranza' que puede despegarse de la primera sin que nada
  avise"*. El llamador es `RoomPagosAdapter.kt:75-77`, que le pasa la canónica.
- **El propio DAO lo reconoce:** el KDoc de `PaymentDao.kt:16-23` dice que los IDs
  están inlineados porque `Constants` *"se queda en `:app`, no es alcanzable desde
  `:core:database`"*, y pide actualizar ambos lados a mano.
- **Guardada por:** `app/src/test/.../core/utils/TipoVisitaCatalogoDriftTest.kt`
  existe y, según el KDoc de `VentanaCobro.kt:60-63`, compara la constante contra
  `Constants` y se pone rojo si se despegan. **No se abrió la prueba**: que cubra
  `FORMAS_COBRO_COBRANZA` es LEÍDO del KDoc, no verificado. Las seis listas
  literales de `PaymentDao` no las fija nada.
- **Caduca si:** cambian los IDs en Microsip, o `:core:database` gana acceso a la
  constante canónica

### E-APP-019 · El ajuste del saldo decide "no reconocido" por `DOCTO_CC_ID = 0`, no por la bandera de subido

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **Dónde:** `PaymentDao.kt:864-877` — `sumImporteNoReconocidoPorElServidor` es
  `SELECT COALESCE(SUM(IMPORTE), 0) FROM Payment WHERE DOCTO_CC_ACR_ID = :doctoCcAcrId AND DOCTO_CC_ID = 0 AND ID LIKE '%-%' AND ID NOT IN (SELECT PAGO_RECIBIDO_ID ...)`.
  **`GUARDADO_EN_MICROSIP` no aparece.** Lo llama `CobranzaSyncManager` dentro del
  bucle de `mergeVentas`.
- **Su propio KDoc lo documenta**, `:843-854`, bajo *"Límites conocidos"*:
  1. un pago que Microsip **RECHAZÓ** se queda con `DOCTO_CC_ID = 0` **para
     siempre**, *"así que se resta para siempre y el saldo mostrado queda por
     debajo del real"*, y dice explícitamente que el arreglo vigente **no lo
     cierra**;
  2. un pago que el servidor **sí** aplicó pero cuya respuesta nunca llegó queda
     igual, y nombra la firma que ya se vio en la flota: `GUARDADO_EN_MICROSIP = 1`
     con `DOCTO_CC_ID = 0`, **incidente del 2026-08-31**.
- **Enlace:** la nota de memoria *"Pago marcado enviado SIN llegar (2026-08-31) —
  `GUARDADO_EN_MICROSIP=1` con `DOCTO_CC_ID=0`; ningún 401 se captura jamás"*. Es
  el mismo estado de fila, visto desde el saldo que ve el cobrador.
- **Qué lo volvería MEDIDO:** contar en un Room de campo las filas con
  `GUARDADO_EN_MICROSIP = 1 AND DOCTO_CC_ID = 0` y cuánto restan.
- **Guardada por:** — `sumImporteNoReconocidoPorElServidor` sólo aparece en el DAO
  y en `CobranzaSyncManager`; **ninguna prueba la nombra** (MEDIDO, `grep -rl`
  sobre `*.kt` sin `/build/`)
- **Caduca si:** la fila local aprende a decir "rechazado"

### E-APP-020 · El caso de campo del 2026-09-23: el dinero está bien, el −$3,000 es de pantalla

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, **producción** (Microsip), por el agente que diagnosticó
  el reporte del cobrador
- **El reporte:** *"no me deja meter la condonación"* y *"ahora me sale −$3,000"*.
- **Lo medido:** venta **`M00002099`** (`DOCTO_CC_ACR_ID = 14417151`, $11,000)
  traía **$5,700** de saldo. Entraron **$4,700 en efectivo** (15:25) y **$1,000 de
  condonación** (15:27, documento `16132275`) = **$5,700 exactos**. **Saldo real
  en Microsip: $0.**
- **Conclusión:** no se cobró de más ni se perdió dinero. El **−$3,000** es un
  número de **pantalla del teléfono**, y las afirmaciones E-APP-021 a E-APP-024
  son el mecanismo que lo explica.
- **Procedencia:** la salida cruda **no está en el árbol**; las cifras vienen del
  informe del 2026-09-23. Lo que sí se verificó línea por línea en el código es el
  mecanismo (E-APP-021 … E-APP-024, E-COB-014 … E-COB-016).
- **CERRADO EL 2026-09-24 — lo que faltaba, ya está medido.** La ficha decía:
  *"Lo que cerraría el caso y sigue SIN MEDIR: el Room del teléfono de ese
  cobrador — cuántas filas de condonación tiene sobre esa venta."* Se midió, y
  **el conteo es cuatro, no una**: **E-APP-029**. La lectura de esta ficha
  —*"$1,000 de condonación (15:27, documento `16132275`)"*— **no era falsa**:
  ése es el único de los cuatro que llegó a Microsip, y por eso la suma cerraba
  en $5,700 exactos. Lo que no podía ver, midiendo sólo del lado de Microsip,
  son los **tres intentos que no dejaron rastro ahí**. Las horas tampoco se
  contradicen: 15:27 local (CST, UTC−6) es 21:27 UTC, que es como las reporta
  E-APP-029.
  **La conclusión de esta ficha se sostiene y se refuerza:** no se cobró de más
  ni se perdió dinero **en Microsip**, y el −$3,000 es de pantalla. La versión
  también quedó fechada: **E-APP-038**.
- **Sigue SIN MEDIR:** `MSP_SALDOS_VENTAS` para el cargo `14417151` y el censo
  `WHERE SALDO < 0` — **el túnel a producción está caído**.
- **Guardada por:** — (es un caso, no un comportamiento)
- **Caduca si:** aparece el volcado del Room de ese teléfono

### E-APP-021 · El tope `coerceAtLeast(0.0)` del saldo vive dentro del `else` y no corre en reposo

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde), rama `feat/notas-visibles` del checkout principal
  de `msp-app-kt`
- **Dónde:** `app/.../data/api/services/cobranza/VentaDto.kt:193-197`:

  ```kotlin
  fun SaleEntity.conSaldoAjustadoPorPagosEnVuelo(enVuelo: Double): SaleEntity = if (enVuelo <= 0.0) {
      this
  } else {
      copy(SALDO_REST = (SALDO_REST - enVuelo).coerceAtLeast(0.0))
  }
  ```

  Con `enVuelo <= 0.0` devuelve la entidad **tal cual, sin pasar por el tope**.
- **Por qué en reposo `enVuelo` es 0:** la suma de pagos en vuelo es
  `sumImporteNoReconocidoPorElServidor` (`PaymentDao.kt:864-877`), que sólo cuenta
  filas con `DOCTO_CC_ID = 0`. Todo pago ya aplicado por el servidor trae
  `DOCTO_CC_ID > 0`, así que **en reposo la rama del tope no se ejecuta nunca** y
  el `SALDO_REST` local se pinta sin piso.
- **Contradice — el KDoc de la propia función**, `VentaDto.kt:189-191`, literal:

  > `` `coerceAtLeast(0.0)` es defensa, no lógica: si por lo que sea el descuento ``
  > `excediera el saldo, un negativo en pantalla sería peor que un cero.`

  Ese *"un negativo en pantalla sería peor que un cero"* se lee como una defensa
  general contra el negativo. **Sólo cubre el caso de capturas sin subir.** El
  negativo que ya está en `SALDO_REST` —venga de donde venga— pasa intacto.
- **PRECISIÓN del 2026-09-24 — MEDIDO (`grep -rn 'conSaldoAjustadoPorPagosEnVuelo'
  --include='*.kt' .`, sin `/build/`): el tope tiene UN SOLO LLAMADOR.** Los tres
  aciertos son la declaración (`VentaDto.kt:193`), el `import`
  (`CobranzaSyncManager.kt:16`) y **la única invocación**,
  `CobranzaSyncManager.kt:702`, dentro del upsert de `mergeVentas`.
  **Control positivo:** el mismo grep sobre `sumImporteNoReconocidoPorElServidor`
  sí encuentra sus dos sitios (el DAO y ese mismo llamador), así que discrimina.
  **Consecuencia, y hay que decirla en voz alta porque el KDoc invita a lo
  contrario:** ese tope **no cubre la app**. No lo ve
  `CobranzaReconciler.kt:387` (E-APP-022), no lo ve `SaleDao.updateTotal`, no lo
  ve `SaleDao.replaceAll`, y **ninguna pantalla** lo aplica al pintar — las
  pantallas leen `SALDO_REST` de Room tal cual. Es un ajuste de **un** camino de
  sincronización, no un piso del saldo.
- **Guardada por:** — (sin prueba que fije el caso `enVuelo == 0` con
  `SALDO_REST < 0`)
- **Caduca si:** el tope sale del `else`, o el saldo deja de pintarse desde
  `SALDO_REST`

### E-APP-022 · `SaleDao.updateTotal` resta sin piso, y es el único camino local que **FABRICA** un saldo negativo — ~~el único capaz de~~

> **CORREGIDA el 2026-09-24.** El título decía *"el único camino local capaz de
> fabricar un saldo negativo"*. Es **el único que RESTA**, no el único que
> **escribe** `SALDO_REST`, y no es el único por el que un negativo puede acabar
> en Room.
> **Qué se creyó y por qué parecía razonable:** la ficha salió de seguir el
> camino de la captura —el que explica el caso de campo— y ahí `updateTotal` es
> en efecto el único escritor: es el único `UPDATE` con forma
> `SALDO_REST = SALDO_REST - :amount`, el único sin cota, y el único que corre
> por cada abono y cada condonación. La palabra que sobró fue **"capaz"**: de
> "es el único que resta" se pasó a "es el único por el que puede entrar", que
> es una afirmación distinta y más ancha, y nadie enumeró a los demás
> escritores.
> **Y contradecía a E-COB-014 sin decirlo:** esa ficha establece que un saldo
> negativo **sí viaja** desde el servidor por la rama `FECHA_ULT_PAGO >= ?`.
> Si viaja, entra por `CobranzaReconciler.kt:387` y se escribe crudo. Las dos
> fichas se sembraron el mismo día, ninguna citó a la otra. **Quedan enlazadas
> abajo, y en E-COB-014.**

- **Nivel:** MEDIDO (la enumeración de escritores) · **Estado:** VIGENTE
  (corregida 2026-09-24)
- **Medido:** 2026-09-24, checkout principal de `msp-app-kt` (`d88dfb8c`)
- **Cómo:** `grep -n 'SALDO_REST' SaleDao.kt` (13 aciertos) cruzado con
  `grep -rn 'replaceAll\|saleDao.insertAll\|updateTotal' --include='*.kt'` sobre
  `app/src/main`, `core/` y `feature/`, sin `/build/`.
- **Control positivo:** el mismo cruce **sí** separa los escritores que **no**
  tocan el saldo —`updateEstadoCobranzaActivasByClienteId` (`SaleDao.kt:320`,
  cuyo KDoc `:310` dice literal *"No toca `SALDO_REST`"*) y
  `updateTemporaryCollectionDate` (`:339`)—, así que la enumeración discrimina
  entre "escribe la fila" y "escribe el saldo".

#### Los CINCO escritores de `sales.SALDO_REST`, y los TRES que pueden dejarlo negativo

| # | Sitio | Forma | ¿Negativo? |
|---|---|---|---|
| 1 | `SaleDao.kt:279-289` `updateTotal` | `SALDO_REST = SALDO_REST - :amount`, sin piso | **Lo FABRICA** |
| 2 | `CobranzaReconciler.kt:387` `saleDao.insertAll(alive.map { it.toEntity() })` | `SET` absoluto con el valor **crudo del servidor** | **Lo IMPORTA** |
| 3 | `SaleDao.kt:350-354` `replaceAll` | `deleteAll()` + `insertAll()`, valor crudo | **Lo PERPETÚA** |
| 4 | `SaleDao.kt:339-340` `insertAll` desde `CobranzaSyncManager.kt:715` | `SET` absoluto, **con** el tope condicional | no (único con piso) |
| 5 | `VisitsLocalDataSource.kt:99` `saleDao.updateTotal(saleId, 0.0, newState)` | resta **0.0**: sólo mueve `ESTADO_COBRANZA` | no (no mueve el saldo) |

- **(2) es el que faltaba, y es el que cierra el círculo con E-COB-014.**
  `CobranzaReconciler.kt:387` escribe `it.toEntity()` **sin** pasar por
  `conSaldoAjustadoPorPagosEnVuelo`, que es donde vive el único
  `coerceAtLeast(0.0)` de la app (E-APP-021, **un solo llamador**:
  `CobranzaSyncManager.kt:702`). El camino hermano, (4), **sí** lo aplica. Es
  decir: **los dos caminos que escriben la misma columna desde el mismo
  servidor discrepan en si hay piso**, y el que no lo tiene es el del
  reconciliador. Esto ya estaba anotado al margen en E-APP-006 (*"`mergeVentas`
  sí preserva `ESTADO_COBRANZA`, pero `CobranzaReconciler.kt:387` no"*) — es el
  mismo par de caminos divergiendo, visto desde otra columna.
- **(3) `replaceAll` es el botón de semana.** La cadena es
  `SaleDao.kt:350-354` ← `SalesLocalDataSource.kt:37` ← `AuthViewModel.kt:152`
  (E-APP-005). No fabrica el negativo, pero lo **reescribe tal cual** al abrir
  la semana: un `-3,000` sobrevive al botón que el cobrador usa para "empezar de
  cero".
- **Contradice / enlaza:** **E-COB-014** (`cobranza.md`) — el servidor **sí**
  entrega saldos negativos, y (2) es la puerta por la que entran. E-APP-025 mide
  que **hoy** Microsip no tiene ninguno que entregar, lo que hace que (1) sea la
  única fuente **observada**; eso no reduce la lista de puertas abiertas.
- **Dónde (sin cambios, reverificado 2026-09-24):**
  `core/database/.../dao/sale/SaleDao.kt:279-289` —
  `UPDATE sales SET SALDO_REST = SALDO_REST - :amount, ESTADO_COBRANZA = :estadoCobranza WHERE DOCTO_CC_ACR_ID = :saleId`.
  Es un **decremento**, no un `SET` absoluto, y **no tiene `MAX(0, ...)`** ni
  ninguna cota.
- **Quién lo llama:** `app/.../data/local/datasource/payment/PaymentsLocalDataSource.kt:166`,
  dentro de `insertPaymentAndUpdateSale` (`:158-167`), ~~que es `@Transaction`:
  cada captura inserta el pago y descuenta el saldo en la misma transacción~~.
  **CORREGIDO el 2026-09-24:** ese `@Transaction` de `:158` **no genera nada** —
  la clase no es un `@Dao` (**E-APP-045**). El insert del pago y el descuento del
  saldo son **dos escrituras sueltas**. La ficha lo dio por bueno leyendo la
  anotación; la anotación está ahí y no hace nada.
- **Por qué importa:** toda captura —abono o condonación— pasa por aquí. Dos
  restas por el mismo dinero (E-APP-023) bajan `SALDO_REST` dos veces y nada lo
  detiene en cero. El KDoc del guard del abono nuevo
  (`RegistrarAbonoViewModel.kt:890-894`) nombra exactamente este mecanismo:
  *"`updateTotal` —que es un decremento, no un set absoluto— bajaba `SALDO_REST`
  dos veces"*.
- **Corroboración de campo (2026-09-24, MEDIDO):** el `-3000.0` medido en el
  teléfono es **exactamente** cuatro restas de $1,000 desde un saldo de $1,000
  — la aritmética de (1), no la de (2). Ver **E-APP-030**.
- **Guardada por:** — (sin prueba que fije un piso; no lo hay que fijar).
  Tampoco hay ninguna que fije que (2) y (4) escriben lo mismo.
- **Caduca si:** `updateTotal` gana un piso, el saldo local pasa a escribirse
  como valor absoluto, o `CobranzaReconciler.kt:387` aprende a aplicar el mismo
  ajuste que `CobranzaSyncManager.kt:702`

### E-APP-023 · El diálogo de condonación no tiene ninguna de las tres protecciones del abono nuevo

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **Dónde:** `app/.../features/forgiveness/components/NewForgivenessDialog.kt`.
- **(a) Id nuevo en cada confirmación.** `:111` —
  `ID = UUID.randomUUID().toString()` se acuña **dentro** de
  `handleSaveForgiveness()`, o sea en **cada** toque de "Confirmar". El insert es
  `@Insert(onConflict = OnConflictStrategy.REPLACE)` **por ID**
  (`PaymentDao.kt:550-551`), así que dos toques no se pisan: son **dos filas**, y
  por E-APP-022, **dos restas**.
  **Compara:** el abono nuevo acuña su id **una sola vez** y lo persiste en el
  `SavedStateHandle` (`RegistrarAbonoViewModel.kt:119-120`), justamente para que
  el reintento reuse el mismo.
- **(b) Sin guarda de reentrada.** El `TextButton("Confirmar")` (`:271-274`) llama
  `handleSaveForgiveness()` directo, y el diálogo se cierra **al final** de la
  corrutina (`:137-138`: `showAlertDialog = false` y `onDismissRequest()`), después
  de guardar, arrancar el servicio de ubicación y navegar. La ventana entre el
  primer toque y el cierre está abierta.
  **Compara:** `RegistrarAbonoViewModel.kt:661-664` —
  `if (yaSeEncolo || actual.guardando || actual.registrado != null) return` y
  `yaSeEncolo = true` **sincrónico y antes del `launch`**, con el guard persistido
  en `SavedStateHandle` (`:122-126`).
  *(El informe apuntaba a `RegistrarAbonoViewModel.kt:890`; ahí está el **KDoc**
  que narra el incidente —`:880-895`—, no la guarda. La guarda es `:661-664`.)*
- **(c) Valida contra una foto del saldo.** `ForgivenessScreen.kt:44-46` es un
  `LaunchedEffect(saleId) { viewModel.loadSaleDetails(saleId) }`: carga la venta
  **una sola vez** por `saleId`. El `sale` que recibe el diálogo —y su
  `SALDO_REST`, que es contra lo que valida `:152` y lo que pinta `:219`— **no se
  mueve aunque Room baje** por una captura hecha en esa misma pantalla.
- **Por qué es dinero:** la combinación (a)+(b) es un doble descuento local por un
  solo perdón, y (c) es la razón de que la pantalla no se entere.
- **AMPLIADA el 2026-09-24: son trece, no tres.** Ver **E-APP-043**, con la
  tabla completa y el censo de pruebas. Y (a) y (c) quedaron **medidas en
  campo**: cuatro filas separadas 11-15 s (**E-APP-029**), que es exactamente lo
  que predicen un id nuevo por toque y una validación contra una foto del saldo.
- **Guardada por:** — (el diálogo de condonación no tiene pruebas de su
  comportamiento; MEDIDO en E-APP-043)
- **Caduca si:** el diálogo se migra al módulo nuevo, o gana guard e id estable

### E-APP-024 · Con saldo ≤ 0 el diálogo de condonación queda inservible, y su mensaje miente

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **Dónde:** `NewForgivenessDialog.kt:147-154` — la validación es, en orden:
  `inputDouble <= 0` → *"El monto debe ser mayor a cero"*;
  `inputDouble > sale.SALDO_REST` → *"El monto no puede ser mayor al saldo
  restante"*. Y `:251-255` — el botón lleva
  `enabled = inputValue.isNotBlank() && errorMessage == null`.
- **La aritmética:** con `SALDO_REST <= 0`, el conjunto aceptado es
  `{x > 0} ∩ {x ≤ SALDO_REST}` = **vacío**. El prellenado con el saldo falla por
  *"debe ser mayor a cero"*; cualquier monto positivo falla por *"no puede ser
  mayor al saldo restante"*. **El botón queda deshabilitado para siempre.**
- **Y el mensaje miente:** arriba, `:210` y `:219`, la pantalla pinta
  *"Saldo actual: "* seguido de `sale.SALDO_REST.toCurrency(noDecimals = true)`
  — es decir, **"Saldo actual: −$3,000"**. El cobrador lee un saldo negativo y
  un error que no le dice lo único cierto: que esa venta ya está saldada.
- **CORRECCIÓN del 2026-09-24 — los dos errores NO se ven a la vez.** La ficha
  decía que el cobrador ve *"dos errores que se contradicen"*. **El defecto es
  real; la descripción era imprecisa.** El `when` de `NewForgivenessDialog.kt:148-154`
  es **excluyente**: `errorMessage` es **un** `String?`, las ramas se evalúan en
  orden y la primera que casa gana, así que **se pinta uno a la vez**.
  **Qué se creyó y por qué parecía razonable:** la aritmética del párrafo
  anterior es correcta —los dos errores son **alcanzables** con `SALDO_REST ≤ 0`,
  y entre los dos cierran el conjunto aceptado hasta dejarlo vacío—, y de
  "alcanzables los dos" se pasó a "visibles los dos". Lo que el cobrador vive no
  es una contradicción en pantalla: es que **ningún monto funciona**, con un
  motivo distinto según lo que teclee. Que es peor de explicar y más difícil de
  reportar.
- **Y hay un segundo motivo por el que la ficha no cierra el caso de campo:**
  decía *"el botón queda deshabilitado para siempre"*, y el cobrador **sí**
  registró cuatro condonaciones (E-APP-029). No es un contraejemplo: el diálogo
  valida contra una **foto** del saldo tomada una sola vez (E-APP-023(c),
  `ForgivenessScreen.kt:44-46`), así que las cuatro pasaron contra el mismo
  `SALDO_REST = 1,000` que ya no era cierto desde la primera. El botón se
  deshabilita **cuando la pantalla se vuelve a montar**, no mientras está
  abierta. Ver **E-APP-031**.
- **Es exactamente el reporte de campo** de E-APP-020: *"no me deja meter la
  condonación"* y *"me sale −$3,000"* son **el mismo defecto**, visto dos veces.
- **Guardada por:** — (sin prueba)
- **Caduca si:** el diálogo detecta el saldo ≤ 0 y lo dice, o se retira

### E-APP-025 · En Microsip no hay saldos negativos: 11,178 ventas, 0 con saldo < 0

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, **producción** (Microsip), censo de las **46 zonas**
- **Cómo y salida:** **11,178 ventas** revisadas, **0 con saldo < 0**; **44 con
  saldo exactamente 0**.
- **Control positivo:** esas 44 también fallan `SALDO > 0` y **aun así salieron**
  del censo — es decir, la consulta no filtraba por saldo positivo y **habría
  devuelto una negativa** si existiera. La ausencia es un hallazgo, no un hueco.
- **LÍMITE HONESTO, y hay que respetarlo:** una venta negativa cuyo **último pago
  quede fuera de la ventana** no entra por ninguna rama del filtro
  (`ventaStatusFilterConVentana`, E-COB-014), así que el censo es **cota
  inferior**, no el universo. "Cero encontradas" no es "cero existen".
- **Procedencia:** la salida cruda no está en el árbol; la cifra viene del informe
  del 2026-09-23. El **túnel a producción está caído**, así que no se pudo repetir
  el censo ni correr el equivalente sobre `MSP_SALDOS_VENTAS`
  (`WHERE SALDO < 0`) — ver E-COB-015.
- **Consecuencia:** el negativo que ve el cobrador **se fabrica en el teléfono**
  (E-APP-021 … E-APP-024), no llega desde Microsip. Eso no cierra E-COB-014 ni
  E-COB-015: el servidor **entregaría** un negativo y **no sabría** detectarlo; lo
  que dice esta medición es que hoy no tiene ninguno que entregar.
- **Guardada por:** — (es un censo, no un comportamiento)
- **Caduca si:** cambia el cálculo del saldo en Microsip, o aparece la primera
  negativa

### E-APP-026 · «El monto de $4,700 salió de una liquidación sugerida con un saldo inflado»

- **Nivel:** MEDIDO · **Estado:** **REFUTADA (2026-09-23)**
- **Quién lo creyó y por qué parecía razonable:** lo planteó como hipótesis el
  agente que diagnosticó el caso del 2026-09-23, y encajaba: la pantalla ofrece un
  monto de liquidación, y un saldo local inflado explicaría de un golpe tanto el
  monto raro como el negativo posterior.
- **Por qué es falsa:** los **$4,700 eran exactamente el saldo ($5,700) menos el
  perdón ($1,000)** (E-APP-020). No hubo monto de más: la aritmética cierra.
- **Y la validación "monto ≤ saldo" sí existe, en cuatro sitios (LEÍDO,
  verificados uno por uno):**
  - `feature/pagos/.../domain/SeguridadDelAbono.kt:154-161` — `bloqueosDe` con
    `NO_ES_POSITIVO`, `EXCEDE_EL_SALDO` y `VENTA_SIN_SALDO`;
  - `feature/pagos/.../ui/RegistrarAbonoViewModel.kt:686-688` — `puedeEscribirse`,
    que la vuelve a abrochar antes de escribir;
  - `feature/pagos/.../application/RegistrarAbono.kt:50-61` — el caso de uso, que
    además reporta por telemetría si la pantalla dejó pasar algo;
  - `app/.../data/pagos/RegistroDeAbonoAdapter.kt:344-356` — `sobrepasaElSaldo`,
    contra el `SALDO_REST` real al momento de escribir.
  Los cuatro llaman a **la misma función**, que es lo que impide que discrepen.
- **CUIDADO:** esto refuta la hipótesis **para el camino del abono nuevo**. El
  diálogo de **condonación** no pasa por ninguno de esos cuatro sitios: tiene su
  propia validación en sitio (E-APP-024).
- **Caduca si:** alguno de los cuatro sitios deja de llamar a `bloqueosDe`

### E-APP-027 · «El teléfono perdió filas de pago y por eso sugirió de más»

- **Nivel:** INFERIDO · **Estado:** **REFUTADA (2026-09-23)**
- **Quién lo creyó y por qué parecía razonable:** misma sesión, mismo agente. Era
  la hipótesis natural dado E-APP-001 (el reconciliador **sí** borra filas de
  `Payment` por ausencia): si el teléfono perdió pagos, el saldo que calcula sube.
- **Por qué es falsa — por dirección:** con filas de pago faltantes el teléfono
  habría creído que **faltaba más** por cobrar, no menos. El error observado
  apunta al lado contrario. El razonamiento se sostiene sin medir nada: es un
  signo.
- **Corroboración:** el ritmo que pinta la pantalla (**7 de 12** semanas con pago)
  **coincide con Microsip** (6-7 semanas con pago en las 12 previas). Si faltaran
  filas, ese conteo sería menor.
- **CUIDADO — lo que esto NO refuta:** E-APP-001 sigue VIGENTE. El borrado por
  ausencia existe; lo que se refuta es que **este** caso se explique por él.
- **Caduca si:** aparece un caso donde el desfase vaya en la otra dirección

### E-APP-028 · El arreglo del doble descuento es de HOY, y `v2.18.0` NO lo contiene

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23 (tarde), checkout principal de `msp-app-kt`
- **Cómo y salida:**
  - `git show -s --format='%H %ad %s' --date=iso c28cdb36` →
    `c28cdb36… 2026-09-23 13:14:58 -0600 fix(cobranza): el saldo deja de descontar dos veces el pago recién cobrado`.
    **Es de hoy 23, no del 22.**
  - `git merge-base --is-ancestor c28cdb36 v2.18.0` → **falso** (rc=1).
    `v2.18.0` es `130e4089`, del **2026-09-22 19:31:11 −0600**
    (*"integra los nueve arreglos de la ruta del 22-sep"*), o sea **anterior** al
    arreglo. **`v2.18.0` NO lo contiene.**
  - `15ae6cfb` es `chore(release): 2.18.1 (62)`, **2026-09-23 13:47:51 −0600**,
    contenido en `main` y `origin/main`, y `git tag --points-at 15ae6cfb` →
    **vacío**: la **2.18.1 no está etiquetada**.
- **Control positivo:** `git merge-base --is-ancestor 130e4089 v2.18.0` → **rc=0**
  (verdadero). El comando sí distingue: contesta afirmativo cuando el commit **sí**
  está contenido. Y el padre del arreglo (`ee320fec`) tampoco es ancestro, lo que
  ubica la rama completa fuera de la etiqueta.
- **CORRIGE:** cualquier afirmación que sitúe ese arreglo como desplegado *"la
  noche del 22"*. La versión que salió el 22 (`v2.18.0` / `2.18.0 (61)`) **no lo
  lleva**; lo lleva la **2.18.1**, que es de hoy y **no está etiquetada**. Al
  revisar `app-android.md` y `cobranza.md` del 2026-09-23 **no se encontró**
  ninguna afirmación sembrada que lo dijera, así que no hubo nada que editar — la
  confusión vive en las notas de memoria y en la conversación.
- **Por qué importa:** si un teléfono reporta "2.18.1" **sin fecha del reporte**
  (E-APP-020), no se puede concluir qué versión corría a las 15:25 de ayer ni
  esta mañana. Fechar el binario es parte de fechar la lectura.
- **Guardada por:** — (es estado del repositorio)
- **Caduca si:** se etiqueta la 2.18.1 o se publica una 2.18.2

### E-APP-029 · La venta `14417151` tiene CUATRO condonaciones de $1,000, y sólo la primera llegó a Microsip

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** **2026-09-24 16:41:56 UTC**, **en el aparato**: teléfono de
  `javier.gil.perez@msp.com` (samsung SM-A155M, Android 16, app **2.18.1**), vía
  el depurador remoto del Room, **sólo `SELECT`**
- **Cómo y salida:** las cuatro filas de condonación sobre
  `DOCTO_CC_ACR_ID = 14417151`, del **2026-09-23**, a las
  **21:27:25, 21:27:38, 21:27:53 y 21:28:04 UTC** (15:27:25 … 15:28:04 hora
  local, CST):

  | # | Hora UTC | `ID` | `DOCTO_CC_ID` | `GUARDADO_EN_MICROSIP` | ¿Llegó? |
  |---|---|---|---|---|---|
  | 1 | 21:27:25 | `16132276` (numérico) | `16132275` | 1 | **sí** |
  | 2 | 21:27:38 | UUID | `0` | 1 | **no** |
  | 3 | 21:27:53 | UUID | `0` | 1 | **no** |
  | 4 | 21:28:04 | UUID | `0` | 1 | **no** |

- **Canario contra el truncamiento:** `COUNT(*) = 24` contra el `rowCount = 24`
  del mismo resultado. Coinciden: **no hubo corte**. El canario no es ceremonia
  — el depurador corta en `maxQueryRows = 1000` y **no lo anuncia** (E-INF-008),
  así que sin el conteo aparte un resultado cortado se lee como completo.
- **La separación de 11-15 s DESCARTA el toque repetido.** Un doble toque
  accidental sobre "Confirmar" cae en sub-segundo. ~13 s es otra cosa, y el
  código dice cuál: el diálogo **limpia el campo** al confirmar
  (`NewForgivenessDialog.kt:135`, `inputValue = ""`), así que para volver a
  intentar hay que **reescribir el importe** — el prellenado con el saldo ocurre
  en otro momento (`:92`). Teclear $1,000 y confirmar cuesta del orden de esos
  segundos. La lectura que **apoya** —no prueba— es la natural: el cobrador
  reintentó porque **no vio confirmación**, que es exactamente lo que
  **E-APP-031** describe.
- **Los tres que no llegaron traen la firma del 2026-08-31:**
  `GUARDADO_EN_MICROSIP = 1` con `DOCTO_CC_ID = 0` — el estado de fila que
  E-APP-019 documenta como *"el servidor lo aplicó pero la respuesta nunca
  llegó"* o *"Microsip lo rechazó"*, indistinguibles desde el teléfono. Ver
  también **E-APP-032**.
- **Enlaza:** cierra la pregunta abierta de **E-APP-020**. Confirma
  **E-APP-023**(a) —id nuevo por confirmación, así que son cuatro filas y no una
  reescrita— y **(c)** —la validación corre contra una foto del saldo, que es
  por lo que las tres de más pasaron el filtro de `:152`.
- **Procedencia:** la salida cruda **no está en el árbol**; las cifras vienen del
  informe de esa lectura.
- **Guardada por:** — (es una lectura de campo, no un comportamiento)
- **Caduca si:** se reprocesa esa venta o se corrigen las filas a mano

### E-APP-030 · `sales.SALDO_REST = -3000.0` en el teléfono, y la aritmética que cierra es la LOCAL

- **Nivel:** MEDIDO (el valor) · **Estado:** VIGENTE
- **Medido:** 2026-09-24 16:41:56 UTC, mismo teléfono y misma lectura que
  E-APP-029
- **Salida:** para el cargo `14417151`, `sales.SALDO_REST = -3000.0`.
- **La aritmética que cierra, y es UNA sola (LEÍDO):** saldo $5,700 → $4,700 en
  efectivo → **$1,000**; y de ahí **cuatro** `updateTotal(−1,000)`
  (`SaleDao.kt:279-289`, un decremento sin piso, uno por cada fila de E-APP-029)
  → **−$3,000**. Es el camino **(1)** de E-APP-022, el único que resta.
- **La aritmética que NO cierra, y por eso hay que decirla:** *"el servidor
  publica $0 y el teléfono resta los tres pagos que no reconoce"* **no produce
  −$3,000 en la 2.18.1**. Ese camino es `mergeVentas`
  (`CobranzaSyncManager.kt:702`), que aplica `conSaldoAjustadoPorPagosEnVuelo`:
  con `enVuelo = 3,000` entra al `else` y hace
  `(0 − 3000).coerceAtLeast(0.0)` = **0.0** (`VentaDto.kt:193-197`). El arreglo
  que puso ese tope **sí** está en la 2.18.1 (**E-APP-038**). Los dos caminos
  dan números distintos y el medido es el local.
- **Lo que eso implica, y está SIN MEDIR:** para que el `−3000.0` siguiera ahí
  un día después, **esa fila no volvió a pasar por `mergeVentas`** — o el
  teléfono no sincronizó esa venta, o no llegó en la ventana. Cuál de las dos,
  **no se midió**. **Qué lo volvería MEDIDO:** leer `UPDATED_AT`/la marca de
  último sync de esa fila en el mismo Room, o forzar un tick y releer.
- **Por qué importa que sea la local y no la del sync:** son dos arreglos
  distintos. Si fuera del sync, el arreglo es cablear el tope en
  `CobranzaReconciler.kt:387` (E-APP-022, camino **(2)**). Como es local, el
  arreglo es el piso en `updateTotal` **y** la revalidación del diálogo
  (E-APP-031, E-APP-043).
- **Procedencia:** la salida cruda no está en el árbol.
- **Guardada por:** — (sin prueba que fije el piso)
- **Caduca si:** `updateTotal` gana un piso, o esa fila se re-sincroniza

### E-APP-031 · La causa raíz de los cuatro intentos: el diálogo de condonación se saca de encima su propio ticket

- **Nivel:** LEÍDO (el orden de llamadas) · **Estado:** VIGENTE
- **Leído:** 2026-09-24, rama `feat/notas-visibles` (`d88dfb8c`)
- **La secuencia, tal cual está escrita** (`NewForgivenessDialog.kt`, dentro del
  `coroutineScope.launch` de `:106`):
  1. `:126` — `paymentsViewModel.savePayment(forgiveness)`.
  2. `:133` — `navController.navigate("payment_ticket/${forgiveness.ID}")`
     **empuja el ticket**.
  3. `:135` — `inputValue = ""` limpia el campo.
  4. `:137` — `showAlertDialog = false`.
  5. `:138` — `onDismissRequest()`, que **en la ruta nueva es
     `navController.popBackStack()`** (`ForgivenessScreen.kt:63`) — y lo que
     está arriba de la pila es **el ticket que acaba de empujarse en el paso 2**.
- **El resultado:** el cobrador vuelve al **mismo `ForgivenessScreen`**, sin
  ticket, y con el saldo **viejo**: `ForgivenessScreen.kt:44-46` es un
  `LaunchedEffect(saleId) { viewModel.loadSaleDetails(saleId) }` cuya llave no
  cambió, así que **no recarga**. **La condonación se guardó y la pantalla se ve
  exactamente igual que antes de confirmar.** No hay ticket, no hay saldo nuevo,
  no hay mensaje: no hay ninguna señal de que pasó algo.
- **Contrasta con el abono nuevo, que hace justo lo contrario:**
  `DestinosDeCobranzaGraph.kt:227-231` —
  `navController.navigate(Screen.PaymentTicket.createRoute(pagoId)) { popUpTo(PagosRutas.REGISTRAR_ABONO) { inclusive = true } }`.
  Ahí el `popUpTo` saca **la pantalla de captura**, no el ticket. Es la misma
  intención —"no dejes la captura en la pila"— resuelta bien en un lado y al
  revés en el otro.
- **Por qué es dinero:** sin confirmación, el cobrador reintenta. Cada reintento
  es una fila nueva (E-APP-023(a)) y una resta nueva (E-APP-022). **E-APP-029 lo
  midió: cuatro veces, separadas por el tiempo exacto de volver a teclear.**
- **Honestidad sobre el nivel:** el encadenamiento `navigate` → `popBackStack`
  está **LEÍDO**, no ejecutado. Lo que lo sostiene es la medición de E-APP-029,
  que es compatible con él y difícil de explicar sin él. **Qué lo volvería
  MEDIDO:** una prueba de navegación que confirme y afirme que la pila queda en
  `Screen.Forgiveness`; o abrir el aparato y condonar una vez.
- **Sólo aplica a la puerta nueva.** Por la puerta legada
  (`SaleActionsSection.kt:64`) `onDismissRequest` es
  `{ openForgivenessDialog = false }` (`:66`), que **no toca la pila**: ahí el
  ticket sí se queda. Son **dos puertas** con comportamientos distintos, y el
  comentario del archivo dice que hay una (**E-APP-044**).
- **Guardada por:** — (sin prueba; ver E-APP-043, el diálogo no tiene ninguna)
- **Caduca si:** el diálogo deja de navegar y descartar en la misma corrutina, o
  `ForgivenessScreen` recarga la venta

### E-APP-032 · 61 pagos con `GUARDADO_EN_MICROSIP = 1` y `DOCTO_CC_ID = 0` en un solo teléfono, $16,520

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24 16:41:56 UTC, mismo teléfono y misma lectura que
  E-APP-029
- **Salida:** **61 filas**, **$16,520** en total. El desglose por día:
  - **58 del incidente de agosto** — **26** el 2026-08-11, **26** el 08-12 y
    **6** el 08-13;
  - **3 de ayer** — las tres condonaciones de E-APP-029.
- **Detalle de formato, y sirve para distinguirlos:** las filas de agosto traen
  **milisegundos** en la marca de tiempo; las de ayer **no**. Dos generaciones de
  captura conviviendo en la misma tabla.
- **Esto convierte E-APP-019 en MEDIDO por sus efectos.** Esa ficha pedía
  exactamente este conteo (*"contar en un Room de campo las filas con
  `GUARDADO_EN_MICROSIP = 1 AND DOCTO_CC_ID = 0` y cuánto restan"*). Son
  **$16,520 que `sumImporteNoReconocidoPorElServidor` resta del saldo mostrado**
  en ese teléfono — salvo las filas que otra fila nombre por
  `PAGO_RECIBIDO_ID`, que la consulta excluye (`PaymentDao.kt:864-877`). **Cuánto
  de los $16,520 sobrevive a esa exclusión no se midió.**
- **Enlaza:** la nota de memoria *"Pago marcado enviado SIN llegar
  (2026-08-31)"* y *"11 pagos nunca llegaron a Microsip (2026-08-17)"*. Las
  fechas de agosto (11, 12, 13) **no** son las de ese incidente: son anteriores.
  **Si son el mismo evento o uno distinto, no se determinó.**
- **Límite honesto:** es **un** teléfono. No dice nada de la flota.
- **Procedencia:** la salida cruda no está en el árbol.
- **Guardada por:** — (es un censo)
- **Caduca si:** se depuran esas filas o se cierra el camino que las produce

### E-APP-033 · No es un patrón repetido: un solo cargo con más de una condonación

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24 16:41:56 UTC, mismo teléfono y misma lectura que
  E-APP-029
- **Cómo y salida:** `GROUP BY DOCTO_CC_ACR_ID HAVING COUNT(*) > 1` sobre las
  filas de condonación → **un solo cargo**, el `14417151`.
- **Control positivo — y aquí es indispensable, porque la afirmación es una
  ausencia:** esa misma consulta **devolvió** el cargo conocido con sus
  **cuatro** filas. La consulta habría encontrado un segundo caso si existiera.
- **Límite honesto, y es el mismo de E-APP-025:** es un teléfono y es **el
  histórico que ese teléfono todavía tiene**. La tabla `Payment` se poda por una
  sola vía —el borrado por ausencia de E-APP-001/E-APP-016—, así que un caso
  viejo pudo haber desaparecido del aparato sin dejar rastro. **"Uno
  encontrado" es cota inferior, no el universo.**
- **Consecuencia:** el defecto de E-APP-031 es real y **raro**, no sistemático.
  Eso cambia la urgencia, no la corrección.
- **Procedencia:** la salida cruda no está en el árbol.
- **Guardada por:** — (es un censo)
- **Caduca si:** aparece un segundo cargo, o se lee otro teléfono

### E-APP-034 · El conjunto a borrar SÍ alcanza el tamaño peligroso: 5,522 pagos en una zona

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24 16:41:56 UTC, mismo teléfono y misma lectura que
  E-APP-029
- **Salida:** **5,627 pagos** en la tabla `Payment`, de los cuales **5,522** en
  la zona **21551** — que es la que `getActiveIDsByZona` enumera entera, sin
  ventana (E-APP-001, `PaymentDao.kt:718-721`).
- **La cuenta que importa:** 5,522 ÷ 900 (`SQLITE_MAX_IN_PARAMS`) ≈ **6,1**.
  Es **seis veces** el tope. La pregunta abierta de la compuerta del 2026-09-23
  (*"¿el volumen de fantasmas por corrida pasa de ~900?"*) tiene respuesta del
  lado del **conjunto local**: un `/ids` que devuelva vacío —o truncado—
  clasifica **5,522 ids como fantasmas** y se los manda a un solo `IN (...)`.
- **Lo que esto NO mide:** cuántos **fantasmas** produce una corrida real. Mide
  la **cota superior** del conjunto, que es lo que decide si el desbordamiento
  es alcanzable. Es la mitad de la pregunta; la otra mitad sigue sin medir.
- **Por qué aun así el defecto es latente:** el tope de 999 sólo existe por
  debajo de API 31, y hoy no hay aparatos ahí (**E-APP-036**).
- **Procedencia:** la salida cruda no está en el árbol.
- **Guardada por:** — (es un censo)
- **Caduca si:** se acota la enumeración local, o se trocean los tres borrados

### E-APP-035 · El reporte de cobranza va holgado HOY: 142 cargos contra el tope de 900

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24 16:41:56 UTC, mismo teléfono y misma lectura que
  E-APP-029
- **Salida:** **142 cargos distintos** en la semana del reporte; **155** con el
  corte ampliado. Contra `SQLITE_MAX_IN_PARAMS = 900`, holgado por un factor de
  ~6.
- **Qué acota, exactamente:** el tamaño de los dos `IN (...)` **sin trocear** de
  `:feature:collectionReport` (**E-APP-042**). Hoy no revientan porque el
  conjunto es chico, no porque alguien lo haya acotado.
- **Es un margen de HOY, no una propiedad del diseño.** Nada en el código limita
  el número de cargos de una semana. Un cobrador con más ruta, una semana de
  cierre o un corte más ancho lo mueven, y el tope no se mueve con él.
- **Contrasta con E-APP-034:** el mismo teléfono, el mismo tope, dos conjuntos
  — uno seis veces por encima y otro seis veces por debajo. Por eso los dos
  hechos van en fichas separadas: **medir uno no dice nada del otro**.
- **Procedencia:** la salida cruda no está en el árbol.
- **Guardada por:** — (es un censo)
- **Caduca si:** crece la ruta, se amplía el corte, o se trocean los dos `IN`

### E-APP-036 · No hay teléfonos por debajo de API 31 en servicio — el tope de 999 es latente, no vigente

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24, barrido **exhaustivo** del tramo `sdk ≤ 30` sobre los
  aparatos que reportan al backend
- **Salida:** **un solo aparato** en todo el tramo, con **último rastro el
  2026-03-12**, y ese cobrador **ya cambió de teléfono**. Cero aparatos
  `sdk ≤ 30` activos hoy.
- **Control positivo — y es obligatorio, porque esto es una ausencia:** el
  barrido fue **exhaustivo sobre el tramo**, no una muestra: recorre cada nivel
  de sdk hasta 30 y **sí devolvió** el aparato de marzo. La consulta habría
  encontrado a los demás si existieran. *(Lo que **no** se enseñó por escrito es
  la salida cruda por nivel de sdk; la afirmación descansa en el informe de esa
  corrida.)*
- **Lo que esto hace con E-APP-010:** lo baja de **defecto activo** a **defecto
  latente**. El tope de `SQLITE_MAX_VARIABLE_NUMBER = 999` vive por debajo de
  API 31 (`SqliteInParams.kt:6-7`), y hoy nadie está ahí.
- **Y lo que NO hace:** cerrarlo. `app/build.gradle.kts:79` sigue en
  `minSdk = 24`, así que **la app acepta que vuelva a entrar uno** — un teléfono
  de repuesto, un aparato viejo de la bodega, un cobrador nuevo. El día que
  entre, el defecto se reactiva en silencio y con 5,522 filas esperándolo
  (E-APP-034). Subir `minSdk` a 31 lo cerraría de verdad; trocear también.
- **Procedencia:** la salida cruda no está en el árbol.
- **Guardada por:** — (es un censo de flota)
- **Caduca si:** entra un aparato `sdk < 31`, o sube `minSdk`

### E-APP-037 · No existe telemetría del borrado de fantasmas, y la que existe no sale del teléfono

- **Nivel:** MEDIDO (los dos extremos) · **Estado:** VIGENTE
- **Medido:** 2026-09-24. El lado del código, leyendo
  `CobranzaReconciler.kt`; el lado del campo, en la lectura de E-APP-029.
- **El hueco, LEÍDO:** `CobranzaReconciler.kt:308-310` —el borrado de pagos
  fantasma— anuncia con **`Log.i` y nada más**. Logcat es volátil: se pierde al
  reiniciar y nunca sale del aparato. Lo mismo `:373-374` para los saldos.
  **Después del hecho no hay forma de saber si una corrida borró tres filas o
  tres mil**, que es justo el dato que la compuerta del 2026-09-23 pidió para
  poder poner una cota (E-APP-014).
- **Control positivo, y es el que convierte esto en hallazgo:** en **el mismo
  archivo**, `collapseUuidTwins` (`:197`) y `collapseLegacyTwins` (`:279`)
  **sí** persisten vía `Logger.get().info(module = "COBRANZA", action =
  "COLLAPSE_TWIN", ...)` → Firestore. Y **ese teléfono emitió 9 filas** de esa
  telemetría los días 23 y 24 (MEDIDO en la lectura de E-APP-029). O sea: el
  canal **existe, funciona y está probado en campo** — el borrado de fantasmas
  simplemente no lo usa. No es que no se pueda; es que no se hizo.
- **Segundo hueco, LEÍDO — y es peor, porque parece que sí hay telemetría:**
  el único destino de `CobranzaSyncTelemetry` es un doble que **registra y
  devuelve**, cuyo `drain()` el llamador toma por **entrega confirmada** y
  después **purga**. **Nada de esa telemetría sale jamás del teléfono.** Una
  instrumentación que se ve viva en el código y muere en memoria es peor que no
  tenerla: invita a creer que el dato existe.
  *(Nivel honesto: esto se registra como **LEÍDO del informe de análisis**. La
  cadena `CobranzaSyncTelemetry` → doble → `drain()` → purga **no se reverificó
  línea por línea aquí**; lo que sí se verificó es que `E-APP-014` ya había
  medido que los dos únicos aciertos de `error(` en el paquete son
  `CobranzaSyncTelemetry.kt:137` y `:319`, el segundo **un override no-op**.
  **Qué lo volvería MEDIDO/LEÍDO completo:** abrir `CobranzaSyncTelemetry.kt` y
  citar el doble y su `drain()` por línea.)*
- **Consecuencia:** E-APP-014 sigue sin poder cerrarse. Una cota contra el
  borrado masivo necesita saber qué es normal, y hoy nadie lo sabe.
- **Guardada por:** — (por definición, nada)
- **Caduca si:** el borrado de fantasmas emite por `Logger.get()`, o
  `CobranzaSyncTelemetry` gana un destino real

### E-APP-038 · El teléfono corría 2.18.1 el 23-sep, y 2.18.1 **SÍ** contiene el arreglo del doble descuento — que no toca la condonación

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24. La versión, en la lectura del aparato (tabla
  `app_logs` del mismo Room); la genealogía, con `git` sobre el checkout
  principal de `msp-app-kt`.
- **La versión, fechada:** el teléfono corría **2.18.1 a las 15:25 del
  2026-09-23** —o sea **antes** de las cuatro condonaciones de las 15:27— y la
  instalación fue **~1 h antes**. Esto **cierra el hueco que E-APP-020 dejó
  abierto** (*"el endpoint reporta 2.18.1 pero sin fecha del reporte, así que no
  prueba qué corría en ese momento"*): ahora sí está fechado.
- **La genealogía, MEDIDA aquí:**

  ```
  $ git merge-base --is-ancestor c28cdb36 15ae6cfb ; echo $?
  0
  $ git show -s --format='%H %ad %s' --date=iso 15ae6cfb
  15ae6cfb… 2026-09-23 13:47:51 -0600 chore(release): 2.18.1 (62)
  ```

  `c28cdb36` es *"fix(cobranza): el saldo deja de descontar dos veces el pago
  recién cobrado"*, 2026-09-23 13:14:58. **La 2.18.1 lo contiene.**
- **Control positivo y control negativo:** `--is-ancestor 130e4089 15ae6cfb` →
  **0** (afirma cuando debe) y `--is-ancestor 15ae6cfb c28cdb36` → **1** (niega
  cuando debe). El comando discrimina en las dos direcciones.
- **Y ahora lo que importa — ese arreglo NO toca la condonación.**
  `git show --stat c28cdb36` da **seis archivos**: `CobranzaReconciler.kt`,
  `CobranzaSyncManager.kt`, `SqliteInParams.kt` (nuevo), `VentaDto.kt`,
  `CobranzaSyncManagerTest.kt` y `PaymentDao.kt`. **No aparece
  `NewForgivenessDialog.kt` ni `SaleDao.kt`.** Es decir: el teléfono corría la
  versión **con** el arreglo del doble descuento y aun así produjo E-APP-029 y
  E-APP-030 — porque ese arreglo cubre el camino del **sync**, no el de la
  **captura**.
- **Contra qué previene:** contra leer "ya está arreglado, trae la 2.18.1" y
  cerrar el caso. La 2.18.1 arregla otra cosa.
- **No contradice a E-APP-028**, la complementa: aquélla midió que **`v2.18.0`
  NO** lo contiene; ésta, que **`15ae6cfb` / 2.18.1 SÍ**. Y la 2.18.1 sigue
  **sin etiquetar**, así que "2.18.1" se identifica por commit, no por tag.
- **Guardada por:** — (es estado del repositorio y una lectura de campo)
- **Caduca si:** se etiqueta la 2.18.1, o se publica una versión posterior

### E-APP-039 · Una prueba verde que finge guardar el troceo y no guarda nada

- **Nivel:** LEÍDO (la cadena) · **Estado:** VIGENTE
- **Leído:** 2026-09-24, rama `feat/notas-visibles` (`d88dfb8c`)
- **La prueba:**
  `app/src/test/.../core/sync/pendingwork/data/visits/RoomPendingVisitsStoreTest.kt:72-82`
  — `` `un lote mayor al tope de parametros de SQLite se trocea y marca todo` ``,
  con `val many = List(1500) { "v-$it" }` (`:76`) y un comentario (`:74-75`) que
  asegura: *"1500 > SQLITE_MAX_VARIABLE_NUMBER (999): sin trocear, SQLite lanza
  'too many SQL variables' — el error silencioso que CLAUDE.md registra"*.
- **Por qué no guarda nada — la cadena de herencia, verificada:**
  - `RoomPendingVisitsStoreTest.kt:17` — `class RoomPendingVisitsStoreTest : RoomTestBase()`
  - `core/testing/.../RoomTestBase.kt:9` — `abstract class RoomTestBase : RobolectricTestBase()`
  - `core/testing/.../RobolectricTestBase.kt:8-9` — `@RunWith(RobolectricTestRunner::class)`
    y **`@Config(sdk = [33], ...)`**.

  **En sdk 33 el tope de 999 no aplica** —es de API < 31, `SqliteInParams.kt:6-7`—
  y encima Robolectric corre sobre el SQLite del escritorio, cuyo tope es de
  decenas de miles (`SqliteInParams.kt:16-19`). **Dos razones independientes,
  cada una suficiente.**
- **La consecuencia — INFERIDO, y se puede medir en un minuto:** **pasaría
  igual sin el `.chunked()`**. La prueba afirma un comportamiento que su entorno
  no puede distinguir de su ausencia. **Qué lo volvería MEDIDO:** quitar el
  `.chunked(...)` del store, correr la prueba y enseñar que sigue **verde**. Es
  la comprobación de reversión que `registro-de-evidencia.md` §4.5 exige y que
  aquí nadie hizo.
- **Y la red instrumentada tampoco la cubre:**
  `.github/workflows/instrumented-tests.yml:73` corre **`api-level: [34]`**, un
  solo nivel — mientras su **propio comentario**, `:67-72`, reconoce que
  *"`minSdk` es 24 y `targetSdk` 35, asi que lo honesto seria una matriz
  24/35"*, y explica que se arranca con 34 *"y se amplia cuando el job tenga
  historial de estabilidad"*. La decisión está razonada y es defendible; el
  punto es que **mientras siga en 34, ningún troceo está guardado por nada**.
- **Guardada por:** — es la ficha de una prueba que no guarda
- **Caduca si:** la matriz gana un nivel por debajo de 31, o la prueba se mueve
  a `androidTest`

### E-APP-040 · «Ninguna prueba puede detectar que falta el troceo» — falso como está redactado

- **Nivel:** LEÍDO · **Estado:** VIGENTE (es una **corrección a un comentario
  del código**)
- **Leído:** 2026-09-24
- **El comentario dice** (literal, `SqliteInParams.kt:16-19`):

  > `**Ninguna prueba puede detectar que falta el troceo**: Robolectric corre`
  > `sobre el SQLite de escritorio, cuyo tope es de decenas de miles. Por eso el`
  > `porqué vive aquí, en el código, que es la única red que queda.`

- **Qué es cierto y qué no.** La **premisa** es correcta: bajo Robolectric no se
  detecta. La **conclusión** no se sigue: *"ninguna prueba"* incluye las
  **instrumentadas**, que corren en un emulador con el SQLite de Android de
  verdad. Añadir **`24`** o **`30`** a la matriz de
  `.github/workflows/instrumented-tests.yml:73` —hoy `[34]`— vuelve el
  desbordamiento **reproducible y detectable**. La frase honesta no es *"no se
  puede"*: es **"nadie lo intentó"**.
- **Por qué importa, y no es pedantería:** ese comentario es el argumento con el
  que el porqué del troceo se dejó **sólo en el código** —*"la única red que
  queda"*—, y es el que E-APP-010 citó para explicar por qué los tres borrados
  no tienen prueba. Una afirmación de imposibilidad **cierra la búsqueda**. Es
  exactamente el patrón que `registro-de-evidencia.md` §1 describe: un
  comentario que justificó un diseño y que nadie verificó porque parecía ya
  verificado.
- **Contradice:** el propio comentario de `.github/workflows/instrumented-tests.yml:67-72`,
  que **en el mismo repositorio** dice que lo honesto sería una matriz 24/35 —
  o sea, alguien ya sabía que el nivel de API es una variable de prueba.
- **Acción pendiente:** corregir el comentario en sitio y citar E-APP-040 desde
  ahí. Mientras no se haga, la frase sigue viva en su lugar original.
- **Guardada por:** — (sin prueba; ésa es la afirmación)
- **Caduca si:** se corrige el comentario, o la matriz gana un nivel < 31

### E-APP-041 · `.chunked()` a secas es un arreglo INCORRECTO para un `DELETE`

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-24
- **El problema:** hoy cada uno de los tres borrados de E-APP-010 es **una
  sentencia**, y una sentencia de Room lleva su transacción implícita: o borra
  todo o no borra nada. Trocearla la convierte en ***N* sentencias**, y un fallo
  a la mitad —el proceso muere, el disco se llena, la app pasa a segundo plano—
  **deja los trozos anteriores commiteados**. Se cambia un fallo ruidoso y total
  por un borrado parcial y silencioso. En el camino del dinero eso es un
  retroceso, no un arreglo.
- **Y el conteo que se reporta ya miente, hoy:** `reconcilePagosViaIds` devuelve
  `Pair(pagoPhantoms.size, pagosMissing.size)` (`CobranzaReconciler.kt:359`) —
  **el tamaño del conjunto que se pidió borrar, no el que se borró**. Ese número
  sube por `ReconcileOutcome.Ok(pagosPhantomsDeleted = ...)` (`:152-153`) con un
  nombre que promete filas borradas. Troceado sin transacción, la mentira pasa
  de teórica a operativa: el primer trozo revienta y el resultado sigue
  diciendo 5,522.
- **El patrón correcto ya existe en el repositorio, a 400 líneas:**
  `CobranzaSyncManager.kt:797-822` —dentro de `mergePagos`— envuelve **los
  trozos** en `db.withTransaction { ... }`, con
  `doctoCcIds.chunked(SQLITE_MAX_IN_PARAMS).forEach { ... }` (`:807-809`) y
  `uuidTwins.chunked(SQLITE_MAX_IN_PARAMS).forEach { ... }` (`:818-820`)
  **dentro** de esa transacción, y su comentario `:804` lo nombra: *"Un DELETE
  por trozo, no uno por fila."* Es el mismo commit (`1d8ae40b`) que dejó los
  tres borrados del reconciliador sin tocar.
- **Consecuencia para quien vaya a arreglar E-APP-010:** el arreglo es
  `db.withTransaction { ids.chunked(SQLITE_MAX_IN_PARAMS).forEach { ... } }`,
  **sumando lo que cada trozo devuelve**, no `ids.chunked(...).forEach { ... }`
  a secas. Y para `CobranzaReconciler.kt:194` hay un cuidado extra: ese sitio ya
  corre **dentro** de la transacción de `:335` cuando lo llama `:347`, así que
  anidar otra ahí no es lo mismo que abrirla en `:103`.
- **Guardada por:** — (sin prueba; y por E-APP-040, sí se podría tener una)
- **Caduca si:** se trocean los tres borrados con transacción y conteo real

### E-APP-042 · Dos `IN (...)` sin trocear que nadie había mirado, en `:feature:collectionReport`

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-24
- **Dónde — los dos:**
  - `core/database/.../dao/sale/SaleDao.kt:68` —
    `WHERE DOCTO_CC_ACR_ID IN (:acrIds)`, de `getSaleRefsByAcrIds` (`:71`).
    Único llamador:
    `feature/collectionReport/.../data/adapter/RoomPaymentsAdapter.kt:69` —
    `return saleDao.getSaleRefsByAcrIds(acrIds).associateBy { it.saleId }`.
    **Sin `.chunked(...)`.**
  - `core/database/.../dao/ClienteDao.kt:58` —
    `SELECT CLIENTE_ID, NOMBRE FROM cliente WHERE CLIENTE_ID IN (:ids)`, de
    `getNombresByIds` (`:59`). Único llamador:
    `feature/collectionReport/.../data/adapter/RoomVisitsAdapter.kt:43` —
    `return clienteDao.getNombresByIds(ids).associate { ... }`.
    **Sin `.chunked(...)`.**
- **Qué pantalla es:** el **reporte de cobranza**, el que el cobrador imprime al
  cerrar el día. Los dos son consultas anti-N+1 —su propio KDoc lo dice
  (`ClienteDao.kt:53-56`)— y por eso reciben el lote entero de un tirón: el
  arreglo del N+1 es lo que creó el `IN` sin cota.
- **Nota deliberada:** son **lecturas**, no borrados, así que E-APP-041 no
  aplica igual — trocear un `SELECT` y unir los mapas es seguro y no rompe
  ninguna atomicidad. Es el caso fácil.
- **Hoy van holgados:** 142 cargos en la semana (155 con el corte ampliado)
  contra el tope de 900 — **E-APP-035**, MEDIDO. Y el tope sólo muerde por
  debajo de API 31, donde hoy no hay nadie (**E-APP-036**). **Latente por
  partida doble.**
- **Por qué se registra igual:** porque la búsqueda que encontró los tres del
  reconciliador (E-APP-010) no miró este módulo, y "no lo miramos" es un estado
  distinto de "está bien".
- **Guardada por:** — (sin prueba; y por E-APP-039, la que existe para el
  troceo de visitas no guarda nada)
- **Caduca si:** se trocean, o crece la ruta del cobrador

### E-APP-043 · El diálogo de condonación no tiene NINGUNA de las protecciones del abono nuevo — trece comparadas

- **Nivel:** LEÍDO (la comparación) + MEDIDO (el censo de pruebas) ·
  **Estado:** VIGENTE
- **Leído / medido:** 2026-09-24, rama `feat/notas-visibles` (`d88dfb8c`)
- **Amplía E-APP-023**, que comparó **tres**. Son trece.

| # | Protección | Abono nuevo (`:feature:pagos`) | Condonación (`NewForgivenessDialog`) |
|---|---|---|---|
| 1 | Clave idempotente estable | `RegistrarAbonoViewModel.kt:119-120` — `savedStateHandle.get(CLAVE_ABONO_ID) ?: UUID.randomUUID()...also { savedStateHandle[...] = it }` | `:111` — `UUID.randomUUID()` **dentro** de cada confirmación |
| 2 | Guarda anti-doble-toque **síncrona** | `:660-664` — `if (yaSeEncolo \|\| actual.guardando \|\| ...) return`; `yaSeEncolo = true` antes del `launch` | ninguna: `:271-274` llama directo |
| 3 | Guarda que **sobrevive al proceso** | `:122-126` — `yaSeEncolo` sobre `SavedStateHandle` | ninguna |
| 4 | Revalidación contra el saldo **vigente** | `:686-688` `puedeEscribirse`, releído al confirmar | valida contra una **foto** (`ForgivenessScreen.kt:44-46`) |
| 5 | Segundo cinturón (caso de uso) | `RegistrarAbono.kt:50-61` — `bloqueosDe` otra vez, y reporta si la pantalla dejó pasar algo | ninguno |
| 6 | Tercer cinturón (al escribir) | `RegistroDeAbonoAdapter.kt:344-356` `sobrepasaElSaldo`, contra el `SALDO_REST` real | ninguno |
| 7 | Bloqueo **"venta sin saldo"** | `SeguridadDelAbono.kt:160` — `if (saldo <= Money.ZERO) add(VENTA_SIN_SALDO)`, con mensaje propio | no existe: el saldo ≤ 0 se manifiesta como dos errores sobre el **monto** (E-APP-024) |
| 8 | Aritmética con `Money` | `bloqueosDe(monto: Money, saldo: Money)` (`:154`) | `Double`: `inputValue.toDoubleOrNull()`, `sale.SALDO_REST` (`:147-152`) |
| 9 | Transacción **real** | `RegistroDeAbonoAdapter.kt:204` — `db.withTransaction { ... }` | `@Transaction` **inerte** (E-APP-045) |
| 10 | `NonCancellable` | `RegistroDeAbonoAdapter.kt:202` — `withContext(NonCancellable) { ... }` | ninguno: corre en el `coroutineScope` del diálogo, que muere al descartarlo |
| 11 | Encolado **incondicional** tras el commit | `:221` `encolarSubida(abono.abonoId)`, con su propio `try` (`:240-245`) que nunca tumba el dinero ya escrito | ninguno en el camino de escritura (**E-APP-046**) |
| 12 | Telemetría con código grepeable | `PagosTelemetria.CODE_ABONO_BLOQUEADO_EN_APLICACION` / `..._EN_ESCRITURA` | ninguna |
| 13 | Pruebas | diez y pico archivos (ver el censo) | ninguna que ejercite el diálogo |

- **El censo de pruebas — MEDIDO:** `git ls-tree -r --name-only main | grep -i forgive`
  → **tres archivos**, `NewForgivenessDialog.kt`, `ForgivenessScreen.kt` y
  `feature/collectionReport/.../domain/model/Forgiveness.kt`. **Ninguno en
  `src/test/` ni `src/androidTest/`.**
- **Control positivo — y hubo que reforzarlo:** el control que traía el informe
  (*"el mismo patrón sí encuentra `feature/collectionReport/.../Forgiveness.kt`"*)
  prueba que el `grep` casa, **no** que el listado contenga archivos de prueba.
  El control fuerte es
  `git ls-tree -r --name-only main | grep -iE 'src/(test|androidTest).*[Aa]bono'`
  → **diez archivos** (`RegistrarAbonoTest.kt`, `SeguridadDelAbonoTest.kt`,
  `RegistroDeAbonoAdapterTest.kt`, `AbonoMatrixScreenshotTest.kt`, …). El
  listado **sí** trae pruebas cuando existen; para la condonación no trae
  ninguna.
- **PRECISIÓN, y baja el filo de "cero pruebas":** sí hay pruebas que **nombran**
  `NewForgivenessDialog` —`RetiroDelDialogoDePagoTest.kt:85`,
  `RetiroDelDialogoDeVisitaTest.kt:76`, `SaleIdSpacesCallSitesTest.kt:75`— pero
  lo usan como **control positivo de un escáner de fuentes** (*"el símbolo
  hermano que sí existe"*, `RetiroDelDialogoDeVisitaTest.kt:26`), no ejercitan
  su comportamiento. Y `PaymentTimestampTest.kt` cubre el helper de la marca de
  tiempo, no el diálogo. **La afirmación exacta es: cero pruebas del
  comportamiento del diálogo de condonación.** MEDIDO por
  `grep -rn 'NewForgivenessDialog\|ForgivenessScreen' --include='*.kt' .`, cuyos
  aciertos en `src/test/` son todos comentarios o cadenas de escáner.
- **Por qué es dinero:** el abono y la condonación **escriben la misma tabla por
  el mismo `PaymentFactory`** y bajan el mismo `SALDO_REST`. Trece protecciones
  de diferencia sobre la misma escritura.
- **Guardada por:** — nada
- **Caduca si:** el diálogo se migra a `:feature:pagos`, o gana cualquiera de las
  trece

### E-APP-044 · Un comentario que miente, y es grave: «este bloque sigue siendo su única puerta»

- **Nivel:** LEÍDO · **Estado:** VIGENTE (es una **corrección a un comentario
  del código**)
- **Leído:** 2026-09-24
- **El comentario dice** (literal,
  `app/.../features/sales/components/saleactionssection/SaleActionsSection.kt:57-58`):

  > `**La condonación no se toca**: sigue siendo el mismo `NewForgivenessDialog``
  > `con la misma lógica, y este bloque sigue siendo su única puerta.`

- **Es falso, y el propio repositorio lo desmiente en tres sitios:**
  - `DestinosDeCobranzaGraph.kt:171` — `navController.navigate(Screen.Forgiveness.createRoute(ventaId))`,
    bajo un comentario (`:165-169`) que dice literal *"Puerta **NUEVA** (el dueño
    la pidió en el detalle de venta nuevo, no sólo en el legado)"*.
  - `DestinosDeCobranzaGraph.kt:253` — `destinoDeCondonacion(navController)`, y
    su registro en `:272-281`, que monta `ForgivenessScreen` → el mismo diálogo.
  - `SaleActionsSection.kt:64` — la puerta legada, la que el comentario describe.

  **Son dos puertas vivas**, y no se comportan igual: por la nueva,
  `onDismissRequest` es `popBackStack()` (`ForgivenessScreen.kt:63`) y se lleva
  el ticket por delante (**E-APP-031**); por la legada es
  `{ openForgivenessDialog = false }` (`SaleActionsSection.kt:66`) y el ticket se
  queda. **El mismo botón hace dos cosas distintas según por dónde se entró.**
- **Y la parte grave, que es la que hay que leer dos veces:** el **mismo
  comentario**, líneas **`:43-50`**, enumera los tres defectos por los que se
  **retiró** el `NewPaymentDialog` legado —
  (a) *"su clave de idempotencia era un `remember { UUID.randomUUID() }` —muere
  al rotar o al morir el proceso, y el reintento cobra dos veces—"*,
  (b) *"su 'atomicidad' era un `@Transaction` inerte fuera de un `@Dao`"*,
  (c) *"sus errores morían en un `printStackTrace()`"*—
  y **los tres siguen vivos en el diálogo de condonación**, que el mismo párrafo
  declara intacto. Verificado uno por uno:
  - **(a) — vivo y peor.** No es *literalmente* un `remember { UUID.randomUUID() }`:
    es `UUID.randomUUID()` **dentro** de `handleSaveForgiveness()`
    (`NewForgivenessDialog.kt:111`), o sea un id nuevo **por cada toque**, no uno
    por instancia de pantalla. Más frágil que el que se retiró. *(Esta es la
    única de las tres donde la palabra "literal" no aplica; se anota para no
    inflar la afirmación.)*
  - **(b) — vivo y literal.** `savePayment` → `PaymentsLocalDataSource.saveAndEnqueue`
    (`:168-175`) → `insertPaymentAndUpdateSale` (`:158-167`), cuyo `@Transaction`
    de `:158` **no genera nada** porque la clase no es un `@Dao` (**E-APP-045**).
    Es el mismo método que el KDoc de `RetiroDelDialogoDePagoTest.kt:21-25` cita
    por su nombre como el defecto de atomicidad del diálogo retirado.
  - **(c) — vivo, y la variante es peor que un `printStackTrace()`.**
    `PaymentsViewModel.savePayment` (`:455-473`) sí atrapa y escribe
    `_savePaymentState.value = ResultState.Error(...)` (`:470`) — pero
    **`NewForgivenessDialog` nunca lee `savePaymentState`** (MEDIDO:
    `grep -n 'savePaymentState' NewForgivenessDialog.kt` → **cero aciertos**;
    control positivo: el mismo grep sí encuentra `paymentsViewModel` en `:78`,
    `:126` y `:140`). Un `printStackTrace()` al menos deja una línea en logcat.
    Esto no deja nada, y la pantalla **sigue adelante igual**.
- **Por qué importa:** ese párrafo es el argumento con el que la condonación
  quedó fuera de la migración. Dice *"no se toca"* apoyándose en que es la única
  puerta, y describe con precisión quirúrgica tres defectos que no vio que
  tenía enfrente. Es el caso de `registro-de-evidencia.md` §1 en su forma más
  pura: **un comentario correcto sobre lo que arregló y falso sobre lo que
  quedó.**
- **Acción pendiente:** corregir el comentario en sitio y citar E-APP-044.
- **Guardada por:** — (sin prueba)
- **Caduca si:** se cierra una de las dos puertas, o se corrige el comentario

### E-APP-045 · `PaymentsLocalDataSource` no es un `@Dao`, así que su `@Transaction` no genera nada

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-24
- **Dónde:**
  `app/.../data/local/datasource/payment/PaymentsLocalDataSource.kt:16` —
  `class PaymentsLocalDataSource @Inject constructor(private val paymentDao: PaymentDao, private val saleDao: SaleDao)`.
  **Una clase ordinaria**: no lleva `@Dao`, no es `abstract`, no es una
  `interface`. Importa `androidx.room.Transaction` (`:4`) y la usa en `:158`,
  sobre `insertPaymentAndUpdateSale` (`:159-167`).
- **Qué implica:** `@Transaction` es una anotación que **el procesador de Room
  lee al generar la implementación de un `@Dao`**. Fuera de un `@Dao` no hay
  nada que generar: la anotación queda de adorno. Las dos escrituras de
  `:165-166` —`paymentDao.savePayment(payment)` y
  `saleDao.updateTotal(saleId, newAmount, newEstadoCobranza)`— corren **sueltas**.
  Un fallo entre las dos deja **el pago contado con el saldo intacto**, o al
  revés.
- **El repositorio ya lo sabía, por escrito, en dos sitios:**
  `SaleActionsSection.kt:47-48` y `RetiroDelDialogoDePagoTest.kt:21-25`, los dos
  nombrando `PaymentsLocalDataSource.saveAndEnqueue` y el *"`@Transaction`
  **inerte fuera de un `@Dao`**"*. Se documentó como razón para **retirar** el
  diálogo de pago legado — y se dejó en pie para la condonación, que pasa por el
  mismo método.
- **El abono nuevo lo resuelve, y ahí sí es una transacción de verdad:**
  `RegistroDeAbonoAdapter.kt:204` — `db.withTransaction { pagos.saveAndEnqueue(...) }`,
  bajo `withContext(NonCancellable)` (`:202`) y con el comentario `:203`:
  *"El insert del pago y el descuento del saldo, o los dos o ninguno."* El mismo
  método, envuelto por fuera.
- **Contraste que vale la pena:** `SaleDao.kt:350-354` **sí** es un `@Transaction`
  que funciona (`replaceAll`), y su KDoc `:341-348` explica por qué. La
  anotación no está mal usada en el repositorio: está mal usada **ahí**.
- **Guardada por:** `app/src/test/.../PaymentsLocalDataSourceTest.kt:296`
  (`saveAndEnqueue_insertsPaymentAndDecrementsSaldo`) fija el **camino feliz**
  — que las dos escrituras ocurren. **No** fija la atomicidad: para eso haría
  falta fallar la segunda y comprobar que la primera se deshizo, y eso **no se
  puede** con la implementación actual, porque no hay transacción que deshacer.
- **Caduca si:** `insertPaymentAndUpdateSale` se envuelve en `db.withTransaction`,
  o se mueve a un `@Dao`

### E-APP-046 · `saveAndEnqueue` **no encola**, y el único encolado de la condonación es un servicio en primer plano

- **Nivel:** LEÍDO · **Estado:** VIGENTE · *(hallazgo del 2026-09-24, no venía
  en el encargo)*
- **Leído:** 2026-09-24
- **El nombre miente:**
  `PaymentsLocalDataSource.saveAndEnqueue` (`:168-175`) tiene **un solo
  cuerpo**: `insertPaymentAndUpdateSale(payment, saleId, newAmount, newEstadoCobranza)`.
  **No encola nada.** El `AndEnqueue` es historia fósil de cuando sí lo hacía.
- **Quién sí encola en el camino de la condonación:** nadie en la corrutina de
  la escritura. El único encolado es el **efecto secundario del servicio de
  ubicación**: `NewForgivenessDialog.kt:128-131` arranca
  `UpdateLocationService` con `payment_id` en el `Intent`, y de ahí
  `UpdateLocationHandler.handle` llama `enqueuePayment(paymentId)`.
- **Y el código lo dice, con todas sus letras** —el KDoc de
  `UpdateLocationHandler.kt`, en la rama `paymentId != null`:

  > `Desde el Arreglo C RegistroDeAbonoAdapter ya encola en la misma corrutina`
  > `de la escritura, asi que este encolado es la segunda red (y el unico del`
  > `camino de la condonacion).`

  El mismo archivo explica, para las **visitas**, por qué eso era un defecto y
  se arregló: *"If this `Service` never ran (permission denied, Play Services
  down, foreground-service start refused), the visit was written to Room and
  never enqueued."* **La lección llegó a las visitas y al abono; a la
  condonación no.**
- **Por qué es dinero — INFERIDO:** una condonación escrita con el servicio de
  ubicación caído (permiso denegado, Play Services, restricción de arranque en
  primer plano, batería) queda en Room **sin encolar**. No se pierde para
  siempre —`PaymentsPendingSynchronizer` recoge en el siguiente login lo que
  tenga `GUARDADO_EN_MICROSIP = 0`—, pero **se retrasa hasta el siguiente login**
  y el cobrador no se entera. **Qué lo volvería MEDIDO:** negar el permiso de
  ubicación en un aparato, condonar, y mirar si hay trabajo encolado.
- **No explica E-APP-029.** Las tres filas que no llegaron tienen
  `GUARDADO_EN_MICROSIP = 1`, o sea **sí** se subieron. Este defecto es otro, y
  se registra aparte para que no se confundan.
- **Guardada por:** — (sin prueba que fije el encolado de la condonación)
- **Caduca si:** la condonación encola en su propia corrutina, o
  `saveAndEnqueue` recupera su nombre

### E-APP-047 · El diálogo de condonación no espera a que la escritura termine

- **Nivel:** LEÍDO · **Estado:** VIGENTE · *(hallazgo del 2026-09-24, no venía
  en el encargo)*
- **Leído:** 2026-09-24
- **Dónde:** `NewForgivenessDialog.kt:126` — `paymentsViewModel.savePayment(forgiveness)`.
  `PaymentsViewModel.savePayment` (`:455-473`) **no es `suspend`**: abre su
  propio `viewModelScope.launch { ... }` (`:456`) y **retorna inmediatamente**.
- **Consecuencia:** las líneas `:128` a `:140` —arrancar el servicio de
  ubicación, navegar al ticket, limpiar el campo, cerrar el diálogo, recargar el
  historial— corren **sin saber si el pago se escribió**. El diálogo no espera,
  no comprueba y, por **E-APP-044(c)**, tampoco observa el error.
- **Por qué importa sumado a lo demás:** es la tercera pata del mismo banco.
  El cobrador no ve confirmación (E-APP-031), la app no le dice si falló
  (E-APP-044c) y la escritura ni siquiera había terminado cuando la pantalla
  volvió a su sitio. Reintentar es la única conducta razonable que le queda.
- **Contrasta con el abono nuevo:** `RegistroDeAbonoAdapter` escribe **dentro**
  de `withContext(NonCancellable) { db.withTransaction { ... } }` (`:202-211`) y
  la pantalla sólo pasa a `registrado` cuando eso volvió.
- **Guardada por:** — (sin prueba)
- **Caduca si:** `savePayment` se vuelve `suspend`, o el diálogo espera su
  resultado antes de navegar

---

### E-APP-048 · Desde 2.18.0 el saldo del teléfono resta otra vez abonos que el servidor ya aplicó: las capturas de la era Node

- **Nivel:** MEDIDO · **Estado:** CERRADA en rama (`msp-app-kt` `dedee4a7`, sin publicar)
- **Medido:** 2026-09-30, teléfono de `juan.martinez@msp.com` (app 2.19.2) por el
  depurador remoto, sólo `SELECT`, con canario `COUNT(*)`; producción
  (`MUEBLERA_SNP`) por `isql` en transacción de sólo lectura.
- **El caso:** Q00002413 (cargo 14186779). Servidor: `SALDO` 3,800 = 12,800 −
  8,500 − 500, cuadra con sus 35 abonos (control). Room: `SALDO_REST` 3,550 =
  base 3,800 − 250. La única fila que resta es `cfd7bc17-…` (11-ago, $250,
  `GUARDADO_EN_MICROSIP = 1`, `DOCTO_CC_ID = 0`, nadie la nombra). Los abonos del
  22 y del 29-sep están anotados y nombrados (control: no restan).
- **En producción** `cfd7bc17` existe en `MSP_PAGOS_RECIBIDOS` con
  `DOCTO_CC_ID = 15866668`, `ESTADO = A` e **`IMPTE_DOCTO_CC_ID` NULL**; el
  documento tiene un solo abono vivo, mismo cargo y monto. La subconsulta del sync
  (`pagos_repo.go:276`) da `pago_recibido_id` NULL para 15866669 (control:
  15893809 sí devuelve su UUID).
- **Por qué no se colapsa (LEÍDO):** el colapso UUID exige `PAGO_RECIBIDO_ID`
  (`PaymentDao.findCollapsibleUuidTwins`); el legacy exige `DOCTO_CC_ID > 0`
  (`deleteLegacyTwinsByDoctoCcIds`).
- **Cuándo empezó (MEDIDO, `app_logs`):** el ticket bueno del 22-sep (16:01) salió
  con 2.17.3; Juan instaló 2.18.0 a las 20:08. La resta entró en `c38c7e36`
  (v2.18.0) y `999a5f93` (v2.18.1) le agregó `DOCTO_CC_ID = 0`; las dos restan esta
  fila. Control: `git grep sumImporteNoReconocidoPorElServidor` da 0 en v2.17.3.
- **Producción, universo (MEDIDO 2026-10-01):** 514,296 capturas con
  `IMPTE_DOCTO_CC_ID` NULL, del 2024-09-15 al 2026-08-12 (API Node); desde el
  13-ago todas lo traen salvo 2 del 19-ago en estado `P`.
- **Verificada por:** compuerta ANTES del 2026-09-30 (agente independiente):
  SOSTIENE.
- **Guardada por:** `ResolucionDeCapturasSueltasTest`
  (`E-APP-048 caso Q00002413 …`, `E-APP-048 propiedad - 300 escenarios …`).
- **Caduca si:** el servidor llena `IMPTE_DOCTO_CC_ID` de las capturas Node, o la
  app deja de restar capturas sueltas.
- **Arreglo publicado:** app 2.19.3 (66), 2026-10-02 ~15:30, commit `62f2cab0`
  de msp-app-kt; remedición en E-APP-056.

### E-APP-049 · Alcance en la flota: 2,206 capturas sueltas, 1,725 ventas por debajo de Microsip

- **Nivel:** MEDIDO · **Estado:** VIGENTE hasta publicar el arreglo
- **Medido:** 2026-09-30 17:15 → 10-01 01:13 UTC, 50 de 54 teléfonos por el
  depurador remoto (sólo `SELECT`, canarios `M2.rowCount = N_FOSIL` y
  `M3.rowCount = N_ABAJO + N_ARRIBA` en los 50); cruce en producción el 2026-10-01.
  `config/db_debug` restaurado idéntico al terminar.
- **Teléfonos:** 30 de 50 con capturas sueltas; 2,206 filas, $547,838.
- **Producción, fila por fila** (`MSP_PAGOS_RECIBIDOS` + `DOCTOS_CC` +
  `IMPORTES_DOCTOS_CC`; canario: 2,199 encontradas = suma de los conteos por lote):
  - 2,188 ($528,738) aplicadas una vez, mismo cargo y monto;
  - 9 ($8,600) apuntan a un documento que no existe en `DOCTOS_CC`;
  - 7 ($9,500) no existen en el servidor; 5 están en `MSP_FAILED_INTENTS` como
    422 `pago_saldo_insuficiente` (STATUS `new`) y oficina capturó a mano el mismo
    monto el mismo día;
  - 2 ($1,000) condonaciones del 19-ago en estado `P`, `EX_SALDO_CARGO_EXCEDIDO`.
- **Ventas (contra `MSP_SALDOS_VENTAS` de producción):** 1,725 por debajo por
  capturas sueltas ($359,860, según la compuerta ANTES), 34 en $0 con deuda,
  **0 por encima**. Las 44 "sin explicar" del teléfono: 42 coinciden con producción
  (el teléfono tenía una base vieja, no es defecto).
- **Control:** `oscar.roque` en 2.17.3 tiene 166 capturas sueltas y 0 ventas abajo.
- **Caduca si:** se publica el arreglo y la remedición a 24–72 h da cero.

### E-APP-050 · `GET /v2/cobranza/pagos/{id}` distingue las cuatro clases, pero un 200 con documento no prueba que el documento exista

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-01 17:48 UTC, API Go local (binario `a56d58f`) contra el
  Firebird de dev, sólo GET. Repetido por la compuerta ANTES.
- **Respuestas:** era Node aplicada → 200 con `docto_cc_id`, cargo e importe en 0;
  moderna → 200 completa; pendiente con error → 200 `sincronizacion: pendiente`
  sin documento; inexistente → 404 `problem+json` con `pago_no_encontrado` en
  `errors[0].message`. **Un documento borrado de `DOCTOS_CC` también da 200 con
  documento.** Controles: ruta inexistente 404 `text/plain`; sin token 401.
- **Consecuencia de diseño:** el arreglo exige dos pruebas para reconocer una
  captura: el documento del GET **y** el gemelo del sync con ese documento, cargo
  e importe.
- **Guardada por:** `ResolucionDeCapturasSueltasTest` (`documento sin gemelo …`,
  `un 404 del API sin pago_no_encontrado no marca`).

### E-APP-051 · El arreglo de capturas sueltas, verificado en un aparato

- **Nivel:** MEDIDO · **Estado:** VIGENTE (sólo dev)
- **Medido:** 2026-10-01/02, Galaxy A25 (SM-A256E, Android 15) por cable, app
  `devlocal` contra el API local y el Firebird de dev, zona 21563. Base del
  teléfono leída binaria por `adb exec-out run-as`; servidor por `isql`.
- **Línea base:** 310 de 310 ventas iguales al servidor (control de la comparación).
- **Reproducción con la versión de hoy (`main`):** 4 capturas sembradas → 4 ventas
  abajo, $550, 0 arriba.
- **Con el arreglo:** 3 resueltas al saldo del servidor (2 con gemelo: copia
  borrada, gemelo intacto; 1 con 404: marcada −1); la de documento inexistente no
  se tocó. 309 iguales, 1 abajo (la esperada), 0 arriba; `Payment` 6,086 → 6,084.
- **Sin servidor:** el worker devolvió RETRY dos veces y no cambió nada; al volver
  el acceso se resolvió solo (23:12:14).
- **Resincronización completa forzada:** ninguna venta volvió a bajar.
- **Abono real con ticket:** Y00001481 $1,500 → $100 → $1,400 y Y00001967 $2,800 →
  $100 → $2,700; un solo abono de cada uno en el servidor.
- **No verificado:** el endpoint en producción, la escala (≈215 consultas en un
  teléfono), otros modelos, y la reparación corriendo mientras se registra un abono.

### E-APP-052 · El historial del ticket muestra como abono una captura marcada "no aplicada" (−1)

- **Nivel:** MEDIDO · **Estado:** CERRADA en rama `fix/capturas-sueltas-saldo`
  (msp-app-kt, sin publicar) el 2026-10-02
- **Medido:** 2026-10-02 en el aparato de E-APP-051: el ticket de Y00001481 lista
  "ABONO: 12/08/2026 – $100", que es la fila con `DOCTO_CC_ID = −1`.
- **Consecuencia:** el saldo es correcto, pero el cliente ve un abono que Microsip
  no tiene; donde oficina lo capturó a mano, el abono saldría dos veces.
- **Arreglo (decisión del dueño, 2026-10-02: ocultar):** `RoomPagosAdapter.aHistorial`
  descarta `DOCTO_CC_ID = −1` antes de contar descartes (afecta `pagosDe`, `pago(id)`
  y `pagosDelPeriodo`); el ticket filtra con `abonosDelTicket` en sus dos listas.
  Las condonaciones −1 siguen saliendo como "no aplicada" (`condonacionesDe`, sin cambio).
- **Pruebas que lo guardan:** `CondonacionesDeLaVentaTest` "el abono que el servidor no
  tiene no sale en el historial" y `AbonosDelTicketTest`; control en el mismo lote
  (aplicado y pendiente siguen). **Rojo al revertir, MEDIDO 2026-10-02:** sin el filtro
  cada una falla con exactamente `no-aplicado` de más.
- **Sin verificar:** `importesCobrados` (línea base de la ruta) no filtra −1; una fila
  −1 sigue contando en el techo. No se midió si mueve la línea base.

### E-APP-053 · La condonación rechazada busca su código donde el API no lo pone

- **Nivel:** INFERIDO (fuerte) · **Estado:** VIGENTE
- **Leído:** `PendingPaymentsWorker.esCondonacionRechazadaPorSaldo` lee un `"code"` de
  primer nivel; el API lo pone en `errors[].message` (`auth.go` `mapAppError`) y el
  404 medido en E-APP-050 tiene esa forma. La prueba de la app usa un cuerpo con
  `"code"` arriba.
- **Consecuencia probable:** una condonación rechazada cae en el RELEASE genérico y
  queda como captura suelta. El arreglo de E-APP-048 la resuelve después (404 →
  −1), pero el camino directo no funciona.
- **Lo volvería MEDIDO:** un POST de condonación mayor al saldo contra dev.

### E-APP-054 · "Las 37 capturas sin gemelo de Juan pueden ser abonos perdidos"

- **Nivel:** — · **Estado:** REFUTADA el 2026-09-30
- **Quién lo creyó y por qué:** el autor del diagnóstico, al ver que 37 de 215
  capturas no tenían gemelo en el snapshot del teléfono; era razonable porque el
  14-ago se perdieron 11 abonos reales.
- **Qué lo refutó (MEDIDO):** las 215, incluidas las 37, están aplicadas una vez en
  producción con su documento.
- **Lo volvería cierto:** una captura suelta sin documento en `MSP_PAGOS_RECIBIDOS`
  ni abono equivalente en `IMPORTES_DOCTOS_CC`.

### E-APP-055 · "El depurador remoto sólo se activa al abrir la app desde cero"

- **Nivel:** — · **Estado:** REFUTADA el 2026-10-01
- **Quién lo creyó y por qué:** el autor, al esperar respuesta del teléfono de un
  cobrador; se apoyaba en la nota de memoria de que la lista blanca se revisa al
  arrancar.
- **Qué lo refutó (LEÍDO):** `RemoteDbDebugger.kt:72-170` escucha `config/db_debug`
  con `addSnapshotListener`; al agregar el correo, el listener de comandos se
  enciende en vivo, sin reiniciar. Basta el proceso vivo y conexión.

### E-APP-056 · Con 2.19.3 el saldo del teléfono ya no queda abajo del servidor por capturas sueltas; ningún teléfono queda arriba

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** depurador remoto del Room (consultas M1 resumen / M2 capturas
  sueltas / M3 ventas descuadradas, sólo `SELECT`), comparando `SALDO_REST`
  contra `PRECIO_TOTAL − TOTAL_IMPORTE − IMPTE_REST` que manda el servidor;
  línea base = medición del 30-sep/1-oct (E-APP-048). `allowedDevices` se
  respaldó y se restauró idéntico en ambas pasadas. Producción, teléfonos de
  la flota.
- **Pasada 1 (2026-10-02, 16:19–19:20, 33/54 teléfonos):** 7 teléfonos en
  2.19.3: ventas abajo 97 ($24,600) → 0; en $0 con deuda 3 → 0; arriba 0 → 0.
  **Control positivo:** 26 teléfonos aún en 2.19.2 conservaban el defecto (979
  abajo $228,780 → 861 $185,130).
- **Pasada 2 (2026-10-05, ~17:50–20:54, 46/54 teléfonos, 44 en 2.19.3):**
  ventas abajo 1,813 ($402,710) → 106 ($24,750); abajo por captura suelta
  1,722 → 55; en $0 con deuda 36 → 1; arriba 0 → 0. Caso de campo Juan
  Martínez: 174 ventas abajo ($36,550) → 0.
- **Telemetría 2026-10-02 (primeros 5 teléfonos con resolución):** 234
  revisadas, 202 reconocidas, 32 sin evidencia ($13,850), 0 no aplicadas. En
  Miguel Suárez las 5 restantes sin evidencia no restan en ninguna venta
  visible (M3 vacío): **INFERIDO** que pertenecen a ventas que ya no están en
  su teléfono; lo volvería MEDIDO consultar `sales` por esos
  `DOCTO_CC_ACR_ID`.
- **Residuo (abierto):** Pablo Vargas (2.19.3) 52 ventas abajo ($17,350), 70
  capturas sueltas; su telemetría `RESOLUCION_CAPTURAS_SUELTAS` da
  `pendientes: 70` en las 4 corridas del 2026-10-05 (13:07, 13:11, 13:30,
  19:13) — cada `GET /v2/cobranza/pagos/{id}` cae en un error transitorio
  (red/5xx/401/408/409/425/429/404 no del API); causa NO medida, la app no
  registra el código; lo volvería MEDIDO leer los logs del API de producción
  para sus GET. Otros 3 teléfonos con 1 venta cada uno (Rigoberto Santiago,
  Israel Soto, Alejandro Chavarría). Jesús Guillermo sigue en 2.18.1 (3
  ventas abajo, $550), versión anterior a la actualización sugerida.
- **Sin verificar:** en Joaquín Rivera desaparecieron 25 ventas abajo "sin
  explicar" (no por captura suelta) entre la base y la pasada 1; no se sabe
  si fue el arreglo o su sync. Las 106 − 55 = 51 ventas abajo restantes no se
  deben a capturas sueltas (la mayoría explicadas por abonos pendientes de
  subir, p. ej. Eliseo Ramírez); no se revisaron una por una.


### E-APP-057 · El deriver de Kotlin excluye el pago rechazado del abono, la cobertura lo cuenta, y el juego compartido `VERSION c37e982d…` pasa completo en `:core:common`

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Afirmación:** `PagoEnVentana` gana `rechazado: Boolean = false`
  (`DOCTO_CC_ID = -1`); `EstadoCuentaDeriver.abonosPorVenta` lo descarta
  (`.filterNot { it.rechazado }`) y `CoberturaDelPeriodo.ventasConAlgo` sí lo
  cuenta como "algo", con el mismo `IndiceVisitas` del deriver (extraído a
  archivo propio, mismo cuerpo). Los 40 casos de `testdata/estado-cuenta/`
  (51 estados por venta: `sin_tocar` 16, `pago` 8, `no_estaba` 8,
  `visite_vuelvo` 6, `se_nego` 5, `abono_parcial` 3, `cita_a_una_hora` 3,
  `prometio_proxima` 2; `con_algo` true 38 / false 13) dan 51/51 iguales a
  `esperado` contra el deriver y la cobertura de Kotlin, con el filtro de
  rechazados ya dentro del dominio.
- **Medido:** 2026-10-14, dev local (Mac), msp-app-kt rama
  `feat/estado-cuenta-casos-compartidos` (commits `6f40f69f`, `3896c76b`,
  `58add446`, `083c0d61`).
  - Juego copiado con `MSP_API_DIR=/Volumes/M2-1TB/Developer/msp-api-desempeno
    ./scripts/casos-estado-cuenta.sh copiar` desde msp-api `feat/desempeno`
    (`5b0dcba`): `ok: juego idéntico, VERSION
    c37e982d1f95dd8cca800dff3d9caaa7b81563429564fced37161f2c885b4c22`. El hash
    recalculado en la fuente (`ls *.json | LC_ALL=C sort | xargs cat | shasum -a
    256`) da el mismo valor; `verificar` también al final (exit 0).
  - `:core:common:testDebugUnitTest --tests '…domain.casos.*'`:
    `EstadoCuentaCasosCompartidosTest` 40/40, `JuegoDeCasosCoberturaTest` 3/3,
    `JuegoDeCasosVersionTest` 5/5, `CasoDeEstadoCuentaParseoTest` 7/7 (conteo de
    los XML de `build/test-results`). `:core:common:test` completo: 26 clases,
    360 pruebas, 0 fallas (20:41 UTC). `prePushCheck`: verde en la segunda
    corrida (ver "Sin verificar"), 615 clases / 6,001 pruebas / 0 fallas en los
    XML, incluida `:feature:pagos` (128 clases, 1,134 pruebas).
  - Lado Go, mismos bytes: en `msp-api-desempeno` (`feat/desempeno`),
    `go test -count=1 -v ./internal/desempeno/domain/ -run 'Caso|Version|Juego'`
    → `ok`, 46 `--- PASS` (incluye `TestCasosEstadoCuenta_VersionCorrespondeAlHash`).
- **Controles positivos** (dev local, 2026-10-14; cada mutación revertida y la
  suite vuelta a verde):
  1. Comentar `.filterNot { it.rechazado }` (20:24 UTC): fallan las 3 pruebas
     `E-APP-057 pago rechazado …` de `EstadoCuentaDeriverTest` (el plan
     esperaba 2; también falla "no tapa la visita", porque el dinero manda y da
     `PAGO` sobre `SE_NEGO`).
  2. En `CoberturaDelPeriodo`, excluir rechazados de `conPago`: falla
     `E-APP-057 pago rechazado cuenta como algo`.
  3. Un espacio al final de `001-*.json` de la copia: falla
     `VERSION coincide con el SHA-256 de los casos`; un espacio en `VERSION`:
     `scripts/casos-estado-cuenta.sh verificar` → `DIVERGENCIA…`, exit 1.
  4. `abonoVentana >= parcialidad` → `>` (20:38:02 UTC): fallan 8 casos
     (001, 003 borde exacto con escala distinta, 005, 006, 015, 016, 019, 039).
  5. Comentar `.filterNot { it.rechazado }` contra el juego (20:38:18 UTC):
     fallan 009 y 010 (los dos casos con `rechazado: true`).
- **Consumidores enumerados** (`grep` en `core`, `feature`, `app`, sólo
  `src/main`): `PagoEnVentana(` se construye sólo en
  `feature/pagos/…/application/DerivarEstadoDelPeriodo.kt:105` (no pasa
  `rechazado`, queda `false`); `EstadoCuentaDeriver.derivar` se llama sólo en
  `DerivarEstadoDelPeriodo.kt:71`; `IndiceVisitas` (antes `private`, ahora
  `internal` en `:core:common`) sólo lo usan el deriver y la cobertura;
  `CoberturaDelPeriodo` no tiene llamador de producción todavía.
- **Sin verificar:**
  - Que el teléfono en producción no cambie de comportamiento: **INFERIDO**.
    `RoomPagosAdapter.aHistorial`
    (`feature/pagos/…/data/adapter/RoomPagosAdapter.kt:101-113`, LEÍDO
    2026-10-14) ya filtra `DOCTO_CC_ID != DOCTO_CC_ID_RECHAZADO_POR_EL_SERVIDOR`
    y las formas fuera de {157, 158, 52569} antes del deriver, y el único
    constructor deja `rechazado = false`. Lo respaldan las 1,134 pruebas de
    `:feature:pagos` en verde; lo volvería MEDIDO un aparato con 2.20.x+ este
    cambio leído por el depurador remoto.
  - La primera corrida de `prePushCheck` (tras `rm -rf app/build`) falló en 4
    pruebas de `:app` (`CadaDestinoDeCobranzaSeMontaTest` 1,
    `CadaPantallaDeCobranzaRespetaLaBarraDeEstadoTest` 3) con
    `GooglePlayServicesMissingManifestValueException`, el síntoma ya conocido
    de residuo de `assembleProdRelease`. Solas pasaron y la segunda corrida
    completa (también tras `rm -rf app/build`) dio verde. Causa no aislada;
    esta vez no había salidas de release en `app/build` antes de la primera.
  - El arnés convierte los casos en entradas del dominio con un parseo
    estricto propio; no se comparó contra el arnés Go campo por campo, sólo
    el resultado (los dos verdes sobre el mismo `VERSION`).

<!-- E-APP-058 … E-APP-069 viven en ramas sin fusionar aquí (visitas, precios,
diagnóstico); van en su lugar al integrar. -->

### E-APP-070 · Tres columnas en el teléfono, la misma regla que el escritorio

- **Nivel:** LEÍDO (código y pruebas de msp-app-kt) · MEDIDO sólo la identidad
  del juego de casos compartidos (abajo) · **Estado:** VIGENTE
- **Decisión del dueño (D18, 2026-10-15):** la lista del cobrador deja las
  cuatro pastillas de 2.20.0 y pinta las tres columnas del escritorio: "Por
  visitar", "No paga", "Pagados". Contraparte del servidor: **E-INF-018**
  (`ColumnaDe`, contrato v2.2). Con esto se cumple el "Caduca si" de
  **E-INF-016**, que queda VIGENTE SÓLO EN v2.1.
- **Dónde está (LEÍDO 2026-10-18, msp-app-kt rama
  `feat/lista-tres-columnas-t16` en `9df7b0f4`, que contiene a
  `feat/lista-tres-columnas` `b694840f`; commits `e1b1987e`, `89ec5551`,
  `e77c12ab`, `b694840f`, `8c234611`, `23c27731`, `9df7b0f4`):**
  - La regla vive en `:core:common`:
    `core/common/src/main/kotlin/com/example/msp_app/core/common/cobranza/domain/ColumnaDeCobranza.kt:13-33`
    — `TratoDelEstado.PAGADO`/`PARCIAL` → `PAGADOS`; `DIFERIDO` con
    `fechaPromesa` posterior a hoy → `NO_PAGA`, si no `POR_VISITAR`; todo lo
    demás (incluida toda cita, con o sin día) → `POR_VISITAR`. El trato salió
    de la pantalla a `TratoDelEstado.kt:10-14` del mismo paquete;
    `feature/pagos/…/ui/EstadoCuentaUi.kt:22` lo deja como `typealias` para no
    mover imports.
  - La pantalla sólo pinta:
    `feature/pagos/src/main/kotlin/com/example/msp_app/feature/pagos/ui/SegmentoDeCobranza.kt:24-38`
    — tres valores; `contiene` delega en `columnaDe`, sin copia de la regla.
  - La pastilla guardada pasa de ordinal a nombre:
    `ListaDeClientesViewModel.kt:40` (default `POR_VISITAR`), `:186-193`
    (lee por nombre, un nombre desconocido cae en `POR_VISITAR`), `:400`
    (`CLAVE_SEGMENTO = "pagos_lista_columna"`; la clave de 2.20.0
    `pagos_lista_segmento` guardaba el ordinal y ya no se lee).
  - Contador del menú lateral: `CarteraEnPantalla.kt:92-94`
    (`clientesPorVisitar` cuenta `POR_VISITAR`),
    `app/src/main/java/com/example/msp_app/data/menu/ContadoresDelMenuAdapter.kt:25`
    (`"$it por visitar"`), `app/src/main/java/com/example/msp_app/di/MenuLateralModule.kt:99-102`.
  - Letra grande: `feature/pagos/…/ui/components/PiezasDeLaLista.kt:121,137`
    topa la escala de letra **sólo del control segmentado** a 1.3× para que
    las tres pastillas se vean a 1.5× y 2.0× (commit `9df7b0f4`).
- **Pruebas que la guardan (LEÍDO; nombres con `E-APP-070`):**
  `ColumnaDeCobranzaTest` (`:19` tabla del spec, `:35` lo que cambia contra
  los cuatro segmentos, `:63` total y disjunta con entradas al azar) y
  `TratoDeEstadoTest:16` en `:core:common`; `SegmentoDeCobranzaTest`
  (`:135` parcial es Pagados, `:140` se negó es Por visitar, `:145` cita sin
  día cae en Por visitar, `:150`, `:197` etiquetas),
  `ListaDeClientesViewModelTest` (`:241` ordinal viejo no restaura otra
  columna, `:252` nombre desconocido, `:260` se guarda por nombre),
  `ListaSeVeYSeTocaTest:124,151,166`, `SegmentosVsPestanasLegadasTest:100`,
  `ScrollPorSegmentoEstadoViejoTest` y, en `:app`,
  `LaPromesaLlegaAlSemaforoTest:189` (la promesa a futuro va a `NO_PAGA`).
- **Casos compartidos con msp-api (MEDIDO 2026-10-18, Mac local, sólo
  archivos):** `git archive 9df7b0f4 core/common/src/test/resources/estado-cuenta`
  comparado con `diff -r` contra `testdata/estado-cuenta/` de msp-api
  `feat/desempeno-pulido-2` (`2eea72a`): idénticos, 50 casos + `VERSION`
  `40c976bcbd41ce40f7f3228b27caf24e1469ee271064614a39c4a2ac708760da`, y el
  hash recalculado (`ls *.json | LC_ALL=C sort | xargs cat | shasum -a 256`)
  da el mismo valor. Control positivo: un byte agregado a `001-*.json` de la
  copia hace que `diff -rq` lo reporte. Esto prueba que los dos lados leen
  los mismos casos, **no** que los dos pasen.
- **Sin verificar:**
  - Que las pruebas de Kotlin pasen y que se pongan rojas al revertir: no se
    corrió Gradle para esta entrada. Lo vuelve MEDIDO
    `./gradlew --no-parallel :core:common:testDebugUnitTest :feature:pagos:testDebugUnitTest --rerun-tasks`
    (un módulo a la vez) contando `testcase` en los XML, más la reversión de
    `columnaDe`.
  - Los goldens de Roborazzi de la lista (`pagos_lista_*`,
    `pagos_barra_compacta_*`, `pagos_busqueda_compacta_*`) cambiaron en la
    rama; no se miraron para esta entrada (E-INF-002: `testDebugUnitTest` no
    los compara).
  - Lado Go, sólo verde (MEDIDO 2026-10-18, Mac local, tras
    `go clean -testcache`): `go test -short -v ./internal/desempeno/...` sobre
    `2eea72a` + esta entrada da `TestCasosEstadoCuenta_VersionCorrespondeAlHash`,
    `TestCasosEstadoCuenta_CadaCasoContraElDeriver` y
    `TestColumnaDe_E_INF_018_*` en PASS. No se revirtió nada para verlos en
    rojo aquí.
  - Consumidores enumerados por quien hizo el cambio, no re-enumerados aquí
    (`grep -rn "SegmentoDeCobranza\|TratoDelEstado\|clientesPorVolver"`).
  - Comportamiento en un aparato y en la flota: nada medido; la app con tres
    columnas no está publicada (2.21.0 pendiente).
- **Caduca si:** el dueño cambia D18, o `ColumnaDe` de msp-api y `columnaDe`
  del teléfono dejan de leer el mismo juego de casos.

---

### E-APP-059 · La app pintaba los tres precios en orden de llegada; ahora el orden lo da el tipo

- **Nivel:** MEDIDO (prueba unitaria) · **Estado:** VIGENTE
- **Afirmación:** `ProductsCatalogScreen.kt:377,383`, `ProductDetailsScreen.kt:471,501`
  y `CartItemCard.kt:309,337` (`asReversed()`) pintaban el mapa de precios en el
  orden de llegada (o invertido). Ahora los tres pasan por
  `preciosParaMostrar(product)` (`app/…/core/utils/ParsePrice.kt`): prefiere
  `precios_ordenados` del servidor (orden por `tipo`) y, si no viene (API vieja, o
  producto leído de Room, que sólo guarda la cadena), clasifica la cadena por nombre
  con `ClasificadorDePrecios` (`core/common/…/ventas/precios/TipoDePrecio.kt`):
  "Precio 1 Meses"/"Precio de Contado" → contado, "Precio 4 Meses" → corto,
  "Precio de lista" → largo, desconocidos al final, empates por nombre.
- **Medido:** 2026-10-16, dev local (Mac), msp-app-kt rama
  `fix/precios-orden-y-contado` (`291354f3`, `ad0bc196`, `540b7155`).
  `ClasificadorDePreciosTest` 6/6 (propiedad: 500 semillas × 6 permutaciones dan el
  mismo orden y el mismo contado), `PreciosParaMostrarTest` 8/8 (cadena y JSON de
  Room; `precios_ordenados` ausente → Gson deja `null` y se usa la cadena;
  `precios_ordenados` barajado 20 veces → mismo orden).
- **Controles positivos** (cada mutación revertida, suite de vuelta en verde):
  `preciosParaMostrar` → `parsePriceJsonToMap(..).toList()`: 2 rojas (orden medido
  en dev y propiedad); → `.toList().asReversed()` (el carrito de antes): 2 rojas
  (orden canónico y propiedad); ignorar `precios_ordenados` o quitar su
  `sortedWith`: 1 roja cada una.
- **Sin verificar:** las pantallas no tienen prueba de UI (no hay Roborazzi para
  ellas); que llamen a la función es LEÍDO. Nadie lo vio en un aparato.

### E-APP-060 · `values.lastOrNull()` del selector no llegaba al monto de la venta

- **Nivel:** LEÍDO (alcance) + MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** el `price` de `ModernProductSelector.kt:282` y
  `SimpleProductSelector.kt:223` se usaba sólo en `Text("$$price")` (`:311`, `:234`);
  `onAddProduct` pasa `(ARTICULO_ID, cantidad)` (`:391`, `:407`). Además **ninguno
  de los dos composables tiene llamador**: `grep -rn "ProductSelector" --include=*.kt`
  fuera de su paquete da 0 (control positivo: la misma búsqueda de `CartItemCard`
  encuentra `CartScreen.kt:393`). Los montos que se envían salen de
  `PriceParser.parsePricesFromString`, que busca por nombre. **El defecto no afectó
  montos de venta.** Igual se arregló: `precioDeContadoDeTarjeta(product)` busca el
  contado por tipo. El carrito (`CartItemCard`) tampoco calcula montos
  (`CartViewModel.kt` sin precios, LEÍDO).
- **Medido:** 2026-10-16, mismo commit. `PreciosParaMostrarTest`: con el orden
  canónico, `values.lastOrNull()` da 1600 (lista) en vez de 1000; la función nueva da
  1000 en cadena, JSON y `precios_ordenados`. Propiedad: `PriceParser` da el mismo
  `ParsedPrices` para 300 × 5 permutaciones de la cadena (el camino de dinero no
  depende del orden).
- **Control positivo:** volver a `values.lastOrNull()`: 2 rojas.

### E-APP-061 · En CONTADO las líneas de producto salían con los tres precios del catálogo

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** `NewLocalSaleViewModel.kt:328-340` y `EditSaleScreen.kt:441-454`
  armaban `LocalSaleProductEntity` con lista/corto/contado del catálogo aunque la
  venta fuera de contado (los combos ya iban 0/0/C). Con un combo 0/0/C eso armaba
  los totales del caso 016 del juego compartido (`monto_tier_order_invalid`). Ahora
  alta y corrección pasan por `LineasDeVenta.productos/combos`
  (`app/…/features/sales/precios/LineasDeVenta.kt`): en CONTADO producto y combo
  salen 0/0/contado y el encabezado con `PRECIO_TOTAL`/`MONTO_A_CORTO_PLAZO` en 0;
  el catálogo (`SaleItem.product.PRECIOS`) no se toca, así que al volver a crédito
  se envían otra vez sus tres precios. Además, el borrador restaurado no pasaba el
  tipo de venta al `SaleProductsViewModel` (quedaba en CREDITO): ahora
  `NewSaleScreen` llama `setTipoVenta(d.tipoVenta)`. En pantalla (fila del
  catálogo de venta, fila seleccionable, combo en la confirmación) en contado se
  muestra el contado.
- **Medido:** 2026-10-16. `LineasDeVentaTest` 9/9 (crédito→contado→crédito
  restaura; propiedad 300 semillas: en contado nunca sale corto/anual y la regla
  de hoy nunca bloquea), `ContadoSaleE2ETest` 9/9 (ahora usa la función de
  producción, no una copia; nueva prueba sin editar precios → 0/0/C en Room).
- **Controles positivos:** quitar la proyección de productos: 5 rojas (4
  `LineasDeVentaTest` + la E2E nueva); quitar la de combos: 2 rojas.
- **Sin verificar:** el cableado dentro de `NewLocalSaleViewModel` y
  `EditSaleScreen` es LEÍDO (AndroidViewModel con fuentes concretas, sin prueba);
  el `setTipoVenta` del borrador no tiene prueba. Un producto cuyos precios se
  editaron estando en contado conserva lista/corto en 0 al volver a crédito
  (comportamiento previo, guardado por `SaleProductsViewModelTest:640`; no se
  cambió). La corrección (`EditSaleScreen`) reconstruye los productos desde el
  catálogo de la camioneta, no desde los precios guardados de la venta: existía
  antes, no se tocó.

### E-APP-062 · Validación previa del orden de escalones, igual a la del servidor de hoy

- **Nivel:** MEDIDO (prueba, juego compartido) · **Estado:** VIGENTE
- **Afirmación:** `ReglaOrdenDePrecios` (`core/common/…/ventas/precios/
  ReglaOrdenDePrecios.kt`) replica `montoTierOrderOK` (`monto_snapshot.go:89-104`):
  contado ≤ corto ≤ anual, no estricta, ceros saltados, por línea (productos,
  incluidos hijos de combo) y sobre los totales Σ precio × cantidad sin hijos de
  combo, redondeados a 2 (`venta.go:1080-1119`). **No distingue contado** (la regla
  del servidor de hoy; el cambio de contado está en espera). Códigos y mensajes
  idénticos a `errors.go:613,622`. `LineasDeVenta.validar` la aplica a lo que se
  envía (mismo `toMoneyString`) en alta y corrección antes de guardar; el
  vendedor ve el mensaje con mayúscula inicial y la línea culpable.
- **Medido:** 2026-10-16. Juego `msp-api-precios/internal/ventas/domain/testdata/
  precios-orden/casos.json` (version 1, 30 casos) copiado sin editar a
  `core/common/src/test/resources/precios-orden/`, `VERSION
  1e1f0d08c1653347c949cbbf1ca5d78b2e229409ac68d0b52a942a4d3759349f` = `shasum -a 256`
  de la fuente: `CasosPreciosOrdenTest` 3/3 (30/30 casos). Los casos de contado con
  todas las líneas 0/0/C (002, 013, 018, 029) pasan, igual que lo que la app envía
  ahora. `ReglaOrdenDePreciosTest` 5/5 (propiedades 2,000 iteraciones).
  Compuertas: `:app:testDevlocalDebugUnitTest` 1,899/0 fallas, `:core:common` 305/0,
  `detekt`, `ktlintCheck`, `:app:assembleDevlocalDebug` verdes.
- **Controles positivos:** no saltar ceros, no multiplicar por cantidad, no
  validar totales: el juego compartido se pone rojo en cada una; sumar hijos de
  combo: rojas en `ReglaOrdenDePreciosTest` y `LineasDeVentaTest`; regla estricta:
  4 rojas.
- **Sin verificar:** el juego no trae hijos de combo (la exclusión sólo la cubren
  pruebas propias). El juego está sin commitear en `msp-api-precios`; si cambia
  hay que volver a copiarlo y recalcular `VERSION` (no hay script de copia). Una
  corrida completa de `test` tuvo 5 rojas ajenas (`CitiesViewModelTest`,
  `CadaDestinoDeCobranzaSeMontaTest`, `CadaPantallaDeCobranza…`
  `GooglePlayServicesMissingManifestValueException`) que pasan solas y en la
  corrida siguiente con `--rerun-tasks`: causa no aislada.

---

### E-APP-067 · De CONTADO a CRÉDITO las líneas editadas y los combos quedaban sin anual

- **Nivel:** MEDIDO (prueba; el hueco lo midió en dev el revisor independiente) · **Estado:** VIGENTE
- **Afirmación:** al cambiar una venta de CONTADO a CRÉDITO, los productos cuyo
  precio se editó en contado conservaban 0/0/contado en `PRECIOS`, y los combos
  creados en contado 0/0/C; el servidor aplicaba esas líneas a $0. Ahora
  `SaleProductsViewModel.setTipoVenta` (`ProductSaleViewModel.kt`) guarda los
  `PRECIOS` del catálogo al agregar cada artículo y, al pasar de contado a crédito,
  restaura los tres precios de los editados en contado (no toca los editados en
  crédito) y devuelve sus nombres; `NewSaleScreen`/`EditSaleScreen` avisan
  ("Precios del catálogo restaurados: …" / "Captura el precio anual de: …").
  Antes de guardar, en CRÉDITO cada producto suelto y cada combo necesita anual
  > 0 (`ReglaAnualEnCredito`, código `precio_anual_credito_requerido` y mensaje
  literal de `msp-api-precios/internal/ventas/domain/errors.go:637-638`), en el
  orden del servidor: orden por línea → anual → totales. La prueba
  `SaleProductsViewModelTest:640`, que exigía que lista/corto se quedaran en 0 al
  volver a crédito, se reescribió: codificaba justo el hueco.
- **Medido:** 2026-10-16, dev local (Mac), msp-app-kt `fix/precios-orden-y-contado`
  (`fe5709c0`, `eef0699c`). Juego compartido v2 (39 casos) copiado sin
  editar, `VERSION 25e8589b0d4d06086f0a82e5df85da9900d22a84083599a8d19828f4e5fa1885`
  = `shasum -a 256` de la fuente: 39/39. `:app:testDevlocalDebugUnitTest` 1,904/0
  y `:core:common` 306/0 con `--no-parallel`; `detekt`, `ktlintCheck`,
  `:app:assembleDevlocalDebug` verdes.
- **Controles positivos:** no restaurar al cambiar → 1 roja; marcar también los
  editados en crédito → 1 roja; quitar la regla de anual → 2 rojas en
  `LineasDeVentaTest` y el juego compartido rojo; contar a los hijos de combo para
  el anual → 1 roja; aplicar anual antes del orden por línea → juego rojo (caso 010).
- **Sin verificar:** el aviso en pantalla y el bloqueo dentro de
  `NewLocalSaleViewModel`/`EditSaleScreen` son LEÍDO. El borrador no guarda precios
  editados (se reconstruye del catálogo), así que no tiene este hueco (LEÍDO). Un
  artículo de catálogo sin "Precio de lista" ya no se puede vender a crédito sin
  capturar el anual: cambia lo que ve el vendedor, no medido en un aparato. El
  juego compartido no tiene forma de marcar hijos de combo (sin campo en el
  esquema); la exclusión sólo la cubren pruebas propias. La corrida paralela del
  pre-commit dio rojas ajenas por carga (`AppNotIdleException`,
  `AdjustedPaymentPercentageReactiveTest`); en serie pasan.

### E-APP-068 · En CONTADO cada línea suelta necesita contado > 0; la app valida en el orden del servidor y muestra la línea que el 422 nombra

- **Nivel:** MEDIDO (prueba, juego compartido v3) · **Estado:** VIGENTE
- **Afirmación:** `ReglaContadoEnContado` (`core/common/…/ventas/precios/
  ReglaOrdenDePrecios.kt`) replica la regla nueva del servidor (código
  `precio_contado_requerido`, mensaje literal de `msp-api-precios/internal/ventas/
  domain/errors.go:643-646`, E-VEN-008): en CONTADO cada producto fuera de combo y
  cada combo necesita contado > 0; los hijos de combo no se revisan. Va en el mismo
  lugar que la de anual en crédito: orden por línea → (anual | contado) →
  totales. `LineasDeVenta.lineas` arma productos primero y combos después, como el
  servidor, para que los dos nombren la misma línea (caso 047; el cambio sólo
  afecta qué línea se nombra, no el veredicto). `ProblemaDelServidor.leer`
  (`app/…/features/sales/upload/data/`) agrega al mensaje guardado en
  `LAST_UPLOAD_ERROR_MESSAGE` (lo pinta `UnifiedSalesScreen.kt:809`) la línea que
  el 422 manda en `errors[{location:"linea.articulo"|"linea.combo", value}]`
  (`venthttp/auth.go:mapAppError`, LEÍDO).
- **Medido:** 2026-10-16, dev local, msp-app-kt `fix/precios-orden-y-contado`
  (`1e78ffee`, `f111f132`). Juego v3 (49 casos, `dentro_de_combo` leído; el arnés
  exige que cada hijo cuelgue de un combo anterior), `VERSION
  c5b3d9bec30dbbb9985450a5acbd3315e89c1f2a57feea8a64b1b9ca70c27cbe` = `shasum -a 256`
  de la fuente: 49/49. `:app` 1,909/0, `:core:common` 307/0 en serie; `detekt`,
  `ktlintCheck`, `:app:assembleDevlocalDebug` verdes.
- **Controles positivos:** quitar la regla de contado → juego rojo + 1 roja;
  contar hijos de combo → juego rojo; combos antes que productos → 1 roja (caso
  047 nombra el combo); no agregar la línea al mensaje del servidor → 2 rojas.
- **Sin verificar:** el cuerpo de error real de Huma no se capturó contra el
  servidor; la prueba usa la forma leída en `auth.go`. `code` sigue leyéndose de
  `obj.code` (el servidor lo manda en `errors[0].message` como `code=…`):
  existía antes, no se cambió. El juego no compara qué línea se nombra, sólo el
  código. Según E-INF-017 los teléfonos leen el catálogo del API Node, así que
  `precios_ordenados` (E-APP-059) hoy no les llega y pintan por nombre.

### E-APP-069 · `LAST_UPLOAD_ERROR_CODE` quedaba vacío: el código viene en `errors[].message` como `code=…`

- **Nivel:** LEÍDO (consumidores) + MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** `mapAppError` (`msp-api-precios/internal/ventas/infra/venthttp/
  auth.go`) manda el código como `errors[0].message = "code=<código>"`, no como
  `code`; la app leía `obj.code` y guardaba `null`. `ProblemaDelServidor.leer` ahora
  lo toma de `errors[]` y cae a `obj.code` para formas viejas.
- **Consumidores enumerados** (2026-10-16, `grep LAST_UPLOAD_ERROR_CODE|errorCode|
  parsed.code` en `app/src/main`, `core`, `feature`): se escribe en
  `PendingLocalSalesWorker.kt:551` → `RoomUploadFailureRepository.kt:28` →
  `LocalSaleDao.kt:86` (y se borra en `:111`); se lee sólo en
  `UnifiedSalesScreen.kt:812,953` (pista técnica "HTTP 422 · código") y en el log
  `:566`. La decisión reintentar/permanente sale de `classifyUpload(httpCode,
  captureConfirmed)` (`core/upload/…/UploadDecision.kt:66-78`) y la cola de
  pendientes filtra por `LAST_UPLOAD_PERMANENT` (`LocalSaleDao.kt:30`): **ninguna
  decisión de envío lee el código.** Control positivo: la misma búsqueda encuentra
  `errorCode = parsed.code` en el worker.
- **Medido:** commit `66f5f86f`. `ProblemaDelServidorTest` 5/5 con el cuerpo armado
  según `mapAppError` (title, status, detail, `errors[code=…, articulo=…]`);
  `PendingLocalSalesWorkerV2Test` 22/22; `:app` 1,911/0, `detekt`, `ktlintCheck`,
  `:app:assembleDevlocalDebug` verdes. Revertir a `obj.code` → 2 rojas.
- **Sin verificar:** el cuerpo no se capturó de un servidor real (la forma es
  LEÍDA de Huma `ErrorModel`). El vendedor verá ahora el código en la pista técnica
  del aviso.

---

## Compuerta previa del 2026-09-23

Primera corrida de la compuerta previa de `CLAUDE.md` §8, sobre un cambio
propuesto en la **reconciliación de cobranza del cliente Android** (la familia de
E-APP-001: acotar la enumeración local a la ventana del cobrador).

**Veredicto: cambio DETENIDO.** Siete de las ocho preguntas salieron distintas de
SOSTIENE, y la regla es que cualquier cosa que no sea SOSTIENE detiene el cambio.

| # | Relación | ¿Bloquea? |
|---|---|---|
| 1 | SOSTIENE | no |
| 2 | CONTRADICE | **sí** |
| 3 | PARCIAL | **sí** |
| 4 | CONTRADICE | **sí** |
| 5 | PARCIAL | **sí** |
| 6 | SOSTIENE | no |
| 7 | SOSTIENE | no |
| 8 | CONTRADICE | **sí** |

> **Hueco honesto.** El **enunciado** de cada una de las ocho preguntas no se
> transcribió: vive sólo en la conversación del 2026-09-23 y no se puede
> reconstruir sin inventarlo, así que aquí queda el número, la relación y el
> veredicto. Lo que la corrida **sí** dejó por escrito son las afirmaciones
> **E-APP-010 … E-APP-019** de arriba y la corrección **E-COB-013** en
> `cobranza.md`; ésas son el producto de la compuerta y están verificadas cita
> por cita. Para la próxima corrida: **copiar la pregunta literal en la tabla**,
> junto a su relación.

**Nada de esto se midió en un aparato.** Todas las afirmaciones nuevas son LEÍDO
(código abierto línea por línea el 2026-09-23) salvo E-APP-014, E-APP-016 y
E-APP-018, que son MEDIDO **por salida de `grep` con control positivo** — no por
observación de campo. Los efectos (el desbordamiento del `IN (...)`, el canal
muerto, el bucle pagos→ventas) están marcados INFERIDO dentro de cada
afirmación.

### Qué hay que medir en un aparato para poder reintentar

> **Contestado el 2026-09-24, en un aparato.** Los tres puntos de abajo se
> midieron; se conservan tal cual se escribieron y aquí queda el resultado:
>
> 1. **Volumen de fantasmas por corrida** — **contestado a medias.** Se midió la
>    **cota superior del conjunto**: 5,522 pagos en la zona, seis veces el tope
>    (**E-APP-034**). Cuántos clasifica como fantasma *una corrida real* sigue
>    **sin medir**.
> 2. **Censo de versión de Android de la flota** — **contestado.** Cero
>    aparatos por debajo de API 31 en servicio (**E-APP-036**). E-APP-010 pasa
>    de urgente a **latente**, con `minSdk = 24` dejando la puerta abierta.
> 3. **Si existe telemetría que registre cuántas filas se borraron** —
>    **contestado: no existe**, y el canal que sí funciona está en el mismo
>    archivo, sin usarse (**E-APP-037**).

1. **Volumen de fantasmas por corrida.** Cuántos ids clasifica como fantasma
   `reconcilePagosViaIds` / `reconcileSaldosViaIds` en un teléfono real, por
   corrida y por zona. Es el número que decide si E-APP-010 es teórico o si ya
   está pasando: por debajo de ~900 el `IN (...)` no revienta; por encima, sí, y
   en silencio.
2. **Censo de versión de Android de la flota.** Cuántos teléfonos están por
   debajo de **API 31**, que es donde vive el tope de 999
   (`SqliteInParams.kt:3-20`). Si la flota entera está en 31 o más, E-APP-010
   cambia de urgente a deuda; si no, es un defecto activo y no medido.
3. **Si existe telemetría que registre cuántas filas se borraron.** Hoy el
   borrado se anuncia con un `Log.i` (`CobranzaReconciler.kt:309` y `:373`), que
   no sale del teléfono. Sin una cuenta que llegue al servidor no hay forma de
   saber, después del hecho, si una corrida borró tres filas o tres mil — y ése
   es exactamente el dato que hace falta para poner la cota de E-APP-014.

---

## Diagnóstico de envío por pago y por visita (2026-10-16)

Spec `docs/superpowers/specs/2026-10-15-visitas-compromisos-avisos-design.md`
§4.7. Rama de msp-app-kt `feat/diagnostico-envio` (worktree
`msp-app-kt-diagnostico`), commits `125dd30c`, `aeaac94b`, `e96d1902` sobre
`44fe4593` (2.20.0). Todo lo de abajo se midió en **dev local (Mac)**, sin
teléfono.

### E-APP-063 · `envio_diagnostico` (Room v34) es tabla nueva, la 33→34 no toca ninguna fila existente, y nada que decida envío o pendientes la lee

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Afirmación:** `MIGRATION_33_34` solo ejecuta un `CREATE TABLE`
  (`envio_diagnostico`, PK `(TIPO, FILA_ID)`); todas las tablas preexistentes
  —`Payment` y `Visit` incluidas— quedan byte-idénticas (`rowid`, `typeof`,
  `quote` por columna) y con el mismo SQL en `sqlite_master`. Ningún archivo de
  producción fuera de `core/diagnosticoenvio/` (registrador, lector,
  telemetría), `features/home/screens/Home.kt` (pantalla de pendientes),
  `core/debug/` y la definición de la tabla nombra un símbolo que la lea.
- **Medido:** 2026-10-16. `Migration33to34Test` (4/4), `EnvioDiagnosticoDaoTest`
  (6/6), `EnvioDiagnosticoAislamientoTest` (2/2), `LectorDeEnvioDiagnosticoTest`,
  `RegistradorDeEnvioDiagnosticoTest` (6/6). Siembra con forma real: captura
  UUID pendiente, soltada con docto, condonación 137026, fila numérica con
  `PAGO_RECIBIDO_ID` del gemelo, visita con promesa y cita, comprobantes.
- **Controles positivos** (cada mutación revertida; md5 y `git diff --stat`
  iguales a antes):
  1. Agregar a la migración `UPDATE Payment SET GUARDADO_EN_MICROSIP = 1 WHERE
     GUARDADO_EN_MICROSIP = 0` → 3 de 4 pruebas de `Migration33to34Test` rojas.
  2. Agregar `AppDatabase.getInstance(...).envioDiagnosticoDao()` en
     `PendingVisitsWorker.doWork` → `EnvioDiagnosticoAislamientoTest` 2/2 rojas.
  3. El escáner ve los usos permitidos (`AppDatabase.kt`, `Home.kt`, el DAO) y
     caza dos lecturas inyectadas (worker de pagos y `core/upload`).
- **Consumidores enumerados:** `envioDiagnosticoDao()` lo llaman solo
  `EnvioDiagnostico.instalar` y `Home.kt` (grep `src/main` de todos los
  módulos, el mismo escáner de la prueba).
- **Sin verificar:** instalación **encima** de la 2.20.0 en un teléfono real;
  el texto en pantalla (`Último motivo: … (código)`) no tiene golden de
  Roborazzi ni captura.

### E-APP-064 · El interceptor de diagnóstico en el cliente v2 no cambia ninguna decisión del `PendingPaymentsWorker`

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Afirmación:** con `EnvioPagoDiagnosticoInterceptor` (primero en el
  cliente v2, solo observa `POST …/v2/cobranza/pagos` con `Idempotency-Key`),
  el `PendingPaymentsWorker` REAL contra MockWebServer produce el mismo
  `Result`, la misma fila `Payment`, la misma secuencia de peticiones (línea,
  cabeceras sin `host`, cuerpo) y las mismas llamadas a
  `encolarRefrescoDeSaldo` que sin interceptor, en: 2xx, 422 con
  `X-Intent-Captured`, 422 sin ella, 422 de condonación
  `pago_saldo_insuficiente` (el worker **lee** el cuerpo), 500 problem+json,
  502 HTML, error HTTP con existencia 200, desconexión y tiempo agotado; y
  también con el interceptor reventando por dentro y con la escritura en la
  base fallando. El interceptor devuelve el mismo objeto `Response`, re-lanza
  la misma instancia de excepción, hace una sola petición, y el cuerpo de
  error (20 KB) llega completo con `X-Intent-Captured` legible.
- **Medido:** 2026-10-16. `PendingPaymentsWorkerDiagnosticoDecisionTest`
  (2/2, 9 escenarios × 4 modos, con controles de camino: condonación → 1
  refresco), `EnvioPagoDiagnosticoInterceptorTest` (8/8),
  `RetrofitClientFactoryDiagnosticoTest` (3/3: solo `v2()` lo lleva; `legacy`,
  `images`, `create` y el constructor de Hilt no). LEÍDO: Retrofit 2.9.0
  `OkHttpCall.java:226-233` bufferea el cuerpo completo de toda respuesta no
  2xx, así que el `peekBody` de 8 KiB no cambia lo que se lee de la red.
- **Controles positivos:**
  1. Quitar el `try/catch` de `observarRespuesta` → rojo en la prueba de
     decisión (modo SINK_REVIENTA).
  2. `peekBody(...)` → `response.body!!.string()` (consumir) → rojo en la
     prueba de decisión.
  3. `return response` → `return response.newBuilder().build()` → rojo en
     `devuelve el MISMO objeto Response`.
- **Consumidores enumerados:** `RetrofitClientFactory.v2()` lo usa solo
  `V2ApiProvider`, que sirve 15 `create(...)` en `:app`; todos pasan por el
  interceptor, pero solo `PendingPaymentsWorker.kt:154` hace `crearPago`. Para
  cualquier otra ruta el interceptor hace `return chain.proceed(request)`.
- **Sin verificar:** HTTP/2 y TLS reales (MockWebServer es HTTP/1.1 en claro);
  un cuerpo de error que llega lento y vence el `readTimeout` **durante** el
  `peekBody` — INFERIDO que da lo mismo (Retrofit leería el mismo cuerpo y
  vencería igual); lo volvería MEDIDO un MockWebServer con `throttleBody`.
  Falta la compuerta independiente de CLAUDE.md §8 (antes y después).

### E-APP-065 · El worker de visitas anota el motivo en cada salida sin cambiar su decisión

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Afirmación:** `PendingVisitsWorker` anota 2xx (éxito), 409, 422, 403,
  500 (intento 1 y en el tope), 401 en el tope, 429, desconexión
  (`network_error`, http 0), tiempo agotado (`timeout`), excepción inesperada
  (`error_inesperado`) y comprobantes ilegibles (`comprobantes_ilegibles`, sin
  petición); `Result` y fila `Visit` son idénticos con destino mudo, grabando,
  reventando y con la base fallando.
- **Medido:** 2026-10-16, `PendingVisitsWorkerDiagnosticoTest` 3/3 (12
  escenarios × 4 modos, con `V2VisitsApi` real contra MockWebServer);
  `PendingVisitsWorkerV2Test` sigue verde sin cambios.
- **Control positivo:** quitar el `try/catch` de `anotar` → rojo (un destino
  que revienta convierte el 2xx en `retry`).
- **Sin verificar:** el camino legacy (`VISITAS_USE_V2=false`, solo
  `devserver`) anota pero no tiene prueba propia.

### E-APP-066 · `ClasificadorDeFalloDeEnvio` es puro y total

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Afirmación:** `(http, cuerpo, excepción) → (código, mensaje, http)`; 2xx
  sin excepción ⇒ `null`; excepción ⇒ http 0; código `[a-z0-9_]{1,64}`;
  mensaje no vacío, ≤ 160, sin caracteres de control; determinista; toma el
  `code`/`detail` del problem+json (`response.go` `Problem`) y los rescata del
  texto si el vistazo cortó el JSON.
- **Medido:** 2026-10-16, `ClasificadorDeFalloDeEnvioTest` 14/14, con 20,000
  entradas aleatorias (semilla `20261016`).
- **Sin verificar:** los `code` reales que manda producción hoy (no se
  consultó `MSP_FAILED_INTENTS`).

#### Cambios tras la revisión independiente (2026-10-16, commits `09af62ec`, `741f5845`, `eaa87e5c`)

Veredicto de la revisión: APTO CON CAMBIOS. Lo de abajo **corrige o amplía**
E-APP-063..066; lo de arriba se conserva tal cual.

- **Telemetría (corrige E-APP-063):** antes era "una vez por cada cambio de
  código" (`A, B, A, B…` reportaba en cada intento). Ahora es **a lo más una
  vez por (fila, código)**, con tope de 8 códigos por fila, y un éxito no
  reinicia la lista. Prueba: `EnvioDiagnosticoDaoTest` `…reporta a lo mas una
  vez por fila y codigo, aunque alternen` y `el reporte tiene tope…`.
  Control positivo: volver a `reportados.lastOrNull() != codigo` → 2 rojas.
- **Poda (amplía E-APP-063):** el registrador borra, a lo más una vez al día por
  proceso, toda fila con `ULTIMO_INTENTO_AT` de hace más de 30 días, también
  las que se soltaron sin un 2xx. Una fila que sigue fallando no se poda.
  Pruebas: `…la poda borra toda fila sin intentos en 30 dias…` (DAO) y `…poda a
  lo mas una vez al dia…` (registrador). Control positivo: quitar la llamada a
  `podarSiToca` → rojo.
- **Sin bloqueo (amplía E-APP-064):** la base trabada espera 1 s como máximo y
  `registrar` corre en otro hilo con `get(2 s)` (`@Test(timeout = 10_000)`).
  Control positivo: cambiar `registrar` por `runBlocking { escribir(…) }` →
  rojo en 14 s de corrida Gradle completa, sin colgarse.
- **Migración (amplía E-APP-063):** `Migration29a33Test` vuelve a exigir la
  versión exacta (v34). `MigracionDesde27y28HastaV34Test` (4/4) abre por
  `buildDatabase` desde v27, v28, v29 y v33 hasta exactamente v34, con todas las
  columnas de origen de `Payment` y `Visit` iguales en valor y `typeof`.
  `Migration32to33Test` sigue con `>=`, como la precedente `Migration31to32Test`.
- **Visitas (amplía E-APP-065):** las dos salidas `Result.failure()` (sin
  `visit_id` → fila `sin_visit_id`; visita no encontrada →
  `visita_no_encontrada`) anotan y siguen siendo `failure` en los 4 modos. La
  cancelación de corrutina se anota como `cancelado` y el worker sigue en
  `retry`, como antes. Controles positivos: quitar la anotación de "no
  encontrada" → rojo; quitar la regla de `CancellationException` del
  clasificador → rojo.
- **Clasificador (corrige E-APP-066):** `CancellationException` (la de la JVM y
  la de kotlinx, que es el mismo tipo) → `cancelado`, ya no `error_inesperado`.
- **Medido:** `prePushCheck` verde (1,325 tareas; 621 clases, 5,988 pruebas, 0
  fallas en los XML). Hizo falta reintentar 8 veces porque KSP fallaba de forma
  transitoria con `Wrong plugin option format: null`, en un módulo distinto cada
  vez y nunca en uno que este cambio tocara, mientras otro daemon de Gradle
  corría en la máquina. Antes de los reintentos se borraron los XML para que
  ningún verde fuera de caché.

## Visitas, buscador, uso de datos y compartir (2026-11-10)

Cuatro ramas de msp-app-kt, todas medidas en **dev local (Mac), JVM/Robolectric,
sin dispositivo**: `fix/ubicacion-gate-h1-h2` (visitas), `fix/buscador-clientes-2`,
`feat/uso-de-datos` y `feat/compartir-productos`. Se integraron en la rama local
`integra/apk-2210` (merges `1c5325e0`, `98921379`, `24b7f10f`): **2,694/0** en
`devlocal`. Nada está publicado ni probado en un teléfono real.

### E-APP-154 · En v2 actual y legado una visita ya entregada se mandaba otra vez; ahora se suelta, salvo que tenga fotos que puedan viajar

- **Nivel:** MEDIDO (prueba) + LEÍDO (el servidor) · **Estado:** VIGENTE
- **Afirmación:** en `PendingVisitsWorker`, una visita con
  `GUARDADO_EN_MICROSIP != 0` (la entregó otro camino durante la espera de
  ubicación, o ya estaba entregada al arrancar) se mandaba de nuevo en
  `v2_actual` y `legado`; sólo v3 tenía guarda (`enviarV3`, E-APP-156). Ahora la
  rama de v2 actual/legado la suelta, anota la salida (E-APP-065) y devuelve
  `success`. v3 **no cambia**. La guarda **no salta** si la visita tiene fotos
  pendientes que puedan viajar: una foto que llega tarde (se inserta después del
  `markDone` del primer envío sin foto) sigue subiendo; si leer las fotos falla,
  se envía; la cancelación se propaga. Sólo cuentan las fotos que pasan
  `FotoQueViaja.viaja` (mismo criterio que `RoomDeliveredVisitsStore`): una foto
  sin archivo ya no provoca un POST en cada encolado. El legado manda JSON sin
  fotos: guarda incondicional.
- **Medido:** 2026-11-10, dev local (Mac), msp-app-kt `fix/ubicacion-gate-h1-h2`,
  commits `d22f3e5b`, `e554ff13`, `ee1415fd`. El duplicado lo midió la compuerta
  del 2026-11-06: **11 pruebas de v2 actual/legado rojas en `5a881ca6`** (base) y
  verdes con el arreglo. Suites del autor: 2,529/0, 107/0 y 952/0 (sin desglose
  por módulo en el commit).
- **Compuertas independientes (CLAUDE.md §8):** la de ANTES dio **PARCIAL** por la
  foto tardía (MEDIDO: con la guarda de `d22f3e5b` esa foto ya no se subía); se
  arregló en `e554ff13`. La de DESPUÉS pidió contar sólo fotos que pueden viajar
  (`ee1415fd`) y fijar el legado con prueba.
- **Controles positivos:** revertir `d22f3e5b` pone rojas las 11; quitar la guarda
  sólo del legado pone rojas 3; subirla sobre v3 pone roja la de E-APP-156.
- **Guardada por:** `PendingVisitsWorkerRetencionTest` (`E-APP-154 v2 actual/legado
  … cero POST`, 6 casos), `PendingVisitsWorkerModoV2ActualTest` (`E-APP-154 foto
  tardia …`, `… sin fotos pendientes - cero POST`, `si leer las fotos pendientes
  falla … se envia una vez`, `la cancelacion … se propaga`, `legado con … foto
  pendiente con archivo`, `foto pendiente sin archivo`, `foto con archivo y otra
  sin archivo`). Dos pruebas anteriores
  (`v2_duplicate_200_is_idempotent_and_marks_done` y `sin useV2 sigue el camino
  legacy en cualquier modo`) fijaban el reenvío como conducta y se ajustaron.
- **Servidor (LEÍDO, no ejecutado contra prod):** el replay ya era idempotente,
  por eso el daño era un segundo POST sin necesidad y no un duplicado:
  `internal/visitas/app/registrar_visita_con_imagenes.go:58-167`, con pruebas con
  repo falso.
- **Mutación equivalente documentada:** `== 1` vs `!= 0` sobre
  `GUARDADO_EN_MICROSIP` no se distingue con los valores que el código escribe
  (0 y 1); se deja `!= 0`.
- **Sin verificar:** el E2E instrumentado `duplicateSuccessfulUpload` se ajustó a
  1 petición (`e554ff13`), **compila y no se corrió** (sin dispositivo).
  Comportamiento en teléfono y en la flota: no medido.
- **Caduca si:** v2 actual/legado dejan de tener `GUARDADO_EN_MICROSIP` como
  bandera de entrega, o el servidor deja de tratar el replay como idempotente.

### E-APP-155 · Si leer el plazo de retención falla, el envío sale sin retener y no se pierde (pagos y visitas)

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** H-1 de la compuerta del 2026-11-06, en las dos retenciones
  (pagos y visitas): con el DAO del plazo fallando, sale **exactamente un POST**
  sin esperar y la fila queda entregada; si lo que se lanza es una cancelación,
  se propaga y **no se manda nada**. La prueba de cancelación de visitas ya no
  lleva la aserción vacía sobre `lanzo` (se ponía al construir el DAO, no al
  leer); la prueba sigue por `job.isCancelled`.
- **Medido:** 2026-11-10, dev local (Mac), commit `7741d5fe`.
- **Guardada por:** `PendingPaymentsWorkerRetencionTest` (`E-APP-155 si leer el
  plazo falla - sale exactamente un POST sin retener y el pago no se pierde`,
  `… se cancela - la cancelacion se propaga y no se manda nada`) y su par en
  `PendingVisitsWorkerRetencionTest`.
- **Sin verificar:** que la reversión del arreglo ponga rojas estas pruebas no se
  re-ejecutó al escribir esta entrada (la fuente es el commit); en teléfono, nada.

### E-APP-156 · `enviarV3` suelta lo confirmado o resguardado; `GUARDADO = 1` sin `CONFIRMADA_EN` no es prueba del servidor

- **Nivel:** MEDIDO (prueba; la guarda es anterior a esta tanda) · **Estado:** VIGENTE
- **Afirmación:** en modo v3 la guarda de `enviarV3` suelta una visita
  `CONFIRMADA_EN` o `RESGUARDADA_EN` y relee la fila tras la espera de ubicación.
  El matiz: `GUARDADO = 1` **sin** ninguno de los dos no es prueba del servidor, y
  la visita se manda una vez y se estampa. Esta tanda **no la modifica**: el
  arreglo de E-APP-154 se mantuvo fuera de v3 a propósito, y subir la guarda
  sobre v3 pone roja la prueba de este caso.
- **Guardada por:** `PendingVisitsWorkerRetencionTest` (`E-APP-156 v3 confirmada /
  resguardada durante la espera … cero POST`, `lote de dos cuentas v3`, `v3 marcada
  solo como guardada … un POST y se estampa CONFIRMADA_EN`).
- **Medido:** 2026-11-10, dev local (Mac), junto con `d22f3e5b`.
- **Sin verificar:** teléfono y flota.

### E-APP-157 · El buscador de clientes cortaba con `LIMIT 300` antes de filtrar: dejaba fuera el 29.6 % de las búsquedas con nombre completo

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Afirmación:** la consulta anterior aplicaba `LIMIT 300` **antes** del filtro,
  así que un cliente real podía no aparecer aunque se escribiera su nombre
  completo. La nueva exige todas las palabras a la vez (un `LIKE` por palabra con
  argumentos ligados y `ESCAPE`), **sin** `LIMIT` previo al filtro.
- **Medido:** 2026-11-10, padrón de **dev** (43,837 clientes), msp-app-kt
  `fix/buscador-clientes-2` (`f822c630`, `abded156`). 1,500 búsquedas con nombre
  completo: **29.6 % sin hallar al cliente** con la consulta anterior; **0.0 %**
  con la nueva. Revisión independiente con el código Kotlin real y Room: **100 %
  en el top-20 y 100 % en primer lugar** con nombre completo; el total de
  coincidencias es igual al de fuerza bruta en **15,000 consultas**.
- **Control positivo:** con `LIMIT 300` reintroducido aparecen diferencias contra
  la fuerza bruta (la comparación habría visto el defecto).
- **Guardada por:** `ClienteBuscadorPadronGrandeTest`, `BuscadorDeClientesRoomTest`,
  `CorpusSinteticoTest`, `MotorDeBusquedaTest`.
- **Sin verificar:** dispositivo real; el padrón de dev no es el de producción.
- **Caduca si:** cambia el esquema de `ClienteEntity` (se le añadió una columna
  de texto buscable) o la normalización de los textos.

### E-APP-158 · Orden, errores de dedo y número de cliente

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** el orden es inicio de palabra, mismo orden, nombre más corto y
  desempate por id; "Mostrando 20 de N" cuando hay más. Los errores de dedo
  ("Parecidos (revisa que sea la persona correcta)") salen **sólo si la búsqueda
  exacta da 0**, en sección propia y distinta a la vista; con parecidos y sin
  exactos se dice "No se encontraron clientes". Un número busca por número de
  cliente (también de un dígito). La búsqueda corre en `Dispatchers.Default`
  (inyectable) con un solo recolector `collectLatest`: una consulta vieja se
  cancela y no apaga el indicador de la vigente.
- **Medido:** 2026-11-10, dev local, `f822c630` y `abded156`.
- **Guardada por:** `OrdenDeResultadosTest`, `DistanciaDeEdicionTest`,
  `ClienteSearchViewModelTest`, `ClienteSearchViewModelBusquedaTest`,
  `ClienteSearchSheetTest` (determinista: Room con ejecutores directos).
- **Sin verificar:** a mano en un teléfono.

### E-APP-159 · La descarga del padrón tiene tope total, una lista vacía no reemplaza el padrón, y el padrón viejo sigue sirviendo

- **Nivel:** MEDIDO (prueba, MockWebServer) · **Estado:** VIGENTE
- **Afirmación:** tope total de descarga de **90 s** en la actualización manual y
  **300 s** en el worker. Con MockWebServer, `readTimeout` **no** corta un
  servidor que gotea; el tope sí. Un segundo toque no duplica la descarga y la
  cancelación se propaga. Una lista vacía del servidor **no** reemplaza el padrón
  local. Es compatible con el padrón guardado con la normalización anterior, sin
  migración.
- **Medido:** 2026-11-10, dev local, `f822c630`.
- **Guardada por:** `DescargaConTopeHttpTest`, `ClienteSyncWorkerTopeTest`,
  `ActualizadorDeListaTest`, `ClienteRepositoryPadronTest`.
- **NO MEDIDO:** dispositivo real; gzip y redes 2G/3G (los 90 s y 300 s son una
  decisión de tope, no una medición de la red del cobrador).

### E-APP-170 · Las claves del contador de datos no llevan datos personales

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** el contador agrupa por ruta normalizada con **lista blanca de
  literales de ruta**; todo lo demás es `{id}` (H5 de la revisión independiente).
- **Medido:** 2026-11-10, dev local, msp-app-kt `feat/uso-de-datos` (`4764580a`,
  `ff3fb16d`). **Guardada por:** `NormalizadorDeRutasTest`.
- **Sin verificar:** rutas que el servidor añada después caen en `{id}` (se pierde
  detalle, no privacidad).

### E-APP-171 · El interceptor del contador sólo observa: el POST llega idéntico byte a byte con y sin él

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Afirmación:** el `networkInterceptor` de uso de datos no cambia lo que se
  manda ni lo que se recibe. Revisión independiente (2026-11-10): el POST de
  pagos (multipart con foto, `Idempotency-Key`) llega **idéntico byte a byte**
  con y sin contador; mismos reintentos, 401, 422, 307, cortes y excepciones; el
  SSE llega **sin retraso** (tiempos de llegada medidos). Entra a v1/v2/imágenes,
  los dos SSE (cobranza, con permiso del dueño en la lista de la guardia, y
  visitas), la descarga del APK y la del modelo de dictado.
- **Hallazgos corregidos en `ff3fb16d`:** H1 un `RequestBody` que cierra el sink
  lanzaba `IllegalStateException` con el contador (ahora emite sólo si el buffer
  sigue abierto); H4 se clasifica por ruta y sólo las partes de imagen cuentan
  como foto.
- **Medido:** 2026-11-10, dev local (JVM). `4764580a`, `4d1ee42d`, `ff3fb16d`.
  **Guardada por:** `InterceptorDeUsoDeDatosTest` (incluye pruebas que matan la
  excepción envuelta y la fuente nueva por `source()`, esta última con el
  interceptor de diagnóstico real en la cadena) y
  `RetrofitClientFactoryDiagnosticoTest`.
- **Toca dinero:** envuelve el POST de pagos; por eso se midió byte a byte.
- **Sin verificar:** el envío en un teléfono real y bajo carga.

### E-APP-172 · Total real con `TrafficStats` y reparto por red y plano; `NetworkStatsManager` no se usa

- **Nivel:** MEDIDO (prueba) + LEÍDO (permiso) · **Estado:** VIGENTE
- **Afirmación:** el total sale de `TrafficStats` con reparto por red y plano. La
  base restaurada sustituye a la provisional si aún no se atribuyó tráfico (H3).
  `NetworkStatsManager` **no** se usa porque pide `READ_PHONE_STATE` en API 24-28
  (LEÍDO, documentación de Android; no se ejecutó en esos niveles).
- **Medido:** 2026-11-10, dev local, `4764580a`, `ff3fb16d`. **Guardada por:**
  `MuestreadorDeTraficoTest`, `PlanoYRedTest`.
- **Se vuelve MEDIDO con:** un teléfono con API 24-28 comparando ambas fuentes.

### E-APP-173 · Persistencia propia por día, 30 días de retención, y el candado no toca disco

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** archivo propio por día con retención de 30 días; guardar escribe
  a disco **fuera del candado** del muestreador y el `ViewModel` muestrea en IO
  (H2).
- **Medido:** 2026-11-10, dev local, `4764580a`, `110ad852`, `ff3fb16d`.
  **Guardada por:** `AlmacenYServicioTest`, `RegistroDeUsoTest`,
  `MuestreadorDeTraficoTest`.

### E-APP-174 · El reporte diario `USO_DATOS` es idempotente y de lista blanca

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** worker periódico que reporta por `RemoteLogger` una vez al día
  con sólo campos de lista blanca; instalación del muestreo en `Application` y
  contador en el cliente de imágenes de Coil.
- **Medido:** 2026-11-10, dev local, `110ad852`, `ff3fb16d`. **Guardada por:**
  `ReporteDeUsoDeDatosTest`.
- **Sin verificar:** que el reporte llegue a Firebase/Crashlytics en un aparato.

### E-APP-175 · La pantalla "Uso de datos" y su entrada en el menú lateral

- **Nivel:** MEDIDO (prueba y goldens) · **Estado:** VIGENTE
- **Afirmación:** `:feature:usoDeDatos` muestra hoy y últimos 7 días, por red,
  plano y servicio; fila opcional en el pie del menú y ruta en la app.
- **Medido:** 2026-11-10, dev local, `623cdfa6`. **Guardada por:**
  `ResumenDeUsoTest`, `UsoDeDatosViewModelTest`, `UsoDeDatosScreenTest`,
  `NavegacionAUsoDeDatosTest`, `PieDelMenuUsoDeDatosTest`. Suites del autor de la
  rama: **3,089/0**.
- **Sin verificar:** los goldens de Roborazzi no se compararon aquí (E-INF-002:
  `testDebugUnitTest` no los compara); no se vieron en un aparato.

### E-APP-180 · Las tarjetas de producto para WhatsApp usan los precios que la app ya clasifica y ordena

- **Nivel:** MEDIDO (JVM/Robolectric) · **Estado:** VIGENTE
- **Afirmación:** `:feature:compartirProductos` **no** clasifica ni ordena
  precios: la lista sale de `preciosClasificadosParaMostrar(product)`
  (`app/…/core/utils/ParsePrice.kt`), misma lista y orden que
  `preciosParaMostrar` (E-APP-059; ésta ahora delega en aquélla). "Crédito" =
  tipo `LARGO_PLAZO` (precio de lista). De cada tipo se toma el primero, como
  `ClasificadorDePrecios.precioDe`. Un monto ≤ 0 no se dibuja. `FormatoDePesos`
  es `NumberFormat` es-MX sin decimales, igual que `Double.toCurrency(noDecimals
  = true)`.
- **Medido:** 2026-11-10, dev local (Mac), msp-app-kt `feat/compartir-productos`
  (`fe0d4412`, `cd268d4f`). Revisión independiente: los precios de la tarjeta son
  **idénticos al catálogo en 50,000 productos sintéticos**; `preciosParaMostrar`
  queda **sin cambios en sus 3 consumidores**.
- **Controles positivos:** `PreciosDeTarjetaTest` "el orden de llegada no cambia
  el orden de la tarjeta" se pone roja si se invierte el orden de las filas
  (mutación hecha y revertida).
- **Guardada por:** `CompartirProductosCableadoTest` ("la lista clasificada es
  idéntica a la que pinta el catálogo en todos los casos"; "la tarjeta enseña
  exactamente los montos del catálogo con su mismo formato de pesos", 15 montos de
  $0.50 a $99,999,999) y `PreciosDeTarjetaTest`.
- **No toca dinero:** no cambia ventas, pagos ni precios; sólo los dibuja. Tocó
  `ParsePrice.kt`, por eso se enumeraron los 3 consumidores de
  `preciosParaMostrar`.
- **Sin verificar:** el aspecto en un WhatsApp real.

### E-APP-181 · La tarjeta no se sale del área ni invade la zona segura (peor caso)

- **Nivel:** MEDIDO (Robolectric NATIVE, Skia real) · **Estado:** VIGENTE
- **Afirmación:** con título de 2 renglones, detalle de 3, categoría, las 3 filas
  de precios y el pie, todo cabe con la foto en su mínimo (40 %) y nada pasa de
  los márgenes (67 px) ni de la zona segura (6 % arriba, 8 % abajo). Los **5,419
  nombres reales de dev** no se salen del lienzo (revisión independiente).
- **Historia:** la primera versión usaba el interlineado natural (≈1.3 em) y en
  el peor caso la caja de precios se encimaba con el pie (`precios (1744.0) pisa a
  pie (1735.0)`, prueba ROJA medida). Se fijó el interlineado en em (título 1.0,
  detalle 1.4); revertir (`TITULO_INTERLINEA = 1.35`) vuelve a poner roja
  `DibujanteDeTarjetaTest`. En `cd268d4f` las cajas medidas usan el ancho visible
  de los renglones con puntos suspensivos.
- **Medido:** 2026-11-10, dev local. **Guardada por:** `DibujanteDeTarjetaTest`
  ("ningún texto se sale del área…", "ninguna combinación de precios…", "ningún
  pixel fuera de los márgenes…").
- **Sin verificar:** que se vea bien en un WhatsApp real (barra de Estados,
  recorte de miniaturas). INFERIDO desde las medidas de la zona segura.

### E-APP-182 · La vista previa de la hoja no se recicla

- **Nivel:** LEÍDO + prueba · **Estado:** VIGENTE
- **Afirmación:** `CompartirViewModel` no llama `Bitmap.recycle()` sobre la vista
  previa que ya entregó al estado. La primera versión reciclaba y la prueba falló
  con "Can't call sameAs on a recycled bitmap" (MEDIDO).
- **Es INFERIDO** (documentación de Android) que Compose truene al pintar un
  bitmap reciclado; se vuelve MEDIDO probándolo en un aparato.
- **Guardada por:** `CompartirViewModelTest`.

### E-APP-183 · El catálogo del teléfono no guarda cuándo se actualizó; el aviso de precios viejos hoy no se muestra nunca

- **Nivel:** LEÍDO (no se ejecutó) · **Estado:** VIGENTE
- **Afirmación:** no existe una marca de "última actualización" del catálogo:
  `ProductInventoryEntity` no tiene fecha, `ProductInventoryLocalDataSource.insertAll`
  no la escribe y `ProductsCache` (`products_cache.json`) es de las bodegas, no del
  catálogo.
- **Consecuencia:** "Los precios pueden no estar actualizados" está implementado y
  probado (`AvisoDeCatalogo`, `CompartirViewModelTest`), pero `:app` llama
  `abrir(...)` **sin** marca, así que hoy no se muestra. Falta decidir de dónde
  sale la marca (p. ej. la hora del último `getProductInventory` exitoso); no se
  inventó una.
- **Control positivo pendiente:** una ausencia no es un hallazgo (CLAUDE.md §8):
  buscar de nuevo con otra palabra ("updated", "sync") no prueba nada sin mostrar
  que la búsqueda habría encontrado la marca si existiera.

### E-APP-184 · Las fotos grandes se decodifican con la mayor muestra que aún cubre 1080×1008, y un `OutOfMemoryError` no cierra la app

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** `inSampleSize` elige la mayor muestra que aún cubre 1080×1008
  (una foto de 8000×8000 queda en 2000×2000, no 4000×4000); un `OutOfMemoryError`
  al generar se atrapa y avisa en la hoja.
- **Medido:** 2026-11-10, dev local, `cd268d4f`. **Guardada por:**
  `FotoDeProductoTest`, `GeneradorDeTarjetasTest`.
- **Sin verificar:** memoria real en teléfonos de gama baja de la flota.

### E-APP-185 · La orientación EXIF 1 a 8 (con espejos) se respeta

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Medido:** 2026-11-10, dev local, `cd268d4f`. **Guardada por:**
  `FotoDeProductoTest`.
- **Sin verificar:** fotos de cámaras reales de la flota.

### E-APP-186 · La generación revisa cancelación, y el intent sólo se lanza con la app a la vista

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** la generación revisa cancelación; si la app estaba en segundo
  plano, el intent de WhatsApp espera a que vuelva; la hoja no se cierra
  arrastrando mientras genera.
- **Medido:** 2026-11-10, dev local, `cd268d4f`. **Guardada por:**
  `HojaEnSegundoPlanoTest`, `CompartirViewModelTest`.
- **Sin verificar:** el comportamiento con el sistema real de segundo plano.

### E-APP-187 · Normalizador de nombres de Microsip y selección del catálogo

- **Nivel:** MEDIDO (prueba) · **Estado:** VIGENTE
- **Afirmación:** el normalizador respeta siglas (LG/HP/JBL/RCA y TV-LED), letra
  suelta tras TIPO/EN o al final, `MAT.CON` pegado, `MAT` sólo con contexto de
  cama y sin plural con 1; la selección del catálogo se limpia tras compartir; el
  logo se decodifica una vez. Caso nuevo de E-APP-059: **el tipo del servidor
  manda sobre el nombre del precio**.
- **Medido:** 2026-11-10, dev local, `cd268d4f`. **Guardada por:**
  `NormalizadorDeNombreTest`, `PartidorDeNombreTest`, `TablaDeNombresTest`,
  `ProductCardSeleccionTest`, `CompartirProductosCableadoTest`.
- **Sin verificar:** nombres de producción distintos a los 5,419 de dev.

### Enmiendas y observaciones de la integración `integra/apk-2210` (2026-11-10)

Estas dos notas son sobre entradas que **no están en `main`** de este repo:
`E-APP-094` y `E-APP-111` viven en la rama `feat/ubicacion-robusta` (todavía no
integrada). Se dejan aquí, con su número, para que quien las fusione las lleve a
la ficha; **no se editó ninguna ficha ajena** y lo escrito allá no se toca.

- **Enmienda a E-APP-094** (prueba `GuardadoDeVentaLocalTest`, "volver a guardar el
  mismo borrador no crea otra venta"). Fallaba desde ~2026-11-03 **por el
  calendario, no por la deduplicación**: `getAllSales()` filtra
  `FECHA_VENTA >= datetime('now','-7 days')` contra el reloj real de SQLite, y el
  fixture traía la fecha fija 2026-10-26 (medido: `expected:<1> but was:<0>`).
  Commit `e917b2b7` en msp-app-kt: la prueba cuenta las filas de `local_sale` sin
  ventana. Mutación medida: con `yaSeGuardo` y la rama `YA_ESTABA` de `escribir`
  rotas a la vez la prueba se pone roja; con sólo una de las dos no, porque son
  dos capas de la misma defensa. La afirmación de E-APP-094 no cambia; cambia la
  prueba que la guarda.
- **Observación para E-APP-111** (`AppNotIdle` en `navigation.*`). En la
  integración, el sabor `devserver` tiene **18 fallos PREEXISTENTES**: los 2 de
  `VisitsWorkersTelemetriaTest` son los mismos en `5a881ca6` y en la integración
  corriendo las 6 clases aisladas (no los causa esta tanda); los de navegación son
  `AppNotIdle` por JVM compartida, el mecanismo que describe E-APP-111. `devlocal`:
  2,694/0.
