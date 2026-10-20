//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// # The tareas of the office and their download by zona (plan P3 Tarea 4)
//
// MSP_TAREAS_VISITA (migration 000069) is greenfield: every value — ID,
// CREATED_AT, UPDATED_AT, CANCELADA_AT and their authors — comes from Go
// (CLAUDE.md §1). The writes go through the same guarded transaction as the
// visitas (Repo.RunInTx, escritura_segura.go): UPDATED_AT is read from the
// repository's clock INSIDE the transaction, after a trivial read, and its
// stamp is checked before the COMMIT and restamped after a late one
// (E-VIS-056, E-VIS-094). So the safe mark of the download protects tareas
// exactly as it protects visitas.
//
// The four channels (sync, digest, ids, by-ids) share ONE WHERE,
// whereBajadaTareas (predicado.go): the zona and the window plus
// UPDATED_AT <= upper. upper is the safe mark, read by the CALLER before it
// calls (E-VIS-061); each read runs in READ COMMITTED (firebird.RunInReadTx).
// No other table is joined. Nothing deletes a row of MSP_TAREAS_VISITA:
// cancelling is an UPDATE with a new UPDATED_AT, so there are no tombstones.
//
// This file reads MSP_TAREAS_VISITA only; it never names MSP_VISITAS (that is
// what lets TestBajadaNuncaLeeNota_EVIS066 exempt it). The nota of a TAREA
// travels to the phones of the zona — decision of the owner, 2026-10-20
// (E-VIS-093) — unlike the nota of a VISITA, which never does (E-VIS-066).
// VentaParaTarea only SELECTs MSP_SALDOS_VENTAS.

// Compile-time assertions: Repo satisfies both tareas ports.
var (
	_ outbound.TareasRepo       = (*Repo)(nil)
	_ outbound.TareasBajadaRepo = (*Repo)(nil)
)

// selectTareaCols are the columns of a tarea, in scanTareaRaw's order. The
// same list serves the desktop and the download: NOTA included (E-VIS-093).
const selectTareaCols = `
	t.ID,
	t.VENTA_ID,
	t.CLIENTE_ID,
	t.ZONA_CLIENTE_ID,
	t.FECHA,
	t.HORA,
	t.NOTA,
	t.REEMPLAZA_A,
	t.CREATED_AT,
	t.CREATED_BY,
	t.UPDATED_AT,
	t.UPDATED_BY,
	t.CANCELADA_AT,
	t.CANCELADA_BY`

