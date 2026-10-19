//nolint:paralleltest // serial: cada prueba comparte una transacción que se revierte.
package desempenofb_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/infra/desempenofb"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

// Cobradores sintéticos: inexistentes en producción, sólo estas filas los llevan.
const (
	cobMovA = 987001 // con uid: captura cancelada más reciente + visita válida
	cobMovB = 987002 // sin uid: captura aplicada válida
	cobMovC = 987003 // con uid: sólo capturas pendientes
	cobMovD = 987004 // sin uid: la más reciente cancelada, una pendiente anterior
	cobMovE = 987005 // sin uid: la más reciente es de OTRA zona; gana la anterior de la suya
	cobMovF = 987006 // 260 capturas posteriores de otra zona no deben ocupar el lote
	cobMovJ = 987010 // captura aplicada sin cargo + una invisible reciente
	cobMovI = 987009 // la hora del abono (Actividad) contradice la de la captura
	cobMovK = 987011 // COBRADOR_ID de la captura de K: no es el de K (se atribuye por uid)
	cobMovX = 987012 // COBRADOR_ID de K, sin ninguna fila
	cobMovL = 987013 // sin uid: su única visita es de hace 30 días
)

type usuarioMov struct {
	UID        string
	CobradorID int
	ZonaID     int
}

type mundoMov struct {
	zona                                              int
	base                                              time.Time
	uidA, uidC                                        string
	usuarios                                          []usuarioMov
	esperado                                          map[string]string // uid → id de actividad que debe salir
	capCancelada, visitaA                             string            // ids de actividad esperados
	capB, capC, capD, capE, capF, capI, capJ, visitaB string
	uidK, capK, visitaL                               string
}

