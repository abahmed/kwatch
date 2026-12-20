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
	"github.com/abahmed/kwatch/internal/notification"
)

// failingRecord is a notification about deployment name, told when it
// opened, days before foldNow, and failing since.
func failingRecord(name string, days int) incident.Record {
	opened := foldNow.Add(-time.Duration(days) * 24 * time.Hour)
	return incident.Record{ID: name, Tier: incident.Notify,
		State: incident.Open, Opened: opened, Announced: opened,
		Root: inventory.CoreID(kube.KindDeployment, "shop", name)}
}

// digestText is the text of the digests sent, one per digest.
func digestText(sent []notification.Message) []string {
	var out []string
	for _, msg := range sent {
		out = append(out, strings.Join(msg.Lines, " "))
	}
	return out
}

// A notification still failing three days after people heard of it
// rides along a digest that goes out anyway, as one line at info. A
// digest less than a day later does not repeat it, past midnight too:
// the day is the last 24 hours, not the calendar.
func TestStillFailingNotificationRidesTheDigest(t *testing.T) {
	c, sent := foldHarness(failingRecord("mailer", 3))
	ctx := context.Background()
	start := time.Date(2026, 10, 8, 23, 20, 0, 0, time.UTC)
	c.Low.Since, c.failingWoke = start, start
	c.CollectDigest(ctx, start.Add(DigestWindow), nil)
	c.Low.Since = start.Add(time.Hour)
	c.CollectDigest(ctx, start.Add(time.Hour+DigestWindow), nil)

	texts := digestText(*sent)
	require.Len(t, texts, 1, "the second window lists nothing")
	assert.Contains(t, texts[0], "mailer")
	assert.Contains(t, texts[0], "still failing")
	assert.False(t, (*sent)[0].IsPage())
	assert.Equal(t, "info", (*sent)[0].Route.Severity)
}

// When no digest is pending, a due line opens the window itself, once
// in a day: one that falls due within that day waits for a digest that
// goes out anyway, or for the day to pass.
func TestStillFailingOpensOneWindowADay(t *testing.T) {
	start := foldNow.Add(time.Hour)
	later := failingRecord("api", 1)
	later.Announced = start.Add(2*time.Hour - FailingAfter)
	c, sent := foldHarness(failingRecord("mailer", 3), later)
	ctx := context.Background()
	c.CollectDigest(ctx, start, nil)
	require.Equal(t, start.Add(DigestWindow), c.NextDigest())
	c.CollectDigest(ctx, start.Add(DigestWindow), nil)
	require.Len(t, *sent, 1)

	for at := start.Add(time.Hour); at.Before(start.Add(6 * time.Hour)); {
		c.CollectDigest(ctx, at, nil)
		at = at.Add(ongoingCheckEvery)
	}
	assert.Len(t, *sent, 1, "once a day")

	c.failingShown["gone"] = start.Add(-time.Hour)
	next := start.Add(FailingAfter)
	c.CollectDigest(ctx, next.Add(-ongoingCheckEvery), nil)
	assert.True(t, c.NextDigest().IsZero(), "a day has not passed")
	c.CollectDigest(ctx, next, nil)
	c.CollectDigest(ctx, next.Add(DigestWindow), nil)
	assert.Len(t, *sent, 2, "a day later")
	at := next.Add(DigestWindow)
	assert.Equal(t, []FailingLine{{ID: "api", At: at},
		{ID: "mailer", At: at}}, c.pendingState().Failing,
		"older records are forgotten")
}

// The window opens at the moment a line falls due, however often the
// loop runs: one called every half minute and one woken only at its
// deadlines (NextFailing) send the digest at the same time. Nothing
// due waits for nothing.
func TestStillFailingOpensWhenDueWhateverTheLoop(t *testing.T) {
	start := foldNow.Add(time.Hour)
	soon := failingRecord("api", 1)
	soon.Announced = start.Add(7*time.Minute - FailingAfter)
	due := soon.Announced.Add(FailingAfter)
	ctx := context.Background()

	busy, _ := foldHarness(soon)
	for at := start; at.Before(due.Add(time.Minute)); {
		busy.CollectDigest(ctx, at, nil)
		at = at.Add(30 * time.Second)
	}
	quiet, _ := foldHarness(soon)
	quiet.CollectDigest(ctx, start, nil)
	require.True(t, quiet.NextFailing().Equal(due))
	require.True(t, quiet.NextDigest().IsZero())
	quiet.CollectDigest(ctx, due.Add(3*time.Minute), nil)

	want := due.Add(DigestWindow)
	assert.Equal(t, want, busy.NextDigest())
	assert.Equal(t, want, quiet.NextDigest())
	assert.True(t, quiet.NextFailing().IsZero(), "a window is pending")

	idle, _ := foldHarness(failingRecord("fresh", 0))
	idle.CollectDigest(ctx, start, nil)
	assert.True(t, idle.NextDigest().IsZero(), "nothing due")
}

