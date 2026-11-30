package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// notesWith counts the timeline notes of p that read text.
func notesWith(p Incident, text string) int {
	n := 0
	for _, e := range p.Timeline {
		if e.Text == text {
			n++
		}
	}
	return n
}

// An acknowledgement of a digest incident sends no message, but it holds
// its reminders back: the timeline says it was set and cleared, as it
// does for a notification.
func TestAckOfADigestIncidentIsNoted(t *testing.T) {
	r := newRig(t, Config{})
	announced(t, r, deadBackend(detection.Warning))
	start := r.only().Announced
	wantNone(t, r.tick(start.Add(time.Hour)))
	require.Equal(t, Digest, r.only().Tier)

	setAck(t, r, idleHook(), "known leftover")
	wantNone(t, r.tick(start.Add(time.Hour+time.Minute)))
	require.NotNil(t, r.only().Ack)
	assert.Equal(t, 1, notesWith(r.only(),
		"acknowledged on validatingwebhookconfiguration leftover"))

	clearAck(t, r, idleHook())
	wantNone(t, r.tick(start.Add(time.Hour+2*time.Minute)))
	assert.Equal(t, 1, notesWith(r.only(), "acknowledgement removed"))
}

// A notification's acknowledgement still posts its one update, with one
// note.
func TestAckOfANotificationIsNotedOnce(t *testing.T) {
	r, start := announcedRig(t)
	pod := entity(kube.KindPod, "service-a")

	setAck(t, r, pod, "on it")
	wantAction(t, r.tick(start.Add(time.Minute)), Update, ReasonAcknowledged)

	assert.Equal(t, 1, notesWith(r.only(), "acknowledged on pod shop/service-a"))
}
