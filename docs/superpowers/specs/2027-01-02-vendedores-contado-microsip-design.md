# Propuesta: guardar vendedores y datos particulares en ventas de `CONTADO` en Microsip

- **Fecha:** 2027-01-02
- **Estado:** Propuesta para revisión (sin cambios de código ni migraciones aplicadas)
- **Base analizada:** `msp-api` `main` (`7f39d75e`) y `sistema-cobro-web` `main` (`2dcec87`)

---

## 1. Contexto y causa raíz

En producción se reportó que al aplicar una venta de **`CONTADO`** hacia Microsip (ejemplo: `AN2751`, venta capturada con el vendedor `JESUS VAZQUEZ AVILA`), en la pestaña **Datos particulares** de Microsip quedan vacíos `Número de vendedores`, `Vendedor 1/2/3`, `Crédito en Meses`, `Enganche` y `Precio de Contado`, y `Forma de Pago` muestra el valor por defecto `Semanal`.

El escritorio (`sistema-cobro-web`) **no requiere cambios**: `src/services/api/aplicarVenta.ts` envía únicamente `POST /ventas/{id}/aplicar` sin cuerpo. La causa está en `msp-api`:

1. `buildWriterInput` (`internal/ventas/app/aplicar_venta.go:201-209`) **sí resuelve** `NumeroDeVendedoresID` y `VendedorListaIDs` para todas las ventas (incluyendo `CONTADO`).
2. `resolveCreditoIDs` (`internal/ventas/app/aplicar_venta.go:257-260`) devuelve `nil, nil` cuando `TipoVenta != CREDITO`.
3. `VentaWriter.Aplicar` (`internal/ventas/infra/microsip/venta_writer.go:469-474`) ejecuta `insertDatosCredito` (`INSERT INTO LIBRES_CARGOS_CC`) **únicamente** cuando `v.TipoVenta() == domain.TipoVentaCredito`. En `CONTADO` se omite toda la Fase 7b.
4. Además, `selectCargoCCID` (`internal/ventas/infra/microsip/venta_writer.go:214-217`) no filtra por `NATURALEZA_CONCEPTO = 'C'`. En `CONTADO`, la cascada `DOCTOS_PV` `N→S` genera **2** filas en `DOCTOS_CC` (cargo `'C'` y pago `'R'`, verificado en `internal/ventas/infra/ventfb/e2e_firebird_aplicar_test.go:293`), por lo que en `CONTADO` el lookup debe acotarse explícitamente al cargo.

---

## 2. Alcance

### En alcance (esta propuesta)
- Escribir `LIBRES_CARGOS_CC` también al aplicar ventas de **`CONTADO`** en Microsip (manteniendo `insertEnganche` solo para `CREDITO` con `enganche > 0`).
- Resolver `FORMA_DE_PAGO` (`Contado`) y `CREDITO_EN_MESES` (`0`) desde las tablas editables `MSP_CFG_*`.
- Garantizar que `selectCargoCCID` apunte siempre al cargo (`NATURALEZA_CONCEPTO = 'C'`).
- Actualizar validaciones previas (`ValidarCabe`), contratos/OpenAPI y pruebas.

### Fuera de alcance (por indicación para esta etapa)
- Modificar `DOCTOS_PV.VENDEDOR_ID` (`insertDoctoPV`).
- Cambiar cómo se llena `CLIENTES.VENDEDOR_ID` al auto-crear cliente (sigue usando `MSP_CFG_ZONA_CAJA`).
- Cambiar el comportamiento silencioso (`-1`) cuando un vendedor no tiene fila en `MSP_CFG_VENDEDOR_MICROSIP` (se sigue administrando desde `/config/vendedores`).
- Backfill de ventas de contado históricas ya aplicadas (como `AN2751`).

---

## 3. Cambios propuestos archivo por archivo

### 3.1. Migración Firebird `000076_cfg_aplicar_contado.{up,down}.sql`
*(Última migración en `main`: `000075_add_cliente_nombre_a_msp_ga_garantia`.)*

Agregar las dos entradas faltantes de `CONTADO` usando los IDs reales de `LISTAS_ATRIBUTOS` ya documentados en `docs/microsip-aplicar-venta-spike.md:290-308`:

