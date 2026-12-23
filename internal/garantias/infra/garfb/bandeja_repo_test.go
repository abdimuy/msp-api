//nolint:paralleltest // Firebird integration tests must run serially.
package garfb_test

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garfb"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/pagination"
)

//nolint:revive // Helper de prueba: se mantiene *testing.T como primer parámetro.
func crearGarantiaParaBandeja(
	t *testing.T,
	ctx context.Context,
	repo *garfb.GarantiaRepo,
	folios *garfb.FolioGenerator,
	now time.Time,
	enProceso bool,
) *domain.Garantia {
	t.Helper()

	numero, err := folios.Siguiente(ctx)
	require.NoError(t, err)

	folio, err := domain.NewFolio(numero)
	require.NoError(t, err)

	origen, err := domain.ParseOrigenFolio("piso")
	require.NoError(t, err)

	g, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
		Folio:       folio,
		Origen:      origen,
		Description: "Garantía para prueba de bandeja",
		AbiertoPor:  "ruben",
		Now:         now,
		Actor: domain.ActorParams{
			Usuario:           "ruben",
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now,
		},
	})
	require.NoError(t, err)

	articuloID := 700000 + numero

	err = g.AgregarArticulo(
		domain.AgregarArticuloParams{
			ArticuloID:  &articuloID,
			Clave:       "BANDEJA",
			Description: "Artículo para prueba de bandeja",
		},
		domain.ActorParams{
			Usuario:           "ruben",
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now.Add(time.Minute),
		},
		now.Add(time.Minute),
	)
	require.NoError(t, err)

	if enProceso {
		err = g.IniciarProceso(
			domain.ActorParams{
				Usuario:           "ruben",
				ClaveIdempotencia: uuid.NewString(),
				DeviceCreatedAt:   now.Add(2 * time.Minute),
			},
			now.Add(2*time.Minute),
		)
		require.NoError(t, err)
	}

	require.NoError(t, repo.Crear(ctx, g))

	return g
}

//nolint:revive // Helper de prueba: se mantiene *testing.T como primer parámetro.
func crearGarantiaClienteParaBandeja(
	t *testing.T,
	ctx context.Context,
	repo *garfb.GarantiaRepo,
	folios *garfb.FolioGenerator,
	now time.Time,
	clienteID int,
) *domain.Garantia {
	t.Helper()

	numero, err := folios.Siguiente(ctx)
	require.NoError(t, err)

	folio, err := domain.NewFolio(numero)
	require.NoError(t, err)

	origen, err := domain.ParseOrigenFolio("cliente")
	require.NoError(t, err)

	estadoCuenta, err := domain.ParseEstadoCuenta("liquidada")
	require.NoError(t, err)

	ventaID := clienteID + 1

	g, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
		Folio:          folio,
		Origen:         origen,
		ClienteID:      &clienteID,
		VentaID:        &ventaID,
		EstadoCuenta:   &estadoCuenta,
		Description:    "Garantía de cliente para bandeja",
		Calle:          "Avenida Juárez",
		NumeroExterior: "100",
		Colonia:        "Centro",
		Localidad:      "Puebla",
		Ciudad:         "Puebla",
		CodigoPostal:   "72000",
		AbiertoPor:     "ruben",
		Now:            now,
		Actor: domain.ActorParams{
			Usuario:           "ruben",
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now,
		},
	})
	require.NoError(t, err)

	articuloID := clienteID + 100

	err = g.AgregarArticulo(
		domain.AgregarArticuloParams{
			ArticuloID:  &articuloID,
			Clave:       "CLIENTE-BANDEJA",
			Description: "Artículo de cliente para bandeja",
		},
		domain.ActorParams{
			Usuario:           "ruben",
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now.Add(time.Minute),
		},
		now.Add(time.Minute),
	)
	require.NoError(t, err)

	require.NoError(t, repo.Crear(ctx, g))

	return g
}

