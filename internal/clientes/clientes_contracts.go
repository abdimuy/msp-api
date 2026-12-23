// Package clientes is the cross-module surface of the clientes bounded context.
// Other modules import only this package — never internal/clientes/domain,
// internal/clientes/app, or internal/clientes/infra. The depguard linter
// enforces the rule.
//
// The contract exports VentasConArticulosReader: the sales of one client with
// their articles, balance and the client's main address, as Microsip holds
// them. Garantías consumes it (through the composition root, because that
// module is sealed) to open a folio from a sale.
//
//nolint:misspell // Spanish domain vocabulary (clientes, etc.) by project convention.
package clientes

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// DomicilioContrato is the client's main address (DIRS_CLIENTES with
// ES_DIR_PPAL='S') and the GPS of LIBRES_CLIENTES, as stored. Empty strings are
// fields Microsip does not have; GPS is nil when absent or invalid. The GPS is
// an estimate, never a verified place.
type DomicilioContrato struct {
	Calle          string
	NumeroExterior string
	Colonia        string
	Poblacion      string
	Ciudad         string
	CodigoPostal   string
	Lat, Lng       *float64
}

// ArticuloVendidoContrato is one line of a sale (DOCTOS_PV_DET, ROL N or J).
type ArticuloVendidoContrato struct {
	ArticuloID int
	Clave      string // first CLAVES_ARTICULOS.CLAVE_ARTICULO, "" when none
	Nombre     string
	Unidades   decimal.Decimal
}

// VentaConArticulosContrato is one sale (DOCTOS_PV, TIPO_DOCTO='V',
// ESTATUS='N') with its lines and its outstanding balance.
type VentaConArticulosContrato struct {
	DoctoPVID int
	Folio     string
	Fecha     time.Time // UTC
	Total     decimal.Decimal
	Saldo     decimal.Decimal
	Articulos []ArticuloVendidoContrato
}

// ClienteConVentasContrato is the client with its address and sales, newest
// first.
type ClienteConVentasContrato struct {
	ClienteID int
	Nombre    string
	Domicilio DomicilioContrato
	Ventas    []VentaConArticulosContrato
}

// VentasConArticulosReader reads a client's sales with their articles. Read
// only.
type VentasConArticulosReader interface {
	// ClienteConVentas returns the client and up to limite of its sales,
	// newest first. With doctoPVID set, only that sale is returned (an empty
	// Ventas when it is not one of the client's). ok is false when the client
	// does not exist.
	ClienteConVentas(ctx context.Context, clienteID int, doctoPVID *int, limite int) (c ClienteConVentasContrato, ok bool, err error)
	// ClienteConVentaPorFolio returns the client and, in Ventas, the sale of
	// that client whose folio is folio (any of its sales, not only the most
	// recent; the newest one when several share it). Ventas is empty when none
	// matches and always empty for a blank folio, which makes it the cheap
	// read of "the client and its address". ok is false when the client does
	// not exist.
	ClienteConVentaPorFolio(ctx context.Context, clienteID int, folio string) (c ClienteConVentasContrato, ok bool, err error)
}
