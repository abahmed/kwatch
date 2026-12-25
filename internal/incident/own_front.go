package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ownFacts are the facts about the root alone that are no news once its
// failure is told.
type ownFacts struct {
	// fronts are the Services that send only to its one pod.
	fronts []inventory.EntityID
	// born is when it was created, zero when kwatch did not see it.
	born time.Time
}

func ownFactsOf(model inventory.Reader, p *Incident) ownFacts {
	return ownFacts{fronts: ownFronts(model, p), born: bornAt(model, p.Root)}
}

func bornAt(model inventory.Reader, root inventory.EntityID) time.Time {
	if model == nil {
		return time.Time{}
	}
	for _, change := range model.Changes(root, time.Time{}) {
		if change.Created {
			return change.At
		}
	}
	return time.Time{}
}

// birthSpan is how long after the root its first pods are created.
const birthSpan = time.Minute

// blamesBirth reports a cause that says no more than that the root was
// created: it blames the creation of the root, or of a pod of it made
// with it. Nobody saw it work, so nothing broke it. Once an object that
// is not a part of the root fails with it (the Helm release that gave up
// on it), the cause says why that one fails too, which is news.
func (p *Incident) blamesBirth(c *rootcause.CauseRecord) bool {
	change := c.Change
	if change == nil || !change.Created || p.own.born.IsZero() ||
		change.Entity != c.Root {
		return false
	}
	return (c.Root == p.Root || p.Belongs[c.Root] == p.Root) &&
		change.At.Sub(p.own.born).Abs() <= birthSpan && !p.failsBeside()
}

// failsBeside reports a member that is an object of its own, neither the
// root nor part of it, nor a pod or a workload.
func (p *Incident) failsBeside() bool {
	for key, s := range p.Members {
		if key.Entity != p.Root && objectKind(key.Entity.Kind) &&
			p.Belongs[key.Entity] != p.Root && !s.Advisory && !s.Symptom {
			return true
		}
	}
	return false
}

// OnlyFronts reports a Service that sends only to the root's one pod: it
// is down whenever the root is, which the first message says.
func (p Incident) OnlyFronts(service inventory.EntityID) bool {
	return slices.Contains(p.own.fronts, service)
}

// unseenFronts counts the own Services that are not in the impact yet.
// Each is as good as down from the start, so it is counted from the
// start: that it is seen without a backend later is no wider impact, and
// another workload that fails still is.
func (p *Incident) unseenFronts() int {
	count := 0
	for _, id := range p.own.fronts {
		if !slices.Contains(p.Impact, id) {
			count++
		}
	}
	return count
}

// ownFronts are the Services that send only to the root's one pod. The
// Service of several replicas is none: until the last of them fails the
// others serve.
func ownFronts(model inventory.Reader, p *Incident) []inventory.EntityID {
	if model == nil || !IsWorkload(p.Root.Kind) {
		return nil
	}
	root, ok := model.Entity(p.Root)
	replicas := root.Attributes[kube.AttrReplicas]
	if n, _ := replicas.Value.AsNumber(); !ok || n != 1 {
		return nil
	}
	var out []inventory.EntityID
	for _, id := range kube.ServicesSelecting(model, root) {
		if selectedWorkload(model, id) == p.Root {
			out = append(out, id)
		}
	}
	return out
}
