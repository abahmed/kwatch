package scenarios

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"testing"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/scorecard"
)

// Gate switches. The report always prints; make alert-quality-gate,
// part of make verify and the alert-quality workflow, fails on any miss.
var (
	enforceGates = flag.Bool("gate", os.Getenv("KWATCH_SCORECARD_GATE") == "1",
		"fail TestScorecardGates when any gate misses its target")
	reportPath = flag.String("report", os.Getenv("KWATCH_SCORECARD_REPORT"),
		"write the scorecard report as Markdown to this file")
)

// card is everything the gates are computed from.
type card struct {
	verdicts []verdict
	// cases are the labelled root cases the accuracy is scored from.
	cases    []scorecard.Case
	accuracy scorecard.Accuracy
	heldout  heldoutResult
	// recorded is scored and reported on its own; it has no gate yet.
	recorded recordedResult
	// firstMessages are the labelled scenarios that interrupted people.
	firstMessages []firstMessage
	// firstRoots are the labelled scenarios whose expected root some
	// message stated; neverRoot are those that never stated it.
	firstRoots []firstRoot
	neverRoot  []string
	// ratchet lists the scenarios on the ratchet list that no longer hold.
	ratchet []string
	noise   scorecard.Report
	staging stagingResult
	storms  []stormResult
	multi   multiStormResult
	// scheduled is the scheduled-operations replay of the noise budget.
	scheduled scheduledOpsResult
	// answers are the answer stability and honesty of the labelled
	// scenarios, held by the ratchet in testdata/stability.txt.
	answers stabilityResult
}

