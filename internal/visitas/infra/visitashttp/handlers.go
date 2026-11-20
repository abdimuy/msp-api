//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/httpdispatch"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// Handlers holds the visitas HTTP handlers.
type Handlers struct {
	svc *visitasapp.Service
	// compromisos es lo que GET /visitas/capacidades responde (spec §5.2.1).
	compromisos bool
}

// NewHandlers builds a Handlers wired against the given service.
func NewHandlers(svc *visitasapp.Service) *Handlers {
	return &Handlers{svc: svc}
}

// CrearVisita handles POST /visitas in BOTH supported wire formats.
//
// # Coexistence
//
// The route accepts application/json — the shape the phones already in the
// field send — and multipart/form-data, which carries that same JSON in a
// `datos` field plus 0..N `imagen` parts. Both land here, take the same
// validation path, and reach the same service call. A build that predates
// photos keeps working with no change and no feature flag; see
// [CrearVisitaInput] for why the body is read as raw bytes to make that
// possible.
//
// This is NOT how cobranza handled its own JSON→multipart move. There the
// change was a deliberate breaking one — POST /cobranza/pagos rejects a JSON
// Content-Type outright, and a test pins that rejection — which was
// affordable because that endpoint had no production consumers. Visitas does
// not get that luxury, so the coexistence is built here rather than copied.
//
// # Idempotency
//
// The client-generated UUID in the body is the idempotency key end-to-end
// (see visitasapp.Service.RegistrarVisitaConImagenes). A retried request with
// the same id returns the already-stored visita — 201, not 409 — and, when it
// carries photos, neither duplicates them nor orphans their blobs.
//
// The Idempotency-Key header must match the body id for real clients (the
// mobile app sets both to the visita UUID). An internal replay — a desk
// operator re-applying a captured request via the failed-intent replay path —
// mints a fresh transport key by design, so the cross-check is skipped for
// those (mirrors cobranza's CrearPago).
//
// # Failure modes
//
// Everything a client can get wrong — a malformed multipart envelope, a
// missing boundary, an image type outside the whitelist, a tipo_visita
// outside the closed catalogue — answers a 4xx with its own code. None of it
// reaches a 500: on this route a 500 would look like the server silently
// losing a cobrador's visit.
func (h *Handlers) CrearVisita(ctx context.Context, in *CrearVisitaInput) (*CrearVisitaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermCobranzaVerPagos); err != nil {
		return nil, err
	}

	decoded, decodeErr := decodeCrearVisitaRequest(in.ContentType, in.RawBody)
	// Closing every part the decoder opened is not optional: without it the
	// request leaks a file descriptor per image, which only surfaces under
	// load. The defer is registered BEFORE the error check on purpose — a
	// decode that failed halfway still returns the handles it opened.
	defer func() {
		for _, c := range decoded.Closers {
			_ = c.Close()
		}
	}()
	if decodeErr != nil {
		return nil, mapAppError(ctx, decodeErr)
	}

	visitaID, err := parseVisitaID(decoded.Body.ID)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	if in.IdempotencyKey != "" && in.IdempotencyKey != decoded.Body.ID && !httpdispatch.IsInternal(ctx) {
		return nil, mapAppError(ctx,
			apperror.NewValidation("idempotency_key_mismatch", "Idempotency-Key debe coincidir con body.id"),
		)
	}

	fecha, err := time.Parse(time.RFC3339, decoded.Body.Fecha)
	if err != nil {
		return nil, mapAppError(ctx,
			apperror.NewValidation("visita_fecha_invalida", "fecha no es una fecha-hora RFC3339 válida").WithError(err),
		)
	}

	lat, lng, err := requireCoordenadas(decoded.Body)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	appIn := visitasapp.RegistrarVisitaInput{
		ID:             visitaID,
		Cobrador:       decoded.Body.Cobrador,
		CobradorID:     decoded.Body.CobradorID,
		Fecha:          fecha.UTC(),
		FormaCobroID:   decoded.Body.FormaCobroID,
		Lat:            lat,
		Lng:            lng,
		Nota:           decoded.Body.Nota,
		TipoVisita:     decoded.Body.TipoVisita,
		ZonaClienteID:  decoded.Body.ZonaClienteID,
		ClienteID:      decoded.Body.ClienteID,
		ImpteDoctoCCID: decoded.Body.ImpteDoctoCCID,

		PromesaVentaID:       decoded.Body.PromesaVentaID,
		PromesaFecha:         decoded.Body.PromesaFecha,
		PromesaMontoCentavos: decoded.Body.PromesaMontoCentavos,
		CitaFecha:            decoded.Body.CitaFecha,
		CitaHora:             decoded.Body.CitaHora,
	}

	visita, err := h.svc.RegistrarVisitaConImagenes(ctx, appIn, decoded.Uploads, cu.ID)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &CrearVisitaOutput{Body: toVisitaDTO(visita)}, nil
}

