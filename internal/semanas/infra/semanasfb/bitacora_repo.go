package semanasfb

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

func asAppError(err error) (*apperror.Error, bool) { return apperror.As(err) }

const columnasBitacora = `
ID, FIREBASE_UID, SECUENCIA, TIPO, RESULTADO, CODIGO_RECHAZO, SEMANA_ID, SEMANA_BASE_ID,
INICIO_ANTES, INICIO_DESPUES, FIN_ANTES, FIN_DESPUES, VECINA_ID, VECINA_FIN_ANTES, VECINA_FIN_DESPUES,
VERSION_ANTES, VERSION_DESPUES, ACTOR_UID, ACTOR_ROL, CANAL, DISPOSITIVO_ID, APP_VERSION,
CAPTURADO_EN_CLIENTE, ENVIADO_EN_CLIENTE, RECIBIDO_EN, CONFIRMADO, MOTIVO, HUELLA, DATOS, CREATED_AT`

const (
	selectEventosPorUID = `SELECT ` + columnasBitacora + `
FROM MSP_SEMANAS_BITACORA WHERE FIREBASE_UID = ? ORDER BY SECUENCIA`

	selectEventoPorID = `SELECT ` + columnasBitacora + `
FROM MSP_SEMANAS_BITACORA WHERE ID = ?`

	// La bitácora solo se agrega (I9): este INSERT es la única escritura que
	// existe sobre MSP_SEMANAS_BITACORA en todo el repositorio.
	insertEvento = `
INSERT INTO MSP_SEMANAS_BITACORA
  (` + columnasBitacora + `)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
)

func insertarEvento(ctx context.Context, q firebird.Querier, e *domain.EventoDeSemana) error {
	var confirmado any
	if e.Confirmado() != nil {
		confirmado = boolSmall(*e.Confirmado())
	}
	var datos any
	if e.Datos() != "" {
		datos = []byte(e.Datos()) // BLOB TEXT: bytes, como MSP_OUTBOX_EVENTS.PAYLOAD
	}
	_, err := q.ExecContext(ctx, insertEvento,
		e.ID().String(), e.UID(), e.Secuencia(), string(e.Tipo()), string(e.Resultado()),
		textoNulo(e.CodigoRechazo()), uuidNulo(e.SemanaID()), uuidNulo(e.SemanaBaseID()),
		tiempoNulo(e.InicioAntes()), tiempoNulo(e.InicioDespues()), tiempoNulo(e.FinAntes()), tiempoNulo(e.FinDespues()),
		uuidNulo(e.VecinaID()), tiempoNulo(e.VecinaFinAntes()), tiempoNulo(e.VecinaFinDespues()),
		e.VersionAntes(), e.VersionDespues(), e.ActorUID(), textoNulo(e.ActorRol()), string(e.Canal()),
		textoNulo(e.DispositivoID()), textoNulo(e.AppVersion()),
		tiempoNulo(e.CapturadoEnCliente()), tiempoNulo(e.EnviadoEnCliente()), firebird.ToWallClock(e.RecibidoEn()),
		confirmado, textoNulo(e.Motivo()), e.Huella(), datos, firebird.ToWallClock(e.CreatedAt()))
	if err != nil {
		return firebird.MapError(err)
	}
	return nil
}

// Eventos devuelve la bitácora del usuario ordenada por SECUENCIA.
func (r *CalendarioRepo) Eventos(ctx context.Context, uid string) ([]*domain.EventoDeSemana, error) {
	var out []*domain.EventoDeSemana
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, err := q.QueryContext(ctx, selectEventosPorUID, uid)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			e, serr := escanearEvento(rows)
			if serr != nil {
				return serr
			}
			out = append(out, e)
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BuscarEvento busca un evento por su ID. "No existe" es ErrEventNotFound; un
// fallo de la base se propaga tal cual y nunca se confunde con "no existe".
func (r *CalendarioRepo) BuscarEvento(ctx context.Context, id uuid.UUID) (*domain.EventoDeSemana, error) {
	var out *domain.EventoDeSemana
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, err := q.QueryContext(ctx, selectEventoPorID, id.String())
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		if !rows.Next() {
			if rerr := rows.Err(); rerr != nil {
				return firebird.MapError(rerr)
			}
			return domain.ErrEventNotFound
		}
		e, serr := escanearEvento(rows)
		if serr != nil {
			return serr
		}
		out = e
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func escanearEvento(rows *sql.Rows) (*domain.EventoDeSemana, error) {
	var (
		id, uid, tipo, resultado, actor, canal, huella         string
		codigo, semana, base, vecina, rol, disp, appv, motivo  sql.NullString
		secuencia, vAntes, vDespues                            int
		confirmado                                             sql.NullInt64
		iAntes, iDespues, fAntes, fDespues, vfAntes, vfDespues any
		capturado, enviado, recibido, creado, datos            any
	)
	if err := rows.Scan(&id, &uid, &secuencia, &tipo, &resultado, &codigo, &semana, &base,
		&iAntes, &iDespues, &fAntes, &fDespues, &vecina, &vfAntes, &vfDespues,
		&vAntes, &vDespues, &actor, &rol, &canal, &disp, &appv,
		&capturado, &enviado, &recibido, &confirmado, &motivo, &huella, &datos, &creado); err != nil {
		return nil, firebird.MapError(err)
	}
	p := domain.HydrateEventoParams{
		UID: uid, Secuencia: secuencia, Tipo: domain.TipoEvento(tipo), Resultado: domain.Resultado(resultado),
		CodigoRechazo: codigo.String, VersionAntes: vAntes, VersionDespues: vDespues, ActorUID: actor,
		ActorRol: rol.String, Canal: domain.Canal(canal), DispositivoID: disp.String, AppVersion: appv.String,
		Motivo: motivo.String, Huella: huella, Datos: leerBlob(datos),
	}
	if confirmado.Valid {
		b := confirmado.Int64 != 0
		p.Confirmado = &b
	}
	var err error
	if p.ID, err = leerUUID(id, "ID"); err != nil {
		return nil, err
	}
	if p.SemanaID, err = leerUUIDNulo(semana, "SEMANA_ID"); err != nil {
		return nil, err
	}
	if p.SemanaBaseID, err = leerUUIDNulo(base, "SEMANA_BASE_ID"); err != nil {
		return nil, err
	}
	if p.VecinaID, err = leerUUIDNulo(vecina, "VECINA_ID"); err != nil {
		return nil, err
	}
	if err := leerTiemposEvento(&p, iAntes, iDespues, fAntes, fDespues, vfAntes, vfDespues, capturado, enviado); err != nil {
		return nil, err
	}
	if p.RecibidoEn, err = leerTiempo(recibido, "RECIBIDO_EN"); err != nil {
		return nil, err
	}
	if p.CreatedAt, err = leerTiempo(creado, "CREATED_AT"); err != nil {
		return nil, err
	}
	return domain.HydrateEvento(p), nil
}

func leerTiemposEvento(p *domain.HydrateEventoParams, iAntes, iDespues, fAntes, fDespues, vfAntes, vfDespues, capturado, enviado any) error {
	destinos := []struct {
		raw any
		col string
		dst **time.Time
	}{
		{iAntes, "INICIO_ANTES", &p.InicioAntes},
		{iDespues, "INICIO_DESPUES", &p.InicioDespues},
		{fAntes, "FIN_ANTES", &p.FinAntes},
		{fDespues, "FIN_DESPUES", &p.FinDespues},
		{vfAntes, "VECINA_FIN_ANTES", &p.VecinaFinAntes},
		{vfDespues, "VECINA_FIN_DESPUES", &p.VecinaFinDespues},
		{capturado, "CAPTURADO_EN_CLIENTE", &p.CapturadoEnCliente},
		{enviado, "ENVIADO_EN_CLIENTE", &p.EnviadoEnCliente},
	}
	for _, d := range destinos {
		t, err := leerTiempoNulo(d.raw, d.col)
		if err != nil {
			return err
		}
		*d.dst = t
	}
	return nil
}
