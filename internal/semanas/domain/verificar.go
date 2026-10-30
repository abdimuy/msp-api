package domain

import (
	"fmt"

	"github.com/google/uuid"
)

// Verificar comprueba las invariantes estructurales del calendario (§2):
// I1 no se enciman, I2 sin huecos salvo baja, I3 (se sigue de I1 e I6 con
// rangos semiabiertos), I4 una sola abierta y es la última, I5 FIN nulo si y
// sólo si abierta, I6 INICIO estrictamente crecientes, I15 lo aproximado sólo
// llena el pasado, I18 baja sin semana abierta, I19 cota de 2020 y I20 el
// calendario es por usuario. I9 e I10 necesitan la bitácora: VerificarBitacora.
// I14 compara dos estados: VerificarInmutables.
func Verificar(c *CalendarioDeSemanas) error {
	if err := verificarCampos(c); err != nil {
		return err
	}
	validas := c.validas()
	if err := verificarPares(validas); err != nil {
		return err
	}
	if err := verificarAbierta(c, validas); err != nil {
		return err
	}
	return verificarAproximadas(validas)
}

func verificarCampos(c *CalendarioDeSemanas) error {
	if !c.estadoUsuario.Valid() || c.version < 0 || c.ultimaSecuencia < 0 {
		return ErrWeekInvalid.WithField("detail", "calendario con estado, versión o secuencia inválidos")
	}
	for _, s := range c.semanas {
		if err := verificarCamposSemana(c, s); err != nil {
			return err
		}
	}
	return nil
}

func verificarCamposSemana(c *CalendarioDeSemanas, s *Semana) error {
	if s.uid != c.uid { // I20
		return invariante("I20", fmt.Sprintf("la semana %s es de %q, no de %q", s.id, s.uid, c.uid))
	}
	if !s.estado.Valid() || !s.motivoFin.Valid() || !s.origen.Valid() ||
		!s.precision.Valid() || !s.revision.Valid() || s.id == uuid.Nil || s.eventoCreadorID == uuid.Nil {
		return ErrWeekInvalid.WithField("week_id", s.id.String())
	}
	if s.fin != nil && !s.fin.After(s.inicio) {
		return invariante("I5", fmt.Sprintf("la semana %s termina antes o al empezar", s.id))
	}
	if err := verificarFinPorEstado(s); err != nil {
		return err
	}
	if s.EsValida() && s.inicio.Before(InicioMinimo) { // I19
		return invariante("I19", fmt.Sprintf("la semana %s empieza antes de 2020", s.id))
	}
	return nil
}

func verificarFinPorEstado(s *Semana) error {
	switch s.estado {
	case EstadoAbierta:
		if s.fin != nil { // I5
			return invariante("I5", fmt.Sprintf("la semana abierta %s tiene FIN", s.id))
		}
	case EstadoCerrada:
		if s.fin == nil { // I5
			return invariante("I5", fmt.Sprintf("la semana cerrada %s no tiene FIN", s.id))
		}
	case EstadoAnulada:
		if s.anuladaEn == nil {
			return ErrWeekInvalid.WithField("week_id", s.id.String())
		}
	}
	return nil
}

func verificarPares(validas []*Semana) error {
	for i := 0; i+1 < len(validas); i++ {
		a, b := validas[i], validas[i+1]
		if !a.inicio.Before(b.inicio) { // I6
			return invariante("I6", fmt.Sprintf("los inicios de %s y %s no crecen estrictamente", a.id, b.id))
		}
		if a.fin == nil { // sólo la última puede ser abierta (I4)
			return invariante("I4", fmt.Sprintf("la semana abierta %s no es la última", a.id))
		}
		if a.fin.After(b.inicio) { // I1
			return invariante("I1", fmt.Sprintf("la semana %s se encima con %s", a.id, b.id))
		}
		if !a.fin.Equal(b.inicio) && a.motivoFin != MotivoFinBaja { // I2
			return invariante("I2", fmt.Sprintf("hay un hueco entre %s y %s sin baja declarada", a.id, b.id))
		}
		if a.motivoFin == "" {
			return ErrWeekInvalid.WithField("week_id", a.id.String())
		}
	}
	return nil
}

