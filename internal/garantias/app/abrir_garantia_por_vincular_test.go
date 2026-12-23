// Package app_test contains tests for application commands.
package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// cmdClienteSinVenta is the opening command of client 77 (Mariana Quintero Salas, sales
// 9001 "S00118233" and 8500 "S00109874"); the test fills the sale fields.
func cmdClienteSinVenta(clk *fakeClock) app.AbrirGarantiaCmd {
	cliente := 77
	return app.AbrirGarantiaCmd{
		Origen:            domain.OrigenFolioCliente,
		ClienteID:         &cliente,
		Description:       "cómoda con puerta quebrada",
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	}
}

// TestAbrirGarantia_PorFolio_Resuelta: a folio the client's sales carry opens
// exactly like venta_id, with the sale found by the lookup by folio (any case,
// padded) and not by the list of recent sales.
func TestAbrirGarantia_PorFolio_Resuelta(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	svc, grepo, _, _, _, _, clk, _ := setupServiceCon(ventas)
	cmd := cmdClienteSinVenta(clk)
	cmd.VentaFolio = "  s00118233 "

	g, err := svc.AbrirGarantia(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if g.VentaID() == nil || *g.VentaID() != 9001 {
		t.Fatalf("venta = %v, want 9001", g.VentaID())
	}
	if g.PorVincular() || g.VentaFolioCapturado() != "" {
		t.Errorf("resuelta: por_vincular=%v capturado=%q", g.PorVincular(), g.VentaFolioCapturado())
	}
	if g.EstadoCuenta() == nil || *g.EstadoCuenta() != domain.EstadoCuentaSaldoPendiente {
		t.Errorf("estado de cuenta = %v, want saldo_pendiente (de la venta)", g.EstadoCuenta())
	}
	if g.VigenciaHasta() == nil {
		t.Error("vigencia nil, want la de la venta")
	}
	if len(ventas.foliosPedidos) != 1 || ventas.foliosPedidos[0] != "s00118233" {
		t.Errorf("folios pedidos = %q, want el recortado", ventas.foliosPedidos)
	}
	if ev := unicoEventoPendiente(t, grepo.lastCreated); ev.Description() != "" {
		t.Errorf("descripción del evento = %q, want vacía: el folio se resolvió", ev.Description())
	}
}

// TestAbrirGarantia_PorFolio_NoResuelta: a folio no sale of the client carries
// does not reject: the folio opens "venta por vincular", with the client's name
// and address, no account state, no validity and the text kept.
func TestAbrirGarantia_PorFolio_NoResuelta(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, _, _, clk, _ := setupService()
	cmd := cmdClienteSinVenta(clk)
	cmd.VentaFolio = "X-404"

	g, err := svc.AbrirGarantia(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	verPorVincular(t, g)
	if g.VentaFolioCapturado() != "X-404" {
		t.Errorf("capturado = %q, want X-404", g.VentaFolioCapturado())
	}
	ev := unicoEventoPendiente(t, grepo.lastCreated)
	if ev.Tipo() != domain.TipoEventoFolioAbierto || ev.Description() != "Folio de venta capturado en el teléfono: X-404" {
		t.Errorf("evento = %s %q, want folio_abierto con el texto capturado", ev.Tipo(), ev.Description())
	}
}

// TestAbrirGarantia_SinVentaNiFolio: neither field opens "venta por vincular"
// with the client's data and nothing captured.
func TestAbrirGarantia_SinVentaNiFolio(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, _, _, clk, _ := setupService()
	g, err := svc.AbrirGarantia(context.Background(), cmdClienteSinVenta(clk))
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	verPorVincular(t, g)
	if g.VentaFolioCapturado() != "" {
		t.Errorf("capturado = %q, want vacío", g.VentaFolioCapturado())
	}
	if ev := unicoEventoPendiente(t, grepo.lastCreated); ev.Description() != "" {
		t.Errorf("descripción del evento = %q, want vacía", ev.Description())
	}
}

// verPorVincular checks a folio opened without its sale for client 77.
func verPorVincular(t *testing.T, g *domain.Garantia) {
	t.Helper()
	if !g.PorVincular() || g.VentaID() != nil {
		t.Errorf("por_vincular = %v venta = %v, want true y nil", g.PorVincular(), g.VentaID())
	}
	if g.EstadoCuenta() != nil || g.VigenciaHasta() != nil {
		t.Errorf("estado de cuenta = %v vigencia = %v, want nil y nil", g.EstadoCuenta(), g.VigenciaHasta())
	}
	if g.ClienteNombre() != "Mariana Quintero Salas" || g.Calle() != "Av. Chapultepec" || g.NumeroExterior() != "412" {
		t.Errorf("cliente = %q domicilio = %q %q, want los de Microsip", g.ClienteNombre(), g.Calle(), g.NumeroExterior())
	}
	if g.Estado() != domain.EstadoFolioAbierto {
		t.Errorf("estado = %s, want abierto", g.Estado())
	}
}

// TestAbrirGarantia_PorVincular_ClienteInexistente: the client must exist even
// without a sale.
func TestAbrirGarantia_PorVincular_ClienteInexistente(t *testing.T) {
	t.Parallel()
	for _, folio := range []string{"", "X-404"} {
		svc, grepo, _, _, _, _, clk, _ := setupService()
		cmd := cmdClienteSinVenta(clk)
		inexistente := 9999
		cmd.ClienteID, cmd.VentaFolio = &inexistente, folio
		_, err := svc.AbrirGarantia(context.Background(), cmd)
		if !errors.Is(err, domain.ErrClienteNoEncontrado) {
			t.Fatalf("folio %q: want ErrClienteNoEncontrado, got %v", folio, err)
		}
		if len(grepo.created) != 0 {
			t.Errorf("folio %q: no debe crear", folio)
		}
	}
}

// TestAbrirGarantia_VentaIDYFolio_422: naming the sale twice is a validation
// error, before anything is read or written.
func TestAbrirGarantia_VentaIDYFolio_422(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	svc, grepo, _, fgen, _, _, clk, _ := setupServiceCon(ventas)
	cmd := cmdClienteSinVenta(clk)
	venta := 9001
	cmd.VentaID, cmd.VentaFolio = &venta, "S00118233"
	_, err := svc.AbrirGarantia(context.Background(), cmd)
	if !errors.Is(err, domain.ErrVentaIDYFolioExcluyentes) {
		t.Fatalf("want ErrVentaIDYFolioExcluyentes, got %v", err)
	}
	if ventas.calls != 0 || fgen.calls != 0 || len(grepo.created) != 0 {
		t.Errorf("no debe leer ni escribir: ventas=%d folios=%d creados=%d", ventas.calls, fgen.calls, len(grepo.created))
	}
}

// TestAbrirGarantia_PisoConVentaFolio: a piso folio carries no sale text.
func TestAbrirGarantia_PisoConVentaFolio(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, _, _, clk, _ := setupService()
	_, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioPiso, Description: "mueble roto", VentaFolio: "S00118233",
		ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
	})
	if !errors.Is(err, domain.ErrVentaFolioNoPermitido) {
		t.Fatalf("want ErrVentaFolioNoPermitido, got %v", err)
	}
	if len(grepo.created) != 0 {
		t.Error("no debe crear")
	}
}

// TestAbrirGarantia_PorVincular_NoAplicaUnaAbiertaPorVenta: without a sale the
// one-open-folio-per-sale rule has nothing to compare, so a second folio of
// the same client opens even with an open one carrying a sale.
func TestAbrirGarantia_PorVincular_NoAplicaUnaAbiertaPorVenta(t *testing.T) {
	t.Parallel()
	folio, _ := domain.NewFolio(2781)
	abiertos := &fakeAbiertos{abiertos: []outbound.FolioDeVenta{{Folio: folio, VentaID: 9001}}}
	svc, _, _, _, _, _, clk, _ := setupServiceAbiertos(nuevasVentasFake(), abiertos)
	if _, err := svc.AbrirGarantia(context.Background(), cmdClienteSinVenta(clk)); err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if abiertos.calls != 0 {
		t.Errorf("FoliosAbiertosDeCliente se llamó %d veces, want 0 sin venta", abiertos.calls)
	}
}
