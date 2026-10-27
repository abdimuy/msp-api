// Composition test for GET /v2/visitas/{id}.
//
// TESTING_REQUIREMENTS.md:121 demands a composition test per r.Route(...)
// block in provideRootHandler. Visitas mounts on an r.Group(...), so by the
// letter of that rule this route is exempt. The exemption is ignored on
// purpose: the rule's intent is per-route, and the bugs it exists to catch —
// chi RouteContext leaking, authn rejecting a planted CurrentUser,
// RequirePermission silently bypassed — are all reachable here.
//
// This file differs from visitas_lifecycle_e2e_test.go in one important way:
// that file plants CurrentUser with a test `planter` middleware, whereas this
// one wires the REAL authhttp.AuthnMiddleware and authenticates with a bearer
// token. Only the outermost adapters are stubbed (Firebase, the usuario
// repo); everything from chi inwards — authn, capture, the visitas handler,
// the app service and the visitasfb repo against real Firebird — is
// production code.
//
// Run: FB_DATABASE=/firebird/data/MUEBLERA.FDB go test ./internal/visitas/infra/visitashttp/... -race
//
//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authapp "github.com/abdimuy/msp-api/internal/auth/app"
	authdomain "github.com/abdimuy/msp-api/internal/auth/domain"
	"github.com/abdimuy/msp-api/internal/auth/infra/authhttp"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	failedintentfb "github.com/abdimuy/msp-api/internal/platform/failedintent/firebird"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/httptesting"
	"github.com/abdimuy/msp-api/internal/ventas/infra/storage"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Router assembly (real authn) ───────────────────────────────────────────

const (
	obtenerE2EFirebaseUID = "fb-visitas-obtener-e2e"
	obtenerE2EBearer      = "raw-token-visitas-obtener"
	obtenerE2EMarker      = "TASK7_VISITAS_GET_E2E"
)

// obtenerE2ERouter assembles the production composition for the visitas
// group: r.Route("/v2") wrapping a bare Group carrying [txInjector,
// authn.Handler, capture], with visitashttp.MountRouter inside.
//
// perms are granted to the authenticated principal, so a caller can drive the
// 403 axis by passing none.
func obtenerE2ERouter(
	ctx context.Context,
	t *testing.T,
	pool *firebird.Pool,
	perms []authdomain.Permission,
) (http.Handler, *failedintentfb.Store, uuid.UUID) {
	t.Helper()
	root, fiStore, usuarioID, _ := obtenerE2ERouterConDir(ctx, t, pool, perms)
	return root, fiStore, usuarioID
}

// obtenerE2ERouterConDir is obtenerE2ERouter that also returns the
// STORAGE_DIR root of the real FilesystemProvider, so a test can delete a
// blob by hand behind the server's back.
func obtenerE2ERouterConDir(
	ctx context.Context,
	t *testing.T,
	pool *firebird.Pool,
	perms []authdomain.Permission,
) (http.Handler, *failedintentfb.Store, uuid.UUID, string) {
	t.Helper()

	usuarioID := uuid.New()
	fb := httptesting.NewFakeFirebase(obtenerE2EFirebaseUID)
	fb.Token.Email = "visitas-get-e2e@muebleriamsp.mx"
	fb.Token.Name = "Visitas GET E2E"

	usuarios := httptesting.NewFakeUsuarioRepo()
	usuarios.AddUsuario(httptesting.AddUsuarioParams{
		ID:          usuarioID,
		FirebaseUID: obtenerE2EFirebaseUID,
		Email:       "visitas-get-e2e@muebleriamsp.mx",
		Nombre:      "Visitas GET E2E",
		Activo:      true, // an inactive principal is rejected by authn itself
		Permissions: perms,
	})

	// The real authn middleware, over stubbed Firebase + usuario repo.
	authSvc := authapp.NewService(usuarios, nil, nil, obtenerE2EClock{}, nil, fb, nil)
	authn := authhttp.NewAuthnMiddleware(fb, usuarios, authSvc)

	fiStore := failedintentfb.New(pool)
	// Scoped exactly as production does it (failedintent_wiring.go): the
	// visitas capture is POST-only, so a GET must never be captured.
	capture := failedintent.CaptureMiddleware(failedintent.Config{
		Store:        fiStore,
		PathPrefixes: []string{"/v2/visitas"},
		Methods:      []string{http.MethodPost},
	})

	// Wired like production (cmd/api/visitas_wiring.go): GET /visitas/{id}
	// answers imagen_ids from MSP_VISITAS_IMAGENES, so the photo side is part
	// of the read path now, not only of the write path.
	storageDir := t.TempDir()
	fsProvider, err := storage.NewFilesystemProvider(storageDir)
	require.NoError(t, err)
	repo := visitasfb.New(pool, visitasoutbound.ProductionClock{})
	svc := visitasapp.NewService(repo, visitasoutbound.ProductionClock{},
		visitasapp.WithImagenes(repo, &visitasE2EStorageAdapter{inner: fsProvider}, firebird.NewTxManager(pool.DB)))

	root := chi.NewRouter()
	root.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(visitasTxInjector(ctx), authn.Handler, capture)
			visitashttp.MountRouter(r, svc)
		})
	})
	return root, fiStore, usuarioID, storageDir
}

