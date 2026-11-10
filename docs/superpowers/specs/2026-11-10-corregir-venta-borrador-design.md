# Corregir una venta en borrador desde el teléfono — diseño

Fecha: 2026-11-10 · Estado: **diseño aprobado en conversación, sin código** ·
Repos: `msp-api` (`main`; producción corre `6809d286`) y `msp-app-kt`
(base `integra/apk-2210`).

Toca **ventas**, así que cuenta como dinero (CLAUDE.md §8): rigen las dos
compuertas y nada por debajo de MEDIDO justifica un cambio. Cada afirmación
de este documento lleva su nivel. Las líneas citadas se leyeron el
2026-11-10; donde dice LEÍDO, no se ejecutó nada.

---

## 1. Contexto y objetivo

El vendedor captura una venta local, la envía, y la oficina la revisa. Mientras
el servidor la tenga en `borrador`, el vendedor tiene que poder:

1. **corregirla** (datos, cliente, productos) y **agregarle fotos**;
2. ver **en la misma venta el motivo real** de cualquier falla, en español, y
   qué hacer;
3. usar **"Enviar pendientes"** y ver qué pasó;
4. ver **lista y detalle de ventas actualizarse solos** cuando algo se envía.

Ya existe la corrección de "nivel 2" (memoria `project_corregir_venta_enviada_nivel2`,
22-sep): el teléfono guarda en Room, levanta `CORRECCION_REMOTA_PENDIENTE` y
`RemoteSaleCorrectionWorker` manda tres peticiones (`PATCH /v2/ventas/{id}`,
`PATCH .../cliente`, `PUT .../lineas`). Está integrada en `integra/apk-2210`
(LEÍDO: `RemoteSaleCorrectionWorker.kt:304-316`). Lo que quedó **sin resolver**
de esa memoria y que este diseño cierra: la decisión abierta sobre la corrección
local rechazada, la pantalla de detalle que no se recompone, y el hecho de que
la consulta de estado del servidor nunca se conectó (ver D-9).

## 2. Diagnóstico re-verificado

App (`msp-app-kt`, rama `integra/apk-2210`):

| # | Defecto | Nivel | Dónde |
|---|---|---|---|
| 1 | Cualquier 4xx de la corrección (403, 404, 409, 422) se marca terminal `RECHAZADA_ESTADO` y la pantalla dice "La aplicó la oficina"; no se guarda código ni mensaje; no hay reintento. | LEÍDO | `workers/CorreccionRemotaClasificador.kt:72-122` (tabla y `when`), `RemoteSaleCorrectionWorker.kt:400-430` (sólo registra en log), `feature/ventaCorreccion/.../EstadoCorreccion.kt:183-185`, `TextosCorreccion.kt:53` |
| 2 | Al guardar dice "La venta se corrigió correctamente." aunque sólo se guardó en Room. | LEÍDO | `features/sales/screens/EditSaleScreen.kt:531-543` |
| 3a | La pantalla de corrección sólo **muestra** fotos, no permite agregarlas. | LEÍDO | `EditSaleScreen.kt:101-106, 213-216, 1135-1152` |
| 3b | Venta sin fotos: el subidor sale con `Result.failure()` **sin** `recordFailure`; queda `ENVIADO=0` sin motivo, contada como pendiente para siempre. Igual "sin vendedores" y "sin productos". | LEÍDO | `workers/PendingLocalSalesWorker.kt:262-272, 284-296, 309-318` |
| 4a | "Enviar Pendientes" muestra "Enviando N ventas pendientes..." siempre, antes de saber nada. | LEÍDO | `UnifiedSalesScreen.kt:462-484`, `BlankScreen.kt:207-218` |
| 4b | Reencola con `ExistingWorkPolicy.KEEP`: si ya hay trabajo encolado (esperando red o en backoff) el botón no hace nada. | LEÍDO | `workmanager/WorkManagerUtils.kt:231-248` |
| 4c | El botón cuenta `ENVIADO = 0` a secas (incluye fallos permanentes); el menú lateral cuenta `ENVIADO = 0 AND NOT LAST_UPLOAD_PERMANENT`. Dos números distintos. | LEÍDO | botón: `LocalSaleDataSource.kt:68-70` → `LocalSaleDao.getSalesByStatus`; menú: `LocalSaleDao.kt:40-47` (`observarSinSubir`) vía `data/menu/EstadoDeEnvioAdapter.kt:34`, `di/MenuLateralModule.kt:105` |
| 4d | No muestra resultado ni refresca el conteo (la lista de pendientes se carga una vez). | LEÍDO | `NewLocalSaleViewModel.kt:82-87, 381-400` |
| 5 | Lista y detalle cargan una sola vez (`suspend` + `MutableStateFlow`), no observan Room. El estado de corrección también es consulta única. | LEÍDO | `NewLocalSaleViewModel.kt:75-80, 89-93`; `UnifiedSalesScreen.kt:127-130`; `SaleDescriptionScreen.kt:65-66`; `feature/ventaCorreccion/ui/EstadoCorreccionViewModel.kt:22-36` |
| 6a | El banner de error sólo aparece si `LAST_UPLOAD_ERROR_MESSAGE` no está vacío: si el servidor no manda texto, no se ve nada. | LEÍDO | `UnifiedSalesScreen.kt:809-816` |
| 6b | Un `IOException` posterior graba `e.message` (texto del sistema, en inglés) encima del motivo del servidor: `recordFailure` sobrescribe sin precedencia, aunque el KDoc del DAO dice que la precedencia "es upstream". | LEÍDO | `PendingLocalSalesWorker.kt:636-645`; `RoomUploadFailureRepository.kt:24-33`; `LocalSaleDao.kt:90-95` |

Servidor (`msp-api`):

