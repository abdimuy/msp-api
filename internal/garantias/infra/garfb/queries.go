//nolint:misspell // DESCRIPCION is the actual Firebird column name.
package garfb

const insertarGarantiaSQL = `
INSERT INTO MSP_GA_GARANTIA (
	ID,
	FOLIO,
	ORIGEN,
	CLIENTE_ID,
	VENTA_ID,
	ESTADO_CUENTA,
	ESTADO,
	DESCRIPCION,
	VIGENCIA_HASTA,
	CALLE,
	NUMERO_EXTERIOR,
	COLONIA,
	LOCALIDAD,
	CIUDAD,
	CODIGO_POSTAL,
	GPS_LAT,
	GPS_LON,
	ABIERTO_POR,
	CERRADO_EN,
	CREATED_AT,
	UPDATED_AT,
	CLIENTE_NOMBRE
) VALUES (
	?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
)`

const actualizarGarantiaSQL = `
UPDATE MSP_GA_GARANTIA
SET
	ESTADO = ?,
	CERRADO_EN = ?,
	UPDATED_AT = ?
WHERE ID = ?`

const obtenerGarantiaSQL = `
SELECT
	ID,
	FOLIO,
	ORIGEN,
	CLIENTE_ID,
	VENTA_ID,
	ESTADO_CUENTA,
	ESTADO,
	DESCRIPCION,
	VIGENCIA_HASTA,
	CALLE,
	NUMERO_EXTERIOR,
	COLONIA,
	LOCALIDAD,
	CIUDAD,
	CODIGO_POSTAL,
	GPS_LAT,
	GPS_LON,
	ABIERTO_POR,
	CERRADO_EN,
	CREATED_AT,
	UPDATED_AT,
	CLIENTE_NOMBRE
FROM MSP_GA_GARANTIA
WHERE ID = ?`

const obtenerGarantiaPorFolioSQL = `
SELECT
	ID,
	FOLIO,
	ORIGEN,
	CLIENTE_ID,
	VENTA_ID,
	ESTADO_CUENTA,
	ESTADO,
	DESCRIPCION,
	VIGENCIA_HASTA,
	CALLE,
	NUMERO_EXTERIOR,
	COLONIA,
	LOCALIDAD,
	CIUDAD,
	CODIGO_POSTAL,
	GPS_LAT,
	GPS_LON,
	ABIERTO_POR,
	CERRADO_EN,
	CREATED_AT,
	UPDATED_AT,
	CLIENTE_NOMBRE
FROM MSP_GA_GARANTIA
WHERE FOLIO = ?`

const obtenerGarantiaParaActualizarSQL = `
SELECT
	ID,
	FOLIO,
	ORIGEN,
	CLIENTE_ID,
	VENTA_ID,
	ESTADO_CUENTA,
	ESTADO,
	DESCRIPCION,
	VIGENCIA_HASTA,
	CALLE,
	NUMERO_EXTERIOR,
	COLONIA,
	LOCALIDAD,
	CIUDAD,
	CODIGO_POSTAL,
	GPS_LAT,
	GPS_LON,
	ABIERTO_POR,
	CERRADO_EN,
	CREATED_AT,
	UPDATED_AT,
	CLIENTE_NOMBRE
FROM MSP_GA_GARANTIA
WHERE ID = ?
WITH LOCK`

const insertarArticuloSQL = `
INSERT INTO MSP_GA_ARTICULO (
	ID,
	GARANTIA_ID,
	ROL,
	ARTICULO_ID,
	CLAVE,
	DESCRIPCION,
	RUTA,
	ETAPA,
	UBICACION,
	DICTAMEN,
	DESENLACE,
	CERRADO_EN,
	CREATED_AT,
	UPDATED_AT,
	REEMPLAZA_A
) VALUES (
	?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
)`

