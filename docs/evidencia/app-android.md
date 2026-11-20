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

**Siguiente identificador libre: `E-APP-080`** (`E-APP-077` lo citan los
planes de P2, `E-APP-078` la rama `feat/visitas-p1-salir` y `E-APP-079` el
cierre del hallazgo de E-APP-076 en `feat/visitas-p1-hallazgo-api`;
`E-APP-076` lo tomó la Tarea 17 del plan de visitas P1; `E-APP-058 … E-APP-070`
ya están tomados por trabajo sin fusionar aquí —precios, diagnóstico de envío,
desempeño— en ramas de `msp-app-kt` y en los planes; `git grep` en todas las
ramas de los dos repos y en los árboles de trabajo, 2026-10-18: `E-APP-080`
solo aparece como este mismo apuntador).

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

> **Tanda visitas P1 (2026-10-17).** `E-APP-071 … E-APP-075`, del plan
> `docs/superpowers/plans/2026-10-16-visitas-p1-envio-blindado.md` (Tarea 2),
> renumerados desde el spec de visitas (§9.2: E-APP-058…062 ya estaban
> ocupados). Mediciones en JVM: `MedicionesEnvioVisitasTest` de `msp-app-kt`,
> rama `feat/visitas-p1-t02` sobre `feat/diagnostico-envio` (`eaa87e5c`),
> Robolectric en la Mac del desarrollador, `./gradlew --no-parallel
> :app:testDevlocalDebugUnitTest --tests '*MedicionesEnvioVisitasTest*'
> --rerun-tasks` → XML con **5 `testcase`, 0 fallas, 0 omitidas**. Las líneas
> `MEDICION …` citadas abajo son el `system-out` de ese XML. Hechos de servidor
> de la misma tanda en `visitas.md` (E-VIS-*).

### E-APP-071 · El worker de visitas se encola sin `setBackoffCriteria`: backoff exponencial de 30 s, ~4.26 h hasta el intento 10 (H1b)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-17, Robolectric (Mac del desarrollador), prueba
  `E-APP-071 el worker de visitas usa backoff exponencial de 30 s por omision`.
  Encola con la función real `enqueuePendingVisitsWorker`
  (`WorkManagerUtils.kt:147-162`) y lee el `WorkSpec` persistido de WorkManager
  2.10.2:
  `MEDICION E-APP-071 enqueuePendingVisitsWorker -> EXPONENTIAL 30000 ms; acumulado hasta el intento 10 = 15330 s`.
  Acumulado = 30 s × (2⁰+…+2⁸) = 15,330 s ≈ 4.26 h antes del décimo intento
  (sin contar la espera por la restricción de red).
- **Control positivo:** un request con `setBackoffCriteria(LINEAR, 60 s)` leído
  por el mismo camino da `MEDICION E-APP-071 control -> LINEAR 60000 ms`: la
  lectura distingue.
- **Respaldo independiente (MEDIDO por el verificador de la compuerta "antes",
  2026-10-17):** con `WorkSpec.calculateNextRunTime` de work-runtime 2.10.2
  el acumulado antes del intento 10 sale 15,330 s; controles: LINEAR con
  k = 3 → 180 s, y con k = 12 el tope de WorkManager → 18,000 s.
- **Es un MÍNIMO:** las 4.26 h no cuentan la espera por la restricción de
  red, Doze ni la planificación de JobScheduler; en un teléfono real el
  décimo intento llega igual o más tarde.
- **Lo usa:** P1 (spec H1b: con el tope de 10 intentos, una caída de > 4.3 h
  del servidor suelta visitas; ver E-VIS-001).

### E-APP-072 · El reencolado de sesión encola 50 de 60 pendientes y no ordena: sale el orden de inserción, no `FECHA ASC` (H3)

- **Nivel:** MEDIDO · **Estado:** CERRADA (2026-10-17, P1 Tarea 12); la medición de abajo es la del defecto
- **Medido:** 2026-10-17, Robolectric + Room en memoria, prueba
  `E-APP-072 el reencolado de sesion toma 50 sin orden`. 60 visitas pendientes
  sembradas con `FECHA` descendente; `VisitsPendingSynchronizer`
  (`VisitsPendingSynchronizer.kt:23`, `take(MAX_ITEMS_PER_SYNC)`) con el mismo
  `fetchPending` que cablea `PendingWorkSyncFactory.kt:99-102`
  (`getPendingVisits`, sin `ORDER BY`, `VisitDao.kt:83-108`) y un encolador
  que anota:
  `MEDICION E-APP-072 resultado=Enqueued(itemCount=50, workRequestCount=50) encolados=50`;
  `MEDICION E-APP-072 orden == FECHA ASC: false; orden == orden de inserción: true`.
- **Control positivo:** la prueba compara contra dos órdenes calculados; con
  60 filas en orden de inserción descendente las dos listas candidatas son
  distintas, así que "coincide con una y no con la otra" no es vacío.
- **Política de encolado (LEÍDO 2026-10-17):** el encolador real usa
  `ExistingWorkPolicy.KEEP` (`WorkManagerUtils.kt:161`), no `REPLACE` como
  dice el KDoc de `VisitUploadClassifier.kt:49`.
- **Riesgo (INFERIDO):** si el orden es estable, en cada sesión salen las
  mismas 50 pendientes y de la 51 en adelante nunca se encolan; lo volvería
  MEDIDO correr dos sesiones seguidas sobre las mismas 60 y comparar los
  ids encolados.
- **Sin verificar:** el orden sin `ORDER BY` depende del plan de SQLite; que en
  un teléfono con la tabla grande también salga el orden de inserción es
  INFERIDO. Para P1 basta que no sea `FECHA ASC`.
- **Lo usa:** P1 Tarea 12 (reencolado ordenado sin tope; la prueba se ajusta a
  esperar 60 y debe ponerse roja al volver a `take(50)`).
- **Nota 2026-10-17: cerrada por la Tarea 12 (msp-app-kt `0fc6241f` y
  `b2c9fcdc`).** El reencolado toma las 60 sin tope y en orden `FECHA, ID`.
  Pruebas que lo guardan:
  - `E-APP-072 el reencolado de sesion toma las 60 en orden FECHA ASC`
  - `E-APP-072 encola las 60 sin tope y en el orden recibido`
  - `E-APP-072 el reconciliador reencola las 60 pendientes en orden FECHA ID`
  - las 2 de `VisitasParaElBarridoTest` (`el barrido de sesion lee las 60
    pendientes en orden FECHA ID` y `el reconciliador lee por omision las 60
    pendientes en orden FECHA ID`).
  - **Mutante equivalente, MEDIDO:** quitar solo `CONFIRMADA_EN IS NOT NULL AND`
    de la sentencia de la poda (`VisitDao.kt:403`) deja todo en verde, porque `NULL < x` es `NULL`
    y la condición ya excluye esas filas. Va a la lista de equivalentes de la
    Tarea 17 (`E-APP-076`).

### E-APP-073 · Auto Backup respalda la base de Room con reglas de ejemplo (H15)

- **Nivel:** MEDIDO · **Estado:** CERRADA (2026-10-17, P1 Tarea 15, msp-app-kt
  `3848a53f` en `feat/visitas-p1-t15`); la medición de abajo es la del defecto
  y la del arreglo
- **Leído:** 2026-10-15 (spec visitas §3.2 H15), `AndroidManifest.xml:30-32`
  (`allowBackup="true"`); `res/xml/data_extraction_rules.xml` y
  `backup_rules.xml` solo traían el ejemplo comentado.
- **Medido:** 2026-10-17, dev (emulador API 36 con `LocalTransport`, no un
  teléfono de la flota), por el autor de T15; fuente: mensaje del commit
  `3848a53f` (LEÍDO 2026-10-18 con `git show`). Respaldo, desinstalación y
  restauración:
  - con las reglas de ejemplo, `databases/` y `visitas_poda.xml` **volvían**
    tras desinstalar y restaurar: el defecto es real;
  - con las reglas de `3848a53f` **no vuelven**.
- **Control positivo:** en la misma medición, `shared_prefs` no excluidas
  **sí** vuelven: la restauración funcionaba, y la ausencia de la base no se
  explica por un respaldo que no corrió.
- **El arreglo:** `data_extraction_rules.xml` (API 31+, `<cloud-backup>` y
  `<device-transfer>`) y `backup_rules.xml` (API 24-30) excluyen
  `database:.` (todo `databases/`) y las preferencias `visitas_poda.xml` y
  `visitas_conciliacion_ultima.xml`, que solo valen junto a la base que las
  escribió. Lo guarda `ReglasDeRespaldoTest` (cuatro pruebas `E-APP-073 …`:
  las dos secciones de API 31+, API < 31, las dos marcas y que el manifest use
  estas reglas). La prueba quita los comentarios antes de buscar, así que las
  reglas de ejemplo (exclusiones comentadas) la ponen roja (LEÍDO; el rojo al
  revertir no se corrió en este registro).
- **Decisión del dueño (2026-10-18): opción A.** La base queda fuera del
  respaldo en la nube **y** de la transferencia entre teléfonos. Revisor
  independiente de T15: APTO CON CAMBIOS (este registro, Q7 y el riesgo
  inverso en runbook y spec).
- **Riesgo inverso (consecuencia de A; INFERIDO de las reglas, no medido en un
  cambio de teléfono real):** como la base no va en `<device-transfer>`, las
  visitas y fotos que sigan pendientes en el teléfono viejo **se pierden** al
  pasar a uno nuevo o al reiniciarlo de fábrica. Se controla por
  procedimiento: runbook canario P1, regla "pendientes en cero"
  (`visitas.md`). La ranura `aviso` de `VisitasSinEnviar` (T14) sigue vacía:
  la app no avisa.
- **Sin verificar:** teléfono real con Google Backup (no `LocalTransport`) y
  transferencia real entre dos teléfonos. La rama T14 también toca estos dos
  XML (`8388d33a`, excluye `visitas_telemetria`): al integrar T15 en
  `feat/visitas-envio-blindado` tienen que quedar `database:.` y las tres
  exclusiones de preferencias.
- **Lo usa:** P1 Tarea 15; Q7 de la compuerta de evidencia (`visitas.md`).

#### Adenda 2026-10-18 (respaldo2)

- MEDIDO (dev, emulador API 36, LocalTransport cloud y d2d, sonda de control): con 37db01f4 se restauraban la sesión de Firebase Auth (la app abría con el usuario anterior) y el borrador de venta (lo ofrecía para "continuar"). msp-app-kt a4ec3b44 los excluye y ya no se restauran; control_positivo sí. Se quedan reparaciones, sync_prefs y cliente_sync, que no hacen daño sobre una base vacía. Guarda: ReglasDeRespaldoTest.
- device_protection.xml se excluyó de forma conservadora (f9b7cf3a; MEDIDO que ya no se restaura en cloud ni en d2d). El salto del bloqueo de dispositivo quedó sin medir.
- Sin verificar: API < 31, Google Backup real, nombre de sesión prod medido.
- (2026-10-19) Válvula f4e0becf: tras 3 corridas pospuestas por dinero, la 4ª corre con tope 2; contador en SharedPreferences visitas_barrido_pospuesto; telemetría barrido_pospuesto_seguidas y barrido_por_valvula. MEDIDO en unitarias.
- Predicado único 0feb72da: FotoQueViaja.viaja (tipo permitido Y archivo) en poda y barrido; visitas.poda.fotos_con_archivo_que_no_viajan.
- Poda pospuesta 597117de: >900 protegidas -> visitas.poda.pospuesta_protegidas.


### E-APP-074 · `SALDO_REST = SALDO_REST - 0.0` deja el saldo idéntico bit a bit, salvo `-0.0`, que ya entra a Room como `0.0` (H17, §7.2)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-17, Robolectric + Room en memoria, prueba
  `E-APP-074 SALDO_REST menos cero no cambia el saldo`. Inserta ventas y llama
  `SaleDao.updateTotal(id, 0.0, VISITADO)` (`SaleDao.kt:279-289`, la llamada
  de `VisitsLocalDataSource.kt:99`); lee `SALDO_REST` crudo antes y después:
  - `original=0.0 antes=0.0 despues=0.0 bits 0 / 0 / 0`
  - `original=-150.5 … bits c062d00000000000 / c062d00000000000 / c062d00000000000`
  - `original=1234.56 … bits 40934a3d70a3d70a / 40934a3d70a3d70a / 40934a3d70a3d70a`
  - `original=-0.0 antes=0.0 despues=0.0 bits 8000000000000000 / 0 / 0`
  - `SALDO_REST notnull=1` (`PRAGMA table_info`): la columna es `NOT NULL`, no
    hay fila `NULL` que probar.
- **Control positivo:** el valor `-0.0` sí cambia de bits (`8000…` → `0`) y la
  lectura lo detecta: la comparación bit a bit no es ciega. Ese cambio ocurre
  **al insertar** (antes del `UPDATE`), no por la resta.
- **Sin verificar:** es el SQLite de Robolectric en la Mac, no el del
  teléfono. **No se modificó `SaleDao`** (vedado).
- **Lo usa:** P1 (spec §7.2, la visita no mueve dinero).

### E-APP-075 · El cliente v2 deja `retryOnConnectionFailure = true` y OkHttp reenvía solo el POST de visitas cuando el host tiene otra ruta (H18)

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-17, JVM, prueba
  `E-APP-075 el cliente v2 reintenta el POST al cortarse la conexion`.
  `RetrofitClientFactory(...).v2()` real (`RetrofitClientFactory.kt:79-89`,
  OkHttp 4.12.0) + `V2VisitsApi.crearVisita` contra `MockWebServer` con
  `DISCONNECT_AFTER_REQUEST` y luego 201:
  - `MEDICION E-APP-075 cliente v2: retryOnConnectionFailure=true`
  - `… tal cual, dos rutas -> requestCount=2 ok id=visita-075` (`localhost`
    → 127.0.0.1 y ::1, servidor en `::`)
  - `… control retry=false, dos rutas -> requestCount=1 IOException: unexpected end of stream`
  - `… tal cual, una ruta -> requestCount=1 IOException: unexpected end of stream` (127.0.0.1)
- **Control positivo:** con `retryOnConnectionFailure(false)` el mismo corte da
  1 petición y excepción: la medición distingue el reenvío.
- **Lo que esto dice:** la búsqueda del spec (H18, "sin resultados") era
  INFERIDO; ahora es MEDIDO que OkHttp **sí** reenvía el POST ya enviado,
  pero solo con otra ruta disponible. Con una sola ruta y conexión nueva no
  reenvía. Inofensivo para el servidor por idempotencia (id de la visita).
- **Tercera capa (LEÍDO 2026-10-17):** `BearerAuthInterceptor.kt:41-53`
  reenvía el POST una vez ante un 401 cuando había token (fuerza la
  renovación y repite la petición).
- **Sin verificar:** el caso de una conexión del pool que el servidor cerró
  (keep-alive vencido), que OkHttp también reintenta, no se midió; tampoco
  cuántas direcciones resuelve el host de producción.
- **Lo usa:** P1 (dos capas que reintentan; conteo de intentos y bandeja).

### E-APP-076 · Simulación Kotlin del worker real de visitas y mutación dirigida: I1–I3 e I3-foto se sostienen; los mutantes vivos que quedan son equivalentes o van del lado seguro, y la simulación encontró una foto que nadie reenvía

- **Nivel:** MEDIDO (Robolectric + Room en memoria en la Mac del
  desarrollador; servidor y red falsos) · **Estado:** VIGENTE
- **Qué corre (P1 Tarea 17):** msp-app-kt rama `feat/visitas-p1-t17` (base
  `feat/visitas-envio-blindado` `a70f1f58`, con T11–T13 integradas),
  `app/src/test/java/com/example/msp_app/visitas/envio/simulacion/`. Código de
  producción: `PendingVisitsWorker` vía `TestListenableWorkerBuilder` con sus
  DAO reales de Room, `ReconcileVisitsUseCase` + `RoomPendingVisitsStore`,
  `ReconcileDeliveredVisitsUseCase` + `RoomDeliveredVisitsStore`,
  `V2VisitCustodyRegistry` y la poda real (`VisitsLocalDataSource
  .deleteUploadedVisits`) con `FakeClock`. Falso: el servidor (mapa con la
  semántica medida en la Tarea 16: reenvío idempotente que repara fotos,
  `imagen_ids` = fila Y archivo, 422 con o sin `X-Intent-Captured`), la red
  (perder petición, perder respuesta tras el commit, duplicar, 200 sin cuerpo,
  200 ajeno, 503, GET perdido/503, by-ids que falla) y dos costuras que
  delegan en el DAO real y solo agregan los ganchos de las carreras.
- **Historial:** mismo JSONL que la Tarea 16 (E-VIS-027). Las marcas se
  deducen mirando Room después de cada acción; `estampadas=` va SIEMPRE en
  cada `marca_confirmada` (con las fotos que pasaron a `SUBIDA_EN` desde la
  observación anterior, aunque la visita no se hubiera confirmado todavía); la
  falla `foto_sin_archivo_local` la emite el inyector en el mismo paso en que
  borra el archivo. El verificador Kotlin es una traducción del de Go con
  `estampadas=` obligatorio, y en Go se agregó `VerificarEstricto`, que es el
  que aplica `TestVerificarHistorialesEnDisco` a todo historial de
  simulación (msp-api rama `feat/visitas-p1-t17-api`).
- **Medido (2026-10-17):**
  `./gradlew --no-parallel :app:testDevlocalDebugUnitTest --tests 'com.example.msp_app.visitas.envio.simulacion.*' --rerun-tasks`
  → 15 casos en los XML, 0 fallas; y dentro de
  `rm -rf app/build && ./gradlew --no-parallel prePushCheck --rerun-tasks`
  (BUILD SUCCESSFUL, 6,213 casos en los XML de todos los módulos, 0 fallas) (`SimulacionEnvioVisitasTest` 11,
  `VerificadorDeHistorialTest` 3, `CasosCompartidosDeDecisionTest` 1):
  - 500 semillas × 200 acciones, I1/I2/I3/I3-foto verificados tras CADA
    acción, y luego red reparada + drenado: ninguna pendiente salvo las
    rechazables sin captura posible. Cobertura exigida por la propia prueba
    (cuenta de la corrida): `marca_confirmada=15422`, `marca_resguardada=1095`,
    `devuelta=1475`, `diag=visita_foto_nueva=1699` (la relectura cazó una
    foto), `marca_condicional_sin_filas=2130` (el `NOT EXISTS` dio 0 filas y
    se reintentó), `otro_camino_confirma=1003` con
    `diag=visita_confirmada_por_otro_camino_con_foto_nueva=161` (ojo: la
    familia aleatoria arma "otro camino" SOLO con fotos sin archivo,
    `MundoSimulado.kt:475`; esos 161 son todos de fotos sin archivo y nunca
    llegan al HALLAZGO de abajo, que solo lo ejerce su prueba dedicada),
    `proceso_muerto_antes_de_marcar=2415`, `foto_sin_archivo_local=3070`,
    `reloj_avanza=3985` (poda) y cada falla de red.
  - Verificación fuera de línea de los 500 historiales con el verificador Go
    ESTRICTO (`SIM_HISTORIAL_DIR=…/msp-app-kt-vis-p1-t17/app/build/sim-historial
    go test ./internal/visitas/sim/ -run TestVerificarHistorialesEnDisco`,
    tras `go clean -testcache`): `historiales verificados=500 … buenos=500`,
    PASS. Control: la misma corrida sobre una copia de `1.jsonl` con el
    `estampadas=` de su primera marca borrado da `formato (paso 47 …):
    marca_confirmada sin estampadas=` y FAIL.
  - Los 52 casos de `casos-decision-envio.json` (sha256 `cfd4bbf4…a3e`) dan lo
    mismo con `salidaTras2xx`, `salidaTrasError` y `existenciaCompleta` reales.
- **Control positivo:** (a) los 20 historiales malos de Go fallan en el
  verificador Kotlin con el mismo invariante; (b) un historial con
  `foto_sin_archivo_local` y una marca sin `estampadas=` pasa en el modo laxo
  y es `formato` en el estricto (Kotlin y Go; rojo comprobado en Go quitando
  la exigencia: `TestVerificarEstricto_EAPP076_ExigeEstampadas` y el control
  en disco fallan); (c) con el modo `v2_actual` (el envío de hoy) 163 de 200
  semillas violan I3/I3-foto.
