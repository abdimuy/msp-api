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
// (RangoMaximo). A quien ya la trae de su ventana no se le consulta; para el
// resto (vencidos y quien no hizo nada en su periodo) hay UNA llamada al
// repositorio por tablero (no una sola sentencia: ver desempenofb), con la misma atribución del tablero (IndiceUsuarios.Completar +
// RegistradaPor).
func (s *Service) llenarUltimoMovimiento(
	ctx context.Context, filas []FilaTablero, ix domain.IndiceUsuarios, ahora time.Time,
) error {
	var faltan []int
	for i := range filas {
		if filas[i].Configurado && filas[i].UltimoMovimiento == nil {
			faltan = append(faltan, i)
		}
	}
	if len(faltan) == 0 {
		return nil
	}
	repo, ok := s.actividades.(outbound.MovimientosRepo)
	if !ok {
		return domain.ErrLoteIncompleto
	}
	c := outbound.ConsultaMovimientos{Desde: ahora.Add(-RangoMaximo), Hasta: ahora}
	for _, i := range faltan {
		u := filas[i].Usuario
		// Configurado implica zona > 0 (Configuracion), como exige Actividad.
		c.Usuarios = append(c.Usuarios, outbound.UsuarioMovimientos{UID: u.UID, CobradorID: u.CobradorID, ZonaID: u.ZonaID})
	}
	acts, err := repo.MovimientosRecientes(ctx, c)
	if err != nil {
		return err
	}
	for i := range acts {
		acts[i] = ix.Completar(acts[i])
	}
	// Misma regla de orden que Actividad (hora desc, empate por id desc).
	domain.OrdenarActividades(acts)
	for l, r := 0, len(acts)-1; l < r; l, r = l+1, r-1 {
		acts[l], acts[r] = acts[r], acts[l]
	}
	for _, i := range faltan {
		for _, a := range acts { // de más reciente a más antigua
			if domain.RegistradaPor(a, filas[i].Usuario) {
				filas[i].UltimoMovimiento = &UltimoMovimiento{ID: a.ID, Tipo: a.Tipo, Hora: a.Hora}
				break
			}
		}
	}
	return nil
}
