package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// reminderSentences restate an incident that has stayed open: what
// fails, in the words of its own lead and with its cause when one is
// known, then how long, counted from when the problem started:
// "service-b in shop keeps crash looping because secret db does not
// exist; still failing, for two weeks now."
func reminderSentences(f caseFacts) []sentence {
	lead := leadSentences(f)
	lead[0] = stillFor(f, lead[0])
	lead = append(lead, strongestProof(f)...)
	lead = append(lead, partsSentences(f)...)
	return append(lead, attemptFailedSentences(f)...)
}

// stillFor ends a lead with how long the problem has lasted, counted
// from when it started: "...; still failing, for two weeks now."
func stillFor(f caseFacts, lead sentence) sentence {
	age := humanDuration(f.now.Sub(StartedAt(f.p)))
	text := strings.TrimSuffix(withoutSpan(lead.text), ".")
	lead.text = text + "; " + stillWords(f) + ", for " + age + " now."
	return lead
}

// reminderLead is the lead of an announcement that a reminder became:
// the first own message of an incident a roll-up or a digest listed
// hours before. It still says how long the problem has lasted, as the
// reminder would have.
func reminderLead(f caseFacts, lead []sentence) []sentence {
	if f.reason != incident.ReasonReminder || len(lead) == 0 {
		return lead
	}
	lead[0] = stillFor(f, lead[0])
	return lead
}

// failingAgainSentences tell that a page that had resolved is back,
// with the count the incident carries (RepeatCount), so consecutive
// returns do not read alike: "api in shop is failing again: 4th time
// in two hours."
func failingAgainSentences(f caseFacts) []sentence {
	if left(f) {
		return leftSentences(f)
	}
	if f.keepsComing {
		return keepsComingSentences(f)
	}
	if f.recurring && f.p.Tier == incident.Digest {
		// A return that rose above the quiet tier (another failure, a
		// worse one) is told in full, as any return is.
		return recurringReturnSentences(f)
	}
	subject := leadSubject(f)
	if anotherSubject(f, subject) {
		return append(leadSentences(f), strongestProof(f)...)
	}
	text := f.leadName(subject) + " is failing again" + returnWords(f)
	if f.p.RepeatCount > 0 {
		window := incident.LatestRepeatWindow(f.p)
		text += ": " + humanizeText(
			incident.RepeatPhrase(f.p.RepeatCount, window))
	}
	out := append([]sentence{{part: partLead,
		text: capitalName(subject, endSentence(text))}},
		causedBySentences(f)...)
	out = append(out, strongestProof(f)...)
	out = append(out, repeatSentences(f)...)
	out = append(out, fixDidNotHoldSentences(f)...)
	if len(out) == 1 && f.ok {
		// Nothing says why: say at least what fails.
		out = append(out, sentence{part: partProof, reason: reasonWords,
			text: "It " + endSentence(leadState(f))})
	}
	return out
}

// anotherSubject reports a cause that came back with an object the
// thread never named: a second claim that asks for the same missing
// storage class fails for the first time, so it is told as such.
func anotherSubject(f caseFacts, subject inventory.EntityID) bool {
	before := f.p.Subject
	return before != (inventory.EntityID{}) && before != subject &&
		subject != f.p.Root && before != f.p.Root &&
		f.p.Belongs[before] != f.p.Root &&
		f.p.Belongs[subject] != f.p.Root
}

// stillWords say what is still so: "still failing", "still down", or,
// for a condition that fails nothing (a quota used up with nothing
// refused, a container throttled but ready), "still the case".
func stillWords(f caseFacts) string {
	if standing(f.members) {
		return "still the case"
	}
	return "still " + downWord(f.p)
}

// standing reports members that hold nothing that fails: every failure
// among them only degrades, or all of them are configuration advice.
func standing(members []detection.Finding) bool {
	conditions := false
	for _, m := range failing(members) {
		if m.Health != detection.Degraded && m.Health != detection.Healthy {
			return false
		}
		conditions = true
	}
	return conditions || onlyAdvisory(members)
}

// IsStanding reports an incident that is a condition, not a failure: a
// digest lists it as still open instead of still failing.
func IsStanding(p incident.Incident) bool {
	return standing(sortedMembers(p))
}
