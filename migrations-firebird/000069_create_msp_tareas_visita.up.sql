-- ============================================================================
-- Migración 000069: MSP_TAREAS_VISITA — tarea de oficina "visitar esta venta"
-- ============================================================================
--
-- Spec visitas, compromisos y avisos §6.1 (documento 2). Plan P3, Tarea 2.
-- El plan la llamaba 000068; ese número (y el 000067) los tomó P2, así que va
-- en 000069.
--
-- Tabla greenfield: CLAUDE.md §1 SIN excepciones.
--   ID          lo genera el escritorio al abrir el formulario (UUID), para
--               que un doble clic o un reintento sea idempotente.
--   CREATED_AT, UPDATED_AT, CANCELADA_AT  los pone Go (firebird.ToWallClock);
--               UPDATED_AT se estampa DENTRO de la transacción (spec §5.4.4).
--   CREATED_BY, UPDATED_BY, CANCELADA_BY  usuario autenticado, desde Go.
--   ZONA_CLIENTE_ID  zona de la venta AL ASIGNAR (DA-9, hecho inmutable).
--   REEMPLAZA_A editar = cancelar + asignar otra; deja el rastro.
--
-- El ESTADO no tiene columna: se deriva (cancelada / atendida / no_atendida /
-- pendiente, spec §6.3, DerivarEstadoTarea en Go y en Kotlin).
--
-- FECHA es DATE y no CHAR(10): la misma decisión que PROMESA_FECHA y
-- CITA_FECHA (E-VIS-014, medido en dev el 2026-10-18). El repositorio liga
-- texto YYYY-MM-DD o un time.Time con los campos civiles, y nunca pasa una
-- fecha civil por ToWallClock ni ScanUTCTime.
--
-- Índices: (ZONA_CLIENTE_ID, UPDATED_AT, ID) para el cursor par del canal de
-- bajada de tareas; (VENTA_ID) para listar y derivar por venta.
--
-- Sin DEFAULT, trigger, CHECK, procedimiento ni generador. El
-- CURRENT_TIMESTAMP del registro en MSP_MIGRATIONS es la convención de
-- infraestructura del directorio, no un dato de negocio.
-- Prueba de forma: internal/visitas/infra/visitasfb/migracion_000069_test.go
-- (E-VIS-090).
-- ============================================================================

CREATE TABLE MSP_TAREAS_VISITA (
  ID               CHAR(36)      CHARACTER SET ASCII  NOT NULL,
  VENTA_ID         INTEGER                            NOT NULL,
  CLIENTE_ID       INTEGER                            NOT NULL,
  ZONA_CLIENTE_ID  INTEGER                            NOT NULL,
  FECHA            DATE                               NOT NULL,
  HORA             CHAR(5)       CHARACTER SET ASCII,
  NOTA             VARCHAR(500)  CHARACTER SET UTF8,
  REEMPLAZA_A      CHAR(36)      CHARACTER SET ASCII,
  CREATED_AT       TIMESTAMP                          NOT NULL,
  CREATED_BY       CHAR(36)      CHARACTER SET ASCII  NOT NULL,
  UPDATED_AT       TIMESTAMP                          NOT NULL,
  UPDATED_BY       CHAR(36)      CHARACTER SET ASCII  NOT NULL,
  CANCELADA_AT     TIMESTAMP,
  CANCELADA_BY     CHAR(36)      CHARACTER SET ASCII,
  CONSTRAINT PK_MSP_TAREAS_VISITA PRIMARY KEY (ID),
  CONSTRAINT FK_MSP_TAREAS_VISITA_REEMPLAZA FOREIGN KEY (REEMPLAZA_A) REFERENCES MSP_TAREAS_VISITA (ID)
);
COMMIT;

CREATE INDEX IDX_MSP_TAREAS_ZONA_UPD ON MSP_TAREAS_VISITA (ZONA_CLIENTE_ID, UPDATED_AT, ID);
CREATE INDEX IDX_MSP_TAREAS_VENTA ON MSP_TAREAS_VISITA (VENTA_ID);
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (69, '000069_create_msp_tareas_visita', CURRENT_TIMESTAMP);
COMMIT;
