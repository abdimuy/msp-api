# Día de cobro en el detalle de la venta — diseño

Fecha: 2026-11-11. Repos: `msp-api` (servidor) y `msp-app-kt` (app de cobradores).
Estado: forma de UI aprobada en chat por el dueño; pendiente su revisión de este documento.

## 1. Para qué

Saber **qué día encontrar al cliente para cobrarle** es de lo más importante al cobrar. El dueño lo
quiere **a primera vista** en el detalle de la venta, sin tocar nada.

Hoy la app no muestra ese dato real:

- El "día de cobranza" que usa la app es **inventado**: el teléfono lo calcula como el día de la semana
  de `fecha_cargo + 1 semana` (o + 2 semanas, o + 1 mes) en
  `msp-app-kt/app/src/main/java/com/example/msp_app/data/api/services/cobranza/VentaDto.kt:134`
  (`computeDiaCobranza`). (LEÍDO)
- El día que **anotó el vendedor al vender** existe en el servidor pero **no le llega** al teléfono del
  cobrador: el DTO de la cobranza (`internal/cobranza/infra/cobranzahttp/dto_ventas.go`) no lo trae. (LEÍDO)

## 2. Qué hay en los datos (medido 2026-11-11, base de desarrollo, copia de producción con cargos hasta 2026-06-11)

| Fuente | Qué es | Cobertura medida |
|---|---|---|
| `MSP_VENTAS.DIA_COBRANZA_SEMANA` / `DIA_COBRANZA_MES` | Día que captura el vendedor en la app nueva (`LUNES`…`DOMINGO`, o día del mes) | En dev solo hay 15 ventas de prueba: **no medible en dev** |
| `MSP_LOCAL_SALE.DIA_COBRANZA` | Mismo dato, app vieja | 1,765 de 2,231 con valor. Distribución rara (LUNES 822, DOMINGO 414) — **sin explicar** |
| `LIBRES_CLIENTES.DIAS_COBRANZA` | Campo libre de Microsip, del cliente | 18 de 43,834. Valores como "1", "0,1,2,3,4,5,6". **Inservible** |
| `LIBRES_CLIENTES.DIAS_VISITA` | Campo libre de Microsip, del cliente | 611 de 13,173 clientes con crédito en 2 años (4.6 %). Números tecleados a mano, sin saber si 0 = domingo o lunes. **Inservible** |
| `RUTAS_DET.DIA` | Rutas de Microsip | 13,088 clientes, **todos con DIA = 0**. Inservible |
| `LIBRES_CARGOS_CC` | Campos libres de la venta a crédito | **No tiene campo de día** (definición en `ATRIBUTOS`; observaciones con nombre de día: 6 de 94,610) |

Consultas y salidas: scratchpad de la sesión, `dia-cobro/buscar-dia-cobro{,-2,-3}.sql` y `salida{,-2,-3}.txt`
(solo conteos; sin datos personales).

Conclusión: el **único** día de cobro real es el que captura el vendedor en la app. Para todas las demás
ventas, lo único útil es una **estimación con el historial de pagos**.

## 3. Metas

1. Mostrar en el detalle de la venta, **arriba y a primera vista**, el día en que conviene ir a cobrar.
2. Mostrar el **día acordado** (capturado por el vendedor) cuando existe. Nunca inventarlo.
3. Mostrar **"suele pagar"**: el día de la semana en que más paga esa venta, con los números que lo
   respaldan ("7 de 10").
4. Que funcione **sin señal** (el cobrador abre el detalle en la puerta).
5. Que dos cobradores vean **lo mismo** para la misma venta.

## 4. No metas

- **No** se cambia cómo se arma la ruta del día ni el `DIA_COBRANZA` / `DIA_TEMPORAL_COBRANZA` que ya usa
  la app para agrupar. Eso es otra conversación.
- **No** se toca la sincronización de pagos y saldos (`docs/COBRANZA-SYNC.md`): esto viaja por un canal
  aparte.
- **No** se usan las visitas sin pago en esta fase (fase 2; las visitas viejas no están completas en el
  servidor).
- **No** se editan ni se escriben los campos libres de Microsip.

## 5. Anti-metas (sería un fracaso aunque "funcione")

- Mostrar un día que nadie acordó como si fuera el acordado.
- Presentar la estimación como un hecho, o sin decir cuántos pagos la respaldan.
- Que el teléfono calcule la estimación con sus pagos locales (dos cobradores verían dos respuestas; ya
  pasó con "suele dar", memoria `project_pendientes_menores_pagos_20260922`).
- Que un error aquí afecte el cobro, el saldo o la sincronización.

## 6. Decisiones del dueño (2026-11-11)

