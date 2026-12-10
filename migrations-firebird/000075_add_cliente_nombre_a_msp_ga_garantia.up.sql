-- ============================================================================
-- Migración 000075: MSP_GA_GARANTIA.CLIENTE_NOMBRE — nombre del cliente
-- ============================================================================
--
-- Por qué:
--   La bandeja del escritorio muestra el cliente de cada folio y busca por su
--   nombre. Leerlo de Microsip por cada folio costaría una consulta por fila
--   y un cruce con otro módulo; el dueño decidió (2026-12-10) guardarlo en el
--   folio al abrirlo, igual que el domicilio: es la foto del cliente al abrir.
--
-- Qué agrega:
--   CLIENTE_NOMBRE VARCHAR(200) UTF8, nullable. Lo llena Go al abrir un folio
--   de cliente (recortado y en NFC). Queda NULL en los folios de piso y en los
--   abiertos antes de esta migración.
--
-- Estructural sólo (CLAUDE.md regla #1): sin DEFAULT, sin CHECK, sin trigger.
-- Sin índice: la búsqueda es por subcadena (CONTAINING con UNICODE_CI_AI) y
-- un índice no se usaría.
--
-- Riesgo de aplicación: bajo. Columna nueva nullable.
-- ============================================================================

ALTER TABLE MSP_GA_GARANTIA ADD CLIENTE_NOMBRE VARCHAR(200) CHARACTER SET UTF8;
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (75, '000075_add_cliente_nombre_a_msp_ga_garantia', CURRENT_TIMESTAMP);
COMMIT;
