-- Q4c (spec §10): claves de las fotos de visitas, una por línea, para compararlas
-- contra el disco (visitas-p1-prod.bat lo hace con PowerShell). SOLO LECTURA.
-- Sin encabezados para que la salida sea la lista cruda de claves.
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SET HEADING OFF;
SELECT TRIM(STORAGE_KEY) FROM MSP_VISITAS_IMAGENES;
COMMIT;
