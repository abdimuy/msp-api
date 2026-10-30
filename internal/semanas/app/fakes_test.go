package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/semanas/app"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

const proyectoDev = outbound.ProyectoFirestoreDev

// ahora fija: lunes 2026-10-12 14:00 UTC.
var ahora = time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC)

func fecha(t time.Time) *time.Time { return &t }

func usuario(uid string, f, escrito time.Time) outbound.UsuarioFirestore {
	return outbound.UsuarioFirestore{UID: uid, Fecha: fecha(f), ActualizadoEn: escrito}
}

// ---- reloj ----

type relojFijo struct {
	mu sync.Mutex
	t  time.Time
}

func (r *relojFijo) Now() time.Time  { r.mu.Lock(); defer r.mu.Unlock(); return r.t }
func (r *relojFijo) Set(t time.Time) { r.mu.Lock(); r.t = t; r.mu.Unlock() }

// ---- temporizador manual ----

type temporizador struct {
	mu      sync.Mutex
	esperas []time.Duration
	canales []chan time.Time
}

func (tm *temporizador) Despues(d time.Duration) <-chan time.Time {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	ch := make(chan time.Time, 1)
	tm.esperas = append(tm.esperas, d)
	tm.canales = append(tm.canales, ch)
	return ch
}

// Disparar vence todas las esperas pendientes.
func (tm *temporizador) Disparar() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	for _, c := range tm.canales {
		select {
		case c <- time.Time{}:
		default:
		}
	}
	tm.canales = nil
}

func (tm *temporizador) Esperas() []time.Duration {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return append([]time.Duration(nil), tm.esperas...)
}

func (tm *temporizador) Pendientes() int {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	return len(tm.canales)
}

// ---- Firestore falso (solo lectura, como el puerto) ----

type entrega struct {
	cambio outbound.CambioUsuario
	fin    error
	hecho  chan struct{}
}

type firestoreFalso struct {
	mu           sync.Mutex
	lista        []outbound.UsuarioFirestore
	errListar    error
	aperturas    int
	falloAlAbrir []error // un error por apertura, en orden; agotado = abre bien
	panicAlAbrir int     // cuántas aperturas hacen panic
	flujo        chan entrega
	listados     int
	// bloqueo, si no es nil, hace que Escuchar espere a que se cierre ignorando ctx.
	bloqueo chan struct{}
}

func (f *firestoreFalso) Listar(context.Context) ([]outbound.UsuarioFirestore, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listados++
	if f.errListar != nil {
		return nil, f.errListar
	}
	return append([]outbound.UsuarioFirestore(nil), f.lista...), nil
}

func (f *firestoreFalso) Poner(u outbound.UsuarioFirestore) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.lista {
		if f.lista[i].UID == u.UID {
			f.lista[i] = u
			return
		}
	}
	f.lista = append(f.lista, u)
}

func (f *firestoreFalso) Aperturas() int { f.mu.Lock(); defer f.mu.Unlock(); return f.aperturas }

func (f *firestoreFalso) Escuchar(ctx context.Context, alCambiar func(outbound.CambioUsuario)) error {
	f.mu.Lock()
	f.aperturas++
	n := f.aperturas
	if f.panicAlAbrir >= n {
		f.mu.Unlock()
		panic("el SDK de Firestore explotó")
	}
	if n <= len(f.falloAlAbrir) && f.falloAlAbrir[n-1] != nil {
		err := f.falloAlAbrir[n-1]
		f.mu.Unlock()
		return err
	}
	ch := make(chan entrega)
	f.flujo = ch
	bloqueo := f.bloqueo
	f.mu.Unlock()
	if bloqueo != nil {
		<-bloqueo
		return errBoom
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-ch:
			if e.fin != nil {
				close(e.hecho)
				return e.fin
			}
			alCambiar(e.cambio)
			close(e.hecho)
		}
	}
}

func (f *firestoreFalso) actual() chan entrega {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flujo
}

// Emitir entrega un cambio por el flujo abierto y espera a que se procese.
func (f *firestoreFalso) Emitir(t *testing.T, c outbound.CambioUsuario) {
	t.Helper()
	require.NoError(t, f.EmitirSinT(c))
}

var errFlujoSinRecibir = errors.New("el flujo falso no recibió el cambio")

// EmitirSinT es Emitir para usarse desde otras goroutines (no toca *testing.T).
func (f *firestoreFalso) EmitirSinT(c outbound.CambioUsuario) error {
	deadline := time.Now().Add(5 * time.Second)
	for f.actual() == nil {
		if time.Now().After(deadline) {
			return errFlujoSinRecibir
		}
		time.Sleep(time.Millisecond)
	}
	ch := f.actual()
	e := entrega{cambio: c, hecho: make(chan struct{})}
	select {
	case ch <- e:
	case <-time.After(5 * time.Second):
		return errFlujoSinRecibir
	}
	<-e.hecho
	return nil
}

// Caer termina el flujo abierto con un error.
func (f *firestoreFalso) Caer(t *testing.T, err error) {
	t.Helper()
	ch := f.esperarFlujo(t)
	e := entrega{fin: err, hecho: make(chan struct{})}
	ch <- e
	<-e.hecho
	f.mu.Lock()
	f.flujo = nil
	f.mu.Unlock()
}

