package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

func TestNormalizarBusqueda(t *testing.T) {
	t.Parallel()
	got, err := domain.NormalizarBusqueda("  Pérez  ")
	if err != nil || got != "Pérez" {
		t.Errorf("= %q, %v; want recortado y NFC", got, err)
	}
	if got, err := domain.NormalizarBusqueda("   "); err != nil || got != "" {
		t.Errorf("sólo espacios = %q, %v; want vacío sin error", got, err)
	}
	if _, err := domain.NormalizarBusqueda(strings.Repeat("ñ", domain.BusquedaMaxRunes)); err != nil {
		t.Errorf("en el tope: %v", err)
	}
	if _, err := domain.NormalizarBusqueda(strings.Repeat("ñ", domain.BusquedaMaxRunes+1)); !errors.Is(err, domain.ErrBusquedaMuyLarga) {
		t.Errorf("sobre el tope: %v", err)
	}
	if _, err := domain.NormalizarBusqueda("GA-\x00"); !errors.Is(err, domain.ErrBusquedaInvalida) {
		t.Errorf("carácter de control: %v", err)
	}
}
