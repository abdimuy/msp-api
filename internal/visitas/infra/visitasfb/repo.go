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
	"strings"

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
	pool *firebird.Pool
}

// New builds a Repo wired to the given pool.
func New(pool *firebird.Pool) *Repo {
	return &Repo{pool: pool}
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
	IMPTE_DOCTO_CC_ID`

const insertVisitaSQL = `
INSERT INTO MSP_VISITAS (
	ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG,
	NOTA, TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, IMPTE_DOCTO_CC_ID
) VALUES (
	?, ?, ?, ?, ?, ?, ?,
	?, ?, ?, ?, ?
)`

const findVisitaByIDSQL = `
SELECT ` + selectVisitaCols + `
FROM MSP_VISITAS
WHERE ID = ?`

// Insert persists a new Visita. Returns domain.ErrVisitaYaExiste if the UUID
// collides with an existing row (idempotency key — the mobile app generates
// the ID offline and may safely retry the request).
func (r *Repo) Insert(ctx context.Context, v *domain.Visita) error {
	return firebird.RunInTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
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
// NOTA is nullable (sql.NullString) and IMPTE_DOCTO_CC_ID is nullable
// (sql.NullInt32); every other column is NOT NULL in MSP_VISITAS and scans
// directly. FECHA is scanned into `any` so firebird.ScanUTCTime can normalize
// the driver's wall-clock value to UTC.
//
// Text columns are NOT wrapped in COALESCE(col, empty-string-literal) on the
// SELECT — that pattern is a documented failure mode against MSP_VISITAS's
// CHARACTER SET NONE columns (see migration 000047 and the module's task
// brief).
type scanVisitaRaw struct {
	id             string
	cobrador       string
	cobradorID     int
	fechaRaw       any
	formaCobroID   int
	lat            float64
	lng            float64
	nota           sql.NullString
	tipoVisita     string
	zonaClienteID  int
	clienteID      int
	impteDoctoCCID sql.NullInt32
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
	return domain.RehydrateVisita(domain.RehydrateVisitaParams{
		ID:             id,
		Cobrador:       s.cobrador,
		CobradorID:     s.cobradorID,
		Fecha:          fecha,
		FormaCobroID:   s.formaCobroID,
		Lat:            s.lat,
		Lng:            s.lng,
		Nota:           nullStringToString(s.nota),
		TipoVisita:     s.tipoVisita,
		ZonaClienteID:  s.zonaClienteID,
		ClienteID:      s.clienteID,
		ImpteDoctoCCID: nullInt32ToPtr(s.impteDoctoCCID),
	}), nil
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