- La lógica va **en el servidor**; el teléfono solo pinta y guarda (regla "lógica siempre en el servidor").
- Se muestran **dos datos distintos**: día acordado y "suele pagar".
- Forma de UI: **franja "Día de cobro" arriba, tres niveles sin frases, con barra repartida** (sección 7).
- El día que captura el vendedor **sí es el que se platica con el cliente** ("Acordado"); a veces no se cumple, y para eso está "suele pagar".
- El detalle completo va en **"Datos de la venta"**, grupo nuevo **"EL COBRO"** (como la opción 3 de la maqueta).

## 7. Cómo se ve (UI)

Diseño final aprobado por el dueño (2026-11-11): **"Propuesta rehecha" + barra repartida (forma A)**, en la
maqueta https://claude.ai/artifact/TGwyb9hvz9qSquLie3cjXR, sección "Cuánto le toca a cada día", forma A.
Principio: **tres niveles, sin frases**.

Franja propia en el detalle de venta (`feature/pagos`, `DetalleVentaScreen`), **antes** de la promesa y
de la tarjeta del saldo. Tema claro y oscuro con los tokens existentes de la pantalla.

```
DÍA DE COBRO                    [✓ Acordado]      ← etiqueta chica del día acordado
Sábado                                            ← día principal, grande
[███████████|██████|████|··]                      ← una barra repartida por días
■ Sáb 5   ■ Mar 3   ■ Jue 2   ■ otros 0           ← leyenda con número de pagos
```

- **Día grande:** el día con más pagos de la ventana.
- **Barra repartida:** un tramo por día con al menos 2 pagos, máximo 3 días, ordenados de más a menos; el
  primero en verde fuerte y los demás en verde suave; lo que sobra (días con un solo pago) en un tramo gris
  "otros". El largo de cada tramo es proporcional a sus pagos sobre el total de la ventana.
- **Leyenda:** abreviatura del día y su número de pagos. Sin frases.
- **Etiqueta del acordado** (arriba a la derecha):

| Caso | Etiqueta | Día grande | Barra |
|---|---|---|---|
| Acordado = día que más paga | gris `✓ Acordado` | el día | sí |
| Acordado ≠ día que más paga | borde naranja `Acordó sábado` | el día que más paga | sí |
| Solo acordado (menos de 4 pagos, o mensual) | gris `Acordado al vender` | el acordado | no |
| Solo estimación (venta sin acordado) | sin etiqueta | el día que más paga | sí |
| Empate en el primer lugar, con acordado | gris `Acordado al vender` | el acordado | sí, sin tramo fuerte *(decisión de Claude)* |
| Empate, sin acordado | sin etiqueta | `Distintos días` | sí, sin tramo fuerte *(decisión de Claude)* |
| Sin nada | la franja **no aparece** | | |

Mensual: la app solo captura día de la semana (`NewSaleScreen.kt:136`), también en mensuales; se muestra
como acordado y sin estimación *(decisión de Claude)*. Si algún día existe `DIA_COBRANZA_MES`, el día
grande es `Día 15`.

Textos: minimalistas, sin la palabra "ciclo" (se dice "semana"); la estimación nunca se rotula como certeza.

**"Datos de la venta" → grupo "EL COBRO"** (entre "La puerta" y "El trato"):

- Día acordado — `Sábado` / "lo anotó el vendedor al vender" (o no aparece).
- Suele pagar — `Sábado` / "7 de sus últimos 10 pagos".
- Otros días — `Martes, jueves, viernes` / "1 pago cada uno" (solo días con al menos un pago).
- Calculado — fecha y hora del cálculo del servidor.

Textos: minimalistas, sin la palabra "ciclo" (se dice "semana"), y la estimación nunca se rotula como certeza.

## 8. Reglas de la estimación (servidor)

- **Pagos que cuentan:** de los que la cobranza ya enseña como pagos de **esa venta** (mismo filtro de
  conceptos que hoy), no cancelados, **solo los que traen la fecha y hora reales del cobro** (cobrados con
  la app). Los capturados en oficina se excluyen: no está confirmado que su fecha sea la del cobro, y si
  fueran de captura sesgarían la estimación en silencio. Enganche, condonaciones y descuentos **no**
  cuentan. *(decisión de Claude, 2026-11-11, porque el dueño pidió avanzar rápido; reversible si se mide
  que la fecha de oficina es la del cobro)*
- **Ventana:** los **últimos 10 pagos de la venta dentro de los últimos 6 meses**. *(decisión de Claude;
  refleja cómo paga hoy y acota el costo)*
- **Costo:** se calcula sobre los cachés `MSP_SALDOS_VENTAS` y `MSP_PAGOS_VENTAS` con el índice
  `IDX_MSP_PAGOS_ZONA_FECHA` (una consulta por zona, agregación en Go); nunca recorriendo `DOCTOS_CC` por
  venta en cada petición.
- **Mínimo:** con **menos de 4** pagos no hay estimación.
- **Día de la semana:** de la fecha del pago **en hora de la oficina** (America/Mexico_City), siguiendo
  `docs/module-standards/DATETIME_HANDLING.md`.