func verificarAbierta(c *CalendarioDeSemanas, validas []*Semana) error {
	abiertas := 0
	var abierta *Semana
	for _, s := range c.semanas {
		if s.estado == EstadoAbierta {
			abiertas++
			abierta = s
		}
	}
	if abiertas > 1 { // I4
		return invariante("I4", "hay más de una semana abierta")
	}
	if abierta != nil {
		if validas[len(validas)-1] != abierta { // I4
			return invariante("I4", "la semana abierta no es la última válida")
		}
		if c.estadoUsuario != UsuarioActivo { // I18
			return invariante("I18", "un usuario en baja no puede tener semana abierta")
		}
		if c.semanaVigenteID == nil || *c.semanaVigenteID != abierta.id {
			return invariante("I4", "SEMANA_VIGENTE_ID no apunta a la semana abierta")
		}
		return nil
	}
	if c.semanaVigenteID != nil { // I4
		return invariante("I4", "SEMANA_VIGENTE_ID apunta a algo pero no hay semana abierta")
	}
	if n := len(validas); n > 0 {
		ultima := validas[n-1]
		if ultima.motivoFin != MotivoFinBaja { // la última cerrada sin baja no tiene siguiente
			return invariante("I4", "la última semana válida está cerrada sin baja y sin siguiente")
		}
	}
	return nil
}

func verificarAproximadas(validas []*Semana) error {
	vistaExacta := false
	for _, s := range validas {
		switch s.precision {
		case PrecisionExacta:
			vistaExacta = true
		case PrecisionAproximada:
			if vistaExacta { // I15
				return invariante("I15", fmt.Sprintf("la semana aproximada %s está después de una exacta", s.id))
			}
		}
	}
	return nil
}

// VerificarInmutables comprueba I14: de las semanas que existían antes, ni
// INICIO_ORIGINAL, ni ORIGEN, ni EVENTO_CREADOR_ID, ni CREADA_POR cambian, y
// ninguna desaparece.
func VerificarInmutables(antes, despues *CalendarioDeSemanas) error {
	porID := make(map[uuid.UUID]*Semana, len(despues.semanas))
	for _, s := range despues.semanas {
		porID[s.id] = s
	}
	for _, a := range antes.semanas {
		d, ok := porID[a.id]
		if !ok {
			return invariante("I14", fmt.Sprintf("la semana %s desapareció", a.id))
		}
		if !a.inicioOriginal.Equal(d.inicioOriginal) || a.origen != d.origen ||
			a.eventoCreadorID != d.eventoCreadorID || a.creadaPor != d.creadaPor {
			return invariante("I14", fmt.Sprintf("la semana %s cambió un campo que no cambia", a.id))
		}
	}
	return nil
}

// VerificarBitacora comprueba Verificar más I9 (SECUENCIA va de 1 a
// ULTIMA_SECUENCIA sin huecos ni repetidos) e I10 (VERSION es el número de
// eventos aplicados y cada semana tiene exactamente un evento creador aplicado).
func VerificarBitacora(c *CalendarioDeSemanas, eventos []*EventoDeSemana) error {
	if err := Verificar(c); err != nil {
		return err
	}
	vistas := make(map[int]bool, len(eventos))
	aplicados := 0
	creadores := make(map[uuid.UUID]int)
	for _, e := range eventos {
		if e.uid != c.uid || e.secuencia < 1 || e.secuencia > c.ultimaSecuencia || vistas[e.secuencia] {
			return invariante("I9", fmt.Sprintf("el evento %s tiene una secuencia fuera de lugar", e.id))
		}
		vistas[e.secuencia] = true
		if e.resultado == ResultadoAplicado {
			aplicados++
			creadores[e.id]++
		}
	}
	if len(vistas) != c.ultimaSecuencia { // I9
		return invariante("I9", "la bitácora tiene huecos en la secuencia")
	}
	if aplicados != c.version { // I10
		return invariante("I10", fmt.Sprintf("la versión %d no es el número de eventos aplicados %d", c.version, aplicados))
	}
	for _, s := range c.semanas {
		if creadores[s.eventoCreadorID] != 1 { // I10
			return invariante("I10", fmt.Sprintf("la semana %s no tiene exactamente un evento creador aplicado", s.id))
		}
	}
	return nil
}