const actualizarArticuloSQL = `
UPDATE MSP_GA_ARTICULO
SET
	RUTA = ?,
	ETAPA = ?,
	UBICACION = ?,
	DICTAMEN = ?,
	DESENLACE = ?,
	CERRADO_EN = ?,
	UPDATED_AT = ?
WHERE ID = ? AND GARANTIA_ID = ?`

const listarArticulosPorGarantiaSQL = `
SELECT
	ID,
	GARANTIA_ID,
	ROL,
	ARTICULO_ID,
	CLAVE,
	DESCRIPCION,
	RUTA,
	ETAPA,
	UBICACION,
	DICTAMEN,
	DESENLACE,
	CERRADO_EN,
	CREATED_AT,
	UPDATED_AT,
	REEMPLAZA_A
FROM MSP_GA_ARTICULO
WHERE GARANTIA_ID = ?
ORDER BY CREATED_AT, ID`

const insertarEventoSQL = `
INSERT INTO MSP_GA_EVENTO (
	ID,
	GARANTIA_ID,
	ARTICULO_REF,
	TIPO,
	DESCRIPCION,
	ETAPA_DESDE,
	ETAPA_HASTA,
	UBICACION_DESDE,
	UBICACION_HASTA,
	USUARIO,
	ROL_DECISOR,
	GPS_LAT,
	GPS_LON,
	CREATED_AT,
	DEVICE_CREATED_AT,
	CLAVE_IDEMPOTENCIA,
	HUELLA,
	DISTANCIA_ENTREGA_M,
	AUDITORIA_GPS,
	ORDEN_EVENTO,
	MOTIVO
) VALUES (
	?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
)`

// maxOrdenEventoSQL reads the last event number of one folio. Guardar runs it
// after the folio row is locked (ObtenerParaActualizar's WITH LOCK, and its own
// UPDATE of that row), so two commands on the same folio cannot read the same
// maximum. MAX over no numbered rows is NULL; Go turns that into 0.
const maxOrdenEventoSQL = `
SELECT MAX(ORDEN_EVENTO)
FROM MSP_GA_EVENTO
WHERE GARANTIA_ID = ?`

// listarEventosPorGarantiaSQL returns the folio timeline in the order the port
// promises: device time, then creation time, then the order the events were
// written. That last key is ORDEN_EVENTO, the per-folio number Go assigns when
// it writes them (migración 000073). It replaces RDB$DB_KEY, a physical
// address that a backup/restore or a sweep can change.
//
// Rows written before 000073 have ORDEN_EVENTO NULL. On a tie of both
// timestamps NULLS FIRST puts them before the numbered ones: numbering started
// with the migration, so a numbered event was written after every old one of
// its folio. Between two old rows the last key is ID: a random UUID, so it
// settles an exact tie arbitrarily, but always the same way — the most those
// rows can offer once the physical address is gone.
const listarEventosPorGarantiaSQL = `
SELECT
	ID,
	GARANTIA_ID,
	ARTICULO_REF,
	TIPO,
	DESCRIPCION,
	ETAPA_DESDE,
	ETAPA_HASTA,
	UBICACION_DESDE,
	UBICACION_HASTA,
	USUARIO,
	ROL_DECISOR,
	GPS_LAT,
	GPS_LON,
	CREATED_AT,
	DEVICE_CREATED_AT,
	CLAVE_IDEMPOTENCIA,
	HUELLA,
	DISTANCIA_ENTREGA_M,
	AUDITORIA_GPS,
	MOTIVO
FROM MSP_GA_EVENTO
WHERE GARANTIA_ID = ?
ORDER BY DEVICE_CREATED_AT, CREATED_AT, ORDEN_EVENTO NULLS FIRST, ID`

const obtenerEventoPorClaveIdempotenciaSQL = `
SELECT
	ID,
	GARANTIA_ID,
	ARTICULO_REF,
	TIPO,
	DESCRIPCION,
	ETAPA_DESDE,
	ETAPA_HASTA,
	UBICACION_DESDE,
	UBICACION_HASTA,
	USUARIO,
	ROL_DECISOR,
	GPS_LAT,
	GPS_LON,
	CREATED_AT,
	DEVICE_CREATED_AT,
	CLAVE_IDEMPOTENCIA,
	HUELLA,
	DISTANCIA_ENTREGA_M,
	AUDITORIA_GPS,
	MOTIVO
FROM MSP_GA_EVENTO
WHERE CLAVE_IDEMPOTENCIA = ?`

