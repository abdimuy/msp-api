# Evidencia — cobranza

Registro de hechos y su prueba para el módulo de cobranza (pagos, saldos,
reconciliador y el sync que los mueve). El diseño y las reglas viven en
[`../registro-de-evidencia.md`](../registro-de-evidencia.md); este archivo es
sólo el libro mayor del área.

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

El identificador (`E-COB-014`) es el puente. Se cita desde el comentario que
explica la trampa, desde el nombre de la prueba que la guarda y desde el mensaje
del commit que la cierra:

```go
// Escribimos sólo si algo cambió: la proc mueve UPDATED_AT siempre
// y UPDATED_AT es el cursor del sync. Ver E-COB-014.
```

```
fix(cobranza): comparar antes de escribir en el barrido de pagos

Cierra E-COB-014.
```

Los números son correlativos y **nunca se reutilizan ni se renumeran**. Lo
refutado **no se borra**: cambia de estado a REFUTADA y se queda, con la fecha y
con la condición que lo volvería cierto.

**Siguiente identificador libre: `E-COB-070`.** (060–062 los reservan ramas sin fusionar; 063 es de `fix/pruebas-changelog-sin-purga-ajena`.)

---

### E-COB-001 · El barrido de pagos reescribe `UPDATED_AT` de casi toda la tabla y cero filas cambian de valor

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, base de **dev** (`mueblera-firebird`)
- **Cómo:** comparación fila a fila entre los respaldos del 15-ago y el 2-sep de
  `MSP_PAGOS_VENTAS`, todas las columnas menos `UPDATED_AT` y `TX_ID`.
  **2,173,269 filas comunes, 0 con cambio de valor.**
- **Control positivo:** mutando 3 filas del volcado, el comparador reporta 3.
- **Procedencia:** la salida cruda **no está en el árbol**; la cifra viene de
  `docs/registro-de-evidencia.md` §4.3. El mecanismo que la explica sí está
  verificado y vive en E-COB-002.
- **Vive en:** `internal/cobranza/app/reconcile.go:415-444` (`runPagosPass`)
- **Guardada por:** — (sin prueba todavía)
- **Contradice:** el comentario de `internal/cobranza/app/reconcile.go:411-414`
  (ver E-COB-005)
- **Caduca si:** cambia la definición de `MSP_RECOMPUTE_PAGO`

### E-COB-002 · `MSP_RECOMPUTE_PAGO` escribe `UPDATED_AT = CURRENT_TIMESTAMP` en todas sus rutas de salida

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `migrations-firebird/000023_recompute_changelog.up.sql`
  - ruta lápida: líneas 120 y 124 (`UPDATED_AT` en la lista de columnas,
    `CURRENT_TIMESTAMP` en los valores)
  - ruta upsert normal: líneas 143 y 147
  - no hay ninguna comparación previa: el `UPDATE OR INSERT ... MATCHING` se
    ejecuta siempre que se llegue a esa línea
- **Por qué importa:** `UPDATED_AT` es la mitad del cursor del sync (E-COB-008).
  Mover la columna sin cambiar el valor manda la fila al teléfono otra vez.
- **Qué lo volvería MEDIDO adicional:** ya está medido por sus efectos en
  E-COB-001.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** se toca la proc en cualquier migración posterior

### E-COB-003 · El paso de saldos tampoco condiciona la escritura

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `internal/cobranza/app/reconcile.go`
  - `checkOneSaldo` llama `Recomputer.Recompute(ctx, cargoID)` en la **línea 386**,
    sin condición previa
  - la comparación ocurre **después**, en la línea 394 (`if r.hasDrift(...)`)
  - `hasDrift` sólo decide si se escribe un log: la línea 396 es
    `if r.deps.Config.DriftLog`
- **Contradice:** la creencia de que el paso de saldos "compara antes de
  escribir" — registrada como error propio en `docs/registro-de-evidencia.md` §1,
  caso 3
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** `checkOneSaldo` deja de llamar `Recompute` incondicionalmente

### E-COB-004 · `FixDrift` es configuración muerta: se declara, se pone en `true` y nunca se lee

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, sobre el árbol de trabajo de `msp-api` (rama `main`)
- **Cómo:** `grep -rn "FixDrift" --include='*.go' .`, descartando
  `.claude/worktrees/`. Los seis aciertos son: la declaración
  (`internal/cobranza/app/reconcile.go:25,28`), el valor de producción
  (`cmd/api/cobranza_wiring.go:204`), un comentario
  (`internal/cobranza/infra/cobranzahttp/handlers.go:130`) y tres literales de
  configuración en pruebas. **Ninguno es una lectura de `Config.FixDrift`.**
- **Control positivo:** el mismo grep sobre `DriftLog` **sí** encuentra su
  lectura: `internal/cobranza/app/reconcile.go:396`.
- **Consecuencia:** el recompute corre siempre, haya o no drift. Apagar
  `FixDrift` no apaga nada.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** alguien cablea `Config.FixDrift` a la rama de recompute

### E-COB-005 · El comentario de `reconcile.go:411-414` es falso

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **El comentario dice** (literal, `internal/cobranza/app/reconcile.go:411-414`):

  > `// runPagosPass pages through MSP_PAGOS_VENTAS and recomputes each pago. We`
  > `// don't compare values here — the recompute is idempotent and updates`
  > `// UPDATED_AT when the row changes, which is the only signal mobile clients`
  > `// care about. Drift detection lives in the saldos pass.`

- **Por qué es falso:** la proc actualiza `UPDATED_AT` **siempre**, no "cuando la
  fila cambia" (E-COB-002). El comentario justificó el diseño durante meses.
- **Contradice:** nada aguas arriba; es el comentario el que quedó desmentido.
- **Acción pendiente:** corregir el comentario en sitio y citar E-COB-001 desde
  ahí. Mientras no se haga, la mentira sigue viva en su lugar original.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** se corrige el comentario

### E-COB-006 · No hay pasada al arranque; cada reinicio reinicia el reloj de 7 días

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `internal/cobranza/app/reconcile.go:209-239` (`loop`). El `for/select`
  sólo tiene dos ramas: `ctx.Done()` y `ticker.C`. No hay llamada a `Run` antes de
  entrar al ciclo, y `Start` (líneas ~170-205) tampoco la hace.
- **Intervalo:** `7 * 24 * time.Hour` (`cmd/api/cobranza_wiring.go:201`).
- **Consecuencia:** un reinicio del servicio antes del día 7 pospone la pasada
  otros 7 días. En un servidor que se arranca a mano desde `run.bat`, la pasada
  puede no correr nunca (ver E-INF-005 en `infra.md`).
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** se agrega una pasada inicial o cambia `Interval`

### E-COB-007 · `/v2/_admin/saldos/reconcile` y `/backfill` disparan exactamente la misma pasada

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `internal/cobranza/infra/cobranzahttp/handlers.go:122` y `:138` —
  los dos handlers llaman `h.reconciler.Run(ctx)` y no reciben ningún parámetro
  (`ReconcileInput` y `BackfillInput` están vacíos, `dto.go:93-99`).
- **Consecuencia:** cualquiera de los dos reescribe `UPDATED_AT` de la tabla
  entera (E-COB-001) a demanda, fuera del reloj de 7 días.
- **Corroboración de campo:** una llamada a esas rutas en producción contesta
  **401, no 404** — existen y están montadas. MEDIDO 2026-09-23. *Ojo:* esa
  prueba establece que existen y exigen sesión; **no** dice nada sobre permisos.
  Ver E-COB-012.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** cambia la ruta o el handler deja de llamar `Run`

### E-COB-008 · El cursor del sync de pagos es el **par** `(UPDATED_AT, IMPTE_DOCTO_CC_ID)`

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `internal/cobranza/infra/ventfb/pagos_repo.go:409-412`:

  ```sql
  AND (p.UPDATED_AT > ? OR (p.UPDATED_AT = ? AND p.IMPTE_DOCTO_CC_ID > ?))
  ...
  ORDER BY p.UPDATED_AT, p.IMPTE_DOCTO_CC_ID
  ```

- **Por qué importa:** con `UPDATED_AT` solo, varias filas del mismo instante se
  saltan o se repiten entre páginas. Es el invariante duro de
  `docs/COBRANZA-SYNC.md`.
- **Guardada por:** las pruebas de paginación de `internal/cobranza/infra/ventfb`
  (pendiente de nombrar la que lo fija exactamente)
- **Caduca si:** cambia el `ORDER BY` o el predicado del cursor

### E-COB-009 · `MSP_PAGOS_DOCTOS_CC_AU` no vigila `CLIENTE_ID`

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `migrations-firebird/000013_msp_pagos_ventas.up.sql:213-227`. El
  trigger `AFTER UPDATE` sobre `DOCTOS_CC` dispara el recompute sólo si cambia
  `CANCELADO`, `CONCEPTO_CC_ID`, `FOLIO` o `FECHA` (líneas 220-223).
- **Consecuencia:** reasignar un pago a otro cliente deja el caché rancio: el
  `CLIENTE_ID` denormalizado en `MSP_PAGOS_VENTAS` no se recalcula y nadie se
  entera hasta la pasada del reconciliador.
- **Control positivo:** `grep -rn "MSP_PAGOS_DOCTOS_CC_AU" migrations-firebird/`
  encuentra el `CREATE TRIGGER` (000013:213), su `DROP` en el `.down` y una
  mención en `000060_desactivar_mggencobro.up.sql:13`. **No hay ningún
  `ALTER TRIGGER` posterior**, así que la definición leída es la vigente.
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** una migración redefine el trigger

### E-COB-010 · La limpieza de lápidas nunca borra nada

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **La cadena, toda en el mismo `Run`** (`internal/cobranza/app/reconcile.go:242-264`):
  1. `runSaldosPass` recomputa **cada** cargo → `UPDATED_AT = CURRENT_TIMESTAMP`
     en las dos rutas de salida de `MSP_RECOMPUTE_SALDO_VENTA`
     (`000023_recompute_changelog.up.sql:216` para la lápida, `:287` para la fila
     viva).
  2. `runPagosPass` hace lo mismo con cada pago (E-COB-002).
  3. **Después**, la línea 257-260 calcula `cutoff = ahora - 30 días` y llama
     `runTombstoneCleanup`.
  4. El `DELETE` es `WHERE CARGO_CANCELADO = 'S' AND UPDATED_AT < ?`
     (`internal/cobranza/infra/ventfb/saldos_repo.go:319-320`) y su gemelo
     `WHERE CANCELADO = 'S' AND UPDATED_AT < ?`
     (`internal/cobranza/infra/ventfb/pagos_repo.go:501-502`).
- **Por qué nunca borra:** los pasos 1 y 2 acaban de poner `UPDATED_AT` en
  *ahora*, incluidas las lápidas. Ninguna fila puede ser más vieja que el corte.
- **Qué lo volvería MEDIDO:** contar `MSP_SALDOS_VENTAS` con
  `CARGO_CANCELADO='S'` antes y después de una pasada en dev.
- **Guardada por:** `internal/cobranza/infra/ventfb/pagos_repo_tombstone_test.go`
  prueba el `DELETE` **aislado** — no prueba que la pasada completa llegue a
  borrar. Esa es justo la brecha.
- **Caduca si:** se reordena `Run` o se deja de recomputar las lápidas

### E-COB-011 · La lápida huérfana se voltea a `CARGO_CANCELADO='N'`

