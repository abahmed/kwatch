package scenarios

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// overnightPrune and overnightRetention prune the model as the
// application does (app/pipeline.go): notes older than two hours go.
const (
	overnightPrune     = 10 * time.Minute
	overnightRetention = 2 * time.Hour
)

// The store's three callers fail with its error all night; one of them
// sometimes logs the cache error for a few minutes. The other two still
// share the store error, so the incident that names it keeps all three
// from start to end: no member leaves it while its own words are
// unchanged, nothing resolves before they recover, and nothing is
// "failing again". The model is pruned as the application prunes it,
// so notes older than two hours are gone. Before: the group split every
// time the third member's words changed, its members were reclaimed by
// their own incidents two hours later ("still failing; no longer part
// of"), the group closed as "healthy again" while they still failed,
// and it reopened as "failing again" minutes later.
func TestSharedErrorGroupHoldsOvernight(t *testing.T) {
	log, e := loadScenario(t, "shared-error-group-holds-overnight")
	for _, prune := range []bool{false, true} {
		result := replayOvernight(t, log, e, prune)
		recovered := scenarioStart.Add(overnightRecovery)
		rooted := 0
		for _, p := range result.Incidents {
			if p.Root.Kind == explain.KindFailureSignature &&
				p.Root.Name == overnightStore {
				rooted++
			}
		}
		assert.Equal(t, 1, rooted, "prune=%v: one store incident", prune)
		for i, d := range result.Decisions {
			at := result.Times[i]
			text := notification.Text(result.Messages[i])
			assert.NotEqual(t, incident.ReasonFailingAgain, d.Reason,
				"prune=%v: %s at %s", prune, d.Incident.Root, at)
			assert.NotContains(t, text, "no longer part of",
				"prune=%v: message at %s", prune, at)
			if at.Before(recovered) {
				assert.NotEqual(t, incident.Resolve, d.Action,
					"prune=%v: %s resolved at %s while failing", prune,
					d.Incident.Root, at)
			}
		}
		require.LessOrEqual(t, len(result.Messages), e.MaxMessages,
			"prune=%v", prune)
	}
}

// replayOvernight replays log, pruning the model as the application
// does when prune is set.
func replayOvernight(
	t *testing.T, log replay.Log, e expectation, prune bool,
) replay.Result {
	t.Helper()
	opts := e.options(log.Start)
	deps := withSync(newDependencies(), opts)
	if prune {
		model := deps.Model
		opts.Every = overnightPrune
		opts.Tick = func(at time.Time) {
			model.PruneKeeping(at.Add(-overnightRetention),
				at.Add(-inventory.ChangeRetention))
		}
	}
	result, err := replay.Run(context.Background(), log, deps, opts)
	require.NoError(t, err)
	for i, d := range result.Decisions {
		t.Logf("%s %s %s %s", result.Times[i].Sub(scenarioStart),
			d.Reason, d.Incident.Root, strings.SplitN(
				notification.Text(result.Messages[i]), "\n", 2)[0])
	}
	return result
}
