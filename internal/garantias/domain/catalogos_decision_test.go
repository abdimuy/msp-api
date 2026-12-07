package domain_test

import (
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// revisarLista exige que cada valor de una lista del catálogo sea válido para
// su Parse, no se repita y tenga una etiqueta propia (no vacía y distinta del
// código, que es lo que Etiqueta devuelve para un valor desconocido).
func revisarLista[T interface {
	~string
	Etiqueta() string
}](t *testing.T, nombre string, valores []T, parse func(string) (T, error), quiero int) {
	t.Helper()

	if len(valores) != quiero {
		t.Fatalf("%s: %d valores, want %d: %v", nombre, len(valores), quiero, valores)
	}

	vistos := map[T]bool{}
	for _, v := range valores {
		if vistos[v] {
			t.Errorf("%s: %q repetido", nombre, v)
		}
		vistos[v] = true

		if _, err := parse(string(v)); err != nil {
			t.Errorf("%s: Parse(%q) = %v, want nil", nombre, v, err)
		}
		if e := v.Etiqueta(); e == "" || e == string(v) {
			t.Errorf("%s: Etiqueta(%q) = %q, want una etiqueta propia", nombre, v, e)
		}
	}
}

func TestCatalogosDeDecision_ListasCompletasYValidas(t *testing.T) {
	t.Parallel()

	revisarLista(t, "rutas", domain.RutasReparacion(), domain.ParseRutaReparacion, 2)
	revisarLista(t, "dictamenes", domain.Dictamenes(), domain.ParseDictamen, 3)
	revisarLista(t, "desenlaces", domain.Desenlaces(), domain.ParseDesenlace, 6)
	revisarLista(t, "roles_decisor", domain.RolesDecisor(), domain.ParseRolDecisor, 3)
}

// TestCatalogosDeDecision_DevuelveCopia: el catálogo no entrega la lista
// interna; si la entregara, quien la reordene cambiaría lo que IsValid acepta.
func TestCatalogosDeDecision_DevuelveCopia(t *testing.T) {
	t.Parallel()

	rutas := domain.RutasReparacion()
	rutas[0] = "otra"
	if !domain.RutaReparacionProveedor.IsValid() {
		t.Fatal("modificar la copia invalidó proveedor")
	}

	roles := domain.RolesDecisor()
	roles[0] = "otro"
	if !domain.RolDecisorOficina.IsValid() {
		t.Fatal("modificar la copia invalidó oficina")
	}

	dictamenes := domain.Dictamenes()
	dictamenes[0] = "otro"
	if !domain.DictamenAceptada.IsValid() {
		t.Fatal("modificar la copia invalidó aceptada")
	}

	desenlaces := domain.Desenlaces()
	desenlaces[0] = "otro"
	if !domain.DesenlaceReparado.IsValid() {
		t.Fatal("modificar la copia invalidó reparado")
	}
}

// TestCatalogosDeDecision_RegistrableDesdeStandby fija qué desenlaces acepta
// RegistrarDesenlace. Reparado, reemplazado y devuelto llegan por otros flujos.
func TestCatalogosDeDecision_RegistrableDesdeStandby(t *testing.T) {
	t.Parallel()

	quiero := map[domain.Desenlace]bool{
		domain.DesenlaceReparado:    false,
		domain.DesenlaceReemplazado: false,
		domain.DesenlaceDevuelto:    false,
		domain.DesenlaceSegundaMano: true,
		domain.DesenlaceDesarmado:   true,
		domain.DesenlaceMerma:       true,
	}
	for _, d := range domain.Desenlaces() {
		if got := d.EsRegistrableDesdeStandby(); got != quiero[d] {
			t.Errorf("%s.EsRegistrableDesdeStandby() = %v, want %v", d, got, quiero[d])
		}
	}
	if domain.Desenlace("no_existe").EsRegistrableDesdeStandby() {
		t.Error("un desenlace desconocido no puede ser registrable")
	}
	if got := domain.Desenlace("no_existe").Etiqueta(); got != "no_existe" {
		t.Errorf("Etiqueta de un desconocido = %q, want su código", got)
	}
}
