//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// MaxUIDsUltimoMovimiento es el tope de uids distintos de una consulta del
// lote (contrato §8, 2026-10-18).
const MaxUIDsUltimoMovimiento = 100

// UltimosMovimientosInput lleva los parámetros crudos de
// GET /desempeno/ultimo-movimiento: contrato (sólo 2.2) y uids separados por coma.
type UltimosMovimientosInput struct {
	Contrato string
	UIDs     string
}

// UltimoMovimientoDeUsuario es un elemento de la respuesta del lote; nil =
// sin movimiento en 92 días.
type UltimoMovimientoDeUsuario struct {
	UID              string
	UltimoMovimiento *UltimoMovimiento
}

// VistaUltimosMovimientos es GET /desempeno/ultimo-movimiento.
type VistaUltimosMovimientos struct {
	GeneradoAt time.Time
	Usuarios   []UltimoMovimientoDeUsuario
}

// UltimosMovimientos (contrato §8, E-INF-020, E-INF-023) da el último
// movimiento de 92 días de varios usuarios a la vez: el mismo de la ficha,
// igual a la primera fila de Actividad del usuario en 92 días. Es lo que el
// tablero ya no calcula (sólo mira 7 días). Una sola pasada para todo el lote
// — una lectura por etapa con todas las zonas que faltan —, con un solo
// `ahora`. Un uid que no existe, no está configurado o tiene la zona excluida
// no aparece; el orden es el de la consulta, sin duplicados.
func (s *Service) UltimosMovimientos(ctx context.Context, in UltimosMovimientosInput) (VistaUltimosMovimientos, error) {
	c, err := ParseContrato(in.Contrato)
	if err != nil {
		return VistaUltimosMovimientos{}, err
	}
	if c != Contrato22 {
		return VistaUltimosMovimientos{}, invalido("contrato")
	}
	uids, err := parseUIDs(in.UIDs)
	if err != nil {
		return VistaUltimosMovimientos{}, err
	}
	todos, err := s.usuarios.ListarUsuarios(ctx)
	if err != nil {
		return VistaUltimosMovimientos{}, err
	}
	excluidas, err := s.zonas.ZonasExcluidas(ctx)
	if err != nil {
		return VistaUltimosMovimientos{}, err
	}
	ahora := s.clock.Now()
	porUID := make(map[string]domain.UsuarioCobranza, len(todos))
	for _, u := range todos {
		porUID[u.UID] = u
	}
	filas := make([]FilaTablero, 0, len(uids))
	for _, uid := range uids {
		u, ok := porUID[uid]
		if !ok || (u.ZonaID > 0 && excluidas[u.ZonaID]) {
			continue
		}
		if conf, _ := u.ConfiguracionEn(ahora); !conf {
			continue
		}
		filas = append(filas, FilaTablero{Usuario: u, Configurado: true})
	}
	// El índice lleva a TODOS: la atribución no depende de a quién se pide.
	ix := domain.NuevoIndiceUsuarios(todos)
	if err := s.llenarUltimoMovimiento(ctx, filas, ix, ahora, alcanceNoventaYDosDias, false); err != nil {
		return VistaUltimosMovimientos{}, err
	}
	v := VistaUltimosMovimientos{GeneradoAt: ahora, Usuarios: make([]UltimoMovimientoDeUsuario, 0, len(filas))}
	for _, f := range filas {
		v.Usuarios = append(v.Usuarios, UltimoMovimientoDeUsuario{UID: f.Usuario.UID, UltimoMovimiento: f.UltimoMovimiento})
	}
	return v, nil
}

// parseUIDs separa por coma, descarta vacíos y duplicados conservando el
// orden, y exige de 1 a MaxUIDsUltimoMovimiento distintos (422 query.uids).
func parseUIDs(s string) ([]string, error) {
	vistos := map[string]bool{}
	var out []string
	for _, p := range strings.Split(s, ",") {
		uid := strings.TrimSpace(p)
		if uid == "" || vistos[uid] {
			continue
		}
		vistos[uid] = true
		out = append(out, uid)
	}
	if len(out) == 0 || len(out) > MaxUIDsUltimoMovimiento {
		return nil, invalido("uids")
	}
	return out, nil
}
