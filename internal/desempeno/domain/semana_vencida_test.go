package domain_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

func usuarioConInicio(inicio time.Time) domain.UsuarioCobranza {
	return domain.UsuarioCobranza{UID: "uid-ivan", Nombre: "Iván Vázquez Aldama", ZonaID: 23301, InicioSemana: &inicio}
}

// E-INF-020: el borde es "más de 14 × 24 h", medido con el mismo ahora.
func TestSemanaVencida_E_INF_020_BordeExacto(t *testing.T) {
	t.Parallel()
	ahora := time.Date(2026, 10, 15, 18, 0, 0, 0, time.UTC)
	catorce := 14 * 24 * time.Hour
	assert.False(t, usuarioConInicio(ahora.Add(-catorce+time.Minute)).SemanaVencidaEn(ahora), "14 d − 1 min")
	assert.False(t, usuarioConInicio(ahora.Add(-catorce)).SemanaVencidaEn(ahora), "14 d exactos no es más de 14")
	assert.True(t, usuarioConInicio(ahora.Add(-catorce-time.Minute)).SemanaVencidaEn(ahora), "14 d + 1 min")
	assert.False(t, domain.UsuarioCobranza{ZonaID: 1}.SemanaVencidaEn(ahora), "sin inicio no es vencida")
	assert.Equal(t, 14, domain.DiasSemanaVencida)
}

func TestDiasNavegables_E_INF_020(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	ahora := time.Date(2026, 10, 16, 2, 0, 0, 0, time.UTC) // 15 oct 20:00 CDMX
	vencido := usuarioConInicio(ahora.AddDate(0, 0, -338))
	dias := domain.DiasNavegables(vencido, ahora, loc)
	require.Len(t, dias, 14, "vencida: los últimos 14 días de negocio, hoy incluido")
	assert.Equal(t, "2026-10-02", dias[0].String())
	assert.Equal(t, "2026-10-15", dias[13].String(), "el último es hoy de negocio, no el día UTC")

	inicio := time.Date(2026, 10, 9, 13, 46, 0, 0, time.UTC) // viernes 9 07:46 CDMX
	normal := usuarioConInicio(inicio)
	dias = domain.DiasNavegables(normal, ahora, loc)
	require.Len(t, dias, 7)
	assert.Equal(t, "2026-10-09", dias[0].String())
	assert.Equal(t, "2026-10-15", dias[6].String())

	// Inicio en la noche de CDMX: 03:00Z del 10 es el 9 a las 21:00 allá.
	noche := usuarioConInicio(time.Date(2026, 10, 10, 3, 0, 0, 0, time.UTC))
	dias = domain.DiasNavegables(noche, ahora, loc)
	require.Len(t, dias, 7, "el día de inicio se toma en la zona de negocio, no en UTC")
	assert.Equal(t, "2026-10-09", dias[0].String())

	assert.Nil(t, domain.DiasNavegables(domain.UsuarioCobranza{ZonaID: 1}, ahora, loc))
}

func TestFecha_MasDias_E_INF_020(t *testing.T) {
	t.Parallel()
	f := *fecha(t, "2026-03-01")
	assert.Equal(t, "2026-02-28", f.MasDias(-1).String())
	assert.Equal(t, "2026-03-15", f.MasDias(14).String())
	assert.Equal(t, f, f.MasDias(0))
}

func TestErroresNuevos_E_INF_020_SonConflictosConSuCodigo(t *testing.T) {
	t.Parallel()
	for codigo, err := range map[string]error{
		"desempeno_semana_vencida": domain.ErrUsuarioSemanaVencida,
		"desempeno_zona_excluida":  domain.ErrZonaExcluida,
	} {
		var ae *apperror.Error
		require.ErrorAs(t, err, &ae, codigo)
		assert.Equal(t, codigo, ae.Code)
		assert.Equal(t, http.StatusConflict, ae.Kind.HTTPStatus())
	}
	var ae *apperror.Error
	require.ErrorAs(t, domain.ErrZonaExcluida, &ae)
	assert.Equal(t, "la zona del usuario está excluida de desempeño", ae.Message)
}
