package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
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
		name      string
		gap       time.Duration
		fixWhat   string
		community bool
		want      string
	}{
		{"back inside the window", 12 * time.Minute,
			"deploy of commit f00d12 to api", false,
			"is failing again 12 minutes after it recovered. The deploy " +
				"of commit f00d12 to api did not hold."},
		{"no recorded change", 12 * time.Minute, "", false,
			"is failing again 12 minutes after it recovered."},
		{"back after the window", 45 * time.Minute, "rollback", false, ""},
		{"community", 12 * time.Minute, "rollback", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := returnedAfter(tt.gap, tt.fixWhat)
			msg := Writer{Community: tt.community}.Write(d,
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
