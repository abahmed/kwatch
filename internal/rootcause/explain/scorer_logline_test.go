package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/logclass"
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

// A cause read from a line is told as likely: it lifts a score no
// higher than the cap, and never lowers what the other scorers gave.
func TestLogLineCauseLiftStaysBelowHighAndNeverLowersAScore(t *testing.T) {
	f, id := logLineConfig(t, unsetSetting)
	with := confidenceOf(t, f.snapshot(), id)
	off := f.snapshot()
	off.NoLogLines = true
	without := confidenceOf(t, off, id)

	if with < without {
		t.Fatalf("reading the line lowered %.2f to %.2f", without, with)
	}
	if with > rootcause.RivalCap && with > without {
		t.Fatalf("the line lifted %.2f to %.2f, above the cap %.2f",
			without, with, rootcause.RivalCap)
	}
}

func confidenceOf(t *testing.T, s Snapshot, id inventory.EntityID) float64 {
	t.Helper()
	v := newView(s)
	cs := v.candidates(failures(s.Findings))
	v.rank(cs)
	c, ok := cs.byID[id]
	if !ok {
		t.Fatal("the changed ConfigMap is not a candidate")
	}
	return v.score(c).confidence
}

// A line read without a marker may lift a cause, never lower or rule
// one out: a ConfigMap is a misfit of a connection class, yet the read
// line says nothing against it.
func TestLogLineClassNeverPenalisesOrVetoes(t *testing.T) {
	f, id := logLineConfig(t,
		"Error: failed to connect to redis at cache:6379")

	got := scoreOf(t, f, id, scoreErrorClass)

	if got.weight < 0 || got.veto != "" {
		t.Fatalf("a read line lowered or vetoed a cause: %+v", got)
	}
}

func TestHasContextMatchesWholeWords(t *testing.T) {
	cases := []struct {
		class logclass.Class
		line  string
		want  bool
	}{
		{logclass.MissingSchema, "failed to format the platform", false},
		{logclass.MissingSchema, "service is unstable, normal", false},
		{logclass.MissingSchema, "relation \"users\" does not exist", true},
		{logclass.MissingSchema, "orm: no such table", true},
		{logclass.MissingSchema, "error: report table is locked", false},
		{logclass.MissingSchema, "relation \"locks\" does not exist", true},
		{logclass.Forbidden, "open: read-only file system: denied", false},
		{logclass.Forbidden, "forbidden: kubernetes", false},
		{logclass.Forbidden, "403 forbidden: rbac: access denied", false},
		{logclass.Forbidden,
			"system:serviceaccount:shop:api cannot list pods", true},
	}
	for _, tc := range cases {
		if got := hasContext(tc.class, tc.line); got != tc.want {
			t.Errorf("hasContext(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}
