-- Control positivo de Q6c en dev (E-VIS-011): una fila escrita "como Node"
-- —insert directo, sin pasar por el API, con NOTA = '' y COBRADOR con un
-- espacio al final, formas que el dominio Go nunca produce— DENTRO de una
-- transacción que se revierte tiene que contarse en Q6c; después del
-- ROLLBACK no debe quedar nada.
-- ESCRIBE (y revierte). Correr únicamente con autorización del dueño y snapshot.
SET TRANSACTION READ WRITE ISOLATION LEVEL SNAPSHOT LOCK TIMEOUT 10;
SET LIST ON;
INSERT INTO MSP_VISITAS (ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG, NOTA,
                         TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, IMPTE_DOCTO_CC_ID)
VALUES ('22222222-2222-4222-8222-222222222222', 'control positivo E-VIS-011 ', 42,
        TIMESTAMP '2026-10-17 12:00:00', 87327, 19.432608, -99.133209, '',
        'No se encontraba', 7, 11486, NULL);
-- == Q6c dentro de la transacción: NO_GO debe subir en 1 ==
SELECT COUNT(*) AS NO_GO FROM MSP_VISITAS
WHERE FECHA >= TIMESTAMP '2026-08-13 00:00:00'
  AND (CLIENTE_ID <= 0 OR TRIM(COBRADOR) = ''
       OR CHAR_LENGTH(COBRADOR) <> CHAR_LENGTH(TRIM(COBRADOR))
       OR CHAR_LENGTH(TIPO_VISITA) <> CHAR_LENGTH(TRIM(TIPO_VISITA))
       OR (NOTA IS NOT NULL AND (TRIM(NOTA) = '' OR CHAR_LENGTH(NOTA) <> CHAR_LENGTH(TRIM(NOTA)))));
ROLLBACK;
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
-- == verificación tras ROLLBACK: CONTROL debe dar 0 ==
SELECT COUNT(*) AS CONTROL FROM MSP_VISITAS WHERE ID = '22222222-2222-4222-8222-222222222222';
COMMIT;
