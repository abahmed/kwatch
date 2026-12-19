package compose

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// recentReturn is the last occurrence of an incident that fails again
// less than incident.ConfirmWindow after that occurrence recovered, and
// how soon it came back. ok is false in Community, and for a return
// after the window, which the recurrence line already covers.
func recentReturn(f caseFacts) (incident.Occurrence, time.Duration, bool) {
	if f.community {
		return incident.Occurrence{}, 0, false
	}
	o, ok := f.p.LastOccurrence()
	if !ok || o.Resolved.IsZero() {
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
	return []sentence{{part: partRecurrence,
		text: "The " + o.FixWhat + " did not hold."}}
}
