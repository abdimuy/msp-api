-- ============================================================================
-- Migración 000074: MSP_GA_EVENTO.MOTIVO — motivo de "No se pudo entregar"
-- ============================================================================
--
-- Por qué:
--   El diseño de garantías (2026-12) agrega la pantalla "No se pudo entregar":
--   el cobrador elige un motivo del catálogo (no_habia_nadie,
--   no_lo_quiso_recibir, direccion_no_encontrada, otro) y deja una nota
--   opcional. El folio sigue en listo_entrega; sólo se registra un evento
--   entrega_fallida. La nota viaja en DESCRIPCION; el motivo necesita su
--   propia columna para poder contarse y filtrarse sin interpretar texto.
--
-- Qué agrega:
--   MOTIVO VARCHAR(28) ASCII, nullable. Sólo lo llena el evento
--   entrega_fallida; el resto de los eventos lo deja en NULL.
--
-- Estructural sólo (CLAUDE.md regla #1): sin DEFAULT, sin CHECK, sin trigger.
-- Los valores válidos viven en Go (domain.MotivoNoEntrega).
--
-- Riesgo de aplicación: bajo. Columna nueva nullable; las filas existentes
-- quedan en NULL, que es lo correcto para ellas.
-- ============================================================================

ALTER TABLE MSP_GA_EVENTO ADD MOTIVO VARCHAR(28) CHARACTER SET ASCII;
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (74, '000074_add_motivo_a_msp_ga_evento', CURRENT_TIMESTAMP);
COMMIT;
