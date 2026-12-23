package outbound

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// DomicilioCliente is the client's main address as the sales system holds it.
// Empty strings are fields it does not have. The GPS is an estimate of where
// the client is, never a verified place.
type DomicilioCliente struct {
	Calle          string
	NumeroExterior string
	Colonia        string
	Localidad      string
	Ciudad         string
	CodigoPostal   string
	GPSLat, GPSLon *float64
}

// ArticuloVendido is one line of a sale.
type ArticuloVendido struct {
	ArticuloID int
	Clave      string
	Nombre     string
	Unidades   decimal.Decimal
}

// VentaCliente is one sale of the client. Fecha is the calendar date of the
// sale as midnight UTC (the same convention as VIGENCIA_HASTA). Saldo is what
// the client still owes on it.
type VentaCliente struct {
	VentaID   int
	Folio     string
	Fecha     time.Time
	Total     decimal.Decimal
	Saldo     decimal.Decimal
	Articulos []ArticuloVendido
}

// ClienteVentas is a client with its address and sales, newest first.
type ClienteVentas struct {
	ClienteID int
	Nombre    string
	Domicilio DomicilioCliente
	Ventas    []VentaCliente
}

// VentasClientes reads a client's sales. The module is sealed (ADR-0009): it
// never reads the sales tables itself; the composition root implements this
// port over the module that owns them.
type VentasClientes interface {
	// VentasDeCliente returns the client with its most recent sales. With
	// ventaID set, only that sale (Ventas is empty when it is not one of
	// the client's). ok is false when the client does not exist.
	VentasDeCliente(ctx context.Context, clienteID int, ventaID *int) (c ClienteVentas, ok bool, err error)
	// VentaDeClientePorFolio returns the client with, in Ventas, the sale
	// whose folio is folio (any of the client's sales, not only the most
	// recent ones; the newest when several share it). Ventas is empty when
	// none matches, and always empty for a blank folio, so it also answers
	// "the client and its address, without sales". ok is false when the
	// client does not exist.
	VentaDeClientePorFolio(ctx context.Context, clienteID int, folio string) (c ClienteVentas, ok bool, err error)
	// PuedeVerClientes reports whether the authenticated user may read
	// clients' data (the clientes:leer permission of the module that owns
	// it). Listing a client's sales asks for it on top of garantias:crear.
	PuedeVerClientes(ctx context.Context) (bool, error)
}
