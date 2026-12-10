package alertmanager

import (
	"sync"
	"time"
)

// maxActivity bounds the alerts shown on the Activity page.
const maxActivity = 200

// ActivityKind is the kind the dashboard shows for these rows.
const ActivityKind = "Alertmanager alert"

// Activity is one alert that found no workload (or was skipped).
type Activity struct {
	At          time.Time
	Alertname   string
	Reason      string
	Fingerprint string
}

// Status is what /api/status reports about the receiver.
type Status struct {
	Enabled        bool      `json:"enabled"`
	LastReceivedAt time.Time `json:"lastReceivedAt,omitzero"`
	Received24h    int       `json:"received24h"`
	Unmatched24h   int       `json:"unmatched24h"`
	Skipped24h     int       `json:"skipped24h"`
}

type sighting struct {
	at        time.Time
	unmatched bool
	skipped   bool
}

// Tracker holds the receiver's counters and recent no-workload alerts.
// It is safe for concurrent use.
type Tracker struct {
	mu       sync.Mutex
	now      func() time.Time
	enabled  bool
	last     time.Time
	seen     []sighting
	activity []Activity
}

// NewTracker builds a tracker on the injected clock.
func NewTracker(now func() time.Time) *Tracker {
	return &Tracker{now: now}
}

// SetEnabled records whether the listener is running.
func (t *Tracker) SetEnabled(on bool) {
	t.mu.Lock()
	t.enabled = on
	t.mu.Unlock()
}

// heartbeat notes an accepted request (a Watchdog counts).
func (t *Tracker) heartbeat() {
	t.mu.Lock()
	t.last = t.now()
	t.mu.Unlock()
}

// note counts one received alert.
func (t *Tracker) note(unmatched, skipped bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	t.last = now
	t.seen = append(t.seen, sighting{now, unmatched, skipped})
	t.trim(now)
}

func (t *Tracker) trim(now time.Time) {
	i := 0
	for i < len(t.seen) && now.Sub(t.seen[i].at) > 24*time.Hour {
		i++
	}
	t.seen = t.seen[i:]
	if over := len(t.seen) - 100000; over > 0 {
		t.seen = t.seen[over:]
	}
}

// AddActivity records a no-workload or skipped alert, newest first.
func (t *Tracker) AddActivity(a Activity) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.activity = append([]Activity{a}, t.activity...)
	if len(t.activity) > maxActivity {
		t.activity = t.activity[:maxActivity]
	}
}

// Status returns the counters.
func (t *Tracker) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.trim(t.now())
	s := Status{Enabled: t.enabled, LastReceivedAt: t.last}
	for _, e := range t.seen {
		s.Received24h++
		if e.unmatched {
			s.Unmatched24h++
		}
		if e.skipped {
			s.Skipped24h++
		}
	}
	return s
}

// Activity returns the recent no-workload alerts, newest first.
func (t *Tracker) Activity() []Activity {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Activity(nil), t.activity...)
}
