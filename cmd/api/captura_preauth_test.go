//nolint:misspell // vocabulario de visitas en español (visita) por convención del proyecto.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/auth/infra/authhttp"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	failedintentblobfs "github.com/abdimuy/msp-api/internal/platform/failedintent/blobfs"
)

// E-VIS-024: qué guarda hoy la bandeja de intentos fallidos cuando la petición
// no trae autenticación válida (401), en las tres rutas capturadas.
//
// La cadena es la de provideRootHandler para cada módulo: limiteDeCuerpoRaiz
// (real) → [visitas: RejectUncapturableBody] → OutsideAuth → authn real →
// InsideAuth → un handler falso en el lugar del módulo. Sin Authorization,
// authn responde 401 sin tocar sus dependencias (nil). Lo falso: el Store
// (memoria, cuenta llamadas y filas). Lo real: el Blob (blobfs en un
// directorio temporal, que se recorre para contar archivos y bytes).
// Ventas omite el middleware de idempotencia: va DESPUÉS de InsideAuth y un
// 401 nunca llega a él (server.go:261-266).

type disco struct {
	dir   string
	blobs *failedintentblobfs.Store
}

func nuevoDisco(t *testing.T) disco {
	t.Helper()
	dir := t.TempDir()
	s, err := failedintentblobfs.New(dir)
	require.NoError(t, err)
	return disco{dir: dir, blobs: s}
}

// enDisco cuenta los archivos y los bytes bajo el directorio de blobs.
func (d disco) enDisco(t *testing.T) (int, int64) {
	t.Helper()
	var n int
	var total int64
	require.NoError(t, filepath.WalkDir(d.dir, func(_ string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		n++
		total += info.Size()
		return nil
	}))
	return n, total
}

// cadenaPreauth arma la cadena de un módulo. respuesta es lo que contesta el
// handler falso si la petición llega a él.
func cadenaPreauth(
	modulo string, st *cadenaStore, d disco, plantado *auth.CurrentUser, respuesta int,
) http.Handler {
	cfg := &config.Config{}
	cfg.HTTP.MaxBodySizeMB = maxBodyMBPorOmision
	cfg.FailedIntent.MaxMultipartBytes = 52428800 // envDefault (config.go:191)
	capturas := provideFailedIntentCapturas(st, d.blobs, nil, cfg)
	topes := topesDeVisitas(cfg, capturas.Visitas)
	authn := authhttp.NewAuthnMiddleware(nil, nil, nil)
	falso := func(w http.ResponseWriter, r *http.Request) {
		_, _ = bytes.NewBuffer(nil).ReadFrom(r.Body)
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(respuesta)
		_, _ = w.Write([]byte(`{"code":"handler_falso"}`))
	}

	r := chi.NewRouter()
	r.Use(limiteDeCuerpoRaiz(cfg, topes))
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(txInjectorFor(context.Background(), plantado))
			switch modulo {
			case "visitas":
				p := captureAroundAuth(capturas.Visitas)
				r.Use(topes.fueraDeLaCaptura(), p.OutsideAuth, authn.Handler, p.InsideAuth)
				r.Post("/visitas", falso)
			case "cobranza":
				p := captureAroundAuth(capturas.Cobranza)
				r.Use(p.OutsideAuth, authn.Handler, p.InsideAuth)
				r.Post("/cobranza/pagos", falso)
			case "ventas":
				p := captureAroundAuth(capturas.Ventas)
				r.Use(p.OutsideAuth, skipAuthForPublicDocs(authn.Handler), p.InsideAuth)
				r.Post("/ventas", falso)
			}
		})
	})
	return r
}

func multipartDe(t *testing.T, n int) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("datos", `{"id":"`+uuid.NewString()+`"}`))
	part, err := mw.CreateFormFile("imagen", "foto.jpg")
	require.NoError(t, err)
	_, err = part.Write(bytes.Repeat([]byte{0xFF}, n))
	require.NoError(t, err)
	require.NoError(t, mw.Close())
	return buf.Bytes(), mw.FormDataContentType()
}

type medicionPreauth struct {
	code      int
	capturada string
	llamadas  int
	filas     []failedintent.Intent
	archivos  int
	bytes     int64
}

