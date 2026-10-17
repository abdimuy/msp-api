package visitashttp_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"

	"github.com/abdimuy/msp-api/internal/platform/middleware"
)

const (
	unMiB     = 1 << 20
	diezMiB   = 10 << 20
	idMedicio = "8f1c2b8e-1d3a-4e4b-9c55-0a1b2c3d4e5f"
)

// cuerpoJSONDe arma un JSON válido de exactamente n bytes; la NOTA rellena.
func cuerpoJSONDe(n int) []byte {
	base := `{"id":"` + idMedicio + `","nota":"`
	cola := `"}`
	return []byte(base + strings.Repeat("a", n-len(base)-len(cola)) + cola)
}

func postDe(t *testing.T, h http.Handler, path string, b []byte) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idMedicio)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	resp := rec.Body.String()
	if len(resp) > 160 {
		resp = resp[:160]
	}
	t.Logf("%s: cuerpo de %d bytes -> HTTP %d %s", path, len(b), rec.Code, resp)
	return rec.Code
}

// E-VIS-003 (REFUTADA): el spec suponía que Huma pone MaxBodyBytes = 1 MiB a
// POST /visitas y responde 413 desde 1 MiB. No es así: Huma solo llama a
// ensureMaxBodyBytes cuando el input tiene un campo `Body` (huma.go:1318-1325);
// CrearVisitaInput usa `RawBody []byte` (dto.go:119-123), así que
// op.MaxBodyBytes queda en 0 y readBody no limita (huma.go:2124-2130).
//
// El control positivo prueba que esta medición SÍ ve el 413 de Huma: una
// operación con `Body` tipado responde 413 a 1 MiB exacto.
func TestE2E_EVIS003_PostVisitasNoTieneElTopeDeHumaDeUnMiB(t *testing.T) {
	t.Parallel()

	// Control positivo: operación Huma con Body tipado, mismo cuerpo.
	type cuerpo struct {
		ID   string `json:"id"`
		Nota string `json:"nota"`
	}
	type entrada struct{ Body cuerpo }
	r := chi.NewRouter()
	api := humachi.New(r, huma.DefaultConfig("control", "v0"))
	huma.Register(api, huma.Operation{Method: http.MethodPost, Path: "/control"},
		func(_ context.Context, _ *entrada) (*struct{}, error) { return &struct{}{}, nil })
	assert.NotEqual(t, http.StatusRequestEntityTooLarge, postDe(t, r, "/control", cuerpoJSONDe(unMiB-1)),
		"control: 1 byte bajo el tope no es 413")
	assert.Equal(t, http.StatusRequestEntityTooLarge, postDe(t, r, "/control", cuerpoJSONDe(unMiB)),
		"control positivo: con Body tipado Huma responde 413 a 1 MiB exacto")

	// Medición: POST /visitas con el router real del módulo.
	f := newMultipartFixture(t)
	h := mountWithUser(visitaUser(), f.svc)
	for _, n := range []int{unMiB - 1, unMiB, 2 * unMiB} {
		assert.NotEqual(t, http.StatusRequestEntityTooLarge, postDe(t, h, "/visitas", cuerpoJSONDe(n)),
			"E-VIS-003: POST /visitas no tiene el tope de 1 MiB de Huma (RawBody)")
	}
}

// E-VIS-003 (lo que sí rige): el único tope es el BodyLimit global
// (server.go:203, HTTP_MAX_BODY_SIZE_MB = 10 por omisión, config.go:428), que
// envuelve el cuerpo con http.MaxBytesReader (middleware.go:172-179). Huma no
// reconoce *http.MaxBytesError como timeout y lo convierte en 500 "cannot read
// request body" (huma.go:2131-2137), no en 413. Esta prueba mide qué código
// sale en proceso con el BodyLimit real delante del router de visitas (sin la
// captura de failed intents, que va entre ambos en producción).
func TestE2E_EVIS003_PostVisitasSobreElBodyLimitGlobal(t *testing.T) {
	t.Parallel()
	f := newMultipartFixture(t)
	r := chi.NewRouter()
	r.Use(middleware.BodyLimit(diezMiB))
	r.Mount("/", mountWithUser(visitaUser(), f.svc))

	debajo := postDe(t, r, "/visitas", cuerpoJSONDe(diezMiB))
	assert.NotEqual(t, http.StatusInternalServerError, debajo,
		"control: 10 MiB exactos caben en MaxBytesReader(10 MiB)")
	assert.NotEqual(t, http.StatusRequestEntityTooLarge, debajo)

	encima := postDe(t, r, "/visitas", cuerpoJSONDe(diezMiB+1))
	assert.Equal(t, http.StatusInternalServerError, encima,
		"E-VIS-003: 1 byte sobre el BodyLimit global sale 500, no 413")
}
