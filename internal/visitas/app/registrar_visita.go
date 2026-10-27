package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// RegistrarVisitaInput carries the business inputs for RegistrarVisita. Fecha
// is the client-captured visit timestamp, NOT the reference "now" — the
// service resolves "now" itself via its Clock port (per
// docs/module-standards/DATETIME_HANDLING.md, domain code never calls
// time.Now()).
type RegistrarVisitaInput struct {
	ID             uuid.UUID
	Cobrador       string
	CobradorID     int
	Fecha          time.Time
	FormaCobroID   int
	Lat            float64
	Lng            float64
	Nota           string
	TipoVisita     string
	ZonaClienteID  int
	ClienteID      int
	ImpteDoctoCCID *int

	// Compromiso (contrato de visitas 3, spec §5.2.2): opcionales y planos,
	// con los mismos nombres que Room. nil = no vino.
	PromesaVentaID       *int
	PromesaFecha         *string
	PromesaMontoCentavos *int64
	CitaFecha            *string
	CitaHora             *string
}

// RegistrarVisita builds and persists a new Visita. It is idempotent on ID:
// the mobile app generates the UUID offline and may retry the request freely
// — a duplicate ID returns the already-stored visita instead of an error, so
// a retried request and its original both resolve to the same success
// response.
//
// A duplicate ID goes through the reenvío table (spec §5.2.3, resolverReenvio):
// a compromiso block the server lacks is filled, one it has is never erased
// by its absence (I10), and a different one is 422
// visita_compromiso_distinto with nothing written.
func (s *Service) RegistrarVisita(ctx context.Context, in RegistrarVisitaInput, by uuid.UUID) (*domain.Visita, error) {
	now := s.clock.Now()
	v, err := domain.NewVisita(crearVisitaParams(in, by, now))
	if err != nil {
		return nil, err
	}
	s.contarFechaAtipica(ctx, v, diaDelNegocio(now))

	err = s.repo.Insert(ctx, v)
	if errors.Is(err, domain.ErrVisitaYaExiste) {
		return s.reenvioSinImagenes(ctx, v)
	}
	if err != nil {
		return nil, err
	}
	s.anunciarVisitaConfirmada()
	return v, nil
}

// reenvioSinImagenes resolves a duplicate ID on the no-photos path: load the
// stored row and let table 5.2.3 decide (fill, nothing, or 422).
func (s *Service) reenvioSinImagenes(ctx context.Context, v *domain.Visita) (*domain.Visita, error) {
	existing, err := s.repo.FindByID(ctx, v.ID())
	if err != nil {
		return nil, err
	}
	resuelta, err := s.resolverReenvio(ctx, existing, v)
	if err != nil {
		return nil, err
	}
	// Replay of an upload whose response the phone may never have seen —
	// announce it too. See anunciarVisitaConfirmada.
	s.anunciarVisitaConfirmada()
	return resuelta, nil
}

// crearVisitaParams maps the app-level input onto the domain constructor's
// params. Shared by RegistrarVisita and RegistrarVisitaConImagenes so the two
// entry points can never drift into validating different things.
func crearVisitaParams(in RegistrarVisitaInput, by uuid.UUID, now time.Time) domain.CrearVisitaParams {
	return domain.CrearVisitaParams{
		ID:             in.ID,
		Cobrador:       in.Cobrador,
		CobradorID:     in.CobradorID,
		Fecha:          in.Fecha,
		FormaCobroID:   in.FormaCobroID,
		Lat:            in.Lat,
		Lng:            in.Lng,
		Nota:           in.Nota,
		TipoVisita:     in.TipoVisita,
		ZonaClienteID:  in.ZonaClienteID,
		ClienteID:      in.ClienteID,
		ImpteDoctoCCID: in.ImpteDoctoCCID,
		CreatedBy:      by,
		Now:            now,

		PromesaVentaID:       in.PromesaVentaID,
		PromesaFecha:         in.PromesaFecha,
		PromesaMontoCentavos: in.PromesaMontoCentavos,
		CitaFecha:            in.CitaFecha,
		CitaHora:             in.CitaHora,
	}
}
