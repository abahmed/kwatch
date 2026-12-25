package compose

import "github.com/abahmed/kwatch/internal/incident"

// keepsComingBackNote is the last sentence of the one message that
// says an incident keeps coming back, and where its returns go now.
const keepsComingBackNote = "Later returns post here as short updates, " +
	"and once a day in the digest."

// keepsComingSentences tell the thread, once, that the incident keeps
// coming back: "api in shop keeps coming back: 3rd time in two hours."
// Its later returns are short updates of the thread and lines of the
// digest.
func keepsComingSentences(f caseFacts) []sentence {
	subject := leadSubject(f)
	text := f.leadName(subject) + " keeps coming back"
	if f.p.RepeatCount > 0 {
		window := incident.LatestRepeatWindow(f.p)
		text += ": " + humanizeText(
			incident.RepeatPhrase(f.p.RepeatCount, window))
	}
	out := []sentence{{part: partLead,
		text: capitalName(subject, endSentence(text))}}
	if cause, why := chosenLead(f); why {
		// It interrupts once more, so it says why too.
		out = append(out, sentence{part: partCause,
			text: "Cause: " + endSentence(cause)})
	}
	out = append(out, strongestProof(f)...)
	return append(out, sentence{part: partFollowUp,
		text: keepsComingBackNote})
}

// recurringReturnSentences word a later return of an incident that
// keeps coming back. In the thread it is one short sentence, "api in
// shop is failing again: 4th time in two hours.", since the thread
// already holds the story. In a digest it is the line "api in shop
// keeps coming back: 4 times in two hours".
func recurringReturnSentences(f caseFacts) []sentence {
	subject := leadSubject(f)
	window := incident.RecurringWindow(f.p, f.now)
	text := f.leadName(subject) + " is failing again"
	if f.inList {
		text = f.leadName(subject) + " keeps coming back"
	}
	if f.p.RepeatCount > 0 {
		count := incident.RepeatPhrase(f.p.RepeatCount, window)
		if f.inList {
			count = incident.RepeatTimes(f.p.RepeatCount, window)
		}
		text += ": " + humanizeText(count)
	}
	return []sentence{{part: partLead,
		text: capitalName(subject, endSentence(text))}}
}