//nolint:revive // Helper de prueba: se mantiene *testing.T como primer parámetro.
func crearGarantiaConEtapaParaBandeja(
	t *testing.T,
	ctx context.Context,
	repo *garfb.GarantiaRepo,
	folios *garfb.FolioGenerator,
	now time.Time,
	etapa domain.Etapa,
) *domain.Garantia {
	t.Helper()

	numero, err := folios.Siguiente(ctx)
	require.NoError(t, err)

	folio, err := domain.NewFolio(numero)
	require.NoError(t, err)

	origen, err := domain.ParseOrigenFolio("piso")
	require.NoError(t, err)

	g, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
		Folio:       folio,
		Origen:      origen,
		Description: "Garantía para filtro por etapa",
		AbiertoPor:  "ruben",
		Now:         now,
		Actor: domain.ActorParams{
			Usuario:           "ruben",
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now,
		},
	})
	require.NoError(t, err)

	articuloID := 730000 + numero

	err = g.AgregarArticulo(
		domain.AgregarArticuloParams{
			ArticuloID:  &articuloID,
			Clave:       "ETAPA-BANDEJA",
			Description: "Artículo para filtro por etapa",
		},
		domain.ActorParams{
			Usuario:           "ruben",
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now.Add(time.Minute),
		},
		now.Add(time.Minute),
	)
	require.NoError(t, err)

	if etapa != domain.EtapaRegistrado {
		// R4: un folio abierto no admite avanzar artículos; primero se inicia
		// el proceso.
		err = g.IniciarProceso(
			domain.ActorParams{
				Usuario:           "ruben",
				ClaveIdempotencia: uuid.NewString(),
				DeviceCreatedAt:   now.Add(90 * time.Second),
			},
			now.Add(90*time.Second),
		)
		require.NoError(t, err)

		articulo := g.ArticulosForRepo()[0]

		err = g.AvanzarArticulo(
			articulo.ID(),
			etapa,
			domain.ActorParams{
				Usuario:           "ruben",
				ClaveIdempotencia: uuid.NewString(),
				DeviceCreatedAt:   now.Add(2 * time.Minute),
			},
			now.Add(2*time.Minute),
		)
		require.NoError(t, err)
	}

	require.NoError(t, repo.Crear(ctx, g))

	return g
}

func TestBandejaRepo_Listar_FiltroEstado(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(2 * time.Hour)

		esperada := crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base,
			true,
		)

		_ = crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base.Add(time.Hour),
			false,
		)

		estado := domain.EstadoFolioEnProceso

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Estado: &estado,
				Desde:  &desde,
				Hasta:  &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())
		require.Len(t, pagina.Items[0].ArticulosForRepo(), 1)
		require.Empty(t, pagina.SiguienteCursor)
	})
}

func TestBandejaRepo_Listar_FiltroOrigen(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 10, 8, 13, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(2 * time.Hour)

		esperada := crearGarantiaClienteParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base,
			710001,
		)

		_ = crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base.Add(time.Hour),
			false,
		)

		origen := domain.OrigenFolio("cliente")

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Origen: &origen,
				Desde:  &desde,
				Hasta:  &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())
		require.Equal(t, origen, pagina.Items[0].Origen())
	})
}

func TestBandejaRepo_Listar_FiltroClienteID(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 10, 8, 14, 0, 0, 0, time.UTC)

		clienteBuscado := 720001

		esperada := crearGarantiaClienteParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base,
			clienteBuscado,
		)

		_ = crearGarantiaClienteParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base.Add(time.Hour),
			720010,
		)

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				ClienteID: &clienteBuscado,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())

		require.NotNil(t, pagina.Items[0].ClienteID())
		require.Equal(
			t,
			clienteBuscado,
			*pagina.Items[0].ClienteID(),
		)
	})
}

func TestBandejaRepo_Listar_FiltroEtapa(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2026, 10, 8, 15, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(2 * time.Hour)

		// Folio de piso (R1): registrado sale a en_revision, no a recolección.
		etapaBuscada := domain.EtapaEnRevision

		esperada := crearGarantiaConEtapaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base,
			etapaBuscada,
		)

		_ = crearGarantiaConEtapaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base.Add(time.Hour),
			domain.EtapaRegistrado,
		)

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Etapa: &etapaBuscada,
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())

		articulos := pagina.Items[0].ArticulosForRepo()
		require.Len(t, articulos, 1)
		require.Equal(t, etapaBuscada, articulos[0].Etapa())
	})
}

