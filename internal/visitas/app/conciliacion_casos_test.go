//nolint:misspell // vocabulario español por convención del proyecto.
package app_test

import (
	"bytes"
	"context"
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

	"github.com/abdimuy/msp-api/internal/visitas/app"
)

// Juego compartido con msp-app-kt (plan visitas P2, Tarea 18; E-APP-133;
// spec §4.6-2): la conciliación directa de la agenda, de punta a punta entre
// el formato en que el teléfono recibe sus datos y lo que el servidor lee de
// su base. Cada caso trae:
//
//   - "telefono": ventas, visitas (propias y de zona) y pagos con los campos
//     de Room (PaymentEntity, VisitEntity, SaleEntity), tal como los deja el sync;
//   - "servidor": lo que el repositorio de la agenda entrega (cuentas, visitas
//     de la bajada y pagos con Instante/Rechazado);
//   - "esperado": los items (venta, visita, estado) que el teléfono debe mandar,
//     los que el servidor deriva y las diferencias que la conciliación devuelve.
//
// Esta prueba amarra el lado del servidor: deriva y concilia con el servicio
// real. msp-app-kt amarra el del teléfono (AgendaLocal sobre Room) con la misma
// copia byte a byte (scripts/casos-compromisos.sh copiar; mismo VERSION).
//
// NO es una medición contra la base: las entradas "servidor" son lo que los
// repositorios devuelven según sus pruebas E2E, no una lectura de Firebird.
// Los casos con diferencia (003, 005, 006) son el control positivo: "cero
// diferencias" solo vale si el mismo arnés sabe encontrar una.
const dirConciliacionAgenda = "../../../testdata/conciliacion-agenda"

const regenerarVersionConciliacionAgenda = "cd testdata/conciliacion-agenda && ls *.json | LC_ALL=C sort | xargs cat | shasum -a 256 | cut -d' ' -f1 > VERSION"

var nombreCasoConciliacion = regexp.MustCompile(`^[0-9]{3}-[a-z0-9-]+\.json$`)

type itemConciliacionJSON struct {
	VentaID  int    `json:"venta_id"`
	VisitaID string `json:"visita_id"`
	Estado   string `json:"estado"`
}

type ladoConciliacionJSON struct {
	VisitaID string `json:"visita_id"`
	Estado   string `json:"estado"`
}

type diferenciaConciliacionJSON struct {
	VentaID  int                   `json:"venta_id"`
	Telefono *ladoConciliacionJSON `json:"telefono"`
	Servidor *ladoConciliacionJSON `json:"servidor"`
}

type casoConciliacion struct {
	Nombre         string          `json:"nombre"`
	Hoy            string          `json:"hoy"`
	ZonaID         int             `json:"zona_id"`
	LimiteConocido *string         `json:"limite_conocido"`
	Telefono       json.RawMessage `json:"telefono"`
	Servidor       struct {
		Cuentas []struct {
			VentaID   int `json:"venta_id"`
			ClienteID int `json:"cliente_id"`
		} `json:"cuentas"`
		Visitas []struct {
			ID         string    `json:"id"`
			ClienteID  int       `json:"cliente_id"`
			VentaID    *int      `json:"venta_id"`
			TipoVisita string    `json:"tipo_visita"`
			Instante   time.Time `json:"instante"`
			Promesa    *struct {
				VentaID       *int    `json:"venta_id"`
				Fecha         *string `json:"fecha"`
				MontoCentavos *int64  `json:"monto_centavos"`
			} `json:"promesa"`
			Cita *struct {
				Fecha *string `json:"fecha"`
				Hora  *string `json:"hora"`
			} `json:"cita"`
		} `json:"visitas"`
		Pagos []struct {
			VentaID   int        `json:"venta_id"`
			Instante  *time.Time `json:"instante"`
			Fecha     string     `json:"fecha"`
			Rechazado bool       `json:"rechazado"`
		} `json:"pagos"`
	} `json:"servidor"`
	Esperado struct {
		Telefono    []itemConciliacionJSON       `json:"telefono"`
		Servidor    []itemConciliacionJSON       `json:"servidor"`
		Diferencias []diferenciaConciliacionJSON `json:"diferencias"`
	} `json:"esperado"`
}

func listarCasosConciliacion(t *testing.T) []string {
	t.Helper()
	entradas, err := os.ReadDir(dirConciliacionAgenda)
	require.NoError(t, err)
	var casos []string
	for _, e := range entradas {
		n := e.Name()
		if strings.HasPrefix(n, ".") || n == "VERSION" {
			continue
		}
		require.Regexp(t, nombreCasoConciliacion, n, "archivo fuera de formato en %s", dirConciliacionAgenda)
		casos = append(casos, n)
	}
	sort.Strings(casos)
	return casos
}

