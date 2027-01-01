package scenarios

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// liveRestartEvery is how often each container of the live replay
// restarts.
const liveRestartEvery = 5 * time.Minute

// TestReminderQuotesTheLatestRestartsAndPodAge replays
// namespace-outage-pages-once with the crash loops going on, as in a
// live cluster: every container keeps restarting every five minutes. The
// messages six hours later give the restart count and the pod age of
// then, not those of the first minutes, and the first own message of an
// incident the roll-up listed still says how long it has been failing.
func TestReminderQuotesTheLatestRestartsAndPodAge(t *testing.T) {
	log, e, err := readScenarioFrom(labelledDir,
		"namespace-outage-pages-once")
	require.NoError(t, err)
	log.Entries = append(log.Entries, keepCrashing(log)...)
	opts := e.options(log.Start)
	opts.Tail = 30 * time.Minute
	res, err := replay.Run(context.Background(), log,
		withSync(newDependencies(e.hiddenKinds()...), opts), opts)
	require.NoError(t, err)

	late := 0
	for i, m := range res.Messages {
		if res.Times[i].Sub(log.Start) < 5*time.Hour {
			continue
		}
		late++
		assert.Contains(t, m.Note, "since its pod was created seven "+
			"hours ago", "the pod's age of now")
		assert.Contains(t, m.Note, "76 restarts since",
			"the restart count of now")
		assert.Contains(t, m.Note, ", for six hours now.",
			"how long it has been failing")
	}
	assert.Positive(t, late, "the reminders are sent")
}

// keepCrashing are the observations of every crash-looping container
// of the scenario restarting again every liveRestartEvery for six and a
// half hours after its log ends.
func keepCrashing(log replay.Log) []replay.Entry {
	last := map[inventory.EntityID]inventory.Observation{}
	for _, en := range log.Entries {
		o := en.Observation
		if o.Kind == inventory.Observed &&
			o.Entity.Kind == kube.KindContainer &&
			o.Entity.Namespace == "shop" &&
			strings.HasPrefix(o.Entity.Name, "app") {
			last[o.Entity] = o
		}
	}
	ids := slices.SortedFunc(maps.Keys(last),
		func(a, b inventory.EntityID) int {
			return strings.Compare(a.String(), b.String())
		})
	end := log.Entries[len(log.Entries)-1].At
	stop := end.Add(6*time.Hour + 30*time.Minute)
	var extra []replay.Entry
	for at := end.Add(liveRestartEvery); at.Before(stop); at = at.Add(
		liveRestartEvery) {
		for _, id := range ids {
			last[id] = restartedAt(last[id], at)
			extra = append(extra, replay.Entry{At: at,
				Observation: last[id]})
		}
	}
	return extra
}

// restartedAt is o one restart later, at.
func restartedAt(
	o inventory.Observation, at time.Time,
) inventory.Observation {
	restarts, _ := o.Attributes[kube.AttrRestarts].AsNumber()
	o.At = at
	o.Attributes = maps.Clone(o.Attributes)
	o.Attributes[kube.AttrRestarts] = inventory.Number(restarts + 1)
	o.Attributes[kube.AttrLastStarted] = inventory.Time(
		at.Add(-20 * time.Second))
	o.Attributes[kube.AttrLastFinished] = inventory.Time(
		at.Add(-10 * time.Second))
	return o
}
