//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import (
	"math"
	"time"

	"golang.org/x/text/unicode/norm"
)

// Reenvío del mismo id (spec §5.2.3, cierra H6; E-VIS-035). La promesa y la
// cita son dos bloques independientes y cada uno se compara ENTERO:
//
//	en el servidor   en la petición   resultado
//	nulo             presente         rellenar ese bloque
//	igual            el mismo         nada
//	presente         ausente          nada (I10: la ausencia nunca borra)
//	presente         distinto         422 visita_compromiso_distinto
//
// Los campos base distintos solo se reportan (fase A, DA-12): una
// normalización distinta entre teléfono y servidor no debe poder bloquear a
// nadie antes de conocer su frecuencia (métrica visitas.reenvio.base_distinta).

// toleranciaCoordenada es la tolerancia de lat/lng en la comparación de base
// (spec §5.2.3): por debajo de 1e-7 grados (~1 cm) es ruido de representación.
const toleranciaCoordenada = 1e-7

// DecisionReenvio es lo que el servicio hace con un reenvío del mismo id.
type DecisionReenvio struct {
	RellenarPromesa bool
	RellenarCita    bool
	// Distinto: algún bloque presente en los dos lados y distinto → 422
	// visita_compromiso_distinto. Cuando es true no se rellena NADA (los dos
	// Rellenar quedan en false): el 422 deja la petición entera en la bandeja
	// y la oficina decide; rellenar a medias escribiría media petición.
	Distinto bool
	// BaseDistinta: nombres (snake_case de columna) de los campos base que
	// difieren, en orden fijo. Fase A: solo métrica, no bloquea.
	BaseDistinta []string
}

// CompararReenvio decide la tabla 5.2.3 para la fila existente y la petición
// entrante con el mismo id. Función pura.
func CompararReenvio(existente, entrante *Visita) DecisionReenvio {
	var d DecisionReenvio
	if existente == nil || entrante == nil {
		return d
	}
	promesaDistinta := existente.promesa != nil && entrante.promesa != nil && !existente.promesa.Igual(entrante.promesa)
	citaDistinta := existente.cita != nil && entrante.cita != nil && !existente.cita.Igual(entrante.cita)
	if promesaDistinta || citaDistinta {
		d.Distinto = true
	} else {
		d.RellenarPromesa = existente.promesa == nil && entrante.promesa != nil
		d.RellenarCita = existente.cita == nil && entrante.cita != nil
	}
	d.BaseDistinta = baseDistinta(existente, entrante)
	return d
}

func baseDistinta(a, b *Visita) []string {
	var out []string
	marcar := func(distinto bool, campo string) {
		if distinto {
			out = append(out, campo)
		}
	}
	marcar(a.clienteID != b.clienteID, "cliente_id")
	marcar(a.cobradorID != b.cobradorID, "cobrador_id")
	marcar(!alSegundo(a.fecha).Equal(alSegundo(b.fecha)), "fecha")
	marcar(a.tipoVisita != b.tipoVisita, "tipo_visita")
	marcar(impteOCero(a.impteDoctoCCID) != impteOCero(b.impteDoctoCCID), "impte_docto_cc_id")
	marcar(a.zonaClienteID != b.zonaClienteID, "zona_cliente_id")
	marcar(a.formaCobroID != b.formaCobroID, "forma_cobro_id")
	marcar(norm.NFC.String(a.nota) != norm.NFC.String(b.nota), "nota")
	marcar(math.Abs(a.lat-b.lat) > toleranciaCoordenada, "lat")
	marcar(math.Abs(a.lng-b.lng) > toleranciaCoordenada, "lng")
	return out
}

func alSegundo(t time.Time) time.Time { return t.UTC().Truncate(time.Second) }

// impteOCero: en MSP_VISITAS un IMPTE_DOCTO_CC_ID nulo y uno en 0 significan
// lo mismo ("la visita no produjo pago").
func impteOCero(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
