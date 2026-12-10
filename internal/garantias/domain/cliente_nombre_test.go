package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestAbrirGarantia_ClienteNombre: a cliente folio keeps the client's name as
// a snapshot, trimmed and in NFC, like the address.
func TestAbrirGarantia_ClienteNombre(t *testing.T) {
	t.Parallel()
	p := clienteParams()
	p.ClienteNombre = "  María Guadalupe Torres  "
	g, err := domain.AbrirGarantia(p)
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if g.ClienteNombre() != "María Guadalupe Torres" {
		t.Errorf("nombre = %q", g.ClienteNombre())
	}
}

func TestAbrirGarantia_ClienteNombreRechazos(t *testing.T) {
	t.Parallel()
	p := clienteParams()
	p.ClienteNombre = strings.Repeat("ñ", 201)
	if _, err := domain.AbrirGarantia(p); !errors.Is(err, domain.ErrClienteNombreMuyLargo) {
		t.Errorf("201 caracteres: %v", err)
	}
	p.ClienteNombre = strings.Repeat("ñ", 200)
	if _, err := domain.AbrirGarantia(p); err != nil {
		t.Errorf("200 caracteres caben: %v", err)
	}

	piso := domain.AbrirGarantiaParams{
		Folio: domain.Folio("GA-000042"), Origen: domain.OrigenFolioPiso, Description: "silla rota",
		AbiertoPor: "Juan", Now: fixed, Actor: actor("juan"), ClienteNombre: "Sucursal Uruapan",
	}
	if _, err := domain.AbrirGarantia(piso); !errors.Is(err, domain.ErrClienteNombreNoPermitido) {
		t.Errorf("piso con nombre: %v", err)
	}
	piso.ClienteNombre = ""
	g, err := domain.AbrirGarantia(piso)
	if err != nil || g.ClienteNombre() != "" {
		t.Errorf("piso sin nombre: %v %q", err, g.ClienteNombre())
	}
}

func TestHydrateGarantia_ClienteNombre(t *testing.T) {
	t.Parallel()
	g := domain.HydrateGarantia(domain.HydrateGarantiaParams{ClienteNombre: "Roberto Carlos Medina"})
	if g.ClienteNombre() != "Roberto Carlos Medina" {
		t.Errorf("nombre = %q", g.ClienteNombre())
	}
}
