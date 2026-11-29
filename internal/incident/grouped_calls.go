package incident

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A grouping sentence says what every member shares. The webhook
// members of a group say which Services they call themselves, so a
// sentence about a Service they all call, or about the one backend
// they were left behind by, is checked against what they call: a group
// of webhooks that call two Services of one removed engine never reads
// as if all of them called the first.

// calledByMembers lists the Services the webhook members of p call,
// sorted and each once; nil without a model.
func calledByMembers(
	model inventory.Reader, p Incident,
) []inventory.EntityID {
	if model == nil {
		return nil
	}
	var out []inventory.EntityID
	for key, s := range p.Members {
		if s.Advisory || !webhookConfigKind(key.Entity.Kind) {
			continue
		}
		for _, id := range model.Related(key.Entity, inventory.Serves,
			inventory.Outgoing) {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	slices.SortFunc(out, compareIDs)
	return out
}

// callsOnly reports that no webhook member of p calls a Service other
// than service: true when none says what it calls.
func callsOnly(
	model inventory.Reader, p Incident, service inventory.EntityID,
) bool {
	for _, id := range calledByMembers(model, p) {
		if id != service {
			return false
		}
	}
	return true
}

// calledWords names Services: "services a and b", "services a, b and
// c" or "service a".
func calledWords(ids []inventory.EntityID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = id.Name
	}
	if len(names) == 1 {
		return "service " + names[0]
	}
	last := len(names) - 1
	return "services " + strings.Join(names[:last], ", ") + " and " +
		names[last]
}

// webhookConfigKind reports an admission webhook configuration kind.
func webhookConfigKind(kind inventory.Kind) bool {
	return kind == kube.KindMutatingWebhook ||
		kind == kube.KindValidatingHook
}
