//nolint:misspell // vocabulario español por convención del proyecto.
package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Agenda del servidor (P2 Tarea 11, spec §5.5, E-VIS-069) ─────────────────

type llamadaAgenda struct {
	canal    string
	zona     int
	desde    time.Time
	clientes []int
	ventas   []int
}

type fakeAgenda struct {
	llamadas []llamadaAgenda
	visitas  []outbound.VisitaBajada
	cuentas  []domain.CuentaCompromiso
	pagos    []domain.PagoCompromiso
	errEn    string
	err      error
}

func (f *fakeAgenda) VisitasDeAgenda(_ context.Context, zona int, desde time.Time) ([]outbound.VisitaBajada, error) {
	f.llamadas = append(f.llamadas, llamadaAgenda{canal: "visitas", zona: zona, desde: desde})
	if f.errEn == "visitas" {
		return nil, f.err
	}
	return f.visitas, nil
}

func (f *fakeAgenda) CuentasDeAgenda(_ context.Context, zona int, clientes, ventas []int) ([]domain.CuentaCompromiso, error) {
	f.llamadas = append(f.llamadas, llamadaAgenda{canal: "cuentas", zona: zona, clientes: ordenados(clientes), ventas: ordenados(ventas)})
	if f.errEn == "cuentas" {
		return nil, f.err
	}
	return f.cuentas, nil
}

func (f *fakeAgenda) PagosDeVentas(_ context.Context, ventas []int, desde time.Time) ([]domain.PagoCompromiso, error) {
	f.llamadas = append(f.llamadas, llamadaAgenda{canal: "pagos", desde: desde, ventas: ordenados(ventas)})
	if f.errEn == "pagos" {
		return nil, f.err
	}
	return f.pagos, nil
}

func ordenados(xs []int) []int {
	out := append([]int(nil), xs...)
	sort.Ints(out)
	return out
}

func nuevoServicioAgenda(t *testing.T, a *fakeAgenda, ahora time.Time, log *bytes.Buffer) *app.Service {
	t.Helper()
	opts := []app.Option{app.WithBajada(&fakeBajada{}, nil, 92, cdmxApp(t)), app.WithAgenda(a)}
	if log != nil {
		opts = append(opts, app.WithLogger(slog.New(slog.NewTextHandler(log, nil))))
	}
	return app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahora}, opts...)
}

// ─── Casos compartidos de testdata/compromisos (I5) ──────────────────────────

const dirCasosAgenda = "../../../testdata/compromisos"

type casoAgenda struct {
	Nombre  string `json:"nombre"`
	Hoy     string `json:"hoy"`
	Zona    string `json:"zona"`
	Cuentas []struct {
		VentaID   int `json:"venta_id"`
		ClienteID int `json:"cliente_id"`
	} `json:"cuentas"`
	Visitas []struct {
		ID         string    `json:"id"`
		ClienteID  int       `json:"cliente_id"`
		VentaID    *int      `json:"venta_id"`
		TipoVisita string    `json:"tipo_visita"`
		Instante   time.Time `json:"instante"`
		Promesa    *struct {
			VentaID       *int    `json:"venta_id"`
			Fecha         *string `json:"fecha"`
			MontoCentavos *int64  `json:"monto_centavos"`
		} `json:"promesa"`
		Cita *struct {
			Fecha *string `json:"fecha"`
			Hora  *string `json:"hora"`
		} `json:"cita"`
	} `json:"visitas"`
	Pagos []struct {
		VentaID   int        `json:"venta_id"`
		Instante  *time.Time `json:"instante"`
		Fecha     string     `json:"fecha"`
		Rechazado bool       `json:"rechazado"`
	} `json:"pagos"`
	Esperado []struct {
		VentaID       int     `json:"venta_id"`
		VisitaID      string  `json:"visita_id"`
		Tipo          string  `json:"tipo"`
		Estado        string  `json:"estado"`
		Dia           string  `json:"dia"`
		Hora          *string `json:"hora"`
		MontoCentavos *int64  `json:"monto_centavos"`
		Columna       string  `json:"columna"`
	} `json:"esperado"`
}

