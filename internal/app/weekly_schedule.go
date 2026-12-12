package app

import (
	"time"

	"github.com/abahmed/kwatch/internal/config"
)

// weeklyCatchUp is how long after the scheduled time a summary is still
// sent. A kwatch that was down at the hour sends once on start when the
// hour passed less than this long ago, and otherwise skips that week.
const weeklyCatchUp = 12 * time.Hour

// weeklyScheduled is the latest scheduled send time at or before now:
// the configured weekday and hour in the configured zone.
func weeklyScheduled(now time.Time, cfg config.WeeklySummary) time.Time {
	loc := cfg.Location()
	local := now.In(loc)
	back := (int(local.Weekday()) - int(cfg.Weekday()) + 7) % 7
	at := time.Date(local.Year(), local.Month(), local.Day()-back,
		cfg.Hour, 0, 0, 0, loc)
	if at.After(now) {
		at = time.Date(at.Year(), at.Month(), at.Day()-7, cfg.Hour, 0, 0, 0,
			loc)
	}
	return at.UTC()
}

// weeklyAction is what a check decides.
type weeklyAction int

const (
	weeklyWait weeklyAction = iota
	// weeklySend: the scheduled time passed less than weeklyCatchUp ago
	// and this week was not handled yet.
	weeklySend
	// weeklySkip: it passed longer ago; this week is given up.
	weeklySkip
)

// weeklyDecide says what to do at now. handled is the scheduled time of
// the last week that was sent or skipped, so a week is acted on once,
// across restarts and leader changes.
func weeklyDecide(
	now time.Time, cfg config.WeeklySummary, handled time.Time,
) (weeklyAction, time.Time) {
	scheduled := weeklyScheduled(now, cfg)
	if !scheduled.After(handled) {
		return weeklyWait, scheduled
	}
	if now.Sub(scheduled) < weeklyCatchUp {
		return weeklySend, scheduled
	}
	return weeklySkip, scheduled
}
