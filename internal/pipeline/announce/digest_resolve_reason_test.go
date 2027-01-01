package announce

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A listed digest incident ends at the StillBrokenMax cap while its
// container keeps crashing, and the pending digest says so. A restart
// before that digest goes out keeps the reason of the resolve, so the
// restored line still says it stopped tracking, not "healthy again".
func TestDigestResolveKeepsItsReasonAcrossRestart(t *testing.T) {
	root := inventory.CoreID(kube.KindDeployment, "shop", "api")
	rec := incident.Record{ID: "api", Root: root, Tier: incident.Digest,
		State: incident.Resolved, Opened: foldNow.Add(-5 * time.Hour),
		Announced: foldNow.Add(-5 * time.Hour), Resolved: foldNow,
		RecoveringSince: foldNow.Add(-2 * time.Hour),
		DigestedAt:      foldNow.Add(-4 * time.Hour), ToldKnown: true,
		PagedKnown: true}
	why := incident.Reason(incident.StoppedTrackingPrefix +
		"2h; coverage check continues" + incident.StillCrashingNote)

	text := func(restart bool) string {
		ctx := context.Background()
		c, sent := foldHarness(rec)
		p := c.env.Incidents.Incidents()[0]
		c.CollectDigest(ctx, foldNow, []incident.Decision{{
			Action: incident.Resolve, Incident: p, Reason: why}})
		if restart {
			state := c.pendingState()
			c, sent = foldHarness(rec)
			c.Startup.Summary.Digest = state
			c.RestoreDigest()
		}
		c.CollectDigest(ctx, foldNow.Add(DigestWindow+time.Minute), nil)
		if len(*sent) != 1 {
			t.Fatalf("restart=%v: %d digests", restart, len(*sent))
		}
		return strings.Join((*sent)[0].Lines, " | ")
	}
	before, after := text(false), text(true)
	if before != after {
		t.Errorf("the digest line changed across a restart:\n"+
			"before: %s\nafter:  %s", before, after)
	}
	if strings.Contains(after, "healthy again") {
		t.Errorf("a resolve that stopped tracking reads as healthy: %s",
			after)
	}
}
