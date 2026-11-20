package domain

// Vocabulario cerrado del historial de semanas (diseno-historial-semanas.md
// §1.2). Los valores son los códigos ASCII que se guardan en las columnas
// VARCHAR de MSP_SEMANAS_*; los CHECK de la migración 000072 sólo los repiten
// como defensa, la regla canónica es Valid() de cada tipo.

// Estado es el estado de una semana (§1.3).
type Estado string

// Estados de una semana.
const (
	EstadoAbierta Estado = "abierta"
	EstadoCerrada Estado = "cerrada"
	EstadoAnulada Estado = "anulada"
)

// Valid indica si el valor pertenece al catálogo.
func (e Estado) Valid() bool {
	switch e {
	case EstadoAbierta, EstadoCerrada, EstadoAnulada:
		return true
	}
	return false
}

// MotivoFin explica por qué una semana está cerrada. Vacío si está abierta o
// anulada.
type MotivoFin string

// Motivos de fin.
const (
	MotivoFinSiguiente MotivoFin = "siguiente"
	MotivoFinBaja      MotivoFin = "baja"
)

// Valid indica si el valor pertenece al catálogo (el vacío es válido).
func (m MotivoFin) Valid() bool {
	switch m {
	case "", MotivoFinSiguiente, MotivoFinBaja:
		return true
	}
	return false
}

// Origen dice quién creó la semana. "externo" es una escritura directa a
// Firestore incorporada por el vigilante: no pasó las reglas del teléfono.
type Origen string

// Orígenes de una semana.
const (
	OrigenTelefono     Origen = "telefono"
	OrigenOficina      Origen = "oficina"
	OrigenAlta         Origen = "alta"
	OrigenMigracion    Origen = "migracion"
	OrigenReconstruida Origen = "reconstruida"
	OrigenExterno      Origen = "externo"
)

// Valid indica si el valor pertenece al catálogo.
func (o Origen) Valid() bool {
	switch o {
	case OrigenTelefono, OrigenOficina, OrigenAlta, OrigenMigracion, OrigenReconstruida, OrigenExterno:
		return true
	}
	return false
}

// Precision distingue las semanas registradas de las reconstruidas.
type Precision string

// Precisiones de una semana.
const (
	PrecisionExacta     Precision = "exacta"
	PrecisionAproximada Precision = "aproximada"
)

// Valid indica si el valor pertenece al catálogo.
func (p Precision) Valid() bool { return p == PrecisionExacta || p == PrecisionAproximada }

// Revision es la marca para la oficina. Vacía = sin marca.
type Revision string

// Marcas de revisión posibles.
const (
	RevisionNinguna          Revision = ""
	RevisionSinConfirmar     Revision = "sin_confirmar"
	RevisionRelojDesfasado   Revision = "reloj_desfasado"
	RevisionFueraDePolitica  Revision = "fuera_de_politica"
	RevisionLlegadaTardia    Revision = "llegada_tardia"
	RevisionExternoSinReglas Revision = "externo_sin_reglas"
)

// Valid indica si el valor pertenece al catálogo (el vacío es válido).
func (r Revision) Valid() bool {
	switch r {
	case RevisionNinguna, RevisionSinConfirmar, RevisionRelojDesfasado,
		RevisionFueraDePolitica, RevisionLlegadaTardia, RevisionExternoSinReglas:
		return true
	}
	return false
}

// EstadoUsuario es el estado del usuario dueño del calendario.
type EstadoUsuario string

// Estados del usuario.
const (
	UsuarioActivo  EstadoUsuario = "activo"
	UsuarioBaja    EstadoUsuario = "baja"
	UsuarioBorrado EstadoUsuario = "borrado"
)

// Valid indica si el valor pertenece al catálogo.
func (e EstadoUsuario) Valid() bool {
	switch e {
	case UsuarioActivo, UsuarioBaja, UsuarioBorrado:
		return true
	}
	return false
}

// TipoEvento es el tipo de una fila de la bitácora.
type TipoEvento string

// Tipos de evento.
const (
	TipoIniciada           TipoEvento = "iniciada"
	TipoCorregida          TipoEvento = "corregida"
	TipoAnulada            TipoEvento = "anulada"
	TipoRegistradaOficina  TipoEvento = "registrada_oficina"
	TipoCerradaPorBaja     TipoEvento = "cerrada_por_baja"
	TipoReactivado         TipoEvento = "reactivado"
	TipoAlta               TipoEvento = "alta"
	TipoMigrada            TipoEvento = "migrada"
	TipoReconstruida       TipoEvento = "reconstruida"
	TipoExternaIncorporada TipoEvento = "externa_incorporada"
	TipoExternaRechazada   TipoEvento = "externa_rechazada"
	TipoRechazada          TipoEvento = "rechazada"
	TipoEspejoEscrito      TipoEvento = "espejo_escrito"
)

// Valid indica si el valor pertenece al catálogo.
func (t TipoEvento) Valid() bool {
	switch t {
	case TipoIniciada, TipoCorregida, TipoAnulada, TipoRegistradaOficina,
		TipoCerradaPorBaja, TipoReactivado, TipoAlta, TipoMigrada,
		TipoReconstruida, TipoExternaIncorporada, TipoExternaRechazada,
		TipoRechazada, TipoEspejoEscrito:
		return true
	}
	return false
}

// Resultado es el desenlace de un evento.
type Resultado string

// Resultados posibles.
const (
	ResultadoAplicado  Resultado = "aplicado"
	ResultadoRechazado Resultado = "rechazado"
	ResultadoSinCambio Resultado = "sin_cambio"
)

// Valid indica si el valor pertenece al catálogo.
func (r Resultado) Valid() bool {
	switch r {
	case ResultadoAplicado, ResultadoRechazado, ResultadoSinCambio:
		return true
	}
	return false
}

// Canal es la vía por la que llegó el evento.
type Canal string

// Canales posibles.
const (
	CanalTelefono   Canal = "telefono"
	CanalEscritorio Canal = "escritorio"
	CanalSistema    Canal = "sistema"
	CanalFirestore  Canal = "firestore"
)

// Valid indica si el valor pertenece al catálogo.
func (c Canal) Valid() bool {
	switch c {
	case CanalTelefono, CanalEscritorio, CanalSistema, CanalFirestore:
		return true
	}
	return false
}

// Actores especiales de la bitácora.
const (
	// ActorSistema es el actor de lo que hace el servidor por su cuenta.
	ActorSistema = "sistema"
	// ActorDesconocido es el actor de una escritura directa a Firestore.
	ActorDesconocido = "desconocido"
)
