//nolint:paralleltest // Firebird integration tests must run serially.
package garfb_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garfb"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
)

// TestBandejaRepo_FiltroAbiertoPorEIDs: "Mis folios" keeps only the folios the
// user opened, and the IDs filter (the view) keeps only the listed ones; an
// empty non-nil list matches none.
func TestBandejaRepo_FiltroAbiertoPorEIDs(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		uno := crearGarantiaParaBandeja(t, ctx, garantiaRepo, folios, base, true)
		dos := crearGarantiaParaBandeja(t, ctx, garantiaRepo, folios, base.Add(time.Hour), false)

		otro := "Joaquín Saldaña Ríos"
		pagina, err := bandejaRepo.Listar(ctx, outbound.ListarGarantiasFiltros{AbiertoPor: &otro, Desde: &desde}, outbound.Paginacion{Limite: 20})
		require.NoError(t, err)
		require.Empty(t, pagina.Items)

		ruben := "ruben"
		pagina, err = bandejaRepo.Listar(ctx, outbound.ListarGarantiasFiltros{AbiertoPor: &ruben, Desde: &desde}, outbound.Paginacion{Limite: 20})
		require.NoError(t, err)
		require.Len(t, pagina.Items, 2)

		pagina, err = bandejaRepo.Listar(ctx, outbound.ListarGarantiasFiltros{IDs: []uuid.UUID{dos.ID()}}, outbound.Paginacion{Limite: 20})
		require.NoError(t, err)
		require.Len(t, pagina.Items, 1)
		require.Equal(t, dos.ID(), pagina.Items[0].ID())

		pagina, err = bandejaRepo.Listar(ctx, outbound.ListarGarantiasFiltros{IDs: []uuid.UUID{}}, outbound.Paginacion{Limite: 20})
		require.NoError(t, err)
		require.Empty(t, pagina.Items)
		_ = uno
	})
}

// TestBandejaRepo_ResumirYEventos: Resumir hands each folio with the stages of
// its articles (a folio with no articles comes with none), and
// EventosDeFolios returns each timeline in order, in one call.
func TestBandejaRepo_ResumirYEventos(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
		enProceso := crearGarantiaParaBandeja(t, ctx, garantiaRepo, folios, base, true)

		numero, err := folios.Siguiente(ctx)
		require.NoError(t, err)
		folio, err := domain.NewFolio(numero)
		require.NoError(t, err)
		vacio, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
			Folio: folio, Origen: domain.OrigenFolioPiso, Description: "Refrigerador 11 pies",
			AbiertoPor: "ruben", Now: base.Add(time.Hour),
			Actor: domain.ActorParams{Usuario: "ruben", ClaveIdempotencia: uuid.NewString(), DeviceCreatedAt: base.Add(time.Hour)},
		})
		require.NoError(t, err)
		require.NoError(t, garantiaRepo.Crear(ctx, vacio))

		// Each folio is read by its own folio number, so the result depends
		// only on what this test seeded, not on what else is in the database.
		porID := map[uuid.UUID]outbound.FolioResumido{}
		for _, g := range []*domain.Garantia{enProceso, vacio} {
			resumen, err := bandejaRepo.Resumir(ctx, porFolio(g))
			require.NoError(t, err)
			require.Len(t, resumen, 1, g.Folio().String())
			porID[resumen[0].ID] = resumen[0]
		}
		require.Len(t, porID, 2)
		require.Equal(t, domain.EstadoFolioEnProceso, porID[enProceso.ID()].Estado)
		require.Equal(t, []domain.Etapa{domain.EtapaRegistrado}, porID[enProceso.ID()].Etapas)
		require.Equal(t, domain.OrigenFolioPiso, porID[vacio.ID()].Origen)
		require.Empty(t, porID[vacio.ID()].Etapas)

		eventos, err := bandejaRepo.EventosDeFolios(ctx, []uuid.UUID{enProceso.ID(), vacio.ID()})
		require.NoError(t, err)
		require.Len(t, eventos[enProceso.ID()], 3)
		require.Equal(t, domain.TipoEventoFolioAbierto, eventos[enProceso.ID()][0].Tipo())
		require.Equal(t, domain.TipoEventoFolioEnProceso, eventos[enProceso.ID()][2].Tipo())
		require.Len(t, eventos[vacio.ID()], 1)

		vacios, err := bandejaRepo.EventosDeFolios(ctx, nil)
		require.NoError(t, err)
		require.Empty(t, vacios)
	})
}