func leerCasosAgenda(t *testing.T) map[string]casoAgenda {
	t.Helper()
	nombres, err := filepath.Glob(filepath.Join(dirCasosAgenda, "*.json"))
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(nombres), 30, "control positivo: el juego compartido se leyó")
	out := map[string]casoAgenda{}
	for _, n := range nombres {
		b, err := os.ReadFile(n)
		require.NoError(t, err)
		var c casoAgenda
		require.NoError(t, json.Unmarshal(b, &c), n)
		out[filepath.Base(n)] = c
	}
	return out
}

// entradaDeCaso arma lo que el repositorio de la agenda devolvería para el
// caso: las visitas como filas de la bajada (el id como texto de la base) y
// las cuentas y pagos tal cual. Una captura local pendiente del teléfono es,
// en el servidor, una captura en 'P' no rechazada: el mismo booleano.
func entradaDeCaso(t *testing.T, c casoAgenda) *fakeAgenda {
	t.Helper()
	f := &fakeAgenda{}
	for _, cu := range c.Cuentas {
		f.cuentas = append(f.cuentas, domain.CuentaCompromiso{VentaID: cu.VentaID, ClienteID: cu.ClienteID})
	}
	for _, v := range c.Visitas {
		var prom *domain.Promesa
		if v.Promesa != nil {
			p, err := domain.NuevaPromesa(v.Promesa.VentaID, v.Promesa.Fecha, v.Promesa.MontoCentavos)
			require.NoError(t, err, c.Nombre)
			prom = p
		}
		var cita *domain.Cita
		if v.Cita != nil {
			ci, err := domain.NuevaCita(v.Cita.Fecha, v.Cita.Hora)
			require.NoError(t, err, c.Nombre)
			cita = ci
		}
		ua := v.Instante
		f.visitas = append(f.visitas, outbound.VisitaBajada{
			Visita: domain.RehydrateVisita(domain.RehydrateVisitaParams{
				ID: uuid.MustParse(v.ID), Fecha: v.Instante, TipoVisita: v.TipoVisita, ZonaClienteID: 7,
				ClienteID: v.ClienteID, ImpteDoctoCCID: v.VentaID, Promesa: prom, Cita: cita, UpdatedAt: &ua,
			}),
			IDCrudo:   v.ID,
			UpdatedAt: ua,
		})
	}
	for _, p := range c.Pagos {
		fe, err := domain.ParseFechaCivil(p.Fecha)
		require.NoError(t, err)
		f.pagos = append(f.pagos, domain.PagoCompromiso{VentaID: p.VentaID, Instante: p.Instante, Fecha: fe, Rechazado: p.Rechazado})
	}
	return f
}

// TestAgenda_CasosCompartidos_EVIS069: con las entradas de cada caso del juego
// compartido, la agenda del servidor da EXACTAMENTE el esperado del caso: la
// misma regla que el teléfono (I5) por el camino completo del servicio
// (visitas → cuentas → pagos → DerivarCompromisos → contrato, incluida la
// columna sugerida).
func TestAgenda_CasosCompartidos_EVIS069(t *testing.T) {
	t.Parallel()
	casos := leerCasosAgenda(t)
	estados := map[string]bool{}
	for nombre, c := range casos {
		require.Equal(t, "America/Mexico_City", c.Zona, nombre)
		f := entradaDeCaso(t, c)
		svc := nuevoServicioAgenda(t, f, time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC), nil)
		got, err := svc.AgendaDeZona(context.Background(), 7, c.Hoy)
		require.NoError(t, err, nombre)

		var esperado []visitas.CompromisoVigente
		for _, e := range c.Esperado {
			esperado = append(esperado, visitas.CompromisoVigente{
				VentaID: e.VentaID, VisitaID: e.VisitaID, Tipo: e.Tipo, Estado: visitas.EstadoCompromiso(e.Estado),
				Dia: e.Dia, Hora: e.Hora, MontoCentavos: e.MontoCentavos, Columna: visitas.ColumnaSugerida(e.Columna),
			})
			estados[e.Estado] = true
		}
		sort.Slice(esperado, func(i, j int) bool { return esperado[i].VentaID < esperado[j].VentaID })
		if len(esperado) == 0 {
			assert.Empty(t, got, nombre)
			assert.NotNil(t, got, "%s: lista vacía, nunca nil", nombre)
			continue
		}
		assert.Equal(t, esperado, got, nombre)
	}
	for _, e := range domain.EstadosCompromiso() {
		assert.True(t, estados[string(e)], "control positivo: el juego cubre el estado %s", e)
	}
}

