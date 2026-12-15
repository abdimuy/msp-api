//nolint:misspell // cobranza vocabulary is Spanish per project convention.
package app

// White-box tests for the changelog purge loop (E-COB-064, E-COB-065). They
// drive pruneChangelogs directly with a scripted repo and a clock that moves
// only when the test says so, so no goroutine or real time is involved.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
)

// pruneCall is one DeleteBatchOlderThan invocation as the repo saw it.
type pruneCall struct {
	cutoff    time.Time
	afterSeq  int64
	batchSize int
}

// pruneStep is one scripted answer of scriptedPruneRepo.
type pruneStep struct {
	batch outbound.ChangelogPruneBatch
	err   error
}

// scriptedPruneRepo answers DeleteBatchOlderThan from a script and records
// the arguments. Past the end of the script it answers Found=false. onCall,
// when set, runs before answering (the tests use it to move the clock).
type scriptedPruneRepo struct {
	mu     sync.Mutex
	steps  []pruneStep
	calls  []pruneCall
	onCall func()
}

func (s *scriptedPruneRepo) Since(context.Context, int64, int64, int) ([]outbound.ChangelogEntry, error) {
	return nil, nil
}

func (s *scriptedPruneRepo) MaxSeqID(context.Context, int64) (int64, error) { return 0, nil }

func (s *scriptedPruneRepo) DeleteBatchOlderThan(_ context.Context, cutoff time.Time, afterSeq int64, batchSize int) (outbound.ChangelogPruneBatch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.onCall != nil {
		s.onCall()
	}
	s.calls = append(s.calls, pruneCall{cutoff: cutoff, afterSeq: afterSeq, batchSize: batchSize})
	i := len(s.calls) - 1
	if i >= len(s.steps) {
		return outbound.ChangelogPruneBatch{}, nil
	}
	return s.steps[i].batch, s.steps[i].err
}

func (s *scriptedPruneRepo) afterSeqs() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]int64, len(s.calls))
	for i, c := range s.calls {
		out[i] = c.afterSeq
	}
	return out
}

var (
	_ outbound.PagosChangelogRepo  = (*scriptedPruneRepo)(nil)
	_ outbound.SaldosChangelogRepo = (*scriptedPruneRepo)(nil)
)

// steppingClock returns the same instant until advance is called.
type steppingClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *steppingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *steppingClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// lote is shorthand for a found batch.
func lote(upper int64, deleted int) pruneStep {
	return pruneStep{batch: outbound.ChangelogPruneBatch{Found: true, UpperSeq: upper, Deleted: deleted}}
}

// newPruneReconciler builds a Reconciler that only has the pagos changelog
// wired, a JSON logger into buf, and the given budget and batch size.
func newPruneReconciler(clock outbound.Clock, pagos outbound.PagosChangelogRepo, budget time.Duration, buf *bytes.Buffer) *Reconciler {
	return NewReconciler(ReconcilerDeps{
		PagosChangelogRepo: pagos,
		Clock:              clock,
		Logger:             slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Config: ReconcilerConfig{
			ChangelogRetentionDays:  7,
			ChangelogPruneBatchSize: 5_000,
			ChangelogPruneBudget:    budget,
		},
	})
}

// pruneLogLines decodes every JSON log line whose msg starts with
// "cobranza.changelog_prune".
func pruneLogLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m), line)
		if msg, _ := m["msg"].(string); strings.HasPrefix(msg, "cobranza.changelog_prune") {
			out = append(out, m)
		}
	}
	return out
}

