//nolint:misspell // ventas vocabulary is Spanish per project convention.
package venthttp

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	ventasapp "github.com/abdimuy/msp-api/internal/ventas/app"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// Handlers groups every Huma handler for the ventas module.
type Handlers struct {
	svc *ventasapp.Service
}

// NewHandlers wires a Handlers with its application service dependency.
func NewHandlers(svc *ventasapp.Service) *Handlers {
	return &Handlers{svc: svc}
}

// CrearVenta is the handler for POST /v2/ventas.
//
// Acepta multipart/form-data: campo `datos` (JSON con la venta) + uno o
// más campos `imagen` (archivos). Persiste venta + evidencias en una sola
// tx Firebird vía [ventasapp.Service.CrearVentaConImagenes]; al menos una
// imagen es OBLIGATORIA — toda venta del showroom lleva firma o ID del
// cliente.
//
// El endpoint legacy POST /v2/ventas/{id}/imagenes se mantiene para
// adjuntar evidencia adicional después del POST inicial atómico.
func (h *Handlers) CrearVenta(ctx context.Context, in *CrearVentaInput) (*CrearVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasCrear); err != nil {
		return nil, err
	}

	fields := in.RawBody.Data()
	body, err := decodeCrearVentaDatos(fields.Datos)
	if err != nil {
		return nil, mapAppError(err)
	}
	// Idempotency-Key (if present) is a free-form cache key consumed by the
	// platform idempotency middleware before the request reaches this
	// handler — we do NOT cross-check it against datos.id (unlike cobranza,
	// which uses datos.id as the canonical end-to-end dedupe key).

	input, err := crearVentaBodyToAppInput(body)
	if err != nil {
		return nil, mapAppError(err)
	}

	ventaID, err := uuid.Parse(body.ID)
	if err != nil {
		return nil, mapAppError(
			apperror.NewValidation("venta_id_invalido", "el id de la venta no es un UUID válido").WithError(err),
		)
	}

	imgUploads, openedFiles, err := parseImagenesFromMultipart(ventaID, fields.Imagen, in.RawBody.Form)
	defer func() {
		for _, f := range openedFiles {
			_ = f.Close()
		}
	}()
	if err != nil {
		return nil, mapAppError(err)
	}

	v, err := h.svc.CrearVentaConImagenes(ctx, input, imgUploads, cu.ID)
	if err != nil {
		return nil, mapAppError(err)
	}
	return &CrearVentaOutput{Body: toVentaDTO(v, nil, nil, nil)}, nil
}

// decodeCrearVentaDatos validates that `datos` was supplied and parses it
// as JSON into CrearVentaBody. Returns stable apperror codes so the client
// knows whether the field was missing vs. malformed.
func decodeCrearVentaDatos(raw string) (CrearVentaBody, error) {
	if raw == "" {
		return CrearVentaBody{}, apperror.NewValidation(
			"datos_requerido", "el campo multipart 'datos' es obligatorio",
		)
	}
	var body CrearVentaBody
	dec := json.NewDecoder(strings.NewReader(raw))
	if err := dec.Decode(&body); err != nil {
		return CrearVentaBody{}, apperror.NewValidation(
			"datos_json_invalido", "el campo 'datos' no es un JSON válido",
		).WithError(err)
	}
	return body, nil
}

// ObtenerVenta is the handler for GET /v2/ventas/{id}.
func (h *Handlers) ObtenerVenta(ctx context.Context, in *ObtenerVentaInput) (*ObtenerVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasVer); err != nil {
		return nil, err
	}
	id, err := parseUUIDField(in.ID, "id")
	if err != nil {
		return nil, mapAppError(err)
	}
	v, err := h.svc.ObtenerVenta(ctx, id)
	if err != nil {
		return nil, mapAppError(err)
	}
	// Resolve the audit actors (created_by / updated_by / aprobada_by /
	// cancelada_by) to display names so the detail panel shows people, not
	// UUIDs. Best-effort: an unresolved id leaves its *_nombre field empty.
	nombres := h.svc.NombresDeUsuarios(ctx, ventaActorIDs(v))
	// Resolve the zona name so the detail panel shows the zona, not its id.
	// Best-effort, same contract as the actor names above.
	zonas := h.svc.NombresDeZonas(ctx, []*domain.Venta{v})
	// Resolve WHEN the venta entered its current fase and HOW FAR it ever
	// got, so the detail panel can show the elapsed time and the progress
	// ring. Best-effort, same contract as above.
	fases := h.svc.Fases(ctx, []*domain.Venta{v})
	zm, mismatch := h.svc.ZonaMicrosipDeVenta(ctx, v)
	dto := toVentaDTO(v, nombres, zonas, fases)
	dto.ZonaMismatch = mismatch
	dto.ZonaClienteMicrosipID = zm
	dto.EstatusClienteMicrosip = h.svc.EstatusMicrosipDeCliente(ctx, v)
	dto.NombreClienteMicrosip = h.svc.NombreMicrosipDeCliente(ctx, v)
	return &ObtenerVentaOutput{Body: dto}, nil
}