type obtenerE2EClock struct{}

func (obtenerE2EClock) Now() time.Time { return time.Now().UTC() }

// obtenerE2EGet issues GET /v2/visitas/{id} with a bearer token unless
// noBearer is set.
func obtenerE2EGet(root http.Handler, id string, noBearer bool) *httptest.ResponseRecorder {
	opts := []httptesting.E2ERequestOpt{httptesting.WithBearer(obtenerE2EBearer)}
	if noBearer {
		opts = []httptesting.E2ERequestOpt{httptesting.NoBearer()}
	}
	rec := httptest.NewRecorder()
	root.ServeHTTP(rec, httptesting.NewE2ERequest(http.MethodGet, "/v2/visitas/"+id, "", opts...))
	return rec
}

// ─── Tests ──────────────────────────────────────────────────────────────────

// TestE2E_ObtenerVisita_FullChain_HappyPath drives POST then GET through the
// full production chain against real Firebird, and asserts every field
// survives the round trip.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_ObtenerVisita_FullChain_HappyPath(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)

		root, _, _ := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		visitaID := uuid.New()
		fecha := time.Now().UTC().Add(-2 * time.Hour)
		cobrador := visitasE2EMarkerCobrador("María de los Ángeles Hernández")
		nota := "cliente no estaba, vuelvo mañana"
		body := visitasE2EBuildBody(t, visitaID, clienteID, cobrador, nota, "No se encontraba", fecha)

		// Write through the same chain, authenticated with a real bearer.
		recPost := httptest.NewRecorder()
		root.ServeHTTP(recPost, httptesting.NewE2ERequest(
			http.MethodPost, "/v2/visitas", string(body),
			httptesting.WithBearer(obtenerE2EBearer),
			httptesting.WithIdempotencyKey(visitaID.String()),
		))
		require.Equal(t, http.StatusCreated, recPost.Code, "seed write; body=%s", recPost.Body.String())

		// Read it back.
		rec := obtenerE2EGet(root, visitaID.String(), false)
		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

		var dto visitashttp.VisitaDTO
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
		assert.Equal(t, visitaID.String(), dto.ID)
		assert.Equal(t, clienteID, dto.ClienteID)
		assert.Equal(t, 42, dto.CobradorID)
		assert.Equal(t, cobrador, dto.Cobrador, "accents must survive the full stack")
		assert.Equal(t, 87327, dto.FormaCobroID)
		assert.InDelta(t, 19.432608, dto.Lat, 0.000001)
		assert.InDelta(t, -99.133209, dto.Lng, 0.000001)
		assert.Equal(t, nota, dto.Nota)
		assert.Equal(t, "No se encontraba", dto.TipoVisita)
		assert.Equal(t, 7, dto.ZonaClienteID)
		assert.WithinDuration(t, fecha, mustParseRFC3339(t, dto.Fecha), time.Second)

		// Sin fotos: imagen_ids viene presente y es [] — nunca null ni ausente.
		assert.JSONEq(t, `[]`, string(obtenerE2ERawField(t, rec, "imagen_ids")), "body=%s", rec.Body.String())
	})
}

