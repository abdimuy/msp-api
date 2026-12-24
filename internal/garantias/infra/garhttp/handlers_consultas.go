package garhttp

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// Handlers contiene los handlers HTTP de lectura de garantías.
type Handlers struct {
	consultas *app.Consultas
}

// NewHandlers crea los handlers HTTP del módulo.
func NewHandlers(consultas *app.Consultas) *Handlers {
	return &Handlers{
		consultas: consultas,
	}
}

// ListarGarantias atiende la bandeja de garantías.
func (h *Handlers) ListarGarantias(
	ctx context.Context,
	in *ListarGarantiasRequest,
) (*ListarGarantiasResponse, error) {
	if err := h.consultas.ValidarAutenticacion(ctx); err != nil {
		return nil, mapAppError(ctx, err)
	}

	query, err := buildBandejaQuery(in)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	pagina, err := h.consultas.Bandeja(ctx, query)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	items := make([]GarantiaDTO, 0, len(pagina.Items))
	for _, folio := range pagina.Items {
		dto := garantiaDTO(folio.Garantia)
		dto.Seguimiento = seguimientoDTO(folio.Garantia, folio.Seguimiento)
		items = append(items, dto)
	}

	out := &ListarGarantiasResponse{}
	out.Body.Items = items
	out.Body.NextCursor = pagina.SiguienteCursor
	out.Body.HasMore = pagina.SiguienteCursor != ""

	return out, nil
}

// ObtenerGarantia devuelve un folio con sus artículos y línea de tiempo.
func (h *Handlers) ObtenerGarantia(
	ctx context.Context,
	in *ObtenerGarantiaRequest,
) (*ObtenerGarantiaResponse, error) {
	if err := h.consultas.ValidarAutenticacion(ctx); err != nil {
		return nil, mapAppError(ctx, err)
	}

	id, err := uuid.Parse(in.ID)
	if err != nil {
		return nil, mapAppError(ctx, errorValidacion(
			"invalid_uuid",
			"el identificador de la garantía no es un UUID válido",
		))
	}

	detalle, err := h.consultas.Detalle(ctx, id)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	articulos := map[uuid.UUID]*domain.Articulo{}
	for a := range detalle.Garantia.Articulos() {
		articulos[a.ID()] = a
	}
	eventos := make([]EventoDTO, 0, len(detalle.Eventos))
	for _, evento := range detalle.Eventos {
		var articulo *domain.Articulo
		if ref := evento.ArticuloRef(); ref != nil {
			articulo = articulos[*ref]
		}
		eventos = append(
			eventos,
			eventoDTO(evento, articulo, detalle.ImagenesPorEvento[evento.ID()]),
		)
	}

	out := &ObtenerGarantiaResponse{}
	out.Body.Garantia = detalleGarantiaDTO(detalle)
	out.Body.Eventos = eventos
	out.Body.Auditoria = auditoriaDTO(detalle.Auditoria)

	return out, nil
}

func buildBandejaQuery(in *ListarGarantiasRequest) (app.BandejaQuery, error) {
	limit, err := parseLimit(in.Limit)
	if err != nil {
		return app.BandejaQuery{}, err
	}

	filtros, err := buildFiltrosBandeja(&in.FiltrosBandejaParams)
	if err != nil {
		return app.BandejaQuery{}, err
	}

	vista, err := parseVista(in.Vista)
	if err != nil {
		return app.BandejaQuery{}, err
	}

	return app.BandejaQuery{
		FiltrosBandeja: filtros,
		Vista:          vista,
		Cursor:         in.Cursor,
		Limite:         limit,
	}, nil
}

// buildFiltrosBandeja valida y traduce los filtros compartidos de la bandeja
// y los contadores. Es el único constructor: un filtro nuevo de la bandeja
// llega a los contadores sin tocar su handler.
func buildFiltrosBandeja(in *FiltrosBandejaParams) (app.FiltrosBandeja, error) {
	estado, err := parseEstado(in.Estado)
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	origen, err := parseOrigen(in.Origen)
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	clienteID, err := parseClienteID(in.ClienteID)
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	etapa, err := parseEtapa(in.Etapa)
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	ubicacion, err := parseUbicacion(in.Ubicacion)
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	desde, err := parseFechaFiltro(in.Desde, "desde")
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	hasta, err := parseFechaFiltro(in.Hasta, "hasta")
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	mios, err := parseBool(in.Mios, "mios")
	if err != nil {
		return app.FiltrosBandeja{}, err
	}

	if desde != nil && hasta != nil && desde.After(*hasta) {
		return app.FiltrosBandeja{}, errorValidacion(
			"invalid_date_range",
			"el parámetro desde no puede ser posterior a hasta",
		)
	}

	return app.FiltrosBandeja{
		Q:         in.Q,
		Mios:      mios,
		Estado:    estado,
		Origen:    origen,
		ClienteID: clienteID,
		Etapa:     etapa,
		Ubicacion: ubicacion,
		Desde:     desde,
		Hasta:     hasta,
	}, nil
}

