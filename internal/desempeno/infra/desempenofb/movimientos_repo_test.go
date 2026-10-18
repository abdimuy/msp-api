//nolint:paralleltest // serial: cada prueba comparte una transacción que se revierte.
package desempenofb_test

import (
	"context"
	"fmt"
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
	cobMovG = 987007 // 55 capturas invisibles con la MISMA fecha: el cursor (FECHA, ID) no salta empates
	cobMovI = 987009 // la hora del abono (Actividad) contradice la de la captura
	cobMovH = 987008 // 260 invisibles de su zona: se agota el tope y se cae a la lectura de la zona
)

type mundoMov struct {
	zona                                                    int
	base                                                    time.Time
	uidA, uidC                                              string
	usuarios                                                []outbound.UsuarioMovimientos
	capCancelada, visitaA                                   string // ids de actividad esperados
	capB, capC, capD, capE, capF, capG, capH, capI, visitaB string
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

	abonoEn := func(fecha time.Time) (int, int) {
		a := microsipseed.AbonoAplicado(t, q, venta, microsipseed.OpcionesAbono{
			ConceptoCCID: domain.ConceptoCobranzaEnRuta, Importe: decimal.NewFromInt(200), Fecha: fecha,
			ConFormaCobro: true, FormaCobroID: domain.FormaCobroEfectivo,
		})
		return impteDe(ctx, t, q, a.DoctoCCID), a.DoctoCCID
	}
	abono := func() (int, int) { return abonoEn(diaAbono) }
	cargoDe, clienteDe := venta.CargoCCID, cliente
	var capturaX func(id uuid.UUID, estadoForzado string, creador *uuid.UUID, cob, impte, docto int, h time.Time) uuid.UUID
	captura := func(creador *uuid.UUID, cob, impte, docto int, h time.Time) uuid.UUID {
		return capturaX(uuid.New(), "", creador, cob, impte, docto, h)
	}
	capturaX = func(id uuid.UUID, estadoForzado string, creador *uuid.UUID, cob, impte, docto int, h time.Time) uuid.UUID {
		estado, creadoPor := "P", idA // sin autor: se anula abajo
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
		})
		if creador == nil { // captura sin autor: se atribuye por COBRADOR_ID
			_, err := q.ExecContext(ctx, `UPDATE MSP_PAGOS_RECIBIDOS SET CREATED_BY = NULL WHERE ID = ?`, id.String())
			require.NoError(t, err)
		}
		return id
	}
	cancelar := func(impte int) {
		for _, tabla := range []string{"MSP_PAGOS_VENTAS", "IMPORTES_DOCTOS_CC"} {
			_, err := q.ExecContext(ctx, `UPDATE `+tabla+` SET CANCELADO = 'S' WHERE IMPTE_DOCTO_CC_ID = ?`, impte)
			require.NoError(t, err, tabla)
		}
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
	iA, dA := abono()
	capA := captura(&idA, cobMovA, iA, dA, w.base.Add(2*time.Hour))
	cancelar(iA)
	w.capCancelada = domain.IDPagoAplicado(iA)
	_ = capA
	w.visitaA = visita(cobMovA, w.base.Add(time.Hour))
	// Fuera del rango o de la zona: no deben ganar.
	visita(cobMovA, w.base.Add(24*time.Hour))

	// B (sin uid): captura aplicada y vigente, más reciente que su visita.
	iB, dB := abono()
	captura(nil, cobMovB, iB, dB, w.base)
	w.capB = domain.IDPagoAplicado(iB)
	w.visitaB = visita(cobMovB, w.base.Add(-30*time.Minute))

	// C (con uid): dos pendientes; gana la más reciente.
	captura(&idC, cobMovC, 0, 0, w.base.Add(30*time.Minute))
	nueva := captura(&idC, cobMovC, 0, 0, w.base.Add(90*time.Minute))
	w.capC = domain.IDPagoPendiente(nueva.String())

	// D (sin uid): la más reciente cancelada; el retroceso encuentra la pendiente anterior.
	iD, dD := abono()
	captura(nil, cobMovD, iD, dD, w.base.Add(3*time.Hour))
	cancelar(iD)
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
		captura(nil, cobMovF, 0, 0, w.base.Add(time.Duration(60+i)*time.Second))
	}

	// G: empates. 55 capturas invisibles (ESTADO 'A', sin abono) con la misma
	// fecha y ids altos, y la válida con el id más bajo de esa misma fecha.
	cargoDe, clienteDe = venta.CargoCCID, cliente
	capturaX(uuid.New(), "A", nil, cobMovG, 0, 0, w.base.Add(50*time.Minute)) // más reciente: obliga a retroceder
	empate := w.base.Add(30 * time.Minute)
	for i := range 55 {
		capturaX(uuid.MustParse(fmt.Sprintf("ffffffff-ffff-ffff-ffff-%012x", 0xffff-i)), "A", nil, cobMovG, 0, 0, empate)
	}
	valida := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	capturaX(valida, "", nil, cobMovG, 0, 0, empate)
	w.capG = domain.IDPagoPendiente(valida.String())

	// H: 260 invisibles de SU zona (más recientes) y una pendiente válida antigua.
	w.capH = domain.IDPagoPendiente(captura(nil, cobMovH, 0, 0, w.base.Add(5*time.Minute)).String())
	for i := range 260 {
		capturaX(uuid.New(), "A", nil, cobMovH, 0, 0, w.base.Add(time.Duration(600+i)*time.Second))
	}

	// I: la fecha del abono contradice la de la captura. La captura más reciente
	// (pr.FECHA) cuelga de un abono de un día ANTES; la anterior, de uno del día
	// del reloj. La propiedad contra Actividad decide quién gana (E-INF-023).
	cargoDe, clienteDe = venta.CargoCCID, cliente
	iViejo, dViejo := abonoEn(diaAbono.AddDate(0, 0, -1))
	iNuevo, dNuevo := abonoEn(diaAbono)
	captura(nil, cobMovI, iViejo, dViejo, w.base.Add(2*time.Hour+30*time.Minute))
	captura(nil, cobMovI, iNuevo, dNuevo, w.base.Add(20*time.Minute))
	w.capI = domain.IDPagoAplicado(iViejo) // MEDIDO: Actividad sigue la fecha de la captura, no la del abono

	w.usuarios = []outbound.UsuarioMovimientos{
		{UID: uidA, CobradorID: cobMovA, ZonaID: w.zona},
		{UID: "uid-b", CobradorID: cobMovB, ZonaID: w.zona},
		{UID: uidC, CobradorID: cobMovC, ZonaID: w.zona},
		{UID: "uid-d", CobradorID: cobMovD, ZonaID: w.zona},
		{UID: "uid-e", CobradorID: cobMovE, ZonaID: w.zona},
		{UID: "uid-f", CobradorID: cobMovF, ZonaID: w.zona},
		{UID: "uid-g", CobradorID: cobMovG, ZonaID: w.zona},
		{UID: "uid-h", CobradorID: cobMovH, ZonaID: w.zona},
		{UID: "uid-i", CobradorID: cobMovI, ZonaID: w.zona},
	}
	return w
}

