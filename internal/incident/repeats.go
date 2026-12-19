package incident

import (
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/format"
)

// repeatsPage reports a page-tier incident that re-opened a page which
// resolved within RepageWindow.
func repeatsPage(p *Incident, now time.Time) bool {
	for _, o := range p.History {
		if o.Page && now.Sub(o.Resolved) <= RepageWindow &&
			(p.Mode == "" || o.Mode == "" || o.Mode == p.Mode) {
			return true
		}
	}
	return false
}

// repeatRun counts the earlier occurrences a return at opened repeats,
// and when the earliest of them opened. Walking back from opened, each
// occurrence that resolved within RepageWindow of the next opening
// continues the run, and counts when people were told of it (announced
// or paged, whatever the tier now) and it failed the same way; the
// first gap longer than RepageWindow ends it. A page and a notification
// therefore count alike, and the run of one incident only grows: each
// reopen adds a told occurrence that resolved within ReopenWindow.
func repeatRun(p *Incident, opened time.Time) (int, time.Time) {
	count, next, first := 0, opened, opened
	for i := len(p.History) - 1; i >= 0; i-- {
		o := p.History[i]
		if o.Resolved.IsZero() || next.Sub(o.Resolved) > RepageWindow {
			break
		}
		next = o.Opened
		if (o.Heard || o.Page) && sameFailure(p, o) {
			count, first = count+1, o.Opened
		}
	}
	return count, first
}

// sameFailure reports an occurrence that failed the way p fails: one of
// them names no mode, or they share one (sharesMode, so a member that
// came or went since does not split one failure in two).
func sameFailure(p *Incident, o Occurrence) bool {
	return p.Mode == "" || o.Mode == "" || o.sharesMode(*p)
}

// repeatTimes is the count people read in "failing again: 3rd time in
// 2h" for a return at opened, this one included. It is never below one
// more than the count p told last, so one incident's count only grows.
func repeatTimes(p *Incident, opened time.Time) int {
	count, _ := repeatRun(p, opened)
	return max(count+1, p.RepeatCount+1)
}

// RepeatWindow is the window the count of a return of p at opened is
// told in: RepageWindow, or the time since the earliest occurrence it
// counts, in whole hours, when that is longer. A failure back every 45
// minutes for four hours is the "6th time in 4h", never "in 2h".
func RepeatWindow(p Incident, opened time.Time) time.Duration {
	_, first := repeatRun(&p, opened)
	span := opened.Sub(first)
	if span <= RepageWindow {
		return RepageWindow
	}
	return (span + time.Hour - 1) / time.Hour * time.Hour
}

// LatestRepeatWindow is the window of the count p carries
// (RepeatCount): from the earliest occurrence of its run to its latest
// return, the opening or a return inside its hold since (lastReturn).
// A return inside the hold counts, so the window it is told in reaches
// it: the 6th time over five hours is never "in 2h".
func LatestRepeatWindow(p Incident) time.Duration {
	return RecurringWindow(p, lastReturn(&p))
}

// RepeatPhrase words how often an incident came back within window:
// "4th time in 2h". Writers humanize it with the count they read from
// Incident.RepeatCount and the window of LatestRepeatWindow.
func RepeatPhrase(times int, window time.Duration) string {
	return ordinal(times) + " time in " + windowText(window)
}

// repeatNote words a held repeat in the timeline: "failing again: 4th
// time in 2h".
func repeatNote(times int, window time.Duration) string {
	return "failing again: " + RepeatPhrase(times, window)
}

// windowText words a duration as whole hours or whole minutes: "2h",
// "90m". Duration.String would give "2h0m0s".
func windowText(d time.Duration) string {
	if d%time.Hour == 0 {
		return strconv.Itoa(int(d/time.Hour)) + "h"
	}
	return strconv.Itoa(int(d/time.Minute)) + "m"
}

// DigestWorthy reports whether a digest-tier incident that resolved
// before its digest went out is still worth a line in it. A first
// occurrence is a blip nobody needs. A recurrence is reported, so a
// problem that comes back after each resolve does not stay unseen, except
// that periodic noise (a rhythm) is reported only when no digest listed
// it in the last DigestReportEvery.
func DigestWorthy(p Incident, now time.Time) bool {
	if len(p.History) == 0 {
		return false
	}
	if !hasRhythm(&p) {
		return true
	}
	last := p.DigestedAt
	for _, o := range p.History {
		if o.Digested.After(last) {
			last = o.Digested
		}
	}
	return last.IsZero() || now.Sub(last) >= DigestReportEvery
}

// DayReturns is how many times the failure of p opened in the day
// before now, this time included, once a digest listed an earlier
// occurrence of it; zero before. A digest line of such a return says
// "keeps coming back: 12 times in 24 hours": its readers saw it before.
func DayReturns(p Incident, now time.Time) int {
	listed := false
	for _, o := range p.History {
		listed = listed || !o.Digested.IsZero()
	}
	if !listed {
		return 0
	}
	times := 0
	for _, at := range p.Occurrences {
		if now.Sub(at) <= format.Day {
			times++
		}
	}
	return times
}
