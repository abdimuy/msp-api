package domain_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

func ptrS(v string) *string { return &v }
func ptrI(v int) *int       { return &v }
func ptrC(v int64) *int64   { return &v }

// E-VIS-034: una fila por regla de spec §5.2.2.
func TestNuevaPromesa_Reglas_EVIS034(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre string
		venta  *int
		fecha  *string
		monto  *int64
		err    error
	}{
		{"sin nada es sin promesa", nil, nil, nil, nil},
		{"fecha sola", nil, ptrS("2026-10-20"), nil, nil},
		{"completa", ptrI(13914738), ptrS("2026-10-20"), ptrC(15000), nil},
		{"fecha mal formada", nil, ptrS("20/10/2026"), nil, domain.ErrVisitaPromesaFechaInvalida},
		{"fecha vacía", nil, ptrS(""), nil, domain.ErrVisitaPromesaFechaInvalida},
		{"monto sin fecha", nil, nil, ptrC(15000), domain.ErrVisitaPromesaIncompleta},
		{"venta sin fecha", ptrI(1), nil, nil, domain.ErrVisitaPromesaIncompleta},
		{"monto cero", nil, ptrS("2026-10-20"), ptrC(0), domain.ErrVisitaPromesaMontoInvalido},
		{"monto negativo", nil, ptrS("2026-10-20"), ptrC(-1), domain.ErrVisitaPromesaMontoInvalido},
		{"venta cero", ptrI(0), ptrS("2026-10-20"), nil, domain.ErrVisitaPromesaVentaInvalida},
		{"venta negativa", ptrI(-5), ptrS("2026-10-20"), nil, domain.ErrVisitaPromesaVentaInvalida},
		// PROMESA_VENTA_ID es INTEGER (int32): un id que no cabe era un 500
		// del driver al escribir; es un dato inválido del cliente, 422.
		{"venta en el tope de INTEGER se acepta", ptrI(math.MaxInt32), ptrS("2026-10-20"), nil, nil},
		{"venta que no cabe en INTEGER", ptrI(math.MaxInt32 + 1), ptrS("2026-10-20"), nil, domain.ErrVisitaPromesaVentaInvalida},
		{"fecha del pasado se acepta", nil, ptrS("2019-01-01"), nil, nil},
		{"fecha muy lejana se acepta", nil, ptrS("2099-12-31"), nil, nil},
	}
	for _, tc := range casos {
		p, err := domain.NuevaPromesa(tc.venta, tc.fecha, tc.monto)
		if tc.err != nil {
			require.ErrorIs(t, err, tc.err, tc.nombre)
			assert.Nil(t, p, tc.nombre)
			continue
		}
		require.NoError(t, err, tc.nombre)
		if tc.venta == nil && tc.fecha == nil && tc.monto == nil {
			assert.Nil(t, p, "%s: sin campos no hay bloque", tc.nombre)
			continue
		}
		require.NotNil(t, p, tc.nombre)
		assert.Equal(t, *tc.fecha, p.Fecha().String(), tc.nombre)
		assert.Equal(t, tc.venta, p.VentaID(), tc.nombre)
		assert.Equal(t, tc.monto, p.MontoCentavos(), tc.nombre)
	}
}

// El orden de las reglas importa: con varios defectos, la incompleta gana a
// las de valor (es la que el teléfono puede corregir sin adivinar).
func TestNuevaPromesa_OrdenDeReglas(t *testing.T) {
	t.Parallel()
	_, err := domain.NuevaPromesa(ptrI(0), nil, ptrC(-1))
	require.ErrorIs(t, err, domain.ErrVisitaPromesaIncompleta)
	_, err = domain.NuevaPromesa(ptrI(0), ptrS("x"), ptrC(-1))
	require.ErrorIs(t, err, domain.ErrVisitaPromesaFechaInvalida)
	_, err = domain.NuevaPromesa(ptrI(0), ptrS("2026-10-20"), ptrC(-1))
	require.ErrorIs(t, err, domain.ErrVisitaPromesaMontoInvalido)
}

func TestNuevaPromesa_NoAliasaLosPunteros(t *testing.T) {
	t.Parallel()
	venta, monto := 7, int64(500)
	p, err := domain.NuevaPromesa(&venta, ptrS("2026-10-20"), &monto)
	require.NoError(t, err)
	venta, monto = 99, 1
	assert.Equal(t, 7, *p.VentaID())
	assert.Equal(t, int64(500), *p.MontoCentavos())
}

