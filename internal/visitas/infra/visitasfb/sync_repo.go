//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// # The visitas download by zona (P2 Tarea 10, spec §5.4)
//
// Four channels — sync, digest, ids and by-ids — read MSP_VISITAS with ONE
// WHERE, whereBajada: the predicate of spec §5.4.2 plus the safe mark
// (UPDATED_AT <= ahora − N, E-VIS-056). For the same zona and the same desde
// they deliver the same set (I4, TestE2E_ParidadCanales_Visitas). No
// enrichment table is joined: delivering a visita can never depend on its
// cliente, its zona or its venta existing (COBRANZA-SYNC.md:211-214). Nothing
// here — or anywhere in the module — deletes a row of MSP_VISITAS, so there
// are no tombstones (spec §5.4.7).
//
// The contract of E-VIS-061, kept in every channel: the mark is read BEFORE
// the transaction begins, and the page is read in READ COMMITTED
// (firebird.RunInReadTx). A snapshot opened before the mark would miss a
// commit that landed between its BEGIN and the mark, after the mark had
// already passed that row's stamp.

// selectVisitaZonaCols is selectVisitaCols for the download, with NOTA read
// as NULL: the free-text nota of a visita does NOT travel in the download
// (gate "después" of T10, provisional decision pending the owner — it may
// carry personal data and the agenda does not need it). Same positions, so
// scanVisitaRaw hydrates it unchanged with an empty nota. Everything else —
// compromiso, fecha, tipo, cuenta, lat/lng, cobrador — does travel.
const selectVisitaZonaCols = `
	ID,
	COBRADOR,
	COBRADOR_ID,
	FECHA,
	FORMA_COBRO_ID,
	LAT,
	LNG,
	CAST(NULL AS VARCHAR(1)) AS NOTA,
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

// Compile-time assertion: Repo satisfies the download port.
var _ outbound.BajadaVisitasRepo = (*Repo)(nil)

var (
	errAfterIDSinCursor = apperror.NewValidation(
		"visitas_sync_after_id_sin_cursor", "after_id requiere cursor",
	)
	errLimiteBajada = errors.New("visitasfb: limit de la bajada fuera de rango")
)

// marcaBajada is the safe mark of one read of the download. sinMarca (tests
// only, WithMarcaApagadaParaPruebas) turns it into Upper = ahora — the
// positive control of E-VIS-013.
func (r *Repo) marcaBajada() MarcaSegura {
	if r.sinMarca {
		return MarcaSeguraEn(r.clock.Now(), 0)
	}
	return r.LeerMarcaSegura()
}

const syncPorZonaBaseSQL = `SELECT FIRST ? ` + selectVisitaZonaCols + ` FROM MSP_VISITAS v WHERE `

// SyncPorZona returns up to limit rows of the zona's download after cursor,
// ordered by (UPDATED_AT, ID) — the cursor pair (spec §5.4.3). It asks
// Firebird for limit+1 rows to tell has_more without a second query.
//
// The cursor of the answer comes from CursorTrasPagina: after a page with
// rows, the (UPDATED_AT, ID) of its last row; after an empty page, the cursor
// received with AfterID nil — "no new position" (COBRANZA-SYNC.md §2). An
// AfterID without a cursor is rejected: no path may leave CURSOR null with
// AFTER_ID set. With a cursor and no AfterID, AfterID counts as "", which is
// below every id.
func (r *Repo) SyncPorZona(ctx context.Context, zonaID int, desde time.Time, cursor outbound.CursorBajada, limit int) (outbound.PaginaBajada, error) {
	if cursor.UpdatedAt == nil && cursor.AfterID != nil {
		return outbound.PaginaBajada{}, errAfterIDSinCursor
	}
	if limit < 1 {
		return outbound.PaginaBajada{}, errLimiteBajada
	}
	marca := r.marcaBajada() // E-VIS-061: ANTES del BEGIN
	q := syncPorZonaBaseSQL + whereBajada("v")
	args := append([]any{limit + 1}, argsBajada(zonaID, desde, marca)...)
	if cursor.UpdatedAt != nil {
		q += ` AND (v.UPDATED_AT > ? OR (v.UPDATED_AT = ? AND v.ID > ?))`
		c := firebird.ToWallClock(*cursor.UpdatedAt)
		args = append(args, c, c, derefID(cursor.AfterID))
	}
	q += ` ORDER BY v.UPDATED_AT, v.ID`

	filas, err := r.leerFilasBajada(ctx, q, args)
	if err != nil {
		return outbound.PaginaBajada{}, err
	}
	hayMas := len(filas) > limit
	if hayMas {
		filas = filas[:limit]
	}
	var ultima *PosicionCursor
	if n := len(filas); n > 0 {
		ultima = &PosicionCursor{UpdatedAt: filas[n-1].UpdatedAt, ID: filas[n-1].IDCrudo}
	}
	nuevo, err := CursorTrasPagina(cursor, ultima, marca)
	if err != nil {
		return outbound.PaginaBajada{}, err
	}
	return outbound.PaginaBajada{Items: filas, Cursor: nuevo, HasMore: hayMas, Ahora: marca.Ahora, Upper: marca.Upper}, nil
}

const digestZonaBaseSQL = `SELECT v.ID, v.UPDATED_AT FROM MSP_VISITAS v WHERE `

// DigestZona returns every (ID, UPDATED_AT) of the zona's download under one
// mark. The hash is computed by the app layer from these values with the
// same formatter the sync's items use.
func (r *Repo) DigestZona(ctx context.Context, zonaID int, desde time.Time) (outbound.InventarioBajada, error) {
	marca := r.marcaBajada() // E-VIS-061: ANTES del BEGIN
	q := digestZonaBaseSQL + whereBajada("v") + ` ORDER BY v.ID`
	var out []outbound.EntradaInventario
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, q, argsBajada(zonaID, desde, marca)...)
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
			out = append(out, outbound.EntradaInventario{IDCrudo: strings.TrimSpace(id), UpdatedAt: u})
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return outbound.InventarioBajada{}, err
	}
	return outbound.InventarioBajada{Entradas: out, Ahora: marca.Ahora, Upper: marca.Upper}, nil
}

const idsZonaBaseSQL = `SELECT FIRST ? v.ID FROM MSP_VISITAS v WHERE `

// IDsZona returns up to limit ids of the zona's download greater than after
// (compared as the database compares MSP_VISITAS.ID), ordered by ID.
func (r *Repo) IDsZona(ctx context.Context, zonaID int, desde time.Time, after string, limit int) ([]string, bool, error) {
	if limit < 1 {
		return nil, false, errLimiteBajada
	}
	marca := r.marcaBajada() // E-VIS-061: ANTES del BEGIN
	q := idsZonaBaseSQL + whereBajada("v") + ` AND v.ID > ? ORDER BY v.ID`
	args := append([]any{limit + 1}, argsBajada(zonaID, desde, marca)...)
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

const byIDsZonaBaseSQL = `SELECT ` + selectVisitaZonaCols + ` FROM MSP_VISITAS v WHERE `

// ByIDsZona returns the rows among ids that belong to the zona's download —
// the SAME WHERE as the sync, plus ID IN (...) — ordered by ID. An id outside
// it (another zona, out of the window, above the mark, unknown) is absent:
// this is the rescue channel, never a permissive one (COBRANZA-SYNC.md §4,
// incident 3). ids are matched as the text the phone received.
func (r *Repo) ByIDsZona(ctx context.Context, zonaID int, desde time.Time, ids []string) ([]outbound.VisitaBajada, error) {
	out := []outbound.VisitaBajada{}
	if len(ids) == 0 {
		return out, nil
	}
	marca := r.marcaBajada() // E-VIS-061: ANTES del BEGIN
	unicos := make([]string, 0, len(ids))
	vistos := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, ya := vistos[id]; !ya {
			vistos[id] = struct{}{}
			unicos = append(unicos, id)
		}
	}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		for inicio := 0; inicio < len(unicos); inicio += maxIDsPorLote {
			tanda := unicos[inicio:min(inicio+maxIDsPorLote, len(unicos))]
			q := byIDsZonaBaseSQL + whereBajada("v") +
				` AND v.ID IN (` + strings.TrimSuffix(strings.Repeat("?,", len(tanda)), ",") + `)`
			args := argsBajada(zonaID, desde, marca)
			for _, id := range tanda {
				args = append(args, id)
			}
			filas, err := r.leerFilasBajada(ctx, q, args)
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
	sort.Slice(out, func(i, j int) bool { return out[i].IDCrudo < out[j].IDCrudo })
	return out, nil
}

// leerFilasBajada runs q (selectVisitaZonaCols) in a READ COMMITTED read
// transaction — or the caller's, when ctx carries one — and hydrates each row
// with the same scan as FindByID. IDCrudo keeps the database text of the id.
func (r *Repo) leerFilasBajada(ctx context.Context, q string, args []any) ([]outbound.VisitaBajada, error) {
	out := []outbound.VisitaBajada{}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, q, args...)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var raw scanVisitaRaw
			if err := rows.Scan(raw.targets()...); err != nil {
				return firebird.MapError(err)
			}
			v, err := raw.hydrate()
			if err != nil {
				return err
			}
			u := v.UpdatedAt()
			if u == nil { // imposible: whereBajada exige UPDATED_AT IS NOT NULL
				return apperror.NewInternal("visitas_bajada_sin_updated_at", "visita sin updated_at en la bajada")
			}
			out = append(out, outbound.VisitaBajada{Visita: v, IDCrudo: strings.TrimSpace(raw.id), UpdatedAt: *u})
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
