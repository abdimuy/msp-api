package domain

import "testing"

// TestEtiquetasEventoLinea_UnaPorTipo: the map has an entry for every type of
// the catalog and nothing else. The fallback of EtiquetaLinea would hide a
// missing entry on screen, so coverage is checked on the map itself.
func TestEtiquetasEventoLinea_UnaPorTipo(t *testing.T) {
	t.Parallel()
	for _, tipo := range TiposEvento() {
		if _, ok := etiquetasEventoLinea[tipo]; !ok {
			t.Errorf("%s sin etiqueta de línea", tipo)
		}
	}
	if len(etiquetasEventoLinea) != len(TiposEvento()) {
		t.Errorf("etiquetas = %d, catálogo = %d", len(etiquetasEventoLinea), len(TiposEvento()))
	}
}
