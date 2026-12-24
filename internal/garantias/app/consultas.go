// Package app contiene los casos de uso de garantías.
package app

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// FiltrosBandeja son los filtros que comparten la bandeja y los contadores:
// todos los de GET /garantias excepto la vista y la paginación. Los dos casos
// de uso los traducen con el mismo filtrosDeBandeja, así que un contador y la
// lista de su vista nunca filtran distinto.
//
// Mios deja sólo los folios que abrió el usuario autenticado ("Mis folios" de
// la app).
type FiltrosBandeja struct {
	// Q busca por folio, nombre del cliente o descripción de un artículo; se
	// normaliza con domain.NormalizarBusqueda.
	Q         string
	Mios      bool
	Estado    *domain.EstadoFolio
	Origen    *domain.OrigenFolio
	ClienteID *int
	Etapa     *domain.Etapa
	Ubicacion *domain.Ubicacion
	Desde     *time.Time
	Hasta     *time.Time
}

// BandejaQuery contiene los filtros y la paginación de la bandeja. Vista deja
// sólo los folios de esa vista de pendientes; la regla vive en
// domain.VistaDeFolio.
type BandejaQuery struct {
	FiltrosBandeja

	Vista  *domain.Vista
	Cursor string
	Limite int
}

// FolioConSeguimiento es un folio de la bandeja con lo que se deriva de él.
type FolioConSeguimiento struct {
	Garantia    *domain.Garantia
	Seguimiento domain.Seguimiento
}

// PaginaBandeja es una página de la bandeja.
type PaginaBandeja struct {
	Items           []FolioConSeguimiento
	SiguienteCursor string
}

// Detalle contiene la garantía, su línea de tiempo, las imágenes agrupadas
// por evento y lo que se deriva de ellos: el seguimiento del folio, la ruta y
// el siguiente paso de cada artículo y la auditoría de la entrega.
type Detalle struct {
	Garantia          *domain.Garantia
	Eventos           []*domain.Evento
	ImagenesPorEvento map[uuid.UUID][]*domain.Imagen
	Seguimiento       domain.Seguimiento
	Rutas             map[uuid.UUID]domain.RutaArticulo
	PasosArticulo     map[uuid.UUID]domain.SiguientePaso
	Auditoria         *AuditoriaEntregaVista
}

// AuditoriaEntregaVista es la auditoría de la entrega que ve la oficina en la
// pestaña Auditoría: la guardada al cerrar o, si el folio está entregado y
// aún no se cierra, la que resultaría al cerrarlo.
type AuditoriaEntregaVista struct {
	Resultado             domain.AuditoriaGPS
	DistanciaM            *float64
	EntregadoEn           *time.Time
	RequiereJustificacion bool
}

// Contadores son los totales de la bandeja por vista de pendientes.
type Contadores struct {
	Todas  int
	Vistas map[domain.Vista]int
}

// ContadoresQuery acota los contadores con los mismos filtros de la bandeja.
type ContadoresQuery = FiltrosBandeja

// maxFoliosPorVista es el tope de folios que una vista puede pasar como
// filtro de IDs a la consulta paginada. Una vista sólo contiene folios
// activos, así que el tope es holgado; existe para que Firebird nunca reciba
// un IN más largo del que admite.
const maxFoliosPorVista = 1000

// ImagenDescarga contiene la metadata persistida y el blob asociado.
type ImagenDescarga struct {
	Imagen *domain.Imagen
	Objeto outbound.StorageObject
}

// ConsultasDeps contiene las dependencias del lado de lectura.
type ConsultasDeps struct {
	Garantias outbound.GarantiaRepo
	Bandeja   outbound.BandejaRepo
	Eventos   outbound.EventoRepo
	Imagenes  outbound.ImagenRepo
	Storage   outbound.StorageProvider
	Identity  outbound.Identity
	// Clock da el "ahora" de los días en fase; si falta, se usa el reloj real.
	Clock outbound.Clock
	// Ventas lee las ventas del cliente para abrir un folio desde una venta.
	Ventas outbound.VentasClientes
}

// Consultas implementa las operaciones de lectura del módulo.
type Consultas struct {
	garantias outbound.GarantiaRepo
	bandeja   outbound.BandejaRepo
	eventos   outbound.EventoRepo
	imagenes  outbound.ImagenRepo
	storage   outbound.StorageProvider
	identity  outbound.Identity
	clock     outbound.Clock
	ventas    outbound.VentasClientes
}

