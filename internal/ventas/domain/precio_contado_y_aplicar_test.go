package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
)

// ─── E-VEN-008: CONTADO needs precio_contado > 0 ────────────────────────────

func requireCampo(t *testing.T, err error, code, campo, nombre string) {
	t.Helper()
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, code, ae.Code)
	assert.Equal(t, apperror.KindValidation, ae.Kind)
	assert.Equal(t, nombre, ae.Fields[campo])
}

func TestE_VEN_008_CrearContado_LineaGratis(t *testing.T) {
	t.Parallel()
	p := validCrearVentaParams(t)
	p.Productos[0].Precios = lineasMontos(t, 1600, 1200, 1000)
	gratis := sueltoSinAnual(t)
	gratis.Precios = lineasMontos(t, 0, 0, 0)
	p.Productos = append(p.Productos, gratis)
	_, err := domain.CrearVenta(p)
	requireCampo(t, err, "precio_contado_requerido", "articulo", "Silla plegable")
}

func TestE_VEN_008_CrearContado_ComboSinContado(t *testing.T) {
	t.Parallel()
	p := validCrearVentaParams(t)
	p.Combos = []domain.CrearVentaComboInput{{
		ID: uuid.New(), Nombre: "Combo recámara", Precios: lineasMontos(t, 3000, 2500, 0),
		Cantidad: decimal.NewFromInt(1), AlmacenOrigen: 1, AlmacenDestino: 2,
	}}
	_, err := domain.CrearVenta(p)
	requireCampo(t, err, "precio_contado_requerido", "combo", "Combo recámara")
}

// TestE_VEN_008_CrearCredito_ContadoCeroSinCambio: the contado rule does not
// touch CREDITO — a crédito line may carry contado 0.
func TestE_VEN_008_CrearCredito_ContadoCeroSinCambio(t *testing.T) {
	t.Parallel()
	p := validCreditoParams(t)
	p.Productos[0].Precios = lineasMontos(t, 1400, 0, 0)
	_, err := domain.CrearVenta(p)
	require.NoError(t, err)
}

func TestE_VEN_008_EdicionContado_RechazaYNoToca(t *testing.T) {
	t.Parallel()
	v, err := domain.CrearVenta(validCrearVentaParams(t))
	require.NoError(t, err)
	antes := v.Montos()
	gratis := sueltoSinAnual(t)
	gratis.Precios = lineasMontos(t, 0, 0, 0)
	err = v.ReemplazarProductos(domain.ReemplazarProductosParams{
		Productos: []domain.CrearVentaProductoInput{gratis}, By: uuid.New(), Now: time.Now().UTC(),
	})
	requireCampo(t, err, "precio_contado_requerido", "articulo", "Silla plegable")
	assert.True(t, v.Montos().Equals(antes))
}

// ─── E-VEN-008: re-validation before apply, over a HYDRATED venta ──────────

// rehidratar rebuilds v from persistence with the given lines, bypassing every
// constructor rule — exactly what ventfb does for a venta stored before a rule
// existed.
func rehidratar(v *domain.Venta, combos []*domain.Combo, productos []*domain.Producto) *domain.Venta {
	a := v.Audit()
	return domain.HydrateVenta(domain.HydrateVentaParams{
		ID: v.ID(), ClienteID: v.ClienteID(), Cliente: v.Cliente(), Direccion: v.Direccion(),
		GPS: v.GPS(), FechaVenta: v.FechaVenta(), TipoVenta: v.TipoVenta(), Montos: v.Montos(),
		PlanCredito: v.PlanCredito(), DiaCobranza: v.DiaCobranza(), Nota: v.Nota(),
		Estado: v.Estado(), Situacion: v.Situacion(), Sincronizacion: v.Sincronizacion(),
		Combos: combos, Productos: productos,
		Vendedores: slices.Collect(v.Vendedores()), Imagenes: slices.Collect(v.Imagenes()),
		Version: v.Version(), CreatedAt: a.CreatedAt(), UpdatedAt: a.UpdatedAt(),
		CreatedBy: a.CreatedBy(), UpdatedBy: a.UpdatedBy(),
	})
}

func productoHidratado(nombre string, m domain.MontoSnapshot, comboID *uuid.UUID) *domain.Producto {
	return domain.HydrateProducto(domain.HydrateProductoParams{
		ID: uuid.New(), ArticuloID: 9, Articulo: nombre, Cantidad: decimal.NewFromInt(1),
		Precios: m, ComboID: comboID,
	})
}

func comboHidratado(id uuid.UUID, nombre string, m domain.MontoSnapshot) *domain.Combo {
	return domain.HydrateCombo(domain.HydrateComboParams{
		ID: id, Nombre: nombre, Precios: m, Cantidad: decimal.NewFromInt(1), AlmacenOrigen: 1, AlmacenDestino: 2,
	})
}

func TestE_VEN_008_ValidarPreciosParaAplicar(t *testing.T) {
	t.Parallel()
	credito, err := domain.CrearVenta(validCreditoParams(t))
	require.NoError(t, err)
	contado, err := domain.CrearVenta(validCrearVentaParams(t))
	require.NoError(t, err)
	comboID := uuid.New()
	sano := lineasMontos(t, 1600, 1200, 1000)

	cases := []struct {
		name      string
		base      *domain.Venta
		combos    []*domain.Combo
		productos []*domain.Producto
		code      string // "" = applies
	}{
		{"crédito sano", credito, nil, []*domain.Producto{productoHidratado("Ropero", sano, nil)}, ""},
		{"crédito viejo con línea en anual 0", credito, nil, []*domain.Producto{
			productoHidratado("Ropero", sano, nil), productoHidratado("Silla", lineasMontos(t, 0, 0, 100), nil),
		}, "precio_anual_credito_requerido"},
		{
			"crédito viejo con combo en anual 0", credito,
			[]*domain.Combo{comboHidratado(comboID, "Combo sala", lineasMontos(t, 0, 0, 50))},
			[]*domain.Producto{productoHidratado("Ropero", sano, nil), productoHidratado("Hijo", lineasMontos(t, 0, 0, 0), &comboID)},
			"precio_anual_credito_requerido",
		},
		{
			"crédito: hijo 0/0/0 bajo combo con precio pasa", credito,
			[]*domain.Combo{comboHidratado(comboID, "Combo sala", lineasMontos(t, 3000, 2500, 2000))},
			[]*domain.Producto{productoHidratado("Hijo", lineasMontos(t, 0, 0, 0), &comboID)},
			"",
		},
		{"contado viejo con línea gratis", contado, nil, []*domain.Producto{
			productoHidratado("Silla", lineasMontos(t, 0, 0, 0), nil),
		}, "precio_contado_requerido"},
		{"línea guardada con orden invertido", credito, nil, []*domain.Producto{
			productoHidratado("Silla", lineasMontos(t, 1000, 1200, 900), nil),
		}, "precio_tier_order_invalid"},
		{
			"totales guardados imposibles (E-VEN-005)", contado,
			[]*domain.Combo{comboHidratado(comboID, "Combo sala", lineasMontos(t, 0, 0, 5000))},
			[]*domain.Producto{productoHidratado("Ropero", sano, nil), productoHidratado("Hijo", lineasMontos(t, 0, 0, 0), &comboID)},
			"monto_tier_order_invalid",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v := rehidratar(tc.base, tc.combos, tc.productos)
			err := v.ValidarPreciosParaAplicar()
			if tc.code == "" {
				require.NoError(t, err)
				return
			}
			requireCode(t, err, tc.code)
		})
	}
}
