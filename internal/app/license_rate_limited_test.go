package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/license"
)

func limitedStatus(until time.Time) license.Status {
	return license.Status{State: license.StatePending,
		RateLimitedUntil: until}
}

func TestRateLimitedLineGolden(t *testing.T) {
	until := time.Date(2026, 12, 9, 14, 5, 0, 0, time.UTC)

	assert.Equal(t, "Pro paused: license check rate limited until "+
		"14:05 UTC. kwatch runs as Community until then.",
		RateLimitedLine(until))
}

// One rate-limit episode is told once, however often the server answers
// limited or the process restarts; Pro coming back is the one message
// that follows, and a later episode is told again.
func TestRateLimitedEpisodeIsToldOnce(t *testing.T) {
	disk := diskState{store: openTestStore(t)}
	now := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
	var log noticeLog
	until := now.Add(5 * time.Minute)

	for range 20 {
		noticeSession(disk, &log, now).notify(limitedStatus(until))
		until = until.Add(time.Minute)
	}
	require.Len(t, log.msgs, 1)
	assert.Contains(t, log.msgs[0], "Pro paused: license check rate "+
		"limited until 14:05 UTC")

	noticeSession(disk, &log, now).notify(proStatus(license.StateActive))
	require.Len(t, log.msgs, 2)
	assert.Contains(t, log.msgs[1], "kwatch Pro is enabled")

	noticeSession(disk, &log, now).notify(limitedStatus(now.Add(time.Hour)))
	require.Len(t, log.msgs, 3, "a later episode is told again")
	assert.Contains(t, log.msgs[2], "limited until 15:00 UTC")
}

func TestRateLimitIsShownInStatus(t *testing.T) {
	until := time.Date(2026, 12, 9, 14, 5, 0, 0, time.UTC)
	deps := &serverDeps{}
	deps.edition.Store(feature.CommunityEntitlements())
	l := &licenseSession{deps: deps, now: func() time.Time { return until },
		tracker: &renewTracker{now: func() time.Time { return until }}}
	st := limitedStatus(until)
	l.cur.Store(&st)

	got := l.view()

	require.NotNil(t, got)
	assert.Equal(t, RateLimitedLine(until), got.Reason)
}
