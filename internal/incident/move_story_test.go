package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// startRig models a node start-up: the pods of two workloads of
// namespace dev and the pod of a controller of namespace secrets all
// waited for a node, as one announced incident.
func startRig(t *testing.T) (*rig, *Incident, inventory.EntityID) {
	r := newRig(t, Config{})
	r.m.model = r.model
	ctrl := inventory.CoreID(kube.KindDeployment, "secrets", "ctrl")
	waited := []inventory.EntityID{
		r.ownedPod("dev", "app-a"), r.ownedPod("dev", "app-b"),
		r.ownedPod("secrets", "ctrl"),
	}
	wait := inventory.CoreID(explain.KindScheduling, "", "no node")
	old := &Incident{ID: "wait", Root: wait, State: Open,
		Members: map[detection.Key]detection.Finding{}}
	for _, pod := range waited {
		old.noteAbout(at(0), "Pod cannot be scheduled", &pod)
	}
	r.m.incidents[old.ID] = old
	r.m.index(old)
	return r, old, ctrl
}

// ownedPod puts a Deployment and its one pod in namespace ns into the
// model and returns the pod.
func (r *rig) ownedPod(ns, name string) inventory.EntityID {
	deploy := inventory.CoreID(kube.KindDeployment, ns, name)
	pod := inventory.CoreID(kube.KindPod, ns, name+"-1")
	r.setAttrs(deploy, map[string]inventory.Value{
		kube.AttrReplicas: inventory.Number(1)})
	r.setAttrs(pod, map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(false)})
	r.relate(pod, inventory.OwnedBy, deploy)
	return pod
}

// The failures of dev recovered in place; the controller's failure is
// the last to leave, for its own Deployment. The wait has ended: it is
// not moved to the controller, so the controller's incident carries no
// timeline, link or release of dev.
func TestSharedStoryDoesNotMoveToOneWorkload(t *testing.T) {
	r, old, ctrl := startRig(t)

	moved := r.m.moveEmpty(at(0), old, ctrl, ctrl)

	assert.False(t, moved)
	assert.Equal(t, "no node", old.Root.Name)
	assert.Empty(t, old.SupersededBy)
}

// Nor is it superseded by the controller's incident when that one was
// already announced: the controller's incident would list the wait,
// and every incident of dev moved into it, as moved in.
func TestSharedStoryNotSupersededByOneWorkload(t *testing.T) {
	r, old, ctrl := startRig(t)
	own := &Incident{ID: "ctrl", Root: ctrl, State: Open,
		Members: map[detection.Key]detection.Finding{}}
	r.m.incidents[own.ID] = own
	r.m.index(own)

	r.m.moveEmpty(at(0), old, ctrl, ctrl)

	assert.Empty(t, old.SupersededBy)
}

// A story that was only ever about the controller's own pods still
// moves to the controller: the same failures, a revised cause.
func TestOwnStoryMovesToItsWorkload(t *testing.T) {
	r := newRig(t, Config{})
	r.m.model = r.model
	pod := r.ownedPod("secrets", "ctrl")
	ctrl := inventory.CoreID(kube.KindDeployment, "secrets", "ctrl")
	old := &Incident{ID: "wait", State: Open,
		Root:    inventory.CoreID(explain.KindScheduling, "", "no node"),
		Members: map[detection.Key]detection.Finding{}}
	old.noteAbout(at(0), "Pod cannot be scheduled", &pod)
	r.m.incidents[old.ID] = old
	r.m.index(old)

	assert.True(t, r.m.moveEmpty(at(0), old, ctrl, ctrl))
	assert.Equal(t, ctrl, old.Root)
}

// When the other workloads' failures went to the controller too, the
// controller explains them: the story is superseded by its incident.
func TestStoryFollowsTheRootThatExplainsIt(t *testing.T) {
	r, old, ctrl := startRig(t)
	own := &Incident{ID: "ctrl", Root: ctrl, State: Open,
		Members: map[detection.Key]detection.Finding{}}
	for _, name := range []string{"app-a-1", "app-b-1"} {
		pod := inventory.CoreID(kube.KindPod, "dev", name)
		f := detection.Finding{Entity: pod, Reason: "NotReady"}
		own.Members[f.Key()] = f
	}
	r.m.incidents[own.ID] = own
	r.m.index(own)

	r.m.moveEmpty(at(0), old, ctrl, ctrl)

	assert.Equal(t, "ctrl", old.SupersededBy)
}
