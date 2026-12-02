package garhttp

// ObtenerCatalogosRequest representa la solicitud de consulta de catálogos.
type ObtenerCatalogosRequest struct{}

// CatalogosTransicionDTO representa una transición del catálogo de garantías.
type CatalogosTransicionDTO struct {
	Origen     string   `json:"origen"`
	Etapa      string   `json:"etapa"`
	Siguientes []string `json:"siguientes"`
}

// ObtenerCatalogosResponse contiene la respuesta con los catálogos de garantías.
type ObtenerCatalogosResponse struct {
	Body struct {
		Etapas       []string                 `json:"etapas"`
		Ubicaciones  []string                 `json:"ubicaciones"`
		Estados      []string                 `json:"estados"`
		TiposEvento  []string                 `json:"tipos_evento"`
		Transiciones []CatalogosTransicionDTO `json:"transiciones"`
	}
}
