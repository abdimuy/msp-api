//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp

import (
	"github.com/danielgtaylor/huma/v2"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// Los enums de ruta, dictamen, desenlace y rol_decisor NO se escriben como
// etiqueta `enum:"..."`: Huma los toma de las mismas listas del dominio que
// valida el comando y que entrega GET /garantias/catalogos. Así el OpenAPI, la
// validación 422 de Huma, el dominio y el catálogo no pueden desincronizarse.

const (
	campoRuta       = "ruta"
	campoDictamen   = "dictamen"
	campoDesenlace  = "desenlace"
	campoRolDecisor = "rol_decisor"
	campoAccion     = "accion"
)

// enumDesdeDominio fija el enum de una propiedad del cuerpo a partir de una
// lista del dominio. Huma sólo precalcula los mensajes del esquema raíz tras un
// TransformSchema, así que se recalculan aquí los de la propiedad tocada.
func enumDesdeDominio[T ~string](s *huma.Schema, campo string, valores []T) {
	propiedad, ok := s.Properties[campo]
	if !ok {
		// Un campo renombrado sin actualizar esta función dejaría el cuerpo
		// sin validar: se falla al registrar la ruta, no en producción.
		panic("garhttp: el cuerpo no tiene el campo " + campo)
	}

	propiedad.Enum = make([]any, 0, len(valores))
	for _, valor := range valores {
		propiedad.Enum = append(propiedad.Enum, string(valor))
	}
	propiedad.PrecomputeMessages()
}

// TransformSchema deriva los enums de ruta y rol_decisor del dominio.
func (*RegistrarDiagnosticoBody) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	enumDesdeDominio(s, campoRuta, domain.RutasReparacion())
	enumDesdeDominio(s, campoRolDecisor, domain.RolesDecisor())
	return s
}

// TransformSchema deriva el enum de dictamen del dominio.
func (*RegistrarDictamenBody) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	enumDesdeDominio(s, campoDictamen, domain.Dictamenes())
	return s
}

// TransformSchema deriva el enum de rol_decisor del dominio.
func (*AutorizarCambioFisicoBody) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	enumDesdeDominio(s, campoRolDecisor, domain.RolesDecisor())
	return s
}

// TransformSchema deriva el enum de rol_decisor del dominio.
func (*MarcarNoDevueltoBody) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	enumDesdeDominio(s, campoRolDecisor, domain.RolesDecisor())
	return s
}

// TransformSchema deriva los enums de desenlace y rol_decisor del dominio. El
// enum lleva los seis desenlaces, no sólo los registrables: uno que existe
// pero no aplica desde standby lo rechaza el dominio con su propio código
// (warranty_outcome_not_from_standby), que dice más que un enum genérico.
func (*RegistrarDesenlaceBody) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	enumDesdeDominio(s, campoDesenlace, domain.Desenlaces())
	enumDesdeDominio(s, campoRolDecisor, domain.RolesDecisor())
	return s
}

// TransformSchema deriva el enum de accion del vocabulario del dominio.
func (*AccionDisponibleDTO) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	enumDesdeDominio(s, campoAccion, domain.AccionesDeArticulo())
	return s
}

// TransformSchema deriva el enum de accion del vocabulario de folio del dominio.
func (*AccionFolioDTO) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	enumDesdeDominio(s, campoAccion, domain.AccionesDeFolio())
	return s
}

var (
	_ huma.SchemaTransformer = (*AccionDisponibleDTO)(nil)
	_ huma.SchemaTransformer = (*AccionFolioDTO)(nil)
	_ huma.SchemaTransformer = (*RegistrarDiagnosticoBody)(nil)
	_ huma.SchemaTransformer = (*RegistrarDictamenBody)(nil)
	_ huma.SchemaTransformer = (*AutorizarCambioFisicoBody)(nil)
	_ huma.SchemaTransformer = (*MarcarNoDevueltoBody)(nil)
	_ huma.SchemaTransformer = (*RegistrarDesenlaceBody)(nil)
)
