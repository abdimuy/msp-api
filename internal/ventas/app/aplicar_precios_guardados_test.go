package app_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
)

// reemplazarGuardada swaps the stored venta for a HYDRATED copy whose lines
// never went through the constructor rules — a venta captured before
// E-VEN-007/E-VEN-008 existed.
func reemplazarGuardada(t *testing.T, h *testHarness, id uuid.UUID, productos []*domain.Producto) {
	t.Helper()
	h.ventas.mu.Lock()
	defer h.ventas.mu.Unlock()
	v := h.ventas.byID[id]
	require.NotNil(t, v)
	a := v.Audit()
	h.ventas.byID[id] = domain.HydrateVenta(domain.HydrateVentaParams{
		ID: v.ID(), ClienteID: v.ClienteID(), Cliente: v.Cliente(), Direccion: v.Direccion(),
		GPS: v.GPS(), FechaVenta: v.FechaVenta(), TipoVenta: v.TipoVenta(), Montos: v.Montos(),
		PlanCredito: v.PlanCredito(), DiaCobranza: v.DiaCobranza(), Nota: v.Nota(),
		Estado: v.Estado(), Situacion: v.Situacion(), Sincronizacion: v.Sincronizacion(),
		Productos: productos, Vendedores: slices.Collect(v.Vendedores()), Imagenes: slices.Collect(v.Imagenes()),
		Aprobacion: v.Aprobacion(), Version: v.Version(),
		CreatedAt: a.CreatedAt(), UpdatedAt: a.UpdatedAt(), CreatedBy: a.CreatedBy(), UpdatedBy: a.UpdatedBy(),
	})
}

func lineaGuardada(nombre string, anual, corto, contado int64) *domain.Producto {
	one, two := 1, 2
	return domain.HydrateProducto(domain.HydrateProductoParams{
		ID: uuid.New(), ArticuloID: 9, Articulo: nombre, Cantidad: decimal.NewFromInt(1),
		Precios:       domain.HydrateMontoSnapshot(decimal.NewFromInt(anual), decimal.NewFromInt(corto), decimal.NewFromInt(contado)),
		AlmacenOrigen: &one, AlmacenDestino: &two,
	})
}

// TestE_VEN_008_AplicarVenta_RechazaGuardadaSinPrecioDelTipo: an approved
// venta whose STORED lines break today's price rules is rejected with the
// creation code, and Microsip is never touched: neither ValidarCabe nor
// Aplicar of the writer nor the cliente writer run, and the venta stays
// unapplied.
func TestE_VEN_008_AplicarVenta_RechazaGuardadaSinPrecioDelTipo(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		seed   func(*testing.T, *testHarness) uuid.UUID
		lineas []*domain.Producto
		code   string
	}{
		{
			"crédito con línea en anual 0 (se aplicaba a $0)", seedAprobadaCredito,
			[]*domain.Producto{lineaGuardada("Ropero", 1600, 1200, 1000), lineaGuardada("Silla plegable", 0, 0, 100)},
			"precio_anual_credito_requerido",
		},
		{
			"contado con línea gratis", seedAprobadaContado,
			[]*domain.Producto{lineaGuardada("Silla plegable", 0, 0, 0)},
			"precio_contado_requerido",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h, _, writer, clienteWriter := newAplicarHarness(t)
			id := tc.seed(t, h)
			reemplazarGuardada(t, h, id, tc.lineas)

			_, err := h.svc.AplicarVenta(t.Context(), id, uuid.New())

			var ae *apperror.Error
			require.ErrorAs(t, err, &ae)
			assert.Equal(t, tc.code, ae.Code)
			assert.Equal(t, "Silla plegable", ae.Fields["articulo"])
			assert.Equal(t, 0, writer.validarCabeCalls(), "nada llegó al writer de Microsip")
			assert.Equal(t, 0, writer.callsCount(), "nada llegó al writer de Microsip")
			assert.Equal(t, 0, clienteWriter.callsCount(), "no se creó cliente en Microsip")
			v, err := h.ventas.FindByID(t.Context(), id)
			require.NoError(t, err)
			assert.False(t, v.IsAplicada())
		})
	}
}

// TestE_VEN_008_AplicarVenta_GuardadaSanaSeAplica is the control: the same
// rehydration with healthy lines applies normally.
func TestE_VEN_008_AplicarVenta_GuardadaSanaSeAplica(t *testing.T) {
	t.Parallel()
	h, _, writer, _ := newAplicarHarness(t)
	id := seedAprobadaCredito(t, h)
	reemplazarGuardada(t, h, id, []*domain.Producto{lineaGuardada("Ropero", 1600, 1200, 1000)})

	v, err := h.svc.AplicarVenta(t.Context(), id, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, 1, writer.callsCount())
	assert.True(t, v.IsAplicada())
}
