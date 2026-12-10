// Package app_test contains tests for application commands.
package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// The five permission codes of spec §7, as pointers so a fake can deny exactly
// one without spelling out the other four.
var (
	permLeer       = domain.PermisoLeer
	permCrear      = domain.PermisoCrear
	permActualizar = domain.PermisoActualizar
	permAutorizar  = domain.PermisoAutorizar
	permCerrar     = domain.PermisoCerrar
)

// nombreIdentity is the caller's name the fake Identity returns. It is
// deliberately absent from every seeded folio and event (those keep "Juan"), so
// an actor that reads AbiertoPor or a stored row instead of Identity is caught
// by the name alone.
const nombreIdentity = "Itzel Domínguez Ochoa"

func setupService() (*app.Service, *fakeGarantiaRepo, *fakeEventoRepo, *fakeFolioGen, *fakeTxRunner, *fakeIdentity, *fakeClock, *registrador) {
	return setupServiceCon(nuevasVentasFake())
}

// setupServiceCon is setupService with the sales port the test controls.
func setupServiceCon(ventas *fakeVentas) (*app.Service, *fakeGarantiaRepo, *fakeEventoRepo, *fakeFolioGen, *fakeTxRunner, *fakeIdentity, *fakeClock, *registrador) {
	return setupServiceAbiertos(ventas, &fakeAbiertos{})
}

// setupServiceAbiertos is setupServiceCon with the open folios the test
// controls.
func setupServiceAbiertos(ventas *fakeVentas, abiertos *fakeAbiertos) (*app.Service, *fakeGarantiaRepo, *fakeEventoRepo, *fakeFolioGen, *fakeTxRunner, *fakeIdentity, *fakeClock, *registrador) {
	grepo := newFakeGarantiaRepo()
	erepo := newFakeEventoRepo()
	ord := &registrador{}
	grepo.orden = ord
	erepo.orden = ord
	fgen := &fakeFolioGen{nums: []int{1001}}
	tx := &fakeTxRunner{}
	tx.onCommit = grepo.commit
	tx.onRollback = grepo.rollback
	abiertos.tx = tx
	id := &fakeIdentity{usuario: outbound.Usuario{ID: "u1", Nombre: nombreIdentity}}
	clk := &fakeClock{now: time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)}
	svc := app.NewService(app.Deps{
		Ventas:         ventas,
		Bandeja:        abiertos,
		GarantiaRepo:   grepo,
		EventoRepo:     erepo,
		ImagenRepo:     grepo.imagenes,
		FolioGenerator: fgen,
		TxRunner:       tx,
		Identity:       id,
		Clock:          clk,
		Storage:        grepo.storage,
	})
	return svc, grepo, erepo, fgen, tx, id, clk, ord
}

