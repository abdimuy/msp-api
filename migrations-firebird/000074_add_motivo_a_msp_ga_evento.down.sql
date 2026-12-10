-- ============================================================================
-- Rollback de la migración 000074: MSP_GA_EVENTO.MOTIVO
-- ============================================================================
-- Destructivo: se pierde el motivo de cada entrega fallida (la nota queda en
-- DESCRIPCION). OJO con el binario: si el código que escribe MOTIVO sigue
-- vivo, todo INSERT de evento fallará con "column unknown". Primero se
-- revierte el binario, después la columna.
-- ============================================================================

ALTER TABLE MSP_GA_EVENTO DROP MOTIVO;
COMMIT;

DELETE FROM MSP_MIGRATIONS WHERE ID = 74;
COMMIT;
