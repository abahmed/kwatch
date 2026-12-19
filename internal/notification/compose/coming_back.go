package compose

import (
	"time"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/incident"
)

// stillReturningSentences word the daily digest line of an open
// incident whose failure keeps coming back inside its hold: "api in
// shop keeps coming back: 90 times in 24 hours."
func stillReturningSentences(f caseFacts) []sentence {
	times, window := f.p.HeldReturns()
	return comingBackLead(f, times, window)
}

// listedReturnLead is the lead of a digest line that announces a return
// of a failure an earlier digest listed: its readers saw it before, so
// the line says how often it came back in the last day, not what it is.
// It is nil for any other announcement.
func listedReturnLead(f caseFacts) []sentence {
	if !f.inList || f.p.Tier != incident.Digest {
		return nil
	}
	times := incident.DayReturns(f.p, f.now)
	if times < 2 {
		return nil
	}
	return comingBackLead(f, times, format.Day)
}

// comingBackLead is "api in shop keeps coming back: 4 times in 24
// hours.", without the count when none is known.
func comingBackLead(
	f caseFacts, times int, window time.Duration,
) []sentence {
	subject := leadSubject(f)
	text := f.leadName(subject) + " keeps coming back"
	if times > 0 {
		text += ": " + humanizeText(incident.RepeatTimes(times, window))
	}
	return []sentence{{part: partLead,
		text: capitalName(subject, endSentence(text))}}
}
