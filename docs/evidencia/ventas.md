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

**Siguiente identificador libre: `E-VEN-019`.** (001–004 no se usaron; la
serie empezó en 005 por instrucción, para no chocar con ramas en curso.
014–015 quedan reservados para «Captura nunca se pierde», ver abajo.)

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
- **Version 3 (2026-10-16):** 49 casos. Cada línea trae `dentro_de_combo`; una
  línea con `true` es hija del combo inmediatamente anterior (antes la prueba
  agregaba un hijo 0/0/0 implícito; ahora va explícito en todos los casos con
  combo). Casos 040–049: hijo 0/0/0 bajo combo con precio (pasa, en los dos
  tipos), suelto 0/0/0 (rechazado en los dos tipos, cada uno con su código),
  regla de contado (E-VEN-008), hijo con orden invertido
  (`precio_tier_order_invalid`) y dos líneas malas. **Orden de reporte:** Go
  revisa productos antes que combos, así que con un producto y un combo malos
  nombra el producto; la app nombra primero los combos. El código es el mismo;
  sólo cambia qué línea se nombra (caso 047). msp-app-kt debe volver a copiar
  el archivo.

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

### E-VEN-008 · En CONTADO, cada producto suelto y combo exige precio de contado > 0; y AplicarVenta revalida lo guardado

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **El hueco (MEDIDO por el revisor independiente, dev, 2026-10-16):** una
  venta de CONTADO con una línea 0/0/0 se aceptaba; 102 artículos con
  existencia en dev tienen catálogo 0/0/0. En contado Microsip aplica al
  precio de contado (`venta_writer.go` `unitPrice`), así que la línea sale
  gratis.
- **Regla:** `lineasContadoConContado` (`venta.go`), espejo de
  `lineasCreditoConAnual`, en el mismo punto (`instalarLineas` →
  `lineasConPrecioDelTipo`). Código `precio_contado_requerido`. No toca
  crédito (`TestE_VEN_008_CrearCredito_ContadoCeroSinCambio`). Cambió lo que
  aceptaban tres pruebas viejas: `TestCrearVenta_AceptaTodosLosEscalonesEnCero`
  (ahora fija que la regla de orden sola acepta 0/0/0 pero los dos tipos lo
  rechazan), `TestCrearVenta_AceptaSoloAnual` (pasa a crédito) y los
  generadores de `venta_property_test.go`, `venta_montos_test.go` y
  `app/edit_property_test.go`, que producían contado en 0.
- **Revalidación antes de aplicar:** `Venta.ValidarPreciosParaAplicar`
  revisa sobre las líneas **guardadas** el orden por línea (también hijos), el
  precio del tipo y el orden de los totales recalculados; `AplicarVenta` la
  llama justo después del camino idempotente y **antes** de `ValidarCabe`,
  del alta de cliente y de cualquier escritura. `HydrateVenta` no valida, así
  que sin esto una venta vieja de crédito con anual 0 se aplicaba a $0.
- **Cuerpo del 422:** `venthttp/auth.go` `mapAppError` agrega, después del
  detalle `code=…` (que sigue primero; lo leen los clientes y el almacén de
  intentos fallidos), un detalle `{message: "articulo=<nombre>", location:
  "linea.articulo", value}` o `combo`. Sólo esas dos llaves de `Fields`.
- **Pruebas (MEDIDO 2026-10-16):** dominio (`TestE_VEN_008_*`: creación,
  combo, edición, y `ValidarPreciosParaAplicar` sobre ventas **hidratadas** con
  7 formas: sana, crédito con línea o combo en anual 0, hijo 0/0/0 bajo combo
  con precio, contado gratis, línea con orden invertido, totales imposibles);
  app (`TestE_VEN_008_AplicarVenta_RechazaGuardadaSinPrecioDelTipo`: ni
  `ValidarCabe` ni `Aplicar` del writer ni el writer de clientes corren, la
  venta queda sin aplicar; control `..._GuardadaSanaSeAplica`); HTTP
  (`TestE_VEN_008_Crear422_NombraLaLinea`); y **contra la base de dev en
  transacción revertida**
  `TestE2E_E_VEN_008_AplicarVenta_GuardadaConLineaGratis_NoTocaMicrosip`: venta
  aprobada guardada con línea 0/0/0, cargada por ventfb → rechazo, mismo
  número de `DOCTOS_PV` y de `DOCTOS_PV_DET` del artículo antes y después, venta
  sin aplicar. Control positivo: el mismo armado sin la línea gratis aplica
  (`TestE2E_AplicarVenta_Contado_SinZona_AplicaEnMicrosip`, verde).
- **Rojas al revertir (MEDIDO):** regla de contado anulada → pruebas
  E-VEN-008 de dominio y `TestCrearVenta_AceptaTodosLosEscalonesEnCero`;
  guardia de AplicarVenta quitada → la de app, y en la e2e el rechazo llega
  pero del writer (`linea_precio_cero_al_aplicar`, E-VEN-009); **con las dos
  guardias quitadas la e2e aplica la venta con la línea gratis en Microsip**
  (error nil; revertido por la transacción); sin la regla del tipo o sin el
  orden por línea en `ValidarPreciosParaAplicar` → la de dominio; sin el
  detalle en el cuerpo → la de HTTP. Restaurado: verde.
