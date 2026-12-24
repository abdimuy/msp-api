package garhttp_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garhttp"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

type fakeHTTPIdentity struct {
	usuario    outbound.Usuario
	usuarioErr error
	permitido  bool
	permisoErr error

	usuarioCalls int
	permisoCalls int
}

func (f *fakeHTTPIdentity) UsuarioActual(
	_ context.Context,
) (outbound.Usuario, error) {
	f.usuarioCalls++
	return f.usuario, f.usuarioErr
}

func (f *fakeHTTPIdentity) TienePermiso(
	_ context.Context,
	_ domain.Permiso,
) (bool, error) {
	f.permisoCalls++
	return f.permitido, f.permisoErr
}

type fakeHTTPBandejaRepo struct {
	abiertos          []outbound.FolioDeVenta
	abiertosClienteID int
	abiertas          []*domain.Garantia
	abiertasErr       error
	total             int
	contarFiltros     outbound.ListarGarantiasFiltros
	resumen           []outbound.FolioResumido
	resumirErr        error
	resumirCalls      int
	eventos           map[uuid.UUID][]*domain.Evento
	eventosErr        error
	eventosIDs        []uuid.UUID
	pagina            outbound.Pagina[*domain.Garantia]
	err               error
	calls             int

	filtros    outbound.ListarGarantiasFiltros
	paginacion outbound.Paginacion
}

func (f *fakeHTTPBandejaRepo) Listar(
	_ context.Context,
	filtros outbound.ListarGarantiasFiltros,
	paginacion outbound.Paginacion,
) (outbound.Pagina[*domain.Garantia], error) {
	f.calls++
	f.filtros = filtros
	f.paginacion = paginacion

	return f.pagina, f.err
}

type fakeHTTPGarantiaRepo struct {
	garantia *domain.Garantia
	eventos  []*domain.Evento
	err      error
	calls    int
	ultimoID uuid.UUID
}

func (f *fakeHTTPGarantiaRepo) Crear(
	_ context.Context,
	_ *domain.Garantia,
) error {
	return nil
}

func (f *fakeHTTPGarantiaRepo) Guardar(
	_ context.Context,
	_ *domain.Garantia,
) error {
	return nil
}

func (f *fakeHTTPGarantiaRepo) ObtenerParaActualizar(
	_ context.Context,
	_ uuid.UUID,
) (*domain.Garantia, error) {
	return nil, nil
}

func (f *fakeHTTPGarantiaRepo) Obtener(
	_ context.Context,
	id uuid.UUID,
) (*domain.Garantia, error) {
	f.calls++
	f.ultimoID = id

	return f.garantia, f.err
}

func (f *fakeHTTPGarantiaRepo) ObtenerDetalle(
	_ context.Context,
	id uuid.UUID,
) (*domain.Garantia, []*domain.Evento, error) {
	f.calls++
	f.ultimoID = id

	return f.garantia, f.eventos, f.err
}

func (f *fakeHTTPGarantiaRepo) ObtenerPorFolio(
	_ context.Context,
	_ domain.Folio,
) (*domain.Garantia, error) {
	return nil, nil
}

type fakeHTTPEventoRepo struct {
	eventos  []*domain.Evento
	err      error
	calls    int
	ultimoID uuid.UUID
}

func (f *fakeHTTPEventoRepo) ListarPorGarantia(
	_ context.Context,
	garantiaID uuid.UUID,
) ([]*domain.Evento, error) {
	f.calls++
	f.ultimoID = garantiaID

	return f.eventos, f.err
}

func (f *fakeHTTPEventoRepo) ObtenerPorClaveIdempotencia(
	_ context.Context,
	_ string,
) (*domain.Evento, error) {
	return nil, nil
}

type fakeHTTPImagenRepo struct {
	imagenes       []*domain.Imagen
	listarErr      error
	listarCalls    int
	ultimosEventos []uuid.UUID

	imagen       *domain.Imagen
	obtenerErr   error
	obtenerCalls int
	ultimoID     uuid.UUID
}

func (f *fakeHTTPImagenRepo) Registrar(
	_ context.Context,
	_ *domain.Imagen,
) error {
	return nil
}

func (f *fakeHTTPImagenRepo) Obtener(
	_ context.Context,
	id uuid.UUID,
) (*domain.Imagen, error) {
	f.obtenerCalls++
	f.ultimoID = id

	return f.imagen, f.obtenerErr
}

func (f *fakeHTTPImagenRepo) ListarPorEvento(
	_ context.Context,
	_ uuid.UUID,
) ([]*domain.Imagen, error) {
	return nil, nil
}

