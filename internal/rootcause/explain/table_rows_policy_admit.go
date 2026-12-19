package explain

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// policyAdmitRows are the built-in admission checks that refuse the
// creates of a controller: Pod Security Admission, LimitRange bounds and
// ValidatingAdmissionPolicy denials. Each row needs the effect's own
// error to quote the check, so a healthy rule is never blamed.
var policyAdmitRows = []Row{
	{
		Name: "pod-security-rejects",
		Cause: Side{Kind: kube.KindNamespace,
			Modes: []detection.Mode{ModePodSecurityDenied}},
		Link: LinkContains,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Modes: createModes,
			Signal: SignalPodSecurity},
		Prior: 0.8,
	},
	{
		// A mutating webhook added the container or volume the Pod
		// Security level refused: the template never declared it, so
		// the namespace's level is working as meant. It outranks the
		// namespace for the same refusal.
		Name: RuleWebhookInjectsRefused,
		Cause: Side{Kind: kube.KindMutatingWebhook,
			Modes: []detection.Mode{ModeWebhookInjected}},
		Link: LinkAdmits,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Modes: createModes,
			Signal: SignalPodSecurity},
		Prior: 0.9,
	},
	{
		Name: "limit-range-rejects",
		Cause: Side{Kind: kube.KindLimitRange,
			Modes: []detection.Mode{ModeLimitRangeDenied}},
		Link: LinkAdmits,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Modes: createModes,
			Signal: SignalLimitRange},
		Prior: 0.8,
	},
	{
		// A ValidatingAdmissionPolicy, or a policy object of a tool
		// such as Kyverno or Gatekeeper (admission_tools.go): only a
		// policy the error names has the mode, whatever its kind.
		Name: "admission-policy-denies",
		Cause: Side{Group: AnyGroup, Kind: AnyKind,
			Modes: []detection.Mode{ModePolicyDenied}},
		Link: LinkAdmits,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Modes: createModes,
			Signal: SignalAdmissionPolicy},
		Prior: 0.8,
	},
	{
		// The ServiceAccount admission controller refused the pods
		// because the account their template names is gone.
		Name: RuleAccountMissingAtCreate,
		Cause: Side{Kind: kube.KindAccount,
			Modes: []detection.Mode{ModeMissing}},
		Link: LinkUses,
		Effect: Side{Group: AnyGroup, Kind: AnyKind, Modes: createModes,
			Signal: SignalNoAccount},
		Prior: 0.85,
	},
}
