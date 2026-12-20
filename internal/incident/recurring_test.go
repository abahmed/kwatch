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

// quietGap is how long the failure is gone between two returns: longer
// than a flap is counted over and than a resolve waits, shorter than
// ReopenWindow.
const quietGap = 37 * time.Minute

// recurrence drives one crash loop of service-a through returns. It
// keeps the clock of the latest resolve.
type recurrence struct {
	t        *testing.T
	r        *rig
	s        detection.Finding
	resolved time.Duration
	// gap is the quiet before the next return.
	gap time.Duration
}

// startRecurrence announces the failure and lets it resolve once.
func startRecurrence(t *testing.T, cfg Config) *recurrence {
	t.Helper()
	r := newRig(t, cfg)
	crash := podSig("service-a")
	crash.Mode = detection.ModeCrashLoop
	c := &recurrence{t: t, r: r, s: crash, gap: quietGap}
	announced(t, r, c.s)
	c.resolve(2 * time.Minute)
	return c
}

// resolve clears the failure at from and ticks until it resolves.
func (c *recurrence) resolve(from time.Duration) Decision {
	c.t.Helper()
	c.r.clear(at(from), c.s)
	for now := from; now <= from+3*time.Hour; now += 10 * time.Second {
		for _, d := range c.r.tick(at(now)) {
			if d.Action == Resolve {
				c.resolved = now
				return d
			}
		}
	}
	c.t.Fatal("the incident never resolved")
	return Decision{}
}

// back raises the failure again quietGap after the last resolve and
// returns the decisions of the settle that follows. The failure is
// gone again after six minutes.
func (c *recurrence) back() []Decision {
	c.t.Helper()
	now := c.resolved + c.gap
	c.r.raise(at(now), c.s)
	ds := c.r.tick(at(now + DefaultReviseSettle))
	c.r.clear(at(now+6*time.Minute), c.s)
	c.resolved = now + 6*time.Minute
	return ds
}

// The third time a notification comes back in its run it says once that
// it keeps coming back and falls to the digest tier: the second return
// is still told as before.
func TestThirdReturnSaysItKeepsComingBack(t *testing.T) {
	c := startRecurrence(t, Config{})

	second := c.back()
	wantAction(t, second, Update, ReasonFailingAgain)
	assert.False(t, second[0].KeepsComingBack)
	assert.Equal(t, Notify, second[0].Incident.Tier)
	c.resolve(c.resolved)

	third := c.back()

	wantAction(t, third, Update, ReasonFailingAgain)
	assert.True(t, third[0].KeepsComingBack)
	assert.Equal(t, Digest, third[0].Incident.Tier, "no interruption")
	assert.True(t, third[0].Incident.Delivery.Recurring())
	assert.True(t, third[0].Thread, "told in the thread it already has")
	assert.Equal(t, 3, third[0].Incident.RepeatCount)
	assert.Contains(t, timelineOf(third[0].Incident), "keeps coming back")
}

// Once it is said it is not said again: the next return is a digest
// line (the update is a digest-tier one), never the message again.
func TestLaterReturnsDoNotSayItAgain(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.back()
	c.resolve(c.resolved)
	c.back()
	c.resolve(c.resolved)

	fourth := c.back()

	wantAction(t, fourth, Update, ReasonFailingAgain)
	assert.False(t, fourth[0].KeepsComingBack)
	assert.Equal(t, Digest, fourth[0].Incident.Tier)
	assert.Equal(t, 4, fourth[0].Incident.RepeatCount)
}

// A recurring incident resolves only after ReopenWindow of health, so
// the returns inside it never resolve and never reopen: nothing is said.
func TestRecurringIncidentResolvesAfterTheReopenWindow(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.back()
	c.resolve(c.resolved)
	c.back()
	from := c.resolved

	for now := from; now < from+ReopenWindow-time.Second; now +=
		10 * time.Second {
		for _, d := range c.r.tick(at(now)) {
			t.Fatalf("a recurring incident said %v at %v", d.Reason,
				now-from)
		}
	}
	wantAction(t, c.r.tick(at(from+ReopenWindow)), Resolve,
		Reason("healthy for 1h0m0s"))
}