func parseLimit(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}

	limit, err := strconv.Atoi(raw)
	if err != nil || limit <= 0 {
		return 0, errorValidacion(
			"invalid_limit",
			"el parámetro limit debe ser un entero positivo",
		)
	}

	return limit, nil
}

func parseClienteID(raw string) (*int, error) {
	if raw == "" {
		//nolint:nilnil // nil indica que el filtro opcional no fue enviado.
		return nil, nil
	}

	parsed, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || parsed <= 0 {
		return nil, errorValidacion(
			"invalid_cliente_id",
			"el parámetro cliente_id debe ser un entero positivo",
		)
	}

	id := int(parsed)
	return &id, nil
}

func parseEstado(raw string) (*domain.EstadoFolio, error) {
	if raw == "" {
		//nolint:nilnil // nil indica que el filtro opcional no fue enviado.
		return nil, nil
	}

	estado, err := domain.ParseEstadoFolio(raw)
	if err != nil {
		return nil, errorValidacion(
			"invalid_estado",
			"el parámetro estado no es válido",
		)
	}

	return &estado, nil
}

func parseOrigen(raw string) (*domain.OrigenFolio, error) {
	if raw == "" {
		//nolint:nilnil // nil indica que el filtro opcional no fue enviado.
		return nil, nil
	}

	origen, err := domain.ParseOrigenFolio(raw)
	if err != nil {
		return nil, errorValidacion(
			"invalid_origen",
			"el parámetro origen no es válido",
		)
	}

	return &origen, nil
}

func parseEtapa(raw string) (*domain.Etapa, error) {
	if raw == "" {
		//nolint:nilnil // nil indica que el filtro opcional no fue enviado.
		return nil, nil
	}

	etapa, err := domain.ParseEtapa(raw)
	if err != nil {
		return nil, errorValidacion(
			"invalid_etapa",
			"el parámetro etapa no es válido",
		)
	}

	return &etapa, nil
}

func parseUbicacion(raw string) (*domain.Ubicacion, error) {
	if raw == "" {
		//nolint:nilnil // nil indica que el filtro opcional no fue enviado.
		return nil, nil
	}

	ubicacion, err := domain.ParseUbicacion(raw)
	if err != nil {
		return nil, errorValidacion(
			"invalid_ubicacion",
			"el parámetro ubicacion no es válido",
		)
	}

	return &ubicacion, nil
}

func parseFechaFiltro(raw, nombre string) (*time.Time, error) {
	if raw == "" {
		//nolint:nilnil // nil indica que el filtro opcional no fue enviado.
		return nil, nil
	}

	fecha, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, errorValidacion(
			"invalid_"+nombre,
			"el parámetro "+nombre+" no es una fecha RFC3339 válida",
		)
	}

	fecha = fecha.UTC()

	return &fecha, nil
}

// Contadores atiende GET /garantias/contadores.
func (h *Handlers) Contadores(
	ctx context.Context,
	in *ContadoresRequest,
) (*ContadoresResponse, error) {
	if err := h.consultas.ValidarAutenticacion(ctx); err != nil {
		return nil, mapAppError(ctx, err)
	}
	filtros, err := buildFiltrosBandeja(&in.FiltrosBandejaParams)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	contadores, err := h.consultas.Contadores(ctx, filtros)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	out := &ContadoresResponse{}
	out.Body.Todas = contadores.Todas
	out.Body.Vistas = make([]ContadorVistaDTO, 0, len(contadores.Vistas))
	for _, v := range domain.Vistas() {
		out.Body.Vistas = append(out.Body.Vistas, ContadorVistaDTO{
			Codigo: v.String(), Etiqueta: v.Etiqueta(), Total: contadores.Vistas[v],
		})
	}
	return out, nil
}

