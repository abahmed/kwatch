package scorecard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func sampleMetrics() []Metric {
	return RatchetMetrics(
		Stability{MostRevisions: 2, MeanRevisions: 0.5, WrongEver: 3,
			WrongBefore: 1, P50: 30 * time.Second, P95: 90 * time.Second},
		Coverage{Cases: 10, Answered: 8, AnsweredRight: 7},
	)
}

func TestRatchetMetricsCarryEveryNumber(t *testing.T) {
	got := map[string]float64{}
	for _, m := range sampleMetrics() {
		got[m.Name] = m.Value
	}
	assert.Equal(t, map[string]float64{
		"revisions_most": 2, "revisions_mean": 0.5, "wrong_cause_told": 3,
		"wrong_before_correct": 1, "time_to_correct_p50_s": 30,
		"time_to_correct_p95_s": 90, "coverage_pct": 80,
		"selective_accuracy_pct": 87.5,
	}, got)
}

func TestBaselineRoundTrips(t *testing.T) {
	text := RenderBaseline("# header\n", sampleMetrics())
	parsed, err := ParseBaseline(text)
	assert.NoError(t, err)
	assert.Len(t, parsed, len(sampleMetrics()))
	assert.Empty(t, RatchetProblems(parsed, sampleMetrics()))
}

func TestParseBaselineRejectsGarbage(t *testing.T) {
	_, err := ParseBaseline("revisions_most two\n")
	assert.Error(t, err)
	_, err = ParseBaseline("revisions_most\n")
	assert.Error(t, err)
}

type tweak func(*Stability, *Coverage)

func TestRatchetFailsWhenAnyMetricGetsWorse(t *testing.T) {
	base, _ := ParseBaseline(RenderBaseline("", sampleMetrics()))
	worse := map[string]tweak{
		"revisions_most": func(s *Stability, _ *Coverage) {
			s.MostRevisions++
		},
		"revisions_mean": func(s *Stability, _ *Coverage) {
			s.MeanRevisions += 0.01
		},
		"wrong_cause_told": func(s *Stability, _ *Coverage) { s.WrongEver++ },
		"wrong_before_correct": func(s *Stability, _ *Coverage) {
			s.WrongBefore++
		},
		"time_to_correct_p50_s": func(s *Stability, _ *Coverage) {
			s.P50 += time.Second
		},
		"time_to_correct_p95_s": func(s *Stability, _ *Coverage) {
			s.P95 += time.Second
		},
		"coverage_pct": func(_ *Stability, c *Coverage) { c.Answered-- },
		"selective_accuracy_pct": func(_ *Stability, c *Coverage) {
			c.AnsweredRight--
		},
	}
	for name, change := range worse {
		s := Stability{MostRevisions: 2, MeanRevisions: 0.5, WrongEver: 3,
			WrongBefore: 1, P50: 30 * time.Second, P95: 90 * time.Second}
		c := Coverage{Cases: 10, Answered: 8, AnsweredRight: 7}
		change(&s, &c)
		problems := RatchetProblems(base, RatchetMetrics(s, c))
		if assert.NotEmpty(t, problems, name) {
			assert.Contains(t, problems[0], name)
			assert.Contains(t, problems[0], "worse")
		}
	}
}

func TestRatchetMakesAnImprovementUpdateTheBaseline(t *testing.T) {
	base, _ := ParseBaseline(RenderBaseline("", sampleMetrics()))
	s := Stability{MostRevisions: 1, MeanRevisions: 0.5, WrongEver: 3,
		WrongBefore: 1, P50: 30 * time.Second, P95: 90 * time.Second}
	c := Coverage{Cases: 10, Answered: 9, AnsweredRight: 8}
	problems := RatchetProblems(base, RatchetMetrics(s, c))
	assert.Len(t, problems, 3, "fewer revisions, more coverage and accuracy")
	for _, p := range problems {
		assert.Contains(t, p, "improved")
	}
}

func TestRatchetNeedsABaselineForEveryMetric(t *testing.T) {
	problems := RatchetProblems(map[string]float64{}, sampleMetrics())
	assert.Len(t, problems, len(sampleMetrics()))
}
