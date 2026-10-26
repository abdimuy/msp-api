package domain_test

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

func TestCalcularCobro(t *testing.T) {
	t.Parallel()
	pct := decimal.RequireFromString("65.90")
	c := domain.CalcularCobro(domain.CobroSemana{
		Ventas: []domain.CobroVenta{
			{VentaID: 1, Parcialidad: dinero("150"), AbonoSemana: dinero("150"), AplicaPonderado: true},
			{VentaID: 2, Parcialidad: dinero("200"), AbonoSemana: dinero("0"), AplicaPonderado: true},
			{VentaID: 3, Parcialidad: dinero("300"), AbonoSemana: dinero("100"), AplicaPonderado: false},
		},
		PctPonderado: &pct,
	})
	assert.Equal(t, "250.00", c.Cobrado.StringFixed(2))
	assert.Equal(t, "350.00", c.Esperado.StringFixed(2))
	assert.Equal(t, "100.00", c.Falta.StringFixed(2), "esperado − cobrado")
	require.NotNil(t, c.Pct)
	assert.Equal(t, "65.90", c.Pct.StringFixed(2))

	vacio := domain.CalcularCobro(domain.CobroSemana{})
	assert.Equal(t, "0.00", vacio.Cobrado.StringFixed(2))
	assert.Equal(t, "0.00", vacio.Falta.StringFixed(2))

	sobrado := domain.CalcularCobro(domain.CobroSemana{Ventas: []domain.CobroVenta{
		{VentaID: 1, Parcialidad: dinero("150"), AbonoSemana: dinero("400"), AplicaPonderado: true},
	}})
	assert.Equal(t, "0.00", sobrado.Falta.StringFixed(2), "cobrar de más no da falta negativa")
	assert.Nil(t, vacio.Pct)
}

// E-INF-019: un porcentaje sin denominador no es "0 %" (MAYOREO: parcialidad 0 en
// todas sus ventas → rutas da "0.00").
func TestCalcularCobro_E_INF_019_SinEsperadoNoHayPct(t *testing.T) {
	t.Parallel()
	cero := decimal.RequireFromString("0.00")
	c := domain.CalcularCobro(domain.CobroSemana{PctPonderado: &cero, Ventas: []domain.CobroVenta{
		{VentaID: 1, Parcialidad: decimal.Zero, AbonoSemana: decimal.RequireFromString("500"), AplicaPonderado: true},
	}})
	assert.True(t, c.Esperado.IsZero())
	assert.Nil(t, c.Pct)
	assert.Equal(t, "500.00", c.Cobrado.StringFixed(2), "el cobrado no cambia")

	// Control positivo: con esperado > 0, pct sigue siendo el de rutas, tal cual.
	pct := decimal.RequireFromString("65.90")
	c = domain.CalcularCobro(domain.CobroSemana{PctPonderado: &pct, Ventas: []domain.CobroVenta{
		{VentaID: 1, Parcialidad: decimal.RequireFromString("150"), AbonoSemana: decimal.RequireFromString("100"), AplicaPonderado: true},
	}})
	require.NotNil(t, c.Pct)
	assert.Equal(t, "65.90", c.Pct.StringFixed(2))

	// Ninguna venta aplica: esperado 0 → null aunque rutas diga otra cosa.
	c = domain.CalcularCobro(domain.CobroSemana{PctPonderado: &pct, Ventas: []domain.CobroVenta{
		{VentaID: 1, Parcialidad: decimal.RequireFromString("150"), AplicaPonderado: false},
	}})
	assert.Nil(t, c.Pct)
}