```sql
-- 000076_cfg_aplicar_contado.up.sql
INSERT INTO MSP_CFG_FRECUENCIA_FORMA_PAGO (FRECUENCIA, FORMA_DE_PAGO_ID)
VALUES ('CONTADO', 840308);

INSERT INTO MSP_CFG_PLAZO_CREDITO (PLAZO_MESES, CREDITO_EN_MESES_ID)
VALUES (0, 840309);

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (76, '000076_cfg_aplicar_contado', CURRENT_TIMESTAMP);
COMMIT;
```

```sql
-- 000076_cfg_aplicar_contado.down.sql
DELETE FROM MSP_CFG_FRECUENCIA_FORMA_PAGO WHERE FRECUENCIA = 'CONTADO';
DELETE FROM MSP_CFG_PLAZO_CREDITO WHERE PLAZO_MESES = 0;
DELETE FROM MSP_MIGRATIONS WHERE ID = 76;
COMMIT;
```

Notas:
- Sin `DEFAULT`, sin triggers ni lógica en BD (`CLAUDE.md §1`).
- `MSP_CFG_NUM_VENDEDORES` (`1, 2, 3`) y `MSP_CFG_VENDEDOR_MICROSIP` ya existen y no requieren cambios de esquema.
- **Orden de despliegue:** aplicar `000076` en producción **antes** de desplegar el nuevo binario (evita errores `frecuencia_sin_forma_pago` / `plazo_sin_credito_meses` al aplicar `CONTADO`).

### 3.2. `internal/ventas/app/aplicar_venta.go`
- Ampliar/renombrar `resolveCreditoIDs` → `resolveDatosParticularesIDs`:
  - Cuando `v.TipoVenta() == domain.TipoVentaContado`: resolver `FormaDePagoID(ctx, "CONTADO")` (`840308`) y `CreditoEnMesesID(ctx, 0)` (`840309`).
  - Cuando `v.TipoVenta() == domain.TipoVentaCredito` (con `v.PlanCredito() != nil`): conservar exactamente la lógica actual (`plan.FrecPago().String()` y `plan.PlazoMeses()`).
- `NumeroDeVendedoresID` y `resolveVendedorListaIDs` (`aplicar_venta.go:201-209`, `236-251`) ya corren para `CONTADO` y no cambian.

### 3.3. `internal/ventas/ports/outbound/microsip_venta_writer.go`
- Actualizar la documentación de `MicrosipVentaInput.FormaDePagoID` y `CreditoEnMesesID` (ya no son exclusivos de `CREDITO`; se pueblan para ambos tipos).
- Actualizar el comentario de `MicrosipVentaWriter.Aplicar` indicando que `LIBRES_CARGOS_CC` se inserta para `CREDITO` y `CONTADO`, mientras que el documento de enganche sigue siendo exclusivo de `CREDITO`.

### 3.4. `internal/ventas/infra/microsip/venta_writer.go`

1. **Filtrar `selectCargoCCID` por naturaleza cargo (crítico):**
   ```sql
   SELECT D.DOCTO_CC_ID
   FROM DOCTOS_ENTRE_SIS E
   JOIN DOCTOS_CC D ON D.DOCTO_CC_ID = E.DOCTO_DEST_ID
   WHERE E.CLAVE_SIS_FTE = 'PV'
     AND E.CLAVE_SIS_DEST = 'CC'
     AND E.DOCTO_FTE_ID = ?
     AND D.NATURALEZA_CONCEPTO = 'C'
   ```
   *(Verificar contra Firebird real que en `CONTADO` devuelve exactamente 1 fila: el cargo `'C'`, y nunca el pago `'R'`.)*

2. **Separar Fase 7 en `Aplicar` (`venta_writer.go:469-474`):**
   - Ejecutar `insertDatosParticulares` (Fases 7a y 7b: lectura de `cargoCCID` + `INSERT INTO LIBRES_CARGOS_CC`) tanto para `CREDITO` como para `CONTADO`.
   - Ejecutar `insertEnganche` (Fase 7c) **solo** cuando `v.TipoVenta() == domain.TipoVentaCredito && v.PlanCredito().Enganche().Sign() > 0`.

3. **Valores exactos a escribir en `LIBRES_CARGOS_CC`:**

