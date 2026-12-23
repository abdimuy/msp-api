package garfb

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nakagami/firebirdsql"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

var _ outbound.GarantiaRepo = (*GarantiaRepo)(nil)

// GarantiaRepo persists and reads warranties and their articles from Firebird.
type GarantiaRepo struct {
	pool            *firebird.Pool
	decorateQuerier func(firebird.Querier) firebird.Querier
}

// NewGarantiaRepo creates a GarantiaRepo backed by the provided Firebird pool.
func NewGarantiaRepo(pool *firebird.Pool) *GarantiaRepo {
	return &GarantiaRepo{
		pool: pool,
	}
}

// Crear inserts a warranty, its articles, and pending events using the active transaction.
func (r *GarantiaRepo) Crear(ctx context.Context, g *domain.Garantia) error {
	tx, err := firebird.RequireTx(ctx)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(
		ctx,
		insertarGarantiaSQL,
		g.ID().String(),
		g.Folio().String(),
		string(g.Origen()),
		g.ClienteID(),
		g.VentaID(),
		estadoCuentaArg(g.EstadoCuenta()),
		string(g.Estado()),
		g.Description(),
		dateArg(g.VigenciaHasta()),
		nullableString(g.Calle()),
		nullableString(g.NumeroExterior()),
		nullableString(g.Colonia()),
		nullableString(g.Localidad()),
		nullableString(g.Ciudad()),
		nullableString(g.CodigoPostal()),
		g.GPSLat(),
		g.GPSLon(),
		g.AbiertoPor(),
		timeArg(g.CerradoEn()),
		firebird.ToWallClock(g.CreatedAt()),
		firebird.ToWallClock(g.UpdatedAt()),
		nullableString(g.ClienteNombre()),
	)
	if err != nil {
		return firebird.MapError(err)
	}

	for _, a := range g.ArticulosForRepo() {
		if err := insertarArticulo(ctx, tx, a); err != nil {
			return err
		}
	}

	// A new folio has no events yet: its timeline starts at 1.
	for i, e := range g.EventosPendientesForRepo() {
		if err := insertarEvento(ctx, tx, e, i+1); err != nil {
			return err
		}
	}

	return nil
}

// Guardar updates a warranty and its articles and inserts pending events using
// the active transaction. If it returns an error, partial writes may remain in
// that transaction, so the caller must roll it back.
func (r *GarantiaRepo) Guardar(ctx context.Context, g *domain.Garantia) error {
	tx, err := firebird.RequireTx(ctx)
	if err != nil {
		return err
	}

	result, err := tx.ExecContext(
		ctx,
		actualizarGarantiaSQL,
		string(g.Estado()),
		timeArg(g.CerradoEn()),
		firebird.ToWallClock(g.UpdatedAt()),
		g.VentaID(),
		estadoCuentaArg(g.EstadoCuenta()),
		dateArg(g.VigenciaHasta()),
		g.ID().String(),
	)
	if err != nil {
		return firebird.MapError(err)
	}

	afectadas, err := result.RowsAffected()
	if err != nil {
		return firebird.MapError(err)
	}

	if afectadas == 0 {
		return domain.ErrGarantiaNoEncontrada
	}

	// R10: el agregado dice qué cambió. Los nuevos se insertan, los
	// modificados se actualizan, y el resto no se toca. Un UPDATE sobre un
	// artículo modificado que afecta 0 filas es un error, no un INSERT
	// silencioso: significa que la fila desapareció por debajo del agregado.
	for _, a := range g.ArticulosNuevosForRepo() {
		if err := insertarArticulo(ctx, tx, a); err != nil {
			return err
		}
	}

	for _, a := range g.ArticulosModificadosForRepo() {
		result, err := tx.ExecContext(
			ctx,
			actualizarArticuloSQL,
			enumPtrArg(a.Ruta()),
			string(a.Etapa()),
			string(a.Ubicacion()),
			enumPtrArg(a.Dictamen()),
			enumPtrArg(a.Desenlace()),
			timeArg(a.CerradoEn()),
			firebird.ToWallClock(a.UpdatedAt()),
			a.ID().String(),
			a.GarantiaID().String(),
		)
		if err != nil {
			return firebird.MapError(err)
		}

		afectadas, err := result.RowsAffected()
		if err != nil {
			return firebird.MapError(err)
		}

		if afectadas == 0 {
			return domain.ErrArticuloNoEncontrado
		}
	}

	if err := insertarEventosNuevos(ctx, tx, g); err != nil {
		return err
	}

	for _, img := range g.ImagenesPendientesForRepo() {
		if err := insertarImagen(ctx, tx, img); err != nil {
			return err
		}
	}

	return nil
}

