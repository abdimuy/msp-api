package domain

import "slices"

// Etapa represents the stage of a warranty item (the article's lifecycle step).
type Etapa string

// All 19 stages from the design, grouped by phase for readability.
const (
	// Common trunk.
	EtapaRegistrado           Etapa = "registrado"
	EtapaPendienteRecoleccion Etapa = "pendiente_recoleccion"
	EtapaRecolectado          Etapa = "recolectado"
	EtapaEnRevision           Etapa = "en_revision"

	// Supplier route.
	EtapaOrdenGenerada          Etapa = "orden_generada"
	EtapaEnviadoProveedor       Etapa = "enviado_proveedor"
	EtapaDictamenRecibido       Etapa = "dictamen_recibido"
	EtapaReparadoProveedor      Etapa = "reparado_proveedor"
	EtapaEsperaRespuestaCliente Etapa = "espera_respuesta_cliente"

	// Workshop route.
	EtapaEnTaller       Etapa = "en_taller"
	EtapaReparadoTaller Etapa = "reparado_taller"

	// Convergence.
	EtapaCambioAutorizado      Etapa = "cambio_autorizado"
	EtapaListoEntrega          Etapa = "listo_entrega"
	EtapaEntregado             Etapa = "entregado"
	EtapaReingresadoInventario Etapa = "reingresado_inventario"

	// Parallel flow (standby and terminal outcomes).
	EtapaStandby     Etapa = "standby"
	EtapaSegundaMano Etapa = "segunda_mano"
	EtapaDesarmado   Etapa = "desarmado"
	EtapaMerma       Etapa = "merma"
)

// etapasOrdenadas lists every stage once, in the lifecycle order the design
// presents (the declaration order above). It is the stable order the screen
// catalog and SiguientesPorAvanzar hand out; kept next to the constants so
// adding a stage forces this list to be updated too (R11).
var etapasOrdenadas = []Etapa{
	EtapaRegistrado, EtapaPendienteRecoleccion, EtapaRecolectado, EtapaEnRevision,
	EtapaOrdenGenerada, EtapaEnviadoProveedor, EtapaDictamenRecibido,
	EtapaReparadoProveedor, EtapaEsperaRespuestaCliente,
	EtapaEnTaller, EtapaReparadoTaller,
	EtapaCambioAutorizado, EtapaListoEntrega, EtapaEntregado,
	EtapaReingresadoInventario,
	EtapaStandby, EtapaSegundaMano, EtapaDesarmado, EtapaMerma,
}

// Etapas returns every article stage in a stable order, as a fresh slice the
// caller may keep or reorder. It exposes the catalog without handing out the
// internal slice, so the frontend does not reimplement the machine (R11).
func Etapas() []Etapa { return slices.Clone(etapasOrdenadas) }

// ParseEtapa validates and returns an Etapa.
// Returns ErrEtapaInvalida if s is not one of the 19 recognized stages.
func ParseEtapa(s string) (Etapa, error) {
	e := Etapa(s)
	if !e.IsValid() {
		return "", ErrEtapaInvalida
	}
	return e, nil
}

// IsValid reports whether e is a known Etapa value: exactly the values of
// etapasOrdenadas, so the catalog and the validation cannot drift apart.
func (e Etapa) IsValid() bool {
	return slices.Contains(etapasOrdenadas, e)
}

// etiquetasEtapa holds the Spanish label of every Etapa. A value of the
// catalog list missing here fails the catalog tests.
var etiquetasEtapa = map[Etapa]string{
	EtapaRegistrado:             "Registrado",
	EtapaPendienteRecoleccion:   "Pendiente de recolección",
	EtapaRecolectado:            "Recolectado",
	EtapaEnRevision:             "En revisión",
	EtapaOrdenGenerada:          "Orden a proveedor generada",
	EtapaEnviadoProveedor:       "Enviado a proveedor",
	EtapaDictamenRecibido:       "Dictamen recibido",
	EtapaReparadoProveedor:      "Reparado por proveedor",
	EtapaEsperaRespuestaCliente: "Esperando respuesta del cliente",
	EtapaEnTaller:               "En taller",
	EtapaReparadoTaller:         "Reparado en taller",
	EtapaCambioAutorizado:       "Cambio autorizado",
	EtapaListoEntrega:           "Listo para entrega",
	EtapaEntregado:              "Entregado",
	EtapaReingresadoInventario:  "Reingresado a inventario",
	EtapaStandby:                "En espera de destino",
	EtapaSegundaMano:            "Segunda mano",
	EtapaDesarmado:              "Desarmado",
	EtapaMerma:                  "Merma",
}

// Etiqueta returns the Spanish label the screens show for e. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (e Etapa) Etiqueta() string {
	if etiqueta, ok := etiquetasEtapa[e]; ok {
		return etiqueta
	}
	return string(e)
}

// String returns the string representation of e.
func (e Etapa) String() string { return string(e) }

// EsTerminal reports whether e is a terminal stage (entregado, reingresado_inventario,
// segunda_mano, desarmado, merma). Standby is NOT terminal.
func (e Etapa) EsTerminal() bool {
	switch e {
	case EtapaEntregado, EtapaReingresadoInventario,
		EtapaSegundaMano, EtapaDesarmado, EtapaMerma:
		return true
	case EtapaRegistrado, EtapaPendienteRecoleccion, EtapaRecolectado,
		EtapaEnRevision, EtapaOrdenGenerada, EtapaEnviadoProveedor,
		EtapaDictamenRecibido, EtapaReparadoProveedor,
		EtapaEsperaRespuestaCliente, EtapaEnTaller, EtapaReparadoTaller,
		EtapaCambioAutorizado, EtapaListoEntrega, EtapaStandby:
		return false
	}
	// This should never be reached because IsValid() ensures only known values.
	return false
}
