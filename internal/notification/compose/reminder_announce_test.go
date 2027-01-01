package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

// A reminder that became an announcement (the first own message of an
// incident a roll-up listed hours before) still says how long the
// problem has lasted; a plain announcement does not.
func TestAnnouncedReminderSaysHowLong(t *testing.T) {
	d := runbookDecision(incident.Announce, "CrashLoopBackOff")
	d.Incident.Resolved = time.Time{}
	d.Incident.State = incident.Open
	later := d.Incident.Opened.Add(6 * time.Hour)

	plain := Writer{}.Write(d, later)
	d.Reason = incident.ReasonReminder
	reminded := Writer{}.Write(d, later)

	assert.NotContains(t, plain.Note, "six hours now")
	assert.Contains(t, reminded.Note, ", for six hours now.")
}
