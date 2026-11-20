package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

// indexarPageSize is the keyset page size used when reading sales to index.
const indexarPageSize = 500

var errCursorNoAvanza = errors.New("archivo: cursor no avanza")

// DocumentoDe projects a Venta to its search-index document.
func DocumentoDe(v outbound.Venta) outbound.DocumentoIndice {
	tipo := ""
	if v.TipoVenta != nil {
		tipo = *v.TipoVenta
	}
	nombres := make([]string, 0, len(v.Articulos)+len(v.Combos))
	for _, a := range v.Articulos {
		nombres = append(nombres, a.Nombre)
	}
	for _, c := range v.Combos {
		nombres = append(nombres, c.Nombre)
	}
	return outbound.DocumentoIndice{
		ID:             v.ID,
		NombreCliente:  v.NombreCliente,
		Telefono:       v.Telefono,
		Direccion:      unirNoVacias(" ", v.Direccion, v.NumeroExterior, v.Colonia, v.Poblacion, v.Ciudad),
		Articulos:      strings.Join(nombres, " · "),
		TipoVenta:      tipo,
		ZonaClienteID:  v.ZonaClienteID,
		VendedorEmails: emailsDe(v),
		FechaVenta:     v.FechaVenta,
		PrecioTotal:    v.PrecioTotal,
	}
}

func unirNoVacias(sep string, partes ...string) string {
	out := make([]string, 0, len(partes))
	for _, p := range partes {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

// emailsDe returns the lower-cased, de-duplicated, non-empty emails of the
// capturing user and the salespeople. Never nil.
func emailsDe(v outbound.Venta) []string {
	out := []string{}
	vistos := map[string]struct{}{}
	add := func(e string) {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			return
		}
		if _, ok := vistos[e]; ok {
			return
		}
		vistos[e] = struct{}{}
		out = append(out, e)
	}
	add(v.CapturadoPorEmail)
	for _, vd := range v.Vendedores {
		add(vd.Email)
	}
	return out
}

// IndexarArchivo uploads every archived sale to the search index, page by
// page (keyset). It stops only when a page comes back empty: the repo skips
// rows with unparseable IDs, so a short page is not the end. It never deletes
// documents. It returns the number of documents uploaded so far, also on
// error. Without an index it does nothing.
func (s *Service) IndexarArchivo(ctx context.Context) (int, error) {
	if s.indice == nil {
		return 0, nil
	}
	total := 0
	cursor := ""
	for {
		pagina, err := s.reader.ListarParaIndice(ctx, cursor, indexarPageSize)
		if err != nil {
			return total, fmt.Errorf("archivo: leer página para el índice: %w", err)
		}
		if len(pagina) == 0 {
			return total, nil
		}
		docs := make([]outbound.DocumentoIndice, 0, len(pagina))
		for _, v := range pagina {
			docs = append(docs, DocumentoDe(v))
		}
		if err := s.indice.Upsert(ctx, docs); err != nil {
			return total, fmt.Errorf("archivo: subir página al índice: %w", err)
		}
		total += len(docs)
		siguiente := strings.ToUpper(pagina[len(pagina)-1].ID.String())
		if siguiente == cursor {
			return total, errCursorNoAvanza
		}
		cursor = siguiente
	}
}
