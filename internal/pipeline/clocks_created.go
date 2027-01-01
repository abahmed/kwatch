package pipeline

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The change history persists no creation of a pod or of a custom
// resource: they churn (persistsChange). A restart lists those objects
// again without a creation, so a failure the run before blamed on one,
// or was about to, is explained without it. The creations of the last
// clockRecent are saved with the detection clocks instead, and come
// back with them: after a short downtime only, as the other clocks.

// maxSavedCreations bounds the creations one export holds, the newest
// first.
const maxSavedCreations = 2048

// recentCreations lists the creations the model holds from since on
// that the change history does not persist, oldest first, at most the
// newest maxSavedCreations.
func recentCreations(
	model *inventory.Model, since time.Time,
) []inventory.Change {
	var out []inventory.Change
	for _, set := range model.RecentChangeSets(since) {
		for _, change := range set.Changes {
			if change.Created && !change.At.Before(since) &&
				!persistsChange(change) {
				out = append(out, change)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b inventory.Change) int {
		return a.At.Compare(b.At)
	})
	return out[max(0, len(out)-maxSavedCreations):]
}

// withSavedCreations adds to changes the creations the clocks restored
// that are not among them.
func withSavedCreations(
	changes, saved []inventory.Change,
) []inventory.Change {
	seen := map[heldKey]bool{}
	for _, change := range changes {
		seen[keyOfChange(change)] = true
	}
	for _, change := range saved {
		if change.Entity.IsZero() || change.At.IsZero() ||
			seen[keyOfChange(change)] {
			continue
		}
		seen[keyOfChange(change)] = true
		changes = append(changes, change)
	}
	return changes
}
