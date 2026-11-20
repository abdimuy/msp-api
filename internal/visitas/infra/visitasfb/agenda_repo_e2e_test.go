// Pruebas de integración de la lectura de la agenda del servidor (P2 Tarea
// 11, spec §5.5, E-VIS-069). Todas corren en fbtestutil.WithTestTransaction:
// se revierten y no confirman nada. La agenda SOLO lee las tablas de dinero.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"math/rand/v2"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
)

const (
	conceptoCobranzaEnRutaAgenda = 87327
	conceptoCondonacionesAgenda  = 27969
	conceptoCobroEnMostrador     = 155
	retrasoAgendaE2E             = 30 * time.Second
)

// ahoraAgenda: 18:00 UTC = 12:00 en CDMX del 19 de octubre.
var ahoraAgenda = time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC)

type relojAgenda struct{ t time.Time }

func (r relojAgenda) Now() time.Time { return r.t }

func repoAgenda(pool *firebird.Pool) *visitasfb.Repo {
	return visitasfb.New(pool, relojAgenda{t: ahoraAgenda}, visitasfb.WithRetrasoBajada(retrasoAgendaE2E))
}

func desdeAgenda() time.Time {
	loc := firebird.BusinessTZ()
	return domain.DesdeBajadaPorOmision(domain.FechaCivilDe(ahoraAgenda, loc), 92, loc)
}

// zonaNuevaAgenda inserta una zona propia en ZONAS_CLIENTES (la transacción
// de prueba la revierte) para que ninguna venta ajena caiga en ella.
func zonaNuevaAgenda(ctx context.Context, t *testing.T, q firebird.Querier) int {
	t.Helper()
	id := 950000 + rand.IntN(40000)
	_, err := q.ExecContext(ctx,
		`INSERT INTO ZONAS_CLIENTES (ZONA_CLIENTE_ID, NOMBRE, OCULTO) VALUES (?, ?, 'N')`,
		id, "ZONA AGENDA E2E "+uuid.NewString()[:8])
	require.NoError(t, err, "sembrar ZONAS_CLIENTES")
	return id
}

type visitaAgenda struct {
	zona      int
	cliente   int
	venta     int // 0 = sin venta
	fecha     time.Time
	updatedAt *time.Time
	promesa   string // YYYY-MM-DD; "" = sin promesa
}

const insertVisitaAgendaSQL = `INSERT INTO MSP_VISITAS (
	ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG, NOTA, TIPO_VISITA,
	ZONA_CLIENTE_ID, CLIENTE_ID, IMPTE_DOCTO_CC_ID, PROMESA_VENTA_ID, PROMESA_FECHA, PROMESA_MONTO_CENTAVOS, UPDATED_AT
) VALUES (?, 'Salazar Juárez, Norma (agenda e2e)', 42, ?, 87327, 19.43, -99.13, 'paga el viernes', ?, ?, ?, ?, ?, ?, ?, ?)`

func sembrarVisitaAgenda(ctx context.Context, t *testing.T, q firebird.Querier, v visitaAgenda) string {
	t.Helper()
	id := uuid.NewString()
	var venta, promVenta, promFecha, promMonto, ua any
	if v.venta != 0 {
		venta = v.venta
	}
	tipo := "No se encontraba"
	if v.promesa != "" {
		tipo = "Pidió que regrese otro día"
		promVenta, promFecha, promMonto = venta, v.promesa, int64(20000)
	}
	if v.updatedAt != nil {
		ua = firebird.ToWallClock(*v.updatedAt)
	}
	_, err := q.ExecContext(ctx, insertVisitaAgendaSQL,
		id, firebird.ToWallClock(v.fecha), tipo, v.zona, v.cliente, venta, promVenta, promFecha, promMonto, ua)
	require.NoError(t, err, "sembrar MSP_VISITAS")
	return id
}

func ptrTime(t time.Time) *time.Time { return &t }

func idsDeBajada(filas []string) []string {
	out := append([]string(nil), filas...)
	sort.Strings(out)
	return out
}

