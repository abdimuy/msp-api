//nolint:misspell // domain vocabulary is Spanish (ventas) per project convention.
package app

import (
	"strings"

	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// VentaToSearchDoc projects a domain.Venta into the outbound.VentaSearchDoc
// shape consumed by the Meilisearch ventas index. Used by both the
// incremental outbox reindex handler (one venta at a time, see
// infra/ventoutbox) and ReconciliarVentas (bulk).
//
// Two field mappings have no single obvious domain accessor and were
// resolved as explicit decisions (documented in full in the task report):
//
//   - PrecioTotal: MontoSnapshot carries three price tiers (anual, corto
//     plazo, contado) with no "total" accessor. We use precioTotalDe, which
//     picks Contado for TipoVentaContado sales (there is no credit plan, so
//     "contado" IS the sale price) and Anual for TipoVentaCredito sales
//     (DefaultPlazoMeses is 12 — "anual" is the standard 12-month credit
//     total the office quotes unless a shorter term is negotiated; the DTO
//     surfaces all three tiers with no single headline field, so this
//     mirrors the tier callers most commonly treat as canonical).
//   - VendedorEmails: a venta routinely carries more than one vendedor, so
//     the document holds EVERY vendedor email and the index filters the
//     array (Meilisearch `=` on an array matches any element). Storing only
//     the first, as this did before, made a filter on the second vendedor
//     return nothing. Blank emails are dropped so `vendedor_emails = ""`
//     never matches; the slice is empty (never nil) when there are none.
func VentaToSearchDoc(v *domain.Venta) outbound.VentaSearchDoc {
	dir := v.Direccion()
	direccion := strings.Join(nonEmptyDireccionParts(dir.Calle(), dir.Colonia(), dir.Poblacion(), dir.Ciudad()), " ")

	var telefono string
	if t := v.Cliente().Telefono(); t != nil {
		telefono = t.String()
	}

	var folio string
	if f := v.MicrosipFolio(); f != nil {
		folio = *f
	}

	vendedorNombre, vendedorEmails := vendedorFields(v)

	var zonaClienteID int
	if z := dir.ZonaClienteID(); z != nil {
		zonaClienteID = *z
	}

	var clienteID int
	if c := v.ClienteID(); c != nil {
		clienteID = *c
	}

	aud := v.Audit()

	return outbound.VentaSearchDoc{
		ID:             v.ID(),
		NombreCliente:  v.Cliente().Nombre().String(),
		Telefono:       telefono,
		Direccion:      direccion,
		Folio:          folio,
		Vendedor:       vendedorNombre,
		Origen:         "app",
		Articulos:      articulosDe(v),
		TipoVenta:      v.TipoVenta().String(),
		Situacion:      v.Situacion().String(),
		Sincronizacion: v.Sincronizacion().String(),
		ZonaClienteID:  zonaClienteID,
		VendedorEmails: vendedorEmails,
		ClienteID:      clienteID,
		Estado:         v.Estado().String(),
		FechaVenta:     v.FechaVenta(),
		PrecioTotal:    precioTotalDe(v),
		CreatedAt:      aud.CreatedAt(),
	}
}

// vendedorFields concatenates every vendedor's nombre (space-separated, for
// full-text search) and collects every non-blank vendedor email in iteration
// order — see VentaToSearchDoc's doc comment for the VendedorEmails decision.
// The email slice is always non-nil so the wire document carries [] and not
// JSON null.
func vendedorFields(v *domain.Venta) (string, []string) {
	var nombres []string
	emails := []string{}
	for vd := range v.Vendedores() {
		snap := vd.Snapshot()
		nombres = append(nombres, snap.Nombre())
		if email := strings.TrimSpace(snap.Email()); email != "" {
			emails = append(emails, email)
		}
	}
	return strings.Join(nombres, " "), emails
}

// precioTotalDe picks the MontoSnapshot tier that represents the sale's
// headline price. See VentaToSearchDoc's doc comment for the rule.
func precioTotalDe(v *domain.Venta) decimal.Decimal {
	if TotalVaEnContado(v.TipoVenta().String()) {
		return v.Montos().Contado()
	}
	return v.Montos().Anual()
}

// TotalVaEnContado reports whether a sale of the given tipo_venta shows its
// Contado tier as the headline total (CONTADO) instead of Anual. Shared with
// the Archivo item mapping so both origins pick the same tier.
func TotalVaEnContado(tipoVenta string) bool {
	return tipoVenta == domain.TipoVentaContado.String()
}

// articulosDe joins every producto articulo and combo nombre with " · " for
// full-text search. Blank names are skipped.
func articulosDe(v *domain.Venta) string {
	var nombres []string
	for p := range v.Productos() {
		if n := strings.TrimSpace(p.Articulo()); n != "" {
			nombres = append(nombres, n)
		}
	}
	for c := range v.Combos() {
		if n := strings.TrimSpace(c.Nombre()); n != "" {
			nombres = append(nombres, n)
		}
	}
	return strings.Join(nombres, " · ")
}

// nonEmptyDireccionParts filters out blank address components, preserving
// order, so the joined Direccion string never carries stray double spaces.
func nonEmptyDireccionParts(parts ...string) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out
}
