-- Q6f (E-VIS-011): una muestra de quién está conectado y quién toca MSP_VISITAS.
-- SOLO LECTURA. visitas-p1-prod.bat la repite 30 veces cada ~10 s. Cada corrida
-- es una conexión nueva y ve el estado de MON$ de ese instante. Las sentencias
-- preparadas de un pool siguen listadas aunque estén ociosas (MON$STATE 0).
-- Correr como SYSDBA (o con MONITOR_ANY_ATTACHMENT): sin eso MON$ solo ve las
-- conexiones propias y la muestra no vale.
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SET LIST ON;
SELECT CURRENT_TIMESTAMP AS MUESTRA, CURRENT_USER AS USUARIO FROM RDB$DATABASE;
-- == control positivo: la conexión del propio API ==
-- El driver manda como proceso la ruta del ejecutable (firebirdsql@v0.9.19,
-- wireprotocol.go:965-985); el API vive en C:\msp-api\. Si da 0, la muestra
-- es INVÁLIDA (no se ven conexiones ajenas o el API no estaba conectado).
SELECT COUNT(*) AS CONEXIONES_DEL_API FROM MON$ATTACHMENTS
WHERE MON$REMOTE_PROCESS CONTAINING 'msp-api';
-- == Q6b en la muestra: conexiones por proceso, dirección y PID ==
SELECT MON$REMOTE_PROCESS, MON$REMOTE_ADDRESS, MON$REMOTE_PID, COUNT(*) AS N
FROM MON$ATTACHMENTS WHERE MON$ATTACHMENT_ID <> CURRENT_CONNECTION
GROUP BY MON$REMOTE_PROCESS, MON$REMOTE_ADDRESS, MON$REMOTE_PID;
-- == Q6e en la muestra: sentencias de otras conexiones que tocan MSP_VISITAS ==
SELECT a.MON$REMOTE_PROCESS, a.MON$REMOTE_ADDRESS, a.MON$REMOTE_PID, s.MON$STATE, COUNT(*) AS N
FROM MON$STATEMENTS s JOIN MON$ATTACHMENTS a ON a.MON$ATTACHMENT_ID = s.MON$ATTACHMENT_ID
WHERE s.MON$SQL_TEXT CONTAINING 'MSP_VISITAS' AND s.MON$ATTACHMENT_ID <> CURRENT_CONNECTION
GROUP BY a.MON$REMOTE_PROCESS, a.MON$REMOTE_ADDRESS, a.MON$REMOTE_PID, s.MON$STATE;
COMMIT;
