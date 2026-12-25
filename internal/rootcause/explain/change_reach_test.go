package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestReachIsThatOfTheFurthestField(t *testing.T) {
	edit := func(kind inventory.Kind, paths ...string) inventory.Change {
		c := inventory.Change{Entity: inventory.CoreID(kind, "shop", "x")}
		for _, p := range paths {
			c.Fields = append(c.Fields, inventory.FieldChange{Path: p})
		}
		return c
	}
	deploy, node := kube.KindDeployment, kube.KindNode
	assert.Equal(t, reachNothing, reachOf(edit(node, "labels.zone")))
	assert.Equal(t, reachPlacing,
		reachOf(edit(node, "labels.zone", "spec.taints")))
	assert.Equal(t, reachRuns,
		reachOf(edit(node, "labels.zone", "kubelet.version")))
	assert.Equal(t, reachCount, reachOf(edit(deploy, "spec.replicas")))
	assert.Equal(t, reachPause,
		reachOf(edit(deploy, "spec.replicas", "spec.paused")))
	assert.Equal(t, reachRestart,
		reachOf(edit(deploy, "spec.replicas", "template.restartedAt")))
	assert.Equal(t, reachRuns, reachOf(edit(deploy, "spec.new")),
		"an unknown field is never harmless")
	assert.Equal(t, reachRuns, reachOf(edit(deploy)))
	created := edit(node, "labels.zone")
	created.Created = true
	assert.Equal(t, reachRuns, reachOf(created))
}
