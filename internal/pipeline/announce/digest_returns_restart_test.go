package announce

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The daily count waiting in the digest says the count it was decided
// with after a restart too. The incident counts again from the next
// return, so it cannot give that count back: the digest state keeps it.
func TestHeldReturnsLineKeepsItsCountAcrossRestart(t *testing.T) {
	ctx := context.Background()
	root := inventory.CoreID(kube.KindDeployment, "shop", "api")
	p := incident.Incident{ID: "api", Tier: incident.Notify,
		State: incident.Open, Opened: foldNow.Add(-30 * time.Hour),
		Root: root}.WithHeldReturns(90, 24*time.Hour)
	before, _ := foldHarness()
	before.CollectDigest(ctx, foldNow, []incident.Decision{{
		Action: incident.Update, Incident: p,
		Reason: incident.ReasonStillReturning}})
	state := before.pendingState()
	require.Len(t, state.Told, 1)

	// The next return started a new count before the restart.
	after, sent := foldHarness(incident.Record{ID: "api", Root: root,
		Tier: incident.Notify, State: incident.Open,
		Opened: p.Opened, Marks: incident.Marks{Returns: 1,
			ReturnsSince: foldNow.Add(16 * time.Minute)}})
	after.Startup.Summary.Digest = state
	after.RestoreDigest()
	after.CollectDigest(ctx, foldNow.Add(DigestWindow), nil)

	require.Len(t, *sent, 1)
	text := strings.Join((*sent)[0].Lines, " ")
	assert.Contains(t, text, "keeps coming back: 90 times in one day")
}