// NewConsultas crea el servicio de consultas.
func NewConsultas(deps ConsultasDeps) *Consultas {
	return &Consultas{
		garantias: deps.Garantias,
		bandeja:   deps.Bandeja,
		eventos:   deps.Eventos,
		imagenes:  deps.Imagenes,
		storage:   deps.Storage,
		identity:  deps.Identity,
		clock:     relojOReal(deps.Clock),
		ventas:    deps.Ventas,
	}
}

func relojOReal(c outbound.Clock) outbound.Clock {
	if c == nil {
		return outbound.ProductionClock{}
	}
	return c
}

// ValidarAutenticacion comprueba que exista un usuario antes de procesar
// entradas HTTP que podrían fallar por validación.
func (c *Consultas) ValidarAutenticacion(ctx context.Context) error {
	_, err := c.identity.UsuarioActual(ctx)
	return err
}

// Bandeja devuelve una página de garantías después de validar el acceso,
// cada folio con su seguimiento (fase, días, detenido, siguiente paso, vista,
// hitos).
func (c *Consultas) Bandeja(
	ctx context.Context,
	q BandejaQuery,
) (PaginaBandeja, error) {
	if err := c.autorizarLectura(ctx); err != nil {
		return PaginaBandeja{}, err
	}

	filtros, err := c.filtrosDeBandeja(ctx, q.FiltrosBandeja)
	if err != nil {
		return PaginaBandeja{}, err
	}
	if q.Vista != nil {
		ids, err := c.foliosDeVista(ctx, filtros, *q.Vista)
		if err != nil {
			return PaginaBandeja{}, err
		}
		filtros.IDs = ids
	}

	paginacion := outbound.Paginacion{
		Cursor: q.Cursor,
		Limite: q.Limite,
	}

	pagina, err := c.bandeja.Listar(ctx, filtros, paginacion)
	if err != nil {
		return PaginaBandeja{}, err
	}
	return c.conSeguimiento(ctx, pagina)
}

// filtrosDeBandeja traduce los filtros de la bandeja al repositorio. Es el
// único sitio donde se arman: Bandeja y Contadores lo llaman los dos.
func (c *Consultas) filtrosDeBandeja(ctx context.Context, f FiltrosBandeja) (outbound.ListarGarantiasFiltros, error) {
	busqueda, err := busquedaPtr(f.Q)
	if err != nil {
		return outbound.ListarGarantiasFiltros{}, err
	}
	filtros := outbound.ListarGarantiasFiltros{
		Q:         busqueda,
		Estado:    f.Estado,
		Origen:    f.Origen,
		ClienteID: f.ClienteID,
		Etapa:     f.Etapa,
		Ubicacion: f.Ubicacion,
		Desde:     f.Desde,
		Hasta:     f.Hasta,
	}
	if err := c.filtrarMios(ctx, f.Mios, &filtros); err != nil {
		return outbound.ListarGarantiasFiltros{}, err
	}
	return filtros, nil
}

// filtrarMios pone en los filtros el nombre del usuario autenticado,
// normalizado igual que ABIERTO_POR al guardarse (recortado y en NFC).
func (c *Consultas) filtrarMios(ctx context.Context, mios bool, f *outbound.ListarGarantiasFiltros) error {
	if !mios {
		return nil
	}
	u, err := c.identity.UsuarioActual(ctx)
	if err != nil {
		return err
	}
	nombre := domain.NormalizarUsuario(u.Nombre)
	f.AbiertoPor = &nombre
	return nil
}

// foliosDeVista resuelve en Go qué folios están en la vista pedida.
func (c *Consultas) foliosDeVista(ctx context.Context, f outbound.ListarGarantiasFiltros, vista domain.Vista) ([]uuid.UUID, error) {
	resumen, err := c.bandeja.Resumir(ctx, f)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0)
	for _, r := range resumen {
		if v, ok := domain.VistaDeFolio(r.Estado, r.Origen, r.Etapas); ok && v == vista {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) > maxFoliosPorVista {
		return nil, domain.ErrVistaDemasiadosFolios
	}
	return ids, nil
}

func (c *Consultas) conSeguimiento(ctx context.Context, pagina outbound.Pagina[*domain.Garantia]) (PaginaBandeja, error) {
	ids := make([]uuid.UUID, 0, len(pagina.Items))
	for _, g := range pagina.Items {
		ids = append(ids, g.ID())
	}
	eventos, err := c.bandeja.EventosDeFolios(ctx, ids)
	if err != nil {
		return PaginaBandeja{}, err
	}
	ahora := c.clock.Now()
	items := make([]FolioConSeguimiento, 0, len(pagina.Items))
	for _, g := range pagina.Items {
		items = append(items, FolioConSeguimiento{
			Garantia:    g,
			Seguimiento: domain.CalcularSeguimiento(g, eventos[g.ID()], ahora),
		})
	}
	return PaginaBandeja{Items: items, SiguienteCursor: pagina.SiguienteCursor}, nil
}

