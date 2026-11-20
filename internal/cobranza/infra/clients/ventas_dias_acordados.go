// Package clients tiene los adaptadores del módulo cobranza hacia otros
// módulos, solo a través de sus contratos (CLAUDE.md §2).
//
//nolint:misspell // vocabulario español por convención del proyecto.
package clients

import (
	"context"

	"github.com/abdimuy/msp-api/internal/cobranza/domain"
	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/ventas"
)

type ventasDiasAcordadosClient struct {
	ventas ventas.DiasAcordadosReader
}

// NewVentasDiasAcordadosClient adapta el contrato de ventas al puerto de
// cobranza y aplica la validación del día acordado: lo que no es un día
// válido (semana fuera de los 7 nombres, mes fuera de 1..31) simplemente no
// es un acordado, nunca se corrige ni se adivina.
func NewVentasDiasAcordadosClient(r ventas.DiasAcordadosReader) outbound.DiasAcordadosReader {
	return &ventasDiasAcordadosClient{ventas: r}
}

// DiasAcordados ver outbound.DiasAcordadosReader.
func (c *ventasDiasAcordadosClient) DiasAcordados(ctx context.Context, doctoPVIDs []int) (map[int]domain.DiaAcordado, error) {
	crudos, err := c.ventas.DiasAcordadosPorDoctoPV(ctx, doctoPVIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int]domain.DiaAcordado, len(crudos))
	for pv, d := range crudos {
		if a, ok := aDominio(d); ok {
			out[pv] = a
		}
	}
	return out, nil
}

// aDominio decide cuál de los dos campos manda. La semana es lo que la app
// captura (NewSaleScreen); si trae semana válida es esa. Si no, el mes.
func aDominio(d ventas.DiaCobranzaAcordado) (domain.DiaAcordado, bool) {
	if a, ok := domain.AcordadoSemana(d.Semana); ok {
		return a, true
	}
	if d.Mes != nil {
		return domain.AcordadoMes(*d.Mes)
	}
	return domain.DiaAcordado{}, false
}