// A return that fails another way is not held down: once the failures
// that came back are gone and another one is left, the incident leaves
// the digest tier, as any rise does.
func TestRecurringIncidentRisesForANewFailure(t *testing.T) {
	c := startRecurrence(t, Config{})
	// An uneven quiet: regular returns are a rhythm, which lowers the
	// tier by itself.
	c.gap = 12 * time.Minute
	c.back()
	c.resolve(c.resolved)
	c.gap = quietGap
	now := c.resolved + c.gap
	c.r.raise(at(now), c.s)
	c.r.tick(at(now + DefaultReviseSettle))
	require.Equal(t, Digest, c.r.only().Tier, "the quiet tier stands")
	pull := sig(entity(kube.KindPod, "service-a"),
		reasons.ImagePullBackOff, detection.Warning)
	pull.Mode = detection.ModeImagePull

	c.r.raise(at(now+time.Minute), pull)
	c.r.clear(at(now+2*time.Minute), c.s)
	c.r.tick(at(now + 3*time.Minute))

	assert.Equal(t, Notify, c.r.only().Tier)
}

// The incident is left as it is when its tier is not a plain
// notification: a configured severity override fixes it.
func TestSeverityOverrideKeepsARecurringIncidentLoud(t *testing.T) {
	c := startRecurrence(t, Config{SeverityByReason: map[string]string{
		"crashloopbackoff": "medium"}})
	c.back()
	c.resolve(c.resolved)

	third := c.back()

	wantAction(t, third, Update, ReasonFailingAgain)
	assert.False(t, third[0].KeepsComingBack)
	assert.Equal(t, Notify, third[0].Incident.Tier)
}

// With flapping switched off nothing is recognised as recurring.
func TestNoFlappingNeverMakesAnIncidentRecurring(t *testing.T) {
	c := startRecurrence(t, Config{NoFlapping: true})
	c.back()
	c.resolve(c.resolved)

	third := c.back()

	wantAction(t, third, Update, ReasonFailingAgain)
	assert.False(t, third[0].KeepsComingBack)
	assert.Equal(t, Notify, third[0].Incident.Tier)
}

// A held page that comes back three times is not made recurring: it is
// already held at notify and pages once more as a flapper.
func TestHeldPageIsNotMadeRecurring(t *testing.T) {
	r, _ := pagedRig(t)
	resolved := resolvePage(t, r, 5*time.Minute)
	_, raised := failAgain(t, r, resolved, 10*time.Minute)
	resolved = resolvePage(t, r, raised+10*time.Minute)

	third, _ := failAgain(t, r, resolved, 10*time.Minute)

	assert.False(t, third.KeepsComingBack)
	assert.False(t, third.Incident.Delivery.Recurring())
	assert.Equal(t, Page, third.Incident.Tier, "the flapper's one page")
}

// The state survives a restart: the message is not said twice and the
// long hold stays.
func TestRecurringStateIsPersisted(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.back()
	c.resolve(c.resolved)
	c.back()

	records := c.r.m.Export()

	require.Len(t, records, 1)
	assert.True(t, records[0].Recurring)
	assert.True(t, records[0].RecurringSaid)
	restored := newRig(t, Config{})
	restored.m.Restore(records, at(0))
	restored.m.mu.Lock()
	defer restored.m.mu.Unlock()
	for _, p := range restored.m.incidents {
		assert.True(t, p.Delivery.Recurring())
		assert.True(t, p.Delivery.recurringSaid)
	}
}

// The quiet tier stands while the failure is the one that came back:
// members that change do not lift it (tierWhy keeps it low).
func TestRecurringTierStandsWhenMembersChange(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.gap = 12 * time.Minute // uneven: a regular quiet is a rhythm
	c.back()
	c.resolve(c.resolved)
	now := c.resolved + quietGap
	c.r.raise(at(now), c.s)
	c.r.tick(at(now + DefaultReviseSettle))
	require.Equal(t, Digest, c.r.only().Tier)

	worse := c.s
	worse.Summary = "restarted 9 times"
	c.r.raise(at(now+time.Minute), worse)

	assert.Equal(t, Digest, c.r.only().Tier)
}