func (f *fakeHTTPImagenRepo) ListarPorEventos(
	_ context.Context,
	ids []uuid.UUID,
) ([]*domain.Imagen, error) {
	f.listarCalls++
	f.ultimosEventos = append([]uuid.UUID(nil), ids...)

	return f.imagenes, f.listarErr
}

type fakeHTTPStorage struct {
	objetos    map[string][]byte
	tipos      map[string]string
	getErr     error
	getCalls   int
	ultimaRuta string
}

func (f *fakeHTTPStorage) Store(
	_ context.Context,
	key string,
	contentType string,
	_ int64,
	body io.Reader,
) error {
	if f.objetos == nil {
		f.objetos = map[string][]byte{}
	}
	if f.tipos == nil {
		f.tipos = map[string]string{}
	}

	b, err := io.ReadAll(body)
	if err != nil {
		return err
	}

	f.objetos[key] = append([]byte(nil), b...)
	f.tipos[key] = contentType

	return nil
}

func (f *fakeHTTPStorage) Get(
	_ context.Context,
	key string,
) (outbound.StorageObject, error) {
	f.getCalls++
	f.ultimaRuta = key

	if f.getErr != nil {
		return outbound.StorageObject{}, f.getErr
	}

	body := f.objetos[key]
	contentType := f.tipos[key]

	return outbound.StorageObject{
		Body:        io.NopCloser(bytes.NewReader(body)),
		ContentType: contentType,
		SizeBytes:   int64(len(body)),
	}, nil
}

func (f *fakeHTTPStorage) Delete(
	_ context.Context,
	key string,
) error {
	if f.objetos != nil {
		delete(f.objetos, key)
	}
	if f.tipos != nil {
		delete(f.tipos, key)
	}

	return nil
}

func buildHTTPRouter(
	identity outbound.Identity,
	garantias outbound.GarantiaRepo,
	bandeja outbound.BandejaRepo,
	eventos outbound.EventoRepo,
) http.Handler {
	return buildHTTPRouterConImagenes(
		identity,
		garantias,
		bandeja,
		eventos,
		&fakeHTTPImagenRepo{},
		&fakeHTTPStorage{},
	)
}

func buildHTTPRouterConImagenes(
	identity outbound.Identity,
	garantias outbound.GarantiaRepo,
	bandeja outbound.BandejaRepo,
	eventos outbound.EventoRepo,
	imagenes outbound.ImagenRepo,
	storage outbound.StorageProvider,
) http.Handler {
	return buildHTTPRouterCompleto(identity, garantias, bandeja, eventos, imagenes, storage, ventasEco{})
}

// buildHTTPRouterConVentas es el router de lectura con otro puerto de ventas.
func buildHTTPRouterConVentas(
	identity outbound.Identity,
	bandeja outbound.BandejaRepo,
	ventas outbound.VentasClientes,
) http.Handler {
	return buildHTTPRouterCompleto(identity, nil, bandeja, nil, &fakeHTTPImagenRepo{}, &fakeHTTPStorage{}, ventas)
}

func buildHTTPRouterCompleto(
	identity outbound.Identity,
	garantias outbound.GarantiaRepo,
	bandeja outbound.BandejaRepo,
	eventos outbound.EventoRepo,
	imagenes outbound.ImagenRepo,
	storage outbound.StorageProvider,
	ventas outbound.VentasClientes,
) http.Handler {
	if garantiaFake, ok := garantias.(*fakeHTTPGarantiaRepo); ok {
		if eventoFake, ok := eventos.(*fakeHTTPEventoRepo); ok {
			garantiaFake.eventos = eventoFake.eventos
			if garantiaFake.err == nil && eventoFake.err != nil {
				garantiaFake.err = eventoFake.err
			}
		}
	}

	consultas := app.NewConsultas(app.ConsultasDeps{
		Ventas:    ventas,
		Garantias: garantias,
		Bandeja:   bandeja,
		Eventos:   eventos,
		Imagenes:  imagenes,
		Storage:   storage,
		Identity:  identity,
		Clock:     relojHTTPFijo{},
	})

	r := chi.NewRouter()
	garhttp.MountRouter(r, garhttp.Deps{
		Consultas: consultas,
		Comandos: app.NewService(app.Deps{
			Ventas:       ventas,
			Bandeja:      bandeja,
			GarantiaRepo: garantias,
			EventoRepo:   eventos,
			ImagenRepo:   imagenes,
			Storage:      storage,
			Identity:     identity,
		}),
	})

	return r
}

