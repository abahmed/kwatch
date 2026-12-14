package app

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

type memoryWeeklyStore struct{ record weeklyRecord }

func (s *memoryWeeklyStore) load() (weeklyRecord, error) {
	return s.record, nil
}

func (s *memoryWeeklyStore) save(r weeklyRecord) error {
	s.record = r
	return nil
}

// weeklyHarness runs one weekly summary on a fake clock.
type weeklyHarness struct {
	now       time.Time
	store     *memoryWeeklyStore
	incidents []incident.Incident
	sent      []notification.Message
}

func (h *weeklyHarness) summary() *weeklySummary {
	cfg := config.DefaultConfig().WeeklySummary
	cfg.Enabled = true
	return &weeklySummary{
		cfg: cfg, now: func() time.Time { return h.now },
		store: h.store, ready: func() bool { return true },
		incidents: func() []incident.Incident { return h.incidents },
		writer: func() compose.Writer {
			return compose.NewWriter("prod-eu", nil)
		},
		providers: func() []string { return []string{"slack", "email"} },
		send: func(m notification.Message) {
			h.sent = append(h.sent, m)
		},
	}
}

func newHarness(now time.Time) *weeklyHarness {
	return &weeklyHarness{now: now, store: &memoryWeeklyStore{}}
}

func utc(day, hour, minute int) time.Time {
	return time.Date(2025, 12, day, hour, minute, 0, 0, time.UTC)
}

func resolvedWeekIncident() incident.Incident {
	return incident.Incident{
		ID: "inc-1", State: incident.Resolved,
		Root:      inventory.EntityID{Kind: "Deployment", Name: "api"},
		Announced: utc(3, 10, 0), Opened: utc(3, 10, 0),
		Resolved: utc(3, 10, 30), Problem: "api, CrashLoopBackOff",
	}
}

func TestWeeklySummaryEmptyWeekSendsNothingAndIsHandled(t *testing.T) {
	h := newHarness(utc(8, 9, 5))
	w := h.summary()
	w.check(context.Background())
	assert.Empty(t, h.sent)
	assert.Equal(t, utc(8, 9, 0), h.store.record.Handled,
		"the empty week is done: it must not be retried each minute")
}

func TestWeeklySummaryFirstWeekCoversWhatIsKnown(t *testing.T) {
	h := newHarness(utc(8, 9, 5))
	h.incidents = []incident.Incident{resolvedWeekIncident()}
	h.store.record.FirstRun = utc(3, 9, 0)
	h.summary().check(context.Background())
	require.Len(t, h.sent, 1)
	assert.Contains(t, h.sent[0].Note, "since Wed 3 Dec 09:00 UTC")
	assert.Equal(t, "slack", h.sent[0].Target)
}

func TestWeeklySummaryRestartMidWeekNeverSendsTwice(t *testing.T) {
	h := newHarness(utc(8, 9, 5))
	h.incidents = []incident.Incident{resolvedWeekIncident()}
	h.summary().check(context.Background())
	require.Len(t, h.sent, 1)
	// A restart builds a new summary over the same saved record.
	h.now = utc(8, 9, 40)
	h.summary().check(context.Background())
	h.now = utc(11, 9, 0)
	h.summary().check(context.Background())
	assert.Len(t, h.sent, 1)
}

func TestWeeklySummaryCatchesUpWithinTwelveHours(t *testing.T) {
	h := newHarness(utc(8, 20, 59))
	h.incidents = []incident.Incident{resolvedWeekIncident()}
	h.summary().check(context.Background())
	assert.Len(t, h.sent, 1, "11h59m after the hour still sends")
}

func TestWeeklySummarySkipsAWeekMissedByMoreThanTwelveHours(t *testing.T) {
	h := newHarness(utc(8, 21, 1))
	h.incidents = []incident.Incident{resolvedWeekIncident()}
	h.summary().check(context.Background())
	assert.Empty(t, h.sent)
	assert.Equal(t, utc(8, 9, 0), h.store.record.Handled)
}

func TestWeeklySummaryRecordsGapsOverAnHour(t *testing.T) {
	h := newHarness(utc(7, 9, 0))
	h.store.record = weeklyRecord{FirstRun: utc(1, 0, 0),
		LastTick: utc(7, 6, 0)}
	h.summary().check(context.Background())
	require.Len(t, h.store.record.Gaps, 1)
	assert.Equal(t, utc(7, 6, 0), h.store.record.Gaps[0].From)
}

func TestWeeklySummaryChannelFollowsConfigWhenActive(t *testing.T) {
	w := newHarness(utc(8, 9, 5)).summary()
	w.cfg.Channel = "email"
	name, ok := w.channel()
	assert.True(t, ok)
	assert.Equal(t, "email", name)
	w.cfg.Channel = "gone"
	name, _ = w.channel()
	assert.Equal(t, "slack", name, "an inactive channel falls back")
}

func TestWeeklySummaryNeverPicksAPagingProvider(t *testing.T) {
	w := newHarness(utc(8, 9, 5)).summary()
	w.providers = func() []string { return []string{"pagerduty", "slack"} }
	w.cfg.Channel = "pagerduty"
	name, ok := w.channel()
	assert.True(t, ok)
	assert.Equal(t, "slack", name)
	w.providers = func() []string { return []string{"pagerduty"} }
	_, ok = w.channel()
	assert.False(t, ok)
}

func TestWeeklySummaryWaitsForSync(t *testing.T) {
	h := newHarness(utc(8, 9, 5))
	h.incidents = []incident.Incident{resolvedWeekIncident()}
	w := h.summary()
	w.ready = func() bool { return false }
	w.check(context.Background())
	assert.Empty(t, h.sent)
	assert.True(t, h.store.record.Handled.IsZero())
}

func TestWeeklyRunStopsWhenCancelled(t *testing.T) {
	h := newHarness(utc(8, 9, 5))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		h.summary().run(ctx, make(chan time.Time))
		close(done)
	}()
	cancel()
	<-done
}

func TestWeeklyScheduledHonoursZoneDayAndHour(t *testing.T) {
	cfg := config.WeeklySummary{Day: "friday", Hour: 17,
		Timezone: "Europe/Berlin"}
	got := weeklyScheduled(utc(8, 9, 0), cfg)
	assert.Equal(t, utc(5, 16, 0), got, "Friday 17:00 CET is 16:00 UTC")
}
