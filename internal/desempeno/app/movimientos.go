//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
)

// alcanceUltimoMovimiento dice hasta qué etapa llega una consulta (E-INF-020,
// E-INF-023, contrato §8 del 2026-10-18). Las etapas son ventanas
// [ahora − d, ahora] que se leen de la más corta a la más larga hasta
// encontrar el último movimiento de cada usuario: casi todo usuario activo
// sale en la primera.
type alcanceUltimoMovimiento int

const (
	// alcanceSieteDias es el del tablero: etapas de 1 y 7 días. La de 92 días
	// costaba 9.3 s dentro del tablero y devolvía 0 filas en E1 (MEDIDO, dev,
	// 2026-10-18, E-INF-023). null = sin movimiento en 7 días.
	alcanceSieteDias alcanceUltimoMovimiento = iota + 1
	// alcanceNoventaYDosDias es el de la ficha y el lote: etapas de 1, 7 y 92
	// días (RangoMaximo). null = sin movimiento en 92 días (D19).
	alcanceNoventaYDosDias
)

// etapas devuelve las ventanas del alcance, de la más corta a la más larga.
func (a alcanceUltimoMovimiento) etapas() []time.Duration {
	if a == alcanceNoventaYDosDias {
		return []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, RangoMaximo}
	}
	return []time.Duration{24 * time.Hour, 7 * 24 * time.Hour}
}

// maxUsuariosPorLectura acota las listas IN de registradores de una lectura.
const maxUsuariosPorLectura = 200

// ultimoDe toma la última de las actividades propias ya ordenadas por hora
// (sólo v2.2). Es el atajo de D19: si la ventana leída ya trae una, no hace
// falta otra lectura.
func ultimoDe(c Contrato, propias []domain.Actividad) *UltimoMovimiento {
	if c != Contrato22 || len(propias) == 0 {
		return nil
	}
	u := propias[len(propias)-1]
	return &UltimoMovimiento{ID: u.ID, Tipo: u.Tipo, Hora: u.Hora}
}

// llenarUltimoMovimiento (D19, E-INF-020, E-INF-023): la actividad más
// reciente que registró cada usuario configurado dentro del alcance (7 días
// en el tablero, 92 en la ficha y el lote). A quien ya la trae de su ventana
// no se le consulta. Para el
// resto (vencidos y quien no hizo nada en su periodo) se lee la MISMA consulta
// que usa Actividad (ActividadesZonas, con el filtro previo por registradores
// que sólo descarta lo que no puede ser suyo) sobre ventanas crecientes
// [ahora − d, ahora] (alcance.etapas()), una lectura por etapa para
// todas las zonas que aún faltan, y se toma el primer item que se le atribuye
// (Completar + RegistradaPor) con el orden de Actividad.
//
// Detenerse en la primera ventana con una propia da lo mismo que leer 92 días:
// todas terminan en `ahora` y filtran por la misma columna que da la hora, así
// que la ventana corta contiene todas las actividades más recientes que su
// inicio, incluida la de hora mayor y sus empates. Con semanaLeida (tablero
// y ficha), una etapa que cae dentro de la semana ya leída del usuario
// ([InicioSemana, ahora], sin nada propio) se salta: no puede traer nada
// nuevo. El lote no leyó ninguna semana y pasa false.
func (s *Service) llenarUltimoMovimiento(
	ctx context.Context, filas []FilaTablero, ix domain.IndiceUsuarios, ahora time.Time,
	alcance alcanceUltimoMovimiento, semanaLeida bool,
) error {
	var faltan []int
	for i := range filas {
		if filas[i].Configurado && filas[i].UltimoMovimiento == nil {
			faltan = append(faltan, i)
		}
	}
	for _, d := range alcance.etapas() {
		desde := ahora.Add(-d)
		var leer, siguen []int
		for _, i := range faltan {
			if semanaLeida && semanaYaLeidaCubre(filas[i], desde) {
				siguen = append(siguen, i)
				continue
			}
			leer = append(leer, i)
		}
		for len(leer) > 0 {
			n := min(len(leer), maxUsuariosPorLectura)
			if err := s.ultimoEnVentana(ctx, filas, leer[:n], ix, desde, ahora); err != nil {
				return err
			}
			for _, i := range leer[:n] {
				if filas[i].UltimoMovimiento == nil {
					siguen = append(siguen, i)
				}
			}
			leer = leer[n:]
		}
		faltan = siguen
	}
	return nil
}

// semanaYaLeidaCubre: la fila no vencida ya leyó [InicioSemana, ahora] sin
// encontrar nada propio, así que una ventana [desde, ahora] con desde ≥
// InicioSemana no puede traer nada nuevo.
func semanaYaLeidaCubre(f FilaTablero, desde time.Time) bool {
	ini := f.Usuario.InicioSemana
	return !f.SemanaVencida && ini != nil && !desde.Before(*ini)
}

// ultimoEnVentana lee [desde, hasta] de las zonas de idx en UNA lectura por
// lote y asigna a cada fila su primera actividad atribuida, si la hay.
func (s *Service) ultimoEnVentana(
	ctx context.Context, filas []FilaTablero, idx []int, ix domain.IndiceUsuarios, desde, hasta time.Time,
) error {
	zonaIdx := map[int]int{}
	var (
		consultas []outbound.ConsultaActividades
		reg       outbound.Registradores
	)
	for _, i := range idx {
		u := filas[i].Usuario
		if _, ok := zonaIdx[u.ZonaID]; !ok { // Configurado implica zona > 0 (Configuracion)
			zonaIdx[u.ZonaID] = len(consultas)
			consultas = append(consultas, outbound.ConsultaActividades{ZonaID: u.ZonaID, Desde: desde, Hasta: hasta})
		}
		reg.UIDs = append(reg.UIDs, u.UID)
		if u.CobradorID > 0 {
			reg.CobradorIDs = append(reg.CobradorIDs, u.CobradorID)
		}
	}
	acts, err := s.actividadesRegistradas(ctx, ix, consultas, reg)
	if err != nil {
		return err
	}
	for _, i := range idx {
		propias := registradasPor(acts[zonaIdx[filas[i].Usuario.ZonaID]], filas[i].Usuario)
		domain.OrdenarActividades(propias)
		filas[i].UltimoMovimiento = ultimoDe(Contrato22, propias)
	}
	return nil
}
