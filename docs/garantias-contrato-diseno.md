# Garantías · contrato del API para el diseño nuevo

Este documento dice qué endpoints y campos del API de garantías cambiaron o son
nuevos para construir las pantallas del diseño aprobado (escritorio y app), con
un ejemplo de respuesta y la pantalla que usa cada uno.

Regla general: **las reglas viven en el API**. Fase, siguiente paso, vista,
grupo de la app, días detenido, ruta de cada artículo, vigencia y estado de
cuenta los calcula el servidor. Las pantallas sólo los pintan; no arman reglas
ni deciden qué botón se habilita.

Todas las rutas van bajo `/v2`, con `Authorization: Bearer …`. Las fechas
viajan en RFC3339 UTC (`2026-12-09T15:00:00Z`); las que son sólo día, como
`YYYY-MM-DD`. Los montos viajan como texto (`"24600.00"`).

## Resumen de cambios

| # | Cambio | Endpoint |
|---|--------|----------|
| 1 | La entrega ya no pide firma | `POST /garantias/{id}/entregar` |
| 2 | La entrega se guarda sin ubicación; el cierre lo audita como "Sin ubicación" | `POST /garantias/{id}/entregar`, `POST /garantias/{id}/cerrar`, `GET /garantias/{id}` |
| 3 | "No se pudo entregar" con motivo del catálogo | `POST /garantias/{id}/no-entregado` (nuevo), `GET /garantias/catalogos` |
| 4 | El folio de cliente se abre desde una venta; el servidor deriva vigencia, estado de cuenta y domicilio | `POST /garantias`, `GET /garantias/clientes/{cliente_id}/ventas` (nuevo) |
| 4b | Abrir un folio de cliente **sin señal**: por `venta_folio`, o sin venta ("venta por vincular"), y vincular la venta después | `POST /garantias`, `POST /garantias/{id}/vincular-venta` (nuevo) |
| 5 | Mis folios | `GET /garantias?mios=true`, `GET /garantias/contadores?mios=true` |
| 6 | Seguimiento por folio (fase, días, detenido, siguiente paso, vista, hitos) y contadores por vista | `GET /garantias`, `GET /garantias/{id}`, `GET /garantias/contadores` (nuevo) |
| 6 | Acciones disponibles de cada artículo (menú "Más acciones") | `GET /garantias`, `GET /garantias/{id}`, respuestas de los comandos |
| 6 | "Recolectar" en domicilio: el artículo registrado de un folio de cliente abierto se recolecta en un paso | `POST /garantias/{id}/articulos/{articulo_id}/avanzar` |
| 6 | Acciones disponibles de cada folio (botones del folio, incluido Cancelar) | `GET /garantias`, `GET /garantias/{id}`, respuestas de los comandos |
| 7 | Ruta de cada artículo con pasos y fechas | `GET /garantias/{id}` |
| 8 | El folio de piso se cierra directo desde `listo_entrega`, sin entrega ni firma | `POST /garantias/{id}/cerrar`, `POST /garantias/{id}/entregar`, `POST /garantias/{id}/no-entregado`, `GET /garantias`, `GET /garantias/{id}` |

---

## 1 y 2 · Entregar sin firma y sin ubicación

`POST /garantias/{id}/entregar` (multipart, igual que antes).

| Campo | Antes | Ahora |
|-------|-------|-------|
| `device_created_at` | obligatorio | obligatorio |
| `gps_lat`, `gps_lon` | obligatorios | **opcionales**. Sin los dos, la entrega se guarda "sin ubicación". Con sólo uno, 422 `warranty_event_gps_invalid`. |
| `firma` | obligatoria | **ya no se pide**. Si un teléfono viejo la manda, se guarda igual que antes. |

Desaparecen los errores `warranty_signature_required` y
`warranty_delivery_gps_required`.

Al cerrar (`POST /garantias/{id}/cerrar`) la auditoría tiene un resultado
nuevo:

| `auditoria_gps` | Etiqueta | Cuándo |
|-----------------|----------|--------|
| `sin_desvio` | Sin desvío | La entrega quedó a 300 m o menos de la recolección. |
| `con_desvio` | Con desvío | A más de 300 m. Cerrar exige `justificacion_desvio`. |
| `no_aplica` | No aplica | La entrega tiene ubicación pero no hay recolección con ubicación, o el folio es de piso (se cierra sin entrega, §8). |
| `sin_ubicacion` | **Sin ubicación** (nuevo) | La entrega se guardó sin ubicación. No pide justificación. |

El catálogo `auditorias_gps` ya trae el valor nuevo con su etiqueta.

**Pantallas:** App · Entregar (sin firma) y Entregar sin ubicación (D7);
Escritorio · Auditoría y cierre.

## 3 · No se pudo entregar

`POST /garantias/{id}/no-entregado` (JSON, con `Idempotency-Key` como los demás
comandos). Permiso: `garantias:cerrar` (el mismo de entregar).

```json
{
  "motivo": "no_habia_nadie",
  "nota": "la vecina dice que regresan el lunes",
  "device_created_at": "2026-12-09T17:40:00Z",
  "gps_lat": 19.4126,
  "gps_lon": -102.0569
}
```

- `motivo` es obligatorio y sale del catálogo `motivos_no_entrega`.
- `nota` es opcional, hasta 500 caracteres. La ubicación es opcional.
- Sólo para folios de cliente en `listo_entrega`; en otro estado responde 422
  `warranty_folio_operation_not_allowed`. Un folio de piso responde 422
  `warranty_floor_folio_not_deliverable` (no se entrega, §8).
- El folio **sigue en `listo_entrega`**: no cambia ningún estado. Queda un
  evento `entrega_fallida` ("No se pudo entregar") en la línea de tiempo, con
  `motivo` y la nota en `description`.

Responde el folio (igual que los demás comandos).

Catálogo nuevo en `GET /garantias/catalogos`:

```json
"motivos_no_entrega": [
  {"codigo": "no_habia_nadie", "etiqueta": "No había nadie"},
  {"codigo": "no_lo_quiso_recibir", "etiqueta": "No lo quiso recibir"},
  {"codigo": "direccion_no_encontrada", "etiqueta": "No encontré la dirección"},
  {"codigo": "otro", "etiqueta": "Otro motivo"}
]
```

En la línea de tiempo del detalle el evento se ve así:

```json
{
  "tipo": "entrega_fallida",
  "description": "la vecina dice que regresan el lunes",
  "motivo": "no_habia_nadie",
  "usuario": "Rubén Ortiz Medina",
  "device_created_at": "2026-12-09T17:40:00Z"
}
```

**Pantalla:** App · No se pudo entregar.

## 4 · Abrir folio desde una venta

### Ventas del cliente

`GET /garantias/clientes/{cliente_id}/ventas` · permisos `garantias:crear`
**y** `clientes:leer` (son datos del cliente; sin cualquiera de los dos,
403).

