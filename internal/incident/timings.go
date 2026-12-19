package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/format"
)

// Every duration that shapes an incident's life lives here, so the
// relations between them can be read in one place. See
// docs/incident-lifecycle/timings.md for the story they tell.
//
// How they relate:
//
//	settle   -> the wait before the first message (Config.Settle, or
//	            PageSettle for a page).
//	hold     -> how long a recovered incident must stay healthy before it
//	            resolves. It doubles for each recent recovery (the flap
//	            window counts them) up to MaxHold, and is multiplied by
//	            ChronicFactor for a chronic flapper. One back within
//	            ReopenWindow of a told resolve waits MaxHold.
//	flap     -> FlapWindow is how far back recoveries and re-openings are
//	            counted. FlapCycles of them make the incident flapping,
//	            and a flapping incident resolves only after MaxHold.
//	repage   -> RepageWindow is how soon after a page resolved the same
//	            failure may not page again. It is longer than MaxHold, so
//	            a flapping page cannot page on every cycle.
//	reopen   -> ReopenWindow is how soon after its resolve the same
//	            failure continues the told incident ("failing again");
//	            a later one is a new incident linked as its previous.
//	remind   -> an open, announced incident is said again after
//	            PageRemindAfter (first reminder of a page) and then every
//	            RemindEvery; incidents with no message of their own are
//	            said again every ChronicRemindEvery, backing off. A
//	            problem with no news for UnchangedFor is said again at
//	            most every UnchangedFor; none in the restore grace.
//	update   -> MaterialGap spaces material-change updates, FixWatch
//	            spaces the two fix-attempt updates, ReviseSettle waits for
//	            a revised cause or a reopening to collect its news.
//
// Defaults for Config. Each can be overridden in Config.
const (
	// DefaultSettle is the wait before the first message of an incident,
	// so one failure's findings arrive as one message.
	DefaultSettle = 75 * time.Second
	// DefaultPageSettle is the shorter settle of a page, which is urgent.
	DefaultPageSettle = 15 * time.Second
	// DefaultReviseSettle covers the failures that usually follow a
	// revised cause within seconds, such as evictions after pressure.
	DefaultReviseSettle = 30 * time.Second
	// DefaultHold is the base time a recovered incident stays healthy
	// before it resolves.
	DefaultHold = 3 * time.Minute
	// DefaultMaxHold caps the doubled hold, and is how long a flapping
	// incident must be stable before it resolves.
	DefaultMaxHold = 30 * time.Minute
	// DefaultHeldMax bounds how long an incident whose object kwatch
	// cannot observe stays open waiting for sight to return. After it
	// the incident resolves as unconfirmed and is no longer rechecked.
	DefaultHeldMax = 6 * time.Hour
	// DefaultFlapWindow is how far back recoveries are counted as flaps.
	DefaultFlapWindow = 30 * time.Minute
	// DefaultRemember keeps resolved incidents for a week, long enough to
	// learn daily routines and to say "3rd time this week".
	DefaultRemember = format.Week
)

// Chronic flappers. ChronicWindow and ChronicOccurrences define one: a
// root that opened at least ChronicOccurrences times (the first opening
// and one re-opening) within ChronicWindow. The resolve hold of a
// chronic flapper is multiplied by ChronicFactor, so a webhook or lease
// that fails every few minutes stops sending "healthy again" and "fails
// again" in turn: a fast flap collapses into fewer messages.
const (
	ChronicWindow      = time.Hour
	ChronicOccurrences = 2
	// ChronicFactor is two doublings: the incident was declared healthy
	// once and failed again, so a quiet spell of the usual length has
	// already proved nothing. Doubling once left the hold shorter than
	// the usual gap between failures of a flapping node (12 minutes
	// against 13), so its next "healthy" and "failing again" were still
	// sent.
	ChronicFactor = 4
	// DigestChronicWindow is the ChronicWindow of a digest-tier
	// incident. It has no message of its own to save, but each resolve
	// and "failing again" is a line in a digest. Node churn brings the
	// same problem back every hour or two, not every few minutes, so
	// such an incident that opened twice in this window resolves only
	// after MaxHold.
	DigestChronicWindow = 6 * time.Hour
)