// ObtenerEventosVenta is the handler for GET /v2/ventas/{id}/eventos. It
// returns the venta's outbox event timeline (oldest first) so the detail
// screen can render a "Historial". Requires the same read permission as
// ObtenerVenta — anyone who can see the venta can see its history.
func (h *Handlers) ObtenerEventosVenta(ctx context.Context, in *ObtenerEventosVentaInput) (*ObtenerEventosVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasVer); err != nil {
		return nil, err
	}
	id, err := parseUUIDField(in.ID, "id")
	if err != nil {
		return nil, mapAppError(err)
	}
	eventos, err := h.svc.EventosDeVenta(ctx, id)
	if err != nil {
		return nil, mapAppError(err)
	}
	out := &ObtenerEventosVentaOutput{}
	out.Body.Items = make([]VentaEventoDTO, 0, len(eventos))
	for _, e := range eventos {
		dto := VentaEventoDTO{
			ID:          e.ID.String(),
			EventType:   e.EventType,
			Payload:     e.Payload,
			OccurredAt:  e.OccurredAt.UTC().Format(time.RFC3339),
			ActorNombre: e.ActorNombre,
		}
		if e.ActorID != nil {
			dto.ActorID = e.ActorID.String()
		}
		out.Body.Items = append(out.Body.Items, dto)
	}
	return out, nil
}

// CancelarVenta is the handler for PATCH /v2/ventas/{id}/cancel.
func (h *Handlers) CancelarVenta(ctx context.Context, in *CancelarVentaInput) (*CancelarVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasCancelar); err != nil {
		return nil, err
	}
	id, err := parseUUIDField(in.ID, "id")
	if err != nil {
		return nil, mapAppError(err)
	}
	v, err := h.svc.CancelarVenta(ctx, id, in.Body.Reason, cu.ID)
	if err != nil {
		return nil, mapAppError(err)
	}
	return &CancelarVentaOutput{Body: toVentaDTO(v, nil, nil, nil)}, nil
}

// ListarVentas is the handler for GET /v2/ventas. Routes to Meilisearch when
// a search index is wired to the Service (ventasapp.Service.BuscarVentas),
// otherwise falls back to the Firebird keyset listing — the routing itself
// lives entirely in the app layer. Each row carries its origen: app ventas
// keep the full VentaDTO projection, Archivo ventas are projected from their
// read-only summary with the app-only fields set to null.
func (h *Handlers) ListarVentas(ctx context.Context, in *ListarVentasInput) (*ListarVentasOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasListar); err != nil {
		return nil, err
	}
	input, err := buildBuscarVentasInput(in)
	if err != nil {
		return nil, mapAppError(err)
	}
	res, err := h.svc.BuscarVentas(ctx, input)
	if err != nil {
		return nil, mapAppError(err)
	}
	ventas := make([]*domain.Venta, 0, len(res.Items))
	for _, it := range res.Items {
		if it.Venta != nil {
			ventas = append(ventas, it.Venta)
		}
	}
	// Three resolver calls for the WHOLE page — never one per venta — and
	// only over the app ventas: Archivo rows have no zona name, usuario ids
	// or fase timeline to resolve. Each batches the distinct ids into a
	// single query and is best-effort, so a failure degrades the decoration
	// and never the listing.
	zonas := h.svc.NombresDeZonas(ctx, ventas)
	nombres := h.svc.NombresDeUsuarios(ctx, pageActorIDs(ventas))
	fases := h.svc.Fases(ctx, ventas)
	items := make([]VentaListadoItemDTO, 0, len(res.Items))
	for _, it := range res.Items {
		var item VentaListadoItemDTO
		switch {
		case it.Venta != nil:
			item = toVentaListadoItem(toVentaDTO(it.Venta, nombres, zonas, fases))
		case it.Archivo != nil:
			item = archivoToListadoItem(*it.Archivo)
		default:
			continue
		}
		item.Coincidencias = toCoincidenciasDTO(it.Coincidencias)
		item.AproximadaDetalle = it.AproximadaDetalle
		items = append(items, item)
	}
	return &ListarVentasOutput{Body: ListarVentasResponse{
		Items:        items,
		NextCursor:   res.NextCursor,
		ConteoOrigen: toConteoOrigenDTO(res.ConteoOrigen),
	}}, nil
}

