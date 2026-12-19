package scenarios

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// policyToolScenarios are policy objects of tools the cluster runs
// (Kyverno, Gatekeeper) that refuse the pods a controller creates.
func policyToolScenarios() []scenario {
	return []scenario{kyvernoPolicyDenies(), gatekeeperConstraintDenies()}
}

// toolObject is a cluster-scoped object of a tool's API group.
func toolObject(
	c *cluster, apiVersion, kind, name string,
) *unstructured.Unstructured {
	meta := clusterMeta(c, "", name, "tool")
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": apiVersion, "kind": kind,
		"spec": map[string]any{"validationFailureAction": "Enforce"},
	}}
	u.SetName(meta.Name)
	u.SetUID(meta.UID)
	return u
}

// kyvernoPolicyDenies: a Kyverno ClusterPolicy that requires a team
// label is added; the next scale-up is refused by Kyverno's webhook, whose
// denial lists the policy. The policy is the root, not the webhook.
func kyvernoPolicyDenies() scenario {
	return scenario{
		expect: expectation{
			Name: "kyverno-policy-denies-pods",
			Description: "A Kyverno ClusterPolicy denies pods without " +
				"a team label; a scale-up of a Deployment is refused " +
				"and the denial lists the policy.",
			Root: "clusterpolicy.kyverno.io//require-team",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "deployment/mailing/service-d"},
		},
		build: func(c *cluster) {
			policyDenied(c, "mailing", "service-d", func(c *cluster) {
				c.create(toolObject(c, "kyverno.io/v1", "ClusterPolicy",
					"require-team"))
			}, "admission webhook \"validate.kyverno.svc-fail\" denied "+
				"the request: \n\nresource Deployment/mailing/service-d "+
				"was blocked due to the following policies \n\n"+
				"require-team:\n  check-team: 'validation error: label "+
				"team is required'\n")
		},
	}
}

// gatekeeperConstraintDenies: a Gatekeeper constraint is added; the next
// scale-up is refused and the denial names the constraint.
func gatekeeperConstraintDenies() scenario {
	return scenario{
		expect: expectation{
			Name: "gatekeeper-constraint-denies-pods",
			Description: "A Gatekeeper constraint denies pods without " +
				"a team label; a scale-up of a Deployment is refused " +
				"and the denial names the constraint.",
			Root: "k8srequiredlabels.constraints.gatekeeper.sh//" +
				"require-team",
			Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n1", "deployment/mailing/service-d"},
		},
		build: func(c *cluster) {
			c.list(toolObject(c, "templates.gatekeeper.sh/v1",
				"ConstraintTemplate", "k8srequiredlabels"))
			policyDenied(c, "mailing", "service-d", func(c *cluster) {
				c.create(toolObject(c,
					"constraints.gatekeeper.sh/v1beta1",
					"K8sRequiredLabels", "require-team"))
			}, "admission webhook \"validation.gatekeeper.sh\" denied "+
				"the request: [require-team] pods must carry the label "+
				"team")
		},
	}
}
