// Package visitasfb implements internal/visitas/ports/outbound.VisitasRepo
// against MSP_VISITAS, a preexisting legacy Firebird table (migration
// 000047). See that migration's header comment and the domain.Visita doc
// comment for why the table has no audit columns and why its text columns —
// though CHARACTER SET NONE — must be bound as plain UTF-8 Go strings
// (never firebird.EncodeWin1252; see
// docs/module-standards/ENCODING_HANDLING.md and the internal reference
// reference_firebird_legacy_nombre_plain_string).
package visitasfb

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Compile-time assertion: Repo satisfies outbound.VisitasRepo.
var _ outbound.VisitasRepo = (*Repo)(nil)

// Repo implements outbound.VisitasRepo backed by MSP_VISITAS in Firebird.
//
// The repo is transaction-aware via firebird.GetQuerier: when ctx carries an
// active tx, all SQL routes through it; otherwise the connection pool is
// used directly.
type Repo struct {
	pool  *firebird.Pool
	clock outbound.Clock
	// retraso is N of the safe mark (marca_segura.go): the download delay,
	// and the source of the writer's thresholds N/2 and N/4.
	retraso time.Duration
	log     *slog.Logger
	// correrTx replaces firebird.RunInTx in unit tests; nil in production.
	correrTx ejecutorTx
	// sinReestampa turns rule 3 off; only tests that isolate rule 2 set it.
	sinReestampa bool
	// sinMarca turns the download's safe mark off (Upper = ahora); only the
	// positive control of E-VIS-013 sets it.
	sinMarca bool
	// reestamparFn replaces the restamp's SQL in unit tests; nil in production.
	reestamparFn func(ctx context.Context, ids []string) error
	// esperarFn replaces the wait between background restamp retries in unit
	// tests; nil in production (a timer).
	esperarFn func(ctx context.Context, d time.Duration) error
	// segundoPlano tracks the background restamp retries (tests wait on it).
	segundoPlano sync.WaitGroup
	// fallosReestampa counts every failed restamp of this process: the
	// fallos_total of visitas.escritura.reestampa_fallida.
	fallosReestampa atomic.Int64
}

// Opcion configures a Repo.
type Opcion func(*Repo)

// WithRetrasoBajada sets N (VISITAS_BAJADA_RETRASO). A value ≤ 0 keeps
// RetrasoBajadaPorOmision.
func WithRetrasoBajada(d time.Duration) Opcion {
	return func(r *Repo) {
		if d > 0 {
			r.retraso = d
		}
	}
}

// WithLogger sets the logger of the write guard's events.
func WithLogger(l *slog.Logger) Opcion {
	return func(r *Repo) { r.log = l }
}

// New builds a Repo wired to the given pool. clock is the source of
// MSP_VISITAS.UPDATED_AT, read INSIDE each write transaction (see
// enTxConEstampa) — never a value carried in from the caller — and of "ahora"
// in the download's safe mark: one clock for both (spec §5.4.4).
func New(pool *firebird.Pool, clock outbound.Clock, opts ...Opcion) *Repo {
	r := &Repo{pool: pool, clock: clock, retraso: RetrasoBajadaPorOmision}
	for _, o := range opts {
		o(r)
	}
	return r
}

const selectVisitaCols = `
	ID,
	COBRADOR,
	COBRADOR_ID,
	FECHA,
	FORMA_COBRO_ID,
	LAT,
	LNG,
	NOTA,
	TIPO_VISITA,
	ZONA_CLIENTE_ID,
	CLIENTE_ID,
	IMPTE_DOCTO_CC_ID,
	PROMESA_VENTA_ID,
	PROMESA_FECHA,
	PROMESA_MONTO_CENTAVOS,
	CITA_FECHA,
	CITA_HORA,
	UPDATED_AT,
	CREATED_BY`

const insertVisitaSQL = `
INSERT INTO MSP_VISITAS (
	ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG,
	NOTA, TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, IMPTE_DOCTO_CC_ID,
	PROMESA_VENTA_ID, PROMESA_FECHA, PROMESA_MONTO_CENTAVOS, CITA_FECHA, CITA_HORA,
	UPDATED_AT, CREATED_BY
) VALUES (
	?, ?, ?, ?, ?, ?, ?,
	?, ?, ?, ?, ?,
	?, ?, ?, ?, ?,
	?, ?
)`

// iniciarTxSQL is the trivial first statement of every write transaction on
// MSP_VISITAS: it makes the transaction exist on the server before the clock
// is read (spec §5.4.4-2). See enTxConEstampa.
const iniciarTxSQL = `SELECT CURRENT_TRANSACTION FROM RDB$DATABASE`

