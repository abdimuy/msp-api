package visitasfb

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// # The write side of the safe mark (spec §5.4.4, E-VIS-056)
//
// Repo.RunInTx is the ONLY owner of a transaction that writes MSP_VISITAS.
// The photo path of the service runs its whole write through it (wired as
// the service's TxRunner), and the repository's own writes (Insert,
// RellenarCompromiso) go through it too when no transaction is open.
//
// Inside, every UPDATED_AT is stamped by enTxConEstampa, which records the
// stamp in the attempt's registroEstampas. At the END of the outer closure —
// after the photos are attached — the oldest stamp is checked: if ahora − t1
// ≥ N/2 (wall clock), the attempt rolls back and the closure runs again with
// a new stamp. Every statement runs under a server statement timeout of N/4,
// which is what bounds a lock wait (the driver has no lock timeout). After
// IntentosEscrituraMax attempts the write fails with
// domain.ErrVisitaEscrituraReintentosAgotados (503); every attempt rolled
// back for certain.
//
// AFTER a successful COMMIT, if ahora − t1 ≥ N/2, UPDATED_AT of the rows
// written is stamped again in a new transaction (reestampar): the COMMIT took
// long enough that the reader may already have moved its cursor past t1.
//
// An error on COMMIT is returned as is, never retried and never restamped:
// the COMMIT may still land (E-VIS-030). That row, and a wall-clock jump
// backwards larger than N, are covered by the inventory of T10/T18, not
// here.

// ReintentosReestampaMax is how many times a failed restamp is retried in the
// background, every N/4, before it is abandoned to the inventory of T18
// (E-VIS-070, decision of the coordinator after the gate on T12).
const ReintentosReestampaMax = 5

// registroEstampas collects the UPDATED_AT stamps written by one attempt of a
// transaction, and the rows they belong to: visitas (MSP_VISITAS) and tareas
// (MSP_TAREAS_VISITA, plan P3 Tarea 4, E-VIS-094). One per attempt: a retried
// closure starts with a new one. The oldest stamp of either table is the one
// checked: one transaction, one rule.
type registroEstampas struct {
	mu        sync.Mutex
	minimo    time.Time
	hay       bool
	ids       []string
	idsTareas []string
}

func (r *registroEstampas) anotar(t time.Time, id string) {
	r.anotarEn(&r.ids, t, id)
}

func (r *registroEstampas) anotarTarea(t time.Time, id string) {
	r.anotarEn(&r.idsTareas, t, id)
}

func (r *registroEstampas) anotarEn(lista *[]string, t time.Time, id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hay || t.Before(r.minimo) {
		r.minimo = t
	}
	r.hay = true
	for _, x := range *lista {
		if x == id {
			return
		}
	}
	*lista = append(*lista, id)
}

func (r *registroEstampas) leer() (time.Time, []string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.minimo, append([]string(nil), r.ids...), r.hay
}

func (r *registroEstampas) leerTareas() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.idsTareas...)
}

type registroKey struct{}

func conRegistro(ctx context.Context, r *registroEstampas) context.Context {
	return context.WithValue(ctx, registroKey{}, r)
}

// registroDe returns the registro of the guarded transaction ctx runs in, or
// nil when the ambient transaction was opened by someone else (a test's
// WithTestTransaction): then nobody checks the stamp, which is the caller's
// choice and never the production path (the wiring hands Repo to the service
// as its TxRunner).
func registroDe(ctx context.Context) *registroEstampas {
	r, _ := ctx.Value(registroKey{}).(*registroEstampas)
	return r
}

// errEstampaVieja is the internal signal that rolls an attempt back: it never
// leaves RunInTx.
var errEstampaVieja = errors.New("visitasfb: la estampa de UPDATED_AT envejeció antes del commit")

// ejecutorTx runs fn in a transaction: commit on nil, rollback on error.
// firebird.RunInTx in production; a fake in the unit tests.
type ejecutorTx func(ctx context.Context, fn func(ctx context.Context) error) error

// RunInTx runs fn as one guarded write transaction on MSP_VISITAS (see the
// package comment above). When ctx already carries a transaction, fn runs in
// it and the owner of that transaction does the checking.
func (r *Repo) RunInTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if firebird.HasTx(ctx) {
		return fn(ctx)
	}
	return r.escrituraSegura(ctx, true, fn)
}

func (r *Repo) ejecutor() ejecutorTx {
	if r.correrTx != nil {
		return r.correrTx
	}
	return func(ctx context.Context, fn func(ctx context.Context) error) error {
		return firebird.RunInTx(ctx, r.pool.DB, fn)
	}
}