func TestBandejaRepo_Listar_FiltroUbicacion(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2099, 2, 2, 16, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(2 * time.Hour)

		esperada := crearGarantiaClienteParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base,
			740001,
		)

		_ = crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base.Add(time.Hour),
			false,
		)

		ubicacion := domain.UbicacionDomicilioCliente

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Ubicacion: &ubicacion,
				Desde:     &desde,
				Hasta:     &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())

		articulos := pagina.Items[0].ArticulosForRepo()
		require.Len(t, articulos, 1)
		require.Equal(
			t,
			domain.UbicacionDomicilioCliente,
			articulos[0].Ubicacion(),
		)
	})
}

func TestBandejaRepo_Listar_FiltroDesde(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		desde := time.Date(2026, 10, 8, 18, 0, 0, 0, time.UTC)
		hasta := desde.Add(time.Minute)

		_ = crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			desde.Add(-time.Hour),
			false,
		)

		esperada := crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			desde,
			false,
		)

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())
	})
}

func TestBandejaRepo_Listar_FiltroHasta(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		hasta := time.Date(2099, 2, 1, 20, 0, 0, 0, time.UTC)
		desde := hasta.Add(-2 * time.Hour)

		esperada := crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			hasta.Add(-time.Hour),
			false,
		)

		_ = crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			hasta,
			false,
		)

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())
	})
}

func TestBandejaRepo_Listar_TresFiltrosCombinados(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		desde := time.Date(2026, 10, 8, 21, 0, 0, 0, time.UTC)
		clienteBuscado := 750001

		// Cumple origen + cliente + fecha.
		esperada := crearGarantiaClienteParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			desde.Add(time.Hour),
			clienteBuscado,
		)

		// Cumple origen y cliente, pero NO cumple Desde.
		_ = crearGarantiaClienteParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			desde.Add(-time.Hour),
			clienteBuscado,
		)

		origen := domain.OrigenFolio("cliente")

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Origen:    &origen,
				ClienteID: &clienteBuscado,
				Desde:     &desde,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())
	})
}

func TestBandejaRepo_Listar_PaginacionSinRepetirNiSaltar(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2099, 2, 3, 22, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(5 * time.Minute)

		creadas := make([]*domain.Garantia, 0, 5)

		//nolint:intrange // El índice se usa para construir los datos de prueba.
		for i := 0; i < 5; i++ {
			g := crearGarantiaParaBandeja(
				t,
				ctx,
				garantiaRepo,
				folios,
				base.Add(time.Duration(i)*time.Minute),
				false,
			)

			creadas = append(creadas, g)
		}

		// El listado es CREATED_AT DESC, así que la más nueva sale primero.
		esperados := []uuid.UUID{
			creadas[4].ID(),
			creadas[3].ID(),
			creadas[2].ID(),
			creadas[1].ID(),
			creadas[0].ID(),
		}

		pagina1, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 2,
			},
		)
		require.NoError(t, err)
		require.Len(t, pagina1.Items, 2)
		require.NotEmpty(t, pagina1.SiguienteCursor)

		pagina2, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Cursor: pagina1.SiguienteCursor,
				Limite: 2,
			},
		)
		require.NoError(t, err)
		require.Len(t, pagina2.Items, 2)
		require.NotEmpty(t, pagina2.SiguienteCursor)

		pagina3, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Cursor: pagina2.SiguienteCursor,
				Limite: 2,
			},
		)
		require.NoError(t, err)
		require.Len(t, pagina3.Items, 1)
		require.Empty(t, pagina3.SiguienteCursor)

		obtenidos := []uuid.UUID{
			pagina1.Items[0].ID(),
			pagina1.Items[1].ID(),
			pagina2.Items[0].ID(),
			pagina2.Items[1].ID(),
			pagina3.Items[0].ID(),
		}

		require.Equal(t, esperados, obtenidos)
	})
}

