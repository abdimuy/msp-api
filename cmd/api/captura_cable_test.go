//nolint:misspell // vocabulario de visitas en español por convención del proyecto.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/failedintent"
)

// E-VIS-024 en cable real (portado de TestRevisorCable, de la revisión
// independiente): un servidor HTTP de verdad con la cadena de visitas, y un
// cliente TCP que declara un Content-Length mayor que lo que manda. Medio
// cierre o un cliente colgado hasta el ReadTimeout del servidor: antes del
// arreglo de failedintent el cliente RECIBÍA X-Intent-Captured sobre un blob
// corto marcado entero. Ahora la fila queda truncada, con lo que llegó, y la
// respuesta sale sin cabecera.

func servidorDeVisitas(t *testing.T, st *cadenaStore, blob failedintent.BlobStorage, readTimeout time.Duration) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob}))
	srv.Config.ReadTimeout = readTimeout
	srv.Config.WriteTimeout = time.Minute
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String()
}

// enviarCrudo manda las cabeceras con el largo declarado y luego mandar bytes
// del cuerpo. modo: "medio-cierre" cierra la escritura; "colgado" no hace nada
// más (espera al ReadTimeout); "completo" manda todo. Devuelve las cabeceras
// de la respuesta.
func enviarCrudo(t *testing.T, addr string, declarado int, cuerpo []byte, mandar int, modo string) string {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	_, err = fmt.Fprintf(c, "POST /v2/visitas HTTP/1.1\r\nHost: msp\r\nContent-Type: multipart/form-data; boundary=%s\r\n"+
		"Content-Length: %d\r\nIdempotency-Key: %s\r\nAuthorization: %s\r\nConnection: close\r\n\r\n",
		boundaryFijo, declarado, uuid.NewString(), tokenDePrueba)
	require.NoError(t, err)
	escrito := make(chan struct{})
	go func() {
		defer close(escrito)
		_, _ = c.Write(cuerpo[:mandar])
	}()
	if modo == "medio-cierre" {
		// Sincronización determinista, no un Sleep: el FIN sólo sale cuando
		// Write devolvió, o sea cuando todos los bytes ya están en el socket.
		// Con un Sleep fijo, bajo carga el cierre podía adelantarse a la
		// escritura y el servidor veía menos bytes que los mandados.
		select {
		case <-escrito:
		case <-time.After(30 * time.Second):
			t.Fatal("la escritura del cuerpo no terminó en 30 s")
		}
		tcp, ok := c.(*net.TCPConn)
		require.True(t, ok)
		require.NoError(t, tcp.CloseWrite())
	}
	require.NoError(t, c.SetReadDeadline(time.Now().Add(30*time.Second)))
	resp, _ := io.ReadAll(c)
	s := string(resp)
	if i := strings.Index(s, "\r\n\r\n"); i > 0 {
		s = s[:i]
	}
	return s
}

func cabeceraCapturada(respuesta string) string {
	for _, l := range strings.Split(respuesta, "\r\n") {
		if nombre, valor, ok := strings.Cut(l, ":"); ok && strings.EqualFold(nombre, failedintent.HeaderIntentCaptured) {
			return strings.TrimSpace(valor)
		}
	}
	return ""
}

func TestEVIS024_CableRealCuerpoIncompletoNoSeConfirma(t *testing.T) {
	t.Parallel()
	cuerpo, _, _ := multipartDeTamano(t, uuid.NewString(), uuid.NewString(), 11<<20)
	parcial := 10<<20 + 512<<10

	for _, c := range []struct {
		nombre      string
		mandar      int
		modo        string
		readTimeout time.Duration
		completo    bool
	}{
		{"medio cierre a media subida", parcial, "medio-cierre", 30 * time.Second, false},
		{"cliente colgado hasta el ReadTimeout", parcial, "colgado", 2 * time.Second, false},
		{"control: cuerpo completo", len(cuerpo), "completo", 30 * time.Second, true},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			st := &cadenaStore{}
			blob := blobReal(t)
			addr := servidorDeVisitas(t, st, blob, c.readTimeout)
			resp := enviarCrudo(t, addr, len(cuerpo), cuerpo, c.mandar, c.modo)
			require.Eventually(t, func() bool { return st.n() == 1 }, 5*time.Second, 50*time.Millisecond)
			fila := st.filas[0]
			guardado := leerBlob(t, blob, fila.BodyBlobPath)
			capturada := cabeceraCapturada(resp)
			t.Logf("MEDICION E-VIS-024 cable %s: declarado=%d mandado=%d -> %q cabecera=%q blob=%d B truncada=%v",
				c.nombre, len(cuerpo), c.mandar, strings.SplitN(resp, "\r\n", 2)[0], capturada, len(guardado), fila.BodyTruncated)
			assert.Contains(t, resp, "413")
			if c.completo {
				assert.False(t, fila.BodyTruncated)
				assert.Len(t, guardado, len(cuerpo))
				assert.Equal(t, fila.ID.String(), capturada, "control: completo y confirmado")
			} else {
				assert.True(t, fila.BodyTruncated, "la fila dice que está incompleta")
				assert.Len(t, guardado, c.mandar, "se conserva lo que llegó")
				assert.Empty(t, capturada, "el cliente no recibe X-Intent-Captured")
			}
		})
	}
}