// The compare-and-set fill of each compromiso block (spec §5.2.3 row 2). The
// "IS NULL" guard on the block's mandatory column is the whole point: a block
// already present is never overwritten, so two concurrent fills cannot both
// win, and absence never erases (I10) because a nil block is never sent.
const rellenarPromesaSQL = `
UPDATE MSP_VISITAS SET PROMESA_VENTA_ID = ?, PROMESA_FECHA = ?, PROMESA_MONTO_CENTAVOS = ?, UPDATED_AT = ?
WHERE ID = ? AND PROMESA_FECHA IS NULL`

const rellenarCitaSQL = `
UPDATE MSP_VISITAS SET CITA_FECHA = ?, CITA_HORA = ?, UPDATED_AT = ?
WHERE ID = ? AND CITA_FECHA IS NULL`

const findVisitaByIDSQL = `
SELECT ` + selectVisitaCols + `
FROM MSP_VISITAS
WHERE ID = ?`

// enTxConEstampa runs fn inside a guarded write transaction (Repo.RunInTx,
// escritura_segura.go) and hands it the instant to store as UPDATED_AT of the
// visitas ids. The order is the contract (spec §5.4.4-2):
//
//  1. the transaction is opened (or the caller's guarded one is joined);
//  2. a trivial read forces it to exist on the server;
//  3. ONLY THEN the clock is read, right before the write;
//  4. the stamp is recorded in the transaction's registro, so its owner
//     checks it at the END of the outer transaction (after the photos) and
//     again after the COMMIT (E-VIS-056).
//
// A "now" taken earlier — like the one the photo path takes before writing
// its blobs (RCI:100) — would make a fresh write look old to the download,
// which is why the entity's own times are never used here.
func (r *Repo) enTxConEstampa(ctx context.Context, ids []string, fn func(ctx context.Context, q firebird.Querier, ahora time.Time) error) error {
	return r.RunInTx(ctx, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		var txID int64
		if err := q.QueryRowContext(ctx, iniciarTxSQL).Scan(&txID); err != nil {
			return firebird.MapError(err)
		}
		ahora := r.clock.Now()
		anotarEstampa(ctx, ahora, ids)
		return fn(ctx, q, ahora)
	})
}

// Insert persists a new Visita. Returns domain.ErrVisitaYaExiste if the UUID
// collides with an existing row (idempotency key — the mobile app generates
// the ID offline and may safely retry the request).
//
// UPDATED_AT is stamped by enTxConEstampa; CREATED_BY is the entity's
// uploader (NULL when unknown). The civil dates of the compromiso blocks are
// bound as 'YYYY-MM-DD' text into DATE columns, deliberately WITHOUT
// firebird.ToWallClock or any zone conversion: a civil date is not an
// instant, and E-VIS-014's positive control shows ToWallClock on one shifts
// it a day.
func (r *Repo) Insert(ctx context.Context, v *domain.Visita) error {
	return r.enTxConEstampa(ctx, []string{v.ID().String()}, func(ctx context.Context, q firebird.Querier, ahora time.Time) error {
		promVenta, promFecha, promMonto := promesaArgs(v.Promesa())
		citaFecha, citaHora := citaArgs(v.Cita())
		args := []any{
			v.ID().String(),
			v.Cobrador(),
			v.CobradorID(),
			firebird.ToWallClock(v.Fecha()),
			v.FormaCobroID(),
			v.Lat(),
			v.Lng(),
			nullableString(v.Nota()),
			v.TipoVisita().String(),
			v.ZonaClienteID(),
			v.ClienteID(),
			nullableInt(v.ImpteDoctoCCID()),
			promVenta,
			promFecha,
			promMonto,
			citaFecha,
			citaHora,
			firebird.ToWallClock(ahora),
			nullableUUID(v.CreatedBy()),
		}
		_, err := q.ExecContext(ctx, insertVisitaSQL, args...)
		if err != nil {
			mapped := firebird.MapError(err)
			var ae *apperror.Error
			if errors.As(mapped, &ae) && ae.Code == "firebird_unique_violation" {
				return domain.ErrVisitaYaExiste
			}
			return mapped
		}
		return nil
	})
}

