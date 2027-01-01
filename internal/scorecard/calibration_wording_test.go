package scorecard

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// saysNoCause marks the cases as worded with no cause.
func saysNoCause(cases []Case) []Case {
	for i := range cases {
		cases[i].SaysNoCause = true
	}
	return cases
}

// A cause whose message says no cause is counted by its wording: below
// high it reads as no level, so it is not counted as likely. The high
// level stays the score's alone.
func TestCalibrationLevelCountsByWording(t *testing.T) {
	cases := map[string]struct {
		c    Case
		want string
	}{
		"a likely cause worded likely": {Case{Confidence: 0.55},
			LevelLikely},
		"a likely score that says no cause": {
			Case{Confidence: 0.55, SaysNoCause: true}, LevelNone},
		"a possible score that says no cause": {
			Case{Confidence: 0.47, SaysNoCause: true}, LevelNone},
		"a high score that says no cause stays high": {
			Case{Confidence: 0.85, SaysNoCause: true}, LevelHigh},
		"no cause at all": {Case{}, LevelNone},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.c.CalibrationLevel())
		})
	}
}

func levelNamed(t *testing.T, a Accuracy, name string) Level {
	t.Helper()
	for _, level := range a.Levels {
		if level.Name == name {
			return level
		}
	}
	require.Failf(t, "no level", "%s", name)
	return Level{}
}

// The likely level counts only causes worded likely, and the other
// counters keep reading the score: a wrong root stated with a likely
// score is still counted wrong at likely or above.
func TestScoreCasesCountsLevelsByWording(t *testing.T) {
	a := ScoreCases(joinCases(casesAt(0.6, 10, 1),
		saysNoCause(casesAt(0.55, 5, 0)), saysNoCause(casesAt(0.8, 3, 0)),
		saysNoCause([]Case{{Confidence: 0.6, ExpectsRoot: true}})))

	likely := levelNamed(t, a, LevelLikely)
	assert.Equal(t, 10, likely.Cases)
	assert.Equal(t, 9, likely.Correct)
	assert.Equal(t, 3, levelNamed(t, a, LevelHigh).Cases)
	assert.Equal(t, 6, levelNamed(t, a, LevelNone).Cases)
	assert.Equal(t, 2, a.WrongStated, "wrong roots read the score")
}

// The boundary method reads the same levels: causes that say no cause
// cannot move the high boundary down.
func TestCalibratedHighIgnoresCausesThatSayNoCause(t *testing.T) {
	cases := joinCases(casesAt(0.9, 20, 0),
		saysNoCause(casesAt(0.55, 20, 0)), casesAt(0.55, 4, 0))
	got, ok := CalibratedHigh(cases)
	require.True(t, ok)
	assert.InDelta(t, 0.9, got, 1e-9)

	plain := joinCases(casesAt(0.9, 20, 0), casesAt(0.55, 24, 0))
	got, ok = CalibratedHigh(plain)
	require.True(t, ok)
	assert.InDelta(t, 0.55, got, 1e-9)
}
