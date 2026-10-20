package domain_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// Estado derivado de la tarea de oficina (spec §6.3, plan P3 Tarea 3,
// E-VIS-091). Los casos del juego compartido (057–074) son la referencia; esto
// añade bordes puntuales y propiedades sobre historiales generados.

func fc(t require.TestingT, s string) domain.FechaCivil {
	f, err := domain.ParseFechaCivil(s)
	require.NoError(t, err)
	return f
}

var creadaTarea = time.Date(2026, 10, 14, 16, 0, 0, 0, time.UTC)

func tareaBase(t *testing.T) domain.TareaCompromiso {
	t.Helper()
	return domain.TareaCompromiso{ID: "t1", VentaID: 100, Fecha: fc(t, "2026-10-20"), CreatedAt: creadaTarea}
}

func TestDerivarEstadoTarea_PagoEnElMismoInstanteNoAtiende(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	en := creadaTarea
	despues := creadaTarea.Add(time.Second)
	cuenta := domain.CuentaCompromiso{VentaID: 100, ClienteID: 10}
	got := domain.DerivarEstadoTarea(tareaBase(t),
		nil, []domain.PagoCompromiso{{ID: "p1", VentaID: 100, Instante: &en, Fecha: domain.FechaCivilDe(en, loc)}},
		cuenta, fc(t, "2026-10-19"), loc)
	assert.Equal(t, domain.EstadoDeTarea{Estado: domain.EstadoTareaPendiente}, got)

	got = domain.DerivarEstadoTarea(tareaBase(t),
		nil, []domain.PagoCompromiso{{ID: "p1", VentaID: 100, Instante: &despues, Fecha: domain.FechaCivilDe(despues, loc)}},
		cuenta, fc(t, "2026-10-19"), loc)
	assert.Equal(t, domain.EstadoTareaAtendida, got.Estado, "control positivo: un segundo después sí atiende")
}

func TestDerivarEstadoTarea_PagoAOtraVentaYVisitaDeOtroClienteNoAtienden(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	despues := creadaTarea.Add(time.Hour)
	otra := 200
	got := domain.DerivarEstadoTarea(tareaBase(t),
		[]domain.VisitaCompromiso{{ID: "v1", ClienteID: 11, VentaID: &otra, TipoVisita: string(domain.TipoVisitaNoSeEncontraba), Instante: despues}},
		[]domain.PagoCompromiso{{ID: "p1", VentaID: 200, Instante: &despues, Fecha: domain.FechaCivilDe(despues, loc)}},
		domain.CuentaCompromiso{VentaID: 100, ClienteID: 10}, fc(t, "2026-10-19"), loc)
	assert.Equal(t, domain.EstadoDeTarea{Estado: domain.EstadoTareaPendiente}, got)
}

// La venta de la tarea manda sobre cuenta.VentaID; la cuenta solo aporta el
// cliente (alcance CLIENTE, DA-6).
func TestDerivarEstadoTarea_LaVentaEsLaDeLaTarea(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	despues := creadaTarea.Add(time.Hour)
	got := domain.DerivarEstadoTarea(tareaBase(t), nil,
		[]domain.PagoCompromiso{{ID: "p1", VentaID: 100, Instante: &despues, Fecha: domain.FechaCivilDe(despues, loc)}},
		domain.CuentaCompromiso{VentaID: 999, ClienteID: 10}, fc(t, "2026-10-19"), loc)
	assert.Equal(t, domain.EstadoTareaAtendida, got.Estado)
}

// Por sale del cobrador de lo que atiende, y es una copia.
func TestDerivarEstadoTarea_PorEsElCobradorDeLoQueAtiende_EVIS091(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	despues := creadaTarea.Add(time.Hour)
	venta, cobrador := 100, 42
	visitas := []domain.VisitaCompromiso{{ID: "v1", ClienteID: 10, VentaID: &venta, TipoVisita: string(domain.TipoVisitaPideTiempo), Instante: despues, CobradorID: &cobrador}}
	got := domain.DerivarEstadoTarea(tareaBase(t), visitas, nil, domain.CuentaCompromiso{VentaID: 100, ClienteID: 10}, fc(t, "2026-10-19"), loc)
	require.NotNil(t, got.Atendida)
	require.NotNil(t, got.Atendida.Por)
	assert.Equal(t, 42, *got.Atendida.Por)
	*got.Atendida.Por = 0
	assert.Equal(t, 42, cobrador, "Por es una copia")
}

