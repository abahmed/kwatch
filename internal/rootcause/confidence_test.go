package rootcause

import "testing"

func TestCertaintyOfHedgesACauseWithARival(t *testing.T) {
	cases := []struct {
		score float64
		rival bool
		want  Level
	}{
		{0.9, false, LevelHigh}, {High, false, LevelHigh},
		{0.6, false, LevelLikely}, {Likely, false, LevelLikely},
		{0.3, false, LevelPossible},
		{0.9, true, LevelPossible}, {0.6, true, LevelPossible},
		{RivalCap, true, LevelPossible},
	}
	for _, c := range cases {
		cause := &CauseRecord{Score: c.score}
		if c.rival {
			cause.Rival = &CauseRecord{}
		}
		if got := CertaintyOf(cause); got != c.want {
			t.Errorf("score %v rival %v: got %q, want %q",
				c.score, c.rival, got, c.want)
		}
	}
	if got := CertaintyOf(nil); got != LevelNone {
		t.Errorf("no cause: got %q, want none", got)
	}
}

func TestLevelOfIgnoresRivals(t *testing.T) {
	if LevelOf(0.9) != LevelHigh || LevelOf(0.55) != LevelLikely ||
		LevelOf(0.1) != LevelPossible {
		t.Error("LevelOf does not follow High and Likely")
	}
}

// What kwatch saw of the root is recorded, not corroboration: a cause
// with nothing else is still unconfirmed at the possible level.
func TestObservedRootIsNoCorroboration(t *testing.T) {
	cause := &CauseRecord{Score: 0.3, Proof: []Proof{{
		Code: ProofRootObserved, Supports: true}}}
	if Confirmed(cause) {
		t.Error("an observed root alone confirmed a possible cause")
	}
	cause.Proof = append(cause.Proof, Proof{Supports: true})
	if !Confirmed(cause) {
		t.Error("a supporting proof no longer confirms")
	}
}

// Weights that sum to 0.5 can come out a rounding error below it.
func TestLevelOfReadsARoundingMissAsTheThreshold(t *testing.T) {
	for _, c := range []struct {
		score float64
		want  Level
	}{
		{0.49999999999999994, LevelLikely},
		{0.6999999999999999, LevelHigh},
		{0.4999, LevelPossible},
		{0.6999, LevelLikely},
	} {
		if got := LevelOf(c.score); got != c.want {
			t.Errorf("score %v: got %q, want %q", c.score, got, c.want)
		}
	}
	if !AtLeast(0.49999999999999994, Likely) || AtLeast(0.499, Likely) {
		t.Error("AtLeast must absorb rounding only")
	}
}
