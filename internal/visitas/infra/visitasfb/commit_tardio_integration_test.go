//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package visitasfb_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── E-VIS-030: el COMMIT que llega 2 s tarde, contra Firebird real ─────────
//
// Reproduce la ventana que MIDIÓ la compuerta antes de E-VIS-030 (2026-10-19,
// FB4 y FB 5.0.3 desechables): un intermediario TCP entre el pool y Firebird
// deja pasar todo hasta que el closure de la transacción termina bien; en el
// siguiente paquete op_commit (30) corta la conexión del cliente —el driver
// devuelve `firebird: commit: EOF`— y reenvía ese COMMIT a Firebird cuando la
// prueba lo suelta (barrera; antes eran 2 s fijos). La fila aparece entonces.
//
// Con T4b sola la relectura corre antes de que el COMMIT llegue, ve la visita
// ausente y borra el archivo: la fila confirmada se queda sin foto. Con la
// regla de E-VIS-030 no se borra nada con error de commit.
//
// ESTA PRUEBA CONFIRMA FILAS (el COMMIT es lo que se prueba): no puede correr
// dentro de WithTestTransaction. Por eso exige, además de FB_DATABASE,
// VISITAS_FB_DESECHABLE=1, y solo se corre contra un contenedor Firebird
// desechable. Las filas se borran en t.Cleanup (hijos antes que padres, sin
// descartar el error). motivoParaNoConfirmarFilas se niega además a la base de
// dev por puerto (vacío o 3050) y por nombre (MUEBLERA.FDB): el desechable se
// restaura con otro nombre y en otro puerto.

// proxyCommitTardio es el intermediario TCP. armado se enciende cuando el
// closure terminó bien; el primer paquete con op_commit después de eso se
// retiene.
type proxyCommitTardio struct {
	ln       net.Listener
	upstream string
	// soltar libera el COMMIT retenido: la prueba lo cierra (barrera) en vez
	// de esperar un tiempo fijo.
	soltar    chan struct{}
	soltarUna sync.Once
	pasar     bool // control positivo: no corta nada

	armado    atomic.Bool
	retenido  atomic.Bool
	aterrizo  chan struct{}
	cerrarUna sync.Once
}

func nuevoProxyCommitTardio(t *testing.T, upstream string, pasar bool) *proxyCommitTardio {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	p := &proxyCommitTardio{ln: ln, upstream: upstream, pasar: pasar, aterrizo: make(chan struct{}), soltar: make(chan struct{})}
	t.Cleanup(func() { _ = ln.Close() })
	t.Cleanup(p.soltarCommit) // un COMMIT retenido nunca se queda colgado
	go p.servir()
	return p
}

// soltarCommit deja llegar a Firebird el COMMIT retenido. Idempotente.
func (p *proxyCommitTardio) soltarCommit() { p.soltarUna.Do(func() { close(p.soltar) }) }

// soltarCommitTras suelta el COMMIT pasado d, para las pruebas que solo
// necesitan una ventana (T19r2), no un orden exacto.
func (p *proxyCommitTardio) soltarCommitTras(d time.Duration) {
	go func() {
		time.Sleep(d)
		p.soltarCommit()
	}()
}

func (p *proxyCommitTardio) puerto() int {
	addr, _ := p.ln.Addr().(*net.TCPAddr)
	return addr.Port
}

func (p *proxyCommitTardio) servir() {
	for {
		c, err := p.ln.Accept()
		if err != nil {
			return
		}
		go p.atender(c)
	}
}

// esCommit reconoce op_commit (30) al inicio del paquete o detrás de un
// op_free_statement diferido (67) de 16 bytes, que es como lo manda el driver
// (MEDIDO por la compuerta: `00000043 00000003 00000002 0000001e`).
func esCommit(b []byte) bool {
	if bytes.HasPrefix(b, []byte{0, 0, 0, 0x1e}) {
		return true
	}
	return bytes.HasPrefix(b, []byte{0, 0, 0, 0x43}) && len(b) >= 16 && bytes.Equal(b[12:16], []byte{0, 0, 0, 0x1e})
}

