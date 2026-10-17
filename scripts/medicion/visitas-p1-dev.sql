-- Versión dev de visitas-p1-prod.sql (mismas consultas). Mediciones P1 visitas (spec 2026-10-15-visitas-compromisos-avisos-design.md §10:
-- Q1, Q4a/b, Q6). SOLO LECTURA: ningún INSERT/UPDATE/DELETE/DDL.
-- Leer los errores (SQLSTATE) ANTES que los números: un bloque vacío puede ser
-- "no hay datos" o una sentencia abortada (memoria reference_isql_produccion_trampas).
-- Corrido limpio en dev (mueblera-firebird) el 2026-10-17 antes de entregarlo.
-- Evidencia: E-VIS-005 (Q1), E-VIS-008 (Q4), E-VIS-011 (Q6a-e) en docs/evidencia/visitas.md.
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SET LIST ON;
-- == Q1a rechazos por código ==
SELECT HTTP_STATUS, ERROR_CODE, STATUS, COUNT(*) AS N
FROM MSP_FAILED_INTENTS
WHERE PATH STARTING WITH '/v2/visitas' AND METHOD = 'POST'
GROUP BY HTTP_STATUS, ERROR_CODE, STATUS;
-- == Q1b filas y llaves ==
SELECT COUNT(*) AS FILAS, COUNT(DISTINCT IDEMPOTENCY_KEY) AS LLAVES
FROM MSP_FAILED_INTENTS WHERE PATH STARTING WITH '/v2/visitas' AND METHOD = 'POST';
-- == Q1c rechazadas que NO estan en MSP_VISITAS ==
SELECT COUNT(DISTINCT f.IDEMPOTENCY_KEY) AS PERDIDAS_EN_BANDEJA
FROM MSP_FAILED_INTENTS f
WHERE f.PATH STARTING WITH '/v2/visitas' AND f.METHOD = 'POST'
  AND f.IDEMPOTENCY_KEY IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM MSP_VISITAS v WHERE v.ID = f.IDEMPOTENCY_KEY);
-- == Q4a fotos ==
SELECT COUNT(*) AS FOTOS, MAX(SIZE_BYTES) AS MAX_FOTO FROM MSP_VISITAS_IMAGENES;
-- == Q4b maximo por visita ==
SELECT MAX(T) AS MAX_POR_VISITA FROM (SELECT VISITA_ID, SUM(SIZE_BYTES) AS T FROM MSP_VISITAS_IMAGENES GROUP BY VISITA_ID);
-- == Q6a ids que no son v3 ni v4 desde el cutover ==
SELECT COUNT(*) AS N, MIN(FECHA) AS DESDE, MAX(FECHA) AS HASTA FROM MSP_VISITAS
WHERE FECHA >= TIMESTAMP '2026-08-13 00:00:00' AND SUBSTRING(ID FROM 15 FOR 1) NOT IN ('3', '4');
-- == Q6b procesos conectados ==
-- (una vez aquí; el bucle de visitas-p1-prod-muestreo.sql la repite con el
-- control positivo de la conexión del API)
SELECT MON$REMOTE_PROCESS, MON$REMOTE_ADDRESS, MON$REMOTE_PID, COUNT(*) AS N FROM MON$ATTACHMENTS
GROUP BY MON$REMOTE_PROCESS, MON$REMOTE_ADDRESS, MON$REMOTE_PID;
-- == Q6c filas desde el cutover con una forma que el API Go NO puede escribir ==
-- (E-VIS-011) El API Go recorta COBRADOR/TIPO_VISITA/NOTA, escribe NOTA vacía
-- como NULL y exige CLIENTE_ID > 0 (domain/safe_string.go:64-90,
-- domain/visita.go:98-130, visitasfb/repo.go:255-260; igual desde el
-- 2026-07-29). En dev, el 91% de las filas de la era Node tiene esta forma.
-- CHAR_LENGTH porque Firebird ignora los espacios finales al comparar con <>.
SELECT COUNT(*) AS NO_GO, MIN(FECHA) AS DESDE, MAX(FECHA) AS HASTA FROM MSP_VISITAS
WHERE FECHA >= TIMESTAMP '2026-08-13 00:00:00'
  AND (CLIENTE_ID <= 0 OR TRIM(COBRADOR) = ''
       OR CHAR_LENGTH(COBRADOR) <> CHAR_LENGTH(TRIM(COBRADOR))
       OR CHAR_LENGTH(TIPO_VISITA) <> CHAR_LENGTH(TRIM(TIPO_VISITA))
       OR (NOTA IS NOT NULL AND (TRIM(NOTA) = '' OR CHAR_LENGTH(NOTA) <> CHAR_LENGTH(TRIM(NOTA)))));
-- == Q6c-detalle primeras 20 (solo id y fecha) ==
SELECT FIRST 20 ID, FECHA FROM MSP_VISITAS
WHERE FECHA >= TIMESTAMP '2026-08-13 00:00:00'
  AND (CLIENTE_ID <= 0 OR TRIM(COBRADOR) = ''
       OR CHAR_LENGTH(COBRADOR) <> CHAR_LENGTH(TRIM(COBRADOR))
       OR CHAR_LENGTH(TIPO_VISITA) <> CHAR_LENGTH(TRIM(TIPO_VISITA))
       OR (NOTA IS NOT NULL AND (TRIM(NOTA) = '' OR CHAR_LENGTH(NOTA) <> CHAR_LENGTH(TRIM(NOTA)))))
ORDER BY FECHA DESC;
-- == Q6d tipos fuera del catalogo cerrado desde el 2026-09-25 ==
-- (catálogo cerrado en 677618a, desplegado con 92acc4a el 2026-09-22 según
-- la bitácora; +3 días de margen). Agrupado para que un humano descarte
-- falsos positivos por acentos/charset.
SELECT TIPO_VISITA, COUNT(*) AS N FROM MSP_VISITAS
WHERE FECHA >= TIMESTAMP '2026-09-25 00:00:00'
  AND TIPO_VISITA NOT IN ('No se encontraba', 'Casa cerrada con candado', 'Solo había menores',
    'No pagará esta ocasión', 'Pidió que regrese otro día', 'Tiene dinero pero no quiso pagar',
    'Fue grosero o agresivo', 'Se asomó pero no salió', 'No responde aunque está',
    'Se escuchan ruidos pero no abre', 'Pidió reagendar visita', 'No va a dar pago',
    'Dijo que no va a pagar', 'Se esconde y no sale')
GROUP BY TIPO_VISITA;
-- == Q6e sentencias de OTRAS conexiones que tocan MSP_VISITAS, por proceso ==
-- (una muestra; visitas-p1-prod.bat repite visitas-p1-prod-muestreo.sql)
SELECT a.MON$REMOTE_PROCESS, a.MON$REMOTE_ADDRESS, a.MON$REMOTE_PID, s.MON$STATE, COUNT(*) AS N
FROM MON$STATEMENTS s JOIN MON$ATTACHMENTS a ON a.MON$ATTACHMENT_ID = s.MON$ATTACHMENT_ID
WHERE s.MON$SQL_TEXT CONTAINING 'MSP_VISITAS' AND s.MON$ATTACHMENT_ID <> CURRENT_CONNECTION
GROUP BY a.MON$REMOTE_PROCESS, a.MON$REMOTE_ADDRESS, a.MON$REMOTE_PID, s.MON$STATE;
COMMIT;
-- == cierre: debe dar 0 ==
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SELECT COUNT(*) AS ATORADAS FROM MON$STATEMENTS WHERE MON$STATE = 2;
COMMIT;
