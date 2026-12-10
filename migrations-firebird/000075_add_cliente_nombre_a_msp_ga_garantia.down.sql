-- ============================================================================
-- Rollback de la migración 000075: MSP_GA_GARANTIA.CLIENTE_NOMBRE
-- ============================================================================
-- Destructivo: se pierde el nombre guardado en los folios (el CLIENTE_ID se
-- conserva). Primero se revierte el binario, después la columna.
-- ============================================================================

ALTER TABLE MSP_GA_GARANTIA DROP CLIENTE_NOMBRE;
COMMIT;

DELETE FROM MSP_MIGRATIONS WHERE ID = 75;
COMMIT;
