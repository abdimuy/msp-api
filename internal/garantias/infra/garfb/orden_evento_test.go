//nolint:paralleltest // Firebird integration tests must run serially.
package garfb_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nakagami/firebirdsql"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garfb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// Pruebas de ORDEN_EVENTO (migración 000073): el número de cada evento dentro
// de su folio lo asigna Go y es lo que desempata la línea de tiempo cuando
// las dos marcas de tiempo coinciden.

// insertarEventoConOrden skips the aggregate on purpose: the tests below need
// to choose the physical write order, the ID and ORDEN_EVENTO independently,
// and a domain event carries a fresh random ID and the clock times.
const insertarEventoConOrden = `
INSERT INTO MSP_GA_EVENTO (
	ID, GARANTIA_ID, TIPO, USUARIO,
	CREATED_AT, DEVICE_CREATED_AT, CLAVE_IDEMPOTENCIA, ORDEN_EVENTO
) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`

// abrirFolioDePrueba creates a folio through the repository, as production
// does, and returns it.
func abrirFolioDePrueba(ctx context.Context, t *testing.T, pool *firebird.Pool, now time.Time) *domain.Garantia {
	t.Helper()

	numero, err := garfb.NewFolioGenerator(pool).Siguiente(ctx)
	require.NoError(t, err)

	folio, err := domain.NewFolio(numero)
	require.NoError(t, err)

	origen, err := domain.ParseOrigenFolio("piso")
	require.NoError(t, err)

	g, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
		Folio:       folio,
		Origen:      origen,
		Description: "Garantía para probar el orden de eventos",
		AbiertoPor:  "ruben",
		Now:         now,
		Actor: domain.ActorParams{
			Usuario:           "ruben",
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now,
		},
	})
	require.NoError(t, err)
	require.NoError(t, garfb.NewGarantiaRepo(pool).Crear(ctx, g))

	return g
}

// ordenesDelFolio returns ORDEN_EVENTO of every event of the folio in write
// order of the number itself (NULL as -1), straight from the table.
func ordenesDelFolio(ctx context.Context, t *testing.T, pool *firebird.Pool, garantiaID uuid.UUID) []int {
	t.Helper()

	rows, err := firebird.GetQuerier(ctx, pool.DB).QueryContext(ctx,
		`SELECT COALESCE(ORDEN_EVENTO, -1) FROM MSP_GA_EVENTO
		  WHERE GARANTIA_ID = ? ORDER BY ORDEN_EVENTO`, garantiaID.String())
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	var out []int
	for rows.Next() {
		var orden int
		require.NoError(t, rows.Scan(&orden))
		out = append(out, orden)
	}
	require.NoError(t, rows.Err())

	return out
}

// TestEventoRepo_OrdenEventoAunqueSeInsertenDesordenadas: con las dos marcas
// de tiempo empatadas, la línea de tiempo sale por ORDEN_EVENTO, no por el
// orden físico de escritura ni por ID. Las filas se escriben 3, 1, 2 y los IDs
// están elegidos para que el orden por ID (y el físico) dé otra cosa. Con el
// desempate viejo (RDB$DB_KEY) sale 3, 1, 2; con sólo ID sale 2, 3, 1.
func TestEventoRepo_OrdenEventoAunqueSeInsertenDesordenadas(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	eventoRepo := garfb.NewEventoRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
		g := abrirFolioDePrueba(ctx, t, pool, now)

		// Cada fila: el número que lleva y su ID, en el orden físico en que se
		// escriben.
		escritura := []struct {
			orden int
			id    string
		}{
			{3, "00000000-0000-4000-8000-000000000003"},
			{1, "ffffffff-ffff-4fff-8fff-ffffffffff01"},
			{2, "00000000-0000-4000-8000-000000000002"},
		}
		instante := now.Add(time.Hour)
		wall := firebird.ToWallClock(instante)
		q := firebird.GetQuerier(ctx, pool.DB)

		// El folio recién abierto ya tiene su evento 1; los de la prueba
		// siguen después para no chocar con él.
		const base = 100
		for _, fila := range escritura {
			_, err := q.ExecContext(ctx, insertarEventoConOrden,
				fila.id, g.ID().String(), string(domain.TipoEventoNota), "ruben",
				wall, wall, uuid.NewString(), base+fila.orden)
			require.NoError(t, err)
		}

		eventos, err := eventoRepo.ListarPorGarantia(ctx, g.ID())
		require.NoError(t, err)

		var empatados []string
		for _, e := range eventos {
			if e.DeviceCreatedAt().Equal(instante) {
				empatados = append(empatados, e.ID().String())
			}
		}

		require.Equal(t, []string{
			"ffffffff-ffff-4fff-8fff-ffffffffff01",
			"00000000-0000-4000-8000-000000000002",
			"00000000-0000-4000-8000-000000000003",
		}, empatados, "con las marcas empatadas manda ORDEN_EVENTO")
	})
}

