package domain

import "github.com/abdimuy/msp-api/internal/platform/apperror"

// ErrVentaConFolioAbierto is returned when a cliente folio is opened for a sale
// that already has one that is not cerrado or cancelado. The returned error
// names the open folio in its message; match it with errors.Is against this
// sentinel. Owner's decision (2026-12-09): one open warranty per sale; the
// articles that fail later go into that folio.
var ErrVentaConFolioAbierto = apperror.NewConflict(
	"warranty_sale_has_open_folio",
	"la venta ya tiene una garantía abierta",
)

// FolioAbiertoDeVenta is an open folio and the sale it belongs to.
type FolioAbiertoDeVenta struct {
	Folio   Folio
	VentaID int
}

// ExigirVentaSinFolioAbierto applies the one-open-folio-per-sale rule: it
// fails with ErrVentaConFolioAbierto, naming the folio, when abiertos holds one
// for ventaID. abiertos must already be filtered to folios that are not
// terminal.
func ExigirVentaSinFolioAbierto(ventaID int, abiertos []FolioAbiertoDeVenta) error {
	for _, f := range abiertos {
		if f.VentaID == ventaID {
			e := *ErrVentaConFolioAbierto
			e.Message = "la venta ya tiene abierta la garantía " + f.Folio.String()
			return e.WithField("folio", f.Folio.String())
		}
	}
	return nil
}
