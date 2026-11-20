// Package outbound declares the ports of the read-only archivo module, which
// exposes the legacy Node-era "ventas locales" (MSP_LOCAL_SALE*).
package outbound

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Venta is a legacy local sale as read from Firebird. No JSON tags: the HTTP
// layer maps it to its own DTOs.
type Venta struct {
	ID uuid.UUID

	NombreCliente, Telefono, Direccion, NumeroExterior, Colonia string
	Poblacion, Ciudad, Aval, Nota, FrecPago, DiaCobranza        string
	CapturadoPorEmail                                           string

	// ZonaClienteID is 0 when the column does not exist.
	ZonaClienteID int

	Latitud, Longitud *float64
	FechaVenta        time.Time
	TipoVenta         *string

	PrecioTotal, Enganche, Parcialidad, MontoCortoPlazo decimal.Decimal
	PlazoCortoMeses                                     int

	Articulos  []Articulo
	Combos     []Combo
	Vendedores []Vendedor
	Imagenes   []Imagen
}

// Articulo is a line item of a Venta.
type Articulo struct {
	ArticuloID                              int
	Nombre                                  string
	Cantidad, PrecioLista, PrecioCortoPlazo decimal.Decimal
	PrecioContado                           decimal.Decimal
	ComboID                                 string
}

// Combo is a bundle of articles sold together.
type Combo struct {
	ComboID, Nombre                              string
	PrecioLista, PrecioCortoPlazo, PrecioContado decimal.Decimal
}

// Vendedor is a salesperson attached to a Venta.
type Vendedor struct {
	Email, Nombre string
}

// Imagen is a photo attached to a Venta. Path is the raw IMG_PATH column and
// must never be serialized.
type Imagen struct {
	ID, Mime    string
	FechaSubida time.Time
	Path        string
	Descripcion *string // IMG_DESC; nil when empty
}

// Reader reads legacy sales. Resumenes and ListarParaIndice fill Articulos,
// Combos (names only, for the index) and Vendedores; Resumenes also fills
// Imagenes (one query per batch), ListarParaIndice does not.
// ListarParaIndice is keyset-paginated by LOCAL_SALE_ID ascending (at most
// limite rows); the cursor is the last ID in upper case, as stored.
type Reader interface {
	Obtener(ctx context.Context, id uuid.UUID) (Venta, bool, error)
	Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Venta, error)
	ListarParaIndice(ctx context.Context, despuesDeID string, limite int) ([]Venta, error)
	Imagen(ctx context.Context, ventaID uuid.UUID, imgID string) (Imagen, bool, error)
}

const imagenPrefijo = "/uploads/ventas-locales/"

// ImagenKey maps a raw IMG_PATH to a storage key ("archivo/<file>"). It only
// accepts paths under /uploads/ventas-locales/ whose remainder is a non-empty
// bare file name (no "/", "\", ":", "..", ".", NUL or edge whitespace; Windows-safe); otherwise it returns ("", false).
func ImagenKey(imgPath string) (string, bool) {
	resto, ok := strings.CutPrefix(imgPath, imagenPrefijo)
	if !ok || resto == "" {
		return "", false
	}
	if strings.ContainsAny(resto, "/\\:\x00") || strings.Contains(resto, "..") ||
		resto == "." || strings.TrimSpace(resto) != resto {
		return "", false
	}
	return "archivo/" + resto, true
}