// TestE2E_AgendaRepo_VisitasDeAgendaSonLasDeLaBajada_EVIS069: la agenda lee
// EXACTAMENTE el conjunto que la bajada entrega para la misma zona y el mismo
// desde (I5 depende de esto: el servidor deriva sobre lo que el teléfono puede
// bajar). Fuera: FECHA < desde, UPDATED_AT nulo, otra zona, sobre la marca.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_AgendaRepo_VisitasDeAgendaSonLasDeLaBajada_EVIS069(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		zona := 900000 + rand.IntN(40000)
		desde := desdeAgenda()
		upper := ahoraAgenda.Add(-retrasoAgendaE2E)
		dentro := time.Date(2026, 10, 10, 17, 0, 0, 0, time.UTC)
		var esperados []string
		for range 4 {
			esperados = append(esperados, sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: dentro, updatedAt: ptrTime(dentro), promesa: "2026-10-20"}))
		}
		esperados = append(esperados, sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: desde, updatedAt: ptrTime(upper)}))
		sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: desde.Add(-time.Second), updatedAt: ptrTime(dentro)})
		sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: dentro})
		sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona + 1, cliente: 11486, fecha: dentro, updatedAt: ptrTime(dentro)})
		sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: dentro, updatedAt: ptrTime(upper.Add(time.Millisecond))})

		repo := repoAgenda(pool)
		filas, err := repo.VisitasDeAgenda(ctx, zona, desde)
		require.NoError(t, err)
		var deAgenda []string
		for _, f := range filas {
			deAgenda = append(deAgenda, f.IDCrudo)
			assert.Empty(t, f.Visita.Nota(), "la nota no viaja tampoco en la agenda (E-VIS-066)")
		}
		ids, hayMas, err := repo.IDsZona(ctx, zona, desde, "", 1000)
		require.NoError(t, err)
		require.False(t, hayMas)

		assert.Equal(t, idsDeBajada(esperados), idsDeBajada(deAgenda), "agenda = predicado + marca")
		assert.Equal(t, idsDeBajada(ids), idsDeBajada(deAgenda), "agenda = canal ids de la bajada")
		for _, f := range filas {
			if f.Visita.Promesa() != nil {
				assert.Equal(t, "2026-10-20", f.Visita.Promesa().Fecha().String(), "el compromiso se lee")
			}
		}
	})
}

type mundoAgenda struct {
	zona, otraZona       int
	clienteA, clienteB   int
	clienteC             int // en otraZona
	va1, va2, vb, vc, vx microsipseed.Venta
	usuario              uuid.UUID
}

func sembrarMundoAgenda(ctx context.Context, t *testing.T, q firebird.Querier) mundoAgenda {
	t.Helper()
	microsipseed.RequiereConceptos(t, q, conceptoCobranzaEnRutaAgenda, conceptoCondonacionesAgenda, conceptoCobroEnMostrador)
	m := mundoAgenda{zona: zonaNuevaAgenda(ctx, t, q), otraZona: zonaNuevaAgenda(ctx, t, q)}
	m.clienteA = microsipseed.ClienteEnZona(t, q, "MARÍA GUADALUPE TORRES REYES", m.zona)
	m.clienteB = microsipseed.ClienteEnZona(t, q, "JOSÉ LUIS HERNÁNDEZ PÉREZ", m.zona)
	m.clienteC = microsipseed.ClienteEnZona(t, q, "ROSA ELENA MARTÍNEZ CRUZ", m.otraZona)
	fv := microsipseed.OpcionesVenta{Fecha: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)}
	m.va1 = microsipseed.VentaCredito(t, q, m.clienteA, fv)
	m.va2 = microsipseed.VentaCredito(t, q, m.clienteA, fv)
	m.vb = microsipseed.VentaCredito(t, q, m.clienteB, fv)
	m.vc = microsipseed.VentaCredito(t, q, m.clienteC, fv)
	m.vx = microsipseed.VentaCredito(t, q, m.clienteA, fv)
	// vx cancelada: el teléfono borra la venta cancelada (llega como lápida),
	// así que la agenda tampoco la cuenta.
	_, err := q.ExecContext(ctx, `UPDATE MSP_SALDOS_VENTAS SET CARGO_CANCELADO = 'S' WHERE DOCTO_CC_ID = ?`, m.vx.CargoCCID)
	require.NoError(t, err, "marcar la venta cancelada en la caché (solo en la transacción de prueba)")
	m.usuario = usuarioAgenda(ctx, t, q)
	return m
}

