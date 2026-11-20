package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ─── Fixed test time ────────────────────────────────────────────────────────

var fixedNow = time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)

// ─── fakeClock ──────────────────────────────────────────────────────────────

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }

// ─── fakeVisitasRepo ────────────────────────────────────────────────────────

// fakeVisitasRepo is an in-memory stand-in for outbound.VisitasRepo. Insert
// and FindByID errors are injectable so tests can drive every branch of
// RegistrarVisita without a real Firebird connection.
type fakeVisitasRepo struct {
	byID map[uuid.UUID]*domain.Visita

	insertErr          error // when non-nil, Insert returns this error instead of storing
	findByIDErr        error // when non-nil, FindByID returns this error instead of looking up
	findExistingIDsErr error // when non-nil, FindExistingIDs returns this error instead of looking up

	insertCalls          int
	findByIDCalls        int
	findExistingIDsCalls int

	// rellenos cuenta las llamadas a RellenarCompromiso y
	// ultimoRellenoBloques cuántos bloques trajo la última (1 o 2).
	rellenos             int
	ultimoRellenoBloques int
	// antesDeRellenar corre al entrar a RellenarCompromiso, antes del
	// compare-and-set: simula otro reenvío que rellenó en medio.
	antesDeRellenar func(r *fakeVisitasRepo)
	// rellenoSinEfecto hace que el compare-and-set afecte 0 filas sin cambiar
	// la fila: la forma de una columna no vacía que el dominio leyó nula.
	rellenoSinEfecto bool
	// ocultarLecturas hace que las primeras N llamadas a FindByID respondan
	// ErrVisitaNoEncontrada aunque la fila exista: la forma de una petición
	// concurrente que confirma entre la lectura previa y el Insert.
	ocultarLecturas       int
	aplicarUbicacionCalls int
}

func newFakeVisitasRepo() *fakeVisitasRepo {
	return &fakeVisitasRepo{byID: make(map[uuid.UUID]*domain.Visita)}
}

func (r *fakeVisitasRepo) Insert(_ context.Context, v *domain.Visita) error {
	r.insertCalls++
	if r.insertErr != nil {
		return r.insertErr
	}
	// Same contract as the real repo: a duplicate ID is ErrVisitaYaExiste
	// and the stored row is left untouched.
	if _, ok := r.byID[v.ID()]; ok {
		return domain.ErrVisitaYaExiste
	}
	r.byID[v.ID()] = v
	return nil
}

// RellenarCompromiso mirrors the real compare-and-set: each block is written
// only when the stored one is nil, and the count of blocks written is
// returned (the real repo returns rows affected, one UPDATE per block).
func (r *fakeVisitasRepo) RellenarCompromiso(_ context.Context, id uuid.UUID, p *domain.Promesa, c *domain.Cita) (int64, error) {
	r.rellenos++
	r.ultimoRellenoBloques = 0
	if p != nil {
		r.ultimoRellenoBloques++
	}
	if c != nil {
		r.ultimoRellenoBloques++
	}
	if r.antesDeRellenar != nil {
		r.antesDeRellenar(r)
	}
	v, ok := r.byID[id]
	if !ok || r.rellenoSinEfecto {
		return 0, nil
	}
	prom, cita := v.Promesa(), v.Cita()
	var n int64
	if p != nil && prom == nil {
		prom = p
		n++
	}
	if c != nil && cita == nil {
		cita = c
		n++
	}
	if n > 0 {
		r.byID[id] = conBloques(v, prom, cita)
	}
	return n, nil
}

// conBloques rebuilds v with the given blocks, the way a re-read of the row
// would return it after an UPDATE.
func conBloques(v *domain.Visita, p *domain.Promesa, c *domain.Cita) *domain.Visita {
	return domain.RehydrateVisita(domain.RehydrateVisitaParams{
		ID:             v.ID(),
		Cobrador:       v.Cobrador(),
		CobradorID:     v.CobradorID(),
		Fecha:          v.Fecha(),
		FormaCobroID:   v.FormaCobroID(),
		Lat:            v.Lat(),
		Lng:            v.Lng(),
		Nota:           v.Nota(),
		TipoVisita:     v.TipoVisita().String(),
		ZonaClienteID:  v.ZonaClienteID(),
		ClienteID:      v.ClienteID(),
		ImpteDoctoCCID: v.ImpteDoctoCCID(),
		Promesa:        p,
		Cita:           c,
		UpdatedAt:      v.UpdatedAt(),
		CreatedBy:      v.CreatedBy(),
	})
}

func (r *fakeVisitasRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.Visita, error) {
	r.findByIDCalls++
	if r.findByIDErr != nil {
		return nil, r.findByIDErr
	}
	if r.ocultarLecturas > 0 {
		r.ocultarLecturas--
		return nil, domain.ErrVisitaNoEncontrada
	}
	v, ok := r.byID[id]
	if !ok {
		return nil, domain.ErrVisitaNoEncontrada
	}
	return v, nil
}