// obtenerE2ERawField returns one top-level JSON value of the response,
// undecoded, failing the test when the key is absent: the wire shape is what
// the phone reads, and `[]`, `null` and "missing" mean three different things.
func obtenerE2ERawField(t *testing.T, rec *httptest.ResponseRecorder, key string) json.RawMessage {
	t.Helper()
	var top map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &top))
	raw, ok := top[key]
	require.True(t, ok, "%s must always be present; body=%s", key, rec.Body.String())
	return raw
}

// TestE2E_ObtenerVisita_FullChain_ImagenIDsSonLasFilasConfirmadas is the
// existence proof against real Firebird: a multipart POST with two photos,
// then GET through the real authn chain. imagen_ids must be exactly the ids
// MSP_VISITAS_IMAGENES holds for that visita — read back with raw SQL, not
// taken from what the test sent — sorted as text.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_ObtenerVisita_FullChain_ImagenIDsSonLasFilasConfirmadas(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)

		root, _, _ := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		visitaID := uuid.New()
		img1, img2 := uuid.NewString(), uuid.NewString()
		body, ct := buildMultipart(t, e2eVisitaJSON(visitaID, clienteID),
			[]testImagen{jpeg(img1, "fachada"), jpeg(img2, "")})
		recPost := httptest.NewRecorder()
		root.ServeHTTP(recPost, httptesting.NewE2ERequest(
			http.MethodPost, "/v2/visitas", string(body),
			httptesting.WithBearer(obtenerE2EBearer),
			httptesting.WithIdempotencyKey(visitaID.String()),
			httptesting.WithHeader("Content-Type", ct),
		))
		require.Equal(t, http.StatusCreated, recPost.Code, "seed write; body=%s", recPost.Body.String())

		rows, err := q.QueryContext(ctx,
			"SELECT ID FROM MSP_VISITAS_IMAGENES WHERE VISITA_ID = ?", visitaID.String())
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var enTabla []string
		for rows.Next() {
			var id string
			require.NoError(t, rows.Scan(&id))
			enTabla = append(enTabla, strings.TrimSpace(id))
		}
		require.NoError(t, rows.Err())
		require.Len(t, enTabla, 2, "control positivo: las dos fotos quedaron en la tabla")
		slices.Sort(enTabla)

		rec := obtenerE2EGet(root, visitaID.String(), false)
		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())

		var got []string
		require.NoError(t, json.Unmarshal(obtenerE2ERawField(t, rec, "imagen_ids"), &got))
		assert.Equal(t, enTabla, got, "imagen_ids son las filas confirmadas, ordenadas como texto")
		assert.ElementsMatch(t, []string{img1, img2}, got)
	})
}

// TestE2E_ObtenerVisita_FullChain_NoAuth_401 drives the real authn middleware
// with no bearer token at all.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_ObtenerVisita_FullChain_NoAuth_401(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		root, _, _ := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		rec := obtenerE2EGet(root, uuid.New().String(), true)

		assert.Equal(t, http.StatusUnauthorized, rec.Code, "body=%s", rec.Body.String())
	})
}

// TestE2E_ObtenerVisita_FullChain_SinPermiso_403 authenticates successfully
// through real Firebase+usuario lookup but holds a permission that is not the
// required one — proving the 403 comes from authorization, not authentication.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_ObtenerVisita_FullChain_SinPermiso_403(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		root, _, _ := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerSaldos})

		rec := obtenerE2EGet(root, uuid.New().String(), false)

		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	})
}

// TestE2E_ObtenerVisita_FullChain_NotFound_404_YNoSeCaptura asserts a miss is
// a 404 and — because the visitas capture is scoped to POST — that the failing
// GET leaves nothing in MSP_FAILED_INTENTS. A capture config that widened to
// all methods would fill the desk-correction queue with unactionable reads.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_ObtenerVisita_FullChain_NotFound_404_YNoSeCaptura(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		root, fiStore, usuarioID := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		rec := obtenerE2EGet(root, uuid.New().String(), false)
		require.Equal(t, http.StatusNotFound, rec.Code, "body=%s", rec.Body.String())
		assert.Contains(t, rec.Body.String(), "visita_not_found")

		list, err := fiStore.List(ctx, failedintent.ListParams{UsuarioID: &usuarioID})
		require.NoError(t, err)
		assert.Empty(t, list.Items, "a failing GET must not be captured — capture is POST-only")
	})
}

