package scorecard

import "github.com/abahmed/kwatch/internal/rootcause"

// Confidence floors of the levels a cause is stated with. They match the
// wording thresholds of the root-cause engine: at or above HighConfidence
// a message states the cause plainly, at or above LikelyConfidence it
// says "likely", and below that it hedges.
//
// HighConfidence was calibrated on 2026-10-01 with CalibratedHigh over
// the labelled scenarios only (never the held-out ones): the 13 cases
// scored in [0.70, 0.75) were right 12 times (92%), inside the high
// band, so a cause scored 0.70 is stated plainly. The 4 cases between
// 0.50 and 0.70 were all right, but too few to judge, so that range
// stays "likely". The report prints what the method gives today.
// Both are rootcause's thresholds, which are defined once there.
const (
	HighConfidence   = rootcause.High
	LikelyConfidence = rootcause.Likely
)

// Confidence level names, loudest first, as rootcause words them.
const (
	LevelHigh     = string(rootcause.LevelHigh)
	LevelLikely   = string(rootcause.LevelLikely)
	LevelPossible = string(rootcause.LevelPossible)
	LevelNone     = "none"
)

// Case is the outcome of one labelled scenario: the root it expected, the
// root the engine blamed and how sure the engine said it was.
type Case struct {
	Name     string `json:"name"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Correct  bool   `json:"correct"`
	// Confidence is the stated confidence of the blamed cause in [0, 1].
	// Zero means no cause was stated.
	Confidence float64 `json:"confidence"`
	// ExpectsRoot is true when the label names an entity as the root,
	// false when it expects the honest "no cause" answer. A right case
	// that states no cause is a fallback only when the label names an
	// entity: the engine found the entity but not why.
	ExpectsRoot bool `json:"expectsRoot,omitempty"`
	// Hedged is true when the stated cause names a rival: the message
	// says "two possible causes" instead of stating one.
	Hedged bool `json:"hedged,omitempty"`
	// Ambiguous is true when the label says the evidence cannot
	// separate the root from a rival, which is the only case a hedge
	// is tolerated for.
	Ambiguous bool `json:"ambiguous,omitempty"`
	// Unconfirmed is true when the blamed cause is not
	// rootcause.Confirmed: the message says kwatch could not confirm a
	// cause and names the candidate only as a possibility.
	Unconfirmed bool `json:"unconfirmed,omitempty"`
	// Self is true when the labelled root is the failing entity itself
	// and the engine agreed, naming no cause outside it. An outside
	// candidate weighed and dropped does not make it an upstream case:
	// the label says no cause outside it exists, so dropping it was
	// right. A wrong root or a stated cause is never a self case.
	Self bool `json:"self,omitempty"`
	// Concrete is a Self case whose own message gives a concrete
	// failure: a quoted error, or no "cause not found" sentence because
	// the lead already says what is wrong.
	Concrete bool `json:"concrete,omitempty"`
	// ClassStated is true when a message states a class-level cause
	// ("Likely cause: a defect in the program's own code") read from
	// the error line. It names a kind of cause, not a specific one, so
	// Stated does not count it.
	ClassStated bool `json:"classStated,omitempty"`
	// StatesState is a Self case whose own message states the object's
	// own failing condition (a certificate expired, a webhook backend
	// gone) with neither a "cause not found" sentence nor a class cause.
	StatesState bool `json:"statesState,omitempty"`
	// SaysNoCause is true when the blamed cause names nothing but the
	// failing object itself, so its message words no cause and no
	// confidence: it gives the object's own state ("Nothing it depends
	// on is failing", "Cause not found yet"). See CalibrationLevel.
	SaysNoCause bool `json:"saysNoCause,omitempty"`
}

// CalibrationLevel is the level the case's message is worded at, which
// is what the calibration levels measure: the certainty readers see.
// It is the score's level, except that a cause below high whose message
// says no cause (SaysNoCause) reads as no level, never as "likely". The
// high level is the score's alone.
func (c Case) CalibrationLevel() string {
	level := ConfidenceLevel(c.Confidence)
	if c.SaysNoCause && level != LevelHigh {
		return LevelNone
	}
	return level
}

// Stated reports whether the engine stated a cause for the case: one
// was blamed and rootcause.Confirmed lets a message name it as the
// cause.
func (c Case) Stated() bool { return c.Confidence > 0 && !c.Unconfirmed }

// WrongCauseStated reports a wrong root whose cause a message states
// (Stated), at any confidence. A hedge on an ambiguous label is not
// counted, because it names the rival too.
func (c Case) WrongCauseStated() bool {
	return c.Stated() && !c.Correct && !(c.Hedged && c.Ambiguous)
}

// WrongStated reports a wrong root stated at LikelyConfidence or above:
// the engine told people a cause it could not support. A hedge on an
// ambiguous label is not counted, because it names the rival too.
func (c Case) WrongStated() bool {
	if c.Correct || (c.Hedged && c.Ambiguous) {
		return false
	}
	return statedAtLikely(ConfidenceLevel(c.Confidence))
}

// statedAtLikely reports a level at or above likely.
func statedAtLikely(level string) bool {
	return level == LevelHigh || level == LevelLikely
}

// Level is the observed accuracy of every case stated at one confidence
// level.
type Level struct {
	Name string `json:"name"`
	// Floor is the lowest confidence of the level. A calibrated level is
	// right at least this often.
	Floor   float64 `json:"floor"`
	Cases   int     `json:"cases"`
	Correct int     `json:"correct"`
}

// AccuracyPercent is the share of the level's cases that were right.
func (l Level) AccuracyPercent() float64 { return percent(l.Correct, l.Cases) }

// Calibrated reports whether the level is right at least as often as it
// promises. A level without cases makes no promise. The high level
// promises CalibrationHighAccuracy, the bar CalibratedHigh holds the
// boundary to, not its own floor: a cause worded plainly at 70% would
// otherwise read as calibrated while the method itself demands 80%.
func (l Level) Calibrated() bool {
	return l.Cases == 0 || l.AccuracyPercent() >= l.promise()
}

// promise is the accuracy, in percent, the level must show.
func (l Level) promise() float64 {
	if l.Name == LevelHigh {
		return CalibrationHighAccuracy
	}
	return l.Floor * 100
}

// Accuracy is the root-cause quality of a set of labelled cases.
type Accuracy struct {
	Cases   int `json:"cases"`
	Correct int `json:"correct"`
	// WrongHigh counts wrong roots stated with high confidence.
	WrongHigh int `json:"wrongHigh"`
	// WrongStated counts wrong roots stated at likely confidence or
	// above (see Case.WrongStated). The goal is none.
	WrongStated int `json:"wrongStated"`
	// WrongCauseStated and NoCauseStated show the trade-off of
	// confirming causes: a wrong cause a message states
	// (Case.WrongCauseStated), and a case whose messages state no cause
	// (not Case.Stated). They are reported, not gated.
	WrongCauseStated int `json:"wrongCauseStated"`
	NoCauseStated    int `json:"noCauseStated"`
	// ToleratedHedges counts the wrong roots at that level that an
	// ambiguous label tolerates because the cause names its rival.
	ToleratedHedges int `json:"toleratedHedges"`
	// CorrectStated, CorrectFallback and CorrectUnknown split Correct
	// by how the root was found: with a stated cause, by falling back
	// to the failing entity with no cause for a label that names one,
	// and by saying no cause for a label that expects none.
	CorrectStated   int     `json:"correctStated"`
	CorrectFallback int     `json:"correctFallback"`
	CorrectUnknown  int     `json:"correctUnknown"`
	Levels          []Level `json:"levels"`
}

// CorrectPercent is the share of cases with the expected root.
func (a Accuracy) CorrectPercent() float64 {
	return percent(a.Correct, a.Cases)
}

// CausesStated counts the cases whose messages state a specific cause
// (Case.Stated), right or wrong.
func (a Accuracy) CausesStated() int { return a.Cases - a.NoCauseStated }

// StatedCausePercent is the share of cases whose messages state a
// specific cause. Unlike CorrectPercent it leaves out the right roots
// found by falling back to the failing entity and the right "no cause"
// answers. It is reported, not gated.
func (a Accuracy) StatedCausePercent() float64 {
	return percent(a.CausesStated(), a.Cases)
}

// HighCases counts the cases stated with high confidence.
func (a Accuracy) HighCases() int {
	for _, level := range a.Levels {
		if level.Name == LevelHigh {
			return level.Cases
		}
	}
	return 0
}

// WrongHighPercent is the share of high-confidence cases that named the
// wrong root: how often a plainly stated cause is wrong.
func (a Accuracy) WrongHighPercent() float64 {
	return percent(a.WrongHigh, a.HighCases())
}

// Calibrated reports whether every confidence level is calibrated.
func (a Accuracy) Calibrated() bool {
	for _, level := range a.Levels {
		if !level.Calibrated() {
			return false
		}
	}
	return true
}

// confidenceEpsilon keeps a score that is 0.7 up to rounding (0.6999999)
// in the 0.70 level, as the calibration buckets do.
const confidenceEpsilon = rootcause.ScoreEpsilon

// ConfidenceLevel names the level a confidence is stated at.
func ConfidenceLevel(confidence float64) string {
	if confidence <= 0 {
		return LevelNone
	}
	return string(rootcause.LevelOf(confidence))
}

// ScoreCases measures root-cause accuracy and calibration. The levels
// count each case at its wording (Case.CalibrationLevel); the root
// counters read its score.
func ScoreCases(cases []Case) Accuracy {
	levels := []Level{
		{Name: LevelHigh, Floor: HighConfidence},
		{Name: LevelLikely, Floor: LikelyConfidence},
		{Name: LevelPossible},
		{Name: LevelNone},
	}
	out := Accuracy{Cases: len(cases)}
	for _, c := range cases {
		out.countRoot(c, ConfidenceLevel(c.Confidence))
		name := c.CalibrationLevel()
		for i := range levels {
			if levels[i].Name != name {
				continue
			}
			levels[i].Cases++
			if c.Correct {
				levels[i].Correct++
			}
		}
	}
	out.Levels = levels
	return out
}

// countRoot adds one case to the correctness counters.
func (a *Accuracy) countRoot(c Case, level string) {
	if !c.Stated() {
		a.NoCauseStated++
	}
	if c.WrongCauseStated() {
		a.WrongCauseStated++
	}
	if c.Correct {
		a.Correct++
		switch {
		case c.Stated():
			a.CorrectStated++
		case c.ExpectsRoot:
			a.CorrectFallback++
		default:
			a.CorrectUnknown++
		}
		return
	}
	if level == LevelHigh {
		a.WrongHigh++
	}
	if c.WrongStated() {
		a.WrongStated++
	} else if statedAtLikely(level) {
		a.ToleratedHedges++
	}
}
