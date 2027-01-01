package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A material-change update goes out moments before the weekly reminder
// is due. The update told the incident in full, so "still open" does
// not follow seconds later: the next reminder counts from the update.
func TestReminderCountsFromTheLastUpdate(t *testing.T) {
	r, start := announcedRig(t)
	due := start.Add(RemindEvery)
	// The pod is also killed for memory 20s before the reminder is due.
	r.raise(due.Add(-20*time.Second), sig(entity(kube.KindPod, "service-a"),
		reasons.OOMKilled, detection.Critical))
	var got []string
	var updated, reminded time.Time
	end := due.Add(RemindEvery + time.Hour)
	for now := due.Add(-20 * time.Second); now.Before(end); now =
		now.Add(10 * time.Second) {
		for _, d := range r.tick(now) {
			got = append(got, now.Sub(start).String()+" "+string(d.Reason))
			if d.Reason == ReasonMaterialChange {
				updated = now
			}
			if d.Reason != ReasonReminder {
				continue
			}
			reminded = now
			if now.Sub(updated) < RemindEvery {
				t.Errorf("reminder %v after the update: %v",
					now.Sub(updated), got)
			}
		}
	}
	if updated.IsZero() || reminded.IsZero() {
		t.Errorf("want the update, then a reminder a week later: %v", got)
	}
}