func (f *firestoreFalso) esperarFlujo(t *testing.T) chan entrega {
	t.Helper()
	require.Eventually(t, func() bool { return f.actual() != nil }, 5*time.Second, time.Millisecond, "el oyente no abrió el flujo")
	return f.actual()
}

// ---- repositorio en memoria ----

type almacen struct {
	eventos []*domain.EventoDeSemana
	version int
	espejo  domain.Espejo
	creado  time.Time
}

type repoFalso struct {
	mu              sync.Mutex
	cals            map[string]*almacen
	guardados       int
	errGuardar      []error // uno por llamada a Guardar, en orden; nil = bien
	llamadasGuardar int
	errBuscar       error
}

func nuevoRepo() *repoFalso { return &repoFalso{cals: map[string]*almacen{}} }

func (r *repoFalso) Obtener(_ context.Context, uid string) (*domain.CalendarioDeSemanas, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.cals[uid]
	if !ok {
		return nil, domain.ErrCalendarNotFound
	}
	rep, err := domain.ReproducirBitacora(uid, a.eventos)
	if err != nil {
		return nil, err
	}
	var semanas []*domain.Semana
	for s := range rep.Semanas() {
		semanas = append(semanas, s)
	}
	return domain.HydrateCalendario(domain.HydrateCalendarioParams{
		UID: uid, Version: rep.Version(), UltimaSecuencia: rep.UltimaSecuencia(), SemanaVigenteID: rep.SemanaVigenteID(),
		EstadoUsuario: domain.UsuarioActivo, Espejo: a.espejo, CreatedAt: a.creado, UpdatedAt: rep.UpdatedAt(), Semanas: semanas,
	}), nil
}

func (r *repoFalso) Guardar(_ context.Context, c *domain.CalendarioDeSemanas) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.llamadasGuardar++
	if n := r.llamadasGuardar; n <= len(r.errGuardar) && r.errGuardar[n-1] != nil {
		return r.errGuardar[n-1]
	}
	a, ok := r.cals[c.UID()]
	if c.EsNuevo() {
		if ok {
			return apperror.NewConflict("firebird_unique_violation", "ya existe")
		}
		a = &almacen{creado: c.CreatedAt()}
		r.cals[c.UID()] = a
	} else if !ok || a.version != c.VersionBase() {
		return domain.ErrCalendarVersionConflict
	}
	for _, e := range c.PendingEventos() {
		for _, otro := range r.cals {
			for _, x := range otro.eventos {
				if x.ID() == e.ID() {
					return apperror.NewConflict("firebird_unique_violation", "evento duplicado")
				}
			}
		}
		a.eventos = append(a.eventos, e)
	}
	a.version, a.espejo = c.Version(), c.Espejo()
	r.guardados++
	return nil
}

func (r *repoFalso) Eventos(_ context.Context, uid string) ([]*domain.EventoDeSemana, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a, ok := r.cals[uid]; ok {
		return append([]*domain.EventoDeSemana(nil), a.eventos...), nil
	}
	return nil, nil
}

func (r *repoFalso) BuscarEvento(_ context.Context, id uuid.UUID) (*domain.EventoDeSemana, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.errBuscar != nil {
		return nil, r.errBuscar
	}
	for _, a := range r.cals {
		for _, e := range a.eventos {
			if e.ID() == id {
				return e, nil
			}
		}
	}
	return nil, domain.ErrEventNotFound
}

// ---- ayudas de aserción ----

func (r *repoFalso) EventosDe(uid string) []*domain.EventoDeSemana {
	ev, _ := r.Eventos(context.Background(), uid)
	return ev
}

func (r *repoFalso) TotalEventos() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, a := range r.cals {
		n += len(a.eventos)
	}
	return n
}

func (r *repoFalso) Calendarios() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.cals) }

func (r *repoFalso) Cal(t *testing.T, uid string) *domain.CalendarioDeSemanas {
	t.Helper()
	c, err := r.Obtener(context.Background(), uid)
	require.NoError(t, err)
	return c
}

func (r *repoFalso) Guardados() int { r.mu.Lock(); defer r.mu.Unlock(); return r.guardados }

func tipos(evs []*domain.EventoDeSemana) []string {
	out := make([]string, len(evs))
	for i, e := range evs {
		out[i] = string(e.Tipo())
	}
	return out
}

// ---- log capturable ----

type logSeguro struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logSeguro) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}
func (l *logSeguro) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.buf.String() }

func nuevoLog() (*slog.Logger, *logSeguro) {
	l := &logSeguro{}
	return slog.New(slog.NewTextHandler(l, &slog.HandlerOptions{Level: slog.LevelDebug})), l
}

var errBoom = errors.New("boom")

func uids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("uid-%03d", i)
	}
	sort.Strings(out)
	return out
}

// EsperasDelOyente son las esperas que NO son el intervalo del barrido.
func (tm *temporizador) EsperasDelOyente() []time.Duration {
	var out []time.Duration
	for _, d := range tm.Esperas() {
		if d != app.IntervaloBarridoPorDefecto {
			out = append(out, d)
		}
	}
	return out
}
