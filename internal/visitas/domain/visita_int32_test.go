package domain_test

import (
	"errors"
	"math"
	"testing"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// TestNewVisita_CampoBaseFueraDeInt32_EVIS046 — E-VIS-045/E-VIS-046: las
// columnas CLIENTE_ID, COBRADOR_ID, FORMA_COBRO_ID, ZONA_CLIENTE_ID e
// IMPTE_DOCTO_CC_ID de MSP_VISITAS son INTEGER (int32). Un valor que no cabe
// llegaba al INSERT y el servidor lo rechazaba con -303: HTTP 500
// firebird_error, que el teléfono reintenta. Debe ser un 422 con su código.
// Los dos bordes de cada campo: el último que cabe se acepta, el primero que
// no cabe se rechaza (por arriba y, salvo CLIENTE_ID, por abajo).
func TestNewVisita_CampoBaseFueraDeInt32_EVIS046(t *testing.T) {
	t.Parallel()

	const fuera = math.MaxInt32 + 1
	const fueraAbajo = math.MinInt32 - 1
	ptr := func(v int) *int { return &v }

	cases := []struct {
		name    string
		mutate  func(p *domain.CrearVisitaParams)
		wantErr error
	}{
		{"cliente en el tope se acepta", func(p *domain.CrearVisitaParams) { p.ClienteID = math.MaxInt32 }, nil},
		{"cliente que no cabe", func(p *domain.CrearVisitaParams) { p.ClienteID = fuera }, domain.ErrVisitaClienteIDFueraDeRango},
		{"cobrador en el tope se acepta", func(p *domain.CrearVisitaParams) { p.CobradorID = math.MaxInt32 }, nil},
		{"cobrador en el piso se acepta", func(p *domain.CrearVisitaParams) { p.CobradorID = math.MinInt32 }, nil},
		{"cobrador que no cabe", func(p *domain.CrearVisitaParams) { p.CobradorID = fuera }, domain.ErrVisitaCobradorIDFueraDeRango},
		{"cobrador bajo el piso", func(p *domain.CrearVisitaParams) { p.CobradorID = fueraAbajo }, domain.ErrVisitaCobradorIDFueraDeRango},
		{"forma de cobro en el tope se acepta", func(p *domain.CrearVisitaParams) { p.FormaCobroID = math.MaxInt32 }, nil},
		{"forma de cobro que no cabe", func(p *domain.CrearVisitaParams) { p.FormaCobroID = fuera }, domain.ErrVisitaFormaCobroIDFueraDeRango},
		{"forma de cobro bajo el piso", func(p *domain.CrearVisitaParams) { p.FormaCobroID = fueraAbajo }, domain.ErrVisitaFormaCobroIDFueraDeRango},
		{"zona en el tope se acepta", func(p *domain.CrearVisitaParams) { p.ZonaClienteID = math.MaxInt32 }, nil},
		{"zona que no cabe", func(p *domain.CrearVisitaParams) { p.ZonaClienteID = fuera }, domain.ErrVisitaZonaClienteIDFueraDeRango},
		{"zona bajo el piso", func(p *domain.CrearVisitaParams) { p.ZonaClienteID = fueraAbajo }, domain.ErrVisitaZonaClienteIDFueraDeRango},
		{"impte en el tope se acepta", func(p *domain.CrearVisitaParams) { p.ImpteDoctoCCID = ptr(math.MaxInt32) }, nil},
		{"impte nulo se acepta", func(p *domain.CrearVisitaParams) { p.ImpteDoctoCCID = nil }, nil},
		{"impte que no cabe", func(p *domain.CrearVisitaParams) { p.ImpteDoctoCCID = ptr(fuera) }, domain.ErrVisitaImpteDoctoCCIDFueraDeRango},
		{"impte bajo el piso", func(p *domain.CrearVisitaParams) { p.ImpteDoctoCCID = ptr(fueraAbajo) }, domain.ErrVisitaImpteDoctoCCIDFueraDeRango},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := validParams()
			tc.mutate(&p)
			v, err := domain.NewVisita(p)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("NewVisita() error = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("NewVisita() error = %v, want %v", err, tc.wantErr)
			}
			if v != nil {
				t.Fatalf("NewVisita() = %v, want nil on error", v)
			}
		})
	}
}

// TestCodigosFueraDeRango_EVIS046 fija código (inglés, snake_case) y mensaje
// (español, minúsculas, sin punto) de cada error nuevo: son el contrato que el
// teléfono y la bandeja leen.
func TestCodigosFueraDeRango_EVIS046(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err       error
		code, msg string
	}{
		{domain.ErrVisitaClienteIDFueraDeRango, "visita_cliente_id_out_of_range", "el id del cliente no es válido"},
		{domain.ErrVisitaCobradorIDFueraDeRango, "visita_cobrador_id_out_of_range", "el id del cobrador no es válido"},
		{domain.ErrVisitaFormaCobroIDFueraDeRango, "visita_forma_cobro_id_out_of_range", "la forma de cobro no es válida"},
		{domain.ErrVisitaZonaClienteIDFueraDeRango, "visita_zona_cliente_id_out_of_range", "la zona del cliente no es válida"},
		{domain.ErrVisitaImpteDoctoCCIDFueraDeRango, "visita_impte_docto_cc_id_out_of_range", "el pago vinculado a la visita no es válido"},
	}
	for _, tc := range cases {
		var ae *apperror.Error
		if !errors.As(tc.err, &ae) {
			t.Fatalf("%v no es un apperror", tc.err)
		}
		if ae.Code != tc.code || ae.Message != tc.msg || ae.Kind != apperror.KindValidation {
			t.Errorf("got (%q, %q, %v), want (%q, %q, validation)", ae.Code, ae.Message, ae.Kind, tc.code, tc.msg)
		}
	}
}
