//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// # Use cases of the visitas download by zona (P2 Tarea 10, spec §5.4)
//
// They resolve `desde` — obligatory, with the server default hoy − V in the
// business zone (DA-3) applied HERE, never in a helper shared with another
// endpoint (COBRANZA-SYNC.md:218-221) — validate the cursor pair, and hand the
// SAME desde to whichever channel was asked: sync, digest, ids or by-ids (I4).
// The rows, the safe mark and the cursor are the repository's
// (visitasfb/sync_repo.go).

// RecursoEpochVisitas is MSP_CFG_SYNC_EPOCH.RECURSO of this download
// (migration 000068). This work never reads or bumps 'pagos' or 'ventas'.
const RecursoEpochVisitas = "visitas"

// Limits of the channels (plan P2, Tarea 10).
//
// MaxIDsByIDsBajada is 100, not the plan's 500 (gate "después" of T10): the
// ids travel in the query string, 37 bytes each (36-character UUID + comma).
// 100 ids ≈ 3.7 KB; 500 would be ≈ 18.5 KB, above the ~8 KB request-line
// limit typical of proxies and above IIS's default maxQueryStringLength
// (2,048). The same arithmetic set the cap of P1's GET /visitas/by-ids
// (visitashttp.maxIDsPorRequest = 100). The phone chunks its rescue in 100s.
const (
	LimiteSyncPorOmision = 500
	LimiteSyncMax        = 2000
	LimiteIDsPorOmision  = 5000
	LimiteIDsMax         = 10000
	MaxIDsByIDsBajada    = 100
)

var (
	// ErrBajadaNoConfigurada means the service was built without WithBajada. It is
	// an error and never an empty page, which a phone would read as "the zona
	// has no visitas" and prune its copy.
	ErrBajadaNoConfigurada = apperror.NewInternal(
		"visitas_bajada_no_configurada", "la bajada de visitas no está configurada",
	)
	errSyncAfterIDSinCursor = apperror.NewValidation(
		"visitas_sync_after_id_sin_cursor", "after_id requiere cursor",
	)
	errSyncAfterIDInvalido = apperror.NewValidation(
		"visitas_sync_after_id_invalido", "after_id debe ser un uuid",
	)
	errSyncLimiteInvalido = apperror.NewValidation(
		"visitas_sync_limite_invalido", "el límite de la página está fuera de rango",
	)
	errSyncIDsRequeridos = apperror.NewValidation(
		"visitas_sync_ids_requeridos", "ids es obligatorio",
	)
	errSyncIDsDemasiados = apperror.NewValidation(
		"visitas_sync_ids_demasiados", "se aceptan como máximo 100 ids",
	)
	errSyncIDInvalido = apperror.NewValidation(
		"visitas_sync_id_invalido", "cada id debe ser un uuid",
	)
)

// configBajada is what WithBajada wires. All of it or nothing.
type configBajada struct {
	repo        outbound.BajadaVisitasRepo
	epoch       outbound.SyncEpochRepo
	ventanaDias int
	loc         *time.Location
}

// WithBajada wires the download: its repository, the epoch reader (nil = the
// epoch answers 0, mechanism off), V in days (VISITAS_BAJADA_VENTANA_DIAS;
// changing it changes the WHERE and obliges an epoch bump) and the business
// zone that decides "hoy".
func WithBajada(repo outbound.BajadaVisitasRepo, epoch outbound.SyncEpochRepo, ventanaDias int, loc *time.Location) Option {
	return func(s *Service) {
		s.bajada = &configBajada{repo: repo, epoch: epoch, ventanaDias: ventanaDias, loc: loc}
	}
}

// PaginaVisitasZona is one page of the sync, ready for the transport.
type PaginaVisitasZona struct {
	Items     []outbound.VisitaBajada
	Cursor    outbound.CursorBajada
	HasMore   bool
	SyncEpoch int
	// ServerNow is "ahora" of the page's safe mark: the Go clock.
	ServerNow time.Time
}

// DigestVisitasZona is the inventory summary of the reconciler.
type DigestVisitasZona struct {
	Count        int
	Hash         string
	MaxUpdatedAt *time.Time
}

