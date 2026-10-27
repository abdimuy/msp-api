//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Contrato E-VIS-061 en los cuatro canales de la bajada ───────────────────
//
// El contrato: la marca se lee ANTES del BEGIN, o la página se lee en READ
// COMMITTED. Lo prohibido es la combinación de las dos fallas: un snapshot
// abierto ANTES de leer la marca, porque un commit que aterriza entre el
// BEGIN y la marca queda fuera del snapshot aunque la marca ya pasó su
// estampa (E-VIS-061, MEDIDO por el adversario de T9).
//
// relojQueConfirma hace observable ese orden: cada vez que el canal lee "ahora"
// (la marca), confirma en OTRA conexión una visita con UPDATED_AT una hora por
// debajo de la marca, y solo entonces devuelve la hora.
//   - Marca antes del BEGIN: la fila ya estaba confirmada al abrir la página →
//     el canal la entrega, en snapshot o en READ COMMITTED.
//   - Marca dentro de una transacción READ COMMITTED: la sentencia ve el commit
//     → la entrega.
//   - Marca dentro de un snapshot: el snapshot no ve el commit → NO la entrega
//     y la prueba se pone roja.
// CONFIRMA FILAS: misma guarda y limpieza por zona que E-VIS-056
// (nuevoEscenarioMarca).

type relojQueConfirma struct {
	t    *testing.T
	e    *escenarioMarca
	mu   sync.Mutex
	ids  []uuid.UUID
	vivo bool
	// proximo, si no es nil, es el id de la fila que confirma la siguiente
	// lectura (by-ids necesita pedirlo antes de que exista).
	proximo *uuid.UUID
}

func (r *relojQueConfirma) Now() time.Time {
	ahora := time.Now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.vivo {
		return ahora
	}
	id := uuid.New()
	if r.proximo != nil {
		id, r.proximo = *r.proximo, nil
	}
	_, err := r.e.directo.ExecContext(context.Background(),
		`INSERT INTO MSP_VISITAS (ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG, TIPO_VISITA, ZONA_CLIENTE_ID, CLIENTE_ID, UPDATED_AT)
		 VALUES (?, 'Ortiz Salas, Marta (E-VIS-061)', 42, ?, 87327, 19.4, -99.1, 'No se encontraba', ?, 11486, ?)`,
		id.String(), firebird.ToWallClock(ahora.Add(-2*time.Hour)), r.e.zona, firebird.ToWallClock(ahora.Add(-time.Hour)))
	if err != nil {
		r.t.Errorf("relojQueConfirma: %v", err)
	}
	r.ids = append(r.ids, id)
	return ahora
}

// armar confirma una fila en la siguiente lectura del reloj y devuelve cuántas
// van confirmadas antes.
func (r *relojQueConfirma) armar() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.vivo = true
	return len(r.ids)
}

// confirmadaEnLaLectura apaga el reloj y devuelve la fila que confirmó la
// lectura armada (exactamente una).
func (r *relojQueConfirma) confirmadaEnLaLectura(t *testing.T, antes int) string {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.vivo = false
	require.Len(t, r.ids, antes+1, "control: el canal leyó la marca exactamente una vez")
	return r.ids[antes].String()
}

// TestIntegracion_EVIS061_LosCuatroCanalesLeenLaMarcaAntesDelSnapshot: cada
// canal (y la lectura de visitas de la agenda, E-VIS-069) entrega la visita confirmada en el instante en que leyó la marca. Rojo
// si cualquiera abre un snapshot antes de leerla.
func TestIntegracion_EVIS061_LosCuatroCanalesLeenLaMarcaAntesDelSnapshot(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	reloj := &relojQueConfirma{t: t, e: e}
	repo := visitasfb.New(e.directo, reloj, visitasfb.WithRetrasoBajada(nIntegracion))
	ctx := context.Background()
	desde := time.Now().UTC().Add(-48 * time.Hour)

	antes := reloj.armar()
	p, err := repo.SyncPorZona(ctx, e.zona, desde, outbound.CursorBajada{}, 100)
	require.NoError(t, err)
	id := reloj.confirmadaEnLaLectura(t, antes)
	var delSync []string
	for _, it := range p.Items {
		delSync = append(delSync, it.IDCrudo)
	}
	assert.Contains(t, delSync, id, "E-VIS-061: el sync entrega el commit que aterrizó al leer la marca")

	antes = reloj.armar()
	inv, err := repo.DigestZona(ctx, e.zona, desde)
	require.NoError(t, err)
	id = reloj.confirmadaEnLaLectura(t, antes)
	var delDigest []string
	for _, en := range inv.Entradas {
		delDigest = append(delDigest, en.IDCrudo)
	}
	assert.Contains(t, delDigest, id, "E-VIS-061: el digest lo cuenta")

	antes = reloj.armar()
	ids, _, err := repo.IDsZona(ctx, e.zona, desde, "", 100)
	require.NoError(t, err)
	id = reloj.confirmadaEnLaLectura(t, antes)
	assert.Contains(t, ids, id, "E-VIS-061: ids lo lista")

	// by-ids pide un id que todavía no existe: el reloj lo confirma, con ese
	// id, al leer la marca.
	pedido := uuid.New()
	reloj.mu.Lock()
	reloj.proximo = &pedido
	reloj.mu.Unlock()
	antes = reloj.armar()
	filas, err := repo.ByIDsZona(ctx, e.zona, desde, []string{pedido.String()})
	require.NoError(t, err)
	id = reloj.confirmadaEnLaLectura(t, antes)
	require.Equal(t, pedido.String(), id)
	var delByIDs []string
	for _, f := range filas {
		delByIDs = append(delByIDs, f.IDCrudo)
	}
	assert.Contains(t, delByIDs, id, "E-VIS-061: by-ids lo rescata")

	// La agenda del servidor (Tarea 11, E-VIS-069) lee las visitas con el
	// mismo contrato.
	antes = reloj.armar()
	deAgenda, err := repo.VisitasDeAgenda(ctx, e.zona, desde)
	require.NoError(t, err)
	id = reloj.confirmadaEnLaLectura(t, antes)
	var idsAgenda []string
	for _, f := range deAgenda {
		idsAgenda = append(idsAgenda, f.IDCrudo)
	}
	assert.Contains(t, idsAgenda, id, "E-VIS-061: la agenda deriva sobre el commit que aterrizó al leer la marca")
}