// A window due long before the collector looked, as after a restart,
// opens when it looks, not in the past; inside the restore grace it
// does not open.
func TestStillFailingLateWindowOpensNow(t *testing.T) {
	c, _ := foldHarness(failingRecord("mailer", 3))
	c.failingNext = foldNow.Add(-time.Hour)
	c.CollectDigest(context.Background(), foldNow.Add(-time.Minute), nil)
	assert.True(t, c.NextDigest().IsZero(), "restore grace")
	assert.True(t, c.NextFailing().IsZero(),
		"no deadline in the past: the loop would spin")
	at := foldNow.Add(time.Hour)
	c.CollectDigest(context.Background(), at, nil)
	assert.Equal(t, at.Add(DigestWindow), c.NextDigest())
}

// Only an open, told, unacknowledged notification people heard of more
// than a day ago, that the scope wants and whose reminders are on, is
// listed; a page, a fresh or lately reminded one, an acknowledged one,
// one never announced or announced out of scope, one told on each
// return, a page lowered for being unchanged, or one with its daily
// count of returns is not.
func TestStillFailingLeavesOutQuietIncidents(t *testing.T) {
	page := failingRecord("page", 3)
	page.Tier = incident.Page
	fresh := failingRecord("fresh", 0)
	acked := failingRecord("acked", 3)
	acked.Ack = &incident.Ack{Note: "on it"}
	unannounced := failingRecord("unannounced", 3)
	unannounced.Announced = time.Time{}
	outOfScope := failingRecord("out", 3)
	outOfScope.Scope = incident.ScopeOut
	recurring := failingRecord("recurring", 3)
	recurring.Recurring = true
	reminded := failingRecord("reminded", 9)
	reminded.Reminded = foldNow.Add(-time.Hour)
	returns := failingRecord("returns", 3)
	returns.Marks = incident.Marks{Returns: 4,
		ReturnsSince: foldNow.Add(-time.Hour)}
	eased := failingRecord("eased", 9)
	eased.Marks = incident.Marks{PageEased: "unchanged"}
	silenced := failingRecord("silenced", 3)
	c, _ := foldHarness(page, fresh, acked, unannounced, outOfScope,
		recurring, reminded, returns, eased, silenced,
		failingRecord("due", 3))
	c.env.Scope = func(p incident.Incident) bool { return p.ID != "silenced" }

	var ids []string
	for _, item := range c.failingProblems(foldNow.Add(time.Hour)) {
		ids = append(ids, item.p.ID)
	}
	assert.Equal(t, []string{"due"}, ids)

	off := incident.NewManager(incident.Config{NoReminders: true}, nil)
	off.Restore([]incident.Record{failingRecord("due", 3)}, foldNow)
	c.env.Incidents = off
	assert.Empty(t, c.failingProblems(foldNow.Add(time.Hour)),
		"reminders off")
	c.noteFailing(foldNow.Add(time.Hour))
	assert.True(t, c.NextFailing().IsZero(), "nothing to wait for")

	c.env.Incidents = incident.NewManager(incident.Config{}, nil)
	c.env.Incidents.Restore([]incident.Record{failingRecord("due", 3)},
		foldNow)
	assert.Empty(t, c.failingProblems(foldNow.Add(-time.Minute)),
		"restore grace")
	assert.Len(t, c.failingProblems(foldNow), 1)
}

// When the digests listed each line, and when the window opened for
// them, survive a restart: the line is not said twice in a day, and no
// second window opens within the day for another one.
func TestStillFailingSurvivesRestart(t *testing.T) {
	c, _ := foldHarness(failingRecord("mailer", 3))
	ctx := context.Background()
	start := foldNow.Add(time.Hour)
	c.CollectDigest(ctx, start, nil)
	c.CollectDigest(ctx, start.Add(DigestWindow), nil)
	state := c.pendingState()
	require.Equal(t, []FailingLine{{ID: "mailer",
		At: start.Add(DigestWindow)}}, state.Failing)
	require.True(t, state.FailingWoke.Equal(start))

	after, sent := foldHarness(failingRecord("mailer", 3),
		failingRecord("api", 2))
	after.Startup.Summary.Digest = state
	after.RestoreDigest()
	later := start.Add(time.Hour)
	after.CollectDigest(ctx, later, nil)
	assert.True(t, after.NextDigest().IsZero(), "no second window")
	after.Low.Since = later
	after.CollectDigest(ctx, later.Add(DigestWindow), []incident.Decision{
		announced(comingBack("api", later, time.Time{}))})
	for _, text := range digestText(*sent) {
		assert.NotContains(t, text, "mailer")
	}
}
