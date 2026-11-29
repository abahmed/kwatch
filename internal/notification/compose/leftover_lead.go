package compose

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// leftoverLead leads an incident that groups the leftovers of a
// removed or stopped controller (incident.Leftovers): the group's root
// is the news, not whichever of its objects is listed first. The
// words come from the root only:
//   - a backend its webhooks call, or a controller that may only be
//     stopped: "Leftovers of a removed or stopped controller (4
//     objects): Service policy-system/policy-svc, which its webhooks
//     call, is gone";
//   - a controller workload that does not exist: "Leftovers of a
//     removed controller (5 objects): deployment mesh-control in
//     mesh-system does not exist";
//   - a namespace of workloads parked at zero replicas: "Scaled to 0
//     but still routed in namespace demo (3 workloads): cart, search,
//     wishlist";
//   - a release stuck uninstalling, or a controller without webhooks
//     that the members say is gone (an autoscaler lost it): "Leftovers
//     of removed controller mesh-control in mesh-system: 2 objects".
//
// One object alone keeps its own lead.
func leftoverLead(f caseFacts) (string, bool) {
	objects := f.p.LeftoverObjects()
	count := strconv.Itoa(objects) + " objects"
	switch {
	case objects < 2:
		return "", false
	case f.p.Root.Kind == kube.KindNamespace:
		return parkedLead(f, objects), true
	case f.p.Root.Kind == kube.KindHelmRelease ||
		!calledByWebhooks(f) && rootRemoved(f):
		return "Leftovers of removed controller " +
			f.leadName(f.p.Root) + ": " + count, true
	case f.p.RootMissing && f.p.Root.Kind != kube.KindService:
		return "Leftovers of a removed controller (" + count + "): " +
			string(f.p.Root.Kind) + " " + f.leadName(f.p.Root) +
			" does not exist", true
	}
	return "Leftovers of a removed or stopped controller (" + count +
		"): " + f.leadName(f.p.Root) + ", which its webhooks call, " +
		leftoverState(f), true
}

// rootRemoved reports a group whose root the members say is gone: a
// Helm release stuck uninstalling, or a workload an autoscaler lost.
// A controller that may only be stopped keeps the words that say so.
func rootRemoved(f caseFacts) bool {
	if f.p.Root.Kind == kube.KindHelmRelease {
		return true
	}
	for _, m := range f.members {
		if m.Reason == reasons.HPATargetMissing {
			return true
		}
	}
	return false
}

// parkedShown bounds the workloads a parked lead names.
const parkedShown = 3

// parkedLead names the workloads of a namespace that were scaled to
// zero while routes still reach them.
func parkedLead(f caseFacts, objects int) string {
	members, _ := f.p.Leftovers()
	var names []string
	for _, m := range members {
		if n := len(names); n == 0 || names[n-1] != m.Entity.Name {
			names = append(names, m.Entity.Name)
		}
	}
	more := ""
	if len(names) > parkedShown {
		more = " +" + strconv.Itoa(len(names)-parkedShown)
		names = names[:parkedShown]
	}
	return "Scaled to 0 but still routed in namespace " +
		f.p.Root.Name + f.clusterTag() + " (" + strconv.Itoa(objects) +
		" workloads): " + strings.Join(names, ", ") + more
}

// calledByWebhooks reports a webhook among the members that calls the
// group's backend.
func calledByWebhooks(f caseFacts) bool {
	for _, m := range f.members {
		if webhookBackendReason(m.Reason) {
			return true
		}
	}
	return false
}

// webhookBackendReason reports a webhook finding about its backend.
func webhookBackendReason(reason string) bool {
	return reason == reasons.WebhookBackendNotFound ||
		reason == reasons.WebhookNoEndpoints
}

// leftoverState says what is wrong with the absent backend, from the
// webhook findings among the members.
func leftoverState(f caseFacts) string {
	for _, m := range f.members {
		if m.Reason == reasons.WebhookBackendNotFound {
			return "is gone"
		}
	}
	for _, m := range f.members {
		if m.Reason == reasons.WebhookNoEndpoints {
			return "has no ready pods"
		}
	}
	return "is gone or has nothing ready"
}

// leftoverLoudSentences name, in a group of leftovers, the member that
// made the group louder than the digest: a webhook that fails closed
// and calls the removed backend says what it does now in its own
// words. A group of low leftovers has none.
func leftoverLoudSentences(f caseFacts) []sentence {
	if f.p.LeftoverObjects() < 2 {
		return nil
	}
	var loud []detection.Finding
	for _, m := range failing(f.members) {
		if !incident.LowAlone(m) && m.Summary != "" {
			loud = append(loud, m)
		}
	}
	if len(loud) == 0 {
		return nil
	}
	slices.SortStableFunc(loud, func(a, b detection.Finding) int {
		return cmp.Compare(b.Severity, a.Severity)
	})
	text := "The most urgent of them is " + f.objectName(loud[0].Entity)
	if more := len(loud) - 1; more > 0 {
		text += " (and " + strconv.Itoa(more) + " more like it)"
	}
	return []sentence{{part: partCause, text: text + ": " +
		lowerFirst(strings.TrimRight(loud[0].Summary, ".")) + "."}}
}
