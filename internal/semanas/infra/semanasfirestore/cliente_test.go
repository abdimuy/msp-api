package semanasfirestore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"

	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

func TestAUsuario(t *testing.T) {
	t.Parallel()
	ts := time.Date(2026, 10, 12, 8, 0, 0, 123, time.FixedZone("x", -6*3600))
	upd := time.Date(2026, 10, 12, 9, 0, 0, 0, time.UTC)
	casos := []struct {
		nombre   string
		data     map[string]any
		fecha    bool
		ilegible bool
	}{
		{"timestamp", map[string]any{"FECHA_CARGA_INICIAL": ts}, true, false},
		{"ausente", map[string]any{"NOMBRE": "x"}, false, false},
		{"null", map[string]any{"FECHA_CARGA_INICIAL": nil}, false, false},
		{"texto", map[string]any{"FECHA_CARGA_INICIAL": "2026-10-12"}, false, true},
		{"numero", map[string]any{"FECHA_CARGA_INICIAL": int64(5)}, false, true},
		{"mapa nil", nil, false, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			u := aUsuario("uid1", c.data, upd)
			assert.Equal(t, "uid1", u.UID)
			assert.Equal(t, upd, u.ActualizadoEn)
			assert.Equal(t, c.ilegible, u.Ilegible)
			if c.fecha {
				require.NotNil(t, u.Fecha)
				assert.True(t, u.Fecha.Equal(ts))
				assert.Equal(t, time.UTC, u.Fecha.Location())
			} else {
				assert.Nil(t, u.Fecha)
			}
		})
	}
}

// La guardia corre antes de abrir ninguna conexión: contra producción ni
// siquiera se intenta crear el cliente (no hace falta credencial).
func TestAbrir_GuardiaDeProduccion(t *testing.T) {
	t.Parallel()
	c, err := Abrir(context.Background(), "msp-db-1c2ce")
	require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado)
	assert.Nil(t, c)
	_, err = Abrir(context.Background(), "")
	require.ErrorIs(t, err, outbound.ErrProyectoNoAutorizado)
}

// Con la opción explícita la guardia deja pasar producción (sin credenciales
// reales: crear el cliente no conecta), y sin ella sigue vedada.
func TestAbrirConOpciones_Produccion(t *testing.T) {
	t.Parallel()
	_, err := AbrirConOpciones(context.Background(), "msp-db-1c2ce", nil, option.WithoutAuthentication())
	require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado)
	c, err := AbrirConOpciones(context.Background(), "msp-db-1c2ce",
		[]outbound.OpcionProyecto{outbound.PermitirProduccion()}, option.WithoutAuthentication())
	require.NoError(t, err)
	require.NotNil(t, c)
	require.NoError(t, c.Cerrar())
	_, err = AbrirConOpciones(context.Background(), "otro",
		[]outbound.OpcionProyecto{outbound.PermitirProduccion()}, option.WithoutAuthentication())
	require.ErrorIs(t, err, outbound.ErrProyectoNoAutorizado)
}