- **Rojo al revertir (cada cambio revertido con `git checkout`, `git status`
  limpio):**

  | Mutación (código real) | Resultado |
  |---|---|
  | quitar el `NOT EXISTS` de `confirmarTrasSubidaSiNoHayFotosNuevas` | ROJO: semillas (I3-foto) y 3 guiones |
  | estampar las fotos antes del UPDATE condicional (`confirmarConFotos`) | ROJO: semillas (I3-foto) y 2 guiones |
  | quitar la relectura (`apareceFotoNueva` devuelve `false`) | ROJO solo por cobertura: el guion de la foto tardía y la cobertura `diag=visita_foto_nueva`. **Las invariantes se sostienen sin ella**: el `NOT EXISTS` cierra la misma carrera (equivalente para I1–I3; es defensa doble) |
  | poda que también borra legadas (`CONFIRMADA_EN` y `RESGUARDADA_EN` nulas) | ROJO: I3 "estado final perdida" y el guion de poda |
  | `entregadasDesde` sin `CONFIRMADA_EN IS NULL OR` (no revisa legadas) | ROJO: vivacidad (legadas sin decidir) y el guion |
  | `confirmar` (by-ids) sin la retención por foto | ROJO: semillas (I3-foto) |
  | poda sin `CONFIRMADA_EN IS NOT NULL AND` | VERDE: **equivalente** (`NULL < x` es NULL en SQLite); confirma la medición previa |
  | `resguardar` sin `CONFIRMADA_EN IS NULL` | VERDE en la simulación: inalcanzable en el modelo (ninguna visita que el servidor tiene recibe un 4xx con captura mientras otro camino la confirma). La caza `VisitDaoEntregaTest` (`assertEquals(0, dao.resguardar("a", T2))`, :170): con la mutación, `resguardar marca la pendiente y no pisa una confirmada FAILED` (14 casos, 1 falla) |

