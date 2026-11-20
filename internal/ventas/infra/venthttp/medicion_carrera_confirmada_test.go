//nolint:misspell // Spanish vocabulary (venta, carrera, desechable) by project convention.
package venthttp_test

// Medición de la carrera con el primer envío CONFIRMADO para POST /v2/ventas.
// CONFIRMA escrituras: sólo corre contra el Firebird desechable (ver
// scripts/medicion/captura-carrera-desechable.sh). Exige MSP_DESECHABLE_TOKEN
// y la tabla MSP_CENTINELA_DESECHABLE con ese token; sin la variable se salta.

import (
	"context"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/idempotency"
	idempotencyfb "github.com/abdimuy/msp-api/internal/platform/idempotency/firebird"
	"github.com/abdimuy/msp-api/internal/platform/imageprocessor"
	ventasapp "github.com/abdimuy/msp-api/internal/ventas/app"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/infra/ventfb"
	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"
)

func medVentaDesechable(t *testing.T) *firebird.Pool {
	t.Helper()
	token := os.Getenv("MSP_DESECHABLE_TOKEN")
	if token == "" {
		t.Skip("MSP_DESECHABLE_TOKEN vacío: estas pruebas confirman escrituras y sólo corren en un desechable")
	}
	require.NotEqual(t, "3050", os.Getenv("FB_PORT"), "3050 es mueblera-firebird (dev): prohibido")
	pool := fbtestutil.NewTestFirebirdPool(t)
	var got string
	err := pool.DB.QueryRowContext(context.Background(),
		`SELECT TOKEN FROM MSP_CENTINELA_DESECHABLE`).Scan(&got)
	require.NoError(t, err, "la base no tiene el centinela: no es el desechable")
	require.Equal(t, token, strings.TrimSpace(got), "el centinela no coincide: no es ESTE desechable")
	t.Logf("destino verificado: FB_PORT=%s centinela=ok", os.Getenv("FB_PORT"))
	return pool
}

// gateRepo detiene el PRIMER Save después de insertar, dentro de la
// transacción del servicio: A queda con la venta escrita sin confirmar.
type gateRepo struct {
	*ventfb.VentaRepo
	mu      sync.Mutex
	saves   int
	entered chan struct{}
	gate    chan struct{}
}

func (r *gateRepo) Save(ctx context.Context, v *domain.Venta) error {
	err := r.VentaRepo.Save(ctx, v)
	r.mu.Lock()
	r.saves++
	first := r.saves == 1
	r.mu.Unlock()
	if first {
		close(r.entered)
		<-r.gate
	}
	return err
}

type medVentaCarreraOut struct {
	statusA, statusB int
	bodyB            string
	bTerminoConA     bool
	filasA, filasB   int
	statusReenvio    int
	codigoReenvio    string
}

func medCorrerCarreraVenta(t *testing.T, mismoID bool) medVentaCarreraOut {
	t.Helper()
	pool := medVentaDesechable(t)
	tx, err := pool.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	usuarioID := seedE2EUsuario(firebird.InjectTx(context.Background(), tx), t, pool)
	require.NoError(t, tx.Commit())

	repo := &gateRepo{VentaRepo: ventfb.NewVentaRepo(pool), entered: make(chan struct{}), gate: make(chan struct{})}
	svc := ventasapp.NewService(repo, nil, nil, newFakeStorage(), fixedClock{T: e2eFixedTime()},
		noopOutbox{}, imageprocessor.NoOpProcessor{}, firebird.NewTxManager(pool.DB), nil, nil, nil)
	r := chi.NewRouter()
	r.Use(planter(e2eFullPermsUser(usuarioID)))
	r.Use(idempotency.Middleware(idempotency.Config{
		Store: idempotencyfb.New(pool), TTL: 24 * time.Hour,
		Methods: []string{http.MethodPost, http.MethodPatch}, RequireKey: false,
	}))
	venthttp.MountRouter(r, svc)

	bodyA := medVentaBody(usuarioID)
	bodyB := bodyA
	if !mismoID {
		bodyB = medVentaBody(usuarioID)
	}
	rawA, ctA := medVentaMultipart(t, bodyA)
	rawB, ctB := medVentaMultipart(t, bodyB)

	type res struct {
		code int
		body string
	}
	chA := make(chan res, 1)
	chB := make(chan res, 1)
	go func() {
		rec := medVentaPost(r, rawA, ctA, bodyA.ID)
		chA <- res{rec.Code, rec.Body.String()}
	}()
	select {
	case <-repo.entered:
	case <-time.After(30 * time.Second):
		t.Fatal("A nunca llegó al Save")
	}
	go func() {
		rec := medVentaPost(r, rawB, ctB, bodyB.ID)
		chB <- res{rec.Code, rec.Body.String()}
	}()

	var out medVentaCarreraOut
	var rb res
	select {
	case rb = <-chB:
		out.bTerminoConA = true
	case <-time.After(4 * time.Second):
	}
	close(repo.gate) // A confirma.
	ra := <-chA
	if !out.bTerminoConA {
		select {
		case rb = <-chB:
		case <-time.After(60 * time.Second):
			t.Fatal("B no terminó 60 s después de confirmar A")
		}
	}
	out.statusA, out.statusB, out.bodyB = ra.code, rb.code, rb.body
	ctx := context.Background()
	require.NoError(t, pool.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_VENTAS WHERE ID = ?`, bodyA.ID).Scan(&out.filasA))
	require.NoError(t, pool.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_VENTAS WHERE ID = ?`, bodyB.ID).Scan(&out.filasB))

	// Reintento normal del teléfono DESPUÉS de todo (multipart nuevo, misma llave).
	rawC, ctC := medVentaMultipart(t, bodyA)
	recC := medVentaPost(r, rawC, ctC, bodyA.ID)
	out.statusReenvio, out.codigoReenvio = recC.Code, medVentaCodigo(recC)
	return out
}

// TestMedicionCarreraConfirmada_Venta_MismoID: A escribe la venta y queda
// detenido antes de confirmar; B (mismo id y llave) llega; A confirma.
//
//nolint:paralleltest // serial: commits against the disposable DB.
func TestMedicionCarreraConfirmada_Venta_MismoID(t *testing.T) {
	out := medCorrerCarreraVenta(t, true)
	t.Logf("venta mismo id: A=%d B=%d B_termino_con_A_abierta=%v filas=%d reenvio_posterior=%d %q",
		out.statusA, out.statusB, out.bTerminoConA, out.filasA, out.statusReenvio, out.codigoReenvio)
	t.Logf("cuerpo B: %s", out.bodyB)
	assert.Equal(t, http.StatusCreated, out.statusA)
	assert.False(t, out.bTerminoConA, "B espera a A")
	assert.Equal(t, http.StatusConflict, out.statusB)
	assert.Equal(t, 1, out.filasA, "una venta confirmada")
}

// Control positivo: con id distinto B no espera y ambas confirman.
//
//nolint:paralleltest // serial: commits against the disposable DB.
func TestMedicionCarreraConfirmada_Venta_IDDistinto(t *testing.T) {
	out := medCorrerCarreraVenta(t, false)
	t.Logf("venta id distinto: A=%d B=%d B_termino_con_A_abierta=%v filasA=%d filasB=%d",
		out.statusA, out.statusB, out.bTerminoConA, out.filasA, out.filasB)
	assert.True(t, out.bTerminoConA)
	assert.Equal(t, http.StatusCreated, out.statusA)
	assert.Equal(t, http.StatusCreated, out.statusB)
	assert.Equal(t, 1, out.filasA)
	assert.Equal(t, 1, out.filasB)
}