func TestBandejaRepo_Listar_PaginacionConCreatedAtIgual(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		mismoCreatedAt := time.Date(2099, 2, 4, 23, 0, 0, 0, time.UTC)
		desde := mismoCreatedAt
		hasta := mismoCreatedAt.Add(time.Second)

		creadas := make([]*domain.Garantia, 0, 4)

		for range 4 {
			g := crearGarantiaParaBandeja(
				t,
				ctx,
				garantiaRepo,
				folios,
				mismoCreatedAt,
				false,
			)

			creadas = append(creadas, g)
		}

		// Cuando CREATED_AT empata, la bandeja desempata por ID DESC.
		esperados := make([]string, 0, len(creadas))
		for _, g := range creadas {
			esperados = append(esperados, g.ID().String())
		}

		sort.Sort(sort.Reverse(sort.StringSlice(esperados)))

		pagina1, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 2,
			},
		)
		require.NoError(t, err)
		require.Len(t, pagina1.Items, 2)
		require.NotEmpty(t, pagina1.SiguienteCursor)

		pagina2, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Cursor: pagina1.SiguienteCursor,
				Limite: 2,
			},
		)
		require.NoError(t, err)
		require.Len(t, pagina2.Items, 2)
		require.Empty(t, pagina2.SiguienteCursor)

		obtenidos := []string{
			pagina1.Items[0].ID().String(),
			pagina1.Items[1].ID().String(),
			pagina2.Items[0].ID().String(),
			pagina2.Items[1].ID().String(),
		}

		require.Equal(t, esperados, obtenidos)
	})
}

func TestBandejaRepo_Listar_NoDuplicaGarantiaConDosArticulos(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		now := time.Date(2026, 10, 8, 23, 30, 0, 0, time.UTC)
		desde := now.Add(-time.Second)
		hasta := now.Add(time.Second)

		numero, err := folios.Siguiente(ctx)
		require.NoError(t, err)

		folio, err := domain.NewFolio(numero)
		require.NoError(t, err)

		origen, err := domain.ParseOrigenFolio("piso")
		require.NoError(t, err)

		g, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
			Folio:       folio,
			Origen:      origen,
			Description: "Garantía con dos artículos",
			AbiertoPor:  "ruben",
			Now:         now,
			Actor: domain.ActorParams{
				Usuario:           "ruben",
				ClaveIdempotencia: uuid.NewString(),
				DeviceCreatedAt:   now,
			},
		})
		require.NoError(t, err)

		for i, articuloID := range []int{760001, 760002} {
			err = g.AgregarArticulo(
				domain.AgregarArticuloParams{
					ArticuloID:  &articuloID,
					Clave:       []string{"DUP-001", "DUP-002"}[i],
					Description: []string{"Artículo uno", "Artículo dos"}[i],
				},
				domain.ActorParams{
					Usuario:           "ruben",
					ClaveIdempotencia: uuid.NewString(),
					DeviceCreatedAt:   now.Add(time.Duration(i+1) * time.Minute),
				},
				now.Add(time.Duration(i+1)*time.Minute),
			)
			require.NoError(t, err)
		}

		require.NoError(t, garantiaRepo.Crear(ctx, g))

		etapa := domain.EtapaRegistrado

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Etapa: &etapa,
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		// Aunque los dos artículos coincidan con el filtro,
		// el folio debe aparecer una sola vez.
		require.Len(t, pagina.Items, 1)
		require.Equal(t, g.ID(), pagina.Items[0].ID())
		require.Len(t, pagina.Items[0].ArticulosForRepo(), 2)
	})
}