func usuarioAgenda(ctx context.Context, t *testing.T, q firebird.Querier) uuid.UUID {
	t.Helper()
	id := uuid.New()
	now := firebird.ToWallClock(time.Now().UTC())
	_, err := q.ExecContext(ctx,
		`INSERT INTO MSP_USUARIOS
		 (ID, FIREBASE_UID, EMAIL, NOMBRE, ACTIVO, ESTATUS, CREATED_AT, UPDATED_AT, CREATED_BY, UPDATED_BY)
		 VALUES (?, ?, ?, 'Juan Carlos Méndez', TRUE, 'FIREBASE_USER', ?, ?, ?, ?)`,
		id.String(), "fb-agenda-"+id.String()[:8], "agenda."+id.String()[:8]+"@muebleriamsp.mx", now, now, id.String(), id.String())
	require.NoError(t, err, "sembrar MSP_USUARIOS")
	return id
}

func ventasDe(cs []domain.CuentaCompromiso) map[int]int {
	out := map[int]int{}
	for _, c := range cs {
		out[c.VentaID] = c.ClienteID
	}
	return out
}

// TestE2E_AgendaRepo_CuentasDeAgenda_EVIS069: las ventas de la zona (con o
// sin saldo) de los clientes pedidos o con el id pedido; ni las de otra zona
// aunque se pidan, ni las canceladas.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_AgendaRepo_CuentasDeAgenda_EVIS069(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		m := sembrarMundoAgenda(ctx, t, q)
		repo := repoAgenda(pool)

		// Control positivo: la caché sí tiene las cinco ventas con su zona.
		var n int
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM MSP_SALDOS_VENTAS WHERE DOCTO_CC_ID IN (?, ?, ?, ?, ?)`,
			m.va1.CargoCCID, m.va2.CargoCCID, m.vb.CargoCCID, m.vc.CargoCCID, m.vx.CargoCCID).Scan(&n))
		require.Equal(t, 5, n, "control positivo: el trigger llenó MSP_SALDOS_VENTAS")

		cs, err := repo.CuentasDeAgenda(ctx, m.zona, []int{m.clienteA, m.clienteC}, []int{m.vb.CargoCCID, m.vc.CargoCCID})
		require.NoError(t, err)
		assert.Equal(t, map[int]int{
			m.va1.CargoCCID: m.clienteA,
			m.va2.CargoCCID: m.clienteA,
			m.vb.CargoCCID:  m.clienteB,
		}, ventasDe(cs), "zona propia, por cliente o por venta; sin la cancelada ni las de otra zona")

		cs, err = repo.CuentasDeAgenda(ctx, m.otraZona, []int{m.clienteA, m.clienteC}, nil)
		require.NoError(t, err)
		assert.Equal(t, map[int]int{m.vc.CargoCCID: m.clienteC}, ventasDe(cs))

		cs, err = repo.CuentasDeAgenda(ctx, m.zona, nil, nil)
		require.NoError(t, err)
		assert.Empty(t, cs, "sin visitas no hay cuentas que derivar")
	})
}

// TestE2E_AgendaRepo_CuentasDeAgendaEnTandas_EVIS069: más de una tanda de
// IN (...) no pierde ni repite.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_AgendaRepo_CuentasDeAgendaEnTandas_EVIS069(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		m := sembrarMundoAgenda(ctx, t, q)
		clientes := make([]int, 0, 1201)
		for i := range 1200 {
			clientes = append(clientes, -1-i)
		}
		clientes = append(clientes, m.clienteB)
		ventas := make([]int, 0, 1201)
		for i := range 1200 {
			ventas = append(ventas, -1-i)
		}
		ventas = append(ventas, m.va2.CargoCCID, m.va2.CargoCCID)
		cs, err := repoAgenda(pool).CuentasDeAgenda(ctx, m.zona, clientes, ventas)
		require.NoError(t, err)
		assert.Len(t, cs, 2, "sin repetidos")
		assert.Equal(t, map[int]int{m.vb.CargoCCID: m.clienteB, m.va2.CargoCCID: m.clienteA}, ventasDe(cs))
	})
}

func impteAgenda(ctx context.Context, t *testing.T, q firebird.Querier, doctoCCID int) int {
	t.Helper()
	var id int
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT IMPTE_DOCTO_CC_ID FROM IMPORTES_DOCTOS_CC WHERE DOCTO_CC_ID = ?`, doctoCCID).Scan(&id))
	return id
}

