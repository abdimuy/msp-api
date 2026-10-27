//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"context"
	"sync"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Compile-time assertion: SyncEpochRepo satisfies the outbound port.
var _ outbound.SyncEpochRepo = (*SyncEpochRepo)(nil)

// DefaultSyncEpochTTL is how long a resolved epoch is served from memory.
//
// This file is a DELIBERATE COPY of cobranza's ventfb.SyncEpochRepo (same
// query, same semantics, same cache), not an import: depguard forbids
// reaching into another module's infra, and the visitas download must not
// depend on cobranza's wiring. The semantics, from migration 000055:
//
//	epoch_efectivo(recurso, zona) = EPOCH(recurso, 0) + EPOCH(recurso, zona)
//
// missing rows count as 0. Migration 000068 seeds ('visitas', 0, 0) and
// ('tareas', 0, 0). An epoch is bumped with an UPDATE of its row — by hand or
// in a migration — whenever the WHERE or the projection of the download
// changes, including V (COBRANZA-SYNC.md §3, spec §5.4.5).
//
// 30 s is the propagation delay an operator accepts after a bump (cobranza
// measured 7 ms uncached per page against 0.0003 ms cached).
const DefaultSyncEpochTTL = 30 * time.Second

// zonaEpochGlobal is the ZONA_CLIENTE_ID of the row that applies to every
// zona (Microsip zone ids are positive).
const zonaEpochGlobal = 0

type epochKey struct {
	recurso string
	zonaID  int
}

type epochEntry struct {
	value  int
	readAt time.Time
}

// SyncEpochRepo reads MSP_CFG_SYNC_EPOCH with a small TTL cache. Bounded by
// construction: one entry per (recurso, zona).
type SyncEpochRepo struct {
	pool *firebird.Pool
	ttl  time.Duration

	mu     sync.RWMutex
	cached map[epochKey]epochEntry
}

// NewSyncEpochRepo builds a SyncEpochRepo that caches for DefaultSyncEpochTTL.
func NewSyncEpochRepo(pool *firebird.Pool) *SyncEpochRepo {
	return NewSyncEpochRepoWithTTL(pool, DefaultSyncEpochTTL)
}

// NewSyncEpochRepoWithTTL builds a SyncEpochRepo with an explicit TTL; 0
// disables the cache (tests that bump and read at once).
func NewSyncEpochRepoWithTTL(pool *firebird.Pool, ttl time.Duration) *SyncEpochRepo {
	return &SyncEpochRepo{pool: pool, ttl: ttl, cached: make(map[epochKey]epochEntry)}
}

// Efectivo returns the effective epoch of (recurso, zonaID): global row +
// zona row. On a Firebird failure the last known value is served; with none,
// the error surfaces and the use case degrades to 0 (mechanism off). The
// epoch never fails a page.
func (r *SyncEpochRepo) Efectivo(ctx context.Context, recurso string, zonaID int) (int, error) {
	key := epochKey{recurso: recurso, zonaID: zonaID}
	if v, ok := r.fromCache(key); ok {
		return v, nil
	}
	epoch, err := r.query(ctx, recurso, zonaID)
	if err != nil {
		if stale, ok := r.stale(key); ok {
			return stale, nil
		}
		return 0, err
	}
	r.store(key, epoch)
	return epoch, nil
}

func (r *SyncEpochRepo) query(ctx context.Context, recurso string, zonaID int) (int, error) {
	total := 0
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, `
SELECT ZONA_CLIENTE_ID, EPOCH
FROM MSP_CFG_SYNC_EPOCH
WHERE RECURSO = ?
  AND ZONA_CLIENTE_ID IN (?, ?)`, recurso, zonaEpochGlobal, zonaID)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		total = 0
		for rows.Next() {
			var zona, epoch int
			if err := rows.Scan(&zona, &epoch); err != nil {
				return firebird.MapError(err)
			}
			// La fila global cuenta una vez aunque zonaID sea 0.
			if zona == zonaEpochGlobal || zona == zonaID {
				total += epoch
			}
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

func (r *SyncEpochRepo) fromCache(key epochKey) (int, bool) {
	if r.ttl <= 0 {
		return 0, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.cached[key]
	if !ok || time.Since(e.readAt) >= r.ttl {
		return 0, false
	}
	return e.value, true
}

func (r *SyncEpochRepo) stale(key epochKey) (int, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.cached[key]
	return e.value, ok
}

func (r *SyncEpochRepo) store(key epochKey, value int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cached[key] = epochEntry{value: value, readAt: time.Now()}
}
