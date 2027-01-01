package kube

import (
	"regexp"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Tools whose policies refuse the creates of a controller. The error the
// API server returns names the policy that denied, and that object is
// the cause (tools_refusal.go).

// kyverno denies in two wordings. The kyverno.io policies are listed
// under "resource ... was blocked due to the following policies", one
// `name:` line each; the CEL policies say "Policy <name> failed: <msg>".
var kyverno = Tool{
	Name: "Kyverno", Group: "kyverno.io",
	// The official chart labels every Kyverno pod app.kubernetes.io/
	// part-of with the release's full name, "kyverno" by default. The
	// admission controller (component admission-controller) reconciles
	// the policies; the background, cleanup and reports controllers do
	// not.
	Controllers: []string{"kyverno"},
	Components:  []string{"admission-controller"},
	Refusals: []Refusal{{
		Webhook: "kyverno.svc", Group: "kyverno.io",
		Kinds: []inventory.Kind{"clusterpolicy", "policy"},
		Named: []*regexp.Regexp{
			regexp.MustCompile(`following policies\s+([a-z0-9][a-z0-9.-]*):`),
			regexp.MustCompile(`(?m)^([a-z0-9][a-z0-9.-]*):[ \t]*$`),
		},
	}, {
		Webhook: "kyverno.svc", Group: "policies.kyverno.io",
		Kinds: []inventory.Kind{"validatingpolicy",
			"namespacedvalidatingpolicy"},
		Named: []*regexp.Regexp{regexp.MustCompile(
			`policy ([a-z0-9][a-z0-9.-]*) (?:failed|error): `)},
	}},
}

// gatekeeper denies with "[<constraint name>] <message>". A constraint
// is of a kind its template makes, named like the template.
var gatekeeper = Tool{
	Name: "OPA Gatekeeper", Group: "templates.gatekeeper.sh",
	// The official chart labels its pods app.kubernetes.io/name
	// gatekeeper.
	Controllers: []string{"gatekeeper"},
	Refusals: []Refusal{{
		Webhook: "gatekeeper.sh", Group: "constraints.gatekeeper.sh",
		KindsFrom: "constrainttemplate",
		Named: []*regexp.Regexp{regexp.MustCompile(
			`(?:request: |(?m:^))\[([a-z0-9][a-z0-9.-]*)\] `)},
	}},
}
