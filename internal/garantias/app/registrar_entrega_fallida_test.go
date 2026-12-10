package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestRegistrarEntregaFallida_CaminoFeliz: the folio stays waiting for delivery
// and the event keeps the reason and the note.
func TestRegistrarEntregaFallida_CaminoFeliz(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, tx, _, clk, _ := setupService()
	s := sembrar(t, grepo, domain.EstadoFolioListoEntrega, cliente(), domain.EtapaListoEntrega)

	res, err := svc.RegistrarEntregaFallida(context.Background(), app.RegistrarEntregaFallidaCmd{
		GarantiaID:        s.g.ID(),
		Motivo:            "no_lo_quiso_recibir",
		Nota:              "la señora Guadalupe pide que se lo lleven el sábado",
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	})
	if err != nil {
		t.Fatalf("RegistrarEntregaFallida: %v", err)
	}
	if res.Estado() != domain.EstadoFolioListoEntrega {
		t.Errorf("estado = %s, want listo_entrega", res.Estado())
	}
	if tx.calls != 1 || len(grepo.saved) != 1 {
		t.Errorf("tx = %d, saved = %d; want 1 y 1", tx.calls, len(grepo.saved))
	}
	ev := eventoEscrito(t, grepo)
	if ev.Tipo() != domain.TipoEventoEntregaFallida || ev.Motivo() == nil || *ev.Motivo() != domain.MotivoNoEntregaNoLoQuisoRecibir {
		t.Errorf("evento = %s motivo %v, want entrega_fallida/no_lo_quiso_recibir", ev.Tipo(), ev.Motivo())
	}
}

// TestRegistrarEntregaFallida_MotivoInvalido fails before any transaction.
func TestRegistrarEntregaFallida_MotivoInvalido(t *testing.T) {
	t.Parallel()
	svc, grepo, _, _, tx, _, clk, _ := setupService()
	s := sembrar(t, grepo, domain.EstadoFolioListoEntrega, cliente(), domain.EtapaListoEntrega)

	_, err := svc.RegistrarEntregaFallida(context.Background(), app.RegistrarEntregaFallidaCmd{
		GarantiaID:        s.g.ID(),
		Motivo:            "llovio",
		ClaveIdempotencia: clave(),
		DeviceCreatedAt:   clk.Now(),
	})
	if !errors.Is(err, domain.ErrMotivoNoEntregaInvalido) {
		t.Fatalf("want ErrMotivoNoEntregaInvalido, got %v", err)
	}
	if !sinEscrituras(tx, grepo) {
		t.Errorf("no debe abrir transacción")
	}
}
