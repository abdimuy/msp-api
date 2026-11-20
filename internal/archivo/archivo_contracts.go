// Package archivo exposes the contracts of the read-only archivo module
// (legacy "ventas locales") to other modules.
package archivo

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Resumen is the summary of an archived sale shared with other modules.
type Resumen struct {
	ID                                                                 uuid.UUID
	NombreCliente, Telefono, Calle, NumeroExterior, Colonia, Poblacion string
	Ciudad, CapturadaPor, CapturadoPorEmail                            string
	ZonaClienteID                                                      int
	Latitud, Longitud                                                  *float64
	FechaVenta                                                         time.Time
	TipoVenta                                                          *string
	PrecioTotal                                                        decimal.Decimal
	Vendedores                                                         []VendedorResumen
	Imagenes                                                           []ImagenResumen
}

// ImagenResumen is the metadata (never bytes) of a photo that can be opened
// through the Archivo image endpoint. Descripcion is nil when empty.
type ImagenResumen struct {
	ID          string
	Descripcion *string
	Mime        string
	Fecha       time.Time
}

// VendedorResumen is a salesperson of a Resumen.
type VendedorResumen struct{ Email, Nombre string }

// ResumenesReader resolves summaries of archived sales by ID.
type ResumenesReader interface {
	Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Resumen, error)
}