// TestAgenda_PideCuentasPorClienteYVentaYPagosDeEsasCuentas_EVIS069: las
// cuentas se piden por los clientes y las ventas que nombran las visitas (la
// venta de la visita y la de la promesa); los pagos, de las cuentas que
// volvieron; y las dos lecturas con desde = hoy − V a las 00:00 del negocio,
// el MISMO desde de la bajada.
func TestAgenda_PideCuentasPorClienteYVentaYPagosDeEsasCuentas_EVIS069(t *testing.T) {
	t.Parallel()
	loc := cdmxApp(t)
	venta, otra := 501, 777
	prom, err := domain.NuevaPromesa(&otra, ptrStr("2026-10-25"), nil)
	require.NoError(t, err)
	f := &fakeAgenda{
		visitas: []outbound.VisitaBajada{
			filaAgenda("00000000-0000-4000-8000-000000000001", 10, &venta, nil),
			filaAgenda("00000000-0000-4000-8000-000000000002", 20, nil, prom),
		},
		cuentas: []domain.CuentaCompromiso{{VentaID: 501, ClienteID: 10}, {VentaID: 502, ClienteID: 20}},
	}
	svc := nuevoServicioAgenda(t, f, ahoraBajada, nil)
	_, err = svc.AgendaDeZona(context.Background(), 7, "2026-10-18")
	require.NoError(t, err)

	hoy, err := domain.ParseFechaCivil("2026-10-18")
	require.NoError(t, err)
	desde := domain.DesdeBajadaPorOmision(hoy, 92, loc)
	require.Len(t, f.llamadas, 3)
	assert.Equal(t, llamadaAgenda{canal: "visitas", zona: 7, desde: desde}, f.llamadas[0])
	assert.Equal(t, llamadaAgenda{canal: "cuentas", zona: 7, clientes: []int{10, 20}, ventas: []int{501, 777}}, f.llamadas[1])
	assert.Equal(t, llamadaAgenda{canal: "pagos", desde: desde, ventas: []int{501, 502}}, f.llamadas[2])
}

func ptrStr(s string) *string { return &s }

func filaAgenda(id string, cliente int, venta *int, prom *domain.Promesa) outbound.VisitaBajada {
	instante := time.Date(2026, 10, 10, 17, 0, 0, 0, time.UTC)
	return outbound.VisitaBajada{
		Visita: domain.RehydrateVisita(domain.RehydrateVisitaParams{
			ID: uuid.MustParse(id), Fecha: instante, TipoVisita: "Pidió que regrese otro día",
			ZonaClienteID: 7, ClienteID: cliente, ImpteDoctoCCID: venta, Promesa: prom, UpdatedAt: &instante,
		}),
		IDCrudo:   strings.ToUpper(id),
		UpdatedAt: instante,
	}
}

// TestAgenda_ElIDDeLaVisitaEsElTextoDeLaBase_EVIS069: el visita_id de la
// agenda es el texto de MSP_VISITAS.ID tal como lo entrega la bajada (E-VIS-066),
// no uuid.String(): la conciliación lo compara con lo que el teléfono bajó.
func TestAgenda_ElIDDeLaVisitaEsElTextoDeLaBase_EVIS069(t *testing.T) {
	t.Parallel()
	venta := 501
	prom, err := domain.NuevaPromesa(&venta, ptrStr("2026-10-25"), nil)
	require.NoError(t, err)
	f := &fakeAgenda{
		visitas: []outbound.VisitaBajada{filaAgenda("0000000a-0000-4000-8000-00000000000b", 10, &venta, prom)},
		cuentas: []domain.CuentaCompromiso{{VentaID: 501, ClienteID: 10}},
	}
	got, err := nuevoServicioAgenda(t, f, ahoraBajada, nil).AgendaDeZona(context.Background(), 7, "2026-10-18")
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "0000000A-0000-4000-8000-00000000000B", got[0].VisitaID)
	assert.Equal(t, visitas.EstadoVigenteFutura, got[0].Estado)
	assert.Equal(t, visitas.ColumnaNoPaga, got[0].Columna)
}

