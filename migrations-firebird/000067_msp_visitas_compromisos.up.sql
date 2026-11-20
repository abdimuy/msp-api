-- ============================================================================
-- Migración 000067: MSP_VISITAS — compromiso (promesa y cita), cursor y autor
-- ============================================================================
--
-- Spec visitas, compromisos y avisos §5.1 (documento 2). Plan P2, Tarea 6.
-- El plan la llamaba 000066; ese número lo tomó feat/desempeno-pulido-2
-- (000066_create_msp_cfg_desempeno_zonas_excluidas), así que va en 000067.
--
-- Por qué:
--   La promesa de pago y la cita viajan con la visita como HECHOS de la
--   visita (contrato de visitas 3). Su estado (vigente, cumplida, incumplida,
--   reemplazada) se DERIVA en Go y en Kotlin con una sola regla y nunca se
--   guarda: no tiene columna (I9).
--
-- Columnas, todas ADD nullable (cambio de metadatos, no reescribe filas;
-- precedente 000061):
--   PROMESA_VENTA_ID        INTEGER   DOCTO_CC_ACR_ID de la venta prometida.
--   PROMESA_FECHA           DATE      fecha CIVIL del negocio, sin zona.
--   PROMESA_MONTO_CENTAVOS  BIGINT    centavos enteros, nunca flotante.
--   CITA_FECHA              DATE      fecha civil.
--   CITA_HORA               CHAR(5)   HH:MM civil, ASCII, validada en Go.
--   UPDATED_AT              TIMESTAMP cursor del canal de bajada por zona.
--   CREATED_BY              CHAR(36)  usuario autenticado que subió la visita.
--
-- DATE y no CHAR(10) para las dos fechas civiles: E-VIS-014
-- (docs/evidencia/visitas.md, medido en dev el 2026-10-18). Condición que se
-- lleva el repositorio: ligar texto YYYY-MM-DD o un time.Time con los campos
-- civiles, y nunca pasar una fecha civil por ToWallClock ni ScanUTCTime.
--
-- UPDATED_AT lo pone Go en cada INSERT y en cada relleno desde el teléfono
-- (spec §5.2.5), estampado DENTRO de la transacción (spec §5.4.4-2) y ligado
-- con firebird.ToWallClock. Queda NULL en las filas viejas hasta el relleno
-- en tandas (scripts/visitas-relleno-updated-at.sh, spec §5.1.2), que lo pone
-- desde el SQL (UPDATED_AT = FECHA), no desde Go. Una fila con NULL no la
-- entrega el canal de bajada (predicado de spec §5.4.2).
--
-- Índice IDX_MSP_VISITAS_ZONA_UPD (ZONA_CLIENTE_ID, UPDATED_AT, ID): el
-- cursor par del canal de bajada ordena por (UPDATED_AT, ID) dentro de una
-- zona. Los índices por venta prometida y por importe NO se crean aquí: solo
-- si el PLAN medido de la agenda los pide, en migración aparte.
--
-- Regla dura #1 de CLAUDE.md, sin lógica en la base: sin DEFAULT, sin
-- trigger, sin CHECK, sin procedimiento, sin generador. El CURRENT_TIMESTAMP
-- del registro en MSP_MIGRATIONS es la convención de infraestructura del
-- directorio, no un dato de negocio.
-- Prueba de forma: internal/visitas/infra/visitasfb/migracion_000067_test.go
-- (E-VIS-039).
-- ============================================================================

ALTER TABLE MSP_VISITAS ADD PROMESA_VENTA_ID INTEGER;
ALTER TABLE MSP_VISITAS ADD PROMESA_FECHA DATE;
ALTER TABLE MSP_VISITAS ADD PROMESA_MONTO_CENTAVOS BIGINT;
ALTER TABLE MSP_VISITAS ADD CITA_FECHA DATE;
ALTER TABLE MSP_VISITAS ADD CITA_HORA CHAR(5) CHARACTER SET ASCII;
ALTER TABLE MSP_VISITAS ADD UPDATED_AT TIMESTAMP;
ALTER TABLE MSP_VISITAS ADD CREATED_BY CHAR(36) CHARACTER SET ASCII;
COMMIT;

CREATE INDEX IDX_MSP_VISITAS_ZONA_UPD ON MSP_VISITAS (ZONA_CLIENTE_ID, UPDATED_AT, ID);
COMMIT;

SET STATISTICS INDEX IDX_MSP_VISITAS_ZONA_UPD;
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (67, '000067_msp_visitas_compromisos', CURRENT_TIMESTAMP);
COMMIT;
