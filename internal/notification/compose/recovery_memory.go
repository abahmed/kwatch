package compose

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// recentReturn is the last occurrence of an incident that fails again
// less than incident.ConfirmWindow after that occurrence recovered, and
// how soon it came back. ok is false for a return
// after the window, which the recurrence line already covers, and after
// a split, which recovered nothing.
func recentReturn(f caseFacts) (incident.Occurrence, time.Duration, bool) {
	o, ok := f.p.LastOccurrence()
	if !ok || o.Resolved.IsZero() || o.Split {
		return incident.Occurrence{}, 0, false
	}
	gap := f.p.Opened.Sub(o.Resolved)
	if gap < 0 || gap > incident.ConfirmWindow {
		return incident.Occurrence{}, 0, false
	}
	return o, gap, true
}

// returnWords say how soon a failure came back, to follow "is failing
// again": " 12 minutes after it recovered". Empty when it is not a
// recent return.
func returnWords(f caseFacts) string {
	_, gap, ok := recentReturn(f)
	if !ok {
		return ""
	}
	return " " + humanDuration(gap) + " after it recovered"
}

// fixDidNotHoldSentences say which fix did not hold when the failure
// came back soon after it: "The rollback to revision 13 did not hold."
// Nothing when kwatch did not see what fixed it: "failing again N
// minutes after it recovered" already says the recovery did not hold.
func fixDidNotHoldSentences(f caseFacts) []sentence {
	o, _, ok := recentReturn(f)
	if !ok || o.FixWhat == "" {
		return nil
	}
	return []sentence{{part: partRecurrence, text: didNotHoldText(f, o)}}
}

// didNotHoldText words what became of the change o recovered after. A
// change someone undid did not fail.
func didNotHoldText(f caseFacts, o incident.Occurrence) string {
	if o.FixWhat == string(incident.FixNodeReplaced) {
		return "The failure came back after its node was replaced."
	}
	c := f.p.LastFixUndone()
	if c == nil {
		return "The " + o.FixWhat + " did not hold."
	}
	when := incident.MomentWords(f.now, c.At) + "."
	if who := person(c.Actor); who != "" {
		return who + " undid the " + o.FixWhat + " " + when
	}
	return "The " + o.FixWhat + " was undone " + when
}
