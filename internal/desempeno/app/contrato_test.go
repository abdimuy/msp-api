package app_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

func TestParseContrato(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]desempenoapp.Contrato{"": desempenoapp.Contrato21, "2.1": desempenoapp.Contrato21, "2.2": desempenoapp.Contrato22} {
		got, err := desempenoapp.ParseContrato(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, malo := range []string{"2", "2.3", "v2.2", " 2.2"} {
		_, err := desempenoapp.ParseContrato(malo)
		require.ErrorIs(t, err, domain.ErrParametroInvalido, malo)
	}
}

func TestContrato_Parametros(t *testing.T) {
	t.Parallel()
	p := domain.ParametrosJornada{PausaMin: 45}
	assert.Equal(t, p, desempenoapp.Contrato21.Parametros(p), "v2.1 no enciende banderas")
	q := desempenoapp.Contrato22.Parametros(p)
	assert.True(t, q.RecortarAlHorario)
	assert.True(t, q.PorHoraDelDia)
}