// Contadores devuelve cuántos folios hay en cada vista de pendientes y en
// total, con los mismos filtros de la bandeja. Con Mios, el contador
// por_entregar es el del menú lateral de la app (D3).
func (c *Consultas) Contadores(ctx context.Context, q ContadoresQuery) (Contadores, error) {
	if err := c.autorizarLectura(ctx); err != nil {
		return Contadores{}, err
	}
	filtros, err := c.filtrosDeBandeja(ctx, q)
	if err != nil {
		return Contadores{}, err
	}
	resumen, err := c.bandeja.Resumir(ctx, filtros)
	if err != nil {
		return Contadores{}, err
	}
	folios := make([]domain.ResumenFolio, 0, len(resumen))
	for _, r := range resumen {
		folios = append(folios, r.ResumenFolio)
	}
	todas, err := c.bandeja.Contar(ctx, filtros)
	if err != nil {
		return Contadores{}, err
	}
	return Contadores{Todas: todas, Vistas: domain.ContadoresVistas(folios)}, nil
}

// Detalle devuelve una garantía junto con sus eventos.
func (c *Consultas) Detalle(
	ctx context.Context,
	id uuid.UUID,
) (Detalle, error) {
	if err := c.autorizarLectura(ctx); err != nil {
		return Detalle{}, err
	}

	garantia, eventos, err := c.garantias.ObtenerDetalle(ctx, id)
	if err != nil {
		return Detalle{}, err
	}

	eventoIDs := make([]uuid.UUID, 0, len(eventos))
	imagenesPorEvento := make(map[uuid.UUID][]*domain.Imagen, len(eventos))

	for _, evento := range eventos {
		eventoIDs = append(eventoIDs, evento.ID())
		imagenesPorEvento[evento.ID()] = []*domain.Imagen{}
	}

	imagenes := make([]*domain.Imagen, 0)
	if len(eventoIDs) > 0 {
		imagenes, err = c.imagenes.ListarPorEventos(ctx, eventoIDs)
		if err != nil {
			return Detalle{}, err
		}
	}

	for _, imagen := range imagenes {
		imagenesPorEvento[imagen.EventoID()] = append(
			imagenesPorEvento[imagen.EventoID()],
			imagen,
		)
	}

	return derivarDetalle(Detalle{
		Garantia:          garantia,
		Eventos:           eventos,
		ImagenesPorEvento: imagenesPorEvento,
	}, c.clock.Now()), nil
}

// derivarDetalle agrega al detalle lo que se calcula de la garantía y sus
// eventos.
func derivarDetalle(d Detalle, ahora time.Time) Detalle {
	g := d.Garantia
	d.Seguimiento = domain.CalcularSeguimiento(g, d.Eventos, ahora)
	d.Rutas = make(map[uuid.UUID]domain.RutaArticulo, g.ArticulosCount())
	d.PasosArticulo = make(map[uuid.UUID]domain.SiguientePaso)
	for a := range g.Articulos() {
		d.Rutas[a.ID()] = domain.CalcularRutaArticulo(g, a, d.Eventos)
		if p, ok := domain.SiguientePasoArticulo(g, a); ok {
			d.PasosArticulo[a.ID()] = p
		}
	}
	d.Auditoria = auditoriaDe(g, d.Eventos)
	return d
}

// auditoriaDe arma la auditoría de la entrega. Un folio cerrado muestra la
// que se guardó en su folio_cerrado; uno entregado, la que resultaría al
// cerrarlo ahora (con la misma regla de domain.AuditarEntrega). Antes de la
// entrega no hay auditoría.
func auditoriaDe(g *domain.Garantia, eventos []*domain.Evento) *AuditoriaEntregaVista {
	if g.Estado() != domain.EstadoFolioEntregado && g.Estado() != domain.EstadoFolioCerrado {
		return nil
	}
	var vista AuditoriaEntregaVista
	for _, e := range eventos {
		if e.Tipo() == domain.TipoEventoFolioEntregado {
			t := e.DeviceCreatedAt()
			vista.EntregadoEn = &t
		}
		if e.Tipo() == domain.TipoEventoFolioCerrado && e.AuditoriaGPS() != nil {
			vista.Resultado = *e.AuditoriaGPS()
			vista.DistanciaM = e.DistanciaEntregaM()
		}
	}
	if g.Estado() == domain.EstadoFolioEntregado || vista.Resultado == "" {
		entrega, recolecciones := puntosDeAuditoria(eventos)
		previa := domain.PrevisualizarAuditoria(entrega, recolecciones)
		vista.Resultado = previa.Resultado
		vista.DistanciaM = previa.DistanciaM
		vista.RequiereJustificacion = g.Estado() == domain.EstadoFolioEntregado &&
			previa.Resultado == domain.AuditoriaGPSConDesvio
	}
	return &vista
}

