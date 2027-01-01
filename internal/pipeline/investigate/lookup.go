package investigate

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Report reads bounds per incident.
const (
	maxReportPods       = 3
	maxReportContainers = 4
	maxNotes            = 30
	maxNodePods         = 40
)

// incidentPods are the pods the report reads, at most maxReportPods,
// each once: the root workload's own first, since their state is the
// cause's, then the other member pods. A builder that cannot pull its
// image is read before the callers it fails. When others fail too, one
// place is kept for them.
func incidentPods(
	model inventory.Reader, p incident.Incident,
) []inventory.EntityID {
	pods := memberPods(model, p)
	own := rootPods(model, p, pods)
	var others []inventory.EntityID
	for _, pod := range pods {
		if !slices.Contains(own, pod) {
			others = append(others, pod)
		}
	}
	if len(others) > 0 && len(own) >= maxReportPods {
		own = own[:maxReportPods-1]
	}
	return firstUnique(append(own, others...), maxReportPods)
}

// rootPods are the member pods the root workload owns, else, when none
// of its pods is a member, the pods it runs.
func rootPods(
	model inventory.Reader, p incident.Incident,
	members []inventory.EntityID,
) []inventory.EntityID {
	var own []inventory.EntityID
	for _, pod := range members {
		if rootcause.TopOwner(model, pod) == p.Root {
			own = append(own, pod)
		}
	}
	if len(own) == 0 {
		own = workloadPods(model, p.Root)
	}
	return firstUnique(own, len(own))
}

// workloadPods are the pods a workload owns, directly or through its
// ReplicaSets.
func workloadPods(
	model inventory.Reader, id inventory.EntityID,
) []inventory.EntityID {
	if id.Kind == kube.KindPod {
		return []inventory.EntityID{id}
	}
	var pods []inventory.EntityID
	for _, owned := range model.Related(id, inventory.OwnedBy,
		inventory.Incoming) {
		switch owned.Kind {
		case kube.KindPod:
			pods = append(pods, owned)
		case kube.KindReplicaSet:
			pods = append(pods, model.Related(owned, inventory.OwnedBy,
				inventory.Incoming)...)
		}
	}
	sortIDs(pods)
	return pods
}

// containersOf are the containers of pod the report reads, at most
// maxReportContainers: the incident's own containers first, then those
// whose last run exited non-zero, then the rest by name. A crashing app
// container that sorts after four sidecars is still read.
func containersOf(
	model inventory.Reader, p incident.Incident, pod inventory.EntityID,
) []inventory.EntityID {
	out := model.Related(pod, inventory.PartOf, inventory.Incoming)
	sortIDs(out)
	rank := map[inventory.EntityID]int{}
	for _, c := range out {
		switch {
		case ownContainer(p, c):
			rank[c] = 0
		case exitedNonZero(model, c):
			rank[c] = 1
		default:
			rank[c] = 2
		}
	}
	slices.SortStableFunc(out, func(a, b inventory.EntityID) int {
		return rank[a] - rank[b]
	})
	return firstUnique(out, maxReportContainers)
}

// ownContainer reports a container the incident blames or holds a
// failure of.
func ownContainer(p incident.Incident, c inventory.EntityID) bool {
	if blamed(p, c) {
		return true
	}
	for _, m := range p.Members {
		if m.Entity == c && !m.Advisory {
			return true
		}
	}
	return false
}

// exitedNonZero reports a container whose last run exited non-zero.
func exitedNonZero(model inventory.Reader, c inventory.EntityID) bool {
	e, _ := model.Entity(c)
	code := exitCodeOf(e)
	return code != "" && code != "0"
}

// workloadOf is the workload the incident is about: the root when it
// is one, else the top owner of its first pod.
func workloadOf(
	model inventory.Reader, p incident.Incident,
) (inventory.EntityID, bool) {
	if incident.IsWorkload(p.Root.Kind) && p.Root.Kind != kube.KindPod {
		return p.Root, true
	}
	pods := incidentPods(model, p)
	if len(pods) == 0 {
		return inventory.EntityID{}, false
	}
	owner, ok := ownerOf(model, pods[0])
	if ok && owner.Kind == kube.KindReplicaSet {
		if top, up := ownerOf(model, owner); up {
			return top, true
		}
	}
	return owner, ok
}

