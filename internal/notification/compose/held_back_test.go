package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

// resolveHeldAs writes the resolve of a recovered crash loop that was held
// back as h says.
func resolveHeldAs(h *incident.HeldBack) string {
	p := resolvedAfterHold(podCrash(incident.Notify))
	d := incident.Decision{Action: incident.Resolve, Incident: p,
		Reason: "healthy for 3m0s"}
	d.Facts.HeldBack = h
	return Writer{}.Write(d, writerNow.Add(time.Minute)).Note
}

func TestResolveSaysItWasSilenced(t *testing.T) {
	note := resolveHeldAs(&incident.HeldBack{Why: incident.HeldSilenced,
		Since: time.Date(2026, 9, 29, 14, 10, 0, 0, time.UTC)})

	assert.Contains(t, note,
		"is healthy again (it was silenced at 14:10 UTC).")
}

func TestResolveSaysItWasUnderMaintenance(t *testing.T) {
	note := resolveHeldAs(&incident.HeldBack{Why: incident.HeldMaintenance,
		Since: time.Date(2026, 9, 29, 14, 10, 0, 0, time.UTC)})

	assert.Contains(t, note,
		"is healthy again (it was under maintenance at 14:10 UTC).")
}

func TestResolveSaysItWasAcknowledgedWithItsNote(t *testing.T) {
	note := resolveHeldAs(&incident.HeldBack{Why: incident.HeldAcknowledged,
		Note: "looking into it"})

	assert.Contains(t, note,
		`is healthy again (it was acknowledged: "looking into it").`)
}

// Without the time kwatch first saw the hold (it restarted since), the
// label does not make one up.
func TestResolveHeldBackWithoutATimeSaysNone(t *testing.T) {
	note := resolveHeldAs(&incident.HeldBack{Why: incident.HeldSilenced})

	assert.Contains(t, note, "is healthy again (it was silenced).")
	assert.NotContains(t, note, " at ")
}

func TestResolveOfAnIncidentNothingHeldBackIsAsBefore(t *testing.T) {
	assert.NotContains(t, resolveHeldAs(nil), "(it was")
}
