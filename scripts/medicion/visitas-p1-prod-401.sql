-- E-VIS-025 · SOLO LECTURA. Antes de quitar la captura de los 401 (Tarea 6b):
-- ¿las filas 401 sin usuario de pagos y ventas sirvieron para algo?
-- Solo conteos, meses y estados; ids únicamente en el detalle FIRST 20 de (b)/(c).
--
-- Lo que hay que saber para leerlo (LEÍDO 2026-10-17):
-- * Grupos. (a) la fila de negocio con ese UUID existe y nadie tocó el intento:
--   llegó por otro camino (reintento autenticado; el 2xx cierra el intento solo,
--   resolved_manual con RESOLVED_BY nulo, failedintent/firebird/store.go:708-741).
--   (b) alguien lo trabajó desde la bandeja: STATUS retried_ok o RESOLVED_BY no
--   nulo (resolve del operador, failedintent.go:305-320); se parte en si la fila
--   de negocio con ese UUID existe o no. (c) ni fila de negocio ni intervención.
-- * Un 401 sin usuario NO se puede reprocesar desde la bandeja: los tres replay
--   rechazan intent_has_no_usuario (failedintent/http/handlers.go:469-475,
--   :542-548; replay_with_multipart_handler.go:173-178). retried_ok aquí debe
--   dar 0; una (b) solo puede venir de que la oficina la cerró a mano.
-- * La huella: pagos guarda el UUID del teléfono como MSP_PAGOS_RECIBIDOS.ID
--   (Idempotency-Key = datos.id, cobranzahttp/handlers_pago_recibido.go:70;
--   ventfb/pagos_recibidos_repo.go:93-110); ventas como MSP_VENTAS.ID
--   (ventas/infra/failedintents/resolution_checker.go:36-40).
-- * El janitor BORRA: los intentos cerrados 7 días después de RECEIVED_AT y
--   todos a los 90 días (failedintent/janitor.go:14-31, :408-416). Esto ve solo
--   lo que sobrevive: es una muestra reciente, no la historia.
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SET LIST OFF;
-- == Q401-PAGOS-1 filas 401 sin usuario por STATUS y mes ==
SELECT f.STATUS, EXTRACT(YEAR FROM f.RECEIVED_AT) AS ANIO, EXTRACT(MONTH FROM f.RECEIVED_AT) AS MES,
       COUNT(*) AS FILAS, COUNT(f.IDEMPOTENCY_KEY) AS CON_LLAVE,
       SUM(CASE WHEN f.RESOLVED_BY IS NOT NULL THEN 1 ELSE 0 END) AS CERRADAS_POR_PERSONA,
       SUM(CASE WHEN f.NOTES IS NOT NULL THEN 1 ELSE 0 END) AS CON_NOTA,
       SUM(CASE WHEN f.BODY_BLOB_PATH IS NOT NULL THEN 1 ELSE 0 END) AS CON_BLOB
FROM MSP_FAILED_INTENTS f
WHERE f.PATH STARTING WITH '/v2/cobranza/pagos' AND f.METHOD = 'POST' AND f.HTTP_STATUS = 401 AND f.USUARIO_ID IS NULL
GROUP BY f.STATUS, EXTRACT(YEAR FROM f.RECEIVED_AT), EXTRACT(MONTH FROM f.RECEIVED_AT);
-- == Q401-PAGOS-2 clasificacion (a) otro camino / (b) bandeja / (c) nunca llego ==
SELECT GRUPO, STATUS, COUNT(*) AS FILAS, COUNT(DISTINCT LLAVE) AS LLAVES FROM (
  SELECT CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL THEN 'z_sin_llave'
         WHEN f.STATUS = 'retried_ok' OR f.RESOLVED_BY IS NOT NULL THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'b_bandeja_y_existe' ELSE 'b_bandeja_sin_fila_con_ese_id' END
         WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'a_llego_por_otro_camino'
         ELSE 'c_nunca_llego'
       END AS GRUPO, f.STATUS, f.IDEMPOTENCY_KEY AS LLAVE
  FROM MSP_FAILED_INTENTS f
  WHERE f.PATH STARTING WITH '/v2/cobranza/pagos' AND f.METHOD = 'POST' AND f.HTTP_STATUS = 401 AND f.USUARIO_ID IS NULL)
