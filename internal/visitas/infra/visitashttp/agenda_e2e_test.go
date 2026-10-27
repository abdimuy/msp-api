// Agenda del servidor de punta a punta por HTTP contra Firebird (P2 Tarea 11,
// spec §5.5, E-VIS-069): ventas y abonos sembrados por la cascada real de
// Microsip (microsipseed), capturas de la app en MSP_PAGOS_RECIBIDOS y visitas
// con compromiso. Todo dentro de fbtestutil.WithTestTransaction: se revierte.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	authdomain "github.com/abdimuy/msp-api/internal/auth/domain"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// 18:00 UTC del 19 de octubre = 12:00 en CDMX: hoy = 2026-10-19.
var ahoraAgendaE2E = time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC)

type agendaE2E struct {
	t      *testing.T
	ctx    context.Context //nolint:containedctx // la transacción de prueba viaja en el contexto
	q      firebird.Querier
	router http.Handler
	log    *bytes.Buffer
	zona   int
}

func nuevaAgendaE2E(ctx context.Context, t *testing.T, pool *firebird.Pool) *agendaE2E {
	t.Helper()
	q := firebird.GetQuerier(ctx, pool.DB)
	zona := 950000 + rand.IntN(40000)
	_, err := q.ExecContext(ctx, `INSERT INTO ZONAS_CLIENTES (ZONA_CLIENTE_ID, NOMBRE, OCULTO) VALUES (?, ?, 'N')`,
		zona, "ZONA AGENDA HTTP "+uuid.NewString()[:8])
	require.NoError(t, err)
	reloj := relojFijoBajada{t: ahoraAgendaE2E}
	repo := visitasfb.New(pool, reloj, visitasfb.WithRetrasoBajada(retrasoBajadaE2E))
	log := &bytes.Buffer{}
	svc := app.NewService(repo, reloj,
		app.WithBajada(repo, nil, 92, firebird.BusinessTZ()),
		app.WithAgenda(repo),
		app.WithLogger(slog.New(slog.NewTextHandler(log, nil))),
	)
	cu := auth.CurrentUser{
		ID: uuid.New(), FirebaseUID: "fb-visitas-agenda-e2e", Email: "agenda-e2e@muebleriamsp.mx",
		Nombre: "Agenda E2E", Permisos: []string{string(authdomain.PermCobranzaVerPagos)},
	}
	root := chi.NewRouter()
	root.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(visitasTxInjector(ctx), planter(cu))
			visitashttp.MountRouter(r, svc)
		})
	})
	return &agendaE2E{t: t, ctx: ctx, q: q, router: root, log: log, zona: zona}
}

