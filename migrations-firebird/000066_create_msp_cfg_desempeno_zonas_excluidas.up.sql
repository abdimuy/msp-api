-- 000066_create_msp_cfg_desempeno_zonas_excluidas
--
-- Zonas que no aparecen en "Desempeño de cobradores" (D20, DA-1 del spec
-- docs/superpowers/specs/2026-10-15-desempeno-pulido-2-design.md): hoy sólo
-- MAYOREO (23301), que no cobra por parcialidad. La administra el área de
-- Configuración (internal/config). Sólo estructura (CLAUDE.md §1): CREATED_AT
-- y CREATED_BY (MSP_USUARIOS.ID del administrador) los pone Go.
CREATE TABLE MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS (
  ZONA_ID    INTEGER                      NOT NULL,
  CREATED_AT TIMESTAMP                    NOT NULL,
  CREATED_BY CHAR(36) CHARACTER SET ASCII NOT NULL,
  CONSTRAINT PK_MSP_CFG_DESEMPENO_ZONAS_EXCL PRIMARY KEY (ZONA_ID),
  CONSTRAINT FK_MSP_CFG_DESEMP_ZONAS_EXCL_USR
    FOREIGN KEY (CREATED_BY) REFERENCES MSP_USUARIOS (ID)
);
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES (66, '000066_create_msp_cfg_desempeno_zonas_excluidas', CURRENT_TIMESTAMP);
COMMIT;