- **Producción, sin consultar:** consulta 5 de
  `prod_anual0.sql` (ventas de contado con suelto o combo en contado 0;
  validada en dev: 0). Una venta así ya guardada y sin aplicar **ya no se
  aplicará** hasta corregir la línea: hay que contarlas antes de desplegar.
- **Caduca si:** el dueño admite regalos a $0; entonces con excepción
  explícita, no con un 0.

### E-VEN-009 · El writer de Microsip no escribe ninguna línea con precio 0

- **Nivel:** MEDIDO (unitario y e2e en dev) · **Estado:** VIGENTE
- **El hueco (LEÍDO, `infra/microsip/venta_writer.go` `insertDetalles`):** con
  `MICROSIP_VENTA_JUEGOS_ENABLED=false` (el valor por defecto; `.env` de dev y
  `.env.prod-backup` no lo definen, LEÍDO 2026-10-16) los hijos de un combo se
  escriben como `ROL='N'` **con su propio precio** y el precio del combo nunca
  se escribe. Un hijo con 0 en el escalón del tipo sale a $0, y las reglas de
  dominio no lo ven (los hijos no se revisan). La app manda a los hijos sus
  precios propios (`LocalSaleMappers.kt:275-283`, LEÍDO).
- **Guardia:** `validarPreciosDeLineas` recorre exactamente las líneas con
  precio que `insertDetalles` escribiría (sueltos + hijos de combos no
  mapeados como `ROL='N'`; combos mapeados como `ROL='J'`) y rechaza con
  `linea_precio_cero_al_aplicar` (campos `articulo`/`articulo_id` o `combo`,
  y `rol`). Corre al inicio de `Aplicar`, antes de cualquier lectura o
  escritura. Los componentes `ROL='C'` van a 0 por diseño y no se revisan.
- **Pruebas (MEDIDO 2026-10-16):** `TestE_VEN_009_ValidarPreciosDeLineas`
  con los dos estados de la bandera (apagada: hijo en anual 0 en crédito y en
  contado 0 en contado se rechazan, control con precio pasa; encendida: hijo
  0/0/0 pasa, combo padre en 0 se rechaza; suelto en 0 en los dos) y
  `TestE_VEN_009_Aplicar_RechazaAntesDeTocarLaBase` (writer con pool nil:
  llegar a una consulta reventaría). Rojas al revertir: guardia quitada, hijos
  aplanados ignorados, combo `ROL='J'` sin revisar. En la e2e de E-VEN-008,
  con la guardia de AplicarVenta quitada, ésta es la que rechaza.
- **Riesgo sin medir:** dev **no tiene ningún combo guardado**
  (`MSP_VENTAS_PRODUCTOS` con `COMBO_ID` = 0 filas, 2026-10-16), así que no sé
  cuántas ventas reales con combo tienen un hijo en 0. Si en producción la
  bandera está apagada y hay hijos así, esas ventas **dejarán de aplicarse**
  (antes salían con esa línea a $0). Consultas 6–7 de `prod_anual0.sql`. Ojo
  aparte, sin tocar: con la bandera apagada lo que se cobra en Microsip es la
  suma de los hijos, no el precio del combo que guarda MSP.

---

> `E-VEN-016…018`: ventas de Archivo (`MSP_LOCAL_SALE*`, rama
> `feat/ventas-archivo`). Se saltan `014–015` porque siguen reservados.
> Verificado el 2026-11-19 con `git show <ref>:docs/evidencia/ventas.md` en
> todas las `refs/heads` y `grep` en los worktrees: el último usado es
> `E-VEN-013`.

### E-VEN-016 · El Archivo sólo lee: no llega a MSP_VENTAS, al outbox, a cobranza ni a Microsip

- **Nivel:** MEDIDO (dev, 2026-11-19, rama `feat/ventas-archivo`) ·
  **Estado:** VIGENTE · **Falta:** compuerta independiente R9 (Task 16 Step 8).
- **Por qué está aquí:** el Archivo no mueve dinero (spec §2: consulta de
  ventas viejas), pero toca "ventas" y CLAUDE.md §8 cuenta ventas como dinero.
