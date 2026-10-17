//nolint:misspell // vocabulario en español (visita, cobrador) por convención del proyecto.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/auth/infra/authhttp"
	"github.com/abdimuy/msp-api/internal/auth/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/platform/httptesting"
)

// E-VIS-024: los caminos por los que la captura de hoy deja una fila con el
// cuerpo incompleto y AUN ASÍ emite X-Intent-Captured, más el 403 de un
// cobrador dado de baja (instancia de afuera). Portado de la verificación
// independiente (TestVerifQ2, TestVerif403Inactivo) con aserciones que fijan
// el estado de hoy: el PR de failedintent las vuelve rojas a propósito.

var rutasCapturadas = map[string]string{
	"cobranza": "/v2/cobranza/pagos", "ventas": "/v2/ventas", "visitas": "/v2/visitas",
}

type blobQueFalla struct{}

func (blobQueFalla) Save(_ context.Context, _ uuid.UUID, body io.Reader, _ int64) (string, error) {
	_, _ = io.Copy(io.Discard, body)
	return "", errors.New("disco lleno")
}

func (blobQueFalla) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("sin blob")
}
func (blobQueFalla) Delete(context.Context, string) error { return nil }

// cadenaCaminos arma la cadena de un módulo como provideRootHandler, con authn
// y el handler del módulo a elección.
func cadenaCaminos(
	modulo string, st *cadenaStore, blob failedintent.BlobStorage,
	authn *authhttp.AuthnMiddleware, plantado *auth.CurrentUser, handler http.HandlerFunc,
) http.Handler {
	cfg := &config.Config{}
	cfg.HTTP.MaxBodySizeMB = maxBodyMBPorOmision
	cfg.FailedIntent.MaxMultipartBytes = 52428800 // envDefault (config.go:191)
	capturas := provideFailedIntentCapturas(st, blob, nil, cfg)
	topes := topesDeVisitas(cfg, capturas.Visitas)

	r := chi.NewRouter()
	r.Use(limiteDeCuerpoRaiz(cfg, topes))
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			if plantado != nil {
				r.Use(txInjectorFor(context.Background(), plantado))
			}
			var p capturePair
			switch modulo {
			case "cobranza":
				p = captureAroundAuth(capturas.Cobranza)
			case "ventas":
				p = captureAroundAuth(capturas.Ventas)
			case "visitas":
				p = captureAroundAuth(capturas.Visitas)
				r.Use(topes.fueraDeLaCaptura())
			}
			r.Use(p.OutsideAuth, authn.Handler, p.InsideAuth)
			r.Post(rutasCapturadas[modulo][len("/v2"):], handler)
		})
	})
	return r
}