// TestScorecardGates replays every labelled scenario, the storms and the
// staging day, and reports each alert-quality gate of
// docs/production-goals.md with its target, value and verdict.
//
//	make alert-quality       # report only
//	make alert-quality-gate  # fail on any miss
func TestScorecardGates(t *testing.T) {
	t.Parallel()
	c := measure(t)
	gates := buildGates(c)
	report := renderReport(c, gates)
	t.Log("\n" + report)
	if *reportPath != "" {
		if err := os.WriteFile(*reportPath, []byte(report), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if *enforceGates {
		checkScorecardPage(t, report)
	}
	for _, gate := range scorecard.Failed(gates) {
		message := fmt.Sprintf("gate missed: %s is %s, target %s",
			gate.Name, gate.Value, gate.Target)
		if *enforceGates {
			t.Error(message)
		} else {
			t.Log(message)
		}
	}
}

// measure replays everything the gates judge. The labelled scenarios, the
// held-out set, the staging day and the storms do not depend on each
// other, so they run as parallel subtests; the group returns when all of
// them are done.
func measure(t *testing.T) card {
	t.Helper()
	var c card
	var labelled labelledResult
	t.Run("replays", func(t *testing.T) {
		t.Run("labelled", func(t *testing.T) {
			t.Parallel()
			labelled = measureLabelled(t)
		})
		t.Run("heldout", func(t *testing.T) {
			t.Parallel()
			c.heldout = measureHeldOut(t)
		})
		t.Run("recorded", func(t *testing.T) {
			t.Parallel()
			c.recorded = measureRecorded(t)
		})
		t.Run("staging", func(t *testing.T) {
			t.Parallel()
			c.staging = runStagingDay(t)
		})
		t.Run("storms", func(t *testing.T) {
			t.Parallel()
			c.storms = runStorms(t)
		})
		t.Run("multi", func(t *testing.T) {
			t.Parallel()
			c.multi = runMultiCauseStorm(t)
		})
		t.Run("scheduled", func(t *testing.T) {
			t.Parallel()
			c.scheduled = runScheduledOps(t)
		})
	})
	c.verdicts = labelled.verdicts
	c.cases = labelled.cases
	c.firstMessages = labelled.firstMessages
	c.firstRoots, c.neverRoot = labelled.firstRoots, labelled.neverRoot
	c.accuracy = scorecard.ScoreCases(c.cases)
	c.answers = stabilityResult{
		stability: scorecard.Measure(labelled.stories),
		coverage:  scorecard.ScoreCoverage(c.cases),
		baseline:  labelled.baseline,
	}
	if err := checkStability(&c.answers); err != nil {
		t.Error(err)
	}
	listed, err := readRatchet()
	if err != nil {
		t.Error(err)
	}
	c.ratchet = ratchetFailures(listed, c.verdicts)
	entries := append(labelled.entries, c.staging.entries...)
	c.noise = scorecard.Score(sortedEntries(entries))
	return c
}

// labelledResult is what the labelled scenarios add to the card.
type labelledResult struct {
	verdicts      []verdict
	cases         []scorecard.Case
	entries       []audit.Entry
	firstMessages []firstMessage
	firstRoots    []firstRoot
	neverRoot     []string
	stories       []scorecard.Story
	baseline      scorecard.Baseline
}

func measureLabelled(t *testing.T) labelledResult {
	t.Helper()
	var r labelledResult
	for _, s := range library() {
		log, e, result := replayScenario(t, labelledDir, s.expect.Name)
		v := judge(e, log, result)
		r.verdicts = append(r.verdicts, v)
		r.cases = append(r.cases, v.cases...)
		r.entries = append(r.entries, auditEntries(e.Name, result)...)
		// A cold start measures the sync, not detection.
		if m, ok := timeToFirstMessage(e.Name, log, result); ok &&
			e.SyncAfter == 0 {
			m.bootHeld = e.BootHeld
			m.deletionHeld = e.DeletionHeld
			m.episodeHeld = episodeHeld[e.Name]
			r.firstMessages = append(r.firstMessages, m)
		}
		r.noteFirstRoot(e, log, result)
		r.stories = append(r.stories, buildStory(e, log, result))
		scoreBaseline(&r.baseline, v, log, result)
	}
	return r
}

// noteFirstRoot measures when the expected root was first stated.
func (r *labelledResult) noteFirstRoot(
	e expectation, log replay.Log, result replay.Result,
) {
	if e.Quiet || e.SyncAfter > 0 {
		return
	}
	if m, ok := timeToFirstRoot(e, log, result); ok {
		r.firstRoots = append(r.firstRoots, m)
	} else {
		r.neverRoot = append(r.neverRoot, e.Name)
	}
}

func buildGates(c card) []scorecard.Gate {
	gates := []scorecard.Gate{
		scorecard.AtLeast("Correct root cause (labelled)",
			c.accuracy.CorrectPercent(),
			scorecard.GoalCorrectRootPercent, "%"),
	}
	gates = append(gates, heldoutGates(c.heldout)...)
	gates = append(gates, wrongHighGate(c.cases, c.heldout.cases))
	gates = append(gates, rootGates(c.verdicts, c.accuracy)...)
	gates = append(gates, calibrationGates(c.accuracy)...)
	gates = append(gates, boundaryGates(c.cases, rootcause.High)...)
	gates = append(gates,
		scorecard.AtMost("Messages per incident (p95)",
			float64(c.noise.PerIncidentP95),
			scorecard.GoalMessagesPerIncidentP95, ""),
		scorecard.WithHeadroom(scorecard.AtMost(
			"Messages per incident (most)",
			float64(c.noise.MaxPerIncident),
			scorecard.GoalMessagesPerIncident, ""),
			float64(c.noise.MaxPerIncident),
			scorecard.GoalMessagesPerIncident),
		scheduledOpsGate(c.scheduled),
	)
	gates = append(gates, firstMessageGates(c.firstMessages)...)
	gates = append(gates,
		scorecard.AtMost("Notifications from non-events (staging day)",
			float64(c.staging.nonEvents),
			scorecard.GoalNonEventNotifications, ""),
		scorecard.AtMost("Notifications per hour (staging day peak)",
			float64(c.staging.peakPerHour), scorecard.GoalPeakPerHour,
			"/h"),
		scorecard.AtMost("Unchanged updates", c.noise.UnchangedUpdatePercent(),
			scorecard.GoalUnchangedPercent, "%"),
		scorecard.AtMost("Re-created incidents", c.noise.RecreatedPercent(),
			scorecard.GoalRecreatedPercent, "%"),
		scorecard.AtMost("Repeated recoveries",
			float64(c.noise.RepeatedResolves),
			scorecard.GoalRepeatedResolves, ""),
	)
	for _, storm := range c.storms {
		gates = append(gates, scorecard.AtMost(
			"Storm messages in 2 minutes ("+storm.name+")",
			float64(storm.peak), scorecard.GoalStormMessages, ""))
	}
	gates = append(gates, multiStormGates(c.multi)...)
	gates = append(gates, labelGates(c.verdicts)...)
	gates = append(gates, ratchetGate(c.ratchet))
	return append(gates, stabilityGate(c.answers.problems))
}

// wrongHighGate bounds how often a plainly stated cause is wrong, over
// the labelled and the held-out cases together: the unseen set is where
// a confident wrong answer hurts most. With fewer than
// GoalWrongHighMinCases high-confidence cases it is reported but not
// gated: one case would move it by more than five points.
func wrongHighGate(labelled, heldout []scorecard.Case) scorecard.Gate {
	all := append(append([]scorecard.Case(nil), labelled...), heldout...)
	a := scorecard.ScoreCases(all)
	gate := scorecard.AtMost("Wrong high-confidence root",
		a.WrongHighPercent(), scorecard.GoalWrongHighPercent, "%")
	gate.Target += fmt.Sprintf(" (at least %d cases)",
		scorecard.GoalWrongHighMinCases)
	gate.Value += fmt.Sprintf(
		" (%d of %d high-confidence cases, labelled and held-out)",
		a.WrongHigh, a.HighCases())
	if a.HighCases() < scorecard.GoalWrongHighMinCases {
		gate.Value = "not gated: " + gate.Value
		gate.Pass = true
	}
	return gate
}

// calibrationBand is the observed accuracy a confidence level must
// show, in percent. It is two-sided: a level right less often than it
// claims is overconfident, and one right far more often is
// underconfident, so it hides certainty readers could rely on.
type calibrationBand struct {
	low, high float64
}

// calibrationBands are the bands of the levels that make a claim.
var calibrationBands = map[string]calibrationBand{
	scorecard.LevelHigh: {low: 80, high: 100},
	// The ceiling is 95, not 90: with about 50 labelled likely cases
	// one case is 2 points, so 90 trips on a single correct answer,
	// while 95 still catches systematic under-confidence.
	scorecard.LevelLikely: {low: 50, high: 95},
}

// minCalibrationCases is the fewest cases a level needs before its band
// is gated. Below it, one case moves the accuracy by more than ten
// points, which says more about the sample than about calibration.
const minCalibrationCases = 10

// calibrationGates checks each confidence level's observed accuracy is
// within its band. A level with too few cases is reported as not gated.
func calibrationGates(a scorecard.Accuracy) []scorecard.Gate {
	var gates []scorecard.Gate
	for _, level := range a.Levels {
		band, ok := calibrationBands[level.Name]
		if !ok {
			continue
		}
		gates = append(gates, calibrationGate(level, band))
	}
	return gates
}

func calibrationGate(
	level scorecard.Level, band calibrationBand,
) scorecard.Gate {
	accuracy := level.AccuracyPercent()
	gate := scorecard.Gate{
		Name: "Calibration: " + level.Name + " confidence",
		Target: fmt.Sprintf("%g-%g%% (at least %d cases)",
			band.low, band.high, minCalibrationCases),
		Value: fmt.Sprintf("%.1f%% (%d of %d right)", accuracy,
			level.Correct, level.Cases),
		Pass: accuracy >= band.low && accuracy <= band.high,
	}
	if level.Cases < minCalibrationCases {
		gate.Value = fmt.Sprintf("not gated: %d of %d cases needed "+
			"(%d of %d right)", level.Cases, minCalibrationCases,
			level.Correct, level.Cases)
		gate.Pass = true
	}
	return gate
}

// labelGates check the per-scenario labels: blame, quiet and budget.
func labelGates(verdicts []verdict) []scorecard.Gate {
	blamed, loud, over := 0, 0, 0
	pages, open, stale := 0, 0, 0
	for _, v := range verdicts {
		if v.overPages() {
			pages++
		}
		open += v.leftOpen
		stale += v.falseRecoveries
		if len(v.blamed) > 0 {
			blamed++
		}
		if v.loud() {
			loud++
		}
		if v.overBudget() {
			over++
		}
	}
	return []scorecard.Gate{
		scorecard.AtMost("Scenarios blaming a must-not-blame entity",
			float64(blamed), 0, ""),
		scorecard.AtMost("Quiet scenarios that alerted", float64(loud), 0, ""),
		scorecard.AtMost("Scenarios over their message budget",
			float64(over), 0, ""),
		scorecard.AtMost("Scenarios paging more than once per outage",
			float64(pages), 0, ""),
		scorecard.AtMost("Incidents left open after their members moved",
			float64(open), 0, ""),
		scorecard.AtMost("Recoveries said while members still fail",
			float64(stale), 0, ""),
	}
}

// sortedEntries orders entries by time; the entries of one incident keep
// their order.
func sortedEntries(entries []audit.Entry) []audit.Entry {
	out := append([]audit.Entry(nil), entries...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	return out
}
