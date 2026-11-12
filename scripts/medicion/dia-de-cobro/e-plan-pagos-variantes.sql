/* Medición (e) del día de cobro: ¿por qué el plan de pagos usa IDX_MSP_PAGOS_ZONA_UPDATED y no
   IDX_MSP_PAGOS_ZONA_FECHA? — SOLO LECTURA (READ ONLY + ROLLBACK). Solo planes, conteos y tiempos.

   En (d) el plan fue (P INDEX (IDX_MSP_PAGOS_ZONA_UPDATED)): usa solo la igualdad de zona y filtra FECHA
   después (~25k lecturas para 32 filas). Los dos índices tienen la zona como primer segmento; el optimizador
   escoge por estadística y no toma el que además acota FECHA. (Causa: INFERIDA, sin medir.)

   Uso (dueño):
   docker exec -i -e ISC_USER=SYSDBA -e ISC_PASSWORD='SU_CONTRASEÑA' mueblera-firebird \
     /usr/local/firebird/bin/isql /firebird/data/MUEBLERA.FDB \
     < scripts/medicion/dia-de-cobro/e-plan-pagos-variantes.sql > salida-e.txt 2>&1

   Cómo leer: cada variante imprime su PLAN y sus lecturas (Reads). Gana la que muestre
   INDEX (IDX_MSP_PAGOS_ZONA_FECHA) o ORDER IDX_MSP_PAGOS_ZONA_FECHA con lecturas de cientos, no 25k.
   E1 reproduce el problema (control). E2 y E3 son cambios de SQL sin riesgo; E4 es el último recurso.
   E0 muestra la estadística POR SEGMENTO (RDB$INDEX_SEGMENTS.RDB$STATISTICS): si el segmento 0 de
   ZONA_UPDATED y de ZONA_FECHA son iguales, la diferencia viene de la estadística del segmento 1.
   Zona: literal 21563; para otra, sed -i 's/21563/NNNNN/g'. */
SET TRANSACTION READ ONLY;
SET HEADING ON;

/* E0: estadística por segmento de los índices con zona al frente */
SELECT TRIM(s.RDB$INDEX_NAME) AS E0_INDICE, s.RDB$FIELD_POSITION AS POS, TRIM(s.RDB$FIELD_NAME) AS COLUMNA, s.RDB$STATISTICS AS SELECTIVIDAD_SEGMENTO FROM RDB$INDEX_SEGMENTS s WHERE s.RDB$INDEX_NAME IN ('IDX_MSP_PAGOS_ZONA_FECHA', 'IDX_MSP_PAGOS_ZONA_UPDATED') ORDER BY 1, 2;

SET PLAN ON;
SET STATS ON;

/* E1 (actual): igualdad de zona + FECHA >= ?, como el repo */
SELECT COUNT(*) AS E1 FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327;
SELECT COUNT(*) AS E1 FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327;

/* E2: rango cerrado (FECHA >= ? AND FECHA <= mañana): dos cotas sobre el segmento FECHA */
SELECT COUNT(*) AS E2 FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.FECHA <= DATEADD(1 DAY TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327;
SELECT COUNT(*) AS E2 FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.FECHA <= DATEADD(1 DAY TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327;

/* E3: ORDER BY zona, fecha: invita a navegar el índice ZONA_FECHA con sus cotas */
SELECT COUNT(*) AS E3 FROM (SELECT FIRST 10000000 p.DOCTO_CC_ACR_ID AS X FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327 ORDER BY p.ZONA_CLIENTE_ID, p.FECHA);
SELECT COUNT(*) AS E3 FROM (SELECT FIRST 10000000 p.DOCTO_CC_ACR_ID AS X FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327 ORDER BY p.ZONA_CLIENTE_ID, p.FECHA);

/* E4: PLAN explícito (último recurso; falla si el índice se llama distinto en otra base) */
SELECT COUNT(*) AS E4 FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327
PLAN (P INDEX (IDX_MSP_PAGOS_ZONA_FECHA));
SELECT COUNT(*) AS E4 FROM MSP_PAGOS_VENTAS p WHERE p.ZONA_CLIENTE_ID = 21563 AND p.FECHA >= DATEADD(-6 MONTH TO CURRENT_TIMESTAMP) AND p.CANCELADO = 'N' AND p.CONCEPTO_CC_ID = 87327
PLAN (P INDEX (IDX_MSP_PAGOS_ZONA_FECHA));

SET STATS OFF;
SET PLAN OFF;
ROLLBACK;