// Obtener returns a warranty by ID.
func (r *GarantiaRepo) Obtener(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Garantia, error) {
	var garantia *domain.Garantia

	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)

		var err error
		garantia, err = obtenerGarantia(
			ctx,
			q,
			obtenerGarantiaSQL,
			id.String(),
		)

		return err
	})
	if err != nil {
		return nil, err
	}

	return garantia, nil
}

// ObtenerDetalle returns a warranty and its events from one read transaction.
func (r *GarantiaRepo) ObtenerDetalle(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Garantia, []*domain.Evento, error) {
	var garantia *domain.Garantia
	var eventos []*domain.Evento

	// El nivel snapshot no tiene una prueba directa: bajo WithTestTransaction
	// esta transacción queda anidada y conserva el aislamiento read committed
	// de la transacción externa.
	err := firebird.RunInSnapshotTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		if r.decorateQuerier != nil {
			q = r.decorateQuerier(q)
		}

		var err error
		garantia, err = obtenerGarantia(
			ctx,
			q,
			obtenerGarantiaSQL,
			id.String(),
		)
		if err != nil {
			return err
		}

		eventos, err = listarEventosPorGarantia(ctx, q, id)
		return err
	})
	if err != nil {
		return nil, nil, err
	}

	return garantia, eventos, nil
}

// ObtenerPorFolio returns a warranty by folio.
func (r *GarantiaRepo) ObtenerPorFolio(
	ctx context.Context,
	folio domain.Folio,
) (*domain.Garantia, error) {
	var garantia *domain.Garantia

	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)

		var err error
		garantia, err = obtenerGarantia(
			ctx,
			q,
			obtenerGarantiaPorFolioSQL,
			folio.String(),
		)

		return err
	})
	if err != nil {
		return nil, err
	}

	return garantia, nil
}

// ObtenerParaActualizar returns a warranty by ID while locking its row in the active transaction.
func (r *GarantiaRepo) ObtenerParaActualizar(
	ctx context.Context,
	id uuid.UUID,
) (*domain.Garantia, error) {
	tx, err := firebird.RequireTx(ctx)
	if err != nil {
		return nil, err
	}

	return obtenerGarantia(
		ctx,
		tx,
		obtenerGarantiaParaActualizarSQL,
		id.String(),
	)
}

func obtenerGarantia(
	ctx context.Context,
	q firebird.Querier,
	query string,
	arg any,
) (*domain.Garantia, error) {
	row := q.QueryRowContext(ctx, query, arg)

	gr, err := scanGarantia(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrGarantiaNoEncontrada
		}

		return nil, err
	}

	articulos, err := listarArticulos(ctx, q, gr.id)
	if err != nil {
		return nil, err
	}

	return hydrateGarantia(gr, articulos)
}

func listarArticulos(
	ctx context.Context,
	q firebird.Querier,
	garantiaID string,
) ([]*domain.Articulo, error) {
	rows, err := q.QueryContext(
		ctx,
		listarArticulosPorGarantiaSQL,
		garantiaID,
	)
	if err != nil {
		return nil, firebird.MapError(err)
	}

	defer func() {
		_ = rows.Close()
	}()

	var articulos []*domain.Articulo

	for rows.Next() {
		ar, err := scanArticulo(rows)
		if err != nil {
			return nil, err
		}

		a, err := hydrateArticulo(ar)
		if err != nil {
			return nil, err
		}

		articulos = append(articulos, a)
	}

	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}

	return articulos, nil
}

func insertarArticulo(
	ctx context.Context,
	q firebird.Querier,
	a *domain.Articulo,
) error {
	_, err := q.ExecContext(
		ctx,
		insertarArticuloSQL,
		a.ID().String(),
		a.GarantiaID().String(),
		string(a.Rol()),
		a.ArticuloID(),
		nullableString(a.Clave()),
		a.Description(),
		enumPtrArg(a.Ruta()),
		string(a.Etapa()),
		string(a.Ubicacion()),
		enumPtrArg(a.Dictamen()),
		enumPtrArg(a.Desenlace()),
		timeArg(a.CerradoEn()),
		firebird.ToWallClock(a.CreatedAt()),
		firebird.ToWallClock(a.UpdatedAt()),
		uuidPtrArg(a.ReemplazaA()),
	)
	if err != nil {
		return firebird.MapError(err)
	}

	return nil
}