- **Barrido (salida al 2026-11-19, desde la raíz del worktree):**
  1. `grep -rn "MSP_LOCAL_SALE" internal cmd --include='*.go'` → sólo
     `internal/archivo/infra/archivofb/{repo.go,legacy_text.go}` (+ sus
     pruebas), `internal/archivo/ports/outbound/archivo.go` (comentario) y
     `internal/cobranza/infra/ventfb/dia_cobro_repo.go:157`, que es un
     **comentario** previo a esta rama (`33155ba7`) que dice que esa tabla NO
     es fuente del día de cobro; sin SQL.
  2. `grep -rn '"github.com/abdimuy/msp-api/internal/archivo' internal --include='*.go' | grep -v "^internal/archivo/"`
     → vacío (exit 1). Control positivo: el mismo patrón sin el filtro (`grep -rln`) lista 23
     archivos dentro de `internal/archivo` y, sobre `cmd`, 6 de `cmd/api` (el
     único consumidor: la raíz de composición).
  3. `grep -rnE "\b(INSERT|UPDATE|DELETE|MERGE|EXECUTE)\b|MSP_VENTAS|MSP_OUTBOX|DOCTOS_|outboxfb|internal/ventas|internal/cobranza|internal/microsip" internal/archivo --include='*.go' | grep -v _test.go`
     → vacío (exit 1). Control positivo: el mismo patrón sobre
     `internal/ventas/infra/ventfb` acierta en 9 archivos.
- **Guardado por:** regla depguard `archivo-sin-dinero` (`.golangci.yml`;
  `internal/archivo/**` sólo puede importar `internal/archivo`, `internal/auth`
  e `internal/platform`) · `TestRepo_SoloLeeLocalSale`
  (`internal/archivo/infra/archivofb/repo_readonly_test.go:24`) · el puerto
  `archivooutbound.Indice` no tiene método de borrado.
- **Lo que no cubre:** las ventas de Archivo en el índice de
  Meilisearch compartido (eso es `E-VEN-017`); producción (`E-VEN-018`).

### E-VEN-017 · Reconciliar de ventas nunca borra documentos de Archivo del índice compartido

- **Nivel:** MEDIDO (dev, Meilisearch local, 2026-11-19) · **Estado:** VIGENTE
- **Qué:** los documentos de Archivo (id `archivo-<uuid>`, R14) viven en el
  mismo índice `ventas` que los de la app. Un `Reconciliar` completo con sólo
  ventas de la app deja los de Archivo en su sitio, y los filtros de contrato
  (situación, sincronización, estado, cliente) los excluyen con
  `origen != "archivo"`.
- **Medido:** `TestIntegration_Archivo_IndiceCompartidoConVentas`
  (`cmd/api/archivo_indice_integration_test.go`), índice desechable borrado al
  final con el error revisado: 2 de app + 3 de Archivo ⇒ sin origen 5 ids y
  conteo `{2,3}`; `situacion=revisada` ⇒ sólo los 2 de app y `{2,0}` (control
  positivo: sin ese filtro aparecen los 3 de Archivo); `origen=archivo` ⇒ 3;
  `garcia` encuentra `JOSÉ LUIS GARCÍA` con coincidencia en `cliente`; tras
  `Reconciliar` sólo con app, el índice sigue con 5 documentos.
- **Guardado por:** esa prueba · `TestReconciliar_NuncaBorraDocsDeArchivo`
  (`internal/ventas/infra/ventsearch/index_test.go:454`) ·
  `TestDocumentoArchivo_MismasClavesQueVentaDoc` (`cmd/api/archivo_indice_test.go`)
  · `TestIndiceArchivo_UsaLaConfigDeVentas`.

### E-VEN-018 · Producción no medida para el Archivo

- **Nivel:** SUPUESTO en producción (lo de dev es MEDIDO en Task 3,
  2026-11-19) · **Estado:** PENDIENTE — lo mide el dueño antes de publicar.
- **Qué falta:** `COUNT(*)` de `MSP_LOCAL_SALE` y `_IMAGES`,
  `MAX(FECHA_VENTA)`, si existe `MONTO_CONTADO` (en dev **no** existe), el
  juego de caracteres del texto (en dev 0 = NONE en todas las columnas), el
  inventario de columnas de las 5 tablas, el formato real de `IMG_ID` y
  de `LOCAL_SALE_ID`, y cuántas fotos de `IMG_PATH` existen en la carpeta de Node.
- **Qué lo vuelve MEDIDO:** `scripts/medicion/archivo-fotos-prod.bat` (sólo
  lectura; consultas en `archivo-fotos.sql`, comparación en
  `scripts/ops/verificar-fotos-archivo.ps1`, guardado por
  `scripts/archivo-fotos_test.sh`), con la salida pegada aquí con fecha.
  Checklist en `docs/ops/despliegue-produccion.md` §13.
- **Si resulta distinto de dev:** una columna que falte haría fallar la
  consulta del repo (INFERIDO: el SQL las nombra explícitamente); un charset
  distinto **no** lo atrapa nada automático. No publicar hasta revisar.
- **Chequeos de formato de ids** (en `archivo-fotos.sql`): (1)
  `VENTAS_ID_NO_MAYUSCULAS` debe ser 0 y las muestras de `LOCAL_SALE_ID`
  UUID en mayúsculas; (2) `IMAGENES_ID_FORMATO_RARO` debe ser 0 y las muestras
  de `ID` de imagen UUID de 36 caracteres. Si cualquiera difiere, **detener el
  despliegue**.
