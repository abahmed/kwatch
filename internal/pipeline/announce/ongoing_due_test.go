package announce

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
)

// listedAt is a problem a digest listed in full at listed, as it was.
func listedAt(c *Collector, listed time.Time) incident.Incident {
	p := incident.Incident{ID: "a", Root: demotedRecord("a").Root,
		Tier: incident.Digest, State: incident.Open, DigestedAt: listed}
	p.Members = failingMember(p)
	c.markShown(ongoingItem{p: p}, listed)
	return p
}

// A listed problem that keeps coming back unchanged opens a digest of
// its own once a day, not every OngoingEvery: that digest would only
// count it as still failing, unchanged.
func TestUnchangedOngoingReturnWaitsADay(t *testing.T) {
	c := &Collector{}
	p := listedAt(c, foldNow)

	assert.False(t, c.ongoingDue(p, foldNow.Add(OngoingEvery)))
	assert.False(t, c.ongoingDue(p,
		foldNow.Add(incident.DigestReportEvery-time.Minute)))
	assert.True(t, c.ongoingDue(p, foldNow.Add(incident.DigestReportEvery)))
}

// One that changed since it was listed in full (another reason here)
// is worth a digest after OngoingEvery, as before; so is one no
// listing on record knows.
func TestChangedOngoingReturnWaitsOngoingEvery(t *testing.T) {
	c := &Collector{}
	p := listedAt(c, foldNow)
	f := detection.Finding{Entity: p.Root, Reason: "ImagePullBackOff"}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}

	assert.False(t, c.ongoingDue(p, foldNow.Add(OngoingEvery-time.Minute)))
	assert.True(t, c.ongoingDue(p, foldNow.Add(OngoingEvery)))

	unknown := &Collector{}
	assert.True(t, unknown.ongoingDue(p, foldNow.Add(OngoingEvery)))
}