// E-INF-020 / E-INF-023: el último movimiento es lo que Actividad mostraría
// primero, con su visibilidad (abono vivo), no la captura cancelada.
func TestMovimientosRecientes_VisibleComoActividad_E_INF_023(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		w := sembrarMovimientos(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		acts, err := desempenofb.NewActividadesRepo(pool).MovimientosRecientes(ctx, outbound.ConsultaMovimientos{
			Usuarios: w.usuarios, Desde: w.base.Add(-time.Hour), Hasta: w.base.Add(4 * time.Hour),
		})
		require.NoError(t, err)
		ids := map[string]domain.RegistradoPor{}
		for _, a := range acts {
			ids[a.ID] = a.RegistradoPor
		}
		assert.Contains(t, ids, w.visitaA, "A: la visita válida, no la captura cancelada más reciente")
		assert.NotContains(t, ids, w.capCancelada, "una captura con abono cancelado no es visible")
		assert.Contains(t, ids, w.capB)
		assert.Contains(t, ids, w.visitaB, "las visitas de B también son candidatas; el servicio elige la más reciente")
		assert.Contains(t, ids, w.capC)
		assert.Contains(t, ids, w.capD, "D: retrocede de la cancelada a la pendiente anterior")
		assert.Contains(t, ids, w.capE, "E: la captura de otra zona no cuenta; gana la de su zona")
		assert.Contains(t, ids, w.capF, "F: 260 capturas de otra zona no ocupan el lote")
		assert.Contains(t, ids, w.capG, "G: el cursor (FECHA, ID) no salta empates")
		assert.Contains(t, ids, w.capH, "H: pasado el tope se lee la zona; nunca vacío si Actividad tiene item")
		assert.Contains(t, ids, w.capI, "I: gana la captura más reciente aunque su abono sea de un día antes")
		assert.Equal(t, w.uidC, ids[w.capC].UsuarioUID, "CREATED_BY → FIREBASE_UID")
		assert.Equal(t, cobMovB, ids[w.capB].CobradorID)
		// Sin duplicados ni extras: una visita y un pago como máximo por usuario.
		assert.LessOrEqual(t, len(acts), 2*len(w.usuarios))
	})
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

