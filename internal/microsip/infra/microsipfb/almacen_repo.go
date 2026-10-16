package microsipfb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/abdimuy/msp-api/internal/microsip/domain"
	"github.com/abdimuy/msp-api/internal/microsip/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// AlmacenRepo is the Firebird-backed implementation of
// outbound.AlmacenRepo. The repo materializes the ARTICULOS query template
// at construction time so each ListarArticulos call avoids re-formatting
// the price-list IN clause.
type AlmacenRepo struct {
	pool             *firebird.Pool
	articulosByAlmcQ string
	tipos            domain.TiposPrecio
}

// NewAlmacenRepo wires an AlmacenRepo to the supplied pool. priceListIDs
// is the set of PRECIO_EMPRESA_IDs used to filter PRECIOS_ARTICULOS rows;
// the slice must be non-empty (the wiring layer guarantees this via the
// config default), and ids are interpolated as untrusted-but-validated
// ints — never as strings — so SQL injection is impossible. tipos maps
// each PRECIO_EMPRESA_ID to its tier so prices come out in canonical order
// (E-INF-017).
func NewAlmacenRepo(pool *firebird.Pool, priceListIDs []int, tipos domain.TiposPrecio) *AlmacenRepo {
	if fuera := tipos.FueraDeLista(priceListIDs); len(fuera) > 0 {
		// Not fatal: the phones' catalog does not depend on this endpoint and
		// the API must boot. But that tier will be missing from every
		// article's precios_ordenados (E-INF-017).
		slog.Warn("microsip_precio_tipo_fuera_de_lista",
			slog.Any("tipos", fuera),
			slog.Any("price_list_ids", priceListIDs),
			slog.Int("contado", tipos.Contado),
			slog.Int("corto_plazo", tipos.CortoPlazo),
			slog.Int("largo_plazo", tipos.LargoPlazo))
	}
	return &AlmacenRepo{
		pool:             pool,
		articulosByAlmcQ: fmt.Sprintf(selectArticulosByAlmacenTpl, intListToInClause(priceListIDs)),
		tipos:            tipos,
	}
}

// Compile-time check.
var _ outbound.AlmacenRepo = (*AlmacenRepo)(nil)