| # | Hecho | Nivel | Dónde |
|---|---|---|---|
| 7 | Editar header/cliente/líneas/vendedores exige `borrador` + `active` → 409 `venta_no_editable` "la venta no se puede editar en su estado actual". | LEÍDO | `internal/ventas/domain/venta.go:499-501` (`puedeEditarse`), `:825` y siguientes; `domain/errors.go:37-40` |
| 8a | Adjuntar imagen sólo rechaza canceladas; deja adjuntar en `revisada`, `aprobada` y aplicadas. Eliminar igual. | LEÍDO | `app/adjuntar_imagen.go:47-49`; `domain/venta.go:639-641, 670-673` |
| 8b | Sin idempotencia: el id de imagen lo inventa el servidor en cada petición (`uuid.New()`), así que un reintento crea otra fila y otro archivo. | LEÍDO | `infra/venthttp/handlers_imagenes.go:38`; el campo multipart sólo trae `file` y `descripcion` (`dto.go:514-517`) |
| 9 | Fotos piden `ventas:subir_imagenes` / `ventas:eliminar_imagenes`; editar pide `ventas:editar`. | LEÍDO | `handlers_imagenes.go:24, 73`; `handlers_ventas_edit.go:51, 80, 111, 137, 165, 200` |
| 10 | El 403 no lleva `code=`: `detail="permiso denegado"`, `errors[0].message="el principal no tiene el permiso requerido"`, `value=<permiso>`. El teléfono busca `code=` en `errors[].message` y no lo encuentra. | LEÍDO | `infra/venthttp/auth.go:27-43`; app `features/sales/upload/data/ProblemaDelServidor.kt:27-35` |
| 11 | No hay consulta barata de estado. La ficha `GET /v2/ventas/{id}` exige `ventas:ver` y carga el agregado completo (cabecera + 4 colecciones) más nombres de actores, zonas, fases y la zona de Microsip. | LEÍDO | `handlers_ventas.go:108-138`; `infra/ventfb/venta_repo.go:527-531` |

Hallazgos nuevos al re-verificar:

- **H-1** `marcarEstadoServidor` y `getVentasParaRefrescarEstado` existen en el
  DAO (`LocalSaleDao.kt:779-796, 900-915`) pero **no tienen ningún llamador
  fuera de pruebas** en `integra/apk-2210` (LEÍDO con `git grep`; control
  positivo: la misma búsqueda sí encuentra los llamadores de `observarSinSubir`).
  La constante `EstadoServidor.MAX_EDAD_ESTADO_MS` que cita
  `LocalSaleEntity.kt:130` no existe. O sea: hoy el teléfono **nunca** pregunta
  si la venta sigue en borrador antes de ofrecer "Corregir venta".
- **H-2** Producción (`6809d286`) **no es ancestro de `main`**: corre la rama
  `integra/e3-api-semanas`, que trae en ventas cambios que `main` no tiene
  (`auth.go:mapAppError` con detalles `linea.articulo`/`linea.combo`,
  `ErrVentaIDEnUso`, reglas de precio E-VEN-005..009). LEÍDO
  (`git merge-base --is-ancestor` falla; `git diff main 6809d286`). El servidor
  de este diseño se construye **sobre lo que corre producción**, no sobre `main`
  a secas (ver P-3).
- **H-3** La clave de almacenamiento de una imagen es determinista
  (`ventas/<venta_id>/<imagen_id><ext>`, `multipart.go:24-30`) y el servicio
  borra el blob en cualquier error posterior al `Store`
  (`adjuntar_imagen.go:84-90`). Hoy no se nota porque el id es nuevo cada vez;
  **en cuanto el id lo mande el teléfono**, un reintento concurrente que pierda
  la carrera borraría el archivo del ganador. El diseño lo prohíbe (S-3).
- **H-4** El escritorio sólo agrega/borra fotos dentro de su flujo de edición,
  que se ofrece sólo en `borrador`: LEÍDO
  `sistema-cobro-web/src/modules/ventasLocales/domain/entities/Venta.ts:102`,
  `application/usecases/guardarEdicionVenta.ts:107-130`. Restringir fotos a
  borrador **no debería** romperle nada; se confirma en la compuerta DESPUÉS.

## 3. Decisiones (dueño, 2026-11-10) y su porqué

| Id | Decisión | Porqué |
|---|---|---|
| D-1 | Al abrir una venta enviada, **con señal** se pregunta al servidor; sólo se ofrece "Corregir venta" si sigue en borrador y el usuario tiene permiso. **Sin señal** se deja corregir. | No ofrecer una acción que va a fallar; pero no castigar al vendedor en campo sin señal. |
| D-2 | Fotos **sólo en borrador**, igual que corregir; el servidor rechaza en otro estado y **no duplica** en reintentos (idempotencia por id de imagen). | Una foto agregada tras la aprobación no la revisa nadie; un reintento no puede inflar la evidencia. |
| D-3 | Corregir y agregar fotos exige **`ventas:editar`**, permiso general (cualquier venta en borrador). Sin él: "No tienes permiso para corregir esta venta". Revisar roles en producción es tarea del despliegue (sólo lectura). | Un solo permiso para una sola acción del usuario; evita que la corrección entre y las fotos no. |
| D-4 | Textos para el usuario en español, mínimos, con mayúscula inicial, sin punto final; nunca "ciclo". | Regla vigente de la app (`TextosCorreccion.kt:12-14`). |
| D-5 | La regla de negocio vive en el servidor; el teléfono pinta. | `feedback_logica_siempre_en_servidor`. |
| D-6 | En la app, el código nuevo va en `:core:*` / `:feature:*`. | `feedback_msp_app_kt_solo_arquitectura_nueva`. |
| D-7 | Sale en la versión siguiente a 2.21.0; se prueba en emulador contra el servidor de desarrollo antes de publicar. | — |

Decisiones de diseño tomadas aquí (no del dueño, justificadas en su sección):
D-8 endpoint nuevo de estado en lugar de la ficha (S-1); D-9 conectar la caché
`SERVER_*` que ya existe; D-10 qué pasa con la corrección local rechazada (A-5);
D-11 se **conserva** el código `venta_no_editable` (ver P-1).

---

## 4. Servidor (`msp-api`)

Ningún cambio de esquema: **no hay migración**. La tabla
`MSP_VENTAS_IMAGENES` ya tiene `PRIMARY KEY (ID)`
(`migrations-firebird/000002_create_ventas_tables.up.sql:222-235`), que es todo
lo que la idempotencia necesita; `MSP_VENTAS` ya tiene `SITUACION`, `ESTADO`,
`SINCRONIZACION` (000007) y `VERSION` (000064). Nada de lógica en BD (§1).

