//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// Juego compartido con msp-app-kt (E-APP-112): cómo llega la fecha de un pago
// por GET /v2/cobranza/sync/pagos/zona/{id} y qué lee de ella la agenda. El
// teléfono no ve MSP_PAGOS_RECIBIDOS: distingue el pago de oficina sin hora
// (DA-7) por el formato del sync, que es el que fijan estos casos. msp-app-kt
// guarda una copia byte a byte en core/common/src/test/resources/fecha-pago-sync/
// (scripts/casos-compromisos.sh copiar) y comprueba el MISMO VERSION.
const dirFechaPagoSync = "../../../../testdata/fecha-pago-sync"

const regenerarVersionFechaPagoSync = "cd testdata/fecha-pago-sync && ls *.json | LC_ALL=C sort | xargs cat | shasum -a 256 | cut -d' ' -f1 > VERSION"

var nombreCasoFechaPagoSync = regexp.MustCompile(`^[0-9]{3}-[a-z0-9-]+\.json$`)

type casoFechaPagoSync struct {
	Nombre        string `json:"nombre"`
	Origen        string `json:"origen"`         // "oficina" (sin MSP_PAGOS_RECIBIDOS) | "app"
	FirebirdFecha string `json:"firebird_fecha"` // MSP_PAGOS_VENTAS.FECHA, hora de pared del negocio
	Sync          struct {
		ID             string  `json:"id"`
		Fecha          string  `json:"fecha"`
		PagoRecibidoID *string `json:"pago_recibido_id"`
	} `json:"sync"`
	Esperado struct {
		Instante *string `json:"instante"`
		Fecha    string  `json:"fecha"`
	} `json:"esperado"`
}

func listarCasosFechaPagoSync(t *testing.T) []string {
	t.Helper()
	entradas, err := os.ReadDir(dirFechaPagoSync)
	require.NoError(t, err)
	var casos []string
	for _, e := range entradas {
		n := e.Name()
		if strings.HasPrefix(n, ".") || n == "VERSION" {
			continue
		}
		require.Regexp(t, nombreCasoFechaPagoSync, n, "archivo fuera de formato en %s", dirFechaPagoSync)
		casos = append(casos, n)
	}
	sort.Strings(casos)
	return casos
}

func leerCasoFechaPagoSync(t *testing.T, nombre string) casoFechaPagoSync {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dirFechaPagoSync, nombre))
	require.NoError(t, err)
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var c casoFechaPagoSync
	require.NoError(t, dec.Decode(&c), nombre)
	require.NotEmpty(t, c.Nombre, nombre)
	require.Contains(t, []string{"oficina", "app"}, c.Origen, nombre)
	return c
}

func TestFechaPagoSync_VersionCorrespondeAlHash_EAPP112(t *testing.T) {
	t.Parallel()
	casos := listarCasosFechaPagoSync(t)
	h := sha256.New()
	for _, n := range casos {
		b, err := os.ReadFile(filepath.Join(dirFechaPagoSync, n))
		require.NoError(t, err)
		_, _ = h.Write(b)
	}
	v, err := os.ReadFile(filepath.Join(dirFechaPagoSync, "VERSION"))
	require.NoError(t, err)
	assert.Equal(t, strings.TrimSuffix(string(v), "\n"), hex.EncodeToString(h.Sum(nil)),
		"VERSION no corresponde a los casos; regenera con: %s", regenerarVersionFechaPagoSync)
}

// Cada caso, contra la cadena real del servidor: MSP_PAGOS_VENTAS.FECHA se
// escanea con firebird.ScanUTCTime (ventfb/pagos_repo.go) y se serializa con
// .UTC().Format(time.RFC3339Nano) (cobranzahttp/dto_pagos.go); la agenda lo lee
// con pagoAplicadoDeFila. La prueba de forma de abajo amarra esas dos líneas.
func TestFechaPagoSync_CadaCaso_EAPP112(t *testing.T) {
	t.Parallel()
	loc := firebird.BusinessTZ()
	for _, n := range listarCasosFechaPagoSync(t) {
		c := leerCasoFechaPagoSync(t, n)
		t.Run(n, func(t *testing.T) {
			t.Parallel()
			escaneado, err := firebird.ScanUTCTime(c.FirebirdFecha)
			require.NoError(t, err)
			assert.Equal(t, c.Sync.Fecha, escaneado.UTC().Format(time.RFC3339Nano), "formato del sync")

			if c.Sync.PagoRecibidoID != nil {
				assert.Equal(t, "app", c.Origen, "pago_recibido_id solo existe con fila en MSP_PAGOS_RECIBIDOS")
			}
			var dia, capturado any = c.FirebirdFecha, nil
			if c.Origen == "app" {
				dia, capturado = nil, c.FirebirdFecha
			}
			p, err := pagoAplicadoDeFila(100, dia, capturado, loc)
			require.NoError(t, err)
			assert.Equal(t, c.Esperado.Fecha, p.Fecha.String(), "día civil")
			if c.Esperado.Instante == nil {
				assert.Nil(t, p.Instante, "el pago de oficina no tiene hora (DA-7)")
				return
			}
			require.NotNil(t, p.Instante)
			assert.Equal(t, *c.Esperado.Instante, p.Instante.UTC().Format(time.RFC3339Nano), "instante")
		})
	}
}

// El juego no puede ser verde por vacío: tiene que ejercitar las dos ramas y el
// día local distinto del día UTC.
func TestFechaPagoSync_CoberturaMinima_EAPP112(t *testing.T) {
	t.Parallel()
	var oficina, app, otroDiaUTC bool
	for _, n := range listarCasosFechaPagoSync(t) {
		c := leerCasoFechaPagoSync(t, n)
		oficina = oficina || c.Origen == "oficina"
		app = app || c.Origen == "app"
		otroDiaUTC = otroDiaUTC || !strings.HasPrefix(c.Sync.Fecha, c.Esperado.Fecha)
	}
	assert.True(t, oficina, "al menos un pago de oficina")
	assert.True(t, app, "al menos un pago de la app")
	assert.True(t, otroDiaUTC, "al menos un pago cuyo día UTC no es su día civil")
}

// formaDelSerializador son las líneas del servidor que producen el formato que
// los casos fijan. Si cambia una, cambia lo que recibe el teléfono: hay que
// rehacer los casos en los dos repos (E-APP-112).
var formaDelSerializador = map[string]*regexp.Regexp{
	"../../../cobranza/infra/cobranzahttp/dto_pagos.go": regexp.MustCompile(`Fecha:\s+p\.Fecha\(\)\.UTC\(\)\.Format\(time\.RFC3339Nano\),`),
	"../../../cobranza/infra/ventfb/pagos_repo.go":      regexp.MustCompile(`COALESCE\(p\.FECHA, CAST\(dc\.FECHA AS TIMESTAMP\)\)[\s\S]*fecha, err := firebird\.ScanUTCTime\(p\.fechaRaw\)`),
}

func TestFechaPagoSync_SerializadorEsElDeLosCasos_EAPP112(t *testing.T) {
	t.Parallel()
	for archivo, forma := range formaDelSerializador {
		b, err := os.ReadFile(archivo)
		require.NoError(t, err)
		assert.Regexp(t, forma, string(b), "%s cambió: rehaz testdata/fecha-pago-sync y su copia en msp-app-kt", archivo)
	}
	// Control positivo: la forma no casa con otro formato.
	assert.NotRegexp(t, formaDelSerializador["../../../cobranza/infra/cobranzahttp/dto_pagos.go"],
		"Fecha:          p.Fecha().In(loc).Format(time.RFC3339Nano),")
}
