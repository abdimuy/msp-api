package app_test

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

func sp(s string) *string { return &s }

func TestPlanTexto(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tipo *string
		parc string
		fr   string
		dia  string
		want string
	}{
		{"credito completo", sp("CREDITO"), "150", "SEMANAL", "LUNES", "Crédito · $150 SEMANAL · LUNES"},
		{"parcialidad cero", sp("CREDITO"), "0", "SEMANAL", "LUNES", "Crédito · plan sin capturar"},
		{"sin frecuencia", sp("CREDITO"), "150", "", "LUNES", "Crédito · plan sin capturar"},
		{"contado", sp("CONTADO"), "150", "", "", "Contado"},
		{"minusculas", sp("credito"), "150", "SEMANAL", "LUNES", "Crédito · $150 SEMANAL · LUNES"},
		{"tipo desconocido", sp("  OTRO "), "0", "", "", "OTRO"},
		{"nil", nil, "0", "", "", "—"},
		{"decimales sin dia", sp("CREDITO"), "150.5", "MENSUAL", "", "Crédito · $150.50 MENSUAL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, app.PlanTexto(tt.tipo, decimal.RequireFromString(tt.parc), tt.fr, tt.dia))
		})
	}
}

func TestCapturadaPor(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Ana", app.CapturadaPor(outbound.Venta{CapturadoPorEmail: "a@x", Vendedores: []outbound.Vendedor{{Email: "v@x", Nombre: "Ana"}}}))
	assert.Equal(t, "a@x", app.CapturadaPor(outbound.Venta{CapturadoPorEmail: "a@x"}))
	assert.Equal(t, "a@x", app.CapturadaPor(outbound.Venta{CapturadoPorEmail: "a@x", Vendedores: []outbound.Vendedor{{Email: "v@x"}}}))
}