// toVentaListadoItem wraps an app venta's DTO as a listing row: the shadowed
// fields carry the same values the embedded VentaDTO holds, and precio_total
// is the headline tier picked by ventasapp.TotalVaEnContado.
func toVentaListadoItem(dto VentaDTO) VentaListadoItemDTO {
	tipoVenta, estado, situacion, sincronizacion := dto.TipoVenta, dto.Estado, dto.Situacion, dto.Sincronizacion
	gps := dto.GPS
	precioTotal := dto.Montos.Anual
	if ventasapp.TotalVaEnContado(dto.TipoVenta) {
		precioTotal = dto.Montos.Contado
	}
	return VentaListadoItemDTO{
		VentaDTO:       dto,
		TipoVenta:      &tipoVenta,
		Estado:         &estado,
		Situacion:      &situacion,
		Sincronizacion: &sincronizacion,
		MicrosipFolio:  dto.MicrosipFolio,
		GPS:            &gps,
		Origen:         ventasapp.OrigenApp,
		PrecioTotal:    precioTotal,
	}
}

// archivoToListadoItem projects a read-only Archivo summary into the listing
// row shape. The app-only fields (situacion, sincronizacion, microsip_folio,
// estado) stay null; created_at/updated_at mirror fecha_venta; the total goes into the tier TotalVaEnContado picks for
// the venta's tipo and the other two tiers are "0.00".
func archivoToListadoItem(r outbound.ArchivoResumen) VentaListadoItemDTO {
	total := r.PrecioTotal.StringFixed(moneyScale)
	cero := decimal.Zero.StringFixed(moneyScale)
	montos := MontosDTO{Anual: total, CortoPlazo: cero, Contado: cero}
	if r.TipoVenta != nil && ventasapp.TotalVaEnContado(*r.TipoVenta) {
		montos = MontosDTO{Anual: cero, CortoPlazo: cero, Contado: total}
	}
	vendedores := make([]VendedorDTO, 0, len(r.Vendedores))
	for _, v := range r.Vendedores {
		vendedores = append(vendedores, VendedorDTO{
			ID: uuid.Nil.String(), UsuarioID: uuid.Nil.String(), Email: v.Email, Nombre: v.Nombre,
		})
	}
	imagenes := make([]ImagenDTO, 0, len(r.Imagenes))
	for _, im := range r.Imagenes {
		// Same rule as the Archivo detail: RFC3339 UTC.
		f := im.Fecha.UTC().Format(time.RFC3339)
		imagenes = append(imagenes, ImagenDTO{
			ID: im.ID, StorageKind: "archivo", Mime: im.Mime, Descripcion: im.Descripcion,
			CreatedAt: f, UpdatedAt: f,
			CreatedBy: uuid.Nil.String(), UpdatedBy: uuid.Nil.String(),
		})
	}
	var gps *GPSDTO
	if r.Latitud != nil && r.Longitud != nil {
		gps = &GPSDTO{Latitud: *r.Latitud, Longitud: *r.Longitud}
	}
	// Archivo summaries carry no audit timestamps; created_at/updated_at
	// reuse fecha_venta so the desktop never renders an invalid date.
	fecha := formatTime(r.FechaVenta)
	return VentaListadoItemDTO{
		VentaDTO: VentaDTO{
			ID:      r.ID.String(),
			Cliente: ClienteSnapshotDTO{Nombre: r.NombreCliente, Telefono: optionalString(r.Telefono)},
			Direccion: DireccionDTO{
				Calle:          r.Calle,
				NumeroExterior: optionalString(r.NumeroExterior),
				Colonia:        r.Colonia,
				Poblacion:      r.Poblacion,
				Ciudad:         r.Ciudad,
			},
			FechaVenta:      fecha,
			CreatedAt:       fecha,
			UpdatedAt:       fecha,
			Montos:          montos,
			Combos:          []ComboDTO{},
			Productos:       []ProductoDTO{},
			Vendedores:      vendedores,
			Imagenes:        imagenes,
			CreatedBy:       uuid.Nil.String(),
			CreatedByNombre: r.CapturadaPor,
			UpdatedBy:       uuid.Nil.String(),
		},
		TipoVenta:   r.TipoVenta,
		GPS:         gps,
		Origen:      ventasapp.OrigenArchivo,
		PrecioTotal: total,
	}
}