// returnInHold lets the failure stay gone for quiet after the last
// resolve, which is shorter than the hold, raises it again and returns
// what the next tick says. The ticks in between say nothing.
func (c *recurrence) returnInHold(quiet time.Duration) []Decision {
	c.t.Helper()
	for now := c.resolved; now < c.resolved+quiet; now += 10 * time.Second {
		for _, d := range c.r.tick(at(now)) {
			c.t.Fatalf("said %v while healthy", d.Reason)
		}
	}
	now := c.resolved + quiet
	c.r.raise(at(now), c.s)
	return c.r.tick(at(now + 10*time.Second))
}

// A return of an incident that keeps coming back is told in its thread
// even when it fails again inside the hold, before the incident
// resolved: a short update at the digest tier, with the next count.
func TestRecurringReturnInsideTheHoldIsToldInTheThread(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.back()
	c.resolve(c.resolved)
	c.back()

	fourth := c.returnInHold(20 * time.Minute)

	wantAction(t, fourth, Update, ReasonFailingAgain)
	d := fourth[0]
	assert.True(t, d.Recurring)
	assert.True(t, d.RecurringReturn())
	assert.False(t, d.KeepsComingBack, "said once, already")
	assert.True(t, d.Thread, "a reply in the thread it has")
	assert.Equal(t, Digest, d.Incident.Tier, "never a page or a ping")
	assert.Equal(t, 4, d.Incident.RepeatCount)
	assert.Contains(t, timelineOf(d.Incident), "failing again: 4th time")
}

// Each further return counts one more and is told.
func TestEveryRecurringReturnIsToldWithItsCount(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.back()
	c.resolve(c.resolved)
	c.back()

	for want := 4; want <= 6; want++ {
		ds := c.returnInHold(20 * time.Minute)
		wantAction(t, ds, Update, ReasonFailingAgain)
		assert.Equal(t, want, ds[0].Incident.RepeatCount)
		c.r.clear(at(c.resolved+20*time.Minute+time.Minute), c.s)
		c.resolved += 21 * time.Minute
	}
}

// A return inside the hold of an incident that does not keep coming back
// is as quiet as before: the same incident goes on, nothing is said.
func TestOrdinaryReturnInsideTheHoldStaysQuiet(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.back()

	again := c.returnInHold(10 * time.Minute)

	assert.Empty(t, again)
}

// A recurring incident whose failure is worse than a notification is
// not held down: lost traffic, a serving outage or a critical root take
// it back to the normal tier.
func TestRecurringIncidentThatLostTrafficIsNotHeldDown(t *testing.T) {
	p := Incident{Delivery: Delivery{recurring: true}}
	assert.True(t, recurringLow(&p))

	p.trafficLost = true

	assert.False(t, recurringLow(&p))
}

// A cluster set as non-production caps tiers at a notification, so its
// incidents may keep coming back too; the quiet tier is stable and each
// return is told, none twice.
func TestRecurringReturnsInANonProductionCluster(t *testing.T) {
	c := startRecurrence(t, Config{NonProduction: true})
	c.back()
	c.resolve(c.resolved)

	third := c.back()
	wantAction(t, third, Update, ReasonFailingAgain)
	require.True(t, third[0].KeepsComingBack)
	fourth := c.returnInHold(20 * time.Minute)

	wantAction(t, fourth, Update, ReasonFailingAgain)
	assert.Equal(t, Digest, fourth[0].Incident.Tier)
	assert.False(t, fourth[0].KeepsComingBack)
	from := c.resolved + 21*time.Minute
	for now := from; now < from+4*time.Minute; now += 10 * time.Second {
		assert.Empty(t, c.r.tick(at(now)), "no second message")
	}
}

// The window of the count grows with the run: a 6th return three hours
// after the first is not "in 2h".
func TestRecurringWindowGrowsWithTheRun(t *testing.T) {
	c := startRecurrence(t, Config{})
	c.back()
	c.resolve(c.resolved)
	c.back()
	p := c.r.only()

	assert.Equal(t, RepageWindow, RecurringWindow(p,
		p.History[0].Opened.Add(time.Hour)))
	assert.Equal(t, 4*time.Hour, RecurringWindow(p,
		p.History[0].Opened.Add(3*time.Hour+10*time.Minute)))
}
