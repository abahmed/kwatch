package dashboard

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/redact"
)

// maxContainers bounds the container rows kept, most restarted first.
const maxContainers = 10

// maxReadContainers bounds the rows read before the root's own are put
// first and the list is cut to maxContainers.
const maxReadContainers = 256

// containersOf lists the containers of p's pods as the inventory has
// them now: the root's own first, then most restarted first; cut
// counts the rows left out. A root that cannot pull its image never
// restarted, and its callers' restarts must not push it off the list.
func containersOf(
	model inventory.HistoryReader, p incident.Incident,
) ([]ContainerRow, int) {
	states, cut := incident.ContainersOf(model, p.Root, memberIDs(p),
		maxReadContainers)
	slices.SortStableFunc(states, func(a, b incident.ContainerState) int {
		return boolOrder(ownPod(p, b)) - boolOrder(ownPod(p, a))
	})
	if len(states) > maxContainers {
		cut += len(states) - maxContainers
		states = states[:maxContainers]
	}
	return toContainerRows(states), cut
}

// ownPod reports a container row of a pod of p's root.
func ownPod(p incident.Incident, s incident.ContainerState) bool {
	return ownedName(p, p.Root, inventory.CoreID(kube.KindPod,
		s.Namespace, s.Pod))
}

func boolOrder(b bool) int {
	if b {
		return 1
	}
	return 0
}

// toContainerRows serves container states, the image redacted again.
func toContainerRows(states []incident.ContainerState) []ContainerRow {
	rows := make([]ContainerRow, 0, len(states))
	for _, s := range states {
		rows = append(rows, ContainerRow{Namespace: s.Namespace,
			Pod: s.Pod, Container: s.Container, Ready: s.Ready,
			Restarts: s.Restarts, State: s.State,
			StateReason: s.StateReason, LastReason: s.LastReason,
			LastExitCode: s.LastExitCode, LastFinished: s.LastFinished,
			Image:      redact.Evidence(s.Image),
			MemoryUsed: s.MemoryUsed, MemoryReq: s.MemoryReq,
			MemoryLimit: s.MemoryLimit, CPUUsed: s.CPUUsed,
			CPUReq: s.CPUReq, CPULimit: s.CPULimit, UsageAt: s.UsageAt})
	}
	return rows
}

// podsOf is the pods of p's root and failing members, by name, at most
// incident.PodsOf's bound.
func podsOf(model inventory.Reader, p incident.Incident) []inventory.EntityID {
	return incident.PodsOf(model, p.Root, memberIDs(p))
}

// memberIDs are the objects of p's failure findings, by name.
func memberIDs(p incident.Incident) []inventory.EntityID {
	var out []inventory.EntityID
	for _, f := range p.Members {
		if !f.Advisory {
			out = append(out, f.Entity)
		}
	}
	slices.SortFunc(out, compareEntities)
	return out
}

func containerIDs(
	model inventory.Reader, pod inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, id := range model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		if id.Kind == kube.KindContainer {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, compareEntities)
	return out
}

func compareEntities(a, b inventory.EntityID) int {
	return strings.Compare(a.String(), b.String())
}

func text(e inventory.Entity, name string) string {
	if a, ok := e.Attribute(name); ok {
		return a.Value.AsText()
	}
	return ""
}

func number(e inventory.Entity, name string) float64 {
	if a, ok := e.Attribute(name); ok {
		n, _ := a.Value.AsNumber()
		return n
	}
	return 0
}

func timeOf(e inventory.Entity, name string) time.Time {
	if a, ok := e.Attribute(name); ok {
		return a.Value.AsTime()
	}
	return time.Time{}
}

// keepGoneContainers shows the containers as they were at the last
// break when the cluster no longer has the incident's pods (a Job's
// pod that was deleted, a replaced or evicted pod): the page keeps their
// state, image, limits and last exit, and ContainersAsOf says when.
func keepGoneContainers(d *IncidentDetail) {
	if len(d.Containers) > 0 || d.Snapshot == nil ||
		len(d.Snapshot.Containers) == 0 {
		return
	}
	d.Containers = slices.Clone(d.Snapshot.Containers)
	if len(d.Containers) > maxContainers {
		d.Containers = d.Containers[:maxContainers]
	}
	d.ContainersAsOf = d.Snapshot.At
}