func medirPreauth(
	t *testing.T, modulo, ruta, formato string, n int, plantado *auth.CurrentUser, respuesta int,
) medicionPreauth {
	t.Helper()
	st := &cadenaStore{}
	d := nuevoDisco(t)
	var body []byte
	ct := "application/json"
	if formato == "multipart" {
		body, ct = multipartDe(t, n)
	} else {
		body = []byte(`{"id":"` + uuid.NewString() + `","x":"` + strings.Repeat("a", n) + `"}`)
	}
	req := httptest.NewRequest(http.MethodPost, ruta, bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	cadenaPreauth(modulo, st, d, plantado, respuesta).ServeHTTP(rec, req)
	m := medicionPreauth{
		code: rec.Code, capturada: rec.Header().Get(failedintent.HeaderIntentCaptured),
		llamadas: st.llamado, filas: st.filas,
	}
	m.archivos, m.bytes = d.enDisco(t)
	var detalle strings.Builder
	for _, f := range m.filas {
		_, _ = fmt.Fprintf(&detalle, " fila{status=%d usuario=%v blob=%v truncada=%v body_en_fila=%dB}",
			f.HTTPStatus, f.UsuarioID != nil, f.BodyBlobPath != "", f.BodyTruncated, len(f.Body))
	}
	t.Logf("MEDICION E-VIS-024 %s %s %s cuerpo=%d B auth=%v -> HTTP %d cabecera=%q Save=%d filas=%d archivos=%d bytes_en_disco=%d%s",
		modulo, ruta, formato, len(body), plantado != nil, m.code, m.capturada, m.llamadas,
		len(m.filas), m.archivos, m.bytes, detalle.String())
	return m
}

// Hoy (antes del cambio en failedintent) un 401 SÍ deja fila y, en multipart,
// el cuerpo entero en disco. Esta prueba fija ese estado; el cambio autorizado
// la volverá roja a propósito y se reescribe como "un 401 no deja nada".
func TestEVIS024_UnCuatrocientosUnoHoyDejaFilaYArchivo(t *testing.T) {
	t.Parallel()
	casos := []struct {
		modulo, ruta, formato string
		n                     int
	}{
		{"visitas", "/v2/visitas", "multipart", 15 << 20},
		{"cobranza", "/v2/cobranza/pagos", "multipart", 5 << 20},
		{"ventas", "/v2/ventas", "multipart", 5 << 20},
		{"cobranza", "/v2/cobranza/pagos", "json", 5 << 20},
		{"ventas", "/v2/ventas", "json", 5 << 20},
		{"visitas", "/v2/visitas", "json", 200 << 10},
	}
	for _, c := range casos {
		t.Run(c.modulo+" "+c.formato, func(t *testing.T) {
			t.Parallel()
			m := medirPreauth(t, c.modulo, c.ruta, c.formato, c.n, nil, http.StatusCreated)
			assert.Equal(t, http.StatusUnauthorized, m.code)
			require.Len(t, m.filas, 1, "hoy: el 401 deja una fila")
			assert.Nil(t, m.filas[0].UsuarioID, "sin usuario")
			assert.Empty(t, m.capturada, "sin X-Intent-Captured (la de afuera no confirma)")
			switch {
			case c.formato == "multipart" && c.n > 10<<20:
				// Decisión B (E-VIS-024): sin Authorization, POST /v2/visitas
				// tiene el límite raíz de la base (10 MiB): no queda archivo.
				assert.Equal(t, 0, m.archivos, "sin token no se suben más de 10 MiB")
			case c.formato == "multipart":
				assert.Equal(t, 1, m.archivos, "hoy: el cuerpo queda en disco")
				assert.Greater(t, m.bytes, int64(c.n), "hoy: entero")
			default:
				assert.Equal(t, 0, m.archivos, "JSON va en la fila, no en disco")
				assert.True(t, m.filas[0].BodyTruncated || len(m.filas[0].Body) > 0)
			}
		})
	}
}

// Controles positivos de la misma medición: autenticado y aceptado no deja
// nada (la captura borra su blob); autenticado y rechazado sí deja fila y
// archivo con usuario — el instrumento ve lo que hay que ver.
func TestEVIS024_ControlesDeLaMedicion(t *testing.T) {
	t.Parallel()
	cobrador := &auth.CurrentUser{ID: uuid.New(), FirebaseUID: "fb-uid-control", Email: "luis.hernandez@muebleriamsp.mx"}
	for _, modulo := range []struct{ nombre, ruta string }{
		{"visitas", "/v2/visitas"}, {"cobranza", "/v2/cobranza/pagos"}, {"ventas", "/v2/ventas"},
	} {
		t.Run(modulo.nombre+" autenticado 201", func(t *testing.T) {
			t.Parallel()
			m := medirPreauth(t, modulo.nombre, modulo.ruta, "multipart", 5<<20, cobrador, http.StatusCreated)
			assert.Equal(t, http.StatusCreated, m.code)
			assert.Empty(t, m.filas)
			assert.Equal(t, 0, m.archivos, "el blob del éxito se borra")
		})
		t.Run(modulo.nombre+" autenticado 422", func(t *testing.T) {
			t.Parallel()
			m := medirPreauth(t, modulo.nombre, modulo.ruta, "multipart", 5<<20, cobrador, http.StatusUnprocessableEntity)
			assert.Equal(t, http.StatusUnprocessableEntity, m.code)
			require.Len(t, m.filas, 1)
			assert.NotNil(t, m.filas[0].UsuarioID)
			assert.NotEmpty(t, m.capturada)
			assert.Equal(t, 1, m.archivos)
		})
	}
}
