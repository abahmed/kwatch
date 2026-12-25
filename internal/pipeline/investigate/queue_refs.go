package investigate

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// maxQueueRefs bounds the queues one incident asks about.
const maxQueueRefs = 3

// The fact that ties a queue to the workload, in the words a message
// says it.
const (
	tieConfig = "configuration"
	tieKEDA   = "KEDA trigger"
	tieError  = "error"
)

// queueRef is a queue, topic or group the incident's workload is tied
// to, and by what.
type queueRef struct {
	kube.QueueName
	tie      string
	workload inventory.EntityID
}

// queueRefs are the queues tied to the incident's workload, by its KEDA
// triggers, its configuration and its quoted errors, in that order.
// Without a tie there is nothing to ask a backend.
func queueRefs(s Sources, p incident.Incident) []queueRef {
	workload, ok := workloadOf(s.Model, p)
	if !ok {
		return nil
	}
	var out []queueRef
	add := func(tie string, names []kube.QueueName) {
		for _, n := range names {
			if len(out) < maxQueueRefs && !slices.ContainsFunc(out,
				func(r queueRef) bool { return r.QueueName == n }) {
				out = append(out, queueRef{n, tie, workload})
			}
		}
	}
	add(tieKEDA, scaledNames(s.Model, workload))
	if e, ok := s.Model.Entity(workload); ok {
		add(tieConfig, kube.ParseQueueNames(
			textOf(e, kube.AttrQueueNames)))
	}
	for _, m := range sortedMembers(p) {
		add(tieError, kube.QueueNamesIn(
			evidenceValue(m, "error", "message")))
	}
	return groupsFirst(out)
}

// scaledNames are the names of the KEDA objects that scale workload.
func scaledNames(
	model inventory.Reader, workload inventory.EntityID,
) []kube.QueueName {
	want := string(workload.Kind) + "/" + workload.Name
	var out []kube.QueueName
	ids := model.EntitiesIn("scaledobject", workload.Namespace)
	sortIDs(ids)
	for _, id := range ids {
		e, ok := model.Entity(id)
		if ok && strings.EqualFold(textOf(e, kube.AttrScaleTarget), want) {
			out = append(out, kube.ParseQueueNames(
				textOf(e, kube.AttrQueueNames))...)
		}
	}
	return out
}

// groupsFirst drops the topics when a consumer group is known: the
// group's own lag says more than the topic's, which every group of it
// shares.
func groupsFirst(refs []queueRef) []queueRef {
	group := slices.ContainsFunc(refs, func(r queueRef) bool {
		return r.Role == kube.QueueRoleGroup
	})
	return slices.DeleteFunc(refs, func(r queueRef) bool {
		return group && r.Role == kube.QueueRoleTopic
	})
}
