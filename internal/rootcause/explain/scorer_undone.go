package explain

import (
	"maps"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ProofUndone says the change a cause blames was put back, and what
// started after that fails the same.
const ProofUndone rootcause.ProofCode = "undone-still-fails"

func init() {
	scorers = append(scorers, scorer{"undone", scoreUndone})
}

// scoreUndone is the check a person makes after a rollback: the edit is
// gone and it still fails, so it was not the edit. That rules it out:
// another cause that fits wins, and without one the failure stands on its
// own instead of on a change that is no longer there. A failure that began
// with the undoing is the opposite: putting the value back broke it.
func scoreUndone(v *view, c *candidate) outcome {
	direct := c.direct()
	if len(direct) == 0 {
		return outcome{}
	}
	at := undoneAt(v.changesOf(c.id))
	if at.IsZero() {
		return outcome{}
	}
	for _, effect := range direct {
		if !c.covers[effect].match.causeMode.Within(ModeChanged) ||
			!v.startOf(effect).t.Before(at) ||
			!v.failedRunSince(effect, at) {
			return outcome{}
		}
	}
	return outcome{code: ProofUndone,
		veto: "its change was undone and what started since still fails"}
}

// undoneAt is when every field the changes edited had its first value
// again, or zero when one still differs. The data of a ConfigMap or Secret
// is compared by its hash. Changes are oldest first; one
// without fields (a creation, a deletion) cannot be judged.
func undoneAt(changes []inventory.Change) time.Time {
	if n := len(changes); n > 1 && changes[0].Was != "" {
		if changes[n-1].Revision != changes[0].Was {
			return time.Time{}
		}
		return changes[n-1].At
	}
	if len(changes) < 2 {
		return time.Time{}
	}
	first, now := map[string]string{}, map[string]string{}
	for _, change := range changes {
		if len(change.Fields) == 0 {
			return time.Time{}
		}
		for _, f := range change.Fields {
			if _, seen := first[f.Path]; !seen {
				first[f.Path] = f.Before
			}
			now[f.Path] = f.After
		}
	}
	if !maps.Equal(first, now) {
		return time.Time{}
	}
	return changes[len(changes)-1].At
}

// failedRunSince reports a container of effect that started after at and
// whose run ended in a failure.
func (v *view) failedRunSince(effect inventory.EntityID, at time.Time) bool {
	pods := []inventory.EntityID{effect}
	if pod, ok := v.podOf(effect); ok {
		pods[0] = pod
	} else if effect.Kind != kube.KindPod {
		pods = rootcause.OwnedPods(v.s.Model, effect)
	}
	for _, pod := range pods {
		for _, id := range v.s.Model.Related(
			pod, inventory.PartOf, inventory.Incoming,
		) {
			e, ok := v.s.Model.Entity(id)
			if !ok || !v.unitFailing(id) {
				continue
			}
			started, ok := e.Attribute(kube.AttrLastStarted)
			if ok && started.Value.AsTime().After(at) {
				return true
			}
		}
	}
	return false
}
