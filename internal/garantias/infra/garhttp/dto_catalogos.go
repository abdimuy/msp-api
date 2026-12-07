//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp

// ObtenerCatalogosRequest representa la solicitud de consulta de catálogos.
type ObtenerCatalogosRequest struct{}

// CatalogosTransicionDTO representa una transición del catálogo de garantías.
type CatalogosTransicionDTO struct {
	Origen     string   `json:"origen"`
	Etapa      string   `json:"etapa"`
	Siguientes []string `json:"siguientes"`
}

// CatalogoValorDTO es un valor de catálogo: el código que viaja en los
// comandos y la etiqueta en español que pinta la pantalla.
type CatalogoValorDTO struct {
	Codigo   string `json:"codigo"`
	Etiqueta string `json:"etiqueta"`
}

// CatalogoDesenlaceDTO es un desenlace del catálogo. Registrable dice si el
// comando de desenlace lo acepta; los que no, llegan por otros flujos y sólo
// se listan para poder pintarlos.
type CatalogoDesenlaceDTO struct {
	Codigo      string `json:"codigo"`
	Etiqueta    string `json:"etiqueta"`
	Registrable bool   `json:"registrable"`
}

// ObtenerCatalogosResponse contiene la respuesta con los catálogos de garantías.
type ObtenerCatalogosResponse struct {
	Body struct {
		Etapas       []string                 `json:"etapas"`
		Ubicaciones  []string                 `json:"ubicaciones"`
		Estados      []string                 `json:"estados"`
		TiposEvento  []string                 `json:"tipos_evento"`
		Transiciones []CatalogosTransicionDTO `json:"transiciones"`
		Rutas        []CatalogoValorDTO       `json:"rutas"`
		Dictamenes   []CatalogoValorDTO       `json:"dictamenes"`
		Desenlaces   []CatalogoDesenlaceDTO   `json:"desenlaces"`
		RolesDecisor []CatalogoValorDTO       `json:"roles_decisor"`
	}
}