// TestAgenda_HoyPorOmisionEsElDiaDelNegocio_EVIS069: sin hoy, el día civil
// del negocio según el reloj del servicio (a las 23:30 de CDMX ya es mañana
// en UTC, Review Focus 2).
func TestAgenda_HoyPorOmisionEsElDiaDelNegocio_EVIS069(t *testing.T) {
	t.Parallel()
	f := &fakeAgenda{}
	svc := nuevoServicioAgenda(t, f, ahoraBajada, nil) // 2026-10-19T05:30Z = 18 oct, 23:30 CDMX
	ag, err := svc.AgendaDeZonaEn(context.Background(), 7, "")
	require.NoError(t, err)
	assert.Equal(t, "2026-10-18", ag.Hoy)
	hoy, err := domain.ParseFechaCivil("2026-10-18")
	require.NoError(t, err)
	require.NotEmpty(t, f.llamadas)
	assert.Equal(t, domain.DesdeBajadaPorOmision(hoy, 92, cdmxApp(t)), f.llamadas[0].desde)
}

func TestAgenda_HoyInvalidoEs422_EVIS069(t *testing.T) {
	t.Parallel()
	for _, hoy := range []string{"2026-13-01", "18/10/2026", "2026-10-18T00:00:00Z", "mañana"} {
		f := &fakeAgenda{}
		_, err := nuevoServicioAgenda(t, f, ahoraBajada, nil).AgendaDeZona(context.Background(), 7, hoy)
		require.Error(t, err, hoy)
		assert.Equal(t, "visitas_agenda_hoy_invalido", codigoDe(t, err), hoy)
		assert.Empty(t, f.llamadas, "%s: no se lee nada", hoy)
	}
}

// TestAgenda_SinVisitasNoLeeDinero_EVIS069: sin visitas no hay compromisos y
// no se consultan cuentas ni pagos; la respuesta es una lista vacía, no nil.
func TestAgenda_SinVisitasNoLeeDinero_EVIS069(t *testing.T) {
	t.Parallel()
	f := &fakeAgenda{}
	got, err := nuevoServicioAgenda(t, f, ahoraBajada, nil).AgendaDeZona(context.Background(), 7, "2026-10-18")
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
	require.Len(t, f.llamadas, 1)
	assert.Equal(t, "visitas", f.llamadas[0].canal)
}

// TestAgenda_UnErrorDeLecturaEsErrorNuncaListaVacia_EVIS069: el documento 1
// leería una lista vacía como "ninguna cuenta tiene compromiso".
func TestAgenda_UnErrorDeLecturaEsErrorNuncaListaVacia_EVIS069(t *testing.T) {
	t.Parallel()
	venta := 501
	for _, canal := range []string{"visitas", "cuentas", "pagos"} {
		boom := errors.New("fallo de " + canal)
		f := &fakeAgenda{
			visitas: []outbound.VisitaBajada{filaAgenda("00000000-0000-4000-8000-000000000001", 10, &venta, nil)},
			cuentas: []domain.CuentaCompromiso{{VentaID: 501, ClienteID: 10}},
			errEn:   canal, err: boom,
		}
		got, err := nuevoServicioAgenda(t, f, ahoraBajada, nil).AgendaDeZona(context.Background(), 7, "2026-10-18")
		require.ErrorIs(t, err, boom, canal)
		assert.Nil(t, got, canal)
	}
}

func TestAgenda_SinBajadaOSinRepoEsErrorDeConfiguracion_EVIS069(t *testing.T) {
	t.Parallel()
	soloAgenda := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraBajada}, app.WithAgenda(&fakeAgenda{}))
	_, err := soloAgenda.AgendaDeZona(context.Background(), 7, "2026-10-18")
	require.ErrorIs(t, err, app.ErrAgendaNoConfigurada, "sin la bajada no hay V ni zona del negocio")
	_, err = soloAgenda.ConciliarAgenda(context.Background(), 7, "2026-10-18", nil)
	require.ErrorIs(t, err, app.ErrAgendaNoConfigurada)

	soloBajada := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraBajada}, app.WithBajada(&fakeBajada{}, nil, 92, cdmxApp(t)))
	_, err = soloBajada.AgendaDeZona(context.Background(), 7, "2026-10-18")
	require.ErrorIs(t, err, app.ErrAgendaNoConfigurada)
}