// optionalString returns nil for a blank string so optional snapshot fields
// are omitted instead of rendered as "".
func optionalString(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

// toCoincidenciasDTO projects the matched fields of a row. Always returns a
// non-nil slice so the JSON carries [] and never null.
func toCoincidenciasDTO(in []outbound.Coincidencia) []CoincidenciaDTO {
	out := make([]CoincidenciaDTO, 0, len(in))
	for _, c := range in {
		segmentos := make([]SegmentoDTO, 0, len(c.Segmentos))
		for _, sg := range c.Segmentos {
			segmentos = append(segmentos, SegmentoDTO{Texto: sg.Texto, Coincide: sg.Coincide})
		}
		out = append(out, CoincidenciaDTO{
			Campo: c.Campo, Segmentos: segmentos, Aproximada: c.Aproximada, Recortado: c.Recortado,
		})
	}
	return out
}

// toConteoOrigenDTO projects the per-origen counts; both are null when the
// index did not count (fallback path or a failed count request).
func toConteoOrigenDTO(c *outbound.ConteoOrigen) ConteoOrigenDTO {
	if c == nil {
		return ConteoOrigenDTO{}
	}
	app, archivo := c.App, c.Archivo
	return ConteoOrigenDTO{App: &app, Archivo: &archivo}
}

// RefrescarBusqueda is the handler for POST /v2/ventas/_search/refresh. It
// synchronously reconciles the full ventas catalog into the Meilisearch
// index and returns the number of documents indexed. Mirrors clientes'
// RefrescarBusqueda — a manual escape hatch for operators when the
// incremental outbox handler + periodic reconcile worker need a nudge
// (e.g. right after enabling Meilisearch for the first time).
func (h *Handlers) RefrescarBusqueda(ctx context.Context, _ *RefrescarBusquedaInput) (*RefrescarBusquedaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasReindexar); err != nil {
		return nil, err
	}

	n, err := h.svc.ReconciliarVentas(ctx)
	if err != nil {
		return nil, mapAppError(err)
	}

	out := &RefrescarBusquedaOutput{}
	out.Body.Reindexado = true
	out.Body.Documentos = n
	return out, nil
}

// buildBuscarVentasInput parses every optional query parameter of a list
// request into the typed app input. Empty strings are treated as "filter not
// supplied". The Meili-only fields (Q, ZonaClienteID, VendedorEmail,
// PrecioMin/Max, SortBy/SortOrder) are copied through unconditionally —
// BuscarVentas itself decides whether they apply (index wired) or are
// ignored (Firebird fallback).
func buildBuscarVentasInput(in *ListarVentasInput) (ventasapp.BuscarVentasInput, error) {
	desde, err := parseDesdeFilter(in.Desde)
	if err != nil {
		return ventasapp.BuscarVentasInput{}, err
	}
	hasta, err := parseHastaFilter(in.Hasta)
	if err != nil {
		return ventasapp.BuscarVentasInput{}, err
	}
	vendedorUsuarioID, err := parseVendedorUsuarioIDFilter(in.VendedorUsuarioID)
	if err != nil {
		return ventasapp.BuscarVentasInput{}, err
	}
	clienteID, err := parseClienteIDFilter(in.ClienteID)
	if err != nil {
		return ventasapp.BuscarVentasInput{}, err
	}
	zonaClienteID, err := parseZonaClienteIDFilter(in.ZonaClienteID)
	if err != nil {
		return ventasapp.BuscarVentasInput{}, err
	}
	precioMin, err := parseOptionalMoneyFilter(in.PrecioMin, "precio_min")
	if err != nil {
		return ventasapp.BuscarVentasInput{}, err
	}
	precioMax, err := parseOptionalMoneyFilter(in.PrecioMax, "precio_max")
	if err != nil {
		return ventasapp.BuscarVentasInput{}, err
	}
	var vendedorEmail *string
	if in.VendedorEmail != "" {
		email := in.VendedorEmail
		vendedorEmail = &email
	}
	return ventasapp.BuscarVentasInput{
		Q:                 in.Q,
		Desde:             desde,
		Hasta:             hasta,
		VendedorUsuarioID: vendedorUsuarioID,
		ClienteID:         clienteID,
		TipoVenta:         in.TipoVenta,
		Situacion:         in.Situacion,
		Sincronizacion:    in.Sincronizacion,
		IncluirCanceladas: in.IncluirCanceladas,
		ZonaClienteID:     zonaClienteID,
		VendedorEmail:     vendedorEmail,
		PrecioMin:         precioMin,
		PrecioMax:         precioMax,
		SortBy:            in.SortBy,
		SortOrder:         in.SortOrder,
		Cursor:            in.Cursor,
		Limit:             in.Limit,
		Origen:            in.Origen,
	}, nil
}