// FindExistingIDs mirrors visitasfb.Repo.FindExistingIDs against the
// in-memory store: only ids present in byID come back, in no particular
// order, deduplicated — a SQL "WHERE ID IN (...)" answers once per matching
// row regardless of how many times a value repeats in the list, and the
// fake preserves that contract rather than the caller's raw slice — and an
// empty ids slice short-circuits to an empty slice without touching
// findExistingIDsErr.
func (r *fakeVisitasRepo) FindExistingIDs(_ context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	r.findExistingIDsCalls++
	if r.findExistingIDsErr != nil {
		return nil, r.findExistingIDsErr
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		if _, ok := r.byID[id]; ok {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out, nil
}

// ─── Test helpers ───────────────────────────────────────────────────────────

// validInput returns a RegistrarVisitaInput that passes domain validation,
// using realistic Mexican Spanish data. Each call mints a fresh UUID so
// multiple instances never collide by default.
func validInput() app.RegistrarVisitaInput {
	return app.RegistrarVisitaInput{
		ID:            uuid.New(),
		Cobrador:      "Ramírez García, Jorge",
		CobradorID:    42,
		Fecha:         fixedNow.Add(-time.Hour),
		FormaCobroID:  87327,
		Lat:           19.432608,
		Lng:           -99.133209,
		Nota:          "María salió, vuelve mañana",
		TipoVisita:    string(domain.TipoVisitaNoSeEncontraba),
		ZonaClienteID: 7,
		ClienteID:     11486,
	}
}

// ─── Tests ──────────────────────────────────────────────────────────────────

// TestRegistrarVisita_HappyPath verifies that a fresh, valid input builds and
// stores a Visita, and the returned aggregate reflects every input field.
func TestRegistrarVisita_HappyPath(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	by := uuid.New()
	in := validInput()

	got, err := svc.RegistrarVisita(context.Background(), in, by)

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, in.ID, got.ID())
	assert.Equal(t, in.Cobrador, got.Cobrador())
	assert.Equal(t, in.CobradorID, got.CobradorID())
	assert.True(t, in.Fecha.Equal(got.Fecha()))
	assert.Equal(t, in.FormaCobroID, got.FormaCobroID())
	assert.InDelta(t, in.Lat, got.Lat(), 0)
	assert.InDelta(t, in.Lng, got.Lng(), 0)
	assert.Equal(t, in.Nota, got.Nota())
	assert.Equal(t, in.TipoVisita, got.TipoVisita().String())
	assert.Equal(t, in.ZonaClienteID, got.ZonaClienteID())
	assert.Equal(t, in.ClienteID, got.ClienteID())
	assert.Nil(t, got.ImpteDoctoCCID())

	assert.Equal(t, 1, repo.insertCalls, "Insert must be called exactly once")
	assert.Equal(t, 0, repo.findByIDCalls, "FindByID must not be called on the happy path")

	stored, ok := repo.byID[in.ID]
	require.True(t, ok, "the visita must have been persisted in the fake repo")
	assert.Equal(t, got, stored)
}

// TestRegistrarVisita_HappyPath_WithImpteDoctoCCID verifies the optional
// pointer field round-trips through the service when set.
func TestRegistrarVisita_HappyPath_WithImpteDoctoCCID(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	in := validInput()
	impte := 789012
	in.ImpteDoctoCCID = &impte

	got, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.NoError(t, err)
	require.NotNil(t, got.ImpteDoctoCCID())
	assert.Equal(t, impte, *got.ImpteDoctoCCID())
}

// TestRegistrarVisita_IdempotentReplay verifies that when Insert reports
// ErrVisitaYaExiste (duplicate ID), RegistrarVisita returns the already-stored
// visita via FindByID instead of propagating the conflict.
func TestRegistrarVisita_IdempotentReplay(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	repo.insertErr = domain.ErrVisitaYaExiste
	in := validInput()
	existing, err := domain.NewVisita(domain.CrearVisitaParams{
		ID:             in.ID,
		Cobrador:       in.Cobrador,
		CobradorID:     in.CobradorID,
		Fecha:          in.Fecha,
		FormaCobroID:   in.FormaCobroID,
		Lat:            in.Lat,
		Lng:            in.Lng,
		Nota:           in.Nota,
		TipoVisita:     in.TipoVisita,
		ZonaClienteID:  in.ZonaClienteID,
		ClienteID:      in.ClienteID,
		ImpteDoctoCCID: in.ImpteDoctoCCID,
		CreatedBy:      uuid.New(),
		Now:            fixedNow,
	})
	require.NoError(t, err)
	repo.byID[in.ID] = existing

	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	got, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.NoError(t, err, "idempotent replay must not surface ErrVisitaYaExiste")
	require.NotNil(t, got)
	assert.Equal(t, existing, got, "replay must return the FindByID result field-for-field")
	assert.Equal(t, 1, repo.insertCalls)
	assert.Equal(t, 1, repo.findByIDCalls, "FindByID must be called exactly once on replay")
}

// TestRegistrarVisita_IdempotentReplay_FindByIDFails verifies that if the
// FindByID fallback (on ErrVisitaYaExiste) itself fails, RegistrarVisita
// propagates that error rather than masking it.
func TestRegistrarVisita_IdempotentReplay_FindByIDFails(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	repo.insertErr = domain.ErrVisitaYaExiste
	wantErr := errors.New("boom: findByID broke")
	repo.findByIDErr = wantErr

	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	got, err := svc.RegistrarVisita(context.Background(), validInput(), uuid.New())

	require.Error(t, err)
	assert.Nil(t, got)
	require.ErrorIs(t, err, wantErr)
	assert.Equal(t, 1, repo.findByIDCalls)
}

// TestRegistrarVisita_DomainValidationError_PropagatesUnchanged verifies that
// an input rejected by domain.NewVisita never reaches the repo, and the
// original sentinel error is returned unchanged.
func TestRegistrarVisita_DomainValidationError_PropagatesUnchanged(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	in := validInput()
	in.ClienteID = 0 // triggers ErrVisitaClienteRequerido

	got, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.Error(t, err)
	assert.Nil(t, got)
	require.ErrorIs(t, err, domain.ErrVisitaClienteRequerido)
	assert.Equal(t, 0, repo.insertCalls, "repo must never be called when domain validation fails")
	assert.Equal(t, 0, repo.findByIDCalls)
}

// TestRegistrarVisita_DomainValidationError_FechaFutura verifies a second
// validation branch propagates unchanged too — guards against a fix that
// only special-cases one sentinel.
func TestRegistrarVisita_DomainValidationError_FechaFutura(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	in := validInput()
	in.Fecha = fixedNow.Add(72 * time.Hour) // beyond the 48h tolerance

	got, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.Error(t, err)
	assert.Nil(t, got)
	require.ErrorIs(t, err, domain.ErrVisitaFechaFutura)
	assert.Equal(t, 0, repo.insertCalls)
}

// TestRegistrarVisita_RepoNonConflictError_Propagates verifies that a repo
// error unrelated to idempotency (e.g. a connection failure) is returned
// as-is, without a FindByID fallback.
func TestRegistrarVisita_RepoNonConflictError_Propagates(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	wantErr := errors.New("boom: firebird unreachable")
	repo.insertErr = wantErr

	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	got, err := svc.RegistrarVisita(context.Background(), validInput(), uuid.New())

	require.Error(t, err)
	assert.Nil(t, got)
	require.ErrorIs(t, err, wantErr)
	assert.Equal(t, 0, repo.findByIDCalls, "FindByID must not be called for a non-conflict error")
}

// FindByIDs (E-VIS-050) se arma sobre FindByID de este mismo fake: los que
// existen, una vez cada uno.
func (r *fakeVisitasRepo) FindByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Visita, error) {
	out := []*domain.Visita{}
	vistos := map[uuid.UUID]bool{}
	for _, id := range ids {
		if vistos[id] {
			continue
		}
		vistos[id] = true
		v, err := r.FindByID(ctx, id)
		if errors.Is(err, domain.ErrVisitaNoEncontrada) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// AplicarUbicacion mirrors visitasfb.Repo.AplicarUbicacion: only a visita
// still at 0,0 changes; an unknown id is ErrVisitaNoEncontrada.
func (r *fakeVisitasRepo) AplicarUbicacion(_ context.Context, id uuid.UUID, lat, lng float64) (bool, error) {
	v, ok := r.byID[id]
	if !ok {
		return false, domain.ErrVisitaNoEncontrada
	}
	if v.Lat() != 0 || v.Lng() != 0 {
		return false, nil
	}
	r.aplicarUbicacionCalls++
	r.byID[id] = domain.RehydrateVisita(domain.RehydrateVisitaParams{
		ID: v.ID(), Cobrador: v.Cobrador(), CobradorID: v.CobradorID(), Fecha: v.Fecha(),
		FormaCobroID: v.FormaCobroID(), Lat: lat, Lng: lng, Nota: v.Nota(),
		TipoVisita: v.TipoVisita().String(), ZonaClienteID: v.ZonaClienteID(),
		ClienteID: v.ClienteID(), ImpteDoctoCCID: v.ImpteDoctoCCID(),
	})
	return true, nil
}
