package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
)

// E-VIS-020: el límite raíz solo se abre para POST /v2/visitas; el resto de
// las rutas conserva HTTP_MAX_BODY_SIZE_MB.
func TestEVIS020_LimiteRaizSoloSeAbreParaCrearVisita(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cfg.HTTP.MaxBodySizeMB = 1
	topes := topesDeVisitas(cfg, failedintent.Config{MaxMultipartBytes: 3 << 20})
	h := limiteDeCuerpoRaiz(cfg, topes)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	leer := func(method, path string, n int) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(make([]byte, n))))
		return rec.Code
	}

	assert.Equal(t, http.StatusNoContent, leer(http.MethodPost, "/v2/visitas", 3<<20+1),
		"POST /v2/visitas lee hasta el techo de la bandeja + 1")
	assert.Equal(t, http.StatusRequestEntityTooLarge, leer(http.MethodPost, "/v2/visitas", 3<<20+2),
		"control: y no más")
	assert.Equal(t, http.StatusNoContent, leer(http.MethodPost, "/v2/ventas", 1<<20), "control: el tope global cabe")
	assert.Equal(t, http.StatusRequestEntityTooLarge, leer(http.MethodPost, "/v2/ventas", 1<<20+1),
		"otra ruta conserva el tope global")
	assert.Equal(t, http.StatusRequestEntityTooLarge, leer(http.MethodPut, "/v2/visitas", 1<<20+1),
		"otro método en la misma ruta conserva el tope global")
	assert.Equal(t, http.StatusRequestEntityTooLarge, leer(http.MethodPost, "/v2/visitas/by-ids", 1<<20+1),
		"otra ruta de visitas conserva el tope global")
}

// E-VIS-020: el techo de visitas es 20 MiB (decisión del dueño 2026-10-17),
// aunque la bandeja admita 50; si la bandeja admite menos, manda la bandeja.
func TestEVIS020_TechoDeVisitasEsVeinteMiB(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cfg.HTTP.MaxBodySizeMB = 10
	porOmision := topesDeVisitas(cfg, failedintent.Config{MaxMultipartBytes: 50 << 20})
	assert.Equal(t, int64(20<<20), porOmision.techoMultipart)
	assert.Equal(t, int64(10<<20), porOmision.aceptado)
	assert.Equal(t, failedintent.DefaultBodyCapBytes, porOmision.techoJSON)
	assert.Equal(t, int64(12<<20), topesDeVisitas(cfg, failedintent.Config{MaxMultipartBytes: 12 << 20}).techoMultipart,
		"control: una bandeja más chica manda")
}