const insertTareaSQL = `
INSERT INTO MSP_TAREAS_VISITA (
	ID, VENTA_ID, CLIENTE_ID, ZONA_CLIENTE_ID, FECHA, HORA, NOTA, REEMPLAZA_A,
	CREATED_AT, CREATED_BY, UPDATED_AT, UPDATED_BY
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

const buscarTareaSQL = `SELECT ` + selectTareaCols + ` FROM MSP_TAREAS_VISITA t WHERE t.ID = ?`

// cancelarTareaSQL applies only while the tarea is not cancelled: a second
// cancellation changes nothing — not CANCELADA_AT, not UPDATED_AT
// (E-VIS-092).
const cancelarTareaSQL = `
UPDATE MSP_TAREAS_VISITA
SET CANCELADA_AT = ?, CANCELADA_BY = ?, UPDATED_AT = ?, UPDATED_BY = ?
WHERE ID = ? AND CANCELADA_AT IS NULL`

const existeTareaSQL = `SELECT COUNT(*) FROM MSP_TAREAS_VISITA WHERE ID = ?`

// ventaParaTareaSQL reads the cliente and the zona of a venta from the
// MSP_SALDOS_VENTAS cache, keyed by the cargo (DOCTO_CC_ID), as the desempeño
// accounts do (desempenofb/cuentas_repo.go). Read only.
const ventaParaTareaSQL = `
SELECT s.CLIENTE_ID, s.ZONA_CLIENTE_ID FROM MSP_SALDOS_VENTAS s WHERE s.DOCTO_CC_ID = ?`

// enTxConEstampaTareas is enTxConEstampa for rows of MSP_TAREAS_VISITA: the
// guarded transaction, the trivial read, THEN the clock, and the stamp
// recorded so the owner of the transaction checks it (E-VIS-094).
func (r *Repo) enTxConEstampaTareas(ctx context.Context, ids []string, fn func(ctx context.Context, q firebird.Querier, ahora time.Time) error) error {
	return r.RunInTx(ctx, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		var txID int64
		if err := q.QueryRowContext(ctx, iniciarTxSQL).Scan(&txID); err != nil {
			return firebird.MapError(err)
		}
		ahora := r.clock.Now()
		anotarEstampaTareas(ctx, ahora, ids)
		return fn(ctx, q, ahora)
	})
}

// Insertar persists a new tarea. CREATED_AT and UPDATED_AT are both the
// repository's clock read inside the transaction (the entity's own instants
// are not used: a "now" taken before the transaction would look old to the
// download). The id already stored → outbound.ErrTareaYaExiste; a
// REEMPLAZA_A that is not stored → domain.ErrTareaReemplazaInexistente.
//
// Fecha is bound as civil text 'YYYY-MM-DD' into the DATE column, without
// ToWallClock (E-VIS-014).
func (r *Repo) Insertar(ctx context.Context, t *domain.Tarea) error {
	id := t.ID().String()
	return r.enTxConEstampaTareas(ctx, []string{id}, func(ctx context.Context, q firebird.Querier, ahora time.Time) error {
		stamp := firebird.ToWallClock(ahora)
		var hora any
		if h := t.Hora(); h != nil {
			hora = h.String()
		}
		var nota any
		if n := t.Nota(); n != nil {
			nota = *n
		}
		_, err := q.ExecContext(ctx, insertTareaSQL,
			id, t.VentaID(), t.ClienteID(), t.ZonaClienteID(), t.Fecha().String(), hora, nota,
			nullableUUID(t.ReemplazaA()), stamp, t.CreatedBy().String(), stamp, t.UpdatedBy().String())
		if err == nil {
			return nil
		}
		mapped := firebird.MapError(err)
		if ae, ok := apperror.As(mapped); ok {
			switch ae.Code {
			case "firebird_unique_violation":
				return outbound.ErrTareaYaExiste
			case "firebird_fk_violation":
				return domain.ErrTareaReemplazaInexistente
			}
		}
		return mapped
	})
}

// Buscar loads one tarea; domain.ErrTareaNoEncontrada when it does not exist.
func (r *Repo) Buscar(ctx context.Context, id uuid.UUID) (*domain.Tarea, error) {
	var out *domain.Tarea
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		var raw scanTareaRaw
		err := firebird.GetQuerier(ctx, r.pool.DB).QueryRowContext(ctx, buscarTareaSQL, id.String()).Scan(raw.targets()...)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrTareaNoEncontrada
		}
		if err != nil {
			return firebird.MapError(err)
		}
		out, err = raw.hydrate()
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Cancelar cancels the tarea id on behalf of por: CANCELADA_AT/BY and
// UPDATED_AT/BY take the repository's clock read inside the transaction.
// true when it changed the row; false when it was already cancelled (nothing
// moves). domain.ErrTareaNoEncontrada when the id does not exist.
func (r *Repo) Cancelar(ctx context.Context, id, por uuid.UUID) (bool, error) {
	var cambio bool
	err := r.enTxConEstampaTareas(ctx, []string{id.String()}, func(ctx context.Context, q firebird.Querier, ahora time.Time) error {
		stamp := firebird.ToWallClock(ahora)
		n, err := execAfectadas(ctx, q, cancelarTareaSQL, stamp, por.String(), stamp, por.String(), id.String())
		if err != nil {
			return err
		}
		cambio = n > 0
		if cambio {
			return nil
		}
		var existe int
		if err := q.QueryRowContext(ctx, existeTareaSQL, id.String()).Scan(&existe); err != nil {
			return firebird.MapError(err)
		}
		if existe == 0 {
			return domain.ErrTareaNoEncontrada
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return cambio, nil
}

// VentaParaTarea returns the cliente and the zona of the venta (its cargo,
// DOCTO_CC_ID) at the moment of assigning (DA-9). Read only. A venta not in
// MSP_SALDOS_VENTAS → domain.ErrTareaVentaNoEncontrada. A NULL zona reads as
// 0, which NuevaTarea rejects (ErrTareaZonaInvalida).
func (r *Repo) VentaParaTarea(ctx context.Context, ventaID int) (int, int, error) {
	var cliente int
	var zona sql.NullInt32
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		err := firebird.GetQuerier(ctx, r.pool.DB).QueryRowContext(ctx, ventaParaTareaSQL, ventaID).Scan(&cliente, &zona)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrTareaVentaNoEncontrada
		}
		return firebird.MapError(err)
	})
	if err != nil {
		return 0, 0, err
	}
	return cliente, int(zona.Int32), nil
}

// ListarPorZona is the desktop's list: the zona predicate WITHOUT the safe
// mark (the office sees what it just assigned), cancelled included, ordered
// by FECHA and ID.
func (r *Repo) ListarPorZona(ctx context.Context, zonaID int, desde time.Time) ([]*domain.Tarea, error) {
	q := `SELECT ` + selectTareaCols + ` FROM MSP_TAREAS_VISITA t WHERE ` + predicadoTareasZona("t") +
		` ORDER BY t.FECHA, t.ID`
	return r.leerTareas(ctx, q, argsPredicadoTareas(zonaID, desde))
}

// SyncTareasPorZona returns up to limit rows of the zona's download after the
// cursor pair (cursor, afterID), ordered by (UPDATED_AT, ID), all with
// UPDATED_AT <= upper. afterID nil with a cursor counts as "" (below every
// id); afterID without a cursor is rejected. Ask limit+1 to learn has_more.
func (r *Repo) SyncTareasPorZona(ctx context.Context, zonaID int, desde time.Time, cursor *time.Time, afterID *string, limit int, upper time.Time) ([]*domain.Tarea, error) {
	if cursor == nil && afterID != nil {
		return nil, errAfterIDSinCursor
	}
	if limit < 1 {
		return nil, errLimiteBajada
	}
	q := `SELECT FIRST ? ` + selectTareaCols + ` FROM MSP_TAREAS_VISITA t WHERE ` + whereBajadaTareas("t")
	args := append([]any{limit}, argsBajadaTareas(zonaID, desde, upper)...)
	if cursor != nil {
		q += ` AND (t.UPDATED_AT > ? OR (t.UPDATED_AT = ? AND t.ID > ?))`
		c := firebird.ToWallClock(*cursor)
		args = append(args, c, c, derefID(afterID))
	}
	q += ` ORDER BY t.UPDATED_AT, t.ID`
	return r.leerTareas(ctx, q, args)
}

// DigestTareasZona returns every (ID, UPDATED_AT) of the zona's download
// under upper, ordered by ID.
func (r *Repo) DigestTareasZona(ctx context.Context, zonaID int, desde, upper time.Time) (outbound.Digest, error) {
	q := `SELECT t.ID, t.UPDATED_AT FROM MSP_TAREAS_VISITA t WHERE ` + whereBajadaTareas("t") + ` ORDER BY t.ID`
	out := outbound.Digest{Entradas: []outbound.EntradaInventario{}}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, q, argsBajadaTareas(zonaID, desde, upper)...)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id string
			var raw any
			if err := rows.Scan(&id, &raw); err != nil {
				return firebird.MapError(err)
			}
			u, err := firebird.ScanUTCTime(raw)
			if err != nil {
				return err
			}
			out.Entradas = append(out.Entradas, outbound.EntradaInventario{IDCrudo: strings.TrimSpace(id), UpdatedAt: u})
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return outbound.Digest{}, err
	}
	return out, nil
}

// IDsTareasZona returns up to limit ids of the zona's download under upper
// greater than after (compared as the database compares ID), ordered by ID,
// and whether more remain.
func (r *Repo) IDsTareasZona(ctx context.Context, zonaID int, desde, upper time.Time, after string, limit int) ([]string, bool, error) {
	if limit < 1 {
		return nil, false, errLimiteBajada
	}
	q := `SELECT FIRST ? t.ID FROM MSP_TAREAS_VISITA t WHERE ` + whereBajadaTareas("t") + ` AND t.ID > ? ORDER BY t.ID`
	args := append([]any{limit + 1}, argsBajadaTareas(zonaID, desde, upper)...)
	args = append(args, after)
	out := []string{}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, q, args...)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return firebird.MapError(err)
			}
			out = append(out, strings.TrimSpace(id))
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return nil, false, err
	}
	hayMas := len(out) > limit
	if hayMas {
		out = out[:limit]
	}
	return out, hayMas, nil
}

// ByIDsTareasZona returns the rows among ids that belong to the zona's
// download under upper — the SAME WHERE as the sync, plus ID IN (...) —
// ordered by ID. An id outside it is simply absent: the rescue channel is
// never a permissive one (COBRANZA-SYNC.md §4).
func (r *Repo) ByIDsTareasZona(ctx context.Context, zonaID int, desde, upper time.Time, ids []string) ([]*domain.Tarea, error) {
	out := []*domain.Tarea{}
	unicos := make([]string, 0, len(ids))
	vistos := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ya := vistos[id]; !ya {
			vistos[id] = struct{}{}
			unicos = append(unicos, id)
		}
	}
	if len(unicos) == 0 {
		return out, nil
	}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		for inicio := 0; inicio < len(unicos); inicio += maxIDsPorLote {
			tanda := unicos[inicio:min(inicio+maxIDsPorLote, len(unicos))]
			q := `SELECT ` + selectTareaCols + ` FROM MSP_TAREAS_VISITA t WHERE ` + whereBajadaTareas("t") +
				` AND t.ID IN (` + strings.TrimSuffix(strings.Repeat("?,", len(tanda)), ",") + `)`
			args := argsBajadaTareas(zonaID, desde, upper)
			for _, id := range tanda {
				args = append(args, id)
			}
			filas, err := r.leerTareas(ctx, q, args)
			if err != nil {
				return err
			}
			out = append(out, filas...)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID().String() < out[j].ID().String() })
	return out, nil
}

// leerTareas runs q (selectTareaCols) in a READ COMMITTED read transaction —
// or the caller's, when ctx carries one.
func (r *Repo) leerTareas(ctx context.Context, q string, args []any) ([]*domain.Tarea, error) {
	out := []*domain.Tarea{}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, q, args...)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var raw scanTareaRaw
			if err := rows.Scan(raw.targets()...); err != nil {
				return firebird.MapError(err)
			}
			t, err := raw.hydrate()
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// scanTareaRaw mirrors selectTareaCols. FECHA is a DATE holding a civil date:
// formatted as the driver hands it, never through ScanUTCTime (E-VIS-014).
// The instants are TIMESTAMP wall-clock values read with ScanUTCTime.
type scanTareaRaw struct {
	id, createdBy, updatedBy string
	ventaID, clienteID, zona int
	fechaRaw                 any
	hora, nota               sql.NullString
	reemplazaA, canceladaBy  sql.NullString
	createdAtRaw             any
	updatedAtRaw             any
	canceladaAtRaw           any
}

func (s *scanTareaRaw) targets() []any {
	return []any{
		&s.id, &s.ventaID, &s.clienteID, &s.zona, &s.fechaRaw, &s.hora, &s.nota, &s.reemplazaA,
		&s.createdAtRaw, &s.createdBy, &s.updatedAtRaw, &s.updatedBy, &s.canceladaAtRaw, &s.canceladaBy,
	}
}

func errTareaIlegible(campo string, err error) error {
	return apperror.NewInternal("tarea_fila_ilegible", "tarea ilegible en la base de datos").
		WithField("campo", campo).WithError(err)
}

func (s *scanTareaRaw) hydrate() (*domain.Tarea, error) {
	id, err := uuid.Parse(strings.TrimSpace(s.id))
	if err != nil {
		return nil, errTareaIlegible("id", err)
	}
	fechaTxt, ok := fechaCivilCruda(s.fechaRaw)
	if !ok || fechaTxt == nil {
		return nil, errTareaIlegible("fecha", nil)
	}
	fecha, err := domain.ParseFechaCivil(*fechaTxt)
	if err != nil {
		return nil, errTareaIlegible("fecha", err)
	}
	var hora *domain.HoraCivil
	if s.hora.Valid {
		h, err := domain.ParseHoraCivil(strings.TrimSpace(s.hora.String))
		if err != nil {
			return nil, errTareaIlegible("hora", err)
		}
		hora = &h
	}
	var nota *string
	if s.nota.Valid {
		n := s.nota.String
		nota = &n
	}
	reemplazaA, err := uuidNulo(s.reemplazaA, "reemplaza_a")
	if err != nil {
		return nil, err
	}
	canceladaBy, err := uuidNulo(s.canceladaBy, "cancelada_by")
	if err != nil {
		return nil, err
	}
	createdBy, err := uuid.Parse(strings.TrimSpace(s.createdBy))
	if err != nil {
		return nil, errTareaIlegible("created_by", err)
	}
	updatedBy, err := uuid.Parse(strings.TrimSpace(s.updatedBy))
	if err != nil {
		return nil, errTareaIlegible("updated_by", err)
	}
	createdAt, err := firebird.ScanUTCTime(s.createdAtRaw)
	if err != nil {
		return nil, err
	}
	updatedAt, err := firebird.ScanUTCTime(s.updatedAtRaw)
	if err != nil {
		return nil, err
	}
	canc, err := firebird.ScanNullUTCTime(s.canceladaAtRaw)
	if err != nil {
		return nil, err
	}
	return domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: id, VentaID: s.ventaID, ClienteID: s.clienteID, ZonaClienteID: s.zona,
		Fecha: fecha, Hora: hora, Nota: nota, ReemplazaA: reemplazaA,
		CreatedAt: createdAt, CreatedBy: createdBy, UpdatedAt: updatedAt, UpdatedBy: updatedBy,
		CanceladaAt: nullTimeToPtr(canc), CanceladaBy: canceladaBy,
	}), nil
}

func uuidNulo(n sql.NullString, campo string) (*uuid.UUID, error) {
	if !n.Valid {
		return nil, nil //nolint:nilnil // NULL es "sin valor", no un error
	}
	u, err := uuid.Parse(strings.TrimSpace(n.String))
	if err != nil {
		return nil, errTareaIlegible(campo, err)
	}
	return &u, nil
}
