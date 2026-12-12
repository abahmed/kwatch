package app

import (
	"time"

	"github.com/abahmed/kwatch/internal/notification/compose"
)

// stateWeeklySummary holds the weekly summary's own record in the state
// file.
const stateWeeklySummary = "weekly.summary"

// weeklyStateKept is how long a gap stays in the record: a window and a
// day more.
const weeklyStateKept = compose.WeeklyWindow + 24*time.Hour

// weeklyRecord is what the weekly summary remembers between runs.
type weeklyRecord struct {
	// Handled is the scheduled time of the last week that was sent or
	// skipped, so a restart or a new leader never sends a week twice.
	Handled time.Time `json:"handled,omitempty"`
	// FirstRun is when the summary first ran: the start of what kwatch
	// can say about itself.
	FirstRun time.Time `json:"firstRun,omitempty"`
	// LastTick is the last time kwatch was seen running; a longer silence
	// than weeklyMinGap on the next start is a gap.
	LastTick time.Time `json:"lastTick,omitempty"`
	// Gaps are the stretches kwatch was not running, newest last.
	Gaps []compose.WeeklyGap `json:"gaps,omitempty"`
}

// weeklyStore keeps the record.
type weeklyStore interface {
	load() (weeklyRecord, error)
	save(weeklyRecord) error
}

type diskWeeklyStore struct{ disk diskState }

func (s diskWeeklyStore) load() (weeklyRecord, error) {
	var r weeklyRecord
	_, err := s.disk.get(stateWeeklySummary, &r)
	return r, err
}

func (s diskWeeklyStore) save(r weeklyRecord) error {
	return s.disk.put(stateWeeklySummary, r)
}

// seen notes that kwatch runs at now. A silence longer than the minimum
// since the last time is recorded as a gap; gaps older than the record
// keeps are forgotten.
func (r *weeklyRecord) seen(now time.Time, minGap time.Duration) {
	if r.FirstRun.IsZero() {
		r.FirstRun = now
	}
	if !r.LastTick.IsZero() && now.Sub(r.LastTick) > minGap {
		r.Gaps = append(r.Gaps,
			compose.WeeklyGap{From: r.LastTick, To: now})
	}
	r.LastTick = now
	kept := r.Gaps[:0]
	for _, g := range r.Gaps {
		if now.Sub(g.To) <= weeklyStateKept {
			kept = append(kept, g)
		}
	}
	r.Gaps = kept
}