// ─── Conciliación directa (spec §4.6-2, §5.5) ────────────────────────────────

// agendaDeDosVentas: la venta 501 con promesa vigente_futura (visita 1) y la
// 502 con promesa incumplida (visita 2); la 503 sin compromiso.
func agendaDeDosVentas(t *testing.T) *fakeAgenda {
	t.Helper()
	v501, v502 := 501, 502
	p501, err := domain.NuevaPromesa(&v501, ptrStr("2026-10-25"), nil)
	require.NoError(t, err)
	p502, err := domain.NuevaPromesa(&v502, ptrStr("2026-10-12"), nil)
	require.NoError(t, err)
	return &fakeAgenda{
		visitas: []outbound.VisitaBajada{
			filaAgenda("00000000-0000-4000-8000-000000000001", 10, &v501, p501),
			filaAgenda("00000000-0000-4000-8000-000000000002", 20, &v502, p502),
		},
		cuentas: []domain.CuentaCompromiso{{VentaID: 501, ClienteID: 10}, {VentaID: 502, ClienteID: 20}, {VentaID: 503, ClienteID: 30}},
	}
}

const (
	idVisita1 = "00000000-0000-4000-8000-000000000001"
	idVisita2 = "00000000-0000-4000-8000-000000000002"
)

func TestConciliacion_SinDiferencias_EVIS069(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	svc := nuevoServicioAgenda(t, agendaDeDosVentas(t), ahoraBajada, &log)
	difs, err := svc.ConciliarAgenda(context.Background(), 7, "2026-10-18", []app.ItemConciliacion{
		{VentaID: 502, VisitaID: idVisita2, Estado: "incumplida"},
		{VentaID: 501, VisitaID: idVisita1, Estado: "vigente_futura"},
	})
	require.NoError(t, err)
	assert.NotNil(t, difs)
	assert.Empty(t, difs)
	assert.Contains(t, log.String(), "visitas.agenda.diferencias")
	assert.Contains(t, log.String(), "zona=7")
	assert.Contains(t, log.String(), "n=0")
}

// TestConciliacion_CadaDiferenciaSeReporta_EVIS069: falta en el teléfono,
// falta en el servidor, otro estado, otra visita; ordenadas por venta. El log
// lleva zona y conteo, ningún dato personal ni id de visita.
func TestConciliacion_CadaDiferenciaSeReporta_EVIS069(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	f := agendaDeDosVentas(t)
	v504 := 504
	p504, err := domain.NuevaPromesa(&v504, ptrStr("2026-10-18"), nil)
	require.NoError(t, err)
	f.visitas = append(f.visitas, filaAgenda("00000000-0000-4000-8000-000000000004", 40, &v504, p504))
	f.cuentas = append(f.cuentas, domain.CuentaCompromiso{VentaID: 504, ClienteID: 40})
	svc := nuevoServicioAgenda(t, f, ahoraBajada, &log)
	difs, err := svc.ConciliarAgenda(context.Background(), 7, "2026-10-18", []app.ItemConciliacion{
		{VentaID: 503, VisitaID: "00000000-0000-4000-8000-000000000003", Estado: "vigente_hoy"}, // el servidor no la tiene
		{VentaID: 502, VisitaID: idVisita2, Estado: "cumplida"},                                 // otro estado
		{VentaID: 504, VisitaID: idVisita1, Estado: "vigente_hoy"},                              // otra visita
		// 501: el teléfono no la tiene
	})
	require.NoError(t, err)
	srv := func(id, estado string) *app.ItemConciliacion {
		return &app.ItemConciliacion{VisitaID: id, Estado: estado}
	}
	assert.Equal(t, []app.DiferenciaAgenda{
		{VentaID: 501, Telefono: nil, Servidor: srv(idVisita1, "vigente_futura")},
		{VentaID: 502, Telefono: srv(idVisita2, "cumplida"), Servidor: srv(idVisita2, "incumplida")},
		{VentaID: 503, Telefono: srv("00000000-0000-4000-8000-000000000003", "vigente_hoy"), Servidor: nil},
		{VentaID: 504, Telefono: srv(idVisita1, "vigente_hoy"), Servidor: srv("00000000-0000-4000-8000-000000000004", "vigente_hoy")},
	}, difs)
	assert.Contains(t, log.String(), "n=4")
	assert.NotContains(t, log.String(), idVisita1, "sin ids de visita en el log")
	assert.NotContains(t, log.String(), "Pidió", "sin texto de la visita en el log")
}