// insertarEventosNuevos writes the aggregate's pending events after the
// folio's last ORDEN_EVENTO. Guardar calls it after its UPDATE locked the folio
// row (on top of ObtenerParaActualizar's WITH LOCK), so a concurrent command on
// the same folio waits instead of reading the same maximum; the unique index
// UQ_MSP_GA_EVENTO_ORDEN rejects a duplicate if that ever fails.
func insertarEventosNuevos(ctx context.Context, q firebird.Querier, g *domain.Garantia) error {
	eventos := g.EventosPendientesForRepo()
	if len(eventos) == 0 {
		return nil
	}

	ultimo, err := ultimoOrdenEvento(ctx, q, g.ID())
	if err != nil {
		return err
	}

	for i, e := range eventos {
		if err := insertarEvento(ctx, q, e, ultimo+i+1); err != nil {
			return err
		}
	}

	return nil
}

// ultimoOrdenEvento returns the highest ORDEN_EVENTO of the folio, or 0 when
// it has none numbered (a folio whose events all predate migración 000073).
func ultimoOrdenEvento(
	ctx context.Context,
	q firebird.Querier,
	garantiaID uuid.UUID,
) (int, error) {
	var ultimo sql.NullInt64
	if err := q.QueryRowContext(ctx, maxOrdenEventoSQL, garantiaID.String()).Scan(&ultimo); err != nil {
		return 0, firebird.MapError(err)
	}

	if !ultimo.Valid {
		return 0, nil
	}

	return int(ultimo.Int64), nil
}

// insertarEvento writes one event with its position in the folio timeline.
func insertarEvento(
	ctx context.Context,
	q firebird.Querier,
	e *domain.Evento,
	orden int,
) error {
	_, err := q.ExecContext(
		ctx,
		insertarEventoSQL,
		e.ID().String(),
		e.GarantiaID().String(),
		uuidPtrArg(e.ArticuloRef()),
		string(e.Tipo()),
		nullableString(e.Description()),
		enumPtrArg(e.EtapaDesde()),
		enumPtrArg(e.EtapaHasta()),
		enumPtrArg(e.UbicacionDesde()),
		enumPtrArg(e.UbicacionHasta()),
		e.Usuario(),
		enumPtrArg(e.RolDecisor()),
		e.GPSLat(),
		e.GPSLon(),
		firebird.ToWallClock(e.CreatedAt()),
		firebird.ToWallClock(e.DeviceCreatedAt()),
		e.ClaveIdempotencia(),
		nullableString(e.Huella()),
		e.DistanciaEntregaM(),
		enumPtrArg(e.AuditoriaGPS()),
		orden,
		enumPtrArg(e.Motivo()),
	)
	if err != nil {
		if esClaveDuplicada(err) {
			return domain.ErrClaveIdempotenciaDuplicada
		}

		return firebird.MapError(err)
	}

	return nil
}

func esClaveDuplicada(err error) bool {
	if err == nil {
		return false
	}

	var fbErr *firebirdsql.FbError
	if !errors.As(err, &fbErr) {
		return false
	}

	// Firebird usa el GDS code 335544665 para violaciones de clave.
	// Además comprobamos el nombre de la restricción incluido en FbError.Message
	// para distinguir la clave de idempotencia de otras PK o UNIQUE.
	const duplicateKeyCode = 335544665

	tieneCodigoDuplicado := false
	for _, code := range fbErr.GDSCodes {
		if code == duplicateKeyCode {
			tieneCodigoDuplicado = true
			break
		}
	}

	return tieneCodigoDuplicado &&
		strings.Contains(fbErr.Message, "UQ_MSP_GA_EVENTO_CLAVE")
}

func nullableString(v string) any {
	if v == "" {
		return nil
	}

	return v
}

func uuidPtrArg(v *uuid.UUID) any {
	if v == nil {
		return nil
	}

	return v.String()
}

func timeArg(v *time.Time) any {
	if v == nil {
		return nil
	}

	return firebird.ToWallClock(*v)
}

func dateArg(v *time.Time) any {
	if v == nil {
		return nil
	}

	return *v
}

func estadoCuentaArg(v *domain.EstadoCuenta) any {
	if v == nil {
		return nil
	}

	return string(*v)
}

func enumPtrArg[T ~string](v *T) any {
	if v == nil {
		return nil
	}

	return string(*v)
}
