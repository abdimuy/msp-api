//nolint:misspell // Spanish domain vocabulary by project convention.
package clientesfb

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/abdimuy/msp-api/internal/clientes"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// VentasConArticulosReader implements clientes.VentasConArticulosReader over
// Microsip. Read only; one read transaction for a consistent snapshot.
type VentasConArticulosReader struct {
	pool *firebird.Pool
}

var _ clientes.VentasConArticulosReader = (*VentasConArticulosReader)(nil)

// NewVentasConArticulosReader builds the reader.
func NewVentasConArticulosReader(pool *firebird.Pool) *VentasConArticulosReader {
	return &VentasConArticulosReader{pool: pool}
}

// queryClienteDomicilio reads the client name, its main address and its GPS.
// DIRS_CLIENTES text columns are CHARACTER SET NONE (scanned with Win1252,
// selected bare, see the package doc in queries.go); CLIENTES.NOMBRE and
// CIUDADES.NOMBRE are ISO8859_1.
const queryClienteDomicilio = `
SELECT
	c.NOMBRE,
	d.NOMBRE_CALLE,
	d.NUM_EXTERIOR,
	d.COLONIA,
	d.POBLACION,
	d.CODIGO_POSTAL,
	ci.NOMBRE,
	lc.U_LATITUD,
	lc.U_LONGITUD
FROM CLIENTES c
LEFT JOIN DIRS_CLIENTES d    ON d.CLIENTE_ID = c.CLIENTE_ID AND d.ES_DIR_PPAL = 'S'
LEFT JOIN CIUDADES ci        ON ci.CIUDAD_ID = d.CIUDAD_ID
LEFT JOIN LIBRES_CLIENTES lc ON lc.CLIENTE_ID = c.CLIENTE_ID
WHERE c.CLIENTE_ID = ?
ROWS 1`

// queryArticulosVendidosBase reads the lines of several sales. Same ROL rule as
// queryProductos (N and J, never the zero-price kit components C). The clave
// is the first one of the article, like the ventas writer resolves it.
const queryArticulosVendidosBase = `
SELECT
	det.DOCTO_PV_ID,
	det.ARTICULO_ID,
	a.NOMBRE,
	(SELECT FIRST 1 ca.CLAVE_ARTICULO FROM CLAVES_ARTICULOS ca
	  WHERE ca.ARTICULO_ID = det.ARTICULO_ID ORDER BY ca.CLAVE_ARTICULO_ID),
	det.UNIDADES
FROM DOCTOS_PV_DET det
JOIN ARTICULOS a ON a.ARTICULO_ID = det.ARTICULO_ID
WHERE det.ROL IN ('N', 'J')
  AND det.DOCTO_PV_ID IN (`

// filtroVentas narrows the sales read: by DOCTO_PV_ID, by folio, or neither.
type filtroVentas struct {
	doctoPVID *int
	folio     string // already trimmed and upper-case; blank means "no filter"
}

// ClienteConVentas implements the contract.
func (r *VentasConArticulosReader) ClienteConVentas(
	ctx context.Context,
	clienteID int,
	doctoPVID *int,
	limite int,
) (clientes.ClienteConVentasContrato, bool, error) {
	return r.leer(ctx, clienteID, filtroVentas{doctoPVID: doctoPVID}, limite, true)
}

// ClienteConVentaPorFolio implements the contract. The folio is compared
// ignoring case and the padding of the CHAR column, among every sale of the
// client; a blank folio reads no sales.
func (r *VentasConArticulosReader) ClienteConVentaPorFolio(
	ctx context.Context,
	clienteID int,
	folio string,
) (clientes.ClienteConVentasContrato, bool, error) {
	folio = strings.ToUpper(strings.TrimSpace(folio))
	return r.leer(ctx, clienteID, filtroVentas{folio: folio}, 1, folio != "")
}

func (r *VentasConArticulosReader) leer(
	ctx context.Context,
	clienteID int,
	filtro filtroVentas,
	limite int,
	conVentas bool,
) (clientes.ClienteConVentasContrato, bool, error) {
	out := clientes.ClienteConVentasContrato{ClienteID: clienteID}
	encontrado := false
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		var err error
		out.Nombre, out.Domicilio, encontrado, err = leerClienteDomicilio(ctx, q, clienteID)
		if err != nil || !encontrado {
			return err
		}
		if !conVentas {
			out.Ventas = []clientes.VentaConArticulosContrato{}
			return nil
		}
		out.Ventas, err = leerVentasConArticulos(ctx, q, clienteID, filtro, limite)
		return err
	})
	if err != nil {
		return clientes.ClienteConVentasContrato{}, false, err
	}
	return out, encontrado, nil
}