func TestBandejaRepo_ListarYObtener_ArticulosOrdenados(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2099, 2, 5, 10, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(time.Hour)

		numero, err := folios.Siguiente(ctx)
		require.NoError(t, err)

		folio, err := domain.NewFolio(numero)
		require.NoError(t, err)

		origen, err := domain.ParseOrigenFolio("piso")
		require.NoError(t, err)

		garantiaID := uuid.MustParse(
			"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		)

		casos := []struct {
			id         uuid.UUID
			clave      string
			fecha      time.Time
			articuloID int
		}{
			{
				id: uuid.MustParse(
					"00000000-0000-0000-0000-000000000002",
				),
				clave:      "ORD-01",
				fecha:      base.Add(10 * time.Minute),
				articuloID: 810001,
			},
			{
				id: uuid.MustParse(
					"00000000-0000-0000-0000-000000000003",
				),
				clave:      "ORD-02",
				fecha:      base.Add(20 * time.Minute),
				articuloID: 810002,
			},
			{
				id: uuid.MustParse(
					"00000000-0000-0000-0000-000000000001",
				),
				clave:      "ORD-03",
				fecha:      base.Add(30 * time.Minute),
				articuloID: 810003,
			},
		}

		articulos := make([]*domain.Articulo, 0, len(casos))

		for _, caso := range casos {
			articuloID := caso.articuloID

			articulos = append(
				articulos,
				domain.HydrateArticulo(domain.HydrateArticuloParams{
					ID:          caso.id,
					GarantiaID:  garantiaID,
					Rol:         domain.RolArticuloOriginal,
					ArticuloID:  &articuloID,
					Clave:       caso.clave,
					Description: "Artículo para probar orden",
					Etapa:       domain.EtapaRegistrado,
					Ubicacion:   domain.UbicacionAlmacenRevision,
					CreatedAt:   caso.fecha,
					UpdatedAt:   caso.fecha,
				}),
			)
		}

		g := domain.HydrateGarantia(domain.HydrateGarantiaParams{
			ID:          garantiaID,
			Folio:       folio,
			Origen:      origen,
			VentaID:     ventaDeFixture(origen),
			Estado:      domain.EstadoFolioAbierto,
			Description: "Garantía para probar orden de artículos",
			AbiertoPor:  "ruben",
			CreatedAt:   base,
			UpdatedAt:   base.Add(30 * time.Minute),
			Articulos:   articulos,
		})

		require.NoError(t, garantiaRepo.Crear(ctx, g))

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)
		require.Len(t, pagina.Items, 1)

		articulosListar := pagina.Items[0].ArticulosForRepo()
		require.Len(t, articulosListar, 3)
		require.Equal(t, "ORD-01", articulosListar[0].Clave())
		require.Equal(t, "ORD-02", articulosListar[1].Clave())
		require.Equal(t, "ORD-03", articulosListar[2].Clave())

		obtenida, err := garantiaRepo.Obtener(ctx, garantiaID)
		require.NoError(t, err)

		articulosObtener := obtenida.ArticulosForRepo()
		require.Len(t, articulosObtener, 3)
		require.Equal(t, "ORD-01", articulosObtener[0].Clave())
		require.Equal(t, "ORD-02", articulosObtener[1].Clave())
		require.Equal(t, "ORD-03", articulosObtener[2].Clave())
	})
}

func TestBandejaRepo_Listar_CursorInvalido(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	bandejaRepo := garfb.NewBandejaRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		_, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{},
			outbound.Paginacion{
				Cursor: "cursor-invalido",
				Limite: 20,
			},
		)

		require.Error(t, err)

		appErr, ok := apperror.As(err)
		require.True(t, ok)
		require.Equal(t, apperror.KindValidation, appErr.Kind)
		require.Equal(t, "warranty_cursor_invalid", appErr.Code)
	})
}

func TestBandejaRepo_Listar_AsociaArticulosAlFolioCorrecto(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2099, 1, 2, 12, 0, 0, 0, time.UTC)

		primera := crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base,
			false,
		)

		segunda := crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base.Add(time.Second),
			false,
		)

		desde := base.Add(-time.Second)
		hasta := base.Add(2 * time.Second)

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Desde: &desde,
				Hasta: &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		encontradas := make(map[uuid.UUID]*domain.Garantia)

		for _, g := range pagina.Items {
			if g.ID() == primera.ID() || g.ID() == segunda.ID() {
				encontradas[g.ID()] = g
			}
		}

		require.Len(t, encontradas, 2)

		for _, esperada := range []*domain.Garantia{primera, segunda} {
			obtenida := encontradas[esperada.ID()]
			require.NotNil(t, obtenida)

			articulosEsperados := esperada.ArticulosForRepo()
			articulosObtenidos := obtenida.ArticulosForRepo()

			require.Len(t, articulosEsperados, 1)
			require.Len(t, articulosObtenidos, 1)

			require.Equal(
				t,
				articulosEsperados[0].ID(),
				articulosObtenidos[0].ID(),
			)
		}
	})
}

