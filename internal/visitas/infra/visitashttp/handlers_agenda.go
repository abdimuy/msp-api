//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp

import (
	"context"

	"github.com/abdimuy/msp-api/internal/auth"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
)

// Handlers of the server agenda (P2 Tarea 11, spec §5.5). Both only read, and
// both accept desempeno:ver (the desktop's performance board) OR
// cobranza:ver_pagos (the phone, like the download) — decided by the
// coordinator on 2026-10-19; no other visitas route changes. The zona is NOT checked against the
// user: the server does not know a cobrador's zona, and pagos does not check
// it either (E-VIS-068, pending the owner). They only parse and map; the
// derivation, the defaults and the validation live in visitasapp/agenda.go.

func autorizarAgenda(ctx context.Context) error {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return err
	}
	return requireAnyPerm(cu, auth.PermDesempenoVer, auth.PermCobranzaVerPagos)
}

// AgendaVisitas handles GET /visitas/agenda.
func (h *Handlers) AgendaVisitas(ctx context.Context, in *AgendaVisitasInput) (*AgendaVisitasOutput, error) {
	if err := autorizarAgenda(ctx); err != nil {
		return nil, err
	}
	ag, err := h.svc.AgendaDeZonaEn(ctx, in.ZonaID, in.Hoy)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &AgendaVisitasOutput{Body: AgendaVisitasBody{
		ZonaID: in.ZonaID, Hoy: ag.Hoy, Items: toCompromisosAgendaDTO(ag.Items),
	}}, nil
}

// ConciliarAgendaVisitas handles POST /agenda-compromisos/conciliacion.
func (h *Handlers) ConciliarAgendaVisitas(ctx context.Context, in *ConciliacionAgendaInput) (*ConciliacionAgendaOutput, error) {
	if err := autorizarAgenda(ctx); err != nil {
		return nil, err
	}
	items := make([]visitasapp.ItemConciliacion, 0, len(in.Body.Items))
	for _, it := range in.Body.Items {
		items = append(items, visitasapp.ItemConciliacion{VentaID: it.VentaID, VisitaID: it.VisitaID, Estado: it.Estado})
	}
	difs, err := h.svc.ConciliarAgenda(ctx, in.Body.ZonaID, in.Body.Hoy, items)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &ConciliacionAgendaOutput{Body: ConciliacionAgendaRespBody{Diferencias: toDiferenciasDTO(difs)}}, nil
}
