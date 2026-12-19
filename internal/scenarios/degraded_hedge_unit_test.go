package scenarios

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func hedgeResult() replay.Result {
	hedge := incident.Incident{ID: "a", Cause: &rootcause.CauseRecord{
		Unverified: []string{"deployments in shop"}}}
	plain := incident.Incident{ID: "b", Cause: &rootcause.CauseRecord{}}
	return replay.Result{
		Decisions: []incident.Decision{{Incident: hedge},
			{Incident: plain}},
		Messages:  []notification.Message{{Key: "a"}, {Key: "b"}},
		Times:     []time.Time{judgeAt(0), judgeAt(1)},
		Incidents: []incident.Incident{hedge, plain},
	}
}

func TestHedgeFilteredDropsHedgedCausesInAWatchGapOnly(t *testing.T) {
	t.Parallel()
	got := hedgeFiltered(hedgeResult(), watchGapFamily)
	if len(got.Decisions) != 1 || got.Decisions[0].Incident.ID != "b" ||
		len(got.Messages) != 1 || got.Messages[0].Key != "b" ||
		len(got.Times) != 1 || len(got.Incidents) != 1 {
		t.Errorf("watch-gap kept %+v, want only the unhedged cause", got)
	}
	strict := hedgeFiltered(hedgeResult(), "expiry")
	if len(strict.Decisions) != 2 || len(strict.Incidents) != 2 {
		t.Errorf("other families must stay strict: %+v", strict)
	}
}