func handlerQueRechaza(code int, leer bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if leer {
			_, _ = io.Copy(io.Discard, r.Body)
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"code":"handler_falso"}`))
	}
}

type resultadoCamino struct {
	code      int
	capturada string
	fila      *failedintent.Intent
	archivos  int
	bytes     int64
}

func correrCamino(t *testing.T, h http.Handler, ruta, ct string, body []byte, bearer bool) resultadoCamino {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, ruta, bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	if bearer {
		req.Header.Set("Authorization", tokenDePrueba)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return resultadoCamino{code: rec.Code, capturada: rec.Header().Get(failedintent.HeaderIntentCaptured)}
}

func (r *resultadoCamino) leer(t *testing.T, st *cadenaStore, d *disco) {
	t.Helper()
	if len(st.filas) > 0 {
		r.fila = &st.filas[0]
	}
	if d != nil {
		r.archivos, r.bytes = d.enDisco(t)
	}
}

// E-VIS-024: la cabecera es custodia COMPLETA. Un rechazo que no leyó el
// cuerpo deja el cuerpo entero (la captura lo lee) y se confirma; un cuerpo
// cortado o un blob que no se guardó deja la fila truncada y sin cabecera.
// Antes del arreglo los seis caminos salían con cabecera.
func TestEVIS024_LaCabeceraSoloSaleConLaFilaCompleta(t *testing.T) {
	t.Parallel()
	cobrador := &auth.CurrentUser{
		ID: uuid.New(), FirebaseUID: "fb-uid-camino", Email: "rosa.martinez@muebleriamsp.mx",
		Permisos: []string{string(auth.PermCobranzaVerPagos)},
	}
	authn := authhttp.NewAuthnMiddleware(nil, nil, nil)

	for _, c := range []struct {
		nombre, modulo string
		n              int
		leer, falla    bool
		code           int
		enDisco        int64 // -1 = el cuerpo entero; 0 con falla = sin archivo
		truncada       bool
	}{
		{"pagos 11 MiB cortado por el limite raiz", "cobranza", 11 << 20, true, false, http.StatusUnprocessableEntity, 10 << 20, true},
		{"ventas 11 MiB cortado por el limite raiz", "ventas", 11 << 20, true, false, http.StatusUnprocessableEntity, 10 << 20, true},
		{"pagos 1 MiB, 403 de permisos sin leer", "cobranza", 1 << 20, false, false, http.StatusForbidden, -1, false},
		{"ventas 1 MiB, 403 de permisos sin leer", "ventas", 1 << 20, false, false, http.StatusForbidden, -1, false},
		{"visitas 1 MiB, 403 de permisos sin leer", "visitas", 1 << 20, false, false, http.StatusForbidden, -1, false},
		{"pagos 1 MiB, Blob.Save falla", "cobranza", 1 << 20, true, true, http.StatusUnprocessableEntity, 0, true},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			st := &cadenaStore{}
			d := nuevoDisco(t)
			var blob failedintent.BlobStorage = d.blobs
			if c.falla {
				blob = blobQueFalla{}
			}
			h := cadenaCaminos(c.modulo, st, blob, authn, cobrador, handlerQueRechaza(c.code, c.leer))
			body, ct := multipartDe(t, c.n)
			res := correrCamino(t, h, rutasCapturadas[c.modulo], ct, body, true)
			res.leer(t, st, &d)
			require.NotNil(t, res.fila)
			t.Logf("MEDICION E-VIS-024 %s: enviado=%d B -> HTTP %d cabecera=%q truncada=%v blob=%v archivos=%d bytes_en_disco=%d",
				c.nombre, len(body), res.code, res.capturada, res.fila.BodyTruncated, res.fila.BodyBlobPath != "",
				res.archivos, res.bytes)
			assert.Equal(t, c.code, res.code)
			assert.Equal(t, c.truncada, res.fila.BodyTruncated)
			esperado := c.enDisco
			if esperado < 0 {
				esperado = int64(len(body))
			}
			assert.Equal(t, esperado, res.bytes, "lo que quedó en disco")
			if c.truncada {
				assert.Empty(t, res.capturada, "fila incompleta: sin X-Intent-Captured")
			} else {
				assert.Equal(t, res.fila.ID.String(), res.capturada, "fila completa: con X-Intent-Captured")
			}
		})
	}
}

// Hoy: el 403 user_inactive (instancia de afuera) deja fila sin usuario y el
// cuerpo entero, y NUNCA lleva cabecera (confirmationFor no confirma en la
// instancia de afuera, failedintent.go:732-740).
func TestEVIS024_CobradorDadoDeBajaDejaFilaYCuerpoSinCabecera(t *testing.T) {
	t.Parallel()
	for _, modulo := range []string{"visitas", "cobranza", "ventas"} {
		for _, multi := range []bool{true, false} {
			t.Run(modulo+map[bool]string{true: " multipart", false: " json"}[multi], func(t *testing.T) {
				t.Parallel()
				st := &cadenaStore{}
				d := nuevoDisco(t)
				repo := httptesting.NewFakeUsuarioRepo()
				repo.AddUsuario(httptesting.AddUsuarioParams{
					FirebaseUID: "uid-de-baja", Email: "ernesto.vazquez@muebleriamsp.mx",
					Nombre: "Ernesto Vázquez Luna", Activo: false,
				})
				authn := authhttp.NewAuthnMiddleware(httptesting.NewFakeFirebase("uid-de-baja"), repo, nil)
				h := cadenaCaminos(modulo, st, d.blobs, authn, nil, func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusCreated)
				})
				body := append(bytes.Repeat([]byte(" "), 200<<10), []byte(`{"id":"x"}`)...)
				ct := "application/json"
				if multi {
					body, ct = multipartDe(t, 5<<20)
				}
				res := correrCamino(t, h, rutasCapturadas[modulo], ct, body, true)
				res.leer(t, st, &d)
				require.NotNil(t, res.fila)
				t.Logf("MEDICION E-VIS-024 403 de baja %s multipart=%v: enviado=%d B -> HTTP %d usuario=%v en_fila=%d B archivos=%d bytes_en_disco=%d cabecera=%q",
					modulo, multi, len(body), res.code, res.fila.UsuarioID != nil, len(res.fila.Body),
					res.archivos, res.bytes, res.capturada)
				assert.Equal(t, http.StatusForbidden, res.code)
				assert.Nil(t, res.fila.UsuarioID)
				assert.Empty(t, res.capturada, "la instancia de afuera nunca confirma")
				if multi {
					assert.Equal(t, 1, res.archivos)
					assert.Equal(t, int64(len(body)), res.bytes, "cuerpo entero en disco")
				} else {
					assert.Equal(t, 0, res.archivos)
					assert.Len(t, res.fila.Body, len(body), "cuerpo entero en la fila")
				}
			})
		}
	}
}

// Máximo de lo que un 401 deja en disco, por ruta y por cabecera
// Authorization (decisión B del dueño, 2026-10-17): POST /v2/visitas solo sube
// a 20 MiB con una cabecera "Bearer <algo>" con la forma que authn lee
// (traeBearer); sin ella, como antes de E-VIS-020, el límite raíz es 10 MiB.
// Con Content-Length exacto en el límite queda entero; un byte más sin
// Content-Length y la lectura falla: no queda archivo. Límite conocido hasta
// (c): un token basura ("Bearer x") todavía sube 20 MiB y su 401 los guarda.
func TestEVIS024_MaximoEnDiscoDeUnCuatrocientosUnoPorRuta(t *testing.T) {
	t.Parallel()
	basura := httptesting.NewFakeFirebase("nadie")
	// Como el cliente real (firebase/real.go classifyVerifyError): un token que
	// Firebase rechaza es un 401 firebase_token_invalid.
	basura.Verify = func(string) (*outbound.FirebaseToken, error) {
		return nil, apperror.NewUnauthorized("firebase_token_invalid", "token inválido")
	}
	for _, c := range []struct {
		modulo, authorization string
		limite                int
	}{
		{"visitas", "", 10 << 20},
		{"visitas", "Bearer token-basura", 20 << 20},
		{"visitas", "Bearer ", 10 << 20},
		{"visitas", "Bearer    ", 10 << 20},
		{"visitas", "Basic dXN1YXJpbzpjbGF2ZQ==", 10 << 20},
		{"visitas", "bearer token-basura", 10 << 20},
		{"visitas", "BEARER token-basura", 10 << 20},
		{"cobranza", "", 10 << 20},
		{"cobranza", "Bearer token-basura", 10 << 20},
		{"ventas", "", 10 << 20},
	} {
		for _, sinLargo := range []bool{false, true} {
			total := c.limite
			if sinLargo {
				total = c.limite + 1 // un byte sobre el límite raíz
			}
			nombre := fmt.Sprintf("%s auth=%q %s", c.modulo, c.authorization,
				map[bool]string{false: "exacto con largo", true: "mas sin largo"}[sinLargo])
			t.Run(nombre, func(t *testing.T) {
				t.Parallel()
				st := &cadenaStore{}
				d := nuevoDisco(t)
				h := cadenaCaminos(c.modulo, st, d.blobs, authhttp.NewAuthnMiddleware(basura, nil, nil), nil,
					func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })
				body, ct, _ := multipartDeTamano(t, uuid.NewString(), uuid.NewString(), total)
				var lector io.Reader = bytes.NewReader(body)
				if sinLargo {
					lector = io.MultiReader(lector)
				}
				req := httptest.NewRequest(http.MethodPost, rutasCapturadas[c.modulo], lector)
				req.Header.Set("Content-Type", ct)
				if c.authorization != "" {
					req.Header.Set("Authorization", c.authorization)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				archivos, enDisco := d.enDisco(t)
				t.Logf("MEDICION E-VIS-024 maximo 401 %s: enviado=%d B -> HTTP %d filas=%d archivos=%d bytes_en_disco=%d cabecera=%q",
					nombre, len(body), rec.Code, st.n(), archivos, enDisco, rec.Header().Get(failedintent.HeaderIntentCaptured))
				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Equal(t, 1, st.n(), "hasta (c): el 401 deja fila")
				assert.Empty(t, rec.Header().Get(failedintent.HeaderIntentCaptured), "un 401 nunca se confirma")
				if sinLargo {
					assert.Equal(t, int64(0), enDisco, "un byte más: la lectura falla y no queda archivo")
				} else {
					assert.Equal(t, int64(len(body)), enDisco, "hasta el límite, entero en disco")
				}
			})
		}
	}
}

// Decisión B: 15 MiB a POST /v2/visitas sin Authorization no deja 15 MiB en
// disco (como en la base, el límite raíz es 10 MiB) y nunca lleva cabecera.
// Control: autenticado, los mismos 15 MiB dan 413 con la fila completa.
func TestEVIS024_VisitaAnonimaDeQuinceMiBNoQuedaEnDisco(t *testing.T) {
	t.Parallel()
	body, ct, _ := multipartDeTamano(t, uuid.NewString(), uuid.NewString(), 15<<20)

	t.Run("sin Authorization", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		d := nuevoDisco(t)
		h := cadenaCaminos("visitas", st, d.blobs, authhttp.NewAuthnMiddleware(nil, nil, nil), nil,
			func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) })
		res := correrCamino(t, h, rutasCapturadas["visitas"], ct, body, false)
		res.leer(t, st, &d)
		t.Logf("MEDICION E-VIS-024 visita anónima 15 MiB: -> HTTP %d filas=%d archivos=%d bytes_en_disco=%d cabecera=%q",
			res.code, st.n(), res.archivos, res.bytes, res.capturada)
		assert.Equal(t, http.StatusUnauthorized, res.code)
		assert.Less(t, res.bytes, int64(len(body)), "no quedan los 15 MiB")
		assert.LessOrEqual(t, res.bytes, int64(10<<20), "a lo más el límite de la base")
		assert.Empty(t, res.capturada)
		if res.fila != nil {
			assert.True(t, res.fila.BodyTruncated || res.fila.BodyBlobPath == "", "la fila no se presenta entera")
		}
	})
	t.Run("control: autenticado da 413 con la fila completa", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		blob := blobReal(t)
		id := uuid.NewString()
		got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob}), id, ct, body, "")
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
		require.Equal(t, 1, st.n())
		assert.False(t, st.filas[0].BodyTruncated)
		assert.Equal(t, body, leerBlob(t, blob, st.filas[0].BodyBlobPath))
		assert.Equal(t, st.filas[0].ID.String(), got.capturada)
	})
}

// E-VIS-024, decisión C del dueño: el 403 user_inactive se sigue capturando,
// pero bajo "fila completa o sin cabecera". Con el cuerpo completo la fila
// queda completa; con el cuerpo cortado (sin Content-Length y más allá del
// límite raíz) la fila queda truncada, con lo que llegó, y sin cabecera.
// Antes del arreglo el corte dejaba la fila SIN archivo.
func TestEVIS024_CobradorDadoDeBajaConCuerpoCortado(t *testing.T) {
	t.Parallel()
	for _, modulo := range []string{"visitas", "cobranza", "ventas"} {
		for _, cortado := range []bool{false, true} {
			t.Run(modulo+map[bool]string{false: " completo", true: " cortado"}[cortado], func(t *testing.T) {
				t.Parallel()
				st := &cadenaStore{}
				d := nuevoDisco(t)
				repo := httptesting.NewFakeUsuarioRepo()
				repo.AddUsuario(httptesting.AddUsuarioParams{
					FirebaseUID: "uid-de-baja", Email: "ernesto.vazquez@muebleriamsp.mx",
					Nombre: "Ernesto Vázquez Luna", Activo: false,
				})
				authn := authhttp.NewAuthnMiddleware(httptesting.NewFakeFirebase("uid-de-baja"), repo, nil)
				h := cadenaCaminos(modulo, st, d.blobs, authn, nil, func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusCreated)
				})
				limite := 10 << 20
				if modulo == "visitas" {
					limite = 20 << 20
				}
				total := 5 << 20
				if cortado {
					total = limite + 1024
				}
				body, ct, _ := multipartDeTamano(t, uuid.NewString(), uuid.NewString(), total)
				var lector io.Reader = bytes.NewReader(body)
				if cortado {
					lector = io.MultiReader(lector) // sin Content-Length: el límite raíz corta
				}
				req := httptest.NewRequest(http.MethodPost, rutasCapturadas[modulo], lector)
				req.Header.Set("Content-Type", ct)
				req.Header.Set("Authorization", tokenDePrueba)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				archivos, enDisco := d.enDisco(t)
				require.Equal(t, 1, st.n())
				fila := st.filas[0]
				t.Logf("MEDICION E-VIS-024 403 de baja %s cortado=%v: enviado=%d B -> HTTP %d truncada=%v blob=%v archivos=%d bytes_en_disco=%d cabecera=%q",
					modulo, cortado, len(body), rec.Code, fila.BodyTruncated, fila.BodyBlobPath != "", archivos, enDisco,
					rec.Header().Get(failedintent.HeaderIntentCaptured))
				assert.Equal(t, http.StatusForbidden, rec.Code)
				assert.Empty(t, rec.Header().Get(failedintent.HeaderIntentCaptured), "nunca con cabecera")
				if cortado {
					assert.True(t, fila.BodyTruncated, "cortado: truncada")
					assert.Equal(t, int64(limite), enDisco, "cortado: se conserva lo que llegó")
				} else {
					assert.False(t, fila.BodyTruncated)
					assert.Equal(t, int64(len(body)), enDisco, "completo: entero en disco")
				}
			})
		}
	}
}
