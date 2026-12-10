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
//
// Etapas, Ubicaciones, Estados y TiposEvento son listas de códigos que la app
// y el escritorio ya consumen así; no cambian de forma. Sus etiquetas viajan
// en las listas paralelas *_detalle, con el mismo orden y la misma forma
// {codigo, etiqueta} que rutas o dictamenes. Las listas que no existían antes
// (origenes, estados_cuenta, roles_articulo, auditorias_gps, tipos_imagen)
// nacen ya con esa forma. Así todo código que aparece en el detalle o en la
// bandeja tiene su etiqueta en este catálogo.
type ObtenerCatalogosResponse struct {
	Body struct {
		Etapas             []string                 `json:"etapas"`
		Ubicaciones        []string                 `json:"ubicaciones"`
		Estados            []string                 `json:"estados"`
		TiposEvento        []string                 `json:"tipos_evento"`
		Transiciones       []CatalogosTransicionDTO `json:"transiciones"`
		Rutas              []CatalogoValorDTO       `json:"rutas"`
		Dictamenes         []CatalogoValorDTO       `json:"dictamenes"`
		Desenlaces         []CatalogoDesenlaceDTO   `json:"desenlaces"`
		RolesDecisor       []CatalogoValorDTO       `json:"roles_decisor"`
		EtapasDetalle      []CatalogoValorDTO       `json:"etapas_detalle"`
		UbicacionesDetalle []CatalogoValorDTO       `json:"ubicaciones_detalle"`
		EstadosDetalle     []CatalogoValorDTO       `json:"estados_detalle"`
		TiposEventoDetalle []CatalogoValorDTO       `json:"tipos_evento_detalle"`
		Origenes           []CatalogoValorDTO       `json:"origenes"`
		EstadosCuenta      []CatalogoValorDTO       `json:"estados_cuenta"`
		RolesArticulo      []CatalogoValorDTO       `json:"roles_articulo"`
		AuditoriasGPS      []CatalogoValorDTO       `json:"auditorias_gps"`
		TiposImagen        []CatalogoValorDTO       `json:"tipos_imagen"`
		MotivosNoEntrega   []CatalogoValorDTO       `json:"motivos_no_entrega" doc:"Motivos de la pantalla No se pudo entregar"`
	}
}
