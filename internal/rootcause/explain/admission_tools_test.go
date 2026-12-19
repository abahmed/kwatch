package explain

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	kyvernoText = "Error creating: admission webhook " +
		"\"validate.kyverno.svc-fail\" denied the request: \n\n" +
		"resource Deployment/shop/api was blocked due to the " +
		"following policies \n\nrequire-team:\n  check-team: " +
		"'validation error: label team is required. rule check-team " +
		"failed at path /metadata/labels/team/'\n"
	kyvernoCELText = "Error creating: admission webhook " +
		"\"vpol.validate.kyverno.svc-fail\" denied the request: " +
		"Policy no-latest failed: image tag latest is not allowed"
	gatekeeperText = "Error creating: admission webhook " +
		"\"validation.gatekeeper.sh\" denied the request: " +
		"[require-team] pods must carry the label team"
)

func policyID(group string, kind inventory.Kind,
	namespace, name string) inventory.EntityID {
	return inventory.NewEntityID(group, kind, namespace, name)
}

func constraintCase(f *fixture, name string) inventory.EntityID {
	f.add(policyID("templates.gatekeeper.sh", "constrainttemplate", "",
		"k8srequiredlabels"))
	f.add(policyID("constraints.gatekeeper.sh", "k8srequiredlabels", "",
		name))
	return createCase(f, gatekeeperText)
}

var toolPolicyRowCases = []rowCase{
	{row: "admission-policy-denies",
		want: "clusterpolicy.kyverno.io//require-team",
		build: func(f *fixture) inventory.EntityID {
			f.add(policyID("kyverno.io", "clusterpolicy", "",
				"require-team"))
			return createCase(f, kyvernoText)
		}},
	{row: "admission-policy-denies",
		want: "policy.kyverno.io/shop/require-team",
		build: func(f *fixture) inventory.EntityID {
			f.add(policyID("kyverno.io", "policy", "shop", "require-team"))
			return createCase(f, kyvernoText)
		}},
	{row: "admission-policy-denies",
		want: "validatingpolicy.policies.kyverno.io//no-latest",
		build: func(f *fixture) inventory.EntityID {
			f.add(policyID("policies.kyverno.io", "validatingpolicy", "",
				"no-latest"))
			return createCase(f, kyvernoCELText)
		}},
	{row: "admission-policy-denies",
		want: "k8srequiredlabels.constraints.gatekeeper.sh//require-team",
		build: func(f *fixture) inventory.EntityID {
			return constraintCase(f, "require-team")
		}},
}

func TestToolPolicyRowsBlameTheNamedPolicy(t *testing.T) {
	for _, tc := range toolPolicyRowCases {
		t.Run(tc.want, func(t *testing.T) {
			f := newFixture(t)
			effect := tc.build(f)
			c := requireCause(t, f.explain(), effect, tc.want)
			assert.Equal(t, tc.row, c.Row)
		})
	}
}

// A policy is blamed only when the error names it, the tool's webhook
// quotes it and, for a namespaced one, it is of the namespace refused.
func TestToolPolicyNeedsTheErrorToNameIt(t *testing.T) {
	cases := map[string]func(*fixture) inventory.EntityID{
		"another policy is named": func(f *fixture) inventory.EntityID {
			f.add(policyID("kyverno.io", "clusterpolicy", "", "other"))
			return createCase(f, kyvernoText)
		},
		"a policy of another namespace": func(f *fixture) inventory.EntityID {
			f.add(policyID("kyverno.io", "policy", "other", "require-team"))
			return createCase(f, kyvernoText)
		},
		"another constraint is named": func(f *fixture) inventory.EntityID {
			return constraintCase(f, "other")
		},
		"a refusal that quotes no tool": func(f *fixture) inventory.EntityID {
			f.add(policyID("kyverno.io", "clusterpolicy", "",
				"require-team"))
			return createCase(f, "Error creating: pods \"api-1-x\" is "+
				"forbidden: require-team:\n  check: denied")
		},
		"a name in an unrelated refusal": func(f *fixture) inventory.EntityID {
			f.add(policyID("kyverno.io", "clusterpolicy", "",
				"require-team"))
			return createCase(f, "Error creating: pods \"api-1-x\" is "+
				"forbidden: exceeded quota: compute")
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			effect := build(f)
			c, ok := f.explain().CauseOf(effect)
			if ok && admissionGroup(c.Root.Group) {
				t.Fatalf("blamed %s", c.Root)
			}
		})
	}
}

func admissionGroup(group string) bool {
	return group != "" && slices.Contains(kube.RefusalGroups(), group)
}

// The policy the error names outranks the webhook configuration that
// only carried the denial.
func TestToolPolicyOutranksItsWebhookConfiguration(t *testing.T) {
	f := newFixture(t)
	hook := inventory.CoreID(kube.KindValidatingHook, "",
		"kyverno-resource-validating-webhook-cfg")
	f.observe(hook, map[string]inventory.Value{
		kube.AttrWebhookNames: inventory.Text(
			"validate.kyverno.svc-fail,vpol.validate.kyverno.svc-fail")})
	f.add(policyID("policies.kyverno.io", "validatingpolicy", "",
		"no-latest"))
	effect := createCase(f, kyvernoCELText)
	c := requireCause(t, f.explain(), effect,
		"validatingpolicy.policies.kyverno.io//no-latest")
	assert.Equal(t, "admission-policy-denies", c.Row)
}

// A policy edited shortly before the refusals began carries the edit as
// evidence, through the scorers every cause goes through.
func TestToolPolicyEditedBeforeTheRefusals(t *testing.T) {
	f := newFixture(t)
	policy := policyID("kyverno.io", "clusterpolicy", "", "require-team")
	f.add(policy)
	f.change(policy, 0, "spec.rules")
	effect := createCase(f, kyvernoText)
	c := requireCause(t, f.explain(), effect,
		"clusterpolicy.kyverno.io//require-team")
	var scorers []string
	for _, contribution := range c.Contributions {
		scorers = append(scorers, contribution.Scorer)
	}
	assert.Contains(t, scorers, "change")
}
