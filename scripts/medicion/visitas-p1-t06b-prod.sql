-- E-VIS-024 · SOLO LECTURA. Cuánto guarda hoy la bandeja de peticiones sin
-- autenticación válida (401/403 de la captura de afuera: USUARIO_ID nulo) y
-- cuántas filas están truncadas, por ruta. No escribe nada.
-- Control positivo: la última consulta cuenta todas las filas por estado HTTP;
-- si sale vacía, la tabla o la conexión son las equivocadas.

SELECT PATH, HTTP_STATUS, COUNT(*) AS FILAS,
       SUM(CASE WHEN BODY_BLOB_PATH IS NOT NULL THEN 1 ELSE 0 END) AS CON_BLOB,
       MIN(RECEIVED_AT) AS PRIMERA, MAX(RECEIVED_AT) AS ULTIMA
  FROM MSP_FAILED_INTENTS
 WHERE USUARIO_ID IS NULL AND HTTP_STATUS IN (401, 403)
 GROUP BY PATH, HTTP_STATUS;

SELECT PATH, HTTP_STATUS, COUNT(*) AS TRUNCADAS
  FROM MSP_FAILED_INTENTS
 WHERE BODY_TRUNCATED = 'S'  -- CHAR(1) 'S'/'N' (000031:55,71); Go lo mapea a bool en failedintent/firebird/store.go:818-829
 GROUP BY PATH, HTTP_STATUS;

SELECT HTTP_STATUS, COUNT(*) AS FILAS
  FROM MSP_FAILED_INTENTS
 GROUP BY HTTP_STATUS;