// TestPruneChangelogs_E_COB_065_TerminaCuandoNoHayTope: the pass runs batches
// until the repo answers Found=false, adds up what each deleted, reports
// pending=false, and every batch starts strictly above the previous upper
// bound. The afterSeq sequence is the guard against dropping the lower bound
// (mutation: always passing 0 turns this red).
func TestPruneChangelogs_E_COB_065_TerminaCuandoNoHayTope(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	repo := &scriptedPruneRepo{steps: []pruneStep{lote(5_100, 5_000), lote(10_400, 5_000), lote(12_000, 1_200)}}
	buf := &bytes.Buffer{}
	r := newPruneReconciler(&steppingClock{now: now}, repo, 90*time.Second, buf)

	r.pruneChangelogs(context.Background())

	assert.Equal(t, []int64{0, 5_100, 10_400, 12_000}, repo.afterSeqs(),
		"cada lote arranca en el tope del anterior; el cuarto no encuentra nada")
	for _, c := range repo.calls {
		assert.Equal(t, now.Add(-7*24*time.Hour), c.cutoff, "el conjunto sigue siendo COMMIT_AT < ahora - 7 días")
		assert.Equal(t, 5_000, c.batchSize)
	}

	lines := pruneLogLines(t, buf)
	require.Len(t, lines, 1)
	assert.Equal(t, "cobranza.changelog_pruned", lines[0]["msg"])
	assert.Equal(t, "INFO", lines[0]["level"])
	assert.EqualValues(t, 11_200, lines[0]["deleted"])
	assert.EqualValues(t, 3, lines[0]["batches"])
	assert.Equal(t, false, lines[0]["pending"])
	assert.EqualValues(t, 0, lines[0]["floor_seq_from"])
	assert.EqualValues(t, 12_000, lines[0]["floor_seq_to"])
	assert.Contains(t, lines[0], "duration_ms")
}

// TestPruneChangelogs_E_COB_065_PresupuestoCortaYLaSiguientePasadaContinua:
// when the budget runs out the pass stops with pending=true, and the next
// pass picks up at the floor the first one reached instead of walking from 0.
func TestPruneChangelogs_E_COB_065_PresupuestoCortaYLaSiguientePasadaContinua(t *testing.T) {
	t.Parallel()

	clock := &steppingClock{now: time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)}
	repo := &scriptedPruneRepo{steps: []pruneStep{
		lote(100, 50), lote(200, 50), lote(300, 50), // pass 1: budget ends after these
		lote(400, 50), // pass 2
	}}
	// Each batch "takes" 40 s: after the third one 120 s >= 90 s have elapsed.
	repo.onCall = func() { clock.advance(40 * time.Second) }
	buf := &bytes.Buffer{}
	r := newPruneReconciler(clock, repo, 90*time.Second, buf)

	r.pruneChangelogs(context.Background())
	assert.Equal(t, []int64{0, 100, 200}, repo.afterSeqs(), "el presupuesto corta tras el tercer lote")

	r.pruneChangelogs(context.Background())
	assert.Equal(t, []int64{0, 100, 200, 300, 400}, repo.afterSeqs(),
		"la segunda pasada sigue desde el tope 300, no desde 0")

	lines := pruneLogLines(t, buf)
	require.Len(t, lines, 2)
	assert.Equal(t, true, lines[0]["pending"], "la primera pasada quedó pendiente")
	assert.EqualValues(t, 150, lines[0]["deleted"])
	assert.EqualValues(t, 3, lines[0]["batches"])
	assert.EqualValues(t, 120_000, lines[0]["duration_ms"])
	assert.Equal(t, false, lines[1]["pending"], "la segunda terminó")
	assert.EqualValues(t, 300, lines[1]["floor_seq_from"])
}

// TestPruneChangelogs_E_COB_065_ElPrimerLoteSiempreCorre: a budget already
// spent (or tiny) still runs one batch, so a pass always makes progress.
func TestPruneChangelogs_E_COB_065_ElPrimerLoteSiempreCorre(t *testing.T) {
	t.Parallel()

	clock := &steppingClock{now: time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)}
	repo := &scriptedPruneRepo{steps: []pruneStep{lote(100, 10), lote(200, 10)}}
	repo.onCall = func() { clock.advance(time.Hour) }
	buf := &bytes.Buffer{}
	r := newPruneReconciler(clock, repo, time.Nanosecond, buf)

	r.pruneChangelogs(context.Background())

	assert.Equal(t, []int64{0}, repo.afterSeqs())
	assert.Equal(t, true, pruneLogLines(t, buf)[0]["pending"])
}

