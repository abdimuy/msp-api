package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// TestAbrirGarantia_VentaConFolioAbierto: a sale with a folio that is not
// cerrado or cancelado does not take a second one. The answer is a conflict
// that names the open folio, checked inside the transaction (so the last of
// two simultaneous openings sees the first once it committed), and nothing is
// written.
func TestAbrirGarantia_VentaConFolioAbierto(t *testing.T) {
	t.Parallel()
	abiertos := &fakeAbiertos{abiertos: []outbound.FolioDeVenta{
		{ID: uuid.New(), Folio: domain.Folio("GA-002781"), VentaID: 9001},
	}}
	svc, grepo, _, _, _, _, clk, _ := setupServiceAbiertos(nuevasVentasFake(), abiertos)

	cmd := cmdCliente(clave())
	cmd.DeviceCreatedAt = clk.Now()
	_, err := svc.AbrirGarantia(context.Background(), cmd)
	if !errors.Is(err, domain.ErrVentaConFolioAbierto) {
		t.Fatalf("want ErrVentaConFolioAbierto, got %v", err)
	}
	ae, _ := apperror.As(err)
	if ae.Kind != apperror.KindConflict || !strings.Contains(ae.Message, "GA-002781") {
		t.Errorf("kind/mensaje = %v/%q, want conflicto con el folio", ae.Kind, ae.Message)
	}
	if !abiertos.enTx {
		t.Errorf("la revisión debe correr dentro de la transacción")
	}
	if len(grepo.created) != 0 {
		t.Errorf("created = %d, want 0", len(grepo.created))
	}
}

// TestAbrirGarantia_OtraVentaDelClienteSiAbre: an open folio of another sale
// of the same client does not block; a piso folio never asks.
func TestAbrirGarantia_OtraVentaDelClienteSiAbre(t *testing.T) {
	t.Parallel()
	abiertos := &fakeAbiertos{abiertos: []outbound.FolioDeVenta{
		{ID: uuid.New(), Folio: domain.Folio("GA-002700"), VentaID: 8500},
	}}
	svc, _, _, _, _, _, clk, _ := setupServiceAbiertos(nuevasVentasFake(), abiertos)
	cmd := cmdCliente(clave())
	cmd.DeviceCreatedAt = clk.Now()
	if _, err := svc.AbrirGarantia(context.Background(), cmd); err != nil {
		t.Fatalf("otra venta: %v", err)
	}

	piso := &fakeAbiertos{}
	svc, _, _, _, _, _, clk, _ = setupServiceAbiertos(nuevasVentasFake(), piso)
	if _, err := svc.AbrirGarantia(context.Background(), app.AbrirGarantiaCmd{
		Origen: domain.OrigenFolioPiso, Description: "Sofá cama Milán",
		ClaveIdempotencia: clave(), DeviceCreatedAt: clk.Now(),
	}); err != nil {
		t.Fatalf("piso: %v", err)
	}
	if piso.calls != 0 {
		t.Errorf("un folio de piso no consulta folios abiertos")
	}
}

// TestAbrirGarantia_ReintentoConSuPropioFolioAbierto: the replay of the opening
// that created the open folio answers with that folio, not with the conflict.
func TestAbrirGarantia_ReintentoConSuPropioFolioAbierto(t *testing.T) {
	t.Parallel()
	k := clave()
	abiertos := &fakeAbiertos{}
	svc, grepo, erepo, fgen, _, _, clk, _ := setupServiceAbiertos(nuevasVentasFake(), abiertos)
	original := sembrar(t, grepo, domain.EstadoFolioAbierto, cliente(), domain.EtapaRegistrado)
	abiertos.abiertos = []outbound.FolioDeVenta{{ID: original.g.ID(), Folio: original.g.Folio(), VentaID: 9001}}
	cmd := cmdCliente(k)
	cmd.DeviceCreatedAt = clk.Now()
	erepo.addEvento(hydrateEventoConHuella(original.g.ID(), k, domain.TipoEventoFolioAbierto,
		app.HuellaDeParaPruebas(cmd), clk.Now()))

	res, err := svc.AbrirGarantia(context.Background(), cmd)
	if err != nil {
		t.Fatalf("el reintento debe devolver el folio original: %v", err)
	}
	if res.ID() != original.g.ID() || fgen.calls != 0 {
		t.Errorf("folio = %v (folios pedidos %d), want el original sin pedir folio", res.ID(), fgen.calls)
	}
}
