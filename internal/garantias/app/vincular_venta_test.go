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

func cmdVincular(s semilla, venta int, clk *fakeClock) app.VincularVentaCmd {
	return app.VincularVentaCmd{
		GarantiaID: s.g.ID(), VentaID: venta, ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
	}
}

// TestVincularVenta_CaminoFeliz: the folio takes the sale, its account state
// and its validity from the sales system, keeps its state and records
// venta_vinculada.
func TestVincularVenta_CaminoFeliz(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, tx, _, clk, _ := setupService()
	s := sembrar(t, grepo, domain.EstadoFolioEnProceso, porVincular(), domain.EtapaRecolectado)

	g, err := svc.VincularVenta(context.Background(), cmdVincular(s, 9001, clk))
	if err != nil {
		t.Fatalf("VincularVenta: %v", err)
	}
	if g.VentaID() == nil || *g.VentaID() != 9001 || g.PorVincular() {
		t.Fatalf("venta = %v por_vincular = %v, want 9001 y false", g.VentaID(), g.PorVincular())
	}
	if g.EstadoCuenta() == nil || *g.EstadoCuenta() != domain.EstadoCuentaSaldoPendiente {
		t.Errorf("estado de cuenta = %v, want saldo_pendiente", g.EstadoCuenta())
	}
	if g.VigenciaHasta() == nil || g.VigenciaHasta().Format("2006-01-02") != "2027-03-14" {
		t.Errorf("vigencia = %v, want 2027-03-14", g.VigenciaHasta())
	}
	if g.Estado() != domain.EstadoFolioEnProceso {
		t.Errorf("estado = %s, el folio conserva el suyo", g.Estado())
	}
	if tx.calls != 1 || len(grepo.saved) != 1 {
		t.Errorf("tx = %d saved = %d, want 1 y 1", tx.calls, len(grepo.saved))
	}
	ev := eventoEscrito(t, grepo)
	if ev.Tipo() != domain.TipoEventoVentaVinculada || ev.Description() != "Venta S00118233" {
		t.Errorf("evento = %s %q, want venta_vinculada con el folio de la venta", ev.Tipo(), ev.Description())
	}
}

// TestVincularVenta_Rechazos: every refusal answers before anything is
// written, with its own sentinel.
func TestVincularVenta_Rechazos(t *testing.T) {
	t.Parallel()
	abierto, _ := domain.NewFolio(2781)
	casos := []struct {
		nombre   string
		semilla  func() opcionesSemilla
		estado   domain.EstadoFolio
		venta    int
		abiertos []outbound.FolioDeVenta
		want     error
	}{
		{"venta de otro cliente", porVincular, domain.EstadoFolioAbierto, 9100, nil, domain.ErrVentaNoEsDelCliente},
		{"venta inexistente", porVincular, domain.EstadoFolioAbierto, 123456, nil, domain.ErrVentaNoEsDelCliente},
		{
			"la venta ya tiene folio abierto", porVincular, domain.EstadoFolioAbierto, 9001,
			[]outbound.FolioDeVenta{{Folio: abierto, VentaID: 9001}},
			domain.ErrVentaConFolioAbierto,
		},
		{"ya vinculado", func() opcionesSemilla {
			o := porVincular()
			o.sinVenta = false
			return o
		}, domain.EstadoFolioAbierto, 9001, nil, domain.ErrVentaYaVinculada},
		{"folio de piso", piso, domain.EstadoFolioAbierto, 9001, nil, domain.ErrVentaIDNoPermitido},
		{"folio cancelado", porVincular, domain.EstadoFolioCancelado, 9001, nil, domain.ErrTransicionEstadoNoPermitida},
		{"cliente que ya no existe", func() opcionesSemilla {
			o := porVincular()
			c := 9999
			o.clienteID = &c
			return o
		}, domain.EstadoFolioAbierto, 9001, nil, domain.ErrClienteNoEncontrado},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			svc, grepo, _, _, _, _, clk, _ := setupServiceAbiertos(nuevasVentasFake(), &fakeAbiertos{abiertos: c.abiertos})
			s := sembrar(t, grepo, c.estado, c.semilla(), domain.EtapaRegistrado)
			_, err := svc.VincularVenta(context.Background(), cmdVincular(s, c.venta, clk))
			if !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if !sinFilas(grepo) {
				t.Errorf("no debe escribir: saved=%d", len(grepo.saved))
			}
		})
	}
}