func TestDerivarEstadoTarea_NoMutaLaEntradaNiDevuelveAlias(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	i1, i2 := creadaTarea.Add(2*time.Hour), creadaTarea.Add(time.Hour)
	venta := 100
	visitas := []domain.VisitaCompromiso{
		{ID: "v2", ClienteID: 10, VentaID: &venta, TipoVisita: string(domain.TipoVisitaPideTiempo), Instante: i1},
		{ID: "v1", ClienteID: 10, VentaID: &venta, TipoVisita: string(domain.TipoVisitaPideTiempo), Instante: i2},
	}
	copia := slices.Clone(visitas)
	got := domain.DerivarEstadoTarea(tareaBase(t), visitas, nil, domain.CuentaCompromiso{VentaID: 100, ClienteID: 10}, fc(t, "2026-10-19"), loc)
	assert.Equal(t, copia, visitas)
	require.NotNil(t, got.Atendida)
	assert.Equal(t, "v1", got.Atendida.ID)
	*got.Atendida.Instante = time.Time{}
	assert.Equal(t, i2, visitas[1].Instante, "el instante informado es una copia")
}

// ─── Propiedades sobre historiales generados ─────────────────────────────────

type historialTarea struct {
	historial
	tarea  domain.TareaCompromiso
	cuenta domain.CuentaCompromiso
}

func genHistorialTarea(loc *time.Location) *rapid.Generator[historialTarea] {
	return rapid.Custom(func(rt *rapid.T) historialTarea {
		h := historialTarea{historial: genHistorial(loc).Draw(rt, "h")}
		for i := range h.pagos {
			h.pagos[i].ID = fmt.Sprintf("00000000-0000-5000-8000-%012d", rapid.IntRange(0, 9).Draw(rt, "pid")*100+i)
			h.pagos[i].CobradorID = genCobrador(rt)
		}
		for i := range h.visitas {
			h.visitas[i].CobradorID = genCobrador(rt)
		}
		h.cuenta = rapid.SampledFrom(h.cuentas).Draw(rt, "cuenta")
		h.tarea = domain.TareaCompromiso{
			ID:        "00000000-0000-4000-8000-000000000001",
			VentaID:   h.cuenta.VentaID,
			Fecha:     genFecha(rt, "tfecha"),
			CreatedAt: genInstante(rt, "creada"),
		}
		if rapid.IntRange(0, 3).Draw(rt, "cancelada") == 0 {
			c := h.tarea.CreatedAt.Add(time.Duration(rapid.IntRange(0, 500).Draw(rt, "cmin")) * time.Minute)
			h.tarea.CanceladaAt = &c
		}
		return h
	})
}

func genCobrador(rt *rapid.T) *int {
	if rapid.Bool().Draw(rt, "conCobrador") {
		return nil
	}
	c := rapid.IntRange(1, 50).Draw(rt, "cobrador")
	return &c
}

