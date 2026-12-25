package kube

import (
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrScaleTarget is the workload a KEDA object scales, "kind/name" with
// the kind lower-cased.
const AttrScaleTarget = "scale.target"

// A QueueSource is a kind of a tool whose spec names queues by trigger
// type: the data of the products kwatch knows. Reading it is generic.
type QueueSource struct {
	Kind inventory.Kind
	// Target is the spec path of the scaled workload's reference.
	Target []string
	// Triggers is the spec path of the trigger list.
	Triggers []string
	// Fields are, per trigger type, the metadata keys that hold a name
	// and the role of each.
	Fields map[string]map[string]string
}

// kedaQueues are the KEDA triggers that name a queue
// (keda.sh/docs/latest/scalers/apache-kafka and rabbitmq-queue). Names
// read through FromEnv keys are not resolved.
var kedaQueues = QueueSource{
	Kind: "scaledobject", Target: []string{"scaleTargetRef"},
	Triggers: []string{"triggers"},
	Fields: map[string]map[string]string{
		"kafka": {"consumerGroup": QueueRoleGroup,
			"topic": QueueRoleTopic},
		"rabbitmq": {"queueName": QueueRoleQueue},
	},
}

// queueSourceOf is the QueueSource for a kind of an API group.
func queueSourceOf(group string, kind inventory.Kind) (QueueSource, bool) {
	for _, tool := range Tools {
		if tool.Group == group && tool.Queues != nil &&
			tool.Queues.Kind == kind {
			return *tool.Queues, true
		}
	}
	return QueueSource{}, false
}

// keepQueueTriggers copies into a status-only cache only the trigger
// types and the name fields, since triggers also hold addresses.
func keepQueueTriggers(u, out *unstructured.Unstructured) {
	gvk := u.GroupVersionKind()
	source, ok := queueSourceOf(gvk.Group, KindFor(gvk.Kind))
	if !ok {
		return
	}
	path := append([]string{"spec"}, source.Triggers...)
	raw, _, _ := unstructured.NestedSlice(u.Object, path...)
	var kept []any
	for _, item := range raw {
		trigger, _ := item.(map[string]any)
		kind, _ := trigger["type"].(string)
		fields := source.Fields[kind]
		meta, _ := trigger["metadata"].(map[string]any)
		names := map[string]any{}
		for field := range fields {
			if v, ok := meta[field].(string); ok {
				names[field] = v
			}
		}
		if len(names) > 0 {
			kept = append(kept, map[string]any{
				"type": kind, "metadata": names})
		}
	}
	if len(kept) > 0 {
		_ = unstructured.SetNestedSlice(out.Object, kept, path...)
	}
}

// setQueueAttributes adds the queues a tool object names and the
// workload it scales.
func setQueueAttributes(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	attrs map[string]inventory.Value,
) {
	source, ok := queueSourceOf(group, kind)
	if !ok {
		return
	}
	setQueueNames(attrs, triggerNames(u, source))
	ref, _, _ := unstructured.NestedStringMap(
		u.Object, append([]string{"spec"}, source.Target...)...)
	if ref["name"] == "" {
		return
	}
	target := strings.ToLower(ref["kind"])
	if target == "" {
		target = string(KindDeployment)
	}
	attrs[AttrScaleTarget] = inventory.Text(target + "/" + ref["name"])
}

func triggerNames(
	u *unstructured.Unstructured, source QueueSource,
) []QueueName {
	raw, _, _ := unstructured.NestedSlice(
		u.Object, append([]string{"spec"}, source.Triggers...)...)
	var out []QueueName
	for _, item := range raw {
		trigger, _ := item.(map[string]any)
		kind, _ := trigger["type"].(string)
		meta, _ := trigger["metadata"].(map[string]any)
		for _, field := range sortedKeys(source.Fields[kind]) {
			value, _ := meta[field].(string)
			out = append(out,
				queueNamesOf(source.Fields[kind][field], value)...)
		}
	}
	return out
}
