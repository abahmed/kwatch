package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// An incident whose real failure cleared, leaving only a digest finding
// its thread was already told, falls to the digest without a message:
// the cause-revised update would only restate what the thread heard,
// with the same lack of cause. A finding never told is still news.
func TestLoweredWithOnlyToldFindingsSaysNothing(t *testing.T) {
	r := newRig(t, Config{})
	old, quiet := scaleFailure(), missingTarget()
	r.raise(at(0), old, quiet)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	require.Equal(t, Notify, r.only().Tier)

	now := at(2 * time.Minute)
	r.clear(now, old)
	wantNone(t, r.tick(now))
	wantNone(t, r.tick(now.Add(DefaultReviseSettle)))

	p := r.only()
	assert.Equal(t, Digest, p.Tier, "it still falls")
	assert.True(t, p.Delivery.Demoted(), "the digest carries it")
	wantNone(t, r.tick(now.Add(time.Hour)))
}

// A page always speaks: its thread hears that it fell, though what is
// left was told.
func TestLoweredPageWithOnlyToldFindingsSpeaks(t *testing.T) {
	r := newRig(t, Config{})
	node := entity(kube.KindNode, "n1")
	critical := sig(node, reasons.NodeNotReady, detection.Critical)
	quiet := sig(node, reasons.ContainerCPUHigh, detection.Warning)
	r.raise(at(0), critical, quiet)
	wantAction(t, r.tick(at(DefaultPageSettle)), Announce, "settled")
	require.Equal(t, Page, r.of(node).Tier)

	r.clear(at(time.Minute), critical)
	var revised int
	for now := time.Minute; now < 10*time.Minute; now += 10 * time.Second {
		for _, d := range r.tick(at(now)) {
			if d.Reason == ReasonCauseRevised {
				revised++
			}
		}
	}
	assert.Equal(t, 1, revised)
	assert.Equal(t, Digest, r.of(node).Tier)
}

// A restart between the message and the fall changes nothing: what
// the incident was saved with is what its thread heard.
func TestRestoredLoweredWithOnlyToldFindingsSaysNothing(t *testing.T) {
	src := newRig(t, Config{})
	src.raise(at(0), scaleFailure(), missingTarget())
	wantAction(t, src.tick(at(DefaultSettle)), Announce, "settled")

	dst := newRig(t, Config{})
	grace := at(10 * time.Minute)
	dst.m.Restore(src.m.Export(), grace)
	dst.raise(at(time.Minute), missingTarget())
	wantNone(t, dst.tick(at(time.Minute)))
	wantNone(t, dst.tick(grace))
	wantNone(t, dst.tick(grace.Add(DefaultReviseSettle)))
	assert.Equal(t, Digest, dst.only().Tier)
}

// An incident that fell to the digest without a message and comes back
// as it was told sends nothing: its thread heard neither the fall nor
// anything the way back changes.
func TestQuietFallAndReturnSaysNothing(t *testing.T) {
	r := newRig(t, Config{})
	old, quiet := scaleFailure(), missingTarget()
	r.raise(at(0), old, quiet)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")

	now := at(2 * time.Minute)
	r.clear(now, old)
	wantNone(t, r.tick(now.Add(DefaultReviseSettle)))
	require.Equal(t, Digest, r.only().Tier)

	back := now.Add(10 * time.Minute)
	r.raise(back, old, quiet)
	for t2 := back; t2.Before(back.Add(time.Hour)); t2 = t2.Add(
		30 * time.Second) {
		wantNone(t, r.tick(t2))
	}
	assert.Equal(t, Notify, r.only().Tier, "it is a warning again")
}
