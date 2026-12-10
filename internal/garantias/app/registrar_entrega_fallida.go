package app

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// RegistrarEntregaFallidaCmd is the input of "No se pudo entregar": the reason
// code from the catalog and an optional note.
type RegistrarEntregaFallidaCmd struct {
	GarantiaID        uuid.UUID
	Motivo            string
	Nota              string
	ClaveIdempotencia string
	DeviceCreatedAt   time.Time
	GPSLat            *float64
	GPSLon            *float64
}

// RegistrarEntregaFallida records a delivery visit that did not end in a
// delivery. The reason is parsed before the transaction opens; the folio stays
// in listo_entrega. It asks for the same permission as Entregar, because the
// same person who delivers is the one who reports that they could not.
func (s *Service) RegistrarEntregaFallida(ctx context.Context, cmd RegistrarEntregaFallidaCmd) (*domain.Garantia, error) {
	motivo, err := domain.ParseMotivoNoEntrega(strings.TrimSpace(cmd.Motivo))
	if err != nil {
		return nil, err
	}
	huella := huellaDe(cmd)
	return s.ejecutarFolio(ctx, cmd.GarantiaID, domain.PermisoCerrar,
		actorDe(cmd.ClaveIdempotencia, cmd.DeviceCreatedAt, cmd.GPSLat, cmd.GPSLon, huella),
		huella,
		func(_ context.Context, g *domain.Garantia, actor domain.ActorParams) error {
			return g.RegistrarEntregaFallida(motivo, cmd.Nota, actor, s.clock.Now())
		})
}
