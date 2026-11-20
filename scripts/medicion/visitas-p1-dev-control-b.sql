-- Control positivo (b) de Q6a en dev (E-VIS-011): un id con versión 1 (carácter
-- 15 = '1') insertado DENTRO de una transacción que se revierte tiene que
-- contarse en Q6a; después del ROLLBACK no debe quedar nada.
-- ESCRIBE (y revierte). Correr únicamente con autorización del dueño y snapshot.
--
-- Versión 2 (2026-10-17). La primera falló con SQLSTATE 23000 (LAT null): en
-- dev MSP_VISITAS es la tabla heredada, con COBRADOR_ID, FORMA_COBRO_ID, LAT,
-- LNG y ZONA_CLIENTE_ID NOT NULL (RDB$RELATION_FIELDS, leído 2026-10-17), no
-- la de la migración 000047. Para no depender de qué columnas exige cada base,
-- la fila de control copia TODAS las columnas de una visita real escrita por
-- el API (la más reciente desde el cutover) y solo cambia ID y FECHA.
SET TRANSACTION READ WRITE ISOLATION LEVEL SNAPSHOT LOCK TIMEOUT 10;
SET LIST ON;
INSERT INTO MSP_VISITAS (ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG, NOTA,
                         TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, IMPTE_DOCTO_CC_ID)
SELECT FIRST 1 '11111111-1111-1111-8111-111111111111', v.COBRADOR, v.COBRADOR_ID,
       TIMESTAMP '2026-10-17 12:00:00', v.FORMA_COBRO_ID, v.LAT, v.LNG, v.NOTA,
       v.TIPO_VISITA, v.ZONA_CLIENTE_ID, v.CLIENTE_ID, v.IMPTE_DOCTO_CC_ID
FROM MSP_VISITAS v
WHERE v.FECHA >= TIMESTAMP '2026-08-13 00:00:00'
ORDER BY v.FECHA DESC;
-- == chequeo visible: si el INSERT no entró, esta línea truena con
-- "conversion error from string "EL_CONTROL_NO_ENTRO"" y el control es INVÁLIDO ==
SELECT CASE WHEN COUNT(*) = 1 THEN 1 ELSE CAST('EL_CONTROL_NO_ENTRO' AS INTEGER) END AS CONTROL_DENTRO_OK
FROM MSP_VISITAS WHERE ID = '11111111-1111-1111-8111-111111111111';
-- == Q6a dentro de la transacción: N debe subir en 1 ==
SELECT COUNT(*) AS N, MIN(FECHA) AS DESDE, MAX(FECHA) AS HASTA FROM MSP_VISITAS
WHERE FECHA >= TIMESTAMP '2026-08-13 00:00:00' AND SUBSTRING(ID FROM 15 FOR 1) NOT IN ('3', '4');
ROLLBACK;
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
-- == verificación tras ROLLBACK: CONTROL debe dar 0 y N volver a su valor ==
SELECT COUNT(*) AS CONTROL FROM MSP_VISITAS WHERE ID = '11111111-1111-1111-8111-111111111111';
SELECT COUNT(*) AS N FROM MSP_VISITAS
WHERE FECHA >= TIMESTAMP '2026-08-13 00:00:00' AND SUBSTRING(ID FROM 15 FOR 1) NOT IN ('3', '4');
COMMIT;
