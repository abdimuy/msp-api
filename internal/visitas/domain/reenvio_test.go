package domain_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ─── Helpers ─────────────────────────────────────────────────────────────────

func rehidratarBase() domain.RehydrateVisitaParams {
	impte := 918273
	return domain.RehydrateVisitaParams{
		ID:             uuid.MustParse("6f2a5c2e-2c8b-4c1a-9b7e-1a2b3c4d5e6f"),
		Cobrador:       "Juan Pérez Gómez",
		CobradorID:     501,
		Fecha:          time.Date(2026, 10, 16, 17, 0, 0, 0, time.UTC),
		FormaCobroID:   1,
		Lat:            19.4,
		Lng:            -99.1332,
		Nota:           "regreso el lunes",
		TipoVisita:     string(domain.TipoVisitaPideTiempo),
		ZonaClienteID:  12,
		ClienteID:      24037,
		ImpteDoctoCCID: &impte,
	}
}

func visitaDePrueba(t *testing.T, p *domain.Promesa, c *domain.Cita) *domain.Visita {
	t.Helper()
	r := rehidratarBase()
	r.Promesa, r.Cita = p, c
	return domain.RehydrateVisita(r)
}

func visitaCon(t *testing.T, cambiar func(*domain.RehydrateVisitaParams)) *domain.Visita {
	t.Helper()
	r := rehidratarBase()
	cambiar(&r)
	return domain.RehydrateVisita(r)
}

func visitaConNota(t *testing.T, nota string) *domain.Visita {
	t.Helper()
	return visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Nota = nota })
}

func promesa(t *testing.T, f string) *domain.Promesa {
	t.Helper()
	return promesaDe(t, ptrI(13914738), f, ptrC(15000))
}

func citaDe(t *testing.T, f, h string) *domain.Cita {
	t.Helper()
	if h == "" {
		return citaCon(t, f, nil)
	}
	return citaCon(t, f, &h)
}

// ─── Tabla 5.2.3 (E-VIS-035) ─────────────────────────────────────────────────

func TestReenvio_Tabla523_EVIS035(t *testing.T) {
	t.Parallel()
	base := visitaDePrueba(t, nil, nil)
	prom := visitaDePrueba(t, promesa(t, "2026-10-20"), nil)
	prom2 := visitaDePrueba(t, promesa(t, "2026-10-21"), nil)
	cita := visitaDePrueba(t, nil, citaDe(t, "2026-10-18", "16:30"))
	casos := []struct {
		nombre              string
		existente, entrante *domain.Visita
		esperado            domain.DecisionReenvio
	}{
		{"bloque nulo, llega promesa: rellena", base, prom, domain.DecisionReenvio{RellenarPromesa: true}},
		{"bloque nulo, llega cita: rellena", base, cita, domain.DecisionReenvio{RellenarCita: true}},
		{
			"bloque nulo, llegan los dos: rellena los dos", base,
			visitaDePrueba(t, promesa(t, "2026-10-20"), citaDe(t, "2026-10-18", "16:30")),
			domain.DecisionReenvio{RellenarPromesa: true, RellenarCita: true},
		},
		{"ninguno trae nada: nada", base, base, domain.DecisionReenvio{}},
		{"bloque igual: nada", prom, prom, domain.DecisionReenvio{}},
		{"cita igual: nada", cita, visitaDePrueba(t, nil, citaDe(t, "2026-10-18", "16:30")), domain.DecisionReenvio{}},
		{
			"promesa y cita iguales: nada",
			visitaDePrueba(t, promesa(t, "2026-10-20"), citaDe(t, "2026-10-18", "")),
			visitaDePrueba(t, promesa(t, "2026-10-20"), citaDe(t, "2026-10-18", "")),
			domain.DecisionReenvio{},
		},
		{"bloque igual en otra instancia: nada", prom, visitaDePrueba(t, promesa(t, "2026-10-20"), nil), domain.DecisionReenvio{}},
		{"bloque presente, llega ausente: nada (I10)", prom, base, domain.DecisionReenvio{}},
		{"cita presente, llega ausente: nada (I10)", cita, base, domain.DecisionReenvio{}},
		{"bloque distinto: 422", prom, prom2, domain.DecisionReenvio{Distinto: true}},
		{
			"promesa y cita independientes", prom,
			visitaDePrueba(t, promesa(t, "2026-10-20"), citaDe(t, "2026-10-18", "")),
			domain.DecisionReenvio{RellenarCita: true},
		},
		{"cita distinta por hora: 422", cita, visitaDePrueba(t, nil, citaDe(t, "2026-10-18", "17:00")), domain.DecisionReenvio{Distinto: true}},
		{"cita con hora vs sin hora: 422", cita, visitaDePrueba(t, nil, citaDe(t, "2026-10-18", "")), domain.DecisionReenvio{Distinto: true}},
		// Precisión de este dominio: el 422 no escribe nada, así que un bloque
		// distinto anula el relleno del otro (la petición entera queda en la
		// bandeja; rellenar a medias dejaría la fila con media petición).
		{
			"distinto en uno y relleno en el otro: solo 422", prom,
			visitaDePrueba(t, promesa(t, "2026-10-21"), citaDe(t, "2026-10-18", "16:30")),
			domain.DecisionReenvio{Distinto: true},
		},
	}
	for _, tc := range casos {
		assert.Equal(t, tc.esperado, domain.CompararReenvio(tc.existente, tc.entrante), tc.nombre)
	}
}