// TestBandejaRepo_ResumirSinTerminadosYContar: Resumir only returns folios that
// can be in a view (cerrado and cancelado never are), so it does not grow with
// history; Contar counts every folio for "todas".
func TestBandejaRepo_ResumirSinTerminadosYContar(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
		activo := crearGarantiaParaBandeja(t, ctx, garantiaRepo, folios, base, true)
		cancelado := crearGarantiaParaBandeja(t, ctx, garantiaRepo, folios, base.Add(time.Hour), false)

		g, err := garantiaRepo.ObtenerParaActualizar(ctx, cancelado.ID())
		require.NoError(t, err)
		require.NoError(t, g.Cancelar("el cliente desistió", domain.ActorParams{
			Usuario: "ruben", ClaveIdempotencia: uuid.NewString(), DeviceCreatedAt: base.Add(2 * time.Hour),
		}, base.Add(2*time.Hour)))
		require.NoError(t, garantiaRepo.Guardar(ctx, g))

		// Filtered by the folios this test seeded: the result does not depend
		// on what else is in the database.
		resumen, err := bandejaRepo.Resumir(ctx, porFolio(activo))
		require.NoError(t, err)
		require.Len(t, resumen, 1, "control: el activo sí sale")
		require.Equal(t, activo.ID(), resumen[0].ID)

		resumen, err = bandejaRepo.Resumir(ctx, porFolio(cancelado))
		require.NoError(t, err)
		require.Empty(t, resumen, "el cancelado no sale")

		for _, g := range []*domain.Garantia{activo, cancelado} {
			total, err := bandejaRepo.Contar(ctx, porFolio(g))
			require.NoError(t, err)
			require.Equal(t, 1, total, "Contar cuenta %s en cualquier estado", g.Folio())
		}
	})
}

// TestBandejaRepo_FoliosAbiertosDeCliente: only the client's folios that are
// not cerrado or cancelado, with their sale, without a page limit.
func TestBandejaRepo_FoliosAbiertosDeCliente(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
		clienteID := 983201
		abierto := crearGarantiaClienteParaBandeja(t, ctx, garantiaRepo, folios, base, clienteID)
		cancelado := crearGarantiaClienteParaBandeja(t, ctx, garantiaRepo, folios, base.Add(time.Hour), clienteID)
		_ = crearGarantiaClienteParaBandeja(t, ctx, garantiaRepo, folios, base, clienteID+7)

		g, err := garantiaRepo.ObtenerParaActualizar(ctx, cancelado.ID())
		require.NoError(t, err)
		require.NoError(t, g.Cancelar("el cliente desistió", domain.ActorParams{
			Usuario: "ruben", ClaveIdempotencia: uuid.NewString(), DeviceCreatedAt: base.Add(2 * time.Hour),
		}, base.Add(2*time.Hour)))
		require.NoError(t, garantiaRepo.Guardar(ctx, g))

		got, err := bandejaRepo.FoliosAbiertosDeCliente(ctx, clienteID)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, abierto.ID(), got[0].ID)
		require.Equal(t, abierto.Folio(), got[0].Folio)
		require.Equal(t, *abierto.VentaID(), got[0].VentaID)
	})
}

// TestBandejaRepo_GarantiasAbiertasDeCliente: the client's folios that are not
// cerrado or cancelado, with or without a sale, each with its articles, oldest
// first; other clients' folios stay out.
func TestBandejaRepo_GarantiasAbiertasDeCliente(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
		clienteID := 983301
		conVenta := crearGarantiaClienteParaBandeja(t, ctx, garantiaRepo, folios, base, clienteID)
		cancelado := crearGarantiaClienteParaBandeja(t, ctx, garantiaRepo, folios, base.Add(time.Hour), clienteID)
		_ = crearGarantiaClienteParaBandeja(t, ctx, garantiaRepo, folios, base, clienteID+7)

		g, err := garantiaRepo.ObtenerParaActualizar(ctx, cancelado.ID())
		require.NoError(t, err)
		require.NoError(t, g.Cancelar("el cliente desistió", domain.ActorParams{
			Usuario: "ruben", ClaveIdempotencia: uuid.NewString(), DeviceCreatedAt: base.Add(2 * time.Hour),
		}, base.Add(2*time.Hour)))
		require.NoError(t, garantiaRepo.Guardar(ctx, g))

		numero, err := folios.Siguiente(ctx)
		require.NoError(t, err)
		folio, err := domain.NewFolio(numero)
		require.NoError(t, err)
		creado := base.Add(3 * time.Hour)
		sinVenta, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
			Folio: folio, Origen: domain.OrigenFolioCliente, ClienteID: &clienteID,
			Description: "Colchón matrimonial hundido", Calle: "Avenida Juárez", NumeroExterior: "100",
			Colonia: "Centro", Localidad: "Puebla", Ciudad: "Puebla", CodigoPostal: "72000",
			AbiertoPor: "ruben", Now: creado,
			Actor: domain.ActorParams{Usuario: "ruben", ClaveIdempotencia: uuid.NewString(), DeviceCreatedAt: creado},
		})
		require.NoError(t, err)
		require.NoError(t, garantiaRepo.Crear(ctx, sinVenta))

		got, err := bandejaRepo.GarantiasAbiertasDeCliente(ctx, clienteID)
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.Equal(t, conVenta.ID(), got[0].ID(), "el más antiguo primero")
		require.Equal(t, *conVenta.VentaID(), *got[0].VentaID())
		require.Len(t, got[0].ArticulosForRepo(), 1, "con sus artículos")
		require.Equal(t, sinVenta.ID(), got[1].ID())
		require.True(t, got[1].PorVincular())
		require.Empty(t, got[1].ArticulosForRepo())

		ninguno, err := bandejaRepo.GarantiasAbiertasDeCliente(ctx, clienteID+99)
		require.NoError(t, err)
		require.Empty(t, ninguno)
	})
}

// porFolio filters the bandeja by the folio number of g. FOLIO is fixed width,
// so the substring search matches only that folio.
func porFolio(g *domain.Garantia) outbound.ListarGarantiasFiltros {
	q := g.Folio().String()
	return outbound.ListarGarantiasFiltros{Q: &q}
}
