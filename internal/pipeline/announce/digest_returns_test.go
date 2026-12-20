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

// comingBack is a digest-tier return of a failure back every two hours
// for a day, whose last occurrence a digest listed at listed.
func comingBack(id string, opened, listed time.Time) incident.Incident {
	p := incident.Incident{ID: id, Tier: incident.Digest,
		State: incident.Open, Opened: opened,
		Root: inventory.CoreID(kube.KindDeployment, "shop", id)}
	for i := 6; i >= 0; i-- {
		p.Occurrences = append(p.Occurrences,
			opened.Add(-time.Duration(i)*2*time.Hour))
	}
	p.History = []incident.Occurrence{{Opened: opened.Add(-2 * time.Hour),
		Resolved: opened.Add(-time.Hour), Heard: true, Digested: listed}}
	return p
}

func announced(p incident.Incident) incident.Decision {
	return incident.Decision{Action: incident.Announce, Incident: p,
		Reason: incident.ReasonSettled}
}

func resolved(p incident.Incident) incident.Decision {
	p.State = incident.Resolved
	return incident.Decision{Action: incident.Resolve, Incident: p,
		Reason: "healthy for 30m0s"}
}

// A failure that keeps coming back, listed by a digest an hour ago,
// sends no digest of its own when it returns and resolves again: its
// return rides along, and its resolve is no news.
func TestReturnListedLatelyRidesAlong(t *testing.T) {
	c, sent := foldHarness()
	ctx := context.Background()
	p := comingBack("api", foldNow, foldNow.Add(-time.Hour))

	rest, _ := c.CollectDigest(ctx, foldNow, []incident.Decision{announced(p)})
	assert.Empty(t, rest)
	assert.True(t, c.NextDigest().IsZero(), "no window of its own")
	c.CollectDigest(ctx, foldNow.Add(DigestWindow), nil)
	c.CollectDigest(ctx, foldNow.Add(36*time.Minute),
		[]incident.Decision{resolved(p)})
	c.CollectDigest(ctx, foldNow.Add(2*time.Hour), nil)

	assert.Empty(t, *sent)
	assert.Empty(t, c.Low.Opened)
	assert.Len(t, c.Low.Resolved, 1, "one terse line for the next digest")
}

// Once a day has passed since a digest listed it, the return is listed
// again, as one line that says how often it came back.
func TestReturnIsListedAgainADayLater(t *testing.T) {
	c, sent := foldHarness()
	ctx := context.Background()
	p := comingBack("api", foldNow, foldNow.Add(-25*time.Hour))

	c.CollectDigest(ctx, foldNow, []incident.Decision{announced(p)})
	require.Equal(t, foldNow.Add(DigestWindow), c.NextDigest())
	c.CollectDigest(ctx, foldNow.Add(DigestWindow), nil)

	require.Len(t, *sent, 1)
	text := strings.Join((*sent)[0].Lines, " ")
	assert.Contains(t, text, "keeps coming back: 7 times in one day")
}

// A pending return opens the window itself once a day has passed since
// its failure was listed, even when nothing else arrives.
func TestPendingReturnWakesADayLater(t *testing.T) {
	c, sent := foldHarness()
	ctx := context.Background()
	listed := foldNow.Add(-23 * time.Hour)
	p := comingBack("api", foldNow, listed)
	c.CollectDigest(ctx, foldNow, []incident.Decision{announced(p)})
	require.True(t, c.NextDigest().IsZero())

	due := listed.Add(incident.DigestReportEvery)
	c.CollectDigest(ctx, due, nil)
	assert.Equal(t, due.Add(DigestWindow), c.NextDigest())
	c.CollectDigest(ctx, due.Add(DigestWindow), nil)
	assert.Len(t, *sent, 1)
}