const insertVisitaAgendaE2ESQL = `INSERT INTO MSP_VISITAS (
	ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG, NOTA, TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID,
	IMPTE_DOCTO_CC_ID, PROMESA_VENTA_ID, PROMESA_FECHA, PROMESA_MONTO_CENTAVOS, CITA_FECHA, CITA_HORA, UPDATED_AT
) VALUES (?, 'Domínguez Luna, Carmen (agenda http)', 42, ?, 87327, 18.46, -97.39, 'dice que el viernes', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

// visita siembra una visita de la zona con promesa (a la venta) o cita y
// devuelve su id. La FECHA es el 10 de octubre a las 11:00 de CDMX.
func (a *agendaE2E) visita(cliente, venta int, promesa, citaFecha, citaHora string) string {
	a.t.Helper()
	id := uuid.NewString()
	fecha := time.Date(2026, 10, 10, 17, 0, 0, 0, time.UTC)
	var promVenta, promFecha, promMonto, cf, ch any
	tipo := "Pidió que regrese otro día"
	if promesa != "" {
		promVenta, promFecha, promMonto = venta, promesa, int64(25000)
	}
	if citaFecha != "" {
		tipo = "Pidió reagendar visita"
		cf = citaFecha
		if citaHora != "" {
			ch = citaHora
		}
	}
	_, err := a.q.ExecContext(a.ctx, insertVisitaAgendaE2ESQL,
		id, firebird.ToWallClock(fecha), tipo, a.zona, cliente, venta,
		promVenta, promFecha, promMonto, cf, ch, firebird.ToWallClock(fecha))
	require.NoError(a.t, err)
	return id
}

func (a *agendaE2E) usuario() uuid.UUID {
	a.t.Helper()
	id := uuid.New()
	now := firebird.ToWallClock(time.Now().UTC())
	_, err := a.q.ExecContext(a.ctx,
		`INSERT INTO MSP_USUARIOS
		 (ID, FIREBASE_UID, EMAIL, NOMBRE, ACTIVO, ESTATUS, CREATED_AT, UPDATED_AT, CREATED_BY, UPDATED_BY)
		 VALUES (?, ?, ?, 'Juan Carlos Méndez', TRUE, 'FIREBASE_USER', ?, ?, ?, ?)`,
		id.String(), "fb-agenda-http-"+id.String()[:8], "agenda.http."+id.String()[:8]+"@muebleriamsp.mx", now, now, id.String(), id.String())
	require.NoError(a.t, err)
	return id
}

// capturaPendiente siembra una captura de la app que aún no llega a Microsip.
func (a *agendaE2E) capturaPendiente(usuario uuid.UUID, v microsipseed.Venta, cuando time.Time, intentos int) {
	a.t.Helper()
	_, err := a.q.ExecContext(a.ctx,
		`INSERT INTO MSP_PAGOS_RECIBIDOS
		 (ID, FECHA, CARGO_DOCTO_CC_ID, CLIENTE_ID, COBRADOR_ID, COBRADOR, IMPORTE, FORMA_COBRO_ID, CONCEPTO_CC_ID,
		  LAT, LON, ESTADO, INTENTOS, RECEIVED_AT, UPDATED_AT, CREATED_BY)
		 VALUES (?, ?, ?, ?, 11502, 'JUAN CARLOS MENDEZ', 250, 157, 87327, '18.4617', '-97.3928', 'P', ?, ?, ?, ?)`,
		uuid.NewString(), firebird.ToWallClock(cuando), v.CargoCCID, v.ClienteID, intentos,
		firebird.ToWallClock(cuando), firebird.ToWallClock(cuando), usuario.String())
	require.NoError(a.t, err)
}

type compromisoE2E struct {
	VentaID       int     `json:"venta_id"`
	VisitaID      string  `json:"visita_id"`
	Tipo          string  `json:"tipo"`
	Estado        string  `json:"estado"`
	Dia           string  `json:"dia"`
	Hora          *string `json:"hora"`
	MontoCentavos *int64  `json:"monto_centavos"`
	Columna       string  `json:"columna"`
}

func (a *agendaE2E) agenda() (string, map[int]compromisoE2E) {
	a.t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet,
		"/v2/visitas/agenda?zona_id="+strconv.Itoa(a.zona), nil)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	require.Equal(a.t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		ZonaID int             `json:"zona_id"`
		Hoy    string          `json:"hoy"`
		Items  []compromisoE2E `json:"items"`
	}
	require.NoError(a.t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(a.t, a.zona, body.ZonaID)
	out := map[int]compromisoE2E{}
	for _, it := range body.Items {
		out[it.VentaID] = it
	}
	return body.Hoy, out
}

func (a *agendaE2E) conciliar(items []map[string]any) []map[string]any {
	a.t.Helper()
	b, err := json.Marshal(map[string]any{"zona_id": a.zona, "hoy": "2026-10-19", "items": items})
	require.NoError(a.t, err)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v2"+visitashttp.RutaConciliacionAgenda, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	require.Equal(a.t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Diferencias []map[string]any `json:"diferencias"`
	}
	require.NoError(a.t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Diferencias
}

// TestE2E_Agenda_DerivaConPagosRealesDeMicrosip_EVIS069 (plan P2 Tarea 11,
// Step 1): una promesa con un abono posterior queda cumplida; sin pago,
// incumplida aunque haya una captura rechazada; una captura pendiente no
// rechazada la cierra; una cita futura queda vigente_futura y pide
// "por visitar". Luego la conciliación: el teléfono que derivó lo mismo no
// tiene diferencias, el que derivó distinto recibe exactamente esa venta.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_Agenda_DerivaConPagosRealesDeMicrosip_EVIS069(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		a := nuevaAgendaE2E(ctx, t, pool)
		microsipseed.RequiereConceptos(t, a.q, 87327)
		ana := microsipseed.ClienteEnZona(t, a.q, "ANA LAURA GUTIÉRREZ SOSA", a.zona)
		beto := microsipseed.ClienteEnZona(t, a.q, "ROBERTO IBARRA NÚÑEZ", a.zona)
		fv := microsipseed.OpcionesVenta{Fecha: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)}
		pagada := microsipseed.VentaCredito(t, a.q, ana, fv)
		sinPago := microsipseed.VentaCredito(t, a.q, ana, fv)
		conCaptura := microsipseed.VentaCredito(t, a.q, ana, fv)
		deBeto := microsipseed.VentaCredito(t, a.q, beto, fv)
		saldada := microsipseed.VentaCredito(t, a.q, ana, fv)

		vPagada := a.visita(ana, pagada.CargoCCID, "2026-10-15", "", "")
		vSinPago := a.visita(ana, sinPago.CargoCCID, "2026-10-14", "", "")
		vCaptura := a.visita(ana, conCaptura.CargoCCID, "2026-10-16", "", "")
		vCita := a.visita(beto, deBeto.CargoCCID, "", "2026-10-22", "10:00")
		vSaldada := a.visita(ana, saldada.CargoCCID, "2026-10-17", "", "")

		// Abono de oficina sin hora el 12 de octubre (DA-7: su día civil ≥ el
		// de la visita, el 10): cierra la promesa de "pagada".
		microsipseed.AbonoAplicado(t, a.q, pagada, microsipseed.OpcionesAbono{
			ConceptoCCID: 87327, Importe: decimal.NewFromInt(250), Fecha: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC),
		})
		// Venta saldada por el abono que cumple la promesa: sale del saldo, NO
		// de la agenda (la agenda no filtra por saldo, plan P2 Tarea 11).
		microsipseed.AbonoAplicado(t, a.q, saldada, microsipseed.OpcionesAbono{
			ConceptoCCID: 87327, Importe: saldada.Total, Fecha: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC),
		})
		var saldo decimal.Decimal
		require.NoError(t, a.q.QueryRowContext(a.ctx,
			`SELECT CAST(SALDO AS NUMERIC(18,2)) FROM MSP_SALDOS_VENTAS WHERE DOCTO_CC_ID = ?`, saldada.CargoCCID).Scan(&saldo))
		require.True(t, saldo.IsZero(), "control positivo: la venta quedó saldada (saldo %s)", saldo)
		u := a.usuario()
		a.capturaPendiente(u, sinPago, time.Date(2026, 10, 13, 17, 0, 0, 0, time.UTC), 3)    // rechazada: no cierra
		a.capturaPendiente(u, conCaptura, time.Date(2026, 10, 13, 17, 0, 0, 0, time.UTC), 0) // pendiente: cierra

		hoy, got := a.agenda()
		assert.Equal(t, "2026-10-19", hoy)
		require.Len(t, got, 5, "una entrada por venta con compromiso")
		assert.Equal(t, "cumplida", got[saldada.CargoCCID].Estado, "la venta saldada conserva su promesa cumplida")
		assert.Equal(t, vSaldada, got[saldada.CargoCCID].VisitaID)
		assert.Equal(t, compromisoE2E{
			VentaID: pagada.CargoCCID, VisitaID: vPagada, Tipo: "promesa", Estado: "cumplida",
			Dia: "2026-10-15", MontoCentavos: ptrInt64(25000), Columna: "",
		}, got[pagada.CargoCCID])
		assert.Equal(t, "incumplida", got[sinPago.CargoCCID].Estado, "la captura rechazada no cierra")
		assert.Equal(t, "por_visitar", got[sinPago.CargoCCID].Columna)
		assert.Equal(t, vSinPago, got[sinPago.CargoCCID].VisitaID)
		assert.Equal(t, "cumplida", got[conCaptura.CargoCCID].Estado, "la captura pendiente no rechazada cierra")
		assert.Equal(t, vCaptura, got[conCaptura.CargoCCID].VisitaID)
		cita := got[deBeto.CargoCCID]
		assert.Equal(t, "cita", cita.Tipo)
		assert.Equal(t, "vigente_futura", cita.Estado)
		assert.Equal(t, "por_visitar", cita.Columna, "toda cita no cumplida pide visitar")
		require.NotNil(t, cita.Hora)
		assert.Equal(t, "10:00", *cita.Hora)
		assert.Equal(t, vCita, cita.VisitaID)

		var items []map[string]any
		for _, c := range got {
			items = append(items, map[string]any{"venta_id": c.VentaID, "visita_id": c.VisitaID, "estado": c.Estado})
		}
		assert.Empty(t, a.conciliar(items), "el teléfono que derivó lo mismo no tiene diferencias")

		// El teléfono no vio el abono de oficina (fuera de su ventana de pagos):
		// para él, "pagada" sigue incumplida.
		for _, it := range items {
			if it["venta_id"] == pagada.CargoCCID {
				it["estado"] = "incumplida"
			}
		}
		difs := a.conciliar(items)
		require.Len(t, difs, 1)
		assert.InDelta(t, pagada.CargoCCID, difs[0]["venta_id"], 0)
		assert.Equal(t, map[string]any{"visita_id": vPagada, "estado": "incumplida"}, difs[0]["telefono"])
		assert.Equal(t, map[string]any{"visita_id": vPagada, "estado": "cumplida"}, difs[0]["servidor"])
		assert.Contains(t, a.log.String(), "visitas.agenda.diferencias")
		assert.Contains(t, a.log.String(), "n=1")
		assert.NotContains(t, a.log.String(), "GUTIÉRREZ", "sin datos personales en el log")
		assert.NotContains(t, a.log.String(), vPagada, "sin ids de visita en el log")
	})
}

func ptrInt64(v int64) *int64 { return &v }