func (p *proxyCommitTardio) atender(c net.Conn) {
	var d net.Dialer
	u, err := d.DialContext(context.Background(), "tcp", p.upstream)
	if err != nil {
		_ = c.Close()
		return
	}
	var tragar atomic.Bool
	go func() { // Firebird → cliente
		buf := make([]byte, 65536)
		for {
			n, err := u.Read(buf)
			if n > 0 && tragar.Load() {
				// La respuesta al COMMIT retenido: ya nadie la espera.
				_ = u.Close()
				p.cerrarUna.Do(func() { close(p.aterrizo) })
				return
			}
			if n > 0 {
				if _, werr := c.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				_ = c.Close()
				return
			}
		}
	}()
	buf := make([]byte, 65536)
	for {
		n, err := c.Read(buf)
		if n > 0 {
			trozo := append([]byte(nil), buf[:n]...)
			if !p.pasar && p.armado.Load() && esCommit(trozo) {
				p.armado.Store(false)
				p.retenido.Store(true)
				_ = c.Close() // el cliente ve EOF ya
				go func() {
					<-p.soltar
					tragar.Store(true)
					_, _ = u.Write(trozo) // el COMMIT llega tarde
				}()
				return
			}
			if _, werr := u.Write(trozo); werr != nil {
				return
			}
		}
		if err != nil {
			_ = u.Close()
			return
		}
	}
}

// txQueArma enciende el proxy cuando el closure terminó bien, justo antes del
// COMMIT. Si RunInTx falla, saca del pool la conexión muerta con un Ping
// (como lo haría la siguiente petición): así la relectura de T4b obtiene una
// conexión sana y la ventana se ve. Sin esto la relectura falla con EOF y T4b
// conserva por accidente (MEDIDO por la compuerta, salida-drain.txt).
type txQueArma struct {
	inner *firebird.TxManager
	proxy *proxyCommitTardio
	pool  *firebird.Pool
}

func (a txQueArma) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	err := a.inner.RunInTx(ctx, func(ctx context.Context) error {
		if err := fn(ctx); err != nil {
			return err
		}
		a.proxy.armado.Store(true)
		return nil
	})
	if err != nil {
		_ = a.pool.PingContext(context.WithoutCancel(ctx))
	}
	return err
}

// discoEnMemoria es un StorageProvider mínimo: lo que se prueba es la base.
type discoEnMemoria struct {
	mu    sync.Mutex
	blobs map[string][]byte
}

func (d *discoEnMemoria) Store(_ context.Context, key, _ string, _ int64, body io.Reader) error {
	b, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.blobs[key] = b
	return nil
}

func (d *discoEnMemoria) Get(_ context.Context, key string) (outbound.StorageObject, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	b, ok := d.blobs[key]
	if !ok {
		return outbound.StorageObject{}, errors.New("no existe")
	}
	return outbound.StorageObject{Body: io.NopCloser(bytes.NewReader(b)), ContentType: domain.MimeJPEG, SizeBytes: int64(len(b))}, nil
}

func (d *discoEnMemoria) Delete(_ context.Context, key string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.blobs, key)
	return nil
}

func (d *discoEnMemoria) Exists(_ context.Context, key string) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.blobs[key]
	return ok, nil
}

func (d *discoEnMemoria) tiene(key string) bool {
	ok, _ := d.Exists(context.Background(), key)
	return ok
}

type escenarioCommitTardio struct {
	svc     *app.Service
	disco   *discoEnMemoria
	proxy   *proxyCommitTardio
	directo *firebird.Pool
	log     *bytes.Buffer
}

// motivoParaNoConfirmarFilas devuelve por qué esta prueba NO puede confirmar
// filas en la base que señalan las variables, o "" si puede. Se niega salvo
// VISITAS_FB_DESECHABLE=1, con FB_PORT vacío o 3050 (el puerto de dev) y con
// FB_DATABASE que contenga MUEBLERA.FDB sin distinguir mayúsculas (el nombre
// de la base de dev y de producción). Recibe getenv para probarse sin
// conectarse a nada.
func motivoParaNoConfirmarFilas(getenv func(string) string) string {
	if getenv("VISITAS_FB_DESECHABLE") != "1" {
		return "confirma filas: solo con VISITAS_FB_DESECHABLE=1 contra un Firebird desechable"
	}
	switch strings.TrimSpace(getenv("FB_PORT")) {
	case "":
		return "confirma filas: FB_PORT vacío cae en 3050, el puerto de dev"
	case "3050":
		return "confirma filas: FB_PORT=3050 es el puerto de dev"
	}
	if strings.Contains(strings.ToUpper(getenv("FB_DATABASE")), "MUEBLERA.FDB") {
		return "confirma filas: FB_DATABASE nombra MUEBLERA.FDB, la base de dev"
	}
	return ""
}

