package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// beganAfterShared reports an alternative that went wrong only after
// the failures it shares with the chosen cause had begun, by more than
// TemporalSlack: the effect was already under way when it began, so it
// cannot be why the effect started and is no second explanation of it.
// The times are the ones the findings and the alternative recorded.
func (a *areaPlacer) beganAfterShared(alt, chosen explain.Cause) bool {
	if alt.Began.IsZero() {
		return false
	}
	var first time.Time
	for _, id := range alt.Covers {
		if !slices.Contains(chosen.Covers, id) {
			continue
		}
		if onset, ok := a.onsetOf(id); ok &&
			(first.IsZero() || onset.Before(first)) {
			first = onset
		}
	}
	return !first.IsZero() &&
		alt.Began.After(first.Add(explain.TemporalSlack))
}

// onsetOf is when the failure began: the earliest failing finding of
// the entity or, for a pod, of its containers. Configuration risks do
// not count.
func (a *areaPlacer) onsetOf(id inventory.EntityID) (time.Time, bool) {
	ids := []inventory.EntityID{id}
	if id.Kind == kube.KindPod && a.s.Model != nil {
		ids = append(ids, a.s.Model.Related(id, inventory.PartOf,
			inventory.Incoming)...)
	}
	var onset time.Time
	for _, entity := range ids {
		for _, f := range a.s.Findings[entity] {
			if f.Advisory || f.Since.IsZero() {
				continue
			}
			if onset.IsZero() || f.Since.Before(onset) {
				onset = f.Since
			}
		}
	}
	return onset, !onset.IsZero()
}