// ObtenerImagen valida que garantía, evento e imagen formen la misma ruta y
// devuelve el blob sin revelar qué identificador fue el que no coincidió.
func (c *Consultas) ObtenerImagen(
	ctx context.Context,
	garantiaID uuid.UUID,
	eventoID uuid.UUID,
	imagenID uuid.UUID,
) (ImagenDescarga, error) {
	if err := c.autorizarLectura(ctx); err != nil {
		return ImagenDescarga{}, err
	}

	_, eventos, err := c.garantias.ObtenerDetalle(ctx, garantiaID)
	if err != nil {
		if errors.Is(err, domain.ErrGarantiaNoEncontrada) {
			return ImagenDescarga{}, domain.ErrImagenNoEncontrada
		}
		return ImagenDescarga{}, err
	}

	eventoValido := false
	for _, evento := range eventos {
		if evento.ID() == eventoID && evento.GarantiaID() == garantiaID {
			eventoValido = true
			break
		}
	}

	if !eventoValido {
		return ImagenDescarga{}, domain.ErrImagenNoEncontrada
	}

	imagen, err := c.imagenes.Obtener(ctx, imagenID)
	if err != nil {
		if errors.Is(err, domain.ErrImagenNoEncontrada) {
			return ImagenDescarga{}, domain.ErrImagenNoEncontrada
		}
		return ImagenDescarga{}, err
	}

	if imagen.EventoID() != eventoID {
		return ImagenDescarga{}, domain.ErrImagenNoEncontrada
	}

	objeto, err := c.storage.Get(ctx, imagen.Ruta())
	if err != nil {
		return ImagenDescarga{}, err
	}

	return ImagenDescarga{
		Imagen: imagen,
		Objeto: objeto,
	}, nil
}

func (c *Consultas) autorizarLectura(ctx context.Context) error {
	_, err := c.identity.UsuarioActual(ctx)
	if err != nil {
		return err
	}

	permitido, err := c.identity.TienePermiso(ctx, domain.PermisoLeer)
	if err != nil {
		return err
	}

	if !permitido {
		return domain.ErrPermisoDenegado
	}

	return nil
}

// AutorizarCatalogos valida el permiso de lectura para consultar catalogos.
func (c *Consultas) AutorizarCatalogos(ctx context.Context) error {
	return c.autorizarLectura(ctx)
}

// FolioRef identifica un folio abierto y trae la banda de la app del
// cobrador: en qué paso va, desde cuándo, su tono y lo que le toca.
type FolioRef struct {
	ID      uuid.UUID
	Folio   domain.Folio
	Resumen domain.ResumenCobrador
}

// VentaParaGarantia es una venta del cliente lista para elegir en "Abrir
// folio": su vigencia, si todavía cubre hoy, su estado de cuenta y, si ya
// tiene, el folio abierto que la pantalla muestra en lugar de abrir otro.
type VentaParaGarantia struct {
	Venta           outbound.VentaCliente
	VigenciaHasta   time.Time
	Vigente         bool
	EstadoCuenta    domain.EstadoCuenta
	GarantiaAbierta *FolioRef
}

// VentasCliente es el cliente con sus ventas para abrir un folio y los folios
// abiertos que todavía no tienen venta (por vincular), que no salen en
// ninguna venta.
type VentasCliente struct {
	Cliente     outbound.ClienteVentas
	Ventas      []VentaParaGarantia
	PorVincular []FolioRef
}

