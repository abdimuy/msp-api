package microsipfb_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/microsip/domain"
	"github.com/abdimuy/msp-api/internal/microsip/infra/microsipfb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
)

// capturarLog swaps the default logger for the duration of the test. These
// tests are deliberately NOT parallel: the default logger is global, and Go
// runs every sequential top-level test before resuming the parallel ones.
func capturarLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

//nolint:paralleltest // swaps the global default logger
func TestE_INF_017_AvisoAlArrancar_TipoFueraDeLista(t *testing.T) {
	buf := capturarLog(t)
	microsipfb.NewAlmacenRepo(nil, []int{42, 8437, 6925}, tiposDev)
	assert.NotContains(t, buf.String(), "microsip_precio_tipo_fuera_de_lista", "config por defecto: sin aviso")

	microsipfb.NewAlmacenRepo(nil, []int{42, 8437}, tiposDev)
	assert.Contains(t, buf.String(), "microsip_precio_tipo_fuera_de_lista")
	assert.Contains(t, buf.String(), "corto_plazo")
}

// TestE_INF_017_AvisoPorConsulta_PreciosSinTipo: against dev, a tier map that
// matches none of the configured lists yields articles with prices but an
// empty precios_ordenados, and exactly one WARN for the request.
//
//nolint:paralleltest // swaps the global default logger
func TestE_INF_017_AvisoPorConsulta_PreciosSinTipo(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ctx := context.Background()

	buf := capturarLog(t)
	bien := microsipfb.NewAlmacenRepo(pool, []int{42, 8437, 6925}, tiposDev)
	almacenes, err := bien.Listar(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, almacenes)
	picked := almacenes[0]
	for _, a := range almacenes {
		if a.Existencias > picked.Existencias {
			picked = a
		}
	}
	arts, err := bien.ListarArticulos(ctx, picked.ID, "")
	require.NoError(t, err)
	require.NotEmpty(t, arts)
	assert.NotContains(t, buf.String(), "microsip_precios_sin_tipo", "control: con la config correcta no avisa")

	mal := microsipfb.NewAlmacenRepo(pool, []int{42, 8437, 6925},
		domain.TiposPrecio{Contado: 1, CortoPlazo: 2, LargoPlazo: 3})
	arts, err = mal.ListarArticulos(ctx, picked.ID, "")
	require.NoError(t, err)
	conPrecios := 0
	for _, a := range arts {
		if a.Precios != "" {
			conPrecios++
			assert.Empty(t, a.PreciosOrdenados)
		}
	}
	require.Positive(t, conPrecios)
	assert.Equal(t, 1, bytes.Count(buf.Bytes(), []byte("microsip_precios_sin_tipo")), "una línea por consulta")
}
