package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/config"
)

// Contrato de visitas 3 (P2 Tarea 8): la bandera de compromisos nace apagada
// (spec §5.2.1) y la ventana de bajada es DA-3 = 92 días.
func TestLoad_Visitas_DefaultsDelContrato3(t *testing.T) { //nolint:paralleltest // uses t.Setenv
	setMinimal(t)
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.False(t, cfg.Visitas.CompromisosEnabled)
	assert.Equal(t, 92, cfg.Visitas.VentanaBajadaDias)
}

func TestLoad_Visitas_LeeLasVariables(t *testing.T) { //nolint:paralleltest // uses t.Setenv
	setMinimal(t)
	t.Setenv("VISITAS_COMPROMISOS_ENABLED", "true")
	t.Setenv("VISITAS_BAJADA_VENTANA_DIAS", "60")
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.True(t, cfg.Visitas.CompromisosEnabled)
	assert.Equal(t, 60, cfg.Visitas.VentanaBajadaDias)
}

// E-VIS-056: N de la marca segura de la bajada nace en 30 s y se configura.
func TestLoad_Visitas_RetrasoBajada_EVIS056(t *testing.T) { //nolint:paralleltest // uses t.Setenv
	setMinimal(t)
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, 30*time.Second, cfg.Visitas.RetrasoBajada)

	t.Setenv("VISITAS_BAJADA_RETRASO", "45s")
	cfg, err = config.Load()
	require.NoError(t, err)
	assert.Equal(t, 45*time.Second, cfg.Visitas.RetrasoBajada)
}