// TestPruneChangelogs_E_COB_065_ErrorAMitadConservaLoBorradoYLoReporta: a
// batch that fails ends the pass with a WARN that reports what the committed
// batches deleted; the floor stays at the last committed batch, and the next
// pass retries from there.
func TestPruneChangelogs_E_COB_065_ErrorAMitadConservaLoBorradoYLoReporta(t *testing.T) {
	t.Parallel()

	boom := errors.New("firebird_timeout: la base de datos no respondió a tiempo")
	repo := &scriptedPruneRepo{steps: []pruneStep{lote(100, 40), lote(200, 60), {err: boom}, lote(300, 5)}}
	buf := &bytes.Buffer{}
	r := newPruneReconciler(&steppingClock{now: time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)}, repo, 90*time.Second, buf)

	r.pruneChangelogs(context.Background())
	assert.Equal(t, []int64{0, 100, 200}, repo.afterSeqs())

	lines := pruneLogLines(t, buf)
	require.Len(t, lines, 1)
	assert.Equal(t, "cobranza.changelog_prune_failed", lines[0]["msg"])
	assert.Equal(t, "WARN", lines[0]["level"])
	assert.EqualValues(t, 100, lines[0]["deleted"], "lo que borraron los lotes confirmados se reporta")
	assert.EqualValues(t, 2, lines[0]["batches"])
	assert.Equal(t, true, lines[0]["pending"])
	assert.EqualValues(t, 200, lines[0]["floor_seq_to"])
	assert.Contains(t, lines[0]["error"], "firebird_timeout")

	r.pruneChangelogs(context.Background())
	assert.Equal(t, []int64{0, 100, 200, 200, 300}, repo.afterSeqs(),
		"la siguiente pasada reintenta desde el último tope confirmado")
}

// TestPruneChangelogs_E_COB_065_UnErrorEnPagosNoImpideSaldos: the tables are
// independent; a failing pagos pass still lets saldos run.
func TestPruneChangelogs_E_COB_065_UnErrorEnPagosNoImpideSaldos(t *testing.T) {
	t.Parallel()

	pagos := &scriptedPruneRepo{steps: []pruneStep{{err: errors.New("boom")}}}
	saldos := &scriptedPruneRepo{steps: []pruneStep{lote(10, 10)}}
	buf := &bytes.Buffer{}
	r := NewReconciler(ReconcilerDeps{
		PagosChangelogRepo:  pagos,
		SaldosChangelogRepo: saldos,
		Clock:               &steppingClock{now: time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)},
		Logger:              slog.New(slog.NewJSONHandler(buf, nil)),
		Config:              ReconcilerConfig{ChangelogRetentionDays: 7},
	})

	r.pruneChangelogs(context.Background())

	assert.Equal(t, []int64{0, 10}, saldos.afterSeqs())
	lines := pruneLogLines(t, buf)
	require.Len(t, lines, 2)
	assert.Equal(t, "pagos", lines[0]["kind"])
	assert.Equal(t, "cobranza.changelog_prune_failed", lines[0]["msg"])
	assert.Equal(t, "saldos", lines[1]["kind"])
	assert.Equal(t, "cobranza.changelog_pruned", lines[1]["msg"])
}

// TestPruneChangelogs_E_COB_065_UnTopeQueNoAvanzaEsError: a repo answering an
// upper bound at or below the floor would loop until the budget; the pass
// stops at once with an error instead.
func TestPruneChangelogs_E_COB_065_UnTopeQueNoAvanzaEsError(t *testing.T) {
	t.Parallel()

	repo := &scriptedPruneRepo{steps: []pruneStep{lote(100, 1), lote(100, 0)}}
	buf := &bytes.Buffer{}
	r := newPruneReconciler(&steppingClock{now: time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)}, repo, 90*time.Second, buf)

	r.pruneChangelogs(context.Background())

	assert.Len(t, repo.afterSeqs(), 2)
	lines := pruneLogLines(t, buf)
	require.Len(t, lines, 1)
	assert.Equal(t, "cobranza.changelog_prune_failed", lines[0]["msg"])
	assert.Contains(t, lines[0]["error"], "did not advance")
	assert.EqualValues(t, 100, lines[0]["floor_seq_to"])
}

// TestPruneChangelogs_E_COB_065_CtxCanceladoNoEmiteLotes: a cancelled context
// (Stop) ends the pass before issuing a batch.
func TestPruneChangelogs_E_COB_065_CtxCanceladoNoEmiteLotes(t *testing.T) {
	t.Parallel()

	repo := &scriptedPruneRepo{steps: []pruneStep{lote(100, 1)}}
	buf := &bytes.Buffer{}
	r := newPruneReconciler(&steppingClock{now: time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)}, repo, 90*time.Second, buf)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	r.pruneChangelogs(ctx)

	assert.Empty(t, repo.afterSeqs())
	assert.Equal(t, "cobranza.changelog_prune_failed", pruneLogLines(t, buf)[0]["msg"])
}
