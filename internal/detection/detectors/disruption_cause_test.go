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

// causeFixture observes an entity of kind and notes one event on it.
func causeFixture(
	kind inventory.Kind, source, reason, message string, age time.Duration,
) (detection.Context, inventory.Entity) {
	m := newTestModel()
	id := inventory.EntityID{Kind: kind, Namespace: "shop", Name: "x"}
	if kind == kube.KindNode {
		id.Namespace = ""
	}
	observeEntity(m, id, podNodeNow.Add(-time.Hour),
		map[string]inventory.Value{})
	at := podNodeNow.Add(-age)
	m.Apply(inventory.Observation{
		Kind: inventory.Noted, Source: "test", At: at, Entity: id,
		Note: inventory.Note{At: at, Source: source, Reason: reason,
			Message: message, Count: 1},
	})
	e, _ := m.Entity(id)
	return testDetectorContext(m, podNodeNow), e
}

func drainOf(summary string) detection.Finding {
	return detection.Finding{Reason: reasons.NodeDraining,
		Severity: detection.Info, Summary: summary}
}

func TestNodeCauseWordsTheDrain(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		reason  string
		message string
		age     time.Duration
		in      detection.Finding
		want    string
		quoted  bool
	}{
		{"karpenter replaces the taint's wording", "karpenter",
			"DisruptionTerminating", "Disrupting Node: Empty",
			time.Minute, drainOf("Node is being removed (Karpenter " +
				"disruption)"),
			"Node is being removed (Karpenter consolidation, node empty)",
			true},
		{"a bare cordon gets the cause", "karpenter",
			"DisruptionTerminating", "Disrupting Node: Drifted",
			time.Minute, drainOf("Node is cordoned for maintenance"),
			"Node is cordoned for maintenance (Karpenter drift " +
				"replacement)", true},
		// Negative cases.
		{"an old event says nothing now", "karpenter",
			"DisruptionTerminating", "Disrupting Node: Empty",
			EventWindow + time.Minute, drainOf("Node is cordoned for " +
				"maintenance"), "Node is cordoned for maintenance", false},
		{"another tool's event with the same reason", "service-a",
			"DisruptionTerminating", "Disrupting Node: Empty",
			time.Minute, drainOf("Node is cordoned for maintenance"),
			"Node is cordoned for maintenance", false},
		{"only a drain is worded", "karpenter", "DisruptionTerminating",
			"Disrupting Node: Empty", time.Minute,
			detection.Finding{Reason: reasons.NodeNotReady,
				Summary: "Node is NotReady"}, "Node is NotReady", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, e := causeFixture(kube.KindNode, tt.source, tt.reason,
				tt.message, tt.age)
			got := withNodeCause(ctx, e, tt.in)
			assert.Equal(t, tt.want, got.Summary)
			if tt.quoted {
				require.Len(t, got.Evidence, 1)
				assert.Equal(t, detection.EvidenceDisruptedBy,
					got.Evidence[0].Label)
			} else {
				assert.Empty(t, got.Evidence)
			}
		})
	}
}

func TestPodCauseAddsTheEvictorToEveryFinding(t *testing.T) {
	ctx, e := causeFixture(kube.KindPod, "karpenter", "Evicted",
		"Evicted pod: Underutilized", time.Minute)
	in := []detection.Finding{{Reason: reasons.PodStuckTerminating},
		{Reason: reasons.PodPreempted}}
	out := withPodCause(ctx, e, in)
	require.Len(t, out, 2)
	for _, f := range out {
		require.Len(t, f.Evidence, 1)
		assert.Equal(t, detection.EvidenceDisruptedBy, f.Evidence[0].Label)
		assert.Contains(t, f.Evidence[0].Value,
			"by Karpenter consolidation, node underutilized")
	}
}

func TestPodCauseLeavesOtherEvictionsAlone(t *testing.T) {
	tests := []struct {
		name, source, reason, message string
	}{
		{"kubelet pressure eviction", "kubelet", "Evicted",
			"The node was low on resource: memory."},
		{"a plain kill", "kubelet", "Killing", "Stopping container app"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, e := causeFixture(kube.KindPod, tt.source, tt.reason,
				tt.message, time.Minute)
			out := withPodCause(ctx, e,
				[]detection.Finding{{Reason: reasons.Evicted}})
			assert.Empty(t, out[0].Evidence)
		})
	}
	ctx, e := causeFixture(kube.KindPod, "karpenter", "Evicted",
		"Evicted pod: Empty", time.Minute)
	assert.Empty(t, withPodCause(ctx, e, nil))
}

// A pod two tools both claim reads as the newest word, whichever tool
// spoke last.
func TestPodCauseNewestNoteWins(t *testing.T) {
	notes := []inventory.Note{
		{Source: "karpenter", Reason: "Evicted", Count: 1,
			Message: "Evicted pod: Empty"},
		{Source: "vpa-updater", Reason: "EvictedByVPA", Count: 1,
			Message: "Pod was evicted by VPA Updater"},
	}
	for newest, want := range []string{"by Karpenter", "by the Vertical"} {
		t.Run(want, func(t *testing.T) {
			m := newTestModel()
			id := inventory.EntityID{Kind: kube.KindPod,
				Namespace: "shop", Name: "x"}
			observeEntity(m, id, podNodeNow.Add(-time.Hour), nil)
			for i, n := range notes {
				n.At = podNodeNow.Add(-time.Minute)
				if i != newest {
					n.At = podNodeNow.Add(-5 * time.Minute)
				}
				m.Apply(inventory.Observation{Kind: inventory.Noted,
					Source: "test", At: n.At, Entity: id, Note: n})
			}
			e, _ := m.Entity(id)
			out := withPodCause(testDetectorContext(m, podNodeNow), e,
				[]detection.Finding{{Reason: reasons.Evicted}})
			assert.Contains(t, out[0].Evidence[0].Value, want)
		})
	}
}
