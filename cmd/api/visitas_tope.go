package main

import (
	"cmp"
	"net/http"
	"strings"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/platform/middleware"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// rutaCrearVisita is the path whose POST gets its own root BodyLimit.
const rutaCrearVisita = "/v2/visitas"

// techoVisitasMultipart caps how much of a multipart visita the server will
// read and hold in MSP_FAILED_INTENTS: 20 MiB, decided by the owner on
// 2026-10-17 to bound what one request can write to disk (E-VIS-020). The
// capture's own blob limit still applies when it is lower.
const techoVisitasMultipart int64 = 20 << 20

// topesVisitas are the body sizes that decide what POST /v2/visitas answers
// when the body is large (E-VIS-020):
//
//   - up to aceptado: the request goes through as always (HTTP_MAX_BODY_SIZE_MB).
//   - over aceptado, up to the capture's own limit: 413 visita_body_too_large,
//     with the WHOLE body in MSP_FAILED_INTENTS and X-Intent-Captured.
//   - over what the desk may hold (techoJSON / techoMultipart): 413
//     visita_body_too_large_to_capture, before the capture, without a row.
//
// techoJSON is the capture's own JSON limit, read from the visitas capture
// config so the two cannot drift. techoMultipart is the lower of the
// capture's blob limit and techoVisitasMultipart (20 MiB).
type topesVisitas struct {
	aceptado       int64
	techoJSON      int64
	techoMultipart int64
}

func topesDeVisitas(cfg *config.Config, captura failedintent.Config) topesVisitas {
	return topesVisitas{
		aceptado:  int64(cfg.HTTP.MaxBodySizeMB) * 1024 * 1024,
		techoJSON: cmp.Or(captura.BodyCapBytes, failedintent.DefaultBodyCapBytes),
		techoMultipart: min(
			cmp.Or(captura.MaxMultipartBytes, failedintent.DefaultMaxMultipartBytes),
			techoVisitasMultipart,
		),
	}
}

// limiteDeCuerpoRaiz is the root BodyLimit. Every route keeps
// HTTP_MAX_BODY_SIZE_MB. POST /v2/visitas gets techoMultipart instead (20 MiB),
// exactly — not one byte more — so the route's own limit (WithMaxBodyBytes)
// can read a large visita to the end and the capture keeps it whole. A body
// without Content-Length past techoMultipart is cut here; since E-VIS-024 the
// capture marks that row truncated and does not confirm it.
//
// The larger limit applies only to a request that carries a bearer token the
// way authn reads one (traeBearer), owner decision B of 2026-10-17: until the
// 401 stops being captured (E-VIS-024 part c), an anonymous request must not
// be able to leave more on disk than it could before E-VIS-020 (10 MiB).
// Known limit, accepted until (c): a garbage token ("Bearer x") passes this
// check — only Firebase can tell it apart — so a garbage token can still
// upload 20 MiB, and its 401 row can keep up to 20 MiB on disk.
func limiteDeCuerpoRaiz(cfg *config.Config, t topesVisitas) func(http.Handler) http.Handler {
	global := middleware.BodyLimit(int64(cfg.HTTP.MaxBodySizeMB) * 1024 * 1024)
	visitas := middleware.BodyLimit(max(t.techoMultipart, t.aceptado))
	return func(next http.Handler) http.Handler {
		porOmision := global(next)
		crearVisita := visitas(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost && r.URL.Path == rutaCrearVisita && traeBearer(r) {
				crearVisita.ServeHTTP(w, r)
				return
			}
			porOmision.ServeHTTP(w, r)
		})
	}
}

// traeBearer mirrors the shape authn accepts before it asks Firebase
// (authhttp.extractBearer): the Authorization header starts with "Bearer "
// (case-sensitive, one space) and what follows is not blank. Anything authn
// rejects on its own — no header, an empty token, "Basic …", "bearer …" —
// gets the global limit.
func traeBearer(r *http.Request) bool {
	h := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(h, "Bearer ")
	return ok && strings.TrimSpace(token) != ""
}

// fueraDeLaCaptura goes in the visitas group BEFORE the capture pair.
func (t topesVisitas) fueraDeLaCaptura() func(http.Handler) http.Handler {
	return visitashttp.RejectUncapturableBody(t.techoJSON, t.techoMultipart)
}

// opcionDeMontaje is the route's own limit, INSIDE the capture.
func (t topesVisitas) opcionDeMontaje() visitashttp.MountOption {
	return visitashttp.WithMaxBodyBytes(t.aceptado)
}
