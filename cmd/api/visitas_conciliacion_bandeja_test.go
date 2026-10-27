//nolint:misspell // vocabulario de visitas en español por convención del proyecto.
package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// E-VIS-116 (decisión del dueño, 2026-10-27, conciliación de visitas T18): la
// conciliación directa de la agenda NO escribe en la bandeja de dinero
// (MSP_FAILED_INTENTS). La captura de intentos fallidos de visitas es por
// prefijo (`/v2/visitas`, POST, estado >= 400); la conciliación es una
// consulta diaria por teléfono que responde 4xx/5xx por causas ajenas a
// cualquier captura (agenda no configurada, más de 5000 ventas, un estado que
// no existe) y, bajo ese prefijo, dejaría una fila por teléfono y por día en la
// pantalla de la oficina. Vive por eso FUERA del prefijo capturado.
//
// La prueba monta la cadena real de visitas (armarCadenaVisitasCon: la config
// de captura de provideFailedIntentCapturas, el par captureAroundAuth, authn y
// el router del módulo) y mide dos cosas con control positivo:
//   - POST de conciliación que responde >= 400: cero filas en la bandeja.
//   - POST /v2/visitas (control) que responde 4xx: una fila. Sin este control
//     "cero filas" sería lo que da una captura apagada.
func TestEVIS116_ConciliacionDeAgendaNoDejaFilaEnLaBandeja(t *testing.T) {
	t.Parallel()

	t.Run("agenda no configurada (500)", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		h := armarCadenaVisitasCon(opcionesCadena{store: st})

		cuerpo := `{"zona_id": 7, "hoy": "2026-10-18", "items": []}`
		req := httptest.NewRequest(http.MethodPost, "/v2"+visitashttp.RutaConciliacionAgenda, bytes.NewReader([]byte(cuerpo)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", tokenDePrueba)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		t.Logf("MEDICION E-VIS-116: HTTP %d %s=%q filas=%d", rec.Code,
			failedintent.HeaderIntentCaptured, rec.Header().Get(failedintent.HeaderIntentCaptured), st.n())
		require.Equal(t, http.StatusInternalServerError, rec.Code, "precondición: la conciliación respondió un error")
		assert.Equal(t, 0, st.n(), "la conciliación no deja fila en MSP_FAILED_INTENTS")
		assert.Empty(t, rec.Header().Get(failedintent.HeaderIntentCaptured))
	})

	t.Run("control positivo: un POST de visitas que falla SI deja fila", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		h := armarCadenaVisitasCon(opcionesCadena{store: st})
		r := postCadena(t, h, uuid.NewString(), "application/json", []byte(`{"id":"no-es-uuid"}`), "")
		require.GreaterOrEqual(t, r.code, 400)
		assert.Equal(t, 1, st.n(), "control: la captura de /v2/visitas sigue viva")
	})
}
