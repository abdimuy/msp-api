package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

func fecha(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// TestVigenciaDeVenta: the design's example and the end-of-month edge.
func TestVigenciaDeVenta(t *testing.T) {
	t.Parallel()
	if got := domain.VigenciaDeVenta(fecha(2026, 3, 14)); !got.Equal(fecha(2027, 3, 14)) {
		t.Errorf("14 mar 2026 → %v, want 14 mar 2027", got)
	}
	// Una hora del día no corre la fecha.
	if got := domain.VigenciaDeVenta(time.Date(2026, 3, 14, 6, 0, 0, 0, time.UTC)); !got.Equal(fecha(2027, 3, 14)) {
		t.Errorf("con hora → %v", got)
	}
	// Un mes sin ese día se queda en su último día: no se brinca al siguiente.
	if got := domain.VigenciaDeVenta(fecha(2024, 2, 29)); !got.Equal(fecha(2025, 2, 28)) {
		t.Errorf("29 feb 2024 → %v, want 28 feb 2025", got)
	}
	if got := domain.VigenciaDeVenta(fecha(2023, 2, 28)); !got.Equal(fecha(2024, 2, 28)) {
		t.Errorf("28 feb 2023 → %v, want 28 feb 2024", got)
	}
	if got := domain.VigenciaDeVenta(fecha(2025, 12, 31)); !got.Equal(fecha(2026, 12, 31)) {
		t.Errorf("31 dic → %v", got)
	}
	if !domain.GarantiaVigente(fecha(2027, 3, 14), fecha(2027, 3, 14)) {
		t.Errorf("el último día cuenta")
	}
	if domain.GarantiaVigente(fecha(2027, 3, 14), fecha(2027, 3, 15)) {
		t.Errorf("un día después ya no")
	}
}

func TestEstadoCuentaDeSaldo(t *testing.T) {
	t.Parallel()
	if domain.EstadoCuentaDeSaldo(decimal.Zero) != domain.EstadoCuentaLiquidada {
		t.Errorf("saldo 0 es liquidada")
	}
	if domain.EstadoCuentaDeSaldo(decimal.RequireFromString("0.01")) != domain.EstadoCuentaSaldoPendiente {
		t.Errorf("un centavo es saldo pendiente")
	}
	if domain.EstadoCuentaDeSaldo(decimal.RequireFromString("-5")) != domain.EstadoCuentaLiquidada {
		t.Errorf("un saldo negativo no es saldo pendiente")
	}
}

// TestHoyEnNegocio: 9 dic 2026 a las 03:00 UTC todavía es 8 dic en el negocio.
func TestHoyEnNegocio(t *testing.T) {
	t.Parallel()
	if got := domain.HoyEnNegocio(time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)); !got.Equal(fecha(2026, 12, 8)) {
		t.Errorf("hoy = %v, want 2026-12-08", got)
	}
	if got := domain.HoyEnNegocio(time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC)); !got.Equal(fecha(2026, 12, 9)) {
		t.Errorf("hoy = %v, want 2026-12-09", got)
	}
}

func TestNormalizarUsuario(t *testing.T) {
	t.Parallel()
	if got := domain.NormalizarUsuario("  Rubén Ortiz "); got != "Rubén Ortiz" {
		t.Errorf("NormalizarUsuario = %q", got)
	}
}

func TestExigirVentaSinFolioAbierto(t *testing.T) {
	t.Parallel()
	abiertos := []domain.FolioAbiertoDeVenta{{Folio: domain.Folio("GA-002781"), VentaID: 9001}}
	if err := domain.ExigirVentaSinFolioAbierto(9002, abiertos); err != nil {
		t.Errorf("otra venta: %v", err)
	}
	err := domain.ExigirVentaSinFolioAbierto(9001, abiertos)
	if !errors.Is(err, domain.ErrVentaConFolioAbierto) || !strings.Contains(err.Error(), "GA-002781") {
		t.Errorf("misma venta: %v", err)
	}
	if domain.ErrVentaConFolioAbierto.Message != "la venta ya tiene una garantía abierta" {
		t.Errorf("el centinela no debe mutar: %q", domain.ErrVentaConFolioAbierto.Message)
	}
}
