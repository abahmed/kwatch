package scorecard

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Metric is one number the stability ratchet holds.
type Metric struct {
	Name  string
	Value float64
	// HigherIsBetter says which way is an improvement.
	HigherIsBetter bool
}

// RatchetMetrics are the numbers the ratchet holds: how much the engine
// changes its mind, how often it tells a wrong cause, how long it takes
// to tell the right one, and how much of that it answers at all.
func RatchetMetrics(s Stability, c Coverage) []Metric {
	return []Metric{
		{Name: "revisions_most", Value: float64(s.MostRevisions)},
		{Name: "revisions_mean", Value: s.MeanRevisions},
		{Name: "wrong_cause_told", Value: float64(s.WrongEver)},
		{Name: "wrong_before_correct", Value: float64(s.WrongBefore)},
		{Name: "time_to_correct_p50_s", Value: s.P50.Seconds()},
		{Name: "time_to_correct_p95_s", Value: s.P95.Seconds()},
		{Name: "coverage_pct", Value: c.CoveragePercent(),
			HigherIsBetter: true},
		{Name: "selective_accuracy_pct", Value: c.SelectiveAccuracy(),
			HigherIsBetter: true},
	}
}

// round keeps three decimals, which is what the baseline file holds.
func round(v float64) float64 { return math.Round(v*1000) / 1000 }

// RenderBaseline writes the metrics as the committed baseline file.
func RenderBaseline(header string, metrics []Metric) string {
	var b strings.Builder
	b.WriteString(header)
	for _, m := range metrics {
		fmt.Fprintf(&b, "%s %s\n", m.Name,
			strconv.FormatFloat(round(m.Value), 'f', -1, 64))
	}
	return b.String()
}

// ParseBaseline reads "name value" lines; comments and blank lines are
// skipped.
func ParseBaseline(text string) (map[string]float64, error) {
	out := map[string]float64{}
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, " ")
		v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if !ok || err != nil {
			return nil, fmt.Errorf("baseline line %d: want \"name value\", "+
				"got %q", n+1, line)
		}
		out[name] = v
	}
	return out, nil
}

// RatchetProblems compares the metrics with the baseline. A metric that
// got worse is a regression; one that got better must move the baseline,
// so the gain cannot be given back later. A metric with no baseline is a
// problem too: a ratchet that silently misses a number holds nothing.
func RatchetProblems(baseline map[string]float64, metrics []Metric) []string {
	var out []string
	for _, m := range metrics {
		was, ok := baseline[m.Name]
		now := round(m.Value)
		switch {
		case !ok:
			out = append(out, m.Name+" has no baseline")
		case now == round(was):
		case (now > round(was)) == m.HigherIsBetter:
			out = append(out, fmt.Sprintf("%s improved from %g to %g: "+
				"update the baseline on purpose", m.Name, was, now))
		default:
			out = append(out, fmt.Sprintf("%s got worse: %g, was %g",
				m.Name, now, was))
		}
	}
	return out
}
