package detectors

import (
	"regexp"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// neededRecheck is how soon an object that has not made what it should is
// looked at again: a pod that needs it may appear at any moment.
const neededRecheck = 30 * time.Second

// neededGrace shortens the grace of a failed condition of an object that
// makes another (a Certificate, an ExternalSecret) while a pod waits for
// what it has not made: the pod fails already, and this is why.
func neededGrace(
	ctx detection.Context, e inventory.Entity, grace time.Duration,
) time.Duration {
	if grace != DefaultCustomFailing || ctx.Model == nil {
		return grace
	}
	for _, made := range ctx.Model.Related(
		e.ID, inventory.Produces, inventory.Outgoing,
	) {
		if ctx.Model.Exists(made) || !ctx.Readable(made.Kind) ||
			!ctx.Synced(made.Kind) {
			continue
		}
		for _, user := range ctx.Model.Related(
			made, inventory.References, inventory.Incoming,
		) {
			if user.Kind == kube.KindPod {
				return 0
			}
		}
		ctx.RecheckAfter(neededRecheck)
	}
	return grace
}

// retriedSince is when the failure of an object first showed, though its
// controller tries again and again: each try sets Ready to Unknown and
// back to False (Flux), which moves the condition's own time.
func retriedSince(
	ctx detection.Context, failing []failingCondition, since time.Time,
) time.Time {
	const key = "custom-retried"
	failed := false
	for _, c := range failing {
		failed = failed || (!c.unknown && !c.progress)
	}
	if !failed && (len(failing) == 0 || !ctx.Ongoing(key)) {
		return since
	}
	first := ctx.Onset(key, since)
	if since.IsZero() || first.Before(since) {
		return first
	}
	return since
}

// answered reports a controller that has judged the latest spec, whatever
// generation it says it observed: it set a failed condition after the spec
// last changed. Flux keeps the generation it last applied, so a spec that
// cannot be applied would look unread for ever.
func answered(e inventory.Entity, changed time.Time) bool {
	for _, c := range failingConditions(e) {
		if !c.unknown && c.since.After(changed) {
			return true
		}
	}
	return false
}

// pointedAt is a summary condition's message that only names the condition
// it follows: Karpenter's Ready says "Launched=Unknown".
var pointedAt = regexp.MustCompile(`^([A-Z][A-Za-z]+)=(?:Unknown|False)\b`)

// pointedMessage is message, or what the condition it names says.
func pointedMessage(e inventory.Entity, message string) string {
	if m := pointedAt.FindStringSubmatch(message); m != nil {
		if said := text(e, kube.ConditionKey(m[1])+
			kube.AttrConditionMessage); said != "" {
			return said
		}
	}
	return message
}