// TestEventoRepo_FilasViejasSinOrdenVanPrimeroYPorID fija el desempate de las
// filas anteriores a la 000073 (ORDEN_EVENTO NULL): en un empate de las dos
// marcas van antes que las numeradas y, entre ellas, por ID.
func TestEventoRepo_FilasViejasSinOrdenVanPrimeroYPorID(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	eventoRepo := garfb.NewEventoRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
		g := abrirFolioDePrueba(ctx, t, pool, now)

		instante := now.Add(time.Hour)
		wall := firebird.ToWallClock(instante)
		q := firebird.GetQuerier(ctx, pool.DB)

		// Orden físico: numerada, vieja con ID alto, vieja con ID bajo.
		filas := []struct {
			id    string
			orden any
		}{
			{"00000000-0000-4000-8000-0000000000aa", 50},
			{"cccccccc-cccc-4ccc-8ccc-cccccccccccc", nil},
			{"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", nil},
		}
		for _, f := range filas {
			_, err := q.ExecContext(ctx, insertarEventoConOrden,
				f.id, g.ID().String(), string(domain.TipoEventoNota), "ruben",
				wall, wall, uuid.NewString(), f.orden)
			require.NoError(t, err)
		}

		eventos, err := eventoRepo.ListarPorGarantia(ctx, g.ID())
		require.NoError(t, err)

		var empatados []string
		for _, e := range eventos {
			if e.DeviceCreatedAt().Equal(instante) {
				empatados = append(empatados, e.ID().String())
			}
		}

		require.Equal(t, []string{
			"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
			"cccccccc-cccc-4ccc-8ccc-cccccccccccc",
			"00000000-0000-4000-8000-0000000000aa",
		}, empatados)
	})
}

// TestEventoRepo_FilasViejasEmpatadasSalenPorIDAscendente fija la última llave
// del ORDER BY: varias filas viejas (ORDEN_EVENTO NULL) del mismo folio, con
// DEVICE_CREATED_AT y CREATED_AT idénticos, salen por ID ascendente. Se
// escriben con los IDs en orden descendente.
//
// Los IDs son UUID con dígitos revueltos a propósito, no secuenciales. Medido
// en Firebird local (2026-12-03): sin la llave ID, un empate no sale en el
// orden de escritura sino en el que deja el sort con los bytes del resto del
// registro, y con IDs secuenciales (10000000-…, 20000000-…) eso coincidía con
// el orden por ID en cualquier orden de escritura, así que la prueba pasaba
// sin la llave. Con estos diez IDs el orden sin la llave ya no es el correcto.
func TestEventoRepo_FilasViejasEmpatadasSalenPorIDAscendente(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	eventoRepo := garfb.NewEventoRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		now := time.Date(2026, 12, 3, 13, 0, 0, 0, time.UTC)
		g := abrirFolioDePrueba(ctx, t, pool, now)

		instante := now.Add(time.Hour)
		wall := firebird.ToWallClock(instante)
		q := firebird.GetQuerier(ctx, pool.DB)

		// En orden ascendente de ID, que es como deben salir.
		esperados := []string{
			"06cff493-a6df-4766-b647-07d490669d36",
			"1f76ff27-ba23-43dd-be32-ff649af7eec9",
			"25413810-4f73-45ca-8532-a352c56ca71d",
			"2beb8f1b-7a46-4676-86b8-f937b9e07859",
			"3c327cbe-7ee1-498f-aff8-01dc32c95fe9",
			"679f9ca5-1c2c-4b4c-b53c-09ca234b0df7",
			"6cce7011-b6cb-4715-9e8d-ce632344e39a",
			"80ca4851-2ea6-4c36-8361-3216d7587c2a",
			"83fecdb8-bacd-4304-9212-c5fe7d1e971b",
			"8c03f546-c10f-4189-9b5b-86280cbcded8",
		}

		// Orden físico: del ID mayor al menor.
		for i := len(esperados) - 1; i >= 0; i-- {
			_, err := q.ExecContext(ctx, insertarEventoConOrden,
				esperados[i], g.ID().String(), string(domain.TipoEventoNota), "ruben",
				wall, wall, uuid.NewString(), nil)
			require.NoError(t, err)
		}

		eventos, err := eventoRepo.ListarPorGarantia(ctx, g.ID())
		require.NoError(t, err)

		var empatados []string
		for _, e := range eventos {
			if e.DeviceCreatedAt().Equal(instante) {
				empatados = append(empatados, e.ID().String())
			}
		}

		require.Equal(t, esperados, empatados,
			"filas viejas con las dos marcas empatadas salen por ID ascendente")
	})
}