// TestVincularVenta_YaVinculadaNoLeeLaVenta: a folio that already has its sale
// is refused from its own state, without asking the sales system.
func TestVincularVenta_YaVinculadaNoLeeLaVenta(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	svc, grepo, _, _, _, _, clk, _ := setupServiceCon(ventas)
	o := porVincular()
	o.sinVenta = false
	s := sembrar(t, grepo, domain.EstadoFolioAbierto, o, domain.EtapaRegistrado)
	if _, err := svc.VincularVenta(context.Background(), cmdVincular(s, 9001, clk)); !errors.Is(err, domain.ErrVentaYaVinculada) {
		t.Fatalf("want ErrVentaYaVinculada, got %v", err)
	}
	if ventas.calls != 0 {
		t.Errorf("ventas.calls = %d, want 0", ventas.calls)
	}
}

// TestVincularVenta_Permisos: garantias:crear and clientes:leer, like opening.
func TestVincularVenta_Permisos(t *testing.T) {
	t.Parallel()
	t.Run("sin garantias:crear", func(t *testing.T) {
		t.Parallel()
		svc, grepo, _, _, tx, id, clk, _ := setupService()
		id.denegar = &permCrear
		s := sembrar(t, grepo, domain.EstadoFolioAbierto, porVincular(), domain.EtapaRegistrado)
		_, err := svc.VincularVenta(context.Background(), cmdVincular(s, 9001, clk))
		if !errors.Is(err, domain.ErrPermisoDenegado) || tx.calls != 0 {
			t.Fatalf("err = %v tx = %d, want permiso denegado y sin transacción", err, tx.calls)
		}
	})
	t.Run("sin clientes:leer", func(t *testing.T) {
		t.Parallel()
		ventas := nuevasVentasFake()
		ventas.sinPermiso = true
		svc, grepo, _, _, tx, _, clk, _ := setupServiceCon(ventas)
		s := sembrar(t, grepo, domain.EstadoFolioAbierto, porVincular(), domain.EtapaRegistrado)
		_, err := svc.VincularVenta(context.Background(), cmdVincular(s, 9001, clk))
		if !errors.Is(err, domain.ErrPermisoDenegado) || tx.calls != 0 {
			t.Fatalf("err = %v tx = %d, want permiso denegado y sin transacción", err, tx.calls)
		}
	})
}

// TestVincularVenta_Repeticion: the same request again answers with the linked
// folio without writing and without asking the sales system; the same key with
// another sale is a mismatch.
func TestVincularVenta_Repeticion(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	svc, grepo, erepo, _, _, _, clk, _ := setupServiceCon(ventas)
	s := sembrar(t, grepo, domain.EstadoFolioAbierto, porVincular(), domain.EtapaRegistrado)
	cmd := cmdVincular(s, 9001, clk)

	if _, err := svc.VincularVenta(context.Background(), cmd); err != nil {
		t.Fatalf("primera: %v", err)
	}
	erepo.addEvento(eventoComoElPrimero(t, grepo.lastSaved))
	grepo.saved = nil
	llamadas := ventas.calls

	g, err := svc.VincularVenta(context.Background(), cmd)
	if err != nil {
		t.Fatalf("la repetición debe tener éxito: %v", err)
	}
	if g.VentaID() == nil || *g.VentaID() != 9001 {
		t.Errorf("venta = %v, want 9001", g.VentaID())
	}
	if !sinFilas(grepo) || ventas.calls != llamadas {
		t.Errorf("la repetición no escribe ni lee ventas: saved=%d ventas=%d->%d", len(grepo.saved), llamadas, ventas.calls)
	}

	otra := cmd
	otra.VentaID = 8500
	if _, err := svc.VincularVenta(context.Background(), otra); !errors.Is(err, domain.ErrClaveIdempotenciaMismatch) {
		t.Fatalf("misma clave, otra venta: want mismatch, got %v", err)
	}
}
