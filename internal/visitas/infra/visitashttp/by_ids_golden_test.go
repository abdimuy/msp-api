//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
)

// goldenByIDsSinDetalle es la respuesta de GET /visitas/by-ids SIN detalle,
// grabada con el código de ANTES del contrato de visitas 3 (commit 1812811).
// Los teléfonos viejos leen esto; tiene que seguir idéntico byte a byte
// (spec §5.2.4, E-VIS-048). Para regrabarla (solo si el cambio es deliberado):
// GOLDEN_UPDATE=1 go test -run TestHTTP_ByIDs_SinDetalleIgualAHoy_EVIS048.
const goldenByIDsSinDetalle = "testdata/by-ids-sin-detalle.golden.json"

// TestHTTP_ByIDs_SinDetalleIgualAHoy_EVIS048 compara cuerpo y Content-Type.
func TestHTTP_ByIDs_SinDetalleIgualAHoy_EVIS048(t *testing.T) {
	t.Parallel()

	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	a := uuid.MustParse("0a7b3c1e-5d2f-4e8a-9b6c-1d2e3f4a5b6c")
	b := uuid.MustParse("f1e2d3c4-b5a6-4978-8a9b-0c1d2e3f4a5b")
	seedVisitaDirect(t, repo, a)
	seedVisitaDirect(t, repo, b)

	req := byIDsRequest(b.String() + "," + uuid.MustParse("11111111-2222-4333-8444-555555555555").String() + "," + a.String())
	rec := httptest.NewRecorder()
	mountWithUser(visitaUser(), svc).ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	path := filepath.Clean(goldenByIDsSinDetalle)
	if os.Getenv("GOLDEN_UPDATE") == "1" {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, rec.Body.Bytes(), 0o600))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), rec.Body.String(), "sin detalle la respuesta es la de hoy, byte a byte")
}