// VentasDeCliente devuelve las ventas del cliente con sus artículos, la
// vigencia de la garantía de cada una y su estado de cuenta. Pide el permiso
// de abrir folios, porque es el primer paso de abrir uno, y además el de leer
// clientes (clientes:leer): son datos del cliente, y abrir garantías no debe
// bastar para consultarlos.
//
// Con folio (no vacío) devuelve sólo esa venta del cliente, de cualquier
// antigüedad, o ninguna; sin folio devuelve las recientes. Es lo que la
// pantalla de escritorio usa para vincular una venta que no está entre las
// recientes.
func (c *Consultas) VentasDeCliente(ctx context.Context, clienteID int, folio string) (VentasCliente, error) {
	if _, err := c.identity.UsuarioActual(ctx); err != nil {
		return VentasCliente{}, err
	}
	permitido, err := c.identity.TienePermiso(ctx, domain.PermisoCrear)
	if err != nil {
		return VentasCliente{}, err
	}
	if !permitido {
		return VentasCliente{}, domain.ErrPermisoDenegado
	}
	if c.ventas == nil {
		return VentasCliente{}, errVentasSinConfigurar
	}
	puede, err := c.ventas.PuedeVerClientes(ctx)
	if err != nil {
		return VentasCliente{}, err
	}
	if !puede {
		return VentasCliente{}, domain.ErrPermisoDenegado
	}
	cliente, ok, err := c.leerVentas(ctx, clienteID, strings.TrimSpace(folio))
	if err != nil {
		return VentasCliente{}, err
	}
	if !ok {
		return VentasCliente{}, domain.ErrClienteNoEncontrado
	}
	abiertos, porVincular, err := c.foliosAbiertosDeCliente(ctx, clienteID)
	if err != nil {
		return VentasCliente{}, err
	}
	hoy := domain.HoyEnNegocio(c.clock.Now())
	out := VentasCliente{
		Cliente: cliente, Ventas: make([]VentaParaGarantia, 0, len(cliente.Ventas)), PorVincular: porVincular,
	}
	for _, v := range cliente.Ventas {
		vigencia := domain.VigenciaDeVenta(v.Fecha)
		out.Ventas = append(out.Ventas, VentaParaGarantia{
			Venta:           v,
			VigenciaHasta:   vigencia,
			Vigente:         domain.GarantiaVigente(vigencia, hoy),
			EstadoCuenta:    domain.EstadoCuentaDeSaldo(v.Saldo),
			GarantiaAbierta: abiertos[v.VentaID],
		})
	}
	return out, nil
}

// leerVentas lee las ventas recientes del cliente, o sólo la del folio dado.
// Un folio más ancho que la columna no puede coincidir con ninguna: se lee
// como "ninguna venta" sin llegar a la consulta.
func (c *Consultas) leerVentas(ctx context.Context, clienteID int, folio string) (outbound.ClienteVentas, bool, error) {
	if folio == "" {
		return c.ventas.VentasDeCliente(ctx, clienteID, nil)
	}
	if utf8.RuneCountInString(folio) > anchoFolioVenta {
		folio = ""
	}
	return c.ventas.VentaDeClientePorFolio(ctx, clienteID, folio)
}

// foliosAbiertosDeCliente devuelve, por venta, el folio del cliente que no
// está cerrado ni cancelado (el más antiguo si hubiera dos), y aparte los
// folios de cliente abiertos sin venta (por vincular), cada uno con su banda
// calculada aquí sobre su seguimiento. El repositorio filtra por estado; no
// hay tope de página. Son dos consultas más la de artículos, sin importar
// cuántos folios tenga el cliente.
func (c *Consultas) foliosAbiertosDeCliente(ctx context.Context, clienteID int) (map[int]*FolioRef, []FolioRef, error) {
	abiertas, err := c.bandeja.GarantiasAbiertasDeCliente(ctx, clienteID)
	if err != nil {
		return nil, nil, err
	}
	porVenta := map[int]*FolioRef{}
	porVincular := []FolioRef{}
	if len(abiertas) == 0 {
		return porVenta, porVincular, nil
	}
	ids := make([]uuid.UUID, 0, len(abiertas))
	for _, g := range abiertas {
		ids = append(ids, g.ID())
	}
	eventos, err := c.bandeja.EventosDeFolios(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	ahora := c.clock.Now()
	for _, g := range abiertas {
		ref := FolioRef{
			ID: g.ID(), Folio: g.Folio(),
			Resumen: domain.ResumenCobradorDe(domain.CalcularSeguimiento(g, eventos[g.ID()], ahora)),
		}
		switch venta := g.VentaID(); {
		case g.PorVincular():
			porVincular = append(porVincular, ref)
		case venta != nil:
			if _, ya := porVenta[*venta]; !ya {
				porVenta[*venta] = &ref
			}
		}
	}
	return porVenta, porVincular, nil
}

// busquedaPtr normaliza q; vacío es "sin búsqueda" (nil).
func busquedaPtr(q string) (*string, error) {
	n, err := domain.NormalizarBusqueda(q)
	if err != nil || n == "" {
		return nil, err
	}
	return &n, nil
}
