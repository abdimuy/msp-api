package archivofb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// loteMax is the maximum number of ids per IN (...) list.
const loteMax = 500

// Repo reads the legacy MSP_LOCAL_SALE* tables. It is read-only by design.
//
// All text columns are CHARACTER SET NONE and are scanned as raw []byte (never
// wrapped in SQL functions) and decoded in Go by decodeLegacyText.
type Repo struct {
	pool *firebird.Pool
}

// NewRepo builds the repository.
func NewRepo(pool *firebird.Pool) *Repo { return &Repo{pool: pool} }

var _ outbound.Reader = (*Repo)(nil)

//nolint:misspell // AVAL_O_RESPONSABLE is the real column name.
const ventaCols = `LOCAL_SALE_ID, NOMBRE_CLIENTE, FECHA_VENTA, LATITUD, LONGITUD, DIRECCION, NUMERO,
 COLONIA, POBLACION, CIUDAD, PARCIALIDAD, TELEFONO, FREC_PAGO, DIA_COBRANZA, PRECIO_TOTAL,
 TIEMPO_A_CORTO_PLAZOMESES, MONTO_A_CORTO_PLAZO, ENGANCHE, AVAL_O_RESPONSABLE, NOTA,
 USER_EMAIL, TIPO_VENTA, ZONA_CLIENTE_ID`

func (r *Repo) q(ctx context.Context) firebird.Querier {
	return firebird.GetQuerier(ctx, r.pool.DB)
}

// Obtener returns one sale with all its children.
func (r *Repo) Obtener(ctx context.Context, id uuid.UUID) (outbound.Venta, bool, error) {
	rows, err := r.q(ctx).QueryContext(ctx,
		`SELECT `+ventaCols+` FROM MSP_LOCAL_SALE WHERE LOCAL_SALE_ID = ?`, strings.ToUpper(id.String()))
	if err != nil {
		return outbound.Venta{}, false, fmt.Errorf("archivofb: obtener venta: %w", err)
	}
	ventas, err := scanVentas(rows)
	if err != nil {
		return outbound.Venta{}, false, err
	}
	if len(ventas) == 0 {
		return outbound.Venta{}, false, nil
	}
	m := map[uuid.UUID]*outbound.Venta{ventas[0].ID: &ventas[0]}
	if err := r.cargarHijos(ctx, m, true); err != nil {
		return outbound.Venta{}, false, err
	}
	return ventas[0], true, nil
}