// requireCoordenadas enforces that lat and lng were SENT — present in the
// document and not null — and returns their values.
//
// It checks presence only. The values themselves are unconstrained: 0,0 is a
// legitimate reading, and a cobrador whose phone has no fix must still be
// able to register the visit. Rejecting the value would lose visits; rejecting
// the omission catches the client bug that would otherwise be stored as a
// coordinate nobody ever measured.
//
// This restores the pre-change contract exactly. Huma used to require every
// field lacking an `omitempty` tag, lat and lng among them; reading the body
// by hand dropped that, and this puts it back for the two fields where the
// zero value is indistinguishable from a real measurement.
func requireCoordenadas(body CrearVisitaBody) (float64, float64, error) {
	if body.Lat == nil {
		return 0, 0, apperror.NewValidation(
			"visita_lat_requerida", "la latitud de la visita es obligatoria",
		)
	}
	if body.Lng == nil {
		return 0, 0, apperror.NewValidation(
			"visita_lng_requerida", "la longitud de la visita es obligatoria",
		)
	}
	return *body.Lat, *body.Lng, nil
}

// ObtenerVisita handles GET /visitas/{id}.
//
// Loads a single visita from MSP_VISITAS by UUID. Returns 404
// (visita_not_found) when no row matches, and 422 when the path segment is
// not a UUID — never a 500.
//
// Requires the same permission as the write side (cobranza:ver_pagos): a
// cobrador who may record a visita may read it back.
//
// Reads are catalogue-agnostic. A row whose TIPO_VISITA predates the closed
// catalogue — a retired literal, or the empty string on the 200 oldest rows —
// loads and serializes normally, because the repo rehydrates without
// validating (domain.RehydrateVisita). Enforcing the catalogue here would
// break exactly the legacy rows this endpoint exists to expose.
//
// The body also carries imagen_ids — the photos confirmed in
// MSP_VISITAS_IMAGENES whose file is on disk (E-VIS-022) — so the phone can prove the visita arrived COMPLETE
// before releasing it (spec visitas §4.2-3). A failure reading the photos is
// an error, never a 200 with an empty list.
func (h *Handlers) ObtenerVisita(ctx context.Context, in *ObtenerVisitaInput) (*ObtenerVisitaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermCobranzaVerPagos); err != nil {
		return nil, err
	}

	visitaID, err := parseVisitaID(in.ID)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}

	visita, ids, err := h.svc.ObtenerVisitaConImagenIDs(ctx, visitaID)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &ObtenerVisitaOutput{Body: VisitaDetalleDTO{
		VisitaDTO: toVisitaDTO(visita),
		UpdatedAt: updatedAtDe(visita),
		ImagenIDs: idsComoTexto(ids),
	}}, nil
}

// AplicarUbicacion handles PATCH /visitas/{id}/ubicacion (E-VIS-114).
//
// The phone calls it after it obtained a location for a visit it had already
// uploaded at 0,0. It never creates or reopens a visit and never moves a
// location that is already set; an already-located visit answers 200 with the
// stored values. The permission is the same as the write side.
//
// Known limit (E-VIS-115): it does not check that the visit belongs to the
// authenticated collector; resolved together with the zone/user authorization
// model (E-VIS-068).
func (h *Handlers) AplicarUbicacion(ctx context.Context, in *AplicarUbicacionInput) (*AplicarUbicacionOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermCobranzaVerPagos); err != nil {
		return nil, err
	}
	visitaID, err := parseVisitaID(in.ID)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	if in.Body.Lat == nil || in.Body.Lng == nil {
		return nil, mapAppError(ctx, domain.ErrVisitaUbicacionInvalida)
	}
	visita, err := h.svc.AplicarUbicacionTardia(ctx, visitaID, *in.Body.Lat, *in.Body.Lng)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &AplicarUbicacionOutput{Body: toVisitaDTO(visita)}, nil
}

// ─── Compile-time handler signature checks ────────────────────────────────────

var (
	_ func(context.Context, *CrearVisitaInput) (*CrearVisitaOutput, error)           = (*Handlers)(nil).CrearVisita
	_ func(context.Context, *AplicarUbicacionInput) (*AplicarUbicacionOutput, error) = (*Handlers)(nil).AplicarUbicacion
	_ func(context.Context, *ObtenerVisitaInput) (*ObtenerVisitaOutput, error)       = (*Handlers)(nil).ObtenerVisita
)