```json
{
  "cliente": {
    "cliente_id": 24037,
    "nombre": "JOSÉ LUIS RAMÍREZ OCHOA",
    "domicilio": {
      "calle": "AV 15 DE MAYO OTE",
      "numero_exterior": "106",
      "colonia": "SAN ISIDRO",
      "localidad": "SANTIAGO MIAHUATLAN",
      "ciudad": "TEHUACAN",
      "codigo_postal": "75820"
    }
  },
  "ventas": [
    {
      "venta_id": 118233,
      "folio": "S00118233",
      "fecha": "2026-03-14",
      "estado_cuenta": {"codigo": "liquidada", "etiqueta": "Liquidada"},
      "vigencia_hasta": "2027-03-14",
      "garantia_vigente": true,
      "articulos": [
        {"articulo_id": 5012, "clave": "SALA-TOS", "nombre": "SALA MODULAR TOSCANA", "unidades": "1"},
        {"articulo_id": 5013, "clave": "MESA-TOS", "nombre": "MESA DE CENTRO TOSCANA", "unidades": "1"}
      ]
    },
    {
      "venta_id": 109874,
      "folio": "S00109874",
      "fecha": "2025-08-02",
      "estado_cuenta": {"codigo": "saldo_pendiente", "etiqueta": "Saldo pendiente"},
      "vigencia_hasta": "2026-08-02",
      "garantia_vigente": false,
      "articulos": [
        {"articulo_id": 6101, "clave": "LAV-19", "nombre": "LAVADORA 19 KG", "unidades": "1"}
      ],
      "garantia_abierta": {
        "id": "8d0c6f0e-3b0a-4a77-9a55-2a8f5c1d7e10",
        "folio": "GA-002781",
        "estado": "en_oficina",
        "paso": 3,
        "pasos_total": 5,
        "etiqueta": "En la oficina",
        "desde": "2026-12-19T16:00:00Z",
        "dias_en_fase": 4,
        "detenido": false,
        "tono": "en_curso",
        "te_toca": ""
      }
    }
  ],
  "garantias_por_vincular": [
    {
      "id": "3f1e2d4c-5b6a-4789-8a9b-0c1d2e3f4a5b",
      "folio": "GA-002790",
      "estado": "por_recolectar",
      "paso": 1,
      "pasos_total": 5,
      "etiqueta": "Abierto",
      "desde": "2026-12-22T17:40:00Z",
      "dias_en_fase": 0,
      "detenido": false,
      "tono": "te_toca",
      "te_toca": "Te toca recolectarlo"
    }
  ]
}
```

- `venta_id` es el identificador de la venta en Microsip; es el que se manda
  al abrir.
- `vigencia_hasta` = fecha de la venta + 12 meses, el mismo día del mes; si
  ese mes no tiene el día, el último del mes (una venta del 29 de febrero vence
  el 28 de febrero del año siguiente). `garantia_vigente` dice si
  hoy todavía está cubierta (el último día cuenta). Abrir fuera de vigencia no
  se bloquea; la pantalla sólo lo muestra.
- `estado_cuenta`: saldo mayor a cero es `saldo_pendiente`; si no, `liquidada`.
  **Los montos (total y saldo) no viajan**: la pantalla sólo muestra el estado.
- `garantia_abierta` aparece cuando la venta ya tiene un folio que no está
  cerrado ni cancelado: la pantalla muestra el chip con el folio y **Ver
  folio** en lugar de abrir otro.
- `garantia_abierta` y cada elemento de `garantias_por_vincular` traen la
  **banda de garantía** que la app del cobrador pinta en el detalle de venta y
  en el detalle de cliente (ver "Banda de garantía" abajo).
- `garantias_por_vincular` (siempre presente, `[]` si no hay) son los folios de
  **cliente** del cliente que no están cerrados ni cancelados y todavía **no
  tienen venta** (`venta_por_vincular=true`): no salen en ninguna venta de la
  lista. Los folios de piso no salen. Viene igual con `?folio=`.
- Los campos del domicilio que Microsip no tiene no viajan (en dev, 5,906 de
  43,834 domicilios principales no tienen código postal). `localidad` es la
  población; `ciudad` es la ciudad del domicilio y, sólo si Microsip no la
  tiene, la población. `clave` del artículo viaja cuando el artículo tiene
  clave.
- Se listan las 20 ventas más recientes del cliente.
- Cliente que no existe: 422 `warranty_client_not_found`.

### Abrir el folio

`POST /garantias` para origen `cliente` ahora sólo necesita:

```json
{
  "origen": "cliente",
  "cliente_id": 24037,
  "venta_id": 118233,
  "description": "Costura abierta en el respaldo",
  "gps_lat": 19.4126,
  "gps_lon": -102.0569,
  "device_created_at": "2026-12-09T17:40:00Z"
}
```

El servidor toma de la venta `estado_cuenta`, `vigencia_hasta` y el domicilio
(con su ubicación aproximada). **Si el teléfono los manda, se ignoran**: los
campos siguen en el contrato para no romper versiones viejas, pero ya no
cuentan. Única excepción: si el cliente no tiene calle en Microsip, se usa la
`calle` que mande el teléfono; si tampoco la manda, 422
`warranty_address_required`. `gps_lat`/`gps_lon` siguen siendo la ubicación del cobrador al
guardar.

Permisos: abrir un folio de **cliente** pide `garantias:crear` **y**
`clientes:leer`, porque la respuesta trae el domicilio, su ubicación y el
estado de cuenta; sin `clientes:leer` responde 403. El folio de piso sólo pide
`garantias:crear`.

Errores nuevos (422): `warranty_client_not_found` (el cliente no existe) y
`warranty_sale_not_of_client` (la venta no existe o es de otro cliente).

**Una sola garantía abierta por venta.** Si la venta ya tiene un folio que no
está cerrado ni cancelado, abrir otro responde **409**
`warranty_sale_has_open_folio` con el mensaje
`la venta ya tiene abierta la garantía GA-002781`. Los artículos que fallen
después se agregan a ese folio. Al cerrar o cancelar ese folio, la venta vuelve
a admitir uno. El reintento de la misma apertura (misma `Idempotency-Key` y
mismo cuerpo) sigue devolviendo el folio original, no el 409. No aplica a
folios de piso. El
domicilio sólo exige calle.

Después se agregan los artículos elegidos con `POST /garantias/{id}/articulos`
(`articulo_id`, `clave`, `description`), como hoy. El folio de piso no cambia:
clave, descripción y falla.

**Pantallas:** App · Abrir folio desde una venta (cliente → venta → artículos
→ ¿qué le pasó?) y App · Abrir garantía desde el cliente (chip con el folio y
Ver folio).

#### Banda de garantía (detalle de venta y de cliente en la app)

"Garantía · En la oficina · paso 3 de 5 · desde 19 dic", con el subtítulo de lo
que le toca al cobrador y un color. **Todo lo decide el servidor**; el teléfono
no deriva nada del estado ni de las etapas.

| Campo | Tipo | Significado |
|-------|------|-------------|
| `estado` | `por_recolectar` · `en_oficina` · `por_entregar` · `terminado` | El grupo de la lista de garantías de la app (mismo código). `terminado` aquí sólo puede ser un folio **entregado** que espera cierre. |
| `paso`, `pasos_total` | `int` (1–5), siempre 5 | El paso simple de la app: 1 Abierto, 2 Recolectado, 3 En la oficina, 4 Listo para entregar, 5 Entregado. |
| `etiqueta` | `string` | El nombre del paso, con las mismas palabras que la lista de garantías de la app. |
| `desde` | RFC3339 UTC | Cuándo entró el folio a su **estado** actual (el `en_fase_desde` del seguimiento). |
| `dias_en_fase` | `int` | Días completos en ese estado. |
| `detenido` | `bool` | Lleva el umbral de días de su estado o más (abierto 2, en proceso 10, listo para entrega 3). |
| `tono` | `en_curso` · `te_toca` · `lista` · `atencion` | El color. En orden: `atencion` si está detenido; si no, `lista` cuando es `por_entregar`, `te_toca` cuando es `por_recolectar`, y `en_curso` en lo demás. |
| `te_toca` | `string` | Lo que le toca al cobrador: `Te toca recolectarlo` (por recolectar), `Te toca entregarla en tu visita` (por entregar). **Vacío** cuando no le toca nada; el teléfono muestra entonces "No te toca nada por ahora". |

