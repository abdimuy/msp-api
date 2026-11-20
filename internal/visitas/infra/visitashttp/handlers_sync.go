//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp

import (
	"context"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Handlers of the visitas download by zona (P2 Tarea 10, spec §5.4.1). All
// four require cobranza:ver_pagos, like cobranza's sync. They only parse and
// map: desde's default, the cursor rules, the limits and the epoch live in the
// use case (visitasapp/sync.go), so the four channels cannot diverge here.

var (
	errSyncDesdeInvalido = apperror.NewValidation(
		"visitas_sync_desde_invalido", "desde debe ser una fecha rfc3339",
	)
	errSyncCursorInvalido = apperror.NewValidation(
		"visitas_sync_cursor_invalido", "cursor debe ser una fecha rfc3339",
	)
)

// parseInstanteSync reads an optional RFC3339 instant (with or without
// fraction). Empty → nil. A bare day ("2026-10-01") is rejected: a civil day
// is not an instant (DATETIME_HANDLING.md), and guessing its zone is the trap
// cobranza's parseDesde still carries.
func parseInstanteSync(ctx context.Context, raw string, invalido *apperror.Error) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil //nolint:nilnil // ausente no es error
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil, mapAppError(ctx, invalido.WithField("valor", raw))
	}
	u := t.UTC()
	return &u, nil
}

func autorizarBajada(ctx context.Context) error {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return err
	}
	return requirePerm(cu, auth.PermCobranzaVerPagos)
}

// SyncVisitasZona handles GET /visitas/sync/zona/{zona_id}.
func (h *Handlers) SyncVisitasZona(ctx context.Context, in *SyncVisitasZonaInput) (*SyncVisitasZonaOutput, error) {
	if err := autorizarBajada(ctx); err != nil {
		return nil, err
	}
	desde, err := parseInstanteSync(ctx, in.Desde, errSyncDesdeInvalido)
	if err != nil {
		return nil, err
	}
	cursorT, err := parseInstanteSync(ctx, in.Cursor, errSyncCursorInvalido)
	if err != nil {
		return nil, err
	}
	cursor := outbound.CursorBajada{UpdatedAt: cursorT}
	if a := strings.TrimSpace(in.AfterID); a != "" {
		cursor.AfterID = &a
	}
	p, err := h.svc.SyncVisitasZona(ctx, in.ZonaID, desde, cursor, in.Limit)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	body := SyncVisitasZonaBody{
		Items:     toVisitasZonaDTO(p.Items),
		HasMore:   p.HasMore,
		SyncEpoch: p.SyncEpoch,
		ServerNow: visitasapp.FormatearUpdatedAt(p.ServerNow),
	}
	if p.Cursor.UpdatedAt != nil {
		c := visitasapp.FormatearUpdatedAt(*p.Cursor.UpdatedAt)
		body.Cursor = &c
		body.AfterID = p.Cursor.AfterID
	}
	return &SyncVisitasZonaOutput{Body: body}, nil
}

// DigestVisitasZona handles GET /visitas/sync/zona/{zona_id}/digest.
func (h *Handlers) DigestVisitasZona(ctx context.Context, in *DigestVisitasZonaInput) (*DigestVisitasZonaOutput, error) {
	if err := autorizarBajada(ctx); err != nil {
		return nil, err
	}
	desde, err := parseInstanteSync(ctx, in.Desde, errSyncDesdeInvalido)
	if err != nil {
		return nil, err
	}
	d, err := h.svc.DigestVisitasZona(ctx, in.ZonaID, desde)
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

// IDsVisitasZona handles GET /visitas/sync/zona/{zona_id}/ids.
func (h *Handlers) IDsVisitasZona(ctx context.Context, in *IDsVisitasZonaInput) (*IDsVisitasZonaOutput, error) {
	if err := autorizarBajada(ctx); err != nil {
		return nil, err
	}
	desde, err := parseInstanteSync(ctx, in.Desde, errSyncDesdeInvalido)
	if err != nil {
		return nil, err
	}
	ids, hayMas, err := h.svc.IDsVisitasZona(ctx, in.ZonaID, desde, strings.TrimSpace(in.After), in.Limit)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	if ids == nil {
		ids = []string{}
	}
	return &IDsVisitasZonaOutput{Body: IDsVisitasZonaBody{IDs: ids, HasMore: hayMas}}, nil
}

// ByIDsVisitasZona handles GET /visitas/sync/zona/{zona_id}/by-ids.
func (h *Handlers) ByIDsVisitasZona(ctx context.Context, in *ByIDsVisitasZonaInput) (*ByIDsVisitasZonaOutput, error) {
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
	filas, err := h.svc.ByIDsVisitasZona(ctx, in.ZonaID, desde, ids)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &ByIDsVisitasZonaOutput{Body: ByIDsVisitasZonaBody{Items: toVisitasZonaDTO(filas)}}, nil
}
