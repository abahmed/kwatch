package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// returnedAfter is a failing-again update whose incident opened gap
// after its last occurrence recovered, that occurrence worded as
// fixWhat.
func returnedAfter(gap time.Duration, fixWhat string) incident.Decision {
	p := podCrash(incident.Notify)
	p.Opened = writerNow
	p.History = []incident.Occurrence{{
		Opened:   writerNow.Add(-gap - 20*time.Minute),
		Resolved: writerNow.Add(-gap), Heard: true, FixWhat: fixWhat}}
	return incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain}
}

func TestWriteFailingAgainSaysWhetherTheRecoveryHeld(t *testing.T) {
	tests := []struct {
		name    string
		gap     time.Duration
		fixWhat string
		want    string
	}{
		{"back inside the window", 12 * time.Minute,
			"deploy of commit f00d12 to api",
			"is failing again 12 minutes after it recovered. The deploy " +
				"of commit f00d12 to api did not hold."},
		{"its node was replaced", 12 * time.Minute, "node replaced",
			"is failing again 12 minutes after it recovered. The failure " +
				"came back after its node was replaced."},
		{"no recorded change", 12 * time.Minute, "",
			"is failing again 12 minutes after it recovered."},
		{"back after the window", 45 * time.Minute, "rollback", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := returnedAfter(tt.gap, tt.fixWhat)
			msg := Writer{}.Write(d,
				writerNow.Add(time.Minute))
			if tt.want == "" {
				assert.NotContains(t, msg.Note, "after it recovered")
				assert.NotContains(t, msg.Note, "did not hold")
				return
			}
			assert.Contains(t, msg.Note, tt.want)
			if tt.fixWhat == "" {
				assert.NotContains(t, msg.Note, "did not hold")
			}
		})
	}
}

func TestWriteFailingAgainNamesWhoUndidTheFix(t *testing.T) {
	for actor, want := range map[string]string{
		"bob": "bob undid the rollback to revision 13 at ",
		"":    "The rollback to revision 13 was undone at ",
	} {
		d := returnedAfter(12*time.Minute, "rollback to revision 13")
		for key, member := range d.Incident.Members {
			member.Since = writerNow
			d.Incident.Members[key] = member
		}
		on := inventory.EntityID{Kind: kube.KindDeployment,
			Namespace: "shop", Name: "api"}
		rollout := func(ago time.Duration, from, to string) inventory.Change {
			return inventory.Change{Entity: on, At: writerNow.Add(-ago),
				Actor: actor, Fields: []inventory.FieldChange{{
					Path:   "spec.template.spec.containers[app].image",
					Before: from, After: to}}}
		}
		fix := rollout(15*time.Minute, "api:2", "api:1")
		d.Incident.History[0].Ended = incident.EndedByChange(fix)
		d.Incident.Journal.Changes = []inventory.Change{
			rollout(2*time.Minute, "api:1", "api:2")}
		msg := Writer{}.Write(d, writerNow.Add(time.Minute))
		assert.Contains(t, msg.Note, want)
		assert.NotContains(t, msg.Note, "did not hold")
	}
}
