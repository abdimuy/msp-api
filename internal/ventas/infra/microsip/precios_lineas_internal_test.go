package microsip

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

func monto(anual, corto, contado int64) domain.MontoSnapshot {
	return domain.HydrateMontoSnapshot(decimal.NewFromInt(anual), decimal.NewFromInt(corto), decimal.NewFromInt(contado))
}

// ventaConCombo hydrates a venta with one combo (priced 3000/2500/2000) whose
// only child carries childPrecios, plus one healthy standalone producto.
// Hydration skips the domain rules on purpose: the writer guard must hold on
// its own.
func ventaConCombo(tipo domain.TipoVenta, childPrecios domain.MontoSnapshot) (*domain.Venta, uuid.UUID) {
	comboID := uuid.New()
	one, two := 1, 2
	return domain.HydrateVenta(domain.HydrateVentaParams{
		ID: uuid.New(), TipoVenta: tipo,
		Combos: []*domain.Combo{domain.HydrateCombo(domain.HydrateComboParams{
			ID: comboID, Nombre: "Combo sala", Precios: monto(3000, 2500, 2000),
			Cantidad: decimal.NewFromInt(1), AlmacenOrigen: 1, AlmacenDestino: 2,
		})},
		Productos: []*domain.Producto{
			domain.HydrateProducto(domain.HydrateProductoParams{
				ID: uuid.New(), ArticuloID: 10, Articulo: "Ropero", Cantidad: decimal.NewFromInt(1),
				Precios: monto(1600, 1200, 1000), AlmacenOrigen: &one, AlmacenDestino: &two,
			}),
			domain.HydrateProducto(domain.HydrateProductoParams{
				ID: uuid.New(), ArticuloID: 11, Articulo: "Sofá del combo", Cantidad: decimal.NewFromInt(1),
				Precios: childPrecios, ComboID: &comboID,
			}),
		},
	}), comboID
}

func requireLineaCero(t *testing.T, err error, campo, nombre string) {
	t.Helper()
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, "linea_precio_cero_al_aplicar", ae.Code)
	assert.Equal(t, apperror.KindValidation, ae.Kind)
	assert.Equal(t, nombre, ae.Fields[campo])
}

// TestE_VEN_009_ValidarPreciosDeLineas covers both juegos flag states. Off
// (JuegosPorCombo nil): the combo child is flattened to ROL='N' with its own
// price, so a child at 0 in the venta's tier is rejected. On (combo mapped):
// the child is a ROL='C' component at price 0 by design and passes; the
// ROL='J' parent at 0 is rejected.
func TestE_VEN_009_ValidarPreciosDeLineas(t *testing.T) {
	t.Parallel()
	t.Run("juegos apagado: hijo en anual 0 en crédito se rechaza", func(t *testing.T) {
		t.Parallel()
		v, _ := ventaConCombo(domain.TipoVentaCredito, monto(0, 0, 500))
		requireLineaCero(t, validarPreciosDeLineas(outbound.MicrosipVentaInput{Venta: v}), "articulo", "Sofá del combo")
	})
	t.Run("juegos apagado: hijo en contado 0 en contado se rechaza", func(t *testing.T) {
		t.Parallel()
		v, _ := ventaConCombo(domain.TipoVentaContado, monto(900, 800, 0))
		requireLineaCero(t, validarPreciosDeLineas(outbound.MicrosipVentaInput{Venta: v}), "articulo", "Sofá del combo")
	})
	t.Run("juegos apagado: hijo con precio del tipo pasa (control)", func(t *testing.T) {
		t.Parallel()
		v, _ := ventaConCombo(domain.TipoVentaCredito, monto(900, 0, 0))
		require.NoError(t, validarPreciosDeLineas(outbound.MicrosipVentaInput{Venta: v}))
		v, _ = ventaConCombo(domain.TipoVentaContado, monto(0, 0, 700))
		require.NoError(t, validarPreciosDeLineas(outbound.MicrosipVentaInput{Venta: v}))
	})
	t.Run("juegos encendido: hijo 0/0/0 es componente ROL=C y pasa", func(t *testing.T) {
		t.Parallel()
		for _, tipo := range []domain.TipoVenta{domain.TipoVentaCredito, domain.TipoVentaContado} {
			v, comboID := ventaConCombo(tipo, monto(0, 0, 0))
			in := outbound.MicrosipVentaInput{Venta: v, JuegosPorCombo: map[uuid.UUID]int{comboID: 555}}
			require.NoError(t, validarPreciosDeLineas(in), tipo)
		}
	})
	t.Run("juegos encendido: combo padre ROL=J en 0 se rechaza", func(t *testing.T) {
		t.Parallel()
		comboID := uuid.New()
		v := domain.HydrateVenta(domain.HydrateVentaParams{
			ID: uuid.New(), TipoVenta: domain.TipoVentaCredito,
			Combos: []*domain.Combo{domain.HydrateCombo(domain.HydrateComboParams{
				ID: comboID, Nombre: "Combo gratis", Precios: monto(0, 0, 50), Cantidad: decimal.NewFromInt(1),
			})},
			Productos: []*domain.Producto{domain.HydrateProducto(domain.HydrateProductoParams{
				ID: uuid.New(), ArticuloID: 11, Articulo: "Hijo", Cantidad: decimal.NewFromInt(1),
				Precios: monto(0, 0, 0), ComboID: &comboID,
			})},
		})
		in := outbound.MicrosipVentaInput{Venta: v, JuegosPorCombo: map[uuid.UUID]int{comboID: 555}}
		requireLineaCero(t, validarPreciosDeLineas(in), "combo", "Combo gratis")
	})
	t.Run("producto suelto en 0 se rechaza en ambos estados", func(t *testing.T) {
		t.Parallel()
		one, two := 1, 2
		v := domain.HydrateVenta(domain.HydrateVentaParams{
			ID: uuid.New(), TipoVenta: domain.TipoVentaContado,
			Productos: []*domain.Producto{domain.HydrateProducto(domain.HydrateProductoParams{
				ID: uuid.New(), ArticuloID: 12, Articulo: "Silla", Cantidad: decimal.NewFromInt(1),
				Precios: monto(0, 0, 0), AlmacenOrigen: &one, AlmacenDestino: &two,
			})},
		})
		requireLineaCero(t, validarPreciosDeLineas(outbound.MicrosipVentaInput{Venta: v}), "articulo", "Silla")
		requireLineaCero(t, validarPreciosDeLineas(outbound.MicrosipVentaInput{Venta: v, JuegosPorCombo: map[uuid.UUID]int{}}), "articulo", "Silla")
	})
}

// TestE_VEN_009_Aplicar_RechazaAntesDeTocarLaBase: Aplicar returns the error
// before its first database access — the writer is built with a nil pool, so
// reaching any query would panic.
func TestE_VEN_009_Aplicar_RechazaAntesDeTocarLaBase(t *testing.T) {
	t.Parallel()
	v, _ := ventaConCombo(domain.TipoVentaCredito, monto(0, 0, 500))
	w := &VentaWriter{}
	_, err := w.Aplicar(t.Context(), outbound.MicrosipVentaInput{Venta: v})
	requireLineaCero(t, err, "articulo", "Sofá del combo")
}