Un ejemplo por estado:

| Folio | `estado` | `paso` · `etiqueta` | `tono` | `te_toca` |
|-------|----------|---------------------|--------|-----------|
| Artículo todavía en casa del cliente | `por_recolectar` | 1 · Abierto | `te_toca` | Te toca recolectarlo |
| Recolectado, aún no recibido en oficina | `en_oficina` | 2 · Recolectado | `en_curso` | (vacío) |
| En revisión, proveedor o taller | `en_oficina` | 3 · En la oficina | `en_curso` | (vacío) |
| Listo para entregar | `por_entregar` | 4 · Listo para entregar | `lista` | Te toca entregarla en tu visita |
| Entregado, falta cerrar | `terminado` | 5 · Entregado | `en_curso` | (vacío) |
| Cualquiera de los anteriores, detenido | (igual) | (igual) | `atencion` | (igual) |

Cerrados y cancelados no salen: no son garantías abiertas.

#### Buscar una venta por folio (escritorio)

`GET /garantias/clientes/{cliente_id}/ventas?folio=S00118233` devuelve la
**misma forma** de respuesta pero sólo con esa venta del cliente (cero o una),
de cualquier antigüedad (la lista sin `folio` trae sólo las recientes). Mismos
permisos (`garantias:crear` y `clientes:leer`). Sin el parámetro, no cambia.

### Abrir sin señal: tres formas y "venta por vincular"

El cobrador sin señal no puede elegir la venta de la lista del servidor. El
mismo `POST /garantias` de origen `cliente` acepta ahora **tres formas**, según
cómo se nombre la venta:

| Forma | Cuerpo | Resultado |
|-------|--------|-----------|
| a. `venta_id` | `"venta_id": 118233` | Igual que siempre: la venta se lee por su id. |
| b. `venta_folio` | `"venta_folio": "S00118233"` | El folio de venta que el teléfono tiene en local (el `FOLIO` de la venta, como en cobranza). El servidor lo busca **entre todas las ventas de ese cliente** (no sólo las 20 más recientes), sin distinguir mayúsculas ni espacios en los extremos. Si lo encuentra, el resultado es **idéntico a (a)**. Si **ninguna** venta del cliente lo tiene, **no se rechaza**: el folio se abre "por vincular" (c) y el texto queda guardado. Máximo 20 caracteres, contados después de quitar espacios de los extremos. Si el texto es más ancho que la columna del folio de venta (9 caracteres), no puede coincidir con ninguna venta y se abre por vincular sin consultar. **Si resuelve a una venta que ya tiene un folio abierto, tampoco es 409**: el teléfono ya recolectó, así que se abre por vincular con el texto guardado (el 409 llega al vincular). |
| c. ninguno | sin `venta_id` ni `venta_folio` | Folio **"venta por vincular"**: `cliente_nombre` y domicilio salen del domicilio principal del cliente en Microsip (con el mismo respaldo de `calle` del teléfono); `estado_cuenta`, `vigencia_hasta` y `venta_id` van **ausentes**. El cliente debe existir (422 `warranty_client_not_found`). La regla de una garantía abierta por venta no aplica: no hay venta. |

