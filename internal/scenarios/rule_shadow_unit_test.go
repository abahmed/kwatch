package scenarios

import (
	"strings"
	"testing"
)

func TestRivalriesCountPassingContestsAndTheirPins(t *testing.T) {
	t.Parallel()
	pair := contest{win: seenCause{"a", "node//n1"},
		lose: seenCause{"b", "node//n2"}}
	listed := firing{name: "listed", passed: true, contests: map[contest]float64{
		pair: 0.4}, expect: expectation{Root: "node//n1",
		MustNotBlame: []string{"node//n2"}}}
	implied := firing{name: "implied", passed: true,
		contests: map[contest]float64{pair: 0.02},
		expect:   expectation{Root: "node//n1"}}
	failing := firing{name: "failing", contests: map[contest]float64{pair: 0}}
	got := rivalries([]firing{listed, implied, failing})
	if len(got) != 1 || len(got[0].scenarios) != 2 ||
		len(got[0].strong) != 1 || len(got[0].weak) != 1 ||
		got[0].closest != 0.02 {
		t.Fatalf("rivalries = %+v", got)
	}
	if !got[0].pinned() || got[0].risky() {
		t.Error("a pair some label names is pinned, never risky")
	}
}

func TestRivalryIsRiskyWhenCloseAndUnpinned(t *testing.T) {
	t.Parallel()
	f := firing{name: "s", passed: true, expect: expectation{Root: "x//y"},
		contests: map[contest]float64{{seenCause{"a", "x//y"},
			seenCause{"b", "z//w"}}: 0.01}}
	got := rivalries([]firing{f})
	if !got[0].risky() {
		t.Errorf("rivalry = %+v, want risky", got[0])
	}
	if text := renderRivalries(got); !strings.Contains(text,
		"a > b  1 0 1 0.01 RISKY") {
		t.Errorf("table = %q", text)
	}
}
