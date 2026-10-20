//nolint:misspell // visitas vocabulary is Spanish per project convention.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfcm"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

func cfgAvisador(habilitado bool, ruta string) *config.Config {
	cfg := &config.Config{}
	cfg.Visitas.TareasFCMEnabled = habilitado
	cfg.Visitas.FCMCredentialsFile = ruta
	return cfg
}

// credencialSintetica writes a service-account JSON with a freshly generated
// key. It is NOT a real credential — no project exists behind it — and is
// only good for proving that a well-formed file builds the real avisador
// without touching the network.
func credencialSintetica(t *testing.T) string {
	t.Helper()
	llave, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(llave)
	require.NoError(t, err)
	cuerpo, err := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     "msp-prueba-sintetica",
		"private_key_id": "0000000000000000000000000000000000000000",
		"private_key":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email":   "sintetica@msp-prueba-sintetica.iam.gserviceaccount.com",
		"client_id":      "000000000000000000000",
		"token_uri":      "https://oauth2.googleapis.com/token",
	})
	require.NoError(t, err)
	ruta := filepath.Join(t.TempDir(), "fcm.json")
	require.NoError(t, os.WriteFile(ruta, cuerpo, 0o600))
	return ruta
}

// Spec §6.4 / Review Focus 5: apagado, sin ruta o con una credencial que no
// carga, el API arranca igual con el avisador nulo.
func TestWiring_SinCredencialArrancaConAvisadorNulo(t *testing.T) {
	t.Parallel()

	basura := filepath.Join(t.TempDir(), "basura.json")
	require.NoError(t, os.WriteFile(basura, []byte("no es json"), 0o600))

	casos := map[string]*config.Config{
		"apagado aunque haya ruta": cfgAvisador(false, credencialSintetica(t)),
		"encendido sin ruta":       cfgAvisador(true, ""),
		"ruta inexistente":         cfgAvisador(true, filepath.Join(t.TempDir(), "no-existe.json")),
		"archivo que no es json":   cfgAvisador(true, basura),
	}
	for nombre, cfg := range casos {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			var a visitasoutbound.AvisadorDeZona
			require.NotPanics(t, func() { a = provideVisitasAvisador(cfg) })
			assert.IsType(t, visitasoutbound.AvisadorNulo{}, a)
		})
	}
}

// Control positivo: con la bandera encendida y un archivo bien formado, el
// cableado sí construye el avisador real. Sin esto, la prueba de arriba
// pasaría también con un cableado que devuelve siempre el nulo.
func TestWiring_ConCredencialBienFormadaUsaElAvisadorReal(t *testing.T) {
	t.Parallel()

	a := provideVisitasAvisador(cfgAvisador(true, credencialSintetica(t)))

	assert.IsType(t, &visitasfcm.Avisador{}, a)
}
