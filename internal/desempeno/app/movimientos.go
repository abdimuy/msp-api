//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
)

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
// reciente que registró cada usuario configurado en los últimos 92 días
// (RangoMaximo). A quien ya la trae de su ventana no se le consulta. Para el
// resto (vencidos y quien no hizo nada en su periodo) se lee, UNA vez por zona
// distinta y en un solo lote, la MISMA consulta que usa Actividad
// (ActividadesZona sobre [ahora − 92 d, ahora]) y de ahí se toma el primer
// item que se le atribuye (Completar + RegistradaPor, como el tablero). La
// igualdad con Actividad es estructural: no hay una segunda implementación de
// la visibilidad, la hora, el id ni la zona.
func (s *Service) llenarUltimoMovimiento(
	ctx context.Context, filas []FilaTablero, ix domain.IndiceUsuarios, ahora time.Time,
) error {
	var faltan []int
	zonaIdx := map[int]int{}
	var consultas []outbound.ConsultaActividades
	desde := ahora.Add(-RangoMaximo)
	for i := range filas {
		if !filas[i].Configurado || filas[i].UltimoMovimiento != nil {
			continue
		}
		faltan = append(faltan, i)
		z := filas[i].Usuario.ZonaID // Configurado implica zona > 0 (Configuracion)
		if _, ok := zonaIdx[z]; !ok {
			zonaIdx[z] = len(consultas)
			consultas = append(consultas, outbound.ConsultaActividades{ZonaID: z, Desde: desde, Hasta: ahora})
		}
	}
	if len(faltan) == 0 {
		return nil
	}
	acts, err := s.actividadesLote(ctx, ix, consultas)
	if err != nil {
		return err
	}
	for _, i := range faltan {
		propias := registradasPor(acts[zonaIdx[filas[i].Usuario.ZonaID]], filas[i].Usuario)
		domain.OrdenarActividades(propias)
		filas[i].UltimoMovimiento = ultimoDe(Contrato22, propias)
	}
	return nil
}
