package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/rootcause"
)

// unverifiedConsequences say what a blind spot leaves open, by the plain
// kind name rootcause.UnverifiedScope starts with.
var unverifiedConsequences = map[string]string{
	"secrets":          "a changed secret",
	"config maps":      "a changed config map",
	"service accounts": "a missing service account",
	"volume claims":    "a failing volume claim",
	"network policies": "a blocking network policy",
	"nodes":            "a node problem",

	"events":              "the reason the cluster gave",
	"resource quotas":     "an exhausted quota",
	"limit ranges":        "a limit range that refuses the pods",
	"endpoint slices":     "a backend that is not ready",
	"services":            "a changed or misdirected service",
	"helm releases":       "a failed release",
	"validating webhooks": "a webhook that rejects or cannot be reached",
	"mutating webhooks":   "a webhook that changed the pods",

	"horizontal pod autoscalers": "a workload scaled down to none",
	"storage classes":            "a storage class that refuses the claim",
	"persistent volumes":         "a volume that cannot be bound",
	"cluster roles":              "a role the cluster lost",
	"cluster role bindings":      "a role binding the cluster lost",
}

// unverifiedLine states in one sentence what kwatch could not check, as
// in "kwatch can't see secrets in service-c, so a changed secret can't be
// ruled out." It is empty when nothing was unverified.
func unverifiedLine(names []string) string {
	var consequences []string
	seen := map[string]bool{}
	names = slices.DeleteFunc(slices.Clone(names), rootcause.IsNoReports)
	if len(names) == 0 {
		return ""
	}
	for _, name := range names {
		kind, _, _ := strings.Cut(name, " in ")
		consequence, ok := unverifiedConsequences[kind]
		if !ok {
			consequence = "a problem with " + kind
		}
		if !seen[consequence] {
			seen[consequence] = true
			consequences = append(consequences, consequence)
		}
	}
	return "kwatch can't see " + joinOr(names) + ", so " +
		joinOr(consequences) + " can't be ruled out."
}

// staleLine says that what failed can no longer be observed, as in
// "kwatch gets no updates on pods in shop right now; this is what it
// last saw." It is empty when kwatch still observes it.
func staleLine(names []string) string {
	var scopes []string
	for _, name := range names {
		if scope := rootcause.NoReportsScope(name); scope != "" {
			scopes = append(scopes, scope)
		}
	}
	if len(scopes) == 0 {
		return ""
	}
	what := joinOr(scopes)
	if len(scopes) > 2 {
		what = "the cluster"
	}
	return "kwatch gets no updates on " + what +
		" right now; this is what it last saw."
}

// joinOr lists values as "a", "a or b", or "a, b or c".
func joinOr(values []string) string {
	if len(values) < 2 {
		return strings.Join(values, "")
	}
	last := len(values) - 1
	return strings.Join(values[:last], ", ") + " or " + values[last]
}