// intListToInClause renders a slice of ints as a comma-separated SQL
// fragment. An empty slice degrades to "NULL" so the LEFT JOIN matches
// nothing instead of producing a syntax error.
func intListToInClause(ids []int) string {
	if len(ids) == 0 {
		return "NULL"
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

// Listar returns every visible almacen.
func (r *AlmacenRepo) Listar(ctx context.Context) ([]domain.Almacen, error) {
	rows, err := r.pool.QueryContext(ctx, selectAlmacenes)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()

	var out []domain.Almacen
	for rows.Next() {
		a, scanErr := scanAlmacen(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	return out, nil
}

// Obtener returns a single almacen by ID, or nil when not found.
func (r *AlmacenRepo) Obtener(ctx context.Context, almacenID int) (*domain.Almacen, error) {
	row := r.pool.QueryRowContext(ctx, selectAlmacenByID, almacenID)
	a, err := scanAlmacen(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil //nolint:nilnil // optional pointer pattern: missing row maps to nil, not error.
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// ListarArticulos returns articulos with positive existencias for the
// almacen, optionally filtered by name substring.
func (r *AlmacenRepo) ListarArticulos(ctx context.Context, almacenID int, buscar string) ([]domain.ArticuloAlmacen, error) {
	// CONTAINING is case-insensitive in Firebird and treats an empty
	// argument as "match anything", matching the legacy default of "".
	//
	// The search term goes over the wire as a plain Go string. The connection
	// is charset=UTF8 and ARTICULOS.NOMBRE is CHARACTER SET ISO8859_1, so
	// Firebird transliterates the parameter down to the column's charset before
	// comparing. Re-encoding it to Windows-1252 bytes here (as this used to do)
	// shipped bytes the UTF-8 session could not read: any accented search term
	// failed with "SQL error code = -303 / Malformed string". Measured by
	// reverting the fix — see TestAlmacenRepo_ListarArticulos_BuscaPorAcento.
	rows, err := r.pool.QueryContext(ctx, r.articulosByAlmcQ, almacenID, buscar)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()

	var (
		out []domain.ArticuloAlmacen
		// sinTipo counts articles that have prices but none of the three
		// tiers: the configured ids do not match the database (E-INF-017).
		sinTipo, primeroSinTipo int
	)
	for rows.Next() {
		var (
			articuloID, lineaID int
			// ARTICULOS.NOMBRE and LINEAS_ARTICULOS.NOMBRE are CHARACTER SET
			// ISO8859_1 — already UTF-8 on the wire. Both joins are INNER, so
			// neither can be NULL.
			articulo, linea string
			existencias     int64
			precios         sql.NullString
		)
		if err := rows.Scan(&articuloID, &articulo, &existencias, &lineaID, &linea, &precios); err != nil {
			return nil, firebird.MapError(err)
		}
		lista, parseErr := parsePreciosLista(precios.String)
		if parseErr != nil {
			return nil, fmt.Errorf("articulo %d: %w", articuloID, parseErr)
		}
		a := domain.NuevoArticuloAlmacen(articuloID, articulo, existencias, lineaID, linea, lista, r.tipos)
		if len(lista) > 0 && len(a.PreciosOrdenados) == 0 {
			if sinTipo == 0 {
				primeroSinTipo = articuloID
			}
			sinTipo++
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	if sinTipo > 0 {
		// One line per request, not per article, so a misconfiguration does
		// not flood the log.
		slog.WarnContext(ctx, "microsip_precios_sin_tipo",
			slog.Int("almacen_id", almacenID),
			slog.Int("articulos", sinTipo),
			slog.Int("primer_articulo_id", primeroSinTipo))
	}
	return out, nil
}

// Separators of the PRECIOS machine format (see selectArticulosByAlmacenTpl).
const (
	precioEntrySep = "\x1e" // ASCII 30, record separator: between entries
	precioFieldSep = "\x1f" // ASCII 31, unit separator: id / nombre / precio
)

// errPreciosMalformados reports a PRECIOS entry that does not match the
// format our own SQL produces. It can only mean the query and the parser
// disagree, so it fails loudly instead of silently dropping a price.
var errPreciosMalformados = errors.New("microsipfb: entrada de precios mal formada")

// parsePreciosLista splits the PRECIOS machine format into its entries, in
// the order Firebird returned them (which carries no meaning — ordering is
// done by domain.OrdenarPrecios). An empty string (article without prices)
// yields no entries.
func parsePreciosLista(raw string) ([]domain.PrecioLista, error) {
	if raw == "" {
		return nil, nil
	}
	entries := strings.Split(raw, precioEntrySep)
	out := make([]domain.PrecioLista, 0, len(entries))
	for _, e := range entries {
		fields := strings.Split(e, precioFieldSep)
		if len(fields) != 3 {
			return nil, fmt.Errorf("%w: %q", errPreciosMalformados, e)
		}
		id, err := strconv.Atoi(strings.TrimSpace(fields[0]))
		if err != nil {
			return nil, fmt.Errorf("%w: precio_empresa_id %q", errPreciosMalformados, fields[0])
		}
		out = append(out, domain.PrecioLista{
			PrecioEmpresaID: id,
			Nombre:          fields[1],
			Precio:          fields[2],
		})
	}
	return out, nil
}

// scanner abstracts QueryRow / Rows so scanAlmacen serves both Obtener and
// Listar (which iterates over *sql.Rows).
type scanner interface {
	Scan(dest ...any) error
}

func scanAlmacen(s scanner) (domain.Almacen, error) {
	var (
		id int
		// ALMACENES.NOMBRE is CHARACTER SET ISO8859_1 — already UTF-8 on the
		// wire ("Traspaso sucursal - Mercancía en tránsito" is a live row).
		nombre      string
		existencias int64
	)
	if err := s.Scan(&id, &nombre, &existencias); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Almacen{}, sql.ErrNoRows
		}
		return domain.Almacen{}, firebird.MapError(err)
	}
	return domain.Almacen{ID: id, Nombre: nombre, Existencias: existencias}, nil
}
