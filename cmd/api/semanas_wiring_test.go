//nolint:misspell // vocabulario de semanas en español por convención del proyecto.
package main

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/abdimuy/msp-api/internal/platform/config"
)

func envDe(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestSemanasVigilanteEncendido_ApagadoPorDefecto(t *testing.T) {
	t.Parallel()
	assert.False(t, semanasVigilanteEncendido(envDe(nil)))
	for _, v := range []string{"", "no", "0", "false", "basura", "  "} {
		assert.False(t, semanasVigilanteEncendido(envDe(map[string]string{envSemanasVigilante: v})), v)
	}
	for _, v := range []string{"true", "1", "TRUE", " true "} {
		assert.True(t, semanasVigilanteEncendido(envDe(map[string]string{envSemanasVigilante: v})), v)
	}
}

func TestSemanasIntervalo(t *testing.T) {
	t.Parallel()
	assert.Equal(t, time.Duration(0), semanasIntervalo(envDe(nil)))
	assert.Equal(t, 10*time.Minute, semanasIntervalo(envDe(map[string]string{envSemanasIntervalo: "10m"})))
	assert.Equal(t, time.Duration(0), semanasIntervalo(envDe(map[string]string{envSemanasIntervalo: "-5m"})))
	assert.Equal(t, time.Duration(0), semanasIntervalo(envDe(map[string]string{envSemanasIntervalo: "mucho"})))
}

// Apagado (el default): no se construye nada, ni siquiera se toca la pool.
func TestProvideSemanasVigilante_ApagadoDevuelveNil(t *testing.T) {
	t.Setenv(envSemanasVigilante, "")
	cfg := &config.Config{}
	cfg.Firebase.ProjectID = "msp-dev-96ff5"
	assert.Nil(t, provideSemanasVigilante(nil, cfg, slog.Default()))
}

// GUARDIA DURA: encendido contra producción, el vigilante se niega a arrancar.
// Con pool nil, llegar a construirlo sería un pánico: devolver nil prueba que
// la guardia corrió antes de abrir Firestore o Firebird.
func TestProvideSemanasVigilante_ProduccionSeNiega(t *testing.T) {
	t.Setenv(envSemanasVigilante, "true")
	t.Setenv(envSemanasPermitirProduccion, "")
	for _, proyecto := range []string{"msp-db-1c2ce", "MSP-DB-1C2CE", "otro"} {
		cfg := &config.Config{}
		cfg.Firebase.ProjectID = proyecto
		var buf bytes.Buffer
		lg := slog.New(slog.NewTextHandler(&buf, nil))
		assert.Nil(t, provideSemanasVigilante(nil, cfg, lg), proyecto)
		assert.Contains(t, buf.String(), "SE NIEGA A ARRANCAR", "la guardia del cableado corrió antes de abrir Firestore: %s", proyecto)
	}
}

func TestProvideSemanasVigilante_DevModeNoArranca(t *testing.T) {
	t.Setenv(envSemanasVigilante, "true")
	cfg := &config.Config{}
	cfg.Firebase.DevMode = true
	cfg.Firebase.ProjectID = "msp-dev-96ff5"
	assert.Nil(t, provideSemanasVigilante(nil, cfg, slog.Default()))
}

func TestRegisterSemanasVigilanteLifecycle_NilNoHaceNada(t *testing.T) {
	t.Parallel()
	app := fx.New(fx.NopLogger, fx.Invoke(func(lc fx.Lifecycle) { registerSemanasVigilanteLifecycle(lc, nil) }))
	require.NoError(t, app.Err())
}

func TestSemanasProduccionPermitida(t *testing.T) {
	t.Parallel()
	assert.False(t, semanasProduccionPermitida(envDe(nil)))
	for _, v := range []string{"", "no", "0", "false", "basura", "  "} {
		assert.False(t, semanasProduccionPermitida(envDe(map[string]string{envSemanasPermitirProduccion: v})), v)
	}
	for _, v := range []string{"true", "1", "TRUE", " true "} {
		assert.True(t, semanasProduccionPermitida(envDe(map[string]string{envSemanasPermitirProduccion: v})), v)
	}
}

// La variable de producción SOLA, sin ENABLED, no enciende nada: ni se abre
// Firestore ni se registra el modo producción.
func TestProvideSemanasVigilante_PermitirSinEnabledNoEnciendeNada(t *testing.T) {
	t.Setenv(envSemanasVigilante, "")
	t.Setenv(envSemanasPermitirProduccion, "true")
	cfg := &config.Config{}
	cfg.Firebase.ProjectID = "msp-db-1c2ce"
	var buf bytes.Buffer
	lg := slog.New(slog.NewTextHandler(&buf, nil))
	assert.Nil(t, provideSemanasVigilante(nil, cfg, lg))
	assert.Empty(t, buf.String())
}

// Con ENABLED y la opción, la guardia deja pasar producción y deja la línea;
// aquí no hay credencial, así que se detiene después, al abrir Firestore
// (devuelve nil sin pánico con pool nil).
func TestProvideSemanasVigilante_ConOpcionLaGuardiaDejaPasar(t *testing.T) {
	t.Setenv(envSemanasVigilante, "true")
	t.Setenv(envSemanasPermitirProduccion, "true")
	cfg := &config.Config{}
	cfg.Firebase.ProjectID = "msp-db-1c2ce"
	cfg.Firebase.ServiceAccountPath = "/no/existe/credencial.json"
	var buf bytes.Buffer
	lg := slog.New(slog.NewTextHandler(&buf, nil))
	assert.Nil(t, provideSemanasVigilante(nil, cfg, lg))
	assert.Contains(t, buf.String(), "semanas: modo producción habilitado explícitamente")
	assert.NotContains(t, buf.String(), "SE NIEGA A ARRANCAR")
	assert.Contains(t, buf.String(), "no se pudo abrir firestore")
}

// La opción en un proyecto que no es producción ni dev no abre nada.
func TestProvideSemanasVigilante_ConOpcionOtroProyectoSeNiega(t *testing.T) {
	t.Setenv(envSemanasVigilante, "true")
	t.Setenv(envSemanasPermitirProduccion, "true")
	cfg := &config.Config{}
	cfg.Firebase.ProjectID = "otro"
	var buf bytes.Buffer
	lg := slog.New(slog.NewTextHandler(&buf, nil))
	assert.Nil(t, provideSemanasVigilante(nil, cfg, lg))
	assert.Contains(t, buf.String(), "SE NIEGA A ARRANCAR")
}
