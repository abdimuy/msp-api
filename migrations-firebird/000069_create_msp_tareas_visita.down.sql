-- Down para 000069_create_msp_tareas_visita.
--
-- Quita la tabla (y con ella sus índices, PK y FK) y su registro. Nada más.

DROP TABLE MSP_TAREAS_VISITA;
COMMIT;

DELETE FROM MSP_MIGRATIONS WHERE ID = 69;
COMMIT;