// Review Focus 3: el APK viejo reenvía sin campos de compromiso sobre una fila
// que ya tiene promesa y cita; ninguna se toca (I10, E-VIS-035).
func TestReenvio_BloqueAusenteNoBorra(t *testing.T) {
	t.Parallel()
	existente := visitaDePrueba(t, promesa(t, "2026-10-20"), citaDe(t, "2026-10-18", "16:30"))
	d := domain.CompararReenvio(existente, visitaDePrueba(t, nil, nil))
	assert.Equal(t, domain.DecisionReenvio{}, d)
	assert.False(t, d.Distinto, "la ausencia no es un compromiso distinto")
	assert.False(t, d.RellenarPromesa || d.RellenarCita, "la ausencia no es 'ponlo en nulo'")
}

func TestReenvio_BaseDistintaSoloSeReporta(t *testing.T) {
	t.Parallel()
	a := visitaConNota(t, "Café")  // NFC
	b := visitaConNota(t, "Café") // la misma nota en NFD
	require.NotEqual(t, a.Nota(), b.Nota(), "control positivo: los bytes sí difieren")
	assert.Empty(t, domain.CompararReenvio(a, b).BaseDistinta, "NFC: no es distinta")
	c := visitaConNota(t, "otra")
	assert.Equal(t, []string{"nota"}, domain.CompararReenvio(a, c).BaseDistinta)
	assert.False(t, domain.CompararReenvio(a, c).Distinto, "fase A: base distinta no bloquea (DA-12)")
	assert.False(t, domain.CompararReenvio(a, c).RellenarPromesa)
}

