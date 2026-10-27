//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitasfb_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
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
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── E-VIS-056: la marca segura contra Firebird real, dos conexiones ─────────
//
// CONFIRMA FILAS (el COMMIT tardío es lo que se prueba): la misma guarda que
// E-VIS-030 (motivoParaNoConfirmarFilas) — VISITAS_FB_DESECHABLE=1, puerto
// distinto de 3050 y una base que no sea MUEBLERA.FDB. Cada prueba borra sus
// filas en t.Cleanup sin descartar el error. N = 4 s para que corran en
// segundos: umbral N/2 = 2 s, bloqueo N/4 = 1 s.
//
// Cada prueba abre su PROPIO pool y ordena su escenario con barreras, no con
// tiempos fijos: con el pool compartido de fbtestutil y las demás pruebas del
// paquete en paralelo, CommitLento… y BloqueoSeCorta… fallaban 2 de 8 veces
// (compuerta después de T9).

const nIntegracion = 4 * time.Second

type escenarioMarca struct {
	directo *firebird.Pool
	zona    int
	log     *bytes.Buffer
	logMu   *sync.Mutex
}

type logSeguro struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (l logSeguro) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func nuevoEscenarioMarca(t *testing.T) *escenarioMarca {
	t.Helper()
	if motivo := motivoParaNoConfirmarFilas(os.Getenv); motivo != "" {
		t.Skip(motivo)
	}
	cfg := fbtestutil.TestFirebirdConfig(t)
	cfg.PoolSize = 8
	directo, err := firebird.New(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = directo.Close() }) // corre DESPUÉS de la limpieza de filas (LIFO)
	// Control positivo de la conexión antes de cada corrida: la base
	// responde y es la desechable con la columna de la 000067.
	var n int
	require.NoError(t, directo.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM RDB$RELATION_FIELDS WHERE RDB$RELATION_NAME = 'MSP_VISITAS' AND RDB$FIELD_NAME = 'UPDATED_AT'`).Scan(&n))
	require.Equal(t, 1, n, "control positivo: MSP_VISITAS.UPDATED_AT existe en la desechable")
	e := &escenarioMarca{directo: directo, zona: 900000 + rand.IntN(90000), log: &bytes.Buffer{}, logMu: &sync.Mutex{}}
	t.Cleanup(func() {
		_, err := directo.ExecContext(context.Background(), `DELETE FROM MSP_VISITAS WHERE ZONA_CLIENTE_ID = ?`, e.zona)
		if err != nil {
			t.Errorf("limpieza MSP_VISITAS zona %d: %v", e.zona, err)
		}
	})
	return e
}

func (e *escenarioMarca) repo(pool *firebird.Pool, opts ...visitasfb.Opcion) *visitasfb.Repo {
	opts = append([]visitasfb.Opcion{
		visitasfb.WithRetrasoBajada(nIntegracion),
		visitasfb.WithLogger(slog.New(slog.NewTextHandler(logSeguro{mu: e.logMu, buf: e.log}, nil))),
	}, opts...)
	return visitasfb.New(pool, outbound.ProductionClock{}, opts...)
}

func (e *escenarioMarca) logs() string {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	return e.log.String()
}

func (e *escenarioMarca) visita(t *testing.T) *domain.Visita {
	t.Helper()
	ahora := time.Now().UTC()
	v, err := domain.NewVisita(domain.CrearVisitaParams{
		ID: uuid.New(), Cobrador: "Hernández López, Rosa (E-VIS-056)", CobradorID: 42,
		Fecha: ahora.Add(-time.Hour), FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209,
		TipoVisita: string(domain.TipoVisitaNoSeEncontraba), ZonaClienteID: e.zona, ClienteID: 11486,
		CreatedBy: uuid.New(), Now: ahora,
	})
	require.NoError(t, err)
	return v
}

// lector es la bajada de la Tarea 10 en miniatura: el predicado único, la
// marca segura del repo y el cursor par de CursorTrasPagina.
type lector struct {
	e      *escenarioMarca
	repo   *visitasfb.Repo
	cursor visitasfb.Cursor
	vistos map[string]time.Time
}

func (l *lector) leer(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	marca := l.repo.LeerMarcaSegura()
	desde := time.Now().UTC().Add(-24 * time.Hour)
	for {
		q := `SELECT FIRST 50 v.ID, v.UPDATED_AT FROM MSP_VISITAS v WHERE ` +
			visitasfb.PredicadoZonaParaPruebas("v") + ` AND v.UPDATED_AT <= ?`
		args := append(visitasfb.ArgsPredicadoParaPruebas(l.e.zona, desde), firebird.ToWallClock(marca.Upper))
		if l.cursor.UpdatedAt != nil {
			q += ` AND (v.UPDATED_AT > ? OR (v.UPDATED_AT = ? AND v.ID > ?))`
			c := firebird.ToWallClock(*l.cursor.UpdatedAt)
			after := ""
			if l.cursor.AfterID != nil {
				after = *l.cursor.AfterID
			}
			args = append(args, c, c, after)
		}
		q += ` ORDER BY v.UPDATED_AT, v.ID`
		var ultima *visitasfb.PosicionCursor
		n := 0
		require.NoError(t, firebird.RunInReadTx(ctx, l.e.directo.DB, func(ctx context.Context) error {
			rows, err := firebird.GetQuerier(ctx, l.e.directo.DB).QueryContext(ctx, q, args...)
			if err != nil {
				return err
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var id string
				var raw any
				if err := rows.Scan(&id, &raw); err != nil {
					return err
				}
				u, err := firebird.ScanUTCTime(raw)
				if err != nil {
					return err
				}
				id = strings.TrimSpace(id)
				l.vistos[id] = u
				ultima = &visitasfb.PosicionCursor{UpdatedAt: u, ID: id}
				n++
			}
			return rows.Err()
		}))
		nuevo, err := visitasfb.CursorTrasPagina(l.cursor, ultima, marca)
		require.NoError(t, err)
		if nuevo.AfterID != nil {
			l.cursor = nuevo
		}
		if n < 50 {
			return
		}
	}
}

// leerHasta corre el lector hasta que cond se cumple o pasa el plazo.
func (l *lector) leerHasta(t *testing.T, plazo time.Duration, cond func() bool) bool {
	t.Helper()
	fin := time.Now().Add(plazo)
	for time.Now().Before(fin) {
		l.leer(t)
		if cond() {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func (e *escenarioMarca) updatedAt(t *testing.T, id uuid.UUID) time.Time {
	t.Helper()
	var raw any
	require.NoError(t, e.directo.QueryRowContext(context.Background(),
		`SELECT UPDATED_AT FROM MSP_VISITAS WHERE ID = ?`, id.String()).Scan(&raw))
	u, err := firebird.ScanUTCTime(raw)
	require.NoError(t, err)
	return u
}

// TestIntegracion_EVIS056_TransaccionInactivaYCommitTardioSeEntrega es la
// prueba de dos conexiones de la regla 2 (la reestampa está APAGADA para
// aislarla): T1 estampa e inserta y se queda inactiva (MON$STATE = 0,
// E-VIS-043) más de N; T2 inserta después y confirma; el lector entrega T2 y
// su cursor pasa la estampa de T1. Cuando T1 por fin confirma, la
// autocomprobación ve su estampa vieja, revierte y reintenta con una nueva:
// el lector la entrega. Sin la regla 2, T1 confirma por debajo del cursor y
// se pierde (rojo al revertir).
func TestIntegracion_EVIS056_TransaccionInactivaYCommitTardioSeEntrega(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	repo := e.repo(e.directo, visitasfb.WithSinReestampaParaPruebas())
	l := &lector{e: e, repo: e.repo(e.directo), vistos: map[string]time.Time{}}
	v1, v2 := e.visita(t), e.visita(t)

	escrito, soltar := make(chan struct{}), make(chan struct{})
	var intentos atomic.Int32
	errT1 := make(chan error, 1)
	go func() {
		errT1 <- repo.RunInTx(context.Background(), func(ctx context.Context) error {
			if err := repo.Insert(ctx, v1); err != nil {
				return err
			}
			if intentos.Add(1) == 1 {
				close(escrito)
				<-soltar // T1 inactiva con su fila escrita y sin confirmar
			}
			return nil
		})
	}()
	<-escrito
	time.Sleep(10 * time.Millisecond) // t2 > t1
	require.NoError(t, repo.Insert(context.Background(), v2))
	t2 := e.updatedAt(t, v2.ID())

	require.True(t, l.leerHasta(t, 3*nIntegracion, func() bool { _, ok := l.vistos[v2.ID().String()]; return ok }),
		"control: el lector entrega T2")
	require.NotNil(t, l.cursor.UpdatedAt)
	require.False(t, l.cursor.UpdatedAt.Before(t2), "control: el cursor ya pasó la estampa de T1")
	_, vioT1 := l.vistos[v1.ID().String()]
	require.False(t, vioT1, "control: T1 sigue sin confirmar")

	close(soltar)
	require.NoError(t, <-errT1)
	assert.Equal(t, int32(2), intentos.Load(), "E-VIS-056: la autocomprobación revirtió y reintentó")
	assert.True(t, e.updatedAt(t, v1.ID()).After(t2), "E-VIS-056: el reintento estampó de nuevo, después de T2")
	assert.True(t, l.leerHasta(t, 3*nIntegracion, func() bool { _, ok := l.vistos[v1.ID().String()]; return ok }),
		"E-VIS-056: el lector entrega la visita del commit tardío")
	assert.Contains(t, e.logs(), "motivo=estampa_vieja")
}

// proxyRetieneCommit retiene en el cable el siguiente op_commit después de
// armarse hasta que la prueba cierra soltar, y luego lo deja pasar: el COMMIT
// aterriza tarde y el cliente recibe la respuesta tarde, sin error (no es
// commit incierto). retenido se cierra cuando el COMMIT quedó retenido.
type proxyRetieneCommit struct {
	ln       net.Listener
	upstream string
	soltar   chan struct{}
	retenido chan struct{}
	armado   atomic.Bool
	retuvo   atomic.Bool
}

func nuevoProxyRetieneCommit(t *testing.T, upstream string) *proxyRetieneCommit {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	p := &proxyRetieneCommit{ln: ln, upstream: upstream, soltar: make(chan struct{}), retenido: make(chan struct{})}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.atender(c)
		}
	}()
	return p
}

func (p *proxyRetieneCommit) atender(c net.Conn) {
	var d net.Dialer
	u, err := d.DialContext(context.Background(), "tcp", p.upstream)
	if err != nil {
		_ = c.Close()
		return
	}
	go func() {
		buf := make([]byte, 65536)
		for {
			n, err := u.Read(buf)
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
			if esCommit(trozo) && p.armado.CompareAndSwap(true, false) {
				p.retuvo.Store(true)
				close(p.retenido)
				<-p.soltar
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

// TestIntegracion_EVIS056_CommitLentoTrasLaAutocomprobacionSeReestampa es la
// prueba de la regla 3: T1 pasa la autocomprobación con su estampa fresca y
// su COMMIT se queda retenido en el cable por un intermediario. Mientras, T2
// confirma y el lector pasa la estampa de T1; solo entonces, y pasados N/2
// desde la estampa, se suelta el COMMIT. Al regresar el
// COMMIT, la estampa ya tiene N/2: se reestampa en una transacción nueva y el
// lector la entrega. Sin la regla 3 se pierde (rojo al revertir); la regla 2
// no puede verlo, porque su comprobación pasó antes del COMMIT.
func TestIntegracion_EVIS056_CommitLentoTrasLaAutocomprobacionSeReestampa(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	cfg := fbtestutil.TestFirebirdConfig(t)
	proxy := nuevoProxyRetieneCommit(t, fmt.Sprintf("%s:%d", cfg.Host, cfg.Port))
	cfg.Host, cfg.Port = "127.0.0.1", proxy.puerto()
	cfg.WireCrypt = false // el proxy lee el opcode del paquete
	cfg.PoolSize = 4
	lento, err := firebird.New(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = lento.Close() })

	repo := e.repo(lento)
	l := &lector{e: e, repo: e.repo(e.directo), vistos: map[string]time.Time{}}
	v1, v2 := e.visita(t), e.visita(t)

	errT1 := make(chan error, 1)
	go func() {
		errT1 <- repo.RunInTx(context.Background(), func(ctx context.Context) error {
			if err := repo.Insert(ctx, v1); err != nil {
				return err
			}
			proxy.armado.Store(true) // el COMMIT que sigue se retiene
			return nil
		})
	}()
	select {
	case <-proxy.retenido: // T1 estampó, pasó la autocomprobación y mandó el COMMIT
	case err := <-errT1:
		t.Fatalf("T1 terminó sin que se retuviera su COMMIT: %v", err)
	}
	retenidoEn := time.Now()
	require.NoError(t, e.repo(e.directo).Insert(context.Background(), v2))
	t2 := e.updatedAt(t, v2.ID())
	require.True(t, l.leerHasta(t, 3*nIntegracion, func() bool { _, ok := l.vistos[v2.ID().String()]; return ok }),
		"control: el lector entrega T2 mientras el COMMIT de T1 está retenido")
	require.False(t, l.cursor.UpdatedAt.Before(t2), "control: el cursor pasó la estampa de T1")
	// La estampa de T1 es anterior a retenidoEn; esperar N/2 desde ahí es una
	// cota inferior segura para que el regreso del COMMIT la vea vieja.
	if falta := nIntegracion/2 + 100*time.Millisecond - time.Since(retenidoEn); falta > 0 {
		time.Sleep(falta)
	}
	close(proxy.soltar)

	require.NoError(t, <-errT1, "el COMMIT retenido llega bien, tarde")
	require.True(t, proxy.retuvo.Load(), "control: el intermediario retuvo un op_commit")
	assert.True(t, e.updatedAt(t, v1.ID()).After(t2), "E-VIS-056: la reestampa movió UPDATED_AT después de T2")
	assert.True(t, l.leerHasta(t, 3*nIntegracion, func() bool { _, ok := l.vistos[v1.ID().String()]; return ok }),
		"E-VIS-056: el lector entrega la visita del COMMIT lento")
	assert.Contains(t, e.logs(), "visitas.escritura.reestampada")
}

func (p *proxyRetieneCommit) puerto() int {
	addr, _ := p.ln.Addr().(*net.TCPAddr)
	return addr.Port
}

// TestIntegracion_EVIS056_BloqueoSeCortaEnNCuartosYSeReintenta mide que el
// statement timeout de N/4 corta de verdad una espera por bloqueo en
// Firebird: otra conexión tiene insertada, sin confirmar, la misma visita;
// el Insert espera por la llave, el servidor lo corta a ~1 s
// (bloqueo_tiempo_agotado), se reintenta y, cuando la otra revierte (después
// del corte, barrera), entra.
// Sin el timeout el Insert espera todo el bloqueo y no hay reintento por
// bloqueo (rojo al revertir).
func TestIntegracion_EVIS056_BloqueoSeCortaEnNCuartosYSeReintenta(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	repo := e.repo(e.directo)
	v := e.visita(t)

	ctx := context.Background()
	bloqueo, err := e.directo.BeginTx(ctx, nil)
	require.NoError(t, err)
	_, err = bloqueo.ExecContext(ctx,
		`INSERT INTO MSP_VISITAS (ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG, TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, UPDATED_AT)
		 VALUES (?, 'bloqueo', 42, ?, 87327, 19.4, -99.1, 'No se encontraba', ?, 11486, ?)`,
		v.ID().String(), firebird.ToWallClock(time.Now().UTC().Add(-time.Hour)), e.zona+1, firebird.ToWallClock(time.Now().UTC()))
	require.NoError(t, err)
	// Barrera: la otra conexión suelta la llave cuando el guardia ya registró
	// que el statement timeout cortó la espera (o a los 15 s, para que sin el
	// timeout la prueba termine roja en vez de colgarse).
	soltado := make(chan struct{})
	go func() {
		fin := time.Now().Add(15 * time.Second)
		for time.Now().Before(fin) && !strings.Contains(e.logs(), "motivo=bloqueo_tiempo_agotado") {
			time.Sleep(20 * time.Millisecond)
		}
		_ = bloqueo.Rollback()
		close(soltado)
	}()

	inicio := time.Now()
	require.NoError(t, repo.Insert(ctx, v))
	<-soltado
	t.Logf("E-VIS-056 Insert bloqueado terminó en %v; log: %s", time.Since(inicio), e.logs())
	assert.Contains(t, e.logs(), "motivo=bloqueo_tiempo_agotado", "E-VIS-056: el statement timeout cortó la espera")
	assert.Equal(t, v.ID().String(), func() string {
		var id string
		require.NoError(t, e.directo.QueryRowContext(ctx, `SELECT ID FROM MSP_VISITAS WHERE ID = ? AND ZONA_CLIENTE_ID = ?`, v.ID().String(), e.zona).Scan(&id))
		return strings.TrimSpace(id)
	}(), "la visita entró al reintentar")
}
