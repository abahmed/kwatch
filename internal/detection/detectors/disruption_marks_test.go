package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const kuredMark = "kured, rebooting the node for pending updates"

var (
	upgradePlan = inventory.NewEntityID("upgrade.cattle.io", "plan",
		"cattle-system", "server-plan")
	chaosKill = inventory.NewEntityID("chaos-mesh.org", "podchaos",
		"chaos", "db-kill")
	chaosStress = inventory.NewEntityID("chaos-mesh.org", "stresschaos",
		"chaos", "cpu-burn")
	foreignPlan = inventory.NewEntityID("example.com", "plan", "x", "p")
)

// markedFixture is an entity with attrs, and an object that relates to it
// by relation, for each of the givens.
func markedFixture(
	kind inventory.Kind, attrs map[string]inventory.Value,
	relation inventory.RelationType, from ...inventory.EntityID,
) (detection.Context, inventory.Entity) {
	m := newTestModel()
	id := inventory.EntityID{Kind: kind, Namespace: "shop", Name: "x"}
	if kind == kube.KindNode {
		id.Namespace = ""
	}
	observeEntity(m, id, podNodeNow.Add(-time.Hour), attrs)
	for _, f := range from {
		observeEntity(m, f, podNodeNow.Add(-time.Hour), nil)
		relateEntity(m, f, relation, id)
	}
	e, _ := m.Entity(id)
	return testDetectorContext(m, podNodeNow), e
}

// A drain is worded by what the tool left on the node or in its status,
// when no event says who removed it.
func TestNodeCauseFromMarks(t *testing.T) {
	kured := map[string]inventory.Value{
		kube.AttrDisruptedBy: inventory.Text(kuredMark)}
	tests := []struct {
		name  string
		attrs map[string]inventory.Value
		rel   inventory.RelationType
		from  []inventory.EntityID
		in    detection.Finding
		want  string
	}{
		{"kured annotation", kured, inventory.Disrupts, nil,
			drainOf("Node is cordoned for maintenance"),
			"Node is cordoned for maintenance (" + kuredMark + ")"},
		{"upgrade plan applying", nil, inventory.Disrupts,
			[]inventory.EntityID{upgradePlan},
			drainOf("Node is cordoned for maintenance"),
			"Node is cordoned for maintenance (upgrade plan " +
				"server-plan)"},
		{"the taint's wording is replaced", kured, inventory.Disrupts, nil,
			drainOf("Node is being removed (shut down)"),
			"Node is being removed (" + kuredMark + ")"},
		// Negative cases.
		{"no mark", nil, inventory.Disrupts, nil,
			drainOf("Node is cordoned for maintenance"),
			"Node is cordoned for maintenance"},
		{"a mark does not word a NotReady node", kured, inventory.Disrupts,
			nil, detection.Finding{Reason: reasons.NodeNotReady,
				Summary: "Node is NotReady"}, "Node is NotReady"},
		{"a kind of another group is no plan", nil, inventory.Disrupts,
			[]inventory.EntityID{foreignPlan},
			drainOf("Node is cordoned for maintenance"),
			"Node is cordoned for maintenance"},
		{"only Disrupts counts", nil, inventory.References,
			[]inventory.EntityID{upgradePlan},
			drainOf("Node is cordoned for maintenance"),
			"Node is cordoned for maintenance"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, e := markedFixture(kube.KindNode, tt.attrs, tt.rel,
				tt.from...)
			got := withNodeCause(ctx, e, tt.in)
			assert.Equal(t, tt.want, got.Summary)
			assert.Equal(t, tt.want != tt.in.Summary,
				len(got.Evidence) == 1)
		})
	}
}

// The tool's event is the better word: a mark never overrides it.
func TestNodeCauseEventBeatsMark(t *testing.T) {
	ctx, e := causeFixture(kube.KindNode, "karpenter",
		"DisruptionTerminating", "Disrupting Node: Empty", time.Minute)
	m, ok := ctx.Model.(*inventory.Model)
	require.True(t, ok)
	observeEntity(m, e.ID, podNodeNow.Add(-time.Hour),
		map[string]inventory.Value{
			kube.AttrDisruptedBy: inventory.Text(kuredMark)})
	e, _ = m.Entity(e.ID)

	got := withNodeCause(ctx, e, drainOf("Node is cordoned"))

	assert.Equal(t, "Node is cordoned (Karpenter consolidation, node "+
		"empty)", got.Summary)
}

// A pod a chaos experiment has injected a fault into says which
// experiment, on every finding about it.
func TestPodCauseFromChaosExperiment(t *testing.T) {
	tests := []struct {
		name string
		rel  inventory.RelationType
		from []inventory.EntityID
		want string
	}{
		{"one experiment", inventory.Disrupts,
			[]inventory.EntityID{chaosKill}, "by chaos experiment db-kill"},
		{"two experiments, the first by id", inventory.Disrupts,
			[]inventory.EntityID{chaosStress, chaosKill},
			"by chaos experiment db-kill"},
		// Negative cases.
		{"no experiment", inventory.Disrupts, nil, ""},
		{"a kind that is no experiment", inventory.Disrupts,
			[]inventory.EntityID{foreignPlan}, ""},
		{"an experiment that only references the pod",
			inventory.References, []inventory.EntityID{chaosKill}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, e := markedFixture(kube.KindPod, nil, tt.rel, tt.from...)
			out := withPodCause(ctx, e, []detection.Finding{
				{Reason: reasons.PodStuckTerminating},
				{Reason: reasons.PodPreempted}})
			require.Len(t, out, 2)
			for _, f := range out {
				if tt.want == "" {
					assert.Empty(t, f.Evidence)
					continue
				}
				require.Len(t, f.Evidence, 1)
				assert.Equal(t, detection.EvidenceDisruptedBy,
					f.Evidence[0].Label)
				assert.Equal(t, tt.want, f.Evidence[0].Value)
			}
		})
	}
}

// A pod the Descheduler evicted says which strategy chose it.
func TestPodCauseFromDescheduler(t *testing.T) {
	ctx, e := causeFixture(kube.KindPod, "sigs.k8s.io.descheduler",
		"RemoveDuplicates", "pod eviction from node-a node by "+
			"sigs.k8s.io/descheduler", time.Minute)

	out := withPodCause(ctx, e,
		[]detection.Finding{{Reason: reasons.PodStuckTerminating}})

	require.Len(t, out[0].Evidence, 1)
	assert.Contains(t, out[0].Evidence[0].Value,
		"by the Descheduler, strategy RemoveDuplicates: ")
}
