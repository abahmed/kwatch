package scenarios

import (
	"context"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/notification/compose"
	"github.com/abahmed/kwatch/internal/replay"
)

// A digest-tier blip that recovers before its digest goes out reaches
// nobody: its announcement is dropped. The weekly summary must not
// count it as opened or resolved, and the dashboard must count it as
// no alert, for both read Untold.
func TestWeeklySummaryLeavesOutDroppedDigestBlips(t *testing.T) {
	for _, name := range []string{"custom-warnings-then-recovery",
		"metrics-blip-long"} {
		log, e, err := readScenarioFrom(labelledDir, name)
		if err != nil {
			t.Fatal(err)
		}
		opts := e.options(log.Start)
		res, err := replay.Run(context.Background(), log,
			withSync(newDependencies(e.hiddenKinds()...), opts), opts)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Messages) > 0 {
			t.Fatalf("%s: %d messages: the scenario no longer stays "+
				"silent", name, len(res.Messages))
		}
		for _, p := range res.Incidents {
			if !p.Untold() {
				t.Errorf("%s: %s reached nobody but reads as told "+
					"(announced %v)", name, p.ID, p.Announced)
			}
		}
		end := res.End.Add(time.Hour)
		msg, ok := compose.NewWriter("prod", nil).WeeklySummary(
			compose.WeeklyInput{Now: end, Incidents: res.Incidents,
				Channel: "slack"})
		if ok {
			t.Errorf("%s: no message was sent, yet the weekly summary "+
				"says: %s", name, msg.Lines[1])
		}
	}
}
