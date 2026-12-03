-- ============================================================================
-- Migración 000073: MSP_GA_EVENTO.ORDEN_EVENTO — orden de la línea de tiempo
-- ============================================================================
--
-- Por qué:
--   La línea de tiempo de un folio se ordenaba por DEVICE_CREATED_AT,
--   CREATED_AT y, para desempatar, RDB$DB_KEY. RDB$DB_KEY es la dirección
--   física de la fila, no una secuencia: un backup/restore, un sweep o una
--   página reutilizada la cambian, así que el desempate no era confiable.
--   Varios eventos de un mismo comando comparten las dos marcas de tiempo, y
--   ahí sólo decidía la dirección física.
--
-- Qué agrega:
--   ORDEN_EVENTO INTEGER, el número del evento dentro de su garantía (1, 2,
--   3, ...). Lo asigna Go en el repositorio (garfb): al crear el folio, desde
--   1; al guardar eventos nuevos, después del MAX(ORDEN_EVENTO) del folio,
--   leído con la fila de la garantía ya bloqueada (WITH LOCK y el UPDATE de
--   Guardar), de modo que dos comandos sobre el mismo folio no pueden leer el
--   mismo máximo.
--
-- Nullable y sin DEFAULT, a propósito:
--   - **Nullable** porque las filas anteriores a esta migración no tienen un
--     orden que se pueda reconstruir con certeza (el único rastro era
--     RDB$DB_KEY). Se quedan en NULL; la consulta las pone primero (NULLS
--     FIRST) y las desempata por DEVICE_CREATED_AT, CREATED_AT e ID.
--   - **Sin DEFAULT, sin trigger, sin secuencia** por la regla dura #1 de
--     CLAUDE.md: el número lo calcula Go y viaja como parámetro.
--
-- UQ_MSP_GA_EVENTO_ORDEN, índice único por expresión y no CONSTRAINT UNIQUE:
--   Defensa en profundidad: si dos escrituras llegaran a calcular el mismo
--   número para el mismo folio, la segunda falla en vez de dejar un empate.
--
--   No es `UNIQUE (GARANTIA_ID, ORDEN_EVENTO)` porque se midió (dev, Firebird
--   4.0.2, 2026-12-03) que Firebird considera duplicadas dos filas con la
--   misma GARANTIA_ID y ORDEN_EVENTO NULL: el constraint rechazaba la segunda
--   fila vieja de un folio, y el ALTER fallaría en cualquier base que ya
--   tuviera dos eventos de un mismo folio. Los índices parciales (WHERE ... IS
--   NOT NULL) son de Firebird 5 y dev corre 4.0.2.
--
--   La expresión vale GARANTIA_ID || '#' || ORDEN_EVENTO para una fila
--   numerada y el propio ID (la PK) para una fila vieja: el par folio/número
--   no se repite y las filas viejas nunca chocan entre sí ni con las
--   numeradas (un UUID no contiene '#'). Es estructura, no lógica: no calcula
--   ni rellena nada, sólo rechaza el duplicado.
--
-- Riesgo de aplicación: bajo. Columna nueva nullable y un índice único que
-- las filas existentes (todas con ORDEN_EVENTO NULL, la expresión vale su ID)
-- cumplen por construcción. En dev MSP_GA_EVENTO tenía 0 filas el
-- 2026-12-03.
-- ============================================================================

ALTER TABLE MSP_GA_EVENTO ADD ORDEN_EVENTO INTEGER;
COMMIT;

CREATE UNIQUE INDEX UQ_MSP_GA_EVENTO_ORDEN ON MSP_GA_EVENTO
  COMPUTED BY (COALESCE(GARANTIA_ID || '#' || ORDEN_EVENTO, ID));
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (73, '000073_add_orden_evento_a_msp_ga_evento', CURRENT_TIMESTAMP);
COMMIT;
