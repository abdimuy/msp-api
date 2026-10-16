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

**Siguiente identificador libre: `E-VEN-008`.** (001–004 no se usaron; la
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
- **Version 2 (2026-10-16):** 39 casos; cambian 009, 011, 019 y 027 y se
  agregan 031–039 por E-VEN-007. msp-app-kt debe volver a copiar el archivo.

### E-VEN-007 · En CRÉDITO, cada producto suelto y cada combo exige precio anual > 0

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **El hueco (MEDIDO por otro agente, dev, 2026-10-16; reportado por el
  coordinador):** una venta a crédito con una línea suelta o combo con
  `precio_anual = 0` (D4: líneas 1600/1200/1000 + 0/0/100; D5: combo 0/0/50 +
  producto) se aceptaba **y se aplicaba** con esa línea a $0: el artículo salía
  del inventario sin cobrarse. Una venta a crédito cuya única línea era 0/0/1000
  se aceptaba al crear y fallaba al aplicar (`DOCTOS_PV_COBROS.IMPORTE 0.00`).
  Causa (LEÍDO): en crédito Microsip se aplica al precio anual
  (`infra/microsip/venta_writer.go` `unitPrice`/`comboUnitPrice`), y la regla de
  orden salta los escalones en 0.
- **Arreglo:** `domain.lineasCreditoConAnual` en `venta.go` (`instalarLineas`),
  error `precio_anual_credito_requerido` (`errors.go`, 422) con el campo
  `articulo` o `combo` que nombra la línea. Hijos de combo (`ComboID != nil`)
  no se revisan: su valor vive en el combo.
- **Caminos que arman líneas (enumerados con `grep -rn` de `CrearVenta(`,
  `ReemplazarProductos`, `ReemplazarCombos`, `ReemplazarLineas`, `HydrateVenta`
  en `internal/ventas`):** `app/crear_venta.go` y
  `app/crear_venta_con_imagenes.go` → `domain.CrearVenta`; `app/reemplazar_*.go`
  → `Venta.Reemplazar{Productos,Combos,Lineas}`. Los cuatro pasan por
  `instalarLineas`. `TipoVenta` sólo se asigna en `CrearVenta` y `HydrateVenta`
  (`venta.go`): ninguna edición cambia el tipo, así que el CONTADO no llega al
  chequeo. `HydrateVenta` no lo pasa: una venta guardada sigue cargando; sólo
  se rechaza si se reconstruyen sus líneas (consecuencia: editar una venta
  vieja de crédito con una línea en anual 0 exige corregir esa línea).
- **Intentos fallidos (LEÍDO):** la captura es por estado HTTP, no por código
  (`platform/failedintent/failedintent.go` `shouldCapture` y `CaptureStatuses`
  nil = todo ≥ 400 en `/v2/ventas` POST/PATCH/PUT); el error es
  `KindValidation` → 422, igual que `precio_tier_order_invalid`, así que se
  captura con `X-Intent-Captured` como hoy. Que es `KindValidation` lo fija
  `requireAnualCredito` en las pruebas. No se corrió la cadena HTTP completa
  (las E2E de venthttp contra dev fallan también en `main` por 2 filas de
  `MSP_VENTAS` con `VERSION` NULL).
- **Pruebas (MEDIDO 2026-10-16):** `TestE_VEN_007_CrearCredito_LineaSinAnual`
  (D4), `TestE_VEN_007_CrearContado_SinCambio` (control: mismas líneas en
  contado se aceptan), `TestE_VEN_007_EdicionCredito_RechazaYNoToca` (los tres
  caminos de edición; el agregado queda intacto), casos 031–039 del archivo
  compartido (version 2) y la propiedad `TestE_VEN_006_Propiedad_ReglaDeOrden`
  ampliada: ninguna venta a crédito aceptada trae línea suelta o combo con anual
  0. **Rojas al revertir:** chequeo anulado → las tres pruebas E-VEN-007, 9
  casos compartidos y la propiedad; sólo el bucle de combos anulado → 4 casos,
  2 caminos de edición y la propiedad; revisar también los hijos de combo → 5
  pruebas rojas (prueba que los hijos 0/0/0 deben quedar fuera). Restaurado:
  verde, y toda `./internal/ventas/...` en verde.
- **Producción, sin consultar.** Consultas de sólo lectura (validadas en dev el
  2026-10-16: corren; dan 0, con control positivo 15 ventas de crédito con
  líneas sueltas):

```sql
SET TRANSACTION READ ONLY;
SELECT COUNT(DISTINCT V.ID) AS VENTAS,
       COUNT(DISTINCT CASE WHEN V.CANCELED_AT IS NULL THEN V.ID END) AS NO_CANCELADAS,
       COUNT(DISTINCT CASE WHEN V.MICROSIP_DOCTO_PV_ID IS NOT NULL THEN V.ID END) AS APLICADAS
FROM MSP_VENTAS V
WHERE V.TIPO_VENTA = 'CREDITO'
  AND (EXISTS (SELECT 1 FROM MSP_VENTAS_PRODUCTOS P
               WHERE P.VENTA_ID = V.ID AND P.COMBO_ID IS NULL AND P.PRECIO_ANUAL = 0)
    OR EXISTS (SELECT 1 FROM MSP_VENTAS_COMBOS C
               WHERE C.VENTA_ID = V.ID AND C.PRECIO_ANUAL = 0));
```

  El detalle por línea está en el informe del cambio (mismo `WHERE`, con
  `MICROSIP_DOCTO_PV_ID`, `MICROSIP_FOLIO`, `CANCELED_AT`, nombre, cantidad y
  los tres precios). Del comentario de `monto_snapshot.go` (LEÍDO, sin
  reverificar): las 889 líneas de crédito de prod traían los tres precios.
- **Caduca si:** el dueño decide que una línea de crédito puede ir a $0 (regalo
  o promoción); entonces la regla debe tener una excepción explícita, no un 0.
