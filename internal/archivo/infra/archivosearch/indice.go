// Package archivosearch writes archived sales into the shared Meilisearch
// ventas index. It never deletes documents.
package archivosearch

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	platformmeili "github.com/abdimuy/msp-api/internal/platform/meilisearch"
)

const moneyScale int32 = 2

// idPrefijo namespaces Archivo documents inside the shared ventas index so a
// legacy LOCAL_SALE_ID equal to an app venta id can never overwrite it (R14).
const idPrefijo = "archivo-"

// Documento is the wire document. The JSON tags must stay identical to
// ventsearch.VentaDoc (depguard forbids importing it; a test elsewhere pins
// the equality).
type Documento struct {
	ID             string   `json:"id"`
	NombreCliente  string   `json:"nombre_cliente"`
	Telefono       string   `json:"telefono"`
	Direccion      string   `json:"direccion"`
	Folio          string   `json:"folio"`
	Vendedor       string   `json:"vendedor"`
	Articulos      string   `json:"articulos"`
	Origen         string   `json:"origen"`
	TipoVenta      string   `json:"tipo_venta"`
	Situacion      string   `json:"situacion"`
	Sincronizacion string   `json:"sincronizacion"`
	ZonaClienteID  int      `json:"zona_cliente_id"`
	VendedorEmails []string `json:"vendedor_emails"`
	ClienteID      int      `json:"cliente_id"`
	Estado         string   `json:"estado"`
	FechaVentaTs   int64    `json:"fecha_venta_ts,omitempty"`
	PrecioTotal    float64  `json:"precio_total"`
	CreatedAtTs    int64    `json:"created_at_ts,omitempty"`
	PrecioTotalStr string   `json:"precio_total_str"`
	FechaVenta     string   `json:"fecha_venta"`
	CreatedAt      string   `json:"created_at"`
}

// Indice implements outbound.Indice on top of the platform Meilisearch client.
type Indice struct {
	client platformmeili.Client
	cfg    platformmeili.IndexConfig

	mu         sync.Mutex
	configured bool
}

var _ outbound.Indice = (*Indice)(nil)

// NewIndice builds an Indice that writes to cfg.UID.
func NewIndice(client platformmeili.Client, cfg platformmeili.IndexConfig) *Indice {
	return &Indice{client: client, cfg: cfg}
}

// Upsert applies the index configuration once per process (retrying if it
// failed) and then adds or replaces the documents.
func (i *Indice) Upsert(ctx context.Context, docs []outbound.DocumentoIndice) error {
	if len(docs) == 0 {
		return nil
	}
	if err := i.ensureIndexOnce(ctx); err != nil {
		return fmt.Errorf("archivosearch: ensure index config: %w", err)
	}
	batch := make([]Documento, 0, len(docs))
	for _, d := range docs {
		batch = append(batch, mapDoc(d))
	}
	if err := i.client.UpsertDocs(ctx, i.cfg.UID, batch); err != nil {
		return fmt.Errorf("archivosearch: upsert: %w", err)
	}
	return nil
}

func (i *Indice) ensureIndexOnce(ctx context.Context) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.configured {
		return nil
	}
	if err := i.client.EnsureIndex(ctx, i.cfg); err != nil {
		return err
	}
	i.configured = true
	return nil
}

func mapDoc(d outbound.DocumentoIndice) Documento {
	strip := platformmeili.StripHighlightTags
	emails := make([]string, 0, len(d.VendedorEmails))
	for _, e := range d.VendedorEmails {
		emails = append(emails, strip(e))
	}
	doc := Documento{
		ID:             idPrefijo + strings.ToLower(d.ID.String()),
		NombreCliente:  strip(d.NombreCliente),
		Telefono:       strip(d.Telefono),
		Direccion:      strip(d.Direccion),
		Articulos:      strip(d.Articulos),
		Origen:         "archivo",
		TipoVenta:      strip(d.TipoVenta),
		ZonaClienteID:  d.ZonaClienteID,
		VendedorEmails: emails,
		PrecioTotal:    d.PrecioTotal.InexactFloat64(),
		PrecioTotalStr: d.PrecioTotal.StringFixed(moneyScale),
	}
	if !d.FechaVenta.IsZero() {
		ts := d.FechaVenta.UTC().Unix()
		s := d.FechaVenta.UTC().Format(time.RFC3339)
		doc.FechaVentaTs, doc.CreatedAtTs = ts, ts
		doc.FechaVenta, doc.CreatedAt = s, s
	}
	return doc
}