const listarGarantiasBaseSQL = `
SELECT
	g.ID,
	g.FOLIO,
	g.ORIGEN,
	g.CLIENTE_ID,
	g.VENTA_ID,
	g.ESTADO_CUENTA,
	g.ESTADO,
	g.DESCRIPCION,
	g.VIGENCIA_HASTA,
	g.CALLE,
	g.NUMERO_EXTERIOR,
	g.COLONIA,
	g.LOCALIDAD,
	g.CIUDAD,
	g.CODIGO_POSTAL,
	g.GPS_LAT,
	g.GPS_LON,
	g.ABIERTO_POR,
	g.CERRADO_EN,
	g.CREATED_AT,
	g.UPDATED_AT,
	g.CLIENTE_NOMBRE
FROM MSP_GA_GARANTIA g`

const listarArticulosPorGarantiasBaseSQL = `
SELECT
	ID,
	GARANTIA_ID,
	ROL,
	ARTICULO_ID,
	CLAVE,
	DESCRIPCION,
	RUTA,
	ETAPA,
	UBICACION,
	DICTAMEN,
	DESENLACE,
	CERRADO_EN,
	CREATED_AT,
	UPDATED_AT,
	REEMPLAZA_A
FROM MSP_GA_ARTICULO`

const insertarImagenSQL = `
INSERT INTO MSP_GA_IMAGEN (
	ID,
	EVENTO_ID,
	TIPO,
	RUTA,
	DESCRIPCION,
	SUBIDA_POR,
	HUELLA,
	CREATED_AT
) VALUES (
	?, ?, ?, ?, ?, ?, ?, ?
)`

const obtenerImagenPorIDSQL = `
SELECT
	ID,
	EVENTO_ID,
	TIPO,
	RUTA,
	DESCRIPCION,
	SUBIDA_POR,
	HUELLA,
	CREATED_AT
FROM MSP_GA_IMAGEN
WHERE ID = ?`

const listarImagenesPorEventoSQL = `
SELECT
	ID,
	EVENTO_ID,
	TIPO,
	RUTA,
	DESCRIPCION,
	SUBIDA_POR,
	HUELLA,
	CREATED_AT
FROM MSP_GA_IMAGEN
WHERE EVENTO_ID = ?
ORDER BY CREATED_AT, ID`

const listarImagenesPorEventosBaseSQL = `
SELECT
	ID,
	EVENTO_ID,
	TIPO,
	RUTA,
	DESCRIPCION,
	SUBIDA_POR,
	HUELLA,
	CREATED_AT
FROM MSP_GA_IMAGEN
WHERE EVENTO_ID IN (%s)
ORDER BY EVENTO_ID, CREATED_AT, ID`

// listarEventosPorGarantiasBaseSQL is the event projection of
// listarEventosPorGarantiaSQL without its WHERE/ORDER BY, for the batch read
// of the bandeja (BandejaRepo.EventosDeFolios).
const listarEventosPorGarantiasBaseSQL = `
SELECT
	ID,
	GARANTIA_ID,
	ARTICULO_REF,
	TIPO,
	DESCRIPCION,
	ETAPA_DESDE,
	ETAPA_HASTA,
	UBICACION_DESDE,
	UBICACION_HASTA,
	USUARIO,
	ROL_DECISOR,
	GPS_LAT,
	GPS_LON,
	CREATED_AT,
	DEVICE_CREATED_AT,
	CLAVE_IDEMPOTENCIA,
	HUELLA,
	DISTANCIA_ENTREGA_M,
	AUDITORIA_GPS,
	MOTIVO
FROM MSP_GA_EVENTO`
