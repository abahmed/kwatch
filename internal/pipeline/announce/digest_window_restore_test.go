package announce

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

// heldDigestHarness is a collector after a restart whose previous run
// held one digest announcement: the digest state has only its window
// start, and the held incident is restored with a ten-minute grace.
func heldDigestHarness(since time.Time) *Collector {
	m := incident.NewManager(incident.Config{}, nil)
	m.Restore([]incident.Record{{ID: "held", Tier: incident.Digest,
		State: incident.Open, Opened: since,
		Root: inventory.CoreID(kube.KindDeployment, "shop", "app-a")}},
		foldNow.Add(10*time.Minute))
	writer := compose.Writer{}
	c := New(Env{Incidents: m, Messages: writer, Write: writer.Write,
		SaveStartup: func(StartupState) {}})
	c.Startup.Summary.Digest = DigestState{Since: since}
	c.RestoreDigest()
	return c
}

func heldAnnounce(id string) incident.Decision {
	return incident.Decision{Action: incident.Announce,
		Incident: incident.Incident{ID: id, Tier: incident.Digest,
			Root: inventory.CoreID(kube.KindDeployment, "shop", id)}}
}

// The held announcement of a restored incident comes back inside the
// restore grace and opens the digest window at the saved start: the
// digest is due when it was due before the restart.
func TestRestoredHeldAnnouncementKeepsDigestWindow(t *testing.T) {
	since := foldNow.Add(-20 * time.Minute)
	c := heldDigestHarness(since)
	require.True(t, c.Low.Since.IsZero(), "no line restores the window")

	_, carrier := c.holdDigest(foldNow, heldAnnounce("held"))

	require.Equal(t, "digest", carrier)
	assert.Equal(t, since.Add(DigestWindow), c.NextDigest())
}

// A new incident's announcement does not take the saved start, and
// after the grace the saved start is forgotten.
func TestDigestWindowStartIsOnlyForRestoredInGrace(t *testing.T) {
	since := foldNow.Add(-20 * time.Minute)
	c := heldDigestHarness(since)
	c.holdDigest(foldNow, heldAnnounce("new"))
	assert.Equal(t, foldNow.Add(DigestWindow), c.NextDigest())

	late := heldDigestHarness(since)
	after := foldNow.Add(11 * time.Minute)
	late.holdDigest(after, heldAnnounce("held"))
	assert.Equal(t, after.Add(DigestWindow), late.NextDigest())
}