// Reminders and repeats for incidents that stay open or keep coming back.
const (
	// PageRemindAfter is when a page-tier incident that is still open
	// is said again, once. A multi-hour outage must not go quiet after
	// its page; after this reminder the weekly cadence applies.
	PageRemindAfter = 6 * time.Hour
	// ChronicRemindEvery is how often an incident that no message of
	// its own repeats (it waits for the digest, or a roll-up named it)
	// is said again: "still failing, for 3d now". Without it such an
	// incident would be heard of once and never again.
	ChronicRemindEvery = format.Day
	// RepageWindow is how soon after a page resolved the same failure
	// may not page again: it is the same outage flapping, so it
	// notifies instead.
	RepageWindow = 2 * time.Hour
	// ReopenWindow is how soon after a told incident resolved the same
	// failure reopens it: a quick return is the outage flapping. One
	// that starts later is a new outage, a new incident linked to the
	// old one as its previous (it still does not page within
	// RepageWindow). It is shorter than RepageWindow, so an unrelated
	// outage hours later is not one more message in an old thread.
	ReopenWindow = time.Hour
	// ConfirmWindow is how long a recovered incident must stay healthy
	// to be marked "fix confirmed". It is shorter than ReopenWindow: a
	// failure that returns inside it is a recovery that did not hold,
	// and one that returns later but inside ReopenWindow is a return.
	ConfirmWindow = 30 * time.Minute
	// DigestReportEvery caps how long a periodic recurrence may stay out
	// of the digests: at least one digest a day lists it.
	DigestReportEvery = format.Day
	// RemindEvery is how often an incident that stays open is said
	// again: "still failing, for a week now".
	RemindEvery = format.Week
	// UnchangedFor caps the reminders of a problem that had no news
	// for this long: it is reminded at most once per UnchangedFor. A
	// deletion stuck for a year is not worth a weekly message.
	UnchangedFor = 30 * format.Day
	// PageUnchangedFor is how long a page may go with no news before
	// it is lowered to a notification (page_unchanged.go): it is
	// reminded of weekly from then on, and a new or worse failure
	// pages again.
	PageUnchangedFor = format.Week
)

// Resolve holds.
const (
	// StillBrokenMax bounds the extra hold of a workload that is still
	// short of replicas with failing pods (stillBroken): after this long
	// without a finding the incident resolves anyway. A pod no detector
	// flags would otherwise keep it, and its paging alert, open for
	// ever. It equals RepageWindow; a failure that returns within
	// ReopenWindow of the resolve reopens the same incident, and the
	// coverage check hands back a workload that is really down.
	StillBrokenMax = RepageWindow
)

// Updates while an incident is open.
const (
	// MaterialGap is the least time between two material-change updates
	// of one incident. A tier rise is not held back.
	MaterialGap = 10 * time.Minute
	// CauseHold is how long a cause never told before must stay the
	// cause, over at least two evaluations, before it is news; a cause
	// already told is never news again by itself (cause_told.go).
	CauseHold = 30 * time.Second
	// FixWatch is how long after a fix attempt an incident may keep
	// failing before the thread says so.
	FixWatch = 10 * time.Minute
	// RecentWindow is how far back "what changed" looks.
	RecentWindow = 30 * time.Minute
)

// Known problems and rhythms: what the incident has already told people.
const (
	// KnownAfter is how long a problem must have been heard about, from
	// its first heard occurrence, before its recurrences are known.
	KnownAfter = format.Day
	// RhythmWindow is how far back a rhythm is looked for.
	RhythmWindow = format.Day
	// routineWindow is how close to the same time of day occurrences
	// must be for an incident to be a routine.
	routineWindow = 45 * time.Minute
	// recurrenceWeek is the window of "the third time this week": the
	// timeline counts the occurrences inside it.
	recurrenceWeek = format.Week
)
