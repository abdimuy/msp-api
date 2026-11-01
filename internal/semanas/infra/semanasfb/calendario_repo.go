package semanasfb

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

var _ outbound.CalendarioRepo = (*CalendarioRepo)(nil)

// CalendarioRepo guarda y lee CalendarioDeSemanas en Firebird.
type CalendarioRepo struct {
	pool *firebird.Pool
}

// NewCalendarioRepo crea el repositorio sobre el pool dado.
func NewCalendarioRepo(pool *firebird.Pool) *CalendarioRepo { return &CalendarioRepo{pool: pool} }

const (
	selectCalendario = `
SELECT FIREBASE_UID, USUARIO_ID, VERSION, ULTIMA_SECUENCIA, SEMANA_VIGENTE_ID, ESTADO_USUARIO,
       ESPEJO_VALOR, ESPEJO_ESCRITO_EN, ESPEJO_LEIDO_VALOR, ESPEJO_LEIDO_EN, ESPEJO_DERIVA,
       CREATED_AT, UPDATED_AT
FROM MSP_SEMANAS_CALENDARIO
WHERE FIREBASE_UID = ?`

	selectSemanas = `
SELECT ID, FIREBASE_UID, INICIO, FIN, ESTADO, MOTIVO_FIN, INICIO_ORIGINAL, INICIO_CLIENTE, ORIGEN,
       PRECISION_INICIO, ZONA_CLIENTE_ID, COBRADOR_ID, EVENTO_CREADOR_ID, CREADA_POR, ANULADA_EN,
       ANULADA_POR, MOTIVO_ANULACION, REVISION, CREATED_AT, UPDATED_AT
FROM MSP_SEMANAS_COBRO
WHERE FIREBASE_UID = ?
ORDER BY INICIO, CREATED_AT`

	insertCalendario = `
INSERT INTO MSP_SEMANAS_CALENDARIO
  (FIREBASE_UID, USUARIO_ID, VERSION, ULTIMA_SECUENCIA, SEMANA_VIGENTE_ID, ESTADO_USUARIO,
   ESPEJO_VALOR, ESPEJO_ESCRITO_EN, ESPEJO_LEIDO_VALOR, ESPEJO_LEIDO_EN, ESPEJO_DERIVA,
   CREATED_AT, UPDATED_AT)
VALUES (?, ?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, ?)`

	// Guarda optimista (I13): sube VERSION sólo si sigue siendo la que se leyó.
	// No toca el puntero: las semanas nuevas aún no existen y el FK es circular.
	updateCalendario = `
UPDATE MSP_SEMANAS_CALENDARIO
SET VERSION = ?, ULTIMA_SECUENCIA = ?, ESTADO_USUARIO = ?,
    ESPEJO_VALOR = ?, ESPEJO_ESCRITO_EN = ?, ESPEJO_LEIDO_VALOR = ?, ESPEJO_LEIDO_EN = ?,
    ESPEJO_DERIVA = ?, UPDATED_AT = ?
WHERE FIREBASE_UID = ? AND VERSION = ?`

	// Ya con la fila bloqueada por la guarda y las semanas escritas.
	updatePuntero = `
UPDATE MSP_SEMANAS_CALENDARIO SET SEMANA_VIGENTE_ID = ? WHERE FIREBASE_UID = ?`

	selectIDsSemanas = `SELECT ID FROM MSP_SEMANAS_COBRO WHERE FIREBASE_UID = ?`

	insertSemana = `
INSERT INTO MSP_SEMANAS_COBRO
  (ID, FIREBASE_UID, INICIO, FIN, ESTADO, MOTIVO_FIN, INICIO_ORIGINAL, INICIO_CLIENTE, ORIGEN,
   PRECISION_INICIO, ZONA_CLIENTE_ID, COBRADOR_ID, EVENTO_CREADOR_ID, CREADA_POR, ANULADA_EN,
   ANULADA_POR, MOTIVO_ANULACION, REVISION, CREATED_AT, UPDATED_AT)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	// Solo columnas mutables: INICIO_ORIGINAL, ORIGEN, EVENTO_CREADOR_ID y
	// CREADA_POR no se actualizan nunca (I14).
	updateSemana = `
UPDATE MSP_SEMANAS_COBRO
SET INICIO = ?, FIN = ?, ESTADO = ?, MOTIVO_FIN = ?, ANULADA_EN = ?, ANULADA_POR = ?,
    MOTIVO_ANULACION = ?, REVISION = ?, UPDATED_AT = ?
WHERE ID = ? AND FIREBASE_UID = ?`
)

// Obtener lee el calendario completo con todas sus semanas.
func (r *CalendarioRepo) Obtener(ctx context.Context, uid string) (*domain.CalendarioDeSemanas, error) {
	var out *domain.CalendarioDeSemanas
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		p, err := leerCalendario(ctx, q, uid)
		if err != nil {
			return err
		}
		semanas, err := leerSemanas(ctx, q, uid)
		if err != nil {
			return err
		}
		p.Semanas = semanas
		out = domain.HydrateCalendario(p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func leerCalendario(ctx context.Context, q firebird.Querier, uid string) (domain.HydrateCalendarioParams, error) {
	var (
		p                                   domain.HydrateCalendarioParams
		usuario, vigente                    sql.NullString
		estado                              string
		valor, escrito, leidoValor, leidoEn any
		creado, actualizado                 any
		deriva                              int
	)
	row := q.QueryRowContext(ctx, selectCalendario, uid)
	if err := row.Scan(&p.UID, &usuario, &p.Version, &p.UltimaSecuencia, &vigente, &estado,
		&valor, &escrito, &leidoValor, &leidoEn, &deriva, &creado, &actualizado); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return p, domain.ErrCalendarNotFound
		}
		return p, firebird.MapError(err)
	}
	var err error
	if p.UsuarioID, err = leerUUIDNulo(usuario, "USUARIO_ID"); err != nil {
		return p, err
	}
	if p.SemanaVigenteID, err = leerUUIDNulo(vigente, "SEMANA_VIGENTE_ID"); err != nil {
		return p, err
	}
	p.EstadoUsuario = domain.EstadoUsuario(estado)
	if p.Espejo.Valor, err = leerTiempoNulo(valor, "ESPEJO_VALOR"); err != nil {
		return p, err
	}
	if p.Espejo.EscritoEn, err = leerTiempoNulo(escrito, "ESPEJO_ESCRITO_EN"); err != nil {
		return p, err
	}
	if p.Espejo.LeidoValor, err = leerTiempoNulo(leidoValor, "ESPEJO_LEIDO_VALOR"); err != nil {
		return p, err
	}
	if p.Espejo.LeidoEn, err = leerTiempoNulo(leidoEn, "ESPEJO_LEIDO_EN"); err != nil {
		return p, err
	}
	p.Espejo.Deriva = deriva != 0
	if p.CreatedAt, err = leerTiempo(creado, "CREATED_AT"); err != nil {
		return p, err
	}
	if p.UpdatedAt, err = leerTiempo(actualizado, "UPDATED_AT"); err != nil {
		return p, err
	}
	return p, nil
}

func leerSemanas(ctx context.Context, q firebird.Querier, uid string) ([]*domain.Semana, error) {
	rows, err := q.QueryContext(ctx, selectSemanas, uid)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	var out []*domain.Semana
	for rows.Next() {
		s, serr := escanearSemana(rows)
		if serr != nil {
			return nil, serr
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	return out, nil
}

func escanearSemana(rows *sql.Rows) (*domain.Semana, error) {
	var (
		id, creador, estado, origen, precision, creadaPor string
		uid                                               string
		motivoFin, anuladaPor, motivoAnul, revision       sql.NullString
		zona, cobrador                                    sql.NullInt64
		inicio, finRaw, original, cliente, anuladaEn      any
		creado, actualizado                               any
	)
	if err := rows.Scan(&id, &uid, &inicio, &finRaw, &estado, &motivoFin, &original, &cliente, &origen,
		&precision, &zona, &cobrador, &creador, &creadaPor, &anuladaEn, &anuladaPor, &motivoAnul,
		&revision, &creado, &actualizado); err != nil {
		return nil, firebird.MapError(err)
	}
	p := domain.HydrateSemanaParams{
		UID: uid, Estado: domain.Estado(estado), MotivoFin: domain.MotivoFin(motivoFin.String),
		Origen: domain.Origen(origen), Precision: domain.Precision(precision), ZonaClienteID: leerIntNulo(zona),
		CobradorID: leerIntNulo(cobrador), CreadaPor: creadaPor, AnuladaPor: anuladaPor.String,
		MotivoAnulacion: motivoAnul.String, Revision: domain.Revision(revision.String),
	}
	var err error
	if p.ID, err = leerUUID(id, "ID"); err != nil {
		return nil, err
	}
	if p.EventoCreadorID, err = leerUUID(creador, "EVENTO_CREADOR_ID"); err != nil {
		return nil, err
	}
	if p.Inicio, err = leerTiempo(inicio, "INICIO"); err != nil {
		return nil, err
	}
	if p.Fin, err = leerTiempoNulo(finRaw, "FIN"); err != nil {
		return nil, err
	}
	if p.InicioOriginal, err = leerTiempo(original, "INICIO_ORIGINAL"); err != nil {
		return nil, err
	}
	if p.InicioCliente, err = leerTiempoNulo(cliente, "INICIO_CLIENTE"); err != nil {
		return nil, err
	}
	if p.AnuladaEn, err = leerTiempoNulo(anuladaEn, "ANULADA_EN"); err != nil {
		return nil, err
	}
	if p.CreatedAt, err = leerTiempo(creado, "CREATED_AT"); err != nil {
		return nil, err
	}
	if p.UpdatedAt, err = leerTiempo(actualizado, "UPDATED_AT"); err != nil {
		return nil, err
	}
	return domain.HydrateSemana(p), nil
}

// Guardar escribe calendario, semanas y eventos en UNA transacción. Si el
// UPDATE optimista no afecta ninguna fila (otro escritor subió la VERSION), se
// devuelve ErrCalendarVersionConflict y la transacción se revierte completa
// (I13). No modifica el calendario recibido: quien llama lo vuelve a leer.
func (r *CalendarioRepo) Guardar(ctx context.Context, c *domain.CalendarioDeSemanas) error {
	return firebird.RunInTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		if c.EsNuevo() {
			if err := insertarCalendario(ctx, q, c); err != nil {
				return err
			}
		}
		// La guarda va PRIMERO: un escritor que perdió la carrera debe fallar
		// con ErrCalendarVersionConflict antes de chocar con la UK de
		// (FIREBASE_UID, SECUENCIA), y la fila queda bloqueada para los demás.
		if err := actualizarCalendario(ctx, q, c); err != nil {
			return err
		}
		if err := guardarSemanas(ctx, q, c); err != nil {
			return err
		}
		for _, e := range c.PendingEventos() {
			if err := insertarEvento(ctx, q, e); err != nil {
				return err
			}
		}
		if _, err := q.ExecContext(ctx, updatePuntero, uuidNulo(c.SemanaVigenteID()), c.UID()); err != nil {
			return firebird.MapError(err)
		}
		return nil
	})
}

func insertarCalendario(ctx context.Context, q firebird.Querier, c *domain.CalendarioDeSemanas) error {
	e := c.Espejo()
	// Un calendario nuevo entra en su VersionBase (0) y sin puntero: el FK
	// circular hacia las semanas se completa en el UPDATE final.
	_, err := q.ExecContext(ctx, insertCalendario,
		c.UID(), uuidNulo(c.UsuarioID()), c.VersionBase(), 0, string(c.EstadoUsuario()),
		tiempoNulo(e.Valor), tiempoNulo(e.EscritoEn), tiempoNulo(e.LeidoValor), tiempoNulo(e.LeidoEn), boolSmall(e.Deriva),
		firebird.ToWallClock(c.CreatedAt()), firebird.ToWallClock(c.UpdatedAt()))
	if err != nil {
		return firebird.MapError(err)
	}
	return nil
}

func actualizarCalendario(ctx context.Context, q firebird.Querier, c *domain.CalendarioDeSemanas) error {
	e := c.Espejo()
	res, err := q.ExecContext(ctx, updateCalendario,
		c.Version(), c.UltimaSecuencia(), string(c.EstadoUsuario()),
		tiempoNulo(e.Valor), tiempoNulo(e.EscritoEn), tiempoNulo(e.LeidoValor), tiempoNulo(e.LeidoEn), boolSmall(e.Deriva),
		firebird.ToWallClock(c.UpdatedAt()), c.UID(), c.VersionBase())
	if err != nil {
		mapped := firebird.MapError(err)
		if ae, ok := asAppError(mapped); ok && ae.Code == "firebird_lock_conflict" {
			return domain.ErrCalendarVersionConflict
		}
		return mapped
	}
	n, err := res.RowsAffected()
	if err != nil {
		return firebird.MapError(err)
	}
	if n == 0 {
		return domain.ErrCalendarVersionConflict
	}
	return nil
}

func guardarSemanas(ctx context.Context, q firebird.Querier, c *domain.CalendarioDeSemanas) error {
	existentes, err := idsDeSemanas(ctx, q, c.UID())
	if err != nil {
		return err
	}
	for _, s := range c.SemanasForRepo() {
		if _, ok := existentes[s.ID()]; ok {
			if err := actualizarSemana(ctx, q, s); err != nil {
				return err
			}
			continue
		}
		if err := insertarSemana(ctx, q, s); err != nil {
			return err
		}
	}
	return nil
}

func idsDeSemanas(ctx context.Context, q firebird.Querier, uid string) (map[uuid.UUID]struct{}, error) {
	rows, err := q.QueryContext(ctx, selectIDsSemanas, uid)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[uuid.UUID]struct{}{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, firebird.MapError(err)
		}
		u, perr := leerUUID(id, "ID")
		if perr != nil {
			return nil, perr
		}
		out[u] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	return out, nil
}

func insertarSemana(ctx context.Context, q firebird.Querier, s *domain.Semana) error {
	_, err := q.ExecContext(ctx, insertSemana,
		s.ID().String(), s.UID(), firebird.ToWallClock(s.Inicio()), tiempoNulo(s.Fin()), string(s.Estado()),
		textoNulo(string(s.MotivoFin())), firebird.ToWallClock(s.InicioOriginal()), tiempoNulo(s.InicioCliente()),
		string(s.Origen()), string(s.Precision()), intNulo(s.ZonaClienteID()), intNulo(s.CobradorID()),
		s.EventoCreadorID().String(), s.CreadaPor(), tiempoNulo(s.AnuladaEn()), textoNulo(s.AnuladaPor()),
		textoNulo(s.MotivoAnulacion()), textoNulo(string(s.Revision())),
		firebird.ToWallClock(s.CreatedAt()), firebird.ToWallClock(s.UpdatedAt()))
	if err != nil {
		return firebird.MapError(err)
	}
	return nil
}

func actualizarSemana(ctx context.Context, q firebird.Querier, s *domain.Semana) error {
	_, err := q.ExecContext(ctx, updateSemana,
		firebird.ToWallClock(s.Inicio()), tiempoNulo(s.Fin()), string(s.Estado()), textoNulo(string(s.MotivoFin())),
		tiempoNulo(s.AnuladaEn()), textoNulo(s.AnuladaPor()), textoNulo(s.MotivoAnulacion()),
		textoNulo(string(s.Revision())), firebird.ToWallClock(s.UpdatedAt()), s.ID().String(), s.UID())
	if err != nil {
		return firebird.MapError(err)
	}
	return nil
}
