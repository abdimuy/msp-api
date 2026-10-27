//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Handlers of the office tareas (plan P3 Tarea 5, spec §6.2–§6.5, E-VIS-100).
// Assigning and cancelling require visitas:asignar_tareas (DA-13). The list
// is a read: visitas:asignar_tareas OR cobranza:ver_pagos. The download's
// four channels require cobranza:ver_pagos, like the visitas download. They
// only parse and map; idempotency, the replacement transaction, the alarm
// after the COMMIT and the derived state live in visitasapp/tareas.go.

var (
	errTareaIDInvalido = apperror.NewValidation(
		"tarea_id_invalido", "el id de la tarea debe ser un uuid",
	)
	errTareaReemplazaInvalido = apperror.NewValidation(
		"tarea_reemplaza_a_invalido", "reemplaza_a debe ser un uuid",
	)
)

func autorizarAsignarTareas(ctx context.Context) (auth.CurrentUser, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return auth.CurrentUser{}, err
	}
	return cu, requirePerm(cu, auth.PermVisitasAsignarTareas)
}

func parseUUIDTarea(ctx context.Context, raw string, invalido *apperror.Error) (uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) != 36 {
		return uuid.Nil, mapAppError(ctx, invalido.WithField("valor", raw))
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, mapAppError(ctx, invalido.WithField("valor", raw))
	}
	return id, nil
}