| Columna | `CREDITO` (sin cambio) | `CONTADO` (propuesto) |
|---|---|---|
| `DOCTO_CC_ID` | cargo (`NATURALEZA_CONCEPTO = 'C'`) | cargo (`NATURALEZA_CONCEPTO = 'C'`) |
| `FORMA_DE_PAGO` | `*in.FormaDePagoID` (`Semanal`/`Quincenal`/`Mensual`) | `*in.FormaDePagoID` (`840308` = `Contado`) |
| `PARCIALIDAD` | `plan.Parcialidad().StringFixed(2)` | `"0.00"` |
| `CREDITO_EN_MESES` | `*in.CreditoEnMesesID` (`18/12/9/6`) | `*in.CreditoEnMesesID` (`840309` = `0`) |
| `TIEMPO_A_CORTO_PLAZOMESES` | `w.tiempoCortoPlazoMeses` | `0` *(ver pregunta 2)* |
| `MONTO_A_CORTO_PLAZO` | `v.Montos().CortoPlazo().StringFixed(2)` | `"0.00"` *(ver pregunta 2)* |
| `VENDEDOR_1/2/3` | `in.VendedorListaIDs[0..2]` | `in.VendedorListaIDs[0..2]` |
| `NUMERO_DE_VENDEDORES` | `in.NumeroDeVendedoresID` | `in.NumeroDeVendedoresID` |
| `ENGANCHE` | `plan.Enganche().StringFixed(2)` | `"0.00"` (sin documento 7c) |
| `PRECIO_DE_CONTADO` | `v.Montos().Contado().StringFixed(2)` | `v.Montos().Contado().StringFixed(2)` |
| `AVAL_O_RESPONSABLE` | `aval` (si existe) | `aval` (si existe) |
| `OBSERVACIONES` | `observacionesParaMicrosip(v.Nota())` | `observacionesParaMicrosip(v.Nota())` |

4. **Defensa contra punteros `nil`:** validar `in.FormaDePagoID == nil || in.CreditoEnMesesID == nil` en `insertDatosParticulares` devolviendo un error controlado en lugar de hacer panic en la dereferencia.

5. **`ValidarCabe` (`venta_writer.go:870-886`):**
   - Quitar el `return nil` inmediato cuando `v.TipoVenta() != domain.TipoVentaCredito`.
   - Mantener `checkParcialidadFits` únicamente cuando `plan := v.PlanCredito(); plan != nil`.
   - Ejecutar `checkAvalFits` para ambos tipos de venta (evita fallar después de disparar la cascada si una venta de contado trae un aval mayor a 50 bytes).
   - La nota se sigue recortando en `observacionesParaMicrosip`.

### 3.5. `internal/ventas/infra/venthttp/routes.go:241`
- Actualizar la descripción OpenAPI de `POST /ventas/{id}/aplicar` para reflejar que `LIBRES_CARGOS_CC` se genera tanto para crédito como para contado (y el enganche solo para crédito).

### 3.6. Guardia de aislamiento (`scripts/guardia-aislamiento.lista`)
- `internal/ventas/**` está vedado en `scripts/guardia-aislamiento.lista`:
  - **Ya cuentan con `@permitir` en `main`:**
    - `internal/ventas/app/aplicar_venta.go`
    - `internal/ventas/infra/microsip/venta_writer.go`
  - **Requerirán una enmienda previa solo-lista a `main` aprobada por el dueño (`@permitir`) antes del PR de código:**
    - `internal/ventas/ports/outbound/microsip_venta_writer.go`
    - `internal/ventas/infra/venthttp/routes.go`
    - `internal/ventas/app/aplicar_venta_test.go`
    - `internal/ventas/infra/microsip/libres_cargos_cap_internal_test.go`
    - `internal/ventas/infra/ventfb/aplicar_config_repo_test.go`
    - `internal/ventas/infra/ventfb/e2e_firebird_aplicar_test.go`
    - `internal/ventas/infra/ventfb/e2e_firebird_aplicar_persist_test.go`
    - `internal/ventas/infra/ventfb/aplicar_e2e_combo_juego_test.go`
    - `internal/ventas/infra/ventfb/aplicar_e2e_fecha_venta_test.go`
    - `internal/ventas/infra/ventfb/decimal_precision_test.go`
- La migración `migrations-firebird/000076_cfg_aplicar_contado.{up,down}.sql` no dispara `RE_DINERO` en `guardia-aislamiento.sh` porque solo inserta/borra en `MSP_CFG_FRECUENCIA_FORMA_PAGO`, `MSP_CFG_PLAZO_CREDITO` y `MSP_MIGRATIONS`.

