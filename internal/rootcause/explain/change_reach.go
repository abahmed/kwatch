package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// changeReach is how far a change can go in breaking something, from
// nothing to everything. It is read once, from what the change touched,
// and every rule that asks what a change can do asks it here. What the
// change met (a pod already failing, a dependency that was down) is the
// other half, and stays with the rule that knows it (innocentChange).
type changeReach int

const (
	// reachNothing is an edit no program and no scheduler reads: the
	// labels of a pod or node. A selector may read them, which costs
	// others the object but never breaks the object itself.
	reachNothing changeReach = iota
	// reachPlacing is an edit that only steers where new pods go.
	reachPlacing
	// reachCount is an edit of how many pods run, not of what they run.
	reachCount
	// reachPause holds or releases a rollout and changes no pod.
	reachPause
	// reachRestart starts the same pods again. All it changes is that
	// they read their ConfigMaps and Secrets again.
	reachRestart
	// reachRuns is a change of what runs, or one kwatch cannot tell from
	// it: it can break anything. A creation and a deletion are too.
	reachRuns
)

// fieldReaches says how far an edit of a field reaches. The first line
// whose kind and prefix match wins, and a field no line names is
// reachRuns, so an unknown field is never called harmless. To teach the
// engine another harmless edit, add a line.
var fieldReaches = []struct {
	// kind limits the line to one kind; empty is any kind.
	kind   inventory.Kind
	prefix string
	reach  changeReach
}{
	{kube.KindNode, "labels.", reachNothing},
	{kube.KindPod, "metadata.labels", reachNothing},
	{kube.KindNode, "spec.taints", reachPlacing},
	{kube.KindNode, "spec.unschedulable", reachPlacing},
	{"", "spec.replicas", reachCount},
	{"", "spec.paused", reachPause},
	{"", "template.restartedAt", reachRestart},
	{"", "template.reloadedFrom", reachRestart},
}

// reachOf is how far a change reaches: as far as the furthest of its
// fields.
func reachOf(change inventory.Change) changeReach {
	if change.Created || change.Deleted || len(change.Fields) == 0 {
		return reachRuns
	}
	reach := reachNothing
	for _, field := range change.Fields {
		reach = max(reach, fieldReach(change.Entity.Kind, field.Path))
	}
	return reach
}

func fieldReach(kind inventory.Kind, path string) changeReach {
	for _, f := range fieldReaches {
		if (f.kind == "" || f.kind == kind) &&
			strings.HasPrefix(path, f.prefix) {
			return f.reach
		}
	}
	return reachRuns
}
