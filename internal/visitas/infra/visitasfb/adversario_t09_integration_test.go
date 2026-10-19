// Serial a propósito: con t.Parallel la carga extra de estas pruebas (120
// inserciones, esperas de N) corre junto a
// TestIntegracion_EVIS030_CommitTardioDosSegundosConservaElArchivo, cuyo
// control de tiempo falló 2 de 13 corridas con ellas en paralelo y 0 de 8 sin
// ellas (2026-10-18, base desechable).
//
//nolint:misspell,paralleltest // vocabulario en español; serial, ver arriba.
package visitasfb_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Adversario de la Tarea 9: la marca de bajada contra Firebird real ──────
//
// Mismo arnés que E-VIS-056 (nuevoEscenarioMarca: pool propio, desechable,
// N = 4 s, limpieza por zona sin descartar el error). Cada prueba fija un
// escenario: lo que hace HOY el código, con su control positivo. Las que
// muestran una pérdida no la arreglan: la dejan medida para el reporte.

// insertSinEstampaP1 es el INSERT del binario de producción P1 (main,
// internal/visitas/infra/visitasfb/repo.go:57-63): no conoce UPDATED_AT, así
// que la fila queda con NULL.
const insertSinEstampaP1 = `
INSERT INTO MSP_VISITAS (
	ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG,
	NOTA, TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, IMPTE_DOCTO_CC_ID
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func (e *escenarioMarca) insertarComoP1(t *testing.T, fecha time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := e.directo.ExecContext(context.Background(), insertSinEstampaP1,
		id.String(), "Ramírez Torres, Juana (adversario T9)", 42, firebird.ToWallClock(fecha), 87327,
		19.432608, -99.133209, nil, string(domain.TipoVisitaNoSeEncontraba), e.zona, 11486, nil)
	require.NoError(t, err)
	return id
}

// inventario es lo que verán el digest, los ids, el by-ids y la agenda: el
// predicado único SIN la marca (predicado.go: "nobody else writes this
// condition").
func (e *escenarioMarca) inventario(t *testing.T) map[string]bool {
	t.Helper()
	rows, err := e.directo.QueryContext(context.Background(),
		`SELECT v.ID FROM MSP_VISITAS v WHERE `+visitasfb.PredicadoZonaParaPruebas("v"),
		visitasfb.ArgsPredicadoParaPruebas(e.zona, time.Now().UTC().Add(-24*time.Hour))...)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	ids := map[string]bool{}
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		ids[strings.TrimSpace(id)] = true
	}
	require.NoError(t, rows.Err())
	return ids
}

func (e *escenarioMarca) updatedAtNulo(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	var raw any
	require.NoError(t, e.directo.QueryRowContext(context.Background(),
		`SELECT UPDATED_AT FROM MSP_VISITAS WHERE ID = ?`, id.String()).Scan(&raw))
	return raw == nil
}

// sentenciasDelRelleno corre scripts/visitas-relleno-updated-at.sh (Tarea 6)
// y devuelve sus UPDATE, acotados a la zona de la prueba para no tocar filas
// ajenas. El cuerpo del UPDATE es el del script, sin copiarlo a mano.
func sentenciasDelRelleno(t *testing.T, zona int) []string {
	t.Helper()
	hoy := time.Now().In(firebird.BusinessTZ())
	script := filepath.Join("..", "..", "..", "..", "scripts", "visitas-relleno-updated-at.sh")
	//nolint:gosec // G204: script del repo con fechas calculadas aquí.
	out, err := exec.CommandContext(context.Background(), "bash", script,
		hoy.AddDate(0, 0, -2).Format(time.DateOnly), hoy.AddDate(0, 0, 1).Format(time.DateOnly)).Output()
	require.NoError(t, err)
	var updates []string
	for _, s := range strings.Split(string(out), ";") {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "UPDATE MSP_VISITAS SET UPDATED_AT = FECHA") {
			updates = append(updates, s+" AND ZONA_CLIENTE_ID = "+strconv.Itoa(zona))
		}
	}
	require.NotEmpty(t, updates, "control positivo: el script generó tandas")
	return updates
}

func (e *escenarioMarca) correrRelleno(t *testing.T) int64 {
	t.Helper()
	var total int64
	for _, s := range sentenciasDelRelleno(t, e.zona) {
		res, err := e.directo.ExecContext(context.Background(), s)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		total += n
	}
	return total
}

// entregarFresca inserta una visita con la estampa del repo y lee hasta que
// el lector la entrega: deja el cursor del lector en "ahora − N".
func (e *escenarioMarca) entregarFresca(t *testing.T, l *lector) {
	t.Helper()
	v := e.visita(t)
	require.NoError(t, e.repo(e.directo).Insert(context.Background(), v))
	require.True(t, l.leerHasta(t, 3*nIntegracion, func() bool { _, ok := l.vistos[v.ID().String()]; return ok }),
		"control: el lector entrega la visita fresca")
	require.NotNil(t, l.cursor.UpdatedAt)
}

// TestIntegracion_EVIS060_FilaSinEstampaDelBinarioP1EsInvisibleParaLosTresCanales
//
// Spec §11: el paso 4 corre la migración 000067 y el relleno de UPDATED_AT;
// el paso 5 cambia el binario. Entre los dos sigue vivo el binario P1, que
// inserta sin UPDATED_AT. Una visita que entra en ese hueco DESPUÉS del
// relleno queda con NULL, y el predicado único (UPDATED_AT IS NOT NULL) la
// saca de los TRES canales a la vez —sync, digest/ids, by-ids— y de la
// agenda: el inventario de T10/T18 no la puede ver, porque usa el mismo
// predicado. Si después se repite el relleno, queda con UPDATED_AT = FECHA,
// por debajo del cursor ya entregado: el sync no la baja nunca y solo el
// inventario la rescata.
func TestIntegracion_EVIS060_FilaSinEstampaDelBinarioP1EsInvisibleParaLosTresCanales(t *testing.T) {
	e := nuevoEscenarioMarca(t)
	l := &lector{e: e, repo: e.repo(e.directo), vistos: map[string]time.Time{}}

	vieja := e.insertarComoP1(t, time.Now().UTC().Add(-time.Hour))
	require.True(t, e.updatedAtNulo(t, vieja), "control: el INSERT de P1 deja UPDATED_AT nulo")
	e.entregarFresca(t, l)

	_, bajo := l.vistos[vieja.String()]
	assert.False(t, bajo, "E-VIS-060: el sync no la entrega")
	assert.False(t, e.inventario(t)[vieja.String()],
		"E-VIS-060: el inventario (mismo predicado) tampoco: nadie la ve")

	require.Equal(t, int64(1), e.correrRelleno(t), "el relleno de T6 toca la fila")
	u := e.updatedAt(t, vieja)
	require.True(t, u.Before(*l.cursor.UpdatedAt),
		"E-VIS-060: el relleno la deja (%s) por debajo del cursor ya entregado (%s)", u, *l.cursor.UpdatedAt)
	l.leer(t)
	_, bajo = l.vistos[vieja.String()]
	assert.False(t, bajo, "E-VIS-060: tras el relleno el sync tampoco la baja")
	assert.True(t, e.inventario(t)[vieja.String()], "E-VIS-060: tras el relleno solo el inventario la ve")
}

// paginaEn lee UNA página de la bajada con el querier dado (en la
// transacción que el llamador eligió), la marca dada y el cursor dado.
func paginaEn(ctx context.Context, t *testing.T, q firebird.Querier, zona int, marca visitasfb.MarcaSegura,
	cur visitasfb.Cursor,
) ([]string, visitasfb.Cursor) {
	t.Helper()
	sqlText := `SELECT FIRST 50 v.ID, v.UPDATED_AT FROM MSP_VISITAS v WHERE ` +
		visitasfb.PredicadoZonaParaPruebas("v") + ` AND v.UPDATED_AT <= ?`
	args := append(visitasfb.ArgsPredicadoParaPruebas(zona, time.Now().UTC().Add(-24*time.Hour)),
		firebird.ToWallClock(marca.Upper))
	if cur.UpdatedAt != nil {
		sqlText += ` AND (v.UPDATED_AT > ? OR (v.UPDATED_AT = ? AND v.ID > ?))`
		c := firebird.ToWallClock(*cur.UpdatedAt)
		after := ""
		if cur.AfterID != nil {
			after = *cur.AfterID
		}
		args = append(args, c, c, after)
	}
	rows, err := q.QueryContext(ctx, sqlText+` ORDER BY v.UPDATED_AT, v.ID`, args...)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var ids []string
	var ultima *visitasfb.PosicionCursor
	for rows.Next() {
		var id string
		var raw any
		require.NoError(t, rows.Scan(&id, &raw))
		u, err := firebird.ScanUTCTime(raw)
		require.NoError(t, err)
		id = strings.TrimSpace(id)
		ids = append(ids, id)
		ultima = &visitasfb.PosicionCursor{UpdatedAt: u, ID: id}
	}
	require.NoError(t, rows.Err())
	nuevo, err := visitasfb.CursorTrasPagina(cur, ultima, marca)
	require.NoError(t, err)
	if nuevo.AfterID == nil {
		nuevo = cur
	}
	return ids, nuevo
}

// TestIntegracion_EVIS061_LectorEnSnapshotQueLeeLaMarcaDespuesPierdeElCommit
//
// La marca es segura si "ahora" se lee ANTES de la foto que ve la página.
// Con READ COMMITTED (RunInReadTx, read consistency de FB 4+) la foto es de
// la sentencia y se toma después: seguro. Con un snapshot (RunInSnapshotTx,
// el que usa el digest de pagos, ventfb/digest_query.go:39) la foto es del
// BEGIN: si la marca se lee más de N/2 después, un COMMIT que aterrizó tras
// el BEGIN y antes de que su estampa cumpliera N/2 (ninguna regla salta) no
// está en la foto, pero la marca ya pasa su estampa: el cursor la salta.
// Es un contrato para la bajada de T10 que E-VIS-056 no escribe.
func TestIntegracion_EVIS061_LectorEnSnapshotQueLeeLaMarcaDespuesPierdeElCommit(t *testing.T) {
	for _, c := range []struct {
		nombre   string
		snapshot bool
	}{{"snapshot con la marca leída tarde", true}, {"read committed (control)", false}} {
		t.Run(c.nombre, func(t *testing.T) {
			e := nuevoEscenarioMarca(t)
			repo := e.repo(e.directo)
			v1, v0 := e.visita(t), e.visita(t)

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
						<-soltar
					}
					return nil
				})
			}()
			<-escrito
			time.Sleep(20 * time.Millisecond)
			require.NoError(t, repo.Insert(context.Background(), v0)) // estampa posterior a t1, ya confirmada

			correr := firebird.RunInReadTx
			if c.snapshot {
				correr = firebird.RunInSnapshotTx
			}
			var ids []string
			var cur visitasfb.Cursor
			require.NoError(t, correr(context.Background(), e.directo.DB, func(ctx context.Context) error {
				q := firebird.GetQuerier(ctx, e.directo.DB)
				var tx int64
				if err := q.QueryRowContext(ctx, `SELECT CURRENT_TRANSACTION FROM RDB$DATABASE`).Scan(&tx); err != nil {
					return err
				}
				close(soltar) // T1 confirma DESPUÉS del BEGIN del lector, con su estampa fresca
				if err := <-errT1; err != nil {
					return err
				}
				t1 := e.updatedAt(t, v1.ID())
				for time.Now().UTC().Before(t1.Add(nIntegracion + 200*time.Millisecond)) {
					time.Sleep(50 * time.Millisecond)
				}
				ids, cur = paginaEn(ctx, t, q, e.zona, repo.LeerMarcaSegura(), visitasfb.Cursor{})
				return nil
			}))
			require.Equal(t, int32(1), intentos.Load(), "control: ninguna regla saltó (sin reintento)")
			require.NotContains(t, e.logs(), "reestampada", "control: sin reestampa")
			require.Contains(t, ids, v0.ID().String(), "control: la página entrega la visita ya confirmada")
			require.NotNil(t, cur.UpdatedAt)
			t1 := e.updatedAt(t, v1.ID())
			require.True(t, cur.UpdatedAt.After(t1), "control: el cursor pasó la estampa de T1")

			// Siguiente página, con el cursor recibido, como haría el teléfono.
			var despues []string
			require.NoError(t, firebird.RunInReadTx(context.Background(), e.directo.DB, func(ctx context.Context) error {
				despues, _ = paginaEn(ctx, t, firebird.GetQuerier(ctx, e.directo.DB), e.zona,
					repo.LeerMarcaSegura(), cur)
				return nil
			}))
			entregada := containsStr(ids, v1.ID().String()) || containsStr(despues, v1.ID().String())
			if c.snapshot {
				assert.False(t, entregada, "E-VIS-061: con snapshot y la marca leída tarde, T1 se pierde")
			} else {
				assert.True(t, entregada, "E-VIS-061 control: con READ COMMITTED la página entrega T1")
			}
		})
	}
}

func containsStr(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// TestIntegracion_EVIS064_ReenvioIdempotenteNoReestampa
//
// Si la reestampa no corrió (el proceso murió entre el COMMIT y la
// reestampa, o la reestampa falló: visitas.escritura.reestampa_fallida) la
// fila queda con una estampa por debajo del cursor. El teléfono, que no vio
// respuesta, reenvía: el reenvío igual no escribe nada (reenvio.go "igual"),
// así que tampoco repara la estampa. La fila está en el predicado: el
// inventario la ve; la bajada no. Mismo hueco declarado que el commit
// ambiguo; aquí se fija que el reenvío no lo cierra.
func TestIntegracion_EVIS064_ReenvioIdempotenteNoReestampa(t *testing.T) {
	e := nuevoEscenarioMarca(t)
	l := &lector{e: e, repo: e.repo(e.directo), vistos: map[string]time.Time{}}
	e.entregarFresca(t, l)

	repo := e.repo(e.directo)
	in := app.RegistrarVisitaInput{
		ID: uuid.New(), Cobrador: "Morales Díaz, Carmen (adversario T9)", CobradorID: 42,
		Fecha: time.Now().UTC().Add(-time.Hour), FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209,
		TipoVisita: string(domain.TipoVisitaNoSeEncontraba), ZonaClienteID: e.zona, ClienteID: 11486,
	}
	svc := app.NewService(repo, outbound.ProductionClock{})
	_, err := svc.RegistrarVisita(context.Background(), in, uuid.New())
	require.NoError(t, err)
	// El COMMIT aterrizó tarde y la reestampa no corrió: estampa debajo del cursor.
	vieja := l.cursor.UpdatedAt.Add(-time.Second)
	_, err = e.directo.ExecContext(context.Background(), `UPDATE MSP_VISITAS SET UPDATED_AT = ? WHERE ID = ?`,
		firebird.ToWallClock(vieja), in.ID.String())
	require.NoError(t, err)
	antes := e.updatedAt(t, in.ID)

	v, err := domain.NewVisita(domain.CrearVisitaParams{
		ID: in.ID, Cobrador: in.Cobrador, CobradorID: in.CobradorID, Fecha: in.Fecha, FormaCobroID: in.FormaCobroID,
		Lat: in.Lat, Lng: in.Lng, TipoVisita: in.TipoVisita, ZonaClienteID: in.ZonaClienteID, ClienteID: in.ClienteID,
		CreatedBy: uuid.New(), Now: time.Now().UTC(),
	})
	require.NoError(t, err)
	require.ErrorIs(t, repo.Insert(context.Background(), v), domain.ErrVisitaYaExiste, "control: el id ya existe")
	_, err = svc.RegistrarVisita(context.Background(), in, uuid.New())
	require.NoError(t, err, "el reenvío responde éxito")

	assert.True(t, e.updatedAt(t, in.ID).Equal(antes), "E-VIS-064: el reenvío no mueve UPDATED_AT")
	l.leer(t)
	_, bajo := l.vistos[in.ID.String()]
	assert.False(t, bajo, "E-VIS-064: la bajada no la entrega")
	assert.True(t, e.inventario(t)[in.ID.String()], "E-VIS-064: el inventario sí la ve")
}

// relojEmpatado estampa siempre el mismo instante: varias visitas con
// UPDATED_AT empatado, como el grupo del incidente 1 de COBRANZA-SYNC.md §2.
type relojEmpatado struct{ t time.Time }

func (r relojEmpatado) Now() time.Time { return r.t }

// TestIntegracion_EVIS065_EmpateEnLaFronteraDePaginaYRellenoCASDeFilaLegada
//
// Dos escenarios sin hallazgo, con su control:
//   - 120 visitas con la MISMA estampa cruzan dos fronteras de página (50):
//     el cursor par las entrega todas, una vez cada una, y CursorTrasPagina
//     no ve retroceso (el orden de ID de Firebird coincide con el de Go).
//   - RellenarCompromiso (CAS) sobre una fila legada con UPDATED_AT nulo la
//     estampa (entra a la bajada) y el relleno de T6 ya no la pisa con FECHA.
func TestIntegracion_EVIS065_EmpateEnLaFronteraDePaginaYRellenoCASDeFilaLegada(t *testing.T) {
	e := nuevoEscenarioMarca(t)
	fija := time.Now().UTC().Add(-nIntegracion - 2*time.Second).Truncate(time.Millisecond)
	empatado := visitasfb.New(e.directo, relojEmpatado{fija}, visitasfb.WithRetrasoBajada(nIntegracion))
	esperadas := map[string]bool{}
	for range 120 {
		v := e.visita(t)
		require.NoError(t, empatado.Insert(context.Background(), v))
		esperadas[v.ID().String()] = true
	}
	l := &lector{e: e, repo: e.repo(e.directo), vistos: map[string]time.Time{}}
	l.leer(t)
	for id := range esperadas {
		_, ok := l.vistos[id]
		assert.True(t, ok, "E-VIS-065: empatada %s entregada", id)
	}
	assert.Len(t, l.vistos, 120)

	legada := e.insertarComoP1(t, time.Now().UTC().Add(-time.Hour))
	require.True(t, e.updatedAtNulo(t, legada), "control: legada nula")
	fecha := time.Now().In(firebird.BusinessTZ()).AddDate(0, 0, 3).Format(time.DateOnly)
	monto := int64(15000)
	p, err := domain.NuevaPromesa(nil, &fecha, &monto)
	require.NoError(t, err)
	n, err := e.repo(e.directo).RellenarCompromiso(context.Background(), legada, p, nil)
	require.NoError(t, err)
	require.Equal(t, int64(1), n, "control: el CAS afectó la fila")
	require.False(t, e.updatedAtNulo(t, legada), "E-VIS-065: el CAS estampó la fila legada")
	estampa := e.updatedAt(t, legada)
	assert.Equal(t, int64(0), e.correrRelleno(t), "E-VIS-065: el relleno no pisa la estampa del CAS")
	assert.True(t, e.updatedAt(t, legada).Equal(estampa))
	assert.True(t, l.leerHasta(t, 3*nIntegracion, func() bool { _, ok := l.vistos[legada.String()]; return ok }),
		"E-VIS-065: la fila legada rellenada por CAS se entrega")
}
