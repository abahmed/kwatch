package scenarios

import (
	"context"
	"flag"
	"sort"
	"testing"

	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// The weight shake measures how much an answer owes to the numbers in
// the engine and how much to the evidence: every prior and score moves
// at random by up to shakeShare, and at most wrongShare of the right
// answers may turn into a wrong one. Two causes that score close are
// already told as rivals (rootcause.RivalMargin), so what flips here is a
// cause that a shaken weight took below the floor. Losing the cause (it
// is hedged or left unknown) is counted but allowed: the engine then says
// less, not something false.
//
// By default one scenario in shakeSample runs; -shake-all runs them all.
var shakeAll = flag.Bool("shake-all", false,
	"shake the weights over every labelled scenario")

const (
	shakeShare  = 0.15
	wrongShare  = 0.015
	shakeSample = 16
	shakeSeeds  = 2
)

func TestShakenWeightsRarelyChangeTheCause(t *testing.T) {
	t.Parallel()
	list := library()
	var picked []scenario
	for i, s := range list {
		if *shakeAll || i%shakeSample == 0 {
			picked = append(picked, s)
		}
	}
	runs := make([]shakeRun, len(picked))
	t.Run("shake", func(t *testing.T) {
		for i, s := range picked {
			t.Run(s.expect.Name, func(t *testing.T) {
				t.Parallel()
				runs[i] = shakeScenario(t, s)
			})
		}
	})
	lost, wrong := 0, []string{}
	for _, r := range runs {
		lost += r.lost
		wrong = append(wrong, r.wrong...)
	}
	sort.Strings(wrong)
	t.Logf("%d scenarios, %d seeds, weights moved by up to %.0f%%: "+
		"%d answers lost, %d turned wrong", len(picked), shakeSeeds,
		shakeShare*100, lost, len(wrong))
	for _, w := range wrong {
		t.Logf("a shaken weight states a wrong cause: %s", w)
	}
	// The sample is small, so one flip in it is always allowed.
	allowed := max(1, int(wrongShare*float64(len(picked)*shakeSeeds)))
	if len(wrong) > allowed {
		t.Errorf("%d answers turned wrong, at most %d may: the engine "+
			"leans on its numbers more than on evidence", len(wrong),
			allowed)
	}
}

// shakeRun is what changed over a scenario's shaken replays.
type shakeRun struct {
	lost  int
	wrong []string
}

func shakeScenario(t *testing.T, s scenario) shakeRun {
	t.Helper()
	log := s.generate(scenarioStart, "")
	opts := s.expect.options(log.Start)
	replayed := func(a explain.Ablation) verdict {
		result, err := replay.Run(context.Background(), log,
			withSync(newAblatedDependencies(a), opts), opts)
		if err != nil {
			t.Fatal(err)
		}
		return judge(s.expect, log, result)
	}
	base := replayed(explain.Ablation{})
	var out shakeRun
	for seed := int64(1); seed <= shakeSeeds; seed++ {
		v := replayed(explain.Ablation{Shake: shakeShare, Seed: seed})
		if statedRoots(v) < statedRoots(base) {
			out.lost++
		}
		for _, root := range v.announcedWrong {
			if !containsText(base.announcedWrong, root) {
				out.wrong = append(out.wrong, s.expect.Name+": "+root)
			}
		}
	}
	return out
}

// statedRoots counts the labelled roots a verdict got right with a
// stated cause.
func statedRoots(v verdict) int {
	n := 0
	for _, c := range v.cases {
		if c.Correct {
			n++
		}
	}
	return n
}

func containsText(list []string, text string) bool {
	for _, item := range list {
		if item == text {
			return true
		}
	}
	return false
}
