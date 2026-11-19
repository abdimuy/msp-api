# Ventas de Archivo + información de coincidencia en el buscador de Ventas Locales

Fecha: 2026-11-19 · Repos: `msp-api` (API Go) y `sistema-cobro-web` (escritorio) · Mock aprobado por el dueño:
https://claude.ai/artifact/8KG429QJGE29k3zsR6M8R6 (versión 7; los datos y las fotos del mock son inventados).

## 1. Intención

Entre sep-2025 y jun-2026 el sistema anterior (Node, `sys_msp_backend`) guardó ventas locales en
`MSP_LOCAL_SALE*`, con fotos. Fue un **piloto**: esas ventas nunca se aplicaron en Microsip ni movieron
dinero; servían solo para consulta. Hoy nada en el escritorio las muestra, y la oficina necesita **ver sus
fotos** y **encontrarlas desde el mismo buscador de Ventas Locales**.

En el mismo cambio, el buscador deja de tirar la información de coincidencia que Meilisearch ya calcula, para
que cada fila diga **qué coincidió y dónde**.

## 2. Metas, no-metas, anti-metas

**Metas**
- Las ventas viejas aparecen en Ventas Locales con el nombre **"Archivo"**, mezcladas con las de la app en los
  mismos resultados, con filtro de origen **Todas / App / Archivo** (con conteos).
- Detalle de Archivo **solo lectura**, con las fotos como protagonista (visor grande, anterior/siguiente, tira
  de miniaturas).
- Toda fila de resultado (App y Archivo) muestra la coincidencia: texto resaltado, etiqueta "por qué salió",
  línea "Coincide en …" cuando el campo no es columna visible, y marca **aprox.** cuando fue parecida.
- Se puede buscar también por **artículos**.

**No-metas**
- Editar, aprobar, cancelar, aplicar a Microsip, subir o borrar fotos de una venta de Archivo.
- Ligar una venta de Archivo con un cliente de Microsip (no tienen `CLIENTE_ID`; solo nombre en texto).
- Buscar por descripción de foto (ver §4: en el Archivo todas dicen "IMAGEN N").
- Búsqueda "con IA" / semántica (requiere modelo en el servidor; ya saturó el servidor antes).

**Anti-metas** (sería un fracaso aunque funcione)
- Que una venta de Archivo cuente en reportes, desempeño, `MSP_VENTAS`, el outbox o el sync, o que pueda
  terminar aplicada en Microsip.
- Que cambie el **anillo de fase** (`FaseCell` / `FaseAnillo`) de las ventas de la app. No se toca.
- Que el API mande HTML para pintar el resaltado (riesgo de inyección).
- Borrar o mover las tablas o archivos viejos.

## 3. Decisiones tomadas (del dueño o en la conversación)

| Decisión | Quién |
|---|---|
| Nombre visible "Archivo" | dueño |
| Mezcladas con las de la app + filtro de origen | propuesta aceptada por el dueño |
| Los datos **se quedan en `MSP_LOCAL_SALE*`**; el API los lee; no se copian a `MSP_VENTAS` | propuesta; el dueño confirmó que eran solo consulta |
| Las fotos se **copian** al almacenamiento del API (sin borrar las originales) | propuesta |
| Look & feel del mock v4: etiqueta con ícono de caja, fila con tono cálido apenas distinto, "Solo consulta" en Situación, **sin miniaturas en la fila**, panel lateral con galería y línea "Venta del sistema anterior · solo consulta · capturada el … por …", sin botones de acción | dueño ("así está bien") |
| Etiquetas "por qué salió" y "aprox." con tooltip "Escribiste X · se encontró Y" | dueño |
| Animación suave (fundido de filas y resaltado), respetando "reducir movimiento" | dueño |
| El anillo de fase de las ventas de la app no cambia; en filas de Archivo va la etiqueta "Archivo" en su lugar | dueño |
| La interpretación de la búsqueda y la coincidencia se calculan **en el servidor**; el escritorio solo pinta | regla del proyecto |

## 4. Lo que sabemos de los datos

MEDIDO en la BD **dev** (contenedor `mueblera-firebird`, 2026-11-18/19, solo lectura). **Producción no se ha
medido.**