// FormatearUpdatedAt is THE wire form of updated_at in the download:
// RFC3339Nano in UTC. The sync's items, by-ids and the digest's hash use it,
// so the phone can recompute the hash from what it received.
func FormatearUpdatedAt(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// HashInventario is the digest's hash: hex SHA-256 of the lines
// "<ID>|<updated_at>" ordered by ID in bytes and joined with "\n", where
// updated_at is FormatearUpdatedAt.
func HashInventario(entradas []outbound.EntradaInventario) string {
	lineas := make([]string, 0, len(entradas))
	ordenadas := append([]outbound.EntradaInventario(nil), entradas...)
	sort.Slice(ordenadas, func(i, j int) bool { return ordenadas[i].IDCrudo < ordenadas[j].IDCrudo })
	for _, e := range ordenadas {
		lineas = append(lineas, e.IDCrudo+"|"+FormatearUpdatedAt(e.UpdatedAt))
	}
	suma := sha256.Sum256([]byte(strings.Join(lineas, "\n")))
	return hex.EncodeToString(suma[:])
}

// resolverDesde applies the server default when the phone sent none: the
// 00:00 of (hoy − V) in the business zone, hoy being the business's civil day
// of the service clock.
func (b *configBajada) resolverDesde(desde *time.Time, ahora time.Time) time.Time {
	if desde != nil {
		return desde.UTC()
	}
	return domain.DesdeBajadaPorOmision(domain.FechaCivilDe(ahora, b.loc), b.ventanaDias, b.loc)
}

// esUUIDTexto: exactly the 36-character text form (uuid.Parse alone also
// takes the urn, braced and 32-hex forms, which no row of MSP_VISITAS has).
func esUUIDTexto(s string) bool {
	if len(s) != 36 {
		return false
	}
	_, err := uuid.Parse(s)
	return err == nil
}

func limiteEn(pedido, porOmision, maximo int) (int, error) {
	switch {
	case pedido == 0:
		return porOmision, nil
	case pedido < 1 || pedido > maximo:
		return 0, errSyncLimiteInvalido.WithField("limit", pedido)
	}
	return pedido, nil
}

// SyncVisitasZona serves GET /visitas/sync/zona/{zona_id}.
func (s *Service) SyncVisitasZona(ctx context.Context, zonaID int, desde *time.Time, cursor outbound.CursorBajada, limit int) (PaginaVisitasZona, error) {
	if s.bajada == nil {
		return PaginaVisitasZona{}, ErrBajadaNoConfigurada
	}
	if cursor.UpdatedAt == nil && cursor.AfterID != nil {
		return PaginaVisitasZona{}, errSyncAfterIDSinCursor
	}
	if cursor.AfterID != nil {
		if !esUUIDTexto(*cursor.AfterID) {
			return PaginaVisitasZona{}, errSyncAfterIDInvalido
		}
	}
	lim, err := limiteEn(limit, LimiteSyncPorOmision, LimiteSyncMax)
	if err != nil {
		return PaginaVisitasZona{}, err
	}
	inicio := time.Now()
	d := s.bajada.resolverDesde(desde, s.clock.Now())
	p, err := s.bajada.repo.SyncPorZona(ctx, zonaID, d, cursor, lim)
	if err != nil {
		return PaginaVisitasZona{}, err
	}
	epoch := s.syncEpochVisitas(ctx, zonaID)
	s.logger().InfoContext(ctx, "visitas.sync.pagina",
		slog.Int("zona", zonaID),
		slog.Int("filas", len(p.Items)),
		slog.Bool("has_more", p.HasMore),
		slog.Int64("ms", time.Since(inicio).Milliseconds()),
		slog.Float64("marca_retenida_s", p.Ahora.Sub(p.Upper).Seconds()),
	)
	return PaginaVisitasZona{Items: p.Items, Cursor: p.Cursor, HasMore: p.HasMore, SyncEpoch: epoch, ServerNow: p.Ahora}, nil
}

// syncEpochVisitas never fails a page: no reader, or a failing one, is 0 —
// "mechanism off" for the phone (COBRANZA-SYNC.md §3) — and the failure is
// logged (same semantics as cobranza's Service.SyncEpoch; a copy, not an
// import).
func (s *Service) syncEpochVisitas(ctx context.Context, zonaID int) int {
	if s.bajada.epoch == nil {
		return 0
	}
	e, err := s.bajada.epoch.Efectivo(ctx, RecursoEpochVisitas, zonaID)
	if err != nil {
		s.logger().WarnContext(ctx, "visitas.sync_epoch.read_failed",
			slog.String("recurso", RecursoEpochVisitas),
			slog.Int("zona_cliente_id", zonaID),
			slog.String("error", err.Error()),
		)
		return 0
	}
	return e
}

// DigestVisitasZona serves GET /visitas/sync/zona/{zona_id}/digest.
func (s *Service) DigestVisitasZona(ctx context.Context, zonaID int, desde *time.Time) (DigestVisitasZona, error) {
	if s.bajada == nil {
		return DigestVisitasZona{}, ErrBajadaNoConfigurada
	}
	inv, err := s.bajada.repo.DigestZona(ctx, zonaID, s.bajada.resolverDesde(desde, s.clock.Now()))
	if err != nil {
		return DigestVisitasZona{}, err
	}
	out := DigestVisitasZona{Count: len(inv.Entradas), Hash: HashInventario(inv.Entradas)}
	for _, e := range inv.Entradas {
		if out.MaxUpdatedAt == nil || e.UpdatedAt.After(*out.MaxUpdatedAt) {
			u := e.UpdatedAt
			out.MaxUpdatedAt = &u
		}
	}
	return out, nil
}

// IDsVisitasZona serves GET /visitas/sync/zona/{zona_id}/ids.
func (s *Service) IDsVisitasZona(ctx context.Context, zonaID int, desde *time.Time, after string, limit int) ([]string, bool, error) {
	if s.bajada == nil {
		return nil, false, ErrBajadaNoConfigurada
	}
	lim, err := limiteEn(limit, LimiteIDsPorOmision, LimiteIDsMax)
	if err != nil {
		return nil, false, err
	}
	return s.bajada.repo.IDsZona(ctx, zonaID, s.bajada.resolverDesde(desde, s.clock.Now()), after, lim)
}

// ByIDsVisitasZona serves GET /visitas/sync/zona/{zona_id}/by-ids. ids travel
// as the text the phone sent (validated as UUIDs, never reformatted): the
// repository compares the database text.
func (s *Service) ByIDsVisitasZona(ctx context.Context, zonaID int, desde *time.Time, ids []string) ([]outbound.VisitaBajada, error) {
	if s.bajada == nil {
		return nil, ErrBajadaNoConfigurada
	}
	if len(ids) == 0 {
		return nil, errSyncIDsRequeridos
	}
	if len(ids) > MaxIDsByIDsBajada {
		return nil, errSyncIDsDemasiados.WithField("ids", len(ids))
	}
	for _, id := range ids {
		if !esUUIDTexto(id) {
			return nil, errSyncIDInvalido.WithField("id", id)
		}
	}
	return s.bajada.repo.ByIDsZona(ctx, zonaID, s.bajada.resolverDesde(desde, s.clock.Now()), ids)
}
