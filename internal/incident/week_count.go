package incident

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Told reports an occurrence people were told of: it was announced, or
// it paged. A blip that recovered inside its settle, or a root another
// incident took over first, was told to nobody.
func (o Occurrence) Told() bool { return o.Heard || o.Page }

// TimesThisWeek is how many times people were told of p's root failing
// within recurrenceWeek of now, this time included: the told
// occurrences History keeps at p's root (Occurrence.At). It is the one
// "Nth time this week" count: the timeline note and every message read
// it, so they never give two numbers for one return. It is never below
// RepeatCount, the "Nth time in 2h" count p told last, which only
// grows. The dashboard's "failed again N times" is another count on
// purpose: every opening, silent returns included, with no week
// (dashboard failedAgain).
func (p Incident) TimesThisWeek(now time.Time) int {
	n := 1
	for _, o := range p.History {
		if o.Told() && !o.Opened.IsZero() &&
			now.Sub(o.Opened) <= recurrenceWeek && o.At(p.Root) {
			n++
		}
	}
	return max(n, p.RepeatCount)
}

// At reports an occurrence of a failure at root. A recurrence keeps the
// history of the incident it is linked to, which may have ended at
// another root: it was revised away from this root, or only inherited
// it (past_roots.go). Such an occurrence is another problem, linked for
// its history but no earlier time of this one. The root is the object
// itself: a node or a cluster-wide root has no namespace, and a failure
// signature is its error text. The Fingerprint names the root it ended
// at; an older record without one counts.
func (o Occurrence) At(root inventory.EntityID) bool {
	return o.Fingerprint == "" ||
		o.Fingerprint == FingerprintOf(root, o.Trigger, o.Mode)
}

// againNote is the timeline note of a return: "happened again (3rd time
// this week, last time Mon 10:00 UTC)". The count is said only when an
// earlier time was told: a return after blips nobody heard of is no
// "1st time this week". last, when set, names when the last time was.
func againNote(times int, last string) string {
	var parts []string
	if times > 1 {
		parts = append(parts, ordinal(times)+" time this week")
	}
	if last != "" {
		parts = append(parts, "last time "+last)
	}
	if len(parts) == 0 {
		return "happened again"
	}
	return "happened again (" + strings.Join(parts, ", ") + ")"
}

// lastTimeAt names when the previous occurrence opened, in UTC.
func lastTimeAt(previous *Incident) string {
	return previous.Opened.UTC().Format("Mon 15:04") + " UTC"
}
