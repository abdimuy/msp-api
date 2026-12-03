-- ============================================================================
-- Rollback de la migración 000073: MSP_GA_EVENTO.ORDEN_EVENTO
-- ============================================================================
-- Orden inverso al up: primero el índice único (su expresión depende de la
-- columna), después la columna. Se pierde el orden de los eventos escritos desde la 000073; la
-- línea de tiempo vuelve a depender de las marcas de tiempo.
--
-- OJO con el binario: el código que escribe ORDEN_EVENTO falla con "column
-- unknown" sin la columna. Primero se revierte el binario, después esto.
-- ============================================================================

DROP INDEX UQ_MSP_GA_EVENTO_ORDEN;
COMMIT;

ALTER TABLE MSP_GA_EVENTO DROP ORDEN_EVENTO;
COMMIT;

DELETE FROM MSP_MIGRATIONS WHERE ID = 73;
COMMIT;
