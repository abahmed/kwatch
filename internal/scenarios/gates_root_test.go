package scenarios

import (
	"fmt"

	"github.com/abahmed/kwatch/internal/scorecard"
)

// rootGates are the root-cause gates that count instead of averaging. The
// percentage gates let a confident wrong answer hide among many right
// ones, and judge only the final state; these do not. A scenario whose
// story is a legitimate revision opts out of the first-message gate with
// RevisesRoot; a hedge on an ambiguous label is not a wrong root.
func rootGates(
	verdicts []verdict, accuracy scorecard.Accuracy,
) []scorecard.Gate {
	first := 0
	for _, v := range verdicts {
		if v.wrongFirstRoot() {
			first++
		}
	}
	return []scorecard.Gate{
		scorecard.AtMost(
			"Wrong root stated at likely confidence or higher (labelled)",
			float64(accuracy.WrongStated),
			scorecard.GoalWrongStatedRoots, ""),
		scorecard.AtMost("Scenarios whose first message stated a wrong root",
			float64(first), scorecard.GoalWrongFirstRoots, ""),
	}
}

// foundLine says how the right roots were found, so a fallback to the
// failing entity is not mistaken for a found cause, how many wrong roots
// were stated, and how many scenarios stated one in some message (the
// gate reads the first message only).
func foundLine(a scorecard.Accuracy, verdicts []verdict) string {
	r := countRevisions(verdicts)
	return fmt.Sprintf("Right roots: %d with a stated cause, %d by falling "+
		"back to the failing entity with no stated cause, %d by stating "+
		"no cause as labelled. Wrong roots stated at likely confidence or "+
		"higher: %d (%d hedges on ambiguous labels tolerated). Wrong root "+
		"stated in some message: %d scenarios, %d of them labelled as "+
		"legitimate revisions (%d other revision labels never apply: "+
		"those scenarios state no wrong root).\n", a.CorrectStated,
		a.CorrectFallback, a.CorrectUnknown, a.WrongStated,
		a.ToleratedHedges, r.wrong, r.labelled, r.idle) +
		statedLines(a)
}

// revisions counts the scenarios that stated a wrong root in some
// message (wrong), how many of those carry a RevisesRoot label
// (labelled), and how many labels sit on scenarios that never state a
// wrong root (idle). A label is counted against the wrong roots it
// excuses, never against every scenario.
type revisions struct{ wrong, labelled, idle int }

func countRevisions(verdicts []verdict) revisions {
	var r revisions
	for _, v := range verdicts {
		stated := len(v.announcedWrong) > 0
		switch {
		case stated && v.expect.RevisesRoot:
			r.wrong++
			r.labelled++
		case stated:
			r.wrong++
		case v.expect.RevisesRoot:
			r.idle++
		}
	}
	return r
}

// statedRate is the stated-cause rate of a set of labelled cases: how
// often a message names a specific cause, and how many of those causes
// are wrong. It sits beside correct root, which also counts right
// fallbacks and right "no cause" answers. It is reported, not gated.
type statedRate struct {
	Cases   int     `json:"cases"`
	Stated  int     `json:"stated"`
	Wrong   int     `json:"wrong"`
	Percent float64 `json:"percent"`
}

// statedCauseRate measures the rate from the same counts the gates
// read; Percent is rounded to one decimal, as accuracyPercent is.
func statedCauseRate(a scorecard.Accuracy) statedRate {
	return statedRate{
		Cases: a.Cases, Stated: a.CausesStated(),
		Wrong:   a.WrongCauseStated,
		Percent: roundOne(a.StatedCausePercent()),
	}
}

// statedRateLine prints the stated-cause rate under the gate table, so
// the correct-root figure is not read as how often a cause is named.
func statedRateLine(a scorecard.Accuracy) string {
	r := statedCauseRate(a)
	return fmt.Sprintf("Stated-cause rate (reported, not a gate): names "+
		"a specific cause in %d of %d labelled cases (%.1f%%); %d wrong. "+
		"Correct root also counts %d right fallbacks to the failing "+
		"entity and %d right \"no cause\" answers.\n", r.Stated, r.Cases,
		r.Percent, r.Wrong, a.CorrectFallback, a.CorrectUnknown)
}

// statedLines report, without a gate, the trade-off of confirming
// causes: how many labelled cases a message states a wrong cause for,
// and how many it states no cause for.
func statedLines(a scorecard.Accuracy) string {
	return fmt.Sprintf("Wrong cause stated: %d of %d labelled cases.\n"+
		"No cause stated: %d of %d labelled cases.\n",
		a.WrongCauseStated, a.Cases, a.NoCauseStated, a.Cases)
}
