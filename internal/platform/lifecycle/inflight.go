package lifecycle

import (
	"sort"
	"sync"
	"time"
)

// Phase names which lifecycle hook a component is running.
type Phase string

// Lifecycle phases tracked by InFlight.
const (
	PhaseStart Phase = "start"
	PhaseStop  Phase = "stop"
)

// InFlightHook is a component whose Start or Stop hook was entered through
// Append and has not returned yet.
type InFlightHook struct {
	Component string
	Phase     Phase
	Elapsed   time.Duration
}

type inflightKey struct {
	component string
	phase     Phase
}

// inflight records which hooks registered via Append are running right now.
// fx abandons a hook that outlives its StartTimeout without saying which one
// it was waiting on; this registry is what lets the boot failure name it.
// Process-wide on purpose: Append is called from dozens of wiring functions
// and there is exactly one fx app per process.
var inflight = struct {
	mu      sync.Mutex
	entries map[inflightKey]time.Time
}{entries: map[inflightKey]time.Time{}}

func markEntered(component string, phase Phase) {
	inflight.mu.Lock()
	defer inflight.mu.Unlock()
	inflight.entries[inflightKey{component: component, phase: phase}] = time.Now()
}

func markReturned(component string, phase Phase) {
	inflight.mu.Lock()
	defer inflight.mu.Unlock()
	delete(inflight.entries, inflightKey{component: component, phase: phase})
}

// InFlight returns the components whose Start or Stop hook has been entered
// but has not returned, oldest first.
func InFlight() []InFlightHook {
	inflight.mu.Lock()
	defer inflight.mu.Unlock()
	now := time.Now()
	out := make([]InFlightHook, 0, len(inflight.entries))
	for k, since := range inflight.entries {
		out = append(out, InFlightHook{Component: k.component, Phase: k.phase, Elapsed: now.Sub(since)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Elapsed > out[j].Elapsed })
	return out
}
