//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitasfcm_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfcm"
)

// sinProyectoDelEntorno borra las variables de las que el SDK de Firebase
// toma el proyecto cuando la credencial no lo trae, para que la prueba dependa
// solo de la credencial que se le pasa.
func sinProyectoDelEntorno(t *testing.T) {
	t.Helper()
	t.Setenv("FIREBASE_CONFIG", "")
	t.Setenv("GOOGLE_CLOUD_PROJECT", "")
	t.Setenv("GCLOUD_PROJECT", "")
}

// credencialDeServicio escribe una cuenta de servicio con forma válida (llave
// RSA real, proyecto ficticio) en un directorio temporal. No sale a la red:
// construir el cliente de FCM no llama a Google.
func credencialDeServicio(t *testing.T, proyecto string) string {
	t.Helper()
	llave, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(llave)
	require.NoError(t, err)
	cuenta := map[string]string{
		"type":           "service_account",
		"project_id":     proyecto,
		"private_key_id": "0123456789abcdef",
		"private_key":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email":   "avisos@" + proyecto + ".iam.gserviceaccount.com",
		"client_id":      "100000000000000000001",
		"token_uri":      "https://oauth2.googleapis.com/token",
	}
	crudo, err := json.Marshal(cuenta)
	require.NoError(t, err)
	ruta := filepath.Join(t.TempDir(), "fcm.json")
	require.NoError(t, os.WriteFile(ruta, crudo, 0o600))
	return ruta
}

// El arranque cae a AvisadorNulo ante CUALQUIER error de NuevoDesdeCredencial
// (cmd/api/visitas_wiring.go): cada camino de falla tiene que devolver error y
// ningún avisador, nunca un avisador a medias que truene al primer envío.
//
//nolint:paralleltest // t.Setenv: no puede correr en paralelo.
func TestNuevoDesdeCredencial_CadaFallaEsErrorSinAvisador(t *testing.T) {
	sinProyectoDelEntorno(t)
	ctx := context.Background()

	t.Run("ruta vacía", func(t *testing.T) {
		a, err := visitasfcm.NuevoDesdeCredencial(ctx, "", logDescartado())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ruta de credencial vacía")
		assert.Nil(t, a)
	})

	t.Run("credencial sin proyecto", func(t *testing.T) {
		// El archivo no existe: el SDK no puede sacar de él el proyecto, y el
		// cliente de FCM sin proyecto no se construye.
		a, err := visitasfcm.NuevoDesdeCredencial(ctx, filepath.Join(t.TempDir(), "no-existe.json"), logDescartado())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "visitasfcm: messaging client")
		assert.Nil(t, a)
	})

	t.Run("configuración de firebase ilegible", func(t *testing.T) {
		t.Setenv("FIREBASE_CONFIG", "{no es json")
		a, err := visitasfcm.NuevoDesdeCredencial(ctx, credencialDeServicio(t, "msp-prueba-avisos"), logDescartado())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "visitasfcm: firebase app")
		assert.Nil(t, a)
	})
}

// Con una cuenta de servicio bien formada, el avisador sale listo y con los
// contadores en cero: el proyecto lo toma de la credencial misma, sin
// variables de entorno.
//
//nolint:paralleltest // t.Setenv: no puede correr en paralelo.
func TestNuevoDesdeCredencial_CuentaDeServicioValidaDaAvisador(t *testing.T) {
	sinProyectoDelEntorno(t)

	a, err := visitasfcm.NuevoDesdeCredencial(context.Background(), credencialDeServicio(t, "msp-prueba-avisos"), nil)

	require.NoError(t, err)
	require.NotNil(t, a)
	assert.Equal(t, int64(0), a.Enviados())
	assert.Equal(t, int64(0), a.Errores())
}

// New sin logger usa el de omisión: el envío fallido igual se cuenta y se
// devuelve, sin pánico por el logger nulo.
func TestNew_SinLoggerUsaElDeOmision(t *testing.T) {
	t.Parallel()

	causa := errors.New("fcm caído")
	a := visitasfcm.New(&enviadorFalso{err: causa}, nil)

	require.ErrorIs(t, a.AvisarSync(context.Background(), 3), causa)
	assert.Equal(t, int64(1), a.Errores())
}