func TestBandejaRepo_Listar_CursorDecodificadoInvalido(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := garfb.NewBandejaRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		id := uuid.MustParse(
			"11111111-1111-1111-1111-111111111111",
		)
		fecha := time.Date(2099, 2, 7, 12, 0, 0, 0, time.UTC)

		casos := []struct {
			nombre string
			cursor pagination.Cursor
		}{
			{
				nombre: "version_invalida",
				cursor: pagination.Cursor{
					Schema:    2,
					ID:        &id,
					UpdatedAt: fecha,
				},
			},
			{
				nombre: "id_faltante",
				cursor: pagination.Cursor{
					Schema:    1,
					UpdatedAt: fecha,
				},
			},
			{
				nombre: "fecha_faltante",
				cursor: pagination.Cursor{
					Schema: 1,
					ID:     &id,
				},
			},
		}

		for _, caso := range casos {
			t.Run(caso.nombre, func(t *testing.T) {
				raw, err := pagination.EncodeCursor(caso.cursor)
				require.NoError(t, err)

				_, err = repo.Listar(
					ctx,
					outbound.ListarGarantiasFiltros{},
					outbound.Paginacion{
						Cursor: raw,
						Limite: 20,
					},
				)
				require.Error(t, err)

				appErr, ok := apperror.As(err)
				require.True(t, ok)
				require.Equal(
					t,
					apperror.KindValidation,
					appErr.Kind,
				)
				require.Equal(
					t,
					"warranty_cursor_invalid",
					appErr.Code,
				)
			})
		}
	})
}

func TestBandejaRepo_Listar_IgnoraFilasAjenasFueraDeLaVentana(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2099, 3, 1, 12, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(time.Minute)

		esperada := crearGarantiaParaBandeja(
			t,
			ctx,
			garantiaRepo,
			folios,
			base,
			true,
		)

		fechaAjena := time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC)

		for i := range 4 {
			_ = crearGarantiaParaBandeja(
				t,
				ctx,
				garantiaRepo,
				folios,
				fechaAjena.Add(time.Duration(i)*time.Minute),
				true,
			)
		}

		estado := domain.EstadoFolioEnProceso

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Estado: &estado,
				Desde:  &desde,
				Hasta:  &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		require.Len(t, pagina.Items, 1)
		require.Equal(t, esperada.ID(), pagina.Items[0].ID())
	})
}