- `MSP_LOCAL_SALE`: 2,231 filas (2025-09-13 → 2026-02-19). Un documento previo contó 6,438 hasta 2026-06-11
  (`docs/research/inteligencia-cliente-diccionario-datos.md:530-545`) → en prod probablemente hay más.
- `LOCAL_SALE_ID`: 100 % UUID de 36 caracteres en mayúsculas; **0 colisiones** con `MSP_VENTAS.ID`.
- No hay folio. `NUMERO` es el **número exterior del domicilio** (interfaces.ts:19, store.ts:249). La columna
  Folio de una venta de Archivo va vacía ("—").
- Plan: `TIPO_VENTA` CREDITO 1,688 / CONTADO 469 / NULL 74. `FREC_PAGO` SEMANAL 1,467, MENSUAL 180,
  QUINCENAL 118, vacío 466. `DIA_COBRANZA` mayormente LUNES/MARTES/DOMINGO. `PARCIALIDAD` 0 en 466 (Node
  guardaba `parcialidad || 0`). 3 CONTADO con parcialidad > 0.
- Quién capturó: `USER_EMAIL` siempre presente, 20 correos distintos, solo 3 existen hoy en `MSP_USUARIOS`.
  `MSP_LOCAL_SALE_VENDEDOR` (60 filas) trae `NOMBRE_VENDEDOR`.
- Fotos: `MSP_LOCAL_SALE_IMAGES` 7,109 filas (7,108 jpeg, 1 png), 1–8 por venta (promedio ~3), 16 ventas sin
  foto. `IMG_DESC` = "IMAGEN 1…8" en prácticamente todas → **no sirve para buscar**. `IMG_PATH` es relativa:
  `/uploads/ventas-locales/venta-<uuid>-<uuid>.jpg`; Node la servía con `express.static` desde su carpeta
  `uploads` (src/app.ts:30-33). **No sabemos dónde está esa carpeta en el servidor ni si están todos los
  archivos.**
- `MONTO_CONTADO` existe en prod según el diccionario de datos pero **no** en dev: el código debe tolerar que
  falte (leerla solo si existe o no leerla).

## 5. Cómo se construye

### 5.1 API (msp-api, módulo `internal/ventas`)

- **Lectura de Archivo** (`ventfb`): repositorio de solo lectura sobre `MSP_LOCAL_SALE`, `_PRODUCT`, `_COMBO`,
  `_VENDEDOR`, `_IMAGES`. Es un **modelo de lectura**, no una entidad: no tiene constructor de dominio ni
  escrituras. Ninguna migración toca esas tablas.
- **Rutas nuevas** (permiso `ventas_ver`, igual que las ventas de la app):
  - `GET /v2/ventas/archivo/{id}` → detalle (cliente, dirección, colonia/población/ciudad, teléfono, aval, nota,
    fecha, tipo, plan, montos, artículos y combos, vendedores, quién capturó, fotos con su id).
  - `GET /v2/ventas/archivo/{id}/imagenes/{img_id}` → la foto, con ETag / `Cache-Control: immutable` como la ruta
    de ventas actual (`handlers_imagenes_get.go`). Si el archivo no existe en disco → 404 con código propio
    (`archivo_imagen_no_encontrada`), y el escritorio pinta "Foto no disponible".
- **"Capturada por"**: `NOMBRE_VENDEDOR` de `_VENDEDOR` si existe; si no, `USER_EMAIL`.
- **Plan** (texto armado en el servidor): crédito → "Crédito · $<parcialidad> <frecuencia> · <día>"; contado →
  "Contado"; parcialidad 0 o frecuencia vacía en crédito → "Crédito · plan sin capturar". NULL en tipo → "—".
- **Fotos en disco**: se copian a `STORAGE_DIR/archivo/<nombre-de-archivo-original>` (misma raíz que el
  `FilesystemProvider` existente; la clave sale de `IMG_PATH` quitando `/uploads/ventas-locales/`). La copia la
  corre **una persona en el servidor** con un script (PowerShell `robocopy`, sin borrar el origen) que se
  entrega con el despliegue; después, una consulta de verificación cuenta cuántas `IMG_PATH` tienen archivo.

### 5.2 Índice de búsqueda (Meilisearch, índice de ventas existente)

