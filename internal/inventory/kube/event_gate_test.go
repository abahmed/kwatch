package kube

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/inventory"
)

type fakeGroups struct{ groups map[string]bool }

func (f *fakeGroups) KindState(inventory.Kind) (KindState, bool) {
	return KindState{}, false
}
func (f *fakeGroups) ObjectRefused(inventory.EntityID) bool { return false }
func (f *fakeGroups) ServesGroup(g string) bool             { return f.groups[g] }

func openReasons(s *Source) int {
	s.scale.mu.Lock()
	defer s.scale.mu.Unlock()
	return len(s.scale.open)
}

func TestReasonNeedFollowsTheTool(t *testing.T) {
	assert.Equal(t, toolNeed{}, reasonNeed(ReasonTriggeredScaleUp))
	assert.Equal(t, toolNeed{}, reasonNeed("ScaleDown"))
	assert.Equal(t, toolNeed{group: "karpenter.sh"},
		reasonNeed("DisruptionTerminating"))
	assert.Equal(t, toolNeed{group: "autoscaling.k8s.io"},
		reasonNeed("EvictedByVPA"))
	assert.Equal(t, toolNeed{workload: "descheduler"},
		reasonNeed("PodLifeTime"))
}

func TestScaleEventsOpenWhenTheToolAppears(t *testing.T) {
	model := inventory.NewModel(inventory.Options{})
	groups := &fakeGroups{groups: map[string]bool{}}
	s := &Source{cfg: SourceConfig{Client: fake.NewSimpleClientset(),
		Dynamic: groups, Model: model}}
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		cancel()
		s.scale.mu.Lock()
		defer s.scale.mu.Unlock()
		for _, f := range s.scale.factories {
			f.Shutdown()
		}
	}()

	assert.False(t, s.openScaleEvents(ctx), "tools missing")
	base := openReasons(s)
	assert.Equal(t, len(autoscalerNormalReasons)+1, base,
		"the autoscalers' reasons and ScaleDown only")
	assert.False(t, s.scale.open["PodLifeTime"])

	groups.groups["karpenter.sh"] = true
	assert.False(t, s.openScaleEvents(ctx))
	assert.True(t, s.scale.open["DisruptionTerminating"])
	assert.True(t, s.scale.open["Evicted"])
	assert.False(t, s.scale.open["EvictedByVPA"])

	_, err := model.Apply(inventory.Observation{
		Kind: inventory.Observed, Source: ObservationSource,
		At:     time.Unix(1700000000, 0),
		Entity: inventory.CoreID(KindDeployment, "kube-system", "descheduler"),
	})
	require.NoError(t, err)
	groups.groups["autoscaling.k8s.io"] = true
	assert.True(t, s.openScaleEvents(ctx), "every tool installed")
	assert.True(t, s.scale.open["PodLifeTime"])
}