// RellenarCompromiso fills the given compromiso blocks of an existing visita
// with one compare-and-set UPDATE per block (rellenarPromesaSQL,
// rellenarCitaSQL), both in ONE transaction under one UPDATED_AT stamped by
// enTxConEstampa. A nil block is not touched; with both nil nothing is
// written and 0 is returned. Returns the rows affected summed over the blocks.
//
// It never clears a column and there is no path here, or anywhere in this
// repository, that deletes a row of MSP_VISITAS (spec §5.4.7).
func (r *Repo) RellenarCompromiso(ctx context.Context, id uuid.UUID, p *domain.Promesa, c *domain.Cita) (int64, error) {
	if p == nil && c == nil {
		return 0, nil
	}
	var total int64
	err := r.enTxConEstampa(ctx, []string{id.String()}, func(ctx context.Context, q firebird.Querier, ahora time.Time) error {
		total = 0 // a retried closure starts clean
		stamp := firebird.ToWallClock(ahora)
		if p != nil {
			venta, fecha, monto := promesaArgs(p)
			n, err := execAfectadas(ctx, q, rellenarPromesaSQL, venta, fecha, monto, stamp, id.String())
			if err != nil {
				return err
			}
			total += n
		}
		if c != nil {
			fecha, hora := citaArgs(c)
			n, err := execAfectadas(ctx, q, rellenarCitaSQL, fecha, hora, stamp, id.String())
			if err != nil {
				return err
			}
			total += n
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

func execAfectadas(ctx context.Context, q firebird.Querier, query string, args ...any) (int64, error) {
	res, err := q.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, firebird.MapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, firebird.MapError(err)
	}
	return n, nil
}

// FindByID loads a single Visita by its UUID. Returns
// domain.ErrVisitaNoEncontrada on miss.
func (r *Repo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Visita, error) {
	var result *domain.Visita
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		row := q.QueryRowContext(ctx, findVisitaByIDSQL, id.String())
		v, serr := scanVisitaRow(row)
		if serr != nil {
			return serr
		}
		result = v
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// aplicarUbicacionSQL changes ONLY rows still at 0,0: the WHERE is what makes
// the late update unable to move a stored location (E-VIS-114). MSP_VISITAS
// has no audit columns, so there is no timestamp to bind.
const aplicarUbicacionSQL = `
UPDATE MSP_VISITAS SET LAT = ?, LNG = ?
WHERE ID = ? AND LAT = 0 AND LNG = 0`

// AplicarUbicacion implements outbound.VisitasRepo.
func (r *Repo) AplicarUbicacion(ctx context.Context, id uuid.UUID, lat, lng float64) (bool, error) {
	applied := false
	err := firebird.RunInTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		res, err := q.ExecContext(ctx, aplicarUbicacionSQL, lat, lng, id.String())
		if err != nil {
			return firebird.MapError(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return firebird.MapError(err)
		}
		if n > 0 {
			applied = true
			return nil
		}
		var one int
		serr := q.QueryRowContext(ctx, `SELECT 1 FROM MSP_VISITAS WHERE ID = ?`, id.String()).Scan(&one)
		if errors.Is(serr, sql.ErrNoRows) {
			return domain.ErrVisitaNoEncontrada
		}
		if serr != nil {
			return firebird.MapError(serr)
		}
		return nil
	})
	return applied, err
}

// FindExistingIDs returns the subset of ids that already exist in
// MSP_VISITAS. A single SELECT ID ... WHERE ID IN (...) round-trip — no
// chunking: the caller (visitashttp) caps ids at maxIDsPorRequest (100,
// see that constant's doc), which is far under Firebird's own bound-
// parameter ceiling per statement, so one query always suffices (mirrors
// internal/ventas/infra/ventfb.VentaRepo.FindByIDs, which does the same for
// its own — much larger, unbounded internally — caller-side batches).
func (r *Repo) FindExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	var result []uuid.UUID
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		query := "SELECT ID FROM MSP_VISITAS WHERE ID IN (" + placeholders + ")"
		args := make([]any, len(ids))
		for i, id := range ids {
			args[i] = id.String()
		}
		rows, qerr := q.QueryContext(ctx, query, args...)
		if qerr != nil {
			return firebird.MapError(qerr)
		}
		defer func() { _ = rows.Close() }()

		out := make([]uuid.UUID, 0, len(ids))
		for rows.Next() {
			var raw string
			if serr := rows.Scan(&raw); serr != nil {
				return firebird.MapError(serr)
			}
			id, perr := uuid.Parse(raw)
			if perr != nil {
				return apperror.NewInternal("visita_id_invalido", "id de visita inválido en la base de datos").WithError(perr)
			}
			out = append(out, id)
		}
		if rerr := rows.Err(); rerr != nil {
			return firebird.MapError(rerr)
		}
		result = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// scanVisitaRaw mirrors selectVisitaCols positionally with raw scan targets.
//
// Only ID, COBRADOR, FECHA, TIPO_VISITA and CLIENTE_ID are NOT NULL in
// MSP_VISITAS; every other column is nullable and scans into a sql.Null*
// (COBRADOR_ID, FORMA_COBRO_ID, LAT, LNG and ZONA_CLIENTE_ID read as 0 when
// NULL — the download channel reads legacy rows written by Node that leave
// them empty, and one such row must not fail the whole page). FECHA and
// UPDATED_AT are TIMESTAMP wall-clock values normalized by
// firebird.ScanUTCTime / ScanNullUTCTime.
//
// PROMESA_FECHA and CITA_FECHA are DATE columns holding CIVIL dates: they are
// scanned raw and formatted with time.DateOnly in whatever location the driver
// hands them in — never ScanUTCTime, ToWallClock or any zone conversion
// (E-VIS-014: the driver returns time.Date(y, m, d, 0, 0, 0, 0, time.Local),
// and converting it can move the day).
//
// Text columns are NOT wrapped in COALESCE(col, empty-string-literal) on the
// SELECT — that pattern is a documented failure mode against MSP_VISITAS's
// CHARACTER SET NONE columns (see migration 000047 and the module's task
// brief).
type scanVisitaRaw struct {
	id             string
	cobrador       string
	cobradorID     sql.NullInt32
	fechaRaw       any
	formaCobroID   sql.NullInt32
	lat            sql.NullFloat64
	lng            sql.NullFloat64
	nota           sql.NullString
	tipoVisita     string
	zonaClienteID  sql.NullInt32
	clienteID      int
	impteDoctoCCID sql.NullInt32
	promVentaID    sql.NullInt32
	promFechaRaw   any
	promMonto      sql.NullInt64
	citaFechaRaw   any
	citaHora       sql.NullString
	updatedAtRaw   any
	createdBy      sql.NullString
}

func (s *scanVisitaRaw) targets() []any {
	return []any{
		&s.id,
		&s.cobrador,
		&s.cobradorID,
		&s.fechaRaw,
		&s.formaCobroID,
		&s.lat,
		&s.lng,
		&s.nota,
		&s.tipoVisita,
		&s.zonaClienteID,
		&s.clienteID,
		&s.impteDoctoCCID,
		&s.promVentaID,
		&s.promFechaRaw,
		&s.promMonto,
		&s.citaFechaRaw,
		&s.citaHora,
		&s.updatedAtRaw,
		&s.createdBy,
	}
}

func (s *scanVisitaRaw) hydrate() (*domain.Visita, error) {
	id, err := uuid.Parse(s.id)
	if err != nil {
		return nil, apperror.NewInternal("visita_id_invalido", "id de visita inválido en la base de datos").WithError(err)
	}
	fecha, err := firebird.ScanUTCTime(s.fechaRaw)
	if err != nil {
		return nil, err
	}
	updatedAt, err := firebird.ScanNullUTCTime(s.updatedAtRaw)
	if err != nil {
		return nil, err
	}
	return domain.RehydrateVisita(domain.RehydrateVisitaParams{
		ID:             id,
		Cobrador:       s.cobrador,
		CobradorID:     int(s.cobradorID.Int32),
		Fecha:          fecha,
		FormaCobroID:   int(s.formaCobroID.Int32),
		Lat:            s.lat.Float64,
		Lng:            s.lng.Float64,
		Nota:           nullStringToString(s.nota),
		TipoVisita:     s.tipoVisita,
		ZonaClienteID:  int(s.zonaClienteID.Int32),
		ClienteID:      s.clienteID,
		ImpteDoctoCCID: nullInt32ToPtr(s.impteDoctoCCID),
		Promesa:        s.promesa(id),
		Cita:           s.cita(id),
		UpdatedAt:      nullTimeToPtr(updatedAt),
		CreatedBy:      s.createdByPtr(id),
	}), nil
}

// promesa rebuilds the promesa block through the domain constructor. A row the
// domain rejects (a monto ≤ 0, a venta without a date…) is NOT a read error:
// the block is read as absent and visitas.lectura.compromiso_invalido is
// logged, so one odd row never fails a sync page.
func (s *scanVisitaRaw) promesa(id uuid.UUID) *domain.Promesa {
	fecha, ok := fechaCivilCruda(s.promFechaRaw)
	if !ok {
		logCompromisoInvalido(id, "promesa", "promesa_fecha")
		return nil
	}
	p, err := domain.NuevaPromesa(nullInt32ToPtr(s.promVentaID), fecha, nullInt64ToPtr(s.promMonto))
	if err != nil {
		logCompromisoInvalido(id, "promesa", err.Error())
		return nil
	}
	return p
}

// cita rebuilds the cita block; same tolerance as promesa.
func (s *scanVisitaRaw) cita(id uuid.UUID) *domain.Cita {
	fecha, ok := fechaCivilCruda(s.citaFechaRaw)
	if !ok {
		logCompromisoInvalido(id, "cita", "cita_fecha")
		return nil
	}
	var hora *string
	if s.citaHora.Valid {
		h := strings.TrimSpace(s.citaHora.String)
		hora = &h
	}
	c, err := domain.NuevaCita(fecha, hora)
	if err != nil {
		logCompromisoInvalido(id, "cita", err.Error())
		return nil
	}
	return c
}

func (s *scanVisitaRaw) createdByPtr(id uuid.UUID) *uuid.UUID {
	if !s.createdBy.Valid {
		return nil
	}
	u, err := uuid.Parse(strings.TrimSpace(s.createdBy.String))
	if err != nil {
		slog.Default().Warn("visitas.lectura.created_by_invalido", "visita_id", id.String(), "error", err)
		return nil
	}
	return &u
}

// fechaCivilCruda turns a raw DATE value into its "YYYY-MM-DD" text. nil
// (NULL) → (nil, true). The driver hands a DATE as a time.Time at midnight in
// time.Local; its calendar fields ARE the civil date, so it is formatted as is
// — no .UTC(), no .In(), no FromWallClock (E-VIS-014). Anything else is
// unreadable: (nil, false).
func fechaCivilCruda(raw any) (*string, bool) {
	switch v := raw.(type) {
	case nil:
		return nil, true
	case time.Time:
		f := v.Format(time.DateOnly)
		return &f, true
	default:
		return nil, false
	}
}

func logCompromisoInvalido(id uuid.UUID, bloque, motivo string) {
	slog.Default().Warn("visitas.lectura.compromiso_invalido",
		"visita_id", id.String(), "bloque", bloque, "motivo", motivo)
}

func scanVisitaRow(row *sql.Row) (*domain.Visita, error) {
	var raw scanVisitaRaw
	if err := row.Scan(raw.targets()...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrVisitaNoEncontrada
		}
		return nil, firebird.MapError(err)
	}
	return raw.hydrate()
}

// ─── Small helpers ──────────────────────────────────────────────────────────

// nullableString returns nil (SQL NULL) when s is empty, otherwise s itself.
// Used to bind Visita.Nota(), which is "" when NOTA has no value.
func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullableInt returns nil (SQL NULL) when p is nil, otherwise the pointed-to
// value. Used to bind Visita.ImpteDoctoCCID().
func nullableInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

// nullableUUID returns nil (SQL NULL) when p is nil, otherwise its text.
func nullableUUID(p *uuid.UUID) any {
	if p == nil {
		return nil
	}
	return p.String()
}

// promesaArgs are the bind values of the promesa block's three columns
// (venta, fecha, monto), all NULL when there is no block. The date is civil
// text (see Insert).
func promesaArgs(p *domain.Promesa) (any, any, any) {
	if p == nil {
		return nil, nil, nil
	}
	var venta, monto any
	if v := p.VentaID(); v != nil {
		venta = *v
	}
	if m := p.MontoCentavos(); m != nil {
		monto = *m
	}
	return venta, p.Fecha().String(), monto
}

// citaArgs are the bind values of the cita block's two columns (fecha, hora).
func citaArgs(c *domain.Cita) (any, any) {
	if c == nil {
		return nil, nil
	}
	var hora any
	if h := c.Hora(); h != nil {
		hora = h.String()
	}
	return c.Fecha().String(), hora
}

// nullInt64ToPtr unwraps a sql.NullInt64 to nil when NULL.
func nullInt64ToPtr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

// nullTimeToPtr unwraps a sql.NullTime to nil when NULL.
func nullTimeToPtr(n sql.NullTime) *time.Time {
	if !n.Valid {
		return nil
	}
	t := n.Time
	return &t
}

// nullStringToString unwraps a sql.NullString to "" when NULL.
func nullStringToString(n sql.NullString) string {
	if !n.Valid {
		return ""
	}
	return n.String
}

// nullInt32ToPtr unwraps a sql.NullInt32 to nil when NULL.
func nullInt32ToPtr(n sql.NullInt32) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int32)
	return &v
}
