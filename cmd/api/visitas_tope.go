package main

import (
	"cmp"
	"net/http"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/platform/middleware"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// rutaCrearVisita is the path whose POST gets its own root BodyLimit.
const rutaCrearVisita = "/v2/visitas"

// topesVisitas are the body sizes that decide what POST /v2/visitas answers
// when the body is large (E-VIS-020):
//
//   - up to aceptado: the request goes through as always (HTTP_MAX_BODY_SIZE_MB).
//   - over aceptado, up to the capture's own limit: 413 visita_body_too_large,
//     with the WHOLE body in MSP_FAILED_INTENTS and X-Intent-Captured.
//   - over the capture's limit (techoJSON / techoMultipart): 413
//     visita_body_too_large_to_capture, before the capture, without a row.
//
// The capture limits are read from the visitas capture config itself, so the
// two sides cannot drift: if failedintent_wiring.go ever sets BodyCapBytes or
// MaxMultipartBytes for visitas, these follow.
type topesVisitas struct {
	aceptado       int64
	techoJSON      int64
	techoMultipart int64
}

func topesDeVisitas(cfg *config.Config, captura failedintent.Config) topesVisitas {
	return topesVisitas{
		aceptado:       int64(cfg.HTTP.MaxBodySizeMB) * 1024 * 1024,
		techoJSON:      cmp.Or(captura.BodyCapBytes, failedintent.DefaultBodyCapBytes),
		techoMultipart: cmp.Or(captura.MaxMultipartBytes, failedintent.DefaultMaxMultipartBytes),
	}
}

// limiteDeCuerpoRaiz is the root BodyLimit. Every route keeps
// HTTP_MAX_BODY_SIZE_MB except POST /v2/visitas, whose limit is one byte past
// the capture's blob limit: the route's own limit (WithMaxBodyBytes) has to
// read a large visita to the end so the capture keeps it whole, and the extra
// byte makes a body without Content-Length that overflows reach the blob
// limit, so its row comes out marked truncated instead of as a complete blob.
func limiteDeCuerpoRaiz(cfg *config.Config, t topesVisitas) func(http.Handler) http.Handler {
	global := middleware.BodyLimit(int64(cfg.HTTP.MaxBodySizeMB) * 1024 * 1024)
	visitas := middleware.BodyLimit(max(t.techoMultipart, t.aceptado) + 1)
	return func(next http.Handler) http.Handler {
		porOmision := global(next)
		crearVisita := visitas(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && r.URL.Path == rutaCrearVisita {
				crearVisita.ServeHTTP(w, r)
				return
			}
			porOmision.ServeHTTP(w, r)
		})
	}
}

// fueraDeLaCaptura goes in the visitas group BEFORE the capture pair.
func (t topesVisitas) fueraDeLaCaptura() func(http.Handler) http.Handler {
	return visitashttp.RejectUncapturableBody(t.techoJSON, t.techoMultipart)
}

// opcionDeMontaje is the route's own limit, INSIDE the capture.
func (t topesVisitas) opcionDeMontaje() visitashttp.MountOption {
	return visitashttp.WithMaxBodyBytes(t.aceptado)
}
