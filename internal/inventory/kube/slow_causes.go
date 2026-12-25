package kube

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// What can be read directly beside a slow Service and holds requests
// back by itself: the pods behind it are throttled at their CPU limit,
// their nodes stall, or their workload was just released. A nearly full
// disk or memory limit is not in the list: neither slows a request, so
// naming one would be a guess.
const (
	SlowCPU     = "cpu-throttled"
	SlowNode    = "node-stalled"
	SlowRelease = "released"
	// SlowReleaseAlone is a release while the node of its pods cannot be
	// read, so a stall there, which slows requests as well, is not ruled
	// out. The slowness is told, and nothing is blamed for it.
	SlowReleaseAlone = "released-node-unread"
)

const (
	slowThrottledPct  = 50.0
	slowStallPct      = 20.0
	slowReleaseWindow = 15 * time.Minute
	// slowCallDepth bounds the chain of slow dependencies followed.
	slowCallDepth = 3
)

// SlowCause is one fact that explains a slow Service, and the object it
// is read from.
type SlowCause struct {
	Kind   string
	Entity inventory.EntityID
}

// SlowSince is since when most requests to service have been slow.
func SlowSince(
	model inventory.Reader, service inventory.EntityID,
) (time.Time, bool) {
	a, ok := model.Attribute(service, AttrLatencySlowSince)
	if !ok {
		return time.Time{}, false
	}
	at := a.Value.AsTime()
	return at, !at.IsZero()
}

// SlowCauses are the facts read beside a slow Service and beside the
// slow Services it calls: a caller that waits on one origin has the
// origin's facts.
func SlowCauses(
	model inventory.Reader, service inventory.EntityID,
) []SlowCause {
	return uniqueCauses(slowCauses(model, service,
		map[inventory.EntityID]bool{}, slowCallDepth))
}

func slowCauses(
	model inventory.Reader, service inventory.EntityID,
	seen map[inventory.EntityID]bool, depth int,
) []SlowCause {
	since, slow := SlowSince(model, service)
	if !slow || seen[service] || depth == 0 {
		return nil
	}
	seen[service] = true
	pods := SelectedPodsOf(model, service)
	out := newCauses(model, service, podCauses(model, pods))
	waits := len(out) > 0
	for _, callee := range calledBy(model, pods) {
		_, slow := SlowSince(model, callee)
		waits = waits || slow
		out = append(out, slowCauses(model, callee, seen, depth-1)...)
	}
	// A release says only that something changed. When the pods or their
	// node are held back since, or a Service they call is slow too, the
	// wait is there, whatever was released here.
	if !waits {
		out = append(out, releaseCauses(model, pods, since)...)
	}
	return out
}

// newCauses drops the facts that were already there while the requests
// were fast: whatever made them slow, it was not those.
func newCauses(
	model inventory.Reader, service inventory.EntityID, now []SlowCause,
) []SlowCause {
	before, _ := model.Attribute(service, AttrLatencyBefore)
	known := strings.Split(before.Value.AsText(), "\n")
	return slices.DeleteFunc(now, func(c SlowCause) bool {
		return slices.Contains(known, c.key())
	})
}

func (c SlowCause) key() string { return c.Kind + " " + c.Entity.String() }

// standingFacts are the facts beside service now, as AttrLatencyBefore
// keeps them.
func standingFacts(
	model inventory.Reader, service inventory.EntityID,
) string {
	var keys []string
	for _, c := range podCauses(model, SelectedPodsOf(model, service)) {
		keys = append(keys, c.key())
	}
	slices.Sort(keys)
	return strings.Join(keys, "\n")
}

// podCauses are the facts most of the pods, or their nodes, share: one
// throttled pod of ten does not slow half the requests.
func podCauses(
	model inventory.Reader, pods []inventory.EntityID,
) []SlowCause {
	held := map[SlowCause]int{}
	for _, pod := range pods {
		for _, c := range uniqueCauses(onePod(model, pod)) {
			held[c]++
		}
	}
	var out []SlowCause
	byKind := map[string]int{}
	for c, n := range held {
		byKind[c.Kind] += n
	}
	for c := range held {
		if 2*byKind[c.Kind] >= len(pods) {
			out = append(out, c)
		}
	}
	return out
}

