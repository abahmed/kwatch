package scenarios

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/abahmed/kwatch/internal/scorecard"
)

// The stability ratchet holds the answer stability and honesty numbers
// where they are: how often an incident changed the cause it told, how
// often a wrong cause was told at any time, how long the right one took,
// and how much of it was answered at all. testdata/stability.txt records
// the current values. A number that gets worse fails the gate, and so does
// one that gets better, so a gain is written down on purpose and cannot
// be given back later:
//
//	go test ./internal/scenarios -run TestScorecardGates -update-stability
var updateStability = flag.Bool("update-stability", false,
	"rewrite testdata/stability.txt with the numbers measured now")

var stabilityPath = filepath.Join("testdata", "stability.txt")

const stabilityHeader = "# Answer stability and honesty of the labelled " +
	"scenarios.\n" +
	"# A worse number fails the scorecard gate, and so does a better one " +
	"until\n# this file records it: see stability_gate_test.go.\n"

// stabilityResult is what the labelled scenarios add to the card.
type stabilityResult struct {
	stability scorecard.Stability
	coverage  scorecard.Coverage
	baseline  scorecard.Baseline
	// problems are the ways the numbers left the recorded baseline.
	problems []string
}

// stabilityGate is the ratchet as a scorecard gate.
func stabilityGate(problems []string) scorecard.Gate {
	gate := scorecard.AtMost(
		"Answer stability and honesty vs recorded baseline (ratchet)",
		float64(len(problems)), 0, "")
	if len(problems) > 0 {
		shown := problems[:min(3, len(problems))]
		gate.Value += ": " + strings.Join(shown, "; ")
	}
	return gate
}

// checkStability compares the numbers with testdata/stability.txt, or
// rewrites it with -update-stability.
func checkStability(r *stabilityResult) error {
	metrics := scorecard.RatchetMetrics(r.stability, r.coverage)
	if *updateStability {
		text := scorecard.RenderBaseline(stabilityHeader, metrics)
		return os.WriteFile(stabilityPath, []byte(text), 0o600)
	}
	data, err := os.ReadFile(stabilityPath)
	if err != nil {
		return fmt.Errorf("%w; create it with: go test ./internal/"+
			"scenarios -run TestScorecardGates -update-stability", err)
	}
	baseline, err := scorecard.ParseBaseline(string(data))
	if err != nil {
		return err
	}
	r.problems = scorecard.RatchetProblems(baseline, metrics)
	return nil
}

// stabilityLines render the stability numbers for the report.
func stabilityLines(r stabilityResult) string {
	s, c, b := r.stability, r.coverage, r.baseline
	var out strings.Builder
	fmt.Fprintf(&out, "Cause changes per incident told (%d incidents): "+
		"most %d, mean %.3f. Worst: %s.\n", s.Incidents, s.MostRevisions,
		s.MeanRevisions, worst(s, func(st scorecard.Story) (float64, bool) {
			n := st.MostRevisions()
			return float64(n), n > 0
		}, "%.0f"))
	fmt.Fprintf(&out, "Wrong cause told at any time: %d of %d scenarios. "+
		"Wrong before the correct one: %d of %d (%.1f%%). Worst: %s.\n",
		s.WrongEver, len(s.Stories), s.WrongBefore, s.Answered,
		s.WrongBeforePercent(), worst(s, func(st scorecard.Story) (
			float64, bool) {
			return 1, st.WrongBeforeCorrect()
		}, ""))
	fmt.Fprintf(&out, "Time to first correct told cause: p50 %s, p95 %s "+
		"over %d scenarios. Slowest: %s.\n", s.P50, s.P95, s.Timed,
		worst(s, func(st scorecard.Story) (float64, bool) {
			d, ok := st.TimeToCorrect()
			return d.Seconds(), ok
		}, "%.0fs"))
	fmt.Fprintf(&out, "Coverage: %d of %d root cases answered with one "+
		"cause (%.1f%%), %d hedged, %d not found; selective accuracy "+
		"%.1f%%, accuracy over all %.1f%%.\n", c.Answered, c.Cases,
		c.CoveragePercent(), c.Hedged, c.NotFound, c.SelectiveAccuracy(),
		c.AccuracyPercent())
	out.WriteString(coverageLines(c))
	fmt.Fprintf(&out, "Trivial baseline (blame the entity with the most "+
		"failing findings): %.1f%% right over %d scenarios, %.1f%% of the "+
		"%d whose label names a root; the engine %.1f%% (%.1f%% with a "+
		"stated cause).\n", b.BaselinePercent(), b.Scenarios,
		b.BaselineWithRootPercent(), b.WithRoot, b.EnginePercent(),
		b.EngineStatedPercent())
	return out.String()
}

// worst names the ten stories with the highest value of a metric.
func worst(
	s scorecard.Stability,
	value func(scorecard.Story) (float64, bool), format string,
) string {
	type scored struct {
		name  string
		value float64
	}
	var all []scored
	for _, story := range s.Stories {
		if v, ok := value(story); ok {
			all = append(all, scored{story.Name, v})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].value > all[j].value
	})
	parts := make([]string, 0, 10)
	for _, w := range all[:min(10, len(all))] {
		if format == "" {
			parts = append(parts, w.name)
		} else {
			parts = append(parts, w.name+" "+fmt.Sprintf(format, w.value))
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ", ")
}
