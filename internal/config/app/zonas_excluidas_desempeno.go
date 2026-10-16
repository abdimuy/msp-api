package app

import (
	"context"
	"sort"

	"github.com/google/uuid"

	configdomain "github.com/abdimuy/msp-api/internal/config/domain"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// ExcluirZonaDesempeno saca la zona de "Desempeño de cobradores" (D20).
// Idempotente: excluir una zona ya excluida no cambia nada.
func (s *Service) ExcluirZonaDesempeno(ctx context.Context, zonaID int, por uuid.UUID) (configdomain.ZonaExcluidaDesempeno, error) {
	ok, err := s.zonaCajaExistente.ZonaExiste(ctx, zonaID)
	if err != nil {
		return configdomain.ZonaExcluidaDesempeno{}, err
	}
	if !ok {
		return configdomain.ZonaExcluidaDesempeno{}, errZonaNoExiste
	}
	z, err := configdomain.NuevaZonaExcluidaDesempeno(zonaID, por, s.ahora())
	if err != nil {
		return configdomain.ZonaExcluidaDesempeno{}, err
	}
	err = s.zonasExcluidas.AgregarZonaExcluidaDesempeno(ctx, z)
	// Dos PUT simultáneos pueden leer COUNT=0 los dos (READ COMMITTED): el
	// segundo choca con la PK. La zona ya está excluida, que es lo pedido.
	if appErr, ok := apperror.As(err); ok && appErr.Code == codigoViolacionUnica {
		return z, nil
	}
	return z, err
}

// codigoViolacionUnica es el código con que firebird.MapError traduce una
// violación de PK/UNIQUE.
const codigoViolacionUnica = "firebird_unique_violation"

// QuitarZonaExcluidaDesempeno vuelve a incluir la zona. Idempotente.
func (s *Service) QuitarZonaExcluidaDesempeno(ctx context.Context, zonaID int) error {
	return s.zonasExcluidas.QuitarZonaExcluidaDesempeno(ctx, zonaID)
}

// ListarZonasExcluidasDesempeno devuelve las zonas excluidas con su nombre.
func (s *Service) ListarZonasExcluidasDesempeno(ctx context.Context) ([]configdomain.ZonaExcluidaDesempeno, error) {
	return s.zonasExcluidas.ListarZonasExcluidasDesempeno(ctx)
}

// ZonasExcluidasDesempeno cumple config.ZonasExcluidasDesempenoReader.
func (s *Service) ZonasExcluidasDesempeno(ctx context.Context) ([]int, error) {
	zs, err := s.zonasExcluidas.ListarZonasExcluidasDesempeno(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(zs))
	for _, z := range zs {
		out = append(out, z.ZonaID)
	}
	sort.Ints(out)
	return out, nil
}