---

## 4. Impacto verificado en otros módulos

- **`clientes` (`internal/clientes/infra/clientesfb/queries.go:453-464`, `clientes_repo.go:514-517`):**
  - La clasificación `TIPO` (`CREDITO` vs `CONTADO`) ya excluye explícitamente contratos con `UPPER(la.VALOR_DESPLEGADO) = 'CONTADO'` y `FORMA_COBRO_ID != 71`.
  - `fetchContrato` omite ventas no-crédito (`if !venta.Tipo().EsCredito()`).
  - No requiere cambios.
- **`cobranza`, `desempeno`, `rutas`:**
  - Consultan `LEFT JOIN LIBRES_CARGOS_CC` sobre cuentas activas de `MSP_SALDOS_VENTAS`. Las ventas de `CONTADO` quedan con saldo neto `0` y no se alteran.
- **`config` (`/config/vendedores`):**
  - Ya administra `MSP_CFG_VENDEDOR_MICROSIP` para los 3 slots (`19985/19986/19987`). No requiere cambios.

---

## 5. Pruebas a actualizar y agregar

### Unitarias
- `internal/ventas/app/aplicar_venta_test.go`:
  - Actualizar `fakeAplicarConfig` para soportar `"CONTADO"` y plazo `0`.
  - Verificar en `TestAplicarVenta_HappyPath_Contado` que `writer.Aplicar` recibe `FormaDePagoID`, `CreditoEnMesesID`, `NumeroDeVendedoresID` y `VendedorListaIDs` poblados (no `nil`).
- `internal/ventas/infra/microsip/libres_cargos_cap_internal_test.go`:
  - Agregar caso `ValidarCabe` con venta `CONTADO` y aval > 50 bytes (debe rechazarse antes de escribir).

### Repositorio de configuración
- `internal/ventas/infra/ventfb/aplicar_config_repo_test.go`:
  - Verificar `FormaDePagoID(ctx, "CONTADO") == 840308` y `CreditoEnMesesID(ctx, 0) == 840309`.

### E2E Firebird
- Actualizar los llamadores directos de `writer.Aplicar` en `CONTADO` para poblar `FormaDePagoID` y `CreditoEnMesesID`:
  - `internal/ventas/infra/ventfb/e2e_firebird_aplicar_test.go`
  - `internal/ventas/infra/ventfb/e2e_firebird_aplicar_persist_test.go`
  - `internal/ventas/infra/ventfb/aplicar_e2e_combo_juego_test.go`
  - `internal/ventas/infra/ventfb/aplicar_e2e_fecha_venta_test.go`
  - `internal/ventas/infra/ventfb/decimal_precision_test.go`
- Reforzar `TestE2E_AplicarVenta_Contado` y `TestE2E_AplicarVenta_Contado_SinZona_AplicaEnMicrosip` para afirmar:
  - Existe exactamente **1** fila en `LIBRES_CARGOS_CC` ligada al cargo (`NATURALEZA_CONCEPTO = 'C'`), no al pago (`'R'`).
  - `VENDEDOR_1/2/3` coinciden con `MSP_CFG_VENDEDOR_MICROSIP` y `NUMERO_DE_VENDEDORES` coincide con el conteo real.
  - `FORMA_DE_PAGO = 840308`, `CREDITO_EN_MESES = 840309`, `PRECIO_DE_CONTADO` = monto contado, `ENGANCHE = 0.00`, `PARCIALIDAD = 0.00`.
  - No se crea ningún documento de enganche (`CONCEPTO_CC_ID = 24533`).

---

## 6. Puntos abiertos a confirmar antes de implementar

1. **Cliente eventual en `CONTADO`:** si alguna venta de contado se aplicara sobre un cliente eventual (donde Microsip no genera `DOCTOS_CC`), ¿omitimos `LIBRES_CARGOS_CC` dejando `slog.Warn`, o fallamos con `cargo_cc_id_not_found`?
2. **`TIEMPO_A_CORTO_PLAZOMESES` y `MONTO_A_CORTO_PLAZO`:** confirmar si en `CONTADO` deben guardarse en `0` / `0.00` (o si algún reporte de Microsip espera `1` en meses).
3. **Ventas históricas (como `AN2751`):** confirmar si esta entrega cubre solo ventas nuevas o si se programará un backfill aparte para contado ya aplicado.