// parseDesdeFilter parses the desde query param into a *time.Time; empty
// input yields (nil, nil).
func parseDesdeFilter(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // optional filter.
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, apperror.NewValidation(
			"invalid_desde", "el parámetro desde no es una fecha ISO8601 válida",
		).WithError(err)
	}
	return &t, nil
}

// parseHastaFilter parses the hasta query param into a *time.Time; empty
// input yields (nil, nil).
func parseHastaFilter(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // optional filter.
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, apperror.NewValidation(
			"invalid_hasta", "el parámetro hasta no es una fecha ISO8601 válida",
		).WithError(err)
	}
	return &t, nil
}

// parseVendedorUsuarioIDFilter parses the vendedor_usuario_id query param
// into a *uuid.UUID; empty input yields (nil, nil).
func parseVendedorUsuarioIDFilter(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // optional filter.
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, apperror.NewValidation(
			"invalid_uuid", "el parámetro vendedor_usuario_id no es un UUID válido",
		).WithError(err)
	}
	return &id, nil
}

// parseClienteIDFilter parses the cliente_id query param into a *int; empty
// input yields (nil, nil).
func parseClienteIDFilter(raw string) (*int, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // optional filter.
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return nil, apperror.NewValidation(
			"invalid_cliente_id", "el parámetro cliente_id debe ser un entero positivo",
		).WithError(err)
	}
	return &n, nil
}

// parseZonaClienteIDFilter parses the zona_cliente_id query param into a
// *int; empty input yields (nil, nil).
func parseZonaClienteIDFilter(raw string) (*int, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // optional filter.
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return nil, apperror.NewValidation(
			"invalid_zona_cliente_id", "el parámetro zona_cliente_id debe ser un entero positivo",
		).WithError(err)
	}
	return &n, nil
}

// parseOptionalMoneyFilter parses an optional monetary query param (e.g.
// precio_min/precio_max) into a *decimal.Decimal, rounded to montoDecimals
// places; empty input yields (nil, nil).
func parseOptionalMoneyFilter(raw, name string) (*decimal.Decimal, error) {
	if raw == "" {
		return nil, nil //nolint:nilnil // optional filter.
	}
	d, err := parseMoneyField(raw, name)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// parseUUIDField parses a string into a uuid.UUID with a stable apperror.
func parseUUIDField(raw, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, apperror.NewValidation(
			"invalid_uuid", "el identificador en la URL no es un UUID válido",
		).WithField("param", name).WithError(err)
	}
	return id, nil
}

// parseDecimalField parses a numeric string into a decimal.Decimal with a
// stable apperror tagged by the field name.
func parseDecimalField(raw, name string) (decimal.Decimal, error) {
	d, err := decimal.NewFromString(raw)
	if err != nil {
		return decimal.Zero, apperror.NewValidation(
			"invalid_decimal", "el valor numérico no es válido",
		).WithField("field", name).WithError(err)
	}
	return d, nil
}

// montoDecimals is the scale of the monetary NUMERIC(14,2) columns.
const montoDecimals = 2

// parseMoneyField parses a monetary string and rounds it to montoDecimals
// places (HALF_UP). Money values are rounded at ingress so a client that sends
// extra decimals — e.g. an Android combo price built by summing Doubles, which
// yields 300.29999999999995 — is accepted as its canonical 2-decimal form
// instead of rejected with 422. Magnitude bugs are still caught downstream by
// the domain's MaxMontoVenta cap. Use this for every monto/precio field;
// cantidad keeps its full scale via parseDecimalField.
func parseMoneyField(raw, name string) (decimal.Decimal, error) {
	d, err := parseDecimalField(raw, name)
	if err != nil {
		return decimal.Zero, err
	}
	return d.Round(montoDecimals), nil
}

