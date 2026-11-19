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

COMMIT;
