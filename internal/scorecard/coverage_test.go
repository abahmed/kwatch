package scorecard

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScoreCoverageSplitsAnsweredHedgedAndNotFound(t *testing.T) {
	c := ScoreCoverage([]Case{
		{ExpectsRoot: true, Correct: true, Confidence: 0.9},
		{ExpectsRoot: true, Correct: false, Confidence: 0.8},
		{ExpectsRoot: true, Correct: true, Confidence: 0.6, Hedged: true},
		{ExpectsRoot: true, Correct: true},
		{ExpectsRoot: true, Correct: true, Confidence: 0.4,
			Unconfirmed: true},
		{ExpectsRoot: false, Correct: true},
	})
	assert.Equal(t, 5, c.Cases, "a label expecting no cause is not counted")
	assert.Equal(t, 2, c.Answered)
	assert.Equal(t, 1, c.Hedged)
	assert.Equal(t, 2, c.NotFound)
	assert.Equal(t, 1, c.AnsweredRight)
	assert.Equal(t, 4, c.Right)
	assert.InDelta(t, 40.0, c.CoveragePercent(), 1e-9)
	assert.InDelta(t, 50.0, c.SelectiveAccuracy(), 1e-9)
	assert.InDelta(t, 80.0, c.AccuracyPercent(), 1e-9)
}

func TestCoverageOfNothingIsZero(t *testing.T) {
	c := ScoreCoverage(nil)
	assert.Zero(t, c.CoveragePercent())
	assert.Zero(t, c.SelectiveAccuracy())
}

func TestNaiveBlamePicksTheMostFailingEntity(t *testing.T) {
	assert.Equal(t, "b", NaiveBlame(map[string]int{"a": 1, "b": 3, "c": 2}))
	assert.Equal(t, "a", NaiveBlame(map[string]int{"b": 2, "a": 2}),
		"a tie goes to the name that sorts first")
	assert.Empty(t, NaiveBlame(nil))
	assert.Empty(t, NaiveBlame(map[string]int{"a": 0}))
}

func TestBaselinePercents(t *testing.T) {
	b := Baseline{Scenarios: 10, Right: 4, WithRoot: 8, RightWithRoot: 4,
		EngineRight: 9, EngineStated: 5}
	assert.InDelta(t, 40.0, b.BaselinePercent(), 1e-9)
	assert.InDelta(t, 50.0, b.BaselineWithRootPercent(), 1e-9)
	assert.InDelta(t, 90.0, b.EnginePercent(), 1e-9)
	assert.InDelta(t, 50.0, b.EngineStatedPercent(), 1e-9)
}

func TestUpstreamCoverageLeavesSelfRootedCasesOut(t *testing.T) {
	c := ScoreCoverage([]Case{
		{ExpectsRoot: true, Correct: true, Confidence: 0.9},
		{ExpectsRoot: true, Correct: true, Confidence: 0.4,
			Unconfirmed: true},
		{ExpectsRoot: true, Correct: true, Self: true, Concrete: true},
		{ExpectsRoot: true, Correct: true, Self: true},
		{ExpectsRoot: true, Correct: true, Self: true, StatesState: true,
			Concrete: true},
		{ExpectsRoot: true, Correct: true, Self: true, ClassStated: true},
	})
	assert.Equal(t, 6, c.Cases)
	assert.Equal(t, 4, c.Self)
	assert.Equal(t, 2, c.SelfConcrete)
	assert.Equal(t, 1, c.StatesState)
	assert.Equal(t, 1, c.ClassStated)
	assert.Equal(t, 2, c.UpstreamCases())
	assert.InDelta(t, 50.0, c.UpstreamPercent(), 1e-9)
	assert.InDelta(t, 100.0/6, c.CoveragePercent(), 1e-9,
		"the overall number keeps its old meaning")
	assert.InDelta(t, 200.0/6, c.CoverageWithClassPercent(), 1e-9)
	assert.InDelta(t, 400.0/6, c.SelfPercent(), 1e-9)
}
