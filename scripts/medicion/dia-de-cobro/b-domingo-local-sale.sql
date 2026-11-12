/* Medición (b) del día de cobro — SOLO LECTURA. Sin datos personales: solo conteos.
   Pregunta: ¿por qué hay tantos DOMINGO en MSP_LOCAL_SALE.DIA_COBRANZA (414 de 1,765 en la
   medición del 2026-11-11, contra LUNES 822)? ¿Es un valor que la app ponía sola?

   Uso (dueño):
   docker exec -i -e ISC_USER=SYSDBA -e ISC_PASSWORD='SU_CONTRASEÑA' mueblera-firebird \
     /usr/local/firebird/bin/isql /firebird/data/MUEBLERA.FDB \
     < scripts/medicion/dia-de-cobro/b-domingo-local-sale.sql > salida-b.txt 2>&1

   Cómo leer:
   - B1 es el control positivo (la distribución completa; los valores no válidos salen como OTRO).
   - B2: ¿hay DEFAULT en la columna? (si dice 'DOMINGO', es el defecto).
   - B3: por mes de alta. Si DOMINGO es un defecto de una versión de la app, se concentra en meses.
   - B4: ¿DOMINGO coincide con el día de la semana de la venta? Si DOMINGO es "el día que se vendió"
     (o un valor automático), la fracción coincidente es alta solo cuando se vendió en domingo.
     Si DOMINGO aparece parejo sea cual sea el día de la venta, es un valor por defecto.
   - B5: DOMINGO por frecuencia de pago. */
SET TRANSACTION READ ONLY;
SET HEADING ON;

/* B1: distribución completa (solo los 7 nombres; lo demás junto como OTRO) */
SELECT CASE WHEN DIA_COBRANZA IN ('LUNES','MARTES','MIERCOLES','JUEVES','VIERNES','SABADO','DOMINGO') THEN DIA_COBRANZA ELSE 'OTRO' END AS B1_DIA, COUNT(*) AS N FROM MSP_LOCAL_SALE GROUP BY 1 ORDER BY 2 DESC;

/* B1b: cuántas filas tienen el campo vacío o nulo */
SELECT COUNT(*) AS B1B_VACIOS FROM MSP_LOCAL_SALE WHERE DIA_COBRANZA IS NULL OR TRIM(DIA_COBRANZA) = '';

/* B2: valor por defecto declarado en el esquema (BLOB) */
SET BLOB ALL;
SELECT rf.RDB$DEFAULT_SOURCE AS B2_DEFAULT FROM RDB$RELATION_FIELDS rf WHERE rf.RDB$RELATION_NAME = 'MSP_LOCAL_SALE' AND rf.RDB$FIELD_NAME = 'DIA_COBRANZA';
SET BLOB 0;

/* B3: por mes de alta (FECHA_VENTA): total, DOMINGO y LUNES */
SELECT EXTRACT(YEAR FROM FECHA_VENTA) AS ANIO, EXTRACT(MONTH FROM FECHA_VENTA) AS MES, COUNT(*) AS TOTAL, SUM(CASE WHEN DIA_COBRANZA = 'DOMINGO' THEN 1 ELSE 0 END) AS DOMINGO, SUM(CASE WHEN DIA_COBRANZA = 'LUNES' THEN 1 ELSE 0 END) AS LUNES FROM MSP_LOCAL_SALE GROUP BY 1, 2 ORDER BY 1, 2;

/* B4: día de la semana de la VENTA (0=domingo..6=sábado) contra el día de cobranza anotado.
   MISMO_DIA = el día anotado es el día de la semana en que se vendió. */
SELECT EXTRACT(WEEKDAY FROM FECHA_VENTA) AS DIA_VENTA, COUNT(*) AS TOTAL, SUM(CASE WHEN DIA_COBRANZA = 'DOMINGO' THEN 1 ELSE 0 END) AS ANOTO_DOMINGO, SUM(CASE WHEN (EXTRACT(WEEKDAY FROM FECHA_VENTA) = 0 AND DIA_COBRANZA = 'DOMINGO') OR (EXTRACT(WEEKDAY FROM FECHA_VENTA) = 1 AND DIA_COBRANZA = 'LUNES') OR (EXTRACT(WEEKDAY FROM FECHA_VENTA) = 2 AND DIA_COBRANZA = 'MARTES') OR (EXTRACT(WEEKDAY FROM FECHA_VENTA) = 3 AND DIA_COBRANZA = 'MIERCOLES') OR (EXTRACT(WEEKDAY FROM FECHA_VENTA) = 4 AND DIA_COBRANZA = 'JUEVES') OR (EXTRACT(WEEKDAY FROM FECHA_VENTA) = 5 AND DIA_COBRANZA = 'VIERNES') OR (EXTRACT(WEEKDAY FROM FECHA_VENTA) = 6 AND DIA_COBRANZA = 'SABADO') THEN 1 ELSE 0 END) AS MISMO_DIA FROM MSP_LOCAL_SALE GROUP BY 1 ORDER BY 1;

/* B5: por frecuencia de pago */
SELECT FREC_PAGO AS B5_FREC, COUNT(*) AS TOTAL, SUM(CASE WHEN DIA_COBRANZA = 'DOMINGO' THEN 1 ELSE 0 END) AS DOMINGO FROM MSP_LOCAL_SALE GROUP BY 1 ORDER BY 2 DESC;

/* B6: DOMINGO según ENVIADO (¿lo corrigió la oficina al capturar en Microsip?) */
SELECT ENVIADO AS B6_ENVIADO, COUNT(*) AS TOTAL, SUM(CASE WHEN DIA_COBRANZA = 'DOMINGO' THEN 1 ELSE 0 END) AS DOMINGO FROM MSP_LOCAL_SALE GROUP BY 1;

ROLLBACK;