func TestBandejaRepo_Listar_FiltroEtapaYUbicacionMismoArticulo(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantiaRepo := garfb.NewGarantiaRepo(pool)
	bandejaRepo := garfb.NewBandejaRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2099, 3, 2, 12, 0, 0, 0, time.UTC)
		desde := base.Add(-time.Second)
		hasta := base.Add(time.Hour)

		numero, err := folios.Siguiente(ctx)
		require.NoError(t, err)

		folio, err := domain.NewFolio(numero)
		require.NoError(t, err)

		origen, err := domain.ParseOrigenFolio("cliente")
		require.NoError(t, err)

		estadoCuenta, err := domain.ParseEstadoCuenta("liquidada")
		require.NoError(t, err)

		clienteID := 880001
		ventaID := 880002

		g, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
			Folio:          folio,
			Origen:         origen,
			ClienteID:      &clienteID,
			VentaID:        &ventaID,
			EstadoCuenta:   &estadoCuenta,
			Description:    "Garantía para filtro combinado",
			Calle:          "Avenida Juárez",
			NumeroExterior: "100",
			Colonia:        "Centro",
			Localidad:      "Puebla",
			Ciudad:         "Puebla",
			CodigoPostal:   "72000",
			AbiertoPor:     "ruben",
			Now:            base,
			Actor: domain.ActorParams{
				Usuario:           "ruben",
				ClaveIdempotencia: uuid.NewString(),
				DeviceCreatedAt:   base,
			},
		})
		require.NoError(t, err)

		for i, articuloID := range []int{880101, 880102} {
			err = g.AgregarArticulo(
				domain.AgregarArticuloParams{
					ArticuloID:  &articuloID,
					Clave:       []string{"MISMO-001", "MISMO-002"}[i],
					Description: []string{"Artículo etapa", "Artículo ubicación"}[i],
				},
				domain.ActorParams{
					Usuario:           "ruben",
					ClaveIdempotencia: uuid.NewString(),
					DeviceCreatedAt:   base.Add(time.Duration(i+1) * time.Minute),
				},
				base.Add(time.Duration(i+1)*time.Minute),
			)
			require.NoError(t, err)
		}

		require.NoError(t, garantiaRepo.Crear(ctx, g))

		articulos := g.ArticulosForRepo()
		require.Len(t, articulos, 2)

		q := firebird.GetQuerier(ctx, pool.DB)

		// Artículo 1: cumple únicamente la etapa buscada.
		_, err = q.ExecContext(
			ctx,
			`UPDATE MSP_GA_ARTICULO
SET ETAPA = ?, UBICACION = ?
WHERE ID = ?`,
			string(domain.EtapaEnRevision),
			string(domain.UbicacionAlmacenRevision),
			articulos[0].ID().String(),
		)
		require.NoError(t, err)

		// Artículo 2: cumple únicamente la ubicación buscada.
		_, err = q.ExecContext(
			ctx,
			`UPDATE MSP_GA_ARTICULO
SET ETAPA = ?, UBICACION = ?
WHERE ID = ?`,
			string(domain.EtapaRegistrado),
			string(domain.UbicacionDomicilioCliente),
			articulos[1].ID().String(),
		)
		require.NoError(t, err)

		// Control positivo: un único artículo satisface ambos filtros.
		numeroPositivo, err := folios.Siguiente(ctx)
		require.NoError(t, err)

		folioPositivo, err := domain.NewFolio(numeroPositivo)
		require.NoError(t, err)

		clientePositivo := 880011
		ventaPositiva := 880012

		positivo, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
			Folio:          folioPositivo,
			Origen:         origen,
			ClienteID:      &clientePositivo,
			VentaID:        &ventaPositiva,
			EstadoCuenta:   &estadoCuenta,
			Description:    "Control positivo del filtro combinado",
			Calle:          "Avenida Juárez",
			NumeroExterior: "101",
			Colonia:        "Centro",
			Localidad:      "Puebla",
			Ciudad:         "Puebla",
			CodigoPostal:   "72000",
			AbiertoPor:     "ruben",
			Now:            base.Add(5 * time.Minute),
			Actor: domain.ActorParams{
				Usuario:           "ruben",
				ClaveIdempotencia: uuid.NewString(),
				DeviceCreatedAt:   base.Add(5 * time.Minute),
			},
		})
		require.NoError(t, err)

		articuloPositivoID := 880111
		err = positivo.AgregarArticulo(
			domain.AgregarArticuloParams{
				ArticuloID:  &articuloPositivoID,
				Clave:       "MISMO-POS",
				Description: "Artículo que cumple ambos filtros",
			},
			domain.ActorParams{
				Usuario:           "ruben",
				ClaveIdempotencia: uuid.NewString(),
				DeviceCreatedAt:   base.Add(6 * time.Minute),
			},
			base.Add(6*time.Minute),
		)
		require.NoError(t, err)
		require.NoError(t, garantiaRepo.Crear(ctx, positivo))

		articulosPositivos := positivo.ArticulosForRepo()
		require.Len(t, articulosPositivos, 1)

		_, err = q.ExecContext(
			ctx,
			`UPDATE MSP_GA_ARTICULO
SET ETAPA = ?, UBICACION = ?
WHERE ID = ?`,
			string(domain.EtapaEnRevision),
			string(domain.UbicacionDomicilioCliente),
			articulosPositivos[0].ID().String(),
		)
		require.NoError(t, err)

		etapa := domain.EtapaEnRevision
		ubicacion := domain.UbicacionDomicilioCliente

		pagina, err := bandejaRepo.Listar(
			ctx,
			outbound.ListarGarantiasFiltros{
				Etapa:     &etapa,
				Ubicacion: &ubicacion,
				Desde:     &desde,
				Hasta:     &hasta,
			},
			outbound.Paginacion{
				Limite: 20,
			},
		)
		require.NoError(t, err)

		// Comparamos sólo los folios sembrados por esta prueba.
		encontrados := make(map[uuid.UUID]bool)
		for _, item := range pagina.Items {
			encontrados[item.ID()] = true
		}
		require.False(t, encontrados[g.ID()],
			"el folio con artículos cruzados no debe aparecer")
		require.True(t, encontrados[positivo.ID()],
			"el folio cuyo artículo cumple ambos filtros debe aparecer")
	})
}