func fixtureHTTPGarantia() (*domain.Garantia, *domain.Evento) {
	garantiaID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	articuloID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	eventoID := uuid.MustParse("33333333-3333-3333-3333-333333333333")

	clienteID := 25
	ventaID := 80
	articuloMicrosipID := 150
	estadoCuenta := domain.EstadoCuentaLiquidada
	ruta := domain.RutaReparacionTaller
	rolDecisor := domain.RolDecisorTecnica

	lat := 19.4326
	lon := -99.1332

	vigencia := time.Date(
		2027, time.January, 31,
		0, 0, 0, 0,
		time.UTC,
	)

	zonaMexico := time.FixedZone("CST", -6*60*60)

	createdAt := time.Date(
		2026, time.October, 13,
		9, 0, 0, 0,
		zonaMexico,
	)

	updatedAt := time.Date(
		2026, time.October, 13,
		9, 30, 0, 0,
		zonaMexico,
	)

	articulo := domain.HydrateArticulo(domain.HydrateArticuloParams{
		ID:          articuloID,
		GarantiaID:  garantiaID,
		Rol:         domain.RolArticuloOriginal,
		ArticuloID:  &articuloMicrosipID,
		Clave:       "SALA-001",
		Description: "Respaldo dañado",
		Ruta:        &ruta,
		Etapa:       domain.EtapaEnTaller,
		Ubicacion:   domain.UbicacionTaller,
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
	})

	garantia := domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID:             garantiaID,
		Folio:          domain.Folio("GA-000123"),
		Origen:         domain.OrigenFolioCliente,
		ClienteID:      &clienteID,
		ClienteNombre:  "Martha Elena Cisneros",
		VentaID:        &ventaID,
		EstadoCuenta:   &estadoCuenta,
		Estado:         domain.EstadoFolioEnProceso,
		Description:    "Garantía de sala",
		VigenciaHasta:  &vigencia,
		Calle:          "Reforma",
		NumeroExterior: "123",
		Colonia:        "Centro",
		Localidad:      "Centro",
		Ciudad:         "Ciudad de México",
		CodigoPostal:   "06000",
		GPSLat:         &lat,
		GPSLon:         &lon,
		AbiertoPor:     "ruben",
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
		Articulos:      []*domain.Articulo{articulo},
	})

	etapaDesde := domain.EtapaEnRevision
	etapaHasta := domain.EtapaEnTaller

	evento := domain.HydrateEvento(domain.HydrateEventoParams{
		ID:                eventoID,
		GarantiaID:        garantiaID,
		ArticuloRef:       &articuloID,
		Tipo:              domain.TipoEventoDiagnosticoRegistrado,
		Description:       "Se envía al taller",
		EtapaDesde:        &etapaDesde,
		EtapaHasta:        &etapaHasta,
		Usuario:           "ruben",
		RolDecisor:        &rolDecisor,
		GPSLat:            &lat,
		GPSLon:            &lon,
		CreatedAt:         updatedAt,
		DeviceCreatedAt:   updatedAt,
		ClaveIdempotencia: "44444444-4444-4444-4444-444444444444",
	})

	return garantia, evento
}

func (f *fakeHTTPBandejaRepo) Resumir(
	_ context.Context,
	filtros outbound.ListarGarantiasFiltros,
) ([]outbound.FolioResumido, error) {
	f.resumirCalls++
	f.filtros = filtros

	return f.resumen, f.resumirErr
}

func (f *fakeHTTPBandejaRepo) EventosDeFolios(
	_ context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID][]*domain.Evento, error) {
	f.eventosIDs = ids

	return f.eventos, f.eventosErr
}

// relojHTTPFijo es el "ahora" de las pruebas de lectura: 20 oct 2026, 15:00
// UTC, siete días después del folio de fixtureHTTPGarantia.
type relojHTTPFijo struct{}

func (relojHTTPFijo) Now() time.Time { return time.Date(2026, 10, 20, 15, 0, 0, 0, time.UTC) }

func (f *fakeHTTPBandejaRepo) Contar(_ context.Context, filtros outbound.ListarGarantiasFiltros) (int, error) {
	f.contarFiltros = filtros

	return f.total, nil
}

func (f *fakeHTTPBandejaRepo) FoliosAbiertosDeCliente(_ context.Context, clienteID int) ([]outbound.FolioDeVenta, error) {
	f.abiertosClienteID = clienteID

	return f.abiertos, nil
}

func (f *fakeHTTPBandejaRepo) GarantiasAbiertasDeCliente(_ context.Context, clienteID int) ([]*domain.Garantia, error) {
	f.abiertosClienteID = clienteID

	return f.abiertas, f.abiertasErr
}