### S-1. Consulta barata: `GET /v2/ventas/{id}/estado-edicion`

**Se elige endpoint nuevo, no reutilizar la ficha.** Razones:

- **Costo.** La ficha hace 5 lecturas del agregado más 4 resoluciones de
  mejor esfuerzo, una de ellas contra Microsip (`handlers_ventas.go:120-137`).
  El teléfono la pediría cada vez que se abre una venta enviada. El endpoint
  nuevo es **un `SELECT` de una fila** por llave primaria.
- **Permisos.** La ficha exige `ventas:ver`; no está medido que el rol
  Vendedor lo tenga en producción (SUPUESTO). El estado lo debe poder
  preguntar quien vende.
- **Regla en el servidor.** La ficha devuelve `situacion` y el teléfono tendría
  que deducir "corregible"; aquí el servidor contesta la decisión ya tomada
  (D-5), con la misma función que usan los mutadores.
- **Caché.** Respuesta con `Cache-Control: no-store`: es una pregunta de "ahora
  mismo"; una respuesta vieja ofrecería corregir algo cerrado.

Contrato (Huma, `OperationID: "obtener-estado-edicion-venta"`):

```
GET /v2/ventas/{id}/estado-edicion
200 {
  "venta_id": "uuid",
  "situacion": "borrador|revisada|aprobada|cancelada",
  "sincronizacion": "pendiente|aplicada",
  "estado": "active|deleted",
  "version": 7,
  "corregible": true,               // borrador + active + permiso ventas:editar
  "motivo": "" | "venta_no_editable" | "venta_cancelada_inmutable" | "permiso_insuficiente",
  "mensaje": ""                     // español, minúscula, sin punto (CLAUDE.md §3); vacío si corregible
}
404 code=venta_not_found
403 code=permiso_insuficiente      // sólo si no tiene NINGUNO de ventas:ver / ventas:crear / ventas:editar
```

- Permiso de entrada: **cualquiera** de `ventas:ver`, `ventas:crear`,
  `ventas:editar` (helper nuevo `requireAnyPerm`). Si entra sin `ventas:editar`
  responde 200 con `corregible=false, motivo="permiso_insuficiente"`; así el
  teléfono pinta el mismo texto venga por 200 o por 403.
- Precedencia del `motivo`, igual que en los mutadores: cancelada →
  `venta_cancelada_inmutable`; no borrador → `venta_no_editable`; sin permiso
  → `permiso_insuficiente`. El estado va antes que el permiso para que un
  vendedor sin permiso no reciba "pide permiso" sobre una venta que de todos
  modos ya no se puede tocar.
- Dominio: exponer `(*Venta).PuedeEditarse()` (hoy privado, `venta.go:499`)
  **o** una función pura `domain.EvaluarEdicion(situacion, estado)` usada por
  el endpoint **y** por `puedeEditarse`, para que no puedan despegarse.
- Puerto/infra: `VentaRepository.FindEstadoEdicion(ctx, id)` con
  `SELECT ID, SITUACION, ESTADO, SINCRONIZACION, VERSION FROM MSP_VENTAS WHERE ID = ?`.

### S-2. Fotos sólo en borrador

- `domain.(*Venta).AdjuntarImagen` y `EliminarImagen` (`venta.go:639, 670`):
  primero `IsCanceled()` → `ErrVentaCanceladaInmutable` (se conserva, ya lo
  conocen los clientes), después `!puedeEditarse()` → `ErrVentaNoEditable`
  (409 `venta_no_editable`).
- `crear_venta_con_imagenes.go:182` llama `AdjuntarImagen` sobre una venta
  recién creada (siempre `borrador`): no cambia. Es el único otro llamador
  (LEÍDO con `grep`; control positivo: la búsqueda encuentra también los
  llamadores de `cobranza` y `visitas`, de otros agregados).
- **Carrera con aprobar.** El servicio lee la venta fuera de transacción
  (`adjuntar_imagen.go:44`). Dentro de la transacción del `INSERT` se toma
  `LockByID` (`venta_repo.go:332`, `SELECT ... WITH LOCK`, el mismo que usa
  aplicar) y se **vuelve a leer la situación** bajo el candado; si ya no es
  borrador → 409 y se borra el blob recién escrito. Que esto serialice contra
  `aprobar`/`revisar` en Firebird es **INFERIDO** (depende del aislamiento de
  la transacción); lo vuelve MEDIDO la prueba S-T5.
- No se usa `markUpdated`/`VERSION` para fotos: el comentario de
  `venta.go:542-545` dice que es deliberado que imágenes no muevan la versión,
  y moverla cambiaría el `If-Match` del escritorio sin necesidad.

### S-3. Idempotencia de fotos

- `POST /v2/ventas/{id}/imagenes` acepta un campo multipart **opcional** `id`
  (UUID). Sin él, el servidor genera uno como hoy (compatibilidad con el
  escritorio, que no lo manda — LEÍDO `HttpVentaEditAdapter.ts:85`).
- Con `id`:
  1. **Antes** de procesar ni escribir nada, se busca la imagen por id.
     - Existe **en esta venta** → `200` con el `ImagenDTO` existente. No se
       reprocesa, no se toca el blob. (Alta normal sigue siendo `201`.)
     - Existe **en otra venta** → 409 `imagen_id_en_uso` "el id de imagen ya
       pertenece a otra venta".
  2. Si no existe, flujo normal (procesar → `Store` → transacción con S-2 → `INSERT`).
  3. Si el `INSERT` choca con la llave primaria (dos reintentos simultáneos):
     se relee; si la fila es de esta venta → `200` con ella y **no se borra el
     blob** (la clave es la misma que la del ganador, H-3). Sólo se borra el
     blob en errores donde la fila no existe.
- La estatus 200 vs 201 la decide el handler; Huma necesita que la operación
  declare ambas respuestas.
- Eliminar ya es idempotente en efecto (borrar dos veces da 404 la segunda);
  el teléfono no borra fotos en este alcance.

