-- Down para 000068_msp_cfg_sync_epoch_visitas_tareas.
--
-- Borra solo las filas de visitas y de tareas (las semillas de esta
-- migración y cualquier subida por zona que se haya hecho después). Las filas
-- de pagos y de ventas no se tocan.

DELETE FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO IN ('visitas', 'tareas');
COMMIT;

DELETE FROM MSP_MIGRATIONS WHERE ID = 68;
COMMIT;