// Propiedad (E-INF-020, E-INF-023): para cada usuario sembrado, el
// UltimoMovimiento del tablero v2.2 (semana vencida) es el primer id que
// Actividad(uid) mostraría para él en [ahora − 92 d, ahora].
func TestUltimoMovimientoIgualAPrimeraActividad_E_INF_023(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		w := sembrarMovimientos(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		ahora := w.base.Add(4 * time.Hour)
		viejo := ahora.AddDate(0, 0, -200)
		var us []domain.UsuarioCobranza
		for i, u := range w.usuarios {
			us = append(us, domain.UsuarioCobranza{
				UID: u.UID, Nombre: []string{"Ana Lilia Ortega", "Beto Ruiz Cano", "Carla Mena Soto", "Diego Paz Luna", "Elena Rios Paz", "Fabian Leal Mora", "Gloria Nava Cruz", "Hector Ibarra Gil", "Irma Soto Vega"}[i],
				CobradorID: u.CobradorID, ZonaID: u.ZonaID, ZonaNombre: "ZONA", InicioSemana: &viejo,
			})
		}
		repo := desempenofb.NewActividadesRepo(pool)
		svc := desempenoapp.NewService(usuariosPropiedad{us}, repo, desempenofb.NewCuentasRepo(pool),
			relojPropiedad{ahora}, firebird.BusinessTZ())
		tb, err := svc.Tablero(ctx, desempenoapp.TableroInput{Contrato: "2.2"})
		require.NoError(t, err)
		con := 0
		for _, f := range tb.Filas {
			pag, err := svc.Actividad(ctx, f.Usuario.UID, desempenoapp.FiltroActividadInput{
				Desde: ahora.Add(-desempenoapp.RangoMaximo).Format(time.RFC3339), Hasta: ahora.Format(time.RFC3339),
				RegistradoPor: []string{f.Usuario.UID},
			})
			require.NoError(t, err, f.Usuario.UID)
			if len(pag.Items) == 0 {
				assert.Nil(t, f.UltimoMovimiento, f.Usuario.UID)
				continue
			}
			con++
			require.NotNil(t, f.UltimoMovimiento, f.Usuario.UID)
			assert.Equal(t, pag.Items[0].ID, f.UltimoMovimiento.ID, f.Usuario.UID)
			assert.Equal(t, pag.Items[0].Tipo, f.UltimoMovimiento.Tipo, f.Usuario.UID)
		}
		assert.Equal(t, len(w.usuarios), con, "control positivo: los nueve sembrados tienen actividad")
	})
}
