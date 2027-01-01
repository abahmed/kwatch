package detectors

import (
	"slices"
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// unusualEventMin is how many times a Warning event kwatch has no
// detector for must repeat within EventWindow before it is a finding.
// One such event is noise; the same one three times is a pattern worth
// a look in the digest.
const unusualEventMin = 3

// warnsOfOthers reports an object whose Warning events are not about
// itself. Operators write Warnings about what they process onto their own
// object: a resource that reports itself healthy is not what is wrong,
// however many there are. A policy engine writes what it denied onto the
// policy: the policy works, and what it denied has its own finding.
func warnsOfOthers(e inventory.Entity) bool {
	_, healthy := readySince(e)
	return flag(e, kube.AttrCustom) && healthy ||
		slices.Contains(kube.RefusalGroups(), e.ID.Group) &&
			!saysUnhealthy(e)
}

// unusualEvents turns Warning events kwatch knows nothing about into one
// informational finding per event reason, once they repeat. The event
// text is quoted, never interpreted: the finding says what Kubernetes
// said and how often, so a new failure type is seen before kwatch has a
// detector for it.
func unusualEvents(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if warnsOfOthers(e) {
		return nil
	}
	custom := flag(e, kube.AttrCustom)
	var order []string
	byReason := map[string]*eventGroup{}
	since := ctx.Now.Add(-EventWindow)
	// recent counts each reason's occurrences inside the window: a note's
	// own count also holds Events of hours ago.
	recent := map[string]inventory.Tally{}
	// recurred marks a reason seen again in a later quarter hour than
	// its first sighting. It counts as repeating even when each sighting
	// came as a fresh Event with a count of one, too few to reach
	// unusualEventMin. A failure that recurs after its first finding
	// cleared is reported again this way. A custom resource needs
	// unusualEventMin in the window: controllers there write one fresh
	// event per item.
	recurred := map[string]bool{}
	for _, note := range ctx.Model.Notes(e.ID, since) {
		if !note.Warning || knownEvent(note.Reason, e.ID.Kind) ||
			quotedByService(e) || recoveredBefore(e, note) {
			continue
		}
		// The window includes a note exactly EventWindow old, so the
		// recheck falls just after it: a finding must clear when its
		// last event ages out, not stay until the next event.
		ctx.RecheckAfter(
			note.At.Add(EventWindow).Sub(ctx.Now) + time.Nanosecond)
		group, seen := byReason[note.Reason]
		if !seen {
			group = &eventGroup{}
			byReason[note.Reason] = group
			order = append(order, note.Reason)
		}
		group.add(note, detection.Info)
		recent[note.Reason] = recent[note.Reason].Add(note.TallySince(since))
		if !custom && note.At.Sub(note.FirstSeen) > EventWindow {
			recurred[note.Reason] = true
		}
	}
	var out []detection.Finding
	for _, reason := range order {
		if f, ok := unusualFinding(e, reason, byReason[reason],
			recent[reason], recurred[reason]); ok {
			out = append(out, keptSince(ctx, f))
		}
	}
	return out
}

// saysUnhealthy reports a custom resource with a failing condition: Ready
// is there and not True, or another condition says it fails.
func saysUnhealthy(e inventory.Entity) bool {
	if _, told := e.Attribute(kube.ConditionKey("Ready")); !told {
		return false
	}
	_, healthy := readySince(e)
	return !healthy
}

// unusualFinding is the finding of one unknown Warning event reason: a
// failed delete of a resource in use at once, any other once it
// repeats.
func unusualFinding(
	e inventory.Entity, reason string, group *eventGroup,
	recent inventory.Tally, recurred bool,
) (detection.Finding, bool) {
	if inUseDeleteFailure(group.newest.Message) &&
		!flag(e, kube.AttrDeleting) {
		return inUseDeleteFinding(reason, group), true
	}
	if recent.Count < unusualEventMin && !recurred {
		return detection.Finding{}, false
	}
	return detection.Finding{
		Reason:   reasons.UnusualEvent(reason),
		Severity: detection.Info, Mode: detection.ModeUnusualEvent,
		Since:   group.newest.At,
		Summary: unusualSummary(reason, recent),
		Evidence: []detection.Evidence{
			{Label: "event", Value: group.newest.Message},
			{Label: "occurrences", Value: strconv.Itoa(recent.Count)},
		},
	}, true
}

// knownEvent reports whether a Warning event reason is already detected,
// either from the event itself or from the state of an object of the
// kind. The same reason on another kind is unknown: a custom resource's
// controller may say "Failed" or "BackOff" about something no state shows.
func knownEvent(reason string, kind inventory.Kind) bool {
	_, detected := detection.EventSeverity(reason)
	return detected || detection.ShownByStateOn(reason, kind)
}

// unusualSummary says what Kubernetes reported. A reason that recurred
// with a count of one or two has no count worth quoting.
func unusualSummary(reason string, recent inventory.Tally) string {
	if recent.Count < unusualEventMin {
		return "Kubernetes reported " + reason + " again"
	}
	return "Kubernetes reported " + reason + " " +
		strconv.Itoa(recent.Count) + " times" + tallyWhen(recent)
}

// tallyWhen says when the counted occurrences happened, in UTC, so the
// summary stays true however late a digest sends it: "between 10:58
// and 11:06 UTC", or ", the last at 10:05 UTC" when they fall in one
// minute or some came on an Event first seen with a count, of a time
// not known (as after a restart of kwatch).
func tallyWhen(recent inventory.Tally) string {
	last := recent.Last.UTC().Format("15:04")
	first := recent.First.UTC().Format("15:04")
	if recent.Earlier || first == last {
		return ", the last at " + last + " UTC"
	}
	return " between " + first + " and " + last + " UTC"
}
