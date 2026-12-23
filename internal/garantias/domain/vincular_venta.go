package domain

import (
	"strings"
	"time"
)

// This file holds the "venta por vincular" rules: a cliente folio opened
// without its sale (the cobrador had no signal, or the phone's sale folio
// matched none of the client's sales) that is linked to the sale later.

// AccionVincularVenta names POST /garantias/{id}/vincular-venta.
const AccionVincularVenta Accion = "vincular_venta"

// ventaFolioMaxRunes is the widest sale folio text a folio keeps.
const ventaFolioMaxRunes = 20

// prefijoVentaFolioCapturado starts the description of the folio_abierto event
// of a folio opened with a sale folio text that matched no sale. The text is
// stored there and not in a column of MSP_GA_GARANTIA: the migration numbering
// is closed, and the timeline reads like a sentence.
//
// DO NOT CHANGE the text: folios already opened keep it in their event, and
// VentaFolioDeDescripcion reads the captured folio back by this exact prefix
// (pinned by TestVentaFolioCapturado_PrefijoFijo).
const prefijoVentaFolioCapturado = "Folio de venta capturado en el teléfono: "

// descripcionVentaFolioCapturado builds the folio_abierto description for the
// captured sale folio; empty when there is none.
func descripcionVentaFolioCapturado(folio string) string {
	if folio == "" {
		return ""
	}
	return prefijoVentaFolioCapturado + folio
}

// VentaFolioDeDescripcion extracts the captured sale folio from the
// description of a folio_abierto event; empty when the event carries none.
func VentaFolioDeDescripcion(descripcion string) string {
	folio, ok := strings.CutPrefix(descripcion, prefijoVentaFolioCapturado)
	if !ok {
		return ""
	}
	return strings.TrimSpace(folio)
}

// PorVincular reports whether g is a cliente folio that still has no sale.
func (g *Garantia) PorVincular() bool {
	return g.origen.EsCliente() && g.ventaID == nil
}

// sinVentaBloquea reports whether the folio, still without its sale, refuses
// the article operation op. Adding articles and moving them toward recolectado
// (opAvanzar, bounded by exigirEtapaSinVenta) stay open; every operation of
// the repair process needs the sale.
//
// Moving an article stays open on purpose: recolectado leaves it en_transito
// (R3), which blocks Cancelar (R5), so without MoverArticulo a folio whose sale
// never turns up could neither be linked nor closed. Moving is not repair.
func (g *Garantia) sinVentaBloquea(op operacionArticulo) bool {
	if !g.PorVincular() || g.estado.IsTerminal() {
		return false
	}
	return op != opAgregarArticulo && op != opAvanzar && op != opMoverArticulo
}

// exigirVentaVinculada refuses a folio-level command that goes beyond
// recolectado while the folio has no sale. A terminal folio is left to its own
// state rules.
func (g *Garantia) exigirVentaVinculada() error {
	if g.PorVincular() && !g.estado.IsTerminal() {
		return ErrVentaSinVincular
	}
	return nil
}

// exigirEtapaSinVenta refuses to move an article to a stage past recolectado
// while the folio has no sale.
func (g *Garantia) exigirEtapaSinVenta(hasta Etapa) error {
	if !g.PorVincular() || g.estado.IsTerminal() {
		return nil
	}
	if hasta == EtapaPendienteRecoleccion || hasta == EtapaRecolectado {
		return nil
	}
	return ErrVentaSinVincular
}

// admiteOperacion is folioAdmiteOperacion plus the sale gate: what the article
// menus ask, so they never offer what the command would refuse.
func (g *Garantia) admiteOperacion(op operacionArticulo, etapa Etapa) bool {
	return !g.sinVentaBloquea(op) && folioAdmiteOperacion(g.estado, op, etapa)
}

// puedeVincularVenta is the state rule of VincularVenta: a cliente folio that
// has no sale yet and is not terminal.
func (g *Garantia) puedeVincularVenta() error {
	if !g.origen.EsCliente() {
		return ErrVentaIDNoPermitido
	}
	if g.ventaID != nil {
		return ErrVentaYaVinculada
	}
	if g.estado.IsTerminal() {
		return ErrTransicionEstadoNoPermitida
	}
	return nil
}

// PuedeVincularVenta exposes the state rule so the use case can refuse before
// it reads the sale.
func (g *Garantia) PuedeVincularVenta() error { return g.puedeVincularVenta() }

// VincularVentaParams carries what the use case derived from the sale.
type VincularVentaParams struct {
	VentaID       int
	VentaFolio    string
	EstadoCuenta  EstadoCuenta
	VigenciaHasta time.Time
}

// VincularVenta links the folio to its sale: it sets the sale, the account
// state and the validity, and emits venta_vinculada. The folio keeps its state.
func (g *Garantia) VincularVenta(p VincularVentaParams, actor ActorParams, now time.Time) error {
	if err := g.puedeVincularVenta(); err != nil {
		return err
	}
	if !p.EstadoCuenta.IsValid() {
		return ErrEstadoCuentaInvalido
	}
	descripcion := ""
	if folio := normalizarNFC(strings.TrimSpace(p.VentaFolio)); folio != "" {
		descripcion = "Venta " + folio
	}
	e, err := g.buildEvent(actor, now, TipoEventoVentaVinculada, nil, descripcion, nil, nil, nil, nil)
	if err != nil {
		return err
	}
	ventaID := p.VentaID
	estado := p.EstadoCuenta
	vigencia := p.VigenciaHasta
	g.ventaID = &ventaID
	g.estadoCuenta = &estado
	g.vigenciaHasta = &vigencia
	g.ventaFolioCapturado = ""
	g.eventosPendientes = append(g.eventosPendientes, e)
	g.audit.MarkUpdatedAt(now)
	return nil
}