// TestE2E_ObtenerVisita_FullChain_LeeFilasLegacy is the decisive test for the
// TipoVisita decision, and the reason the catalogue could be closed on the
// write path at all.
//
// Each case writes a row into MSP_VISITAS with RAW SQL — bypassing the domain
// entirely, exactly as the old Node backend did — carrying a TIPO_VISITA that
// NewVisita would now refuse. The row is then read through the full HTTP
// stack. All of them must come back 200 with the value echoed verbatim.
//
// The values are not invented: they are measured. Together the three retired
// literals and the empty string account for 59,662 of the 226,746 rows in
// MSP_VISITAS — 26% of the table. If the read path validated, GET
// /v2/visitas/{id} would fail on more than a quarter of production.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_ObtenerVisita_FullChain_LeeFilasLegacy(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	legacy := []struct {
		name string
		tipo string
	}{
		{"empty string (200 real rows)", ""},
		{"retired literal (38,855 real rows)", "No va a dar pago"},
		{"retired literal (16,925 real rows)", "Dijo que no va a pagar"},
		{"retired literal (3,682 real rows)", "Se esconde y no sale"},
		{"a value no app build ever sent", "cobro"},
	}

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)

		root, _, _ := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		for _, tc := range legacy {
			visitaID := uuid.New()
			fecha := time.Date(2024, 9, 15, 9, 59, 46, 0, time.UTC)

			// Raw INSERT: the domain never sees this value, just as it never
			// saw the ones the Node backend wrote.
			_, err := q.ExecContext(ctx, `
				INSERT INTO MSP_VISITAS (
					ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG,
					NOTA, TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, IMPTE_DOCTO_CC_ID
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				visitaID.String(),
				visitasE2EMarkerCobrador("Legacy "+obtenerE2EMarker),
				42,
				firebird.ToWallClock(fecha),
				87327,
				19.432608,
				-99.133209,
				nil,
				tc.tipo,
				7,
				clienteID,
				nil,
			)
			require.NoError(t, err, "raw legacy insert for %q", tc.name)

			rec := obtenerE2EGet(root, visitaID.String(), false)
			require.Equal(t, http.StatusOK, rec.Code,
				"%s: a legacy row must read back cleanly, not error; body=%s", tc.name, rec.Body.String())

			var dto visitashttp.VisitaDTO
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
			assert.Equal(t, tc.tipo, dto.TipoVisita,
				"%s: the stored value must be echoed verbatim, unvalidated", tc.name)
			assert.Equal(t, visitaID.String(), dto.ID)
			assert.JSONEq(t, `[]`, string(obtenerE2ERawField(t, rec, "imagen_ids")),
				"%s: a legacy row without photos still answers imagen_ids: []", tc.name)
		}
	})
}

// TestE2E_CrearVisita_FullChain_TipoFueraDelCatalogo_422 is the write-path
// counterpart driven through the same chain: the very value the test above
// reads back happily is refused on POST, with a distinguishable code — and
// because the write path IS captured, the rejection lands in
// MSP_FAILED_INTENTS for desk correction rather than being lost.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_CrearVisita_FullChain_TipoFueraDelCatalogo_422(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)

		root, fiStore, usuarioID := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		visitaID := uuid.New()
		fecha := time.Now().UTC().Add(-time.Hour)
		body := visitasE2EBuildBody(t, visitaID, clienteID,
			visitasE2EMarkerCobrador("Ramírez García, Jorge"), "", "cobro", fecha)

		rec := httptest.NewRecorder()
		root.ServeHTTP(rec, httptesting.NewE2ERequest(
			http.MethodPost, "/v2/visitas", string(body),
			httptesting.WithBearer(obtenerE2EBearer),
			httptesting.WithIdempotencyKey(visitaID.String()),
		))

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "body=%s", rec.Body.String())
		assert.Contains(t, rec.Body.String(), "visita_tipo_invalido")
		assert.Equal(t, 0, visitasE2ECountByID(ctx, t, q, visitaID), "nothing may be persisted")

		list, err := fiStore.List(ctx, failedintent.ListParams{UsuarioID: &usuarioID})
		require.NoError(t, err)
		assert.Len(t, list.Items, 1, "a rejected write must be captured for desk correction")
	})
}

// TestE2E_CrearVisita_FullChain_AceptaLiteralRetirado closes the loop on the
// field-devices risk: a phone still running the pre-2025-09-02 build sends
// "Dijo que no va a pagar", and it must be accepted and persisted, not
// captured as a failure.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_CrearVisita_FullChain_AceptaLiteralRetirado(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)

		root, fiStore, usuarioID := obtenerE2ERouter(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		visitaID := uuid.New()
		fecha := time.Now().UTC().Add(-time.Hour)
		body := visitasE2EBuildBody(t, visitaID, clienteID,
			visitasE2EMarkerCobrador("Ramírez García, Jorge"), "", "Dijo que no va a pagar", fecha)

		rec := httptest.NewRecorder()
		root.ServeHTTP(rec, httptesting.NewE2ERequest(
			http.MethodPost, "/v2/visitas", string(body),
			httptesting.WithBearer(obtenerE2EBearer),
			httptesting.WithIdempotencyKey(visitaID.String()),
		))
		require.Equal(t, http.StatusCreated, rec.Code,
			"an unupdated phone must still be served; body=%s", rec.Body.String())

		// And it reads back with the retired literal intact.
		recGet := obtenerE2EGet(root, visitaID.String(), false)
		require.Equal(t, http.StatusOK, recGet.Code, "body=%s", recGet.Body.String())
		var dto visitashttp.VisitaDTO
		require.NoError(t, json.Unmarshal(recGet.Body.Bytes(), &dto))
		assert.Equal(t, "Dijo que no va a pagar", dto.TipoVisita)

		list, err := fiStore.List(ctx, failedintent.ListParams{UsuarioID: &usuarioID})
		require.NoError(t, err)
		assert.Empty(t, list.Items, "an accepted write must not be captured")
	})
}

// TestE2E_ObtenerVisita_FullChain_E_VIS_022_FotoSinArchivoNoSeLista: POST
// multipart with two photos through the real chain and the real
// FilesystemProvider on t.TempDir(), then the blob of ONE photo is deleted by
// hand. Its row is still in MSP_VISITAS_IMAGENES, but GET must list only the
// photo whose file is on disk — the phone must not believe the other arrived.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_ObtenerVisita_FullChain_E_VIS_022_FotoSinArchivoNoSeLista(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)

		root, _, _, storageDir := obtenerE2ERouterConDir(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		visitaID := uuid.New()
		borrada, queda := uuid.NewString(), uuid.NewString()
		body, ct := buildMultipart(t, e2eVisitaJSON(visitaID, clienteID),
			[]testImagen{jpeg(borrada, ""), jpeg(queda, "")})
		recPost := httptest.NewRecorder()
		root.ServeHTTP(recPost, httptesting.NewE2ERequest(
			http.MethodPost, "/v2/visitas", string(body),
			httptesting.WithBearer(obtenerE2EBearer),
			httptesting.WithIdempotencyKey(visitaID.String()),
			httptesting.WithHeader("Content-Type", ct),
		))
		require.Equal(t, http.StatusCreated, recPost.Code, "seed write; body=%s", recPost.Body.String())

		// Control positivo: antes de borrar, el GET lista las dos.
		rec := obtenerE2EGet(root, visitaID.String(), false)
		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
		var antes []string
		require.NoError(t, json.Unmarshal(obtenerE2ERawField(t, rec, "imagen_ids"), &antes))
		require.ElementsMatch(t, []string{borrada, queda}, antes)

		archivo := filepath.Join(storageDir, filepath.FromSlash(storageKeyDeImagen(ctx, t, q, borrada)))
		require.NoError(t, os.Remove(archivo), "el archivo debe estar donde lo dejó el POST")

		var filas int
		require.NoError(t, q.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM MSP_VISITAS_IMAGENES WHERE VISITA_ID = ?", visitaID.String()).Scan(&filas))
		require.Equal(t, 2, filas, "las dos filas siguen en la tabla")

		rec = obtenerE2EGet(root, visitaID.String(), false)
		require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
		var despues []string
		require.NoError(t, json.Unmarshal(obtenerE2ERawField(t, rec, "imagen_ids"), &despues))
		assert.Equal(t, []string{queda}, despues, "sólo la foto con archivo en disco")
	})
}

// storageKeyDeImagen reads STORAGE_KEY of one imagen row by id. Since
// E-VIS-004 the key carries a per-request nonce, so tests read it from the row.
func storageKeyDeImagen(ctx context.Context, t *testing.T, q firebird.Querier, imagenID string) string {
	t.Helper()
	var key string
	require.NoError(t, q.QueryRowContext(ctx,
		"SELECT STORAGE_KEY FROM MSP_VISITAS_IMAGENES WHERE ID = ?", imagenID).Scan(&key))
	return strings.TrimSpace(key)
}

// TestE2E_VisitasMultipart_E_VIS_004_ReenvioReponeArchivoFaltante: POST
// multipart con dos fotos por la cadena real y el FilesystemProvider real
// sobre t.TempDir(); se borra a mano el archivo de UNA y se repite el mismo
// POST. Antes del arreglo el servidor contestaba 201 por replay puro sin
// reponer nada y el GET listaba una sola foto: el teléfono v3 suelta con
// cualquier 2xx de ese id, y la foto se perdía (la misma secuencia que H11
// deja en disco). Ahora el reenvío repone el archivo con una clave nueva y la
// fila apunta a ella en la misma transacción.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_VisitasMultipart_E_VIS_004_ReenvioReponeArchivoFaltante(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)

		root, _, _, storageDir := obtenerE2ERouterConDir(ctx, t, pool, []authdomain.Permission{authdomain.PermCobranzaVerPagos})

		visitaID := uuid.New()
		borrada, queda := uuid.NewString(), uuid.NewString()
		body, ct := buildMultipart(t, e2eVisitaJSON(visitaID, clienteID),
			[]testImagen{jpeg(borrada, ""), jpeg(queda, "")})
		post := func() *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			root.ServeHTTP(rec, httptesting.NewE2ERequest(
				http.MethodPost, "/v2/visitas", string(body),
				httptesting.WithBearer(obtenerE2EBearer),
				httptesting.WithIdempotencyKey(visitaID.String()),
				httptesting.WithHeader("Content-Type", ct),
			))
			return rec
		}
		imagenIDs := func() []string {
			rec := obtenerE2EGet(root, visitaID.String(), false)
			require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
			var ids []string
			require.NoError(t, json.Unmarshal(obtenerE2ERawField(t, rec, "imagen_ids"), &ids))
			return ids
		}

		rec := post()
		require.Equal(t, http.StatusCreated, rec.Code, "body=%s", rec.Body.String())

		// Control positivo: los dos archivos están y el GET lista las dos.
		claveVieja := storageKeyDeImagen(ctx, t, q, borrada)
		archivoViejo := filepath.Join(storageDir, filepath.FromSlash(claveVieja))
		require.FileExists(t, archivoViejo)
		require.FileExists(t, filepath.Join(storageDir, filepath.FromSlash(storageKeyDeImagen(ctx, t, q, queda))))
		require.ElementsMatch(t, []string{borrada, queda}, imagenIDs())

		require.NoError(t, os.Remove(archivoViejo))
		require.ElementsMatch(t, []string{queda}, imagenIDs(), "sin archivo, la foto ya no se lista (E-VIS-022)")

		// El mismo POST otra vez.
		rec = post()
		require.Equal(t, http.StatusCreated, rec.Code, "body=%s", rec.Body.String())

		claveNueva := storageKeyDeImagen(ctx, t, q, borrada)
		assert.NotEqual(t, claveVieja, claveNueva, "E-VIS-004: la fila apunta a la clave del reenvío")
		data, err := os.ReadFile(filepath.Join(storageDir, filepath.FromSlash(claveNueva))) //nolint:gosec // temp dir + key from our own row.
		require.NoError(t, err, "E-VIS-004: el reenvío repone el archivo que faltaba")
		assert.Equal(t, []byte("\xff\xd8\xff\xe0JFIF-bytes"), data)
		assert.ElementsMatch(t, []string{borrada, queda}, imagenIDs(), "E-VIS-004: el GET vuelve a listar las dos")

		var filas int
		require.NoError(t, q.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM MSP_VISITAS_IMAGENES WHERE VISITA_ID = ?", visitaID.String()).Scan(&filas))
		assert.Equal(t, 2, filas, "ninguna fila de más")
	})
}

// mustParseRFC3339 parses an RFC3339 timestamp or fails the test.
func mustParseRFC3339(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	require.NoError(t, err, "response carried a non-RFC3339 timestamp: %q", s)
	return ts
}
