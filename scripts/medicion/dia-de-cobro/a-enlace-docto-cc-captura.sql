/* Medición (a) del día de cobro — SOLO LECTURA. Sin nombres ni datos personales: solo conteos.
   Pregunta: el enlace  MSP_SALDOS_VENTAS.DOCTO_PV_ID = MSP_VENTAS.MICROSIP_DOCTO_PV_ID
   (cargo de cobranza -> captura del vendedor) ¿encuentra filas?

   Uso (dueño):
   docker exec -i -e ISC_USER=SYSDBA -e ISC_PASSWORD='SU_CONTRASEÑA' mueblera-firebird \
     /usr/local/firebird/bin/isql /firebird/data/MUEBLERA.FDB \
     < scripts/medicion/dia-de-cobro/a-enlace-docto-cc-captura.sql > salida-a.txt 2>&1

   Cómo leer la salida:
   - P1/P2 son el CONTROL POSITIVO del lado cobranza y del lado ventas: deben ser > 0, o la
     medición no dice nada.
   - N1 es el CONTROL NEGATIVO: debe dar 0.
   - E1 es el enlace: cuántas ventas nuevas aplicadas encuentran su cargo.
   - E4 compara el puente de la caché contra DOCTOS_ENTRE_SIS: debe dar 0 en D.
   Nota: en dev solo hay ~15 ventas de la app nueva; el resultado útil es el de producción. */
SET TRANSACTION READ ONLY;
SET HEADING ON;

/* P1: cargos de cobranza con DOCTO_PV_ID resuelto, activos y no cancelados */
SELECT COUNT(*) AS P1_SALDOS_CON_PV FROM MSP_SALDOS_VENTAS WHERE DOCTO_PV_ID IS NOT NULL AND CARGO_CANCELADO = 'N';

/* P2: ventas de la app nueva ya aplicadas a Microsip */
SELECT COUNT(*) AS P2_MSPVENTAS_APLICADAS FROM MSP_VENTAS WHERE MICROSIP_DOCTO_PV_ID IS NOT NULL;

/* N1: control negativo, un id que no existe */
SELECT COUNT(*) AS N1_ENLACE_ID_INEXISTENTE FROM MSP_SALDOS_VENTAS s JOIN MSP_VENTAS v ON v.MICROSIP_DOCTO_PV_ID = s.DOCTO_PV_ID WHERE s.DOCTO_PV_ID = -1;

/* E1: el enlace — ventas nuevas aplicadas que encuentran su fila de cobranza */
SELECT COUNT(*) AS E1_ENLAZADAS FROM MSP_VENTAS v WHERE v.MICROSIP_DOCTO_PV_ID IS NOT NULL AND EXISTS (SELECT 1 FROM MSP_SALDOS_VENTAS s WHERE s.DOCTO_PV_ID = v.MICROSIP_DOCTO_PV_ID);

/* E2: aplicadas SIN fila de cobranza (huérfanas del enlace; contado no genera cargo, es normal) */
SELECT v.TIPO_VENTA, COUNT(*) AS E2_SIN_COBRANZA FROM MSP_VENTAS v WHERE v.MICROSIP_DOCTO_PV_ID IS NOT NULL AND NOT EXISTS (SELECT 1 FROM MSP_SALDOS_VENTAS s WHERE s.DOCTO_PV_ID = v.MICROSIP_DOCTO_PV_ID) GROUP BY v.TIPO_VENTA;

/* E3: de las enlazadas, cuántas traen día acordado (semana o mes) y de qué tipo */
SELECT COUNT(*) AS E3_ENLAZADAS_CON_DIA, SUM(CASE WHEN v.DIA_COBRANZA_SEMANA IS NOT NULL THEN 1 ELSE 0 END) AS CON_SEMANA, SUM(CASE WHEN v.DIA_COBRANZA_MES IS NOT NULL THEN 1 ELSE 0 END) AS CON_MES FROM MSP_VENTAS v WHERE v.MICROSIP_DOCTO_PV_ID IS NOT NULL AND (v.DIA_COBRANZA_SEMANA IS NOT NULL OR v.DIA_COBRANZA_MES IS NOT NULL) AND EXISTS (SELECT 1 FROM MSP_SALDOS_VENTAS s WHERE s.DOCTO_PV_ID = v.MICROSIP_DOCTO_PV_ID);

/* E4: puente de la caché vs DOCTOS_ENTRE_SIS. D = filas donde NO coinciden (debe ser 0) */
SELECT COUNT(*) AS E4_D_PUENTE_DISTINTO FROM MSP_SALDOS_VENTAS s WHERE s.DOCTO_PV_ID IS NOT NULL AND s.CARGO_CANCELADO = 'N' AND NOT EXISTS (SELECT 1 FROM DOCTOS_ENTRE_SIS d WHERE d.CLAVE_SIS_FTE = 'PV' AND d.CLAVE_SIS_DEST = 'CC' AND d.DOCTO_FTE_ID = s.DOCTO_PV_ID AND d.DOCTO_DEST_ID = s.DOCTO_CC_ID);

/* E5: ¿un DOCTO_PV_ID en más de una venta nueva? (debe ser 0 filas) */
SELECT COUNT(*) AS E5_PV_REPETIDOS FROM (SELECT MICROSIP_DOCTO_PV_ID FROM MSP_VENTAS WHERE MICROSIP_DOCTO_PV_ID IS NOT NULL GROUP BY MICROSIP_DOCTO_PV_ID HAVING COUNT(*) > 1);

/* L1: MSP_LOCAL_SALE (app vieja) — ¿tiene alguna columna que ligue con Microsip?
   Solo NOMBRES de columnas. Buscar DOCTO / PV / CC / CARGO / FOLIO. */
SELECT TRIM(rf.RDB$FIELD_NAME) AS L1_COLUMNA FROM RDB$RELATION_FIELDS rf WHERE rf.RDB$RELATION_NAME = 'MSP_LOCAL_SALE' ORDER BY rf.RDB$FIELD_POSITION;

/* L2: lo mismo para las tablas hijas de MSP_LOCAL_SALE (nombres de columnas con DOCTO/PV/CC/CARGO) */
SELECT TRIM(rf.RDB$RELATION_NAME) AS L2_TABLA, TRIM(rf.RDB$FIELD_NAME) AS L2_COLUMNA FROM RDB$RELATION_FIELDS rf WHERE rf.RDB$RELATION_NAME STARTING WITH 'MSP_LOCAL_SALE' AND (rf.RDB$FIELD_NAME CONTAINING 'DOCTO' OR rf.RDB$FIELD_NAME CONTAINING 'CARGO' OR rf.RDB$FIELD_NAME CONTAINING 'MICROSIP' OR rf.RDB$FIELD_NAME CONTAINING 'FOLIO');

ROLLBACK;
