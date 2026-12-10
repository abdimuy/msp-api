package domain_test

import (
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
	if got := domain.VigenciaDeVenta(fecha(2024, 2, 29)); !got.Equal(fecha(2025, 3, 1)) {
		t.Errorf("29 feb → %v, want 1 mar", got)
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