- Se agrega el campo `origen` (`app` | `archivo`) — filtrable — y `articulos` (texto) — buscable — al documento
  (`ventsearch/document.go`). Las ventas de la app también llevan `articulos`.
- **`vendedor` deja de ser buscable** (decisión del dueño, 2026-11-19). Campos buscables finales, en este orden
  de prioridad: `nombre_cliente`, `telefono`, `folio`, `direccion`, `articulos`. Para ventas de un vendedor
  queda el filtro `vendedor_emails` (sin cambios). Esto cambia también el comportamiento actual para las ventas
  de la app: escribir el nombre de un vendedor ya no las encuentra.
- Los documentos de Archivo entran en la reconciliación periódica (ver §5.4-1). Su id en el índice es el mismo UUID (sin colisiones medidas). Su `situacion`,
  `sincronizacion` y `estado` quedan vacíos; los filtros actuales por situación deben **excluir** Archivo
  salvo que el filtro de origen lo pida explícitamente.
- La reconciliación periódica (`Reconciliar`) solo hace upsert, no borra (index.go:69-92): los documentos de
  Archivo no se pierden. Agregar una prueba que lo fije.
- El buscador (`search_query.go`) hoy solo devuelve IDs. Cambia para pedir a Meilisearch el texto marcado de los
  campos buscables con **marcadores privados** (no HTML) y `showRankingScoreDetails`, y devuelve por resultado:

```json
{
  "id": "…", "origen": "archivo",
  "coincidencias": [
    { "campo": "cliente", "segmentos": [{"texto": "JOSÉ LUIS ", "coincide": false}, {"texto": "GARCÍA", "coincide": true}, {"texto": " RAMOS", "coincide": false}], "aproximada": false },
    { "campo": "articulos", "segmentos": [{"texto": "…", "coincide": false}, {"texto": "Comedor", "coincide": true}, {"texto": " 6 sillas…", "coincide": false}], "aproximada": false, "recortado": true }
  ],
  "aproximada_detalle": null
}
```

  - Campos largos (dirección, artículos) se **recortan** alrededor de la coincidencia.
  - `aproximada` = el texto marcado no es igual (sin acentos/mayúsculas) a ninguna palabra buscada.
    `aproximada_detalle` = "Escribiste “garcia” · se encontró “Gracia”".
  - El orden de resultados es el de Meilisearch (relevancia). Los conteos por origen salen de los facetas
    de Meilisearch (`Facets` ya existe en `platform/meilisearch/client.go`).
- La respuesta del listado para filas de Archivo se completa desde `MSP_LOCAL_SALE` (no desde `MSP_VENTAS`).

### 5.3 Escritorio (sistema-cobro-web, `modules/ventasLocales`)

Igual al mock v3, con estos ajustes por los datos medidos:
- Filas de Archivo: etiqueta "Archivo" (ícono de caja) en la columna Fase **en lugar de** `FaseCell` (no se
  llama `useVentaEventos` para ellas); Situación "Solo consulta"; Folio "—"; tono de fila apenas distinto.
- **Sin miniaturas en la fila** (decisión del dueño, 2026-11-19): las fotos se ven solo en el panel de detalle,
  que se abre con clic en el nombre.
- Panel lateral de Archivo: encabezado con etiqueta, nombre y la línea de solo consulta; visor con
  anterior/siguiente, "n de m" y fecha de subida (la descripción "IMAGEN N" **no** se muestra como título; se
  usa "Foto n de m"); tira de miniaturas; datos (dirección, teléfono, artículos, plan, vendedor, nota, aval).
  Sin botones de acción. Mapa si hay latitud/longitud (ya existe componente de mapa en el detalle actual).
- **Colores del resaltado** (decisión del dueño, 2026-11-19, mock v7): exacta = fondo azul claro `#dbeafe`,
  texto `#1e3a8a` en negritas; aproximada = sin fondo, texto `#1e40af` con subrayado discontinuo `#2563eb`;
  etiqueta "aprox." blanca con borde discontinuo `#93c5fd` y texto `#1e40af`. **Nada de amarillo.** En modo
  oscuro, equivalentes azules con contraste ≥ 4.5:1.
- Coincidencias en **todas** las filas: resaltado, etiquetas de motivo, línea "Coincide en …" para campos no
  visibles, etiqueta "aprox." con tooltip.