func TestReenvio_CadaCampoBase(t *testing.T) {
	t.Parallel()
	casos := []struct {
		campo   string
		cambiar func(*domain.RehydrateVisitaParams)
	}{
		{"cliente_id", func(r *domain.RehydrateVisitaParams) { r.ClienteID++ }},
		{"cobrador_id", func(r *domain.RehydrateVisitaParams) { r.CobradorID++ }},
		{"fecha", func(r *domain.RehydrateVisitaParams) { r.Fecha = r.Fecha.Add(time.Second) }},
		{"tipo_visita", func(r *domain.RehydrateVisitaParams) { r.TipoVisita = string(domain.TipoVisitaNoSeEncontraba) }},
		{"impte_docto_cc_id", func(r *domain.RehydrateVisitaParams) { r.ImpteDoctoCCID = ptrI(1) }},
		{"zona_cliente_id", func(r *domain.RehydrateVisitaParams) { r.ZonaClienteID++ }},
		{"forma_cobro_id", func(r *domain.RehydrateVisitaParams) { r.FormaCobroID++ }},
		{"nota", func(r *domain.RehydrateVisitaParams) { r.Nota = "otra" }},
		{"lat", func(r *domain.RehydrateVisitaParams) { r.Lat += 0.001 }},
		{"lng", func(r *domain.RehydrateVisitaParams) { r.Lng += 0.001 }},
	}
	base := visitaDePrueba(t, nil, nil)
	for _, tc := range casos {
		d := domain.CompararReenvio(base, visitaCon(t, tc.cambiar))
		assert.Equal(t, []string{tc.campo}, d.BaseDistinta, tc.campo)
		assert.False(t, d.Distinto, tc.campo)
	}
	// El nombre del cobrador NO es base (spec §5.2.3): un cambio de captura del
	// nombre no se reporta.
	d := domain.CompararReenvio(base, visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Cobrador = "Otro Nombre" }))
	assert.Empty(t, d.BaseDistinta)
	// Varios a la vez salen en orden fijo.
	d = domain.CompararReenvio(base, visitaCon(t, func(r *domain.RehydrateVisitaParams) {
		r.Nota = "x"
		r.ClienteID++
		r.Lng++
	}))
	assert.Equal(t, []string{"cliente_id", "nota", "lng"}, d.BaseDistinta)
}

func TestReenvio_FechaAlSegundoUTC(t *testing.T) {
	t.Parallel()
	base := visitaDePrueba(t, nil, nil)
	loc := cdmx(t)
	mismaEnOtraZona := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Fecha = r.Fecha.In(loc) })
	assert.Empty(t, domain.CompararReenvio(base, mismaEnOtraZona).BaseDistinta, "mismo instante en otra zona")
	conMilis := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Fecha = r.Fecha.Add(999 * time.Millisecond) })
	assert.Empty(t, domain.CompararReenvio(base, conMilis).BaseDistinta, "subsegundo no cuenta")
}

func TestReenvio_LatLngTolerancia(t *testing.T) {
	t.Parallel()
	a := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Lat = 19.4 })
	b := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Lat = 19.40000005 })
	c := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Lat = 19.4000002 })
	assert.Empty(t, domain.CompararReenvio(a, b).BaseDistinta)
	assert.Equal(t, []string{"lat"}, domain.CompararReenvio(a, c).BaseDistinta)
	d := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Lng = -99.1332 - 0.00000005 })
	e := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Lng = -99.1332 - 0.0000002 })
	assert.Empty(t, domain.CompararReenvio(a, d).BaseDistinta)
	assert.Equal(t, []string{"lng"}, domain.CompararReenvio(a, e).BaseDistinta)
}

func TestReenvio_ImpteNilEsCero(t *testing.T) {
	t.Parallel()
	conNil := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.ImpteDoctoCCID = nil })
	conCero := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.ImpteDoctoCCID = ptrI(0) })
	assert.Empty(t, domain.CompararReenvio(conNil, conCero).BaseDistinta)
	assert.Empty(t, domain.CompararReenvio(conCero, conNil).BaseDistinta)
	assert.Equal(t, []string{"impte_docto_cc_id"}, domain.CompararReenvio(conNil, visitaDePrueba(t, nil, nil)).BaseDistinta,
		"control positivo: nil contra un id real sí es distinto")
}

// ─── NewVisita con compromiso ────────────────────────────────────────────────

func TestNewVisita_ConCompromiso_EVIS035(t *testing.T) {
	t.Parallel()
	p := validParams()
	p.PromesaVentaID = ptrI(13914738)
	p.PromesaFecha = ptrS("2026-08-03")
	p.PromesaMontoCentavos = ptrC(15000)
	p.CitaFecha = ptrS("2026-07-31")
	p.CitaHora = ptrS("16:30")
	v, err := domain.NewVisita(p)
	require.NoError(t, err)
	require.NotNil(t, v.Promesa())
	assert.Equal(t, "2026-08-03", v.Promesa().Fecha().String())
	assert.Equal(t, 13914738, *v.Promesa().VentaID())
	assert.Equal(t, int64(15000), *v.Promesa().MontoCentavos())
	require.NotNil(t, v.Cita())
	assert.Equal(t, "2026-07-31", v.Cita().Fecha().String())
	assert.Equal(t, "16:30", v.Cita().Hora().String())
	require.NotNil(t, v.CreatedBy())
	assert.Equal(t, p.CreatedBy, *v.CreatedBy())
	assert.Nil(t, v.UpdatedAt(), "UPDATED_AT lo estampa el repositorio dentro de la transacción, no el constructor")
}

