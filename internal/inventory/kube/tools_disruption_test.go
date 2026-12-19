package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestDisruptionOfNamesWhoRemovedTheObject(t *testing.T) {
	tests := []struct {
		name string
		on   inventory.Kind
		note inventory.Note
		want string
		ok   bool
	}{
		{"karpenter node, consolidation", KindNode, inventory.Note{
			Source: "karpenter", Reason: "DisruptionTerminating",
			Message: "Disrupting Node: Underutilized"},
			"Karpenter consolidation, node underutilized", true},
		{"karpenter node, terminate first", KindNode, inventory.Note{
			Source: "karpenter", Reason: "DisruptionTerminating",
			Message: "Disrupting Node: Drifted, terminating it " +
				"before its replacement because x"},
			"Karpenter drift replacement", true},
		{"karpenter pod, forceful", KindPod, inventory.Note{
			Source: "karpenter", Reason: "Evicted",
			Message: "Evicted pod: Forceful Termination"},
			"Karpenter forceful termination, not consolidation", true},
		{"karpenter pod, unknown detail", KindPod, inventory.Note{
			Source: "karpenter", Reason: "Evicted",
			Message: "Evicted pod: SomethingNew"}, "Karpenter", true},
		{"vpa pod", KindPod, inventory.Note{Source: "vpa-updater",
			Reason: "EvictedByVPA",
			Message: "Pod was evicted by VPA Updater to apply resource " +
				"recommendation."},
			"the Vertical Pod Autoscaler, to apply new resource requests",
			true},
		{"cluster autoscaler pod", KindPod, inventory.Note{
			Source: "cluster-autoscaler", Reason: "ScaleDown",
			Message: "deleting pod for node scale down"},
			"the Cluster Autoscaler, scaling a node down", true},
		{"descheduler, pod lifetime", KindPod, inventory.Note{
			Source: "sigs.k8s.io.descheduler", Reason: "PodLifeTime",
			Message: "pod eviction from node-a node by " +
				"sigs.k8s.io/descheduler"},
			"the Descheduler, strategy PodLifeTime", true},
		{"descheduler, duplicates", KindPod, inventory.Note{
			Source: "sigs.k8s.io.descheduler", Reason: "RemoveDuplicates",
			Message: "pod eviction from node-b node by " +
				"sigs.k8s.io/descheduler"},
			"the Descheduler, strategy RemoveDuplicates", true},
		// Negative cases: nothing is guessed.
		{"descheduler strategy of a plugin kwatch does not know", KindPod,
			inventory.Note{Source: "sigs.k8s.io.descheduler",
				Reason: "MyOwnPlugin", Message: "pod eviction from node-a " +
					"node by sigs.k8s.io/descheduler"}, "", false},
		{"descheduler reason from another source", KindPod, inventory.Note{
			Source: "service-a", Reason: "PodLifeTime",
			Message: "pod eviction from node-a node by " +
				"sigs.k8s.io/descheduler"}, "", false},
		{"descheduler failed eviction is not a removal", KindPod,
			inventory.Note{Source: "sigs.k8s.io.descheduler",
				Reason: "EvictionFailed", Message: "pod eviction from " +
					"node-a node by sigs.k8s.io/descheduler failed: " +
					"total eviction limit exceeded (1)"}, "", false},
		{"descheduler message without its prefix", KindPod, inventory.Note{
			Source: "sigs.k8s.io.descheduler", Reason: "PodLifeTime",
			Message: "something else"}, "", false},
		{"descheduler event on a node", KindNode, inventory.Note{
			Source: "sigs.k8s.io.descheduler", Reason: "PodLifeTime",
			Message: "pod eviction from node-a node by " +
				"sigs.k8s.io/descheduler"}, "", false},
		{"kubelet eviction is not a tool", KindPod, inventory.Note{
			Source: "kubelet", Reason: "Evicted",
			Message: "The node was low on resource: memory."}, "", false},
		{"wrong source for a source-bound row", KindPod, inventory.Note{
			Source: "service-a", Reason: "ScaleDown",
			Message: "deleting pod for node scale down"}, "", false},
		{"right event on the wrong kind", KindNode, inventory.Note{
			Source: "karpenter", Reason: "Evicted",
			Message: "Evicted pod: Empty"}, "", false},
		{"karpenter event without its prefix", KindPod, inventory.Note{
			Source: "karpenter", Reason: "Evicted",
			Message: "Empty"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := DisruptionOf(tt.on, tt.note)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// Every row's reason is kept by the event source, or the row is dead.
func TestDisruptionReasonsAreKept(t *testing.T) {
	for _, r := range disruptionReasons() {
		assert.NotEmpty(t, r)
	}
	assert.Len(t, disruptionReasons(), len(DisruptionEvents))
}
