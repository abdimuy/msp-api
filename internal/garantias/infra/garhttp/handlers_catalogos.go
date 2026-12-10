//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp

import (
	"context"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// valorDeCatalogo es lo que todo enum del dominio sabe decir de sí mismo: su
// código y su etiqueta en español.
type valorDeCatalogo interface {
	~string
	Etiqueta() string
}

// codigos proyecta una lista del dominio a sus códigos, la forma de las listas
// que la app y el escritorio ya consumen.
func codigos[T valorDeCatalogo](valores []T) []string {
	out := make([]string, 0, len(valores))
	for _, v := range valores {
		out = append(out, string(v))
	}
	return out
}

// conEtiqueta proyecta una lista del dominio a {codigo, etiqueta}, en el
// mismo orden.
func conEtiqueta[T valorDeCatalogo](valores []T) []CatalogoValorDTO {
	out := make([]CatalogoValorDTO, 0, len(valores))
	for _, v := range valores {
		out = append(out, CatalogoValorDTO{Codigo: string(v), Etiqueta: v.Etiqueta()})
	}
	return out
}

// ObtenerCatalogos devuelve los catálogos disponibles para el módulo de garantías.
func (h *Handlers) ObtenerCatalogos(
	ctx context.Context,
	_ *ObtenerCatalogosRequest,
) (*ObtenerCatalogosResponse, error) {
	if err := h.consultas.AutorizarCatalogos(ctx); err != nil {
		return nil, mapAppError(ctx, err)
	}

	out := &ObtenerCatalogosResponse{}

	out.Body.Etapas = codigos(domain.Etapas())
	out.Body.Ubicaciones = codigos(domain.Ubicaciones())
	out.Body.Estados = codigos(domain.EstadosFolio())
	out.Body.TiposEvento = codigos(domain.TiposEvento())

	for _, origen := range domain.OrigenesFolio() {
		for _, etapa := range domain.Etapas() {
			transition := CatalogosTransicionDTO{
				Origen:     origen.String(),
				Etapa:      etapa.String(),
				Siguientes: []string{},
			}
			for _, siguiente := range domain.SiguientesPorAvanzar(etapa, origen) {
				transition.Siguientes = append(
					transition.Siguientes, siguiente.String(),
				)
			}
			out.Body.Transiciones = append(
				out.Body.Transiciones, transition,
			)
		}
	}

	llenarCatalogosDeDecision(out)
	llenarEtiquetas(out)

	return out, nil
}

// llenarCatalogosDeDecision agrega las cuatro listas que usan los comandos de
// diagnóstico, dictamen, desenlace y el rol de quien decide. Salen de las
// mismas listas del dominio con que validan esos comandos.
func llenarCatalogosDeDecision(out *ObtenerCatalogosResponse) {
	out.Body.Rutas = conEtiqueta(domain.RutasReparacion())
	out.Body.Dictamenes = conEtiqueta(domain.Dictamenes())

	for _, desenlace := range domain.Desenlaces() {
		out.Body.Desenlaces = append(out.Body.Desenlaces, CatalogoDesenlaceDTO{
			Codigo:      desenlace.String(),
			Etiqueta:    desenlace.Etiqueta(),
			Registrable: desenlace.EsRegistrableDesdeStandby(),
		})
	}

	out.Body.RolesDecisor = conEtiqueta(domain.RolesDecisor())
	out.Body.MotivosNoEntrega = conEtiqueta(domain.MotivosNoEntrega())
}

// llenarEtiquetas agrega la etiqueta de cada código que puede aparecer en el
// detalle o en la bandeja: las listas paralelas de etapas, ubicaciones,
// estados y tipos de evento, y las de origen, estado de cuenta, rol del
// artículo, auditoría GPS y tipo de imagen.
func llenarEtiquetas(out *ObtenerCatalogosResponse) {
	out.Body.EtapasDetalle = conEtiqueta(domain.Etapas())
	out.Body.UbicacionesDetalle = conEtiqueta(domain.Ubicaciones())
	out.Body.EstadosDetalle = conEtiqueta(domain.EstadosFolio())
	out.Body.TiposEventoDetalle = conEtiqueta(domain.TiposEvento())
	out.Body.Origenes = conEtiqueta(domain.OrigenesFolio())
	out.Body.EstadosCuenta = conEtiqueta(domain.EstadosCuenta())
	out.Body.RolesArticulo = conEtiqueta(domain.RolesArticulo())
	out.Body.AuditoriasGPS = conEtiqueta(domain.AuditoriasGPS())
	out.Body.TiposImagen = conEtiqueta(domain.TiposImagen())
}