func TestConciliacion_Validaciones_EVIS069(t *testing.T) {
	t.Parallel()
	ok := app.ItemConciliacion{VentaID: 501, VisitaID: idVisita1, Estado: "vigente_futura"}
	muchos := make([]app.ItemConciliacion, app.MaxItemsConciliacion+1)
	for i := range muchos {
		muchos[i] = app.ItemConciliacion{VentaID: i + 1, VisitaID: idVisita1, Estado: "vigente_hoy"}
	}
	casos := []struct {
		nombre string
		hoy    string
		items  []app.ItemConciliacion
		codigo string
	}{
		{"hoy vacío", "", []app.ItemConciliacion{ok}, "visitas_conciliacion_hoy_requerido"},
		{"hoy inválido", "2026-02-30", []app.ItemConciliacion{ok}, "visitas_agenda_hoy_invalido"},
		{"estado desconocido", "2026-10-18", []app.ItemConciliacion{{VentaID: 501, VisitaID: idVisita1, Estado: "reemplazada"}}, "visitas_conciliacion_estado_invalido"},
		{"visita vacía", "2026-10-18", []app.ItemConciliacion{{VentaID: 501, Estado: "incumplida"}}, "visitas_conciliacion_visita_id_requerido"},
		{"venta repetida", "2026-10-18", []app.ItemConciliacion{ok, ok}, "visitas_conciliacion_venta_repetida"},
		{"demasiados", "2026-10-18", muchos, "visitas_conciliacion_demasiados_items"},
	}
	for _, c := range casos {
		f := agendaDeDosVentas(t)
		_, err := nuevoServicioAgenda(t, f, ahoraBajada, nil).ConciliarAgenda(context.Background(), 7, c.hoy, c.items)
		require.Error(t, err, c.nombre)
		assert.Equal(t, c.codigo, codigoDe(t, err), c.nombre)
		assert.Empty(t, f.llamadas, "%s: no se lee nada", c.nombre)
	}
	// Control positivo: el límite exacto se acepta.
	f := agendaDeDosVentas(t)
	_, err := nuevoServicioAgenda(t, f, ahoraBajada, nil).ConciliarAgenda(context.Background(), 7, "2026-10-18", muchos[:app.MaxItemsConciliacion])
	require.NoError(t, err)
}

// TestConciliacion_UsaElHoyDelTelefono_EVIS069: el servidor deriva con el
// hoy que mandó el teléfono, no con el suyo: la misma promesa es
// vigente_hoy el 25 y vigente_futura el 18.
func TestConciliacion_UsaElHoyDelTelefono_EVIS069(t *testing.T) {
	t.Parallel()
	svc := nuevoServicioAgenda(t, agendaDeDosVentas(t), ahoraBajada, nil)
	difs, err := svc.ConciliarAgenda(context.Background(), 7, "2026-10-25", []app.ItemConciliacion{
		{VentaID: 501, VisitaID: idVisita1, Estado: "vigente_hoy"},
		{VentaID: 502, VisitaID: idVisita2, Estado: "incumplida"},
	})
	require.NoError(t, err)
	assert.Empty(t, difs)
}

// TestAgenda_ZonaInvalidaEs422_EVIS069: una zona ausente o no positiva no se
// lee como "zona sin compromisos".
func TestAgenda_ZonaInvalidaEs422_EVIS069(t *testing.T) {
	t.Parallel()
	for _, zona := range []int{0, -3} {
		f := &fakeAgenda{}
		svc := nuevoServicioAgenda(t, f, ahoraBajada, nil)
		_, err := svc.AgendaDeZona(context.Background(), zona, "2026-10-18")
		require.Error(t, err)
		assert.Equal(t, "visitas_agenda_zona_invalida", codigoDe(t, err))
		_, err = svc.ConciliarAgenda(context.Background(), zona, "2026-10-18", nil)
		require.Error(t, err)
		assert.Equal(t, "visitas_agenda_zona_invalida", codigoDe(t, err))
		assert.Empty(t, f.llamadas)
	}
}