// escrituraSegura is the loop of rules 2 and 3. reestampar is false only for
// the restamp itself, so a slow restamp does not restamp again without end
// (its own stamp is checked before its COMMIT like any other).
func (r *Repo) escrituraSegura(ctx context.Context, reestampar bool, fn func(ctx context.Context) error) error {
	correr := r.ejecutor()
	ctx = firebird.WithStatementTimeout(ctx, tiempoMaximoDeBloqueo(r.retraso))
	for intento := 1; ; intento++ {
		reg := &registroEstampas{}
		fnOK := false
		err := correr(conRegistro(ctx, reg), func(ctx context.Context) error {
			fnOK = false
			if err := fn(ctx); err != nil {
				return err
			}
			if t1, _, hay := reg.leer(); hay && estampaVieja(r.clock.Now(), t1, r.retraso) {
				return errEstampaVieja
			}
			fnOK = true
			return nil
		})
		if err == nil {
			if reestampar {
				r.reestamparSiTardo(ctx, reg)
			}
			return nil
		}
		if fnOK {
			// fn and the check passed; only the COMMIT can have failed. It
			// may still land (E-VIS-030): never retried, never restamped.
			return err
		}
		motivo, reintentable := motivoDeReintento(err)
		if !reintentable {
			return err
		}
		if ctx.Err() != nil {
			// Cancelled with the attempt rolled back: no retry. A stale stamp
			// becomes the 503 here and never leaves as errEstampaVieja — the
			// service would read that as "fn succeeded, COMMIT failed", i.e. an
			// uncertain commit (500, blobs kept), when this rollback was ours
			// and certain (gate after T9, E-VIS-056).
			if errors.Is(err, errEstampaVieja) {
				return domain.ErrVisitaEscrituraReintentosAgotados.WithError(ctx.Err())
			}
			return err
		}
		if intento >= IntentosEscrituraMax {
			r.logger().WarnContext(ctx, "visitas.escritura.reintentos_agotados",
				"evidencia", "E-VIS-056", "intentos", intento, "motivo", motivo, "error", err)
			return domain.ErrVisitaEscrituraReintentosAgotados.WithError(err)
		}
		r.logger().InfoContext(ctx, "visitas.escritura.reintento",
			"evidencia", "E-VIS-056", "intento", intento, "motivo", motivo)
	}
}

// motivoDeReintento classifies an error of fn: the stale stamp, a lock wait
// cut by the statement timeout, or a lock conflict/deadlock are retried with a
// new stamp; anything else is returned to the caller as is.
func motivoDeReintento(err error) (string, bool) {
	if errors.Is(err, errEstampaVieja) {
		return "estampa_vieja", true
	}
	if ae, ok := apperror.As(firebird.MapError(err)); ok {
		switch ae.Code {
		case "firebird_timeout":
			return "bloqueo_tiempo_agotado", true
		case "firebird_lock_conflict":
			return "bloqueo", true
		}
	}
	return "", false
}