func leerClienteDomicilio(ctx context.Context, q firebird.Querier, clienteID int) (string, clientes.DomicilioContrato, bool, error) {
	var (
		nombre   string
		ciudad   sql.NullString
		lat, lng sql.NullString
	)
	// DIRS_CLIENTES.NOMBRE_CALLE, DIRS_CLIENTES.NUM_EXTERIOR,
	// DIRS_CLIENTES.COLONIA, DIRS_CLIENTES.POBLACION y
	// DIRS_CLIENTES.CODIGO_POSTAL son CHARACTER SET NONE (RDB$FIELDS, dev,
	// 2026-12-10): Firebird entrega los bytes de Windows-1252 sin traducir.
	var calle, numero, colonia, poblacion, cp firebird.Win1252
	err := q.QueryRowContext(ctx, queryClienteDomicilio, clienteID).
		Scan(&nombre, &calle, &numero, &colonia, &poblacion, &cp, &ciudad, &lat, &lng)
	if errors.Is(err, sql.ErrNoRows) {
		return "", clientes.DomicilioContrato{}, false, nil
	}
	if err != nil {
		return "", clientes.DomicilioContrato{}, false, firebird.MapError(err)
	}
	d := clientes.DomicilioContrato{
		Calle:          strings.TrimSpace(string(calle)),
		NumeroExterior: strings.TrimSpace(string(numero)),
		Colonia:        strings.TrimSpace(string(colonia)),
		Poblacion:      strings.TrimSpace(string(poblacion)),
		Ciudad:         strings.TrimSpace(ciudad.String),
		CodigoPostal:   strings.TrimSpace(string(cp)),
	}
	if u := parseUbicacion(lat, lng); u.Disponible {
		la, lo := u.Lat, u.Lng
		d.Lat, d.Lng = &la, &lo
	}
	return strings.TrimSpace(nombre), d, true, nil
}

func leerVentasConArticulos(
	ctx context.Context,
	q firebird.Querier,
	clienteID int,
	filtro filtroVentas,
	limite int,
) ([]clientes.VentaConArticulosContrato, error) {
	query := queryListarVentasBase
	args := []any{limite, clienteID}
	if filtro.doctoPVID != nil {
		query += " AND pv.DOCTO_PV_ID = ?"
		args = append(args, *filtro.doctoPVID)
	}
	if filtro.folio != "" {
		query += " AND UPPER(pv.FOLIO) = ?"
		args = append(args, filtro.folio)
	}
	query += " ORDER BY pv.FECHA DESC, pv.DOCTO_PV_ID DESC"

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()

	ventas := make([]clientes.VentaConArticulosContrato, 0)
	indice := map[int]int{}
	for rows.Next() {
		var raw ventaClienteRowRaw
		if err := raw.scanFrom(rows); err != nil {
			return nil, firebird.MapError(err)
		}
		v, err := raw.assemble()
		if err != nil {
			return nil, err
		}
		indice[v.DoctoPVID()] = len(ventas)
		ventas = append(ventas, clientes.VentaConArticulosContrato{
			DoctoPVID: v.DoctoPVID(),
			Folio:     strings.TrimSpace(v.Folio()),
			Fecha:     v.Fecha(),
			Total:     v.Total(),
			Saldo:     v.SaldoVenta(),
			Articulos: []clientes.ArticuloVendidoContrato{},
		})
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	if len(ventas) == 0 {
		return ventas, nil
	}
	if err := leerArticulosVendidos(ctx, q, ventas, indice); err != nil {
		return nil, err
	}
	return ventas, nil
}

func leerArticulosVendidos(
	ctx context.Context,
	q firebird.Querier,
	ventas []clientes.VentaConArticulosContrato,
	indice map[int]int,
) error {
	args := make([]any, 0, len(ventas))
	for _, v := range ventas {
		args = append(args, v.DoctoPVID)
	}
	query := queryArticulosVendidosBase +
		strings.TrimSuffix(strings.Repeat("?,", len(args)), ",") +
		")\nORDER BY det.DOCTO_PV_ID, det.POSICION"

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			doctoPVID, articuloID int
			nombre                string
			clave                 sql.NullString
			unidadesRaw           any
		)
		if err := rows.Scan(&doctoPVID, &articuloID, &nombre, &clave, &unidadesRaw); err != nil {
			return firebird.MapError(err)
		}
		unidades, err := firebird.ScanDecimal(unidadesRaw, 5)
		if err != nil {
			return err
		}
		i := indice[doctoPVID]
		ventas[i].Articulos = append(ventas[i].Articulos, clientes.ArticuloVendidoContrato{
			ArticuloID: articuloID,
			Clave:      strings.TrimSpace(clave.String),
			Nombre:     strings.TrimSpace(nombre),
			Unidades:   unidades,
		})
	}
	return firebird.MapError(rows.Err())
}