`venta_id` y `venta_folio` juntos responden **422**
`warranty_sale_id_and_folio_exclusive` ("manda el id de la venta o su folio, no
los dos"). `venta_folio` en un folio de piso responde 422
`warranty_sale_folio_not_allowed`. La huella de idempotencia incluye
`venta_folio`: reenviar la misma `Idempotency-Key` con otro `venta_folio` es
`warranty_idempotency_key_mismatch`, no un reenvío.

**Dónde queda el `venta_folio` que nadie resolvió.** No hay columna para él (no
se creó migración): va en la descripción del evento `folio_abierto`
(`Folio de venta capturado en el teléfono: S-0099`) y el servidor lo devuelve
como `venta_folio_capturado` mientras el folio siga sin venta. Una vez
vinculado, deja de viajar (el evento conserva el texto en la línea de tiempo).

#### Campos nuevos del folio

Todo folio (`GET /garantias`, `GET /garantias/{id}` y la respuesta de cada
comando) trae:

| Campo | Tipo | Significado |
|-------|------|-------------|
| `venta_por_vincular` | `bool`, siempre presente | `true` si es un folio de **cliente sin venta** (`venta_id` ausente). Los de piso y los que tienen venta, `false`. |
| `venta_folio_capturado` | `string`, ausente si no hay | El folio de venta que mandó el teléfono y que ninguna venta del cliente tenía. Sólo mientras `venta_por_vincular` sea `true`. |

`venta_id`, `estado_cuenta` y `vigencia_hasta` **pueden venir ausentes** en un
folio de cliente por vincular; las pantallas no deben asumirlos presentes.

#### Vincular la venta

`POST /garantias/{id}/vincular-venta`, con `Idempotency-Key` como los demás
comandos:

```json
{
  "venta_id": 118233,
  "gps_lat": 19.4126,
  "gps_lon": -102.0569,
  "device_created_at": "2026-12-22T17:40:00Z"
}
```

(`gps_lat`/`gps_lon` opcionales, como en los demás comandos.) Responde 200 con
el folio completo. El servidor toma de la venta `venta_id`, `estado_cuenta` y
`vigencia_hasta`; el folio **conserva su estado** y se registra el evento
`venta_vinculada` ("Venta vinculada", con el folio de la venta como descripción).
Permisos: los mismos que abrir un folio de cliente, `garantias:crear` y
`clientes:leer`.

| Caso | Respuesta |
|------|-----------|
| La venta no existe o es de otro cliente | 422 `warranty_sale_not_of_client` |
| El cliente del folio ya no existe en Microsip | 422 `warranty_client_not_found` |
| La venta ya tiene un folio abierto (no cerrado ni cancelado) | **409** `warranty_sale_has_open_folio`, con el folio en el mensaje |
| El folio ya tiene **otra** venta | 422 `warranty_sale_already_linked` ("el folio ya tiene una venta vinculada") |
| Folio de piso | 422 `warranty_sale_not_allowed` |
| Folio cerrado o cancelado | 422 `warranty_state_transition_forbidden` |
| La misma venta que el folio ya tiene, con **otra** clave | 200 con el folio, sin escribir (ya está hecho); otra venta distinta es 422 `warranty_sale_already_linked` |
| Reintento idéntico (misma clave, mismo cuerpo) | 200 con el folio vinculado, sin escribir |
| Misma clave con otra `venta_id` | 409 `warranty_idempotency_key_mismatch` |

#### La compuerta: sin venta no se avanza más allá de recolectado

Mientras `venta_por_vincular` sea `true` y el folio no esté cerrado ni
cancelado, el folio **sí** puede: agregar artículos, recolectar (iniciar
proceso, `pendiente_recoleccion`, `recolectado`, incluida la recolección en
domicilio de un paso), **mover de ubicación** un artículo, cancelar y vincular la venta. Mover queda
abierto porque recolectar deja el artículo en tránsito, y en tránsito el folio
no se puede cancelar (`warranty_folio_item_outside`): sin poder moverlo a
almacén, un folio cuya venta nunca aparece no tendría salida. **Todo lo demás** responde
**422** `warranty_sale_not_linked` ("vincula la venta antes de continuar"):
avanzar un artículo a cualquier etapa después de `recolectado`, registrar
diagnóstico o dictamen, cambio físico, no devuelto, desenlace, mover de
ubicación, marcar listo para entrega, entregar y cerrar.

El servidor es la fuente de verdad: `acciones_disponibles` del folio y de cada
artículo ya reflejan la compuerta (no ofrecen lo que respondería
`warranty_sale_not_linked`), y la pantalla sólo pinta lo que viene. En
`seguimiento`, el `siguiente_paso` de un folio por vincular es
`{"accion": "vincular_venta", "etiqueta": "Vincular venta"}` cuando el folio ya
tiene artículos; mientras no tiene ninguno, el siguiente paso es
`agregar_articulo`. Al vincular, la
compuerta se levanta y el folio sigue donde iba.

## 5 · Mis folios

`GET /garantias?mios=true` deja sólo los folios que abrió el usuario
autenticado. Se compara con `abierto_por`, que guarda el nombre del usuario al
abrir (ver "Pendiente": cambios de nombre y nombres repetidos). `mios` acepta `true` o `false`; otro valor es 422.

El contador del menú lateral (D3) es
`GET /garantias/contadores?mios=true` → el `total` de la vista `por_entregar`.

**Pantallas:** App · Garantías (inicio) y Menú con contador.

## 6 · Seguimiento, vistas y contadores

### `seguimiento` en cada folio

`GET /garantias` (cada elemento de `items`) y `GET /garantias/{id}` (en
`garantia`) traen un objeto `seguimiento`. Las respuestas de los comandos no lo
traen.

```json
"seguimiento": {
  "fase": 2,
  "fase_etiqueta": "En proceso",
  "en_fase_desde": "2026-11-26T09:00:00Z",
  "dias_en_fase": 12,
  "detenido": true,
  "umbral_dias": 10,
  "ultimo_movimiento": "2026-11-29T10:00:00Z",
  "dias_sin_movimiento": 10,
  "siguiente_paso": {
    "accion": "avanzar_articulo",
    "etiqueta": "Recibir dictamen",
    "articulo_id": "5b3f7d1e-2c44-4f0e-9f1d-0a2b3c4d5e6f",
    "etapa_destino": "dictamen_recibido"
  },
  "vista": {"codigo": "proveedor_taller", "etiqueta": "Proveedor y taller"},
  "grupo_app": {"codigo": "en_oficina", "etiqueta": "En la oficina"},
  "paso_app": {"numero": 3, "etiqueta": "En la oficina"},
  "articulo_principal": "Lavadora 19 kg",
  "hitos": [
    {"codigo": "folio_abierto", "etiqueta": "Folio abierto", "fecha": "2026-11-25T18:10:00Z", "estado": "hecho"},
    {"codigo": "recolectado", "etiqueta": "Recolectado", "fecha": "2026-11-27T15:40:00Z", "estado": "hecho"},
    {"codigo": "en_revision", "etiqueta": "En revisión", "fecha": "2026-11-28T17:00:00Z", "estado": "hecho"},
    {"codigo": "orden_generada", "etiqueta": "Orden a proveedor generada", "fecha": "2026-11-28T21:20:00Z", "estado": "hecho"},
    {"codigo": "enviado_proveedor", "etiqueta": "Enviado a proveedor", "fecha": "2026-11-29T16:00:00Z", "estado": "actual"},
    {"codigo": "dictamen_recibido", "etiqueta": "Dictamen recibido", "estado": "pendiente"},
    {"codigo": "reparado_proveedor", "etiqueta": "Reparado por proveedor", "estado": "pendiente"},
    {"codigo": "listo_entrega", "etiqueta": "Listo para entrega", "estado": "pendiente"},
    {"codigo": "entregado", "etiqueta": "Entregado", "estado": "pendiente"}
  ]
}
```

| Campo | Qué es |
|-------|--------|
| `fase` | Paso del anillo: 1 Abierto, 2 En proceso, 3 Listo para entrega, 4 Entregado, 5 Cerrado. No viene si el folio está cancelado (anillo gris con X). |
| `en_fase_desde`, `dias_en_fase` | Desde cuándo está en su estado actual y cuántos días completos lleva. |
| `detenido`, `umbral_dias` | `detenido` es `dias_en_fase >= umbral_dias`. Umbrales: abierto 2 d, en proceso 10 d, listo para entrega 3 d. Entregado, cerrado y cancelado no tienen umbral (nunca detenido). Folio detenido = pista del anillo punteada. |
| `ultimo_movimiento`, `dias_sin_movimiento` | Fecha del último hito alcanzado y días desde entonces (el "· 10 d" de la bitácora). |
| `siguiente_paso` | El botón principal (D5). Ver tabla de acciones abajo. No viene si no hay nada que hacer. |
| `vista` | Vista de pendientes del escritorio. No viene en cerrados ni cancelados. |
| `grupo_app` | Grupo de la app (D1). |
| `paso_app` | Uno de los cinco pasos simples de la app (D2). No viene si está cancelado. |
| `articulo_principal` | Descripción del primer artículo: columna Artículo de la bandeja. |
| `hitos` | Bitácora al pasar el cursor por la Fase. `estado`: `hecho`, `actual` o `pendiente`; los pendientes no traen `fecha`. Antes del diagnóstico aparece `segun_diagnostico` ("Según el diagnóstico"). Con folio entregado o cerrado, o de piso en `listo_entrega`, se agrega `folio_cerrado` ("Cerrado"); con folio cancelado se quitan los pendientes y se agrega `folio_cancelado` ("Cancelado"). En un cambio físico se sigue al original hasta el cambio y después al reemplazo ("Reemplazo listo para entrega"). |

Acciones de `siguiente_paso.accion` y el endpoint que corresponde:

| `accion` | Endpoint |
|----------|----------|
| `agregar_articulo` | `POST /garantias/{id}/articulos` |
| `iniciar_proceso` | `POST /garantias/{id}/iniciar-proceso` |
| `avanzar_articulo` | `POST /garantias/{id}/articulos/{articulo_id}/avanzar` con `etapa_destino` |
| `registrar_diagnostico` | `POST …/articulos/{articulo_id}/diagnostico` (opciones: catálogo `rutas`, `roles_decisor`) |
| `registrar_dictamen` | `POST …/articulos/{articulo_id}/dictamen` (opciones: `dictamenes`) |
| `respuesta_cliente` | Tras un dictamen "sin falla": avanzar a `listo_entrega`, `POST …/cambio-fisico` o `POST …/no-devuelto` |
| `registrar_desenlace` | `POST …/articulos/{articulo_id}/desenlace` (opciones: `desenlaces` con `registrable: true`) |
| `marcar_listo_entrega` | `POST /garantias/{id}/listo-entrega` |
| `entregar` | `POST /garantias/{id}/entregar` (el cobrador) |
| `cerrar` | `POST /garantias/{id}/cerrar` |

El servidor sólo propone pasos que el comando acepta: un botón que muestra el
API nunca termina en un 422 por regla de estado.

`siguiente_paso` es **la sugerencia**, no la lista de lo permitido: es un solo
botón y puede apuntar a un artículo aunque el folio acepte también otro
comando. Para habilitar o deshabilitar los botones del folio se usa
`acciones_disponibles` del folio (abajo), nunca `siguiente_paso`.

### `acciones_disponibles` en cada folio

Con `venta_por_vincular=true` la lista **no trae** `marcar_listo_entrega`,
`entregar` ni `cerrar` (compuerta de §4, "Abrir sin señal") y `siguiente_paso` es
`vincular_venta`.

Cada folio (`GET /garantias` en cada elemento de `items`, `GET /garantias/{id}`
en `garantia`, y la respuesta de **todos** los comandos) trae
`acciones_disponibles`: los comandos de folio que el API acepta ahora. Siempre
viene; si el folio no acepta ninguno es `[]`. Los botones del folio ("Agregar
artículo", "Iniciar proceso", "Listo para entrega", "Entregar", "Cerrar",
"Cancelar") se habilitan si su acción viene en la lista y se deshabilitan si no
viene; la pantalla no arma la regla.

Ejemplo (folio de cliente en proceso, con el original en standby después de
un "no devuelto"; respuesta real de la prueba
`TestAccionesFolio_SerializadasEnDetalleYBandeja`):

```json
"estado": "en_proceso",
"acciones_disponibles": [
  {"accion": "agregar_articulo", "etiqueta": "Agregar artículo"},
  {"accion": "marcar_listo_entrega", "etiqueta": "Marcar listo para entrega"},
  {"accion": "cancelar", "etiqueta": "Cancelar garantía"}
],
"seguimiento": {
  "siguiente_paso": {"accion": "registrar_desenlace", "etiqueta": "Registrar destino", "articulo_id": "…"}
}
```

Aquí `siguiente_paso` sugiere registrar el destino del artículo en standby,
pero el folio ya se puede marcar listo para entrega (standby cuenta como listo,
y el destino también se puede registrar después de cerrar). El botón "Listo
para entrega" va habilitado porque viene en `acciones_disponibles`.

Con un artículo en el proveedor o en tránsito, el folio no se puede cancelar:

```json
"estado": "en_proceso",
"acciones_disponibles": [
  {"accion": "agregar_articulo", "etiqueta": "Agregar artículo"}
]
```

| `accion` | Endpoint | Etiqueta | Viene cuando |
|----------|----------|----------|--------------|
| `agregar_articulo` | `POST /garantias/{id}/articulos` | "Agregar artículo" | Folio abierto o en proceso |
| `vincular_venta` | `POST /garantias/{id}/vincular-venta` | "Vincular venta" | Folio **de cliente** con `venta_por_vincular=true` que no está cerrado ni cancelado |
| `iniciar_proceso` | `POST /garantias/{id}/iniciar-proceso` | "Iniciar proceso" | Folio abierto con al menos un artículo |
| `marcar_listo_entrega` | `POST /garantias/{id}/listo-entrega` | "Marcar listo para entrega" | Folio en proceso y cada artículo listo: en standby o terminado, o en `listo_entrega` si el folio es de cliente (uno de piso se reingresa antes) |
| `entregar` | `POST /garantias/{id}/entregar` | "Entregar" | Folio **de cliente** listo para entrega, con la misma regla de artículos listos. Nunca en un folio de piso |
| `cerrar` | `POST /garantias/{id}/cerrar` | "Cerrar garantía" | Folio de cliente entregado, o folio **de piso** listo para entrega (con sus artículos reingresados, en standby o con su desenlace; §8) |
| `cancelar` | `POST /garantias/{id}/cancelar` | "Cancelar garantía" | Folio abierto o en proceso, sin ningún artículo en `proveedor` ni `en_transito`. Un folio listo para entrega ya no se cancela |

- Las etiquetas son las mismas que usa `siguiente_paso` para la misma acción.
- Igual que la lista de cada artículo, cubre sólo las reglas de estado (estado
  del folio, origen, etapa y ubicación de los artículos). **No revisa
  permisos** ni el cuerpo: sin `garantias:cerrar` cancelar sigue respondiendo
  403, y sin `motivo` responde 422 aunque `cancelar` venga en la lista. Lo
  mismo con la `justificacion_desvio` de cerrar.
- `POST /garantias/{id}/no-entregado` ("No se pudo entregar") no está en esta
  lista.
- Cada comando revisa su regla con la misma función que arma la lista; una
  prueba recorre cada estado de folio × origen × conjunto de artículos
  (ninguno, uno en cada etapa y ubicación, original en standby con su
  reemplazo en cada etapa) y comprueba que cada acción listada la acepta su
  comando y cada una no listada la rechaza.

### `acciones_disponibles` en cada artículo

Cada artículo de `articulos[]` trae `acciones_disponibles`: los comandos de
ese artículo que el API acepta en el estado actual del folio y del artículo.
Viene en `GET /garantias` (cada folio de `items`), en `GET /garantias/{id}` y
en la respuesta de todos los comandos que devuelven el folio. Siempre está
presente; si el artículo no acepta nada es `[]`. Es lo que arma el menú "Más
acciones": lo que no viene en la lista, el escritorio no lo ofrece.

Ejemplo (artículo en taller, folio en proceso; respuesta real de la prueba
`TestObtenerGarantia_CaminoFeliz_JSONCompleto`):

```json
"articulos": [
  {
    "id": "22222222-2222-2222-2222-222222222222",
    "etapa": "en_taller",
    "ubicacion": "taller",
    "acciones_disponibles": [
      {"accion": "avanzar_articulo", "etiqueta": "Marcar reparado", "etapa_destino": "reparado_taller"},
      {"accion": "cambio_fisico", "etiqueta": "Autorizar cambio físico"},
      {"accion": "mover_articulo", "etiqueta": "Mover de ubicación"}
    ]
  }
]
```

Un folio cerrado con su artículo entregado trae `"acciones_disponibles": []`
(antes el escritorio ofrecía diagnóstico, dictamen, cambio físico y destino, y
el API respondía 422 `warranty_folio_operation_not_allowed`).

| `accion` | Endpoint | Etiqueta |
|----------|----------|----------|
| `avanzar_articulo` | `POST …/articulos/{articulo_id}/avanzar` con `etapa_destino` | Una entrada por cada etapa destino válida: "Programar recolección", "Recolectar", "Recibir en revisión", "Enviar a proveedor", "Recibir dictamen", "Marcar reparado", "Marcar listo para entrega", "Reingresar a inventario". En un folio de cliente abierto o en proceso, el artículo en `registrado` trae también "Recolectar" (`recolectado`): ver "Recolectar en domicilio" abajo |
| `registrar_diagnostico` | `POST …/articulos/{articulo_id}/diagnostico` | "Registrar diagnóstico" |
| `registrar_dictamen` | `POST …/articulos/{articulo_id}/dictamen` | "Registrar dictamen" |
| `cambio_fisico` | `POST …/articulos/{articulo_id}/cambio-fisico` | "Autorizar cambio físico" |
| `no_devuelto` | `POST …/articulos/{articulo_id}/no-devuelto` | "Marcar no devuelto" |
| `registrar_desenlace` | `POST …/articulos/{articulo_id}/desenlace` | "Registrar destino" |
| `mover_articulo` | `POST …/articulos/{articulo_id}/mover` | "Mover de ubicación" |

- `etapa_destino` sólo viene con `avanzar_articulo`. Las etiquetas de avanzar
  son las mismas que usa `siguiente_paso` para el mismo destino.
- Las acciones de folio (`agregar_articulo`, `iniciar_proceso`,
  `marcar_listo_entrega`, `entregar`, `cerrar`, `cancelar`) no van aquí: van
  en el `acciones_disponibles` del folio.
  `respuesta_cliente` tampoco: sus tres opciones vienen como entradas propias
  (`avanzar_articulo` a `listo_entrega`, `cambio_fisico`, `no_devuelto`).
- Diagnóstico, dictamen, destino y mover piden un valor (ruta, dictamen,
  desenlace, ubicación). Si la acción viene en la lista, todos los valores del
  catálogo son aceptados, salvo: en `registrar_desenlace` sólo los desenlaces
  con `registrable: true`, y en `mover_articulo` sólo las ubicaciones manuales
  distintas de la actual (no `entregado` ni `baja`).
- La lista cubre las reglas de estado (estado del folio, etapa, origen, ruta,
  rol del artículo). No revisa permisos ni el cuerpo: un usuario sin
  `garantias:…` sigue recibiendo 403 y un cuerpo sin `rol_decisor`, 422.
- La lista se calcula con las mismas guardas que usan los comandos; una
  prueba recorre todas las combinaciones de estado de folio × origen × etapa ×
  rol × ruta × ubicación y comprueba que cada acción listada la acepta su
  comando y cada una no listada la rechaza.

#### Recolectar en domicilio

En la operación real el cobrador abre la garantía en casa del cliente y se
lleva el artículo en ese momento. Por eso, en un folio de **cliente** en
`abierto` o `en_proceso`, el artículo en `registrado` trae:

```json
{"accion": "avanzar_articulo", "etiqueta": "Recolectar", "etapa_destino": "recolectado"}
```

y `POST …/articulos/{articulo_id}/avanzar` con `"etapa_destino": "recolectado"`
lo acepta. El servidor hace, en una sola operación y en la misma transacción,
lo que antes eran tres pasos de oficina:

1. Si el folio está `abierto`, lo pasa a `en_proceso` (lo mismo que "Iniciar
   proceso", con su misma regla: al menos un artículo).
2. Avanza el artículo `registrado → pendiente_recoleccion`.
3. Lo avanza `pendiente_recoleccion → recolectado`; la ubicación pasa de
   `domicilio_cliente` a `en_transito`.

La bitácora queda igual que si se hubieran hecho los pasos por separado, con el
mismo usuario, `device_created_at` y GPS en los tres eventos (el GPS del evento
de `recolectado` es el que audita el cierre):

| # | `tipo` | Artículo | `etapa_desde → etapa_hasta` | Ubicación |
|---|--------|----------|-----------------------------|-----------|
| 1 | `folio_en_proceso` | — | — | — |
| 2 | `etapa_avanzada` | sí | `registrado → pendiente_recoleccion` | sin cambio |
| 3 | `etapa_avanzada` | sí | `pendiente_recoleccion → recolectado` | `domicilio_cliente → en_transito` |

El evento 1 sólo aparece si el folio estaba `abierto`. El reintento del
teléfono con el mismo `Idempotency-Key` y el mismo cuerpo responde 200 sin
escribir; con otro cuerpo, 409 `warranty_idempotency_key_mismatch`, igual que
los demás comandos.

Ejemplo (folio de cliente abierto con su artículo recién registrado; respuesta
real de la prueba `TestRecolectarEnDomicilio_DetalleDelFolioAbierto`):

```json
"estado": "abierto",
"acciones_disponibles": [
  {"accion": "agregar_articulo", "etiqueta": "Agregar artículo"},
  {"accion": "iniciar_proceso", "etiqueta": "Iniciar proceso"},
  {"accion": "cancelar", "etiqueta": "Cancelar garantía"}
],
"seguimiento": {
  "siguiente_paso": {"accion": "iniciar_proceso", "etiqueta": "Iniciar proceso"}
},
"articulos": [
  {
    "etapa": "registrado",
    "ubicacion": "domicilio_cliente",
    "acciones_disponibles": [
      {"accion": "avanzar_articulo", "etiqueta": "Recolectar", "etapa_destino": "recolectado"}
    ]
  }
]
```

- En `en_proceso` el artículo en `registrado` trae las dos: "Programar
  recolección" (`pendiente_recoleccion`, la oficina programa la visita) y
  "Recolectar" (`recolectado`, el cobrador ya lo tiene).
- Un artículo en `pendiente_recoleccion` sigue igual: "Recolectar" de un solo
  paso, sólo con el folio en proceso.
- **Folios de piso no**: el artículo ya está en la tienda, no hay recolección.
- `listo_entrega`, `entregado`, `cerrado` y `cancelado` no la ofrecen y el
  comando la rechaza.
- El folio sigue ofreciendo "Iniciar proceso" y `siguiente_paso` no cambia
  (en `abierto` sigue siendo "Iniciar proceso"): es el botón principal del
  escritorio, y la oficina puede seguir iniciando el proceso y programando la
  recolección como antes. El teléfono pinta "Recolectar" desde
  `acciones_disponibles` del artículo, no desde `siguiente_paso`.
- El catálogo `transiciones` de `GET /garantias/catalogos` incluye
  `recolectado` entre los siguientes de `registrado` para origen `cliente`,
  porque el comando lo acepta. El catálogo no conoce el estado del folio; lo
  que vale para un artículo concreto es su `acciones_disponibles`.

### Vistas de la bandeja

Cada folio está a lo más en una vista. Se decide por el estado del folio y por
el artículo **menos avanzado** de los que siguen activos (no terminados ni en
espera de destino):

| Vista (`codigo`) | Etiqueta | Folios que cuenta |
|------------------|----------|-------------------|
| `por_recibir` | Por recibir | Abierto o en proceso, sin artículos o con alguno en `registrado`, `pendiente_recoleccion` o `recolectado`. |
| `en_revision` | En revisión | Si no, con alguno en `en_revision` (espera diagnóstico). |
| `proveedor_taller` | Proveedor y taller | Si no, con alguno en `orden_generada`, `enviado_proveedor`, `dictamen_recibido`, `reparado_proveedor`, `espera_respuesta_cliente`, `en_taller`, `reparado_taller` o `cambio_autorizado`. |
| `por_entregar` | Por entregar | Folio de cliente en `listo_entrega`, o en proceso con todos sus artículos listos (falta marcarlo listo para entrega). |
| `por_cerrar` | Por cerrar | Folio `entregado`, o folio de piso en `listo_entrega` (se cierra sin entrega, §8). |

Cerrados y cancelados no están en ninguna vista; sólo en "Todas".

Filtro: `GET /garantias?vista=proveedor_taller`. Se combina con los demás
filtros (`origen`, `estado`, `mios`, fechas…). Vista desconocida: 422.

### Contadores

`GET /garantias/contadores` · permiso `garantias:leer`. Acepta **los mismos
filtros que `GET /garantias` excepto `vista` y la paginación** (`cursor`,
`limit`): `q`, `estado`, `origen`, `cliente_id`, `etapa`, `ubicacion`,
`desde`, `hasta`, `mios`. Los dos endpoints validan y arman los filtros con el
mismo constructor, así que un filtro inválido da el mismo 422 en los dos y un
filtro nuevo de la bandeja llega solo a los contadores.

La regla: para cualquier combinación de filtros, el `total` de la vista `X` es
el número de folios que lista `GET /garantias?vista=X&<mismos filtros>`
(recorriendo todas las páginas), y `todas` es el de
`GET /garantias?<mismos filtros>`. La prueba de integración
`TestGarHTTP_E2E_ContadoresConLosFiltrosDeLaLista` lo compara contra Firebird
para diez combinaciones (sin filtros, `estado`, `etapa`, `ubicacion`, `q`,
`mios`, `origen`, `estado`+`etapa` y ventana de fechas). Única excepción:
una vista con más de 1,000 folios no se puede listar (422
`warranty_view_too_many`), pero su contador sí trae el número.

Ejemplo: `GET /garantias/contadores?estado=en_proceso&etapa=en_taller&mios=true`
cuenta, por vista, los folios en proceso que abrió el usuario y tienen algún
artículo en taller — lo mismo que mostraría la bandeja con esos filtros al
elegir cada vista.

```json
{
  "todas": 21,
  "vistas": [
    {"codigo": "por_recibir", "etiqueta": "Por recibir", "total": 3},
    {"codigo": "en_revision", "etiqueta": "En revisión", "total": 5},
    {"codigo": "proveedor_taller", "etiqueta": "Proveedor y taller", "total": 7},
    {"codigo": "por_entregar", "etiqueta": "Por entregar", "total": 2},
    {"codigo": "por_cerrar", "etiqueta": "Por cerrar", "total": 4}
  ]
}
```

`todas` cuenta todos los folios que cumplen los filtros, en cualquier estado.
Las cinco vistas vienen siempre, en ese orden, con 0 cuando no hay folios.

**Pantallas:** Escritorio · Bandeja (columna Fase con anillo, número de paso y
tiempo; columna Siguiente paso; bitácora al pasar el cursor; menú Vistas con
contador). App · Garantías (grupos, aviso de detenido, pasos simples).

### Grupo y paso de la app

| `grupo_app` | Etiqueta | Folios |
|-------------|----------|--------|
| `por_entregar` | Por entregar | Folio de cliente en `listo_entrega`. |
| `por_recolectar` | Por recolectar | Abierto o en proceso con algún artículo todavía con el cliente (`registrado` o `pendiente_recoleccion`). |
| `en_oficina` | En la oficina | El resto de abiertos o en proceso, y el folio de piso en `listo_entrega` (lo cierra la oficina, el cobrador no lo entrega). |
| `terminado` | Entregados y cerrados | Entregado, cerrado o cancelado ("Ver entregados y cerrados"). |

"Con problema" (D1, D6) es lo que el teléfono no ha podido enviar o el API le
rechazó; lo sabe el teléfono, no el servidor.

`paso_app`: 1 Abierto (algún artículo sigue con el cliente o no hay
artículos), 2 Recolectado (recogido, aún no recibido en la oficina), 3 En la
oficina, 4 Listo para entregar, 5 Entregado (también cerrado). Un folio de piso
empieza en 3; cerrado sin entrega también es 5.

## 7 · Ruta de cada artículo y detalle

`GET /garantias/{id}` agrega:

- `garantia.seguimiento` (el mismo de la bandeja).
- En cada artículo, `ruta_articulo` y `siguiente_paso`.
- `auditoria_entrega` cuando el folio está entregado o cerrado.

`ruta` (ya existía) sigue siendo la ruta de reparación (`proveedor`/`taller`);
lo nuevo es `ruta_articulo`.

```json
{
  "garantia": {
    "id": "8d0c6f0e-3b0a-4a77-9a55-2a8f5c1d7e10",
    "folio": "GA-002777",
    "estado": "en_proceso",
    "articulos": [
      {
        "id": "5b3f7d1e-2c44-4f0e-9f1d-0a2b3c4d5e6f",
        "description": "Ropero 3 puertas",
        "ruta": "taller",
        "etapa": "en_taller",
        "ruta_articulo": {
          "tipo": "taller",
          "tipo_etiqueta": "Taller",
          "pasos": [
            {"codigo": "registrado", "etiqueta": "Registrado", "fecha": "2026-11-28T15:15:00Z", "estado": "hecho"},
            {"codigo": "pendiente_recoleccion", "etiqueta": "Pendiente de recolección", "fecha": "2026-11-28T16:00:00Z", "estado": "hecho"},
            {"codigo": "recolectado", "etiqueta": "Recolectado", "fecha": "2026-11-30T19:15:00Z", "estado": "hecho"},
            {"codigo": "en_revision", "etiqueta": "En revisión", "fecha": "2026-12-01T16:40:00Z", "estado": "hecho"},
            {"codigo": "en_taller", "etiqueta": "En taller", "fecha": "2026-12-02T15:00:00Z", "estado": "actual"},
            {"codigo": "reparado_taller", "etiqueta": "Reparado en taller", "estado": "pendiente"},
            {"codigo": "listo_entrega", "etiqueta": "Listo para entrega", "estado": "pendiente"},
            {"codigo": "entregado", "etiqueta": "Entregado", "estado": "pendiente"}
          ]
        },
        "siguiente_paso": {
          "accion": "avanzar_articulo",
          "etiqueta": "Marcar reparado",
          "articulo_id": "5b3f7d1e-2c44-4f0e-9f1d-0a2b3c4d5e6f",
          "etapa_destino": "reparado_taller"
        }
      }
    ],
    "seguimiento": { "…": "igual que en la bandeja" }
  },
  "eventos": [ "…" ],
  "auditoria_entrega": null
}
```

`ruta_articulo.tipo`:

| `tipo` | Etiqueta | Cuándo |
|--------|----------|--------|
| `antes_del_diagnostico` | Según el diagnóstico | Todavía sin ruta; lo que sigue aparece como `segun_diagnostico`. |
| `proveedor` | Proveedor | Ruta proveedor. |
| `taller` | Taller | Ruta taller. |
| `sin_falla` | Sin falla | Ruta proveedor con dictamen "sin falla". |
| `cambio_fisico` | Cambio físico | El original de un cambio físico (sigue a "En espera de destino" y luego `segun_destino`) y su reemplazo. |
| `reingreso` | Reingreso a inventario | Artículo de piso reingresado sin ruta de reparación. |

Los pasos `hecho` son los que de verdad pasaron, con la fecha del evento
registrado; los `pendiente` son el plan desde la etapa actual. Nada de esto se
guarda en la base: se calcula de las etapas y los eventos.

`auditoria_entrega` (pestaña Auditoría):

```json
"auditoria_entrega": {
  "resultado": "sin_ubicacion",
  "resultado_etiqueta": "Sin ubicación",
  "entregado_en": "2026-12-08T00:10:00Z",
  "requiere_justificacion": false
}
```

Con el folio entregado muestra lo que resultaría al cerrar en este momento;
`requiere_justificacion: true` cuando hay desvío y Cerrar pedirá la
justificación. Con el folio cerrado muestra lo que se guardó al cerrar. Trae
`distancia_m` cuando hay distancia que medir. Un folio de piso en
`listo_entrega` no trae `auditoria_entrega`; cerrado, trae `no_aplica` sin
`entregado_en` ni `distancia_m` (§8).

### `etiqueta` y `detalle` en cada evento

Cada elemento de `eventos` (`GET /garantias/{id}`) trae dos campos calculados
por el servidor para la línea de tiempo de la app; `tipo` y `description`
siguen igual:

```json
{
  "tipo": "diagnostico_registrado",
  "etiqueta": "Diagnóstico registrado",
  "detalle": "En revisión → En taller · Decide: Técnica · Artículo: Respaldo dañado",
  "description": "Se envía al taller"
}
```

- `etiqueta` (nunca vacía): nombre corto por tipo. La app nunca dice "folio",
  así que difiere de la etiqueta del catálogo (`tipos_evento`, la que muestra
  el escritorio) en los eventos de folio. `etapa_avanzada` se nombra por la
  etapa a la que llegó, con la etiqueta del catálogo de etapas
  ("Recolectado", "En revisión").

  | `tipo` | `etiqueta` |
  |--------|------------|
  | `folio_abierto` | Garantía registrada |
  | `folio_en_proceso` | Garantía en proceso |
  | `folio_listo_entrega` | Lista para entregar |
  | `articulo_agregado` | Artículo agregado |
  | `articulo_movido` | Artículo movido |
  | `etapa_avanzada` | la etapa de destino (sin ella: Etapa avanzada) |
  | `diagnostico_registrado` | Diagnóstico registrado |
  | `dictamen_registrado` | Dictamen registrado |
  | `cambio_autorizado` | Cambio autorizado |
  | `desenlace_registrado` | Desenlace registrado |
  | `devolucion_fallida` | No se pudo devolver |
  | `folio_entregado` | Entregada |
  | `folio_cerrado` | Garantía cerrada |
  | `folio_cancelado` | Garantía cancelada |
  | `evidencia_adjuntada` | Evidencia adjuntada |
  | `correccion` | Corrección |
  | `nota` | Nota |
  | `entrega_fallida` | No se pudo entregar |
  | `venta_vinculada` | Venta vinculada |

- `detalle` (puede venir `""`): una línea con lo que el evento ya trae, unido
  con " · " y con las mismas palabras que el Historial del escritorio: el
  cambio de etapa (`Recolectado → En revisión`), el de ubicación
  (`Almacén de revisión → Taller`), `Decide: <rol>`, `Motivo: <motivo de no
  entrega>` y `Artículo: <descripción>` cuando el evento es de un artículo. No
  repite `description` (si la descripción del evento es el nombre del
  artículo, el artículo no se agrega).

**Pantallas:** Escritorio · Detalle del folio (línea de 5 pasos con
`seguimiento.fase`, botón Siguiente paso, Ruta del artículo por artículo,
pestaña Auditoría). App · Detalle del folio (paso simple, botón Entregar sólo
cuando `siguiente_paso.accion` es `entregar`).

---

## 8 · El folio de piso se cierra sin entrega

Decisión del dueño (2026-12): un folio de piso **no se entrega ni se firma**,
porque sus artículos ya regresaron al inventario. Se cierra directo desde
`listo_entrega`. El folio de cliente no cambia: `listo_entrega → entregado →
cerrado`, con auditoría de la entrega y justificación de desvío.

| Origen | Camino |
|--------|--------|
| `cliente` | `listo_entrega → entregado → cerrado` |
| `piso` | `listo_entrega → cerrado` |

Folio de piso en `listo_entrega`:

- `acciones_disponibles` trae `cerrar` ("Cerrar garantía") y **nunca**
  `entregar`. Ejemplo (prueba `TestDetalle_FolioPisoListoEntrega_ListaCerrar`):

  ```json
  "estado": "listo_entrega",
  "acciones_disponibles": [{"accion": "cerrar", "etiqueta": "Cerrar garantía"}]
  ```

- `seguimiento.siguiente_paso` es `cerrar` (o, antes, reingresar un artículo
  que siga en `listo_entrega`), `vista` es `por_cerrar`, `grupo_app` es
  `en_oficina` y la bitácora termina en "Cerrado" como paso actual.
- No trae `auditoria_entrega`.

`POST /garantias/{id}/cerrar` sobre un folio de piso en `listo_entrega`:

- Sólo pide `device_created_at`. No pide `justificacion_desvio` ni GPS; si
  llega una justificación, se guarda igual que en uno de cliente.
- Cada artículo tiene que estar reingresado, en standby o con su desenlace;
  uno que siga en `listo_entrega` responde 422
  `warranty_floor_article_not_reinstated`.
- Deja `cerrado_en` y un evento `folio_cerrado` con `auditoria_gps:
  "no_aplica"` y sin distancia. No hay `folio_entregado` en la línea de tiempo.
- Después, el detalle trae `auditoria_entrega` con `resultado: "no_aplica"`,
  sin `entregado_en` ni `distancia_m`; `grupo_app` es `terminado` y `paso_app`
  es 5.

`POST /garantias/{id}/entregar` y `POST /garantias/{id}/no-entregado` sobre un
folio de piso responden 422 `warranty_floor_folio_not_deliverable` ("un folio
de piso no se entrega: se cierra directamente desde listo para entrega") y no
escriben nada.

Un folio de piso que ya se había entregado antes de este cambio queda en
`entregado` y se cierra como siempre; su cierre también queda `no_aplica`.

No hay migración: el estado y la auditoría ya existían.

**Pantallas:** Escritorio · Detalle del folio y bandeja: el botón "Cerrar
garantía" sale de `acciones_disponibles`, como los demás. App · no cambia: un
folio de piso nunca trae `entregar`.

---

## Nombre del cliente en el folio

Cada folio trae `cliente_nombre` en la bandeja (`GET /garantias`, también con
`mios=true`), en el detalle (`GET /garantias/{id}`) y en las respuestas de los
comandos:

```json
{"id": "…", "folio": "GA-002781", "origen": "cliente", "cliente_id": 24037, "cliente_nombre": "Martha Elena Cisneros", "ciudad": "Zamora"}
```

- El servidor lo guarda al abrir el folio de cliente, tomado de la venta, como
  una foto igual que el domicilio. Lo que mande el teléfono no cuenta. Si el
  cliente cambia de nombre en Microsip, el folio conserva el que tenía al
  abrirse. `cliente_id` se sigue guardando.
- No viaja en folios de piso ni en folios abiertos antes de este cambio
  (migración `000075`). La columna Cliente de la bandeja usa `cliente_nombre`;
  `ciudad` se queda para la columna Ciudad.

## Búsqueda en la bandeja

`GET /garantias?q=…` busca folios cuyo **folio**, **nombre del cliente** o
**descripción de alguno de sus artículos** contenga el texto, **sin distinguir
mayúsculas ni acentos** ("perez nuñ" encuentra "José Pérez Núñez"; "ga-0027"
encuentra "GA-002781").

- Hasta 60 caracteres, sin caracteres de control; se recortan los espacios de
  los extremos. Más largo: 422 `warranty_search_too_long`. Vacío o sólo
  espacios: no filtra.
- Se combina con todo lo demás: `vista`, `mios`, `origen`, `estado`, fechas y
  la paginación (`cursor`).
- `GET /garantias/contadores?q=…` acepta la misma búsqueda (y el resto de
  los filtros de la bandeja), para que los contadores de las vistas
  correspondan a lo que se está viendo.
- Los folios abiertos antes de que existiera `cliente_nombre` sólo se
  encuentran por folio o por artículo.

Costo medido en dev (Firebird 4.0.2, 2026-12-10) sembrando 20,000 folios y
40,000 artículos dentro de una transacción que se revirtió, con búsquedas que
sí encuentran (1, 10, 11 y 20,000 coincidencias) y una que no: la búsqueda
recorre la tabla de folios (`PLAN (G NATURAL)`, con el índice de artículos por
folio para la parte de artículos) y tarda de 0.14 a 0.35 s, tanto el conteo
como la página. Es una búsqueda por subcadena, que no puede usar índice; con el
volumen real (cientos de folios al año) el costo es mucho menor.

## Pendiente

- **Permisos del rol que abre garantías.** La consulta de ventas del cliente
  y abrir un folio de cliente piden `garantias:crear` y `clientes:leer`. Quien abre folios desde la app
  necesita los dos en su rol.
- **Mis folios por nombre.** `mios=true` compara con el nombre con el que se
  abrió el folio (sin espacios al inicio o al final y con los acentos en la
  misma forma). Si a un usuario le cambian el nombre, sus folios anteriores
  dejan de salir en Mis folios; y si dos usuarios tienen exactamente el mismo
  nombre, cada uno ve también los folios del otro.

## Base de datos

Migración `000075_add_cliente_nombre_a_msp_ga_garantia`: agrega
`MSP_GA_GARANTIA.CLIENTE_NOMBRE VARCHAR(200) UTF8` (nullable, sin default ni
restricciones). Se aplica antes de desplegar el binario nuevo.

Migración `000074_add_motivo_a_msp_ga_evento`: agrega
`MSP_GA_EVENTO.MOTIVO VARCHAR(28)` (nullable, sin default ni restricciones).
Se aplica antes de desplegar el binario nuevo.