// Resumenes returns the sales found among ids (without images). Missing ids
// are simply absent from the map.
func (r *Repo) Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]outbound.Venta, error) {
	out := make(map[uuid.UUID]outbound.Venta, len(ids))
	for _, lote := range partir(ids, loteMax) {
		args := make([]any, len(lote))
		for i, id := range lote {
			args[i] = strings.ToUpper(id.String())
		}
		rows, err := r.q(ctx).QueryContext(ctx,
			`SELECT `+ventaCols+` FROM MSP_LOCAL_SALE WHERE LOCAL_SALE_ID IN (`+marcadores(len(lote))+`)`, args...)
		if err != nil {
			return nil, fmt.Errorf("archivofb: resumenes: %w", err)
		}
		ventas, err := scanVentas(rows)
		if err != nil {
			return nil, err
		}
		if err := r.completar(ctx, ventas, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListarParaIndice returns up to limite sales with ID > despuesDeID, ordered
// by ID ascending (keyset pagination).
func (r *Repo) ListarParaIndice(ctx context.Context, despuesDeID string, limite int) ([]outbound.Venta, error) {
	if limite <= 0 {
		return nil, nil
	}
	rows, err := r.q(ctx).QueryContext(ctx,
		fmt.Sprintf(`SELECT FIRST %d `+ventaCols+` FROM MSP_LOCAL_SALE WHERE LOCAL_SALE_ID > ? ORDER BY LOCAL_SALE_ID`, limite),
		despuesDeID)
	if err != nil {
		return nil, fmt.Errorf("archivofb: listar para indice: %w", err)
	}
	ventas, err := scanVentas(rows)
	if err != nil {
		return nil, err
	}
	m := make(map[uuid.UUID]outbound.Venta, len(ventas))
	if err := r.completar(ctx, ventas, m); err != nil {
		return nil, err
	}
	out := make([]outbound.Venta, 0, len(ventas))
	for _, v := range ventas {
		out = append(out, m[v.ID])
	}
	return out, nil
}

// Imagen finds one image of a sale.
func (r *Repo) Imagen(ctx context.Context, ventaID uuid.UUID, imgID string) (outbound.Imagen, bool, error) {
	rows, err := r.q(ctx).QueryContext(ctx,
		`SELECT ID, IMG_PATH, IMG_MIME, FECHA_SUBIDA FROM MSP_LOCAL_SALE_IMAGES
 WHERE LOCAL_SALE_ID = ? AND ID = ?`, strings.ToUpper(ventaID.String()), imgID)
	if err != nil {
		return outbound.Imagen{}, false, fmt.Errorf("archivofb: imagen: %w", err)
	}
	imgs, _, err := scanImagenes(rows)
	if err != nil {
		return outbound.Imagen{}, false, err
	}
	if len(imgs) == 0 {
		return outbound.Imagen{}, false, nil
	}
	return imgs[0], true, nil
}

// completar loads index children for ventas and stores them in out.
func (r *Repo) completar(ctx context.Context, ventas []outbound.Venta, out map[uuid.UUID]outbound.Venta) error {
	m := make(map[uuid.UUID]*outbound.Venta, len(ventas))
	for i := range ventas {
		m[ventas[i].ID] = &ventas[i]
	}
	if err := r.cargarHijos(ctx, m, false); err != nil {
		return err
	}
	for _, v := range ventas {
		out[v.ID] = v
	}
	return nil
}

// cargarHijos fills Articulos, Combos, Vendedores (and Imagenes when
// conImagenes) in batches of at most loteMax ids.
func (r *Repo) cargarHijos(ctx context.Context, m map[uuid.UUID]*outbound.Venta, conImagenes bool) error {
	ids := make([]uuid.UUID, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	for _, lote := range partir(ids, loteMax) {
		args := make([]any, len(lote))
		for i, id := range lote {
			args[i] = strings.ToUpper(id.String())
		}
		in := marcadores(len(lote))

		if err := r.articulos(ctx, in, args, m); err != nil {
			return err
		}
		if err := r.combos(ctx, in, args, m); err != nil {
			return err
		}
		if err := r.vendedores(ctx, in, args, m); err != nil {
			return err
		}
		if conImagenes {
			if err := r.imagenes(ctx, in, args, m); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Repo) articulos(ctx context.Context, in string, args []any, m map[uuid.UUID]*outbound.Venta) error {
	rows, err := r.q(ctx).QueryContext(ctx, `SELECT LOCAL_SALE_ID, ARTICULO_ID, ARTICULO, CANTIDAD,
 PRECIO_LISTA, PRECIO_CORTO_PLAZO, PRECIO_CONTADO, COMBO_ID
 FROM MSP_LOCAL_SALE_PRODUCT WHERE LOCAL_SALE_ID IN (`+in+`)`, args...)
	if err != nil {
		return fmt.Errorf("archivofb: articulos: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			vid, nombre, combo []byte
			artID              sql.NullInt64
			cant, pl, pc, pco  sql.NullString
		)
		if err := rows.Scan(&vid, &artID, &nombre, &cant, &pl, &pc, &pco, &combo); err != nil {
			return fmt.Errorf("archivofb: scan articulo: %w", err)
		}
		v, ok := ventaDe(m, vid)
		if !ok {
			continue
		}
		v.Articulos = append(v.Articulos, outbound.Articulo{
			ArticuloID:       int(artID.Int64),
			Nombre:           decodeLegacyText(nombre),
			Cantidad:         dec(cant),
			PrecioLista:      dec(pl),
			PrecioCortoPlazo: dec(pc),
			PrecioContado:    dec(pco),
			ComboID:          strings.TrimSpace(decodeLegacyText(combo)),
		})
	}
	return rows.Err()
}

func (r *Repo) combos(ctx context.Context, in string, args []any, m map[uuid.UUID]*outbound.Venta) error {
	rows, err := r.q(ctx).QueryContext(ctx, `SELECT LOCAL_SALE_ID, COMBO_ID, NOMBRE_COMBO,
 PRECIO_LISTA, PRECIO_CORTO_PLAZO, PRECIO_CONTADO
 FROM MSP_LOCAL_SALE_COMBO WHERE LOCAL_SALE_ID IN (`+in+`)`, args...)
	if err != nil {
		return fmt.Errorf("archivofb: combos: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			vid, cid, nombre []byte
			pl, pc, pco      sql.NullString
		)
		if err := rows.Scan(&vid, &cid, &nombre, &pl, &pc, &pco); err != nil {
			return fmt.Errorf("archivofb: scan combo: %w", err)
		}
		v, ok := ventaDe(m, vid)
		if !ok {
			continue
		}
		v.Combos = append(v.Combos, outbound.Combo{
			ComboID:          strings.TrimSpace(decodeLegacyText(cid)),
			Nombre:           decodeLegacyText(nombre),
			PrecioLista:      dec(pl),
			PrecioCortoPlazo: dec(pc),
			PrecioContado:    dec(pco),
		})
	}
	return rows.Err()
}

func (r *Repo) vendedores(ctx context.Context, in string, args []any, m map[uuid.UUID]*outbound.Venta) error {
	rows, err := r.q(ctx).QueryContext(ctx, `SELECT LOCAL_SALE_ID, VENDEDOR_EMAIL, NOMBRE_VENDEDOR
 FROM MSP_LOCAL_SALE_VENDEDOR WHERE LOCAL_SALE_ID IN (`+in+`)`, args...)
	if err != nil {
		return fmt.Errorf("archivofb: vendedores: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var vid, email, nombre []byte
		if err := rows.Scan(&vid, &email, &nombre); err != nil {
			return fmt.Errorf("archivofb: scan vendedor: %w", err)
		}
		v, ok := ventaDe(m, vid)
		if !ok {
			continue
		}
		v.Vendedores = append(v.Vendedores, outbound.Vendedor{
			Email:  decodeLegacyText(email),
			Nombre: decodeLegacyText(nombre),
		})
	}
	return rows.Err()
}

func (r *Repo) imagenes(ctx context.Context, in string, args []any, m map[uuid.UUID]*outbound.Venta) error {
	rows, err := r.q(ctx).QueryContext(ctx, `SELECT ID, IMG_PATH, IMG_MIME, FECHA_SUBIDA, LOCAL_SALE_ID
 FROM MSP_LOCAL_SALE_IMAGES WHERE LOCAL_SALE_ID IN (`+in+`) ORDER BY FECHA_SUBIDA, ID`, args...)
	if err != nil {
		return fmt.Errorf("archivofb: imagenes: %w", err)
	}
	imgs, owners, err := scanImagenes(rows)
	if err != nil {
		return err
	}
	for i, img := range imgs {
		if v, ok := ventaDe(m, owners[i]); ok {
			v.Imagenes = append(v.Imagenes, img)
		}
	}
	return nil
}

// scanImagenes expects columns ID, IMG_PATH, IMG_MIME, FECHA_SUBIDA[, LOCAL_SALE_ID].
func scanImagenes(rows *sql.Rows) ([]outbound.Imagen, [][]byte, error) {
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, fmt.Errorf("archivofb: columnas imagen: %w", err)
	}
	var (
		imgs   []outbound.Imagen
		owners [][]byte
	)
	for rows.Next() {
		var (
			id, path, mime, owner []byte
			fecha                 any
		)
		dest := []any{&id, &path, &mime, &fecha}
		if len(cols) == 5 {
			dest = append(dest, &owner)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, nil, fmt.Errorf("archivofb: scan imagen: %w", err)
		}
		var ts time.Time
		if fecha != nil {
			ts, err = firebird.ScanUTCTime(fecha)
			if err != nil {
				return nil, nil, err
			}
		}
		imgs = append(imgs, outbound.Imagen{
			ID:          strings.TrimSpace(decodeLegacyText(id)),
			Mime:        decodeLegacyText(mime),
			FechaSubida: ts,
			Path:        decodeLegacyText(path),
		})
		owners = append(owners, owner)
	}
	return imgs, owners, rows.Err()
}

func scanVentas(rows *sql.Rows) ([]outbound.Venta, error) {
	defer func() { _ = rows.Close() }()
	var out []outbound.Venta
	for rows.Next() {
		var (
			id, nombre, dir, num, col, pob, ciu, tel, frec, dia, aval, nota, email, tipo []byte
			fecha                                                                        any
			lat, lon                                                                     sql.NullFloat64
			parc, total, enganche, corto                                                 sql.NullString
			meses, zona                                                                  sql.NullInt64
		)
		if err := rows.Scan(&id, &nombre, &fecha, &lat, &lon, &dir, &num, &col, &pob, &ciu,
			&parc, &tel, &frec, &dia, &total, &meses, &corto, &enganche, &aval, &nota,
			&email, &tipo, &zona); err != nil {
			return nil, fmt.Errorf("archivofb: scan venta: %w", err)
		}
		uid, err := uuid.Parse(strings.TrimSpace(string(id)))
		if err != nil {
			return nil, fmt.Errorf("archivofb: LOCAL_SALE_ID invalido %q: %w", id, err)
		}
		v := outbound.Venta{
			ID:                uid,
			NombreCliente:     decodeLegacyText(nombre),
			Telefono:          decodeLegacyText(tel),
			Direccion:         decodeLegacyText(dir),
			NumeroExterior:    decodeLegacyText(num),
			Colonia:           decodeLegacyText(col),
			Poblacion:         decodeLegacyText(pob),
			Ciudad:            decodeLegacyText(ciu),
			Aval:              decodeLegacyText(aval),
			Nota:              decodeLegacyText(nota),
			FrecPago:          decodeLegacyText(frec),
			DiaCobranza:       decodeLegacyText(dia),
			CapturadoPorEmail: decodeLegacyText(email),
			ZonaClienteID:     int(zona.Int64),
			PrecioTotal:       dec(total),
			Enganche:          dec(enganche),
			Parcialidad:       dec(parc),
			MontoCortoPlazo:   dec(corto),
			PlazoCortoMeses:   int(meses.Int64),
		}
		if lat.Valid {
			x := lat.Float64
			v.Latitud = &x
		}
		if lon.Valid {
			x := lon.Float64
			v.Longitud = &x
		}
		if fecha != nil {
			if v.FechaVenta, err = firebird.ScanUTCTime(fecha); err != nil {
				return nil, err
			}
		}
		if tipo != nil {
			s := decodeLegacyText(tipo)
			v.TipoVenta = &s
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func ventaDe(m map[uuid.UUID]*outbound.Venta, raw []byte) (*outbound.Venta, bool) {
	id, err := uuid.Parse(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, false
	}
	v, ok := m[id]
	return v, ok
}

// dec converts a NUMERIC scanned as string; NULL or unparsable gives zero.
func dec(s sql.NullString) decimal.Decimal {
	if !s.Valid {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(strings.TrimSpace(s.String))
	if err != nil {
		return decimal.Zero
	}
	return d
}

func marcadores(n int) string {
	if n == 0 {
		return ""
	}
	return strings.Repeat("?,", n-1) + "?"
}

func partir(ids []uuid.UUID, n int) [][]uuid.UUID {
	var out [][]uuid.UUID
	for len(ids) > 0 {
		k := min(n, len(ids))
		out = append(out, ids[:k])
		ids = ids[k:]
	}
	return out
}
