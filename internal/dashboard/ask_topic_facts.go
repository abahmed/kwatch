package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func (q asked) ownerOf(m inventory.Reader) string {
	if q.subject.name == "" {
		return ""
	}
	for _, id := range q.subject.ids {
		if e, ok := m.Entity(id); ok {
			if owner := text(e, kube.AttrOwner); owner != "" {
				return "The owner of " + q.subject.label() + " is " + owner
			}
		}
	}
	return q.subject.label() + " has no owner set (the label or " +
		"annotation " + kube.OwnerKey + ")"
}

// those lists the objects of the kinds that pass, or says there is none.
func (q asked) those(
	m inventory.Reader, none, some string,
	pass func(inventory.Entity) bool, kinds ...inventory.Kind,
) string {
	var names []string
	for _, kind := range kinds {
		for _, e := range q.within(m, kind) {
			if pass(e) {
				names = append(names, string(kind)+" "+spaced(e.ID))
			}
		}
	}
	if len(names) == 0 {
		return none
	}
	slices.Sort(names)
	return some + ": " + strings.ReplaceAll(listed(names), ";", ",")
}

func (q asked) pending(m inventory.Reader) string {
	return q.those(m, "No pod is pending now", "Pending pods",
		func(e inventory.Entity) bool {
			return text(e, kube.AttrPhase) == "Pending"
		}, kube.KindPod)
}

func (q asked) deleting(m inventory.Reader) string {
	return q.those(m, "Nothing kwatch reads is being deleted now",
		"Being deleted", func(e inventory.Entity) bool {
			return flag(e, kube.AttrDeleting)
		}, kube.KindPod, kube.KindNamespace, kube.KindPVC,
		kube.KindDeployment, kube.KindStatefulSet)
}

var scaledKinds = []inventory.Kind{kube.KindDeployment, kube.KindStatefulSet}

func (q asked) single(m inventory.Reader) string {
	return q.those(m, "No workload is set to one replica",
		"Set to one replica", func(e inventory.Entity) bool {
			return number(e, kube.AttrReplicas) == 1
		}, scaledKinds...)
}

func (q asked) atZero(m inventory.Reader) string {
	zero := func(e inventory.Entity) bool {
		_, ok := e.Attribute(kube.AttrReplicas)
		return ok && number(e, kube.AttrReplicas) == 0
	}
	if q.subject.name == "" {
		return q.those(m, "No workload is scaled to zero", "Scaled to zero",
			zero, scaledKinds...)
	}
	for _, id := range q.subject.ids {
		if e, ok := m.Entity(id); ok && slices.Contains(scaledKinds, id.Kind) {
			return fmt.Sprintf("%s is set to %.0f replicas",
				q.subject.label(), number(e, kube.AttrReplicas))
		}
	}
	return ""
}

func (q asked) kubelets(m inventory.Reader) string {
	var found []string
	for _, id := range m.Entities(kube.KindNode) {
		if e, ok := m.Entity(id); ok {
			if v := text(e, kube.AttrKubelet); v != "" {
				found = append(found, id.Name+" "+v)
			}
		}
	}
	if len(found) == 0 {
		return ""
	}
	slices.Sort(found)
	server, _ := m.Entity(kube.APIServer)
	said := "Kubelets: " + strings.ReplaceAll(listed(found), ";", ",")
	if v := text(server, kube.AttrServerVersion); v != "" {
		said += "; the control plane runs " + v
	}
	return said
}

// jobs says what kwatch sees of jobs: a backup or a nightly run is a
// CronJob or a Job when it is in the cluster at all.
func (q asked) jobs(m inventory.Reader) string {
	if q.subject.name != "" && slices.ContainsFunc(q.subject.ids,
		func(id inventory.EntityID) bool {
			return id.Kind == kube.KindJob || id.Kind == kube.KindCronJob
		}) {
		return ofSubject(asked.runsOf)(q, m)
	}
	var runs []string
	for _, e := range q.within(m, kube.KindCronJob) {
		runs = append(runs, spaced(e.ID)+" ("+q.runsOf(m, e.ID)+")")
	}
	failed := 0
	jobs := q.within(m, kube.KindJob)
	for _, e := range jobs {
		if number(e, kube.AttrFailed) > 0 {
			failed++
		}
	}
	if len(runs)+len(jobs) == 0 {
		return "kwatch sees no CronJob or Job in " + q.space()
	}
	said := fmt.Sprintf("%s in %s, %d with a failed run",
		plural(len(jobs), "jobs"), q.space(), failed)
	if len(runs) > 0 {
		slices.Sort(runs)
		said += "; CronJobs: " + listed(runs)
	}
	return said
}

// space is where within looks.
func (q asked) space() string {
	if q.subject.namespace != "" {
		return "namespace " + q.subject.namespace
	}
	return "the cluster"
}

// onNodes lists what runs on the node asked about, or on the only one.
func (q asked) onNodes(m inventory.Reader) string {
	nodes := m.Entities(kube.KindNode)
	var node inventory.EntityID
	for _, id := range nodes {
		if len(nodes) == 1 || slices.Contains(q.subject.ids, id) {
			node = id
		}
	}
	if node.Name == "" {
		return ""
	}
	var names []string
	pods := m.Related(node, inventory.RunsOn, inventory.Incoming)
	for _, pod := range pods {
		names = append(names, spaced(pod))
	}
	if len(names) == 0 {
		return ""
	}
	slices.Sort(names)
	return fmt.Sprintf("Node %s runs %s: ", node.Name,
		counted(len(names), "pod")) +
		strings.ReplaceAll(listed(names), ";", ",")
}

// diskNow says what kwatch knows of disks: only a node's own warning.
func (q asked) diskNow(m inventory.Reader) string {
	said := "kwatch does not measure disk use, only a node's own warning"
	var full []string
	nodes := q.nodes(m)
	for _, n := range nodes {
		if slices.Contains(n.pressure, "disk") {
			full = append(full, n.name)
		}
	}
	switch {
	case len(nodes) == 0:
		return said
	case len(full) == 0:
		return said + ". No node reports disk pressure now"
	}
	return said + ". Short of disk now: " + strings.Join(full, ", ")
}

// scalers tells every autoscaler, or the subject's.
func (q asked) scalers(m inventory.Reader) string {
	if q.subject.name != "" {
		return ofSubject(asked.scalerOf)(q, m)
	}
	var rows []string
	for _, e := range q.within(m, kube.KindHPA) {
		rows = append(rows, fmt.Sprintf("%s %.0f to %.0f", spaced(e.ID),
			max(number(e, kube.AttrMinReplicas), 1),
			number(e, kube.AttrMaxReplicas))+scalerNow(e))
	}
	if len(rows) == 0 {
		return "kwatch sees no autoscaler in " + q.space()
	}
	slices.Sort(rows)
	return "Autoscalers: " + listed(rows)
}