- **Nivel:** MEDIDO · **Estado:** **REFUTADA (2026-09-23)**
- **Se creyó cierta** porque la lectura del PSQL era correcta: cuando el cargo ya
  no existe en `DOCTOS_CC`, el `SELECT` de
  `migrations-firebird/000023_recompute_changelog.up.sql:194-197` no trae fila y
  deja todas las variables en NULL; el `IF (v_cancelado = 'S')` de la línea 207
  da UNKNOWN y la ejecución **sí** cae al upsert normal de la línea 280, que
  escribe `'N'`.
- **Por qué es falsa:** ese upsert **no puede completarse**. Los valores que
  manda incluyen `:v_cliente_id` y `:v_fecha_cargo`, los dos NULL (línea 285), y
  en `MSP_SALDOS_VENTAS` las columnas `CLIENTE_ID` y `FECHA_CARGO` son
  `NOT NULL` (`migrations-firebird/000010_msp_saldos_ventas.up.sql:38` y `:41`).
  Lanza `isc_not_valid`, el `WHEN ANY DO` de la línea 299 lo atrapa, registra en
  `MSP_SALDOS_ERRORS` y sale. **Es un no-op.**
- **Control positivo:** ensuciando a mano un cargo **vivo**, la misma proc sí lo
  repara — es decir, la proc funciona y lo que falla es únicamente la ruta
  huérfana.
- **Corroboración de campo:** `MSP_SALDOS_ERRORS` con **3,915 filas, 100% del
  mismo error**, sobre **2,798 cargos**, todos sin fila en `DOCTOS_CC`.
- **Procedencia de las cifras:** `docs/registro-de-evidencia.md` §4.4; la salida
  cruda no está en el árbol. El mecanismo (las dos `NOT NULL` y el `WHEN ANY DO`)
  sí está verificado línea por línea arriba, 2026-09-23.
- **CUIDADO — la protección es ACCIDENTAL.** No hay ninguna guarda explícita
  contra el cargo huérfano: lo único que impide la pérdida de datos son dos
  `NOT NULL` del esquema. **La reactivarían:**
  - relajar `CLIENTE_ID` o `FECHA_CARGO` a nullable en `MSP_SALDOS_VENTAS`;
  - "arreglar" la proc metiendo un `COALESCE` en `:v_cliente_id` o
    `:v_fecha_cargo`;
  - agregar un `DEFAULT` a esas columnas;
  - cualquier intento de "limpiar" `MSP_SALDOS_ERRORS` sin entender que esas
    3,915 filas **son** el escudo funcionando.
- **Guardada por:** — (sin prueba todavía). **Una prueba que fije este
  comportamiento es lo que convertiría la protección accidental en deliberada.**
- **Caduca si:** cambia el esquema de `MSP_SALDOS_VENTAS` o la proc

### E-COB-012 · Los endpoints `/v2/_admin/saldos/*` están protegidos sólo por autenticación, sin permiso

- **Nivel:** LEÍDO · **Estado:** **REFUTADA (2026-09-23)**
- **Se creyó cierta** porque el router **sí** monta el grupo con autenticación
  sola: `cmd/api/server.go:392-395` es `r.Use(authn.Handler)` y nada más, sin
  middleware de permiso, y el comentario de la línea 391 lo dice literal
  (*"authn only; no failed-intent capture"*). Y la prueba de campo —401, no 404—
  es compatible con la afirmación.
- **Por qué es falsa:** la compuerta de permiso existe, sólo que **dentro del
  handler**, no en el router:
  - `internal/cobranza/infra/cobranzahttp/handlers.go:119` —
    `authorize(ctx, auth.PermCobranzaReconciliar)`
  - `internal/cobranza/infra/cobranzahttp/handlers.go:135` —
    `authorize(ctx, auth.PermCobranzaBackfill)`
  - `authorize` no es cosmético: `internal/cobranza/infra/cobranzahttp/auth.go:48-54`
    resuelve el usuario actual y delega en `requirePerm`.
  - Los permisos están declarados y catalogados:
    `internal/auth/domain/permission_codes.go:91`, `:93`, `:198-199`
    (`cobranza:reconciliar`, `cobranza:backfill`).
- **Desde cuándo:** `git blame` sitúa las dos líneas en el commit `10d1628`
  (2026-05-30), que sustituyó un `currentUserOrError` + `requirePerm` explícito
  por el helper `authorize`. Nunca estuvieron sin permiso.
- **De dónde salió el error:** de leer el router y no el handler. El 401 medido
  en producción **no distingue** entre "sin permiso" y "con permiso": una sesión
  ausente contesta 401 en los dos casos. La medición era real; la conclusión que
  se le colgó, no.
- **Lo que sí queda en pie:** E-COB-007 — los dos endpoints existen, están
  montados y disparan la pasada completa.
- **Caduca si:** se quita el `authorize` de alguno de los dos handlers, o si el
  permiso se concede por defecto a algún rol amplio (**no verificado**: qué roles
  traen hoy `cobranza:reconciliar` y `cobranza:backfill` en producción está
  **sin medir**)

### E-COB-013 · La página vacía con `has_more=true` es LATENTE: hoy no es alcanzable por HTTP

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde), rama `main` del checkout principal de `msp-api`
- **Por qué existe esta afirmación:** el cliente Android **sí** tiene la trampa
  (E-APP-002 en `app-android.md`: con `has_more=true` y página vacía corta el
  ciclo y **sigue adelante a borrar** con un conjunto truncado). Lo que faltaba
  era decir si el servidor puede producir esa respuesta. **Por HTTP, no.**
- **Los tres eslabones:**
  1. `internal/cobranza/infra/cobranzahttp/handlers_sync_reconcile.go:32` — el
     campo `Limit` de `SyncListIDsInput` lleva
     `minimum:"1" maximum:"10000" default:"5000"`. Huma resuelve el default cuando
     el parámetro falta y valida el mínimo cuando viene; un `limit=0` explícito no
     pasa la validación.
  2. `internal/cobranza/app/service.go:405-414` — `clampReconcileLimit` mapea
     `limit <= 0` a `DefaultReconcileLimit = 5000` y recorta por arriba a 10000.
     Lo aplican los dos servicios: `:434` (pagos) y `:454` (saldos).
  3. `internal/cobranza/infra/ventfb/digest_query.go:309-324` —
     `scanIDsWithHasMore` lee `limit+1` filas y sólo devuelve
     `return ids[:limit], true` cuando `len(ids) > limit`.
- **Pero la ruta existe fuera de HTTP:** `ListIDs` está **exportada** en los dos
  repositorios (`digest_query.go:73` para `PagosRepo`, `:170` para `SaldosRepo`) y
  no clampea nada por su cuenta. Con `limit == 0` la consulta es
  `SELECT FIRST 1 ...` (`:80`, `args = limit+1`), y si hay al menos una fila
  `scanIDsWithHasMore` devuelve **`ids[:0]` con `hasMore = true`**: exactamente la
  respuesta anómala. Un llamador nuevo en Go —una herramienta, un job, un handler
  que olvide el clamp— la produce sin tocar nada más.
- **Qué corrige:** cualquier lectura que dé por **activa** esa trampa. El riesgo
  alcanzable hoy es la **lista legítimamente vacía** (`ids=[]`, `has_more=false`,
  una zona sin filas en la ventana), no la anómala — y ésa la procesa el cliente
  como "todo lo local es fantasma" sin ninguna cota (E-APP-014).
- **Qué lo volvería MEDIDO:** un `GET .../ids?limit=0` contra el servidor (se
  espera 422) y una prueba en Go que llame `ListIDs` con `limit=0` y compruebe la
  respuesta anómala. **Ninguna de las dos se corrió.**
- **Guardada por:** — el clamp no tiene prueba que lo fije desde el borde HTTP
- **Caduca si:** se relaja `minimum:"1"`, se quita `clampReconcileLimit` de alguno
  de los dos servicios, o aparece un llamador de `ListIDs` fuera de `app`

### E-COB-014 · Un saldo negativo SÍ viaja al teléfono: entra por `FECHA_ULT_PAGO`, no por `SALDO > 0`

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde), rama `main` del checkout principal de `msp-api`
- **Dónde:** `internal/cobranza/infra/ventfb/ventas_repo.go:142-144` —
  `ventaStatusFilterConVentana` empieza con
  `(s.SALDO > 0 OR s.FECHA_ULT_PAGO >= ? OR (s.CARGO_CANCELADO = 'S' AND (...)))`.
  Las ramas son un **OR**: una venta con `SALDO < 0` **falla** la primera y **pasa**
  por la segunda mientras su último pago caiga en la ventana. El comentario
  `:105-108` dice que ése es el predicado que comparten **los tres canales** —
  sync, digest/`ListIDs` y `ByIDs`—, así que la fila negativa entra por los tres.
- **La consecuencia, y es la que muerde:** la rama `FECHA_ULT_PAGO >= ?` es
  exactamente la que pone la venta en la ruta después de cobrar (incidentes 2/2b,
  `docs/COBRANZA-SYNC.md` §5). **La pastilla verde "Pagó esta semana" y el número
  negativo en pantalla son la MISMA condición**: si acaba de pagar, viaja; si
  viaja con el saldo por debajo de cero, el cobrador ve el negativo. No son dos
  defectos, es uno.
- **Qué lo volvería MEDIDO:** una venta con `SALDO < 0` y `FECHA_ULT_PAGO` dentro
  de la ventana, comprobando que sale por los tres canales. **No se corrió.**
- **CONTRADICE / enlaza — anotado el 2026-09-24:** **E-APP-022** en
  `app-android.md` se sembró el mismo día afirmando en su título que
  `SaleDao.updateTotal` era *"el único camino local **capaz de** fabricar un
  saldo negativo"*. Si esta ficha es cierta —y lo es—, **hay un segundo
  camino**: el negativo que viaja entra a Room por
  `CobranzaReconciler.kt:387`, que escribe el saldo crudo del servidor **sin**
  el `coerceAtLeast(0.0)` que sí aplica el camino hermano
  (`CobranzaSyncManager.kt:702`). **Las dos fichas se contradecían y ninguna lo
  decía.** E-APP-022 quedó corregida el 2026-09-24 con la enumeración de los
  **cinco** escritores de `sales.SALDO_REST` y los **tres** que pueden dejarlo
  negativo; esta línea es el otro extremo del enlace.
- **Lo que E-APP-025 aporta y lo que NO:** mide que **hoy** Microsip no tiene
  ninguna venta con saldo negativo que entregar (11,178 revisadas, 0 negativas).
  Eso hace que el negativo **observado** en campo sea de fabricación local
  (E-APP-030), y **no cierra esta ficha**: el servidor sigue entregando por esta
  rama lo que sea que tenga, y sigue sin saber detectarlo (E-COB-015).
- **Guardada por:** — (sin prueba que fije el comportamiento con saldo negativo)
- **Caduca si:** cambia `ventaStatusFilterConVentana`, o aparece un piso en el
  saldo aguas arriba