### S-4. Permiso unificado

- `AdjuntarImagen` y `EliminarImagen` pasan a `requirePerm(cu, auth.PermVentasEditar)`.
- `ventas:subir_imagenes` y `ventas:eliminar_imagenes` **se quedan en el
  catálogo** (`auth/domain/permission_codes.go:66-68`) sin uso, para no romper
  la pantalla de roles ni asignaciones existentes; su retiro es P-2.
- **Antes de desplegar** (tarea del despliegue, sólo lectura en producción):
  listar los roles que tienen `ventas:subir_imagenes` o
  `ventas:eliminar_imagenes` **sin** `ventas:editar`, y los que tienen
  `ventas:crear` sin `ventas:editar`. Medido sólo en dev (memoria, 22-sep):
  `ventas:editar` lo tienen `super_admin` y `Vendedor`; `VendedorCobrador`
  ninguno. En producción: SUPUESTO.

### S-5. Errores estables y distinguibles

Forma de todos (Huma RFC 7807, ya vigente): `detail` = mensaje en español;
`errors[0].message = "code=<código>"` primero, como exige el comentario de
`mapAppError` en producción.

| HTTP | `code` | `detail` | Cuándo |
|---|---|---|---|
| 409 | `venta_no_editable` | la venta no se puede editar en su estado actual | ya no está en borrador (editar **y** fotos) |
| 409 | `venta_cancelada_inmutable` | no se puede modificar una venta cancelada | cancelada |
| 403 | `permiso_insuficiente` | no tienes permiso para realizar esta acción | falta el permiso; `errors[1]` = `{location:"permiso", value:"ventas:editar"}` |
| 422 | (los de validación existentes) | su mensaje | dato inválido |
| 409 | `imagen_id_en_uso` (nuevo) | el id de imagen ya pertenece a otra venta | S-3 |
| 412 | `venta_version_conflicto` | la venta cambió desde que la abriste | sólo con `If-Match` |

- `requirePerm` (`auth.go:27-43`) se cambia para emitir esa forma. Es
  **aditivo** para quien lee `status`: sigue siendo 403. Cambia el `detail`
  ("permiso denegado" → el nuevo) — consumidores a enumerar en la compuerta
  DESPUÉS (escritorio, app vieja: la app sólo usa el código HTTP para decidir,
  `CorreccionRemotaClasificador.kt:113-122`).
- **Se conserva `venta_no_editable`** y no se crea `venta_no_editable_estado`:
  apps 2.20/2.21 y el escritorio ya la conocen; renombrar rompe a quien
  compare el código. Ver P-1.

### S-6. Qué toca dinero / ventas y las dos compuertas (§8)

Todo S-2, S-3, S-4 cambia qué se escribe en una venta → **compuerta ANTES y
DESPUÉS obligatorias**, cada una con agente independiente. S-1 es lectura pura
pero decide qué ofrece la app sobre una venta → también pasa por ellas. S-5
cambia el cuerpo de respuesta de toda la superficie de ventas.

Afirmaciones que la compuerta ANTES debe re-derivar y **medir en dev** (hoy
LEÍDAS), registrándolas en `docs/evidencia/ventas.md` con el siguiente número
libre (mayor que el más alto entre `main` y la rama de producción —
**nunca** reutilizar):

1. `POST /imagenes` sobre una venta `aprobada` responde 201 y crea fila (8a).
2. Dos `POST /imagenes` con el mismo archivo crean dos filas y dos blobs (8b).
3. El 403 de ventas no trae `code=` (10).
4. Un reintento concurrente con id repetido, una vez aceptado el `id`, borraría
   el blob ganador (H-3) — se mide **con el cambio a medias** en una rama, para
   justificar el orden "no borrar en choque de llave".
5. El escritorio no llama `/imagenes` fuera de borrador (H-4) — en dev, con el
   escritorio, sobre una venta revisada.

Controles positivos obligatorios: para (1) y (2), la misma prueba sobre una
venta `borrador` debe dar 201; para (5), que la captura de red del escritorio
**sí** muestra el `POST` cuando la venta está en borrador.

---

## 5. App (`msp-app-kt`)

### A-1. Dónde vive el código

| Pieza | Módulo |
|---|---|
| Estados, textos, reglas puras (`evaluarCorregibilidad` ampliado, clasificador, precedencia de motivos, resumen de envío) | `:feature:ventaCorreccion` (`domain/`) |
| Consulta de estado (`VentaEstadoEdicionApi` Retrofit + adaptador) | `:feature:ventaCorreccion` (`data/`) |
| Columnas nuevas, consultas `Flow`, migración | `:core:database` |
| Precedencia de motivos del subidor y textos de fallo de envío | `:core:upload` (ya tiene `classifyUpload`) |
| Captura de fotos reutilizable (extraída de `NewSaleScreen`) | `:core:designsystem` o `:feature:ventaCorreccion/ui` |
| Workers (siguen en `:app`) | sólo cambian para llamar a lo de arriba |

`ProblemaDelServidor` vive en `:app` (`features/sales/upload/data/`); se mueve
a `:core:upload` para que el clasificador del feature lo use.

### A-2. Datos nuevos (Room, siguiente versión; hoy `AppDatabase.kt:116` = 39)

`local_sale`:

| Columna | Tipo | Para qué |
|---|---|---|
| `CORRECCION_REMOTA_HTTP` | `INTEGER NULL` | último código HTTP de la corrección |
| `CORRECCION_REMOTA_CODIGO` | `TEXT NULL` | `code` del servidor (`venta_no_editable`, `permiso_insuficiente`, …) |
| `CORRECCION_REMOTA_MENSAJE` | `TEXT NULL` | `detail` del servidor, crudo |
| `CORRECCION_REMOTA_FALLO_AT` | `INTEGER NULL` | cuándo |
| `CORRECCION_REMOTA_DETENIDA` | `INTEGER NOT NULL DEFAULT 0` | la cola **no** la reintenta sola; espera acción del vendedor |