func TestNewVisita_SinCompromisoSigueIgual(t *testing.T) {
	t.Parallel()
	v, err := domain.NewVisita(validParams())
	require.NoError(t, err)
	assert.Nil(t, v.Promesa())
	assert.Nil(t, v.Cita())
}

func TestNewVisita_CreatedByNuloSiNoHayUsuario(t *testing.T) {
	t.Parallel()
	p := validParams()
	p.CreatedBy = uuid.Nil
	v, err := domain.NewVisita(p)
	require.NoError(t, err)
	assert.Nil(t, v.CreatedBy())
}

func TestNewVisita_ErroresDeBloque(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre  string
		cambiar func(*domain.CrearVisitaParams)
		err     error
	}{
		{"monto sin fecha", func(p *domain.CrearVisitaParams) { p.PromesaMontoCentavos = ptrC(1) }, domain.ErrVisitaPromesaIncompleta},
		{"fecha de promesa mala", func(p *domain.CrearVisitaParams) { p.PromesaFecha = ptrS("2026-8-3") }, domain.ErrVisitaPromesaFechaInvalida},
		{"monto cero", func(p *domain.CrearVisitaParams) {
			p.PromesaFecha = ptrS("2026-08-03")
			p.PromesaMontoCentavos = ptrC(0)
		}, domain.ErrVisitaPromesaMontoInvalido},
		{"venta cero", func(p *domain.CrearVisitaParams) {
			p.PromesaFecha = ptrS("2026-08-03")
			p.PromesaVentaID = ptrI(0)
		}, domain.ErrVisitaPromesaVentaInvalida},
		{"hora sin fecha", func(p *domain.CrearVisitaParams) { p.CitaHora = ptrS("10:00") }, domain.ErrVisitaCitaIncompleta},
		{"cita mala", func(p *domain.CrearVisitaParams) { p.CitaFecha = ptrS("mañana") }, domain.ErrVisitaCitaInvalida},
	}
	for _, tc := range casos {
		p := validParams()
		tc.cambiar(&p)
		v, err := domain.NewVisita(p)
		require.ErrorIs(t, err, tc.err, tc.nombre)
		assert.Nil(t, v, tc.nombre)
	}
}

// Los bloques se validan DESPUÉS de las reglas de hoy, en ese orden: una
// visita con dos defectos responde el de siempre primero (los teléfonos viejos
// no ven un código nuevo por un defecto que ya conocían).
func TestNewVisita_ReglasDeHoyAntesQueLosBloques(t *testing.T) {
	t.Parallel()
	p := validParams()
	p.ClienteID = 0
	p.PromesaMontoCentavos = ptrC(-1)
	_, err := domain.NewVisita(p)
	require.ErrorIs(t, err, domain.ErrVisitaClienteRequerido)

	p = validParams()
	p.Fecha = fixedNow.Add(72 * time.Hour)
	p.CitaHora = ptrS("10:00")
	_, err = domain.NewVisita(p)
	require.ErrorIs(t, err, domain.ErrVisitaFechaFutura)

	p = validParams()
	p.PromesaFecha = ptrS("x")
	p.CitaHora = ptrS("10:00")
	_, err = domain.NewVisita(p)
	require.ErrorIs(t, err, domain.ErrVisitaPromesaFechaInvalida, "promesa antes que cita")
}

