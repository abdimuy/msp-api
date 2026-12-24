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

// TestAbrirGarantia_PorFolio_VentaConFolioAbierto: the sale was named offline by
// its folio and already has an open folio. The item is already collected, so a
// 409 would make the phone drop the capture: it opens por vincular and keeps
// the text. The venta_id path keeps its 409.
func TestAbrirGarantia_PorFolio_VentaConFolioAbierto(t *testing.T) {
	t.Parallel()
	abierto, _ := domain.NewFolio(2781)
	// Each subtest gets its own fake: setupServiceAbiertos writes its tx, and
	// the subtests run in parallel.
	abiertos := func() *fakeAbiertos {
		return &fakeAbiertos{abiertos: []outbound.FolioDeVenta{{Folio: abierto, VentaID: 9001}}}
	}

	t.Run("por folio abre por vincular con el texto", func(t *testing.T) {
		t.Parallel()
		svc, grepo, _, _, _, _, clk, _ := setupServiceAbiertos(nuevasVentasFake(), abiertos())
		cmd := cmdClienteSinVenta(clk)
		cmd.VentaFolio = " S00118233 "
		g, err := svc.AbrirGarantia(context.Background(), cmd)
		if err != nil {
			t.Fatalf("AbrirGarantia: %v", err)
		}
		verPorVincular(t, g)
		if g.VentaFolioCapturado() != "S00118233" {
			t.Errorf("capturado = %q, want S00118233", g.VentaFolioCapturado())
		}
		if ev := unicoEventoPendiente(t, grepo.lastCreated); ev.Description() != "Folio de venta capturado en el teléfono: S00118233" {
			t.Errorf("descripción = %q", ev.Description())
		}
	})
	t.Run("por venta_id sigue siendo 409", func(t *testing.T) {
		t.Parallel()
		svc, grepo, _, _, _, _, clk, _ := setupServiceAbiertos(nuevasVentasFake(), abiertos())
		cmd := cmdClienteSinVenta(clk)
		venta := 9001
		cmd.VentaID = &venta
		if _, err := svc.AbrirGarantia(context.Background(), cmd); !errors.Is(err, domain.ErrVentaConFolioAbierto) {
			t.Fatalf("want ErrVentaConFolioAbierto, got %v", err)
		}
		if !sinFilas(grepo) {
			t.Error("no debe escribir")
		}
	})
}

// TestAbrirGarantia_PorFolio_MasAnchoQueLaColumna: DOCTOS_PV.FOLIO is VARCHAR(9)
// (measured in dev, 2026-12-23). A longer text can match nothing, and sending it
// to Firebird raises a truncation (a 500 the phone retries forever): it is read
// as "client only", opens por vincular and keeps the text.
func TestAbrirGarantia_PorFolio_MasAnchoQueLaColumna(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	svc, _, _, _, _, _, clk, _ := setupServiceCon(ventas)
	cmd := cmdClienteSinVenta(clk)
	cmd.VentaFolio = "S0011823399" // 10 runes
	g, err := svc.AbrirGarantia(context.Background(), cmd)
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	verPorVincular(t, g)
	if g.VentaFolioCapturado() != "S0011823399" {
		t.Errorf("capturado = %q", g.VentaFolioCapturado())
	}
	for _, f := range ventas.foliosPedidos {
		if f != "" {
			t.Errorf("la consulta recibió %q: un texto más ancho que la columna no debe llegar a Firebird", f)
		}
	}

	// Control: nine runes do reach the lookup.
	ventas = nuevasVentasFake()
	svc, _, _, _, _, _, clk, _ = setupServiceCon(ventas)
	cmd = cmdClienteSinVenta(clk)
	cmd.VentaFolio = "S00118233"
	if _, err := svc.AbrirGarantia(context.Background(), cmd); err != nil {
		t.Fatal(err)
	}
	if len(ventas.foliosPedidos) != 1 || ventas.foliosPedidos[0] != "S00118233" {
		t.Errorf("folios pedidos = %q, want S00118233", ventas.foliosPedidos)
	}
}

