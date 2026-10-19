//nolint:misspell // vocabulario español por convención del proyecto.
package visitas

import "github.com/abdimuy/msp-api/internal/visitas/domain"

// CompromisoToContract proyecta un domain.CompromisoVigente al contrato. La
// columna sale de domain.ColumnaSugeridaDe: una sola regla, la del dominio.
// No comparte memoria con el dominio (Hora y MontoCentavos se copian).
func CompromisoToContract(c domain.CompromisoVigente) CompromisoVigente {
	out := CompromisoVigente{
		VentaID:  c.VentaID,
		VisitaID: c.VisitaID,
		Tipo:     string(c.Tipo),
		Estado:   EstadoCompromiso(c.Estado),
		Dia:      c.Dia.String(),
		Columna:  ColumnaSugerida(domain.ColumnaSugeridaDe(c)),
	}
	if c.Hora != nil {
		h := c.Hora.String()
		out.Hora = &h
	}
	if c.MontoCentavos != nil {
		m := *c.MontoCentavos
		out.MontoCentavos = &m
	}
	return out
}