func copiaCobrador(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func derivarTarea(h historialTarea) domain.EstadoDeTarea {
	return domain.DerivarEstadoTarea(h.tarea, h.visitas, h.pagos, h.cuenta, h.hoy, h.loc)
}

// oraculoAtencion es la regla de spec §6.3 escrita de la forma más ingenua:
// todos los candidatos, y el menor por (instante, id). Un pago sin hora se
// ordena al inicio de su día civil.
func oraculoAtencion(h historialTarea) *domain.AtendidaPor {
	type cand struct {
		clave time.Time
		a     domain.AtendidaPor
	}
	var cs []cand
	diaCreada := domain.FechaCivilDe(h.tarea.CreatedAt, h.loc)
	for _, p := range h.pagos {
		if p.VentaID != h.tarea.VentaID || p.Rechazado {
			continue
		}
		switch {
		case p.Instante != nil && p.Instante.After(h.tarea.CreatedAt):
			i := *p.Instante
			cs = append(cs, cand{i, domain.AtendidaPor{Tipo: domain.AtencionPago, ID: p.ID, Por: copiaCobrador(p.CobradorID), Instante: &i, Fecha: p.Fecha}})
		case p.Instante == nil && p.Fecha.Compare(diaCreada) >= 0:
			cs = append(cs, cand{p.Fecha.InicioEn(h.loc), domain.AtendidaPor{Tipo: domain.AtencionPago, ID: p.ID, Por: copiaCobrador(p.CobradorID), Fecha: p.Fecha}})
		}
	}
	for _, v := range h.visitas {
		cliente := domain.AlcanceDe(v.TipoVisita, v.Cita != nil) == domain.AlcanceCliente
		aplica := (cliente && v.ClienteID == h.cuenta.ClienteID) ||
			(!cliente && v.VentaID != nil && *v.VentaID == h.tarea.VentaID)
		if aplica && v.Instante.After(h.tarea.CreatedAt) {
			i := v.Instante
			cs = append(cs, cand{i, domain.AtendidaPor{Tipo: domain.AtencionVisita, ID: v.ID, Por: copiaCobrador(v.CobradorID), Instante: &i, Fecha: domain.FechaCivilDe(i, h.loc)}})
		}
	}
	if len(cs) == 0 {
		return nil
	}
	slices.SortStableFunc(cs, func(a, b cand) int {
		if c := a.clave.Compare(b.clave); c != 0 {
			return c
		}
		switch {
		case a.a.ID < b.a.ID:
			return -1
		case a.a.ID > b.a.ID:
			return 1
		}
		return 0
	})
	return &cs[0].a
}

func TestDerivarEstadoTarea_Propiedad_CoincideConElOraculo_EVIS091(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rapid.Check(t, func(rt *rapid.T) {
		h := genHistorialTarea(loc).Draw(rt, "ht")
		got := derivarTarea(h)
		switch a := oraculoAtencion(h); {
		case h.tarea.CanceladaAt != nil:
			assert.Equal(rt, domain.EstadoDeTarea{Estado: domain.EstadoTareaCancelada}, got)
		case a != nil:
			assert.Equal(rt, domain.EstadoDeTarea{Estado: domain.EstadoTareaAtendida, Atendida: a}, got)
		case h.tarea.Fecha.DiasHasta(h.hoy) > domain.DiasParaNoAtendida:
			assert.Equal(rt, domain.EstadoDeTarea{Estado: domain.EstadoTareaNoAtendida}, got)
		default:
			assert.Equal(rt, domain.EstadoDeTarea{Estado: domain.EstadoTareaPendiente}, got)
		}
	})
}

func TestDerivarEstadoTarea_Propiedad_ElOrdenDeEntradaNoImporta_EVIS091(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rapid.Check(t, func(rt *rapid.T) {
		h := genHistorialTarea(loc).Draw(rt, "ht")
		antes := derivarTarea(h)
		slices.Reverse(h.visitas)
		slices.Reverse(h.pagos)
		assert.Equal(rt, antes, derivarTarea(h))
	})
}

// Cancelar es la única salida que no depende del historial; un historial sin
// pagos ni visitas nunca da atendida.
func TestDerivarEstadoTarea_Propiedad_CanceladaGanaYSinHistorialNoHayAtendida_EVIS091(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rapid.Check(t, func(rt *rapid.T) {
		h := genHistorialTarea(loc).Draw(rt, "ht")
		c := h.tarea.CreatedAt.Add(time.Minute)
		h.tarea.CanceladaAt = &c
		assert.Equal(rt, domain.EstadoDeTarea{Estado: domain.EstadoTareaCancelada}, derivarTarea(h))
		h.tarea.CanceladaAt = nil
		h.visitas, h.pagos = nil, nil
		assert.NotEqual(rt, domain.EstadoTareaAtendida, derivarTarea(h).Estado)
	})
}