func leerCasoConciliacion(t *testing.T, nombre string) casoConciliacion {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dirConciliacionAgenda, nombre))
	require.NoError(t, err)
	var c casoConciliacion
	require.NoError(t, json.Unmarshal(b, &c), nombre)
	require.NotEmpty(t, c.Nombre, nombre)
	require.Positive(t, c.ZonaID, nombre)
	return c
}

func TestConciliacionCasos_VersionCorrespondeAlHash_EAPP133(t *testing.T) {
	t.Parallel()
	h := sha256.New()
	for _, n := range listarCasosConciliacion(t) {
		b, err := os.ReadFile(filepath.Join(dirConciliacionAgenda, n))
		require.NoError(t, err)
		_, _ = h.Write(b)
	}
	v, err := os.ReadFile(filepath.Join(dirConciliacionAgenda, "VERSION"))
	require.NoError(t, err)
	assert.Equal(t, strings.TrimSuffix(string(v), "\n"), hex.EncodeToString(h.Sum(nil)),
		"VERSION no corresponde a los casos; regenera con: %s", regenerarVersionConciliacionAgenda)
}

func itemsDe(xs []itemConciliacionJSON) []app.ItemConciliacion {
	out := make([]app.ItemConciliacion, 0, len(xs))
	for _, x := range xs {
		out = append(out, app.ItemConciliacion{VentaID: x.VentaID, VisitaID: x.VisitaID, Estado: x.Estado})
	}
	return out
}

// Cada caso, por el camino completo del servidor: lo que el repositorio entrega
// → agenda derivada (visitas → cuentas → pagos → DerivarCompromisos) → items;
// y la conciliación de los items del teléfono contra ella.
func TestConciliacionCasos_ServidorDerivaYConcilia_EAPP133(t *testing.T) {
	t.Parallel()
	con, sin := 0, 0
	for _, n := range listarCasosConciliacion(t) {
		c := leerCasoConciliacion(t, n)
		t.Run(n, func(t *testing.T) {
			t.Parallel()
			raw, err := json.Marshal(map[string]any{
				"nombre": c.Nombre, "hoy": c.Hoy, "zona": "America/Mexico_City",
				"cuentas": c.Servidor.Cuentas, "visitas": c.Servidor.Visitas, "pagos": c.Servidor.Pagos,
			})
			require.NoError(t, err)
			var caso casoAgenda
			require.NoError(t, json.NewDecoder(bytes.NewReader(raw)).Decode(&caso))
			f := entradaDeCaso(t, caso)
			svc := nuevoServicioAgenda(t, f, time.Date(2026, 10, 16, 18, 0, 0, 0, time.UTC), nil)

			agenda, err := svc.AgendaDeZona(context.Background(), c.ZonaID, c.Hoy)
			require.NoError(t, err)
			derivado := make([]itemConciliacionJSON, 0, len(agenda))
			for _, it := range agenda {
				derivado = append(derivado, itemConciliacionJSON{VentaID: it.VentaID, VisitaID: it.VisitaID, Estado: string(it.Estado)})
			}
			assert.Equal(t, c.Esperado.Servidor, derivado, "lo que el servidor deriva")

			difs, err := svc.ConciliarAgenda(context.Background(), c.ZonaID, c.Hoy, itemsDe(c.Esperado.Telefono))
			require.NoError(t, err)
			obtenidas := make([]diferenciaConciliacionJSON, 0, len(difs))
			for _, d := range difs {
				o := diferenciaConciliacionJSON{VentaID: d.VentaID}
				if d.Telefono != nil {
					o.Telefono = &ladoConciliacionJSON{VisitaID: d.Telefono.VisitaID, Estado: d.Telefono.Estado}
				}
				if d.Servidor != nil {
					o.Servidor = &ladoConciliacionJSON{VisitaID: d.Servidor.VisitaID, Estado: d.Servidor.Estado}
				}
				obtenidas = append(obtenidas, o)
			}
			expected := c.Esperado.Diferencias
			if expected == nil {
				expected = []diferenciaConciliacionJSON{}
			}
			assert.Equal(t, expected, obtenidas, "diferencias de la conciliación")
			if len(expected) > 0 {
				assert.NotNil(t, c.LimiteConocido, "toda diferencia esperada declara su límite conocido")
			} else {
				assert.Nil(t, c.LimiteConocido, "un caso sin diferencias no declara límite")
			}
		})
		if len(c.Esperado.Diferencias) > 0 {
			con++
		} else {
			sin++
		}
	}
	// El juego no puede ser verde por vacío: tiene que saber encontrar una
	// diferencia (control positivo) y también dar cero.
	assert.GreaterOrEqual(t, con, 3, "control positivo: casos con diferencia")
	assert.GreaterOrEqual(t, sin, 5, "casos con cero diferencias")
}
