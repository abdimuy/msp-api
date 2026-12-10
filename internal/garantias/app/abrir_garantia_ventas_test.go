package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

func cmdCliente(k string) app.AbrirGarantiaCmd {
	cliente, venta := 77, 9001
	return app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioCliente, ClienteID: &cliente, VentaID: &venta,
		Description: "cajón trabado", ClaveIdempotencia: k,
	}
}

// TestAbrirGarantia_ClienteSinPermisoDeClientes: opening a cliente folio hands
// back the client's address, GPS and account state, so it asks for
// clientes:leer too — the same as the sales query. Without it: denied, and the
// sales system is never read. A piso folio does not need it.
func TestAbrirGarantia_ClienteSinPermisoDeClientes(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	ventas.sinPermiso = true
	svc, grepo, _, fgen, _, _, clk, _ := setupServiceCon(ventas)

	cmd := cmdCliente(clave())
	cmd.DeviceCreatedAt = clk.Now()
	_, err := svc.AbrirGarantia(context.Background(), cmd)
	if !errors.Is(err, domain.ErrPermisoDenegado) {
		t.Fatalf("want ErrPermisoDenegado, got %v", err)
	}
	if ventas.calls != 0 || len(grepo.created) != 0 || fgen.calls != 0 {
		t.Errorf("no debe leer ventas ni crear: ventas=%d created=%d folios=%d", ventas.calls, len(grepo.created), fgen.calls)
	}

	if _, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioPiso, Description: "Refrigerador 11 pies",
		ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
	}); err != nil {
		t.Fatalf("piso no pide clientes:leer: %v", err)
	}
}
