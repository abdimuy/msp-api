package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/app"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

type migradorFalso struct {
	permitir bool
	llamadas int
	dry      bool
	res      app.ResultadoMigracion
	err      error
}

func (m *migradorFalso) Migrar(_ context.Context, dry bool) (app.ResultadoMigracion, error) {
	m.llamadas++
	m.dry = dry
	return m.res, m.err
}

func fabricaDe(m *migradorFalso, construidas *int) fabrica {
	return func(_ context.Context, _, _ string, permitir bool) (migrador, func(), error) {
		*construidas++
		m.permitir = permitir
		return m, func() {}, nil
	}
}

// GUARDIA DURA: contra producción el comando se niega sin construir NADA.
func TestEjecutar_NiegaProduccion(t *testing.T) {
	t.Parallel()
	for _, proyecto := range []string{"msp-db-1c2ce", "MSP-DB-1C2CE", "otro-proyecto", ""} {
		var construidas int
		m := &migradorFalso{}
		var out bytes.Buffer
		err := ejecutar(context.Background(), []string{"migrar", "--project", proyecto}, &out, fabricaDe(m, &construidas))
		require.Error(t, err, proyecto)
		assert.Zero(t, construidas, "no se construyó nada para %q", proyecto)
		assert.Zero(t, m.llamadas)
	}
	var construidas int
	err := ejecutar(context.Background(), []string{"migrar", "--project", "msp-db-1c2ce"}, &bytes.Buffer{}, fabricaDe(&migradorFalso{}, &construidas))
	require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado)
	assert.Contains(t, err.Error(), "producción")
}

func TestEjecutar_DevPorDefectoYDryRun(t *testing.T) {
	t.Parallel()
	var construidas int
	m := &migradorFalso{res: app.ResultadoMigracion{Usuarios: 3, Creados: 2, CalendariosSinSemana: 1, DryRun: true}}
	var out bytes.Buffer
	require.NoError(t, ejecutar(context.Background(), []string{"migrar", "--dry-run"}, &out, fabricaDe(m, &construidas)))
	assert.Equal(t, 1, construidas)
	assert.True(t, m.dry)
	assert.Contains(t, out.String(), "msp-dev-96ff5")
	assert.Contains(t, out.String(), "EN SECO")
	assert.Contains(t, out.String(), "semanas creadas:         2")
}

func TestEjecutar_ModoRealYErrores(t *testing.T) {
	t.Parallel()
	var construidas int
	m := &migradorFalso{res: app.ResultadoMigracion{Errores: 1, Incidencias: []app.Incidencia{{UID: "u", Motivo: "x"}}}}
	var out bytes.Buffer
	err := ejecutar(context.Background(), []string{"migrar"}, &out, fabricaDe(m, &construidas))
	require.Error(t, err, "con errores el comando sale con fallo")
	assert.False(t, m.dry)
	assert.Contains(t, out.String(), "REAL")
	assert.Contains(t, out.String(), "- u: x")
}

func TestEjecutar_Uso(t *testing.T) {
	t.Parallel()
	var construidas int
	for _, args := range [][]string{nil, {"otra"}, {"migrar", "--no-existe"}} {
		err := ejecutar(context.Background(), args, &bytes.Buffer{}, fabricaDe(&migradorFalso{}, &construidas))
		require.ErrorIs(t, err, errUso)
	}
	assert.Zero(t, construidas)
}

// Sin --permitir-produccion el comando sigue negando producción; con la
// bandera la deja pasar, avisa en la salida y pasa permitir=true a la fábrica.
func TestEjecutar_PermitirProduccion(t *testing.T) {
	t.Parallel()
	var construidas int
	m := &migradorFalso{}
	err := ejecutar(context.Background(), []string{"migrar", "--project", "msp-db-1c2ce", "--dry-run"}, &bytes.Buffer{}, fabricaDe(m, &construidas))
	require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado)
	assert.Zero(t, construidas)

	var out bytes.Buffer
	m = &migradorFalso{}
	err = ejecutar(context.Background(), []string{"migrar", "--project", "msp-db-1c2ce", "--permitir-produccion", "--dry-run"}, &out, fabricaDe(m, &construidas))
	require.NoError(t, err)
	assert.Equal(t, 1, construidas)
	assert.True(t, m.permitir)
	assert.True(t, m.dry)
	assert.Contains(t, out.String(), "semanas: modo producción habilitado explícitamente")

	// La bandera sola no abre otros proyectos ni cambia el default de dev.
	construidas = 0
	for _, proyecto := range []string{"otro", ""} {
		err = ejecutar(context.Background(), []string{"migrar", "--project", proyecto, "--permitir-produccion"}, &bytes.Buffer{}, fabricaDe(&migradorFalso{}, &construidas))
		require.ErrorIs(t, err, outbound.ErrProyectoNoAutorizado, proyecto)
	}
	assert.Zero(t, construidas)
	out.Reset()
	m = &migradorFalso{}
	require.NoError(t, ejecutar(context.Background(), []string{"migrar", "--permitir-produccion"}, &out, fabricaDe(m, &construidas)))
	assert.NotContains(t, out.String(), "modo producción", "en dev no hay modo producción")
}
