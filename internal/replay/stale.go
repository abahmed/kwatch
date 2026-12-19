package replay

import (
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// StaleWindow is a span of simulated time in which the watches of some
// kinds were stale: the informers lost their connection at From and
// listed again at To, so the cache held what was true before From and
// nothing said it still was. The engine reads it as the production
// source does (kube.Source.Fresh): a kind is fresh outside the window
// and not fresh inside it. Hand its Fresh method to the detection
// registry (Registry.SetFresh) and to the incident configuration's
// verifiability; Run binds the window to the simulated clock.
//
// A nil *StaleWindow never reports a stale kind, so a replay without
// one behaves as before.
type StaleWindow struct {
	// From is when the watch stopped getting through; To is when a
	// list got through again (the window excludes To).
	From, To time.Time
	// Kinds are the stale kinds; none means every kind.
	Kinds []inventory.Kind

	mu  sync.Mutex
	now func() time.Time
}

// bind gives the window the clock it reads the time from.
func (w *StaleWindow) bind(now func() time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now = now
}

// Fresh reports whether kind's watch gets through at the simulated
// time now. It is true before Run binds a clock.
func (w *StaleWindow) Fresh(kind inventory.Kind) bool {
	if w == nil {
		return true
	}
	w.mu.Lock()
	now := w.now
	w.mu.Unlock()
	if now == nil || !w.covers(kind) {
		return true
	}
	at := now()
	return at.Before(w.From) || !at.Before(w.To)
}

// covers reports whether the window applies to kind.
func (w *StaleWindow) covers(kind inventory.Kind) bool {
	if len(w.Kinds) == 0 {
		return true
	}
	for _, k := range w.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// Resynced lists the time the watches got through again once the
// simulated clock reached To, for pipeline.Dependencies.Resynced. A nil
// window has none.
func (w *StaleWindow) Resynced() []time.Time {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	now := w.now
	w.mu.Unlock()
	if now == nil || now().Before(w.To) {
		return nil
	}
	return []time.Time{w.To}
}