`local_sale_image`: `REMOTA_PENDIENTE INTEGER NOT NULL DEFAULT 0` — foto
agregada a una venta ya enviada que el servidor aún no confirmó. El `DEFAULT 0`
deja todas las fotos existentes como ya enviadas, que es cierto (viajaron en el
`POST` de alta). `SERVER_UUID` (ya existe, `LocalSaleImageEntity.kt:28`) es la
**clave de idempotencia**: se fija al agregar la foto, nunca se rota.

Todas con `@ColumnInfo(defaultValue = …)` igual que `REVISION` (instalación
nueva = migrada). El número de versión se decide al integrar (las ramas chocan
en Room, ver memoria del 20-sep).

### A-3. Estados de una venta enviada

`EstadoCorreccion` (`EstadoCorreccion.kt:49-58`) se amplía. Precedencia nueva,
en orden (la tabla es el contrato; `claimForEdit` es su espejo SQL y se toca
junto, `LocalSaleDao.kt:270-345`):

| # | Condición en la fila | Estado | Qué ve el vendedor (texto exacto) | Acción |
|---|---|---|---|---|
| 1 | `CORRECCION_REMOTA_ESTADO='APLICADA_PARCIAL'` | `SeAplicoAMedias` | "Entró a medias, revísala" | — |
| 2 | `CORRECCION_REMOTA_ESTADO='RECHAZADA_ESTADO'` (409 `venta_no_editable`/`venta_cancelada_inmutable`) | `YaNoSePuedeCambiar` (renombra `LaOficinaYaLaAplico`) | "Ya la revisó la oficina, ya no se puede cambiar" · si había corrección local: segunda línea "Tu corrección no entró" | — |
| 3 | `CORRECCION_REMOTA_ESTADO='NO_EXISTE'` (404) | `NoEstaEnLaOficina` | "La oficina ya no tiene esta venta" | — |
| 4 | `CORRECCION_REMOTA_ESTADO='CONFLICTO'` (412) | `YaNoSePuedeCambiar` | igual que 2 | — |
| 5 | `DETENIDA=1` y código `permiso_insuficiente` | `SinPermiso` | "No tienes permiso para corregir esta venta" | botón "Reintentar" |
| 6 | `DETENIDA=1` y 422 | `Rechazada` | el `detail` del servidor con mayúscula inicial; si viene vacío: "La oficina rechazó la corrección (código 422)" | botón "Corregir venta" |
| 7 | `DETENIDA=1` y otro 4xx sin regla | `Rechazada` | `detail` con mayúscula, o "La oficina rechazó la corrección (código N)" | botón "Reintentar" |
| 8 | `CORRECCION_REMOTA_PENDIENTE=1` o candado `REMOTE` vivo | `CorreccionEnCamino` | "Corrección en camino"; si el último intento fue de red: "Sin señal, se enviará al volver" | — |
| 9 | `ENVIADO=1` + `CORRECCION_NO_ENVIADA=1` | `LaRevisaLaOficina` | "La revisa la oficina" | — |
| 10 | `ENVIADO=1`, servidor dice **no** borrador (caché fresca, ver A-4) | `YaNoSePuedeCambiar` | "Ya la revisó la oficina, ya no se puede cambiar" | — |
| 11 | `ENVIADO=1`, servidor dice sin permiso | `SinPermiso` | "No tienes permiso para corregir esta venta" | — |
| 12 | `ENVIADO=1`, consultando | `Consultando` | "Revisando con la oficina" | — |
| 13 | `ENVIADO=1`, borrador confirmado **o** sin señal | `CorregibleEnviada` | botón "Corregir venta"; sin señal, nota "Sin señal, se enviará al volver" | corregir / agregar fotos |
| 14+ | ventas sin enviar | igual que hoy (`Corregible`, `SeEstaEnviando`, `LaRevisaLaOficina`) | — | — |

Reglas:

- **Terminales** (1–4): no se sale nunca; no se reintentan; la corrección
  local se conserva (A-5).
- **Detenidas** (5–7): la corrección sigue en la fila con
  `CORRECCION_REMOTA_PENDIENTE=1`, pero el barrido de sesión
  (`getVentasConCorreccionRemotaPendiente`, `LocalSaleDao.kt:924`) **las
  excluye**. "Reintentar" pone `DETENIDA=0` y encola. "Corregir venta" (6)
  abre el editor: `claimForEdit` debe aceptar `PENDIENTE=1 AND DETENIDA=1`
  (hoy exige `PENDIENTE=0`); al guardar, `DETENIDA=0` y se encola.
- `CorregibleEnviada` deja de ser "enviada a secas": requiere que la última
  consulta diga borrador **o** que no haya señal (D-1).

Transiciones del worker (`clasificarCorreccionRemota`, reemplaza la tabla de
`CorreccionRemotaClasificador.kt:72-80`; decide por **código** del servidor y
cae al HTTP sólo si no hay código):

| Respuesta | Desenlace | Escribe |
|---|---|---|
| 2xx | Entregada | limpia `CORRECCION_REMOTA_*` de fallo |
| sin respuesta, 5xx, 401, 408, 425, 429 | Reintentar | `FALLO_AT`; `HTTP`/`CODIGO`/`MENSAJE` **sólo si no hay ya un motivo del servidor** (A-7) |
| 409 `venta_no_editable` / `venta_cancelada_inmutable` | Terminal `RECHAZADA_ESTADO` (o `APLICADA_PARCIAL` si ya pasó algún paso) | motivo completo |
| 412 o `venta_version_conflicto` | Terminal `CONFLICTO` | motivo |
| 404 `venta_not_found` | Terminal `NO_EXISTE` | motivo |
| 403 (con o sin `permiso_insuficiente`) | Detenida | motivo |
| 422 | Detenida | motivo |
| otro 4xx | Detenida | motivo |

Se elimina el corte local "sin productos → `RECHAZADA_ESTADO`"
(`RemoteSaleCorrectionWorker.kt:255-265`): pasa a **Detenida** con código
local `venta_sin_productos` y texto "Agrega al menos un producto"; un error
del teléfono no puede decir que la oficina hizo algo.

### A-4. Flujo de corregir

**Con señal.** Al abrir el detalle de una venta `ENVIADO=1` sin marca
terminal/detenida ni corrección en camino:

1. Muestra "Revisando con la oficina" y llama `GET .../estado-edicion` (tope 5 s).
2. Guarda la respuesta con `marcarEstadoServidor` (hoy sin llamador, H-1) —
   `SERVER_SITUACION`, `SERVER_SINCRONIZACION`, `SERVER_VERSION`,
   `SERVER_STATE_AT` — más el `motivo`.
3. Pinta según `corregible` / `motivo` (filas 10, 11, 13 de A-3).
4. Si la llamada falla por red o pasa el tope → se comporta como **sin señal**.
   Si falla con 401/5xx → igual que sin señal (no se le niega corregir por un
   problema del servidor; si al mandar ya no era borrador, A-3 fila 2 lo dice).

La consulta se repite cada vez que se abre el detalle; la caché sólo sirve para
pintar algo mientras responde. No se usa `SERVER_VERSION` como `If-Match`
(regla vigente, `LocalSaleEntity.kt:124-128`).

**Sin señal.** Se ofrece "Corregir venta" con la nota "Sin señal, se enviará
al volver". Se guarda en Room y se encola igual que hoy.

**Al guardar** (`EditSaleScreen.kt:531-543`): diálogo con título "Corrección
guardada" (ya existe) y cuerpo **"Se enviará a la oficina"** en lugar de "La
venta se corrigió correctamente.". Al volver, el detalle ya muestra
"Corrección en camino" (A-9) y cambia solo al terminar.

**Al entregarse**: la fila vuelve a `CorregibleEnviada` y el detalle muestra
una vez "Corrección enviada" (estado efímero: `REVISION_REMOTA_ENVIADA` igual
a `REVISION` y `FALLO_AT` nulo).

El tipo de venta sigue sin poder cambiarse tras enviar (no hay endpoint;
memoria del 22-sep).

### A-5. Qué pasa con la corrección local si ya no era borrador (D-10)

- **Se conserva intacta** en Room; no se borra ni se revierte en silencio.
- La fila queda terminal (`RECHAZADA_ESTADO`) y el detalle dice "Ya la revisó
  la oficina, ya no se puede cambiar" + "Tu corrección no entró". La lista
  marca la tarjeta igual.
- Las fotos con `REMOTA_PENDIENTE=1` quedan en el teléfono, marcadas igual.
- No se reintenta nunca. El vendedor avisa a la oficina por fuera; la oficina
  ve la venta como la tiene el servidor.
- Revertir lo local a lo del servidor requiere bajar y mapear la ficha completa
  (y `ventas:ver`); queda fuera de este alcance.

### A-6. Agregar fotos

- En `EditSaleScreen` (corrección), debajo del carrusel actual, botón
  "Agregar foto" con la **misma** captura de cámara/galería que
  `NewSaleScreen` (se extrae a componente compartido, A-1).
- La foto se procesa con `FotosDeLaVentaLocal.preparar`
  (`features/sales/data/FotosDeLaVentaLocal.kt`), que ya comprime fuera de la
  transacción y da id estable; se inserta con `REMOTA_PENDIENTE=1` y
  `SERVER_UUID` nuevo **en la misma transacción** que el commit de la
  corrección y `CORRECCION_REMOTA_PENDIENTE=1`.
- Una corrección puede ser **sólo fotos**: se manda la secuencia completa igual
  (los tres pasos son reemplazos; repetirlos converge — invariante del 22-sep).
- El worker agrega un **cuarto paso**, después de líneas: por cada foto
  `REMOTA_PENDIENTE=1`, `POST /v2/ventas/{id}/imagenes` con `id=SERVER_UUID`.
  200 o 201 → `REMOTA_PENDIENTE=0` en esa foto. El paso cuenta en
  `pasosAplicados`: un 409 a media subida de fotos da `APLICADA_PARCIAL`.