func ownerOf(
	model inventory.Reader, id inventory.EntityID,
) (inventory.EntityID, bool) {
	owners := model.Related(id, inventory.OwnedBy, inventory.Outgoing)
	if len(owners) == 0 {
		return inventory.EntityID{}, false
	}
	sortIDs(owners)
	return owners[0], true
}

// relatedOf returns the entities of kind related to id, sorted.
func relatedOf(
	model inventory.Reader, id inventory.EntityID,
	rel inventory.RelationType, dir inventory.Direction, kind inventory.Kind,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, r := range model.Related(id, rel, dir) {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	sortIDs(out)
	return out
}

// failingConditions lists the entity's conditions that are not in their
// healthy state: "Ready=False (KubeletNotReady): message".
func failingConditions(e inventory.Entity) []string {
	var names []string
	for name := range e.Attributes {
		rest, ok := strings.CutPrefix(name, kube.AttrConditionPrefix)
		if ok && !strings.Contains(rest, ".") {
			names = append(names, rest)
		}
	}
	sort.Strings(names)
	var out []string
	for _, c := range names {
		status := conditionText(e, c, "")
		if healthyCondition(c, status) {
			continue
		}
		text := c + "=" + status
		if reason := conditionText(e, c,
			kube.AttrConditionReason); reason != "" {
			text += " (" + reason + ")"
		}
		if msg := conditionText(e, c,
			kube.AttrConditionMessage); msg != "" {
			text += ": " + msg
		}
		out = append(out, text)
	}
	return out
}

// healthyCondition reports a condition in its good state: pressure
// conditions are good when False, the others when True.
func healthyCondition(name, status string) bool {
	for _, c := range pressureConditions {
		if c == name {
			return status != "True"
		}
	}
	return status == "True"
}

// textOf is an attribute of e as text, empty when unset.
func textOf(e inventory.Entity, name string) string {
	if a, ok := e.Attribute(name); ok {
		return strings.TrimSpace(a.Value.AsText())
	}
	return ""
}

// notesOf returns the notes of ids since the incident's lookback, the
// newest first, at most maxNotes, as dashboard lines.
func notesOf(
	model inventory.Reader, p incident.Incident, ids []inventory.EntityID,
) []string {
	type dated struct {
		note inventory.Note
		of   inventory.EntityID
	}
	var all []dated
	since := p.Opened.Add(-configLookback)
	for _, id := range firstUnique(ids, len(ids)) {
		for _, n := range model.Notes(id, since) {
			all = append(all, dated{note: n, of: id})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].note.At.After(all[j].note.At)
	})
	var out []string
	for _, d := range all[:min(len(all), maxNotes)] {
		out = append(out, noteLine(d.of, d.note))
	}
	return out
}

// noteLine is "13:42:07 pod/api-1 BackOff (x4): message".
func noteLine(of inventory.EntityID, n inventory.Note) string {
	line := n.At.UTC().Format("15:04:05") + " " + string(of.Kind) + "/" +
		of.Name + " " + n.Reason
	if n.Count > 1 {
		line += " (x" + strconv.Itoa(n.Count) + ")"
	}
	if n.Message != "" {
		line += ": " + n.Message
	}
	return line
}

func sortIDs(ids []inventory.EntityID) {
	sort.Slice(ids, func(i, j int) bool {
		return ids[i].String() < ids[j].String()
	})
}

// firstUnique keeps the first n distinct ids.
func firstUnique(ids []inventory.EntityID, n int) []inventory.EntityID {
	seen := map[inventory.EntityID]bool{}
	var out []inventory.EntityID
	for _, id := range ids {
		if !seen[id] && len(out) < n {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
