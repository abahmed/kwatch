package scenarios

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// One quick OOM kill right after a long run at half the limit is no
// evidence that the limit is below the container's need: no decision
// blames the limit and no message says it is too low (before: "its
// memory limit is too low for normal use", from the two-minute run
// alone).
func TestOneQuickKillAfterALongRunBlamesNoLimit(t *testing.T) {
	result := replayNamed(t, "oom-short-kill-after-long-run")
	for _, d := range result.Decisions {
		if c := d.Incident.Cause; c != nil &&
			c.Rule == explain.RuleMemoryLimitTooLow {
			t.Errorf("%s blames the memory limit: %s", d.Reason, c.Summary)
		}
	}
	for _, m := range result.Messages {
		if text := notification.Text(m); strings.Contains(text,
			"too low for normal use") {
			t.Errorf("message blames the memory limit:\n%s", text)
		}
	}
}

// The scenarios whose containers are killed soon after every start, or
// at the limit run after run, keep the limit as their cause.
func TestKillsAtEveryStartStillBlameTheLimit(t *testing.T) {
	for _, name := range []string{"oom-limit-too-low",
		"oom-flat-at-limit-sizing", "oom-at-limit-then-log-burst",
		"wording-oom-limit-too-low", "oom-every-45-minutes"} {
		result := replayNamed(t, name)
		blamed := false
		for _, d := range result.Decisions {
			c := d.Incident.Cause
			blamed = blamed ||
				c != nil && c.Rule == explain.RuleMemoryLimitTooLow
		}
		if !blamed {
			t.Errorf("%s no longer blames the memory limit", name)
		}
	}
}