- Filtro de origen Todas / App / Archivo con conteos.
- Animaciones cortas y `prefers-reduced-motion`.
- Las ventas de la app siguen abriendo su detalle actual (`VentaDetalleModal`), sin cambios.

### 5.4 Decisiones tomadas tras la revisión del constructor (criterio propio, el dueño puede cambiarlas)

1. **Carga del índice repetible.** Producción no está medida y el Node viejo (puerto 3001) sigue vivo, así que
   no se asume que `MSP_LOCAL_SALE` dejó de crecer. Los documentos de Archivo entran en la **reconciliación
   periódica** existente (son pocos miles; solo upsert), no en una carga única. Antes de desplegar se mide en
   prod `MAX(FECHA_VENTA)` para saber si alguien sigue escribiendo ahí.
2. **Campos de filtro del documento de Archivo:** `precio_total` = `PRECIO_TOTAL` (es también el "Total" de la
   fila), `fecha_venta_ts` = `FECHA_VENTA`, `tipo_venta`, `zona_cliente_id` = `ZONA_CLIENTE_ID` si existe,
   `vendedor_emails` = `USER_EMAIL` + los correos de `MSP_LOCAL_SALE_VENDEDOR`. Así el orden por precio/fecha y
   los filtros de fecha, precio, zona, tipo y vendedor funcionan igual para las dos clases de venta.
   `situacion`/`sincronizacion`/`estado` quedan vacíos: **cualquier filtro por esos campos excluye Archivo.**
3. **"aprox." solo por error de tecleo.** Un prefijo ("gar" → "GARCÍA") cuenta como coincidencia **exacta**. Es
   aproximada solo cuando la palabra marcada no empieza con (ni es igual a) alguna palabra buscada, comparando
   sin acentos ni mayúsculas. Va en la tabla de casos de prueba.
4. **Los conteos Todas / App / Archivo respetan los demás filtros activos.** Con situación "revisada", Archivo
   muestra 0. Las vistas guardadas que traen situación siguen mostrando solo ventas de la app; no se ignora
   ningún filtro.
5. **Permisos iguales a las ventas de la app:** `ventas_listar` para verlas en el listado, `ventas_ver` para el
   detalle y las fotos. Sin permiso nuevo.
6. **Sin Meilisearch:** el listado cae a Firebird sobre `MSP_VENTAS` (`app/buscar_ventas.go:180`) y el Archivo
   no aparece en ese modo. Se acepta; el filtro de origen muestra "Archivo —" (sin conteo) para que se note.
7. La app Android no usa el listado (solo `GET /v2/ventas/{id}`): el cambio de forma de la respuesta del listado
   solo afecta al escritorio.

## 6. Riesgos y cosas sin medir (antes de desplegar)

1. **Dónde están las fotos en el servidor** y cuántas existen → lo localiza el dueño; luego conteo de
   `IMG_PATH` con/sin archivo. Si faltan muchas, se decide antes de publicar.
2. **Conteos en producción** de `MSP_LOCAL_SALE*` (solo lectura, con el `.bat` de consultas).
3. Columna `MONTO_CONTADO` en prod vs dev.
4. Espacio en disco: ~7k+ fotos (tamaño total sin medir).
5. Que los filtros existentes por situación/sincronización no traigan Archivo por accidente (prueba).
6. `MAX(FECHA_VENTA)` de `MSP_LOCAL_SALE` en prod (¿el Node viejo sigue escribiendo?).

## 7. Pruebas mínimas

- API: lectura de Archivo con BD dev (`WithTestTransaction`, sin escrituras); armado del plan (tabla de casos);
  conversión de texto marcado → segmentos (incluye acentos, marcadores al inicio/fin, recorte, aproximada);
  filtro de origen; prueba de que `Reconciliar` no borra documentos de Archivo; 404 de foto faltante.
- Escritorio: render de fila de Archivo (sin `FaseCell`, sin llamada a eventos); segmentos → `<mark>`;
  panel sin botones de acción; reduce-motion.

## 8. Lo que queda a criterio del constructor

Nombres de tipos y archivos, el formato exacto de los marcadores privados, el tamaño del recorte, cómo se
pagina la lectura de Archivo dentro de la reconciliación, y si el panel es un componente nuevo o una variante del detalle
existente.