// TestGarantiaRepo_DosGuardadosNumeranSinHuecosNiDuplicados: Crear numera
// desde 1 y cada Guardar sigue después del máximo del folio, también cuando un
// mismo Guardar escribe varios eventos. Al final los números son exactamente
// 1..N y la línea de tiempo (con todas las marcas empatadas) sale en el orden
// en que el agregado aplicó los eventos.
func TestGarantiaRepo_DosGuardadosNumeranSinHuecosNiDuplicados(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := garfb.NewGarantiaRepo(pool)
	eventoRepo := garfb.NewEventoRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		now := time.Date(2026, 12, 3, 11, 0, 0, 0, time.UTC)
		g := abrirFolioDePrueba(ctx, t, pool, now)

		iniciales := ordenesDelFolio(ctx, t, pool, g.ID())
		require.NotEmpty(t, iniciales)

		claves := make([]string, 0, 4)
		for guardado := range 2 {
			cargada, err := repo.ObtenerParaActualizar(ctx, g.ID())
			require.NoError(t, err)

			for i := range 2 {
				articuloID := 993000 + guardado*10 + i
				clave := uuid.NewString()
				claves = append(claves, clave)
				require.NoError(t, cargada.AgregarArticulo(
					domain.AgregarArticuloParams{
						ArticuloID:  &articuloID,
						Clave:       fmt.Sprintf("ORD-%d-%d", guardado, i),
						Description: "Artículo para numerar eventos",
					},
					domain.ActorParams{
						Usuario:           "ruben",
						ClaveIdempotencia: clave,
						DeviceCreatedAt:   now,
					},
					now,
				))
			}

			require.NoError(t, repo.Guardar(ctx, cargada))
		}

		ordenes := ordenesDelFolio(ctx, t, pool, g.ID())
		esperados := make([]int, len(iniciales)+len(claves))
		for i := range esperados {
			esperados[i] = i + 1
		}
		require.Equal(t, esperados, ordenes, "1..N sin huecos, sin duplicados y sin NULL")

		eventos, err := eventoRepo.ListarPorGarantia(ctx, g.ID())
		require.NoError(t, err)

		var agregados []string
		for _, e := range eventos {
			if e.Tipo() == domain.TipoEventoArticuloAgregado {
				agregados = append(agregados, e.ClaveIdempotencia())
			}
		}
		require.Equal(t, claves, agregados, "la línea de tiempo respeta el orden en que se escribieron")
	})
}

// TestMigracion000073_UniqueRechazaOrdenDuplicado: dos eventos del mismo folio
// no pueden llevar el mismo ORDEN_EVENTO. La violación nombra
// UQ_MSP_GA_EVENTO_ORDEN y no se confunde con la de la clave de idempotencia.
// Controles positivos: el mismo número en otro folio entra, y varias filas
// viejas (ORDEN_EVENTO NULL) del mismo folio también — un CONSTRAINT UNIQUE
// (GARANTIA_ID, ORDEN_EVENTO) las rechazaba en Firebird 4.0.2.
func TestMigracion000073_UniqueRechazaOrdenDuplicado(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
		g := abrirFolioDePrueba(ctx, t, pool, now)
		otro := abrirFolioDePrueba(ctx, t, pool, now)

		wall := firebird.ToWallClock(now)
		q := firebird.GetQuerier(ctx, pool.DB)

		insertar := func(garantiaID uuid.UUID, orden any) error {
			_, err := q.ExecContext(ctx, insertarEventoConOrden,
				uuid.NewString(), garantiaID.String(), string(domain.TipoEventoNota), "ruben",
				wall, wall, uuid.NewString(), orden)
			return err
		}

		// Controles positivos: el mismo número en otro folio entra, y dos
		// filas sin número del mismo folio también.
		require.NoError(t, insertar(g.ID(), 7))
		require.NoError(t, insertar(otro.ID(), 7))
		require.NoError(t, insertar(g.ID(), nil))
		require.NoError(t, insertar(g.ID(), nil))

		err := insertar(g.ID(), 7)
		require.Error(t, err, "el índice único debe rechazar el número repetido en el mismo folio")

		var fbErr *firebirdsql.FbError
		require.ErrorAs(t, err, &fbErr, "se espera un error de Firebird")
		require.Contains(t, fbErr.Message, "UQ_MSP_GA_EVENTO_ORDEN")
		require.NotContains(t, fbErr.Message, "UQ_MSP_GA_EVENTO_CLAVE")
	})
}
