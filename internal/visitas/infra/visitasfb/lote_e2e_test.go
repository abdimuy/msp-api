// Lecturas por lote (E-VIS-050) contra Firebird: más de una tanda de 100,
// ids repetidos y desconocidos, y la misma hidratación que la lectura de una
// fila. Todo en fbtestutil.WithTestTransaction.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// TestE2E_FindByIDsYListImagenesDeVisitas_EnTandas_EVIS050 siembra 250
// visitas (3 tandas: 100 + 100 + 50) y pide todas más repetidas y
// desconocidas: cada una vuelve una vez, igual a FindByID, y las fotos de
// cada visita son las de ListImagenes, en el mismo orden.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_FindByIDsYListImagenesDeVisitas_EnTandas_EVIS050(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := newVisitasRepo(pool)
		const total = 250
		ids := make([]uuid.UUID, 0, total)
		for i := range total {
			v := buildValidVisita(t)
			if i%7 == 0 {
				attachImagen(t, v, "visitas/"+v.ID().String()+"/1.jpg")
				attachImagen(t, v, "visitas/"+v.ID().String()+"/2.jpg")
			}
			require.NoError(t, repo.Insert(ctx, v))
			for _, img := range v.Imagenes() {
				require.NoError(t, repo.InsertImagen(ctx, v.ID(), img))
			}
			ids = append(ids, v.ID())
		}
		pedidos := append(append([]uuid.UUID{}, ids...), ids[0], ids[199], uuid.New(), uuid.New())

		got, err := repo.FindByIDs(ctx, pedidos)
		require.NoError(t, err)
		require.Len(t, got, total, "cada visita una vez, las desconocidas no aparecen")
		porID := map[uuid.UUID]*domain.Visita{}
		for _, v := range got {
			porID[v.ID()] = v
		}
		require.Len(t, porID, total)
		for _, id := range []uuid.UUID{ids[0], ids[99], ids[100], ids[199], ids[200], ids[249]} {
			uno, err := repo.FindByID(ctx, id)
			require.NoError(t, err)
			assert.Equal(t, uno, porID[id], "la misma hidratación que FindByID (%s)", id)
		}

		fotos, err := repo.ListImagenesDeVisitas(ctx, pedidos)
		require.NoError(t, err)
		conFotos := 0
		for i, id := range ids {
			una, err := repo.ListImagenes(ctx, id)
			require.NoError(t, err)
			if len(una) == 0 {
				assert.NotContains(t, fotos, id, "sin fotos no aparece en el mapa")
				continue
			}
			conFotos++
			require.Len(t, fotos[id], len(una), "visita %d", i)
			for j := range una {
				assert.Equal(t, una[j].ID(), fotos[id][j].ID(), "mismo orden que ListImagenes")
				assert.Equal(t, una[j].Storage().Key(), fotos[id][j].Storage().Key())
			}
		}
		assert.Equal(t, 36, conFotos, "una de cada siete: 0, 7, …, 245")

		vacio, err := repo.FindByIDs(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, vacio)
		sinFotos, err := repo.ListImagenesDeVisitas(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, sinFotos)
	})
}