- **PIT (`pl.droidsonroids.pitest` 0.3.0; la 0.2.19 del plan no configura con
  AGP 8.10: "Configuration with name 'releaseUnitTestRuntimeClasspath' not
  found").** `:core:common:pitestDebug` sobre `visitas.envio.*` y
  `ReconcileDeliveredVisitsUseCase*`: 112 mutantes, 80 muertos + 11 por tiempo,
  0 sin cobertura, 21 vivos. Antes de esta tarea: 22 sin cobertura y 12 vivos;
  `ReconcileDeliveredVisitsUseCaseMutantesTest` (puertos que suspenden de
  verdad y la cuenta de `retenidas`) mató los que no eran equivalentes.
  **Equivalentes (los 21):**
  - 19 × `removed call to kotlin/ResultKt::throwOnFailure` en las máquinas de
    estado de `execute`, `attempt`, `confirmar`, `devolver` y sus lambdas: en
    la entrada (etiqueta 0) el `$result` siempre es éxito; en la reanudación,
    `Result` es una clase de valor y un `Result.Failure` devuelto como valor es
    indistinguible de una reanudación fallida, así que el siguiente marco lo
    vuelve a lanzar. Comprobado que corren (cobertura 0 → completa) y que la
    falla tras suspender sigue reportándose igual.
  - 2 × `checkNotNullExpressionValue` (`ReconcileDeliveredVisitsUseCase:95`,
    `ReglaDePoda:31,35`): el chequeo de nulidad que Kotlin pone sobre un
    tipo de plataforma de `java.time`; `Instant.minus` nunca devuelve null.
  - **PIT sobre el worker** (`:app:pitestDevlocalDebug`, `targetClasses`
    `PendingVisitsWorker*`; pruebas `PendingVisitsWorker*`,
    `ConsultaDeVisitaEnServidorTest` y la simulación con
    `-Dsim.semillas=60`; 1 h 29 min): 267 mutantes, 180 muertos + 10 por
    tiempo, 67 vivos, 10 sin cobertura. Revisados uno por uno; la
    compuerta "después" corrigió dos puntos (abajo, "Corrección del
    revisor"):
    - de los 59 vivos de tipo "removed call", 43 son `throwOnFailure`, 12
      `Intrinsics.checkNotNull*` y 4 `anotar` (conteo exacto MEDIDO por el
      revisor independiente con `-Dsim.semillas=10`; el del autor se perdió al
      borrar `app/build` y daba 68 en total). Los `throwOnFailure` y los
      `checkNotNull*` son equivalentes por las razones de arriba, con dos
      excepciones que siguen;
    - 4 × quitar una llamada a `anotar` (`enviarV3:178`, `tras2xx:247`,
      lambda de `tras2xx` `:234`, `uploadLegacy:642`): solo
      diagnóstico (E-APP-065: nunca cambia la salida). Equivale para la
      entrega; las pruebas de diagnóstico no fijan esos códigos;
    - 6 × `NullReturnVals` sobre lambdas `{ anotar… }` y funciones `suspend`
      que devuelven `Unit` (`marcarSubidas`, `markDone`): el valor no se usa;
    - 4 × solo cambian el texto de un `Log`: `comprobantesDe:594`
      (`omitidas > 0` → `>= 0`), `tras2xx:248` (`get?.codigo`),
      `trasError:307` (el `Boolean` de `custodia` en la cadena, leído en el
      bytecode) y `uploadV2:449` (`runAttemptCount + 1` en el mensaje);
    - `apareceFotoNueva` (línea 760, `any` en línea): el vivo es negar el
      `is Collection` del atajo de `any`, que con una `List` recorre igual; la
      otra negación de esa línea (`isEmpty`) la mata el guion de la foto
      tardía.
    Sin cobertura: el camino legado (`uploadLegacy`, fuera de P1), los
    `getters` de `useV2`/`maxAttempts` que nadie llama y una reanudación de
    `tras2xx` que ninguna prueba suspende. Equivalentes o fuera de alcance.
  - **Corrección del revisor (compuerta "después", 2026-10-18):**
    - **No era equivalente:** quitar el `throwOnFailure` de la reanudación de
      `imagenes.marcarSubida` en `marcarSubidas` (cerca de
      `PendingVisitsWorker.kt:623`). Si Room suspende y luego falla, el
      mutante se traga el error y BORRA el archivo con `SUBIDA_EN` nulo: una
      foto pendiente que ya no se puede reenviar. El revisor emuló el mutante
      y las 245 pruebas de `workers.*` y `visitas.*` siguieron verdes. **Ya
      está muerto:** `PendingVisitsWorkerMarcarSubidasTest` (un
      `VisitImageDao` cuyo `marcarSubida` hace `yield()` y luego lanza) exige
      que el archivo siga y que la foto siga sin estampar. Verde con el código
      real; con el mutante emulado (`runCatching` alrededor de
      `marcarSubida`) sale ROJO: `el archivo NO se borra si no se pudo
      estampar`. PIT de confirmación (2026-10-18,
      `targetClasses` = solo `PendingVisitsWorker`, pruebas
      `PendingVisitsWorker*` y `ConsultaDeVisitaEnServidorTest`, sin la
      simulación, 31 min): 231 mutantes, 146 muertos + 13 por tiempo, 62
      vivos, 10 sin cobertura. En `marcarSubidas:623` el `throwOnFailure` de
      la reanudación sale **KILLED por
      `PendingVisitsWorkerMarcarSubidasTest`**; el que sigue vivo en esa línea
      es el de la entrada (etiqueta 0, siempre éxito: equivalente). Esa
      configuración acotada fue solo para la corrida y no se commiteó.
    - **No son equivalentes, pero van del lado seguro:** las supervivencias de
      `uploadV2` sobre `markDone` y `markUploaded` (modo `v2_actual`). Si la
      escritura falla tras suspender, el mutante no marca y la visita se queda
      PENDIENTE: se reenvía, y el servidor la deduplica por UUID. No se suelta
      nada sin prueba.
  - **DAO:** PIT no muta SQL (es una cadena). Los DAO de visitas se mutaron a
    mano en la tabla de rojo al revertir de arriba.
- **gremlins (msp-api `feat/visitas-p1-t17-api`, `TMPDIR=/Volumes/M2-1TB/.go-cache/tmp`):**
  `make test-mutation-visitas-domain` 59 mutantes, 58 muertos, 0 vivos, 1 sin
  cobertura; `make test-mutation-visitas-app` 59, 58 muertos, 1 vivo. Antes:
  domain 1 vivo, app 3 vivos + 1 sin cobertura. Las pruebas nuevas
  (`imagen_test.go`, `mutantes_eapp076_test.go`) matan los que no eran
  equivalentes: `ReponerArchivo` con clave vacía y tipo válido (y al revés),
  los guardas de `ObtenerImagenVisita` y `ObtenerVisitaConImagenIDs` con
  imágenes pero sin storage (con `&&` entraban en pánico), y el camino de
  error del blob. **Equivalentes:**
  - `registrar_visita_con_imagenes.go:316` (`err != nil` → `== nil` en el
    `Delete` de `borrarClavesSinReferencia`): solo cambia si se escribe un
    `WarnContext`; el borrado es el mismo.
  - `visita.go:25` (`48 * time.Hour`, sin cobertura para gremlins porque es
    una constante): no es equivalente y SÍ está guardado; mutado a mano a
    `48 / time.Hour` lo caza `TestNewVisita_FechaDentroDeTolerancia_Aceptada`.
  - Corrida extra fuera del plan (sin triar, para el dueño):
    `infra/visitashttp` 169 mutantes, 11 vivos, 29 sin cobertura (todo
    `tope_cuerpo.go`, cuyas pruebas viven en `cmd/api`), 5 por tiempo (SSE);
    `infra/failedintents` 25, 1 vivo (`resumen.go:82`, `||` → `&&`:
    equivalente, con frontera vacía o cuerpo vacío las dos ramas devuelven
    nil).
- **CERRADO el 2026-10-18 por E-APP-079** (se conserva tal cual se midió):
  **HALLAZGO (MEDIDO en la simulación, INFERIDO para la flota):** la rama "ya
  confirmada por otro camino" del worker (`confirmarConFotos`, 0 filas y
  `yaConfirmada`) deja la foto nueva pendiente y CON archivo, y nadie la
  vuelve a mandar: la visita ya no está en la cola, la inversa la confirma por
  by-ids y `confirmar` la retiene sin reenviarla. El verificador lo marca
  I3-foto. Fijado por
  `E-APP-076 hallazgo foto con archivo tras confirmar por otro camino queda sin enviar`
  (cuando se cierre, la prueba debe cambiar de esperado). Hoy el worker solo
  lo anota (`visita_confirmada_por_otro_camino_con_foto_nueva`). Para que
  pase en un teléfono hace falta que la reconciliación de pendientes confirme
  la visita entre la relectura y el UPDATE Y que `RegistroDeVisitaAdapter`
  inserte la foto justo después; lo volvería MEDIDO contar en Room las fotos
  con `SUBIDA_EN` nulo de visitas con `CONFIRMADA_EN` lleno.
- **Sin verificar:** el reloj de Android, la muerte real del proceso (aquí es
  `Job.cancel()` justo después de que el servidor aplicó), WorkManager real
  (el worker se llama directo, sin backoff ni restricciones), los DAO con el
  SQLite de Android (Robolectric usa el de escritorio), legadas con fotos (las
  legadas de la simulación no traen fotos), y el servidor real (eso lo cubre
  la Tarea 16 en Go). Tampoco está modelada la variante general de la
  carrera de origen: `agregarFoto` solo agrega a visitas PENDIENTES
  (`MundoSimulado.kt:337-343`), así que nunca se da el caso en que el propio
  worker confirma con 0 fotos conocidas y DESPUÉS `RegistroDeVisitaAdapter`
  hace el `insertAll` (la foto llegaría a una visita ya confirmada).
- **Lo usa:** P1 Tareas 18, 19 y 21.

### E-APP-078 · Salir de la pantalla mientras se guarda una visita la pierde (9 de 9) y no dejaba rastro; ahora deja `visita_guardado_cancelado`

- **Nivel:** MEDIDO · **Estado:** VIGENTE (la pérdida sigue; solo se volvió visible)
- **Medido:** 2026-10-18, emulador `Pixel_9_Pro` arrancado con
  `-read-only -no-snapshot-load -dns-server 127.0.0.1` y en modo avión (ping a
  8.8.8.8: red inalcanzable), APK devlocal `2.20.0-local+a70f1f58`, alcance
  CLIENTE ("No estaba"). Room leído con `run-as` 25 s después de cada caso.
  - Control positivo, sin tocar Atrás: **3 de 3** guardadas. La ubicación sin
    fix devuelve null a 29.6–30.1 s del toque (telemetría
    `visita_ubicacion_denegada`); la escritura (`Visit.FECHA`) cae 48–58 ms
    después. Toda la espera es la ubicación (`RegistrarVisita.kt:109` →
    `UbicacionDeVisitaAdapter.kt:45-47`).
  - Atrás a 1, 3 y 6 s, tres veces cada uno: **9 de 9 perdidas**, sin
    `Visit` y **sin ningún evento** (ni `visita_ubicacion_denegada` ni
    `visita_no_se_guardo`). Control de la ausencia: las 6 corridas que sí
    escribieron emitieron su evento.
  - Atrás a ~30 s, en el borde de la escritura: 3 de 3 guardadas.
  - Tiempos de las esperas (2026-10-18, misma configuración, prueba
    instrumentada temporal ya borrada): `traerUsuario()` sin red sale de la
    caché de Firestore con el documento en 18 de 18 llamadas (DEFAULT y
    CACHE), la primera del proceso hasta 2.7 s y las demás < 0.4 s;
    `getCurrentLocation` sin fix, null a ~30 s (34.0 s en la prueba), nunca
    colgada; con fix, 0.04–11.1 s; con la app en fondo, null en < 0.2 s
    (permiso solo de primer plano).
- **Mecanismo (LEÍDO; líneas en msp-app-kt 3b8dea08):** el guardado corre en
  `viewModelScope` (`RegistrarVisitaViewModel.kt:955-972`); la cancelación llega mientras se
  espera la ubicación, ANTES de la escritura. La escritura misma ya va en
  `withContext(NonCancellable)` (`RegistroDeVisitaAdapter.kt:174-186`) y toca
  `Visit`, `sales` (`updateTotal` con 0.0, `ESTADO_COBRANZA`,
  `DIA_TEMPORAL_COBRANZA`), `visita_recomendaciones`, `visita_imagenes` y el
  encolado.
- **Lo que cambió (msp-app-kt `feat/visitas-p1-salir`):** la conducta **no**
  cambia. `RegistrarVisita` atrapa la `CancellationException`, anota
  `visita_guardado_cancelado` (`escritas`, `cuentas`, `fase` =
  `ubicacion`|`cuentas`), emite `visita_parcial_por_cuenta` con
  `resultado=CANCELADO` si se cortó entre cuentas, y relanza **la misma
  instancia**. Como el puerto `Telemetry` termina en `StubTelemetrySink` y no
  sale del teléfono, el aviso va también por `TelemetriaDeVisitas`
  (`RemoteLogger`): evento `visitas_guardado_cancelado` con
  `visitas.guardado_cancelado.{escritas,cuentas,en_ubicacion}`, solo conteos.
- **Pruebas (JVM, MEDIDO 2026-10-18):** `RegistrarVisitaTest` (5 casos
  `E-APP-078 …`) y, sobre Room real, `GuardadoDeVisitaCanceladoTest` (4) y
  `GuardadoDeVisitaFilasIdenticasTest` (1). Rojas al revertir: quitar el
  reporte (6 rojas), quitar el parcial (3), relanzar otra instancia (3),
  anular el cableado (1). La de filas idénticas compara todas las columnas de
  `Visit` y `sales` contra la salida de la misma prueba con el código de la
  base 3b8dea08; control positivo: alterar un carácter de la foto la pone
  roja. Medido además en JVM: una cancelación dentro del bloque
  `NonCancellable` de la primera cuenta deja esa cuenta completa y encolada, y
  se observa al empezar la segunda (k=1 de 2).
- **C1 de la compuerta DESPUÉS (MEDIDO por el revisor, 2026-10-18):** en el
  primer commit, el `reportarParcial` del `catch` de la cancelación en
  `registrarUnaPorCuenta` iba sin `try`; si la telemetría lanzaba
  (`DurableTelemetry.error` inserta en Room de forma síncrona), su excepción
  reemplazaba a la cancelación y se saltaba el aviso. Corregido en un commit
  aparte: va envuelto como `reportarCancelado`. Prueba
  `E-APP-078 telemetria rota con parcial entre cuentas relanza la misma
  instancia`, roja al revertir el `try` (29 pruebas, 1 falla) y verde con él.
- **Volumen:** el evento **no tiene tope**. Lo acota la mano del cobrador
  (uno por guardado abandonado). INFERIDO: decenas al día en la flota; se
  vuelve MEDIDO contando `visitas_guardado_cancelado` en Firestore la primera
  semana.
- **Fuera de alcance:** matar la app, quitarla de recientes, `DeviceBlocked`
  y `VersionBlocked` (`popUpTo(0)`). Ahí no corre ningún `catch`; solo la
  telemetría de cancelación cubre el caso de Atrás.
- **El arreglo completo** va en la tarea aparte de abono y venta local, con
  el diseño v3 (D1–D10: usuario leído una vez con tope y caché, tope de
  ubicación, Atrás bloqueado mientras se guarda, `finally` que suelta el
  guard) y los dos ajustes de la tercera compuerta: la consulta a la caché
  dentro del presupuesto o con un tope total, y el tope de ubicación en
  12–15 s.
- **Notas para esa tarea:** con un scope de aplicación, el
  `UPDATE sales SET ESTADO_COBRANZA` de una visita que termina tarde puede
  pisar a otro escritor que ya cambió la fila; y al reingresar a la pantalla
  con un guardado en vuelo puede quedar una doble visita.
- **Mismo patrón (solo nota):** garantías (`CreateGuaranteeViewModel.kt:82`
  y `GuaranteesViewModel.kt:162/175`) escriben en `viewModelScope` sin
  protección. El abono (`RegistroDeAbonoAdapter.kt:160-161`, Firestore antes
  del `NonCancellable` de :203) y la venta local
  (`NewLocalSaleViewModel.kt:237`, cuatro tablas sin transacción) van en la
  tarea aparte. LEÍDO por un subagente, no reverificado línea por línea.
- **Sin verificar:** por qué T18 midió ~9 s de guardado y aquí ~30 s; la
  ubicación con red y sin GPS; `traerUsuario()` con red degradada (con red,
  la variante devlocal alcanza el API de dev en `10.0.2.2` y podría escribir).
- **Lo usa:** P1 (visitas); tarea aparte de abono y venta local.

#### Adenda 2026-10-18 (corrección)

- Corrección (msp-app-kt feat/visitas-p1-078b 9163baac): la prueba "cancelada dentro del bloque protegido" falló 1 de 2855. Causa MEDIDA (revisor confirmó leyendo room-ktx 2.6.1 RoomDatabaseExt.kt:99-104 y kotlinx-coroutines 1.8.1): withTransaction corre en un runBlocking hijo del bloque NonCancellable y reanuda antes de terminar; si el bloque acaba primero, withContext vuelve por resumeCancellableWith y lanza la cancelación con la visita ya escrita; el conteo sale 0. Reproducido determinista con UnconfinedTestDispatcher 2/2 rojas (CUENTAS,0,2). Arreglo: guardar ignora sólo la cancelación posterior al fin del bloque; escrituras sin cambio. Prueba "...con la transaccion aun abierta...", roja al revertir.
- Prueba de la otra cara (86d803f0): una cancelación lanzada dentro del bloque antes de su última línea se propaga y deja 0 de 2; mata los mutantes 'tragar toda cancelación' y 'bandera al inicio del bloque' (1 de 7 roja cada uno).
- LEÍDO (sin arreglar, dinero, tarea aparte): mismo patrón en RegistroDeAbonoAdapter.kt:203/205 y RegistroDeCondonacion.kt:90-92.


### E-APP-079 · El barrido de la conciliación inversa rescata la foto que entra a una visita ya confirmada (cierra el hallazgo de E-APP-076)

- **Nivel:** MEDIDO (simulación Kotlin con el worker real y Room en memoria; pruebas de unidad y de adaptador) · **Estado:** VIGENTE
- **Qué cambia** (msp-app-kt `feat/visitas-p1-hallazgo`, `c6aa44c3`, base `feat/visitas-envio-blindado` `a5da1027`):
  - `ReconcileDeliveredVisitsUseCase` barre, ANTES de la parte by-ids, las
    fotos sin `SUBIDA_EN` de visitas confirmadas
    (`DeliveredVisitsStore.fotosSinEnviarDeConfirmadas`). Si la foto es
    vigente, devuelve la visita a pendiente con `devolverAPendiente`. El
    reenvío es idempotente por UUID y el servidor guarda la foto que le falta
    (`planImagenes`, E-VIS-004). No le pregunta al servidor: es un hecho local.
  - El adaptador (`RoomDeliveredVisitsStore`) solo pasa fotos que de verdad
    viajarían: archivo presente y tipo permitido, con el mismo criterio que
    `partesDeComprobantesDeVisita`. La consulta nueva es de solo lectura
    (`VisitImageDao.pendientesDeConfirmadas`).
  - `VisitsDailyReconcileWorker` reencola también cuando `devueltasPorFoto > 0`.
  - Hay telemetría con claves de la lista blanca:
    `visitas.conciliacion.devueltas_por_foto` y
    `visitas.conciliacion.fotos_abandonadas`. Los códigos de
    `SyncErrorReporter` son `visitas_reconcilia_devuelta_por_foto`,
    `visitas_reconcilia_foto_abandonada` y `visitas_reconcilia_barrido_ilegible`.
- **Por qué en la inversa y no en la rama `yaConfirmada` del worker:**
  - La inversa ve el estado de Room, venga de donde venga la foto. Cubre la
    rama "otro camino" y también la variante general que la simulación de la
    Tarea 17 no modelaba: el propio worker confirma con 0 fotos conocidas y
    después `RegistroDeVisitaAdapter` hace el `insertAll`. Esa foto llega
    cuando ya no hay ningún worker corriendo para esa visita.
  - En el worker solo cubriría la carrera dentro de su ventana, y además le
    agregaría una escritura a un camino de dinero que ya está medido.
- **Tope contra el bucle:** se devuelve solo si la foto se creó hace
  `ReglaDePoda.FOTOS_SIN_ENVIAR_DIAS` = 7 días o menos. Es la misma semana en
  que `VisitsLocalDataSource.RETENCION_DE_COMPROBANTES` bloquea la poda
  (desde la corrección del revisor, esa constante se DERIVA de
  `FOTOS_SIN_ENVIAR_DIAS`: no pueden divergir).
  - El tope es de TIEMPO, no de veces: la inversa puede correr varias veces
    al día (el trabajo periódico y la apertura de la app) y la ventana es
    inclusiva (una foto creada justo hace 7 días todavía devuelve). Una foto
    que nunca se estampa puede reabrir su visita en cada corrida dentro de
    esa semana; después se cuenta como abandonada y se reporta en cada
    corrida, hasta que la poda se lleva la visita. (Corrige la versión
    anterior de esta entrada, que decía "a lo sumo una vez por día".)
  - Una `CREADA_EN` ilegible también se abandona: sin fecha no hay tope.
  - Un tipo que nunca viaja o una foto sin archivo ni siquiera entran al
    barrido.
  - Un 413: si hay custodia, la visita queda RESGUARDADA y deja de estar
    confirmada; sin custodia, queda pendiente y se reintenta sin tope. En
    ninguno de los dos casos hay devolución diaria. **Pero** (INFERIDO,
    corrección del revisor): el 413 con custodia deja RESGUARDADA una visita
    que el servidor YA tiene en `MSP_VISITAS`, y a los 90 días dispara una
    alarma `resguardadas_por_podar` falsa. Lo volvería MEDIDO un guion con un
    servidor que conteste 413 con cabecera a una visita existente.
- **El verificador (Kotlin y Go, msp-api `feat/visitas-p1-hallazgo-api`):**
  una foto con archivo agregada a una visita YA confirmada deja de ser
  violación en el acto y pasa a ser **deuda**. La deuda se cobra en el evento
  final: si la visita sigue confirmada sin esa foto, es I3-foto. Una
  `devuelta` convierte la deuda en una foto exigida normal, y una deuda que
  pierde su archivo deja de exigirse. A media corrida, Kotlin permite la deuda
  (`permitirDeuda`); en el final y en disco no la permite. Controles: los
  historiales malos y buenos nuevos de Go y Kotlin, y
  `E-APP-079 la foto agregada tras confirmar es deuda que se cobra al final`.
- **Medido (2026-10-18, Mac del desarrollador):**
  - `prePushCheck` completo con todos los `build/` borrados → BUILD
    SUCCESSFUL; los XML suman 6,283 casos y 0 fallas.
  - Simulación: 500 semillas × 200 acciones, con `armarOtroCamino` sorteando
    con y sin archivo (`otro_camino_confirma_con_archivo=499`,
    `barrido_devuelve=59` corridas del barrido que devolvieron algo). Verde, y
    con drenado y verificación final estricta.
  - Verificador Go ESTRICTO sobre los 500 historiales Kotlin:
    `historiales verificados=500 … buenos=500`. **Corrección del revisor:**
    la cifra de "305 historiales con la foto con archivo tras confirmar" que
    daba esta entrada contaba el evento `otro_camino_confirma_con_archivo`,
    no la deuda real. El revisor independiente la midió sobre los mismos
    historiales con `scratchpad/rev079/deuda.py`: **69 historiales y 74 fotos
    con deuda real**; 61 se cobran por `devuelta`, 13 se perdonan porque la
    foto perdió su archivo y **0 quedan vivas** al final.
  - Control positivo: con `v2_actual`, 154 de 200 semillas violan I3/I3-foto.
  - El salto de reloj de la simulación ahora avanza de a 3 días y en cada
    salto corre la inversa y la poda (el trabajo diario de un teléfono en
    uso). Sin eso, una foto envejecería más allá de la ventana sin que nadie
    la mirara.
- **Rojo al revertir (cada cambio revertido y restaurado):**
  - Sin el barrido: rojos 5 de las 6 pruebas de `ReconcileDeliveredVisitsBarridoTest`, la prueba del hallazgo
    (`E-APP-076 E-APP-079 hallazgo … se envia tras el barrido`: "el barrido
    la devolvió") y las semillas (semilla 2: "foto con archivo agregada
    después de confirmar y nunca enviada").
  - Sin el tope de edad: rojos "más vieja que la ventana" y "el límite de la
    ventana es exacto".
  - Con el filtro del adaptador a medias (`||` en lugar de `&&`): rojo
    `E-APP-079 fotos sin enviar de confirmadas con archivo y tipo permitido`.
  - Sin reencolar en el worker diario: rojo
    `E-APP-079 devueltas por foto reencolan las pendientes`.
- **Residuo MEDIDO (pruebas R1 y R2 del revisor independiente,
  `scratchpad/rev079/RevisorEapp079DesechableTest.kt`, desechables):** un
  teléfono que no corre la inversa durante más de 7 días (sin red,
  WorkManager diferido o el modo `v2_actual`, en el que la inversa no corre)
  **abandona una foto que todavía tiene archivo**: R1, 8 días sin inversa y
  luego drenar → la foto nunca viaja, I3-foto; R2, 31 días sin inversa y la
  poda se lleva la visita con la foto sin enviar, I3-foto. Control R3: con 6
  días se cobra. La alerta `visitas.conciliacion.fotos_abandonadas` solo
  aparece cuando la inversa vuelve a correr: mientras el teléfono no la
  corre, nadie se entera. Es el precio del tope; el dueño decide si lo
  acepta.
- **INFERIDO, anterior a este arreglo y fuera de su alcance:** una legada
  (`GUARDADO_EN_MICROSIP = 1`, `CONFIRMADA_EN` nulo) con una foto sin enviar
  que tiene archivo no entra al barrido (no está confirmada). La inversa la
  pregunta, el servidor la nombra y `confirmar` la RETIENE por la foto para
  siempre, sin reenviarla. Lo volvería MEDIDO un guion con una legada con
  foto (la simulación no las trae).
- **Correcciones del revisor (2026-10-18, compuerta "después"):**
  - Vuelve el guion "poda sin inversa en medio no borra legadas ni
    pendientes" (`avanzarYPodar(…, conInversa = false)`): con la mutación
    "la poda también borra legadas" se pone ROJO (y también las semillas).
  - Los dos verificadores apagan `bandejaEntera` en cada `devuelta`:
    resguardar otra vez exige una bandeja nueva. El historial R4 del revisor
    (bandeja vieja, confirmada, deuda, devuelta, resguardada) es historial
    malo en Go y Kotlin y sale I3; quitando el arreglo, los dos se ponen
    rojos.
  - El KDoc de `VisitImageDao.marcarSubida` vuelve a estar encima de su
    función.
- **Sin verificar:**
  - La carrera real en un teléfono. Medirla es contar en Room fotos con
    `SUBIDA_EN` nulo y archivo presente en visitas con `CONFIRMADA_EN`; la
    telemetría nueva da ese número por teléfono.
  - El servidor real reparando la foto en el reenvío está MEDIDO en la Tarea
    16 (E-VIS-004/E-VIS-027), no aquí.
  - Si la variante B (insertar las fotos en la misma transacción que la
    visita) hace innecesario el barrido; se reconsidera en P3 (nota en el
    spec, 2026-10-18).
- **Lo usa:** P1 Tareas 18, 19 y 21.


### E-APP-109 · Inventario diario de la agenda bajada: digest igual no pide nada; si difiere rescata por `by-ids` y borra solo de `visita_zona`, y una consulta fallida no borra nada

- **Nivel:** MEDIDO en JVM (Robolectric, Room en memoria, API falso con la semántica de `internal/visitas/app/sync.go`) · **Estado:** VIGENTE
- **Qué cambia** (msp-app-kt `feat/visitas-p2-t18`, sin commit por la pausa de hooks; base `feat/visitas-p2-telefono` `36c99c49`; plan visitas P2, Tarea 18; spec §5.4.4-4 y §4.6):
  - `VisitasZonaReconciler.reconciliar(zona, desde)`: poda `FECHA < desde`, compara el hash local con el digest, y si difiere pide `ids` (paginado por `after`), rescata los faltantes por `by-ids` en tandas de 100 y borra de `visita_zona` lo que el servidor ya no lista.
  - `VisitaZonaDao.rescatar(items)`: guarda sin tocar `visitas_sync_state` (el cursor solo sale de la respuesta del sync, E-VIS-070).
  - El `desde` es el mismo instante RFC3339 de la bajada (`VisitasZonaSyncManager.desdeDeLaVentana`), y `idsYUpdatedAt` lo compara como texto contra el `FECHA` RFC3339 UTC del servidor: el borde es el mismo que `FECHA >= desde` del servidor.
  - Corre bajo el candado de la bajada (`MUTEX_DEL_PROCESO`) y con su mismo interruptor (`config/visitas_compromisos.bajada`), desde `VisitsDailyReconcileWorker`, también en modo `v2_actual` (ese modo es del envío). Telemetría `visitas_inventario` con `visitas.inventario.{revisadas,rescatadas,borradas,fallido}`, solo conteos.
- **Paridad del hash con Go (MEDIDO, 2026-10-26, local):** `TestHashInventario_VectorDelTelefono` (msp-api `feat/visitas-p2-t18-api`) y `E-APP-109 el hash local es el del servidor` afirman el mismo valor `70e84806…7af4` para dos líneas dadas fuera de orden, y `e3b0c442…b855` para el conjunto vacío. Control positivo Go: cambiar el separador `|` por `;` en `HashInventario` da `4a163f8c…ae0a` y la prueba se pone roja.
- **Pruebas (MEDIDO, 2026-10-26, JVM local, `devlocalDebug`):** `VisitasZonaReconcilerTest` 11/0, `VisitaZonaDaoTest` 22/0 (2 nuevas), `VisitsDailyReconcileWorkerTest` 12/0 (4 nuevas), `TelemetriaDeVisitasTest` 13/0; las de T16 siguen verdes (`VisitasZonaSyncManagerTest` 21/0, `VisitasZonaSyncManagerFormaTest` 2/0, `VisitasSseSubscriberTest` 15/0). Conteos de `testcase` en los XML.
- **Rojo al revertir (MEDIDO, cada mutante restaurado y verificado por SHA-256):** borrar con una tanda de `by-ids` fallida → `consultaFallidaNoBorraNada`; rescatar con `aplicarPagina(…, null, null)` → `digestDistintoRescataFaltantes`; hash sin ordenar → `el hash local es el del servidor`; `desde` truncado a día → `loAnteriorALaVentanaSePodaSinPreguntar`; `v2_actual` cortando el inventario → `en modo v2_actual el inventario si corre`.
- **Lo que se acepta (LEÍDO, `sync_repo.go`/`predicado.go`):** el digest y los `ids` aplican la marca segura. Una fila que cambió en el último segundo no aparece en `ids`, se borra de `visita_zona` y el siguiente sync la vuelve a bajar porque su `UPDATED_AT` nuevo es mayor que el cursor. Es un hueco breve en la agenda, nunca una captura (`Visit` no se toca, I8).
- **Sin verificar:**
  - Contra el servidor real de dev (solo API falso en JVM). Lo vuelve MEDIDO: una corrida del worker contra `msp-api` dev con la bajada encendida, sembrando una fila en `visita_zona` que el servidor no tiene y quitando una que sí.
  - Que la marca segura del servidor y el inventario no oscilen en una zona con escrituras continuas (borrar y rebajar cada día). Se ve en `visitas.inventario.borradas` por teléfono.
- **Lo usa:** P2 Tareas 19, 22 y 24.

### E-APP-110 · `visitas_sync.cursor_stalled` compara cierre contra cierre entre corridas; arranque contra cierre da falso negativo con la firma de D1

- **Nivel:** MEDIDO en JVM · **Estado:** VIGENTE
- **Qué cambia:** `DetectorDeCursorAtorado` guarda en memoria del proceso (en `VisitasZonaSyncProvider`, porque el manager se arma por corrida) la posición en la que cerró la corrida anterior por zona; tres corridas seguidas cerrando en la misma posición con `aplicadas > 0` emiten `visitas_sync.cursor_stalled` = la racha (evento `visitas_sync`). `ResultadoSync.Ok` gana `cursor` y `afterId` de cierre (los mismos que quedaron guardados; lo cobra `elResultadoTraeLaPosicionDeCierre`).
- **Rojo al revertir (MEDIDO):** el detector que siempre "avanza" pone rojas 4 de 6 (`cursorStalledComparaCierreContraCierre` entre ellas).
- **Control positivo:** con cuatro corridas que cierran en `(X, v-9)` aplicando 500 filas, el detector alerta en la cuarta; la comparación defectuosa (arranque sin posición contra cierre) no alerta en ninguna (`cursorStalledComparaCierreContraCierre`). Al día (0 filas) no alerta.
- **Sin verificar:** en un teléfono real; la memoria se pierde al reiniciar el proceso (igual que `CobranzaSyncTelemetry`).
- **Lo usa:** P2 Tareas 22 y 24 (alertas §12).

---

#### Adenda 2026-10-18 (t19fix)

- Desde E-VIS-031/032 (0b351bf4) el tope de 7 días ya no decide: fotos_abandonadas pasa a fotos_sin_enviar_viejas (sólo alerta).
- 435fc409: la inversa no corre con VISITAS_USE_V2=false.
- 5b8f594d: la poda no borra una visita no resguardada con foto sin subir y archivo local. Cierra R2. R1 ya estaba cerrado.
- 0c007e66: máx. 10 visitas reabiertas por pasada, de la más vieja a la más nueva, nada mientras haya pagos o ventas por subir. MEDIDO en la sim 2026-10-18: 3 pasadas [10,10,5] para 25; 0 con dinero pendiente.
- INFERIDO: pagos/cobranza/visitas comparten OkHttp (V2ApiProvider.kt:27-31); el tope y la espera al dinero lo acotan.

### E-APP-104 · La derivación de compromisos del teléfono da lo mismo que `DerivarCompromisos` de Go: 52 casos compartidos y 1000 historiales generados, 0 discrepancias; la agenda local une `Visit` ∪ `visita_zona` (gana `Visit`) y cuenta la captura pendiente salvo la rechazada (P2 Tarea 17, I5)

- **Nivel:** MEDIDO (pruebas JVM en la Mac de desarrollo, 2026-10-20; sin aparato ni base) · **Estado:** VIGENTE
- **Qué** (msp-app-kt `feat/visitas-p2-t17` `a5e45d1e`, sobre `feat/visitas-p2-t15` `620e69ae`; msp-api `feat/visitas-p2-t17-api` `f6d6636`):
  - `core/common/.../visitas/domain/Compromisos.kt` copia los siete puntos de
    `internal/visitas/domain/derivar_compromisos.go`. Los 52 `.json` de
    `testdata/compromisos/` se copian byte a byte a
    `core/common/src/test/resources/compromisos/` con
    `scripts/casos-compromisos.sh copiar|verificar`; las dos copias tienen el
    mismo `VERSION` (`c87a07c6…`) y `diff -r` entre ellas sale vacío.
  - `app/.../core/visitas/agenda/AgendaLocal.kt` arma la entrada solo con
    lecturas ya existentes (`SaleDao.getAll`, `VisitDao.getVisitsByDate`,
    `VisitaZonaDao.deZona`, `PaymentDao.getAllPayments`). No escribe ninguna
    tabla.
  - Los ids de venta pasan por `SaleIdSpaces`: la cuenta usa
    `forSaleRow(SaleWithProductsEntity)`, una sobrecarga nueva que es la PK con
    la que `VisitFactory` llena `IMPTE_DOCTO_CC_ID`; el pago usa
    `forSalePayments(PaymentEntity)`. El hook encontró las lecturas crudas con
    `SaleIdSpacesCallSitesTest`, que se puso rojo con dos sitios de
    `AgendaLocal.kt`.
- **Medición de paridad:** `COMPROMISOS_GENERADOS=1 go test -race ./internal/visitas/domain/`
  escribe 1000 historiales con el resultado de Go en
  `testdata/compromisos-generados/` (sin versionar). Después,
  `MSP_API_DIR=<worktree api> ./gradlew :core:common:testDebugUnitTest --tests 'com.example.msp_app.core.common.visitas.domain.*'`
  da `generadosCoincidenConGo: 1000 historiales, 0 discrepancias`, con 124
  testcase, 0 fallas y 0 saltadas. Go con los mismos 52 casos:
  `TestCasosCompromisos_CadaCasoContraLaDerivacion_EVIS036` PASS.
- **Control positivo:** con un stub (derivación vacía) salen 101 fallas de
  124 en `:core:common` y 7 de 9 en `AgendaLocalTest`. Al quitar el desempate
  por id, también se pone roja `generadosCoincidenConGo`, así que la paridad
  sí detecta una divergencia.
- **Rojo al revertir (agenda):** si se invierte el orden de la unión, falla
  `unionGanaVisitAnteElMismoId`. Si se descartan los pagos
  `GUARDADO_EN_MICROSIP = false`, fallan `capturaLocalPendienteCierraLaPromesa`
  y otras 2. Si se ignora `DOCTO_CC_ID = -1`, falla `capturaRechazadaNoCierra`.
  En todos los casos se restauró la fuente y `git diff` quedó igual.
- **PIT** (`:core:common:pitestDebug -PpitCompromisos`, alcance
  `visitas.domain.*`): 105 mutantes, 95 muertos, 6 vivos y 4 sin cobertura.
  - Los 6 vivos son equivalentes: 3 son `Intrinsics.checkNotNull*` y 3 son
    ramas de nulo de `compareValues`, inlinado desde `compareByDescending`
    (líneas 350–356, fuera del archivo; `instante` no es nulable).
  - Los 4 sin cobertura son getters generados de la clase privada
    `CompromisoSinEstado` que nadie lee.
  - PIT se midió antes de un cambio que pidió detekt (`TooManyFunctions`):
    `esDe` e `inicioDeCita` pasaron a ser miembros de `PromesaCompromiso` y
    `CitaCompromiso`. La regla no cambió, y después del cambio los 52 casos y
    los 1000 generados se volvieron a correr.
- **Sin verificar:** no se probó en un aparato ni con Room real. La agenda
  todavía no tiene consumidor en la UI (Tarea 20).
- **Corrección del PIT (2026-10-26, C3 de la revisión de T17).** El párrafo
  de PIT de arriba se conserva, pero su explicación de los vivos era **falsa**
  y su medición no era del código entregado:
  - Se volvió a correr (`:core:common:pitestDebug -PpitCompromisos`, Mac de
    desarrollo, 2026-10-26, sin `MSP_API_DIR`) sobre el código de
    `feat/visitas-p2-t17` con los cambios de E-APP-112/113: **128 mutantes,
    116 muertos, 7 vivos y 5 sin cobertura** (`Compromisos.kt` 90/6/5,
    `MomentoDePago.kt` 23/1/0, `Comparisons.kt` 3/0/0).
  - Las ramas de nulo de `compareValues` **no** sobreviven: son los 3
    mutantes de `Comparisons.kt` y los tres mueren. Los 3 vivos de las líneas
    351, 354 y 357 (fuera del archivo) son de los `any { }` inlinados de
    `desenlaceCitaAnterior` (dos) y `hayPagoQueCierra` (uno). LEÍDO en el
    bytecode (`javap -c -l` de `CompromisosKt.class`): la línea 351 cubre un
    `instanceof Collection` y un `Collection.isEmpty`; en cada línea muere un
    mutante y sobrevive el otro. El que sobrevive es la negación del
    `instanceof`, que solo salta el atajo de la lista vacía y da el mismo
    resultado (equivalente, INFERIDO de la lectura; PIT no dice cuál es).
  - Los otros 4 vivos son `Intrinsics.checkNotNullExpressionValue`
    (`Compromisos.kt:90`, `:179`, `:180`; `MomentoDePago.kt:50`):
    equivalentes, el valor nunca es nulo.
  - Sin cobertura: 4 getters de la clase privada `CompromisoSinEstado` que
    nadie lee y `PromesaCompromiso.getVentaId` (`Compromisos.kt:78`; dentro de
    la clase se lee el campo).
  - El mutante que invierte **cumplir/reemplazar** en `desenlaceCitaAnterior`
    no es un operador de PIT y solo moría con los historiales generados
    (`MSP_API_DIR`): ahora lo mata un caso versionado (E-APP-113).
  - El juego pasó de 52 a **53** casos (`VERSION b00a673a…`).

### E-APP-105 · Empate de instante: gana el menor id en orden de BYTES UTF-8, como Go; `String.compareTo` de Kotlin (UTF-16) difiere

- **Nivel:** MEDIDO (JVM, 2026-10-20) · **Estado:** VIGENTE
- `compararIdsPorBytes` (`Compromisos.kt`) compara bytes UTF-8 sin signo, como
  `a.ID < b.ID` en Go. Cuando un id trae un carácter fuera del plano básico
  frente a uno de U+E000..U+FFFF, UTF-16 los ordena al revés.
- **Rojo al revertir:**
  - Sin `.thenComparator { compararIdsPorBytes }` fallan 4: el caso 021, las
    dos pruebas `… - E-APP-105` y `generadosCoincidenConGo`.
  - Con `a.compareTo(b)` en lugar de bytes falla
    `ids fuera del plano basico se ordenan por bytes como Go - E-APP-105`.
  - Los ids reales son UUID ASCII, donde los dos órdenes coinciden. La
    diferencia es defensiva, y la prueba la fija.

### E-APP-106 · El "hoy" de la agenda y el día civil de la visita se calculan en la zona del negocio, no en UTC (caso 022, visita a las 23:30 locales)

- **Nivel:** MEDIDO (JVM, 2026-10-20) · **Estado:** VIGENTE
- `hayPagoQueCierra` toma `x.instante.atZone(zona)`. `AgendaLocal.hoyDe` toma
  `ahora.atZone(zonaNegocio)` con `BUSINESS_ZONE`.
- **Rojo al revertir:**
  - Con `ZoneOffset.UTC` en `hayPagoQueCierra` fallan 4: el caso 022 en sus dos
    variantes, `visita a las 2330 locales … - E-APP-106` y
    `generadosCoincidenConGo`.
  - Con `ZoneOffset.UTC` en `hoyDe` falla `hoyALas2330LocalEsElDiaDelNegocio`.

### E-APP-112 · El pago de oficina llega por el sync como el instante de su medianoche local; la agenda del teléfono lo leía como pago a las 00:00 y no cerraba la promesa del mismo día que el servidor sí cierra (C1 de la revisión de T17)

- **Nivel:** MEDIDO (dev, 2026-10-26: base `mueblera-firebird` en solo lectura y API dev `msp-api-dev` con GET; JVM en la Mac) · **Estado:** VIGENTE
- **Formato real del sync** (`fecha` de `GET /v2/cobranza/sync/pagos/zona/{id}`):
  - Cadena LEÍDA: `MSP_RECOMPUTE_PAGO` (`migrations-firebird/000023_recompute_changelog.up.sql:100-109`) guarda en `MSP_PAGOS_VENTAS.FECHA` la de `MSP_PAGOS_RECIBIDOS` (por `DOCTO_CC_ID`) o, si no hay, `CAST(DOCTOS_CC.FECHA AS TIMESTAMP)` (medianoche). El sync la lee con `COALESCE(p.FECHA, CAST(dc.FECHA AS TIMESTAMP))` y `firebird.ScanUTCTime` (`internal/cobranza/infra/ventfb/pagos_repo.go:264`, `:555`) y la serializa con `.UTC().Format(time.RFC3339Nano)` (`internal/cobranza/infra/cobranzahttp/dto_pagos.go:133`).
  - MEDIDO: el pago de oficina IMPTE 14998988 (zona 21550, `FECHA` `2026-08-24 00:00:00`, sin fila en `MSP_PAGOS_RECIBIDOS`) llega como `"2026-08-24T06:00:00Z"` con `pago_recibido_id` nulo. Control positivo: el pago de la app 15082370 (`2026-10-08 23:34:25`) llega como `"2026-10-09T05:34:25Z"` con su `pago_recibido_id`.
  - En las dos zonas (14,074 filas del sync): 2,022 caen a medianoche local, todas sin `pago_recibido_id`; 0 traen fracción de segundo.
  - Con el horario de verano de antes de 2022 la medianoche es `…T05:00:00Z` (caso 004; la compuerta ANTES lo midió en el IMPTE 8304946, zona 21553).
- **El defecto (MEDIDO en JVM):** `AgendaLocal.pagoDe` solo trataba como pago sin hora la cadena de puro día; el pago de oficina quedaba como pago a las 00:00 y `hayPagoQueCierra` no cerraba la promesa de una visita del mismo día. El servidor (`visitasfb.pagoAplicadoDeFila`, `Instante = nil` sin `MSP_PAGOS_RECIBIDOS`) sí la cierra (DA-7, caso 023). Prueba roja antes del arreglo: `pago de oficina del sync cierra la promesa del mismo dia - E-APP-112` (AgendaLocalTest, 10 testcase, 1 falla).
- **Arreglo** (msp-app-kt `feat/visitas-p2-t17` `b1027d34`; cuando se escribió esta línea aún estaba sin commit por el alto del coordinador): `momentoDePago` (`core/common/.../visitas/domain/MomentoDePago.kt`) da pago sin hora a la fila del sync (id numérico, como lo deja `PagoDto.toEntity`), sin `pago_recibido_id` y exactamente a medianoche en la zona del negocio; `AgendaLocal.pagoDe` lo usa.
- **Caso compartido:** `testdata/fecha-pago-sync/` (5 casos, `VERSION 93828ee2…`; 001–003 son filas medidas en dev). Go (`internal/visitas/infra/visitasfb/fecha_pago_sync_test.go`) comprueba con la cadena real (`ScanUTCTime` + `RFC3339Nano`) que el servidor produce esa `fecha` y que `pagoAplicadoDeFila` la lee igual; una prueba de forma amarra las líneas de `dto_pagos.go` y `pagos_repo.go`. Kotlin (`MomentoDePagoCasosCompartidosTest`) comprueba que el teléfono la lee igual. `scripts/casos-compromisos.sh copiar|verificar` copia y verifica los dos juegos.
- **Rojo al revertir:**
  - Teléfono sin `momentoDePago` (código de `a5e45d1e`): falla la prueba de AgendaLocalTest (arriba).
  - `sinHora = false`: fallan 001 y 004 del juego compartido. Sin la condición de `pago_recibido_id`: falla 005. Sin la de fila del sync: falla `captura local a medianoche conserva su hora`.
  - Go: el caso 004 alterado a `T06:00:00Z` pone rojas la del caso y la de `VERSION`; `pagoAplicadoDeFila` dando instante al pago de oficina pone rojos 001 y 004.
  - En todos se restauró la fuente y se comprobó con `git diff`/`cmp`.
- **Diferencia que queda** (compuerta ANTES, P2 PARCIAL): un pago de la app ligado a `MSP_PAGOS_RECIBIDOS` solo por `DOCTO_CC_ID` (sin `pago_recibido_id`) y capturado justo a las 00:00:00 locales se lee en el teléfono como sin hora; y si en un pago de oficina el día de `MSP_PAGOS_VENTAS.FECHA` difiere de `DOCTOS_CC.FECHA`, el teléfono usa el primero y la agenda el segundo. En dev los dos son 0 (1,430,154 pagos de oficina, 348,033 capturas). **En producción no se midió**: el script de solo lectura está en `msp-gestion/visitas-desempeno/relevo6/p2-t17-medicion-prod.sql` y lo corre el dueño. Por la regla de §8, mientras no se mida, el cambio no se integra.
- **Sin verificar:** aparato y Room real; el tzdata del teléfono para fechas de 2022; producción.

### E-APP-113 · Un caso versionado mata al mutante que revisa "reemplazar" antes que "cumplir" en la cita (C2 de la revisión de T17)

- **Nivel:** MEDIDO (Go y JVM, 2026-10-26) · **Estado:** VIGENTE
- `testdata/compromisos/057-cita-cumplida-pese-a-promesa-intermedia.json` (msp-api `2079152`): cita el 14 a las 10:00, promesa intermedia el 13 y "no estaba" el 14 a las 11:00 locales → `cita_cumplida`. Es el primer caso con las dos condiciones de `desenlaceCitaAnterior` a la vez.
- **Rojo al revertir:** con los dos bucles de `desenlaceCitaAnterior` (Go) invertidos falla solo 057 en `TestCasosCompromisos_CadaCasoContraLaDerivacion_EVIS036`; con las dos ramas del `when` de `Compromisos.kt` invertidas fallan solo las dos variantes de 057 (106 testcase, 2 fallas), sin `MSP_API_DIR`. Antes de 057 ese mutante pasaba el juego versionado.
- Paridad: `generadosCoincidenConGo` con `MSP_API_DIR`: 1000 historiales, 0 discrepancias (138 testcase en `visitas.domain.*`, 0 fallas).

### Adenda a E-APP-104 · Qué hace la sobrecarga `SaleIdSpaces.forSaleRow(SaleWithProductsEntity)` y qué la prueba (2026-10-26, OJO dinero de la revisión de T17)

- **Qué hace** (LEÍDO, `app/.../features/sales/SaleIdSpaces.kt:166`): devuelve `DOCTO_CC_ACR_ID` de la fila de Room, la misma PK que las sobrecargas de `Sale` y `SaleWithProducts`. No escribe nada.
- **Consumidores** (grep de `forSaleRow` en `app/src/main` de `feat/visitas-p2-t17`, 2026-10-26): la sobrecarga de entidad la usa solo `RoomFuenteDeAgenda.cuentasDeZona` (`AgendaLocal.kt:54` en `b1027d34`; antes decía `:53`, la línea de `a5e45d1e`). Control positivo del grep: encuentra las otras 7 llamadas de las sobrecargas de dominio (`NewForgivenessDialog`, `SaleDetailsScreen`, `DestinosDeCobranza`).
- **Qué la prueba:** solo `SaleIdSpacesCallSitesTest.ningun call site pasa un id de venta crudo` (forma: obligó a usarla). **Ninguna prueba ejecuta la sobrecarga ni `RoomFuenteDeAgenda`**: `AgendaLocalTest` usa una fuente falsa. Queda como hueco para la re-revisión; este relevo no la amplió.
- **Hueco cerrado (2026-10-26, mismo día, a pedido del coordinador):** la frase anterior queda como estaba cuando se escribió. `AgendaLocalRoomTest` (msp-app-kt `b1027d34`) ejecuta `RoomFuenteDeAgenda` sobre Room en memoria, con una venta de PK 91027 y cargo 48213 y una visita con `IMPTE_DOCTO_CC_ID` igual a la PK. Da 2 testcase y 0 fallas. Con `forSaleRow(SaleWithProductsEntity)` devolviendo `DOCTO_CC_ID`, falla en las dos (2/2); se restauró y `git diff` quedó limpio. El código de producción no cambió.
- **Observación sin cambio:** `AgendaLocal` casa las cuentas por la PK y los pagos por el cargo (`forSalePayments`). Solo coinciden porque `VentaDto.toEntity` pone el mismo número en las dos columnas (`SaleIdSpaces.kt:79`, LEÍDO).
- **Invariante fijado (2026-10-26, cambio 1 de la compuerta DESPUÉS, `relevo6/despues-t17.md`).** La compuerta midió que si la PK y el cargo se separan, el pago desaparece para la agenda y la promesa pagada sale INCUMPLIDA. También midió que ninguna prueba lo detectaba: con el mutante de `VentaDto.toEntity` que pone `DOCTO_CC_ACR_ID = docto_cc_id + 1_000_000`, quedaban 120/0.
  - `SalesPkIgualACargoTest` (msp-app-kt) fija tres cosas:
    - `VentaDto.toEntity` deja la PK igual al cargo;
    - la ida y vuelta `toDomain().toEntity()` conserva las dos columnas;
    - por forma, en producción solo hay dos constructores de `SaleEntity` (`VentaDto.kt` y `SaleMappers.kt`) y ningún `UPDATE sales … SET` mueve `DOCTO_CC_ID` ni `DOCTO_CC_ACR_ID`. El barrido tiene control positivo: ve `VentaDto.kt` y los `SET SALDO_REST`.
  - MEDIDO (JVM, 2026-10-26), sobre `SalesPkIgualACargoTest`, `AgendaLocal*`, `SaleIdSpaces*`, `CobranzaSyncManagerTest` y `CobranzaReconcilerTest`:
    - sin mutante: 122 testcase y 0 fallas;
    - con el mismo mutante de la compuerta: 122 testcase y 2 fallas (las dos pruebas de comportamiento). Se restauró y `git diff` quedó limpio.

### E-APP-128 · `getAllPayments` devolvía `PAGO_RECIBIDO_ID` nulo y la agenda del teléfono leía un pago de la app capturado a las 00:00:00 como pago de oficina; cerraba la promesa en falso (hallazgo de la compuerta ANTES de T18, M1 y M2)

- **Nivel:** MEDIDO (JVM, Room real, 2026-10-27) · **Estado:** VIGENTE
- **Defecto:** la regla de E-APP-112 (id numérico + sin `pago_recibido_id` + medianoche local) dependía de una columna que `PaymentDao.getAllPayments` no proyectaba (`PaymentDao.kt:342`, LEÍDO). La compuerta ANTES de T18 lo midió (M1: crudo con uuid, `getAllPayments` nulo; M2: CUMPLIDA en falso).
- **Arreglo** (msp-app-kt `feat/visitas-p2-t17` `1e9dfa17`): `VisitDao.pagosParaLaAgenda` (solo SELECT, mismas columnas más `PAGO_RECIBIDO_ID`) y `RoomFuenteDeAgenda.pagos()` lo usa. `PaymentDao` no se toca: está vedado por la guardia y la lectura de la agenda no debe moverlo.
- **Prueba:** `AgendaLocalRoomTest` "pago de la app a medianoche no cierra la promesa - E-APP-128" (Room real; control: el mismo pago sin `pago_recibido_id` cierra). Rojo antes del arreglo: 6 testcase, 1 falla (solo esa). Verde después: 6/0. Con la columna quitada de la consulta (mutante) vuelve a fallar; se restauró.
- **Consumidores:** `RoomFuenteDeAgenda` (sin consumidor de producción hoy) y las pruebas; `getAllPayments` conserva sus otros usos sin cambio.
- **Sin verificar:** producción y aparato; el servidor sigue dando VIGENTE en este caso por LEÍDO (`agenda_repo.go:233-240`), no corrido con Firebird.

### Adenda a E-APP-125 · El abono no aplicado (`DOCTO_CC_ID = -2`) cumple la promesa en el teléfono (2026-10-27)

- La entrada completa de E-APP-125 (límite conocido: el servidor no ve el -2) está en `docs/evidencia-captura-r6` @512035b. Decisión del coordinador del 2026-10-27, siguiendo 4b del dueño: en el teléfono el -2 SÍ cumple la promesa.
- **Prueba** (msp-app-kt `1e9dfa17`): `AgendaLocalRoomTest` "abono no aplicado -2 cumple la promesa en el telefono - E-APP-125" (CUMPLIDA); control: `-1` no cumple. Tratar `< 0` como rechazado pone roja la del -2. Ya pasaba antes del cambio: fija la conducta.

## Conciliación de visitas de P2 T18c (registrado el 2026-10-27, relevo 7)

Ramas de origen: msp-api `feat/visitas-p2-t18c-api` (`ea8491b` E-VIS-116, `be5599e` juego Go) y msp-app-kt `feat/visitas-p2-t18-conciliacion` @74e6f9f4. Las mediciones son de la compuerta DESPUÉS de T18c (revisor independiente, `relevo6/despues-t18c.md`) y del borrador del autor (`relevo6/t18c/evidencia.md`). E-VIS-116 vive en `docs/evidencia/visitas.md` de la rama `feat/visitas-p2-t18c-api` (línea 3445 allí) y no se duplica aquí.

### E-APP-131 · La conciliación directa de la agenda solo lee dinero en el teléfono y no usa la bandeja

- **Nivel:** MEDIDO (grep con control positivo y JVM, Mac, 2026-10-27) · **Estado:** VIGENTE
- **Afirmación:** `ConciliacionDeAgenda` lee con `AgendaLocal` (SELECT) y manda (venta, visita, estado) a `v2/agenda-compromisos/conciliacion`. No tiene DAO propio. Si la llamada falla, devuelve `Fallida`, no escribe en Room y el worker no anota la corrida: reintenta la siguiente.
- **Barrido §6** sobre las líneas añadidas de `git diff -U0 7f841968 74e6f9f4 -- '*.kt' '*.kts'` (2,336 líneas): tablas de Firebird 0 (control: el mismo regex encuentra 84 archivos en `internal/cobranza` de msp-api); escrituras 0 (control: `VisitDao.kt` da 14); tablas de Room 3, todas revisadas (dos comentarios y un `savePayment` en `ConciliacionAgendaCasosCompartidosTest`, que corre sobre `RoomTestBase`; control: el commit `1e9dfa17` da 7). La única escritura nueva de producción es `RoomCompromisosEntregadosStore.devolverAPendiente` (LEÍDO), que reusa el UPDATE de `VisitDao.kt:382-389` y solo toca `Visit`.
- **Rojo al revertir** (MEDIDO por la compuerta DESPUÉS, restaurado con `git checkout`, `git status` limpio): la ruta del teléfono vuelve bajo `v2/visitas` (MJ2): `ConciliacionDeAgendaTest` 12 testcase, 1 falla. El worker anota la corrida aunque la conciliación falle (MJ4): `VisitsDailyReconcileWorkerTest` 22 testcase, 2 fallas. Base: 9 clases de `:app` con 0 fallas.
- **Límite conocido:** diferencias esperables entre teléfono y servidor (el -2 de E-APP-125, cuenta podada, visita recién capturada).
- **Sin verificar:** suite completa de `:app` (la corre el hook), Roborazzi, aparato y producción.

### E-APP-132 · La conciliación inversa devuelve a pendiente lo "por rellenar" y solo reporta lo "distinto"

- **Nivel:** MEDIDO (JVM, 2026-10-27) · **Estado:** VIGENTE
- **Afirmación:** POR_RELLENAR devuelve la visita a pendiente (`devolverAPendiente`, sobre `Visit`). DISTINTO solo se reporta y no se reenvía (decisión del dueño del 2026-10-27; el reenvío sería 422 `visita_compromiso_distinto`). Una tanda que falla no decide nada. No escribe en la bandeja.
- **Prueba:** `:core:common` `ReconcileCompromisosEntregadosUseCaseTest` 11 + `BrechaDeCompromisoTest` 8 = 19 testcase, 0 fallas. Rojo: el DISTINTO se reenvía (MJ3, `distintas++; rellenar += local.visitaId`): `ReconcileCompromisosEntregadosUseCaseTest` 11 testcase, 1 falla ("compromiso distinto solo se reporta y no se reenvia"); `BrechaDeCompromisoTest` 8/0. Restaurado.
- **Observación (no es dinero, sube la carga; LEÍDO/INFERIDO, no medida):** con un 403 persistente, o un servidor que responde 500 por agenda no configurada, el worker nunca anota la corrida y repite la inversa de P1 en cada apertura de la app. Lo volvería MEDIDO: una corrida del worker contra un servidor que devuelva 403 sostenido, contando las llamadas por apertura.
- **Riesgo indirecto (LEÍDO):** el POR_RELLENAR devuelto a pendiente se reenvía por el `POST /v2/visitas` normal, que sí está capturado en la bandeja. Si ese reenvío falla (por ejemplo un 422 de relleno sin efecto), deja una fila. Es el camino de P1, no una ruta nueva. No medido.

### E-APP-133 · Arnés Go↔JVM "cero diferencias" de la conciliación de la agenda

- **Nivel:** MEDIDO para que las **reglas** coinciden; LEÍDO para el alcance de los datos · **Estado:** VIGENTE, con límite
- **Afirmación:** el juego `conciliacion-agenda` (9 casos; diferencia esperada en 003, 005 y 006 como control positivo; cero en los otros 6) da el mismo resultado con código real en los dos lados. Go: `svc.AgendaDeZona` y `svc.ConciliarAgenda` con repositorios falsos. JVM: `AgendaLocal` sobre `RoomFuenteDeAgenda` con Room de verdad, más `ConciliacionDeAgenda`. Las 10 copias del juego son idénticas byte a byte (`cmp`) y llevan el mismo VERSION (`scripts/casos-compromisos.sh verificar`).
- **LÍMITE (E-APP-133):** las entradas "telefono" y "servidor" de cada caso están escritas **a mano y por separado**. Ninguna se deriva de la otra, ni pasa por el sync real (`toEntity`), ni por el repositorio Firebird. "Cero diferencias" prueba que las reglas coinciden, **no** que los datos lleguen iguales a cada lado. El servidor falso del JVM es una copia en Kotlin de `diferenciasAgenda`; los dos archivos lo declaran ("NO es una medición contra el servidor ni contra Firebird").
- **Rojo al revertir** (MEDIDO, 2026-10-27, restaurado): servidor ignora `Rechazado` (MG2) o la diferencia ignora el estado (MG3): casos Go 2 FAIL y 9 PASS (el autor midió `tel.VisitaID == srv.VisitaID` con 3 FAIL de 15). `DOCTO_CC_ID == -1` pasa a `< 0` (MJ1): corpus `ConciliacionAgendaCasosCompartidosTest` 2/1 falla, `AgendaLocalRoomTest` 6/1 falla, `AgendaLocalTest` 10/0 (no lo detecta; lo cubre el corpus). El -2 cumple la promesa en el teléfono y el servidor no lo ve: caso 003 con `limite_conocido: "E-APP-125"` (`AgendaLocal.kt:162`, `PaymentEntity.kt:67`).
- **Renumeración:** el juego usaba E-APP-130, tomado por P3 T14; pasó a E-APP-133.
- **Sin verificar:** el arnés contra Firebird, el sync real o un emulador; el montaje en el `provideRootHandler` real (la prueba usa una réplica, `server.go:262-264,375,421` solo LEÍDO); los 401/403 de la conciliación aparte; un reenvío de relleno 422 y su fila en la bandeja; producción (medianoche, E-COB-032, PK = cargo).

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

> **Registro (2026-10-19, compuerta T21, hallazgo B4):** este bloque se pasó
> tal cual del registro sin confirmar del checkout principal (escrito el
> 2026-10-16 por el autor de la rama `feat/diagnostico-envio`). En esta tarea
> **no se volvió a correr ninguna prueba**: lo verificado ahora, por `git`, es
> que existen los seis commits de msp-app-kt que cita (`125dd30c`, `aeaac94b`,
> `e96d1902`, `09af62ec`, `741f5845`, `eaa87e5c`; viven en
> `feat/diagnostico-envio` y en las ramas que la integran) y que las clases de
> prueba nombradas existen en esos commits. Los números de pruebas y los
> controles positivos son **medidos por el autor, no reproducidos**; para
> subirlos a MEDIDO por un tercero hace falta la compuerta independiente
> (antes y después) de CLAUDE.md §8, que E-APP-064 reconoce que falta.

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
---

### Adenda a E-APP-063 · `envio_fallido` manda una huella de la fila, no el UUID (2026-10-18, revisión de la Tarea 14 de visitas P1)

> La entrada E-APP-063 está arriba (`### E-APP-063 · envio_diagnostico (Room v34)…`);
> esta adenda la complementa.

- **Cambio (msp-app-kt `b4995f9a`, rama `feat/visitas-p1-t14`):** el evento de
  telemetría `envio_fallido` (`RegistradorDeEnvioDiagnostico.escribir`) llevaba
  `fila_id` con el UUID crudo del pago o de la visita. Ahora lleva
  `fila_huella` = **los primeros 12 caracteres hex de SHA-256 del id en
  minúsculas, codificado en UTF-8** (`huellaDeFila`). Decisión del
  coordinador, 2026-10-17 (opción b), informada al dueño.
- **Vector de prueba:** `6f1c2a3b-0000-4000-8000-00000000000a` →
  `2bc2aa3fac32` (también en mayúsculas: se pasa a minúsculas antes de
  hashear). Lo fija `RegistradorDeEnvioDiagnosticoTest` "E-APP-063 la huella es
  SHA-256 en minusculas truncado a 12 hex"; "E-APP-063 el evento nunca lleva el
  UUID crudo" se pone roja si el evento vuelve a llevar el id.
- **Cómo encuentra la oficina la fila:** con el `fila_huella` y el `tipo`
  (`pago`/`visita`) del evento, y el `userId` del sobre para acotar al
  cobrador, se toman los UUID candidatos del servidor (por ejemplo los de
  `MSP_PAGOS_RECIBIDOS` o `MSP_VISITAS` del cobrador en la ventana del evento)
  y se hashea cada uno con la misma función:

  ```sh
  printf '%s' "6f1c2a3b-0000-4000-8000-00000000000a" | tr 'A-F' 'a-f' | shasum -a 256 | cut -c1-12
  # 2bc2aa3fac32
  ```

  Una fila que el servidor nunca recibió no aparece entre los candidatos; para
  ella hace falta el teléfono (depurador remoto: `envio_diagnostico` guarda el
  id completo en Room).
- **Qué no es:** anonimización criptográfica. 12 hex son 48 bits y el espacio
  de UUID de un cobrador es chico: quien tenga los candidatos encuentra la
  fila. Evita que el id crudo salga del teléfono en el evento.
- **Consumidores revisados (2026-10-17):** grep de `fila_id` y `envio_fallido` en
  todas las ramas de msp-app-kt, msp-api, sistema-cobro-web y sys_msp_backend:
  solo el productor (`RegistradorDeEnvioDiagnostico.kt:95`, control positivo).
- **Pendiente:** hoy la huella solo se calcula en el teléfono. Si se calcula
  también en Go, hace falta un caso compartido Go↔Kotlin con este vector.

### E-APP-096 · Inicio avisa "N sin enviar · no cambies de teléfono" con lo que el teléfono aún no subió, y la guarda de Home se pone roja al quitar la llamada

- **Nivel:** MEDIDO (pruebas y mutantes, dev, JVM/Robolectric) · LEÍDO (consumidores
  y pendientes) · **Estado:** VIGENTE, con un pendiente de producto
- **Afirmación:** el aviso de Inicio suma visitas sin enviar
  (`GUARDADO_EN_MICROSIP = 0`), fotos sin subir, pagos y ventas locales sin
  subir; no se pinta con cero ni con negativos; una lectura que falla conserva
  lo último; tocarlo lleva al pie de pendientes (`animateScrollToItem` al
  último ítem). Solo agrega lecturas (dos `@Query` de observación nuevas; sin
  escrituras ni tablas de dinero tocadas).
- **Medido (2026-10-19, dev):**
  - msp-app-kt `8e76388a` (rama `feat/visitas-p1-aviso`): la prueba del aviso
    vive en `:feature:visitas` (`AvisoDePendientesLlevaAPendientesTest`, proceso
    de prueba propio; por qué no en `:app`, ver E-APP-111).
    `:feature:visitas:testDebugUnitTest` **376/0**; `:app:testDevlocalDebugUnitTest`
    **2098/0**.
  - Rojo al revertir: **4 mutantes del autor y 12 del revisor independiente**
    (adaptador sin pagos, sin ventas o cruzados; consulta de visitas sin
    `WHERE GUARDADO_EN_MICROSIP = 0`; fotos sin filtro; aviso en cero;
    negativos que restan; `animateScrollToItem(0)` y `(ultimo-1)`; fallo que
    borra el aviso; fallo mudo; área táctil chica): los 16 mueren. Control del
    filtro `*Pendientes*`: 21/0 en 6 clases sobre el código sin mutar.
  - Guarda de Home, msp-app-kt `5e59af8f` (`InicioPintaElAvisoDePendientesTest`):
    roja al quitar la llamada al aviso en `Home.kt`. Cierra el hueco que halló
    el revisor (ninguna prueba montaba `HomeScreen`). Ojo: `5e59af8f` está en
    `feat/visitas-envio-blindado` y no en `feat/visitas-p1-aviso`
    (`8e76388a`), y una prueba Compose en `:app` es del tipo que E-APP-111
    describe: su ubicación final está por decidir.
  - Revisor independiente: APTO CON CAMBIOS, ya aplicados. Cero escrituras: 0
    coincidencias de patrones de escritura y de tablas de dinero en las líneas
    `+` del diff (control positivo: 17 en `PaymentDao.kt`, 27 en
    `LocalSaleDao.kt`, 152 nombres de tabla en `PaymentDao.kt`).
  - Fuentes: `scratchpad/aviso-fix/revision.md`, `evidencia-propuesta.md`,
    `run.log`, `*-xml/`.
- **Consumidores (LEÍDO, `git grep` sobre `8e76388a`):** `observarSinEnviar`
  solo `RoomPendientesDelTelefonoAdapter`; `observarSinSubir` (fotos) el mismo
  adaptador más tres fakes de prueba; `irAPendientes` en `Home.kt` y la prueba.
- **Pendiente:** el pie al que lleva el toque solo muestra "VISITAS SIN ENVIAR"
  y "PAGOS SIN ENVIAR" (`HomeFooterSection.kt`): no muestra ventas ni fotos, así
  que con "1 sin enviar" que sea una venta el cobrador ve 0 y 0. Tampoco se
  cuenta `pago_imagenes`. Sin medir en aparato ni con Roborazzi en modo
  comparación; `:core:database` no se corrió con mutantes de los DAO.

### E-APP-111 · En :app, una prueba Compose más en el mismo proceso deja a las de `navigation.*` en AppNotIdle (depende del orden y de la mezcla, no del código de producción)

- **Nivel:** MEDIDO (el síntoma y su causa necesaria) · INFERIDO (el mecanismo) · **Estado:** ABIERTA (defecto latente de la suite, no de la app)
- **Afirmación:** `:app:testDevlocalDebugUnitTest` corre todas las clases en un
  mismo proceso. Agregar una prueba Compose de Robolectric
  (`features.home.screens.AvisoDePendientesEnInicioTest`, un `LazyColumn` con
  el aviso y `animateScrollToItem`, sin Hilt ni navegación) hace que pruebas
  de `navigation.*` que corren DESPUÉS fallen con
  `androidx.test.espresso.AppNotIdleException: Compose did not get idle after
  ~10,000,000 attempts in 60 SECONDS`. Las que fallan no son siempre las
  mismas: `CadaPantallaDeCobranzaRespetaLaBarraDeEstadoTest` (5),
  `ElMenuSeAbreDesdeLaBarraTest` (5), `ElToggleDeLaListaCambiaElTemaDeLaAppTest`
  (4), `LaHamburguesaDeClientesAbreElMenuLateralTest` (1) y, en otra corrida,
  `CadaDestinoDeCobranzaSeMontaTest` (1). Cada una se lleva 60 s por caso (la
  suite pasa de ~8 min a ~18 min).
- **Medido (aviso-diag, 2026-10-19, dev, worktree `msp-app-kt-diag-aviso`, base `37db01f4`):**
  - Base sin parche: 2098 testcase / 0 fallas (la corrida de las 11:40 dio 1
    falla ajena en `ProductDetailsViewModelTest`; la de las 12:42 sin la prueba
    nueva dio 2098/0).
  - Con el parche de E-APP-096 completo: 2099 / 15 (las cuatro clases de arriba).
  - Con el parche y SIN `AvisoDePendientesEnInicioTest`: 2098 / 0 → la prueba
    es causa necesaria; el código de producción del parche no.
  - Filtro de sólo dos clases (`AvisoDePendientesEnInicioTest` +
    `ElMenuSeAbreDesdeLaBarraTest`): 6/0, también sin el toque y sin
    `qualifiers` → la pareja sola NO lo reproduce.
  - `core.* data.* di.* features.* integration.*` + la prueba nueva +
    `LaHamburguesaDeClientes…`: 1692/0. El mismo conjunto + `navigation.*`
    completo: 1797/15 → hace falta la mezcla con otras clases de
    `navigation.*` (en el orden medido, `AdopcionDelMenuLateralTest`,
    `CadaDestinoDeCobranzaSeMontaTest` y `CadaPantallaConTemaAnimaElCambioTest`
    corren entre la prueba nueva y la primera que falla).
  - Variantes de la prueba en ese conjunto: sin el toque (`v1-sintoque`)
    1797/15; sin `qualifiers` (`v2-sinqualifiers`) 1797/16. Ninguna lo quita.
  - Logs: `scratchpad/aviso-diag.log`, `aviso-diag-bisect.log`,
    `aviso-diag-bisect3.log`, `aviso-diag-*-xml/`, órdenes en
    `aviso-diag-orden-{base,parche,autor}.txt`.
- **Medido (aviso-fix, 2026-10-19, dev, worktree `msp-app-kt-vis-p1-aviso`):**
  la misma prueba movida a `:feature:visitas`
  (`AvisoDePendientesLlevaAPendientesTest`, proceso de prueba propio) y
  `:app` sin ella (commit `8e76388a`, rama `feat/visitas-p1-aviso`):
  `:feature:visitas:testDebugUnitTest` 376/0 (la prueba movida corre y pasa,
  1.4 s); `testDevlocalDebugUnitTest` (:app) 2098/0 en 240 s, y 2098/0 otra
  vez en el pre-commit. Logs: `scratchpad/aviso-fix/run.log`, `*-xml/`.
  Esto confirma que sacar la prueba del proceso de :app quita el síntoma;
  no dice nada del mecanismo.
- **Control positivo:** la falla aparece con la prueba y desaparece al
  quitarla, con todo lo demás igual (2099/15 → 2098/0).
- **Inferido (sin medir):** algo que la prueba deja en el proceso —el reloj
  de Compose / el `Choreographer` de Robolectric en modo `PAUSED`, un
  `Recomposer` o una animación de `animateScrollToItem` que no termina, o un
  estado estático de `MspTheme`/`ComposeRule`— impide que las pruebas
  siguientes que montan la navegación completa lleguen a idle. Lo volvería
  MEDIDO: un volcado de hilos (`jstack`) durante un AppNotIdle, o correr la
  mezcla con la variante trivial (`aviso-diag-x3-trivial.kt`: una prueba
  Compose sin aviso ni scroll) y ver si también falla.
- **Sin verificar:** las variantes `x1-textoplano`, `x2-solocomponente` y
  `x3-trivial` se prepararon pero NO se corrieron (no hay
  `aviso-diag-bisect4.log`); no se sabe si cualquier prueba Compose nueva en
  :app dispara lo mismo ni qué clase de `navigation.*` es la necesaria; no se
  probó `forkEvery` ni aislar `navigation.*` en su propio proceso. Riesgo
  abierto: la próxima prueba Compose que se agregue a :app puede volver a
  tumbar la suite (y el pre-commit) sin que el código esté mal.

### E-APP-129 · La ubicación que el teléfono obtiene después de subir una visita en 0,0 llega al servidor

- **Nivel:** MEDIDO en JVM/Robolectric (ver conteos en el commit de msp-app-kt) · **Fecha:** 2026-10-27 · **Estado:** ABIERTA hasta desplegar API y app
- **Problema:** desde E-APP-127 la visita se encola en 0,0 y la ubicación se parcha después solo en Room (`VisitDao.updateLocation`); si el envío ya salió, el servidor se quedaba en 0,0 y el mapa de desempeño de la oficina no la veía.
- **Medido en el servidor (E-VIS-113):** reenviar el mismo UUID con otra ubicación devuelve 201 con la fila original, sin actualizar: el reenvío idempotente no sirve. Se añadió `PATCH /v2/visitas/{id}/ubicacion` (E-VIS-114).
- **Arreglo** (msp-app-kt `fix/captura-visita-ubicacion`): `anotarUbicacion` encola `UbicacionTardiaDeVisitaWorker` por visita (único por id, con red); el worker lee la fila de Room y, solo si LAT/LNG no son 0,0, manda el PATCH. 404 reintenta hasta 8 veces y suelta (el envío sale con la ubicación de Room); 422/4xx sueltan; red/5xx/429/401/403 reintentan. `PendingVisitsWorker` también lo pide cuando una visita salió en 0,0 (carrera: la ubicación llegó mientras viajaba). No toca `GUARDADO_EN_MICROSIP`, `sales` ni el marcador; sin ubicación no se manda nada.
- **Sin verificar:** emulador/teléfono real y red real; el despliegue del PATCH (la app contra un servidor sin la ruta recibe 404/405: el 404 reintenta 8 veces y suelta, el 405 se suelta).

---

## Captura nunca se pierde (relevo 6, asentado el 2026-10-27)

Entradas E-APP-084..095, 108, 117..119 y 125..127, asentadas desde los borradores y reportes del relevo 6 (`msp-gestion/visitas-desempeno/relevo6/`, fuera de git) sin añadir nada que no estuviera medido. Cada una dice si el cambio está **commiteado** (rama y hash de msp-app-kt) o es **parche sin commit**. Verificado el 2026-10-27 que ninguno de estos IDs tenía entrada: `git grep` sobre las 160 refs locales y remotas y los stashes de msp-api = 0; control positivo E-APP-048 en 112 refs. E-APP-125 no estaba redactada por otro agente en `feat/visitas-p2-t17-api`.

Fuentes: compuerta DESPUÉS independiente `despues-captura.md` y `despues-captura-arreglos.md` (084..091, 117..119, 126, 127), `fix-e083.md` (092), `captura-d4.md` y `despues-d4.md` (093), `captura-d5-d9b.md` y `despues-d5d9b.md` (094, 108), `despues-telem.md` (095). Salvo que se diga otra cosa, todo es JVM/Robolectric en la Mac del dueño, con conteos `testcase` de los XML; **ninguna afirmación de esta sección se midió en aparato ni en emulador**.

### E-APP-084 · El marcador `capturas_en_curso` y `escribirSinCancelar`: lo capturado queda escrito como primera operación, y la escritura de dinero o estado es UNA transacción que la salida de la pantalla no corta

- **Nivel:** MEDIDO (JVM/Robolectric con Room real; sin aparato) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde` (`c5e5f2a5`, `b4fd0d2e`); la renumeración a Room 37 (parche P1, en `fix/captura-despues`) es **parche sin commit**: `AppDatabase.kt` está vedado por la guardia y falta el `@permitir` del dueño.
- **Afirmación (corregida el 2026-10-27):** un abono o una garantía dejan una fila CAPTURADA en `capturas_en_curso` como PRIMERA operación tras el toque, dentro de `NonCancellable`. Para la visita esto **era falso** hasta `fix/captura-despues` (E-APP-126/127): la medición MB de la compuerta DESPUÉS (2026-10-27, `relevo6/despues-captura-arreglos.md` §3) muestra que antes del marcador se esperaba la ubicación, y que en alcance CLIENTE no se escribía marcador nunca. Cancelada en esa espera, la visita se perdía con 0 visitas, 0 marcadores y aviso 0. Con E-APP-126 y E-APP-127, la visita escribe el marcador antes de esperar a nadie en los dos alcances, y la ubicación va después de escribir. La escritura de dinero o estado es UNA transacción que pasa el marcador a ESCRITA en el mismo commit. `escribirSinCancelar` y `sinCancelar` devuelven el resultado si el bloque terminó aunque la cancelación llegue tarde (patrón E-APP-078) y relanzan la misma instancia si no terminó.
- **Leído:** `core/database/.../EscribirSinCancelar.kt` (las dos funciones), `dao/captura/CapturaEnCursoDao.kt`, `entities/CapturaEnCursoEntity.kt`, `migrations/Migration36to37.kt` (antes `Migration35to36.kt`).
- **Medido (gate, 2026-10-26, worktree desechable @98b6f26e):** los mutantes X1 (sin `terminado` en `escribirSinCancelar`), X3 (`marcarCerrada` sin condición), X4 (migración fuera del builder), A1 (marcador después de esperar al cobrador), A2/A2b (sin `pagosConUuid` / sin idempotencia) y P3 (reanudar sin el UUID del marcador) ponen en rojo sus pruebas. **X1b** (sin `terminado` en `sinCancelar`) sobrevivía.
- **Medido (autor-arreglos):** X1b muere con `EscribirSinCancelarTest :: E-APP-084 sinCancelar con una transaccion adentro devuelve su resultado aunque la cancelacion llegue tarde`. La guarda sólo se ejerce cuando el bloque deja un job hijo que termina después que el bloque (el `runBlocking` de `withTransaction` de Room 2.6.1): entonces `withContext` reanuda de forma cancelable y lanza con todo escrito. MEDIDO 2026-10-26: base 22/0 en las clases de `:core:database`; con X1b, 22/1.
- **Medido (autor-arreglos), Room 37:** `Migration36to37Test` (3 casos: crea vacía y el pago queda idéntico; registrada en `buildDatabase`; sobre una base que ya tenía `capturas_en_curso` conserva sus marcadores), `MigracionDesde27y28HastaV37Test` (v27, v28, v29, v33, v34, v35 y v36 llegan exactamente a v37 con todas las tablas intactas), `SchemaIntegrityTest` (37). MEDIDO 2026-10-26: `:core:database` completo, 282/0, y 283/0 con VENTA_LOCAL. P1a (la 36→37 fuera del builder) da 22/8 y P1b (sin `IF NOT EXISTS`) da 22/1.
- **Composición con P2 (INFERIDO, se vuelve MEDIDO al integrar):** la 36 de esta rama es vacía y está reservada para P2; la 36→37 sólo hace `CREATE TABLE/INDEX IF NOT EXISTS` sobre `capturas_en_curso`, que P2 no toca. Al integrar se toma la 35→36 y el `36.json` de P2 tal cual y se regenera el `37.json`. Lo vuelve MEDIDO: correr `MigracionDesde27y28HastaV37Test` y `SchemaIntegrityTest` sobre la rama integrada.
- **Sin medir:** aparato; Q5 (cobrador en sesión sin red tras la muerte del proceso) y Q8 (Atrás inmediato frente a `UNDISPATCHED`) en emulador; D14-1/3.
- **Se volvería falsa si:** alguna escritura de dinero o estado de abono, visita o garantía sale de la transacción con el marcador, o si el marcador deja de ser la primera operación tras el toque.

### E-APP-085 · El abono lleva la hora de captura aunque se guarde horas después (decisión 1 del dueño, opción A)

- **Nivel:** MEDIDO (JVM) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde`, commit `b4fd0d2e`.
- **Afirmación:** `FECHA_HORA_PAGO` es la hora del toque en `confirmar()`, o la guardada en el marcador, aunque el abono se guarde horas después desde "Abono de $X sin guardar".
- **Medido (gate):** el mutante A3 (fecha = `clock.now()`) da 146/2 rojo; P1 ("Guardar" con `clock.now()`) da 34/1 rojo.
- **Sin medir (INFERIDO, D14-7):** que el servidor acepte una `fecha_hora_pago` de horas o días antes. Lo vuelve MEDIDO: un POST en dev con la fecha del día anterior.
- **Se volvería falsa si:** la fecha del pago vuelve a leerse del reloj al escribir.

### E-APP-086 · Las fotos del abono van después del commit y se recuperan del marcador (decisión 2 del dueño)

- **Nivel:** MEDIDO (JVM) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde`, commit `b4fd0d2e`; la prueba del barrido real (mata A6) está en `fix/captura-despues`, commit `60ebe7d2`.
- **Afirmación:** un fallo al insertar `pago_imagenes` no deshace ni impide el abono. El marcador queda ESCRITA hasta que las fotos del resumen están en `pago_imagenes`; la reentrada repone sólo las que faltan. El barrido de comprobantes no borra los archivos que cita un marcador abierto.
- **Medido (gate):** A4 (fotos dentro de la transacción) 146/2 rojo; A5 (reponer reescribe todas) 146/1; A7 (cerrar sin exigir fotos) 146/1. **A6** (barrido sin `rutasCitadas`) sobrevivía: la prueba sólo llamaba a `archivosCitadosPorMarcadores`.
- **Medido (autor-arreglos):** A6 muere con `ComprobantesDeAbonoAdapterTest :: E-APP-086 el barrido real no borra el archivo que cita un abono sin guardar`, que arma el adaptador por `PagosPortsModule.provideComprobantesPort` (el cableado de producción) y tiene control positivo (un comprobante viejo que nadie cita sí se barre). MEDIDO 2026-10-26: clases de `:app`, base 22/0; con A6, 22/1.
- **Leído:** `PendingPaymentsWorker.markUploaded` marca `SUBIDA_EN` antes de borrar el archivo (sin cambio).
- **Se volvería falsa si:** `pago_imagenes` vuelve a la transacción del abono o el barrido deja de sumar las rutas citadas.

### E-APP-087 · La visita en varias cuentas se guarda todo o nada (decisión 3 del dueño)

- **Nivel:** MEDIDO (JVM) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde`, commit `98b6f26e`.
- **Afirmación:** las N cuentas se escriben en UNA `escribirSinCancelar` con marcador VISITA. Un fallo en la cuenta 2 deja 0 visitas y ningún `ESTADO_COBRANZA` movido; un reintento con la misma semilla ya escrita no vuelve a fijar `ESTADO_COBRANZA` (PAGADO sigue PAGADO).
- **Medido (gate):** A8 (reescribe sobre ESCRITA) 146/1 rojo; A8b (una por una) 146/10.
- **Corregido en `fix/captura-despues` (punto 0):** la prueba `TelemetriaQueLanzaNoTumbaLaVisitaTest :: E-VIS-074 caso de uso parcial…` fijaba el "parcial k de N" que esta afirmación eliminó (la punta daba `:feature:visitas` 423/1). Se sustituyó por dos casos que conservan lo que protegía: con varias cuentas el fallo se contesta sin parcial, y la cancelación sale intacta aunque la telemetría lance (con control positivo `lanzadas >= 1`). MEDIDO 2026-10-26: `:feature:visitas` completo, 424/0.
- **Residuo dicho:** una cancelación que nace dentro del post-commit (encolado) se propaga y la telemetría dice 0 escritas aunque las N estén en la base; el reintento es seguro por el marcador.
- **Hallazgo abierto (LEÍDO, `RegistroDeVisitaAdapter.registrar` y `RegistrarVisita.registrarConAvance`):** la visita de alcance CLIENTE ("no estaba", "cita") va por `registrar`, que **no escribe marcador**. Si la pantalla se cierra mientras espera al cobrador, esa visita se pierde sin aviso, igual que antes de Captura. Resuelto por E-APP-126.
- **Se volvería falsa si:** las N cuentas vuelven a escribirse en llamadas separadas.

### E-APP-088 · Ante un error HTTP el envío se reconcilia por UUID comparando sólo el cliente; sin prueba nada se da por enviado (decisión 4 del dueño)

- **Nivel:** MEDIDO (JVM, MockWebServer o API falsa; sin servidor real) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde`, commit `cec696a0`.
- **Afirmación:** ante una `HttpException` se hace GET por UUID. Si existe, llegó (aunque la oficina lo haya editado). Si el cliente es otro, NO llegó: discrepancia `contenido_no_coincide` y sin reenvío. Pagos con 4xx, `X-Intent-Captured` y GET 404: pendiente con discrepancia `no_existe_en_servidor` (antes `markDone`). GET indeterminado: retry. `DOCTO_CC_ID > 0` sigue contando como prueba. Ventas con otro cliente: PERMANENT `contenido_no_coincide` con "Un envío no coincide con la oficina".
- **Medido (gate):** A9, A10, A11, A12 rojos (146/1, 146/4, 146/2, 146/1).
- **Leído (servidor):** `dto_pago_recibido.go:20` trae `cliente_id`; `venthttp/dto.go` `VentaDTO.Cliente.cliente_id` (omitempty).
- **Sin medir:** el comportamiento ante una DISCREPANCIA cuando el sync colapsa el pago (`mergePagos`, gemelo); 403 `user_inactive` con custodia (probable reintento eterno). D9b (parseo de `code`) no está aquí (E-APP-108).
- **Se volvería falsa si:** un 4xx con custodia vuelve a soltar el pago sin GET 200, o se compara algo más que el cliente.

### E-APP-089 · Textos aprobados por el dueño (decisión 5)

- **Nivel:** MEDIDO (JVM) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde`, commit `b4fd0d2e` ("Un envío no coincide con la oficina" para pagos y condonaciones en E-APP-118).
- **Afirmación:** "Abono de $X sin guardar" + "Guardar"; "Abono registrado" + "Ver ticket" / "Capturar otro"; "N capturas sin terminar"; "Un envío no coincide con la oficina".
- **Medido (gate):** P2 (texto "Capturar otro.") 34/1 rojo.
- **Pendiente:** "Esta venta ya se guardó" + "Ver venta" va con D5 (E-APP-094). "1 captura sin terminar" va en singular (ajuste gramatical; conviene decírselo al dueño).

### E-APP-090 · No hay botón ni ruta que descarte una captura (D15 v1)

- **Nivel:** MEDIDO (JVM) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde`, commit `b4fd0d2e`.
- **Afirmación:** el único `DELETE` de `capturas_en_curso` borra CERRADA, sin discrepancia y vieja; ninguna ruta borra una CAPTURADA ni una con discrepancia. Con una CAPTURADA la pantalla del abono sólo ofrece "Guardar".
- **Medido (gate):** X2 (barrido borra todo) 15/1 rojo; P4 (teclado abierto con `sinGuardar`) 34/1.
- **Abierto (decide el dueño, punto 4 de la compuerta):** un abono CAPTURADA que el tercer cinturón bloquea (saldo menor) o cuya venta ya no está queda CAPTURADA para siempre y bloquea la venta (M1/M3 del gate). No hay salida que no borre.
- **Se volvería falsa si:** aparece un `DELETE` o una transición que saque de CAPTURADA sin escribir.

### E-APP-091 · La garantía y sus imágenes van en UNA transacción con su marcador (no es dinero)

- **Nivel:** MEDIDO (JVM) · **Estado:** IMPLEMENTADO en `feat/captura-nunca-se-pierde`, commit `98b6f26e`.
- **Afirmación:** garantía e imágenes en una transacción con marcador GARANTIA; nunca una garantía sin imágenes por una escritura a medias; el reintento con el mismo `EXTERNAL_ID` (de `SavedStateHandle`) no crea otra.
- **Medido (gate):** A13 (sin idempotencia) 146/1 rojo; A14 (sin transacción) 146/2.
- **Sin revisar:** si `onSuccess` siempre sale de la pantalla (una segunda garantía en la misma instancia del ViewModel reutilizaría el `externalId`).

### E-APP-092 · El abono que el servidor rechaza por saldo (422 `pago_saldo_insuficiente`) queda "no se aplicó" (-2): visible, contado aparte, conservado con su venta y fuera de los totales

- **Nivel:** MEDIDO (JVM/Robolectric con Room real; sin aparato) · **Estado:** VIGENTE en msp-app-kt `fix/captura-e-app-083`, **parche sin commit** (base `5d601d02`; árboles `741354bf` parches 1 a 5, `b78395c9` con el delta 06-v2, `7c0f459e` con el delta 08). Los commits de la app están pausados y la guardia veda 11 archivos: falta el `@permitir` del dueño.
- **Decisiones del dueño:** opción B (2026-10-19 20:41Z): se registra en el teléfono, nunca se aplica en Microsip, queda en la bandeja para la oficina. Puntos 4a y 4b (2026-10-26, vía coordinador): la venta se conserva aunque cambie la zona; el -2 no suma en los totales y se muestra aparte.
- **Las reglas del delta 06-v2 y del 08 NO son decisión literal del dueño**: son consecuencias que dedujo el coordinador de 4a y 4b (cargo cancelado conserva la venta; la cuenta con un -2 va a "Pagados"; el -2 no entra en sugeridos, ritmo, línea base ni puntos). Quedan para confirmar.
- **Antes se citaba como E-APP-083.** Los commits `7954b396`, `3dd2bb13`, `70408129` y `5d601d02` dicen E-APP-083 en su mensaje; se leen como E-APP-092. E-APP-083 es la carrera.
- **Mecanismo (LEÍDO):** `PendingPaymentsWorker.resolverAbonoRechazadoPorSaldo`. Ante 422 con `code=pago_saldo_insuficiente` en `errors[].message` pregunta `GET /v2/cobranza/pagos/{id}`: 200 -> enviado; 404 `problem+json` con `pago_no_encontrado` y `X-Intent-Captured` -> `AbonosNoAplicadosDao.marcarAbonoNoAplicadoPorSaldo` (`DOCTO_CC_ID=-2`, `GUARDADO=1`) y refresco del saldo; cualquier otra cosa -> reintento sin rótulo (`existenciaSegunElApi`).
- **Medido:**
  - Servidor, 2026-10-19, dev (med083): 422 con el cuerpo y `X-Intent-Captured`. El documento original (`e-app-083/medicion.md`) se perdió con el scratchpad; queda LEÍDO a través de la revisión `rev-e083d` (2026-10-20). Sin re-medir.
  - Servidor, 2026-10-26, msp-api `ab6a19d`, httptest sobre `MountReadRouter` (compuerta ANTES del relevo 6): `GET /pagos/{uuid}` inexistente -> 404 `application/problem+json` con `pago_no_encontrado`; ruta inexistente -> 404 `text/plain`.
  - Teléfono, 2026-10-26, Mac, JVM/Robolectric: `AbonoNoAplicadoPorSaldoEAPP092Test` 12/0. **Mutante A2** (quitar `delApi &&`): 1 de 12 en rojo, justo la prueba nueva `404 que nombra pago_no_encontrado sin problem+json…`. Control positivo: la prueba con `problem+json` sigue verde con el mutante.
  - **4a**, `CambioDeZonaConservaLaVentaDelNoAplicadoEAPP092Test` 1/0 (21->22 conserva la venta, otra sin -2 se borra como control, una segunda sync en 22 no repite la limpieza). Rojo al revertir DAO y merge: 1/1; al revertir sólo `countByZonaIdNot`: 1/1.
  - **4b**, `TotalesSinElAbonoNoAplicadoEAPP092Test` 5/0, `ElNoAplicadoNoSumaEnElReporteEAPP092Test` 3/0, `ElNoAplicadoNoSumaEnElHistorialEAPP092Test` 2/0. Rojo al revertir los totales: 5/5, 2/3 (la que sigue verde es la que exige que el -2 se siga LISTANDO) y 2/2.
  - **Delta 06-v2** (2026-10-26): `:app` lote 117/0, `:feature:pagos` 1149/0; ktlint y detekt rc=0. Rojo al revertir cada regla por separado: cargo cancelado 1/2; paso a PAGO 1/4; el -2 vuelve al deriver 1/4; sugeridos VM 1/4 y legado 1/2.
  - **Delta 08** (2026-10-26): `:app` lote 54/0, `:feature:pagos` 1150/0, `:feature:ubicacion` 54/0, `:core:database` 265/0. Rojo al revertir cada filtro: línea base 1/3, puntos de la ruta 1/3, mapa del día 1/3, ritmo 1/1.
- **Consumidores que NO suman el -2 (LEÍDO + medido por las pruebas de arriba):** reporte (`ReportAggregator`), meta de la semana (`CollectionReportMetaBuilder`), meta sugerida (`RoomHistoricalTotalsAdapter`), cobertura (`SaleDao.getCobranzaRows`), porcentaje del inicio (`PaymentDao.getAdjustedPaymentPercentage` y reactiva), mapa del cliente (`getPuntosDelCliente`), inicio legado y mapa del día (`PaymentsViewModel`), historial (`RielDePagos`), bitácora (`GruposDeContactos`); y por los deltas: abono del periodo y montos sugeridos (`abonosPreviosDelCliente`, `getSuggestedAmountsBySaleId`), `RitmoDePagos.de`, línea base (`getCollectedAmounts`), `getPuntosDeLaRuta` y `getAllLocations`.
- **Sigue incluyéndolo (decisión pendiente):** `overdue_payments_view` (atrasos): es `@DatabaseView` de Room (`PaymentEntity.kt:155`, esquemas 27 a 29, migraciones 21->22 y 22->23); cambiarla exige una migración. Los demás consumidores de la lista anterior (`AbonoHabitual`, `CuotaDeLaVenta`, `countPagosDesde`, atenuación `dayGroups`) no se re-verificaron en los deltas: siguen LEÍDOS.
- **Borradores de `sales` (enumerados con grep `deleteAll(|replaceAll(|deleteByDoctoCcIds?(|deleteSaldadasFueraDeVentana(` en `*/src/main/*`; control positivo: encuentra los cuatro DAO conocidos y sus 7 llamadas):** cambio de zona (conserva, 4a), poda semanal, rama saldada del merge y fantasmas del reconciliador (ya conservaban), cargo cancelado (conserva con el delta 06-v2; los pagos confirmados se van), `replaceAll` de inicio de semana (reescribe las mismas filas), `saveAll` (sin llamadores).
- **Límite conocido:** E-APP-125 (el servidor no ve el -2).
- **Sin medir:** aparato real; producción (el 404 detrás del túnel real; cuántos -2 hay); las pantallas finales (sólo consultas, agregadores y estados del ViewModel); el árbol de `entrega/1-r6` con la lista de 3 columnas (por lectura PAGO va a PAGADOS; habrá conflicto con `EstadoDelPeriodo` al integrar); el rojo independiente de la rama "semana agrupada" del ViewModel; la espera de 30 s de E-APP-083 que nunca se agote en campo (SUPUESTO).
- **Se volvería falsa si:** el worker suelta el abono sin el GET 404 `problem+json`, algún borrador de `sales` deja de excluir la venta con -2, o un consumidor de la lista vuelve a sumar filas con `DOCTO_CC_ID = -2`.

### E-APP-093 · Condonación cancelada tras el commit: escrita, sin encolar y sin marca de pendiente

- **Nivel:** MEDIDO (JVM/Robolectric, Mac del dueño; sin aparato) · **Estado:** arreglo en msp-app-kt `fix/captura-d4` (base `98b6f26e`), **parche sin commit** (`d4.patch`, sha256 `90076c31…1511291`, staged). La guardia veda `RegistroDeCondonacion.kt` y `RoomPagosAdapter.kt`: faltan dos `@permitir` del dueño.
- **Afirmación (defecto, MEDIDO 2026-10-26 por la compuerta ANTES, 4/0):** si el `viewModelScope` del diálogo de condonación se cancela después del commit en Room, la condonación queda escrita (saldo descontado) y no se encola. El barrido de sesión es uno por proceso (`InMemorySessionSyncGate.kt:18`), no hay barrido periódico de pagos, y el detalle nuevo la pintaba como "Condonación" sin marca de pendiente. Sin cota de tiempo hasta el servidor mientras el proceso viva.
- **Arreglo:** el encolado y la ubicación van en `RegistroDeCondonacion`, dentro del mismo `withContext(NonCancellable)` que la transacción, sin suspensión entre el commit y `encolador.enqueue` (LEÍDO, `RegistroDeCondonacion.kt:114-122`). `CondonacionDelHistorial.pendiente` = `!GUARDADO_EN_MICROSIP && DOCTO_CC_ID != -1`; la bitácora rotula "Condonación pendiente de envío". Si el proceso muere entre el commit y el encolado, el barrido del proceso nuevo encola todo `GUARDADO_EN_MICROSIP = 0` (MEDIDO sólo hasta ENQUEUED).
- **Medido (autor, 2026-10-26):** `CondonacionCanceladaTrasElCommitEAPP093Test` 7 y `LaCondonacionEnElHistorialTest` (2 de E-APP-093); `:app` clases de condonación 56/0; `:feature:pagos` completo `--rerun-tasks` 1142/0. Rojo al revertir: A (quitar `trasElCommit`) 7 testcase, 4 rojas; B (`pendiente = false`) 2 rojas; C (quitar la rama `pendiente` de la bitácora) 11 testcase, 1 roja.
- **Medido (compuerta DESPUÉS, independiente, 2026-10-26, veredicto APTO CON CAMBIOS):** mutante A 9 testcase, 5 rojas; A2 (`trasElCommit` fuera del `NonCancellable`) 9, 3 rojas; B 7, 2 rojas; C 11, 1 roja; **B2 (`pendiente = !GUARDADO_EN_MICROSIP`, sin la cláusula de rechazada) sobrevive 7/0**: la cláusula `DOCTO_CC_ID != -1` es redundante porque `marcarCondonacionRechazada` pone `GUARDADO=1` junto con el -1 (`PaymentDao.kt:683-690`, LEÍDO); es defensa, sin efecto observable. Tras la cancelación, reencolar por el servicio, por el botón y por un barrido de proceso nuevo deja **1 trabajo** (KEEP); control positivo: un id distinto crea el suyo. Suite del hook `:app` 2073/0 con el parche contra 2064/0 en la base. `verifyRoborazziDebug` 2/0 con los goldens regrabados.
- **Escrituras nuevas:** ninguna en Room (grep sobre las líneas añadidas; control: 9 hits en el `RegistroDeCondonacion.kt` base y 40 en `PaymentDao.kt`). Lo nuevo es `WorkManager.enqueueUniqueWork` y `startForegroundService(UpdateLocationService)`, que ya existían y sólo cambian de lugar.
- **Sin verificar:**
  - emulador (`am kill` entre el commit y el encolado; subida real del worker);
  - **INFERIDO:** `enqueueUniqueWork` es asíncrono y devuelve un `Operation` que nadie espera; si falla la escritura interna de WorkManager con el proceso vivo no hay barrido. Lo comparte el abono. Lo volvería MEDIDO: un WorkManager de prueba que falle en `Operation.result`;
  - **texto "Condonación pendiente de envío" NO aprobado por el dueño** (en la captura la pendiente se ve igual que la aplicada: sólo la distingue el texto);
  - una condonación con discrepancia de E-APP-088 sigue con `GUARDADO=0` y no se reenvía: se rotularía "pendiente de envío" sin que vaya a salir sola (LEÍDO);
  - `CitiesViewModelTest` intermitente: 8/0 en la base y en el parche, una muestra por lado.
- **Se volvería falsa si:** el encolado sale del `NonCancellable` o la marca de pendiente deja de leerse de Room.

### E-APP-094 · La venta local se guarda completa en UNA transacción, sin tragar fotos y sin duplicarse al reintentar

- **Nivel:** MEDIDO (JVM/Robolectric con Room real; sin aparato) · **Estado:** IMPLEMENTADO en msp-app-kt `feat/captura-nunca-se-pierde`, commit `5b16e65f` (sobre `98b6f26e`; sin cambio de esquema Room).
- **Afirmación:** `RegistroDeVentaLocal` escribe cabecera, líneas, combos, fotos y marcador ESCRITA en UNA `escribirSinCancelar` con inserts ABORT. Si `local_sale` ya existe -> YA_ESTABA (marcador a ESCRITA, nada más); líneas sin cabecera -> LINEAS_HUERFANAS (no escribe ni borra). El `saleId` nace con el formulario, vive en el borrador (`draft_sale_id`) y lo usa `buildSaleData` (antes `UUID.randomUUID()` por toque). Las fotos se preparan antes de la transacción con nombre fijo `sale_<saleId>_<imageId>.jpg` (imageId = `UUID.nameUUIDFromBytes(saleId|índice|uri)`); cualquier falla da `SaveResult.Error` con nada escrito y nada encolado. La reentrada con un borrador ya guardado muestra "Esta venta ya se guardó" y "Ver venta".
- **Defecto original (MEDIDO por la compuerta ANTES):** REPLACE sobre `local_sale` disparaba CASCADE sobre `sale_image`; el guardado repetido duplicaba o pisaba y el camino viejo tragaba las fotos.
- **Medido (autor, 2026-10-26):** mutantes M1 (sin transacción), M2 (tragar foto), M3 (`saleId` por toque), M4 (REPLACE y sin guarda YA_ESTABA) en rojo: `GuardadoDeVentaLocalTest` 3/5, `RegistroDeVentaLocalTest` 4/6, `FotosDeLaVentaLocalTest` 2/3, `NewSaleFormViewModelTest` 1/66. Filtro de 19 clases relacionadas 301/0.
- **Medido (compuerta DESPUÉS, independiente, 2026-10-26 y delta del 2026-10-27, veredicto D5 APTO):** el primer parche **no compilaba en limpio** (`:app:compileDevlocalDebugUnitTestKotlin FAILED`: cuatro fakes anónimos sin los métodos DAO nuevos; el "2082/0" del autor era incremental y no valía). Corregido en el commit (los fakes de `ComboLocalDataSourceTest`, `SaleProductLocalDataSourceTest` y `LocalSaleSyncHandlerTest` ganan los métodos). Con el delta: `:app:testDevlocalDebugUnitTest --rerun-tasks` desde cero **2086/0**. Mutantes M1, M2, M3, M4, M6, M7 y M9 en rojo; **M8** (quitar `catch (CancellationException) { throw }` del VM) no tenía prueba y ahora da 12 testcase, 1 roja (`la cancelacion durante las fotos se relanza y no se pinta como error`). `:core:database` 275/8 con el parche y 275/8 en HEAD: las 8 fallas ("debe terminar en v35, fue 36") son de la base y las cierra la renumeración a Room 37 (E-APP-084).
- **Escrituras nuevas (una por una, LEÍDO + grep con control):** sólo cuatro `@Insert(onConflict = ABORT)` (`local_sale`, `sale_image`, `local_sale_products`, `local_sale_combos`) y los métodos existentes de `capturas_en_curso`; cero `execSQL`, `db.insert/update/delete` o DELETE nuevos. Un `ARTICULO_ID` repetido aborta la venta entera (antes se pisaba en silencio); la UI deduplica (`ProductSaleViewModel.kt:69, 88`, LEÍDO).
- **Sin medir:**
  - **M5 (REPLACE sin guardas) NO MEDIDO:** 5 intentos cayeron en `:app:kspDevlocalDebugUnitTestKotlin` ("Wrong plugin option format: null"); que la prueba detecte el CASCADE no está medido;
  - emulador (`am kill` entre commit y `clearDraft`; `ImageCompressor` con foto real; cancelación real durante la compresión);
  - **INFERIDO:** que el barrido de sesión encole una venta escrita cuyo encolado se perdió (`PendingWorkSyncFactory.kt:34-55`);
  - conflicto de texto trivial con E-APP-095 en `NewLocalSaleViewModel.kt` (MEDIDO con merge-tree);
  - `.insertSale` (REPLACE) quedó sin llamadores en main; una rama como `feat/editar-venta-local` podría volver a llamarlo.
- **Desviaciones del autor sin aprobar por el dueño:** `saleDate` es la hora del guardado y no del toque; no hay barrido de huérfanos `sale_*` de más de 7 días ni de `.tmp`; el marcador VENTA_LOCAL de un borrador descartado queda CAPTURADA para siempre (choque con E-APP-119, resuelto por el coordinador); textos "No se pudo procesar la foto N" y "Hay productos de esta venta guardados sin la venta".
- **Se volvería falsa si:** la cabecera, las líneas o las fotos vuelven a escribirse fuera de la transacción, o el `saleId` vuelve a generarse por toque.

### E-APP-095 · La telemetría que lanza ya no tumba el guardado del abono ni de la venta local

- **Nivel:** MEDIDO (JVM/Robolectric, Mac, dev; sin aparato) · **Estado:** IMPLEMENTADO en msp-app-kt `fix/captura-telemetria-guardado`, commit `b6965819` (sobre `cef538ae`); **sin integrar en Captura** (ver abajo).
- **Afirmación:** el puerto `Telemetry` no promete no lanzar (`DurableTelemetry.error` encola en Room con `runBlocking`) y el `RemoteLogger` puede lanzar al despachar. Con el dinero ya escrito, si el reporte lanzaba: el abono salía como `FALLO_EL_GUARDADO` o la excepción escapaba de `registrar` (adaptador); la pantalla se quedaba en "guardando" (ViewModel); la venta local se reportaba como `SaveResult.Error` (log `CREATE_SALE_SUCCESS`). Patrón de E-VIS-074: el `try` envuelve sólo la llamada de telemetría, nunca una escritura. Defecto: compuerta ANTES SOSTIENE, MEDIDO 2026-10-20 (el reporte original se perdió; la ficha cita el mensaje del commit).
- **Medido (compuerta DESPUÉS, independiente, 2026-10-26):** base `RegistroDeAbonoAdapterTest` 35/0, `TelemetriaQueLanzaNoTumbaLaVentaLocalTest` 5/0, `RegistrarAbonoViewModelTest` 28/0, `TelemetriaQueLanzaNoTumbaElAbonoTest` 4/0. Rojo al revertir 6 de 6 sitios (`reportarSinLanzar(` -> `telemetry.error(`): `RegistroDeAbonoAdapter.kt:248` 1/35; `:305` 2/35; `:335` 1/35; `RegistrarAbonoViewModel.kt:780` 1/4; `:862` 1/4; `NewLocalSaleViewModel` 2/5. Las pruebas de caracterización "fuera de alcance" siguen verdes en cada mutante. Árbol restaurado tras cada uno.
- **Condonación:** el cambio no la toca (`git diff --name-only cef538ae b6965819 | grep -iE 'condon|forgiv'` vacío). Telemetría en su guardado: 0 hits en `RegistroDeCondonacion.kt`, `CondonacionViewModel.kt` y `NewForgivenessDialog.kt`; control positivo 7 y 18 en los otros dos archivos.
- **Consumidores (LEÍDO con control):** `RegistroDeAbonoAdapter` se instancia sólo en `di/PagosPortsModule.kt:173`; `createSaleWithImages` sólo lo llama `NewSaleScreen.kt:246`. (Control: un `grep` ERE con `\s` dio un falso cero; con `-P` encontró los usos conocidos.)
- **Límite MEDIDO por la DESPUÉS:** con el scope del `RemoteLogger` igual al real (`RemoteLogger.kt:24`, sin `CoroutineExceptionHandler`) y un despachador que lanza, el arreglo salva al llamador (la venta queda escrita y `Success`) pero la falla del `launch` interno llega a `Thread.defaultUncaughtExceptionHandler`. **INFERIDO:** que en Android ese manejador mate el proceso; lo volvería MEDIDO un emulador. Probabilidad real baja (`Dispatchers.IO.dispatch` no lanza en operación normal, INFERIDO). El arreglo no dice cubrirlo.
- **Sitios que siguen lanzando sin guarda (LEÍDO, fuera de alcance):** `RegistroDeAbonoAdapter.kt:181` (catch externo, sin nada escrito), `RegistrarAbono.kt:53`, `RegistrarAbonoViewModel.kt:732` y otros, `NewLocalSaleViewModel.kt:387` (`logger.error` en el catch).
- **Integración con Captura (MEDIDO por la DESPUÉS de D5, 2026-10-26):** `RegistroDeAbonoAdapter.kt` choca en texto con Captura incluso sin D5. Con el conflicto resuelto a mano en un desechable, `RegistroDeAbonoAdapterTest` da **35/10**: las pruebas E-APP-095 del abono esperan `REGISTRADO` y obtienen `SIN_COBRADOR`, porque están escritas contra el abono previo a Captura (`b4fd0d2e`). Integrar 095 en Captura exige reescribirlas.
- **Sin verificar:** suite completa de `:app`; aparato; `PaymentsPendingSynchronizer`, `UpdateLocationService`; frecuencia en producción de un `telemetry.error` que lanza.
- **Se volvería falsa si:** vuelve a llamarse `telemetry.error` o el log de éxito sin envolver, después de la escritura.

### E-APP-108 · La condonación rechazada por saldo busca su `code` en `errors[]` y se suelta como rechazada sólo si el GET prueba que no llegó

- **Nivel:** MEDIDO (servidor httptest y JVM/Robolectric; sin aparato) · **Estado:** arreglo en msp-app-kt `feat/captura-nunca-se-pierde` (base `98b6f26e`), **parche sin commit** (`d9b.patch`; la guardia da rc=1 por `PendingPaymentsWorker.kt`: falta el `@permitir` del dueño).
- **Servidor (MEDIDO 2026-10-26 18:18 CST, Mac, msp-api `ab6a19d`, handler real `MountReadRouter` -> `CrearPago` -> `mapAppError`):** 422 `application/problem+json` `{"$schema":…,"title":"Unprocessable Entity","status":422,"detail":"el importe excede el saldo del cargo","errors":[{"message":"code=pago_saldo_insuficiente"}]}`; `code` en la raíz ausente. Control positivo: importe 1500 -> 200. Criterio de parseo (LEÍDO, `internal/platform/failedintent/failedintent.go:1405-1500`, `parseProblemJSON`/`codeFromHumaDetails`): la raíz gana; si no, el primer `errors[].message` con prefijo EXACTO `code=`.
- **Arreglo:** `PendingPaymentsWorker.codigoDelProblema` + `codigoEnDetalles` + `PREFIJO_CODIGO_HUMA`. Sólo `esCondonacionRechazadaPorSaldo` lo consume (LEÍDO, `git grep`), que exige además forma de cobro condonación, 422 y `X-Intent-Captured`.
- **Primera versión REFUTADA por la compuerta DESPUÉS (MEDIDO, 2026-10-26):** soltaba la condonación como rechazada aunque el GET diera `NoSeSabe` (500 o sin red). Eso es una regresión real: el 422 de saldo es la respuesta normal al reintento con el mismo UUID de una condonación que SÍ llegó si su importe pasa de la mitad del saldo, porque `validateCargo` corre antes del replay idempotente (`internal/cobranza/app/crear_pago_con_imagenes.go:93` contra `:129`; MEDIDO: POST1 200 con saldo 2000 -> 500, reintento con el mismo UUID 422 con el cuerpo de arriba y 1 fila; control: con el saldo intacto el reintento da 200). En la app, con el parser revertido a sólo-raíz, esas pruebas pasaban (caía en `Result.retry()`): D9b introducía la regresión.
- **Versión vigente (delta DESPUÉS, 2026-10-27, lógica correcta):** se suelta como rechazada **sólo si `enServidor == EnServidor.NoExiste`**; en cualquier otro caso `Result.retry()`. Pruebas: `PendingPaymentsWorkerCondonacionRechazadaTest` 24 testcase. Rojo antes del arreglo: 21 testcase, 8 fallas. Rojo al revertir: `D9b_solo_raiz` 24/8; `D9b_sin_404` (`true || …`) 24/2 (GET 500 y GET sin red esperan `Retry` y obtienen `Success`). La prueba "GET existente -> llegada" sigue verde. Árbol restaurado (sha del diff `73ce5e3f…` igual antes y después).
- **Efecto nuevo en producción (LEÍDO):** D9b activa por primera vez la rama E-APP-029 (antes muerta): `RefrescarSaldoDeVentaWorker` -> `fijarSaldoDeLaVenta`, un UPDATE absoluto de `sales.SALDO_REST` (`PaymentDao.kt:747-748`). Las pruebas existentes la cubren con el cuerpo real; en dispositivo, sin medir.
- **Hermanos con el mismo defecto de "sólo la raíz" (LEÍDO, fuera de alcance):** `PendingLocalSalesWorker.kt:839` (`parseProblemDetails`) y `ClasificadorDeFalloDeEnvio.kt:109` (el código queda null con el cuerpo real). Ya existe `codigoDeErrorHttp`/`extraerCodigoDeError` (`VentaEdicionRemotaDtos.kt:228-264`) con el criterio correcto; D9b no lo reutiliza.
- **Sin verificar:** que la producción mande `X-Intent-Captured` en ese 422 (LEÍDO, no medido); el estado final por colapso del gemelo (INFERIDO: `findCollapsibleUuidTwins`, `PaymentDao.kt:853-858`); aparato.
- **Se volvería falsa si:** el parser vuelve a mirar sólo la raíz, o se suelta como rechazada sin el 404.

### E-APP-117 · Una discrepancia de pago sobre un marcador ya CERRADA cuenta en el aviso

- **Nivel:** MEDIDO (JVM) · **Estado:** ARREGLADO en `fix/captura-despues` (`750dce2a` E-APP-117, `61981e8c` E-APP-118, `0aee145d` E-APP-119).
- **Medido antes (gate, M2):** `estado=CERRADA discrepancia=contenido_no_coincide aviso=0`; control M2b: la misma discrepancia sobre ESCRITA daba aviso=1. Causa (LEÍDO): `CapturaEnCursoDao.observarSinTerminar` filtraba `ESTADO <> 'CERRADA'`, y en el flujo normal la pantalla cierra el marcador (`terminarComoRegistrado`) antes de que el worker reciba el 409/422 (el orden es INFERIDO por el código; el gate no midió el tiempo real).
- **Arreglo:** la discrepancia cuenta en cualquier estado.
- **Medido (autor-arreglos):** `CapturaEnCursoDaoTest :: E-APP-117…` y tres casos en `ReconciliacionDelPagoPorUuidTest` por el worker real (409 con otro cliente y 422 con custodia y GET 404 sobre marcador CERRADA → aviso 1; control: CERRADA sin discrepancia → aviso 0). MEDIDO 2026-10-26; los conteos y los mutantes están en `captura-arreglos.md`.
- **Se volvería falsa si:** el aviso vuelve a filtrar por estado del marcador.

### E-APP-118 · "Un envío no coincide con la oficina" también para pagos y condonaciones (decisión 4 del dueño)

- **Nivel:** MEDIDO (JVM) · **Estado:** parte UI y consultas en `fix/captura-despues` (`750dce2a` E-APP-117, `61981e8c` E-APP-118, `0aee145d` E-APP-119); el adaptador del aviso (`app/.../data/pagos/CapturasSinTerminarAdapter.kt`, vedado por la guardia) va en el parche P3v: **parche sin commit**, pendiente del `@permitir` del dueño. Sin él la línea no se pinta.
- **Leído antes (gate):** el texto sólo existía en `PendingLocalSalesWorker.kt:854` (ventas); para un pago el aviso decía "N capturas sin terminar" sin enlace ni explicación.
- **Arreglo:** el aviso de la lista agrega la línea "Un envío no coincide con la oficina" cuando hay discrepancias de abonos o condonaciones, y su toque lleva a la venta del pago (`LLAVE`).
- **Medido (autor-arreglos):** `AvisoDeCapturasSinTerminarTest` (texto exacto y control sin discrepancias), `CapturaEnCursoDaoTest :: E-APP-118…` (2), y con el parche P3v `EnvioQueNoCoincideEnElAvisoTest` (condonación y abono por el worker real llegan al aviso con su venta; control sin discrepancia). MEDIDO 2026-10-26; los conteos y los mutantes están en `captura-arreglos.md`.
- **Sin medir:** cómo se ve en pantalla (Roborazzi o emulador).
- **Se volvería falsa si:** el adaptador deja de entregar `noCoinciden` o el aviso deja de pintar la línea.

### E-APP-119 · Una visita o garantía CAPTURADA con 0 escrituras se reanuda al volver a la app y cuenta en el aviso con su destino (D15, regla del dueño "nada se pierde")

- **Nivel:** MEDIDO (JVM) · **Estado:** ARREGLADO en `fix/captura-despues` (`750dce2a` E-APP-117, `61981e8c` E-APP-118, `0aee145d` E-APP-119). Decidido por el coordinador el 2026-10-26 aplicando la regla del dueño.
- **Medido antes (gate, M4):** `visitas=0 marcador=CAPTURADA tipo=VISITA aviso=0`; ninguna pantalla la reanudaba y el marcador nunca se barría.
- **Arreglo:** el marcador de la visita y el de la garantía guardan lo capturado en `RESUMEN` (la visita: las N cuentas con sus ids deterministas y la hora de captura; la garantía: los datos, las fuentes y, tras comprimir, las fotos). `ReanudadorDeCapturas` las reanuda en primer plano al volver a la app (`ReanudarCapturasAlVolver`, `ON_START` con sesión) y al tocar el aviso cuando no hay venta a la que llevar. El aviso cuenta abono, visita y garantía CAPTURADA. La visita reanudada conserva la hora de captura como `FECHA`. Nunca se escribe una garantía sin imágenes: si no hay ninguna, sigue CAPTURADA y visible. La reanudación se salta lo que la pantalla del mismo proceso está escribiendo (`CapturasEnProceso`).
- **Medido (autor-arreglos):** `ReanudacionDeVisitaYGarantiaTest` (5), `ReanudarCapturasDesdeLaListaTest` (1), `AvisoDeCapturasSinTerminarTest` (2 de destino), `CapturaEnCursoDaoTest :: E-APP-119…`. MEDIDO 2026-10-26; los conteos y los mutantes están en `captura-arreglos.md`.
- **Leído (decisión de diseño D10):** la reanudación nunca corre en un worker porque la visita escribe `sales.ESTADO_COBRANZA`.
- **Sin medir:** emulador (regreso real a primer plano, proceso muerto); que el `content://` de una foto de garantía siga legible tras la muerte del proceso (si no, la garantía queda visible y sin escribir).
- **Hallazgo que estaba abierto (LEÍDO):** la visita de alcance CLIENTE iba por `RegistroDeVisitaPort.registrar`, sin marcador. Resuelto en E-APP-126.
- **Ampliado (coordinador, 2026-10-26):** la venta local CAPTURADA también cuenta en el aviso. El toque abre la venta si ya está en `local_sale` y, si no, la pantalla de venta nueva, donde está el borrador. Rojo al revertir: V1, V2 y V3. **Choque con D5 sin resolver** (lo lleva el coordinador): un borrador descartado deja su marcador con `{}` y el aviso no se apaga nunca. La condonación no cuenta (D4).
- **Se volvería falsa si:** el marcador vuelve a guardar `{}` o el aviso deja de contar visitas y garantías.

### E-APP-125 · Límite conocido de E-APP-092: el servidor no ve el -2 y puede poner la cuenta en otra columna

- **Nivel:** LEÍDO (con control positivo) · **Estado:** VIGENTE, límite abierto. Pendiente de que el coordinador lo confirme (así consta en `ids.md`).
- **Afirmación:** el teléfono manda a "Pagados" (marca "No aplicado") la cuenta con un abono -2. El servidor (Desempeño) no ve ese -2: `crear_pago.go` `validateCargo` lo rechaza antes de insertar, y Desempeño lee `MSP_PAGOS_VENTAS` y `MSP_PAGOS_RECIBIDOS`, no `MSP_FAILED_INTENTS`. Por tanto puede colocar esa cuenta en otra columna. **No hay caso compartido Go <-> Kotlin**: la entrada del deriver compartido nunca trae ese dato.
- **Control positivo:** el grep de `MSP_FAILED_INTENTS` sí encuentra `internal/cobranza`.
- **Sin medir:** qué columna le da Desempeño en un caso real; cuántos -2 hay en producción. Lo volvería MEDIDO: sembrar en dev un pago rechazado por saldo y leer la columna que devuelve el servidor.
- **Se volvería falsa si:** Desempeño pasa a leer `MSP_FAILED_INTENTS` o el servidor persiste el rechazo en una tabla que lea.

### E-APP-126 · La visita de alcance CLIENTE escribe su marcador como las demás y se reanuda

- **Nivel:** MEDIDO (JVM) · **Estado:** ARREGLADO en `fix/captura-despues` `bc007186`. Decisión del coordinador del 2026-10-27, tras la DESPUÉS de captura-arreglos.
- **Medido antes (gate, MA):** CLIENTE (`NO_ESTABA`) cancelada mientras espera al cobrador: visitas=0, marcadores=0, aviso=0, y después de `reanudar()` sigue en 0. Se pierde. Control positivo: la misma cancelación en alcance VENTA se recupera.
- **Leído:** `RegistrarVisita.registrarConAvance` llamaba a `registro.registrar(plantilla)` para el alcance CLIENTE. `RegistroDeVisitaAdapter.registrar` no escribe marcador.
- **Arreglo:** el alcance CLIENTE va por `registrarTodas(semilla, [plantilla])`, que escribe el marcador VISITA como primera operación y es idempotente por él. La escritura es la misma (`insertVisitAndUpdateState`, reagendar, recomendación, fotos y encolado).
- **Medido:** `ReanudacionDeVisitaYGarantiaTest :: E-APP-126…` (CAPTURADA y aviso 1 → `reanudar()` → 1 visita, CERRADA, aviso 0). Rojo al revertir: G1. MEDIDO 2026-10-27: G1 → 13/1 (`ReanudacionDeVisitaYGarantiaTest`); `:app` (clases de visitas y captura) 414/0; hook `:app` en el commit.
- **Se volvería falsa si:** algún alcance vuelve a escribir la visita sin marcador.

### E-APP-127 · La ubicación nunca impide guardar la visita: se guarda sin ella y se parcha después

- **Nivel:** MEDIDO (JVM) · **Estado:** ARREGLADO en `fix/captura-despues` `bc007186`. Decisión del coordinador del 2026-10-27.
- **Medido antes (gate, MB):** VENTA y CLIENTE, canceladas mientras esperan la ubicación: 0 visitas y 0 marcadores, aun después de `reanudar()`. Es la conducta de E-APP-078 (9 de 9 en emulador), que antes sólo se reportaba.
- **Arreglo:** `RegistrarVisita` escribe sin coordenadas (LAT/LNG 0,0, que los lectores ya filtran). El adaptador encola en el post-commit, así que el envío no espera la ubicación. Después pide la ubicación UNA vez y, si llega, la parcha con `RegistroDeVisitaPort.anotarUbicacion` → `VisitsLocalDataSource.updateVisitLocation` → `VisitDao.updateLocation` (sólo LAT/LNG).
  - El parche no toca `GUARDADO_EN_MICROSIP`, el marcador ni `sales`, y no re-encola.
  - Si el envío ya salió con 0,0, el servidor se queda con 0,0 (ver el límite conocido de abajo).
  - Una cancelación en la espera de la ubicación sale intacta (evento con fase "ubicacion" y N escritas), con la visita ya escrita.
- **Medido:** `GuardadoDeVisitaCanceladoTest :: E-APP-127 cancelada esperando la ubicacion…` (2 visitas escritas y encoladas en 0,0; evento 2 de 2) y `:: E-APP-127 la ubicacion que llega despues se parcha…` (0,0 → 18.4617,-97.3928; 2 filas, 2 encoladas y GUARDADO 0 sin cambio). En `RegistrarVisitaTest :: E-APP-127 cancelada en la ubicacion…` la cancelación es la misma instancia, con 2 registradas. Rojo al revertir: G2 (ubicación antes de escribir) y G3 (el parche no escribe). MEDIDO 2026-10-27: G2 → `:feature:visitas` 29/4 y `:app` 13/2; G3 → 7/1. `:feature:visitas` completo 424/0.
- **Sustituye:** la afirmación de E-APP-078 de que "la conducta no cambia: no se escribe nada" al cancelar en la ubicación. Ahora la visita queda escrita.
- **Límite conocido (INFERIDO):** el servidor puede quedarse con 0,0 porque la ubicación parchada no se reenvía: `anotarUbicacion` no toca `GUARDADO_EN_MICROSIP` ni re-encola (MEDIDO: GUARDADO 0 sin cambio, 2 encoladas), y si el worker sube la fila antes del parche, nada vuelve a mandarla. Lo vuelve MEDIDO: en emulador o en dev, forzar que el envío salga antes del parche y leer LAT/LNG de la visita en el servidor.
- **Sin medir:** el emulador (Atrás real durante la espera de GPS) y si el worker sube antes o después del parche en un teléfono. Sólo cambia qué coordenadas llegan al servidor, no si la visita llega.
- **Se volvería falsa si:** la ubicación vuelve a pedirse antes del marcador o el parche toca algo más que LAT/LNG.

## Anotaciones a entradas que viven en otras ramas

Las entradas E-APP-064 y E-APP-083 no están en `main` (viven en `entrega/1` y en `docs/captura-merge-ventas-sin-tx`). No se reescriben ni se duplican aquí: estas son las líneas que se les agregan al integrar.

### Anotación a E-APP-064 · Prueba del orden del interceptor (compuerta DESPUÉS, 2026-10-26)

- **Orden en la cadena:** la DESPUÉS dio APTO CON CAMBIOS sólo por falta de una prueba del **orden**. La cubre `RetrofitClientFactoryOrdenInterceptoresTest` (msp-app-kt `test/e-app-064-orden-interceptor`, commit `7320f863`, sólo pruebas, sobre `entrega/1` `1e17c5a8`), que construye la `RetrofitClientFactory` de producción con el mismo constructor que `AppNetworkClients.kt:42-47` y llama a `v2()`: (1) `interceptors` = [EnvioPagoDiagnostico, AppVersion, BearerAuth] y `networkInterceptors` vacío; (2) con 401 seguido de 200, el diagnóstico anota **una** observación, la del 200 que recibe Retrofit; (3) si el proveedor de identidad falla dentro del bearer, 0 peticiones y el diagnóstico anota `network_error`.
- **MEDIDO** por el autor (`e064-md`) y reproducido por un revisor independiente (`rev-e064`), dev, Mac, 2026-10-26. Base `:core:network` 65/0. Orden invertido completo (Bearer, AppVersion, diagnóstico): 13/3, las 3 de Orden en rojo. Diagnóstico como `addNetworkInterceptor`: 13/3, las 3 en rojo. Diagnóstico entre AppVersion y Bearer: sólo la estructural en rojo. En los tres casos `RetrofitClientFactoryDiagnosticoTest` sigue verde (control positivo: antes nada vigilaba el orden). Restaurado: 13/0.
- **Sin verificar:** que `AppNetworkClients.kt:46` siga pasando `EnvioDiagnostico.sink` (si se quita, el v2 de producción se queda sin interceptor y ninguna prueba se pone roja: es presencia, no orden); suite de `:app` y prePushCheck; teléfono real, HTTP/2 o TLS.

### Anotación a E-APP-083 · Estado (2026-10-26)

- ~~ABIERTA~~ -> **CORREGIDA en msp-app-kt `fix/captura-e-app-083`, parche sin commit** (con el de E-APP-092). La opción B (el abono -2) se renumeró a **E-APP-092**; E-APP-083 es sólo la carrera.
- **Corrección:** `AbonosEnCurso` (`CobranzaWriteMutex.kt`): el abono se anota antes de leer la venta; la rama saldada de `mergeVentas` sólo la borra si nadie la abona; si alguien sí, difiere la venta sin escribir, espera al abono fuera de la transacción (tope 30 s) y la re-aplica. Un abono que llega con el retiro ya decidido espera el commit y lee después.
- **Medido (2026-10-26, JVM/Robolectric, Room real):** `AbonoContraLaSaldadaDelMergeEAPP083Test` 3/0 x 20 repeticiones (A 20/20 `REGISTRADO` con fila idéntica al control en serie; B 20/20 `VENTA_NO_ESTA_EN_EL_TELEFONO`; C 20/20 `FALLO_EL_GUARDADO`) y `AbonoContraLaSaldadaEsperaAgotadaEAPP083Test` 1/0. Rojo al revertir adaptador y merge: 2 de 3 en rojo (A y B, 20/20 `REGISTRADO` con `venta=null`); C sigue verde.
- **Sin medir:** aparato; que la espera de 30 s nunca se agote en campo (SUPUESTO); el caso B deja al cobrador sin registro del efectivo igual que "Guardar" tras salir la venta de la lista (camino preexistente); los caminos análogos (fantasmas del reconciliador, cargo cancelado) no se tocaron.

---

### E-APP-081 · `mergeVentas` no va en transacción: un abono, una condonación o una visita que confirma entre su lectura y su REPLACE pierde el descuento local (hasta el siguiente merge) y el ESTADO_COBRANZA, incluido el PAGADO (sin plazo)

- **Nivel:** MEDIDO (JVM/Robolectric; sin aparato) · **Estado:** ABIERTA (fuera del alcance de "captura nunca se pierde"; decisión del dueño junto con el resto del sync)
- **Medido:** 2026-10-18, JVM/Robolectric (sdk 33), Room real sobre archivo
  (`AppDatabase.getInstance` → builder de producción), msp-app-kt rama
  `medicion/captura-merge-ventas` `e9a5ec97` (base `37db01f4`, sin cambios de
  producción), prueba `MergeVentasCarreraEAPP081Test` (8 testcase, 0 fallos;
  20/20 por caso en dos corridas, una de ellas la del hook con 2106 testcase).
  Camino: `CobranzaSyncManager.applyByIds(SALDOS)` con API falsa; pausa con
  `SaleDao`/`PaymentDao` envueltos por delegación justo después de
  `findByDoctoCcId` o de `sumImporteNoReconocidoPorElServidor`; escritores
  reales en la ventana (`RegistroDeAbonoAdapter.registrar`,
  `RegistroDeCondonacion.condonar`, el par de escritura de la visita en
  `withTransaction`). Saldo servidor 1450, abono 220, condonación 300:

  | Caso | Correcto (control) | Tras el REPLACE | Tras el siguiente merge |
  |---|---|---|---|
  | Abono entre la suma y el REPLACE | 1230 / PAGADO | 1450 / PENDIENTE | 1230 / **PENDIENTE** |
  | Abono entre la lectura y la suma | 1230 / PAGADO | 1230 / PENDIENTE | 1230 / **PENDIENTE** |
  | Visita alcance cliente | VOLVER_VISITAR | PENDIENTE | **PENDIENTE** |
  | Visita alcance venta | NO_PAGADO | PENDIENTE | **PENDIENTE** |
  | Condonación entre la suma y el REPLACE | 1150 / PAGADO | 1450 / PENDIENTE | 1150 / **PENDIENTE** |

  **Control positivo:** sin pausa (escritor antes o después del merge
  completo), 1230/PAGADO, VOLVER_VISITAR, NO_PAGADO y 1150/PAGADO, 10/10 cada
  uno, estables tras un segundo merge. Los escritores confirmaron mientras el
  sync tenía `cobranzaWriteMutex`: ninguno lo toma (MEDIDO).
  Las pruebas con pausa afirman el valor **medido**; al arreglar se ponen rojas
  y deben pasar a los valores del control.
- **Sin medir:** frecuencia en campo; aparato real (SQLite de escritorio); la
  ruta paginada `syncNow` (`:601`, mismo `mergeVentas`); varias ventas en una
  página; `DIA_TEMPORAL_COBRANZA` (también se copia de `existing`).
- **Leído:** 2026-10-19, msp-app-kt `37db01f4` (rama `feat/captura-nunca-se-pierde`).
  También lo leyó, por su cuenta, la compuerta ANTES de "captura nunca se pierde" (2026-10-18, Q7).
- **Afirmación:** `CobranzaSyncManager.mergeVentas`
  (`app/src/main/java/com/example/msp_app/core/sync/cobranza/CobranzaSyncManager.kt:676-718`)
  hace, por venta y **sin `withTransaction`**:
  1. `saleDao.findByDoctoCcId` (`:696`) → `existing`;
  2. `paymentDao.sumImporteNoReconocidoPorElServidor` (`:702-704`) para ajustar el saldo entrante;
  3. `saleDao.insertAll(listOf(merged))` (`:715`), un REPLACE de la fila completa que
     **copia `ESTADO_COBRANZA` y `DIA_TEMPORAL_COBRANZA` de `existing`** (`:707-713`).
  La página se aplica con `page.apply.invoke()` (`:601`) y la ruta by-ids con
  `mergeVentas(ventas, desdeIso)` (`:345`), las dos fuera de transacción. El
  `cobranzaWriteMutex` sólo serializa sync contra `CobranzaReconciler`; el
  abono (`RegistroDeAbonoAdapter`) y la visita no lo toman (LEÍDO por la compuerta).
- **Consecuencias (lo que la medición de arriba confirmó; la frecuencia sigue INFERIDA):**
  - Abono o condonación que confirma entre (2) y (3): el REPLACE escribe un
    `SALDO_REST` calculado sin ese pago. El cobrador ve el saldo sin el
    descuento hasta el siguiente tick (~30 s), que lo vuelve a restar.
  - Visita o abono que cambia `ESTADO_COBRANZA` entre (1) y (3): el REPLACE
    devuelve el valor viejo. Como el servidor no es dueño de ese campo,
    **ningún tick posterior lo corrige**: queda pisado hasta que el cobrador
    vuelva a actuar sobre la cuenta.
- **Lo que lo volvería MEDIDO:** una prueba Robolectric con Room real
  (`AppDatabase.buildDatabase`) que pause `mergeVentas` entre `findByDoctoCcId`
  y `insertAll` (DAO envuelto o dispatcher de prueba), confirme en medio un
  abono por `PaymentsLocalDataSource.insertPaymentAndUpdateSale` y una visita
  por `updateEstadoCobranzaActivasByClienteId`, y lea `SALDO_REST` y
  `ESTADO_COBRANZA` después. Control positivo: sin la pausa, los dos valores
  quedan bien. Hecho eso, falta además la frecuencia en campo (ventana de
  microsegundos contra un sync de 30 s más SSE): no medida.
- **Se volvería falsa si:** `mergeVentas` pasa a correr dentro de `withTransaction`
  (o con una lectura y escritura atómicas por fila), o los escritores de
  `sales` toman el mismo candado que el sync.
- **Arreglo (rama `feat/captura-nunca-se-pierde`, sin desplegar):** `mergeVentas`
  aplica cada venta en una `withTransaction` (`mergeUnaVenta`); la reinserción
  de faltantes de `CobranzaReconciler` re-verifica dentro de su transacción.
  Compuerta DESPUÉS (2026-10-19, Robolectric, revisor independiente): rojo al
  revertir cada parte y verde 20/20 en la punta (MEDIDO). El arreglo **no**
  cubre la rama saldada para el abono; ver el hueco de abajo.
- **Rama saldada (MEDIDO 2026-10-19 16:13–16:16 CST, Mac, Robolectric, Room
  real; autor de los cambios de la compuerta DESPUÉS):** la transacción hace que
  `countPagosDesde` y el borrado vean el mismo estado. Lo que eso cambia sólo
  alcanza a un escritor que relee la venta DENTRO de su transacción (la
  condonación). Prueba
  `MergeVentasCarreraEAPP081Test.EAPP081 S condonacion tras contar los pagos de una venta saldada no queda sobre la venta borrada`
  (servidor manda saldo 0, merge detenido tras contar 0, condonación de 300 en
  la ventana):
  - Con el arreglo: 20/20 `ventana_cerrada=true`, condonación
    `VENTA_NO_ESTA_EN_EL_TELEFONO`, venta borrada, 0 pagos en ventana.
  - Revertida **sólo** la rama saldada (cuenta y borrado fuera de la
    transacción, el resto igual): 20/20 `ventana_cerrada=false`, condonación
    `GUARDADA`, venta borrada, **1 pago en ventana** → la prueba se pone roja
    (14 testcase, 1 falla: ésa). Restaurado: `git diff` idéntico al previo.
  - **Control positivo** (`EAPP081 S control …`, verde en las dos corridas):
    condonación antes del merge → `GUARDADA`, venta presente, 1 pago, 20/20;
    después → `VENTA_NO_ESTA_EN_EL_TELEFONO`, venta borrada, 0 pagos, 20/20.
- **Hueco ABIERTO — abono contra la rama saldada (MEDIDO 20/20 en la punta
  `3a43f074`, compuerta DESPUÉS 2026-10-19, prueba del revisor
  `RevisorSaldadaCarreraTest.kt`, sin versionar, copia en el scratchpad de la
  sesión `captura-despues-sync/`):** un abono lanzado durante la pausa tras
  `countPagosDesde` queda REGISTRADO, la venta borrada y `pagos_en_ventana=1`.
  Sin el arreglo el resultado es el mismo (20/20); sólo cambia que el abono
  espera. Causa (LEÍDO): `RegistroDeAbonoAdapter.kt:160` lee y valida la venta
  FUERA de su transacción y `:205` escribe; `updateTotal` toca 0 filas sobre la
  venta ya borrada. No hay regresión y el `Payment` no se pierde, pero la venta
  desaparece de la lista con un abono en ventana. Una afirmación anterior de que
  el arreglo cubría "también la saldada" queda **corregida**: no la cubre para
  el abono. Seguimiento: **E-APP-083**, espera decisión del dueño.
- **NO MEDIDOS (fuera del cambio, una sentencia cada uno, sin transacción
  nueva):** `deleteSaldadasFueraDeVentana` (`SaleDao.kt:494`; verificado en msp-app-kt @6b2d0aaa, la `:408` es
  la llamada en `CobranzaSyncManager.kt`) y el borrado de
  fantasmas (`CobranzaReconciler.kt:378`). Ninguna prueba ejercita su carrera
  contra un escritor de captura.
- **Nota sobre el commit msp-app-kt `3c3ff4ea`:** su mensaje todavía dice
  "incluida la saldada". Es falso: la rama saldada del abono sigue ABIERTA
  (**E-APP-083**). No se reescribió para no cambiar hashes ya revisados.

### E-APP-082 · "Inicio de semana" (`AuthViewModel.updateStartOfWeekDate`) lee toda `sales` fuera de transacción y la reescribe completa: pierde el abono o el saldo nuevo que confirmen en medio

- **Nivel:** MEDIDO (JVM/Robolectric; sin aparato) · **Estado:** ABIERTA (dentro del alcance de "captura nunca se pierde", junto con E-APP-081)
- **Medido:** 2026-10-19 ~00:24-00:31 CST, JVM/Robolectric con Room real sobre
  archivo (builder de producción), Mac M2, base msp-app-kt `e9a5ec97`; por la
  compuerta ANTES independiente del arreglo del sync (prueba
  `CompuertaAntesSyncMedicionTest`, sin commit; copia en el scratchpad de la
  sesión `captura-antes-sync/`).
- **Leído:** `AuthViewModel.kt:144` hace `getAll` (fuera de transacción) y
  `:152` `SalesLocalDataSource.saveAll` → `SaleDao.replaceAll` (`@Transaction`
  borra la tabla e inserta la foto leída). Corre en `viewModelScope` desde el
  botón de Home; no toma `cobranzaWriteMutex`.
- **Medición:** réplica del orquestador `AuthViewModel.kt:144-152` con las
  funciones de producción (`toDomain`, `toSale`, `toEntity`,
  `SalesLocalDataSource.saveAll`), `getAll` envuelto para pausar. Saldo 1450,
  abono 220:
  - Abono real confirmado en la ventana: tras `replaceAll` queda **1450**/PENDIENTE, 10/10 (se pierden los 220 y el PAGADO).
  - Merge del servidor (saldo nuevo 1000) en la ventana: tras `replaceAll` queda **1450**, 10/10 (saldo viejo fosilizado hasta que el servidor reenvíe esa venta).
  - **Control positivo:** escritor antes de la lectura → 1230 y 1000, 10/10.
- **Sin medir:** el orquestador real (`AuthViewModel` completo) en vez de su
  réplica; aparato; frecuencia (botón manual).
- **Se volvería falsa si:** la lectura y el `replaceAll` pasan a una sola
  transacción, o la operación deja de reescribir la tabla completa.

### E-APP-083 · El abono valida la venta fuera de su transacción: contra la rama saldada de `mergeVentas` queda registrado sobre una venta que el merge acaba de borrar

- **Nivel:** MEDIDO (JVM/Robolectric; sin aparato) · **Estado:** ABIERTA — decisión del dueño pendiente. No se propone arreglo aquí.
- **Medido:** 2026-10-19 11:13–11:40 CST, compuerta DESPUÉS de "captura nunca
  se pierde" (revisor independiente), Room real sobre archivo, msp-app-kt
  `feat/captura-nunca-se-pierde` @`3a43f074`; prueba del revisor
  `RevisorSaldadaCarreraTest.kt` (sin versionar; copia en el scratchpad de la
  sesión `captura-despues-sync/`). El servidor manda la venta saldada (saldo 0),
  `mergeVentas` cuenta 0 pagos en ventana y se detiene tras `countPagosDesde`;
  en la pausa, un abono real por `RegistroDeAbonoAdapter.registrar`:
  - En la punta: 20/20 `abono=REGISTRADO`, venta borrada, `pagos_en_ventana=1`,
    `leyo_venta_en_pausa=true`, `ventana_cerrada=true`.
  - Sin el arreglo de E-APP-081: mismo resultado 20/20; sólo `ventana_cerrada=false`.
- **Leído:** `RegistroDeAbonoAdapter.kt:160` (`saleDao.getById`, fuera de la
  transacción) frente a `:205` (`db.withTransaction { pagos.saveAndEnqueue(...) }`);
  `updateTotal` toca 0 filas sobre la venta ya borrada.
- **Consecuencia:** sin regresión respecto de antes del arreglo y el `Payment`
  no se pierde; la venta desaparece de la lista con un abono en ventana.
- **Sin medir:** aparato real; frecuencia en campo; qué ve el cobrador después
  (si el siguiente sync la reinserta).
- **Se volvería falsa si:** el abono vuelve a leer y validar la venta dentro de
  la misma transacción que escribe, o el merge deja de borrar la saldada sin
  pagos en ventana.