func parseBool(raw, nombre string) (bool, error) {
	switch raw {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, errorValidacion("invalid_"+nombre, "el parámetro "+nombre+" debe ser true o false")
}

func parseVista(raw string) (*domain.Vista, error) {
	if raw == "" {
		//nolint:nilnil // nil indica que el filtro opcional no fue enviado.
		return nil, nil
	}
	vista, err := domain.ParseVista(raw)
	if err != nil {
		return nil, errorValidacion("invalid_vista", "el parámetro vista no es válido")
	}
	return &vista, nil
}

// VentasDeCliente atiende GET /garantias/clientes/{cliente_id}/ventas.
func (h *Handlers) VentasDeCliente(
	ctx context.Context,
	in *VentasDeClienteRequest,
) (*VentasDeClienteResponse, error) {
	if err := h.consultas.ValidarAutenticacion(ctx); err != nil {
		return nil, mapAppError(ctx, err)
	}
	clienteID, err := parseClienteID(in.ClienteID)
	if err != nil || clienteID == nil {
		return nil, mapAppError(ctx, errorValidacion(
			"invalid_cliente_id",
			"el parámetro cliente_id debe ser un entero positivo",
		))
	}

	res, err := h.consultas.VentasDeCliente(ctx, *clienteID, in.Folio)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	d := res.Cliente.Domicilio
	out := &VentasDeClienteResponse{}
	out.Body.Cliente = ClienteVentasDTO{
		ClienteID: res.Cliente.ClienteID,
		Nombre:    res.Cliente.Nombre,
		Domicilio: DomicilioClienteDTO{
			Calle:          d.Calle,
			NumeroExterior: stringOpcional(d.NumeroExterior),
			Colonia:        stringOpcional(d.Colonia),
			Localidad:      stringOpcional(d.Localidad),
			Ciudad:         stringOpcional(d.Ciudad),
			CodigoPostal:   stringOpcional(d.CodigoPostal),
		},
	}
	out.Body.Ventas = make([]VentaParaGarantiaDTO, 0, len(res.Ventas))
	for _, v := range res.Ventas {
		dto := VentaParaGarantiaDTO{
			VentaID:         v.Venta.VentaID,
			Folio:           v.Venta.Folio,
			Fecha:           v.Venta.Fecha.Format(time.DateOnly),
			EstadoCuenta:    CodigoEtiquetaDTO{Codigo: v.EstadoCuenta.String(), Etiqueta: v.EstadoCuenta.Etiqueta()},
			VigenciaHasta:   v.VigenciaHasta.Format(time.DateOnly),
			GarantiaVigente: v.Vigente,
			Articulos:       make([]ArticuloVendidoDTO, 0, len(v.Venta.Articulos)),
		}
		for _, a := range v.Venta.Articulos {
			dto.Articulos = append(dto.Articulos, ArticuloVendidoDTO{
				ArticuloID: a.ArticuloID,
				Clave:      stringOpcional(a.Clave),
				Nombre:     a.Nombre,
				Unidades:   a.Unidades.String(),
			})
		}
		if v.GarantiaAbierta != nil {
			ref := folioRefDTO(*v.GarantiaAbierta)
			dto.GarantiaAbierta = &ref
		}
		out.Body.Ventas = append(out.Body.Ventas, dto)
	}
	out.Body.GarantiasPorVincular = make([]FolioRefDTO, 0, len(res.PorVincular))
	for _, f := range res.PorVincular {
		out.Body.GarantiasPorVincular = append(out.Body.GarantiasPorVincular, folioRefDTO(f))
	}
	return out, nil
}

// folioRefDTO es la banda de garantía tal cual la calculó el dominio.
func folioRefDTO(f app.FolioRef) FolioRefDTO {
	r := f.Resumen
	return FolioRefDTO{
		ID:         f.ID.String(),
		Folio:      f.Folio.String(),
		Estado:     r.Estado.String(),
		Paso:       r.Paso,
		PasosTotal: r.PasosTotal,
		Etiqueta:   r.Etiqueta,
		Desde:      formatTime(r.Desde),
		DiasEnFase: r.DiasEnFase,
		Detenido:   r.Detenido,
		Tono:       r.Tono.String(),
		TeToca:     r.TeToca,
	}
}
