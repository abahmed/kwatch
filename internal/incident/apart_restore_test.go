package incident

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A restart inside the hold of a split keeps where its failures went:
// the incident still ends as a split while they fail there. A record
// saved before the field existed restores as a plain end.
func TestSplitSurvivesARestart(t *testing.T) {
	r := newRig(t, Config{})
	deploy, pod := r.workloadRig(t, 2, 1, 1)
	r.raise(at(0), crashSig(pod))
	r.tick(at(DefaultSettle))
	split := Incident{ID: "inc-split", Opened: at(0), State: Recovering,
		Root:            entity(kube.KindDeployment, "group"),
		RecoveringSince: at(10 * time.Minute),
		Moved:           Moved{Apart: []inventory.EntityID{deploy}}}
	saved, err := json.Marshal(recordOf(split.Snapshot()))
	require.NoError(t, err)

	for _, old := range []bool{false, true} {
		var rec Record
		require.NoError(t, json.Unmarshal(saved, &rec))
		if old {
			rec.MovedApart = nil
		}
		records := append(r.m.Export(), rec)
		nr := newRig(t, Config{})
		nr.workloadRig(t, 2, 1, 1)
		nr.m.Restore(records, at(11*time.Minute))
		nr.raise(at(11*time.Minute), crashSig(pod))
		nr.m.mu.Lock()
		p := nr.m.incidents["inc-split"]
		require.NotNil(t, p)
		why := nr.m.resolveReason(p, at(13*time.Minute), "healthy")
		nr.m.mu.Unlock()
		if old {
			assert.Empty(t, p.Moved.Apart, "an older record")
			assert.NotEqual(t, ReasonApart, why)
			continue
		}
		assert.Equal(t, []inventory.EntityID{deploy}, p.Moved.Apart)
		assert.Equal(t, ReasonApart, why)
	}
}
