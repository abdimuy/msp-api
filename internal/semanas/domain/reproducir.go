package domain

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"
)

// ReproducirBitacora reconstruye el calendario de un usuario a partir de sus
// eventos de la bitácora, empezando de un calendario vacío (I11): repite los
// eventos aplicados en orden de SECUENCIA, tomando de DATOS las semanas como
// quedaron. Sirve a la prueba de propiedades y al detector nocturno. Devuelve
// error si la secuencia tiene huecos (I9) o un DATOS no se puede leer.
func ReproducirBitacora(uid string, eventos []*EventoDeSemana) (*CalendarioDeSemanas, error) {
	if err := validarUID(uid); err != nil {
		return nil, err
	}
	orden := append([]*EventoDeSemana(nil), eventos...)
	sort.Slice(orden, func(i, j int) bool { return orden[i].secuencia < orden[j].secuencia })
	c := &CalendarioDeSemanas{uid: uid, estadoUsuario: UsuarioActivo}
	porID := map[uuid.UUID]*Semana{}
	for i, e := range orden {
		if e.secuencia != i+1 || e.uid != uid {
			return nil, invariante("I9", "la secuencia de la bitácora no es 1..N sin huecos")
		}
		c.ultimaSecuencia = e.secuencia
		c.updatedAt = e.recibidoEn
		if c.createdAt.IsZero() {
			c.createdAt = e.recibidoEn
		}
		if e.resultado != ResultadoAplicado {
			continue
		}
		var d datosJSON
		if err := json.Unmarshal([]byte(e.datos), &d); err != nil {
			return nil, ErrEventInvalid.WithError(err)
		}
		for _, snap := range d.SemanasDespues {
			s, err := semanaDeSnapshot(snap)
			if err != nil {
				return nil, err
			}
			porID[s.id] = s
		}
		c.version++
	}
	for _, s := range porID {
		c.semanas = append(c.semanas, s)
		if s.estado == EstadoAbierta {
			id := s.id
			c.semanaVigenteID = &id
		}
	}
	c.ordenar()
	return c, nil
}

func semanaDeSnapshot(n instantanea) (*Semana, error) {
	id, err := uuid.Parse(n.ID)
	if err != nil {
		return nil, ErrEventInvalid.WithError(err)
	}
	creador, err := uuid.Parse(n.EventoCreadorID)
	if err != nil {
		return nil, ErrEventInvalid.WithError(err)
	}
	t := func(s string) time.Time {
		v, perr := time.Parse(time.RFC3339Nano, s)
		if perr != nil {
			err = perr
		}
		return v.UTC()
	}
	tp := func(s *string) *time.Time {
		if s == nil {
			return nil
		}
		v := t(*s)
		return &v
	}
	s := &Semana{
		id: id, uid: n.UID, inicio: t(n.Inicio), fin: tp(n.Fin), estado: n.Estado,
		motivoFin: MotivoFin(n.MotivoFin), inicioOriginal: t(n.InicioOriginal), inicioCliente: tp(n.InicioCliente),
		origen: n.Origen, precision: Precision(n.Precision), eventoCreadorID: creador, creadaPor: n.CreadaPor,
		anuladaEn: tp(n.AnuladaEn), anuladaPor: n.AnuladaPor, motivoAnulacion: n.MotivoAnulacion,
		revision: Revision(n.Revision), createdAt: t(n.CreatedAt), updatedAt: t(n.UpdatedAt),
	}
	if err != nil {
		return nil, ErrEventInvalid.WithError(err)
	}
	return s, nil
}

// MismoEstado indica si dos calendarios tienen las mismas semanas, versión,
// secuencia y puntero vigente (lo que I11 exige que coincida).
func MismoEstado(a, b *CalendarioDeSemanas) bool {
	if a.uid != b.uid || a.version != b.version || a.ultimaSecuencia != b.ultimaSecuencia ||
		len(a.semanas) != len(b.semanas) || (a.semanaVigenteID == nil) != (b.semanaVigenteID == nil) {
		return false
	}
	if a.semanaVigenteID != nil && *a.semanaVigenteID != *b.semanaVigenteID {
		return false
	}
	for i := range a.semanas {
		if !igualSnapshot(snapshotDe(a.semanas[i]), snapshotDe(b.semanas[i])) {
			return false
		}
	}
	return true
}

func igualSnapshot(a, b instantanea) bool {
	return mustJSON(a) == mustJSON(b)
}
