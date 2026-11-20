package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

func cdmx(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	return loc
}

func fecha(t *testing.T, s string) domain.FechaCivil {
	t.Helper()
	f, err := domain.ParseFechaCivil(s)
	require.NoError(t, err, s)
	return f
}

func TestFechaCivil_ParseEstricto_EVIS034(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"2026-10-20", "2024-02-29", "0001-01-01", "9999-12-31"} {
		f, err := domain.ParseFechaCivil(ok)
		require.NoError(t, err, ok)
		assert.Equal(t, ok, f.String())
	}
	for _, malo := range []string{
		"", "2026-10-2", "2026-13-01", "2025-02-29", "20-10-2026", "2026-10-20T00:00:00Z",
		" 2026-10-20", "2026-10-20 ", "2026/10/20", "2026-1-020", "+2026-10-20", "2026-00-10", "2026-10-00",
	} {
		_, err := domain.ParseFechaCivil(malo)
		require.Error(t, err, malo)
		assert.ErrorIs(t, err, domain.ErrFechaCivilInvalida, malo)
	}
}

// La forma canónica es la única aceptada: Parse(String(f)) == f para toda
// fecha, y String(Parse(s)) == s para toda s aceptada.
func TestFechaCivil_IdaYVuelta_Propiedad(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		base := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
		d := rapid.IntRange(0, 3_652_058).Draw(rt, "dias") // 0001-01-01 … 9999-12-31
		t0 := base.AddDate(0, 0, d)
		s := t0.Format("2006-01-02")
		f, err := domain.ParseFechaCivil(s)
		if err != nil {
			rt.Fatalf("%s: %v", s, err)
		}
		if f.String() != s {
			rt.Fatalf("String() = %s, quiero %s", f.String(), s)
		}
		if got := domain.FechaCivilDe(t0, time.UTC); got != f {
			rt.Fatalf("FechaCivilDe(%s) = %s", t0, got)
		}
	})
}

func TestFechaCivilDe_UsaLaZonaDelNegocio_EVIS034(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	// 2026-10-17T05:30Z = 2026-10-16 23:30 en CDMX (Review Focus 2).
	assert.Equal(t, "2026-10-16", domain.FechaCivilDe(time.Date(2026, 10, 17, 5, 30, 0, 0, time.UTC), loc).String())
	assert.Equal(t, "2026-10-17", domain.FechaCivilDe(time.Date(2026, 10, 17, 5, 30, 0, 0, time.UTC), time.UTC).String(),
		"control positivo: en UTC ya es el día siguiente")
}

func TestFechaCivil_InicioEn(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	got := fecha(t, "2026-10-16").InicioEn(loc)
	assert.Equal(t, time.Date(2026, 10, 16, 6, 0, 0, 0, time.UTC), got)
	assert.Equal(t, time.UTC, got.Location(), "se devuelve en UTC")
}

func TestFechaCivil_Compare(t *testing.T) {
	t.Parallel()
	a, b := fecha(t, "2026-09-30"), fecha(t, "2026-10-01")
	assert.Equal(t, -1, a.Compare(b))
	assert.Equal(t, 1, b.Compare(a))
	assert.Equal(t, 0, a.Compare(fecha(t, "2026-09-30")))
	assert.Equal(t, -1, fecha(t, "2025-12-31").Compare(fecha(t, "2026-01-01")))
}

func TestDiasHasta(t *testing.T) {
	t.Parallel()
	a, b := fecha(t, "2026-10-01"), fecha(t, "2026-10-15")
	assert.Equal(t, 14, a.DiasHasta(b))
	assert.Equal(t, -14, b.DiasHasta(a))
	assert.Equal(t, 0, a.DiasHasta(a))
	assert.Equal(t, 1, fecha(t, "2024-02-28").DiasHasta(fecha(t, "2024-02-29")))
	assert.Equal(t, 366, fecha(t, "2024-01-01").DiasHasta(fecha(t, "2025-01-01")))
	// Cruzar un cambio de horario (en zonas que lo tienen) no cambia la cuenta:
	// DiasHasta es civil, no de instantes.
	assert.Equal(t, 1, fecha(t, "2026-03-07").DiasHasta(fecha(t, "2026-03-08")))
}

func TestDiasHasta_Propiedad(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		base := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
		x := rapid.IntRange(0, 40_000).Draw(rt, "x")
		y := rapid.IntRange(0, 40_000).Draw(rt, "y")
		fx := domain.FechaCivilDe(base.AddDate(0, 0, x), time.UTC)
		fy := domain.FechaCivilDe(base.AddDate(0, 0, y), time.UTC)
		if got := fx.DiasHasta(fy); got != y-x {
			rt.Fatalf("%s→%s = %d, quiero %d", fx, fy, got, y-x)
		}
		if signo(fx.DiasHasta(fy)) != -fx.Compare(fy) {
			rt.Fatalf("Compare y DiasHasta se contradicen en %s, %s", fx, fy)
		}
	})
}

func signo(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

func TestHoraCivil(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"16:30", "00:00", "23:59", "09:05"} {
		h, err := domain.ParseHoraCivil(ok)
		require.NoError(t, err, ok)
		assert.Equal(t, ok, h.String())
	}
	for _, m := range []string{"24:00", "9:30", "16:60", "1630", "", "16:30:00", " 16:30", "-1:30", "+1:30", "16:3a"} {
		_, err := domain.ParseHoraCivil(m)
		require.Error(t, err, m)
		assert.ErrorIs(t, err, domain.ErrHoraCivilInvalida, m)
	}
}

func TestHoraCivil_EnDia(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	h, err := domain.ParseHoraCivil("23:30")
	require.NoError(t, err)
	got := h.EnDia(fecha(t, "2026-10-16"), loc)
	assert.Equal(t, time.Date(2026, 10, 17, 5, 30, 0, 0, time.UTC), got)
	assert.Equal(t, time.UTC, got.Location())
}