// reestamparSiTardo is rule 3: after a COMMIT that returned when the stamp
// was already N/2 old, UPDATED_AT is moved forward in a new transaction so a
// reader whose cursor passed t1 meanwhile still gets the row. A failure is
// not returned: the write is committed and answering an error would make the
// phone resend something that is already stored. Instead it is retried in
// the background every N/4, at most ReintentosReestampaMax times, each
// failure logged as visitas.escritura.reestampa_fallida with the process
// counter fallos_total (E-VIS-070). If every retry fails, or the process
// restarts before one succeeds, the row is found by the inventory of T18
// (digest/ids/by-ids and the phone's daily direct reconciliation).
func (r *Repo) reestamparSiTardo(ctx context.Context, reg *registroEstampas) {
	t1, ids, hay := reg.leer()
	if !hay || !estampaVieja(r.clock.Now(), t1, r.retraso) || r.sinReestampa {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if len(ids) > 0 && !r.intentarReestampa(ctx, ids, t1, 0) {
		r.segundoPlano.Add(1)
		go func() {
			defer r.segundoPlano.Done()
			r.reintentarReestampa(ctx, ids, t1)
		}()
	}
	// The tareas of the same transaction (E-VIS-094): one attempt, logged
	// like the visitas'. A failure is left to the inventory of the tareas
	// download (digest/ids/by-ids), as the visitas' abandoned retries are.
	if tareas := reg.leerTareas(); len(tareas) > 0 {
		if err := r.reestamparTareas(ctx, tareas); err != nil {
			r.logger().ErrorContext(ctx, "visitas.escritura.reestampa_tareas_fallida",
				"evidencia", "E-VIS-094", "tarea_ids", tareas,
				"fallos_total", r.fallosReestampa.Add(1), "error", err)
		} else {
			r.logger().InfoContext(ctx, "visitas.escritura.tareas_reestampadas",
				"evidencia", "E-VIS-094", "tarea_ids", tareas,
				"retraso_commit", transcurridoPared(r.clock.Now(), t1).String())
		}
	}
}

// reestamparTareas is reestampar for MSP_TAREAS_VISITA: UPDATED_AT forward
// only, in a new guarded transaction whose own stamp is checked before its
// COMMIT (and not restamped again).
func (r *Repo) reestamparTareas(ctx context.Context, ids []string) error {
	return r.escrituraSegura(ctx, false, func(ctx context.Context) error {
		return r.enTxConEstampaTareas(ctx, ids, func(ctx context.Context, q firebird.Querier, ahora time.Time) error {
			stamp := firebird.ToWallClock(ahora)
			for _, id := range ids {
				if _, err := q.ExecContext(ctx, reestamparTareasSQL, stamp, id, stamp); err != nil {
					return firebird.MapError(err)
				}
			}
			return nil
		})
	})
}

// intentarReestampa runs one restamp and logs its outcome; true when it
// committed.
func (r *Repo) intentarReestampa(ctx context.Context, ids []string, t1 time.Time, reintento int) bool {
	err := r.reestampar(ctx, ids)
	if err != nil {
		r.logger().ErrorContext(ctx, "visitas.escritura.reestampa_fallida",
			"evidencia", "E-VIS-070", "visita_ids", ids, "reintento", reintento,
			"fallos_total", r.fallosReestampa.Add(1), "error", err)
		return false
	}
	r.logger().InfoContext(ctx, "visitas.escritura.reestampada",
		"evidencia", "E-VIS-056", "visita_ids", ids, "reintento", reintento,
		"retraso_commit", transcurridoPared(r.clock.Now(), t1).String())
	return true
}

// reintentarReestampa is the background retry of a failed restamp.
func (r *Repo) reintentarReestampa(ctx context.Context, ids []string, t1 time.Time) {
	for k := 1; k <= ReintentosReestampaMax; k++ {
		if err := r.esperar(ctx, tiempoMaximoDeBloqueo(r.retraso)); err != nil {
			break
		}
		if r.intentarReestampa(ctx, ids, t1, k) {
			return
		}
	}
	r.logger().ErrorContext(ctx, "visitas.escritura.reestampa_abandonada",
		"evidencia", "E-VIS-070", "visita_ids", ids, "reintentos", ReintentosReestampaMax,
		"rescate", "inventario de T18 (digest/ids/by-ids y conciliación diaria)")
}

// esperar waits d (a timer in production; esperarFn in unit tests).
func (r *Repo) esperar(ctx context.Context, d time.Duration) error {
	if r.esperarFn != nil {
		return r.esperarFn(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// reestampar stamps UPDATED_AT of ids again, in a new guarded transaction
// whose own stamp is checked before its COMMIT like any other write (but a
// late restamp is not restamped again: reestampar=false).
func (r *Repo) reestampar(ctx context.Context, ids []string) error {
	if r.reestamparFn != nil {
		return r.reestamparFn(ctx, ids)
	}
	return r.escrituraSegura(ctx, false, func(ctx context.Context) error {
		return r.enTxConEstampa(ctx, ids, func(ctx context.Context, q firebird.Querier, ahora time.Time) error {
			for _, id := range ids {
				stamp := firebird.ToWallClock(ahora)
				if _, err := q.ExecContext(ctx, reestamparSQL, stamp, id, stamp); err != nil {
					return firebird.MapError(err)
				}
			}
			return nil
		})
	})
}

// anotarEstampa records in ctx's guarded transaction that ahora was written
// as UPDATED_AT of ids (no-op outside one). enTxConEstampa is its only
// production caller.
func anotarEstampa(ctx context.Context, ahora time.Time, ids []string) {
	if reg := registroDe(ctx); reg != nil {
		for _, id := range ids {
			reg.anotar(ahora, id)
		}
	}
}

// anotarEstampaTareas is anotarEstampa for rows of MSP_TAREAS_VISITA.
func anotarEstampaTareas(ctx context.Context, ahora time.Time, ids []string) {
	if reg := registroDe(ctx); reg != nil {
		for _, id := range ids {
			reg.anotarTarea(ahora, id)
		}
	}
}

// reestamparSQL moves UPDATED_AT forward only: a row already stamped later
// (another write committed after this one) keeps its newer stamp.
const reestamparSQL = `
UPDATE MSP_VISITAS SET UPDATED_AT = ?
WHERE ID = ? AND UPDATED_AT < ?`

// reestamparTareasSQL is reestamparSQL for MSP_TAREAS_VISITA.
const reestamparTareasSQL = `
UPDATE MSP_TAREAS_VISITA SET UPDATED_AT = ?
WHERE ID = ? AND UPDATED_AT < ?`

func (r *Repo) logger() *slog.Logger {
	if r.log != nil {
		return r.log
	}
	return slog.Default()
}
