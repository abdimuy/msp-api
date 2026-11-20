-- Ventas de Archivo (MSP_LOCAL_SALE*): SOLO LECTURA. Lo corre el dueño en el
-- servidor de producción con archivo-fotos-prod.bat; no escribe nada.
--
-- Qué mide (pendientes de producción del plan "Archivo de ventas", Task 15):
--   1. Filas de MSP_LOCAL_SALE y la fecha de venta más reciente.
--   2. Filas de MSP_LOCAL_SALE_IMAGES.
--   3. Inventario de columnas de las 5 tablas, con su juego de caracteres
--      (dev midió charset 0 = NONE en todo el texto y SIN MONTO_CONTADO; aquí
--      se ve si producción es igual).
--   4. La lista de IMG_PATH, que lee verificar-fotos-archivo.ps1 para comparar
--      contra la carpeta ARCHIVO_FOTOS_DIR.
--   5. Formato de los ids: LOCAL_SALE_ID no mayuscula e ID de imagen raro.
--
-- Trampas de isql respetadas: sin conversiones de tipo que puedan truncar y
-- matar la sentencia, sin CTE, sin ORDER BY por posición sobre expresiones, y
-- un COMMIT al final para no dejar la transacción abierta.
-- Formato: SET LIST ON, una columna por línea ("NOMBRE   valor").
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SET LIST ON;

SELECT COUNT(*) AS FILAS_VENTAS, MAX(FECHA_VENTA) AS ULTIMA_FECHA_VENTA
FROM MSP_LOCAL_SALE;

SELECT COUNT(*) AS FILAS_IMAGENES
FROM MSP_LOCAL_SALE_IMAGES;

SELECT TRIM(rf.RDB$RELATION_NAME) AS TABLA,
       TRIM(rf.RDB$FIELD_NAME) AS COLUMNA,
       f.RDB$FIELD_TYPE AS TIPO,
       f.RDB$FIELD_LENGTH AS LARGO,
       f.RDB$CHARACTER_SET_ID AS CHARSET_ID,
       rf.RDB$NULL_FLAG AS NO_NULO
FROM RDB$RELATION_FIELDS rf
JOIN RDB$FIELDS f ON f.RDB$FIELD_NAME = rf.RDB$FIELD_SOURCE
WHERE rf.RDB$RELATION_NAME STARTING WITH 'MSP_LOCAL_SALE'
ORDER BY rf.RDB$RELATION_NAME, rf.RDB$FIELD_POSITION;

SELECT IMG_PATH
FROM MSP_LOCAL_SALE_IMAGES
ORDER BY IMG_PATH;

-- Formato de ids (E-VEN-018). El API busca con LOCAL_SALE_ID en MAYUSCULAS y
-- con el ID de imagen tal cual llega; si producción difiere, las fotos darian
-- 404 y las ventas no se encontrarian.
-- Muestras de LOCAL_SALE_ID (esperado: UUID en mayusculas, 36 caracteres).
SELECT FIRST 5 LOCAL_SALE_ID FROM MSP_LOCAL_SALE;

-- Cuantos LOCAL_SALE_ID NO estan en mayusculas (esperado: 0).
SELECT COUNT(*) AS VENTAS_ID_NO_MAYUSCULAS
FROM MSP_LOCAL_SALE
WHERE LOCAL_SALE_ID <> UPPER(LOCAL_SALE_ID);

-- Muestras de ID de imagen (esperado: UUID de 36 caracteres hex y guiones).
SELECT FIRST 5 ID, LOCAL_SALE_ID FROM MSP_LOCAL_SALE_IMAGES;

-- Cuantos ID de imagen NO tienen esa forma (esperado: 0).
SELECT COUNT(*) AS IMAGENES_ID_FORMATO_RARO
FROM MSP_LOCAL_SALE_IMAGES
WHERE ID NOT SIMILAR TO '[0-9a-fA-F-]{36}';

COMMIT;
