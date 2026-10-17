//nolint:misspell,paralleltest // medición local contra la base de desarrollo; vocabulario español.
package desempenohttp_test

// E-INF-023 (spec §8.4): tamaño de la respuesta del tablero, serializada tal
// como sale por HTTP, con y sin la flota entera en semana vencida. Sólo lee.
// Corre con MEDIR_TABLERO=1 y la base de desarrollo en el entorno;
// MEDIR_TODOS_VIEJOS=1 pone a todos con la semana de hace 338 días.

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	desempenoclients "github.com/abdimuy/msp-api/internal/desempeno/infra/clients"
	"github.com/abdimuy/msp-api/internal/desempeno/infra/desempenofb"
	"github.com/abdimuy/msp-api/internal/desempeno/infra/desempenohttp"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	rutasapp "github.com/abdimuy/msp-api/internal/rutas/app"
	"github.com/abdimuy/msp-api/internal/rutas/infra/rutasfb"
)

func TestMedirTableroTamano_E_INF_023(t *testing.T) {
	if os.Getenv("MEDIR_TABLERO") == "" {
		t.Skip("MEDIR_TABLERO no definido")
	}
	if os.Getenv("FB_DATABASE") == "" {
		t.Skip("FB_DATABASE no definido")
	}
	pool := fbtestutil.NewTestFirebirdPool(t)
	us := usuariosMedP2(t, pool)
	if os.Getenv("MEDIR_TODOS_VIEJOS") != "" {
		for i := range us {
			us[i].FechaInicio = medAhoraP2.Add(-338 * 24 * time.Hour)
		}
	}
	rutasSvc := rutasapp.NewService(rutasfb.NewRutasRepo(pool), rutasfb.NewCobranzaRepo(pool), calendarioMed{us: us})
	svc := desempenoapp.NewService(desempenoclients.NewRutasUsuariosClient(rutasSvc),
		desempenofb.NewActividadesRepo(pool), desempenofb.NewCuentasRepo(pool), reloj{medAhoraP2}, firebird.BusinessTZ())
	cu := auth.CurrentUser{
		ID: uuid.New(), FirebaseUID: "fb-medicion", Email: "medicion@muebleriamsp.mx", Nombre: "Medición",
		Permisos: []string{string(auth.PermDesempenoVer)},
	}
	r := chi.NewRouter()
	r.Use(planter(cu))
	r.Route("/v2", func(r chi.Router) { desempenohttp.MountRouter(r, svc) })
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	for _, contrato := range []string{"", "&contrato=2.2"} {
		for _, periodo := range []string{"hoy", "semana"} {
			t0 := time.Now()
			resp, err := http.Get(srv.URL + "/v2/desempeno/usuarios?periodo=" + periodo + contrato) //nolint:noctx,gosec // medición local.
			require.NoError(t, err)
			cuerpo, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode, "%s", cuerpo)
			etiqueta := contrato
			if etiqueta == "" {
				etiqueta = "(v2.1)"
			}
			t.Logf("tablero %s %s: %v, %d bytes", periodo, etiqueta, time.Since(t0).Round(time.Millisecond), len(cuerpo))
		}
	}
}
