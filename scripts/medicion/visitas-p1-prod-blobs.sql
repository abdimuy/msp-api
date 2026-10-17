-- E-VIS-026 · SOLO LECTURA. Filas de la bandeja cuyo cuerpo puede estar
-- incompleto aunque se haya respondido X-Intent-Captured, por ruta, y si el
-- pago / venta / visita llegó por otro camino.
--
-- *** ESTA SALIDA LLEVA DATOS PERSONALES (cobrador, resumen con cliente e
-- importe). Es un archivo intermedio para visitas-p1-prod-blobs.ps1: se queda
-- en el servidor, NO se devuelve, NO se versiona, NO se pega en evidencia. ***
--
-- Formato: SET LIST ON, una columna por línea; el .ps1 lo parte por INTENTO.
-- Qué entra: POST a /v2/cobranza/pagos, /v2/ventas y /v2/visitas con
-- BODY_BLOB_PATH no nulo, o sin blob con BODY_TRUNCATED = 'S' (columna
-- CHAR(1) 'S'/'N', 000031_create_msp_failed_intents.up.sql:55,71).
-- BODY_BLOB_PATH guarda la ruta absoluta del archivo (blobfs/store.go:94).
-- La tabla NO guarda Content-Length ni cabeceras: no hay tamaño esperado contra
-- qué comparar; el .ps1 mira el tamaño real y si el multipart trae su cierre.
-- EN_NEGOCIO: pagos MSP_PAGOS_RECIBIDOS.ID, ventas MSP_VENTAS.ID (solo la ruta
-- exacta /v2/ventas), visitas MSP_VISITAS.ID, contra IDEMPOTENCY_KEY.
-- EN_MICROSIP (pagos): ese pago tiene DOCTO_CC_ID > 0 y el DOCTOS_CC existe.
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SET LIST ON;
SELECT 'el janitor borra intentos cerrados a los 7 dias y todos a los 90 (janitor.go:14-31, :408-416): lo anterior ya no se ve' AS AVISO
FROM RDB$DATABASE;
SELECT f.ID AS INTENTO, f.PATH AS RUTA, f.IDEMPOTENCY_KEY AS LLAVE, f.RECEIVED_AT AS RECIBIDA,
       f.STATUS AS ESTADO, f.HTTP_STATUS AS HTTP, f.BODY_CONTENT_TYPE AS CT,
       f.BODY_BLOB_PATH AS BLOB_RUTA, f.BODY_TRUNCATED AS TRUNCADA,
       CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL THEN '-'
         WHEN f.PATH STARTING WITH '/v2/cobranza/pagos' THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS p WHERE p.ID = f.IDEMPOTENCY_KEY) THEN 'S' ELSE 'N' END
         WHEN f.PATH = '/v2/ventas' THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_VENTAS v WHERE v.ID = f.IDEMPOTENCY_KEY) THEN 'S' ELSE 'N' END
         WHEN f.PATH STARTING WITH '/v2/visitas' THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_VISITAS v WHERE v.ID = f.IDEMPOTENCY_KEY) THEN 'S' ELSE 'N' END
         ELSE '-'
       END AS EN_NEGOCIO,
       CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL OR NOT (f.PATH STARTING WITH '/v2/cobranza/pagos') THEN '-'
         WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS p JOIN DOCTOS_CC d ON d.DOCTO_CC_ID = p.DOCTO_CC_ID
                      WHERE p.ID = f.IDEMPOTENCY_KEY AND p.DOCTO_CC_ID > 0) THEN 'S'
         ELSE 'N'
       END AS EN_MICROSIP,
       CASE WHEN CHAR_LENGTH(f.RESUMEN) <= 2000 THEN CAST(f.RESUMEN AS VARCHAR(8000)) END AS RESUMEN_TXT,
       CASE WHEN f.BODY_BLOB_PATH IS NULL AND f.BODY CONTAINING 'importe' THEN CAST(SUBSTRING(f.BODY FROM POSITION('importe' IN f.BODY) FOR 60) AS VARCHAR(240)) END AS FRAG_IMPORTE,
       CASE WHEN f.BODY_BLOB_PATH IS NULL AND f.BODY CONTAINING 'cliente_id' THEN CAST(SUBSTRING(f.BODY FROM POSITION('cliente_id' IN f.BODY) FOR 40) AS VARCHAR(160)) END AS FRAG_CLIENTE,
       CASE WHEN f.BODY_BLOB_PATH IS NULL AND f.BODY CONTAINING 'cargo_docto_cc_id' THEN CAST(SUBSTRING(f.BODY FROM POSITION('cargo_docto_cc_id' IN f.BODY) FOR 50) AS VARCHAR(200)) END AS FRAG_CARGO,
       CASE WHEN f.BODY_BLOB_PATH IS NULL AND f.BODY CONTAINING 'cobrador' THEN CAST(SUBSTRING(f.BODY FROM POSITION('cobrador' IN f.BODY) FOR 160) AS VARCHAR(640)) END AS FRAG_COBRADOR,
       CASE WHEN f.BODY_BLOB_PATH IS NULL AND f.BODY CONTAINING 'fecha_hora_pago' THEN CAST(SUBSTRING(f.BODY FROM POSITION('fecha_hora_pago' IN f.BODY) FOR 60) AS VARCHAR(240)) END AS FRAG_FECHA
FROM MSP_FAILED_INTENTS f
WHERE f.METHOD = 'POST'
  AND (f.PATH STARTING WITH '/v2/cobranza/pagos' OR f.PATH STARTING WITH '/v2/ventas'
       OR f.PATH STARTING WITH '/v2/visitas')
  AND (f.BODY_BLOB_PATH IS NOT NULL OR f.BODY_TRUNCATED = 'S')
ORDER BY f.RECEIVED_AT;
COMMIT;