// CrearTarea handles POST /visitas/tareas.
func (h *Handlers) CrearTarea(ctx context.Context, in *CrearTareaInput) (*TareaOutput, error) {
	cu, err := autorizarAsignarTareas(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseUUIDTarea(ctx, in.Body.ID, errTareaIDInvalido)
	if err != nil {
		return nil, err
	}
	entrada := visitasapp.CrearTareaInput{
		ID: id, VentaID: in.Body.VentaID, Fecha: in.Body.Fecha, Hora: in.Body.Hora, Nota: in.Body.Nota,
	}
	if in.Body.ReemplazaA != nil {
		r, err := parseUUIDTarea(ctx, *in.Body.ReemplazaA, errTareaReemplazaInvalido)
		if err != nil {
			return nil, err
		}
		entrada.ReemplazaA = &r
	}
	t, err := h.svc.CrearTarea(ctx, entrada, cu.ID)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &TareaOutput{Body: toTareaDTO(t)}, nil
}

// CancelarTarea handles POST /visitas/tareas/{id}/cancelar.
func (h *Handlers) CancelarTarea(ctx context.Context, in *CancelarTareaInput) (*TareaOutput, error) {
	cu, err := autorizarAsignarTareas(ctx)
	if err != nil {
		return nil, err
	}
	id, err := parseUUIDTarea(ctx, in.ID, errTareaIDInvalido)
	if err != nil {
		return nil, err
	}
	t, err := h.svc.CancelarTarea(ctx, id, cu.ID)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &TareaOutput{Body: toTareaDTO(t)}, nil
}

// ListarTareas handles GET /visitas/tareas.
func (h *Handlers) ListarTareas(ctx context.Context, in *ListarTareasInput) (*ListarTareasOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requireAnyPerm(cu, auth.PermVisitasAsignarTareas, auth.PermCobranzaVerPagos); err != nil {
		return nil, err
	}
	items, err := h.svc.ListarTareas(ctx, visitasapp.FiltroTareas{
		ZonaID: in.ZonaID, Estado: strings.TrimSpace(in.Estado), Desde: in.Desde,
	})
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	out := make([]TareaConEstadoDTO, 0, len(items))
	for _, x := range items {
		out = append(out, toTareaConEstadoDTO(x))
	}
	return &ListarTareasOutput{Body: ListarTareasBody{Items: out}}, nil
}

// SyncTareasZona handles GET /visitas/sync/tareas/zona/{zona_id}. Same
// parameters and same cursor rules as the visitas download.
func (h *Handlers) SyncTareasZona(ctx context.Context, in *SyncVisitasZonaInput) (*SyncTareasZonaOutput, error) {
	desde, cursor, err := entradaPaginaTareas(ctx, in)
	if err != nil {
		return nil, err
	}
	p, err := h.svc.SyncTareasZona(ctx, in.ZonaID, desde, cursor, in.Limit)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	body := SyncTareasZonaBody{
		Items:     toTareasDTO(p.Items),
		HasMore:   p.HasMore,
		SyncEpoch: p.SyncEpoch,
		ServerNow: visitasapp.FormatearUpdatedAt(p.ServerNow),
	}
	if c := p.Cursor.UpdatedAt; c != nil {
		texto := visitasapp.FormatearUpdatedAt(*c)
		body.Cursor, body.AfterID = &texto, p.Cursor.AfterID
	}
	return &SyncTareasZonaOutput{Body: body}, nil
}

// entradaPaginaTareas authorizes and parses the page parameters with the
// SAME rules as the visitas download (parseInstanteSync, after_id trimmed).
func entradaPaginaTareas(ctx context.Context, in *SyncVisitasZonaInput) (*time.Time, outbound.CursorBajada, error) {
	if err := autorizarBajada(ctx); err != nil {
		return nil, outbound.CursorBajada{}, err
	}
	desde, err := parseInstanteSync(ctx, in.Desde, errSyncDesdeInvalido)
	if err != nil {
		return nil, outbound.CursorBajada{}, err
	}
	cursorT, err := parseInstanteSync(ctx, in.Cursor, errSyncCursorInvalido)
	if err != nil {
		return nil, outbound.CursorBajada{}, err
	}
	cursor := outbound.CursorBajada{UpdatedAt: cursorT}
	if a := strings.TrimSpace(in.AfterID); a != "" {
		cursor.AfterID = &a
	}
	return desde, cursor, nil
}

// DigestTareasZona handles GET /visitas/sync/tareas/zona/{zona_id}/digest.
func (h *Handlers) DigestTareasZona(ctx context.Context, in *DigestVisitasZonaInput) (*DigestVisitasZonaOutput, error) {
	if err := autorizarBajada(ctx); err != nil {
		return nil, err
	}
	desde, err := parseInstanteSync(ctx, in.Desde, errSyncDesdeInvalido)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.DigestTareasZona(ctx, in.ZonaID, desde)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	body := DigestVisitasZonaBody{Count: d.Count, Hash: d.Hash}
	if d.MaxUpdatedAt != nil {
		m := visitasapp.FormatearUpdatedAt(*d.MaxUpdatedAt)
		body.MaxUpdatedAt = &m
	}
	return &DigestVisitasZonaOutput{Body: body}, nil
}

// IDsTareasZona handles GET /visitas/sync/tareas/zona/{zona_id}/ids.
func (h *Handlers) IDsTareasZona(ctx context.Context, in *IDsVisitasZonaInput) (*IDsVisitasZonaOutput, error) {
	if err := autorizarBajada(ctx); err != nil {
		return nil, err
	}
	desde, err := parseInstanteSync(ctx, in.Desde, errSyncDesdeInvalido)
	if err != nil {
		return nil, err
	}
	ids, hayMas, err := h.svc.IDsTareasZona(ctx, in.ZonaID, desde, strings.TrimSpace(in.After), in.Limit)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	if ids == nil {
		ids = []string{}
	}
	return &IDsVisitasZonaOutput{Body: IDsVisitasZonaBody{IDs: ids, HasMore: hayMas}}, nil
}

// ByIDsTareasZona handles GET /visitas/sync/tareas/zona/{zona_id}/by-ids.
func (h *Handlers) ByIDsTareasZona(ctx context.Context, in *ByIDsVisitasZonaInput) (*ByIDsTareasZonaOutput, error) {
	if err := autorizarBajada(ctx); err != nil {
		return nil, err
	}
	desde, err := parseInstanteSync(ctx, in.Desde, errSyncDesdeInvalido)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, p := range strings.Split(in.IDs, ",") {
		if p = strings.TrimSpace(p); p != "" {
			ids = append(ids, p)
		}
	}
	filas, err := h.svc.ByIDsTareasZona(ctx, in.ZonaID, desde, ids)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &ByIDsTareasZonaOutput{Body: ByIDsTareasZonaBody{Items: toTareasDTO(filas)}}, nil
}
