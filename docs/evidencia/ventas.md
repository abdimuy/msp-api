# Evidencia — ventas

Registro de hechos y su prueba para el módulo de ventas (alta, edición, folios,
outbox hacia Microsip y el `VERSION`/CAS de `MSP_VENTAS`).

El diseño y las reglas viven en
[`../registro-de-evidencia.md`](../registro-de-evidencia.md).

## Los cuatro niveles

| Nivel | Qué significa | Qué tiene que enseñar |
|---|---|---|
| **MEDIDO** | Se ejecutó y hay salida | La salida, el comando o la consulta, la fecha, **dónde** (dev / producción / prueba) y un **control positivo** |
| **LEÍDO** | Está escrito en el código | `archivo:línea`. No se ejecutó |
| **INFERIDO** | Se deduce de lo leído | De qué se deduce, y **qué lo volvería MEDIDO** |
| **SUPUESTO** | Nadie lo revisó | Nada. Es una creencia, y se marca como tal |

**Regla dura:** las ventas son dinero. Ningún cambio que las toque puede
apoyarse en una afirmación por debajo de **MEDIDO**. Si está en INFERIDO,
primero se mide; si no se puede medir, no se cambia. Una ausencia no es un
hallazgo hasta enseñar el control positivo que demuestre que la búsqueda habría
encontrado el caso.

## Cómo se cita desde el código

El identificador (`E-VEN-004`) es el puente. Se cita desde el comentario que
explica la trampa, desde el nombre de la prueba que la guarda y desde el mensaje
del commit que la cierra:

```go
// El folio se asigna con GEN_MST_FOLIO dentro de la misma tx. Ver E-VEN-004.
```

```
fix(ventas): ...

Cierra E-VEN-004.
```

Los números son correlativos y **nunca se reutilizan ni se renumeran**. Lo
refutado **no se borra**: cambia de estado a REFUTADA y se queda, con la fecha y
con la condición que lo volvería cierto.

**Siguiente identificador libre: `E-VEN-001`.**

---

*Sin afirmaciones registradas todavía.* El archivo se siembra con la primera
medición de un cambio que toque ventas. Hay material candidato ya escrito —los
incidentes de `docs/ops/` y las notas de ventas bloqueadas por precio tier, del
`VERSION`/CAS y de los combos no editables— pero **nada de eso se ha
reverificado abriendo los archivos**, y sembrarlo sin verificar es exactamente
lo que este registro existe para impedir.

---

> `E-VEN-011…015` reservados para «Captura nunca se pierde» (verificado con
> `git grep` en todas las `refs/heads` el 2026-10-20: el último usado es
> `E-VEN-010`, en otra rama).

### E-VEN-011 · El reenvío de una venta que ya existe devuelve la original sin tocar blobs

- **Nivel:** MEDIDO (el defecto) · **Estado:** IMPLEMENTADO, PENDIENTE DE
  MEDICIÓN EN EMULADOR (Q5/Q8) Y COMPUERTA ANTES — rama `feat/captura-servidor`
- **Medido el defecto:** 2026-10-18, dev, `fb633b5`
  (`TestMedicionCaptura_Venta_ReenvioMultipartNuevo` (b)): con la llave de
  idempotencia caducada el reenvío llegaba a `Save` y salía
  `409 firebird_unique_violation`, nunca 2xx. Compuerta ANTES `ae84f8d` Q2:
  el `FindByID` de `CrearVenta` es código muerto (el handler sólo llama
  `CrearVentaConImagenes`). Con `id_0` estable el 409 borraba la evidencia del
  original (Q1, INFERIDO entonces; hoy el teléfono no manda `id_0` en ventas).
- **Arreglo:** `CrearVentaConImagenes` llama `ventaReenviada` antes de validar
  y de escribir blobs; si `Save` falla porque la otra petición ganó la carrera,
  vuelve a consultar y devuelve la existente. La limpieza pasa por
  `cleanupBlobsSinFila` (no borra llaves con fila persistida).
- **Guardada por:** `TestCrearVentaConImagenes_E_VEN_011_*` (4; la de
  `LecturaDeFilasFalla` mata el mutante V6 de la compuerta DESPUÉS) ·
  `TestCaptura_E_VEN_011_Venta_ReenvioConLaMismaEvidencia_ConservaElBlob` ·
  `TestMedicionCaptura_Venta_ReenvioMultipartNuevo` y `..._MismoIDCuerpoDistinto`
  (ajustadas: 201 en vez de 409).
- **Sin cambiar:** con la llave VIVA y multipart nuevo el middleware sigue
  respondiendo `422 idempotency_key_mismatch` (`platform/idempotency`); lo
  resuelve el GET del teléfono (decisión 4).

### E-VEN-012 · El mismo id con otro cliente no se da por la misma venta

- **Nivel:** LEÍDO (decisión 4 del dueño, 2026-10-20: sólo se compara el
  cliente) · **Estado:** IMPLEMENTADO, PENDIENTE DE MEDICIÓN EN EMULADOR Y
  COMPUERTA ANTES
- **Qué hace:** si existe la venta con ese id y `cliente_id` difiere (nil = nil),
  `409 venta_id_en_uso` antes de escribir blobs. Hoy ese caso ya era 409 (PK),
  así que el teléfono ve el mismo estado y hace su GET + comparación de cliente.
- **Guardada por:** `TestCrearVentaConImagenes_E_VEN_012_MismoIDOtroCliente_ConflictoSinTocarBlobs`
  · `TestCaptura_E_VEN_012_Venta_MismoIDOtroCliente_409SinTocarLaEvidencia`.
- **Riesgo que existía en `5db17ff`:** si la oficina asigna cliente a una
  venta nacida sin `cliente_id`, el reenvío recibía 409 falso. Corregido en
  `E-VEN-013`.

### E-VEN-013 · Una captura sin cliente que la oficina aplicó se reenvía como llegada

- **Nivel:** MEDIDO (el defecto, compuerta DESPUÉS 2026-10-20, dev: venta con
  `cliente_id` nulo + `CLIENTE_ID` asignado → reenvío 409 `venta_id_en_uso`)
  · **Estado:** IMPLEMENTADO, PENDIENTE DE MEDICIÓN EN EMULADOR Y COMPUERTA ANTES
- **Arreglo:** `mismoCliente`: una captura sin cliente coincide con cualquier
  valor guardado (la oficina lo asigna con `AsignarClienteMicrosip` al
  aplicar); con cliente capturado se exige igualdad. Misma regla que el
  teléfono (`PendingLocalSalesWorker`, no compara si el local es nulo — LEÍDO
  por la compuerta).
- **Guardada por:** `TestCrearVentaConImagenes_E_VEN_013_*` ·
  `TestCaptura_E_VEN_013_Venta_SinClienteQueLaOficinaAplico_ReenvioEsLlegada`
  (asignación simulada con UPDATE dentro de la tx, no con `AplicarVenta`).
