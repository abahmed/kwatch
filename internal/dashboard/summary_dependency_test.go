package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A cause read from a dependency the log names is what the Why line
// says, hedged like the title, and never "no outside cause".
func TestWhySaysTheDependencyTheLogNames(t *testing.T) {
	p := testIncident("a", "shop", 0)
	f := detection.Finding{Entity: p.Root, Reason: "CrashLoopBackOff"}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}
	line := "RedisConnectionException: It was not possible to connect " +
		"to the redis server(s)"
	p.Cause = &rootcause.CauseRecord{Root: p.Root,
		Rule: explain.DependencyLogRow, SharedError: line,
		Score: explain.DependencyLogMaxConfidence}
	d := &IncidentDetail{RootCause: "deployment app-a explains 1 failure"}

	got := whyText(d, p)

	want := "Likely because it cannot connect to Redis (from its log: “" +
		line + "”)."
	if got.Text != want || got.Confidence != "likely" || !got.CauseKnown {
		t.Errorf("why = %+v, want %q", got, want)
	}
	if strings.Contains(got.Text, noOutsideCause) {
		t.Errorf("why denies the cause: %q", got.Text)
	}
}
