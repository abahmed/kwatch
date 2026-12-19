package announce

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// An incident whose daily count waits in the digest, then fell to the
// digest tier and resolved in its own thread: the thread hears the
// resolve, and the count leaves the digest with it. Left there, the
// digest would say a resolved incident keeps coming back.
func TestThreadResolveTakesThePendingCountOut(t *testing.T) {
	c, _ := foldHarness()
	ctx := context.Background()
	p := incident.Incident{ID: "api", Tier: incident.Notify,
		State: incident.Open, Opened: foldNow.Add(-30 * time.Hour),
		Root: inventory.CoreID(kube.KindDeployment, "shop", "api")}
	c.CollectDigest(ctx, foldNow, []incident.Decision{{
		Action: incident.Update, Incident: p,
		Reason: incident.ReasonStillReturning}})
	require.Len(t, c.Low.Opened, 1)

	p.Tier, p.State = incident.Digest, incident.Resolved
	done := incident.Decision{Action: incident.Resolve, Incident: p,
		Reason: "healthy for 1h0m0s", Thread: true}
	rest, _ := c.CollectDigest(ctx, foldNow.Add(time.Minute),
		[]incident.Decision{done})

	require.Len(t, rest, 1, "the thread hears the resolve")
	assert.Equal(t, incident.Resolve, rest[0].Action)
	assert.Empty(t, c.Low.Opened, "no count of a resolved incident")
	assert.Empty(t, c.pendingState().Told)
}

// An update of a digest-tier incident the digest holds nothing of is
// dropped, and opens no window: no digest goes out for nothing.
func TestDroppedUpdateOpensNoWindow(t *testing.T) {
	c, sent := foldHarness()
	ctx := context.Background()
	p := incident.Incident{ID: "api", Tier: incident.Digest,
		State: incident.Open, Opened: foldNow.Add(-time.Hour),
		Root: inventory.CoreID(kube.KindDeployment, "shop", "api")}
	rest, _ := c.CollectDigest(ctx, foldNow, []incident.Decision{{
		Action: incident.Update, Incident: p,
		Reason: incident.ReasonMaterialChange}})

	assert.Empty(t, rest)
	assert.True(t, c.NextDigest().IsZero(), "no window")
	c.CollectDigest(ctx, foldNow.Add(DigestWindow), nil)
	assert.Empty(t, *sent)
}
