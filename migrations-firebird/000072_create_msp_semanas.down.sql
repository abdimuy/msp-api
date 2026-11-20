-- Orden inverso de dependencias: primero el FK circular del calendario hacia
-- las semanas, luego la bitácora y las semanas (que apuntan al calendario) y
-- al final el calendario.
ALTER TABLE MSP_SEMANAS_CALENDARIO DROP CONSTRAINT FK_MSP_SEM_CAL_VIGENTE;
COMMIT;

DROP TABLE MSP_SEMANAS_BITACORA;
COMMIT;

DROP TABLE MSP_SEMANAS_COBRO;
COMMIT;

DROP TABLE MSP_SEMANAS_CALENDARIO;
COMMIT;

DELETE FROM MSP_MIGRATIONS WHERE ID = 72;
COMMIT;