// parseTimeField parses an RFC3339 timestamp into a time.Time with a stable
// apperror tagged by the field name.
func parseTimeField(raw, name string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, apperror.NewValidation(
			"invalid_datetime", "el valor de fecha-hora no es ISO8601 válido",
		).WithField("field", name).WithError(err)
	}
	return t, nil
}

// crearVentaBodyToAppInput translates the JSON body DTO into the app input.
func crearVentaBodyToAppInput(b CrearVentaBody) (ventasapp.CrearVentaInput, error) {
	id, err := parseUUIDField(b.ID, "id")
	if err != nil {
		return ventasapp.CrearVentaInput{}, err
	}
	fecha, err := parseTimeField(b.FechaVenta, "fecha_venta")
	if err != nil {
		return ventasapp.CrearVentaInput{}, err
	}
	montos, err := parseMontos(b.Montos)
	if err != nil {
		return ventasapp.CrearVentaInput{}, err
	}
	plan, err := parsePlanCreditoDTO(b.PlanCredito)
	if err != nil {
		return ventasapp.CrearVentaInput{}, err
	}
	combos, err := parseCombosDTO(b.Combos)
	if err != nil {
		return ventasapp.CrearVentaInput{}, err
	}
	productos, err := parseProductosDTO(b.Productos)
	if err != nil {
		return ventasapp.CrearVentaInput{}, err
	}
	vendedores, err := parseVendedoresDTO(b.Vendedores)
	if err != nil {
		return ventasapp.CrearVentaInput{}, err
	}
	out := ventasapp.CrearVentaInput{
		ID:                id,
		ClienteID:         b.Cliente.ClienteID,
		ClienteNombre:     b.Cliente.Nombre,
		ClienteTel:        b.Cliente.Telefono,
		ClienteAval:       b.Cliente.Aval,
		ClienteReferencia: b.Cliente.Referencia,
		Calle:             b.Direccion.Calle,
		NumeroExterior:    b.Direccion.NumeroExterior,
		Colonia:           b.Direccion.Colonia,
		Poblacion:         b.Direccion.Poblacion,
		Ciudad:            b.Direccion.Ciudad,
		ZonaClienteID:     b.Direccion.ZonaClienteID,
		Latitud:           b.GPS.Latitud,
		Longitud:          b.GPS.Longitud,
		FechaVenta:        fecha,
		TipoVenta:         b.TipoVenta,
		PrecioAnual:       montos.anual,
		PrecioCorto:       montos.cortoPlazo,
		PrecioContado:     montos.contado,
		PlanCredito:       plan,
		DiaCobranza:       dtoToAppDiaCobranza(b.DiaCobranza),
		Nota:              b.Nota,
		Combos:            combos,
		Productos:         productos,
		Vendedores:        vendedores,
	}
	return out, nil
}

// montosTriple is an internal helper holding the three parsed monto decimals.
type montosTriple struct {
	anual      decimal.Decimal
	cortoPlazo decimal.Decimal
	contado    decimal.Decimal
}

// parseMontos parses the three top-level monto strings into decimals.
func parseMontos(m MontosDTO) (montosTriple, error) {
	anual, err := parseMoneyField(m.Anual, "montos.anual")
	if err != nil {
		return montosTriple{}, err
	}
	corto, err := parseMoneyField(m.CortoPlazo, "montos.corto_plazo")
	if err != nil {
		return montosTriple{}, err
	}
	contado, err := parseMoneyField(m.Contado, "montos.contado")
	if err != nil {
		return montosTriple{}, err
	}
	return montosTriple{anual: anual, cortoPlazo: corto, contado: contado}, nil
}

// parsePlanCreditoDTO parses the optional plan-credito block.
func parsePlanCreditoDTO(p *PlanCreditoDTO) (*ventasapp.CrearVentaPlanCreditoInput, error) {
	if p == nil {
		return nil, nil //nolint:nilnil // optional value.
	}
	enganche, err := parseMoneyField(p.Enganche, "plan_credito.enganche")
	if err != nil {
		return nil, err
	}
	parc, err := parseMoneyField(p.Parcialidad, "plan_credito.parcialidad")
	if err != nil {
		return nil, err
	}
	return &ventasapp.CrearVentaPlanCreditoInput{
		PlazoMeses:  p.PlazoMeses,
		Enganche:    enganche,
		Parcialidad: parc,
		FrecPago:    p.FrecPago,
	}, nil
}

