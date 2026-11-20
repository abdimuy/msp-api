package outbound

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// DocumentoIndice is the search-index projection of a Venta.
type DocumentoIndice struct {
	ID                                                       uuid.UUID
	NombreCliente, Telefono, Direccion, Articulos, TipoVenta string
	ZonaClienteID                                            int
	VendedorEmails                                           []string
	FechaVenta                                               time.Time
	PrecioTotal                                              decimal.Decimal
}

// Indice writes to the search index.
//
// It deliberately has NO delete method: the Archivo only ever adds or
// refreshes documents, never removes them (anti-goal in spec section 2).
type Indice interface {
	Upsert(ctx context.Context, docs []DocumentoIndice) error
}
