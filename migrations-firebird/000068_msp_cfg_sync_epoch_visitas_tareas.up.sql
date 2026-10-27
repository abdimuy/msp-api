-- ============================================================================
-- Migración 000068: generaciones de bajada propias de visitas y de tareas
-- ============================================================================
--
-- Spec visitas §5.4.5 y §6.2. Plan P2, Tarea 6 (el plan la llamaba 000067;
-- se corrió un número porque 000066 lo tomó feat/desempeno-pulido-2).
--
-- Dos filas globales (ZONA_CLIENTE_ID = 0) para los canales de bajada de
-- visitas y de tareas, con el mismo patrón que las semillas de 000055:
-- EPOCH = 0 es el estado nunca se forzó nada, UPDATED_AT es un literal
-- explícito (idéntico en todos los entornos) y MOTIVO explica el origen.
-- Las filas de pagos y de ventas NO se tocan.
--
-- Regla dura #1 de CLAUDE.md: solo INSERT con valores explícitos. Sin
-- DEFAULT, trigger, CHECK, procedimiento ni generador.
-- ============================================================================

INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT)
VALUES ('visitas', 0, 0, 'semilla inicial de la migracion 000068', CAST('2026-10-18 00:00:00' AS TIMESTAMP));

INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT)
VALUES ('tareas', 0, 0, 'semilla inicial de la migracion 000068', CAST('2026-10-18 00:00:00' AS TIMESTAMP));
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (68, '000068_msp_cfg_sync_epoch_visitas_tareas', CURRENT_TIMESTAMP);
COMMIT;
