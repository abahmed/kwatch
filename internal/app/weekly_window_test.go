package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// windowIncident is a told incident about deployment id that opened at
// opened and resolved 20 minutes later.
func windowIncident(id string, opened time.Time) incident.Incident {
	return incident.Incident{
		ID: id, State: incident.Resolved,
		Root:      inventory.EntityID{Kind: "Deployment", Name: id},
		Announced: opened, Opened: opened,
		Resolved: opened.Add(20 * time.Minute),
		Problem:  id + ", CrashLoopBackOff",
	}
}

// countedIn is how many of the summaries count one opened incident.
func countedIn(h *weeklyHarness) int {
	n := 0
	for _, m := range h.sent {
		if strings.Contains(m.Note, "1 incident opened") {
			n++
		}
	}
	return n
}

// A week sent late (kwatch was down at the hour and catches up) and the
// next one sent on time share no hour: an incident in between is
// counted by one of them, not both.
func TestWeeklyCatchUpAndNextWeekCountAnIncidentOnce(t *testing.T) {
	// Default schedule: Monday 09:00 UTC. kwatch is down on Monday 8
	// Dec at 09:00 and starts at 18:00; the catch-up is sent then.
	h := newHarness(utc(8, 18, 0))
	h.store.record = weeklyRecord{Handled: utc(1, 9, 0),
		FirstRun: utc(1, 0, 0), LastTick: utc(8, 17, 50)}
	h.incidents = []incident.Incident{
		windowIncident("api", utc(5, 12, 0)),
		windowIncident("worker", utc(8, 12, 0))}
	w := h.summary()
	w.check(context.Background())
	h.now = utc(15, 9, 1)
	w.check(context.Background())
	if len(h.sent) != 2 {
		t.Fatalf("%d summaries sent, want the late one and the next",
			len(h.sent))
	}
	if n := countedIn(h); n != 2 {
		t.Errorf("each incident must be counted once, in its own "+
			"week: %d summaries say one opened:\n%s\n---\n%s", n,
			h.sent[0].Note, h.sent[1].Note)
	}
}

// With a time zone that has daylight saving, the week across the clock
// change has 169 hours, and the summary counts all of them: an incident
// 30 minutes after a summary is in the next one.
func TestWeeklyWindowSpansAClockChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no zone data:", err)
	}
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 10, day, hour, minute, 0, 0, berlin)
	}
	h := newHarness(at(19, 9, 1))
	h.store.record = weeklyRecord{Handled: at(12, 9, 0).UTC(),
		FirstRun: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}
	h.incidents = []incident.Incident{
		windowIncident("api", at(19, 9, 30))}
	w := h.summary()
	w.cfg.Timezone = "Europe/Berlin"
	w.check(context.Background())
	h.now = at(26, 9, 1)
	w.check(context.Background())
	if countedIn(h) != 1 {
		t.Errorf("the incident of Mon 19 Oct 09:30 is counted by %d "+
			"summaries, want 1", countedIn(h))
	}
}