func nuevoEscenarioCommitTardio(t *testing.T, pasar bool) escenarioCommitTardio {
	t.Helper()
	if motivo := motivoParaNoConfirmarFilas(os.Getenv); motivo != "" {
		t.Skip(motivo) // antes de abrir cualquier pool
	}
	cfg := fbtestutil.TestFirebirdConfig(t)
	// Pool directo PROPIO: con el pool compartido de fbtestutil y el resto del
	// paquete en paralelo, la relectura de control podía llegar después del
	// COMMIT retenido y la prueba fallaba 2 de 10 (re-revisión de la
	// compuerta después de T9 de P2). Su Cleanup corre después de las
	// limpiezas de filas (LIFO).
	cfgDirecto := cfg
	cfgDirecto.PoolSize = 4
	directo, err := firebird.New(cfgDirecto)
	require.NoError(t, err)
	t.Cleanup(func() { _ = directo.Close() })
	proxy := nuevoProxyCommitTardio(t, fmt.Sprintf("%s:%d", cfg.Host, cfg.Port), pasar)
	cfg.Host, cfg.Port = "127.0.0.1", proxy.puerto()
	cfg.WireCrypt = false // el proxy lee el opcode del paquete
	cfg.PoolSize = 4
	pool, err := firebird.New(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })

	disco := &discoEnMemoria{blobs: map[string][]byte{}}
	var log bytes.Buffer
	repo := visitasfb.New(pool, outbound.ProductionClock{})
	svc := app.NewService(repo, outbound.ProductionClock{},
		app.WithImagenes(repo, disco, txQueArma{inner: firebird.NewTxManager(pool.DB), proxy: proxy, pool: pool}),
		app.WithLogger(slog.New(slog.NewTextHandler(&log, nil))))
	return escenarioCommitTardio{svc: svc, disco: disco, proxy: proxy, directo: directo, log: &log}
}

func (e escenarioCommitTardio) filas(t *testing.T, visitaID, imagenID uuid.UUID) (int, int) {
	t.Helper()
	var nv, ni int
	ctx := context.Background()
	require.NoError(t, e.directo.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_VISITAS WHERE ID = ?`, visitaID.String()).Scan(&nv))
	require.NoError(t, e.directo.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_VISITAS_IMAGENES WHERE ID = ?`, imagenID.String()).Scan(&ni))
	return nv, ni
}

func borrarAlTerminar(t *testing.T, directo *firebird.Pool, visitaID uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		_, err := directo.ExecContext(ctx, `DELETE FROM MSP_VISITAS_IMAGENES WHERE VISITA_ID = ?`, visitaID.String())
		if err != nil {
			t.Errorf("limpieza MSP_VISITAS_IMAGENES %s: %v", visitaID, err)
		}
		_, err = directo.ExecContext(ctx, `DELETE FROM MSP_VISITAS WHERE ID = ?`, visitaID.String())
		if err != nil {
			t.Errorf("limpieza MSP_VISITAS %s: %v", visitaID, err)
		}
	})
}

func registrarConFoto(t *testing.T, e escenarioCommitTardio) (uuid.UUID, uuid.UUID, string, error) {
	t.Helper()
	vid, iid := uuid.New(), uuid.New()
	borrarAlTerminar(t, e.directo, vid)
	clave := "visitas/" + vid.String() + "/" + iid.String() + "-e030e030e030e030.jpg"
	cuerpo := []byte("\xff\xd8\xff\xe0jpeg-de-prueba")
	in := app.RegistrarVisitaInput{
		ID: vid, Cobrador: "Hernández López, Rosa (E-VIS-030)", CobradorID: 42, Fecha: time.Now().UTC().Add(-time.Hour),
		FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209, TipoVisita: string(domain.TipoVisitaNoSeEncontraba),
		ZonaClienteID: 7, ClienteID: 11486,
	}
	imgs := []app.ImagenUploadInput{{
		ImagenID: iid, StorageKind: domain.StorageKindFilesystem, StorageKey: clave,
		Mime: domain.MimeJPEG, SizeBytes: int64(len(cuerpo)), Body: bytes.NewReader(cuerpo),
	}}
	_, err := e.svc.RegistrarVisitaConImagenes(context.Background(), in, imgs, uuid.New())
	return vid, iid, clave, err
}

