-- Limpieza del control positivo (a) en dev. ESCRIBE: borra SOLO la fila de
-- control de MSP_FAILED_INTENTS. Correr únicamente con autorización del dueño,
-- después de visitas-p1-dev-control-a-ver.sql (sin conexiones zombi) y con
-- snapshot tomado. LOCK TIMEOUT para no quedarse colgado tras una conexión zombi.
SET TRANSACTION READ WRITE ISOLATION LEVEL READ COMMITTED LOCK TIMEOUT 10;
SET COUNT ON;
DELETE FROM MSP_FAILED_INTENTS
WHERE IDEMPOTENCY_KEY = '11111111-1111-4111-8111-111111111111'
  AND PATH STARTING WITH '/v2/visitas' AND METHOD = 'POST';
COMMIT;
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SET LIST ON;
-- == verificación: debe dar 0 ==
SELECT COUNT(*) AS QUEDAN FROM MSP_FAILED_INTENTS
WHERE IDEMPOTENCY_KEY = '11111111-1111-4111-8111-111111111111';
COMMIT;