// sembrarMovimientos arma, dentro de la transacción de la prueba, un mundo con
// los casos que el último movimiento debe resolver igual que Actividad.
func sembrarMovimientos(ctx context.Context, t *testing.T, q firebird.Querier) mundoMov {
	t.Helper()
	microsipseed.RequiereConceptos(t, q, domain.ConceptoCobranzaEnRuta)
	w := mundoMov{zona: microsipseed.PrimeraZona(t, q), base: time.Date(2024, 3, 20, 16, 0, 0, 0, time.UTC)}
	cliente := microsipseed.ClienteEnZona(t, q, "ROSARIO VILLA LÓPEZ", w.zona)
	venta := microsipseed.VentaCredito(t, q, cliente, microsipseed.OpcionesVenta{})
	idA, uidA := usuarioSembrado(ctx, t, q)
	idC, uidC := usuarioSembrado(ctx, t, q)
	w.uidA, w.uidC = uidA, uidC

	abonoEn := func(fecha time.Time) (microsipseed.Abono, int, int) {
		a := microsipseed.AbonoAplicado(t, q, venta, microsipseed.OpcionesAbono{
			ConceptoCCID: domain.ConceptoCobranzaEnRuta, Importe: decimal.NewFromInt(200), Fecha: fecha,
			ConFormaCobro: true, FormaCobroID: domain.FormaCobroEfectivo,
		})
		return a, impteDe(ctx, t, q, a.DoctoCCID), a.DoctoCCID
	}
	abono := func() (microsipseed.Abono, int, int) { return abonoEn(diaAbono) }
	cargoDe, clienteDe := venta.CargoCCID, cliente
	sinCargo := false
	var capturaX func(id uuid.UUID, estadoForzado string, creador *uuid.UUID, cob, impte, docto int, h time.Time) uuid.UUID
	captura := func(creador *uuid.UUID, cob, impte, docto int, h time.Time) uuid.UUID {
		return capturaX(uuid.New(), "", creador, cob, impte, docto, h)
	}
	capturaX = func(id uuid.UUID, estadoForzado string, creador *uuid.UUID, cob, impte, docto int, h time.Time) uuid.UUID {
		estado, creadoPor := "P", uuid.Nil
		if impte != 0 {
			estado = "A"
		}
		if estadoForzado != "" {
			estado = estadoForzado
		}
		if creador != nil {
			creadoPor = *creador
		}
		sembrarPagoRecibido(ctx, t, q, pagoRecibidoSembrado{
			id: id, impteID: impte, doctoCCID: docto, cargoID: cargoDe, clienteID: clienteDe, cobradorID: cob,
			importe: decimal.NewFromInt(200), formaCobroID: domain.FormaCobroEfectivo,
			conceptoID: domain.ConceptoCobranzaEnRuta, fecha: h, recibido: h, estado: estado, createdBy: creadoPor,
			sinCreador: creador == nil, // captura sin autor: se atribuye por COBRADOR_ID
			sinCargo:   sinCargo,
		})
		return id
	}
	visita := func(cob int, h time.Time) string {
		id := uuid.New()
		sembrarVisita(ctx, t, q, visitaSembrada{
			id: id, clienteID: cliente, zonaID: w.zona, cobradorID: cob,
			tipo: "No se encontraba", fecha: h, lat: 18.4617, lng: -97.3928,
		})
		return domain.IDVisita(id.String())
	}

	// A (con uid): la captura más reciente está cancelada; la visita anterior es la válida.
	aA, iA, dA := abono()
	capA := captura(&idA, cobMovA, iA, dA, w.base.Add(2*time.Hour))
	microsipseed.CancelarAbono(t, q, aA)
	var vivos int
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM MSP_PAGOS_VENTAS WHERE IMPTE_DOCTO_CC_ID = ? AND CANCELADO = 'N'`, iA).Scan(&vivos))
	require.Zero(t, vivos, "la caché sigue la cancelación por su trigger, sin escribirla desde la prueba")
	w.capCancelada = domain.IDPagoAplicado(iA)
	_ = capA
	w.visitaA = visita(cobMovA, w.base.Add(time.Hour))
	// Fuera del rango o de la zona: no deben ganar.
	visita(cobMovA, w.base.Add(24*time.Hour))

	// B (sin uid): captura aplicada y vigente, más reciente que su visita.
	_, iB, dB := abono()
	captura(nil, cobMovB, iB, dB, w.base)
	w.capB = domain.IDPagoAplicado(iB)
	w.visitaB = visita(cobMovB, w.base.Add(-30*time.Minute))

	// C (con uid): dos pendientes; gana la más reciente.
	captura(&idC, cobMovC, 0, 0, w.base.Add(30*time.Minute))
	nueva := captura(&idC, cobMovC, 0, 0, w.base.Add(90*time.Minute))
	w.capC = domain.IDPagoPendiente(nueva.String())

	// D (sin uid): la más reciente cancelada; el retroceso encuentra la pendiente anterior.
	aD, iD, dD := abono()
	captura(nil, cobMovD, iD, dD, w.base.Add(3*time.Hour))
	microsipseed.CancelarAbono(t, q, aD)
	vieja := captura(nil, cobMovD, 0, 0, w.base.Add(45*time.Minute))
	w.capD = domain.IDPagoPendiente(vieja.String())

	// E (sin uid): la captura más reciente cuelga de una venta de otra zona.
	vieja2 := captura(nil, cobMovE, 0, 0, w.base.Add(20*time.Minute))
	w.capE = domain.IDPagoPendiente(vieja2.String())
	zona2 := segundaZona(ctx, t, q, w.zona)
	cliente2 := microsipseed.ClienteEnZona(t, q, "MARTHA ELENA RUIZ", zona2)
	venta2 := microsipseed.VentaCredito(t, q, cliente2, microsipseed.OpcionesVenta{})
	cargoDe, clienteDe = venta2.CargoCCID, cliente2
	captura(nil, cobMovE, 0, 0, w.base.Add(100*time.Minute))

	// F: una pendiente válida y 260 capturas MÁS RECIENTES de otra zona.
	cargoDe, clienteDe = venta.CargoCCID, cliente
	w.capF = domain.IDPagoPendiente(captura(nil, cobMovF, 0, 0, w.base.Add(10*time.Minute)).String())
	cargoDe, clienteDe = venta2.CargoCCID, cliente2
	for i := range 260 {
		captura(nil, cobMovF, 0, 0, w.base.Add(11*time.Minute+time.Duration(i)*time.Second)) // MÁS recientes que la válida
	}

	// J: la captura aplicada no tiene CARGO_DOCTO_CC_ID (así son las 87,938 de
	// dev) y hay una invisible reciente; el filtro por cargo de una versión
	// anterior la perdía.
	cargoDe, clienteDe = venta.CargoCCID, cliente
	_, iJ, dJ := abono()
	sinCargo = true
	captura(nil, cobMovJ, iJ, dJ, w.base.Add(15*time.Minute))
	sinCargo = false
	capturaX(uuid.New(), "A", nil, cobMovJ, 0, 0, w.base.Add(55*time.Minute))
	w.capJ = domain.IDPagoAplicado(iJ)

	// I: la fecha del abono contradice la de la captura. La captura más reciente
	// (pr.FECHA) cuelga de un abono de un día ANTES; la anterior, de uno del día
	// del reloj. La propiedad contra Actividad decide quién gana (E-INF-023).
	cargoDe, clienteDe = venta.CargoCCID, cliente
	_, iViejo, dViejo := abonoEn(diaAbono.AddDate(0, 0, -1))
	_, iNuevo, dNuevo := abonoEn(diaAbono)
	captura(nil, cobMovI, iViejo, dViejo, w.base.Add(2*time.Hour+30*time.Minute))
	captura(nil, cobMovI, iNuevo, dNuevo, w.base.Add(20*time.Minute))
	w.capI = domain.IDPagoAplicado(iViejo) // MEDIDO: Actividad sigue la fecha de la captura, no la del abono

	// K (con uid, E-INF-023): su captura, de hace 3 días (etapa de 7 d), trae
	// un COBRADOR_ID que no es el suyo: sólo el uid la atribuye, así que el
	// filtro previo por registradores necesita la rama del uid.
	idK, uidK := usuarioSembrado(ctx, t, q)
	w.uidK = uidK
	cargoDe, clienteDe = venta.CargoCCID, cliente
	w.capK = domain.IDPagoPendiente(captura(&idK, cobMovK, 0, 0, w.base.AddDate(0, 0, -3)).String())

	// L (sin uid, E-INF-023): su única visita es de hace 30 días (etapa de 92 d).
	w.visitaL = visita(cobMovL, w.base.AddDate(0, 0, -30))

	w.usuarios = []usuarioMov{
		{UID: uidA, CobradorID: cobMovA, ZonaID: w.zona},
		{UID: "uid-b", CobradorID: cobMovB, ZonaID: w.zona},
		{UID: uidC, CobradorID: cobMovC, ZonaID: w.zona},
		{UID: "uid-d", CobradorID: cobMovD, ZonaID: w.zona},
		{UID: "uid-e", CobradorID: cobMovE, ZonaID: w.zona},
		{UID: "uid-f", CobradorID: cobMovF, ZonaID: w.zona},
		{UID: "uid-i", CobradorID: cobMovI, ZonaID: w.zona},
		{UID: "uid-j", CobradorID: cobMovJ, ZonaID: w.zona},
		{UID: uidK, CobradorID: cobMovX, ZonaID: w.zona},
		{UID: "uid-l", CobradorID: cobMovL, ZonaID: w.zona},
	}
	w.esperado = map[string]string{
		uidA: w.visitaA, "uid-b": w.capB, uidC: w.capC, "uid-d": w.capD, "uid-e": w.capE,
		"uid-f": w.capF, "uid-i": w.capI, "uid-j": w.capJ, uidK: w.capK, "uid-l": w.visitaL,
	}
	return w
}

type usuariosPropiedad struct{ us []domain.UsuarioCobranza }

func (f usuariosPropiedad) ListarUsuarios(context.Context) ([]domain.UsuarioCobranza, error) {
	return f.us, nil
}

func (usuariosPropiedad) CobroSemana(context.Context, domain.UsuarioCobranza) (domain.CobroSemana, error) {
	return domain.CobroSemana{}, nil
}

type relojPropiedad struct{ t time.Time }

func (r relojPropiedad) Now() time.Time { return r.t }

// Propiedad (E-INF-020, E-INF-023, contrato §8 del 2026-10-18): para cada
// usuario sembrado, el UltimoMovimiento del lote GET /desempeno/ultimo-movimiento
// —y el de la ficha— es el primer id que Actividad(uid) mostraría para él en
// [ahora − 92 d, ahora]. El tablero (semana vencida) da el mismo valor sólo si
// cae en los últimos 7 días; si no, null. Control positivo: los diez tienen
// actividad y L (hace 30 días) sale en el lote y no en el tablero.
func TestUltimoMovimientoIgualAPrimeraActividad_E_INF_023(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		w := sembrarMovimientos(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		ahora := w.base.Add(4 * time.Hour)
		viejo := ahora.AddDate(0, 0, -200)
		var us []domain.UsuarioCobranza
		var uids []string
		for i, u := range w.usuarios {
			us = append(us, domain.UsuarioCobranza{
				UID: u.UID, Nombre: []string{"Ana Lilia Ortega", "Beto Ruiz Cano", "Carla Mena Soto", "Diego Paz Luna", "Elena Rios Paz", "Fabian Leal Mora", "Irma Soto Vega", "Julia Pena Rey", "Karla Ibarra Nava", "Luis Mora Cid"}[i],
				CobradorID: u.CobradorID, ZonaID: u.ZonaID, ZonaNombre: "ZONA", InicioSemana: &viejo,
			})
			uids = append(uids, u.UID)
		}
		repo := desempenofb.NewActividadesRepo(pool)
		svc := desempenoapp.NewService(usuariosPropiedad{us}, repo, desempenofb.NewCuentasRepo(pool),
			relojPropiedad{ahora}, firebird.BusinessTZ())
		lote, err := svc.UltimosMovimientos(ctx, desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: strings.Join(uids, ",")})
		require.NoError(t, err)
		require.Len(t, lote.Usuarios, len(uids), "todos configurados: todos salen")
		tb, err := svc.Tablero(ctx, desempenoapp.TableroInput{Contrato: "2.2"})
		require.NoError(t, err)
		enTablero := map[string]*desempenoapp.UltimoMovimiento{}
		for _, f := range tb.Filas {
			enTablero[f.Usuario.UID] = f.UltimoMovimiento
		}
		con, soloLote := 0, 0
		for i, l := range lote.Usuarios {
			uid := l.UID
			require.Equal(t, uids[i], uid, "el orden de la consulta")
			pag, err := svc.Actividad(ctx, uid, desempenoapp.FiltroActividadInput{
				Desde: ahora.Add(-desempenoapp.RangoMaximo).Format(time.RFC3339), Hasta: ahora.Format(time.RFC3339),
				RegistradoPor: []string{uid},
			})
			require.NoError(t, err, uid)
			if len(pag.Items) == 0 {
				assert.Nil(t, l.UltimoMovimiento, uid)
				continue
			}
			con++
			require.NotNil(t, l.UltimoMovimiento, uid)
			assert.Equal(t, pag.Items[0].ID, l.UltimoMovimiento.ID, uid)
			assert.Equal(t, pag.Items[0].Tipo, l.UltimoMovimiento.Tipo, uid)
			assert.Equal(t, w.esperado[uid], l.UltimoMovimiento.ID, "el caso sembrado de "+uid)

			ficha, err := svc.Usuario(ctx, uid, desempenoapp.TableroInput{Contrato: "2.2"})
			require.NoError(t, err, uid)
			assert.Equal(t, l.UltimoMovimiento, ficha.Fila.UltimoMovimiento, "ficha = lote: "+uid)

			if pag.Items[0].Hora.Before(ahora.Add(-7 * 24 * time.Hour)) {
				soloLote++
				assert.Nil(t, enTablero[uid], "más de 7 días: el tablero da null: "+uid)
				continue
			}
			assert.Equal(t, l.UltimoMovimiento, enTablero[uid], "en 7 días el tablero coincide: "+uid)
		}
		assert.Equal(t, len(w.usuarios), con, "control positivo: los diez sembrados tienen actividad")
		assert.Equal(t, 1, soloLote, "control positivo: L (hace 30 días) sale en el lote y no en el tablero")
		assert.Equal(t, w.visitaL, movimientoDelLote(lote, "uid-l"))
	})
}

func movimientoDelLote(v desempenoapp.VistaUltimosMovimientos, uid string) string {
	for _, u := range v.Usuarios {
		if u.UID == uid && u.UltimoMovimiento != nil {
			return u.UltimoMovimiento.ID
		}
	}
	return ""
}

// E-INF-023: el filtro previo por registradores de ActividadesZonasDe deja
// EXACTAMENTE las actividades de la app de ActividadesZonas cuyo uid o
// COBRADOR_ID crudo está en la lista (ni una de menos: si quitara alguna, el
// último movimiento podría salir distinto de Actividad), en el mismo orden.
func TestActividadesZonasDe_SubconjuntoPorRegistradores_E_INF_023(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		w := sembrarMovimientos(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		ahora := w.base.Add(4 * time.Hour)
		repo := desempenofb.NewActividadesRepo(pool)
		cs := []outbound.ConsultaActividades{{ZonaID: w.zona, Desde: ahora.Add(-desempenoapp.RangoMaximo), Hasta: ahora}}
		var reg outbound.Registradores
		for _, u := range w.usuarios {
			reg.UIDs = append(reg.UIDs, u.UID)
			reg.CobradorIDs = append(reg.CobradorIDs, u.CobradorID)
		}
		todas, err := repo.ActividadesZonas(ctx, cs)
		require.NoError(t, err)
		filtradas, err := repo.ActividadesZonasDe(ctx, cs, reg)
		require.NoError(t, err)
		uids, cobs := map[string]bool{}, map[int]bool{}
		for _, u := range reg.UIDs {
			uids[u] = true
		}
		for _, c := range reg.CobradorIDs {
			cobs[c] = true
		}
		var esperadas []string
		for _, a := range todas[0] {
			rp := a.RegistradoPor
			if rp.Origen == domain.OrigenApp && (uids[rp.UsuarioUID] || cobs[rp.CobradorID]) {
				esperadas = append(esperadas, a.ID)
			}
		}
		var obtenidas []string
		for _, a := range filtradas[0] {
			obtenidas = append(obtenidas, a.ID)
		}
		assert.Equal(t, esperadas, obtenidas)
		assert.Contains(t, obtenidas, w.capK, "control positivo: la de K sólo casa por uid")
		assert.Contains(t, obtenidas, w.visitaL, "control positivo: una visita casa por COBRADOR_ID")
		assert.Less(t, len(obtenidas), len(todas[0]), "control positivo: el filtro sí quita filas ajenas")
	})
}
