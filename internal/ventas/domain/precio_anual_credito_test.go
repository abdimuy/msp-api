package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
)

// creditoAceptado builds a valid CREDITO venta (product 1600/1200/1000).
func creditoAceptado(t *testing.T) *domain.Venta {
	t.Helper()
	p := validCreditoParams(t)
	p.Productos[0].Precios = lineasMontos(t, 1600, 1200, 1000)
	v, err := domain.CrearVenta(p)
	require.NoError(t, err)
	return v
}

func sueltoSinAnual(t *testing.T) domain.CrearVentaProductoInput {
	t.Helper()
	one, two := 1, 2
	return domain.CrearVentaProductoInput{
		ID: uuid.New(), ArticuloID: 77, Articulo: "Silla plegable", Cantidad: decimal.NewFromInt(1),
		Precios: lineasMontos(t, 0, 0, 100), AlmacenOrigen: &one, AlmacenDestino: &two,
	}
}

func requireAnualCredito(t *testing.T, err error, campo, nombre string) {
	t.Helper()
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, "precio_anual_credito_requerido", ae.Code)
	assert.Equal(t, apperror.KindValidation, ae.Kind, "422: el middleware de intentos fallidos la captura como hoy")
	assert.Equal(t, nombre, ae.Fields[campo], "el error nombra la línea")
}

// TestE_VEN_007_CrearCredito_LineaSinAnual: the D4 shape measured in dev —
// a crédito venta with a 0/0/100 line used to be accepted and applied at $0.
func TestE_VEN_007_CrearCredito_LineaSinAnual(t *testing.T) {
	t.Parallel()
	p := validCreditoParams(t)
	p.Productos[0].Precios = lineasMontos(t, 1600, 1200, 1000)
	p.Productos = append(p.Productos, sueltoSinAnual(t))
	_, err := domain.CrearVenta(p)
	requireAnualCredito(t, err, "articulo", "Silla plegable")
}

// TestE_VEN_007_CrearContado_SinCambio: the same lines on CONTADO are accepted.
func TestE_VEN_007_CrearContado_SinCambio(t *testing.T) {
	t.Parallel()
	p := validCrearVentaParams(t)
	p.Productos[0].Precios = lineasMontos(t, 1600, 1200, 1000)
	p.Productos = append(p.Productos, sueltoSinAnual(t))
	_, err := domain.CrearVenta(p)
	require.NoError(t, err)
}

// TestE_VEN_007_EdicionCredito_RechazaYNoToca: every path that rebuilds lines
// (ReemplazarProductos, ReemplazarCombos, ReemplazarLineas) rejects a line or
// combo without anual on a crédito venta and leaves the aggregate untouched.
func TestE_VEN_007_EdicionCredito_RechazaYNoToca(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	combo := func() domain.CrearVentaComboInput {
		return domain.CrearVentaComboInput{
			ID: uuid.New(), Nombre: "Combo comedor", Precios: lineasMontos(t, 0, 0, 50),
			Cantidad: decimal.NewFromInt(1), AlmacenOrigen: 1, AlmacenDestino: 2,
		}
	}
	casos := map[string]func(v *domain.Venta) (string, string, error){
		"ReemplazarProductos": func(v *domain.Venta) (string, string, error) {
			prods := []domain.CrearVentaProductoInput{sueltoSinAnual(t)}
			return "articulo", "Silla plegable",
				v.ReemplazarProductos(domain.ReemplazarProductosParams{Productos: prods, By: uuid.New(), Now: now})
		},
		"ReemplazarCombos": func(v *domain.Venta) (string, string, error) {
			return "combo", "Combo comedor", v.ReemplazarCombos(domain.ReemplazarCombosParams{
				Combos: []domain.CrearVentaComboInput{combo()}, By: uuid.New(), Now: now,
			})
		},
		"ReemplazarLineas": func(v *domain.Venta) (string, string, error) {
			c := combo()
			return "combo", "Combo comedor", v.ReemplazarLineas(domain.ReemplazarLineasParams{
				Combos:    []domain.CrearVentaComboInput{c},
				Productos: []domain.CrearVentaProductoInput{standaloneInput(t, 55, 1)},
				By:        uuid.New(), Now: now,
			})
		},
	}
	for name, editar := range casos {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := creditoAceptado(t)
			antes := v.Montos()
			campo, nombre, err := editar(v)
			requireAnualCredito(t, err, campo, nombre)
			assert.True(t, v.Montos().Equals(antes), "montos intactos")
			assert.Equal(t, 1, v.ProductosCount())
			assert.Equal(t, 0, v.CombosCount())
		})
	}
}