### E-COB-015 · El reconciliador no puede detectar un saldo negativo: compara el caché contra el mismo procedimiento que lo produjo

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **La cadena:**
  - `internal/cobranza/app/reconcile.go:375-394` — `checkOneSaldo` lee el caché
    (`SaldosRepo.PorCargo`, `:378`), llama `Recomputer.Recompute` (`:386`) y
    compara (`:394`).
  - `reconcile.go:446-455` — `hasDrift` compara **sólo** `Saldo()`,
    `TotalImporte()` y `NumPagos()` entre las dos instantáneas. No hay ninguna
    comprobación de signo ni de rango.
  - El caché que lee fue escrito por **ese mismo** procedimiento, así que un saldo
    negativo se reproduce idéntico: `hasDrift` da `false` y la fila pasa como sana.
- **Y no hay piso en ninguna de las tres capas:**
  - **El procedimiento:** `migrations-firebird/000023_recompute_changelog.up.sql:277`
    es `v_saldo = v_precio_total - v_total_importe - v_impte_rest`, sin
    `MAXVALUE`/`COALESCE`/tope, y se escribe tal cual (`:282` en la lista de
    columnas, `:286` en los valores).
  - **La tabla:** `migrations-firebird/000010_msp_saldos_ventas.up.sql:35-51` —
    `SALDO NUMERIC(14,2) NOT NULL` y **ningún `CHECK`**. (Coherente con
    `CLAUDE.md` §1: la regla canónica va en el dominio; el punto aquí es que
    **tampoco está en Go**.)
  - **Go:** `hasDrift` es todo lo que mira el saldo en la pasada.
- **Consecuencia:** si un saldo negativo llega a `MSP_SALDOS_VENTAS`, **nada en el
  servidor lo detecta ni lo repara**; y por E-COB-014 sí lo entrega.
- **Qué lo volvería MEDIDO:** censo `SELECT COUNT(*) FROM MSP_SALDOS_VENTAS WHERE SALDO < 0`
  en producción. **No se pudo: el túnel a producción está caído (2026-09-23).**
- **Guardada por:** — (sin prueba todavía)
- **Caduca si:** aparece un piso en el SP, un `CHECK`, o una comprobación de signo
  en la pasada

### E-COB-016 · `Service.AplicarPago` no llama a `validateCargo`: el tope "importe ≤ saldo" sólo existe en la captura

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23 (tarde)
- **Dónde está el tope:** `internal/cobranza/app/crear_pago.go:95-113` —
  `validateCargo` rechaza cargo inexistente, cargo cancelado e
  `importe.GreaterThan(saldo.Saldo())` (`:109-111`), y su propio comentario dice
  que es *"defense against double-collection from multiple devices"*.
- **Quién lo llama — MEDIDO (`grep -rn "validateCargo" --include='*.go' internal/`,
  sin `_test.go`):** **un solo sitio**,
  `internal/cobranza/app/crear_pago_con_imagenes.go:93`.
