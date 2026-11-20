//nolint:misspell // cobranza vocabulary is Spanish per project convention.
package app

import (
	"context"
	"sort"
	"time"

	"github.com/abdimuy/msp-api/internal/cobranza/domain"
	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// DiaDeCobroResultado es la respuesta del día de cobro de una zona.
type DiaDeCobroResultado struct {
	CalculadoEn time.Time
	Ventas      []domain.VentaDiaCobro
}

// WithDiaCobro cablea las dependencias del día de cobro. oficina es la zona
// horaria del negocio (America/Mexico_City).
func (s *Service) WithDiaCobro(repo outbound.DiaCobroRepo, acordados outbound.DiasAcordadosReader, oficina *time.Location) {
	s.diaCobro, s.acordados, s.oficina = repo, acordados, oficina
}

// DiaDeCobro calcula, para las ventas de la zona (el mismo conjunto que
// /sync/ventas/zona con su ventana por defecto), el día acordado y la
// estimación "suele pagar". Solo lectura: no toca el sync ni escribe.
// Una venta sin acordado y sin estimación no se incluye.
func (s *Service) DiaDeCobro(ctx context.Context, zonaID int) (DiaDeCobroResultado, error) {
	if s.diaCobro == nil || s.acordados == nil || s.oficina == nil {
		return DiaDeCobroResultado{}, apperror.NewInternal(
			"dia_cobro_deps_missing", "dependencias del día de cobro no inicializadas")
	}
	ahora := s.clock.Now().UTC()
	desde := ResolveSyncDesde(time.Time{}, s.clock)
	pagosDesde := ahora.AddDate(0, -domain.MesesHistorialDiaCobro, 0)

	ventas, err := s.diaCobro.VentasDeZona(ctx, zonaID, desde)
	if err != nil {
		return DiaDeCobroResultado{}, err
	}
	pagos, err := s.diaCobro.PagosCobradosPorVenta(ctx, zonaID, desde, pagosDesde)
	if err != nil {
		return DiaDeCobroResultado{}, err
	}
	pvIDs := make([]int, 0, len(ventas))
	for _, v := range ventas {
		if v.DoctoPVID != nil {
			pvIDs = append(pvIDs, *v.DoctoPVID)
		}
	}
	acordados, err := s.acordados.DiasAcordados(ctx, pvIDs)
	if err != nil {
		return DiaDeCobroResultado{}, err
	}

	out := make([]domain.VentaDiaCobro, 0, len(ventas))
	for _, v := range ventas {
		var acordado *domain.DiaAcordado
		if v.DoctoPVID != nil {
			if a, ok := acordados[*v.DoctoPVID]; ok {
				acordado = &a
			}
		}
		est := domain.EstimarDiaDeCobro(pagos[v.DoctoCCID], v.Mensual, s.oficina)
		if item, enviar := domain.ArmarVentaDiaCobro(v.DoctoCCID, acordado, est); enviar {
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DoctoCCID < out[j].DoctoCCID })
	return DiaDeCobroResultado{CalculadoEn: ahora, Ventas: out}, nil
}
