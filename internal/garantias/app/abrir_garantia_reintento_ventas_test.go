package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestAbrirGarantia_ReintentoNoConsultaVentas: the key is checked before the
// sale is read. A replay answers with the folio it already opened even when
// the sales system is down (or the sale changed since).
func TestAbrirGarantia_ReintentoNoConsultaVentas(t *testing.T) {
	t.Parallel()
	ventas := nuevasVentasFake()
	ventas.err = errors.New("microsip no responde")
	svc, grepo, erepo, fgen, _, _, clk, _ := setupServiceCon(ventas)
	k := clave()
	original := sembrar(t, grepo, domain.EstadoFolioAbierto, cliente(), domain.EtapaRegistrado)
	cmd := cmdCliente(k)
	cmd.DeviceCreatedAt = clk.Now()
	erepo.addEvento(hydrateEventoConHuella(original.g.ID(), k, domain.TipoEventoFolioAbierto,
		app.HuellaDeParaPruebas(cmd), clk.Now()))

	res, err := svc.AbrirGarantia(context.Background(), cmd)
	if err != nil {
		t.Fatalf("el reintento debe tener éxito: %v", err)
	}
	if res.ID() != original.g.ID() {
		t.Errorf("debe volver el folio original")
	}
	if ventas.calls != 0 || fgen.calls != 0 {
		t.Errorf("ventas=%d folios=%d, want 0 y 0", ventas.calls, fgen.calls)
	}
}