type capturaAgenda struct {
	impteID, doctoCCID, cargoID, clienteID int
	fecha                                  time.Time
	estado                                 string
	intentos                               int
}

func sembrarCapturaAgenda(ctx context.Context, t *testing.T, q firebird.Querier, usuario uuid.UUID, c capturaAgenda) {
	t.Helper()
	var impte, docto any
	if c.impteID != 0 {
		impte, docto = c.impteID, c.doctoCCID
	}
	_, err := q.ExecContext(ctx,
		`INSERT INTO MSP_PAGOS_RECIBIDOS
		 (ID, FECHA, IMPTE_DOCTO_CC_ID, DOCTO_CC_ID, CARGO_DOCTO_CC_ID, CLIENTE_ID, COBRADOR_ID, COBRADOR,
		  IMPORTE, FORMA_COBRO_ID, CONCEPTO_CC_ID, LAT, LON, ESTADO, INTENTOS, RECEIVED_AT, UPDATED_AT, CREATED_BY)
		 VALUES (?, ?, ?, ?, ?, ?, 11502, 'JUAN CARLOS MENDEZ', 150, 157, 87327, '18.4617', '-97.3928', ?, ?, ?, ?, ?)`,
		uuid.NewString(), firebird.ToWallClock(c.fecha), impte, docto, c.cargoID, c.clienteID,
		c.estado, c.intentos, firebird.ToWallClock(c.fecha), firebird.ToWallClock(c.fecha), usuario.String())
	require.NoError(t, err, "sembrar MSP_PAGOS_RECIBIDOS")
}

type pagoVisto struct {
	venta     int
	instante  string // RFC3339 o ""
	fecha     string
	rechazado bool
}

func pagosVistos(ps []domain.PagoCompromiso) []pagoVisto {
	out := make([]pagoVisto, 0, len(ps))
	for _, p := range ps {
		v := pagoVisto{venta: p.VentaID, fecha: p.Fecha.String(), rechazado: p.Rechazado}
		if p.Instante != nil {
			v.instante = p.Instante.UTC().Format(time.RFC3339)
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.venta != b.venta {
			return a.venta < b.venta
		}
		if a.fecha != b.fecha {
			return a.fecha < b.fecha
		}
		if a.instante != b.instante {
			return a.instante < b.instante
		}
		return !a.rechazado && b.rechazado
	})
	return out
}

