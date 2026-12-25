package explain

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ProofCuredBefore says a change of the cause ended the same failure of
// the same workload before.
const ProofCuredBefore rootcause.ProofCode = "cured-before"

// CuredBeforeWeight tells apart two causes that fit alike; it is small,
// because the same symptom can have another cause this time.
const CuredBeforeWeight = 0.08

// cureHeldFor is how long the failure must have stayed away for the
// change to count as what ended it.
const cureHeldFor = 30 * time.Minute

// Cure is one earlier failure of a workload that ended with a change.
type Cure struct {
	// On is the object whose change ended it.
	On inventory.EntityID
	// Modes are how the workload failed then.
	Modes []detection.Mode
	// At is when it ended.
	At time.Time
}

func init() {
	scorers = append(scorers, scorer{"cured", scoreCuredBefore})
}

// scoreCuredBefore is what a colleague who was there last time knows: the
// workload failed like this before and changing this object ended it. It
// only counts when the object changed again since, so a memory never
// blames something that did not move. When changes of several objects
// ended it in the past, the latest one speaks.
func scoreCuredBefore(v *view, c *candidate) outcome {
	if c.isSelf() || len(v.s.Cures) == 0 {
		return outcome{}
	}
	changes := v.changesOf(c.id)
	if len(changes) == 0 {
		return outcome{}
	}
	latest := changes[len(changes)-1].At
	for _, effect := range c.direct() {
		cure, ok := v.lastCure(effect)
		if ok && cure.On == c.id && latest.After(cure.At) {
			return outcome{weight: CuredBeforeWeight, code: ProofCuredBefore,
				text: "changing it ended the same failure before"}
		}
	}
	return outcome{}
}

// lastCure is the latest cure of the effect's workload when it failed the
// way it fails now.
func (v *view) lastCure(effect inventory.EntityID) (Cure, bool) {
	start := v.startOf(effect).t
	var last Cure
	for _, cure := range v.s.Cures[v.workloadOf(effect)] {
		if start.Sub(cure.At) < cureHeldFor || !cure.At.After(last.At) {
			continue
		}
		if slices.ContainsFunc(v.s.Findings[effect],
			func(f detection.Finding) bool {
				return slices.ContainsFunc(cure.Modes, f.Mode.Within)
			}) {
			last = cure
		}
	}
	return last, !last.At.IsZero()
}