// dtoToAppDiaCobranza translates the optional dia-cobranza DTO into the app
// shape. Returns nil when the DTO is absent — the domain validator enforces
// the rule against TipoVenta.
func dtoToAppDiaCobranza(d *DiaCobranzaDTO) *ventasapp.CrearVentaDiaCobranzaInput {
	if d == nil {
		return nil
	}
	return &ventasapp.CrearVentaDiaCobranzaInput{Semana: d.Semana, Mes: d.Mes}
}

// parseCombosDTO translates the JSON combos slice into the app shape.
func parseCombosDTO(in []ComboDTO) ([]ventasapp.CrearVentaComboInput, error) {
	out := make([]ventasapp.CrearVentaComboInput, 0, len(in))
	for i, c := range in {
		comboID, err := parseUUIDField(c.ID, fieldRef("combos", i, "id"))
		if err != nil {
			return nil, err
		}
		anual, err := parseMoneyField(c.PrecioAnual, fieldRef("combos", i, "precio_anual"))
		if err != nil {
			return nil, err
		}
		corto, err := parseMoneyField(c.PrecioCorto, fieldRef("combos", i, "precio_corto"))
		if err != nil {
			return nil, err
		}
		contado, err := parseMoneyField(c.PrecioContado, fieldRef("combos", i, "precio_contado"))
		if err != nil {
			return nil, err
		}
		cantidad, err := parseDecimalField(c.Cantidad, fieldRef("combos", i, "cantidad"))
		if err != nil {
			return nil, err
		}
		out = append(out, ventasapp.CrearVentaComboInput{
			ID: comboID, Nombre: c.Nombre,
			PrecioAnual: anual, PrecioCorto: corto, PrecioContado: contado,
			Cantidad:       cantidad,
			AlmacenOrigen:  c.AlmacenOrigenID,
			AlmacenDestino: c.AlmacenDestinoID,
		})
	}
	return out, nil
}

// parseProductosDTO translates the JSON productos slice into the app shape.
func parseProductosDTO(in []ProductoDTO) ([]ventasapp.CrearVentaProductoInput, error) {
	out := make([]ventasapp.CrearVentaProductoInput, 0, len(in))
	for i, p := range in {
		row, err := parseProductoDTO(p, i)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

// parseProductoDTO translates a single producto row.
func parseProductoDTO(p ProductoDTO, idx int) (ventasapp.CrearVentaProductoInput, error) {
	id, err := parseUUIDField(p.ID, fieldRef("productos", idx, "id"))
	if err != nil {
		return ventasapp.CrearVentaProductoInput{}, err
	}
	cantidad, err := parseDecimalField(p.Cantidad, fieldRef("productos", idx, "cantidad"))
	if err != nil {
		return ventasapp.CrearVentaProductoInput{}, err
	}
	anual, err := parseMoneyField(p.PrecioAnual, fieldRef("productos", idx, "precio_anual"))
	if err != nil {
		return ventasapp.CrearVentaProductoInput{}, err
	}
	corto, err := parseMoneyField(p.PrecioCorto, fieldRef("productos", idx, "precio_corto"))
	if err != nil {
		return ventasapp.CrearVentaProductoInput{}, err
	}
	contado, err := parseMoneyField(p.PrecioContado, fieldRef("productos", idx, "precio_contado"))
	if err != nil {
		return ventasapp.CrearVentaProductoInput{}, err
	}
	var comboID *uuid.UUID
	if p.ComboID != nil && *p.ComboID != "" {
		v, parseErr := parseUUIDField(*p.ComboID, fieldRef("productos", idx, "combo_id"))
		if parseErr != nil {
			return ventasapp.CrearVentaProductoInput{}, parseErr
		}
		comboID = &v
	}
	return ventasapp.CrearVentaProductoInput{
		ID: id, ArticuloID: p.ArticuloID, Articulo: p.Articulo,
		Cantidad: cantidad, PrecioAnual: anual, PrecioCorto: corto, PrecioContado: contado,
		ComboID:        comboID,
		AlmacenOrigen:  p.AlmacenOrigenID,
		AlmacenDestino: p.AlmacenDestinoID,
	}, nil
}

// parseVendedoresDTO translates the JSON vendedores slice into the app shape.
func parseVendedoresDTO(in []VendedorDTO) ([]ventasapp.CrearVentaVendedorInput, error) {
	out := make([]ventasapp.CrearVentaVendedorInput, 0, len(in))
	for i, v := range in {
		vID, err := parseUUIDField(v.ID, fieldRef("vendedores", i, "id"))
		if err != nil {
			return nil, err
		}
		uID, err := parseUUIDField(v.UsuarioID, fieldRef("vendedores", i, "usuario_id"))
		if err != nil {
			return nil, err
		}
		out = append(out, ventasapp.CrearVentaVendedorInput{
			ID: vID, UsuarioID: uID, Email: v.Email, Nombre: v.Nombre,
		})
	}
	return out, nil
}

// fieldRef builds a JSON-pointer-like label for error reporting.
func fieldRef(arr string, idx int, leaf string) string {
	return arr + "[" + strconv.Itoa(idx) + "]." + leaf
}

// RevisarVenta is the handler for POST /v2/ventas/{id}/revisar.
func (h *Handlers) RevisarVenta(ctx context.Context, in *RevisarVentaInput) (*RevisarVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasRevisar); err != nil {
		return nil, err
	}
	id, err := parseUUIDField(in.ID, "id")
	if err != nil {
		return nil, mapAppError(err)
	}
	v, err := h.svc.EnviarARevision(ctx, id, cu.ID)
	if err != nil {
		return nil, mapAppError(err)
	}
	return &RevisarVentaOutput{Body: toVentaDTO(v, nil, nil, nil)}, nil
}

// AprobarVenta is the handler for POST /v2/ventas/{id}/aprobar.
func (h *Handlers) AprobarVenta(ctx context.Context, in *AprobarVentaInput) (*AprobarVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasAprobar); err != nil {
		return nil, err
	}
	id, err := parseUUIDField(in.ID, "id")
	if err != nil {
		return nil, mapAppError(err)
	}
	v, err := h.svc.Aprobar(ctx, id, cu.ID)
	if err != nil {
		return nil, mapAppError(err)
	}
	return &AprobarVentaOutput{Body: toVentaDTO(v, nil, nil, nil)}, nil
}

