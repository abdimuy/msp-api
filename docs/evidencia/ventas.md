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

**Siguiente identificador libre: `E-VEN-007`.** (001–004 no se usaron; la
serie empezó en 005 por instrucción, para no chocar con ramas en curso.)

---

### E-VEN-005 · Una venta de CONTADO con combo 0/0/C y un producto con sus tres precios se rechaza al crearla

- **Nivel:** MEDIDO (prueba unitaria contra el dominio real) · **Estado:** VIGENTE (defecto abierto; arreglo DETENIDO por la compuerta)
- **El defecto (MEDIDO 2026-10-16, rama `fix/precios-orden-contado`):** la
  regla contado ≤ corto ≤ anual (un escalón en 0 se salta,
  `monto_snapshot.go` `montoTierOrderOK`) se aplica por línea
  (`producto.go`, `combo.go`) y a los totales (`venta.go` `instalarLineas`).
  Combo 0/0/5000 + producto 1600/1200/1000 → totales contado 6000, corto 1200,
  anual 1600 → `monto_tier_order_invalid` **al crear**. Caso 016 de
  `internal/ventas/domain/testdata/precios-orden/casos.json`; control positivo
  caso 017 (combo 150 → 1150 ≤ 1200, pasa) y 018 (producto 0/0/1000, pasa).
  Lo mismo sin combo: caso 025 (producto 0/0/2000 + producto con tres precios).
  Medido antes por otro agente con `go test -overlay` (spec
  `docs/superpowers/specs/2026-10-16-orden-precios-design.md`).
- **Comentario falso corregido:** `venta.go` (`instalarLineas`) decía que el
  chequeo de totales sólo se dispara con líneas venidas de persistencia; y
  `errors.go` (`ErrMontoTierOrderInvalid`) decía lo mismo. Falso: lo dispara
  `CrearVenta` (casos 016, 019, 020, 025, 027). **Roja al revertir:** con el
  chequeo de totales anulado esos cinco casos y la propiedad
  `TestE_VEN_006_Propiedad_ReglaDeOrden` se ponen rojos.
- **Propiedad (MEDIDO, rapid):** `TestE_VEN_006_Propiedad_SinCerosNuncaRompeTotales`
  — si cada línea trae sus tres precios > 0 y en orden, los totales nunca
  rompen la regla. Todo `monto_tier_order_invalid` al crear exige un escalón
  en 0 en alguna línea.
- **Arreglo propuesto por el dueño (en CONTADO, corto/anual a 0 en líneas y
  encabezado) — DETENIDO.** Compuerta "antes" corrida por un agente
  independiente el 2026-10-16: **PARCIAL**. Lo que sostiene (LEÍDO): la
  aplicación a Microsip de una venta de contado usa sólo `Contado()`
  (`infra/microsip/venta_writer.go` `unitPrice`/`comboUnitPrice`; el
  `MONTO_A_CORTO_PLAZO` de `LIBRES_CARGOS_CC` se escribe sólo bajo
  `TipoVenta()==Credito`); Meili usa `Contado()` en contado
  (`app/venta_search_doc.go`); el total de contado del encabezado no cambia.
  Lo que **no** se pudo sostener: (1) los DTO de respuesta
  (`venthttp/dto_mapper.go`: `montos.anual`, `corto_plazo`, `precio_anual`,
  `precio_corto`) pasarían a 0.00 para la app y el escritorio, y nadie midió
  si algún cliente los usa — en particular la edición en el teléfono
  (`EditSaleScreen.kt:441-454`) al cambiar una venta de contado a crédito; (2)
  la edición de una venta de contado existente reescribiría sus líneas
  (prod, LEÍDO del comentario de `monto_snapshot.go`: 57 de 160 líneas de
  contado traen corto/anual ≠ 0; sin reverificar); (3) dev no tiene **ninguna**
  venta de contado (MEDIDO 2026-10-16, SELECT READ ONLY; control: 15
  encabezados y 21 líneas de crédito con anual/corto ≠ 0), así que nada de lo
  de contado está MEDIDO. Por §8 no se implementó.
- **Para pasar a MEDIDO:** sembrar en dev una venta de contado con combo y
  producto; aplicarla a Microsip con corto/anual de catálogo y con 0, y
  comparar `DOCTOS_PV`/`DOCTOS_CC`; medir en msp-app-kt qué hace la edición y
  el cambio contado→crédito con `precio_anual = 0`. Alternativa que no cambia
  ningún valor guardado ni ningún campo de respuesta, **no aprobada por el
  dueño**: en CONTADO evaluar el chequeo de totales sólo sobre el contado.
- **Producción, sin consultar:** cuántas ventas atoró ya
  (`MSP_FAILED_INTENTS` con `ERROR_CODE IN ('monto_tier_order_invalid',
  'precio_tier_order_invalid')`; consulta en el spec).

### E-VEN-006 · Casos compartidos Go↔Kotlin de la regla de orden de precios

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- `internal/ventas/domain/testdata/precios-orden/casos.json` (`version: 1`, 30
  casos: producto, combo, mixtos, tres iguales, escalones en 0, crédito con
  órdenes inválidos, cantidades > 1, centavos, fronteras). Cada caso:
  `tipo_venta`, `lineas[{tipo, cantidad, precio_contado, precio_corto,
  precio_anual}]` en texto decimal, `esperado {ok, codigo}`; algunos con
  `nota`. Cada combo se arma con un producto hijo 0/0/0 (no cuenta en totales).
- `TestE_VEN_006_CasosCompartidosOrdenPrecios` corre cada caso contra
  `domain.CrearVenta` real y fija la `version` **y el sha256 del archivo**:
  editarlo sin subir la versión pone la prueba roja. msp-app-kt copia el
  archivo byte a byte en `core/common/src/test/resources/precios-orden/`.
- Los casos codifican la regla **de hoy**, incluido el defecto E-VEN-005
  (casos 016, 019, 020, 025 esperan `monto_tier_order_invalid`). Si el dueño
  aprueba cambiar la regla, esos casos cambian y sube `version`.
- **Rojas al revertir (MEDIDO 2026-10-16):** sin el chequeo de totales → 5
  casos + propiedad; orden estricto (`>=`) → casos 005, 021, 030 + propiedad
  sin ceros; sin saltar ceros → 6 casos + propiedad; sin chequeo de línea de
  producto → 8 fallos; sin chequeo de línea de combo → casos 015, 028 +
  propiedad. Restaurado: verde.
- **Lo que NO se midió:** que la app aplique la misma regla (hoy no la aplica,
  LEÍDO en el spec).
