//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// goldenByIDsConDetalle es la respuesta de GET /visitas/by-ids?detalle=1
// grabada con la implementación de DOS CONSULTAS POR ID (commit 10e56d6),
// antes de pasarla a lotes (E-VIS-050). La de lotes tiene que dar los mismos
// bytes. Regrabar solo si el cambio es deliberado: GOLDEN_UPDATE=1.
const goldenByIDsConDetalle = "testdata/by-ids-con-detalle.golden.json"

// TestHTTP_ByIDs_ConDetalleIgualALaDeUnaConsultaPorID_EVIS050 arma un caso
// con todas las variantes —promesa completa, promesa sin venta ni monto, cita
// con y sin hora, sin bloques, con fotos (una sin archivo en disco, que no se
// lista), ids desconocidos y repetidos— y compara bytes con el golden.
func TestHTTP_ByIDs_ConDetalleIgualALaDeUnaConsultaPorID_EVIS050(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	ctx := context.Background()
	p := func(s string) *string { return &s }
	i := func(v int) *int { return &v }
	m := func(v int64) *int64 { return &v }
	base := func(id string) app.RegistrarVisitaInput {
		return app.RegistrarVisitaInput{
			ID: uuid.MustParse(id), Cobrador: "Ramírez García, Jorge", CobradorID: 42,
			Fecha: fixedNow.Add(-time.Hour), FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209,
			TipoVisita: string(domain.TipoVisitaNoSeEncontraba), ZonaClienteID: 7, ClienteID: 11486,
		}
	}
	ids := []string{
		"10000000-0000-4000-8000-000000000001", // promesa completa + cita con hora
		"30000000-0000-4000-8000-000000000003", // promesa solo con fecha
		"20000000-0000-4000-8000-000000000002", // cita sin hora + 2 fotos
		"40000000-0000-4000-8000-000000000004", // sin bloques, foto sin archivo
		"50000000-0000-4000-8000-000000000005", // sin bloques, sin fotos
	}
	in := base(ids[0])
	in.PromesaVentaID, in.PromesaFecha, in.PromesaMontoCentavos = i(13914738), p("2026-11-01"), m(15000)
	in.CitaFecha, in.CitaHora = p("2026-10-25"), p("16:30")
	_, err := f.svc.RegistrarVisita(ctx, in, uuid.New())
	require.NoError(t, err)

	in = base(ids[1])
	in.PromesaFecha = p("2026-10-20")
	_, err = f.svc.RegistrarVisita(ctx, in, uuid.New())
	require.NoError(t, err)

	in = base(ids[2])
	in.CitaFecha = p("2026-10-19")
	vid := uuid.MustParse(ids[2])
	_, err = f.svc.RegistrarVisitaConImagenes(ctx, in, []app.ImagenUploadInput{
		imagenUpload(vid, uuid.MustParse("bbbbbbbb-0000-4000-8000-000000000002")),
		imagenUpload(vid, uuid.MustParse("aaaaaaaa-0000-4000-8000-000000000001")),
	}, uuid.New())
	require.NoError(t, err)

	vid = uuid.MustParse(ids[3])
	sinArchivo := uuid.MustParse("cccccccc-0000-4000-8000-000000000003")
	_, err = f.svc.RegistrarVisitaConImagenes(ctx, base(ids[3]),
		[]app.ImagenUploadInput{imagenUpload(vid, sinArchivo)}, uuid.New())
	require.NoError(t, err)
	delete(f.store.blobs, "visitas/"+vid.String()+"/"+sinArchivo.String()+".jpg")

	_, err = f.svc.RegistrarVisita(ctx, base(ids[4]), uuid.New())
	require.NoError(t, err)

	q := strings.Join([]string{ids[3], uuid.NewString(), ids[0], ids[2], ids[0], ids[4], ids[1]}, ",")
	rec := httptest.NewRecorder()
	mountWithUser(visitaUser(), f.svc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitas/by-ids?detalle=1&ids="+q, nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	path := filepath.Clean(goldenByIDsConDetalle)
	if os.Getenv("GOLDEN_UPDATE") == "1" {
		require.NoError(t, os.WriteFile(path, rec.Body.Bytes(), 0o600))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), rec.Body.String(), "con detalle, los mismos bytes que la implementación de una consulta por id")
}