// TestIntegracion_EVIS030_CommitTardioDosSegundosConservaElArchivo es la
// prueba de la ventana. Control positivo en la misma prueba: el proxy sí
// retuvo el COMMIT, el error volvió, la relectura inmediata NO ve la fila
// (la ventana existe) y la fila aparece después.
func TestIntegracion_EVIS030_CommitTardioDosSegundosConservaElArchivo(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioCommitTardio(t, false)

	vid, iid, clave, err := registrarConFoto(t, e)
	require.Error(t, err, "el COMMIT retenido vuelve como error")
	t.Logf("E-VIS-030 error del servicio: %v", err)
	require.True(t, e.proxy.retenido.Load(), "control: el proxy retuvo un op_commit")
	nv, ni := e.filas(t, vid, iid)
	require.Equal(t, [2]int{0, 0}, [2]int{nv, ni}, "control: justo después del error la fila todavía no se ve")
	e.proxy.soltarCommit() // barrera: el COMMIT aterriza solo después de la relectura de control

	select {
	case <-e.proxy.aterrizo:
	case <-time.After(15 * time.Second):
		t.Fatal("el COMMIT retenido nunca aterrizó")
	}
	require.Eventually(t, func() bool {
		v, i := e.filas(t, vid, iid)
		return v == 1 && i == 1
	}, 10*time.Second, 100*time.Millisecond, "control: la fila aterrizó tarde")

	assert.True(t, e.disco.tiene(clave), "E-VIS-030: la fila confirmada tarde conserva su archivo")
	assert.Contains(t, e.log.String(), "visitas.blob_conservado_commit_incierto", "E-VIS-030: queda el aviso del posible huérfano")
	assert.Contains(t, e.log.String(), clave)
}

// TestIntegracion_EVIS030_ControlSinRetencionConfirmaConArchivo: el mismo
// montaje con el proxy transparente. Sin error, fila y archivo: el montaje no
// rompe nada por sí mismo.
func TestIntegracion_EVIS030_ControlSinRetencionConfirmaConArchivo(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioCommitTardio(t, true)

	vid, iid, clave, err := registrarConFoto(t, e)
	require.NoError(t, err)
	nv, ni := e.filas(t, vid, iid)
	assert.Equal(t, [2]int{1, 1}, [2]int{nv, ni})
	assert.True(t, e.disco.tiene(clave))
	assert.NotContains(t, e.log.String(), "blob_conservado_commit_incierto")
}

// TestMotivoParaNoConfirmarFilas_EVIS030_SeNiegaALaBaseDeDev prueba la guarda
// sin conectarse a ninguna base: los casos prohibidos devuelven un motivo (y
// la prueba de integración se salta antes de abrir el pool).
func TestMotivoParaNoConfirmarFilas_EVIS030_SeNiegaALaBaseDeDev(t *testing.T) {
	t.Parallel()
	const desechable = "/var/lib/firebird/data/E030-DESECHABLE.FDB"
	for _, tc := range []struct {
		nombre  string
		env     map[string]string
		permite bool
	}{
		{"sin bandera", map[string]string{"FB_PORT": "3063", "FB_DATABASE": desechable}, false},
		{"bandera distinta de 1", map[string]string{"VISITAS_FB_DESECHABLE": "true", "FB_PORT": "3063", "FB_DATABASE": desechable}, false},
		{"puerto vacío", map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_DATABASE": desechable}, false},
		{"puerto en blanco", map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": " ", "FB_DATABASE": desechable}, false},
		{"puerto 3050", map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3050", "FB_DATABASE": desechable}, false},
		{"MUEBLERA.FDB", map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3063", "FB_DATABASE": "/firebird/data/MUEBLERA.FDB"}, false},
		{"mueblera.fdb minúsculas", map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3063", "FB_DATABASE": "/firebird/data/mueblera.fdb"}, false},
		{"Mueblera.Fdb mixto", map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3063", "FB_DATABASE": `C:\Microsip datos\Mueblera.Fdb`}, false},
		{"desechable (control positivo)", map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3063", "FB_DATABASE": desechable}, true},
	} {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			motivo := motivoParaNoConfirmarFilas(func(k string) string { return tc.env[k] })
			if tc.permite {
				assert.Empty(t, motivo)
			} else {
				assert.NotEmpty(t, motivo, "E-VIS-030: la guarda debía negarse")
			}
		})
	}
}
