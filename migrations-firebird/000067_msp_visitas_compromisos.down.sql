-- Down para 000067_msp_visitas_compromisos.
--
-- Quita el índice y las siete columnas, en orden inverso al up.
--
-- NOTA DE DESPLIEGUE: en producción este down NO se corre (spec §11 paso 4:
-- no se borran columnas). Borrar las columnas pierde las promesas y citas ya
-- recibidas, y el binario que las escribe falla con "column unknown" en cada
-- visita: primero se revierte el binario y, si acaso, después las columnas.
-- Existe para dev y para bases desechables (simetría con el up).

DROP INDEX IDX_MSP_VISITAS_ZONA_UPD;
COMMIT;

ALTER TABLE MSP_VISITAS DROP CREATED_BY;
ALTER TABLE MSP_VISITAS DROP UPDATED_AT;
ALTER TABLE MSP_VISITAS DROP CITA_HORA;
ALTER TABLE MSP_VISITAS DROP CITA_FECHA;
ALTER TABLE MSP_VISITAS DROP PROMESA_MONTO_CENTAVOS;
ALTER TABLE MSP_VISITAS DROP PROMESA_FECHA;
ALTER TABLE MSP_VISITAS DROP PROMESA_VENTA_ID;
COMMIT;

DELETE FROM MSP_MIGRATIONS WHERE ID = 67;
COMMIT;