func onePod(model inventory.Reader, pod inventory.EntityID) []SlowCause {
	var out []SlowCause
	owner := inventory.TopOwner(model, pod)
	for _, c := range model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		if reading(model, c, AttrThrottledPct) >= slowThrottledPct {
			out = append(out, SlowCause{SlowCPU, owner})
		}
	}
	for _, node := range model.Related(pod, inventory.RunsOn,
		inventory.Outgoing) {
		out = append(out, nodeCauses(model, node)...)
	}
	return out
}

func nodeCauses(
	model inventory.Reader, node inventory.EntityID,
) []SlowCause {
	var out []SlowCause
	// A CPU stall counts only on a node that is using its CPU: held
	// containers stall a node that has CPU to spare.
	if reading(model, node, AttrMemoryPSI) >= slowStallPct ||
		reading(model, node, AttrIOPSI) >= slowStallPct ||
		reading(model, node, AttrCPUPSI) >= slowStallPct &&
			!anyThrottledOn(model, node) {
		out = append(out, SlowCause{SlowNode, node})
	}
	return out
}

// NodeStalls reports a node whose own pressure holds its workloads back.
func NodeStalls(model inventory.Reader, node inventory.EntityID) bool {
	return len(nodeCauses(model, node)) > 0
}

func anyThrottledOn(
	model inventory.Reader, node inventory.EntityID,
) bool {
	for _, pod := range model.Related(node, inventory.RunsOn,
		inventory.Incoming) {
		for _, c := range model.Related(pod, inventory.PartOf,
			inventory.Incoming) {
			if reading(model, c, AttrThrottledPct) >= slowThrottledPct {
				return true
			}
		}
	}
	return false
}

func reading(
	model inventory.Reader, id inventory.EntityID, attr string,
) float64 {
	a, ok := model.Attribute(id, attr)
	if !ok {
		return 0
	}
	n, _ := a.Value.AsNumber()
	return n
}

// releaseCauses are the workloads of the pods whose template changed
// shortly before the requests became slow.
func releaseCauses(
	model inventory.Reader, pods []inventory.EntityID, since time.Time,
) []SlowCause {
	var out []SlowCause
	kind := SlowRelease
	if !nodesRead(model, pods) {
		kind = SlowReleaseAlone
	}
	for _, pod := range pods {
		owner := inventory.TopOwner(model, pod)
		for _, c := range model.Changes(
			owner, since.Add(-slowReleaseWindow)) {
			if !c.At.After(since.Add(time.Minute)) && released(c) {
				out = append(out, SlowCause{kind, owner})
				break
			}
		}
	}
	return out
}

// nodesRead reports that the kubelet of every node of the pods answers.
func nodesRead(model inventory.Reader, pods []inventory.EntityID) bool {
	for _, pod := range pods {
		for _, node := range model.Related(pod, inventory.RunsOn,
			inventory.Outgoing) {
			if _, ok := model.Attribute(node, AttrFSUsedPct); !ok {
				return false
			}
		}
	}
	return true
}

// released reports an edit of what runs, not of how many or a restart.
func released(c inventory.Change) bool {
	if c.Created || c.Deleted {
		return false
	}
	return slices.ContainsFunc(c.Fields, func(f inventory.FieldChange) bool {
		return f.Path != "spec.replicas" && f.Path != "spec.paused" &&
			f.Path != "template.restartedAt" &&
			f.Path != "template.reloadedFrom"
	})
}

// calledBy are the Services the pods' own configuration names.
func calledBy(
	model inventory.Reader, pods []inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, pod := range pods {
		e, ok := model.Entity(pod)
		if !ok {
			continue
		}
		for _, ref := range ServiceCalls(e) {
			if !slices.Contains(out, ref.Service) {
				out = append(out, ref.Service)
			}
		}
	}
	return out
}

func uniqueCauses(in []SlowCause) []SlowCause {
	slices.SortStableFunc(in, func(a, b SlowCause) int {
		return strings.Compare(a.Kind+a.Entity.String(),
			b.Kind+b.Entity.String())
	})
	return slices.Compact(in)
}