// RegresarBorradorVenta is the handler for POST /v2/ventas/{id}/regresar-borrador.
func (h *Handlers) RegresarBorradorVenta(ctx context.Context, in *RegresarBorradorVentaInput) (*RegresarBorradorVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasAprobar); err != nil {
		return nil, err
	}
	id, err := parseUUIDField(in.ID, "id")
	if err != nil {
		return nil, mapAppError(err)
	}
	v, err := h.svc.RegresarABorrador(ctx, id, cu.ID)
	if err != nil {
		return nil, mapAppError(err)
	}
	return &RegresarBorradorVentaOutput{Body: toVentaDTO(v, nil, nil, nil)}, nil
}

// AplicarVenta is the handler for POST /v2/ventas/{id}/aplicar.
func (h *Handlers) AplicarVenta(ctx context.Context, in *AplicarVentaInput) (*AplicarVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasAplicar); err != nil {
		return nil, err
	}
	id, err := parseUUIDField(in.ID, "id")
	if err != nil {
		return nil, mapAppError(err)
	}
	v, err := h.svc.AplicarVenta(ctx, id, cu.ID)
	if err != nil {
		return nil, mapAppError(err)
	}
	return &AplicarVentaOutput{Body: toVentaDTO(v, nil, nil, nil)}, nil
}

// Compile-time assertions: handler signatures match Huma's expected shape.
var (
	_ func(context.Context, *CrearVentaInput) (*CrearVentaOutput, error)                       = (*Handlers)(nil).CrearVenta
	_ func(context.Context, *ObtenerVentaInput) (*ObtenerVentaOutput, error)                   = (*Handlers)(nil).ObtenerVenta
	_ func(context.Context, *CancelarVentaInput) (*CancelarVentaOutput, error)                 = (*Handlers)(nil).CancelarVenta
	_ func(context.Context, *ListarVentasInput) (*ListarVentasOutput, error)                   = (*Handlers)(nil).ListarVentas
	_ func(context.Context, *RevisarVentaInput) (*RevisarVentaOutput, error)                   = (*Handlers)(nil).RevisarVenta
	_ func(context.Context, *AprobarVentaInput) (*AprobarVentaOutput, error)                   = (*Handlers)(nil).AprobarVenta
	_ func(context.Context, *RegresarBorradorVentaInput) (*RegresarBorradorVentaOutput, error) = (*Handlers)(nil).RegresarBorradorVenta
	_ func(context.Context, *AplicarVentaInput) (*AplicarVentaOutput, error)                   = (*Handlers)(nil).AplicarVenta
	_ func(context.Context, *RefrescarBusquedaInput) (*RefrescarBusquedaOutput, error)         = (*Handlers)(nil).RefrescarBusqueda
)