func TestAbrirGarantia_CaminoFeliz(t *testing.T) {
	t.Parallel()
	svc, grepo, _, fgen, tx, _, clk, _ := setupService()
	cmd := app.AbrirGarantiaCmd{
		Origen:            domain.OrigenFolioPiso,
		Description:       "mueble roto",
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	}
	g, err := svc.AbrirGarantia(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if g == nil {
		t.Fatal("garantia nil")
	}
	if fgen.calls != 1 {
		t.Errorf("folio calls = %d", fgen.calls)
	}
	if tx.calls < 1 {
		t.Errorf("tx.calls = %d", tx.calls)
	}
	if len(grepo.created) != 1 {
		t.Errorf("created = %d", len(grepo.created))
	}
	if g.AbiertoPor() != nombreIdentity {
		t.Errorf("AbiertoPor = %q, want el nombre que trae Identity", g.AbiertoPor())
	}
}

func TestAbrirGarantia_NoAutenticado(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, tx, id, clk, _ := setupService()
	id.errUser = domain.ErrUsuarioNoAutenticado
	cmd := app.AbrirGarantiaCmd{
		Origen:          domain.OrigenFolioPiso,
		Description:     "mueble",
		DeviceCreatedAt: clk.Now(),
	}
	_, err := svc.AbrirGarantia(context.Background(), cmd)
	if !errors.Is(err, domain.ErrUsuarioNoAutenticado) {
		t.Fatalf("want ErrUsuarioNoAutenticado, got %v", err)
	}
	if tx.calls != 0 || len(grepo.created) != 0 {
		t.Errorf("no debe escribir: tx=%d created=%d", tx.calls, len(grepo.created))
	}
}

func TestAbrirGarantia_SinPermisoCrear(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, tx, id, clk, _ := setupService()
	id.denegar = &permCrear
	cmd := app.AbrirGarantiaCmd{
		Origen:          domain.OrigenFolioPiso,
		Description:     "mueble",
		DeviceCreatedAt: clk.Now(),
	}
	_, err := svc.AbrirGarantia(context.Background(), cmd)
	if !errors.Is(err, domain.ErrPermisoDenegado) {
		t.Fatalf("want ErrPermisoDenegado, got %v", err)
	}
	if tx.calls != 0 || len(grepo.created) != 0 {
		t.Errorf("no debe escribir: tx=%d created=%d", tx.calls, len(grepo.created))
	}
}

// TestAbrirGarantia_PisoConGPSDelAgente pins review round 2, punto 2: the two
// GPS of the command are different data. The agent's position belongs to the
// folio_abierto event and is legal on a piso folio; only the address GPS
// (DomicilioGPS*) is rejected there. Before the split, one field fed both and
// a phone that reported its position could not open a piso folio at all.
func TestAbrirGarantia_PisoConGPSDelAgente(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, _, _, clk, _ := setupService()
	lat, lon := 19.4326, -99.1332

	g, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen:            domain.OrigenFolioPiso,
		Description:       "mueble roto",
		GPSLat:            &lat,
		GPSLon:            &lon,
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	})
	if err != nil {
		t.Fatalf("un folio de piso con la posicion del agente no debe fallar: %v", err)
	}
	if g.GPSLat() != nil || g.GPSLon() != nil {
		t.Errorf("el GPS del agente no es domicilio: folio GPS = %v/%v, want nil", g.GPSLat(), g.GPSLon())
	}
	ev := unicoEventoPendiente(t, grepo.lastCreated)
	if ev.GPSLat() == nil || *ev.GPSLat() != lat || ev.GPSLon() == nil || *ev.GPSLon() != lon {
		t.Errorf("evento GPS = %v/%v, want %v/%v", ev.GPSLat(), ev.GPSLon(), lat, lon)
	}
}

// TestAbrirGarantia_PisoConDomicilioGPS is the control of the test above: the
// address GPS of a piso folio is still rejected by the domain.
func TestAbrirGarantia_PisoConDomicilioGPS(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, _, _, clk, _ := setupService()
	lat, lon := 19.4326, -99.1332

	_, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen:            domain.OrigenFolioPiso,
		Description:       "mueble roto",
		DomicilioGPSLat:   &lat,
		DomicilioGPSLon:   &lon,
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	})
	if !errors.Is(err, domain.ErrDomicilioNoPermitido) {
		t.Fatalf("want ErrDomicilioNoPermitido, got %v", err)
	}
	if len(grepo.created) != 0 {
		t.Errorf("created = %d, want 0", len(grepo.created))
	}
}