- **Ganador:** el día con más pagos. Empate → **no hay ganador**: el contrato manda `estimacion` con
  `dia = null` y los conteos; la UI sigue la tabla de la sección 7. *(decisión de Claude)*
- **Solo semanal y quincenal.** Para ventas **mensuales** no se estima día de la semana (no tiene
  sentido); se muestra solo el acordado. *(decisión de Claude)*
- Se devuelven también los conteos de los otros días (para "Otros días").

## 9. Día acordado (servidor)

- Venta hecha con la app nueva → `MSP_VENTAS.DIA_COBRANZA_SEMANA` o `DIA_COBRANZA_MES`.
- Venta de la app vieja → `MSP_LOCAL_SALE.DIA_COBRANZA`, **solo si** es uno de los 7 nombres válidos.
- El dueño confirma que ese día lo platica el vendedor con el cliente. Aun así, **medir** por qué hay
  tantos `DOMINGO` en `MSP_LOCAL_SALE` antes de usar esa fuente: si resulta ser un valor que la app ponía
  sola (por defecto), esas filas se excluyen.
- El enlace de una venta de cobranza (`DOCTO_CC_ID`) con su fila de `MSP_VENTAS` / `MSP_LOCAL_SALE` lo
  determina el constructor, leyendo cómo se liga hoy (p. ej. vía `DOCTOS_ENTRE_SIS` / `DOCTO_PV_ID`), y lo
  **mide** con control positivo en dev antes de confiar en él.

## 10. Cómo viaja (arquitectura)

- **Endpoint nuevo, de solo lectura, aparte de la sincronización de dinero**, por **zona**, para que el
  teléfono lo baje completo y lo tenga **sin señal**. **Contrato fijo** (servidor y app se construyen en
  paralelo contra él):

```
GET /v2/cobranza/dia-de-cobro?zona={zona_cliente_id}
200 {
  "calculado_en": "2026-11-11T18:40:00Z",          // RFC3339 UTC
  "ventas": [
    {
      "docto_cc_id": 123456,
      "acordado": { "tipo": "semana", "dia": "SABADO" }   // dia ∈ LUNES..DOMINGO (sin acentos)
               | { "tipo": "mes", "dia": 15 }            // 1..31
               | null,
      "estimacion": {
        "pagos_considerados": 10,                        // ≥ 4
        "principal": "SABADO" | null,                    // null = empate en el primer lugar
        "dias": [ { "dia": "SABADO", "pagos": 5 }, { "dia": "MARTES", "pagos": 3 }, ... ]
                                                          // todos los días con ≥ 1 pago, de más a menos;
                                                          // empate entre días: orden LUNES..DOMINGO
      } | null                                           // null = menos de 4 pagos, o venta mensual
    }
  ]
}
```

  Una venta con `acordado = null` y `estimacion = null` **no se manda**. Las ventas son las mismas que
  entrega hoy la cobranza de esa zona (igualar el conjunto de `/sync/ventas/zona`).
- Mismo permiso que ya autoriza al cobrador a ver la cobranza de su zona.
- El teléfono lo pide **una vez al día** (y con un botón de refrescar si hiciera falta) y lo guarda
  localmente. Si falla, se queda con lo último guardado y muestra su fecha. Nunca bloquea el cobro.
- Almacenamiento en el teléfono: el constructor elige (tabla Room nueva con su migración, respetando que
  las migraciones existentes son inmutables, o almacenamiento clave-valor). Lo que importa: sobrevive sin
  señal y no toca las tablas de ventas/pagos.
- Va en un módulo nuevo del servidor o dentro de `cobranza`, respetando vertical slices y `depguard`; si
  necesita datos de `ventas`, por sus contratos.

## 11. Rendimiento

El cálculo agrega pagos de todas las ventas activas de una zona. Antes de liberar, **medir** en dev el
tiempo de la consulta con la zona más grande y en producción (solo lectura) con una zona real; si pasa
de unos segundos, precalcular (tabla `MSP_*` sin lógica en BD, llenada desde Go) en lugar de calcular por
petición.

## 12. Pruebas

- Servidor: unitarias de la regla (mínimo 4, ventana 10, empate, mensual, zona horaria al borde de
  medianoche, pagos cancelados y enganche excluidos); integración con datos sembrados
  (`microsipseed`), nunca con filas de producción por ID.
- App: pantalla en cada estado de la tabla de la sección 7, claro y oscuro (Roborazzi), y prueba de que
  sin red muestra lo guardado con su fecha.
- Rojo al revertir en cada regla.

## 13. Lo que queda al constructor

- Nombres de archivos, paquetes y tipos.
- La forma exacta del JSON y del almacenamiento local.
- Cómo ligar la venta de cobranza con su captura en `MSP_VENTAS` / `MSP_LOCAL_SALE` (medido).
- Si precalcular o calcular por petición (según la medición de la sección 11).
