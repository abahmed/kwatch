package kube

import "time"

// ackConditions are conditions AWS Controllers for Kubernetes sets
// under a type with a dot, which kwatch otherwise leaves out (see
// setConditions): each is read under the type without the dot, so
// "ACK.Terminal" is "ACKTerminal" in ConditionRules.
var ackConditions = map[string]string{
	"ACK.Terminal":           "ACKTerminal",
	"ACK.Recoverable":        "ACKRecoverable",
	"ACK.ReferencesResolved": "ACKReferencesResolved",
}

// withACKConditions adds the ACK conditions of an object's raw status
// conditions to the ones read. A resource of a controller that sets
// Ready (runtime v0.53 and later) already says the same through it, so
// they are added only to an object without one: a FieldExport, which
// never has a Ready condition, and the resources of an older
// controller.
func withACKConditions(raw []any, read []condition) []condition {
	for _, c := range read {
		if c.Type == "Ready" {
			return read
		}
	}
	for _, item := range raw {
		c, ok := parseCondition(item)
		if alias, known := ackConditions[c.Type]; ok && known {
			c.Type = alias
			read = append(read, c)
		}
	}
	return read
}

// parseCondition decodes one metav1.Condition-shaped map. ok is false
// for an item that is no map.
func parseCondition(item any) (c condition, ok bool) {
	m, ok := item.(map[string]any)
	if !ok {
		return condition{}, false
	}
	c = condition{
		Type: str(m, "type"), Status: str(m, "status"),
		Reason: str(m, "reason"), Message: str(m, "message"),
	}
	if at, err := time.Parse(time.RFC3339,
		str(m, "lastTransitionTime")); err == nil {
		c.Since = at
	}
	return c, true
}