- **Quién NO pasa por él:** `Service.AplicarPago`
  (`internal/cobranza/app/aplicar_pago.go:73-...`) no lo invoca en ninguna de sus
  ramas. Y tiene **dos** llamadores:
  - `internal/cobranza/app/pago_retry_worker.go:186` — el worker de reintentos;
  - `internal/cobranza/infra/cobranzahttp/handlers_pago_recibido.go:203`, el
    handler `AplicarPagoForzar` (registrado en `routes.go:206`: *"Ejecuta
    AplicarPago manualmente sobre un pago pendiente"*).

#### Ampliación del 2026-09-24 — la ruta, el worker y la forma exacta del piso

- **CORRECCIÓN a esta misma ficha: la ruta admin NO es `/_admin/cobranza/...`.**
  Así se escribió el 2026-09-23 y es incorrecto. **Qué se creyó y por qué parecía
  razonable:** el path declarado en `routes.go:206` es `/pagos/{id}/aplicar`,
  relativo; el prefijo lo pone el montaje, y el handler vive en el paquete
  `cobranzahttp`, con lo que "cobranza" era la suposición natural. **La real,
  verificada:**
  - `cmd/api/server.go:392-395` — `r.Route("/_admin/saldos", ...)` es donde se
    monta `cobranzahttp.MountAdminRouter` (`:394`);
  - `cmd/api/server.go:233` — todo ese árbol cuelga de `r.Route("/v2", ...)`.

  **La ruta real es `POST /v2/_admin/saldos/pagos/{id}/aplicar`** — bajo el
  grupo de **saldos**, no bajo `/v2/cobranza`. Quien busque el endpoint por el
  nombre equivocado concluirá que no existe.
- **Y sí tiene permiso, aunque el router no lo ponga:**
  `handlers_pago_recibido.go:196` — `requirePerm(cu, auth.PermCobranzaReconciliar)`,
  con `currentUserOrError` en `:191`. Es el mismo patrón que **E-COB-012**
  refutó para `/reconcile` y `/backfill`: **la compuerta vive en el handler, no
  en el router.** Que esquive `validateCargo` no significa que sea público.
- **El worker de reintentos lo esquiva igual, y ése no tiene permiso que valga:**
  `internal/cobranza/app/pago_retry_worker.go:186` —
  `w.svc.AplicarPago(ctx, p.ID(), uuid.Nil)` dentro del bucle sobre
  `pendientes` (`:181`), con `uuid.Nil` como actor. Es un camino **automático**:
  no hay sesión, no hay permiso y no hay nadie mirando. Cualquier pago que
  quedara pendiente con importe mayor al saldo se aplica en el siguiente drenado
  sin que nada compare.
- **El único piso en Go es *check-then-act*, y hay que nombrarlo así.** Donde
  `validateCargo` **sí** corre (`crear_pago_con_imagenes.go:93`), la secuencia
  es:
  1. `validateCargo` (`crear_pago.go:98-113`) llama
     `s.saldos.PorCargo(ctx, cargoDoctoCCID)` (`:99`) — **una lectura sin
     candado**: no hay `WITH LOCK`, no hay `FOR UPDATE`, nada retiene el cargo;
  2. compara `importe.GreaterThan(saldo.Saldo())` (`:109-111`);
  3. y **sólo después**, en `crear_pago_con_imagenes.go:188`, abre `runInTx`.

  Entre (1) y (3) cabe otro pago. El `SELECT ... WITH LOCK` que sí existe
  (`aplicar_pago.go:55` y `:93`) bloquea **la fila del pago**, no el cargo, así
  que no cierra esa ventana. Es la definición de libro de *check-then-act*: se
  comprueba una condición y se actúa sobre ella **fuera** de la sección crítica,
  confiando en que no cambió.
- **Los tres huecos son independientes.** Cerrar uno no cierra los otros: meter
  `validateCargo` dentro de `AplicarPago` tapa el endpoint y el worker pero deja
  el *check-then-act*; poner el `WITH LOCK` sobre el cargo tapa la carrera pero
  no los dos llamadores que ni siquiera validan. Un arreglo que sólo haga una de
  las dos cosas y se anuncie como cerrado, no lo cierra.
- **Y donde sí corre, corre fuera de la transacción:** en
  `crear_pago_con_imagenes.go` la validación está en `:93` y el `runInTx` abre en
  `:188`. Lee el saldo **sin `WITH LOCK`**: entre la lectura y la escritura cabe
  otro pago. (El `SELECT WITH LOCK` que sí existe, `aplicar_pago.go:55` y `:93`,
  bloquea **la fila del pago**, no el cargo.)
- **Consecuencia — INFERIDO:** un pago que exceda el saldo puede aplicarse por el
  worker o por el endpoint de administración sin que nadie compare contra el
  saldo, y dos capturas concurrentes pueden pasar las dos la validación de la
  captura. Es un camino plausible hacia el saldo negativo de E-COB-015.
- **Qué lo volvería MEDIDO:** aplicar por el endpoint de administración un pago
  mayor al saldo en dev y mirar el saldo resultante. **No se corrió.**
- **Guardada por:** — (sin prueba que fije el tope en el camino de `AplicarPago`)
- **Caduca si:** `AplicarPago` gana la validación, o `validateCargo` se mueve
  dentro de la transacción con bloqueo del cargo

### E-COB-017 · El catálogo `FORMAS_COBRO` no contiene los IDs que usan los pagos

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24, clon local de producción (`mueblera-firebird`,
  `MUEBLERA.FDB`), sólo `SELECT`
- **Qué dice la tabla catálogo:**

  ```
  SELECT FORMA_COBRO_ID, NOMBRE FROM FORMAS_COBRO ORDER BY 1;

  FORMA_COBRO_ID  NOMBRE
  ==============  =====================
              67  Efectivo
              68  Cheque
              71  Crédito
           27773  TRASPASO CTA ANTERIOR
  ```

- **Qué usan los datos de verdad** (sobre la población exacta que el teléfono
  sincroniza — `s.SALDO > 0`, `CONCEPTO_CC_ID IN (87327, 27969)`, vía
  `FORMAS_COBRO_DOCTOS`):

  ```
  FORMA_COBRO_ID   PAGOS    CON_GPS
  ==============  ======   ========
             157  209894     194335   <- efectivo
           52569    4263       4163   <- transferencia
             158       8          7   <- cheque
          <null>       3          0
  ```

- **Ninguno de los cuatro IDs del catálogo aparece en los pagos**, y ninguno de
  los tres IDs reales aparece en el catálogo. Son universos disjuntos.
- **El código está BIEN, el catálogo es el que miente.**
  `msp-app-kt/feature/pagos/.../domain/model/HistorialDePagos.kt:225-227`
  declara `FORMA_EFECTIVO = 157`, `FORMA_CHEQUE = 158`,
  `FORMA_TRANSFERENCIA = 52569` — que es lo que los datos confirman. Quien
  "corrija" esas constantes contra `FORMAS_COBRO` rompe la app.
- **Por qué importa:** es otro caso de la regla de que **los nombres mienten**.
  Un agente que necesite el id de "transferencia" y lo busque en el catálogo
  —que es el lugar obvio— se lleva `67/68/71` y no encuentra un solo pago. La
  única fuente de verdad es `FORMAS_COBRO_DOCTOS` cruzada contra los pagos.
- **Control positivo:** la misma consulta sí devuelve filas y la suma de las
  cuatro categorías (209,894 + 4,263 + 8 + 3 = 214,168) coincide exactamente con
  el `COUNT(*)` independiente de la misma población, así que la consulta no está
  filtrando de más.
- **Corroboración independiente dentro del código (LEÍDO, 2026-09-24):**
  `msp-app-kt/core/database/.../dao/payment/PaymentDao.kt:17-23` documenta los
  mismos IDs desde otro módulo y sin conocer al anterior —
  *"157=efectivo, 158=cheque, 52569=transferencia, 137026=condonacion"*— y los
  usa inlineados en el SQL (`:144-149`). Son **dos lugares del código que
  coinciden entre sí y ambos discrepan del catálogo**, lo que deja poco margen a
  que el equivocado sea el código.
- **Límite honesto:** no se investigó **por qué** divergen (¿catálogo de otra
  empresa del mismo Firebird? ¿migración vieja?). Sólo se constata que divergen.
  **Qué lo volvería completo:** revisar si `FORMAS_COBRO` tiene columna de
  empresa y si hay más de una.
- **Guardada por:** — (hallazgo de medición; no hay prueba automática que lo fije)
- **Caduca si:** alguien puebla `FORMAS_COBRO` con los IDs reales, o Microsip
  renumera las formas de cobro

### E-COB-018 · Las coordenadas de los pagos: dónde viven, cuántas hay y qué tan dispersas son

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24, clon local de producción (`mueblera-firebird`), sólo
  `SELECT`. **Límite de la fuente:** ese clon trae Microsip **hasta feb-2026**
  (enero 27,492 pagos, febrero 20,842, y de mayo a septiembre 25 filas en total,
  que son de prueba). Los números de abajo salen de 2.17 M de pagos históricos;
  **no son "la producción de hoy"**.
- **Control positivo de que el clon concuerda con producción:** el censo de
  `LAT` en cero da **68,526**, exactamente el número que
  `internal/cobranza/infra/ventfb/pagos_repo.go:695` documenta como medido en
  producción.

**Dónde viven.** `DOCTOS_CC.LAT` / `.LON`, de Microsip — **`VARCHAR(100)`**,
verificado contra `RDB$FIELDS` (tipo 37, longitud 100). Ojo: la nota que
circulaba decía `VARCHAR(20)`; ese es el de **otra** tabla,
`MSP_PAGOS_RECIBIDOS` (`migrations-firebird/000016_pagos_outbox.up.sql:39`).
`MSP_PAGOS_VENTAS.LAT` está **NULL en el 100 %** de las filas y es una trampa ya
documentada en `pagos_repo.go:215-227`. En el teléfono llegan ya numéricas:
`PaymentEntity.LAT/LNG` son `Double?`.

**Cuántas.** Sobre la población exacta que el teléfono sincroniza:

| | |
|---|---|
| pagos que el teléfono tiene | 214,168 |
| **con coordenada de verdad** | **198,505 (92.7 %)** |
| en cero (centinela "sin GPS") | 13,207 (6.2 %) |
| sin columna | 2,456 (1.1 %) |

El histórico completo es mucho peor (51 % de 2.17 M) porque el GPS entró en 2021
y no se generalizó hasta 2023 — **2018-2020 tienen cero**. Pero el teléfono no ve
ese histórico, así que **el número que manda es 92.7 %**.

**Cuántos puntos por cliente.** De 9,404 clientes con GPS: el **44 % tiene 21 o
más**, y sólo el 7.6 % tiene uno o dos. "Decenas de puntos" es la norma.

**Qué tan dispersos.** Barrido del radio de agrupación sobre 1,091 cuentas con
≥8 mediciones (26,342 puntos), midiendo el % de mediciones que caen en el grupo
mayor: 5 m → 49.4 %, 10 m → 69.4 %, 15 m → 76.6 %, 20 m → 79.5 %,
**30 m → 82.9 %**, 40 m → 84.4 %, 100 m → 87.5 %, 500 m → 92.7 %. El codo está
entre 25 y 40 m.

- **La parte incómoda, y es la que hay que citar:** **no hay un valle limpio**.
  El histograma de distancias decae de forma continua desde su pico en 5-10 m:
  **no existe una distancia donde el mundo se parta en dos**. Los 30 m son un
  codo, o sea un compromiso medido, no una frontera natural. Quien lo suba no
  está corrigiendo un error.
- **Dispersión del grupo-puerta:** mediana de 7.9 m al centro; su p95 interno
  tiene mediana 24.4 m y p90 entre clientes de 43.6 m — **varía de verdad**, que
  es lo que hace que el círculo de precisión valga la pena.
- **Guardada por:** `msp-app-kt/core/geo/src/test/.../AgrupadorDeLugaresTest.kt`
  (`el radio corta en treinta metros, ni mas ni menos`), con las distancias
  **literales**. Ver E-INF-009: la primera versión de esa prueba leía la
  constante y por eso no podía fallar.
- **Caduca si:** cambia la generación de teléfonos de la flota, o el GPS pasa a
  guardarse con otra precisión

---

> Identificadores `E-COB-040…044` reservados para «Captura nunca se pierde»
> (verificado con `git grep` en todas las `refs/heads` el 2026-10-20:
> `E-COB-039` es el último usado, en `docs/cobranza-watermark-mon-state`).

### E-COB-040 · El reenvío de un pago con el mismo comprobante borraba el archivo del original

- **Nivel:** MEDIDO (el defecto) · **Estado:** IMPLEMENTADO, PENDIENTE DE
  MEDICIÓN EN EMULADOR (Q5/Q8) Y COMPUERTA ANTES — rama `feat/captura-servidor`,
  sin integrar
- **Medido el defecto:** 2026-10-18, dev, `WithTestTransaction`, commit
  `fb633b5` (`TestMedicionCaptura_Pago_ReenvioConElMismoComprobante_HoyBorraElBlob`):
  reenvío con el mismo `id_0` → 200, una fila en `MSP_PAGOS_IMAGENES` y el
  archivo **ya no existe**. Control positivo: tras el primer envío el archivo sí
  estaba. Re-derivado por la compuerta ANTES `ae84f8d` (Q1 SOSTIENE).
- **Causa (LEÍDO, `crear_pago_con_imagenes.go` antes del arreglo :123-135):**
  la llave es determinista (`pagos/<pago>/<imagen><ext>`,
  `cobranzahttp/multipart_helpers.go:41`); `storeAllBlobs` la sobrescribía
  antes del `INSERT` y la rama `errIdempotentReplay` (y cualquier error
  posterior) llamaba `cleanupBlobs` sobre esa misma llave.
- **Arreglo:** `CrearPagoConImagenes` resuelve la réplica con `FindByID`
  **antes** de validar y de escribir blobs (`pagoExistente`); la limpieza de
  error pasa por `cleanupBlobsSinFila`, que no borra una llave que nombre una
  fila persistida de ese pago (cubre la carrera en que los dos envíos fallan el
  pre-chequeo). Si las filas no se pueden leer, no borra nada.
- **Guardada por:** `TestCrearPagoConImagenes_E_COB_040_*` (4, unitarias; la
  de `LecturaDeFilasFalla` mata el mutante C8 de la compuerta DESPUÉS
  2026-10-20, que quitaba el `return` tras el error de lectura) y
  `TestCaptura_E_COB_040_Pago_ReenvioConElMismoComprobante_ConservaElBlob`
  (Firebird dev, rollback; antes `..._HoyBorraElBlob`).
- **Sin verificar:** producción (el `.bat` de `E-COB-037` mide filas sin
  archivo, no la causa); el `Commit` que falla en el cliente pero confirmó en el
  servidor sigue borrando (es `E-COB-037`, línea t01-blobs, no se toca aquí).
- **Caduca si:** la llave del comprobante deja de ser determinista o el
  teléfono deja de mandar `id_<n>` estable.

### E-COB-041 · El reintento del pago que saldó la venta recibía 422 y dejaba una fila falsa en la bandeja

- **Nivel:** MEDIDO (el defecto) · **Estado:** IMPLEMENTADO, PENDIENTE DE
  MEDICIÓN EN EMULADOR (Q5/Q8) Y COMPUERTA ANTES
- **Medido el defecto:** 2026-10-19, dev (`e-app-083/medicion.md` S1, hallazgo
  colateral, con el escritor de Microsip simulado): reintento del mismo UUID
  tras saldar → `422 pago_saldo_insuficiente` + `X-Intent-Captured`, fila
  `new` en `MSP_FAILED_INTENTS` que sólo cierra una persona. Control: un pago
  parcial reintentado sí recibía 200. Compuerta ANTES ante083 condición C2.
- **Causa (LEÍDO):** `validateCargo` corría antes del atajo idempotente
  (`crear_pago_con_imagenes.go:93` vs `:189` antes del arreglo). Lo mismo con
  `validateFechaHoraPago`: un reintento de más de 30 días habría recibido
  `pago_fecha_muy_antigua` (LEÍDO; la prueba unitaria lo fija).
- **Arreglo:** la réplica (`pagoReenviado`) va primero. Devuelve el pago
  original si el cliente coincide; con otro cliente es `E-COB-043`. Un cuerpo
  distinto con el MISMO cliente sigue recibiendo el original (Q6, riesgo
  aceptado por el dueño 2026-10-20: sólo se compara el cliente).
- **Guardada por:** `TestCrearPagoConImagenes_E_COB_041_*` (3) ·
  `TestE2E_E_COB_041_ReintentoDelPagoQueSaldo_EsReplicaYNoDejaFilaEnLaBandeja`
  · `TestCaptura_E_COB_041_Pago_ReenvioTrasSaldar_EsReplica` (antes
  `TestMedicionCaptura_Pago_ReenvioTrasSaldar`, que fijaba el 422).
- **Sin verificar:** producción con el escritor real (el saldo en cero se
  simuló con un abono sembrado, INFERIDO para prod).

### E-COB-042 · El 422 sobre una venta saldada no se distinguía del abono de más

- **Nivel:** MEDIDO (el defecto) · **Estado:** IMPLEMENTADO, PENDIENTE DE
  MEDICIÓN EN EMULADOR (Q5/Q8) Y COMPUERTA ANTES
- **Medido:** `e-app-083/medicion.md` S1: mismo cuerpo
  `code=pago_saldo_insuficiente` para saldada y para abono de más.
- **Arreglo, aditivo:** con saldo ≤ 0 se devuelve `ErrPagoVentaSaldada`, que
  **conserva el código** `pago_saldo_insuficiente` (el teléfono —rama de
  condonación rechazada `PendingPaymentsWorker.kt:450`— y
  `failedintent.codeFromHumaDetails`, que toma el PRIMER `code=`, dependen de
  él) y añade una **segunda** entrada `errors[]`: `motivo=venta_saldada`
  (`cobranzahttp/auth.go` `mapAppError`). Mensaje: "la venta ya está saldada".
- **Por qué no un código nuevo `venta_saldada`:** cambiaría el contrato con el
  teléfono en producción (LEÍDO, arriba); se deja al dueño si se quiere.
- **Guardada por:** `TestCrearPagoConImagenes_E_COB_042_VentaSaldada_MismoCodigoConMotivo`
  · `TestMapAppError_E_COB_042_*` (sin Firebird: revertir `auth.go` o invertir
  el orden la pone roja, MEDIDO 2026-10-20) ·
  `TestE2E_E_COB_042_VentaSaldada_MismoCodigoYMotivo` (incluye la fila de
  la bandeja con `ERROR_CODE=pago_saldo_insuficiente`).
- **Dependencia:** `X-Intent-Captured` sólo con cuerpo completo es
  `E-VIS-024` (`c13ce47`, en `feat/visitas-p1-envio`); no se duplica aquí.

### E-COB-043 · Mismo UUID con otro cliente recibía 200 con el pago original

- **Nivel:** MEDIDO (el defecto, por la compuerta DESPUÉS 2026-10-20, dev, con
  control positivo: mismo UUID con otro `cliente_id` → 200 con el original
  tras `6ba3051`) · **Estado:** IMPLEMENTADO, PENDIENTE DE MEDICIÓN EN
  EMULADOR (Q5/Q8) Y COMPUERTA ANTES
- **Por qué importa (LEÍDO):** ante un 200 el teléfono hace `markDone` sin
  comparar; el seguro de la decisión 4 del dueño ("sólo se compara el
  cliente") nunca se activaba para pagos.
- **Arreglo:** `pagoReenviado` (pre-chequeo) y la rama `errIdempotentReplay`
  (carrera) comparan `cliente_id`; si difiere → `409 pago_id_en_uso`
  (`ErrPagoIDEnUso`, conflicto, no 422 de validación), sin blobs ni Microsip.
  Abono y condonación comparten el camino (sólo cambia `forma_cobro_id`).
- **Guardada por:** `TestCrearPagoConImagenes_E_COB_043_*` (2) ·
  `TestE2E_E_COB_043_MismoUUIDOtroCliente_409YLaFilaNoLaCierraElExito`
  (abono y condonación).
- **Pendiente en el teléfono:** que el 409 `pago_id_en_uso` lleve a "Un envío
  no coincide con la oficina" (T4); hoy el worker hace GET ante HttpException.

### E-COB-044 · El éxito de una clave no cierra un conflicto de identidad en la bandeja

- **Nivel:** MEDIDO (dev, 2026-10-20) · **Estado:** IMPLEMENTADO, PENDIENTE DE
  COMPUERTA ANTES
- **Qué:** `MarkResolvedByKeys` (usado por `cerrarPorExito` y por el janitor)
  cerraba cualquier fila `new` con la misma ruta y clave. Tras `E-COB-043`, el
  reenvío del cuerpo ORIGINAL (200) habría cerrado la fila del envío que no
  coincide. Ahora excluye `ERROR_CODE LIKE '%_id_en_uso'` (pago y venta).
- **Guardada por:** `TestMarkResolvedByKeys_E_COB_044_NoCierraUnConflictoDeIdentidad`
  (control positivo: un `pago_saldo_insuficiente` con la misma ruta sí se
  cierra) y la e2e de `E-COB-043`. Rojo al quitar la condición: MEDIDO.

## Ubicación robusta de pagos (frente 4, 2026-10-30)

Diseño: `~/Documents/msp-gestion/visitas-desempeno/ubicacion/diseno.md` §6 (opción D) y la
compuerta ANTES ronda 2 (`antes-a2-servidor.md`, condiciones C1..C8). Todo lo
MEDIDO de abajo es **dev** (Firebird 4.0.2, `mueblera-firebird`), 2026-10-30,
con la prueba que se nombra y con el rojo al revertir que se dice. **Producción
no se midió ni se tocó** (C8 queda para el dueño).

### E-COB-050 · PATCH /pagos/{id}/ubicacion completa la ubicación escribiendo SOLO MSP_PAGOS_RECIBIDOS

- **Nivel:** MEDIDO (dev) · **Estado:** IMPLEMENTADO EN EL ÁRBOL, SIN COMMIT
  (la guardia de aislamiento veda `internal/cobranza/**` y no hay `@permitir`),
  PENDIENTE DE COMPUERTA DESPUÉS Y DE C8
- **Qué hace:** `PATCH /v2/cobranza/pagos/{id}/ubicacion`, cuerpo `lat`, `lon`,
  `precision_m`, `fix_at`, `origen` (`antes|despues`), todos obligatorios. Una
  transacción corta en WAIT: `SELECT … WITH LOCK` → lectura → decisión pura
  (`domain.DecidirUbicacion`) → `UPDATE` condicional → C2 → commit. Sin
  coordenada efectiva escribe coordenadas y metadatos; con la misma (±1e-5°)
  completa solo los metadatos vacíos; con otra, 409 sin escribir. 200 repetible,
  404, 409 `pago_ubicacion_distinta`, 422, 503 `pago_ubicacion_no_confirmada`.
  El cuerpo del POST NO cambia (DisallowUnknownFields).
- **Nunca escribe:** DOCTOS_CC, FECHA, IMPORTE, DOCTO_CC_ID, IMPTE_DOCTO_CC_ID
  (C1). `UPDATED_AT`/`UPDATED_BY` van como parámetros desde Go.
- **Guardada por:** `TestUbicacionPago_E_COB_050_*` (ventfb, Firebird),
  `TestConstruirUpdateUbicacion_E_COB_050_*`, `TestEjecutarPlanUbicacion_E_COB_050_*`,
  `TestCompletarUbicacionPago_E_COB_050_*` (app), `TestPatchUbicacionPago_E_COB_050_*`
  (HTTP, golden byte a byte) y `TestPostPagos_E_COB_050_ElCuerpoDelPostNoAceptaCamposNuevos`.
  Rojo al revertir MEDIDO (api-frente4.md, tabla de mutantes a, c, e, h, i).
- **Límites conocidos, SIN resolver:** (1) no valida que el pago sea del cobrador
  autenticado, igual que E-VIS-115 (el POST y `GET /pagos/{id}` tampoco lo hacen;
  CREATED_BY se guarda pero ninguna política lo lee); no se inventó política.
  (2) El capturador de intentos fallidos (`failedintent`, prefijo
  `/v2/cobranza/pagos`, métodos POST/PATCH/PUT, statuses ≥ 400) capturará
  también los 404/409/422/503 esperados de este PATCH (LEÍDO,
  `failedintent.go` `defaults()`/`shouldCapture`); NO medido; decisión del dueño
  antes de desplegar (el cableado está vedado por la guardia).

### E-COB-051 · Un UPDATE de ubicación en MSP_PAGOS_RECIBIDOS no toca dinero y mueve el cursor del pago una vez

- **Nivel:** MEDIDO (dev, prueba con rollback) · **Estado:** IMPLEMENTADO, PENDIENTE
  DE COMPUERTA DESPUÉS
- **Medido:** antes/después del PATCH sobre un abono sembrado con `microsipseed`:
  `MSP_SALDOS_VENTAS` (SALDO, FECHA_ULT_PAGO, UPDATED_AT, TX_ID),
  `MSP_SALDOS_CHANGELOG`, importe y fecha del pago, `DOCTOS_CC` (FECHA, LAT, LON),
  `MSP_PAGOS_RECIBIDOS` (IMPORTE, FECHA, DOCTO_CC_ID, IMPTE_DOCTO_CC_ID) y
  `MSP_CFG_SYNC_EPOCH` (N y suma): **iguales**. `MSP_PAGOS_VENTAS.TX_ID` pasa a la
  transacción del PATCH, `UPDATED_AT` avanza y `MSP_PAGOS_CHANGELOG` +1. Segundo
  PATCH idéntico: nada se mueve (E-COB-053). **Control positivo:** en la misma
  prueba, `UPDATE DOCTOS_CC SET LAT` sí mueve `MSP_SALDOS_VENTAS` y su changelog.
- **Guardada por:** `TestUbicacionPago_E_COB_051_AplicadoNoTocaDineroYMueveElCursorUnaVez`.
  Rojo al escribir también DOCTOS_CC: MEDIDO (mutante c).
- **Sin medir:** producción; si Cxc.exe o el legado Node leen `MSP_CHANGE_LOG`
  (crece 1 fila por PATCH efectivo).

### E-COB-052 · C2: si el recálculo del pago no corrió en la transacción del PATCH, el PATCH falla

- **Nivel:** MEDIDO (dev, dos conexiones) · **Estado:** IMPLEMENTADO
- **Medido:** con la fila de `MSP_PAGOS_VENTAS` del pago tomada por otra
  transacción y el PATCH en NO WAIT, el `UPDATE` responde "1 fila" (el trigger
  se traga el conflicto, MEDIDO por la compuerta ANTES) pero `TX_ID` no es el de
  la transacción: el repo devuelve `pago_ubicacion_no_confirmada` (503), nada
  queda escrito. **Control positivo:** la misma fila sin bloqueo pasa C2.
- **Guardada por:** `TestUbicacionPago_E_COB_052_C2_FilaDeCacheBloqueadaEnNoWaitFalla`.
  Rojo al quitar la verificación: MEDIDO (mutante b; la prueba escribió y su
  cleanup condicional restauró la fila, verificado con un conteo).
- **Sin medir:** el caso "el otro hace COMMIT mientras el recálculo espera" (exige
  un commit en una base desechable); el repo en WAIT (el modo real) no pasa por
  esta rama salvo que ese caso trague el error, que C2 cubriría igual.

### E-COB-053 · C4: sin nada que completar no se emite ningún UPDATE

- **Nivel:** MEDIDO (dev) · **Estado:** IMPLEMENTADO
- **Por qué:** un UPDATE de 1 fila re-entrega el pago aunque no cambie nada
  (X6b de la compuerta ANTES). `DecidirUbicacion` devuelve `AccionNada` y el repo
  no ejecuta SQL.
- **Guardada por:** la segunda mitad de E-COB-051 (TX_ID de la caché sigue en 1),
  `TestDecidirUbicacion_E_COB_050_E_COB_053_*`, `TestProperty_DecidirUbicacion_E_COB_050_Idempotente`.
  Rojo al emitir el UPDATE sin cambio: MEDIDO (mutante e).

### E-COB-054 · La proyección entrega la coordenada de MSP_PAGOS_RECIBIDOS cuando DOCTOS_CC no trae un par válido

- **Nivel:** MEDIDO en dev; **producción SIN medir (C8)** · **Estado:** IMPLEMENTADO
- **Qué cambia:** `selectPagoColsP` agrega DOS columnas al final (LAT y LON de la
  misma fila MIN(ID) de MSP_PAGOS_RECIBIDOS por IMPTE_DOCTO_CC_ID, subconsultas
  escalares); `pagoFromClause` y el digest no cambian; el par se decide en Go
  (`coordenadasDelPago`: par de DOCTOS_CC si ambos válidos con `scanCoordinate`;
  si no, el de RECIBIDOS; si no, nil). El WHERE de lo entregado no cambia, no se
  sube `sync_epoch`.
- **Medido:** paridad de VALOR sync = by-ids en seis combinaciones (dc válido/pr
  NULL; dc NULL/pr válido; dc '0'/'0.0'/pr válido; dc válido/pr distinto gana dc;
  dc con la mitad vacía no se mezcla con pr; nada válido); tras el PATCH el pago
  vuelve a entregarse por encima del cursor anterior CON la coordenada; digest
  N, XOR y SUM idénticos. Pruebas previas de paridad de ids, `TestSync_GoldenSnapshot`
  y los goldens E-INF-030 de pagos y ventas siguen verdes.
- **Guardada por:** `TestUbicacionPago_E_COB_054_*`. Rojo al quitar el fallback:
  MEDIDO (mutante d: 4 de 7 subcasos y la prueba de llegada).
- **Sin medir:** el caso lápida (pago sin DOCTOS_CC y con RECIBIDOS); el conteo de
  producción de la consulta de S11 (C8) y el desfase de la caché (C8).

### E-COB-055 · C6: el PATCH detrás de un bloqueo ajeno tiene techo y no cancela el contexto

- **Nivel:** MEDIDO (dev) · **Estado:** IMPLEMENTADO
- **Qué:** `firebird.WithStatementTimeout` (5 s en producción): el SERVIDOR corta
  la sentencia (`firebird_timeout`, 503) y deja sana la conexión; no hay
  `context.WithTimeout` a mitad de sentencia (envenena el pool).
- **Medido:** con la fila de `MSP_PAGOS_RECIBIDOS` bloqueada con `WITH LOCK` por otra
  conexión (liberada a los 4 s) y techo de 1 s, el PATCH fue cortado a los
  1.28 s con `firebird_timeout` (503) y no escribió. **Control positivo:** sin
  techo esperaría los 4 s y escribiría.
- **Guardada por:** `TestUbicacionPago_E_COB_055_C6_ElPatchEnWaitTieneTecho`.
- **Sin medir:** el rojo al revertir (no hay mutante limpio: quitar el techo hace
  esperar al desbloqueo y la prueba falla por `assert.Less`/`ErrorAs`, pero no
  se corrió); el techo de 5 s bajo carga real.

### E-COB-056 · La ficha de desempeño decide la coordenada del abono por par y con el cero inválido

- **Nivel:** MEDIDO (dev) · **Estado:** IMPLEMENTADO
- **Antes:** `primeraCoordenada` por componente y aceptando "0": un `DOCTOS_CC '0'`
  le ganaba a una captura válida. **Ahora:** `parCoordenadas` = misma regla que la
  proyección del sync. Una fila con par válido en DOCTOS_CC no cambia.
- **Guardada por:** `TestActividadesRepo_E_COB_056_CoordenadaPorParConCeroInvalido`
  (5 casos); las 14 pruebas previas de `TestActividadesRepo_*` siguen verdes.
  Rojo al volver a la regla por componente: MEDIDO (mutante f, 3 de 5).

### E-COB-057 · El detalle de pago de clientes usa la misma regla y el comentario "DOCTOS_CC has no LAT/LON" era falso

- **Nivel:** MEDIDO (dev) · **Estado:** IMPLEMENTADO, **cambio visible para oficina**
  (decide el dueño)
- **Qué cambia:** `queryPagoDetalle` lee `p.LAT, p.LON` de DOCTOS_CC (VARCHAR(100);
  la columna existe, la compuerta ANTES midió 736,862 pagos con coordenada). Un
  pago de oficina con coordenada en DOCTOS_CC y sin captura de la app pasa de
  "sin ubicación" a mostrarla; un par de RECIBIDOS con '0' deja de mostrarse como
  (0,0). El `origen` NO cambia: sigue saliendo solo de las columnas MSP_*.
- **Guardada por:** `TestClientesRepo_ObtenerPagoDetalle_E_COB_057_CoordenadaPorPar`
  (6 casos). Rojo al quitar DOCTOS_CC del detalle: MEDIDO (mutante g).

### E-COB-058 · Propiedades de la decisión de ubicación

- **Nivel:** MEDIDO (unitario, `rapid`) · **Estado:** IMPLEMENTADO
- `DecidirUbicacion`: idempotente (aplicar dos veces = una), nunca sobrescribe una
  coordenada existente, monótona, la tolerancia es exacta en enteros de 1e-7° (100
  unidades coinciden, 101 no). `ValidarUbicacionPago`: nunca acepta NaN/Inf, fuera
  de rango ni 0,0.
- **Guardada por:** `TestProperty_DecidirUbicacion_E_COB_050_*`,
  `TestProperty_ValidarUbicacionPago_E_COB_050_*`, `TestDecidirUbicacion_E_COB_050_E_COB_053_Casos`.
  Rojo al hacer que sobrescriba: MEDIDO (mutante h).

### E-COB-059 · Migración 000071

- **Nivel:** MEDIDO (forma, y dev) · **Estado:** APLICADA EN DEV, NUNCA EN PRODUCCIÓN
- Seis `ALTER TABLE … ADD` nullable (`UBICACION_PRECISION_M NUMERIC(7,2)`,
  `UBICACION_FIX_AT TIMESTAMP`, `UBICACION_ORIGEN VARCHAR(10)` ASCII) en
  MSP_PAGOS_RECIBIDOS y MSP_VISITAS. Sin DEFAULT, trigger, CHECK ni procedimiento
  (CLAUDE.md §1). Aplicada en dev tras `make fb-snapshot NAME=antes-ubic-000071`;
  `fb-migrate-down` + `fb-migrate-up` verificados.
- **Guardada por:** `TestMigracion000071_E_COB_059_*` (forma del up y del down,
  con control positivo de lo prohibido). El código de visitas NO se tocó: las
  columnas de MSP_VISITAS quedan listas para E-VIS-117 (extensión del PATCH de
  visitas), que no forma parte de este frente.

### E-COB-063 · Las pruebas de DeleteOlderThan purgaban el changelog de pagos de la BD compartida

> Número: `E-COB-060` y `E-COB-061` ya los usa la rama
> `test/fotos-reenvio-medicion` y su plan deja `E-COB-062` como posible; por eso
> este salta al 063.

- **Nivel:** MEDIDO (dev) · **Estado:** CERRADA (sólo pruebas; el código de producción no cambió)
- **Qué:** `TestPagosChangelogRepo_DeleteOlderThan`
  (`changelog_repo_integration_test.go:219` en `7e80a873`) y
  `TestDeleteOlderThan_RespectsCommitAt` (`changelog_repo_test.go:267`) llamaban
  `PagosChangelogRepo.DeleteOlderThan(ctx, cutoff=time.Now(), 1000)` fuera de
  toda transacción de prueba. El DELETE (`changelog_repo.go:85-108`,
  `SELECT FIRST ? SEQ_ID … WHERE COMMIT_AT < ?`) hace commit y alcanza **toda**
  fila anterior al cutoff, no sólo las de la prueba.
- **Medido (antes, compuerta independiente, 2026-12-09 18:13 CST, dev):** la
  prueba de integración se llevó 108 filas de `MSP_PAGOS_CHANGELOG` → 0: 107
  ajenas y una de control. La segunda prueba tiene el mismo patrón (LEÍDO).
  Ninguna prueba purga `MSP_SALDOS_CHANGELOG`.
- **Arreglo:** fechas fijas UTC — filas viejas en 2000-01-01, nuevas en
  2000-01-03, cutoff 2000-01-02 — y una guardia
  (`requirePurgaSoloAlcanzaFilasDeLaPrueba`) que cuenta las filas con
  `COMMIT_AT < cutoff` y hace `t.Fatalf` **sin borrar** si hay alguna que no sea
  de la prueba. `deleted` se afirma exacto (antes `>=` o descartado). Borde: una
  fila con `COMMIT_AT == cutoff` sobrevive. Las limpiezas de los helpers borran
  por `SEQ_ID` y reportan el error en vez de descartarlo.
- **Medido (después, 2026-12-09 18:15–18:16 CST, dev):** con una fila de
  control ajena (`SEQ_ID=13220015`, `COMMIT_AT` = ahora − 2 días) el changelog
  tenía 1 fila antes de correr las dos pruebas y 1 después; la de control
  seguía presente. Igual tras correr todas las pruebas de changelog del paquete
  (`ChangelogRepo|TestProp|DeleteOlderThan`, verdes). Luego se borró sólo la de
  control (1 fila) y la tabla quedó en 0.
- **Control positivo de la guardia:** pasándole una fila propia de menos (simula
  una ajena) la prueba aborta con "alcanzaría 5 filas y la prueba sólo insertó
  4" y no llama al DELETE.
- **Rojo al revertir:** cambiar `COMMIT_AT < ?` por `COMMIT_AT <= ?` en
  `DeleteOlderThan` pone roja `TestPagosChangelogRepo_DeleteOlderThan_E_COB_063`
  (`deleted` 6 ≠ 5 y la fila del borde desaparece). MEDIDO 2026-12-09, revertido.
- **Guardada por:** `TestPagosChangelogRepo_DeleteOlderThan_E_COB_063`,
  `TestDeleteOlderThan_RespectsCommitAt_E_COB_063`.
- **Sin medir:** que ningún otro paquete escriba filas con `COMMIT_AT` del año
  2000 en paralelo (la guardia lo detectaría salvo en la ventana entre contar y
  borrar); `SaldosChangelogRepo.DeleteOlderThan` no tiene prueba de integración.

### E-COB-064 · La purga del changelog nunca terminó en producción y, mientras corría, frenaba la entrega

- **Nivel:** MEDIDO (producción y dev) · **Estado:** CERRADA por E-COB-065
- **Qué:** `PagosChangelogRepo.DeleteOlderThan` y `SaldosChangelogRepo.DeleteOlderThan`
  (`internal/cobranza/infra/ventfb/changelog_repo.go:91-98` y `:176-183` en `7e80a873`),
  llamados cada hora por `Reconciler.pruneChangelogs` (`internal/cobranza/app/reconcile.go:311-345`)
  con `ChangelogPruneMaxPerCall: 50_000` (`cmd/api/cobranza_wiring.go:229-231`), emitían
  `DELETE … WHERE SEQ_ID IN (SELECT FIRST ? SEQ_ID … WHERE COMMIT_AT < ? ORDER BY SEQ_ID)`.
- **Medido en producción (2026-12-14 ~14:40-15:05 CST, `MUEBLERA_SNP.FDB`, FB 5.0, sólo lectura,
  archivo `medicion-prod-20261214.md` del dueño):**
  - `api.log` desde el arranque del 2026-12-10 11:31: `changelog_prune_failed` = **197**,
    `changelog_pruned` = **0**. Cada falla con `duracion_ms≈600000` y
    `firebird_timeout … Attachment level timeout expired` (pagos a :41, saldos a :51 de cada hora).
  - `PLAN (MSP_PAGOS_CHANGELOG ORDER PK_…)` dentro, `PLAN (MSP_PAGOS_CHANGELOG NATURAL)` afuera:
    la subconsulta se reevalúa por cada fila del recorrido natural.
  - Pagos: ~22.3 M filas (SEQ_ID 126,762 → 22,395,238), 38,141 de los últimos 7 días. Saldos:
    1,791,515 filas, 45,448 de los últimos 7 días. Es decir, casi todo es purgable y nunca se purgó.
  - El watermark exacto del código (`MIN(MON$TRANSACTION_ID) … MON$STATE=1 AND MON$READ_ONLY=0`)
    era **la transacción del DELETE en curso** (att 67722, iniciada 14:41:37): mientras dura la
    purga, el listener y el sync por cursor (`TX_ID < watermark`) no ven nada escrito después.
    Dos purgas de 10 min por hora ≈ 20 min de cada hora con la entrega frenada.
  - OST fijo desde el 2026-12-10 (`MON$OLDEST_SNAPSHOT 54194306`, transacciones de otros programas):
    las versiones borradas no se recolectan mientras siga así.
- **Medido en dev (2026-12-14 15:01-15:20 CST, `mueblera-firebird`, FB 4.0.2), tabla sintética
  `MSP_TMP_PURGA_E065*` con el mismo esquema e índices que `MSP_PAGOS_CHANGELOG`, 95 % de filas
  viejas, `FIRST 5000`, `SET STATS ON`; las tablas se borraron al final:**

  | Filas en la tabla | DELETE viejo (1 llamada) | Fetches |
  |---|---|---|
  | 10,000 | 81.6 s | 77,468,993 |
  | 20,000 | 155.6 s | 175,768,249 |
  | 40,000 | 383.2 s | 398,451,757 |
  | 100,000 | **> 300 s** (cortado por `STATEMENT TIMEOUT 300`) | 331,591,998 al cortar |

  Mismo plan que en producción (`ORDER PK` dentro, `NATURAL` afuera). El costo crece con
  filas × tamaño del lote; con 22 M filas no hay timeout que alcance.
- **Contradice:** el comentario de `DeleteOlderThan` ("usa un sub-SELECT con FIRST para limitar
  el scan") — el FIRST limita la subconsulta, no el recorrido de afuera.
- **Guardada por:** `TestPagosChangelogRepo_E_COB_064_LaPurgaNoEsCuadratica` (20,000 filas en la
  transacción de prueba, cada lote < 10 s). Rojo al volver al DELETE viejo: MEDIDO (mutante M1 en
  E-COB-065).
- **Sin medir:** que la inversión de `UPDATED_AT` durante esas ventanas haya hecho perder algún
  pago (INFERIDO en la compuerta 1; lo volvería MEDIDO cruzar los pagos con `TX_ID` cercano a las
  ventanas :41/:51 contra lo que recibió cada teléfono).

### E-COB-065 · La purga va por lotes acotados por la PK, con cota inferior que avanza y presupuesto por pasada

- **Nivel:** MEDIDO (dev; producción sólo el tope y el plan) · **Estado:** IMPLEMENTADO, sin desplegar
- **Corregida por E-COB-068** (compuerta 2, mismo día): el rango ya no se elige en la transacción
  de escritura sino en una de sólo lectura con techo de 5 min, y el DELETE es `[min, tope]`, no
  `(cota, tope]`. Lo de abajo describe la primera versión y se conserva como se escribió.
- **Qué cambia:** el puerto pasa de `DeleteOlderThan(cutoff, max)` a
  `DeleteBatchOlderThan(cutoff, afterSeq, batchSize) → {Found, UpperSeq, Deleted}`
  (`internal/cobranza/ports/outbound/changelog.go`). Cada lote, en su propia transacción corta
  (`deleteChangelogBatch`, `changelog_repo.go:98`):
  1. `tope = MAX(SEQ_ID)` de los primeros `batchSize` con `SEQ_ID > afterSeq AND COMMIT_AT < cutoff`
     (`:62`); `NULL` → `Found=false`, terminó.
  2. `DELETE … WHERE SEQ_ID > afterSeq AND SEQ_ID <= tope AND COMMIT_AT < cutoff` (`:80`).
  Techo de servidor de 30 s por sentencia (`:55`) para que un lote anómalo nunca sostenga la
  transacción —y el watermark— hasta los 600 s.
  El reconciliador (`runPruneBatches`, `reconcile.go:399`) repite lotes de **5,000** por tabla
  hasta `Found=false` o hasta agotar **90 s** por tabla y pasada; pasa el tope de cada lote como
  cota inferior del siguiente y la **conserva en memoria entre pasadas** (`pruneFloor`, `:146`),
  así que la siguiente pasada sigue donde quedó. El conjunto borrado es el mismo
  (`COMMIT_AT < ahora − 7 días`).
  Log por tabla: `cobranza.changelog_pruned` (INFO) o `cobranza.changelog_prune_failed` (WARN)
  con `deleted`, `batches`, `pending`, `duration_ms`, `floor_seq_from/to`, `cutoff` y, si falló,
  `error`. Lo que borraron los lotes confirmados antes de una falla queda borrado y se reporta.
- **Medido en producción (2026-12-14, sólo lectura):** el tope
  `SELECT MAX(SEQ_ID) FROM (SELECT FIRST 5000 … WHERE COMMIT_AT < c ORDER BY SEQ_ID)` = 0.005 s,
  242 lecturas; `PLANONLY` del `DELETE … WHERE SEQ_ID <= tope AND COMMIT_AT < c` =
  `PLAN (MSP_PAGOS_CHANGELOG INDEX (PK_MSP_PAGOS_CHANGELOG))`.
- **Medido en dev (2026-12-14, tabla sintética de 100,000 filas, 95,000 viejas):** 19 lotes de
  5,000: tope ≈ 0.008-0.013 s (10,063 fetches), DELETE ≈ 0.014-0.022 s (15,018 fetches), COMMIT
  ≈ 0.03 s; las 95,000 filas en **1.66 s** de reloj (isql incluido), contra > 300 s sin terminar
  del DELETE viejo sobre la misma tabla. Con 10 k y 20 k filas, un lote nuevo: 0.008 s + 0.014 s.
  **Control positivo:** la misma tabla con el DELETE viejo reproduce el plan y el timeout de
  producción (E-COB-064).
- **Medido en dev, cota inferior con el OST fijo (2026-12-14 15:12 CST):** con una transacción
  SNAPSHOT abierta en otra conexión (el OST de dev ya estaba fijo en 23056507, anterior a las
  borradas), tras purgar 95,000 filas por lotes: el siguiente tope **con** cota (`SEQ_ID > 195000`)
  costó 0.009 s / 10,065 fetches; **sin** cota (`SEQ_ID > 0`) 0.202 s / 402,067 fetches, porque
  recorre las 95,000 versiones borradas que no se pueden recolectar. Crece lineal con la basura:
  con los ~22 M de producción, un lote sin cota recorrería del orden de 10⁸ fetches (INFERIDO).
- **Medido en dev, integración (Go, `WithTestTransaction`, todo revertido):** 20,000 filas en
  4 lotes de 5,000, 0.10-0.21 s cada uno (`TestPagosChangelogRepo_E_COB_064_LaPurgaNoEsCuadratica`).
  Antes y después de toda la corrida: `MSP_PAGOS_CHANGELOG` 1,296 filas, `MSP_SALDOS_CHANGELOG`
  1,338, cero con `COMMIT_AT` del año 2000.
- **Guardada por:** `TestPagosChangelogRepo_E_COB_065_LotesPorRango`,
  `TestSaldosChangelogRepo_E_COB_065_LotesPorRango` (7 viejas en lotes 3+3+1, borde y nuevas
  sobreviven; primera prueba de integración de la purga de saldos),
  `TestPagosChangelogRepo_E_COB_065_CotaInferior`, `TestSaldosChangelogRepo_E_COB_065_CotaInferior`,
  `TestPruneChangelogs_E_COB_065_*` (7 unitarias: fin con NULL, presupuesto y continuación,
  primer lote siempre, error a mitad, tablas independientes, tope que no avanza, ctx cancelado),
  `TestReconcilerConfig_ApplyDefaults_ChangelogPruneLote_E_COB_065`, y las dos de E-COB-063, que
  ahora purgan con lotes de 2. La guardia de E-COB-063 se extendió a
  `requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx` (dentro de la transacción de prueba y para ambas tablas).
- **Mutaciones (MEDIDO 2026-12-14, cada una revertida y verificada con `cmp`):**
  - M1, volver al `DELETE … IN (SELECT FIRST …)`: `LaPurgaNoEsCuadratica` ROJA a los 31 s con
    `firebird_timeout` en el primer lote.
  - M2b, quitar `SEQ_ID > ?` del DELETE: `CotaInferior` (pagos y saldos) ROJAS, `Deleted:3` ≠ 1.
  - M2c, quitar `SEQ_ID > ?` del tope: `CotaInferior` ROJAS, `Deleted:0` ≠ 1.
  - M2d, el bucle pasa siempre 0 como cota: 4 de las `TestPruneChangelogs_E_COB_065_*` ROJAS.
- **Sin medir:**
  - **Duración real de un lote en producción con el OST fijo** y 22 M de filas: sólo se midieron
    el tope (0.005 s) y el plan del DELETE. El DELETE de 5,000 filas en producción (índices PK y
    TX_ID, otras conexiones, caché de 2,048 páginas) no se ejecutó.
  - Cuántas pasadas tarda en ponerse al día: a la tasa de dev serían minutos; con la de producción
    desconocida, del orden de 22 M / (5,000 × lotes por 90 s) pasadas horarias.
  - La primera pasada tras **cada reinicio** arranca en 0 y, con el OST fijo, recorre una vez la
    basura acumulada; ese lote podría acercarse a los 30 s y fallar (se reintenta cada hora, sin
    sostener nada más de 30 s). INFERIDO.
  - Filas con `SEQ_ID` ≤ cota y `COMMIT_AT` ≥ cutoff al momento del lote (una sentencia que tomó
    su `SEQ_ID` antes que otra con `CURRENT_TIMESTAMP` anterior) quedan sin purgar hasta el próximo
    reinicio. Son de hace 7 días: el listener ya no las lee (lee `SEQ_ID > cursor`); sólo ocupan
    espacio. INFERIDO de cómo se asignan `SEQ_ID` (GEN_ID) y `COMMIT_AT` (CURRENT_TIMESTAMP) en
    las migraciones 000023/000024.
  - Que cada lote fije el watermark ~1 s en vez de 600 s es INFERIDO de la duración medida en dev.

### E-COB-066 · El arranque del API dependía de que MaxSeqID respondiera en menos de 15 s

- **Nivel:** MEDIDO (producción) y LEÍDO · **Estado:** CERRADA por E-COB-067
- **Qué:** `FbEventListener.Start` (`fb_event_listener.go:194` en `7e80a873`) corría el probe del
  watermark y los dos `MaxSeqID` dentro del `OnStart` de fx, con un `initCtx` de 10 s que el driver
  ignora (cancelación desacoplada) y el `StartTimeout` de 15 s de fx compartido con todos los
  hooks. Si `MaxSeqID` fallaba, `Start` devolvía error y fx no arrancaba; si tardaba > 15 s, fx
  mataba el proceso.
- **Medido en producción:** `MaxSeqID` de pagos tardó **4,472 ms** con caché tibia
  (`api.log`, 2026-12-10 11:31:45); `SELECT MAX(SEQ_ID)` sin filtro **3.35 s**, 346,889 lecturas
  (2026-12-14). Un arranque en frío con `MaxSeqID` lento tumbó el API (incidente, informe de la
  compuerta 1; no se re-midió aquí): según el commit `2e43cd4c`, su `api.log` terminaba en
  `lifecycle: starting component=fb-event-listener` porque fx usaba `NopLogger`.
- **Trampas LEÍDAS en `7e80a873`:** `handleEvent` con mapa nil truena al escribir (`:421`); con
  mapa vacío lee 0 y re-publica todo el changelog (`:380-383`); el sondeo supone el cursor
  inicializado (`:485-490`); `TestListener_Start_MaxSeqIDFailure_ReturnsError`
  (`fb_event_listener_test.go:1150`) exigía el error en `Start`.
- **Guardada por (el cableado de `2e43cd4c`):** `TestAppOptions_E_COB_066_FxLoggerEsElDelAPI`,
  `TestProvideFxEventLogger_E_COB_066_EscribeLaFallaEnElLog`, `TestServeCmd_E_COB_066_ArrancaConRunApp`
  (`cmd/api/fx_logger_wiring_test.go`). Rojo MEDIDO 2026-12-14: con `fx.NopLogger` en
  `appOptions` (M6) cae la primera; con `app.Run()` en `serveCmd` (M7) cae la tercera.

### E-COB-067 · El listener inicializa su cursor en segundo plano y no entrega nada antes

- **Nivel:** MEDIDO (unitario) · **Estado:** IMPLEMENTADO, sin desplegar
- **Qué:** `Start` (`fb_event_listener.go:203`) ya no consulta Firebird: lanza una goroutine que
  inicializa el cursor con reintento (`initCursorWithRetry`, `:257`; mismo backoff 1-2-4-8-16-30 s
  de la reconexión, techo de servidor de 60 s por sentencia, `:179`) y **sólo tras un init exitoso**
  arranca, desde esa misma goroutine, el sondeo del watermark y el bucle de eventos. Guarda de
  "inicializado" (`lastSeenSeq != nil`) al inicio de `handleEvent` (`:428`) y de
  `probeWatermarkOnce` (`:581`); la escritura del cursor también verifica el mapa. Cada `Start`
  reinicia el cursor a nil. `Stop` cancela el reintento y espera por el `wg`. Log:
  `fb_event_listener.init_failed` (WARN) por intento, `fb_event_listener.init_still_failing`
  (ERROR) cada 10 fallas seguidas (~2.5 min y luego ~5 min con el backoff por defecto),
  `fb_event_listener.initialized_cursor` (INFO) con `attempts` y `elapsed`.
- **Guardada por:** `TestListener_E_COB_067_StartRegresaYaConMaxSeqIDLento`,
  `…_StopDuranteElReintentoNoCuelga`, `…_StopDuranteMaxSeqIDNoCuelga`,
  `…_TrasReintentosEntregaNormal`, `…_SiTardaMuchoLogDeError`, `…_UnNuevoStartReiniciaElCursor`
  (`fb_event_listener_init_test.go`) y `TestListener_Start_MaxSeqIDFailure_E_COB_067_NoFallaYReintenta`,
  que reemplaza a la de `:1150`.
- **Mutaciones (MEDIDO 2026-12-14, revertidas y verificadas con `cmp`):** M3, sin guarda en
  `handleEvent`: `StartRegresaYaConMaxSeqIDLento` ROJA ("se publicó [77] antes de inicializar el
  cursor"); M4, el bucle arranca antes del init: ROJA ("el bucle de eventos arranca después del
  init") más otras 6; M5, sin guarda en el sondeo: ROJA ("antes del init el sondeo no corre").
- **Comportamiento que cambia y hay que saber:** mientras el cursor no existe el listener **no
  entrega** por SSE (antes el API ni siquiera arrancaba). Lo escrito entre el arranque y el init
  queda por debajo del cursor y no se empuja por SSE —igual que lo escrito mientras el proceso
  estaba caído—; el sync por cursor del teléfono lo trae. No se agregó un aviso sintético `[]` al
  terminar el init. INFERIDO de `handleEvent`/`MaxSeqID`; lo volvería MEDIDO un arranque en dev con
  `MaxSeqID` lento observando el SSE.
- **Sin medir:** el arranque real en producción con caché fría; si el techo de 60 s por intento
  basta para el `MaxSeqID` frío (el incidente sólo dice > 15 s).

### E-COB-068 · Tras un reinicio la cota vuelve a 0: el rango se elige en sólo lectura y el DELETE empieza en el primer candidato vivo

- **Nivel:** MEDIDO (dev) · **Estado:** IMPLEMENTADO, sin desplegar
- **Hallazgo de la compuerta 2 (H1):** con la cota en 0 tras un reinicio y el OST fijo, el primer
  tope recorre todos los registros borrados no recolectados; en la versión de E-COB-065 eso corría
  en la transacción de ESCRITURA con techo de 30 s: si no cabía, el lote fallaba cada hora para
  siempre, y cada intento fijaba el watermark 30 s.
- **Medido en dev (2026-12-14 ~16:00 CST, FB 4.0.2, tabla sintética `MSP_TMP_PURGA_E068`, borrada
  al final):** 1,060,000 filas (1,050,000 viejas); se purgó el primer millón en 200 lotes
  confirmados con el OST fijo (`MON$OLDEST_SNAPSHOT` 23059403, anterior a todas las borradas). Luego,
  con la cota en 0:

  | Sentencia | Tiempo | Fetches |
  |---|---|---|
  | rango `MIN/MAX` desde cota 0 (sólo lectura) | 0.81-0.91 s | 2,027,578 |
  | rango con cota 1,000,000 | 0.007-0.010 s | 10,021 |
  | `DELETE (0, tope]` (diseño E-COB-065) | 0.578 s | 1,025,437 |
  | `DELETE [min, tope]` (diseño nuevo) | 0.013 s | 15,020 |

  El recorrido de la basura cuesta ~2 fetches por registro borrado y lo pagaban **las dos**
  sentencias, no sólo el tope. Extrapolado (INFERIDO) a los ~24 M que quedarían borrados en
  producción tras ponerse al día: ~20 s de rango en dev; en producción, con 2,048 páginas de caché
  y lecturas de disco, puede ser bastante más.
- **Arreglo** (`changelog_repo.go`):
  - `batchRange` (`:179`) elige `MIN, MAX` de los primeros n con `SEQ_ID > cota` en una
    transacción de **sólo lectura** (`MON$READ_ONLY = 1`, que `MinActiveTransactionID` excluye:
    no fija el watermark) con techo de **5 min** (`:65`).
  - El DELETE (`:93`) es `SEQ_ID >= min AND SEQ_ID <= tope AND COMMIT_AT < cutoff`, en su propia
    transacción de escritura con techo de **30 s** (`:57`): ya no cruza la basura entre la cota y
    el primer candidato.
- **Trampa del driver encontrada al hacerlo (MEDIDO, dev):** firebirdsql v0.9.19 corre el
  autocommit de una conexión en la ÚLTIMA transacción que abrió esa conexión
  (`connection.go:45-47`). Tras un `BeginTx(ReadOnly)` + `Commit`, un `pool.ExecContext` posterior
  que tomó esa conexión falló con `attempted update during read-only transaction` (lo vieron las
  pruebas de E-COB-063 al insertar). Por eso `withReadOnlyTx` (`:220`) fija una conexión, corre la
  transacción de sólo lectura y después abre y confirma una vacía de lectura-escritura para
  dejarla como el resto del pool; si eso falla, la conexión se descarta (`driver.ErrBadConn`).
  **Control positivo:** la misma prueba muestra que, sin restaurar, el autocommit siguiente tiene
  `MON$READ_ONLY = 1`. Nada más en el código abría transacciones de sólo lectura (grep de
  `ReadOnly` en `internal/`, 2026-12-14).
- **Si aun así falla:** si el rango desde 0 pasa de 5 min, la pasada termina con WARN y la cota no
  avanza; se reintenta cada hora con otra consulta de sólo lectura de hasta 5 min que **no** fija el
  watermark ni sostiene escrituras, y la tabla sigue creciendo como hoy hasta que el OST se mueva
  (un sweep recolecta la basura) o hasta persistir la cota (alternativa sin migración no hecha:
  requeriría escribir en una tabla `MSP_CFG_*` existente; decide el dueño).
- **H4 (compuerta 2):** el mutante del DELETE sin `COMMIT_AT < ?`, corrido por la compuerta con las
  pruebas de E-COB-063 que hacían commit, se llevó `MSP_PAGOS_CHANGELOG` de dev de 1,403 a 24 filas.
  Ahora esas pruebas purgan **dentro de `WithTestTransaction`**, arrancan con la cota justo debajo
  de sus propias filas, y su repo trae un hook que aborta cualquier etapa de la purga fuera de la
  transacción de prueba. **Verificado sin tocar tablas compartidas:** con la purga mutada a
  `context.Background()` ambas pruebas quedan ROJAS con "la etapa "range" de la purga corrió fuera
  de la transacción de prueba" y no se emite ningún DELETE (conteos antes y después: pagos 24,
  saldos 1,638).
- **H3 (compuerta 2), pruebas nuevas y su rojo (MEDIDO 2026-12-14, revertidas y verificadas con `cmp`):**
  - `TestChangelogPurga_E_COB_068_TechosPorEtapa`: rango con 5 min y DELETE con 30 s. ROJA sin el
    techo del DELETE (MH3a) y sin el del rango (MH3b).
  - `TestListener_E_COB_068_ElInitLlevaTechoDeServidorDe60s` (`fb_event_listener.go:309`): ROJA
    sin el techo (MH3c).
  - `TestListener_E_COB_068_UnStartAMitadDeUnEventoNoTruena`: un `Stop`+`Start` mientras un evento
    consulta el changelog deja el cursor en nil; la escritura (`advanceCursor`, `:522`, ahora con
    `defer` para que un pánico no deje el candado tomado) no truena ni resucita el cursor viejo.
    ROJA sin el chequeo (MH3d, "should not panic").
  - `TestChangelogPurga_E_COB_068_ElRangoSeEligeEnTxDeSoloLectura`: ROJA con `ReadOnly: false` (MH1a).
  - `TestChangelogPurga_E_COB_068_LaConexionVuelveDeLecturaEscritura`: ROJA sin la restauración (MH1b).
  - Siguen ROJAS con el diseño nuevo: M1 (DELETE viejo, `firebird_timeout` a los 30.6 s), M2b
    (DELETE sin cota inferior) y M2c (rango sin cota) en `CotaInferior`.
- **Re-revisión (2026-12-14), MEDIDO en dev, mutantes revertidos y verificados con `cmp`:**
  - H-A: el mutante `(COMMIT_AT < ? OR 1=1)` en el DELETE sobrevivía porque ninguna prueba ponía
    una fila nueva entre dos viejas. `Test{Pagos,Saldos}ChangelogRepo_E_COB_068_NuevaEntreViejasSobrevive`
    (vieja, nueva, vieja con `SEQ_ID` consecutivos, dentro de `WithTestTransaction` y con el hook que
    aborta cualquier etapa fuera de ella) quedan ROJAS con ese mutante (`Deleted:3` ≠ 2). Conteos de
    dev antes y después de correrlo: pagos 131, saldos 1,725.
  - H-B: un pánico dentro de `withReadOnlyTx` saltaba la restauración y la conexión volvía al pool
    de sólo lectura. Ahora un `recover` la descarta (`driver.ErrBadConn`) y re-lanza el pánico.
    `TestChangelogPurga_E_COB_068_PanicoEnLaConsultaDescartaLaConexion` queda ROJA sin el `recover`
    (la conexión sigue abierta con `MON$READ_ONLY = 1`).
- **Sin medir:** el rango desde 0 en producción con el OST fijo y ~24 M borrados; el costo real del
  `BeginTx`/`Commit` extra por lote (dos transacciones vacías más por lote en vez de una).

### E-COB-069 · El autocommit de una conexión hereda el aislamiento de su última transacción explícita

- **Nivel:** MEDIDO (dev, 2026-12-14, re-revisión independiente de E-COB-068) · **Estado:** ABIERTA
- **Qué:** firebirdsql v0.9.19 corre los `QueryContext`/`ExecContext` sin transacción de una
  conexión en la ÚLTIMA transacción que esa conexión abrió (`connection.go:45-47`; `Commit` sólo
  marca `needBegin`). Es la misma trampa que E-COB-068 cerró para la purga (sólo lectura), pero
  también pasa con el aislamiento: tras un `RunInSnapshotTx` (REPEATABLE READ), una lectura
  posterior sin transacción en esa conexión corre en snapshot y **ve datos rancios** (medido por la
  re-revisión).
- **Consumidores de `RunInSnapshotTx`** (enumerados por la re-revisión):
  `internal/cobranza/infra/ventfb/digest_query.go:39,76,137,173`,
  `internal/rutas/infra/rutasfb/cobranza_lote.go:170`,
  `internal/garantias/infra/garfb/garantia_repo.go:205`,
  `internal/analytics/infra/analyticsfb/repo.go:337`,
  y `internal/platform/firebird/transaction.go:55` (`RunInTxNoWait`: no es snapshot, pero deja la
  conexión con NOWAIT por el mismo mecanismo; lo listó la re-revisión).
- **Qué lo cerraría:** restaurar la transacción por defecto (READ COMMITTED lectura-escritura) en
  `cancelProofConn.ResetSession` (`internal/platform/firebird/driverwrap.go`), que corre cada vez
  que database/sql presta la conexión. No se tocó aquí: va aparte, con sus propias compuertas.
- **Sin medir:** qué lecturas sin transacción de producción llegan a caer en una conexión que
  acaba de usar un snapshot, y con qué frecuencia.

