//nolint:misspell // vocabulario en español por convención del proyecto.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

// Incidencia es un usuario que la migración omitió o que falló, con el motivo.
type Incidencia struct {
	UID    string
	Motivo string
}

// ResultadoMigracion son los conteos de una corrida de Migrar.
//
// En --dry-run los conteos dicen lo que SE HARÍA: nada se escribió.
type ResultadoMigracion struct {
	// Usuarios es cuántos documentos de `users` se leyeron.
	Usuarios int
	// Creados: se creó (o se crearía) la semana de migración.
	Creados int
	// CalendariosSinSemana: usuario sin FECHA_CARGA_INICIAL; se creó (o se
	// crearía) su calendario vacío. No inventa una semana: sin fecha no hay
	// dato real que migrar (4.34 "es el único dato real que existe").
	CalendariosSinSemana int
	// YaExistian: la migración (o el calendario vacío) ya estaba; no se tocó.
	YaExistian int
	// Omitidos: no se migraron por una razón esperada; ver Incidencias.
	Omitidos int
	// Errores: falló algo inesperado; ver Incidencias.
	Errores int
	// Incidencias lista los omitidos y los errores, ordenados por uid.
	Incidencias []Incidencia
	// DryRun repite si la corrida fue en seco.
	DryRun bool
}

// Migrador carga el historial inicial (§8 fase 1, punto 2).
type Migrador struct {
	usuarios outbound.UsuariosFirestore
	repo     outbound.CalendarioRepo
	clock    outbound.Clock
	log      *slog.Logger
}

// NewMigrador valida el proyecto de Firestore configurado (guardia de
// producción) y arma el migrador. Se niega con ErrProyectoProduccionVedado si
// el proyecto es el de producción.
func NewMigrador(
	proyecto string, usuarios outbound.UsuariosFirestore, repo outbound.CalendarioRepo,
	clock outbound.Clock, log *slog.Logger, opciones ...outbound.OpcionProyecto,
) (*Migrador, error) {
	if err := outbound.ValidarProyectoFirestore(proyecto, opciones...); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	if outbound.EsProduccion(proyecto) {
		log.Warn("semanas: modo producción habilitado explícitamente", "proyecto", proyecto)
	}
	return &Migrador{usuarios: usuarios, repo: repo, clock: clock, log: log}, nil
}

// Migrar crea, por cada usuario de Firestore, su calendario y (si tiene
// FECHA_CARGA_INICIAL) una semana ORIGEN=migracion, PRECISION=exacta, con el
// evento 'migrada' que lleva el valor y el update_time del documento. Es
// idempotente: el ID del evento es UUIDv5 de uid+valor, así que correrlo dos
// veces no duplica nada.
func (m *Migrador) Migrar(ctx context.Context, dryRun bool) (ResultadoMigracion, error) {
	res := ResultadoMigracion{DryRun: dryRun}
	lista, err := m.usuarios.Listar(ctx)
	if err != nil {
		return res, fmt.Errorf("semanas.migrar: no se pudo leer la colección users: %w", err)
	}
	res.Usuarios = len(lista)
	for _, u := range lista {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		m.migrarUno(ctx, u, dryRun, &res)
	}
	sort.Slice(res.Incidencias, func(i, j int) bool { return res.Incidencias[i].UID < res.Incidencias[j].UID })
	m.log.InfoContext(ctx, "semanas.migrar: terminó",
		"dry_run", dryRun, "usuarios", res.Usuarios, "creados", res.Creados,
		"calendarios_sin_semana", res.CalendariosSinSemana, "ya_existian", res.YaExistian,
		"omitidos", res.Omitidos, "errores", res.Errores)
	return res, nil
}

func (m *Migrador) migrarUno(ctx context.Context, u outbound.UsuarioFirestore, dryRun bool, res *ResultadoMigracion) {
	if u.Ilegible {
		m.omitir(ctx, res, u.UID, "fecha_ilegible")
		return
	}
	ahora := m.clock.Now()
	var op operacion
	sinFecha := u.Fecha == nil
	if sinFecha {
		op = func(*domain.CalendarioDeSemanas) (*domain.EventoDeSemana, error) { return nil, nil } //nolint:nilnil // sin fecha no hay evento
	} else {
		valor, escrito := normalizar(*u.Fecha), normalizar(u.ActualizadoEn)
		op = func(c *domain.CalendarioDeSemanas) (*domain.EventoDeSemana, error) {
			return c.IncorporarMigracion(domain.MigracionParams{Valor: valor, EscritoEn: escrito, Ahora: ahora})
		}
	}
	r, err := aplicar(ctx, m.repo, ahora, u.UID, dryRun, sinFecha, op)
	switch {
	case err == nil && sinFecha && r.CalendarioNuevo:
		res.CalendariosSinSemana++
	case err == nil && r.Evento != nil:
		res.Creados++
	case err == nil:
		res.YaExistian++
	case esOmision(err):
		m.omitir(ctx, res, u.UID, codigoDe(err))
	default:
		res.Errores++
		res.Incidencias = append(res.Incidencias, Incidencia{UID: u.UID, Motivo: err.Error()})
		m.log.ErrorContext(ctx, "semanas.migrar: error con un usuario", "uid", u.UID, "error", err)
	}
}

func (m *Migrador) omitir(ctx context.Context, res *ResultadoMigracion, uid, motivo string) {
	res.Omitidos++
	res.Incidencias = append(res.Incidencias, Incidencia{UID: uid, Motivo: motivo})
	m.log.WarnContext(ctx, "semanas.migrar: usuario omitido", "uid", uid, "motivo", motivo)
}

// esOmision: rechazos esperados del dominio (valor imposible, futuro, usuario
// de baja, calendario que ya tiene otras semanas, uid inválido).
func esOmision(err error) bool {
	for _, e := range []error{
		domain.ErrExternalValueInvalid, domain.ErrStartInFuture, domain.ErrUserOnLeave,
		domain.ErrCalendarNotEmpty, domain.ErrCalendarUIDInvalid, domain.ErrCalendarUIDRequired,
	} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}