// TestE2E_AgendaRepo_PagosDeVentas_EVIS069: aplicados de cobranza en ruta y
// condonación (no el cobro en mostrador), sin hora salvo que la captura de la
// app la tenga (DA-7, COBRANZA-SYNC.md §7.5); pendientes de la app con
// Rechazado = INTENTOS > 0 (DA-8, E-COB-032; borde INTENTOS = 1); solo de las ventas pedidas y desde desde.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_AgendaRepo_PagosDeVentas_EVIS069(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		m := sembrarMundoAgenda(ctx, t, q)
		dia := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
		abono := func(v microsipseed.Venta, concepto int, fecha time.Time) microsipseed.Abono {
			return microsipseed.AbonoAplicado(t, q, v, microsipseed.OpcionesAbono{
				ConceptoCCID: concepto, Importe: decimal.NewFromInt(150), Fecha: fecha,
			})
		}
		abono(m.va1, conceptoCobranzaEnRutaAgenda, dia)
		abono(m.va1, conceptoCondonacionesAgenda, dia.AddDate(0, 0, 1))
		abono(m.va1, conceptoCobroEnMostrador, dia)                                             // otro concepto: fuera
		abono(m.va1, conceptoCobranzaEnRutaAgenda, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)) // antes de desde: fuera
		abono(m.va2, conceptoCobranzaEnRutaAgenda, dia)                                         // venta no pedida: fuera
		conCaptura := abono(m.vb, conceptoCobranzaEnRutaAgenda, dia)
		capturado := time.Date(2026, 10, 12, 22, 15, 0, 0, time.UTC) // 16:15 en CDMX
		sembrarCapturaAgenda(ctx, t, q, m.usuario, capturaAgenda{
			impteID: impteAgenda(ctx, t, q, conCaptura.DoctoCCID), doctoCCID: conCaptura.DoctoCCID,
			cargoID: m.vb.CargoCCID, clienteID: m.clienteB, fecha: capturado, estado: "A",
		})
		pendiente := time.Date(2026, 10, 14, 17, 0, 0, 0, time.UTC)
		sembrarCapturaAgenda(ctx, t, q, m.usuario, capturaAgenda{cargoID: m.vb.CargoCCID, clienteID: m.clienteB, fecha: pendiente, estado: "P"})
		rechazada := time.Date(2026, 10, 15, 17, 0, 0, 0, time.UTC)
		sembrarCapturaAgenda(ctx, t, q, m.usuario, capturaAgenda{cargoID: m.vb.CargoCCID, clienteID: m.clienteB, fecha: rechazada, estado: "P", intentos: 2})
		// Borde de DA-8 (E-COB-032): un solo intento ya es rechazo.
		unIntento := time.Date(2026, 10, 16, 17, 0, 0, 0, time.UTC)
		sembrarCapturaAgenda(ctx, t, q, m.usuario, capturaAgenda{cargoID: m.vb.CargoCCID, clienteID: m.clienteB, fecha: unIntento, estado: "P", intentos: 1})
		sembrarCapturaAgenda(ctx, t, q, m.usuario, capturaAgenda{cargoID: m.va2.CargoCCID, clienteID: m.clienteA, fecha: pendiente, estado: "P"}) // venta no pedida

		// Control positivo: los triggers llenaron MSP_PAGOS_VENTAS con los seis abonos.
		var n int
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM MSP_PAGOS_VENTAS WHERE DOCTO_CC_ACR_ID IN (?, ?, ?)`,
			m.va1.CargoCCID, m.va2.CargoCCID, m.vb.CargoCCID).Scan(&n))
		require.Equal(t, 6, n, "control positivo: la caché de pagos tiene los seis abonos")

		ps, err := repoAgenda(pool).PagosDeVentas(ctx, []int{m.va1.CargoCCID, m.vb.CargoCCID}, desdeAgenda())
		require.NoError(t, err)
		assert.Equal(t, pagosVistos([]domain.PagoCompromiso{
			{VentaID: m.va1.CargoCCID, Fecha: civil(t, "2026-10-12")},
			{VentaID: m.va1.CargoCCID, Fecha: civil(t, "2026-10-13")},
			{VentaID: m.vb.CargoCCID, Instante: &capturado, Fecha: civil(t, "2026-10-12")},
			{VentaID: m.vb.CargoCCID, Instante: &pendiente, Fecha: civil(t, "2026-10-14")},
			{VentaID: m.vb.CargoCCID, Instante: &rechazada, Fecha: civil(t, "2026-10-15"), Rechazado: true},
			{VentaID: m.vb.CargoCCID, Instante: &unIntento, Fecha: civil(t, "2026-10-16"), Rechazado: true},
		}), pagosVistos(ps))

		ps, err = repoAgenda(pool).PagosDeVentas(ctx, nil, desdeAgenda())
		require.NoError(t, err)
		assert.Empty(t, ps)
	})
}

func civil(t *testing.T, s string) domain.FechaCivil {
	t.Helper()
	f, err := domain.ParseFechaCivil(s)
	require.NoError(t, err)
	return f
}