// TestAbrirGarantia_Huella_SinVentaFolioIgualAlDeAntes pins the fingerprint of
// an opening without venta_folio to the one 55365b2a computed, so an opening
// sent by an older client and retried after the deploy still matches its key.
func TestAbrirGarantia_Huella_SinVentaFolioIgualAlDeAntes(t *testing.T) {
	t.Parallel()
	cliente, venta := 77, 9001
	cmd := app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioCliente, ClienteID: &cliente, VentaID: &venta,
		Description: "cómoda con puerta quebrada", Calle: "Reforma",
		ClaveIdempotencia: "k", DeviceCreatedAt: time.Date(2026, 12, 9, 17, 40, 0, 0, time.UTC),
	}
	const dorada = "04e9d7e7950c97c2978ebb2b262c92559aca7270cc6ceca4301e6158e1f9cff0"
	if got := app.HuellaDeParaPruebas(cmd); got != dorada {
		t.Errorf("huella = %s, want %s (la de 55365b2a)", got, dorada)
	}
	cmd.VentaFolio = "S00118233"
	if app.HuellaDeParaPruebas(cmd) == dorada {
		t.Error("con venta_folio la huella debe cambiar")
	}
}

// TestVincularVenta_MismaVentaYaVinculada: a retry with a fresh key for the sale
// the folio already has answers 200 with the folio and writes nothing; another
// sale stays refused.
func TestVincularVenta_MismaVentaYaVinculada(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	svc, grepo, _, _, tx, _, clk, _ := setupServiceCon(ventas)
	o := porVincular()
	o.sinVenta = false // linked to sale 80
	s := sembrar(t, grepo, domain.EstadoFolioAbierto, o, domain.EtapaRegistrado)

	g, err := svc.VincularVenta(context.Background(), cmdVincular(s, 80, clk))
	if err != nil {
		t.Fatalf("VincularVenta misma venta: %v", err)
	}
	if g.ID() != s.g.ID() || g.VentaID() == nil || *g.VentaID() != 80 {
		t.Errorf("folio = %v venta = %v, want el mismo folio con la venta 80", g.ID(), g.VentaID())
	}
	if tx.calls != 0 || !sinFilas(grepo) || ventas.calls != 0 {
		t.Errorf("tx=%d saved=%d ventas=%d, want 0 escrituras y 0 lecturas", tx.calls, len(grepo.saved), ventas.calls)
	}
	if _, err := svc.VincularVenta(context.Background(), cmdVincular(s, 9001, clk)); !errors.Is(err, domain.ErrVentaYaVinculada) {
		t.Fatalf("otra venta: want ErrVentaYaVinculada, got %v", err)
	}
}

// TestConsultas_VentasDeCliente_PorFolio: with a folio the answer carries only
// that sale, of any age; a folio wider than the column reads as none.
func TestConsultas_VentasDeCliente_PorFolio(t *testing.T) {
	t.Parallel()
	ahora := time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC)

	ventas := nuevasVentasFake()
	c := consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, ventas, ahora)
	got, err := c.VentasDeCliente(context.Background(), 77, " s00109874 ")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ventas) != 1 || got.Ventas[0].Venta.VentaID != 8500 {
		t.Fatalf("ventas = %+v, want sólo la 8500 (la vieja)", got.Ventas)
	}
	if got.Cliente.Nombre != "Mariana Quintero Salas" {
		t.Errorf("cliente = %q", got.Cliente.Nombre)
	}

	got, err = c.VentasDeCliente(context.Background(), 77, "NO-EXISTE")
	if err != nil || len(got.Ventas) != 0 {
		t.Fatalf("folio inexistente: %v %+v, want cero ventas", err, got.Ventas)
	}

	ventas = nuevasVentasFake()
	c = consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, ventas, ahora)
	got, err = c.VentasDeCliente(context.Background(), 77, "S0010987412")
	if err != nil || len(got.Ventas) != 0 {
		t.Fatalf("folio ancho: %v %+v, want cero ventas", err, got.Ventas)
	}
	for _, f := range ventas.foliosPedidos {
		if f != "" {
			t.Errorf("la consulta recibió %q", f)
		}
	}

	if _, err = c.VentasDeCliente(context.Background(), 404, "S00109874"); !errors.Is(err, domain.ErrClienteNoEncontrado) {
		t.Fatalf("cliente inexistente: %v", err)
	}
}
