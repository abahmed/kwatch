package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A line no marker names, and the log reader reads as a setting that
// is not set.
const unsetSetting = "Error: required environment variable " +
	"STRIPE_KEY is not set"

// logLineConfig fails two pods of shop/api that read a changed
// ConfigMap; each container's log holds line and says nothing else.
func logLineConfig(t *testing.T, line string) (*fixture, inventory.EntityID) {
	f := newFixture(t)
	id := inventory.CoreID(kube.KindConfigMap, "shop", "obj")
	f.add(id)
	f.change(id, 1, "data.mode")
	for _, pod := range f.workload("shop", "api", 2) {
		f.relate(pod, inventory.References, id)
		f.fail(containerOf(pod), "CrashLoop", failingH, 2, "Error")
		f.observe(containerOf(pod), map[string]inventory.Value{
			kube.AttrLastErrorLine: inventory.Text(line)})
	}
	return f, id
}

func TestScoreErrorClassReadsTheLogLineWhenNoMarkerNamesAClass(t *testing.T) {
	f, id := logLineConfig(t, unsetSetting)

	got := scoreOf(t, f, id, scoreErrorClass)

	requireWeight(t, got, ErrorClassWeight)
	if !got.capped {
		t.Fatalf("outcome %+v is not capped", got)
	}
}

func TestScoreErrorClassIgnoresTheLogLineWhenTurnedOff(t *testing.T) {
	f, id := logLineConfig(t, unsetSetting)
	s := f.snapshot()
	s.NoLogLines = true

	if got := scoreSnapshot(t, s, id, scoreErrorClass); got.said() {
		t.Fatalf("outcome = %+v, want nothing", got)
	}
}

// The reader never speaks when a marker names a class: the cause the
// markers give is the one that stays.
func TestScoreErrorClassKeepsTheMarkerClassOverTheLogLine(t *testing.T) {
	f, id := logLineConfig(t, unsetSetting)
	for _, pod := range f.workload("shop", "api", 2) {
		f.fail(containerOf(pod), "CrashLoop", failingH, 2,
			"dial tcp 10.0.3.4:5432: i/o timeout")
	}

	got := scoreOf(t, f, id, scoreErrorClass)

	if got.capped {
		t.Fatalf("a marker class was read by the log reader: %+v", got)
	}
}

// A cause read from a line is told as likely: its score never reaches
// High, so it cannot pair "Likely" with a High confidence.
func TestLogLineCauseNeverReachesHighConfidence(t *testing.T) {
	f, id := logLineConfig(t, unsetSetting)
	s := f.snapshot()
	v := newView(s)
	cs := v.candidates(failures(s.Findings))
	v.rank(cs)
	c, ok := cs.byID[id]
	if !ok {
		t.Fatal("the changed ConfigMap is not a candidate")
	}
	scoredCause := v.score(c)

	if scoredCause.confidence > rootcause.RivalCap {
		t.Fatalf("confidence %.2f is above the cap %.2f",
			scoredCause.confidence, rootcause.RivalCap)
	}
	if rootcause.LevelOf(scoredCause.confidence) == rootcause.LevelHigh {
		t.Fatal("a log line cause reads as High")
	}
}