func TestNuevaCita_Reglas_EVIS034(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre string
		fecha  *string
		hora   *string
		err    error
	}{
		{"sin nada es sin cita", nil, nil, nil},
		{"fecha sola", ptrS("2026-10-18"), nil, nil},
		{"fecha y hora", ptrS("2026-10-18"), ptrS("16:30"), nil},
		{"hora sin fecha", nil, ptrS("16:30"), domain.ErrVisitaCitaIncompleta},
		{"hora mala sin fecha es incompleta", nil, ptrS("25:00"), domain.ErrVisitaCitaIncompleta},
		{"fecha mala", ptrS("2026-02-30"), nil, domain.ErrVisitaCitaInvalida},
		{"hora 25:00", ptrS("2026-10-18"), ptrS("25:00"), domain.ErrVisitaCitaInvalida},
		{"hora vacía", ptrS("2026-10-18"), ptrS(""), domain.ErrVisitaCitaInvalida},
		{"fecha del pasado se acepta", ptrS("2019-01-01"), ptrS("08:00"), nil},
	}
	for _, tc := range casos {
		c, err := domain.NuevaCita(tc.fecha, tc.hora)
		if tc.err != nil {
			require.ErrorIs(t, err, tc.err, tc.nombre)
			assert.Nil(t, c, tc.nombre)
			continue
		}
		require.NoError(t, err, tc.nombre)
		if tc.fecha == nil && tc.hora == nil {
			assert.Nil(t, c, tc.nombre)
			continue
		}
		require.NotNil(t, c, tc.nombre)
		assert.Equal(t, *tc.fecha, c.Fecha().String(), tc.nombre)
		if tc.hora == nil {
			assert.Nil(t, c.Hora(), tc.nombre)
		} else {
			require.NotNil(t, c.Hora(), tc.nombre)
			assert.Equal(t, *tc.hora, c.Hora().String(), tc.nombre)
		}
	}
}

func promesaDe(t *testing.T, venta *int, f string, monto *int64) *domain.Promesa {
	t.Helper()
	p, err := domain.NuevaPromesa(venta, &f, monto)
	require.NoError(t, err)
	return p
}

func citaCon(t *testing.T, f string, h *string) *domain.Cita {
	t.Helper()
	c, err := domain.NuevaCita(&f, h)
	require.NoError(t, err)
	return c
}

func TestIgualdadDeBloques(t *testing.T) {
	t.Parallel()
	var pn *domain.Promesa
	var cn *domain.Cita
	assert.True(t, pn.Igual(nil), "nil == nil")
	assert.True(t, cn.Igual(nil), "nil == nil")

	p := promesaDe(t, ptrI(1), "2026-10-20", ptrC(100))
	assert.False(t, pn.Igual(p), "nil != x")
	assert.False(t, p.Igual(nil), "x != nil")
	assert.True(t, p.Igual(promesaDe(t, ptrI(1), "2026-10-20", ptrC(100))), "mismo contenido, otro puntero")
	assert.False(t, p.Igual(promesaDe(t, ptrI(2), "2026-10-20", ptrC(100))), "otra venta")
	assert.False(t, p.Igual(promesaDe(t, nil, "2026-10-20", ptrC(100))), "venta nil vs venta")
	assert.False(t, p.Igual(promesaDe(t, ptrI(1), "2026-10-21", ptrC(100))), "otra fecha")
	assert.False(t, p.Igual(promesaDe(t, ptrI(1), "2026-10-20", ptrC(101))), "otro monto")
	assert.False(t, p.Igual(promesaDe(t, ptrI(1), "2026-10-20", nil)), "monto nil vs monto")

	c := citaCon(t, "2026-10-18", ptrS("16:30"))
	assert.False(t, cn.Igual(c))
	assert.False(t, c.Igual(nil))
	assert.True(t, c.Igual(citaCon(t, "2026-10-18", ptrS("16:30"))))
	assert.False(t, c.Igual(citaCon(t, "2026-10-18", ptrS("17:00"))), "misma fecha distinta hora")
	assert.False(t, c.Igual(citaCon(t, "2026-10-18", nil)), "hora nil vs hora")
	assert.False(t, c.Igual(citaCon(t, "2026-10-19", ptrS("16:30"))), "otra fecha")
	assert.True(t, citaCon(t, "2026-10-18", nil).Igual(citaCon(t, "2026-10-18", nil)), "las dos sin hora")
}

// Códigos y mensajes exactos de spec §5.2.2 (contrato con el teléfono).
func TestErroresDeCompromiso_CodigosYMensajes(t *testing.T) {
	t.Parallel()
	casos := []struct {
		err     error
		codigo  string
		mensaje string
	}{
		{domain.ErrVisitaPromesaFechaInvalida, "visita_promesa_fecha_invalida", "la fecha de la promesa no es válida"},
		{domain.ErrVisitaPromesaIncompleta, "visita_promesa_incompleta", "la promesa necesita fecha"},
		{domain.ErrVisitaPromesaMontoInvalido, "visita_promesa_monto_invalido", "el monto prometido debe ser mayor a cero"},
		{domain.ErrVisitaPromesaVentaInvalida, "visita_promesa_venta_invalida", "la venta de la promesa no es válida"},
		{domain.ErrVisitaCitaIncompleta, "visita_cita_incompleta", "la hora de la cita necesita fecha"},
		{domain.ErrVisitaCitaInvalida, "visita_cita_invalida", "la fecha u hora de la cita no es válida"},
		{domain.ErrVisitaCompromisoDistinto, "visita_compromiso_distinto", "esta visita ya tiene otro compromiso registrado"},
	}
	for _, tc := range casos {
		var ae *apperror.Error
		require.ErrorAs(t, tc.err, &ae, tc.codigo)
		assert.Equal(t, tc.codigo, ae.Code, tc.codigo)
		assert.Equal(t, tc.mensaje, ae.Message, tc.codigo)
		assert.Equal(t, apperror.KindValidation, ae.Kind, "%s es 422", tc.codigo)
	}
}