// The resolve of a failure a digest listed lately and one listed more
// than a day ago are both listed as resolved, without a window of their own.
func TestResolveOfAFailureListedLately(t *testing.T) {
	c, _ := foldHarness()
	ctx := context.Background()
	lately := comingBack("a", foldNow, foldNow.Add(-time.Hour))
	lately.DigestedAt = foldNow.Add(-10 * time.Minute)
	long := comingBack("b", foldNow, foldNow.Add(-25*time.Hour))

	c.CollectDigest(ctx, foldNow,
		[]incident.Decision{resolved(lately), resolved(long)})

	require.Len(t, c.Low.Resolved, 2)
	assert.Equal(t, "a", c.Low.Resolved[0].Incident.ID)
	assert.Equal(t, "b", c.Low.Resolved[1].Incident.ID)
}

// The daily count of the returns of a notification inside its hold is
// a digest line, never a message of its own: it opens the window, is
// kept across a restart, and does not make the incident's next own
// message an announcement: its thread introduced it.
func TestHeldReturnsLineGoesToTheDigest(t *testing.T) {
	c, sent := foldHarness()
	ctx := context.Background()
	p := incident.Incident{ID: "api", Tier: incident.Notify,
		State: incident.Open, Opened: foldNow.Add(-30 * time.Hour),
		Root: inventory.CoreID(kube.KindDeployment, "shop", "api")}
	line := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonStillReturning}

	rest, _ := c.CollectDigest(ctx, foldNow, []incident.Decision{line})
	assert.Empty(t, rest, "no message of its own")
	assert.Equal(t, []DigestLine{{ID: "api",
		Reason: incident.ReasonStillReturning}}, c.pendingState().Told)
	c.CollectDigest(ctx, foldNow.Add(DigestWindow), nil)
	require.Len(t, *sent, 1)
	assert.Contains(t, strings.Join((*sent)[0].Lines, " "),
		"keeps coming back")

	news := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonCauseRevised}
	rest, _ = c.CollectDigest(ctx, foldNow.Add(time.Hour),
		[]incident.Decision{news})
	require.Len(t, rest, 1)
	assert.Equal(t, incident.Update, rest[0].Action, "stays a thread update")
}

// A newer cause of the incident takes a pending count out of the
// digest: the thread hears it, and stays a thread.
func TestNewsTakesThePendingCountOut(t *testing.T) {
	c, _ := foldHarness()
	ctx := context.Background()
	p := incident.Incident{ID: "api", Tier: incident.Notify,
		State: incident.Open, Opened: foldNow.Add(-30 * time.Hour),
		Root: inventory.CoreID(kube.KindDeployment, "shop", "api")}
	c.CollectDigest(ctx, foldNow, []incident.Decision{{
		Action: incident.Update, Incident: p,
		Reason: incident.ReasonStillReturning}})

	rest, _ := c.CollectDigest(ctx, foldNow.Add(time.Minute),
		[]incident.Decision{{Action: incident.Update, Incident: p,
			Reason: incident.ReasonCauseRevised}})

	require.Len(t, rest, 1)
	assert.Equal(t, incident.Update, rest[0].Action)
	assert.Empty(t, c.Low.Opened)
}

// A "failing again" of a failure listed lately rides along too, and
// its resolve before any digest went out leaves nothing to list.
func TestFailingAgainListedLatelyLeavesNothing(t *testing.T) {
	c, sent := foldHarness()
	ctx := context.Background()
	p := comingBack("api", foldNow, foldNow.Add(-time.Hour))
	p.DigestedAt = foldNow.Add(-time.Hour)
	again := incident.Decision{Action: incident.Update, Incident: p,
		Reason: incident.ReasonFailingAgain}

	c.CollectDigest(ctx, foldNow, []incident.Decision{again})
	require.Len(t, c.Low.Opened, 1, "carried")
	assert.True(t, c.NextDigest().IsZero(), "no window of its own")
	c.CollectDigest(ctx, foldNow.Add(36*time.Minute),
		[]incident.Decision{resolved(p)})
	c.CollectDigest(ctx, foldNow.Add(2*time.Hour), nil)

	assert.Empty(t, c.Low.Opened)
	assert.Len(t, c.Low.Resolved, 1)
	assert.Empty(t, *sent)
}