GROUP BY GRUPO, STATUS;
-- == Q401-PAGOS-3 detalle FIRST 20 de (b) y (c): solo ids, fecha y estado ==
SELECT FIRST 20 GRUPO, ID, LLAVE, RECEIVED_AT, STATUS FROM (
  SELECT CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL THEN 'z_sin_llave'
         WHEN f.STATUS = 'retried_ok' OR f.RESOLVED_BY IS NOT NULL THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'b_bandeja_y_existe' ELSE 'b_bandeja_sin_fila_con_ese_id' END
         WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'a_llego_por_otro_camino'
         ELSE 'c_nunca_llego'
       END AS GRUPO, f.ID, f.IDEMPOTENCY_KEY AS LLAVE, f.RECEIVED_AT, f.STATUS
  FROM MSP_FAILED_INTENTS f
  WHERE f.PATH STARTING WITH '/v2/cobranza/pagos' AND f.METHOD = 'POST' AND f.HTTP_STATUS = 401 AND f.USUARIO_ID IS NULL)
WHERE GRUPO STARTING WITH 'b_' OR GRUPO STARTING WITH 'c_'
ORDER BY RECEIVED_AT DESC;
-- == Q401-PAGOS-ctl control del cruce: misma clasificacion sobre TODAS las filas de la ruta (cualquier codigo) ==
-- Si aqui todo sale en un solo grupo, el cruce con MSP_PAGOS_RECIBIDOS no distingue y Q401-PAGOS-2 no vale.
SELECT GRUPO, HTTP_STATUS, COUNT(*) AS FILAS FROM (
  SELECT CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL THEN 'z_sin_llave'
         WHEN f.STATUS = 'retried_ok' OR f.RESOLVED_BY IS NOT NULL THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'b_bandeja_y_existe' ELSE 'b_bandeja_sin_fila_con_ese_id' END
         WHEN EXISTS (SELECT 1 FROM MSP_PAGOS_RECIBIDOS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'a_llego_por_otro_camino'
         ELSE 'c_nunca_llego'
       END AS GRUPO, f.HTTP_STATUS
  FROM MSP_FAILED_INTENTS f
  WHERE f.PATH STARTING WITH '/v2/cobranza/pagos' AND f.METHOD = 'POST')
GROUP BY GRUPO, HTTP_STATUS;
-- == Q401-VENTAS-1 filas 401 sin usuario por STATUS y mes ==
SELECT f.STATUS, EXTRACT(YEAR FROM f.RECEIVED_AT) AS ANIO, EXTRACT(MONTH FROM f.RECEIVED_AT) AS MES,
       COUNT(*) AS FILAS, COUNT(f.IDEMPOTENCY_KEY) AS CON_LLAVE,
       SUM(CASE WHEN f.RESOLVED_BY IS NOT NULL THEN 1 ELSE 0 END) AS CERRADAS_POR_PERSONA,
       SUM(CASE WHEN f.NOTES IS NOT NULL THEN 1 ELSE 0 END) AS CON_NOTA,
       SUM(CASE WHEN f.BODY_BLOB_PATH IS NOT NULL THEN 1 ELSE 0 END) AS CON_BLOB
FROM MSP_FAILED_INTENTS f
WHERE f.PATH = '/v2/ventas' AND f.METHOD = 'POST' AND f.HTTP_STATUS = 401 AND f.USUARIO_ID IS NULL
GROUP BY f.STATUS, EXTRACT(YEAR FROM f.RECEIVED_AT), EXTRACT(MONTH FROM f.RECEIVED_AT);
-- == Q401-VENTAS-2 clasificacion (a) otro camino / (b) bandeja / (c) nunca llego ==
SELECT GRUPO, STATUS, COUNT(*) AS FILAS, COUNT(DISTINCT LLAVE) AS LLAVES FROM (
  SELECT CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL THEN 'z_sin_llave'
         WHEN f.STATUS = 'retried_ok' OR f.RESOLVED_BY IS NOT NULL THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_VENTAS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'b_bandeja_y_existe' ELSE 'b_bandeja_sin_fila_con_ese_id' END
         WHEN EXISTS (SELECT 1 FROM MSP_VENTAS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'a_llego_por_otro_camino'
         ELSE 'c_nunca_llego'
       END AS GRUPO, f.STATUS, f.IDEMPOTENCY_KEY AS LLAVE
  FROM MSP_FAILED_INTENTS f
  WHERE f.PATH = '/v2/ventas' AND f.METHOD = 'POST' AND f.HTTP_STATUS = 401 AND f.USUARIO_ID IS NULL)
GROUP BY GRUPO, STATUS;
-- == Q401-VENTAS-3 detalle FIRST 20 de (b) y (c): solo ids, fecha y estado ==
SELECT FIRST 20 GRUPO, ID, LLAVE, RECEIVED_AT, STATUS FROM (
  SELECT CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL THEN 'z_sin_llave'
         WHEN f.STATUS = 'retried_ok' OR f.RESOLVED_BY IS NOT NULL THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_VENTAS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'b_bandeja_y_existe' ELSE 'b_bandeja_sin_fila_con_ese_id' END
         WHEN EXISTS (SELECT 1 FROM MSP_VENTAS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'a_llego_por_otro_camino'
         ELSE 'c_nunca_llego'
       END AS GRUPO, f.ID, f.IDEMPOTENCY_KEY AS LLAVE, f.RECEIVED_AT, f.STATUS
  FROM MSP_FAILED_INTENTS f
  WHERE f.PATH = '/v2/ventas' AND f.METHOD = 'POST' AND f.HTTP_STATUS = 401 AND f.USUARIO_ID IS NULL)
WHERE GRUPO STARTING WITH 'b_' OR GRUPO STARTING WITH 'c_'
ORDER BY RECEIVED_AT DESC;
-- == Q401-VENTAS-ctl control del cruce: misma clasificacion sobre TODAS las filas de la ruta (cualquier codigo) ==
-- Si aqui todo sale en un solo grupo, el cruce con MSP_VENTAS no distingue y Q401-VENTAS-2 no vale.
SELECT GRUPO, HTTP_STATUS, COUNT(*) AS FILAS FROM (
  SELECT CASE
         WHEN f.IDEMPOTENCY_KEY IS NULL THEN 'z_sin_llave'
         WHEN f.STATUS = 'retried_ok' OR f.RESOLVED_BY IS NOT NULL THEN
           CASE WHEN EXISTS (SELECT 1 FROM MSP_VENTAS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'b_bandeja_y_existe' ELSE 'b_bandeja_sin_fila_con_ese_id' END
         WHEN EXISTS (SELECT 1 FROM MSP_VENTAS x WHERE x.ID = f.IDEMPOTENCY_KEY) THEN 'a_llego_por_otro_camino'
         ELSE 'c_nunca_llego'
       END AS GRUPO, f.HTTP_STATUS
  FROM MSP_FAILED_INTENTS f
  WHERE f.PATH = '/v2/ventas' AND f.METHOD = 'POST')
GROUP BY GRUPO, HTTP_STATUS;
COMMIT;
-- == cierre: debe dar 0 ==
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SELECT COUNT(*) AS ATORADAS FROM MON$STATEMENTS WHERE MON$STATE = 2;
COMMIT;