// TestAbrirGarantia_ClienteGuardaLosDosGPS proves the split keeps both values
// apart on a cliente folio: the address GPS ends in the folio and the agent's
// in the event (spec §3.1 y §3.3).
// TestAbrirGarantia_ClienteDesdeLaVenta: the server derives the account state,
// the warranty validity and the address from the sale; whatever the phone
// sends for them is ignored. The folio GPS is the client's (an estimate) and
// the event GPS is the agent's.
func TestAbrirGarantia_ClienteDesdeLaVenta(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, _, _, clk, _ := setupService()
	cliente, venta := 77, 9001
	inventado := domain.EstadoCuentaLiquidada
	vigenciaInventada := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	ageLat, ageLon := 20.6601, -103.3500

	g, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen:            domain.OrigenFolioCliente,
		ClienteID:         &cliente,
		VentaID:           &venta,
		EstadoCuenta:      &inventado,
		VigenciaHasta:     &vigenciaInventada,
		Calle:             "calle que manda el teléfono",
		Description:       "cómoda con puerta quebrada",
		GPSLat:            &ageLat,
		GPSLon:            &ageLon,
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	})
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if g.EstadoCuenta() == nil || *g.EstadoCuenta() != domain.EstadoCuentaSaldoPendiente {
		t.Errorf("estado de cuenta = %v, want saldo_pendiente (de la venta)", g.EstadoCuenta())
	}
	if g.VigenciaHasta() == nil || !g.VigenciaHasta().Equal(time.Date(2027, 3, 14, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("vigencia = %v, want 2027-03-14", g.VigenciaHasta())
	}
	if g.Calle() != "Av. Chapultepec" || g.NumeroExterior() != "412" || g.Ciudad() != "Guadalajara" || g.CodigoPostal() != "" {
		t.Errorf("domicilio = %q %q %q %q", g.Calle(), g.NumeroExterior(), g.Ciudad(), g.CodigoPostal())
	}
	if g.GPSLat() == nil || *g.GPSLat() != 20.6597 {
		t.Errorf("folio GPS = %v, want el del cliente", g.GPSLat())
	}
	if g.ClienteNombre() != "Mariana Quintero Salas" || g.ClienteID() == nil || *g.ClienteID() != 77 {
		t.Errorf("cliente = %v %q, want 77 y el nombre de la venta", g.ClienteID(), g.ClienteNombre())
	}
	ev := unicoEventoPendiente(t, grepo.lastCreated)
	if ev.GPSLat() == nil || *ev.GPSLat() != ageLat || ev.GPSLon() == nil || *ev.GPSLon() != ageLon {
		t.Errorf("evento GPS = %v/%v, want el agente %v/%v", ev.GPSLat(), ev.GPSLon(), ageLat, ageLon)
	}
}

// TestAbrirGarantia_ClienteOVentaQueNoExisten: an unknown client or a sale that
// is not the client's fails before the transaction opens.
func TestAbrirGarantia_ClienteOVentaQueNoExisten(t *testing.T) {
	t.Parallel()
	casos := map[string]struct {
		cliente, venta int
		want           error
	}{
		"cliente":       {404, 9001, domain.ErrClienteNoEncontrado},
		"venta_de_otro": {77, 5555, domain.ErrVentaNoEsDelCliente},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			svc, grepo, _, fgen, _, _, clk, _ := setupService()
			_, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
				Origen: domain.OrigenFolioCliente, ClienteID: &c.cliente, VentaID: &c.venta,
				Description: "no enfría", ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
			})
			if !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if len(grepo.created) != 0 || fgen.calls != 0 {
				t.Errorf("no debe crear ni pedir folio")
			}
		})
	}
}

// TestAbrirGarantia_ClienteSinVentaID: without a sale there is nothing to read;
// the domain answers with its own sentinel.
func TestAbrirGarantia_ClienteSinVentaID(t *testing.T) {
	t.Parallel()
	svc, _, _, _, _, _, clk, _ := setupService()
	cliente := 77
	_, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioCliente, ClienteID: &cliente,
		Description: "no enfría", ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
	})
	if !errors.Is(err, domain.ErrVentaIDObligatorio) {
		t.Fatalf("want ErrVentaIDObligatorio, got %v", err)
	}
}

// TestAbrirGarantia_DevuelveElFolioReleido pins review nota 1 (R12): the command
// answers with the folio re-read from the store, not with the aggregate it built
// in memory. The two are distinguishable here: the aggregate handed to Crear
// still carries its pending folio_abierto event, while a folio read back carries
// none. Returning the in-memory one would make the first call and the replay of
// the same key answer two different shapes, which is exactly what the re-read
// avoids.
func TestAbrirGarantia_DevuelveElFolioReleido(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, _, _, clk, _ := setupService()

	g, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen:            domain.OrigenFolioPiso,
		Description:       "mueble roto",
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	})
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if grepo.lastCreated == nil {
		t.Fatal("el repo no recibió ningún agregado")
	}
	if n := grepo.lastCreated.EventosPendientesCount(); n != 1 {
		t.Fatalf("el agregado en memoria trae %d eventos pendientes, want 1", n)
	}
	if g.ID() != grepo.lastCreated.ID() {
		t.Errorf("ID() = %s, want %s", g.ID(), grepo.lastCreated.ID())
	}
	if n := g.EventosPendientesCount(); n != 0 {
		t.Errorf("la respuesta trae %d eventos pendientes, want 0: se espera el folio releído, no el de memoria", n)
	}
}
