package kube

import (
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A HealthField says where an operator keeps its object's health in one
// status string instead of in conditions, and which values mean the
// object fails. A failing value is read as a Ready=False condition
// whose reason is the value (see withHealth), so everything that reads
// conditions explains it without a case of its own.
//
// Only a value that means the object does not do its job is listed. A
// degraded object that still serves (Elasticsearch yellow, Ceph
// HEALTH_WARN, a Longhorn volume that lost a replica) is not: it says
// less than a condition that fails would.
type HealthField struct {
	// Kind is the kind of the tool's object, lower-cased.
	Kind inventory.Kind
	// State is the path under status of the string that tells health.
	State []string
	// Bad are the values of State that mean the object fails, exactly
	// as the operator writes them.
	Bad []string
	// Message is the path under status of the operator's own words for
	// the failure, a string or a list of strings. Unset or empty in the
	// object, the message names State and its value.
	Message []string
}

// withHealth adds the Ready=False a tool's health field implies to the
// conditions read. An object that has a Ready condition already says
// it itself, so the field is read only for one without.
func withHealth(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	read []condition,
) []condition {
	for _, c := range read {
		if c.Type == "Ready" {
			return read
		}
	}
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, h := range tool.Health {
			if h.Kind != kind {
				continue
			}
			if c, bad := h.failing(u); bad {
				return append(read, c)
			}
		}
	}
	return read
}

// failing is the Ready=False condition of an object whose State is one
// of Bad. bad is false for any other value, and for a missing one.
func (h HealthField) failing(
	u *unstructured.Unstructured,
) (c condition, bad bool) {
	path := append([]string{"status"}, h.State...)
	value, _, _ := unstructured.NestedString(u.Object, path...)
	if value == "" || !slices.Contains(h.Bad, value) {
		return condition{}, false
	}
	message := h.message(u)
	if message == "" {
		message = "status." + strings.Join(h.State, ".") + " is " + value
	}
	return condition{
		Type: "Ready", Status: "False", Reason: value, Message: message,
	}, true
}

// message is the operator's words at Message: a string, or the strings
// of a list joined by "; ".
func (h HealthField) message(u *unstructured.Unstructured) string {
	if len(h.Message) == 0 {
		return ""
	}
	path := append([]string{"status"}, h.Message...)
	value, found, _ := unstructured.NestedFieldNoCopy(u.Object, path...)
	if !found {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "; ")
	}
	return ""
}
