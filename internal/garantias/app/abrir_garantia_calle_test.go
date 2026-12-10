package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestAbrirGarantia_CalleDelTelefonoSoloSiMicrosipNoTiene: when Microsip has
// no street for the client, the street the phone sends is the fallback, so the
// cobrador is not stuck with a 422 he cannot fix. Without either one the
// address is still required.
func TestAbrirGarantia_CalleDelTelefonoSoloSiMicrosipNoTiene(t *testing.T) {
	t.Parallel()
	svc, _, _, _, _, _, clk, _ := setupService()
	cliente, venta := 78, 9100

	g, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioCliente, ClienteID: &cliente, VentaID: &venta,
		Calle: "  Calle Pino Suárez 18  ", Colonia: "la del teléfono no cuenta",
		Description: "cabecera floja", ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
	})
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if g.Calle() != "Calle Pino Suárez 18" {
		t.Errorf("calle = %q, want la del teléfono", g.Calle())
	}
	if g.Colonia() != "Morelos" {
		t.Errorf("colonia = %q, want la de Microsip", g.Colonia())
	}

	_, err = svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioCliente, ClienteID: &cliente, VentaID: &venta,
		Description: "cabecera floja", ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
	})
	if !errors.Is(err, domain.ErrDomicilioObligatorio) {
		t.Fatalf("sin calle en ningún lado: want ErrDomicilioObligatorio, got %v", err)
	}
}