func TestRehydrateVisita_ConCompromisoYAuditoria(t *testing.T) {
	t.Parallel()
	upd := time.Date(2026, 10, 16, 17, 0, 5, 0, time.UTC)
	by := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	r := rehidratarBase()
	r.Promesa = promesa(t, "2026-10-20")
	r.Cita = citaDe(t, "2026-10-18", "")
	r.UpdatedAt = &upd
	r.CreatedBy = &by
	v := domain.RehydrateVisita(r)
	assert.True(t, v.Promesa().Igual(promesa(t, "2026-10-20")))
	assert.True(t, v.Cita().Igual(citaDe(t, "2026-10-18", "")))
	require.NotNil(t, v.UpdatedAt())
	assert.Equal(t, upd, *v.UpdatedAt())
	require.NotNil(t, v.CreatedBy())
	assert.Equal(t, by, *v.CreatedBy())

	// Fila vieja: todo nulo, se lee igual.
	vieja := domain.RehydrateVisita(rehidratarBase())
	assert.Nil(t, vieja.Promesa())
	assert.Nil(t, vieja.Cita())
	assert.Nil(t, vieja.UpdatedAt())
	assert.Nil(t, vieja.CreatedBy())
}

func TestRehydrateVisita_NoAliasaPunteros(t *testing.T) {
	t.Parallel()
	upd := time.Date(2026, 10, 16, 17, 0, 5, 0, time.UTC)
	by := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	r := rehidratarBase()
	r.UpdatedAt = &upd
	r.CreatedBy = &by
	v := domain.RehydrateVisita(r)
	upd = upd.Add(time.Hour)
	by = uuid.Nil
	assert.Equal(t, time.Date(2026, 10, 16, 17, 0, 5, 0, time.UTC), *v.UpdatedAt())
	assert.NotEqual(t, uuid.Nil, *v.CreatedBy())
}

// Reenviar exactamente lo que ya está nunca rellena ni da 422 (E-VIS-035):
// fija las filas "igual → nada" de la tabla 5.2.3 para los dos bloques.
func TestReenvio_Propiedad_MismoContenidoNoHaceNada(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		var p *domain.Promesa
		if rapid.Bool().Draw(rt, "conPromesa") {
			f := fmt.Sprintf("2026-10-%02d", rapid.IntRange(1, 31).Draw(rt, "dp"))
			p, _ = domain.NuevaPromesa(nil, &f, nil)
		}
		var c *domain.Cita
		if rapid.Bool().Draw(rt, "conCita") {
			f := fmt.Sprintf("2026-10-%02d", rapid.IntRange(1, 31).Draw(rt, "dc"))
			c, _ = domain.NuevaCita(&f, nil)
		}
		r := rehidratarBase()
		r.Promesa, r.Cita = p, c
		a, b := domain.RehydrateVisita(r), domain.RehydrateVisita(r)
		if d := domain.CompararReenvio(a, b); !assert.ObjectsAreEqual(domain.DecisionReenvio{}, d) {
			rt.Fatalf("mismo contenido dio %+v", d)
		}
	})
}

// TestReenvio_ToleranciaExactaEsIgual_EVIS070 fija el borde: una diferencia de
// exactamente 1e-7 (la tolerancia del spec §5.2.3) no es base distinta.
// Mutante vivo de gremlins en T12 (reenvio.go:76-77, `>` → `>=`).
func TestReenvio_ToleranciaExactaEsIgual_EVIS070(t *testing.T) {
	t.Parallel()
	a := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Lat, r.Lng = 0, 0 })
	b := visitaCon(t, func(r *domain.RehydrateVisitaParams) { r.Lat, r.Lng = 1e-7, -1e-7 })
	assert.Empty(t, domain.CompararReenvio(a, b).BaseDistinta)
}

// TestReenvio_UnLadoNuloNoDecideNada_EVIS070: con cualquiera de las dos
// visitas en nil la decisión es la vacía (sin pánico). Mutante vivo de
// gremlins en T12 (reenvio.go:46, `||` → `&&`).
func TestReenvio_UnLadoNuloNoDecideNada_EVIS070(t *testing.T) {
	t.Parallel()
	v := visitaDePrueba(t, promesa(t, "2026-10-20"), nil)
	assert.Equal(t, domain.DecisionReenvio{}, domain.CompararReenvio(nil, v))
	assert.Equal(t, domain.DecisionReenvio{}, domain.CompararReenvio(v, nil))
}