- No se borran fotos desde el teléfono en este alcance.
- **Venta nueva sin fotos** (3b): el subidor graba motivo local `venta_sin_fotos`,
  texto "Agrega al menos una foto", no permanente (no lo resguardó el
  servidor); la tarjeta lo muestra con "Corregir venta" (nivel 1, `ENVIADO=0`,
  `claimForEdit` lo deja porque `LAST_UPLOAD_PERMANENT=0`); la corrección
  nivel 1 también gana "Agregar foto". Igual para `venta_sin_productos`
  ("Agrega al menos un producto") y `vendedores_no_resueltos` ("No se encontró
  tu camioneta, avisa a la oficina").

### A-7. Motivo del último fallo: nunca se pierde uno bueno

Regla única, pura, en `:core:upload` (`elegirMotivo(anterior, nuevo)`), usada
por el subidor **y** por la corrección:

- Un motivo **del servidor** (hubo respuesta HTTP con código o texto) sólo lo
  reemplaza otro motivo del servidor.
- Un fallo de red **nunca** reemplaza un motivo del servidor: sólo actualiza
  `*_AT`.
- El texto de red es siempre el de la app, **nunca `e.message`**: "Sin señal,
  se reintentará".
- Éxito limpia todo.

Texto mostrado (en orden): texto fijo de la app si el código es conocido
(`permiso_insuficiente`, `venta_no_editable`, motivos locales) → `detail` del
servidor con mayúscula inicial → "La oficina rechazó la venta (código N)" para
4xx → "El servidor falló, se reintentará" para 5xx. El banner
(`UnifiedSalesScreen.kt:809-816`) se muestra si hay **cualquier** fallo
(`LAST_UPLOAD_AT` no nulo), no sólo si hay mensaje.

### A-8. "Enviar pendientes"

**Qué cuenta.** Una sola consulta `Flow` en `:core:database`, usada por el
botón, la tarjeta de envío y el menú lateral (reemplaza
`getSalesByStatus(false)` en el botón y alinea `observarSinSubir`):

- *Por enviar*: `ENVIADO=0`, sin `LAST_UPLOAD_PERMANENT`, sin motivo local
  bloqueante (A-6) **+** correcciones con `PENDIENTE=1 AND DETENIDA=0` **+**
  fotos `REMOTA_PENDIENTE=1` de ventas no terminales.
- *Necesitan atención* (se muestran aparte, no en el número del botón):
  permanentes, motivos locales, detenidas.

Texto del botón: "Enviar pendientes (N)". Si N = 0 no se muestra.

**Qué hace.** Caso de uso `EnviarPendientes` (puerto en el feature, adaptador
WorkManager en `:app`):

1. Sin red → no encola nada nuevo con prisa; resultado "Sin señal, se enviarán
   al volver".
2. Por cada venta/corrección por enviar consulta `WorkInfo` de su nombre único
   (`localSaleUniqueWorkName`, `WorkManagerUtils.kt:229`, y el del worker
   remoto):
   - `RUNNING` → no se toca; cuenta como "ya se estaba enviando".
   - `ENQUEUED`/`BLOCKED` (esperando red o en backoff) → se **reemplaza**
     (`REPLACE` es seguro porque no está corriendo; el candado de la fila
     protege igual) para que salga ya.
   - sin trabajo o terminado → se encola.
3. Observa esos trabajos hasta que terminen o pasen 60 s.

**Qué muestra al terminar** (hoja inferior, una línea por resultado no vacío):

- "Se enviaron N"
- "No se pudo enviar N, revisa la venta" (el motivo está en cada tarjeta, A-7)
- "N siguen en camino" (pasó el tope; terminarán solas)
- "Ya se estaba enviando N"
- "Nada que enviar" (si N era 0 al tocar, p. ej. por carrera)

Mientras corre: "Enviando N" con indicador. Se quitan los dos `Toast` actuales
(`UnifiedSalesScreen.kt:466-473`, `BlankScreen.kt:211-218`). No reenvía
permanentes ni detenidas: esas se atienden en su tarjeta.

### A-9. Actualización automática

- DAO: `observarVentasRecientes(): Flow<List<LocalSaleEntity>>` (misma
  ventana de 7 días que `getAllSales`), `observarVenta(id): Flow<LocalSaleEntity?>`,
  `observarImagenes(id): Flow<List<LocalSaleImageEntity>>`.
- Un `StateHolder`/ViewModel nuevo en el feature (no `NewLocalSaleViewModel`,
  que es `:app` legado) combina esos `Flow` con un reloj de 30 s (los
  candados vencen con el tiempo, no con escrituras) y recalcula
  `evaluarCorregibilidad` en cada emisión.
- `UnifiedSalesScreen` y `SaleDescriptionScreen` recolectan esos `Flow`; se
  quitan las cargas únicas `loadAllSales`/`loadPendingSales`/`getSaleById` de
  sus `LaunchedEffect`.
- Efecto: cuando el worker escribe `ENVIADO=1`, una marca o un motivo, las dos
  pantallas cambian solas. Cierra también el "cosmético" de la memoria del
  22-sep (detalle pegado en "Corrección en camino").

---

## 6. Orden de despliegue y compatibilidad

1. **Servidor**, construido sobre la rama que corre producción (H-2, P-3),
   desplegado primero. Todo es compatible hacia atrás:
   - endpoint de estado: nuevo, nadie lo llama;
   - `id` opcional en fotos: el escritorio no lo manda y sigue igual;
   - fotos sólo en borrador: el escritorio sólo agrega en borrador (H-4);
     apps 2.20/2.21 **no llaman** `/imagenes` (las fotos van en el alta);
   - permiso unificado: **requiere** la revisión de roles del punto 2 antes;
   - 403 con `code`: las apps viejas deciden por HTTP; siguen marcando
     `RECHAZADA_ESTADO` como hoy.
2. **Revisión de roles en producción (sólo lectura)**, antes del binario:
   quién tiene `ventas:editar`, `ventas:crear`, `ventas:subir_imagenes`,
   `ventas:eliminar_imagenes`. Si algún rol de la oficina sube fotos sin
   `ventas:editar`, el dueño decide asignarlo **antes** de desplegar.
3. **App** (versión siguiente a 2.21.0) tras probar en emulador contra dev.
   Si la app nueva habla con un servidor viejo: `estado-edicion` da 404 de ruta
   → se trata como "sin señal" (deja corregir); fotos sin borrador-guard ni
   idempotencia → el riesgo es una foto duplicada en reintento. Por eso el
   orden es obligatorio.
4. Flota mixta: 2.20/2.21 siguen con el comportamiento actual (defectos 1–6
   incluidos) hasta actualizar; el servidor no cambia nada que las empeore.

## 7. Pruebas

### Deben ponerse rojas al revertir el arreglo (compuerta DESPUÉS)

Servidor (`internal/ventas`):

- S-T1 `AdjuntarImagen` en `revisada`, `aprobada`, aplicada → 409
  `venta_no_editable`; en cancelada → 409 `venta_cancelada_inmutable`; en
  `borrador` → 201 (control positivo). Dominio **y** HTTP.
- S-T2 `EliminarImagen` fuera de borrador → 409.
- S-T3 Mismo `id` dos veces → segunda 200, **una** fila, el blob existe y es
  el mismo.
- S-T4 Mismo `id` en otra venta → 409 `imagen_id_en_uso`, sin blob nuevo.
- S-T5 Carrera: adjuntar y aprobar a la vez (Firebird real) → nunca queda una
  imagen insertada en una venta que salió de borrador antes del `INSERT`.
- S-T6 Choque de llave primaria simulado tras `Store` → el blob del ganador
  **sigue existiendo** (guarda H-3).
- S-T7 Fotos con sólo `ventas:subir_imagenes` → 403 `permiso_insuficiente`;
  con `ventas:editar` → 201.
- S-T8 Cuerpo del 403 de cualquier operación de ventas trae
  `errors[0].message == "code=permiso_insuficiente"`.
- S-T9 `estado-edicion`: borrador+editar → `corregible=true`; aprobada →
  `venta_no_editable`; borrador sin editar con `ventas:crear` → 200
  `permiso_insuficiente`; sin ninguno → 403; id inexistente → 404;
  `Cache-Control: no-store`.
- S-T10 `estado-edicion` y los mutadores usan la **misma** función de regla
  (prueba de tabla que recorre todas las situaciones contra ambos).
- S-T11 Contrato OpenAPI con la operación nueva y el campo `id`.

App:

- A-T1 Clasificador por código: cada fila de la tabla de A-3 (incluye 403 →
  Detenida, **no** terminal).
- A-T2 Cada desenlace persiste HTTP/código/mensaje (hoy no se persiste nada).
- A-T3 `elegirMotivo`: motivo del servidor seguido de `IOException` → se
  conserva; sin texto del servidor → texto de reserva con código; nunca
  `e.message` en la columna.
- A-T4 Venta sin fotos / sin productos / sin vendedores → motivo local visible.
- A-T5 `evaluarCorregibilidad` ↔ `claimForEdit`: la tabla exhaustiva existente
  (`EstadoCorreccionExhaustivoTest`) ampliada con detenidas y estado de
  servidor; el espejo SQL acepta exactamente los mismos.
- A-T6 Barrido de sesión no reencola detenidas; "Reintentar" sí.
- A-T7 Worker: foto `REMOTA_PENDIENTE=1` → `POST` con `id=SERVER_UUID`;
  2xx perdido y reintento → no se duplica (servidor falso que devuelve 200 la
  segunda vez) y la foto queda en 0.
- A-T8 409 en el paso de fotos tras líneas → `APLICADA_PARCIAL`.
- A-T9 Conteo único: botón y menú lateral emiten el mismo número para una base
  con permanentes, detenidas y motivos locales.
- A-T10 `EnviarPendientes`: `RUNNING` no se reemplaza; `ENQUEUED` sí; sin red →
  resultado de sin señal; resumen correcto por caso.
- A-T11 `Flow`: insertar/actualizar en Room en memoria → lista y detalle emiten
  sin recargar (Turbine).
- A-T12 Migración Room N→N+1 con datos (`runMigrationsAndValidate`), defaults
  iguales a instalación nueva.
- A-T13 `TextosCorreccionTest`: todos los textos nuevos con mayúscula inicial,
  sin punto final, sin "ciclo".
- A-T14 Diálogo de guardado ya no dice "se corrigió correctamente".

### Emulador contra el servidor de desarrollo

1. Venta nueva con foto → se envía; la lista cambia sola a enviada.
2. Abrir con señal una venta en borrador → "Corregir venta"; corregir cantidad
   y agregar foto → "Corrección en camino" → "Corrección enviada"; en dev: la
   venta tiene la cantidad nueva y **una** foto más.
3. Aprobar en dev, abrir en el teléfono → "Ya la revisó la oficina, ya no se
   puede cambiar", sin botón.
4. Modo avión, corregir, aprobar en dev, quitar modo avión → "Tu corrección no
   entró"; la corrección local sigue en el teléfono.
5. Usuario sin `ventas:editar` → "No tienes permiso para corregir esta venta";
   asignar el permiso, "Reintentar" → entra.
6. Validación forzada (precio contado 0 en contado) → texto del servidor en la
   venta, "Corregir venta" disponible, corregir y entra.
7. Cortar red a media foto (proxy o apagar API tras líneas) → al volver, una
   sola foto en dev.
8. "Enviar pendientes" con: una pendiente esperando red, una en curso, una
   permanente → resumen correcto, permanente no se reenvía, número igual al
   del menú lateral.
9. Venta sin fotos forzada en Room → "Agrega al menos una foto".
10. Error del servidor y luego modo avión → el motivo del servidor sigue
    visible.

Todo medido se registra con fecha, entorno y control positivo en
`docs/evidencia/ventas.md` (servidor) y `docs/evidencia/app-android.md` (app),
citando el id desde el código, el nombre de la prueba y el commit.

## 8. Riesgos y lo que queda sin verificar

- **Roles en producción** (SUPUESTO): si un rol de oficina sube fotos con
  `ventas:subir_imagenes` sin `ventas:editar`, pierde esa capacidad al
  desplegar. Mitigación: punto 2 del despliegue.
- **Serialización Firebird** de S-2 (INFERIDO): se vuelve MEDIDO con S-T5.
- **Base del servidor** (H-2): si se construye sobre `main` y se despliega,
  se pierden en producción los arreglos de `integra/e3-api-semanas`. P-3.
- **Cambio de `detail` en 403** afecta a toda la superficie de ventas: falta
  enumerar consumidores que comparen el texto (escritorio, scripts, bandeja de
  intentos fallidos) en la compuerta DESPUÉS.
- **Respuesta 200 vs 201 en fotos**: un cliente que exija 201 trataría el
  reintento como error. El único cliente nuevo es la app; verificar el
  escritorio (manda sin `id`, así que siempre recibe 201).
- **Correcciones grandes con muchas fotos** alargan la secuencia; el latido
  del candado (`RemoteSaleCorrectionWorker.kt:189-200`) cubre la secuencia
  entera, pero no se midió con 5+ fotos en red lenta.
- **Dos teléfonos** con la misma venta (permiso general D-3): el servidor no
  lo impide; sin `If-Match`, gana el último. Fuera de alcance; ya era así.
- **Divergencia aceptada** (A-5): tras un rechazo terminal el teléfono muestra
  datos que no son los del servidor, marcados como tal.
- No medido: tiempo real de `estado-edicion` en producción; comportamiento de
  WorkManager `REPLACE` sobre trabajo `BLOCKED` en Android 8/9 de la flota.

## 9. Preguntas abiertas (máx. 3)

- **P-1. Nombre del código de estado.** La conversación usó
  `venta_no_editable_estado`; el servidor ya emite `venta_no_editable` y lo
  leen apps 2.20/2.21 y el escritorio. **Recomendación:** conservar
  `venta_no_editable` y no crear otro.
- **P-2. Permisos viejos de fotos.** `ventas:subir_imagenes` y
  `ventas:eliminar_imagenes` quedan sin uso. **Recomendación:** dejarlos en el
  catálogo en esta entrega y retirarlos en otra, después de la revisión de
  roles en producción.
- **P-3. Rama base del servidor.** Producción (`6809d286`) no está en `main`.
  **Recomendación:** implementar sobre `integra/e3-api-semanas` (o fusionarla a
  `main` primero) y desplegar desde ahí; nunca desde `main` solo.
