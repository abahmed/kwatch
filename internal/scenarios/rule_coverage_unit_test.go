package scenarios

import (
	"slices"
	"strings"
	"testing"
)

func syntheticFirings() []firing {
	return []firing{
		{name: "a", marks: map[string]uint8{
			"rule/x": markWin, "rule/y": markLoss | markStrong | markWeak,
			"reason/R": markWin}},
		{name: "b", marks: map[string]uint8{
			"rule/x": markLoss | markWeak, "reason/R": markLoss}},
	}
}

func TestTalliesFoldMarksPerKey(t *testing.T) {
	t.Parallel()
	seen := tallies(syntheticFirings())
	x := seen["rule/x"]
	if !slices.Equal(x.wins, []string{"a"}) ||
		!slices.Equal(x.losses, []string{"b"}) ||
		!slices.Equal(x.weak, []string{"b"}) || len(x.strong) != 0 {
		t.Errorf("rule/x = %+v", x)
	}
	if y := seen["rule/y"]; y.wins != nil || len(y.strong) != 1 {
		t.Errorf("rule/y = %+v", y)
	}
}

func TestCoverageGapsNameMissingWinsAndNegatives(t *testing.T) {
	t.Parallel()
	seen := tallies(syntheticFirings())
	keys := coverageKeys([]string{"x", "y", "dead"}, []string{"R"}, seen)
	got := strings.Join(coverageGaps(keys, seen), ",")
	want := "no-negative reason/R,no-win rule/dead," +
		"no-negative rule/dead,no-win rule/y"
	if got != want {
		t.Errorf("gaps = %q, want %q", got, want)
	}
}

func TestGapDiffReportsNewAndClosedGaps(t *testing.T) {
	t.Parallel()
	added, closed := gapDiff([]string{"a", "b"}, []string{"b", "c"})
	if !slices.Equal(added, []string{"a"}) ||
		!slices.Equal(closed, []string{"c"}) {
		t.Errorf("added %v closed %v, want [a] and [c]", added, closed)
	}
}

func TestRenderCoverageListsTheKeysThatNeverFired(t *testing.T) {
	t.Parallel()
	seen := tallies(syntheticFirings())
	keys := coverageKeys([]string{"x", "dead"}, nil, seen)
	text := renderCoverage(keys, seen)
	if !strings.Contains(text, "# never fired: rule/dead") ||
		!strings.Contains(text, "rule/x 1 1 0 1 | a | b") {
		t.Errorf("table = %q", text)
	}
}

func TestFiringOfMarksWinsLossesAndLookAlikes(t *testing.T) {
	t.Parallel()
	e := expectation{Name: "s", Root: "node//n1",
		MustNotBlame: []string{"node//n2"}}
	rec := newFiringRecorder()
	rec.candidates[seenCause{"node-down", "node//n1"}] = 1
	rec.candidates[seenCause{"node-down", "node//n2"}] = 1
	rec.candidates[seenCause{"node-down", "node//n3"}] = 1
	rec.candidates[seenCause{"self", "node//n1"}] = 1
	rec.findings["pod/a/p"] = map[string]bool{"Evicted": true}
	rec.covers["node//n1"] = map[string]bool{"pod/a/p": true}
	rec.findings["node//n2"] = map[string]bool{"NodeNotReady": true}
	f := firing{expect: e, marks: map[string]uint8{}}
	f.markRules(rec, map[string]string{"node//n1": "node-down"})
	f.markReasons(rec, map[string]string{"node//n1": "node-down"})
	want := map[string]uint8{
		"rule/node-down":      markWin | markLoss | markStrong | markWeak,
		"rule/self":           markLoss,
		"reason/Evicted":      markWin,
		"reason/NodeNotReady": markLoss | markStrong | markWeak,
	}
	for key, m := range want {
		if f.marks[key] != m {
			t.Errorf("marks[%s] = %b, want %b", key, f.marks[key], m)
		}
	}
}

func TestPinnedSeparatesListedFromImpliedLookAlikes(t *testing.T) {
	t.Parallel()
	f := firing{expect: expectation{Root: "a//b", OtherRoots: []string{"c//d"},
		MustNotBlame: []string{"x//y"}}}
	for entity, want := range map[string]uint8{
		"x//y": markStrong | markWeak, "c//d": 0, "z//w": markWeak} {
		if got := f.pinned(entity); got != want {
			t.Errorf("pinned(%s) = %b, want %b", entity, got, want)
		}
	}
	if got := (&firing{expect: expectation{Quiet: true}}).pinned("q//r"); got !=
		markStrong|markWeak {
		t.Errorf("a quiet scenario pins everything: %b", got)
	}
}

func TestReasonKeysCountPrefixedReasonsTowardTheirPrefix(t *testing.T) {
	t.Parallel()
	got := reasonKeys("NodeCondition.MemoryPressure")
	want := []string{"reason/NodeCondition.MemoryPressure",
		"reason/NodeCondition."}
	if !slices.Equal(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
	if got := reasonKeys("OOMKilled"); len(got) != 1 {
		t.Errorf("a plain reason has one key, got %v", got)
	}
}

func TestSignaturesListPassRuleAndLevelPerRoot(t *testing.T) {
	t.Parallel()
	got := signatures([]firing{
		{name: "a", passed: true, told: map[string]string{"x//y": "r"},
			levels: map[string]string{"x//y": "high"}},
		{name: "b"}})
	want := "a pass=true x//y=r/high\nb pass=false\n"
	if got != want {
		t.Errorf("signatures = %q, want %q", got, want)
	}
}
