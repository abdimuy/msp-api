//nolint:paralleltest // Firebird integration tests must run serially.
package garfb_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garfb"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
)

// abrirParaBusqueda opens and saves a folio with one article. A non-empty
// nombre makes it a cliente folio.
func abrirParaBusqueda(ctx context.Context, t *testing.T, repo *garfb.GarantiaRepo, folios *garfb.FolioGenerator,
	now time.Time, nombre, articulo string,
) *domain.Garantia {
	t.Helper()
	numero, err := folios.Siguiente(ctx)
	require.NoError(t, err)
	folio, err := domain.NewFolio(numero)
	require.NoError(t, err)
	actor := domain.ActorParams{Usuario: "Rubén Ortiz", ClaveIdempotencia: uuid.NewString(), DeviceCreatedAt: now}
	p := domain.AbrirGarantiaParams{
		Folio: folio, Origen: domain.OrigenFolioPiso, Description: "falla",
		AbiertoPor: "Rubén Ortiz", Now: now, Actor: actor,
	}
	if nombre != "" {
		cliente, venta := 984000+numero%1000, 985000+numero%1000
		cuenta := domain.EstadoCuentaLiquidada
		p.Origen, p.ClienteID, p.VentaID, p.EstadoCuenta = domain.OrigenFolioCliente, &cliente, &venta, &cuenta
		p.ClienteNombre, p.Calle = nombre, "Calle Hidalgo 12"
	}
	g, err := domain.AbrirGarantia(p)
	require.NoError(t, err)
	actor.ClaveIdempotencia = uuid.NewString()
	require.NoError(t, g.AgregarArticulo(domain.AgregarArticuloParams{Description: articulo}, actor, now))
	require.NoError(t, repo.Crear(ctx, g))
	return g
}

// TestBandejaRepo_Busqueda: q matches the folio, the client's name and the
// description of any article, without case or accents; it combines with the
// other filters, and the counters (Resumir, Contar) honor it too.
func TestBandejaRepo_Busqueda(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := garfb.NewGarantiaRepo(pool)
	bandeja := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		jose := abrirParaBusqueda(ctx, t, repo, folios, base, "José Pérez Núñez", "Sala modular Toscana")
		piso := abrirParaBusqueda(ctx, t, repo, folios, base.Add(time.Hour), "", "Refrigerador 11 pies")
		_ = abrirParaBusqueda(ctx, t, repo, folios, base.Add(2*time.Hour), "Ana Karen Villanueva", "Comedor Lyon 6 sillas")

		buscar := func(q string, extra outbound.ListarGarantiasFiltros) []uuid.UUID {
			t.Helper()
			extra.Q, extra.Desde = &q, &desde
			pagina, err := bandeja.Listar(ctx, extra, outbound.Paginacion{Limite: 20})
			require.NoError(t, err, q)
			ids := make([]uuid.UUID, 0, len(pagina.Items))
			for _, g := range pagina.Items {
				ids = append(ids, g.ID())
			}
			return ids
		}

		require.Equal(t, []uuid.UUID{jose.ID()}, buscar("perez nuñ", outbound.ListarGarantiasFiltros{}), "nombre sin acentos ni mayúsculas")
		require.Equal(t, []uuid.UUID{jose.ID()}, buscar("JOSÉ", outbound.ListarGarantiasFiltros{}))
		require.Equal(t, []uuid.UUID{jose.ID()}, buscar("toscana", outbound.ListarGarantiasFiltros{}), "descripción del artículo")
		require.Equal(t, []uuid.UUID{piso.ID()}, buscar("REFRIGERADOR", outbound.ListarGarantiasFiltros{}))
		require.Equal(t, []uuid.UUID{piso.ID()}, buscar(piso.Folio().String(), outbound.ListarGarantiasFiltros{}), "folio completo")
		require.Equal(t, []uuid.UUID{piso.ID()}, buscar(strings.ToLower(piso.Folio().String()), outbound.ListarGarantiasFiltros{}), "folio en minúsculas")
		require.Empty(t, buscar(strings.Repeat("ñandú ", 10), outbound.ListarGarantiasFiltros{}), "texto largo con acentos no truena")

		cliente := domain.OrigenFolioCliente
		require.Empty(t, buscar("refrigerador", outbound.ListarGarantiasFiltros{Origen: &cliente}), "se combina con los demás filtros")

		q := "toscana"
		resumen, err := bandeja.Resumir(ctx, outbound.ListarGarantiasFiltros{Q: &q, Desde: &desde})
		require.NoError(t, err)
		require.Len(t, resumen, 1)
		total, err := bandeja.Contar(ctx, outbound.ListarGarantiasFiltros{Q: &q, Desde: &desde})
		require.NoError(t, err)
		require.Equal(t, 1, total)
	})
}
